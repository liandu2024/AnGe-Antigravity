package proxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

// hostI18nPackFile mirrors the JSON schema produced by the Mac Antigravity host-i18n plugin
// (~/.gemini/antigravity/sidecar_data/usage-monitor/panel/data/host-i18n/packs/<locale>.json
// and ~/.gemini/config/plugins/usage-monitor/host-i18n/dist/packs/<locale>.json).
type hostI18nPackFile struct {
	Locale  string `json:"locale"`
	Version string `json:"version"`
	Base    struct {
		Exact    map[string]string `json:"exact"`
		Patterns []hostI18nPattern `json:"patterns"`
	} `json:"base"`
	Modes map[string]struct {
		Exact    map[string]string `json:"exact"`
		Patterns []hostI18nPattern `json:"patterns"`
	} `json:"modes"`
}

type hostI18nPattern struct {
	Source  string `json:"source"`
	Flags   string `json:"flags"`
	Replace string `json:"replace"`
	Hint    string `json:"hint,omitempty"`
}

type cachedHostI18nPack struct {
	loadedAt    time.Time
	sourcePath  string
	sourceMtime int64
	exact       map[string]string
	patterns    []hostI18nPattern
	sidecarJS   map[bool]string
}

var (
	hostI18nCacheMu sync.RWMutex
	hostI18nCache   = make(map[string]*cachedHostI18nPack)

	reSidecarGoogleFontsLink = regexp.MustCompile(`(?is)<link\b[^>]*(?:fonts\.googleapis\.com|fonts\.gstatic\.com)[^>]*>\s*`)
	reSwarmBoardSignature    = regexp.MustCompile(`(?i)data-testid="swarm-board"|/hive\.js|<title>\s*Swarm\s*</title>`)
	reUsageMonitorSignature  = regexp.MustCompile(`(?i)usage-monitor|Usage Monitor|data-um-`)
)

// hostI18nLocaleForLang maps gateway normalized language to host-i18n pack locale filename.
func hostI18nLocaleForLang(lang string) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return "zh-CN"
	case i18n.LangZhHant:
		return "zh-TW"
	case i18n.LangJa:
		return "ja-JP"
	default:
		return ""
	}
}

// hostI18nCandidatePaths returns candidate file paths for the local Antigravity host-i18n pack.
func hostI18nCandidatePaths(locale string) []string {
	if locale == "" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".gemini", "antigravity", "sidecar_data", "usage-monitor", "panel", "data", "host-i18n", "packs", locale+".json"),
		filepath.Join(home, ".gemini", "config", "plugins", "usage-monitor", "host-i18n", "dist", "packs", locale+".json"),
	}
}

// isSafeBundleHostI18nEntry filters host-i18n pack entries before allowing them into main.js
// static literal replacement so protocol identifiers, short lowercase tokens, or brand strings
// can never corrupt React/ConnectRPC code.
func isSafeBundleHostI18nEntry(k, v string) bool {
	if len(k) < 3 || len(k) > 240 || strings.TrimSpace(v) == "" || k == v {
		return false
	}
	if strings.ContainsAny(k, "\r\n\x00\"\\") || strings.ContainsAny(v, "\r\n\x00") {
		return false
	}
	if strings.Contains(k, "http://") || strings.Contains(k, "https://") || strings.HasPrefix(k, "/") || strings.HasPrefix(k, "--") {
		return false
	}
	// Never rewrite code-like identifiers (camelCase, snake_case, kebab-case, dot.path, ALL_CAPS_CONST)
	if !strings.Contains(k, " ") {
		if strings.ContainsAny(k, "_./:@$#{}[]()<>=") {
			return false
		}
		// Require capitalized human label (e.g. "Projects", "Overview") — skip lowercase JS/CSS keywords
		c0 := k[0]
		if c0 < 'A' || c0 > 'Z' {
			return false
		}
		// Avoid ALL_CAPS enum names like "PENDING" / "RUNNING" / "ERROR"
		allUpper := true
		for i := 0; i < len(k); i++ {
			if k[i] >= 'a' && k[i] <= 'z' {
				allUpper = false
				break
			}
		}
		if allUpper {
			return false
		}
	}
	// Preserve product/brand names untouched so AnGe-Gravity wordmark logic stays clean
	lower := strings.ToLower(strings.TrimSpace(k))
	if lower == "antigravity" || lower == "google antigravity" || lower == "multigravity" {
		return false
	}
	return true
}

func loadHostI18nPack(lang string) *cachedHostI18nPack {
	norm := i18n.NormalizeLang(lang)
	locale := hostI18nLocaleForLang(norm)
	if locale == "" {
		return nil
	}

	// Find first existing pack file on disk (check mtime for hot sync when user updates Mac host-i18n).
	var foundPath string
	var foundMtime int64
	for _, p := range hostI18nCandidatePaths(locale) {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			foundPath = p
			foundMtime = st.ModTime().UnixNano()
			break
		}
	}

	now := time.Now()
	hostI18nCacheMu.RLock()
	cached := hostI18nCache[norm]
	if cached != nil && cached.sourcePath == foundPath && cached.sourceMtime == foundMtime && now.Sub(cached.loadedAt) < 15*time.Second {
		hostI18nCacheMu.RUnlock()
		return cached
	}
	hostI18nCacheMu.RUnlock()

	exact := make(map[string]string, 256)
	var patterns []hostI18nPattern

	if foundPath != "" {
		if raw, err := os.ReadFile(foundPath); err == nil && len(raw) > 0 {
			var pf hostI18nPackFile
			if json.Unmarshal(raw, &pf) == nil {
				mergeExact := func(m map[string]string) {
					for k, v := range m {
						if k == "" || v == "" {
							continue
						}
						if norm == i18n.LangZh {
							if repl, ok := normalizeZhLocalHostCopy(v); ok {
								v = repl
							}
						}
						exact[k] = v
					}
				}
				mergeExact(pf.Base.Exact)
				if mode, ok := pf.Modes["light"]; ok {
					mergeExact(mode.Exact)
				}
				if mode, ok := pf.Modes["deep"]; ok {
					mergeExact(mode.Exact)
				}
				patterns = append(patterns, pf.Base.Patterns...)
				if mode, ok := pf.Modes["light"]; ok {
					patterns = append(patterns, mode.Patterns...)
				}
				if mode, ok := pf.Modes["deep"]; ok {
					patterns = append(patterns, mode.Patterns...)
				}
				if norm == i18n.LangZh {
					for i := range patterns {
						if repl, ok := normalizeZhLocalHostCopy(patterns[i].Replace); ok {
							patterns[i].Replace = repl
						}
					}
				}
			}
		}
	}

	entry := &cachedHostI18nPack{
		loadedAt:    now,
		sourcePath:  foundPath,
		sourceMtime: foundMtime,
		exact:       exact,
		patterns:    patterns,
		sidecarJS:   make(map[bool]string, 2),
	}

	hostI18nCacheMu.Lock()
	hostI18nCache[norm] = entry
	hostI18nCacheMu.Unlock()
	return entry
}

// builtinSwarmExact provides complete 4-language Swarm Sidecar UI translations, aligned with
// the Mac Antigravity host-i18n pack terminology and filling any gaps (such as PROGRESS and graph legends).
func builtinSwarmExact(lang string) map[string]string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return map[string]string{
			"Swarm":                                               "蜂群",
			"Overview":                                            "概览",
			"Board":                                               "消息板",
			"Members":                                             "成员",
			"Graph":                                               "关系图",
			"Raw":                                                 "原始",
			"Live":                                                "实时",
			"Reconnecting":                                        "正在重连",
			"Updates automatically":                               "自动更新",
			"Hive":                                                "蜂巢",
			"Mentions":                                            "提及",
			"Even pacing":                                         "匀速回放",
			"Real-time gaps":                                      "按真实间隔",
			"Hide inactive":                                       "隐藏非活跃成员",
			"Expand @all":                                         "展开 @all",
			"Export GIF":                                          "导出 GIF",
			"Exporting…":                                          "正在导出…",
			"Coordinator":                                         "协调者",
			"Other":                                               "其他",
			"Tasks":                                               "任务",
			"Task":                                                "任务",
			"Tasks done":                                          "已完成任务",
			"Message just sent":                                   "刚刚发出消息",
			"Waiting on":                                          "正在等待",
			"Waiting on @coordinator":                             "等待 @coordinator",
			"Compare with now":                                    "与当前对比",
			"Progress":                                            "进度",
			"PROGRESS":                                            "进度",
			"Now":                                                 "现在",
			"The team":                                            "团队成员",
			"Team":                                                "团队",
			"Goal":                                                "目标",
			"Threads":                                             "工作线",
			"Blocked":                                             "已阻止",
			"Running":                                             "运行中",
			"Planned next":                                        "后续计划",
			"Done":                                                "已完成",
			"Working":                                             "处理中",
			"Waiting":                                             "等待中",
			"Stopped":                                             "已停止",
			"Killed":                                              "已终止",
			"Killed: removed from the swarm":                      "已终止：已移出蜂群",
			"Error":                                               "出错",
			"Stuck":                                               "已卡住",
			"Needs you":                                           "需要您处理",
			"Open full timeline":                                  "打开完整时间线",
			"Nothing blocked":                                     "无阻塞项",
			"Nothing waiting":                                     "无等待项",
			"Nothing stuck":                                       "无卡住项",
			"Nothing needs you":                                   "暂无待您处理项",
			"Nothing running":                                     "暂无运行中任务",
			"Nothing planned":                                     "暂无后续计划",
			"No tasks completed yet.":                             "暂未完成任何任务。",
			"No posts yet":                                        "暂无消息",
			"Follow":                                              "跟随最新",
			"From anyone":                                         "不限发送者",
			"To anyone":                                           "不限接收者",
			"To no one":                                           "未指定接收者",
			"To @all":                                             "发给 @all",
			"All channels":                                        "全部频道",
			"Search":                                              "搜索",
			"Search posts":                                        "搜索消息",
			"Filters":                                             "筛选条件",
			"Filters (active)":                                    "筛选条件（已启用）",
			"Latest":                                              "最新",
			"Copy":                                                "复制",
			"Copied":                                              "已复制",
			"Copy failed":                                         "复制失败",
			"Copy to clipboard":                                   "复制到剪贴板",
			"Close":                                               "关闭",
			"Close preview":                                       "关闭预览",
			"Open":                                                "打开",
			"Show more":                                           "展开更多",
			"Show less":                                           "收起",
			"Replay":                                              "回放",
			"Replay pacing":                                       "回放节奏",
			"Replay speed":                                        "回放速度",
			"Jump to start":                                       "跳到开头",
			"Previous post":                                       "上一条消息",
			"Previous post (←)":                                   "上一条消息 (←)",
			"Next post":                                           "下一条消息",
			"Next post (→)":                                       "下一条消息 (→)",
			"Play replay":                                         "播放回放",
			"Play / pause replay (space)":                         "播放 / 暂停回放（空格）",
			"Show everything and follow live":                     "显示全部并跟随实时动态",
			"Graph view":                                          "视图模式",
			"Threads as cells, with each worker where it works":   "以蜂巢单元展示工作线及各自成员",
			"Who @mentions whom":                                  "成员间 @提及关系图",
			"Hide killed and inactive members from the graph":     "在图中隐藏已终止和非活跃成员",
			"Draw @all as an edge to every member":                "将 @all 绘制为指向所有成员的连线",
			"Export graph replay as an animated GIF":              "将关系图回放导出为 GIF 动图",
			"@mention, width = count":                             "@提及，线宽 = 次数",
			"via @all":                                            "通过 @all",
			"posted with no mention":                              "无 @提及的发言",
			"@all posts, drawn by Expand @all":                    "@all 发言（开启“展开 @all”时绘制）",
			"No swarm in this conversation":                       "当前对话中暂无蜂群",
			"Watching for a swarm":                                "正在等待蜂群启动",
			"Looking for this conversation's swarm…":              "正在查找当前对话的蜂群…",
			"Want this view different? Tell the coordinator.":     "想调整此视图？直接告诉协调者即可。",
			"Open coordinator chat":                               "打开协调者对话",
			"Open in new tab":                                     "在新标签页中打开",
			"Right-click image to save, or open in a new tab.":    "右键保存图片，或在新标签页中打开。",
			"Narrator’s page":                                     "旁白页面",
			"Narrator's page":                                     "旁白页面",
			"overview · from the narrator’s notes":                "概览 · 来自旁白笔记",
			"overview · from the narrator's notes":                "概览 · 来自旁白笔记",
			"narrator's page · AI-generated":                      "旁白页面 · AI 生成",
			"No narrator in this swarm. Ask the coordinator to add one.": "当前蜂群尚未配置旁白，可让协调者添加。",
			"The narrator is waiting for new board posts":         "旁白正在等待新的消息板动态",
			"Could not load earlier posts":                        "无法加载更早的消息",
			"Click a link in the view to open it.":                "点击视图中的链接即可打开。",
			"Opening files needs the app.":                        "打开本地文件需要使用客户端应用。",
			"Search members":                                      "搜索成员",
			"Active":                                              "活跃中",
			"Standing by":                                         "待命中",
			"Retired":                                             "已退役",
			"Resting":                                             "休息中",
			"In review":                                           "审核中",
			"Moving":                                              "推进中",
			"Not started":                                         "未开始",
			"Hide compare":                                        "隐藏对比",
			"Swarm stalled — no agents working":                   "蜂群已停滞 — 当前无成员运行",
			"No one is on this thread yet.":                       "当前工作线暂无成员。",
			"seen just now":                                       "刚刚在线",
			"all channels":                                        "全部频道",
		}
	case i18n.LangZhHant:
		return map[string]string{
			"Swarm":                                               "蜂群",
			"Overview":                                            "概覽",
			"Board":                                               "訊息板",
			"Members":                                             "成員",
			"Graph":                                               "關係圖",
			"Raw":                                                 "原始",
			"Live":                                                "即時",
			"Reconnecting":                                        "正在重連",
			"Hive":                                                "蜂巢",
			"Mentions":                                            "提及",
			"Even pacing":                                         "勻速回放",
			"Real-time gaps":                                      "按真實間隔",
			"Hide inactive":                                       "隱藏非活躍成員",
			"Expand @all":                                         "展開 @all",
			"Export GIF":                                          "匯出 GIF",
			"Coordinator":                                         "協調者",
			"Other":                                               "其他",
			"Tasks":                                               "任務",
			"Tasks done":                                          "已完成任務",
			"Message just sent":                                   "剛剛發出訊息",
			"Waiting on":                                          "正在等待",
			"Waiting on @coordinator":                             "等待 @coordinator",
			"Compare with now":                                    "與目前對比",
			"Progress":                                            "進度",
			"PROGRESS":                                            "進度",
			"Now":                                                 "現在",
			"The team":                                            "團隊成員",
			"Goal":                                                "目標",
			"Threads":                                             "工作線",
			"Blocked":                                             "已封鎖",
			"Running":                                             "執行中",
			"Planned next":                                        "後續計畫",
			"Done":                                                "已完成",
			"Working":                                             "處理中",
			"Waiting":                                             "等待中",
			"Stopped":                                             "已停止",
			"Killed":                                              "已終止",
			"Stuck":                                               "已卡住",
			"Needs you":                                           "需要您處理",
			"Follow":                                              "跟隨最新",
			"From anyone":                                         "不限發送者",
			"To anyone":                                           "不限接收者",
			"All channels":                                        "全部頻道",
			"Search":                                              "搜尋",
			"Filters":                                             "篩選條件",
			"Latest":                                              "最新",
			"Copy":                                                "複製",
			"Copied":                                              "已複製",
			"Close":                                               "關閉",
			"Open":                                                "開啟",
			"Show more":                                           "展開更多",
			"Show less":                                           "收合",
			"@mention, width = count":                             "@提及，線寬 = 次數",
			"via @all":                                            "透過 @all",
			"posted with no mention":                              "無 @提及的發言",
			"@all posts, drawn by Expand @all":                    "@all 發言（開啟「展開 @all」時繪製）",
			"No swarm in this conversation":                       "目前對話中暫無蜂群",
			"Watching for a swarm":                                "正在等待蜂群啟動",
			"Looking for this conversation's swarm…":              "正在尋找目前對話的蜂群…",
			"Want this view different? Tell the coordinator.":     "想調整此檢視？直接告訴協調者即可。",
			"Open coordinator chat":                               "開啟協調者對話",
			"Open in new tab":                                     "在新分頁中開啟",
		}
	case i18n.LangJa:
		return map[string]string{
			"Swarm":                                               "スウォーム",
			"Overview":                                            "概要",
			"Board":                                               "ボード",
			"Members":                                             "メンバー",
			"Graph":                                               "グラフ",
			"Raw":                                                 "Raw",
			"Live":                                                "ライブ",
			"Reconnecting":                                        "再接続中",
			"Hive":                                                "ハイブ",
			"Mentions":                                            "メンション",
			"Even pacing":                                         "均等ペース",
			"Real-time gaps":                                      "実時間間隔",
			"Hide inactive":                                       "非アクティブを非表示",
			"Expand @all":                                         "@all を展開",
			"Export GIF":                                          "GIF を書き出す",
			"Coordinator":                                         "コーディネーター",
			"Other":                                               "その他",
			"Tasks":                                               "タスク",
			"Tasks done":                                          "完了したタスク",
			"Message just sent":                                   "送信直後のメッセージ",
			"Waiting on":                                          "待機中",
			"Waiting on @coordinator":                             "@coordinator を待機中",
			"Compare with now":                                    "現在と比較",
			"Progress":                                            "進捗",
			"PROGRESS":                                            "進捗",
			"Now":                                                 "現在",
			"The team":                                            "チーム",
			"Goal":                                                "目標",
			"Threads":                                             "スレッド",
			"Blocked":                                             "ブロック中",
			"Running":                                             "実行中",
			"Planned next":                                        "次の予定",
			"Done":                                                "完了",
			"Working":                                             "作業中",
			"Waiting":                                             "待機中",
			"Stopped":                                             "停止済み",
			"Killed":                                              "終了済み",
			"Stuck":                                               "停滞中",
			"Needs you":                                           "確認待ち",
			"Follow":                                              "追従",
			"From anyone":                                         "すべての送信者",
			"To anyone":                                           "すべての宛先",
			"All channels":                                        "すべてのチャンネル",
			"Search":                                              "検索",
			"Filters":                                             "フィルター",
			"Latest":                                              "最新",
			"Copy":                                                "コピー",
			"Copied":                                              "コピーしました",
			"Close":                                               "閉じる",
			"Open":                                                "開く",
			"Show more":                                           "もっと見る",
			"Show less":                                           "折りたたむ",
			"@mention, width = count":                             "@メンション（太さ = 回数）",
			"via @all":                                            "@all 経由",
			"posted with no mention":                              "メンションなしの投稿",
			"@all posts, drawn by Expand @all":                    "@all 投稿（@all を展開で表示）",
			"No swarm in this conversation":                       "この会話にはスウォームがありません",
			"Watching for a swarm":                                "スウォームの開始を待機中",
			"Looking for this conversation's swarm…":              "この会話のスウォームを検索中…",
			"Want this view different? Tell the coordinator.":     "表示を変更したい場合はコーディネーターに伝えてください。",
			"Open coordinator chat":                               "コーディネーターの会話を開く",
			"Open in new tab":                                     "新しいタブで開く",
		}
	default:
		return nil
	}
}

func builtinSwarmPatterns(lang string) []hostI18nPattern {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return []hostI18nPattern{
			{Source: `^Coordinator\s*·\s*Working$`, Replace: `协调者 · 处理中`},
			{Source: `^Coordinator\s*·\s*(\d+)\s+of\s+(\d+)\s+done(.*)$`, Replace: `协调者 · 已完成 $1 / $2$3`},
			{Source: `^(\d+)\s+of\s+(\d+)\s+tasks?\s+done$`, Replace: `已完成 $1 / $2 项任务`},
			{Source: `^(\d+)\s+of\s+(\d+)\s+done$`, Replace: `已完成 $1 / $2`},
			{Source: `^(\d+)\s+posts?\s+over\s+(.+)$`, Replace: `$1 条消息，历时 $2`},
			{Source: `^(\d+)\s+posts?$`, Replace: `$1 条消息`},
			{Source: `^over\s+(\d+[smhd](?:\s+\d+[smhd])*)$`, Replace: `，历时 $1`},
			{Source: `^(\d+)\s+members?$`, Replace: `$1 位成员`},
			{Source: `^(\d+)\s+threads?\s+open$`, Replace: `$1 条工作线进行中`},
			{Source: `^(\d+)\s+done$`, Replace: `$1 已完成`},
			{Source: `^\+(\d+)\s+more$`, Replace: `+$1 更多`},
			{Source: `^Waiting on (\d+)$`, Replace: `等待 $1 项`},
			{Source: `^Waiting on (@?[A-Za-z0-9_.-]+)$`, Replace: `等待 $1`},
			{Source: `^Working for (@?[A-Za-z0-9_.-]+)$`, Replace: `正在为 $1 工作`},
			{Source: `^@([^\s]+)\s+ran out of quota$`, Replace: `@$1 配额已耗尽`},
			{Source: `^Show\s+(\d+)\s+earlier\s+posts?\s*\((\d+)\s+older\)$`, Replace: `显示更早的 $1 条消息（还有 $2 条）`},
			{Source: `^Loading earlier posts…\s*\((\d+)\s+older\)$`, Replace: `正在加载更早消息…（还有 $1 条）`},
			{Source: `^Retry loading\s+(\d+)\s+earlier\s+posts?$`, Replace: `重试加载更早的 $1 条消息`},
			{Source: `^Swarm start\s*·\s*(\d+)\s+members?$`, Replace: `蜂群启动 · $1 位成员`},
			{Source: `^(\d+)\s+posts?\s*·\s*(\d+)\s+members?$`, Replace: `$1 条消息 · $2 位成员`},
			{Source: `^From\s+(.+)$`, Replace: `来自 $1`},
			{Source: `^To\s+(.+)$`, Replace: `发给 $1`},
			{Source: `^Open\s+([A-Za-z0-9_.-]+)$`, Replace: `打开 $1`},
			{Source: `^Exporting\s+(\d+%)$`, Replace: `正在导出 $1`},
			{Source: `^Exported\s+(.+)$`, Replace: `已导出 $1`},
			{Source: `^Go to #(\d+) on the Board$`, Replace: `跳转到消息板 #$1`},
			{Source: `^Up next\s*·\s*(\d+)$`, Replace: `接下来 · $1`},
			{Source: `^(\d+)\s+active$`, Replace: `$1 个活跃`},
			{Source: `^(\d+)\s+in review$`, Replace: `$1 个审核中`},
			{Source: `^(\d+)\s+stuck$`, Replace: `$1 个已卡住`},
			{Source: `^(\d+)\s+needs?\s+you$`, Replace: `$1 项需您处理`},
			{Source: `^last seen (\d+)([mhd]) ago$`, Replace: `$1$2 前在线`},
			{Source: `^(\d+)\s+bees?$`, Replace: `$1 只工蜂`},
		}
	case i18n.LangZhHant:
		return []hostI18nPattern{
			{Source: `^Coordinator\s*·\s*Working$`, Replace: `協調者 · 處理中`},
			{Source: `^Coordinator\s*·\s*(\d+)\s+of\s+(\d+)\s+done(.*)$`, Replace: `協調者 · 已完成 $1 / $2$3`},
			{Source: `^(\d+)\s+of\s+(\d+)\s+tasks?\s+done$`, Replace: `已完成 $1 / $2 項任務`},
			{Source: `^(\d+)\s+of\s+(\d+)\s+done$`, Replace: `已完成 $1 / $2`},
			{Source: `^(\d+)\s+posts?\s+over\s+(.+)$`, Replace: `$1 則訊息，歷時 $2`},
			{Source: `^(\d+)\s+posts?$`, Replace: `$1 則訊息`},
			{Source: `^over\s+(\d+[smhd](?:\s+\d+[smhd])*)$`, Replace: `，歷時 $1`},
			{Source: `^(\d+)\s+members?$`, Replace: `$1 位成員`},
			{Source: `^(\d+)\s+threads?\s+open$`, Replace: `$1 條工作線進行中`},
			{Source: `^(\d+)\s+done$`, Replace: `$1 已完成`},
			{Source: `^\+(\d+)\s+more$`, Replace: `+$1 更多`},
			{Source: `^Waiting on (\d+)$`, Replace: `等待 $1 項`},
			{Source: `^Waiting on (@?[A-Za-z0-9_.-]+)$`, Replace: `等待 $1`},
			{Source: `^Working for (@?[A-Za-z0-9_.-]+)$`, Replace: `正在為 $1 工作`},
			{Source: `^From\s+(.+)$`, Replace: `來自 $1`},
			{Source: `^To\s+(.+)$`, Replace: `傳給 $1`},
			{Source: `^Open\s+([A-Za-z0-9_.-]+)$`, Replace: `開啟 $1`},
		}
	case i18n.LangJa:
		return []hostI18nPattern{
			{Source: `^Coordinator\s*·\s*Working$`, Replace: `コーディネーター · 作業中`},
			{Source: `^Coordinator\s*·\s*(\d+)\s+of\s+(\d+)\s+done(.*)$`, Replace: `コーディネーター · $1 / $2 完了$3`},
			{Source: `^(\d+)\s+of\s+(\d+)\s+tasks?\s+done$`, Replace: `$1 / $2 タスク完了`},
			{Source: `^(\d+)\s+of\s+(\d+)\s+done$`, Replace: `$1 / $2 完了`},
			{Source: `^(\d+)\s+posts?\s+over\s+(.+)$`, Replace: `$1 件の投稿（$2）`},
			{Source: `^(\d+)\s+posts?$`, Replace: `$1 件の投稿`},
			{Source: `^over\s+(\d+[smhd](?:\s+\d+[smhd])*)$`, Replace: `（$1）`},
			{Source: `^(\d+)\s+members?$`, Replace: `$1 人のメンバー`},
			{Source: `^(\d+)\s+done$`, Replace: `$1 完了`},
			{Source: `^Waiting on (@?[A-Za-z0-9_.-]+)$`, Replace: `$1 を待機中`},
			{Source: `^Working for (@?[A-Za-z0-9_.-]+)$`, Replace: `$1 のために作業中`},
			{Source: `^From\s+(.+)$`, Replace: `送信者: $1`},
			{Source: `^To\s+(.+)$`, Replace: `宛先: $1`},
		}
	default:
		return nil
	}
}

// sidecarHostI18nScript builds the inline runtime localization script injected into proxied
// Sidecar HTML pages (Swarm Board and other non-self-localized Sidecar panels), syncing with
// the Mac Antigravity host-i18n pack alongside complete built-in Swarm dictionaries.
func sidecarHostI18nScript(lang string, isSwarm bool) string {
	norm := i18n.NormalizeLang(lang)
	if norm == i18n.LangEn {
		return ""
	}
	pack := loadHostI18nPack(norm)
	if pack != nil {
		hostI18nCacheMu.RLock()
		cachedScript := pack.sidecarJS[isSwarm]
		hostI18nCacheMu.RUnlock()
		if cachedScript != "" {
			return cachedScript
		}
	}

	exact := make(map[string]string, 256)
	if isSwarm {
		for k, v := range builtinSwarmExact(norm) {
			exact[k] = v
		}
		// Sync exact wording from local Mac host-i18n pack so Swarm UI terminology stays 1:1
		// with the user's localized Antigravity desktop installation.
		if pack != nil {
			for k := range exact {
				if hostVal, ok := pack.exact[k]; ok && strings.TrimSpace(hostVal) != "" {
					exact[k] = hostVal
				}
			}
		}
	} else if pack != nil {
		// For other proxied sidecar HTML panels, expose curated safe UI strings from local host-i18n pack.
		for k, v := range pack.exact {
			if len(k) >= 2 && len(k) <= 120 && isSafeBundleHostI18nEntry(k, v) {
				exact[k] = v
			}
		}
		for k, v := range builtinSwarmExact(norm) {
			if _, ok := exact[k]; !ok {
				exact[k] = v
			}
		}
	} else {
		for k, v := range builtinSwarmExact(norm) {
			exact[k] = v
		}
	}

	pats := builtinSwarmPatterns(norm)
	exactJSON, err := json.Marshal(exact)
	if err != nil {
		exactJSON = []byte("{}")
	}
	patsJSON, err := json.Marshal(pats)
	if err != nil {
		patsJSON = []byte("[]")
	}

	htmlLang := "zh-CN"
	switch norm {
	case i18n.LangZhHant:
		htmlLang = "zh-TW"
	case i18n.LangJa:
		htmlLang = "ja"
	}

	script := strings.NewReplacer(
		"__HTML_LANG__", htmlLang,
		"__EXACT_JSON__", string(exactJSON),
		"__PATS_JSON__", string(patsJSON),
	).Replace(sidecarHostI18nTemplate)

	if pack != nil {
		hostI18nCacheMu.Lock()
		pack.sidecarJS[isSwarm] = script
		hostI18nCacheMu.Unlock()
	}
	return script
}

const sidecarHostI18nTemplate = `<script>(function(){if(window.__MGY_SIDECAR_L10N__)return;window.__MGY_SIDECAR_L10N__=true;try{if(document.documentElement)document.documentElement.setAttribute("lang","__HTML_LANG__");}catch(_){}var EXACT=__EXACT_JSON__;var RAW_PATS=__PATS_JSON__;var PATS=[];for(var i=0;i<RAW_PATS.length;i++){try{PATS.push({re:new RegExp(RAW_PATS[i].source,RAW_PATS[i].flags||""),rep:RAW_PATS[i].replace});}catch(_){}}var SKIP_TAGS={SCRIPT:1,STYLE:1,CODE:1,PRE:1,TEXTAREA:1,INPUT:1,NOSCRIPT:1};var ATTRS=["title","placeholder","aria-label"];var busy=false;function isProtected(el){var cur=el;while(cur&&cur.nodeType===1){var tn=cur.tagName?String(cur.tagName).toUpperCase():"";if(SKIP_TAGS[tn])return true;if(cur.id==="raw"||cur.id==="raw-meta")return true;if(cur.getAttribute&&cur.getAttribute("data-no-i18n")==="1")return true;var cls=typeof cur.className==="string"?cur.className:(cur.className&&typeof cur.className.baseVal==="string"?cur.className.baseVal:"");if(cls&&(cls.indexOf("msg-body")!==-1||cls.indexOf("raw")!==-1||cls.indexOf("swarm-title")!==-1||cls.indexOf("ov-title")!==-1||cls.indexOf("ov-goal")!==-1||cls.indexOf("o2-tht")!==-1||cls.indexOf("o2-thn")!==-1||cls.indexOf("o2-donem")!==-1))return true;cur=cur.parentElement;}return false;}function joinLead(lead,out,trail){if(lead&&/^[ \t]+$/.test(lead)&&/^[\uff0c\uff08\uff1a\u3001]/.test(out))return out+trail;return lead+out+trail;}function trStr(raw){if(typeof raw!=="string"||!raw||raw.length>260)return raw;var trimmed=raw.trim();if(!trimmed)return raw;var idx=raw.indexOf(trimmed);var lead=raw.slice(0,idx);var trail=raw.slice(idx+trimmed.length);if(Object.prototype.hasOwnProperty.call(EXACT,trimmed))return joinLead(lead,EXACT[trimmed],trail);var normQuote=trimmed.replace(/\u2019/g,"'");if(normQuote!==trimmed&&Object.prototype.hasOwnProperty.call(EXACT,normQuote))return joinLead(lead,EXACT[normQuote],trail);for(var i=0;i<PATS.length;i++){if(PATS[i].re.test(trimmed)){var out=trimmed.replace(PATS[i].re,PATS[i].rep);if(out!==trimmed)return joinLead(lead,out,trail);}}return raw;}function translateAttrs(el){if(!el||el.nodeType!==1||isProtected(el))return;for(var a=0;a<ATTRS.length;a++){var k=ATTRS[a];var v=el.getAttribute(k);if(!v)continue;var nv=trStr(v);if(nv!==v)el.setAttribute(k,nv);}}function translateTree(root){if(!root||busy)return;busy=true;try{if(root.nodeType===3){if(root.parentElement&&!isProtected(root.parentElement)){var nv=trStr(root.nodeValue);if(nv!==root.nodeValue)root.nodeValue=nv;}return;}if(root.nodeType!==1)return;translateAttrs(root);if(typeof root.querySelectorAll==="function"){var attrEls=root.querySelectorAll("[title],[placeholder],[aria-label]");for(var ai=0;ai<attrEls.length;ai++)translateAttrs(attrEls[ai]);}var tw=document.createTreeWalker(root,NodeFilter.SHOW_TEXT,null);var node;while((node=tw.nextNode())){if(!node.parentElement||isProtected(node.parentElement))continue;var curVal=node.nodeValue;if(!curVal||!curVal.trim())continue;var nextVal=trStr(curVal);if(nextVal!==curVal)node.nodeValue=nextVal;}}finally{busy=false;}}var queued=false;var queue=[];var fullRescan=false;function flush(){queued=false;if(fullRescan){fullRescan=false;queue.length=0;if(document.body)translateTree(document.body);return;}var items=queue.splice(0,queue.length);for(var i=0;i<items.length;i++)translateTree(items[i]);}function enqueue(n){if(!n)return;if(queue.length<48)queue.push(n);else fullRescan=true;if(!queued){queued=true;Promise.resolve().then(flush);}}function boot(){if(document.title){var nt=trStr(document.title);if(nt!==document.title)document.title=nt;}if(document.body)translateTree(document.body);if(typeof MutationObserver==="undefined"||!document.documentElement)return;var obs=new MutationObserver(function(muts){if(busy)return;for(var i=0;i<muts.length;i++){var m=muts[i];if(m.type==="characterData"&&m.target){enqueue(m.target);}else if(m.type==="attributes"&&m.target){translateAttrs(m.target);}else if(m.addedNodes&&m.addedNodes.length){for(var j=0;j<m.addedNodes.length;j++)enqueue(m.addedNodes[j]);}}});obs.observe(document.documentElement,{childList:true,subtree:true,characterData:true,attributes:true,attributeFilter:ATTRS});}if(document.readyState==="loading"){document.addEventListener("DOMContentLoaded",boot,{once:true});}else{boot();}})();</script>`
