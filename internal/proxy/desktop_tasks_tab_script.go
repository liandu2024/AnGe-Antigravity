package proxy

import (
	"encoding/json"
	"strings"

	"antigravity-mobile/internal/i18n"
)

// desktopTasksTabStrings 定义桌面端侧边栏「任务 | 已完成 | 项目」三页签、任务视图、会话上下文信息条与 AnGe-Gravity 设置页的四语言词条。
type desktopTasksTabStrings struct {
	TabTasks                  string            `json:"tabTasks"`
	TabCompleted              string            `json:"tabCompleted"`
	TabProjects               string            `json:"tabProjects"`
	ExpandAllProjects         string            `json:"expandAllProjects"`
	CollapseAllProjects       string            `json:"collapseAllProjects"`
	SecInProgress             string            `json:"secInProgress"`
	SecCompleted              string            `json:"secCompleted"`
	BadgeWaiting              string            `json:"badgeWaiting"`
	EmptyText                 string            `json:"emptyText"`
	EmptyCompletedText        string            `json:"emptyCompletedText"`
	LoadingText               string            `json:"loadingText"`
	ErrorText                 string            `json:"errorText"`
	Untitled                  string            `json:"untitled"`
	JustNow                   string            `json:"justNow"`
	MinAgo                    string            `json:"minAgo"`
	HourAgo                   string            `json:"hourAgo"`
	DayAgo                    string            `json:"dayAgo"`
	TabsAria                  string            `json:"tabsAria"`
	MoveTo                    string            `json:"moveTo"`
	MoveOut                   string            `json:"moveOut"`
	NewProject                string            `json:"newProject"`
	SearchProjectsPlaceholder string            `json:"searchProjectsPlaceholder"`
	NoMatchingProjects        string            `json:"noMatchingProjects"`
	MoveNoProjects            string            `json:"moveNoProjects"`
	MoveLoading               string            `json:"moveLoading"`
	MoveFailed                string            `json:"moveFailed"`
	CtxThisComputer           string            `json:"ctxThisComputer"`
	CtxNoProject              string            `json:"ctxNoProject"`
	CtxConnected              string            `json:"ctxConnected"`
	CtxDisconnected           string            `json:"ctxDisconnected"`
	CtxCopyPath               string            `json:"ctxCopyPath"`
	CtxCopied                 string            `json:"ctxCopied"`
	CtxNoPath                 string            `json:"ctxNoPath"`
	CtxBranchLoading          string            `json:"ctxBranchLoading"`
	CtxNoBranches             string            `json:"ctxNoBranches"`
	CtxBranchSwitching        string            `json:"ctxBranchSwitching"`
	CtxBranchSwitchFailed     string            `json:"ctxBranchSwitchFailed"`
	AngeSubtitle              string            `json:"angeSubtitle"`
	AngeSecTasks              string            `json:"angeSecTasks"`
	AngeDismissTitle          string            `json:"angeDismissTitle"`
	AngeDismissDesc           string            `json:"angeDismissDesc"`
	AngeDismissOpt0           string            `json:"angeDismissOpt0"`
	AngeDismissOpt5           string            `json:"angeDismissOpt5"`
	AngeDismissOpt15          string            `json:"angeDismissOpt15"`
	AngeDismissOpt30          string            `json:"angeDismissOpt30"`
	AngeDismissOpt60          string            `json:"angeDismissOpt60"`
	AngeDismissOpt120         string            `json:"angeDismissOpt120"`
	AngeDismissOpt1440        string            `json:"angeDismissOpt1440"`
	AngeDismissOptNever       string            `json:"angeDismissOptNever"`
	AngeDismissCustomMin      string            `json:"angeDismissCustomMin"`
	AngeSecRadius             string            `json:"angeSecRadius"`
	AngeRadiusTitle           string            `json:"angeRadiusTitle"`
	AngeRadiusDesc            string            `json:"angeRadiusDesc"`
	AngeRadiusCompact         string            `json:"angeRadiusCompact"`
	AngeRadiusStandard        string            `json:"angeRadiusStandard"`
	AngeRadiusLarge           string            `json:"angeRadiusLarge"`
	AngeRadiusReset           string            `json:"angeRadiusReset"`
	AngeRadiusSummary         string            `json:"angeRadiusSummary"`
	AngeRadiusPreviewBtn      string            `json:"angeRadiusPreviewBtn"`
	AngeRadiusDecAria         string            `json:"angeRadiusDecAria"`
	AngeRadiusIncAria         string            `json:"angeRadiusIncAria"`
	AngeRadiusInputAria       string            `json:"angeRadiusInputAria"`
	SettingsSearchPlaceholder string            `json:"settingsSearchPlaceholder"`
	SettingsNavMap            map[string]string `json:"settingsNavMap"`
}

// desktopTasksTabI18N 按规范化后的语言代码返回桌面端侧栏任务视图与上下文信息条词条（zh / zh-Hant / en / ja）。
func desktopTasksTabI18N(lang string) desktopTasksTabStrings {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return desktopTasksTabStrings{
			TabTasks:                  "任务",
			TabCompleted:              "已完成",
			TabProjects:               "项目",
			ExpandAllProjects:         "展开全部项目",
			CollapseAllProjects:       "折叠全部项目",
			SecInProgress:             "进行中",
			SecCompleted:              "已完成",
			BadgeWaiting:              "待审批",
			EmptyText:                 "暂无进行中或未查看的已完成任务",
			EmptyCompletedText:        "暂无已完成的任务",
			LoadingText:               "正在加载任务...",
			ErrorText:                 "任务加载失败，点击重试",
			Untitled:                  "未命名会话",
			JustNow:                   "刚刚",
			MinAgo:                    "{n} 分钟前",
			HourAgo:                   "{n} 小时前",
			DayAgo:                    "{n} 天前",
			TabsAria:                  "任务、已完成与项目切换",
			MoveTo:                    "移动到",
			MoveOut:                   "移出项目（所有会话）",
			NewProject:                "新建项目",
			SearchProjectsPlaceholder: "搜索工程项目",
			NoMatchingProjects:        "无匹配工程项目",
			MoveNoProjects:            "暂无可用项目",
			MoveLoading:               "正在加载项目...",
			MoveFailed:                "移动失败，请重试",
			CtxThisComputer:           "本机",
			CtxNoProject:              "无项目",
			CtxConnected:              "已连接",
			CtxDisconnected:           "未连接",
			CtxCopyPath:               "复制路径",
			CtxCopied:                 "已复制",
			CtxNoPath:                 "未关联本地目录",
			CtxBranchLoading:          "正在加载分支...",
			CtxNoBranches:             "暂无可用分支",
			CtxBranchSwitching:        "正在切换分支...",
			CtxBranchSwitchFailed:     "切换分支失败",
			AngeSubtitle:              "跨端同步任务列表与全局圆角偏好，修改后将在 PC、移动端与客户端实时生效。",
			AngeSecTasks:              "任务列表",
			AngeDismissTitle:          "已完成任务点击后保留时间",
			AngeDismissDesc:           "点击查看已完成任务后保留在列表中的时长，到期后自动移出；默认 30 分钟。",
			AngeDismissOpt0:           "立即消失 (0)",
			AngeDismissOpt5:           "5 分钟",
			AngeDismissOpt15:          "15 分钟",
			AngeDismissOpt30:          "30 分钟（默认）",
			AngeDismissOpt60:          "1 小时",
			AngeDismissOpt120:         "2 小时",
			AngeDismissOpt1440:        "24 小时",
			AngeDismissOptNever:       "不自动消失",
			AngeDismissCustomMin:      "{n} 分钟",
			AngeSecRadius:             "全局圆角",
			AngeRadiusTitle:           "全局圆角",
			AngeRadiusDesc:            "统一调节全端卡片、输入框与控件圆角，修改后将在 PC、移动端与客户端同步生效；默认 18px。",
			AngeRadiusCompact:         "紧凑 12px",
			AngeRadiusStandard:        "标准 18px",
			AngeRadiusLarge:           "大圆角 24px",
			AngeRadiusReset:           "恢复默认",
			AngeRadiusSummary:         "控件 {field}px · 卡片 {card}px · 面板 {panel}px",
			AngeRadiusPreviewBtn:      "控件",
			AngeRadiusDecAria:         "减小圆角",
			AngeRadiusIncAria:         "增大圆角",
			AngeRadiusInputAria:       "圆角像素值",
			SettingsSearchPlaceholder: "搜索设置",
			SettingsNavMap: map[string]string{
				"General":       "常规",
				"Appearance":    "外观",
				"Shortcuts":     "快捷键",
				"Notifications": "通知",
				"Models":        "模型",
				"Browser":       "浏览器",
				"Projects":      "项目",
				"Account":       "账号",
				"Agent":         "智能体",
				"Editor":        "编辑器",
				"Terminal":      "终端",
				"Privacy":       "隐私",
				"Advanced":      "高级",
				"Developer":     "开发者",
				"Labs":          "实验室",
				"About":         "关于",
				"App":           "应用",
				"Workspace":     "工作区",
			},
		}
	case i18n.LangZhHant:
		return desktopTasksTabStrings{
			TabTasks:                  "任務",
			TabCompleted:              "已完成",
			TabProjects:               "專案",
			ExpandAllProjects:         "展開全部專案",
			CollapseAllProjects:       "摺疊全部專案",
			SecInProgress:             "進行中",
			SecCompleted:              "已完成",
			BadgeWaiting:              "待審批",
			EmptyText:                 "暫無進行中或未檢視的已完成任務",
			EmptyCompletedText:        "暫無已完成的任務",
			LoadingText:               "正在載入任務...",
			ErrorText:                 "任務載入失敗，點擊重試",
			Untitled:                  "未命名對話",
			JustNow:                   "剛剛",
			MinAgo:                    "{n} 分鐘前",
			HourAgo:                   "{n} 小時前",
			DayAgo:                    "{n} 天前",
			TabsAria:                  "任務、已完成與專案切換",
			MoveTo:                    "移動到",
			MoveOut:                   "移出專案（所有對話）",
			NewProject:                "新建專案",
			SearchProjectsPlaceholder: "搜尋工程專案",
			NoMatchingProjects:        "無符合的工程專案",
			MoveNoProjects:            "暫無可用專案",
			MoveLoading:               "正在載入專案...",
			MoveFailed:                "移動失敗，請重試",
			CtxThisComputer:           "這部電腦",
			CtxNoProject:              "無專案",
			CtxConnected:              "已連線",
			CtxDisconnected:           "未連線",
			CtxCopyPath:               "複製路徑",
			CtxCopied:                 "已複製",
			CtxNoPath:                 "未關聯本機目錄",
			CtxBranchLoading:          "正在載入分支...",
			CtxNoBranches:             "暫無可用分支",
			CtxBranchSwitching:        "正在切換分支...",
			CtxBranchSwitchFailed:     "切換分支失敗",
			AngeSubtitle:              "跨端同步任務列表與全域圓角偏好，修改後將在 PC、行動端與用戶端即時生效。",
			AngeSecTasks:              "任務列表",
			AngeDismissTitle:          "已完成任務點擊後保留時間",
			AngeDismissDesc:           "點擊檢視已完成任務後保留在列表中的時長，到期後自動移出；預設 30 分鐘。",
			AngeDismissOpt0:           "立即消失 (0)",
			AngeDismissOpt5:           "5 分鐘",
			AngeDismissOpt15:          "15 分鐘",
			AngeDismissOpt30:          "30 分鐘（預設）",
			AngeDismissOpt60:          "1 小時",
			AngeDismissOpt120:         "2 小時",
			AngeDismissOpt1440:        "24 小時",
			AngeDismissOptNever:       "不自動消失",
			AngeDismissCustomMin:      "{n} 分鐘",
			AngeSecRadius:             "全域圓角",
			AngeRadiusTitle:           "全域圓角",
			AngeRadiusDesc:            "統一調節全端卡片、輸入框與控制項圓角，修改後將在 PC、行動端與用戶端同步生效；預設 18px。",
			AngeRadiusCompact:         "緊湊 12px",
			AngeRadiusStandard:        "標準 18px",
			AngeRadiusLarge:           "大圓角 24px",
			AngeRadiusReset:           "恢復預設",
			AngeRadiusSummary:         "控制項 {field}px · 卡片 {card}px · 面板 {panel}px",
			AngeRadiusPreviewBtn:      "控制項",
			AngeRadiusDecAria:         "減小圓角",
			AngeRadiusIncAria:         "增大圓角",
			AngeRadiusInputAria:       "圓角像素值",
			SettingsSearchPlaceholder: "搜尋設定",
			SettingsNavMap: map[string]string{
				"General":       "常規",
				"Appearance":    "外觀",
				"Shortcuts":     "快速鍵",
				"Notifications": "通知",
				"Models":        "模型",
				"Browser":       "瀏覽器",
				"Projects":      "專案",
				"Account":       "帳號",
				"Agent":         "智能體",
				"Editor":        "編輯器",
				"Terminal":      "終端機",
				"Privacy":       "隱私權",
				"Advanced":      "進階",
				"Developer":     "開發者",
				"Labs":          "實驗室",
				"About":         "關於",
				"App":           "應用程式",
				"Workspace":     "工作區",
			},
		}
	case i18n.LangJa:
		return desktopTasksTabStrings{
			TabTasks:                  "タスク",
			TabCompleted:              "完了",
			TabProjects:               "プロジェクト",
			ExpandAllProjects:         "すべてのプロジェクトを展開",
			CollapseAllProjects:       "すべてのプロジェクトを折りたたむ",
			SecInProgress:             "進行中",
			SecCompleted:              "完了",
			BadgeWaiting:              "承認待ち",
			EmptyText:                 "進行中または未読の完了タスクはありません",
			EmptyCompletedText:        "完了したタスクはありません",
			LoadingText:               "タスクを読み込み中...",
			ErrorText:                 "タスクの読み込みに失敗しました。再試行",
			Untitled:                  "無題の会話",
			JustNow:                   "たった今",
			MinAgo:                    "{n}分前",
			HourAgo:                   "{n}時間前",
			DayAgo:                    "{n}日前",
			TabsAria:                  "タスク・完了・プロジェクトの切り替え",
			MoveTo:                    "移動先",
			MoveOut:                   "プロジェクトから移動（すべての会話）",
			NewProject:                "新規プロジェクト",
			SearchProjectsPlaceholder: "プロジェクトを検索",
			NoMatchingProjects:        "一致するプロジェクトがありません",
			MoveNoProjects:            "利用可能なプロジェクトがありません",
			MoveLoading:               "プロジェクトを読み込み中...",
			MoveFailed:                "移動に失敗しました。再試行してください",
			CtxThisComputer:           "このPC",
			CtxNoProject:              "プロジェクトなし",
			CtxConnected:              "接続済み",
			CtxDisconnected:           "未接続",
			CtxCopyPath:               "パスをコピー",
			CtxCopied:                 "コピーしました",
			CtxNoPath:                 "ローカルフォルダ未設定",
			CtxBranchLoading:          "ブランチを読み込み中...",
			CtxNoBranches:             "利用可能なブランチがありません",
			CtxBranchSwitching:        "ブランチを切り替え中...",
			CtxBranchSwitchFailed:     "ブランチの切り替えに失敗しました",
			AngeSubtitle:              "タスク一覧と全体の角丸設定をデバイス間で同期します。変更は PC・モバイル・クライアントに即時反映されます。",
			AngeSecTasks:              "タスク一覧",
			AngeDismissTitle:          "完了タスクのクリック後保持時間",
			AngeDismissDesc:           "完了タスクを確認した後に一覧へ残す時間です。期限が過ぎると自動で非表示になります（既定: 30 分）。",
			AngeDismissOpt0:           "すぐに非表示 (0)",
			AngeDismissOpt5:           "5 分",
			AngeDismissOpt15:          "15 分",
			AngeDismissOpt30:          "30 分（既定）",
			AngeDismissOpt60:          "1 時間",
			AngeDismissOpt120:         "2 時間",
			AngeDismissOpt1440:        "24 時間",
			AngeDismissOptNever:       "自動で非表示にしない",
			AngeDismissCustomMin:      "{n} 分",
			AngeSecRadius:             "全体の角丸",
			AngeRadiusTitle:           "全体の角丸",
			AngeRadiusDesc:            "カード・入力欄・コントロールの角丸を全デバイスで統一調整します。既定値は 18px です。",
			AngeRadiusCompact:         "コンパクト 12px",
			AngeRadiusStandard:        "標準 18px",
			AngeRadiusLarge:           "ゆったり 24px",
			AngeRadiusReset:           "既定に戻す",
			AngeRadiusSummary:         "コントロール {field}px · カード {card}px · パネル {panel}px",
			AngeRadiusPreviewBtn:      "ボタン",
			AngeRadiusDecAria:         "角丸を小さくする",
			AngeRadiusIncAria:         "角丸を大きくする",
			AngeRadiusInputAria:       "角丸サイズ（px）",
			SettingsSearchPlaceholder: "設定を検索",
			SettingsNavMap: map[string]string{
				"General":       "一般",
				"Appearance":    "外観",
				"Shortcuts":     "ショートカット",
				"Notifications": "通知",
				"Models":        "モデル",
				"Browser":       "ブラウザ",
				"Projects":      "プロジェクト",
				"Account":       "アカウント",
				"Agent":         "エージェント",
				"Editor":        "エディター",
				"Terminal":      "ターミナル",
				"Privacy":       "プライバシー",
				"Advanced":      "詳細設定",
				"Developer":     "開発者",
				"Labs":          "ラボ",
				"About":         "情報",
				"App":           "アプリ",
				"Workspace":     "ワークスペース",
			},
		}
	default:
		return desktopTasksTabStrings{
			TabTasks:                  "Tasks",
			TabCompleted:              "Completed",
			TabProjects:               "Projects",
			ExpandAllProjects:         "Expand all projects",
			CollapseAllProjects:       "Collapse all projects",
			SecInProgress:             "In Progress",
			SecCompleted:              "Completed",
			BadgeWaiting:              "Needs approval",
			EmptyText:                 "No active or unread completed tasks",
			EmptyCompletedText:        "No completed tasks",
			LoadingText:               "Loading tasks...",
			ErrorText:                 "Failed to load tasks, click to retry",
			Untitled:                  "Untitled",
			JustNow:                   "Just now",
			MinAgo:                    "{n}m ago",
			HourAgo:                   "{n}h ago",
			DayAgo:                    "{n}d ago",
			TabsAria:                  "Switch between tasks, completed, and projects",
			MoveTo:                    "Move to",
			MoveOut:                   "Remove from project (All Conversations)",
			NewProject:                "New Project",
			SearchProjectsPlaceholder: "Search Projects",
			NoMatchingProjects:        "No matching projects",
			MoveNoProjects:            "No projects available",
			MoveLoading:               "Loading projects...",
			MoveFailed:                "Failed to move, please retry",
			CtxThisComputer:           "This Computer",
			CtxNoProject:              "No Project",
			CtxConnected:              "Connected",
			CtxDisconnected:           "Disconnected",
			CtxCopyPath:               "Copy path",
			CtxCopied:                 "Copied",
			CtxNoPath:                 "No local folder",
			CtxBranchLoading:          "Loading branches...",
			CtxNoBranches:             "No branches available",
			CtxBranchSwitching:        "Switching branch...",
			CtxBranchSwitchFailed:     "Failed to switch branch",
			AngeSubtitle:              "Sync task retention and global corner radius preferences across Desktop, Mobile, and native clients in real time.",
			AngeSecTasks:              "Task List",
			AngeDismissTitle:          "Completed task retention after viewing",
			AngeDismissDesc:           "How long a viewed completed task stays in Completed before auto-dismissing. Default is 30 minutes.",
			AngeDismissOpt0:           "Dismiss immediately (0)",
			AngeDismissOpt5:           "5 minutes",
			AngeDismissOpt15:          "15 minutes",
			AngeDismissOpt30:          "30 minutes (Default)",
			AngeDismissOpt60:          "1 hour",
			AngeDismissOpt120:         "2 hours",
			AngeDismissOpt1440:        "24 hours",
			AngeDismissOptNever:       "Never auto-dismiss",
			AngeDismissCustomMin:      "{n} minutes",
			AngeSecRadius:             "Global Corner Radius",
			AngeRadiusTitle:           "Global corner radius",
			AngeRadiusDesc:            "Unify corner radius for cards, inputs, and controls across Desktop, Mobile, and native clients. Default is 18px.",
			AngeRadiusCompact:         "Compact 12px",
			AngeRadiusStandard:        "Standard 18px",
			AngeRadiusLarge:           "Large 24px",
			AngeRadiusReset:           "Reset default",
			AngeRadiusSummary:         "Control {field}px · Card {card}px · Panel {panel}px",
			AngeRadiusPreviewBtn:      "Button",
			AngeRadiusDecAria:         "Decrease corner radius",
			AngeRadiusIncAria:         "Increase corner radius",
			AngeRadiusInputAria:       "Corner radius in pixels",
			SettingsSearchPlaceholder: "",
			SettingsNavMap:            map[string]string{},
		}
	}
}

// desktopTasksTabJS 返回注入到桌面端工作台 index.html 的内联脚本：
// 1. 统一侧栏顶部品牌词标与页面标题为 AnGe-Gravity（不影响项目列表中名为 MultiGravity 的项目）；
// 2. 在左侧 .bg-sidebar 的「扩展与技能」下方、「Projects」标题行正上方非破坏性插入「任务 | 已完成 | 项目」三页签；
// 3. 「任务」页签展示「进行中」与「已完成（含未读与按偏好延时留存的已读项）」，「已完成」页签展示全部已完成任务（按完成时间从新到旧）；
// 4. 在桌面端会话更多/右键弹出菜单中注入 1:1 原生风格的「移动到 >」二级子菜单，支持将会话移动到任意现有项目或移出至无项目；
// 5. 在已有对话（/c/<cascadeId>）输入框 .surface-composer-card 正上方补齐与新建对话 1:1 对齐的项目信息条（主机 / 项目 / Git 分支）及浮层交互；
// 6. 在系统设置弹窗中注入 AnGe-Gravity 导航项与设置页，支持已完成任务保留时长、Open-Box 三档全局圆角实时生效及设置侧栏汉化兜底。
//
// 注意：本模板作为 Go raw string 嵌入，脚本内容严格禁止出现反引号字符与字面量关闭 script 标签。
func desktopTasksTabJS(lang string) string {
	stringsJSON, err := json.Marshal(desktopTasksTabI18N(lang))
	if err != nil {
		stringsJSON = []byte(`{"tabTasks":"Tasks","tabCompleted":"Completed","tabProjects":"Projects","expandAllProjects":"Expand all projects","collapseAllProjects":"Collapse all projects","secInProgress":"In Progress","secCompleted":"Completed","badgeWaiting":"Needs approval","emptyText":"No active or unread completed tasks","emptyCompletedText":"No completed tasks","loadingText":"Loading tasks...","errorText":"Failed to load tasks, click to retry","untitled":"Untitled","justNow":"Just now","minAgo":"{n}m ago","hourAgo":"{n}h ago","dayAgo":"{n}d ago","tabsAria":"Switch between tasks, completed, and projects","moveTo":"Move to","moveOut":"Remove from project (All Conversations)","newProject":"New Project","searchProjectsPlaceholder":"Search Projects","noMatchingProjects":"No matching projects","moveNoProjects":"No projects available","moveLoading":"Loading projects...","moveFailed":"Failed to move, please retry","ctxThisComputer":"This Computer","ctxNoProject":"No Project","ctxConnected":"Connected","ctxDisconnected":"Disconnected","ctxCopyPath":"Copy path","ctxCopied":"Copied","ctxNoPath":"No local folder","ctxBranchLoading":"Loading branches...","ctxNoBranches":"No branches available","ctxBranchSwitching":"Switching branch...","ctxBranchSwitchFailed":"Failed to switch branch"}`)
	}
	return strings.Replace(desktopTasksTabScriptTemplate, "__MGY_TASKS_I18N__", string(stringsJSON), 1)
}

const desktopTasksTabScriptTemplate = `      // Desktop Workbench Brand Wordmark Sync & Sidebar Tasks/Projects Dual-Tab View
      (() => {
        if (window.__MGY_DESKTOP_TASKS_TAB__) return;
        window.__MGY_DESKTOP_TASKS_TAB__ = true;

        // Enforce default "project" grouping, "last_updated" (newest conversation first) project sort,
        // and default-collapsed projects before upstream React mounts the sidebar list.
        try {
          if (window.localStorage) {
            if (window.localStorage.getItem("projectsGroupBy") !== "project") {
              window.localStorage.setItem("projectsGroupBy", "project");
            }
            if (window.localStorage.getItem("projectsFolderSortBy") !== "last_updated") {
              window.localStorage.setItem("projectsFolderSortBy", "last_updated");
            }
            var initExpandedMap = Object.create(null);
            try {
              var rawExp = window.localStorage.getItem("mgy_ag_expanded_projects_v1");
              if (rawExp) {
                var parsedExp = JSON.parse(rawExp);
                if (Array.isArray(parsedExp)) {
                  for (var ei = 0; ei < parsedExp.length; ei++) {
                    if (typeof parsedExp[ei] === "string" && parsedExp[ei]) initExpandedMap[parsedExp[ei]] = true;
                  }
                }
              }
            } catch (_) {}
            var initCollapsed = [];
            var initSeen = Object.create(null);
            var addInitCollapsed = function(id) {
              if (typeof id !== "string") return;
              var clean = id.trim();
              if (!clean || clean === "main-section-header" || initExpandedMap[clean] || initSeen[clean]) return;
              initSeen[clean] = true;
              initCollapsed.push(clean);
            };
            try {
              var rawOrd = window.localStorage.getItem("projectsOrder");
              if (rawOrd) {
                var parsedOrd = JSON.parse(rawOrd);
                if (Array.isArray(parsedOrd)) {
                  for (var oi = 0; oi < parsedOrd.length; oi++) addInitCollapsed(parsedOrd[oi]);
                }
              }
            } catch (_) {}
            try {
              var rawPrevCol = window.localStorage.getItem("sidebar_collapsed_sections");
              if (rawPrevCol) {
                var parsedPrevCol = JSON.parse(rawPrevCol);
                if (Array.isArray(parsedPrevCol)) {
                  for (var pci = 0; pci < parsedPrevCol.length; pci++) addInitCollapsed(parsedPrevCol[pci]);
                }
              }
            } catch (_) {}
            addInitCollapsed("outside-of-project");
            window.localStorage.setItem("sidebar_collapsed_sections", JSON.stringify(initCollapsed));
          }
        } catch (_) {}

        var BRAND_NAME = "AnGe-Gravity";
        var I18N = __MGY_TASKS_I18N__;
        var TAB_STORAGE_KEY = "mgy_desktop_sidebar_tab";
        var UI_PREFS_STORAGE_KEY = "mgy_ui_prefs_v1";
        var SEND_SHORTCUT_STORAGE_KEY = "sendMessageShortcut";
        var CLICKED_COMPLETED_STORAGE_KEY = "mgy_clicked_completed_v2";
        var DEFAULT_DISMISS_MINUTES = 30;
        var DEFAULT_CORNER_RADIUS = 18;
        var applyingRemoteSendShortcut = false;
        var RECENT_COMPLETION_WINDOW_MS = 24 * 3600 * 1000;
        var COLD_START_AUTO_VIEW_GRACE_MS = 10 * 60 * 1000;
        var SAME_COMPLETION_TOLERANCE_MS = 5000;
        var HOST_ID = "mgy-desktop-tasks-host";
        var PANEL_ID = "mgy-desktop-tasks-panel";
        var STYLE_ID = "mgy-desktop-tasks-css";
        var RADIUS_STYLE_ID = "mgy-global-radius-style";
        var NATIVE_ATTR = "data-mgy-native-projects-node";
        var MOBILE_SIDEBAR_ATTR = "data-mgy-mobile-home-sidebar";
        var MOBILE_BRAND_ID = "mgy-mobile-brand-header";
        var MOBILE_ORIG_LOGO_ATTR = "data-mgy-mobile-orig-logo";
        var AUX_SPLIT_OPEN_ATTR = "data-mgy-split-open";

        var BRAND_WORDMARK_EXACT_RE = /^(Google\s+Antigravity|Antigravity|Multigravity|multigravity|MULTIGRAVITY)(\s*\((?:SSH|WSL):[^)]*\))?$/;
        var BRAND_TITLE_SUFFIX_RE = /(\s*[-·|]\s*)(Google\s+Antigravity|Antigravity|Multigravity|multigravity|MULTIGRAVITY)(\s*\((?:SSH|WSL):[^)]*\))?$/;
        var TOP_BAR_BTN_ARIA_RE = /^(Toggle Sidebar|切换侧边栏|显示\/隐藏边栏|切換側邊欄|サイドバーを切り替え|サイドバーの切り替え|Kenar çubuğunu aç\/kapat|Search Conversations|搜索会话|搜索对话|搜尋對話|会話を検索|Sohbetlerde ara)$/i;
        var NEW_CONV_RE = /^(New Conversation|新建会话|新建对话|发起新对话|新增對話|發起新對話|新しい会話|Yeni Görüşme|Yeni sohbet|\+\s*(New Conversation|新建会话|新建对话|发起新对话|新增對話|發起新對話|新しい会話|Yeni Görüşme|Yeni sohbet))$/i;
        var AUTOMATIONS_RE = /^(Automations|自动化|自动化任务|自動化|自動化作業|自動化任務|オートメーション|Otomasyonlar)$/i;
        var EXT_RE = /^(Plugins|Customizations(\s*&\s*Skills)?|Extensions(\s*&\s*Skills)?|插件|自定义项|扩展与技能|外掛程式|自訂項目|擴充與技能|プラグイン|カスタマイズ|拡張・スキル|Eklentiler|Özelleştirmeler)$/i;
        var PROJECTS_RE = /^(Projects|Workspaces|Conversations|项目|工程项目|工作区|所有会话|对话|專案|工作區|所有對話|對話|プロジェクト|ワークスペース|会話一覧|会話|Projeler|Çalışma Alanları|Görüşmeler)(\s*\((Archived|已归档|已封存|アーカイブ済み|Arşivlendi)\))?$/i;
        var SETTINGS_RE = /^(Settings|设置|系统设置|設定|系統設定|Ayarlar)$/i;
        var NAV_BTN_SELECTOR = "button, a, [role='button']";
        var MUTATION_RPC_RE = /\/exa\.language_server_pb\.LanguageServerService\/(UpdateConversationAnnotations|SendUserCascadeMessage|CancelCascadeInvocation|DeleteCascadeTrajectory|StartCascade|HandleCascadeUserInteraction)\b/;
        var TRAJ_FETCH_RPC_RE = /\/exa\.language_server_pb\.LanguageServerService\/(GetCascadeTrajectory|GetCascadeTrajectorySteps|StreamAgentStateUpdates)\b/;

        function clampDismissMinutes(raw) {
          if (raw === undefined || raw === null || raw === "") return DEFAULT_DISMISS_MINUTES;
          var n = parseInt(String(raw), 10);
          if (isNaN(n)) return DEFAULT_DISMISS_MINUTES;
          if (n < -1) return -1;
          if (n > 1440) return 1440;
          return n;
        }

        function clampCornerRadius(raw) {
          if (raw === undefined || raw === null || raw === "") return DEFAULT_CORNER_RADIUS;
          var n = Math.round(Number(raw));
          if (isNaN(n) || !isFinite(n)) return DEFAULT_CORNER_RADIUS;
          if (n < 0) return 0;
          if (n > 32) return 32;
          return n;
        }

        function normalizeSendMessageShortcut(raw) {
          if (typeof raw !== "string") return "";
          var v = raw.trim().toLowerCase();
          if (v === "modenter") return "modEnter";
          if (v === "enter") return "enter";
          return "";
        }

        function readNativeSendShortcut() {
          try {
            return normalizeSendMessageShortcut(localStorage.getItem(SEND_SHORTCUT_STORAGE_KEY));
          } catch (_) {
            return "";
          }
        }

        function normalizeConversationWidth(raw) {
          if (typeof raw !== "string") return "";
          var v = raw.trim().toLowerCase();
          if (v === "40rem" || v === "2" || v === "compact") return "40rem";
          if (v === "48rem" || v === "1" || v === "standard" || v === "default") return "48rem";
          if (v === "60rem" || v === "3" || v === "wide") return "60rem";
          if (v === "100%" || v === "4" || v === "full") return "100%";
          return "";
        }

        function readNativeConversationWidth() {
          try {
            if (typeof document !== "undefined" && document && document.documentElement) {
              var inlineVal = document.documentElement.style && typeof document.documentElement.style.getPropertyValue === "function"
                ? normalizeConversationWidth(document.documentElement.style.getPropertyValue("--max-conversation-width"))
                : "";
              if (inlineVal) return inlineVal;
              if (typeof window !== "undefined" && typeof window.getComputedStyle === "function") {
                var csVal = normalizeConversationWidth(window.getComputedStyle(document.documentElement).getPropertyValue("--max-conversation-width"));
                if (csVal) return csVal;
              }
              if (typeof document.querySelectorAll === "function") {
                var styles = document.querySelectorAll("style");
                for (var i = styles.length - 1; i >= 0; i--) {
                  var txt = String((styles[i] && styles[i].textContent) || "");
                  var m = /--max-conversation-width\s*:\s*([^;}\s]+)/i.exec(txt);
                  if (m && m[1]) {
                    var parsed = normalizeConversationWidth(m[1]);
                    if (parsed) return parsed;
                  }
                }
              }
            }
          } catch (_) {}
          return "";
        }

        function computeCornerRadiusTiers(raw) {
          var r = clampCornerRadius(raw);
          if (r === 0) {
            return { base: 0, field: 0, card: 0, panel: 0, shell: 0, micro: 0 };
          }
          var panel = r + 3;
          var shell = Math.min(42, panel + Math.min(9, Math.max(4, Math.round(r * 0.45))));
          return {
            base: r,
            field: r,
            card: r + 1,
            panel: panel,
            shell: shell,
            micro: Math.min(8, Math.max(4, Math.round(r * 0.45)))
          };
        }

        function loadLocalUIPrefs() {
          var def = {
            version: 1,
            completedTaskDismissMinutes: DEFAULT_DISMISS_MINUTES,
            globalCornerRadius: DEFAULT_CORNER_RADIUS,
            sendMessageShortcut: "",
            conversationWidth: "",
            updatedAt: 0
          };
          try {
            var raw = localStorage.getItem(UI_PREFS_STORAGE_KEY);
            if (!raw) return def;
            var parsed = JSON.parse(raw);
            if (!parsed || typeof parsed !== "object") return def;
            return {
              version: 1,
              completedTaskDismissMinutes: typeof parsed.completedTaskDismissMinutes === "number"
                ? clampDismissMinutes(parsed.completedTaskDismissMinutes)
                : DEFAULT_DISMISS_MINUTES,
              globalCornerRadius: typeof parsed.globalCornerRadius === "number"
                ? clampCornerRadius(parsed.globalCornerRadius)
                : DEFAULT_CORNER_RADIUS,
              sendMessageShortcut: normalizeSendMessageShortcut(parsed.sendMessageShortcut),
              conversationWidth: normalizeConversationWidth(parsed.conversationWidth),
              updatedAt: typeof parsed.updatedAt === "number" && isFinite(parsed.updatedAt) && parsed.updatedAt > 0
                ? parsed.updatedAt
                : 0
            };
          } catch (_) {
            return def;
          }
        }

        function saveLocalUIPrefs(prefs) {
          try {
            var out = {
              version: 1,
              completedTaskDismissMinutes: clampDismissMinutes(prefs.completedTaskDismissMinutes),
              globalCornerRadius: clampCornerRadius(prefs.globalCornerRadius),
              updatedAt: Number(prefs.updatedAt || 0)
            };
            var shortcut = normalizeSendMessageShortcut(prefs.sendMessageShortcut);
            if (shortcut) out.sendMessageShortcut = shortcut;
            var cWidth = normalizeConversationWidth(prefs.conversationWidth);
            if (cWidth) out.conversationWidth = cWidth;
            localStorage.setItem(UI_PREFS_STORAGE_KEY, JSON.stringify(out));
          } catch (_) {}
        }

        function normalizeClickedEntry(raw) {
          if (typeof raw === "number") {
            return (isFinite(raw) && raw > 0) ? { clickedAt: raw, completedMs: 0 } : null;
          }
          if (raw && typeof raw === "object") {
            var cAt = Number(raw.clickedAt || 0);
            var compMs = Number(raw.completedMs || 0);
            if (isFinite(cAt) && cAt > 0) {
              return { clickedAt: cAt, completedMs: (isFinite(compMs) && compMs > 0) ? compMs : 0 };
            }
          }
          return null;
        }

        function loadClickedCompletedMap() {
          var out = Object.create(null);
          try {
            var raw = localStorage.getItem(CLICKED_COMPLETED_STORAGE_KEY);
            if (!raw) return out;
            var parsed = JSON.parse(raw);
            if (!parsed || typeof parsed !== "object") return out;
            var keys = Object.keys(parsed);
            for (var i = 0; i < keys.length; i++) {
              var entry = normalizeClickedEntry(parsed[keys[i]]);
              if (entry) {
                out[keys[i]] = entry;
              }
            }
          } catch (_) {}
          return out;
        }

        function saveClickedCompletedMap(mapObj) {
          try {
            var keys = Object.keys(mapObj || {});
            if (keys.length > 200) {
              keys.sort(function(a, b) {
                var ea = normalizeClickedEntry(mapObj[a]);
                var eb = normalizeClickedEntry(mapObj[b]);
                return ((eb ? eb.clickedAt : 0) - (ea ? ea.clickedAt : 0));
              });
              var trimmed = Object.create(null);
              for (var i = 0; i < 200; i++) trimmed[keys[i]] = mapObj[keys[i]];
              mapObj = trimmed;
            }
            localStorage.setItem(CLICKED_COMPLETED_STORAGE_KEY, JSON.stringify(mapObj));
          } catch (_) {}
        }

        function getLockedClickAtForTurn(id, completionRefMs) {
          var entry = normalizeClickedEntry(state.locallyClickedCompletedAt[id]);
          if (!entry) return 0;
          if (completionRefMs > 0) {
            if (entry.completedMs > 0) {
              if (Math.abs(entry.completedMs - completionRefMs) > SAME_COMPLETION_TOLERANCE_MS) {
                return 0;
              }
            } else if (entry.clickedAt + SAME_COMPLETION_TOLERANCE_MS < completionRefMs) {
              return 0;
            }
          }
          return entry.clickedAt;
        }

        function recordCompletedClickOnce(id, completionRefMs) {
          var existing = getLockedClickAtForTurn(id, completionRefMs);
          if (existing > 0) {
            return existing;
          }
          var now = Date.now();
          state.locallyClickedCompletedAt[id] = {
            clickedAt: now,
            completedMs: completionRefMs > 0 ? completionRefMs : 0
          };
          saveClickedCompletedMap(state.locallyClickedCompletedAt);
          return now;
        }

        function setRootCssVar(name, value) {
          var root = document.documentElement;
          if (!root || !root.style) return;
          try {
            if (typeof root.style.setProperty === "function") {
              root.style.setProperty(name, value);
            } else {
              root.style[name] = value;
            }
          } catch (_) {}
        }

        function ensureGlobalRadiusStyle() {
          if (document.getElementById(RADIUS_STYLE_ID)) return;
          var target = document.head || document.documentElement;
          if (!target) return;
          var style = document.createElement("style");
          style.id = RADIUS_STYLE_ID;
          style.textContent = [
            "/* AnGe-Gravity Open-Box 3-Tier Global Corner Radius */",
            "html, body, body[data-agy-theme] {",
            "  --radius-xs: var(--agy-radius-micro, 8px);",
            "  --radius-sm: var(--agy-radius-micro, 8px);",
            "  --radius-md: var(--agy-radius-field, 18px);",
            "  --radius: var(--agy-radius-field, 18px);",
            "  --radius-lg: var(--agy-radius-card, 19px);",
            "  --radius-xl: var(--agy-radius-card, 19px);",
            "  --radius-2xl: var(--agy-radius-panel, 21px);",
            "  --radius-3xl: var(--agy-radius-panel, 21px);",
            "  --sdk-border-radius-xs: var(--agy-radius-micro, 8px);",
            "  --sdk-border-radius-sm: var(--agy-radius-micro, 8px);",
            "  --sdk-border-radius-md: var(--agy-radius-field, 18px);",
            "  --sdk-action-button-border-radius: var(--agy-radius-field, 18px);",
            "  --sdk-nav-button-border-radius: var(--agy-radius-field, 18px);",
            "  --sdk-border-radius-lg: var(--agy-radius-card, 19px);",
            "  --sdk-border-radius-xl: var(--agy-radius-card, 19px);",
            "  --sdk-comment-border-radius: var(--agy-radius-card, 19px);",
            "  --sdk-toolbar-border-radius: var(--agy-radius-card, 19px);",
            "  --sdk-sidebar-border-radius: var(--agy-radius-card, 19px);",
            "}",
            ".rounded-xs:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']):not(input[type='radio']),",
            ".rounded-sm:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']):not(input[type='radio']),",
            ".rounded-\\[4px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            ".rounded-\\[3px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            ".rounded-\\[2px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            ".rounded-\\[1px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            "[class*='rounded-[4px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            "[class*='rounded-[3px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            "[class*='rounded-[2px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            "[class*='rounded-[1px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='radio']),",
            "code:not(.rounded-full):not([class*='rounded-full']),",
            "kbd:not(.rounded-full):not([class*='rounded-full']),",
            "input[type='checkbox']:not(.rounded-full),",
            "[role='checkbox']:not(.rounded-full) {",
            "  border-radius: var(--agy-radius-micro, 8px) !important;",
            "}",
            ".rounded:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='checkbox']):not([role='radio']):not(input[type='checkbox']):not(input[type='radio']),",
            ".rounded-md:not(.rounded-full):not([class*='rounded-full']):not([role='switch']):not([role='checkbox']):not([role='radio']):not(input[type='checkbox']):not(input[type='radio']),",
            ".rounded-\\[7px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[6px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[8px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[7px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[6px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[data-testid='step-plan-chip']:not(.rounded-full),",
            "[data-testid='settings-sidebar'] button[data-testid^='settings-nav-item-']:not(.rounded-full),",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='sidebar-navigation-items'] a:not(.rounded-full),",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='sidebar-navigation-items'] button:not(.rounded-full),",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar']:not(.rounded-full),",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'] > a:not(.rounded-full),",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header']:not(.rounded-full),",
            ".bg-sidebar [data-testid='sidebar-navigation-items'] a:not(.rounded-full),",
            ".bg-sidebar [data-testid='sidebar-navigation-items'] button:not(.rounded-full),",
            ".bg-sidebar [data-testid='conversation-row-sidebar']:not(.rounded-full),",
            ".bg-sidebar [data-testid='conversation-row-sidebar'] > a:not(.rounded-full),",
            ".bg-sidebar button[data-testid='project-header']:not(.rounded-full),",
            "#" + PANEL_ID + " .mgy-task-row,",
            ".agy-overlay-item:not(.rounded-full),",
            "[role='menuitem']:not(.rounded-full),",
            "[role='option']:not(.rounded-full),",
            "#mgy-desktop-lang-select,",
            "#mgy-desktop-quota-refresh,",
            "#mgy-desktop-cockpit-btn,",
            "#mgy-composer-ctx-btn,",
            "#mgy-main-fullscreen-btn,",
            ".mgy-tb-btn,",
            "#mgy-global-tooltip,",
            "[role='tooltip'],",
            "#mgy-ctx-popover .mgy-ctx-tag,",
            "#mgy-ctx-popover .mgy-ctx-step-btn,",
            "#mgy-ctx-popover .mgy-ctx-compact-btn,",
            "#mgy-ctx-popover .mgy-ctx-cache-btn,",
            "#mgy-ctx-popover .mgy-v240-badge,",
            "#mgy-ctx-popover .mgy-switch,",
            "#mgy-ctx-popover .mgy-sc-close-btn,",
            "#mgy-outline-popover .mgy-ol-filter-input,",
            "#mgy-outline-popover .mgy-turn-item,",
            "#mgy-outline-popover .mgy-ghost-sm,",
            "#mgy-next-prompt-bar .mgy-sug-chip,",
            "#mgy-drafts-inbox-btn,",
            "#mgy-drafts-popover .mgy-dr-btn,",
            "#mgy-drafts-popover .mgy-dr-icon-btn,",
            "#mgy-drafts-popover .mgy-dr-pill,",
            "#mgy-drafts-popover .mgy-dr-mini-file,",
            "#mgy-draft-attachments-bar .mgy-dr-att-img-chip,",
            "#mgy-draft-attachments-bar .mgy-dr-att-file-chip,",
            "#mgy-draft-conflict-bar .mgy-dr-btn,",
            "#mgy-account-reload-toast,",
            "#mgy-pt-modal .mgy-sc-btn,",
            "#mgy-pt-modal .mgy-sc-select-trigger,",
            "#mgy-sc-select-popover .mgy-sc-select-option,",
            "#mgy-pt-modal .mgy-sc-close-btn,",
            "#mgy-pt-modal .mgy-sc-brand-badge,",
            "#mgy-pt-modal .mgy-sc-seg,",
            "#mgy-pt-modal .mgy-sc-skin-chip,",
            "#mgy-pt-modal .mgy-sc-scope,",
            "#mgy-pt-modal .mgy-sc-sync-pill,",
            "#mgy-pt-modal .mgy-ai-input,",
            "#mgy-pt-modal .mgy-ai-btn,",
            "#mgy-pt-modal .mgy-ai-chip,",
            "#mgy-pt-modal .mgy-ai-badge,",
            "#mgy-pt-modal .mgy-v240-seg-group,",
            "#mgy-pt-modal .mgy-v240-input,",
            "#mgy-pt-modal .mgy-v240-textarea,",
            "#mgy-pt-modal .mgy-v240-badge:not(.micro),",
            "#mgy-desktop-lang-popover .mgy-lang-option,",
            "#mgy-ange-dismiss-popover .mgy-ange-select-option,",
            "#mgy-ange-settings-panel .mgy-ange-select-trigger,",
            "#mgy-ange-settings-panel .mgy-ange-seg-group,",
            "#mgy-ange-settings-panel .mgy-ange-stepper,",
            "#mgy-ange-settings-panel .mgy-ange-reset-btn,",
            "/* All interactive buttons, inputs, chips & switches align with global corner radius (never hardcoded rounded-full) */",
            "button.rounded-full:not([role='radio']),",
            "button[class*='rounded-full']:not([role='radio']),",
            "a.rounded-full,",
            "a[class*='rounded-full'],",
            "input.rounded-full:not([type='radio']):not([type='range']),",
            "select.rounded-full,",
            "[role='button'].rounded-full,",
            "[role='button'][class*='rounded-full'],",
            "[role='tab'].rounded-full,",
            "[role='menuitem'].rounded-full,",
            "[role='option'].rounded-full,",
            "[role='switch'],",
            "[role='switch'].rounded-full,",
            "[data-testid='voice-live-pill'],",
            "[data-testid='input-cancel-button'],",
            "[data-testid*='pill'].rounded-full,",
            "[data-testid*='chip'].rounded-full,",
            "[data-testid*='badge'].rounded-full,",
            "[data-testid*='button'].rounded-full,",
            "[data-testid*='trigger'].rounded-full,",
            ".rounded-full:has(> button),",
            ".rounded-full:has(> a),",
            ".rounded-full:has(> input:not([type='radio'])),",
            ".surface-composer .rounded-full:not([role='radio']),",
            "button.agy-button,",
            "button.agy-send-button,",
            "[data-testid='send-button'],",
            ".surface-composer button,",
            "[data-testid='input-box-bottom-toolbar'] button,",
            "#mgy-drafts-inbox-btn .mgy-dr-badge,",
            "#mgy-drafts-popover .mgy-dr-badge,",
            "#mgy-draft-attachments-bar .mgy-dr-att-img-rm,",
            "#mgy-pt-modal .mgy-switch,",
            "#mgy-ai-modal .mgy-ai-switch {",
            "  border-radius: var(--agy-radius-field, 18px) !important;",
            "}",
            "[data-testid='input-cancel-button'] > div {",
            "  border-radius: min(2px, var(--agy-radius-micro, 2px)) !important;",
            "}",
            "[role='switch'] > span,",
            "[data-testid='media-modal-zoom-controls'] button,",
            "[data-testid='media-modal-zoom-controls'] button.rounded-full,",
            "#mgy-pt-modal .mgy-switch-thumb,",
            "#mgy-ai-modal .mgy-ai-switch-thumb {",
            "  border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 2px)) !important;",
            "}",
            ".rounded-lg:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-xl:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[10px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[12px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[14px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[16px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[calc\\(theme\\(borderRadius\\.xl\\)-1px\\)\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[10px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[calc(theme(borderRadius.xl)-1px)]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "html body[data-agy-theme] .surface-composer > .surface-composer-card:not(.rounded-full),",
            "html body[data-agy-theme].dark .surface-composer > .surface-composer-card:not(.rounded-full),",
            "html .surface-composer-card:not(.rounded-full),",
            ".surface-composer-card:not(.rounded-full),",
            ".agy-overlay:not(.rounded-full),",
            "#mgy-move-project-submenu,",
            "#mgy-convo-context-popover,",
            "#mgy-desktop-lang-popover,",
            "#mgy-desktop-quota-card,",
            "#mgy-sc-select-popover,",
            "#mgy-ctx-popover .mgy-ctx-summary-card,",
            "#mgy-ctx-popover .mgy-ctx-metrics-card,",
            "#mgy-ctx-popover .mgy-ctx-split-card,",
            "#mgy-ctx-popover .mgy-ctx-cache-card,",
            "#mgy-drafts-popover .mgy-dr-card,",
            "#mgy-draft-attachments-bar,",
            "#mgy-draft-conflict-bar,",
            "#mgy-draft-upload-err,",
            "#mgy-pt-modal .mgy-sc-nav-btn,",
            "#mgy-pt-modal .mgy-sc-nav-indicator,",
            "#mgy-pt-modal .mgy-sc-card,",
            "#mgy-pt-modal .mgy-v240-split,",
            "#mgy-pt-modal .mgy-ai-card,",
            "#mgy-pt-modal .mgy-ai-log-item,",
            "#mgy-ange-dismiss-popover,",
            "#mgy-ange-settings-panel .mgy-ange-card {",
            "  border-radius: var(--agy-radius-card, 19px) !important;",
            "}",
            ".rounded-2xl:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-3xl:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[22px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[21px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[20px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[18px\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            ".rounded-\\[calc\\(theme\\(borderRadius\\.2xl\\)-1px\\)\\]:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[22px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[21px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[20px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[18px]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "[class*='rounded-[calc(theme(borderRadius.2xl)-1px)]']:not(.rounded-full):not([class*='rounded-full']):not([role='switch']),",
            "html body[data-agy-theme] .surface-composer,",
            "html body[data-agy-theme].dark .surface-composer,",
            "html .agy-floating-composer-pill.surface-composer,",
            "html .agy-floating-composer-expanded .surface-composer,",
            ".surface-composer:not(.rounded-full),",
            "html body div.flex-1.min-h-0.flex.flex-col[style*='border-radius']:not(.rounded-full):not([class*='rounded-full']):not([style*='50%']):not([style*='9999px']):not([style*='999px']),",
            "html body div.flex-1[style*='border-radius']:not(.rounded-full):not([class*='rounded-full']):not([style*='50%']):not([style*='9999px']):not([style*='999px']),",
            "html body .agy-inset-shell > div[style*='border-radius']:not(.rounded-full):not([class*='rounded-full']):not([style*='50%']):not([style*='9999px']):not([style*='999px']),",
            "html body [data-testid='aux-pane-split'] > div[style*='border-radius']:not(.rounded-full):not([class*='rounded-full']):not([style*='50%']):not([style*='9999px']):not([style*='999px']),",
            "html body [data-testid='conversation-view'][style*='border-radius']:not(.rounded-full):not([class*='rounded-full']):not([style*='50%']):not([style*='9999px']):not([style*='999px']),",
            "html body [role='dialog']:not(.rounded-full),",
            "#mgy-pt-modal,",
            "#mgy-ai-modal,",
            "#mgy-outline-popover,",
            "#mgy-ctx-popover,",
            "#mgy-drafts-popover {",
            "  border-radius: var(--agy-radius-panel, 21px) !important;",
            "}",
            "/* Keep .surface-composer-card & its holiday frost overlay square on top when paired with a top context bar, concentric on bottom */",
            "html body .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:not(:first-child),",
            "html body[data-agy-theme] .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:not(:first-child),",
            "html body[data-agy-theme].dark .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:not(:first-child),",
            "html body .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:not(:first-child) > [data-testid='holiday-frost-overlay'] {",
            "  border-radius: 0 0 max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) !important;",
            "}",
            "html body .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:first-child,",
            "html body[data-agy-theme] .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:first-child,",
            "html body[data-agy-theme].dark .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:first-child,",
            "html body .surface-composer:not(.agy-floating-composer-pill) > .surface-composer-card:first-child > [data-testid='holiday-frost-overlay'] {",
            "  border-radius: max(0px, calc(var(--agy-radius-panel, 21px) - 1px)) !important;",
            "}",
            "/* Concentric outer workspace shell radius (--agy-radius-shell > --agy-radius-panel) + seamless 0px split seam */",
            "html body [data-testid='aux-pane-split']:not([" + AUX_SPLIT_OPEN_ATTR + "='1']) .browser-hole-opaque > div.flex-1.min-h-0.flex.flex-col:not(.rounded-full):not([class*='rounded-full']) {",
            "  border-radius: var(--agy-radius-shell, 29px) !important;",
            "}",
            "html body [data-testid='aux-pane-split'][" + AUX_SPLIT_OPEN_ATTR + "='1'] .browser-hole-opaque > div.flex-1.min-h-0.flex.flex-col:not(.rounded-full):not([class*='rounded-full']) {",
            "  border-radius: var(--agy-radius-shell, 29px) 0 0 var(--agy-radius-shell, 29px) !important;",
            "}",
            "html body [data-testid='aux-pane-split'][" + AUX_SPLIT_OPEN_ATTR + "='1'] .browser-hole-ancestor > div.flex-grow.basis-0.overflow-hidden:not(.rounded-full):not([class*='rounded-full']) {",
            "  border-radius: 0 var(--agy-radius-shell, 29px) var(--agy-radius-shell, 29px) 0 !important;",
            "}",
            "html body .agy-sheet[data-side-panel-maximized] [data-testid='aux-pane-split'] .browser-hole-ancestor > div.flex-grow.basis-0.overflow-hidden:not(.rounded-full):not([class*='rounded-full']) {",
            "  border-radius: var(--agy-radius-shell, 29px) !important;",
            "}"
          ].join("\n");
          target.appendChild(style);
        }

        var auxSplitSyncScheduled = false;
        function syncAuxPaneSplitState() {
          try {
            var splits = document.querySelectorAll ? document.querySelectorAll('[data-testid="aux-pane-split"]') : [];
            for (var i = 0; i < splits.length; i++) {
              var split = splits[i];
              if (!split || !split.children) continue;
              var auxPane = split.children.length >= 3 ? split.children[2] : null;
              var isOpen = false;
              if (auxPane && typeof auxPane.getBoundingClientRect === "function") {
                var rect = auxPane.getBoundingClientRect();
                var cs = typeof window.getComputedStyle === "function" ? window.getComputedStyle(auxPane) : null;
                var hidden = cs && (cs.visibility === "hidden" || cs.display === "none");
                if (!hidden && rect && rect.width > 20) {
                  isOpen = true;
                } else if (!hidden && auxPane.style && auxPane.style.width && auxPane.style.width !== "0px" && auxPane.style.width !== "0") {
                  isOpen = true;
                }
              }
              if (isOpen) {
                if (split.getAttribute(AUX_SPLIT_OPEN_ATTR) !== "1") {
                  split.setAttribute(AUX_SPLIT_OPEN_ATTR, "1");
                }
              } else {
                if (split.hasAttribute(AUX_SPLIT_OPEN_ATTR)) {
                  split.removeAttribute(AUX_SPLIT_OPEN_ATTR);
                }
              }
            }
          } catch (_) {}
        }

        function flushAuxPaneSplitSync() {
          auxSplitSyncScheduled = false;
          syncAuxPaneSplitState();
        }

        function scheduleAuxPaneSplitSync() {
          if (auxSplitSyncScheduled) return;
          auxSplitSyncScheduled = true;
          if (typeof window.requestAnimationFrame === "function") {
            window.requestAnimationFrame(flushAuxPaneSplitSync);
          } else {
            Promise.resolve().then(flushAuxPaneSplitSync);
          }
        }

        function broadcastCornerRadiusToIframes(radius) {
          try {
            var iframes = document.querySelectorAll ? document.querySelectorAll("iframe") : [];
            for (var i = 0; i < iframes.length; i++) {
              var frame = iframes[i];
              if (!frame) continue;
              if (typeof frame.getAttribute === "function" && frame.getAttribute("data-mgy-radius-sync-bound") !== "1" && typeof frame.addEventListener === "function") {
                frame.setAttribute("data-mgy-radius-sync-bound", "1");
                frame.addEventListener("load", function(ev) {
                  try {
                    var target = ev && ev.target;
                    if (target && target.contentWindow && typeof target.contentWindow.postMessage === "function") {
                      target.contentWindow.postMessage({
                        type: "mgy:ui-prefs",
                        globalCornerRadius: clampCornerRadius(uiPrefsState.globalCornerRadius)
                      }, "*");
                    }
                  } catch (_) {}
                });
              }
              try {
                if (frame.contentWindow && typeof frame.contentWindow.postMessage === "function") {
                  frame.contentWindow.postMessage({ type: "mgy:ui-prefs", globalCornerRadius: radius }, "*");
                }
              } catch (_) {}
            }
          } catch (_) {}
        }

        function applyGlobalCornerRadius(rawRadius) {
          var tiers = computeCornerRadiusTiers(rawRadius);
          ensureGlobalRadiusStyle();
          var basePx = tiers.base + "px";
          var fieldPx = tiers.field + "px";
          var cardPx = tiers.card + "px";
          var panelPx = tiers.panel + "px";
          var shellPx = tiers.shell + "px";
          var microPx = tiers.micro + "px";

          setRootCssVar("--agy-radius-base", basePx);
          setRootCssVar("--agy-radius-field", fieldPx);
          setRootCssVar("--agy-radius-card", cardPx);
          setRootCssVar("--agy-radius-panel", panelPx);
          setRootCssVar("--agy-radius-shell", shellPx);
          setRootCssVar("--agy-radius-micro", microPx);

          // Upstream Tailwind v4 radius tokens
          setRootCssVar("--radius-xs", microPx);
          setRootCssVar("--radius-sm", microPx);
          setRootCssVar("--radius-md", fieldPx);
          setRootCssVar("--radius", fieldPx);
          setRootCssVar("--radius-lg", cardPx);
          setRootCssVar("--radius-xl", cardPx);
          setRootCssVar("--radius-2xl", panelPx);
          setRootCssVar("--radius-3xl", panelPx);

          // Upstream jetbox.css SDK radius tokens
          setRootCssVar("--sdk-border-radius-xs", microPx);
          setRootCssVar("--sdk-border-radius-sm", microPx);
          setRootCssVar("--sdk-border-radius-md", fieldPx);
          setRootCssVar("--sdk-action-button-border-radius", fieldPx);
          setRootCssVar("--sdk-nav-button-border-radius", fieldPx);
          setRootCssVar("--sdk-border-radius-lg", cardPx);
          setRootCssVar("--sdk-border-radius-xl", cardPx);
          setRootCssVar("--sdk-comment-border-radius", cardPx);
          setRootCssVar("--sdk-toolbar-border-radius", cardPx);
          setRootCssVar("--sdk-sidebar-border-radius", cardPx);

          if (document.documentElement && typeof document.documentElement.setAttribute === "function") {
            document.documentElement.setAttribute("data-agy-corner-radius", String(tiers.base));
          }
          broadcastCornerRadiusToIframes(tiers.base);
          return tiers;
        }

        var initialPrefs = loadLocalUIPrefs();
        var uiPrefsState = {
          version: 1,
          completedTaskDismissMinutes: initialPrefs.completedTaskDismissMinutes,
          globalCornerRadius: initialPrefs.globalCornerRadius,
          sendMessageShortcut: normalizeSendMessageShortcut(initialPrefs.sendMessageShortcut) || readNativeSendShortcut(),
          conversationWidth: normalizeConversationWidth(initialPrefs.conversationWidth) || readNativeConversationWidth(),
          updatedAt: initialPrefs.updatedAt,
          fetching: false,
          pendingFetch: false,
          fetchTimer: null,
          saveTimer: null,
          pendingPatch: null,
          saveSeq: 0,
          inFlightSaves: 0
        };

        function applyRemoteSendShortcutToNative(nextVal) {
          var norm = normalizeSendMessageShortcut(nextVal);
          if (!norm) return;
          try {
            var curRaw = localStorage.getItem(SEND_SHORTCUT_STORAGE_KEY);
            var curNorm = normalizeSendMessageShortcut(curRaw);
            if (curNorm === norm && curRaw === norm) return;
            applyingRemoteSendShortcut = true;
            try {
              localStorage.setItem(SEND_SHORTCUT_STORAGE_KEY, norm);
              if (typeof window.dispatchEvent === "function") {
                try {
                  var ev;
                  if (typeof StorageEvent === "function") {
                    ev = new StorageEvent("storage", {
                      key: SEND_SHORTCUT_STORAGE_KEY,
                      oldValue: curRaw,
                      newValue: norm,
                      url: String(location.href || "")
                    });
                  } else {
                    ev = {
                      type: "storage",
                      key: SEND_SHORTCUT_STORAGE_KEY,
                      oldValue: curRaw,
                      newValue: norm
                    };
                  }
                  window.dispatchEvent(ev);
                } catch (_) {}
              }
            } finally {
              applyingRemoteSendShortcut = false;
            }
          } catch (_) {}
        }

        // Zero-flicker synchronous corner radius bootstrap before first paint.
        applyGlobalCornerRadius(uiPrefsState.globalCornerRadius);

        var state = {
          activeTab: loadSavedTab(),
          hasSavedTab: hasSavedTabPref(),
          itemsMap: Object.create(null),
          optimisticReadAt: Object.create(null),
          locallyClickedCompletedAt: loadClickedCompletedMap(),
          loadedOnce: false,
          loading: false,
          hasError: false,
          fetching: false,
          pendingRefresh: false,
          refreshTimer: null,
          pollTimer: null,
          relTimeTimer: null,
          mountScheduled: false,
          ws: null,
          wsConnected: false,
          wsRetryMs: 2000,
          wsRetryTimer: null,
          dirtyWhileHidden: false,
          lastFetchById: Object.create(null),
          lastRenderSig: "",
          activeRouteId: extractConversationIdFromPath(location.pathname),
          projectsBulkMode: "",
          seenProjectIds: Object.create(null),
          programmaticToggleDepth: 0,
          projectClickBound: false,
          projectsBulkSweepTimer: null
        };

        function applyUIPrefsUpdate(nextPrefs, fromServer) {
          if (!nextPrefs || typeof nextPrefs !== "object") return;
          var prevDismiss = uiPrefsState.completedTaskDismissMinutes;
          var prevRadius = uiPrefsState.globalCornerRadius;

          if (typeof nextPrefs.completedTaskDismissMinutes === "number") {
            uiPrefsState.completedTaskDismissMinutes = clampDismissMinutes(nextPrefs.completedTaskDismissMinutes);
          }
          if (typeof nextPrefs.globalCornerRadius === "number") {
            uiPrefsState.globalCornerRadius = clampCornerRadius(nextPrefs.globalCornerRadius);
          }
          if (typeof nextPrefs.sendMessageShortcut === "string") {
            var normShortcut = normalizeSendMessageShortcut(nextPrefs.sendMessageShortcut);
            if (normShortcut) {
              uiPrefsState.sendMessageShortcut = normShortcut;
            }
          }
          if (typeof nextPrefs.conversationWidth === "string") {
            var normWidth = normalizeConversationWidth(nextPrefs.conversationWidth);
            if (normWidth) {
              uiPrefsState.conversationWidth = normWidth;
            }
          }
          if (typeof nextPrefs.updatedAt === "number" && isFinite(nextPrefs.updatedAt) && nextPrefs.updatedAt > 0) {
            if (!fromServer || nextPrefs.updatedAt >= (uiPrefsState.updatedAt || 0)) {
              uiPrefsState.updatedAt = nextPrefs.updatedAt;
            }
          }

          saveLocalUIPrefs(uiPrefsState);

          if (fromServer && uiPrefsState.sendMessageShortcut) {
            applyRemoteSendShortcutToNative(uiPrefsState.sendMessageShortcut);
          }
          if (uiPrefsState.globalCornerRadius !== prevRadius) {
            applyGlobalCornerRadius(uiPrefsState.globalCornerRadius);
          }
          if (uiPrefsState.completedTaskDismissMinutes !== prevDismiss) {
            renderTasksPanel(true);
          }
          syncAngeSettingsPanelUI();
        }

        function fetchUIPrefsFromServer(force) {
          if (uiPrefsState.fetching) {
            if (force) uiPrefsState.pendingFetch = true;
            return;
          }
          uiPrefsState.fetching = true;
          fetch("/gateway/ui-prefs", {
            method: "GET",
            credentials: "same-origin"
          }).then(function(res) {
            if (!res || !res.ok) throw new Error("http " + (res ? res.status : 0));
            return res.json();
          }).then(function(data) {
            if (!data || typeof data !== "object") return;
            var hasDismiss = typeof data.completedTaskDismissMinutes === "number";
            var hasRadius = typeof data.globalCornerRadius === "number";
            var serverShortcut = normalizeSendMessageShortcut(data.sendMessageShortcut);
            var serverWidth = normalizeConversationWidth(data.conversationWidth);
            if (!hasDismiss && !hasRadius && !serverShortcut && !serverWidth) return;
            if (uiPrefsState.inFlightSaves > 0 || uiPrefsState.pendingPatch) return;
            applyUIPrefsUpdate(data, true);
            if (!serverShortcut) {
              var nativeShortcut = readNativeSendShortcut();
              if (nativeShortcut) {
                updateUIPrefsLocallyAndSync({ sendMessageShortcut: nativeShortcut }, 0);
              }
            }
            var nativeWidth = readNativeConversationWidth();
            if (nativeWidth && nativeWidth !== serverWidth) {
              updateUIPrefsLocallyAndSync({ conversationWidth: nativeWidth }, 0);
            }
          }).catch(function() {
          }).finally(function() {
            uiPrefsState.fetching = false;
            if (uiPrefsState.pendingFetch) {
              uiPrefsState.pendingFetch = false;
              scheduleUIPrefsFetch(120);
            }
          });
        }

        function scheduleUIPrefsFetch(delayMs) {
          if (uiPrefsState.fetchTimer) clearTimeout(uiPrefsState.fetchTimer);
          uiPrefsState.fetchTimer = setTimeout(function() {
            uiPrefsState.fetchTimer = null;
            fetchUIPrefsFromServer(false);
          }, typeof delayMs === "number" ? delayMs : 150);
        }

        function flushSaveUIPrefs() {
          if (uiPrefsState.saveTimer) {
            clearTimeout(uiPrefsState.saveTimer);
            uiPrefsState.saveTimer = null;
          }
          var patch = uiPrefsState.pendingPatch;
          if (!patch) return;
          uiPrefsState.pendingPatch = null;

          var mySeq = ++uiPrefsState.saveSeq;
          uiPrefsState.inFlightSaves++;
          var headers = { "Content-Type": "application/json" };
          var csrf = getCsrfToken();
          if (csrf) headers["x-codeium-csrf-token"] = csrf;

          fetch("/gateway/ui-prefs", {
            method: "PUT",
            headers: headers,
            credentials: "same-origin",
            body: JSON.stringify(patch)
          }).then(function(res) {
            if (!res || !res.ok) throw new Error("http " + (res ? res.status : 0));
            return res.json();
          }).then(function(data) {
            if (mySeq !== uiPrefsState.saveSeq || uiPrefsState.pendingPatch) return;
            if (data && typeof data === "object" && (typeof data.completedTaskDismissMinutes === "number" || typeof data.globalCornerRadius === "number" || typeof data.sendMessageShortcut === "string" || typeof data.conversationWidth === "string")) {
              applyUIPrefsUpdate(data, true);
            }
          }).catch(function() {
          }).finally(function() {
            uiPrefsState.inFlightSaves = Math.max(0, uiPrefsState.inFlightSaves - 1);
          });
        }

        function updateUIPrefsLocallyAndSync(patch, delayMs) {
          if (!patch || typeof patch !== "object") return;
          var cleanPatch = {};
          if (patch.completedTaskDismissMinutes !== undefined) {
            cleanPatch.completedTaskDismissMinutes = clampDismissMinutes(patch.completedTaskDismissMinutes);
          }
          if (patch.globalCornerRadius !== undefined) {
            cleanPatch.globalCornerRadius = clampCornerRadius(patch.globalCornerRadius);
          }
          if (patch.sendMessageShortcut !== undefined) {
            var cleanShortcut = normalizeSendMessageShortcut(patch.sendMessageShortcut);
            if (cleanShortcut) {
              cleanPatch.sendMessageShortcut = cleanShortcut;
            }
          }
          if (patch.conversationWidth !== undefined) {
            var cleanWidth = normalizeConversationWidth(patch.conversationWidth);
            if (cleanWidth) {
              cleanPatch.conversationWidth = cleanWidth;
            }
          }
          if (Object.keys(cleanPatch).length === 0) return;
          applyUIPrefsUpdate(cleanPatch, false);

          if (!uiPrefsState.pendingPatch) uiPrefsState.pendingPatch = {};
          if (cleanPatch.completedTaskDismissMinutes !== undefined) {
            uiPrefsState.pendingPatch.completedTaskDismissMinutes = cleanPatch.completedTaskDismissMinutes;
          }
          if (cleanPatch.globalCornerRadius !== undefined) {
            uiPrefsState.pendingPatch.globalCornerRadius = cleanPatch.globalCornerRadius;
          }
          if (cleanPatch.sendMessageShortcut !== undefined) {
            uiPrefsState.pendingPatch.sendMessageShortcut = cleanPatch.sendMessageShortcut;
          }
          if (cleanPatch.conversationWidth !== undefined) {
            uiPrefsState.pendingPatch.conversationWidth = cleanPatch.conversationWidth;
          }

          var d = typeof delayMs === "number" ? delayMs : 0;
          if (d <= 0) {
            flushSaveUIPrefs();
          } else {
            if (uiPrefsState.saveTimer) clearTimeout(uiPrefsState.saveTimer);
            uiPrefsState.saveTimer = setTimeout(flushSaveUIPrefs, d);
          }
        }

        function hasSavedTabPref() {
          try {
            var v = localStorage.getItem(TAB_STORAGE_KEY);
            return v === "tasks" || v === "completed" || v === "projects";
          } catch (_) {
            return false;
          }
        }

        function loadSavedTab() {
          try {
            var v = localStorage.getItem(TAB_STORAGE_KEY);
            if (v === "tasks" || v === "completed" || v === "projects") return v;
          } catch (_) {}
          return "projects";
        }

        function saveTab(tab) {
          state.hasSavedTab = true;
          try {
            localStorage.setItem(TAB_STORAGE_KEY, tab);
          } catch (_) {}
        }

        function getCsrfToken() {
          try {
            if (window.__APP_CONFIG__ && window.__APP_CONFIG__.csrfToken) {
              return String(window.__APP_CONFIG__.csrfToken);
            }
          } catch (_) {}
          try {
            var parts = String(document.cookie || "").split(";");
            for (var i = 0; i < parts.length; i++) {
              var seg = parts[i].trim();
              if (seg.indexOf("csrfToken=") === 0) {
                return decodeURIComponent(seg.slice(10));
              }
            }
          } catch (_) {}
          return "";
        }

        function buildRpcHeaders() {
          var headers = {
            "Content-Type": "application/json",
            "Connect-Protocol-Version": "1"
          };
          var csrf = getCsrfToken();
          if (csrf) headers["x-codeium-csrf-token"] = csrf;
          return headers;
        }

        function extractConversationIdFromPath(pathname) {
          var p = String(pathname || "");
          var m = /^\/c\/([^/?#]+)/.exec(p);
          if (!m) return "";
          try {
            return decodeURIComponent(m[1]);
          } catch (_) {
            return m[1];
          }
        }

        function parseTimestampMs(raw) {
          if (typeof raw === "number") return isFinite(raw) ? raw : 0;
          if (!raw) return 0;
          if (typeof raw === "string") {
            var num = Number(raw);
            if (!isNaN(num) && num > 0 && /^\d+(\.\d+)?$/.test(raw.trim())) {
              return num < 1e12 ? num * 1000 : num;
            }
            var parsed = Date.parse(raw);
            return isNaN(parsed) ? 0 : parsed;
          }
          if (typeof raw === "object" && raw.seconds !== undefined) {
            var sec = Number(raw.seconds || 0);
            var nanos = Number(raw.nanos || 0);
            if (!isNaN(sec) && sec > 0) return sec * 1000 + Math.floor((isNaN(nanos) ? 0 : nanos) / 1e6);
          }
          return 0;
        }

        function readLocalLastView(id) {
          try {
            var raw = localStorage.getItem("ag_last_view_" + id);
            if (!raw) return 0;
            return parseTimestampMs(raw);
          } catch (_) {
            return 0;
          }
        }

        function writeLocalLastView(id, ms) {
          try {
            localStorage.setItem("ag_last_view_" + id, String(ms));
          } catch (_) {}
        }

        function isSubagentSummary(raw) {
          if (!raw || typeof raw !== "object") return true;
          if (raw.isSubagent === true || raw.subagent === true) return true;
          if (raw.trajectoryMetadata && raw.trajectoryMetadata.isSubagent === true) return true;
          return false;
        }

        function resolveProjectName(raw) {
          if (!raw || typeof raw !== "object") return "";
          if (typeof raw.workspaceName === "string" && raw.workspaceName.trim()) {
            return raw.workspaceName.trim();
          }
          var uri = "";
          if (Array.isArray(raw.workspaces) && raw.workspaces.length > 0 && raw.workspaces[0]) {
            uri = raw.workspaces[0].workspaceFolderAbsoluteUri || raw.workspaces[0].uri || "";
          }
          if (!uri && raw.trajectoryMetadata && Array.isArray(raw.trajectoryMetadata.workspaceUris) && raw.trajectoryMetadata.workspaceUris.length > 0) {
            uri = raw.trajectoryMetadata.workspaceUris[0] || "";
          }
          if (!uri || typeof uri !== "string") return "";
          var cleaned = uri.replace(/[\\/]+$/, "");
          var slashIdx = Math.max(cleaned.lastIndexOf("/"), cleaned.lastIndexOf("\\"));
          var base = slashIdx >= 0 ? cleaned.slice(slashIdx + 1) : cleaned;
          try {
            return decodeURIComponent(base).trim();
          } catch (_) {
            return base.trim();
          }
        }

        function resolveTitle(raw) {
          if (raw && raw.annotations && typeof raw.annotations.title === "string") {
            var annTitle = raw.annotations.title.trim();
            if (annTitle && annTitle !== "未命名会话") return annTitle;
          }
          if (raw && typeof raw.summary === "string") {
            var sum = raw.summary.trim();
            if (sum && sum !== "未命名会话") return sum;
          }
          return I18N.untitled;
        }

        function formatRelativeTime(ms) {
          if (!ms || ms <= 0) return "";
          var diffSec = Math.floor((Date.now() - ms) / 1000);
          if (diffSec < 60) return I18N.justNow;
          var diffMin = Math.floor(diffSec / 60);
          if (diffMin < 60) return I18N.minAgo.replace("{n}", String(diffMin));
          var diffHour = Math.floor(diffMin / 60);
          if (diffHour < 24) return I18N.hourAgo.replace("{n}", String(diffHour));
          var diffDay = Math.floor(diffHour / 24);
          return I18N.dayAgo.replace("{n}", String(diffDay));
        }

        function inspectTaskActivity(raw) {
          var status = String((raw && raw.status) || "");
          var statusUpper = status.toUpperCase();
          var hasWaitingSteps = Boolean(raw && Array.isArray(raw.waitingSteps) && raw.waitingSteps.length > 0);
          var needsAction = Boolean(raw && raw.needsInput === true) || statusUpper.indexOf("WAITING") !== -1 || hasWaitingSteps;
          var hasError = Boolean(raw && raw.hasError === true) || statusUpper === "CASCADE_RUN_STATUS_ERROR" || statusUpper === "CASCADE_RUN_STATUS_FAILED";
          var hasActiveTasksFromList = false;
          var onlyDaemonTasksFromList = false;
          if (raw && Array.isArray(raw.runningTasks) && raw.runningTasks.length > 0) {
            for (var ti = 0; ti < raw.runningTasks.length; ti++) {
              var rt = raw.runningTasks[ti];
              if (rt && !rt.isDaemon) {
                hasActiveTasksFromList = true;
                break;
              }
            }
            onlyDaemonTasksFromList = !hasActiveTasksFromList;
          }
          var hasNonIdleHint = !onlyDaemonTasksFromList && Boolean(raw && (raw.notFullyIdle === true || Number(raw.backgroundTaskCount || 0) > 0));
          var isRunning = !hasError && !needsAction && Boolean(raw) && (
            statusUpper === "CASCADE_RUN_STATUS_RUNNING" ||
            statusUpper === "CASCADE_RUN_STATUS_BUSY" ||
            statusUpper === "CASCADE_RUN_STATUS_CANCELING" ||
            raw.hasRunningTasks === true ||
            hasActiveTasksFromList ||
            raw.hasRunningSubagents === true ||
            Number(raw.swarmWorkingCount || 0) > 0 ||
            hasNonIdleHint
          );
          return {
            needsAction: needsAction,
            isRunning: isRunning,
            isInProgress: needsAction || isRunning
          };
        }

        function compareTaskIds(a, b) {
          var sa = String(a || "");
          var sb = String(b || "");
          if (sa < sb) return -1;
          if (sa > sb) return 1;
          return 0;
        }

        function classifyTasks(itemsMap) {
          var inProgress = [];
          var completedUnread = [];
          var completedAll = [];
          var nowMs = Date.now();
          var dismissMinutes = clampDismissMinutes(uiPrefsState.completedTaskDismissMinutes);
          var keys = Object.keys(itemsMap || {});
          for (var i = 0; i < keys.length; i++) {
            var id = keys[i];
            var raw = itemsMap[id];
            if (!raw || typeof raw !== "object") continue;
            if (raw.isSideQuestion === true) continue;
            if (isSubagentSummary(raw)) continue;
            var ann = raw.annotations && typeof raw.annotations === "object" ? raw.annotations : null;
            if (ann && ann.archived === true) continue;

            var act = inspectTaskActivity(raw);
            var lastUserInputMs = parseTimestampMs(raw.lastUserInputTime);
            var completedMs = parseTimestampMs(raw.completedTime);
            var createdMs = parseTimestampMs(raw.createdTime);
            var rawLastModMs = parseTimestampMs(raw.lastModifiedTime);
            var lastModMs = rawLastModMs || createdMs;
            var inProgressSortMs = lastUserInputMs || createdMs || rawLastModMs;
            var completedSortMs = completedMs || rawLastModMs || lastUserInputMs || createdMs;

            var entry = {
              id: id,
              title: resolveTitle(raw),
              projectName: resolveProjectName(raw),
              lastModMs: lastModMs,
              lastUserInputMs: lastUserInputMs,
              completedMs: completedMs,
              createdMs: createdMs,
              sortMs: act.isInProgress ? inProgressSortMs : completedSortMs,
              needsAction: act.needsAction,
              isRunning: act.isRunning,
              isUnread: false
            };

            if (act.isInProgress) {
              inProgress.push(entry);
              continue;
            }

            var serverViewMs = ann ? parseTimestampMs(ann.lastUserViewTime) : 0;
            var localViewMs = readLocalLastView(id);
            var optReadAt = state.optimisticReadAt[id] || 0;
            var effectiveViewMs = Math.max(serverViewMs, localViewMs, optReadAt);
            var suppressedByOptimisticRead = optReadAt > 0 && (nowMs - optReadAt) < 15000 && (!lastModMs || lastModMs <= optReadAt);
            var markedAsUnread = !suppressedByOptimisticRead && Boolean(ann && ann.markedAsUnread === true);
            var isUnread = markedAsUnread || (lastModMs > 0 && lastModMs > effectiveViewMs);

            entry.isUnread = isUnread;
            completedAll.push(entry);

            if (isUnread) {
              completedUnread.push(entry);
              continue;
            }

            if (effectiveViewMs > 0) {
              var completionRefMs = completedSortMs || lastModMs;
              var serverFirstViewedMs = parseTimestampMs(raw.completedFirstViewedTime);
              var lockedClickMs = getLockedClickAtForTurn(id, completionRefMs);
              if (dismissMinutes < 0) {
                var isRecentForNeverDismiss = Boolean(lockedClickMs > 0) ||
                  Boolean(serverFirstViewedMs > 0 && (completionRefMs <= 0 || (serverFirstViewedMs - completionRefMs) <= RECENT_COMPLETION_WINDOW_MS)) ||
                  (completionRefMs > 0 && effectiveViewMs >= completionRefMs && (effectiveViewMs - completionRefMs) <= RECENT_COMPLETION_WINDOW_MS);
                if (isRecentForNeverDismiss) {
                  entry.isUnread = false;
                  completedUnread.push(entry);
                }
              } else if (dismissMinutes > 0) {
                var anchorViewMs = 0;
                var hasExplicitAnchor = false;
                if (serverFirstViewedMs > 0) {
                  anchorViewMs = serverFirstViewedMs;
                  hasExplicitAnchor = true;
                } else if (lockedClickMs > 0) {
                  anchorViewMs = lockedClickMs;
                  hasExplicitAnchor = true;
                } else if (completionRefMs > 0 && effectiveViewMs >= completionRefMs && (effectiveViewMs - completionRefMs) <= COLD_START_AUTO_VIEW_GRACE_MS) {
                  anchorViewMs = effectiveViewMs;
                  hasExplicitAnchor = true;
                }
                if (hasExplicitAnchor && (nowMs - anchorViewMs) < dismissMinutes * 60000) {
                  entry.isUnread = false;
                  completedUnread.push(entry);
                }
              }
            }
          }

          inProgress.sort(function(a, b) {
            var diff = (b.sortMs || 0) - (a.sortMs || 0);
            if (diff !== 0) return diff;
            var modDiff = (b.lastModMs || 0) - (a.lastModMs || 0);
            if (modDiff !== 0) return modDiff;
            return compareTaskIds(a.id, b.id);
          });
          completedUnread.sort(function(a, b) {
            var diff = (b.sortMs || 0) - (a.sortMs || 0);
            if (diff !== 0) return diff;
            return compareTaskIds(a.id, b.id);
          });
          completedAll.sort(function(a, b) {
            var diff = (b.sortMs || 0) - (a.sortMs || 0);
            if (diff !== 0) return diff;
            return compareTaskIds(a.id, b.id);
          });

          return {
            inProgress: inProgress,
            completedUnread: completedUnread,
            completedAll: completedAll
          };
        }

        function computeRunningIndicators(itemsMap) {
          var runningCascadeIdSet = Object.create(null);
          var runningProjectIdSet = Object.create(null);
          var runningProjectNameSet = Object.create(null);
          var keys = Object.keys(itemsMap || {});
          for (var i = 0; i < keys.length; i++) {
            var id = keys[i];
            var raw = itemsMap[id];
            if (!raw || typeof raw !== "object") continue;
            if (raw.isSideQuestion === true) continue;
            if (isSubagentSummary(raw)) continue;
            var ann = raw.annotations && typeof raw.annotations === "object" ? raw.annotations : null;
            if (ann && ann.archived === true) continue;
            if (!inspectTaskActivity(raw).isInProgress) continue;

            runningCascadeIdSet[id] = true;

            var pid = "";
            var rawUri = "";
            var meta = raw.trajectoryMetadata && typeof raw.trajectoryMetadata === "object" ? raw.trajectoryMetadata : null;
            if (meta && typeof meta.projectId === "string") {
              pid = meta.projectId.trim();
            }
            if (pid === OUTSIDE_PROJECT_ID) {
              continue;
            }
            if (pid) {
              runningProjectIdSet[pid] = true;
            }
            if (meta && Array.isArray(meta.workspaceUris) && meta.workspaceUris.length > 0 && typeof meta.workspaceUris[0] === "string") {
              rawUri = meta.workspaceUris[0].trim();
            }
            if (!rawUri && Array.isArray(raw.workspaces) && raw.workspaces.length > 0 && raw.workspaces[0]) {
              rawUri = String(raw.workspaces[0].workspaceFolderAbsoluteUri || raw.workspaces[0].uri || "").trim();
            }
            var projName = resolveProjectName(raw);
            if (projName) {
              runningProjectNameSet[projName.toLowerCase()] = true;
            }
            var matched = matchProjectFromCache(pid, normalizeComparableUri(rawUri), projName);
            if (matched) {
              if (matched.id && matched.id !== OUTSIDE_PROJECT_ID) {
                runningProjectIdSet[matched.id] = true;
              }
              if (matched.name) {
                runningProjectNameSet[matched.name.toLowerCase()] = true;
              }
              if (matched.rawName) {
                runningProjectNameSet[matched.rawName.toLowerCase()] = true;
              }
            }
          }
          return {
            runningCascadeIdSet: runningCascadeIdSet,
            runningProjectIdSet: runningProjectIdSet,
            runningProjectNameSet: runningProjectNameSet
          };
        }

        function syncProjectRunningIndicators(sidebarArg) {
          var sidebar = sidebarArg || findSidebar();
          if (!sidebar || typeof sidebar.querySelectorAll !== "function") return;
          ensureStyles();

          var ind = computeRunningIndicators(state.itemsMap);
          var runningCascadeIdSet = ind.runningCascadeIdSet;
          var runningProjectIdSet = ind.runningProjectIdSet;
          var runningProjectNameSet = ind.runningProjectNameSet;

          var rows = sidebar.querySelectorAll('[data-testid="conversation-row-sidebar"]');
          for (var i = 0; i < rows.length; i++) {
            var row = rows[i];
            if (!row || (row.closest && row.closest("#" + HOST_ID))) continue;
            var cid = (row.getAttribute("data-cascade-id") || "").trim();
            if (!cid && typeof row.querySelector === "function") {
              var anchor = row.querySelector('a[href^="/c/"]');
              if (anchor) cid = extractConversationIdFromPath(anchor.getAttribute("href") || "");
            }
            var isRunningRow = Boolean(cid && runningCascadeIdSet[cid]);
            if (isRunningRow) {
              if (row.getAttribute("data-mgy-running") !== "1") {
                row.setAttribute("data-mgy-running", "1");
              }
            } else if (row.getAttribute("data-mgy-running") !== null) {
              row.removeAttribute("data-mgy-running");
            }
          }

          var projBtns = sidebar.querySelectorAll('button[data-testid="project-header"]');
          for (var j = 0; j < projBtns.length; j++) {
            var btn = projBtns[j];
            if (!btn || (btn.closest && btn.closest("#" + HOST_ID))) continue;
            var dropSec = btn.closest ? btn.closest("[data-sidebar-section-drop-id]") : null;
            var secId = dropSec ? (dropSec.getAttribute("data-sidebar-section-drop-id") || "").trim() : "";
            var labelAttr = (btn.getAttribute("data-project-label") || "").trim();
            var labelKey = (labelAttr || (btn.textContent || "").trim()).toLowerCase();

            var hasRunning = false;
            if (secId && secId !== OUTSIDE_PROJECT_ID && runningProjectIdSet[secId]) {
              hasRunning = true;
            } else if (labelKey && runningProjectNameSet[labelKey]) {
              hasRunning = true;
            } else if (dropSec && secId !== OUTSIDE_PROJECT_ID && typeof dropSec.querySelector === "function" && dropSec.querySelector('[data-mgy-running="1"]')) {
              hasRunning = true;
            }

            if (hasRunning) {
              if (btn.getAttribute("data-mgy-has-running") !== "1") {
                btn.setAttribute("data-mgy-has-running", "1");
              }
            } else if (btn.getAttribute("data-mgy-has-running") !== null) {
              btn.removeAttribute("data-mgy-has-running");
            }
          }
        }

        function ensureStyles() {
          if (document.getElementById(STYLE_ID)) return;
          var style = document.createElement("style");
          style.id = STYLE_ID;
          style.textContent = [
            "#" + HOST_ID + " {",
            "  --mgy-t-fg: var(--foreground, #18181B);",
            "  --mgy-t-sec: var(--secondary-foreground, #52525B);",
            "  --mgy-t-muted: var(--muted-foreground, #71717A);",
            "  --mgy-t-border: var(--border, #E4E4E7);",
            "  --mgy-t-hover: var(--sidebar-muted, rgba(24, 24, 27, 0.04));",
            "  --mgy-t-active: var(--sidebar-secondary, rgba(24, 24, 27, 0.065));",
            "  --mgy-t-blue: #0F766E;",
            "  --mgy-t-amber: #B45309;",
            "  --mgy-space-x: 8px;",
            "  --mgy-space-item-x: 8px;",
            "  --mgy-space-item-y: 8px;",
            "  --mgy-space-section: 16px;",
            "  --mgy-space-head-list: 8px;",
            "  --mgy-space-row-gap: 8px;",
            "  font-family: inherit;",
            "  width: 100%;",
            "  min-width: 0;",
            "  box-sizing: border-box;",
            "}",
            "html.dark #" + HOST_ID + ", body.dark #" + HOST_ID + ", html.theme-dark #" + HOST_ID + ", body.theme-dark #" + HOST_ID + ", .theme-dark #" + HOST_ID + ", html[style*='color-scheme: dark'] #" + HOST_ID + ", [data-theme='dark'] #" + HOST_ID + ", #" + HOST_ID + "[data-mgy-theme='dark'] {",
            "  --mgy-t-fg: var(--foreground, #EDF2F7);",
            "  --mgy-t-sec: var(--secondary-foreground, #C5D1E0);",
            "  --mgy-t-muted: var(--muted-foreground, #94A3B8);",
            "  --mgy-t-border: var(--border, rgba(148, 179, 218, 0.22));",
            "  --mgy-t-hover: var(--sidebar-muted, rgba(148, 179, 218, 0.10));",
            "  --mgy-t-active: var(--sidebar-secondary, rgba(74, 93, 128, 0.36));",
            "  --mgy-t-blue: #2DD4BF;",
            "  --mgy-t-amber: #FBBF24;",
            "}",
            "[" + MOBILE_ORIG_LOGO_ATTR + "='1'] { display: none !important; }",
            "#" + MOBILE_BRAND_ID + " {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  gap: 7px;",
            "  padding-left: 8px;",
            "  padding-right: 4px;",
            "  min-width: 0;",
            "  flex: 0 1 auto;",
            "  user-select: none;",
            "  -webkit-user-select: none;",
            "}",
            "#" + MOBILE_BRAND_ID + " .mgy-mobile-brand-logo {",
            "  width: 20px;",
            "  height: 20px;",
            "  flex: 0 0 auto;",
            "  display: block;",
            "  object-fit: contain;",
            "}",
            "#" + MOBILE_BRAND_ID + " .mgy-mobile-brand-title {",
            "  font-family: inherit;",
            "  font-size: var(--text-lg, calc(1rem * var(--app-font-scale, 1) + var(--app-mobile-font-offset, 0rem)));",
            "  line-height: 1.2;",
            "  font-weight: var(--font-weight-semibold, 600);",
            "  letter-spacing: -0.015em;",
            "  color: var(--foreground, #18181B);",
            "  white-space: nowrap;",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "}",
            "html.dark #" + MOBILE_BRAND_ID + " .mgy-mobile-brand-title, body.dark #" + MOBILE_BRAND_ID + " .mgy-mobile-brand-title, [data-theme='dark'] #" + MOBILE_BRAND_ID + " .mgy-mobile-brand-title {",
            "  color: var(--foreground, #EDF2F7);",
            "}",
            ".bg-sidebar[data-mgy-sidebar-tab='tasks'] [" + NATIVE_ATTR + "='1'],",
            ".bg-sidebar[data-mgy-sidebar-tab='completed'] [" + NATIVE_ATTR + "='1'],",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='tasks'] [" + NATIVE_ATTR + "='1'],",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='completed'] [" + NATIVE_ATTR + "='1'] { display: none !important; }",
            ".bg-sidebar[data-mgy-sidebar-tab='projects'] #" + PANEL_ID + ",",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='projects'] #" + PANEL_ID + " { display: none !important; }",
            ".bg-sidebar[data-mgy-sidebar-tab='tasks'] #" + HOST_ID + ",",
            ".bg-sidebar[data-mgy-sidebar-tab='completed'] #" + HOST_ID + ",",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='tasks'] #" + HOST_ID + ",",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='completed'] #" + HOST_ID + " { display: flex; flex-direction: column; flex: 1 1 auto; min-height: 0; }",
            ".bg-sidebar[data-mgy-sidebar-tab='projects'] #" + HOST_ID + ",",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='projects'] #" + HOST_ID + " { display: block; flex: 0 0 auto; }",
            ".bg-sidebar:not([data-mgy-sidebar-tab='projects']) #mgy-projects-expand-toggle,",
            "[" + MOBILE_SIDEBAR_ATTR + "='1']:not([data-mgy-sidebar-tab='projects']) #mgy-projects-expand-toggle { display: none !important; }",
            "#" + HOST_ID + " #mgy-projects-expand-toggle {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  margin: 0 0 5px auto;",
            "  padding: 0;",
            "  width: 24px;",
            "  height: 24px;",
            "  border: none;",
            "  border-radius: var(--agy-radius-micro, 6px);",
            "  background: transparent;",
            "  color: var(--mgy-t-muted);",
            "  cursor: pointer;",
            "  display: inline-flex;",
            "  align-items: center;",
            "  justify-content: center;",
            "  flex: 0 0 auto;",
            "  touch-action: manipulation;",
            "  transition: color 150ms cubic-bezier(0.16, 1, 0.3, 1), background-color 150ms cubic-bezier(0.16, 1, 0.3, 1);",
            "}",
            "#" + HOST_ID + " #mgy-projects-expand-toggle:hover {",
            "  color: var(--mgy-t-fg);",
            "  background: var(--mgy-t-hover);",
            "}",
            "#" + HOST_ID + " #mgy-projects-expand-toggle svg {",
            "  display: block;",
            "  transition: transform 160ms cubic-bezier(0.16, 1, 0.3, 1);",
            "}",
            "#" + HOST_ID + " #mgy-projects-expand-toggle.is-expanded svg {",
            "  transform: rotate(180deg);",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] #" + HOST_ID + " #mgy-projects-expand-toggle {",
            "  width: 32px;",
            "  height: 32px;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='tasks'],",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='completed'] { overflow-y: hidden !important; padding-bottom: 0 !important; }",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] #" + HOST_ID + " .mgy-tabs-bar { padding-top: 6px; margin: 0 12px; }",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-sidebar-tab='projects'] #" + HOST_ID + " .mgy-tabs-bar { margin-bottom: 6px; }",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] #" + PANEL_ID + " { padding: 14px 12px 10px; -webkit-overflow-scrolling: touch; }",
            "#" + HOST_ID + " .mgy-tab-btn, #" + PANEL_ID + " .mgy-task-row { touch-action: manipulation; }",
            "#" + HOST_ID + " .mgy-tabs-bar {",
            "  display: flex;",
            "  align-items: center;",
            "  justify-content: flex-start;",
            "  gap: 14px;",
            "  padding: 0 var(--mgy-space-item-x) 0;",
            "  margin: 0 7px 0 var(--mgy-space-x);",
            "  border-bottom: 1px solid var(--mgy-t-border);",
            "  flex: 0 0 auto;",
            "  box-sizing: border-box;",
            "}",
            "#" + HOST_ID + " .mgy-tab-btn {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  background: transparent;",
            "  border: none;",
            "  border-bottom: 2px solid transparent;",
            "  margin: 0 0 -1px 0;",
            "  padding: 0 0 8px;",
            "  font-family: inherit;",
            "  font-size: var(--text-compact, calc(0.875rem * var(--app-font-scale, 1) - 0.0625rem + var(--app-mobile-font-offset, 0rem)));",
            "  line-height: var(--text-compact--line-height, calc(1.25 / 0.875));",
            "  font-weight: var(--font-weight-normal, 400);",
            "  color: var(--mgy-t-muted);",
            "  cursor: pointer;",
            "  display: inline-flex;",
            "  align-items: center;",
            "  gap: 5px;",
            "  white-space: nowrap;",
            "  flex-shrink: 0;",
            "  transition: color 150ms cubic-bezier(0.16, 1, 0.3, 1), border-color 150ms cubic-bezier(0.16, 1, 0.3, 1);",
            "}",
            "#" + HOST_ID + " .mgy-tab-btn:hover { color: var(--mgy-t-fg); }",
            "#" + HOST_ID + " .mgy-tab-btn.is-active {",
            "  color: var(--mgy-t-fg);",
            "  font-weight: var(--font-weight-semibold, 600);",
            "  border-bottom-color: var(--mgy-t-blue);",
            "}",
            "#" + HOST_ID + " .mgy-tab-count {",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-normal, 400);",
            "  color: var(--mgy-t-muted);",
            "  font-variant-numeric: tabular-nums;",
            "}",
            "#" + PANEL_ID + " {",
            "  flex: 1 1 auto;",
            "  min-height: 0;",
            "  overflow-y: auto;",
            "  scrollbar-width: none;",
            "  -ms-overflow-style: none;",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: var(--mgy-space-section);",
            "  padding: var(--mgy-space-section) 7px var(--mgy-space-x) var(--mgy-space-x);",
            "  box-sizing: border-box;",
            "}",
            "#" + PANEL_ID + "::-webkit-scrollbar,",
            "#mgy-ange-dismiss-popover::-webkit-scrollbar {",
            "  display: none;",
            "  width: 0;",
            "  height: 0;",
            "}",
            "#mgy-move-project-submenu,",
            "#mgy-convo-context-popover {",
            "  scrollbar-width: thin !important;",
            "  scrollbar-color: rgba(24, 24, 27, 0.24) transparent !important;",
            "}",
            "#mgy-move-project-submenu[data-mgy-theme='dark'],",
            "#mgy-convo-context-popover[data-mgy-theme='dark'],",
            "html.dark #mgy-move-project-submenu,",
            "html.dark #mgy-convo-context-popover,",
            "body.theme-dark #mgy-move-project-submenu,",
            "body.theme-dark #mgy-convo-context-popover {",
            "  scrollbar-color: rgba(148, 179, 218, 0.34) transparent !important;",
            "}",
            "#mgy-move-project-submenu::-webkit-scrollbar,",
            "#mgy-convo-context-popover::-webkit-scrollbar {",
            "  display: block;",
            "  width: 8px;",
            "  height: 8px;",
            "}",
            "#mgy-move-project-submenu::-webkit-scrollbar-track,",
            "#mgy-convo-context-popover::-webkit-scrollbar-track {",
            "  background: transparent;",
            "}",
            "#mgy-move-project-submenu::-webkit-scrollbar-thumb,",
            "#mgy-convo-context-popover::-webkit-scrollbar-thumb {",
            "  background-color: rgba(24, 24, 27, 0.24);",
            "  border-radius: 9999px;",
            "}",
            "#mgy-move-project-submenu::-webkit-scrollbar-thumb:hover,",
            "#mgy-convo-context-popover::-webkit-scrollbar-thumb:hover {",
            "  background-color: rgba(24, 24, 27, 0.38);",
            "}",
            "#mgy-move-project-submenu[data-mgy-theme='dark']::-webkit-scrollbar-thumb,",
            "#mgy-convo-context-popover[data-mgy-theme='dark']::-webkit-scrollbar-thumb,",
            "html.dark #mgy-move-project-submenu::-webkit-scrollbar-thumb,",
            "html.dark #mgy-convo-context-popover::-webkit-scrollbar-thumb,",
            "body.theme-dark #mgy-move-project-submenu::-webkit-scrollbar-thumb,",
            "body.theme-dark #mgy-convo-context-popover::-webkit-scrollbar-thumb {",
            "  background-color: rgba(148, 179, 218, 0.34);",
            "}",
            "#" + PANEL_ID + " .mgy-task-section {",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: var(--mgy-space-head-list);",
            "  margin: 0;",
            "}",
            "#" + PANEL_ID + " .mgy-task-list {",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: var(--mgy-space-row-gap);",
            "  margin: 0;",
            "  contain: layout style;",
            "}",
            "#" + PANEL_ID + " .mgy-task-sec-head {",
            "  display: flex;",
            "  align-items: center;",
            "  gap: 6px;",
            "  padding: 0 var(--mgy-space-item-x);",
            "  margin: 0;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-medium, 500);",
            "  letter-spacing: -0.015em;",
            "  color: var(--mgy-t-muted);",
            "  user-select: none;",
            "}",
            "#" + PANEL_ID + " .mgy-task-sec-count { font-weight: var(--font-weight-normal, 400); font-variant-numeric: tabular-nums; opacity: 0.85; }",
            "#" + PANEL_ID + " .mgy-task-row {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  width: 100%;",
            "  border: none;",
            "  margin: 0;",
            "  background: transparent;",
            "  display: flex;",
            "  align-items: flex-start;",
            "  gap: 8px;",
            "  padding: var(--mgy-space-item-y) var(--mgy-space-item-x);",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  text-align: left;",
            "  cursor: pointer;",
            "  color: inherit;",
            "  font-family: inherit;",
            "  box-sizing: border-box;",
            "  transition: background-color 140ms cubic-bezier(0.16, 1, 0.3, 1);",
            "}",
            "#" + PANEL_ID + " .mgy-task-row:hover { background: var(--mgy-t-hover); }",
            "#" + PANEL_ID + " .mgy-task-row:hover .mgy-task-title { color: var(--mgy-t-fg); }",
            "#" + PANEL_ID + " .mgy-task-row.is-current { background: var(--mgy-t-active); }",
            "#" + PANEL_ID + " .mgy-task-row.is-current .mgy-task-title { color: var(--mgy-t-fg); }",
            "#" + PANEL_ID + " .mgy-task-row.is-read, #" + PANEL_ID + " .mgy-task-row.is-no-dot { padding-left: calc(var(--mgy-space-item-x) + 14px); }",
            "#" + PANEL_ID + " .mgy-task-row.is-read .mgy-task-title { color: var(--mgy-t-muted); }",
            "#" + PANEL_ID + " .mgy-task-row.is-read .mgy-task-meta { opacity: 0.8; }",
            "#" + PANEL_ID + " .mgy-task-row.is-read:hover .mgy-task-title, #" + PANEL_ID + " .mgy-task-row.is-read.is-current .mgy-task-title { color: var(--mgy-t-fg); }",
            "#" + PANEL_ID + " .mgy-task-dot {",
            "  width: 6px;",
            "  height: 6px;",
            "  border-radius: 9999px;",
            "  flex: 0 0 auto;",
            "  margin-top: calc((1.25rem * var(--app-font-scale, 1) - 6px) / 2);",
            "}",
            "#" + PANEL_ID + " .mgy-dot-running {",
            "  position: relative;",
            "  background: var(--mgy-t-blue);",
            "}",
            "#" + PANEL_ID + " .mgy-dot-running::after {",
            "  content: '';",
            "  position: absolute;",
            "  inset: 0;",
            "  border-radius: 9999px;",
            "  background: var(--mgy-t-blue);",
            "  opacity: 0.72;",
            "  pointer-events: none;",
            "  animation: mgy-task-dot-ripple 1.8s ease-out infinite;",
            "}",
            "#" + PANEL_ID + " .mgy-dot-waiting { background: var(--mgy-t-amber); }",
            "#" + PANEL_ID + " .mgy-dot-unread { background: var(--mgy-t-blue); }",
            "#" + PANEL_ID + " .mgy-task-spinner {",
            "  display: inline-grid;",
            "  place-content: center;",
            "  grid-template-columns: repeat(2, 4px);",
            "  gap: 2px;",
            "  width: 14px;",
            "  height: 14px;",
            "  flex: 0 0 auto;",
            "  align-self: center;",
            "  margin-left: 6px;",
            "  color: var(--mgy-t-muted);",
            "}",
            "#" + PANEL_ID + " .mgy-task-spinner-dot {",
            "  width: 4px;",
            "  height: 4px;",
            "  border-radius: 9999px;",
            "  background: currentColor;",
            "}",
            "@keyframes agentStateDot { 0%, 100% { opacity: 0.2; } 30% { opacity: 1; } }",
            "#" + PANEL_ID + " .mgy-task-body { flex: 1 1 auto; min-width: 0; display: flex; flex-direction: column; gap: 2px; }",
            "#" + PANEL_ID + " .mgy-task-title {",
            "  font-size: var(--text-base, calc(0.875rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1.25rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-normal, 400);",
            "  color: var(--mgy-t-sec);",
            "  white-space: nowrap;",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "}",
            "#" + PANEL_ID + " .mgy-task-meta {",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-normal, 400);",
            "  color: var(--mgy-t-muted);",
            "  white-space: nowrap;",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "  font-variant-numeric: tabular-nums;",
            "}",
            "#" + PANEL_ID + " .mgy-task-waiting-label {",
            "  color: var(--mgy-t-amber);",
            "  font-weight: var(--font-weight-medium, 500);",
            "}",
            "#" + PANEL_ID + " .mgy-task-empty {",
            "  padding: var(--mgy-space-item-y) var(--mgy-space-item-x);",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-normal, 400);",
            "  color: var(--mgy-t-muted);",
            "  white-space: nowrap;",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "}",
            "#" + PANEL_ID + " .mgy-task-retry {",
            "  appearance: none;",
            "  border: none;",
            "  background: transparent;",
            "  padding: var(--mgy-space-item-y) var(--mgy-space-item-x);",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-normal, 400);",
            "  color: var(--mgy-t-muted);",
            "  cursor: pointer;",
            "  text-align: left;",
            "  font-family: inherit;",
            "}",
            "#" + PANEL_ID + " .mgy-task-retry:hover { color: var(--mgy-t-fg); }",
            ".mgy-move-trigger.is-open { background: var(--secondary, rgba(10, 10, 12, 0.06)); color: var(--foreground, inherit); }",
            "#mgy-move-project-submenu {",
            "  position: fixed;",
            "  z-index: 8100;",
            "  box-sizing: border-box;",
            "  font-family: inherit;",
            "  background: var(--card, #FFFFFF);",
            "  color: var(--foreground, #0A0A0C);",
            "  border: 1px solid var(--border, rgba(10, 10, 12, 0.09));",
            "  border-radius: var(--agy-radius-card, 19px);",
            "  box-shadow: 0 4px 14px -2px rgba(0, 0, 0, 0.08), 0 2px 6px -2px rgba(0, 0, 0, 0.04);",
            "  padding: 8px;",
            "  min-width: calc(180px * var(--app-font-scale, 1));",
            "  max-width: min(calc(280px * var(--app-font-scale, 1)), calc(100vw - 16px));",
            "  max-height: min(360px, calc(100dvh - 16px));",
            "  overflow-y: auto;",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: 4px;",
            "}",
            "#mgy-move-project-submenu[data-mgy-theme='dark'], html.dark #mgy-move-project-submenu, body.dark #mgy-move-project-submenu, body.theme-dark #mgy-move-project-submenu, html[style*='color-scheme: dark'] #mgy-move-project-submenu {",
            "  background: var(--popover, #2B3B52);",
            "  color: var(--popover-foreground, #EDF2F7);",
            "  border-color: rgba(148, 179, 218, 0.38);",
            "  box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
            "}",
            "#mgy-move-project-submenu .mgy-move-item {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: none;",
            "  background: transparent;",
            "  width: 100%;",
            "  box-sizing: border-box;",
            "  font-family: inherit;",
            "}",
            "#mgy-move-project-submenu .mgy-move-item:hover:not([disabled]):not([data-disabled='true']) {",
            "  background: var(--secondary, rgba(10, 10, 12, 0.06));",
            "  color: var(--foreground, inherit);",
            "}",
            "#mgy-move-project-submenu[data-mgy-theme='dark'] .mgy-move-item:hover:not([disabled]):not([data-disabled='true']), html.dark #mgy-move-project-submenu .mgy-move-item:hover:not([disabled]):not([data-disabled='true']), body.theme-dark #mgy-move-project-submenu .mgy-move-item:hover:not([disabled]):not([data-disabled='true']) {",
            "  background: var(--secondary, rgba(74, 93, 128, 0.34));",
            "}",
            "#mgy-move-project-submenu .mgy-move-item[disabled], #mgy-move-project-submenu .mgy-move-item[data-disabled='true'] {",
            "  opacity: 0.55;",
            "  cursor: not-allowed;",
            "}",
            "#mgy-move-project-submenu .mgy-move-sep {",
            "  height: 1px;",
            "  margin: 4px 4px;",
            "  background: var(--border, rgba(10, 10, 12, 0.08));",
            "  flex: 0 0 auto;",
            "}",
            "#mgy-move-project-submenu[data-mgy-theme='dark'] .mgy-move-sep, html.dark #mgy-move-project-submenu .mgy-move-sep, body.theme-dark #mgy-move-project-submenu .mgy-move-sep {",
            "  background: var(--border, rgba(148, 179, 218, 0.22));",
            "}",
            "#mgy-move-project-submenu .mgy-move-empty {",
            "  padding: 6px 8px;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  color: var(--muted-foreground, #71717A);",
            "  user-select: none;",
            "}",
            ".surface-composer:not(.agy-floating-composer-pill) {",
            "  padding: 0 !important;",
            "}",
            ".surface-composer:not(.agy-floating-composer-pill) > #mgy-convo-context-bar,",
            ".surface-composer:not(.agy-floating-composer-pill) > [data-testid='input-box-bottom-toolbar']:has(~ .surface-composer-card),",
            ".surface-composer:not(.agy-floating-composer-pill) > :has(~ .surface-composer-card) [data-testid='input-box-bottom-toolbar'] {",
            "  padding: 8px !important;",
            "  min-height: 0 !important;",
            "}",
            "#mgy-convo-context-bar {",
            "  box-sizing: border-box;",
            "  min-height: 0;",
            "  font-family: inherit;",
            "  flex-wrap: nowrap;",
            "}",
            "#mgy-convo-context-bar > .flex-1 {",
            "  min-width: 0;",
            "}",
            "#mgy-convo-context-bar > .flex-1 > .no-focus-agent-input {",
            "  max-width: 100%;",
            "  min-width: 0;",
            "}",
            "#mgy-convo-context-bar:has(#mgy-titlebar-turn-group) > .flex-1 > .no-focus-agent-input > div {",
            "  flex-wrap: nowrap;",
            "  overflow: hidden;",
            "}",
            "#mgy-convo-context-bar .mgy-ctx-trigger {",
            "  height: 28px;",
            "  font-size: var(--text-base, calc(0.875rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1.25rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-normal, 400);",
            "  font-family: inherit;",
            "  box-sizing: border-box;",
            "}",
            "#mgy-convo-context-bar .mgy-ctx-trigger.is-open {",
            "  background: var(--secondary, rgba(10, 10, 12, 0.06));",
            "  color: var(--foreground, inherit);",
            "}",
            "#mgy-convo-context-bar[data-mgy-theme='dark'] .mgy-ctx-trigger.is-open {",
            "  background: var(--secondary, rgba(255, 255, 255, 0.09));",
            "}",
            "#mgy-convo-context-bar .mgy-ctx-hidden {",
            "  display: none !important;",
            "}",
            "#mgy-convo-context-popover {",
            "  position: fixed;",
            "  z-index: 8100;",
            "  box-sizing: border-box;",
            "  font-family: inherit;",
            "  background: var(--card, #FFFFFF);",
            "  color: var(--foreground, #0A0A0C);",
            "  border: 1px solid var(--border, rgba(10, 10, 12, 0.09));",
            "  border-radius: var(--agy-radius-card, 19px);",
            "  box-shadow: 0 4px 14px -2px rgba(0, 0, 0, 0.08), 0 2px 6px -2px rgba(0, 0, 0, 0.04);",
            "  padding: 8px;",
            "  min-width: calc(200px * var(--app-font-scale, 1));",
            "  max-width: min(calc(340px * var(--app-font-scale, 1)), calc(100vw - 16px));",
            "  max-height: min(340px, calc(100dvh - 16px));",
            "  overflow-y: auto;",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: 4px;",
            "}",
            "#mgy-convo-context-popover[data-mgy-theme='dark'], html.dark #mgy-convo-context-popover, body.dark #mgy-convo-context-popover, body.theme-dark #mgy-convo-context-popover, html[style*='color-scheme: dark'] #mgy-convo-context-popover {",
            "  background: var(--popover, #2B3B52);",
            "  color: var(--popover-foreground, #EDF2F7);",
            "  border-color: rgba(148, 179, 218, 0.38);",
            "  box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
            "}",
            "#mgy-convo-context-popover .mgy-move-item {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: none;",
            "  background: transparent;",
            "  width: 100%;",
            "  box-sizing: border-box;",
            "  font-family: inherit;",
            "}",
            "#mgy-convo-context-popover .mgy-move-item:hover:not([disabled]):not([data-disabled='true']) {",
            "  background: var(--secondary, rgba(10, 10, 12, 0.06));",
            "  color: var(--foreground, inherit);",
            "}",
            "#mgy-convo-context-popover[data-mgy-theme='dark'] .mgy-move-item:hover:not([disabled]):not([data-disabled='true']), html.dark #mgy-convo-context-popover .mgy-move-item:hover:not([disabled]):not([data-disabled='true']), body.theme-dark #mgy-convo-context-popover .mgy-move-item:hover:not([disabled]):not([data-disabled='true']) {",
            "  background: var(--secondary, rgba(74, 93, 128, 0.34));",
            "}",
            "#mgy-convo-context-popover .mgy-move-item[disabled], #mgy-convo-context-popover .mgy-move-item[data-disabled='true'] {",
            "  opacity: 0.55;",
            "  cursor: not-allowed;",
            "}",
            "#mgy-convo-context-popover .mgy-move-sep {",
            "  height: 1px;",
            "  margin: 4px 4px;",
            "  background: var(--border, rgba(10, 10, 12, 0.08));",
            "  flex: 0 0 auto;",
            "}",
            "#mgy-convo-context-popover[data-mgy-theme='dark'] .mgy-move-sep, html.dark #mgy-convo-context-popover .mgy-move-sep, body.theme-dark #mgy-convo-context-popover .mgy-move-sep {",
            "  background: var(--border, rgba(148, 179, 218, 0.22));",
            "}",
            "#mgy-convo-context-popover .mgy-move-empty {",
            "  padding: 6px 8px;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  color: var(--muted-foreground, #71717A);",
            "  user-select: none;",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-loc-header {",
            "  display: flex;",
            "  align-items: center;",
            "  gap: 8px;",
            "  padding: 6px 8px;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  user-select: none;",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-loc-info {",
            "  flex: 1 1 auto;",
            "  min-width: 0;",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: 2px;",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-loc-title {",
            "  font-size: calc(0.8125rem * var(--app-font-scale, 1));",
            "  line-height: calc(1.125rem * var(--app-font-scale, 1));",
            "  font-weight: var(--font-weight-medium, 500);",
            "  color: var(--foreground, inherit);",
            "  white-space: nowrap;",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-loc-sub {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  gap: 6px;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  color: var(--muted-foreground, #71717A);",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-status-dot {",
            "  width: 6px;",
            "  height: 6px;",
            "  border-radius: 9999px;",
            "  flex: 0 0 auto;",
            "  background: var(--muted-foreground, #A1A1AA);",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-status-dot.is-connected {",
            "  background: #16A34A;",
            "}",
            "#mgy-convo-context-popover[data-mgy-theme='dark'] .mgy-ctx-status-dot.is-connected {",
            "  background: #4ADE80;",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-path-btn {",
            "  display: flex;",
            "  align-items: center;",
            "  justify-content: space-between;",
            "  gap: 8px;",
            "  padding: 6px 8px;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  text-align: left;",
            "  cursor: pointer;",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-path-text {",
            "  flex: 1 1 auto;",
            "  min-width: 0;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  color: var(--muted-foreground, #71717A);",
            "  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;",
            "  white-space: nowrap;",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-copy-badge {",
            "  flex: 0 0 auto;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  color: var(--foreground, inherit);",
            "  font-weight: var(--font-weight-medium, 500);",
            "}",
            "#mgy-convo-context-popover .mgy-ctx-error {",
            "  padding: 6px 8px;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  color: #DC2626;",
            "  word-break: break-word;",
            "}",
            "#mgy-convo-context-popover[data-mgy-theme='dark'] .mgy-ctx-error {",
            "  color: #F87171;",
            "}",
            "[data-testid='settings-sidebar'] button[data-testid='settings-nav-item-ange-gravity'] {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: none;",
            "  background: transparent;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  font-family: inherit;",
            "  cursor: pointer;",
            "  text-align: left;",
            "  box-sizing: border-box;",
            "  transition: background-color 140ms cubic-bezier(0.16, 1, 0.3, 1), color 140ms cubic-bezier(0.16, 1, 0.3, 1);",
            "}",
            "[data-testid='settings-sidebar'] button[data-testid='settings-nav-item-ange-gravity']:hover {",
            "  background: var(--sidebar-muted, var(--secondary, rgba(10, 10, 12, 0.045)));",
            "  color: var(--foreground, #0A0A0C);",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-theme='dark'] button[data-testid='settings-nav-item-ange-gravity']:hover {",
            "  background: var(--sidebar-muted, var(--secondary, rgba(255, 255, 255, 0.06)));",
            "  color: var(--foreground, #F4F4F5);",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'] button[data-testid^='settings-nav-item-']:not([data-testid='settings-nav-item-ange-gravity']) {",
            "  background: transparent !important;",
            "  background-color: transparent !important;",
            "  color: var(--muted-foreground, #71717A) !important;",
            "  font-weight: var(--font-weight-normal, 400) !important;",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'] button[data-testid^='settings-nav-item-']:not([data-testid='settings-nav-item-ange-gravity']) > span {",
            "  color: var(--secondary-foreground, var(--muted-foreground, #71717A)) !important;",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'] button[data-testid^='settings-nav-item-']:not([data-testid='settings-nav-item-ange-gravity']):hover {",
            "  background: var(--sidebar-muted, var(--secondary, rgba(10, 10, 12, 0.045))) !important;",
            "  color: var(--foreground, inherit) !important;",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'][data-mgy-theme='dark'] button[data-testid^='settings-nav-item-']:not([data-testid='settings-nav-item-ange-gravity']):hover {",
            "  background: var(--sidebar-muted, var(--secondary, rgba(255, 255, 255, 0.06))) !important;",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'] button[data-testid='settings-nav-item-ange-gravity'] {",
            "  background: var(--sidebar-secondary, var(--secondary, rgba(10, 10, 12, 0.075))) !important;",
            "  color: var(--foreground, #0A0A0C) !important;",
            "  font-weight: var(--font-weight-medium, 500) !important;",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'] button[data-testid='settings-nav-item-ange-gravity'] > span {",
            "  color: var(--foreground, #0A0A0C) !important;",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'][data-mgy-theme='dark'] button[data-testid='settings-nav-item-ange-gravity'],",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'][data-mgy-theme='dark'] button[data-testid='settings-nav-item-ange-gravity'] > span {",
            "  color: var(--foreground, #F4F4F5) !important;",
            "}",
            "[data-testid='settings-sidebar'][data-mgy-ange-active='1'][data-mgy-theme='dark'] button[data-testid='settings-nav-item-ange-gravity'] {",
            "  background: var(--sidebar-secondary, var(--secondary, rgba(255, 255, 255, 0.1))) !important;",
            "}",
            "#mgy-ange-settings-panel {",
            "  --mgy-a-fg: var(--foreground, #0A0A0C);",
            "  --mgy-a-muted: var(--muted-foreground, #71717A);",
            "  --mgy-a-card: var(--card, #FFFFFF);",
            "  --mgy-a-surface: var(--secondary, #F4F4F5);",
            "  --mgy-a-surface-hover: rgba(10, 10, 12, 0.06);",
            "  --mgy-a-border: var(--border, rgba(10, 10, 12, 0.1));",
            "  --mgy-a-focus-border: rgba(10, 10, 12, 0.28);",
            "  --mgy-a-focus-ring: rgba(10, 10, 12, 0.08);",
            "  --mgy-a-accent-bg: #18181B;",
            "  --mgy-a-accent-fg: #FFFFFF;",
            "  width: 100%;",
            "  max-width: 720px;",
            "  margin: 0 auto;",
            "  padding: 8px;",
            "  box-sizing: border-box;",
            "  font-family: inherit;",
            "  color: var(--mgy-a-fg);",
            "}",
            "html.dark #mgy-ange-settings-panel, body.dark #mgy-ange-settings-panel, html.theme-dark #mgy-ange-settings-panel, body.theme-dark #mgy-ange-settings-panel, html[style*='color-scheme: dark'] #mgy-ange-settings-panel, #mgy-ange-settings-panel[data-mgy-theme='dark'] {",
            "  --mgy-a-fg: var(--foreground, #EDF2F7);",
            "  --mgy-a-muted: var(--muted-foreground, #94A3B8);",
            "  --mgy-a-card: var(--card, #263449);",
            "  --mgy-a-surface: var(--secondary, rgba(74, 93, 128, 0.34));",
            "  --mgy-a-surface-hover: rgba(148, 179, 218, 0.14);",
            "  --mgy-a-border: var(--card-border, rgba(148, 179, 218, 0.32));",
            "  --mgy-a-focus-border: rgba(45, 212, 191, 0.55);",
            "  --mgy-a-focus-ring: rgba(45, 212, 191, 0.22);",
            "  --mgy-a-accent-bg: #EDF2F7;",
            "  --mgy-a-accent-fg: #0F172A;",
            "}",
            "#mgy-ange-settings-panel.is-embedded {",
            "  max-width: none;",
            "  margin: 0;",
            "  padding: 0;",
            "}",
            "#mgy-ange-settings-panel.is-embedded .mgy-ange-header { display: none; }",
            "#mgy-ange-settings-panel.is-embedded .mgy-ange-section:last-child { margin-bottom: 0; }",
            "#mgy-ange-settings-panel .mgy-ange-header { margin-bottom: 16px; }",
            "#mgy-ange-settings-panel .mgy-ange-title {",
            "  margin: 0 0 8px 0;",
            "  font-size: calc(1.375rem * var(--app-font-scale, 1));",
            "  line-height: calc(1.875rem * var(--app-font-scale, 1));",
            "  font-weight: 600;",
            "  letter-spacing: -0.02em;",
            "  color: var(--mgy-a-fg);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-subtitle {",
            "  margin: 0;",
            "  font-size: var(--text-base, calc(0.875rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1.375rem * var(--app-font-scale, 1));",
            "  color: var(--mgy-a-muted);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-section { margin-bottom: 16px; }",
            "#mgy-ange-settings-panel .mgy-ange-sec-title {",
            "  margin: 0 0 8px 8px;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1rem * var(--app-font-scale, 1));",
            "  font-weight: 500;",
            "  color: var(--mgy-a-muted);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-card {",
            "  background: var(--mgy-a-card);",
            "  border: 1px solid var(--mgy-a-border);",
            "  border-radius: var(--agy-radius-card, 19px);",
            "  overflow: hidden;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-row {",
            "  display: flex;",
            "  align-items: center;",
            "  justify-content: space-between;",
            "  gap: 8px;",
            "  padding: 8px;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-row-col {",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: 8px;",
            "  padding: 8px;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-row-head {",
            "  display: flex;",
            "  align-items: flex-start;",
            "  justify-content: space-between;",
            "  gap: 8px;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-copy { flex: 1 1 auto; min-width: 0; }",
            "#mgy-ange-settings-panel .mgy-ange-label {",
            "  font-size: var(--text-base, calc(0.875rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1.25rem * var(--app-font-scale, 1));",
            "  font-weight: 500;",
            "  color: var(--mgy-a-fg);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-desc {",
            "  margin-top: 3px;",
            "  font-size: calc(0.8125rem * var(--app-font-scale, 1));",
            "  line-height: calc(1.2rem * var(--app-font-scale, 1));",
            "  color: var(--mgy-a-muted);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-select-wrap {",
            "  position: relative;",
            "  flex: 0 0 auto;",
            "  display: inline-flex;",
            "  align-items: center;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-select-trigger {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  min-width: 176px;",
            "  height: 34px;",
            "  padding: 0 8px;",
            "  border: 1px solid var(--mgy-a-border);",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  background: var(--mgy-a-card);",
            "  color: var(--mgy-a-fg);",
            "  font-family: inherit;",
            "  font-size: calc(0.8125rem * var(--app-font-scale, 1));",
            "  line-height: 1.2;",
            "  font-weight: 500;",
            "  cursor: pointer;",
            "  outline: none;",
            "  box-sizing: border-box;",
            "  display: inline-flex;",
            "  align-items: center;",
            "  justify-content: space-between;",
            "  gap: 8px;",
            "  transition: border-color 140ms ease, background-color 140ms ease, box-shadow 140ms ease;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-select-trigger:hover { background: var(--mgy-a-surface); }",
            "#mgy-ange-settings-panel .mgy-ange-select-trigger.is-open { background: var(--mgy-a-surface); border-color: var(--mgy-a-focus-border); }",
            "#mgy-ange-settings-panel .mgy-ange-select-trigger:focus-visible {",
            "  outline: none;",
            "  border-color: var(--mgy-a-focus-border);",
            "  box-shadow: 0 0 0 2px var(--mgy-a-focus-ring);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-select-label {",
            "  flex: 1 1 auto;",
            "  min-width: 0;",
            "  text-align: left;",
            "  white-space: nowrap;",
            "  overflow: hidden;",
            "  text-overflow: ellipsis;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-select-chevron {",
            "  flex: 0 0 auto;",
            "  pointer-events: none;",
            "  color: var(--mgy-a-muted);",
            "  transition: transform 150ms cubic-bezier(0.16, 1, 0.3, 1);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-select-trigger.is-open .mgy-ange-select-chevron {",
            "  transform: rotate(180deg);",
            "}",
            "#mgy-ange-dismiss-popover {",
            "  position: fixed;",
            "  z-index: 100010;",
            "  box-sizing: border-box;",
            "  font-family: inherit;",
            "  background: var(--card, #FFFFFF);",
            "  color: var(--foreground, #0A0A0C);",
            "  border: 1px solid var(--border, rgba(10, 10, 12, 0.1));",
            "  border-radius: var(--agy-radius-card, 19px);",
            "  box-shadow: 0 10px 28px -6px rgba(0, 0, 0, 0.12), 0 4px 10px -4px rgba(0, 0, 0, 0.06);",
            "  padding: 8px;",
            "  min-width: calc(184px * var(--app-font-scale, 1));",
            "  max-width: min(calc(280px * var(--app-font-scale, 1)), calc(100vw - 16px));",
            "  max-height: min(360px, calc(100dvh - 16px));",
            "  overflow-y: auto;",
            "  scrollbar-width: none;",
            "  -ms-overflow-style: none;",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: 4px;",
            "  outline: none;",
            "}",
            "#mgy-ange-dismiss-popover[data-mgy-theme='dark'], html.dark #mgy-ange-dismiss-popover, body.dark #mgy-ange-dismiss-popover, body.theme-dark #mgy-ange-dismiss-popover, html[style*='color-scheme: dark'] #mgy-ange-dismiss-popover {",
            "  background: var(--popover, #2B3B52);",
            "  color: var(--popover-foreground, #EDF2F7);",
            "  border-color: rgba(148, 179, 218, 0.38);",
            "  box-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);",
            "}",
            "#mgy-ange-dismiss-popover .mgy-ange-select-option {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: none;",
            "  margin: 0;",
            "  width: 100%;",
            "  min-height: 30px;",
            "  padding: 6px 10px;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  background: transparent;",
            "  color: inherit;",
            "  font-family: inherit;",
            "  font-size: calc(0.8125rem * var(--app-font-scale, 1));",
            "  line-height: 1.25;",
            "  font-weight: 400;",
            "  text-align: left;",
            "  cursor: pointer;",
            "  outline: none;",
            "  box-sizing: border-box;",
            "  display: flex;",
            "  align-items: center;",
            "  justify-content: space-between;",
            "  gap: 8px;",
            "  transition: background-color 120ms ease, color 120ms ease;",
            "}",
            "#mgy-ange-dismiss-popover .mgy-ange-select-option:hover, #mgy-ange-dismiss-popover .mgy-ange-select-option:focus-visible {",
            "  background: var(--secondary, rgba(10, 10, 12, 0.06));",
            "  outline: none;",
            "}",
            "#mgy-ange-dismiss-popover[data-mgy-theme='dark'] .mgy-ange-select-option:hover, #mgy-ange-dismiss-popover[data-mgy-theme='dark'] .mgy-ange-select-option:focus-visible, html.dark #mgy-ange-dismiss-popover .mgy-ange-select-option:hover, body.dark #mgy-ange-dismiss-popover .mgy-ange-select-option:hover, body.theme-dark #mgy-ange-dismiss-popover .mgy-ange-select-option:hover, html[style*='color-scheme: dark'] #mgy-ange-dismiss-popover .mgy-ange-select-option:hover {",
            "  background: var(--secondary, rgba(74, 93, 128, 0.34));",
            "}",
            "#mgy-ange-dismiss-popover .mgy-ange-select-option.is-selected {",
            "  font-weight: 500;",
            "  background: var(--secondary, rgba(10, 10, 12, 0.045));",
            "}",
            "#mgy-ange-dismiss-popover[data-mgy-theme='dark'] .mgy-ange-select-option.is-selected, html.dark #mgy-ange-dismiss-popover .mgy-ange-select-option.is-selected, body.dark #mgy-ange-dismiss-popover .mgy-ange-select-option.is-selected, body.theme-dark #mgy-ange-dismiss-popover .mgy-ange-select-option.is-selected, html[style*='color-scheme: dark'] #mgy-ange-dismiss-popover .mgy-ange-select-option.is-selected {",
            "  background: var(--onyx-selected, rgba(74, 93, 128, 0.38));",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-radius-controls {",
            "  display: flex;",
            "  align-items: center;",
            "  justify-content: space-between;",
            "  flex-wrap: wrap;",
            "  gap: 8px;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-seg-group {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  gap: 2px;",
            "  padding: 3px;",
            "  background: var(--mgy-a-surface);",
            "  border: 1px solid var(--mgy-a-border);",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  box-sizing: border-box;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-seg-btn {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: none;",
            "  background: transparent;",
            "  color: var(--mgy-a-muted);",
            "  height: 28px;",
            "  padding: 0 8px;",
            "  border-radius: max(0px, calc(var(--agy-radius-field, 18px) - 3px));",
            "  font-family: inherit;",
            "  font-size: calc(0.8125rem * var(--app-font-scale, 1));",
            "  font-weight: 500;",
            "  cursor: pointer;",
            "  outline: none;",
            "  white-space: nowrap;",
            "  transition: background-color 140ms ease, color 140ms ease, box-shadow 140ms ease;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-seg-btn:hover { color: var(--mgy-a-fg); }",
            "#mgy-ange-settings-panel .mgy-ange-seg-btn:focus-visible { outline: none; box-shadow: 0 0 0 2px var(--mgy-a-focus-ring); }",
            "#mgy-ange-settings-panel .mgy-ange-seg-btn.is-active {",
            "  background: var(--mgy-a-card);",
            "  color: var(--mgy-a-fg);",
            "  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-stepper {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  height: 34px;",
            "  border: 1px solid var(--mgy-a-border);",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  background: var(--mgy-a-card);",
            "  overflow: hidden;",
            "  box-sizing: border-box;",
            "  transition: border-color 140ms ease, box-shadow 140ms ease;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-stepper:focus-within {",
            "  border-color: var(--mgy-a-focus-border);",
            "  box-shadow: 0 0 0 2px var(--mgy-a-focus-ring);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-step-btn {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: none;",
            "  background: transparent;",
            "  color: var(--mgy-a-fg);",
            "  width: 34px;",
            "  height: 100%;",
            "  display: inline-flex;",
            "  align-items: center;",
            "  justify-content: center;",
            "  font-size: calc(0.9375rem * var(--app-font-scale, 1));",
            "  font-family: inherit;",
            "  cursor: pointer;",
            "  outline: none;",
            "  transition: background-color 120ms ease;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-step-btn:hover:not([disabled]) { background: var(--mgy-a-surface); }",
            "#mgy-ange-settings-panel .mgy-ange-step-btn:focus-visible { outline: none; background: var(--mgy-a-surface); }",
            "#mgy-ange-settings-panel .mgy-ange-step-btn[disabled] { opacity: 0.35; cursor: not-allowed; }",
            "#mgy-ange-settings-panel .mgy-ange-step-val {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  gap: 2px;",
            "  padding: 0 8px;",
            "  height: 100%;",
            "  border-left: 1px solid var(--mgy-a-border);",
            "  border-right: 1px solid var(--mgy-a-border);",
            "  font-variant-numeric: tabular-nums;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-radius-input {",
            "  width: 30px;",
            "  border: none;",
            "  background: transparent;",
            "  color: var(--mgy-a-fg);",
            "  font-family: inherit;",
            "  font-size: calc(0.8125rem * var(--app-font-scale, 1));",
            "  font-weight: 500;",
            "  text-align: right;",
            "  outline: none;",
            "  box-shadow: none;",
            "  font-variant-numeric: tabular-nums;",
            "  appearance: textfield;",
            "  -webkit-appearance: none;",
            "  -moz-appearance: textfield;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-radius-input:focus,",
            "#mgy-ange-settings-panel .mgy-ange-radius-input:focus-visible {",
            "  outline: none;",
            "  box-shadow: none;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-radius-input::-webkit-outer-spin-button,",
            "#mgy-ange-settings-panel .mgy-ange-radius-input::-webkit-inner-spin-button { -webkit-appearance: none; appearance: none; margin: 0; display: none; }",
            "#mgy-ange-settings-panel .mgy-ange-unit {",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  color: var(--mgy-a-muted);",
            "  user-select: none;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-reset-btn {",
            "  appearance: none;",
            "  -webkit-appearance: none;",
            "  border: 1px solid var(--mgy-a-border);",
            "  background: transparent;",
            "  color: var(--mgy-a-muted);",
            "  height: 28px;",
            "  padding: 4px 8px;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  font-family: inherit;",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  font-weight: 500;",
            "  cursor: pointer;",
            "  outline: none;",
            "  white-space: nowrap;",
            "  transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease, box-shadow 140ms ease;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-reset-btn:hover { background: var(--mgy-a-surface); color: var(--mgy-a-fg); }",
            "#mgy-ange-settings-panel .mgy-ange-reset-btn:focus-visible { outline: none; border-color: var(--mgy-a-focus-border); box-shadow: 0 0 0 2px var(--mgy-a-focus-ring); }",
            "#mgy-ange-settings-panel .mgy-ange-divider { height: 1px; background: var(--mgy-a-border); }",
            "#mgy-ange-settings-panel .mgy-ange-preview-bar {",
            "  display: flex;",
            "  align-items: center;",
            "  justify-content: space-between;",
            "  gap: 8px;",
            "  padding: 8px;",
            "  flex-wrap: wrap;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-preview-summary {",
            "  font-size: var(--text-sm, calc(0.75rem * var(--app-font-scale, 1)));",
            "  line-height: calc(1.125rem * var(--app-font-scale, 1));",
            "  color: var(--mgy-a-muted);",
            "  font-variant-numeric: tabular-nums;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-preview-panel {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  padding: 8px;",
            "  background: var(--mgy-a-surface);",
            "  border: 1px solid var(--mgy-a-border);",
            "  border-radius: var(--agy-radius-panel, 21px);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-preview-card {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  gap: 8px;",
            "  padding: 8px;",
            "  background: var(--mgy-a-card);",
            "  border: 1px solid var(--mgy-a-border);",
            "  border-radius: var(--agy-radius-card, 19px);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-preview-lines {",
            "  display: flex;",
            "  flex-direction: column;",
            "  gap: 5px;",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-preview-line {",
            "  height: 5px;",
            "  width: 54px;",
            "  border-radius: var(--agy-radius-micro, 8px);",
            "  background: var(--mgy-a-border);",
            "}",
            "#mgy-ange-settings-panel .mgy-ange-preview-line.is-short { width: 34px; }",
            "#mgy-ange-settings-panel .mgy-ange-preview-btn {",
            "  display: inline-flex;",
            "  align-items: center;",
            "  justify-content: center;",
            "  height: 24px;",
            "  padding: 0 10px;",
            "  background: var(--mgy-a-accent-bg);",
            "  color: var(--mgy-a-accent-fg);",
            "  font-size: var(--text-xs, calc(0.6875rem * var(--app-font-scale, 1)));",
            "  font-weight: 500;",
            "  border-radius: var(--agy-radius-field, 18px);",
            "  user-select: none;",
            "}",
            "/* Projects tab full-width aligned indented rows + running task blue dot + animated folder indicator */",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-sidebar-row-id].pl-5,",
            ".bg-sidebar [data-sidebar-row-id].pl-5 {",
            "  padding-left: 0 !important;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-sidebar-row-id].pl-5 [data-testid='conversation-row-sidebar'],",
            ".bg-sidebar [data-sidebar-row-id].pl-5 [data-testid='conversation-row-sidebar'] {",
            "  padding-left: 30px !important;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-sidebar-row-id]:not(.pl-5) [data-testid='conversation-row-sidebar'][data-mgy-running='1']:not(.pl-\\[30px\\]),",
            ".bg-sidebar [data-sidebar-row-id]:not(.pl-5) [data-testid='conversation-row-sidebar'][data-mgy-running='1']:not(.pl-\\[30px\\]) {",
            "  padding-left: 26px !important;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1'],",
            ".bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1'] {",
            "  position: relative;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            ".bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before {",
            "  content: '';",
            "  position: absolute;",
            "  left: 13px;",
            "  top: 50%;",
            "  width: 6px;",
            "  height: 6px;",
            "  border-radius: 9999px;",
            "  background: var(--primary, #0F766E);",
            "  transform: translateY(-50%);",
            "  pointer-events: none;",
            "  z-index: 2;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            ".bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after {",
            "  content: '';",
            "  position: absolute;",
            "  left: 13px;",
            "  top: 50%;",
            "  width: 6px;",
            "  height: 6px;",
            "  border-radius: 9999px;",
            "  background: rgba(15, 118, 110, 0.55);",
            "  transform: translateY(-50%) scale(1);",
            "  transform-origin: center;",
            "  pointer-events: none;",
            "  z-index: 1;",
            "  animation: mgy-blue-dot-ripple 1.8s ease-out infinite;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-sidebar-row-id]:not(.pl-5) [data-testid='conversation-row-sidebar'][data-mgy-running='1']:not(.pl-\\[30px\\])::before,",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] [data-sidebar-row-id]:not(.pl-5) [data-testid='conversation-row-sidebar'][data-mgy-running='1']:not(.pl-\\[30px\\])::after,",
            ".bg-sidebar [data-sidebar-row-id]:not(.pl-5) [data-testid='conversation-row-sidebar'][data-mgy-running='1']:not(.pl-\\[30px\\])::before,",
            ".bg-sidebar [data-sidebar-row-id]:not(.pl-5) [data-testid='conversation-row-sidebar'][data-mgy-running='1']:not(.pl-\\[30px\\])::after {",
            "  left: 11px;",
            "}",
            "html.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "body.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "html.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "body.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "html[style*='color-scheme: dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "[data-theme='dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-theme='dark'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "html.dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "body.dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "html.theme-dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "body.theme-dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "html[style*='color-scheme: dark'] .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            "[data-theme='dark'] .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before,",
            ".bg-sidebar[data-mgy-theme='dark'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::before {",
            "  background: var(--primary, #2DD4BF);",
            "}",
            "html.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "body.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "html.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "body.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "html[style*='color-scheme: dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "[data-theme='dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-theme='dark'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "html.dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "body.dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "html.theme-dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "body.theme-dark .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "html[style*='color-scheme: dark'] .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "[data-theme='dark'] .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            ".bg-sidebar[data-mgy-theme='dark'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after {",
            "  background: rgba(45, 212, 191, 0.55);",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'],",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate {",
            "  color: var(--primary, #0F766E) !important;",
            "  font-weight: var(--font-weight-normal, 400) !important;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate > .text-muted-foreground,",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate > .text-muted-foreground {",
            "  color: var(--muted-foreground) !important;",
            "  font-weight: 400 !important;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon'],",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon'] {",
            "  position: relative;",
            "  overflow: visible !important;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon'] > span,",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon'] > span {",
            "  z-index: 1;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after {",
            "  content: '';",
            "  position: absolute;",
            "  inset: -1px;",
            "  border-radius: 9999px;",
            "  border: 1px solid rgba(15, 118, 110, 0.32);",
            "  background: rgba(15, 118, 110, 0.09);",
            "  pointer-events: none;",
            "  z-index: 0;",
            "  animation: mgy-folder-ripple 2.2s cubic-bezier(0.16, 1, 0.3, 1) infinite;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg {",
            "  color: var(--primary, #0F766E) !important;",
            "  animation: mgy-folder-blue-pulse 2.2s ease-in-out infinite;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'][data-project-icon='folder'] svg path,",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'][data-project-icon='folder'] svg path {",
            "  d: path('M172.31-180Q142-180 121-201t-21-51.31V-707.69Q100-738 121-759t51.31-21H362q14.46 0 27.81 5.62T413-758.92L471.92-700H787.69Q818-700 839-679t21 51.31v375.38Q860-222 839-201t-51.31 21H172.31Z') !important;",
            "  fill: currentColor !important;",
            "}",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'][data-project-icon='folder'][aria-expanded='true'] svg path,",
            ".bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'][data-project-icon='folder'][aria-expanded='true'] svg path {",
            "  d: path('M170-180q-29.15 0-49.58-20.42T100-250V-707.69q0-29.15 21.58-50.73T172.31-780H362q14.46 0 27.81 5.62T413-758.92L471.92-700H826.54q12.77 0 21.38 8.62T856.54-670t-8.62 21.38T826.54-640H447.38l-80-80H172.31q-5.39 0-8.85 3.46T160-707.69V-240q0-5.39 2.12-4.04t5.58 3.27l77.85-259.92q7.23-23.31 26.62-37.46t43.08-14.15H829.69q36.77 0 58.35 29.23t11.35 63.77L830.46-229.69q-6.85 22.54-25.65 36.11T763.08-180H170Z') !important;",
            "  fill: currentColor !important;",
            "}",
            "html.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "body.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "html.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "body.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "html[style*='color-scheme: dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "[data-theme='dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "html.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "body.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "html.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "body.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "html[style*='color-scheme: dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "[data-theme='dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            ".bg-sidebar[data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after {",
            "  border-color: rgba(45, 212, 191, 0.36);",
            "  background: rgba(45, 212, 191, 0.10);",
            "}",
            "html.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "body.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "html.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "body.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "html[style*='color-scheme: dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "[data-theme='dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "html.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "body.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "html.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "body.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "html[style*='color-scheme: dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "[data-theme='dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "html.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'],",
            "body.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'],",
            "html.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'],",
            "body.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'],",
            "html[style*='color-scheme: dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'],",
            "[data-theme='dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'],",
            ".bg-sidebar[data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'],",
            "html.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "body.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "html.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "body.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "html[style*='color-scheme: dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            "[data-theme='dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] .truncate,",
            ".bg-sidebar[data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'] .truncate {",
            "  color: var(--primary, #2DD4BF) !important;",
            "}",
            "html.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "body.dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "html.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "body.theme-dark [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "html[style*='color-scheme: dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "[data-theme='dark'] [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "[" + MOBILE_SIDEBAR_ATTR + "='1'][data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "html.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "body.dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "html.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "body.theme-dark .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "html[style*='color-scheme: dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "[data-theme='dark'] .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            ".bg-sidebar[data-mgy-theme='dark'] button[data-testid='project-header'][data-mgy-has-running='1'] svg {",
            "  color: var(--primary, #2DD4BF) !important;",
            "  animation: mgy-folder-blue-pulse-dark 1.9s ease-in-out infinite;",
            "}",
            "@keyframes mgy-blue-dot-ripple {",
            "  0% { opacity: 0.72; transform: translateY(-50%) scale(1); }",
            "  70% { opacity: 0; transform: translateY(-50%) scale(2.6); }",
            "  100% { opacity: 0; transform: translateY(-50%) scale(2.6); }",
            "}",
            "@keyframes mgy-task-dot-ripple {",
            "  0% { opacity: 0.72; transform: scale(1); }",
            "  70% { opacity: 0; transform: scale(2.6); }",
            "  100% { opacity: 0; transform: scale(2.6); }",
            "}",
            "@keyframes mgy-folder-ripple {",
            "  0% { opacity: 0.46; transform: scale(0.9); }",
            "  72% { opacity: 0; transform: scale(1.42); }",
            "  100% { opacity: 0; transform: scale(1.42); }",
            "}",
            "@keyframes mgy-folder-blue-pulse {",
            "  0%, 100% { color: #0F766E; opacity: 1; filter: drop-shadow(0 0 1px rgba(15, 118, 110, 0.10)); }",
            "  50% { color: #14B8A6; opacity: 1; filter: drop-shadow(0 0 3px rgba(15, 118, 110, 0.24)); }",
            "}",
            "@keyframes mgy-folder-blue-pulse-dark {",
            "  0%, 100% { color: #2DD4BF; opacity: 1; filter: drop-shadow(0 0 1px rgba(45, 212, 191, 0.12)); }",
            "  50% { color: #5EEAD4; opacity: 1; filter: drop-shadow(0 0 3px rgba(45, 212, 191, 0.28)); }",
            "}",
            "@keyframes mgy-task-pulse {",
            "  0%, 100% { opacity: 1; transform: scale(1); }",
            "  50% { opacity: 0.35; transform: scale(0.84); }",
            "}",
            "@media (prefers-reduced-motion: reduce) {",
            "  #" + PANEL_ID + " .mgy-dot-running,",
            "  #" + PANEL_ID + " .mgy-dot-running::after,",
            "  [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "  [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "  [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] svg,",
            "  .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "  .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "  .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] svg { animation: none !important; }",
            "  #" + PANEL_ID + " .mgy-dot-running::after,",
            "  [" + MOBILE_SIDEBAR_ATTR + "='1'] button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "  [" + MOBILE_SIDEBAR_ATTR + "='1'] [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after,",
            "  .bg-sidebar button[data-testid='project-header'][data-mgy-has-running='1'] [data-testid='project-header-icon']::after,",
            "  .bg-sidebar [data-testid='conversation-row-sidebar'][data-mgy-running='1']::after { opacity: 0; }",
            "}"
          ].join("\n");
          (document.head || document.documentElement).appendChild(style);
        }

        function parseCssColorRgb(str) {
          if (!str || typeof str !== "string") return null;
          var m = /rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)(?:\s*,\s*([0-9.]+))?\s*\)/i.exec(str);
          if (!m) return null;
          var alpha = m[4] === undefined ? 1 : parseFloat(m[4]);
          if (isNaN(alpha) || alpha < 0.05) return null;
          return [parseInt(m[1], 10), parseInt(m[2], 10), parseInt(m[3], 10)];
        }

        function detectDarkTheme(sidebar) {
          var docEl = document.documentElement;
          var body = document.body;
          if (docEl && (docEl.classList.contains("dark") || docEl.classList.contains("theme-dark") || docEl.getAttribute("data-theme") === "dark" || (docEl.style && docEl.style.colorScheme === "dark"))) return true;
          if (body && (body.classList.contains("dark") || body.classList.contains("theme-dark") || body.getAttribute("data-theme") === "dark")) return true;
          var cur = sidebar || body;
          for (var depth = 0; cur && depth < 6; depth++) {
            try {
              var bg = window.getComputedStyle(cur).backgroundColor;
              var rgb = parseCssColorRgb(bg);
              if (rgb) {
                var luma = 0.299 * rgb[0] + 0.587 * rgb[1] + 0.114 * rgb[2];
                return luma < 128;
              }
            } catch (_) {}
            cur = cur.parentElement;
          }
          return false;
        }

        var lastDesktopThemeEffective = "";
        var lastDesktopThemePosted = "";
        function syncDesktopThemePreferenceToGateway(isDark) {
          try {
            var body = document.body;
            if (!body) return;
            var hasExplicitBodyTheme = body.classList.contains("theme-dark") || body.classList.contains("theme-light");
            if (!hasExplicitBodyTheme) return;
            var effective = isDark ? "dark" : "light";
            var osDark = Boolean(window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
            var changedRuntime = lastDesktopThemeEffective !== "" && lastDesktopThemeEffective !== effective;
            lastDesktopThemeEffective = effective;

            try {
              if (typeof localStorage !== "undefined" && localStorage && typeof localStorage.setItem === "function") {
                localStorage.setItem("mgy_ag_live_theme_v1", effective);
                localStorage.setItem("antigravity_theme", effective);
                var alignedMode = effective === (osDark ? "dark" : "light") ? "system" : effective;
                if (changedRuntime || localStorage.getItem("mgy_ui_theme_explicit_v1") !== "1") {
                  localStorage.setItem("mgy_ui_theme_v1", changedRuntime ? effective : alignedMode);
                }
              }
            } catch (_) {}

            if (!changedRuntime) return;
            var nextPref = effective;
            if (nextPref === lastDesktopThemePosted) return;
            lastDesktopThemePosted = nextPref;

            try {
              document.cookie = "mgy_theme=" + nextPref + "; Path=/; Max-Age=31536000; SameSite=Lax" + (location.protocol === "https:" ? "; Secure" : "");
            } catch (_) {}
            if (typeof fetch === "function") {
              fetch("/gateway/ui-preferences", {
                method: "POST",
                credentials: "same-origin",
                keepalive: true,
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ appTheme: nextPref })
              }).catch(function() {});
            }
          } catch (_) {}
        }

        function syncHostTheme(sidebar, host) {
          var isDark = detectDarkTheme(sidebar);
          var target = isDark ? "dark" : "light";
          if (sidebar && sidebar.getAttribute("data-mgy-theme") !== target) {
            sidebar.setAttribute("data-mgy-theme", target);
          }
          if (host && host.getAttribute("data-mgy-theme") !== target) {
            host.setAttribute("data-mgy-theme", target);
          }
          syncDesktopThemePreferenceToGateway(isDark);
        }

        function replaceBrandWordmarkText(raw) {
          var trimmed = String(raw || "").trim();
          if (!trimmed) return null;
          var m = BRAND_WORDMARK_EXACT_RE.exec(trimmed);
          if (!m) return null;
          var replacement = BRAND_NAME + (m[2] || "");
          return raw.replace(trimmed, replacement);
        }

        function syncDocumentTitle() {
          try {
            var cur = String(document.title || "").trim();
            if (!cur) return;
            var exact = BRAND_WORDMARK_EXACT_RE.exec(cur);
            if (exact) {
              var nextExact = BRAND_NAME + (exact[2] || "");
              if (document.title !== nextExact) document.title = nextExact;
              return;
            }
            if (BRAND_TITLE_SUFFIX_RE.test(cur)) {
              var next = cur.replace(BRAND_TITLE_SUFFIX_RE, function(_, sep, _brand, envSuffix) {
                return sep + BRAND_NAME + (envSuffix || "");
              });
              if (next !== document.title) document.title = next;
            }
          } catch (_) {}
        }

        function findSidebar() {
          var list = document.querySelectorAll(".bg-sidebar");
          if (list && list.length > 0) {
            if (list.length === 1) return list[0];
            var topLevel = [];
            for (var i = 0; i < list.length; i++) {
              var el = list[i];
              var p = el.parentElement;
              var nested = false;
              while (p) {
                if (p.classList && p.classList.contains("bg-sidebar")) {
                  nested = true;
                  break;
                }
                p = p.parentElement;
              }
              if (!nested) topLevel.push(el);
            }
            var pool = topLevel.length > 0 ? topLevel : list;
            for (var j = 0; j < pool.length; j++) {
              var cand = pool[j];
              if (
                cand.querySelector('[data-testid="sidebar-navigation-items"]') ||
                cand.querySelector('[data-testid="conversation-list-sidebar"]') ||
                cand.querySelector('[data-sidebar-scroll-container="true"]')
              ) {
                return cand;
              }
            }
            for (var k = 0; k < pool.length; k++) {
              var cand2 = pool[k];
              if (
                findFirstMatchingElement(cand2, NEW_CONV_RE, NAV_BTN_SELECTOR, true) ||
                findFirstMatchingElement(cand2, EXT_RE, NAV_BTN_SELECTOR, true)
              ) {
                return cand2;
              }
            }
            return pool[0] || null;
          }
          // Mobile viewport /desktop/ home ([data-testid="mobile-layout"] -> Q7d scroll container)
          var mobileLayout = document.querySelector('[data-testid="mobile-layout"]');
          if (mobileLayout) {
            var mobileScroll = mobileLayout.querySelector('[data-sidebar-scroll-container="true"]');
            if (
              mobileScroll &&
              (mobileScroll.querySelector('[data-testid="conversation-list-sidebar"]') ||
               mobileScroll.querySelector('[data-testid="sidebar-navigation-items"]'))
            ) {
              if (mobileScroll.getAttribute(MOBILE_SIDEBAR_ATTR) !== "1") {
                mobileScroll.setAttribute(MOBILE_SIDEBAR_ATTR, "1");
              }
              return mobileScroll;
            }
          }
          return null;
        }

        function isMobileHomeTitleBar(titleBar) {
          if (!titleBar || typeof titleBar.querySelector !== "function") return false;
          if (titleBar.querySelector('[data-testid="mobile-back-to-home"], [data-testid="titlebar-custom-back-button"], [data-testid="mobile-plugin-view-title"]')) {
            return false;
          }
          return Boolean(titleBar.querySelector('[data-testid="mobile-search-conversations"], [data-testid="mobile-open-settings"]'));
        }

        function syncMobileTitleBarBrand() {
          var titleBar = document.querySelector('[data-testid="mobile-title-bar"]');
          if (!titleBar) return false;
          var existingBrand = document.getElementById(MOBILE_BRAND_ID);
          if (!isMobileHomeTitleBar(titleBar)) {
            if (existingBrand && existingBrand.parentNode) {
              existingBrand.parentNode.removeChild(existingBrand);
            }
            var hiddenLogos = titleBar.querySelectorAll('[' + MOBILE_ORIG_LOGO_ATTR + '="1"]');
            for (var h = 0; h < hiddenLogos.length; h++) {
              hiddenLogos[h].removeAttribute(MOBILE_ORIG_LOGO_ATTR);
            }
            return false;
          }
          var leftSlot = titleBar.firstElementChild;
          if (!leftSlot) return false;
          var origLogo = null;
          var slotKids = leftSlot.children || [];
          for (var i = 0; i < slotKids.length; i++) {
            var ch = slotKids[i];
            if (!ch || ch.id === MOBILE_BRAND_ID) continue;
            var tag = String(ch.tagName || "").toUpperCase();
            var isSvgWrap = tag === "SVG" || (
              ch.querySelector &&
              Boolean(ch.querySelector('svg[viewBox="0 0 96 96"], svg')) &&
              !ch.querySelector("button, a, input") &&
              !(ch.textContent || "").trim()
            );
            if (isSvgWrap || (tag === "SPAN" && BRAND_WORDMARK_EXACT_RE.test((ch.textContent || "").trim()))) {
              origLogo = ch;
              break;
            }
          }
          if (origLogo && origLogo.getAttribute(MOBILE_ORIG_LOGO_ATTR) !== "1") {
            origLogo.setAttribute(MOBILE_ORIG_LOGO_ATTR, "1");
          }
          if (!existingBrand) {
            existingBrand = document.createElement("span");
            existingBrand.id = MOBILE_BRAND_ID;
            var logoImg = document.createElement("img");
            logoImg.className = "mgy-mobile-brand-logo";
            logoImg.src = "/icons/icon.svg?v=6";
            logoImg.alt = BRAND_NAME;
            logoImg.width = 20;
            logoImg.height = 20;
            var titleSpan = document.createElement("span");
            titleSpan.className = "mgy-mobile-brand-title";
            titleSpan.textContent = BRAND_NAME;
            existingBrand.appendChild(logoImg);
            existingBrand.appendChild(titleSpan);
          }
          if (existingBrand.parentElement !== leftSlot) {
            leftSlot.insertBefore(existingBrand, origLogo || leftSlot.firstChild || null);
          }
          return true;
        }

        function hasUnsyncedMobileTitleBar() {
          var titleBar = document.querySelector('[data-testid="mobile-title-bar"]');
          if (!titleBar) return false;
          var existingBrand = document.getElementById(MOBILE_BRAND_ID);
          var onHome = isMobileHomeTitleBar(titleBar);
          if (onHome) {
            if (!existingBrand || !titleBar.contains(existingBrand)) return true;
            var leftSlot = titleBar.firstElementChild;
            if (leftSlot && leftSlot.children) {
              for (var i = 0; i < leftSlot.children.length; i++) {
                var ch = leftSlot.children[i];
                if (!ch || ch.id === MOBILE_BRAND_ID) continue;
                var tag = String(ch.tagName || "").toUpperCase();
                var isSvgWrap = tag === "SVG" || (
                  ch.querySelector &&
                  Boolean(ch.querySelector('svg[viewBox="0 0 96 96"], svg')) &&
                  !ch.querySelector("button, a, input") &&
                  !(ch.textContent || "").trim()
                );
                if (isSvgWrap && ch.getAttribute(MOBILE_ORIG_LOGO_ATTR) !== "1") {
                  return true;
                }
              }
            }
            return false;
          }
          return Boolean(existingBrand && titleBar.contains(existingBrand));
        }

        function findTopBrandContainers(sidebar) {
          var out = [];
          function addUnique(el) {
            if (!el || el === document.body || el === document.documentElement) return;
            if (sidebar && (el === sidebar || el.contains(sidebar) || sidebar.contains(el))) return;
            if (el.closest && el.closest("#" + HOST_ID)) return;
            if (out.indexOf(el) === -1) out.push(el);
          }
          var ariaBtns = document.querySelectorAll("button[aria-label]");
          for (var i = 0; i < ariaBtns.length; i++) {
            var btn = ariaBtns[i];
            var aria = (btn.getAttribute("aria-label") || "").trim();
            if (!aria || !TOP_BAR_BTN_ARIA_RE.test(aria)) continue;
            var cur = btn.parentElement;
            for (var depth = 0; cur && depth < 3; depth++) {
              if (sidebar && (cur === sidebar || cur.contains(sidebar))) break;
              var hasConvLink = false;
              var subLinks = cur.querySelectorAll ? cur.querySelectorAll("a[href]") : [];
              for (var li = 0; li < subLinks.length; li++) {
                var lh = subLinks[li].getAttribute("href") || "";
                if (lh.indexOf("/c/") === 0) {
                  hasConvLink = true;
                  break;
                }
              }
              if (hasConvLink) break;
              addUnique(cur);
              if (cur.classList && (cur.classList.contains("top-0") || cur.classList.contains("z-50"))) break;
              cur = cur.parentElement;
            }
          }
          var shells = document.querySelectorAll(".agy-inset-shell");
          for (var s = 0; s < shells.length; s++) {
            var ch = shells[s].children || [];
            for (var c = 0; c < ch.length; c++) {
              var child = ch[c];
              if (child.classList && child.classList.contains("left-0") && child.classList.contains("top-0")) {
                addUnique(child);
              }
            }
          }
          var headers = document.querySelectorAll("header");
          for (var h = 0; h < headers.length; h++) {
            addUnique(headers[h]);
          }
          return out;
        }

        function syncTopBarBrandWordmark(sidebar) {
          var containers = findTopBrandContainers(sidebar);
          var changed = false;
          for (var i = 0; i < containers.length; i++) {
            var root = containers[i];
            try {
              var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
              var node;
              while ((node = walker.nextNode())) {
                var parent = node.parentElement;
                if (!parent) continue;
                if (sidebar && sidebar.contains(parent)) continue;
                if (parent.closest && parent.closest("#" + HOST_ID)) continue;
                if (parent.closest && parent.closest("#mgy-ag-engine-switcher, #mgy-ag-engine-popover")) continue;
                var nextVal = replaceBrandWordmarkText(node.nodeValue || "");
                if (nextVal !== null && nextVal !== node.nodeValue) {
                  node.nodeValue = nextVal;
                  changed = true;
                }
              }
            } catch (_) {}
          }
          return changed;
        }

        function hasUnsyncedTopBrandWordmark(sidebar) {
          var containers = findTopBrandContainers(sidebar);
          for (var i = 0; i < containers.length; i++) {
            try {
              var walker = document.createTreeWalker(containers[i], NodeFilter.SHOW_TEXT, null);
              var node;
              while ((node = walker.nextNode())) {
                var p = node.parentElement;
                if (p && p.closest && p.closest("#" + HOST_ID + ", #mgy-ag-engine-switcher, #mgy-ag-engine-popover")) continue;
                var trimmed = String(node.nodeValue || "").trim();
                if (trimmed && BRAND_WORDMARK_EXACT_RE.test(trimmed)) return true;
              }
            } catch (_) {}
          }
          return false;
        }

        function findFirstMatchingElement(root, re, selector, skipHost) {
          if (!root) return null;
          var nodes = root.querySelectorAll(selector);
          for (var i = 0; i < nodes.length; i++) {
            var el = nodes[i];
            if (skipHost && el.closest && el.closest("#" + HOST_ID)) continue;
            var txt = (el.textContent || "").trim();
            if (txt && re.test(txt)) return el;
          }
          return null;
        }

        function findProjectsLabelElement(sidebar) {
          if (!sidebar) return null;
          var candidates = sidebar.querySelectorAll("span, div, p, h1, h2, h3, h4, button, label");
          var best = null;
          for (var i = 0; i < candidates.length; i++) {
            var el = candidates[i];
            if (el.closest && el.closest("#" + HOST_ID)) continue;
            var txt = (el.textContent || "").trim();
            if (!txt || !PROJECTS_RE.test(txt)) continue;
            if (el.children && el.children.length > 0) {
              var hasMatchingChild = false;
              for (var c = 0; c < el.children.length; c++) {
                if (PROJECTS_RE.test((el.children[c].textContent || "").trim())) {
                  hasMatchingChild = true;
                  break;
                }
              }
              if (hasMatchingChild) continue;
            }
            best = el;
            break;
          }
          return best;
        }

        function findSettingsElement(sidebar) {
          if (!sidebar) return null;
          var footerRow = sidebar.querySelector("#mgy-desktop-footer-row");
          if (footerRow) return footerRow;
          var btns = sidebar.querySelectorAll("button, a");
          for (var i = btns.length - 1; i >= 0; i--) {
            var el = btns[i];
            if (el.closest && el.closest("#" + HOST_ID)) continue;
            var txt = (el.textContent || "").trim();
            if (txt && SETTINGS_RE.test(txt)) return el;
          }
          return null;
        }

        // 仅在外部左上角顶栏与侧栏顶部（新建会话 / 扩展与技能 / 任务宿主之前）更新品牌词标，绝不误伤名为 MultiGravity 的项目名或下方文本。
        function syncBrandWordmark(sidebar) {
          syncTopBarBrandWordmark(sidebar);
          if (!sidebar) return;
          var stopAnchor =
            findFirstMatchingElement(sidebar, NEW_CONV_RE, NAV_BTN_SELECTOR, true) ||
            findFirstMatchingElement(sidebar, EXT_RE, NAV_BTN_SELECTOR, true) ||
            document.getElementById(HOST_ID);
          if (!stopAnchor) return;
          var posFollowing = typeof Node !== "undefined" && Node.DOCUMENT_POSITION_FOLLOWING ? Node.DOCUMENT_POSITION_FOLLOWING : 4;
          var posContains = typeof Node !== "undefined" && Node.DOCUMENT_POSITION_CONTAINS ? Node.DOCUMENT_POSITION_CONTAINS : 8;
          var posContainedBy = typeof Node !== "undefined" && Node.DOCUMENT_POSITION_CONTAINED_BY ? Node.DOCUMENT_POSITION_CONTAINED_BY : 16;
          try {
            var walker = document.createTreeWalker(sidebar, NodeFilter.SHOW_TEXT, null);
            var node;
            while ((node = walker.nextNode())) {
              var raw = node.nodeValue || "";
              var trimmed = raw.trim();
              if (!trimmed) continue;
              var parent = node.parentElement;
              if (!parent) continue;
              if (parent.closest && parent.closest("#" + HOST_ID)) continue;
              var pos = typeof node.compareDocumentPosition === "function"
                ? node.compareDocumentPosition(stopAnchor)
                : parent.compareDocumentPosition(stopAnchor);
              if (!(pos & posFollowing) || (pos & (posContains | posContainedBy))) {
                break;
              }
              var nextVal = replaceBrandWordmarkText(raw);
              if (nextVal !== null && nextVal !== raw) {
                node.nodeValue = nextVal;
              }
            }
          } catch (_) {}
        }

        function findLCAInSidebar(sidebar, a, b) {
          var ancestors = [];
          var cur = a;
          while (cur) {
            ancestors.push(cur);
            if (cur === sidebar) break;
            cur = cur.parentElement;
          }
          cur = b;
          while (cur) {
            if (ancestors.indexOf(cur) !== -1) return cur;
            if (cur === sidebar) break;
            cur = cur.parentElement;
          }
          return sidebar;
        }

        function directChildOf(parent, descendant) {
          var cur = descendant;
          while (cur && cur.parentElement !== parent) {
            cur = cur.parentElement;
          }
          return cur && cur.parentElement === parent ? cur : null;
        }

        function containsAny(container, target) {
          return Boolean(container && target && (container === target || container.contains(target)));
        }

        function isProtectedSidebarExtra(el) {
          if (!el || el.nodeType !== 1) return false;
          if (el.id === "mgy-desktop-sidebar-extras" || el.id === "mgy-desktop-footer-row") return true;
          if (typeof el.getAttribute === "function" && el.getAttribute("data-mgy-ai-ui") === "1") return true;
          if (typeof el.querySelector === "function") {
            return Boolean(el.querySelector("#mgy-desktop-sidebar-extras, #mgy-desktop-footer-row, [data-mgy-ai-ui='1']"));
          }
          return false;
        }

        function clearStaleNativeMarkers(sidebar, settingsEl, host) {
          var marked = sidebar.querySelectorAll("[" + NATIVE_ATTR + "='1']");
          for (var i = 0; i < marked.length; i++) {
            var el = marked[i];
            if (el === host || containsAny(el, host) || containsAny(el, settingsEl) || isProtectedSidebarExtra(el)) {
              el.removeAttribute(NATIVE_ATTR);
            }
          }
        }

        function markNativeProjectSiblings(container, startBranch, settingsEl, host) {
          if (!container || !startBranch) return;
          var cur = startBranch;
          while (cur) {
            if (cur.nodeType === 1 && cur !== host && !containsAny(cur, host) && !containsAny(cur, settingsEl) && !isProtectedSidebarExtra(cur)) {
              if (cur.getAttribute(NATIVE_ATTR) !== "1") {
                cur.setAttribute(NATIVE_ATTR, "1");
              }
            }
            cur = cur.nextElementSibling;
          }
        }

        function createHostElement() {
          var host = document.createElement("div");
          host.id = HOST_ID;

          var bar = document.createElement("div");
          bar.className = "mgy-tabs-bar";
          bar.setAttribute("role", "tablist");
          bar.setAttribute("aria-label", I18N.tabsAria);

          var btnTasks = document.createElement("button");
          btnTasks.type = "button";
          btnTasks.className = "mgy-tab-btn";
          btnTasks.setAttribute("role", "tab");
          btnTasks.setAttribute("data-mgy-tab", "tasks");
          var spanTasks = document.createElement("span");
          spanTasks.textContent = I18N.tabTasks;
          var countTasks = document.createElement("span");
          countTasks.className = "mgy-tab-count";
          countTasks.id = "mgy-desktop-tasks-tab-count";
          btnTasks.appendChild(spanTasks);
          btnTasks.appendChild(countTasks);

          var btnCompleted = document.createElement("button");
          btnCompleted.type = "button";
          btnCompleted.className = "mgy-tab-btn";
          btnCompleted.setAttribute("role", "tab");
          btnCompleted.setAttribute("data-mgy-tab", "completed");
          var spanCompleted = document.createElement("span");
          spanCompleted.textContent = I18N.tabCompleted || I18N.secCompleted;
          btnCompleted.appendChild(spanCompleted);

          var btnProjects = document.createElement("button");
          btnProjects.type = "button";
          btnProjects.className = "mgy-tab-btn";
          btnProjects.setAttribute("role", "tab");
          btnProjects.setAttribute("data-mgy-tab", "projects");
          var spanProjects = document.createElement("span");
          spanProjects.textContent = I18N.tabProjects;
          btnProjects.appendChild(spanProjects);

          btnTasks.addEventListener("click", function() { setActiveTab("tasks"); });
          btnCompleted.addEventListener("click", function() { setActiveTab("completed"); });
          btnProjects.addEventListener("click", function() { setActiveTab("projects"); });

          var btnExpandProjects = document.createElement("button");
          btnExpandProjects.type = "button";
          btnExpandProjects.id = "mgy-projects-expand-toggle";
          btnExpandProjects.setAttribute("aria-expanded", "false");
          btnExpandProjects.setAttribute("aria-label", I18N.expandAllProjects || "Expand all projects");
          btnExpandProjects.setAttribute("data-mgy-tip", I18N.expandAllProjects || "Expand all projects");
          btnExpandProjects.innerHTML =
            '<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' +
            '<polyline points="6 9 12 15 18 9"/>' +
            "</svg>";
          btnExpandProjects.addEventListener("click", function(ev) {
            if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
            toggleAllProjectsExpanded();
          });

          bar.appendChild(btnTasks);
          bar.appendChild(btnCompleted);
          bar.appendChild(btnProjects);
          bar.appendChild(btnExpandProjects);

          var panel = document.createElement("div");
          panel.id = PANEL_ID;
          panel.setAttribute("role", "tabpanel");

          host.appendChild(bar);
          host.appendChild(panel);
          return host;
        }

        var AG_EXPANDED_PROJECTS_KEY = "mgy_ag_expanded_projects_v1";

        function loadAgExpandedProjects() {
          var map = Object.create(null);
          try {
            var raw = window.localStorage && window.localStorage.getItem(AG_EXPANDED_PROJECTS_KEY);
            if (raw) {
              var arr = JSON.parse(raw);
              if (Array.isArray(arr)) {
                for (var i = 0; i < arr.length; i++) {
                  if (typeof arr[i] === "string" && arr[i]) map[arr[i]] = true;
                }
              }
            }
          } catch (_) {}
          return map;
        }

        function saveAgExpandedProjects(map) {
          try {
            if (!window.localStorage) return;
            var arr = [];
            if (map && typeof map === "object") {
              var keys = Object.keys(map);
              for (var i = 0; i < keys.length; i++) {
                if (map[keys[i]] && keys[i] !== "main-section-header") arr.push(keys[i]);
              }
            }
            window.localStorage.setItem(AG_EXPANDED_PROJECTS_KEY, JSON.stringify(arr));
          } catch (_) {}
        }

        function getProjectHeaderId(hdr) {
          if (!hdr) return "";
          if (typeof hdr.closest === "function") {
            var dropWrap = hdr.closest("[data-sidebar-section-drop-id]");
            if (dropWrap) {
              var dropId = String(dropWrap.getAttribute("data-sidebar-section-drop-id") || "").trim();
              if (dropId && dropId !== "main-section-header") return dropId;
            }
            var secWrap = hdr.closest("[data-section-id]");
            if (secWrap) {
              var secId = String(secWrap.getAttribute("data-section-id") || "").trim();
              if (secId && secId !== "main-section-header") return secId;
            }
          }
          var txt = String(hdr.textContent || "").trim().replace(/\s+/g, " ");
          return txt ? "name:" + txt.slice(0, 64) : "";
        }

        function collectKnownProjectIds(sidebar) {
          var seen = Object.create(null);
          var out = [];
          var pushId = function(raw) {
            if (typeof raw !== "string") return;
            var clean = raw.trim();
            if (!clean || clean === "main-section-header" || clean.indexOf("name:") === 0 || seen[clean]) return;
            seen[clean] = true;
            out.push(clean);
          };
          try {
            var rawOrd = window.localStorage && window.localStorage.getItem("projectsOrder");
            if (rawOrd) {
              var ord = JSON.parse(rawOrd);
              if (Array.isArray(ord)) {
                for (var i = 0; i < ord.length; i++) pushId(ord[i]);
              }
            }
          } catch (_) {}
          try {
            if (typeof moveState !== "undefined" && moveState && Array.isArray(moveState.projects)) {
              for (var j = 0; j < moveState.projects.length; j++) {
                var mp = moveState.projects[j];
                if (mp && mp.id) pushId(mp.id);
              }
            }
          } catch (_) {}
          var scope = sidebar || findSidebar() || document;
          if (scope && typeof scope.querySelectorAll === "function") {
            var nodes = scope.querySelectorAll('[data-testid="conversation-list-sidebar"] [data-sidebar-section-drop-id]');
            for (var k = 0; k < nodes.length; k++) {
              pushId(nodes[k].getAttribute("data-sidebar-section-drop-id"));
            }
          }
          pushId("outside-of-project");
          return out;
        }

        function syncSidebarCollapsedStorage(collapsedIds) {
          try {
            if (!window.localStorage) return;
            var clean = [];
            var seen = Object.create(null);
            if (Array.isArray(collapsedIds)) {
              for (var i = 0; i < collapsedIds.length; i++) {
                var id = typeof collapsedIds[i] === "string" ? collapsedIds[i].trim() : "";
                if (!id || id === "main-section-header" || seen[id]) continue;
                seen[id] = true;
                clean.push(id);
              }
            }
            var nextVal = JSON.stringify(clean);
            var prevVal = window.localStorage.getItem("sidebar_collapsed_sections");
            if (prevVal !== nextVal) {
              window.localStorage.setItem("sidebar_collapsed_sections", nextVal);
              try {
                if (typeof StorageEvent === "function") {
                  window.dispatchEvent(new StorageEvent("storage", {
                    key: "sidebar_collapsed_sections",
                    oldValue: prevVal,
                    newValue: nextVal
                  }));
                }
              } catch (_) {}
            }
          } catch (_) {}
        }

        function syncProjectsExpandToggleUI(sidebar) {
          var btn = document.getElementById("mgy-projects-expand-toggle");
          if (!btn) return;
          var scope = sidebar || findSidebar() || document;
          var list = scope && typeof scope.querySelector === "function"
            ? scope.querySelector('[data-testid="conversation-list-sidebar"]')
            : null;
          var anyExpanded = false;
          if (list && typeof list.querySelectorAll === "function") {
            var hdrs = list.querySelectorAll('button[data-testid="project-header"]');
            if (hdrs.length > 0) {
              for (var i = 0; i < hdrs.length; i++) {
                if (hdrs[i].getAttribute("aria-expanded") === "true") {
                  anyExpanded = true;
                  break;
                }
              }
            } else {
              anyExpanded = state.projectsBulkMode === "expanded" || Object.keys(loadAgExpandedProjects()).length > 0;
            }
          } else {
            anyExpanded = state.projectsBulkMode === "expanded" || Object.keys(loadAgExpandedProjects()).length > 0;
          }
          btn.classList.toggle("is-expanded", anyExpanded);
          btn.setAttribute("aria-expanded", anyExpanded ? "true" : "false");
          var label = anyExpanded
            ? (I18N.collapseAllProjects || "Collapse all projects")
            : (I18N.expandAllProjects || "Expand all projects");
          btn.setAttribute("aria-label", label);
          btn.setAttribute("data-mgy-tip", label);
        }

        function clickProjectHeaderProgrammatically(hdr) {
          if (!hdr || typeof hdr.click !== "function") return;
          state.programmaticToggleDepth++;
          try {
            hdr.click();
          } finally {
            state.programmaticToggleDepth = Math.max(0, state.programmaticToggleDepth - 1);
          }
        }

        function bindProjectHeaderClickSync() {
          if (state.projectClickBound || !document || typeof document.addEventListener !== "function") return;
          state.projectClickBound = true;
          document.addEventListener("click", function(ev) {
            if (state.programmaticToggleDepth > 0) return;
            var tgt = ev && ev.target;
            if (!tgt || typeof tgt.closest !== "function") return;
            var hdr = tgt.closest('button[data-testid="project-header"]');
            if (!hdr) return;
            state.projectsBulkMode = "";
            var pid = getProjectHeaderId(hdr);
            setTimeout(function() {
              if (pid) {
                var expMap = loadAgExpandedProjects();
                var curExpanded = hdr.getAttribute("aria-expanded") === "true";
                if (curExpanded) expMap[pid] = true;
                else delete expMap[pid];
                saveAgExpandedProjects(expMap);
              }
              syncProjectsExpandToggleUI();
            }, 40);
          }, false);
        }

        function applyProjectsCollapsePolicy(sidebar) {
          var scope = sidebar || findSidebar() || document;
          var list = scope && typeof scope.querySelector === "function"
            ? scope.querySelector('[data-testid="conversation-list-sidebar"]')
            : null;
          if (!list || typeof list.querySelectorAll !== "function") return;
          var hdrs = list.querySelectorAll('button[data-testid="project-header"]');
          if (!hdrs || hdrs.length === 0) return;

          var expMap = loadAgExpandedProjects();
          var mutatedStorage = false;
          var toCollapse = [];
          var toExpand = [];

          for (var i = 0; i < hdrs.length; i++) {
            var hdr = hdrs[i];
            var pid = getProjectHeaderId(hdr);
            var isExp = hdr.getAttribute("aria-expanded") === "true";
            if (state.projectsBulkMode === "collapsed") {
              if (isExp) toCollapse.push(hdr);
              if (pid) state.seenProjectIds[pid] = true;
            } else if (state.projectsBulkMode === "expanded") {
              if (!isExp) toExpand.push(hdr);
              if (pid) {
                state.seenProjectIds[pid] = true;
                if (!expMap[pid]) {
                  expMap[pid] = true;
                  mutatedStorage = true;
                }
              }
            } else if (pid && !state.seenProjectIds[pid]) {
              state.seenProjectIds[pid] = true;
              if (!expMap[pid] && isExp) {
                toCollapse.push(hdr);
              }
            }
          }

          if (mutatedStorage) saveAgExpandedProjects(expMap);
          for (var ci = 0; ci < toCollapse.length; ci++) {
            clickProjectHeaderProgrammatically(toCollapse[ci]);
          }
          for (var ei = 0; ei < toExpand.length; ei++) {
            clickProjectHeaderProgrammatically(toExpand[ei]);
          }
          if (toCollapse.length > 0 && state.projectsBulkMode !== "expanded") {
            var known = collectKnownProjectIds(scope);
            var nextCollapsed = [];
            for (var ki = 0; ki < known.length; ki++) {
              if (!expMap[known[ki]]) nextCollapsed.push(known[ki]);
            }
            syncSidebarCollapsedStorage(nextCollapsed);
          }
          syncProjectsExpandToggleUI(scope);
        }

        function toggleAllProjectsExpanded() {
          var sidebar = findSidebar();
          var scope = sidebar || document;
          var list = scope && typeof scope.querySelector === "function"
            ? scope.querySelector('[data-testid="conversation-list-sidebar"]')
            : null;
          var hdrs = list && typeof list.querySelectorAll === "function"
            ? list.querySelectorAll('button[data-testid="project-header"]')
            : [];
          var anyExpanded = false;
          for (var i = 0; i < hdrs.length; i++) {
            if (hdrs[i].getAttribute("aria-expanded") === "true") {
              anyExpanded = true;
              break;
            }
          }
          if (hdrs.length === 0) {
            anyExpanded = state.projectsBulkMode === "expanded" || Object.keys(loadAgExpandedProjects()).length > 0;
          }

          var knownIds = collectKnownProjectIds(scope);
          if (anyExpanded) {
            state.projectsBulkMode = "collapsed";
            saveAgExpandedProjects(Object.create(null));
            syncSidebarCollapsedStorage(knownIds);
            for (var ci = 0; ci < hdrs.length; ci++) {
              if (hdrs[ci].getAttribute("aria-expanded") === "true") {
                clickProjectHeaderProgrammatically(hdrs[ci]);
              }
            }
          } else {
            state.projectsBulkMode = "expanded";
            var expMap = Object.create(null);
            for (var ki = 0; ki < knownIds.length; ki++) expMap[knownIds[ki]] = true;
            for (var hi = 0; hi < hdrs.length; hi++) {
              var pid = getProjectHeaderId(hdrs[hi]);
              if (pid) expMap[pid] = true;
            }
            saveAgExpandedProjects(expMap);
            syncSidebarCollapsedStorage([]);
            for (var ei = 0; ei < hdrs.length; ei++) {
              if (hdrs[ei].getAttribute("aria-expanded") !== "true") {
                clickProjectHeaderProgrammatically(hdrs[ei]);
              }
            }
          }

          syncProjectsExpandToggleUI(scope);
          if (state.projectsBulkSweepTimer) clearTimeout(state.projectsBulkSweepTimer);
          state.projectsBulkSweepTimer = setTimeout(function() {
            state.projectsBulkSweepTimer = null;
            applyProjectsCollapsePolicy(findSidebar());
            setTimeout(function() {
              applyProjectsCollapsePolicy(findSidebar());
            }, 140);
          }, 70);
        }

        function updateTabButtonsUI(sidebar) {
          if (!sidebar) return;
          sidebar.setAttribute("data-mgy-sidebar-tab", state.activeTab);
          var host = document.getElementById(HOST_ID);
          if (!host) return;
          var btns = host.querySelectorAll(".mgy-tab-btn");
          for (var i = 0; i < btns.length; i++) {
            var tab = btns[i].getAttribute("data-mgy-tab");
            var active = tab === state.activeTab;
            btns[i].classList.toggle("is-active", active);
            btns[i].setAttribute("aria-selected", active ? "true" : "false");
          }
          syncProjectsExpandToggleUI(sidebar);
        }

        function enforceProjectsGroupView(sidebar) {
          try {
            if (window.localStorage) {
              if (window.localStorage.getItem("projectsGroupBy") !== "project") {
                window.localStorage.setItem("projectsGroupBy", "project");
              }
              if (window.localStorage.getItem("projectsFolderSortBy") !== "last_updated") {
                window.localStorage.setItem("projectsFolderSortBy", "last_updated");
              }
            }
          } catch (_) {}
          bindProjectHeaderClickSync();
          var scope = sidebar || document;
          var list = scope && scope.querySelector ? scope.querySelector('[data-testid="conversation-list-sidebar"]') : null;
          if (!list) return;
          if (list.getAttribute("data-mgy-hide-main-sec") !== "1") {
            list.setAttribute("data-mgy-hide-main-sec", "1");
          }
          // If the hidden main-section-header was previously collapsed, expand it automatically so projects stay visible.
          var mainHdr = list.querySelector('[data-testid="section-header"][data-section-id="main-section-header"]');
          if (mainHdr && mainHdr.getAttribute("data-collapsed") === "true") {
            var toggleBtn = mainHdr.querySelector("button[aria-expanded]");
            if (toggleBtn && typeof toggleBtn.click === "function") {
              toggleBtn.click();
            }
          }
          applyProjectsCollapsePolicy(scope);
        }

        function setActiveTab(tab) {
          if (tab !== "tasks" && tab !== "completed" && tab !== "projects") return;
          var changed = state.activeTab !== tab;
          state.activeTab = tab;
          saveTab(tab);
          var sidebar = findSidebar();
          updateTabButtonsUI(sidebar);
          if (tab === "tasks" || tab === "completed") {
            renderTasksPanel(changed);
            if (changed || !state.loadedOnce) {
              fetchTrajectories(false);
            }
          } else if (tab === "projects") {
            enforceProjectsGroupView(sidebar);
            syncProjectRunningIndicators(sidebar);
          }
        }

        function renderTasksPanel(force) {
          var panel = document.getElementById(PANEL_ID);
          var classified = classifyTasks(state.itemsMap);
          var totalCount = classified.inProgress.length + classified.completedUnread.length;

          var badgeEl = document.getElementById("mgy-desktop-tasks-tab-count");
          if (badgeEl) {
            badgeEl.textContent = totalCount > 0 ? String(totalCount) : "";
          }

          if (!panel) return;

          var isCompletedTab = state.activeTab === "completed";
          var sigParts = [
            state.activeTab || "projects",
            state.loadedOnce ? "1" : "0",
            state.loading ? "1" : "0",
            state.hasError ? "1" : "0",
            state.activeRouteId || "",
            String(uiPrefsState.completedTaskDismissMinutes)
          ];
          if (isCompletedTab) {
            sigParts.push("CA:");
            for (var c = 0; c < classified.completedAll.length; c++) {
              var ca = classified.completedAll[c];
              sigParts.push(ca.id + "|" + (ca.isUnread ? "U" : "R") + "|" + ca.title + "|" + ca.projectName + "|" + formatRelativeTime(ca.sortMs || ca.lastModMs));
            }
          } else {
            sigParts.push("IP:");
            for (var i = 0; i < classified.inProgress.length; i++) {
              var ip = classified.inProgress[i];
              sigParts.push(ip.id + "|" + ip.title + "|" + ip.projectName + "|" + (ip.needsAction ? "W" : "R") + "|" + formatRelativeTime(ip.sortMs || ip.lastModMs));
            }
            sigParts.push("CU:");
            for (var j = 0; j < classified.completedUnread.length; j++) {
              var cu = classified.completedUnread[j];
              sigParts.push(cu.id + "|" + (cu.isUnread ? "U" : "R") + "|" + cu.title + "|" + cu.projectName + "|" + formatRelativeTime(cu.sortMs || cu.lastModMs));
            }
          }
          var nextSig = sigParts.join(";");
          if (!force && nextSig === state.lastRenderSig && panel.childNodes.length > 0) {
            return;
          }
          state.lastRenderSig = nextSig;
          panel.textContent = "";

          if (!state.loadedOnce && state.loading) {
            var loadingEl = document.createElement("div");
            loadingEl.className = "mgy-task-empty";
            loadingEl.textContent = I18N.loadingText;
            panel.appendChild(loadingEl);
            return;
          }

          if (!state.loadedOnce && state.hasError) {
            var retryBtn = document.createElement("button");
            retryBtn.type = "button";
            retryBtn.className = "mgy-task-retry";
            retryBtn.textContent = I18N.errorText;
            retryBtn.addEventListener("click", function() { fetchTrajectories(true); });
            panel.appendChild(retryBtn);
            return;
          }

          if (isCompletedTab) {
            if (classified.completedAll.length === 0) {
              var emptyCompletedEl = document.createElement("div");
              emptyCompletedEl.className = "mgy-task-empty";
              emptyCompletedEl.textContent = I18N.emptyCompletedText || I18N.emptyText;
              panel.appendChild(emptyCompletedEl);
              return;
            }
            var completedListWrap = document.createElement("div");
            completedListWrap.className = "mgy-task-list";
            for (var ci = 0; ci < classified.completedAll.length; ci++) {
              completedListWrap.appendChild(buildTaskRow(classified.completedAll[ci], "completed_tab"));
            }
            panel.appendChild(completedListWrap);
            return;
          }

          if (classified.inProgress.length === 0 && classified.completedUnread.length === 0) {
            var emptyEl = document.createElement("div");
            emptyEl.className = "mgy-task-empty";
            emptyEl.textContent = I18N.emptyText;
            panel.appendChild(emptyEl);
            return;
          }

          if (classified.inProgress.length > 0) {
            panel.appendChild(buildTaskSection(I18N.secInProgress, classified.inProgress, "in_progress"));
          }
          if (classified.completedUnread.length > 0) {
            panel.appendChild(buildTaskSection(I18N.secCompleted, classified.completedUnread, "completed"));
          }
        }

        function buildTaskSection(title, list, kind) {
          var sec = document.createElement("div");
          sec.className = "mgy-task-section";

          var head = document.createElement("div");
          head.className = "mgy-task-sec-head";
          var headTitle = document.createElement("span");
          headTitle.textContent = title;
          var headCount = document.createElement("span");
          headCount.className = "mgy-task-sec-count";
          headCount.textContent = String(list.length);
          head.appendChild(headTitle);
          head.appendChild(headCount);
          sec.appendChild(head);

          var listWrap = document.createElement("div");
          listWrap.className = "mgy-task-list";
          for (var i = 0; i < list.length; i++) {
            listWrap.appendChild(buildTaskRow(list[i], kind));
          }
          sec.appendChild(listWrap);
          return sec;
        }

        function buildTaskRow(item, kind) {
          var isCompletedRead = kind === "completed" && !item.isUnread;
          var isCompletedTab = kind === "completed_tab";
          var showDot = isCompletedTab ? Boolean(item.isUnread) : !isCompletedRead;
          var btn = document.createElement("button");
          btn.type = "button";
          btn.className = "mgy-task-row" + (isCompletedRead ? " is-read" : "") + (!showDot ? " is-no-dot" : "") + (state.activeRouteId === item.id ? " is-current" : "");
          btn.setAttribute("data-mgy-task-id", item.id);
          if (kind === "completed" || isCompletedTab) {
            btn.setAttribute("data-mgy-task-unread", item.isUnread ? "1" : "0");
          }

          if (showDot) {
            var dot = document.createElement("span");
            dot.className = "mgy-task-dot " + (
              (kind === "completed" || isCompletedTab)
                ? "mgy-dot-unread"
                : (item.needsAction ? "mgy-dot-waiting" : "mgy-dot-running")
            );
            btn.appendChild(dot);
          }

          var body = document.createElement("span");
          body.className = "mgy-task-body";

          var titleEl = document.createElement("span");
          titleEl.className = "mgy-task-title";
          titleEl.textContent = item.title;
          body.appendChild(titleEl);

          var metaEl = document.createElement("span");
          metaEl.className = "mgy-task-meta";
          var hasMeta = false;
          if (item.projectName) {
            metaEl.appendChild(document.createTextNode(item.projectName));
            hasMeta = true;
          }
          if (kind === "in_progress" && item.needsAction) {
            if (hasMeta) metaEl.appendChild(document.createTextNode(" · "));
            var waitSpan = document.createElement("span");
            waitSpan.className = "mgy-task-waiting-label";
            waitSpan.textContent = I18N.badgeWaiting;
            metaEl.appendChild(waitSpan);
            hasMeta = true;
          }
          var rel = formatRelativeTime(item.sortMs || item.lastModMs);
          if (rel) {
            if (hasMeta) metaEl.appendChild(document.createTextNode(" · "));
            metaEl.appendChild(document.createTextNode(rel));
          }
          body.appendChild(metaEl);

          btn.appendChild(body);
          if (kind === "in_progress" && !item.needsAction) {
            var spinner = document.createElement("span");
            spinner.className = "mgy-task-spinner";
            spinner.setAttribute("aria-hidden", "true");
            spinner.setAttribute("data-testid", "status-loading-spinner");
            var delays = ["0s", "-1.05s", "-0.35s", "-0.7s"];
            for (var di = 0; di < delays.length; di++) {
              var sdot = document.createElement("span");
              sdot.className = "mgy-task-spinner-dot";
              sdot.setAttribute("data-agent-state-dot", "");
              sdot.style.animation = "agentStateDot 1.4s ease-in-out " + delays[di] + " infinite";
              spinner.appendChild(sdot);
            }
            btn.appendChild(spinner);
          }
          btn.addEventListener("click", function() {
            handleTaskClick(item.id, kind, Boolean(item.isUnread));
          });
          return btn;
        }

        function markReadOptimistically(id) {
          var nowMs = Date.now();
          var nowIso = new Date(nowMs).toISOString();
          state.optimisticReadAt[id] = nowMs;
          writeLocalLastView(id, nowMs);
          var existing = state.itemsMap[id];
          if (existing && typeof existing === "object") {
            if (!existing.annotations || typeof existing.annotations !== "object") {
              existing.annotations = {};
            }
            existing.annotations.markedAsUnread = false;
            existing.annotations.lastUserViewTime = nowIso;
          }
          renderTasksPanel(true);
          reportConversationRead(id, nowIso);
        }

        function reportConversationRead(id, nowIso) {
          var payload = JSON.stringify({
            cascadeIds: [id],
            annotations: {
              markedAsUnread: false,
              lastUserViewTime: nowIso
            },
            mergeAnnotations: true
          });
          var headers = buildRpcHeaders();
          fetch("/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", {
            method: "POST",
            headers: headers,
            body: payload,
            credentials: "same-origin"
          }).then(function(res) {
            if (!res || !res.ok) {
              return fetch("/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", {
                method: "POST",
                headers: headers,
                body: payload,
                credentials: "same-origin"
              });
            }
          }).catch(function() {
            try {
              fetch("/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", {
                method: "POST",
                headers: headers,
                body: payload,
                credentials: "same-origin"
              }).catch(function() {});
            } catch (_) {}
          });
        }

        function findNativeConversationTrigger(id) {
          var sidebar = findSidebar();
          if (!sidebar) return null;
          var encoded = encodeURIComponent(id);
          // 优先命中真实 <a href="/c/<id>">，避免先命中无 onClick 的外层 div[data-cascade-id]
          var anchors = sidebar.querySelectorAll("a[href]");
          for (var i = 0; i < anchors.length; i++) {
            var a = anchors[i];
            if (a.closest && a.closest("#" + HOST_ID)) continue;
            var href = a.getAttribute("href") || "";
            if (href === "/c/" + id || href === "/c/" + encoded || href.indexOf("/c/" + id + "?") === 0 || href.indexOf("/c/" + encoded + "?") === 0) {
              return a;
            }
          }
          var rows = sidebar.querySelectorAll("[data-cascade-id], [data-conversation-id], [data-id]");
          for (var j = 0; j < rows.length; j++) {
            var el = rows[j];
            if (el.closest && el.closest("#" + HOST_ID)) continue;
            var dataId = el.getAttribute("data-cascade-id") || el.getAttribute("data-conversation-id") || el.getAttribute("data-id") || "";
            if (dataId === id) {
              var innerAnchor = el.querySelector ? el.querySelector("a[href]") : null;
              return innerAnchor || el;
            }
          }
          return null;
        }

        function snapshotMainWorkspaceText() {
          var main = document.querySelector("main") || document.querySelector("[role='main']");
          if (main) return (main.textContent || "").slice(0, 240);
          var sidebar = findSidebar();
          var shell = document.querySelector(".agy-inset-shell");
          if (shell && shell.children) {
            var parts = [];
            for (var i = 0; i < shell.children.length; i++) {
              var ch = shell.children[i];
              if (!ch || (sidebar && (ch === sidebar || ch.contains(sidebar)))) continue;
              if (ch.classList && ch.classList.contains("left-0") && ch.classList.contains("top-0")) continue;
              var t = (ch.textContent || "").trim();
              if (t) parts.push(t.slice(0, 160));
            }
            if (parts.length > 0) return parts.join("|").slice(0, 240);
          }
          return "";
        }

        function navigateToConversation(id) {
          if (!id) return;
          var targetPath = "/c/" + encodeURIComponent(id);
          state.activeRouteId = id;
          renderTasksPanel();

          if (extractConversationIdFromPath(location.pathname) === id) {
            return;
          }

          var beforeTitle = String(document.title || "");
          var beforeMain = snapshotMainWorkspaceText();
          var startedAt = Date.now();
          var nativeEl = findNativeConversationTrigger(id);
          if (nativeEl && typeof nativeEl.click === "function") {
            try {
              nativeEl.click();
            } catch (_) {}
          }

          setTimeout(function() {
            if (extractConversationIdFromPath(location.pathname) === id) return;
            try {
              window.history.pushState({}, "", targetPath);
              window.dispatchEvent(new PopStateEvent("popstate", { state: {} }));
            } catch (_) {
              location.assign(targetPath);
              return;
            }
            setTimeout(function() {
              if (extractConversationIdFromPath(location.pathname) !== id) {
                location.assign(targetPath);
                return;
              }
              var fetchedAt = state.lastFetchById[id] || 0;
              var afterMain = snapshotMainWorkspaceText();
              var afterTitle = String(document.title || "");
              if (fetchedAt < startedAt && beforeMain !== "" && afterMain === beforeMain && afterTitle === beforeTitle) {
                location.assign(targetPath);
              }
            }, 320);
          }, 80);
        }

        function handleTaskClick(id, kind, wasUnread) {
          if (kind === "completed" || (kind === "completed_tab" && wasUnread)) {
            var raw = state.itemsMap[id];
            var compMs = raw
              ? (parseTimestampMs(raw.completedTime) || parseTimestampMs(raw.lastModifiedTime) || parseTimestampMs(raw.lastUserInputTime) || parseTimestampMs(raw.createdTime))
              : 0;
            recordCompletedClickOnce(id, compMs);
          }
          if (kind !== "completed_tab" || wasUnread) {
            markReadOptimistically(id);
          }
          navigateToConversation(id);
        }

        function fetchTrajectories(showLoading) {
          if (state.fetching) {
            state.pendingRefresh = true;
            return;
          }
          state.fetching = true;
          if (showLoading && !state.loadedOnce) {
            state.loading = true;
            renderTasksPanel();
          }

          var headers = buildRpcHeaders();
          function requestEndpoint(url) {
            return fetch(url, {
              method: "POST",
              headers: headers,
              body: "{}",
              credentials: "same-origin"
            }).then(function(res) {
              if (!res || !res.ok) throw new Error("http " + (res ? res.status : 0));
              return res.json();
            });
          }

          requestEndpoint("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")
            .catch(function() {
              return requestEndpoint("/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories");
            })
            .then(function(data) {
              var summaries = data && data.trajectorySummaries && typeof data.trajectorySummaries === "object"
                ? data.trajectorySummaries
                : {};
              state.itemsMap = summaries;
              state.loadedOnce = true;
              state.hasError = false;
              state.loading = false;
              renderTasksPanel();
              syncProjectRunningIndicators();
              mountOrSyncContextBar();
            })
            .catch(function() {
              state.hasError = true;
              state.loading = false;
              renderTasksPanel();
            })
            .finally(function() {
              state.fetching = false;
              if (state.pendingRefresh) {
                state.pendingRefresh = false;
                scheduleRefresh(250);
              }
            });
        }

        function scheduleRefresh(delayMs) {
          if (document.visibilityState === "hidden") {
            state.dirtyWhileHidden = true;
            return;
          }
          if (state.refreshTimer) clearTimeout(state.refreshTimer);
          state.refreshTimer = setTimeout(function() {
            state.refreshTimer = null;
            fetchTrajectories(false);
          }, delayMs);
        }

        function mountOrSyncSidebar() {
          syncDocumentTitle();
          ensureStyles();
          syncMobileTitleBarBrand();
          var sidebar = findSidebar();
          syncTopBarBrandWordmark(sidebar);
          if (!sidebar) return false;
          enforceProjectsGroupView(sidebar);

          var isMobileHomeSidebar = sidebar.getAttribute(MOBILE_SIDEBAR_ATTR) === "1";
          if (isMobileHomeSidebar && !state.hasSavedTab && state.activeTab === "projects") {
            state.activeTab = "tasks";
          }
          syncBrandWordmark(sidebar);

          var settingsEl = findSettingsElement(sidebar);
          var extEl = findFirstMatchingElement(sidebar, EXT_RE, NAV_BTN_SELECTOR, true);
          var upperAnchor =
            extEl ||
            findFirstMatchingElement(sidebar, AUTOMATIONS_RE, NAV_BTN_SELECTOR, true) ||
            findFirstMatchingElement(sidebar, NEW_CONV_RE, NAV_BTN_SELECTOR, true) ||
            sidebar.querySelector('[data-testid="sidebar-navigation-items"]');
          var scrollContainer =
            sidebar.querySelector('[data-testid="conversation-list-sidebar"]') ||
            (isMobileHomeSidebar ? null : sidebar.querySelector('[data-sidebar-scroll-container="true"]'));
          if (!scrollContainer && isMobileHomeSidebar && upperAnchor) {
            var mobileNavBranch = directChildOf(sidebar, upperAnchor);
            if (mobileNavBranch && mobileNavBranch.nextElementSibling && mobileNavBranch.nextElementSibling.id !== HOST_ID) {
              scrollContainer = mobileNavBranch.nextElementSibling;
            }
          }
          var projectsLabelEl = findProjectsLabelElement(sidebar);
          var host = document.getElementById(HOST_ID);

          if (host && !sidebar.contains(host)) {
            host = null;
          }
          clearStaleNativeMarkers(sidebar, settingsEl, host);

          var mountParent = null;
          var insertBeforeNode = null;
          var nativeStartNode = null;
          var singleNativeContainer = false;

          if (scrollContainer && !containsAny(scrollContainer, settingsEl)) {
            var scrollBranch = directChildOf(sidebar, scrollContainer);
            var navBranch = upperAnchor ? directChildOf(sidebar, upperAnchor) : null;
            if (scrollBranch && scrollBranch !== navBranch && !containsAny(scrollBranch, settingsEl)) {
              mountParent = sidebar;
              insertBeforeNode = scrollBranch;
              nativeStartNode = scrollBranch;
              singleNativeContainer = true;
            } else if (scrollContainer.parentElement) {
              mountParent = scrollContainer.parentElement;
              insertBeforeNode = scrollContainer;
              nativeStartNode = scrollContainer;
              singleNativeContainer = true;
            }
          }

          if (!mountParent && upperAnchor && projectsLabelEl) {
            var lca = findLCAInSidebar(sidebar, upperAnchor, projectsLabelEl);
            var upperBranch = directChildOf(lca, upperAnchor);
            var projBranch = directChildOf(lca, projectsLabelEl);
            if (projBranch && containsAny(projBranch, settingsEl)) {
              var safeNode = projectsLabelEl;
              while (safeNode.parentElement && safeNode.parentElement !== lca && !containsAny(safeNode.parentElement, settingsEl)) {
                safeNode = safeNode.parentElement;
              }
              if (safeNode.parentElement && !containsAny(safeNode, settingsEl)) {
                mountParent = safeNode.parentElement;
                insertBeforeNode = safeNode;
                nativeStartNode = safeNode;
              }
            } else if (lca && projBranch && upperBranch && projBranch !== upperBranch) {
              mountParent = lca;
              insertBeforeNode = projBranch;
              nativeStartNode = projBranch;
            }
          }

          if (!mountParent && projectsLabelEl) {
            // 极端无上界锚点兜底：避免停在含右侧筛选/新建图标的 Projects 标题行内部，
            // 沿祖先提升至安全区块行（不越过 sidebar、不包含 settingsEl）。
            var row = projectsLabelEl;
            while (
              row.parentElement &&
              row.parentElement !== sidebar &&
              !containsAny(row.parentElement, settingsEl)
            ) {
              var parentEl = row.parentElement;
              var onlyCompactHeaderChildren = true;
              for (var ci = 0; ci < parentEl.children.length; ci++) {
                var ch = parentEl.children[ci];
                if (ch === row || ch === host) continue;
                var chTxt = (ch.textContent || "").trim();
                if (chTxt.length > 24 || ch.querySelector("a[href]")) {
                  onlyCompactHeaderChildren = false;
                  break;
                }
              }
              if (parentEl.children.length === 1 || onlyCompactHeaderChildren) {
                row = parentEl;
              } else {
                break;
              }
            }
            if (row.parentElement && !containsAny(row, settingsEl)) {
              mountParent = row.parentElement;
              insertBeforeNode = row;
              nativeStartNode = row;
            }
          }

          if (!mountParent && upperAnchor) {
            var extWrap = upperAnchor;
            while (extWrap.parentElement && extWrap.parentElement !== sidebar && extWrap.parentElement.children.length === 1) {
              extWrap = extWrap.parentElement;
            }
            if (extWrap.parentElement) {
              mountParent = extWrap.parentElement;
              insertBeforeNode = extWrap.nextElementSibling;
            }
          }

          if (!mountParent) {
            if (host) {
              syncHostTheme(sidebar, host);
              updateTabButtonsUI(sidebar);
            }
            return false;
          }

          var createdHost = false;
          if (!host) {
            host = createHostElement();
            createdHost = true;
          }

          if (host.parentElement !== mountParent || (insertBeforeNode && host.nextElementSibling !== insertBeforeNode)) {
            if (insertBeforeNode && insertBeforeNode.parentElement === mountParent && insertBeforeNode !== host) {
              mountParent.insertBefore(host, insertBeforeNode);
            } else if (!host.parentElement) {
              mountParent.appendChild(host);
            }
          }

          if (nativeStartNode && nativeStartNode.parentElement === mountParent) {
            if (singleNativeContainer) {
              if (nativeStartNode.getAttribute(NATIVE_ATTR) !== "1") {
                nativeStartNode.setAttribute(NATIVE_ATTR, "1");
              }
            } else {
              markNativeProjectSiblings(mountParent, nativeStartNode, settingsEl, host);
            }
          }

          syncHostTheme(sidebar, host);
          updateTabButtonsUI(sidebar);
          syncProjectRunningIndicators(sidebar);
          if (createdHost) {
            renderTasksPanel(true);
          }
          return true;
        }

        function scheduleMountSync() {
          if (state.mountScheduled) return;
          state.mountScheduled = true;
          var run = function() {
            state.mountScheduled = false;
            mountOrSyncSidebar();
          };
          if (typeof requestAnimationFrame === "function") {
            requestAnimationFrame(run);
          } else {
            setTimeout(run, 16);
          }
        }

        function connectEventsWS() {
          if (typeof WebSocket === "undefined") return;
          if (state.ws && (state.ws.readyState === WebSocket.OPEN || state.ws.readyState === WebSocket.CONNECTING)) {
            return;
          }
          try {
            var proto = location.protocol === "https:" ? "wss://" : "ws://";
            var ws = new WebSocket(proto + location.host + "/gateway/events");
            state.ws = ws;
            ws.onopen = function() {
              state.wsConnected = true;
              state.wsRetryMs = 2000;
            };
            ws.onmessage = function(ev) {
              try {
                var msg = JSON.parse(String(ev.data || "{}"));
                if (!msg || typeof msg !== "object") return;
                var remotePrefsTs = Number(msg.uiPrefsUpdatedAt || 0);
                if (isFinite(remotePrefsTs) && remotePrefsTs > 0 && remotePrefsTs > (uiPrefsState.updatedAt || 0)) {
                  fetchUIPrefsFromServer(true);
                } else if (msg.type === "changed" && (!isFinite(remotePrefsTs) || remotePrefsTs === 0)) {
                  scheduleUIPrefsFetch(150);
                }
                if (msg.type === "changed") {
                  scheduleRefresh(300);
                }
              } catch (_) {}
            };
            ws.onerror = function() {};
            ws.onclose = function() {
              if (state.ws === ws) state.ws = null;
              state.wsConnected = false;
              if (state.wsRetryTimer) clearTimeout(state.wsRetryTimer);
              var delay = state.wsRetryMs;
              state.wsRetryMs = Math.min(state.wsRetryMs * 2, 30000);
              state.wsRetryTimer = setTimeout(function() {
                state.wsRetryTimer = null;
                if (document.visibilityState !== "hidden") connectEventsWS();
              }, delay);
            };
          } catch (_) {}
        }

        function installFetchObserver() {
          var prevFetch = window.fetch;
          if (typeof prevFetch !== "function") return;
          window.fetch = function(input, init) {
            var url = "";
            try {
              url = typeof input === "string" ? input : (input && input.url ? input.url : "");
            } catch (_) {}
            var isMutationRpc = url && MUTATION_RPC_RE.test(url);
            if (url && TRAJ_FETCH_RPC_RE.test(url)) {
              try {
                var bodyStr = init && typeof init.body === "string" ? init.body : "";
                if (bodyStr) {
                  var m = /"cascadeId"\s*:\s*"([^"]+)"/.exec(bodyStr);
                  if (m && m[1]) state.lastFetchById[m[1]] = Date.now();
                }
              } catch (_) {}
            }
            var promise = prevFetch.apply(this, arguments);
            if (isMutationRpc && promise && typeof promise.then === "function") {
              promise.then(function() { scheduleRefresh(350); }, function() {});
            }
            return promise;
          };
        }

        function onRouteChanged() {
          var nextId = extractConversationIdFromPath(location.pathname);
          if (nextId !== state.activeRouteId) {
            state.activeRouteId = nextId;
            if (nextId) {
              var existing = state.itemsMap[nextId];
              if (!existing || !inspectTaskActivity(existing).isInProgress) {
                var shouldMarkRead = true;
                if (existing && typeof existing === "object") {
                  var exAnn = existing.annotations && typeof existing.annotations === "object" ? existing.annotations : null;
                  var exLastMod = parseTimestampMs(existing.lastModifiedTime) || parseTimestampMs(existing.createdTime);
                  var exServerView = exAnn ? parseTimestampMs(exAnn.lastUserViewTime) : 0;
                  var exLocalView = readLocalLastView(nextId);
                  var exEffView = Math.max(exServerView, exLocalView, state.optimisticReadAt[nextId] || 0);
                  var exUnread = Boolean(exAnn && exAnn.markedAsUnread === true) || (exLastMod > 0 && exLastMod > exEffView);
                  shouldMarkRead = exUnread;
                }
                if (shouldMarkRead) {
                  var nowMs = Date.now();
                  var nowIso = new Date(nowMs).toISOString();
                  state.optimisticReadAt[nextId] = nowMs;
                  writeLocalLastView(nextId, nowMs);
                  if (existing && typeof existing === "object") {
                    if (!existing.annotations || typeof existing.annotations !== "object") {
                      existing.annotations = {};
                    }
                    existing.annotations.markedAsUnread = false;
                    existing.annotations.lastUserViewTime = nowIso;
                  }
                }
              }
            }
            renderTasksPanel(true);
          }
          syncDocumentTitle();
          scheduleMountSync();
          closeMoveSubmenu();
          closeContextPopover();
          mountOrSyncContextBar();
          setTimeout(mountOrSyncContextBar, 60);
        }

        function installHistoryObserver() {
          try {
            var origPush = history.pushState;
            var origReplace = history.replaceState;
            if (typeof origPush === "function") {
              history.pushState = function() {
                var ret = origPush.apply(this, arguments);
                setTimeout(onRouteChanged, 0);
                return ret;
              };
            }
            if (typeof origReplace === "function") {
              history.replaceState = function() {
                var ret = origReplace.apply(this, arguments);
                setTimeout(onRouteChanged, 0);
                return ret;
              };
            }
          } catch (_) {}
          window.addEventListener("popstate", onRouteChanged);
          window.addEventListener("hashchange", onRouteChanged);
        }

        // -------------------------------------------------------------------
        // Desktop Conversation Menu "Move to >" Submenu Injection
        // -------------------------------------------------------------------
        var MOVE_SUBMENU_ID = "mgy-move-project-submenu";
        var MOVE_TRIGGER_TESTID = "conversation-move-submenu";
        var MOVE_INJECTED_ATTR = "data-mgy-move-injected";
        var OUTSIDE_PROJECT_ID = "outside-of-project";
        var SVG_NS = "http://www.w3.org/2000/svg";

        var moveState = {
          lastCascadeId: "",
          lastCascadeAt: 0,
          projects: null,
          projectsLoadedAt: 0,
          projectsFetching: null,
          activeMenu: null,
          activeTrigger: null,
          activeCascadeId: "",
          submenuEl: null,
          closeTimer: null,
          scanScheduled: false,
          submitting: false
        };

        function createSvgIcon(size, paths, extraClass, strokeWidth) {
          var svg = typeof document.createElementNS === "function"
            ? document.createElementNS(SVG_NS, "svg")
            : document.createElement("svg");
          svg.setAttribute("xmlns", SVG_NS);
          svg.setAttribute("width", String(size));
          svg.setAttribute("height", String(size));
          svg.setAttribute("viewBox", "0 0 24 24");
          svg.setAttribute("fill", "none");
          svg.setAttribute("stroke", "currentColor");
          svg.setAttribute("stroke-width", strokeWidth || "1.5");
          svg.setAttribute("stroke-linecap", "round");
          svg.setAttribute("stroke-linejoin", "round");
          svg.setAttribute("aria-hidden", "true");
          if (extraClass) svg.setAttribute("class", extraClass);
          for (var i = 0; i < paths.length; i++) {
            var p = typeof document.createElementNS === "function"
              ? document.createElementNS(SVG_NS, "path")
              : document.createElement("path");
            p.setAttribute("d", paths[i]);
            svg.appendChild(p);
          }
          return svg;
        }

        function createFolderMoveIcon() {
          return createSvgIcon(16, [
            "M2 6a2 2 0 0 1 2-2h5l2 2h9a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6z",
            "M9 13h6",
            "M12.5 10.5L15 13l-2.5 2.5"
          ], "shrink-0", "1.5");
        }

        function createChevronRightIcon() {
          return createSvgIcon(13, [
            "M9 6l6 6-6 6"
          ], "shrink-0 text-muted-foreground ml-auto opacity-70", "1.6");
        }

        function createFolderIcon() {
          return createSvgIcon(15, [
            "M2 6a2 2 0 0 1 2-2h5l2 2h9a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6z"
          ], "shrink-0 text-muted-foreground", "1.5");
        }

        function createCheckIcon() {
          return createSvgIcon(14, [
            "M20 6L9 17l-5-5"
          ], "shrink-0 ml-auto text-foreground", "1.7");
        }

        function createMoveOutIcon() {
          return createSvgIcon(15, [
            "M2 6a2 2 0 0 1 2-2h5l2 2h9a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6z",
            "M9 13h6"
          ], "shrink-0 text-muted-foreground", "1.5");
        }

        var AGY_FOLDER_ICON_SVG = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>';
        var AGY_NEW_PROJ_ICON_SVG = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><line x1="12" y1="11" x2="12" y2="17"/><line x1="9" y1="14" x2="15" y2="14"/></svg>';
        var AGY_MOVE_OUT_ICON_SVG = '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/><line x1="2" y1="2" x2="22" y2="22"/></svg>';

        function createNewProjectIcon() {
          return createSvgIcon(15, [
            "M2 6a2 2 0 0 1 2-2h5l2 2h9a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6z",
            "M12 10v6",
            "M9 13h6"
          ], "shrink-0 text-muted-foreground", "1.5");
        }

        function normalizeComparableUri(raw) {
          var s = String(raw || "").trim();
          if (!s) return "";
          return s.replace(/[\\/]+$/, "").toLowerCase();
        }

        function extractCascadeIdFromTarget(target) {
          if (!target || target.nodeType !== 1) return "";
          if (target.closest && (target.closest("#" + MOVE_SUBMENU_ID) || target.closest('[data-testid="' + MOVE_TRIGGER_TESTID + '"]'))) {
            return "";
          }
          var byAttr = target.closest ? target.closest("[data-cascade-id]") : null;
          if (byAttr) {
            var v = (byAttr.getAttribute("data-cascade-id") || "").trim();
            if (v) return v;
          }
          var byTask = target.closest ? target.closest("[data-mgy-task-id]") : null;
          if (byTask) {
            var tv = (byTask.getAttribute("data-mgy-task-id") || "").trim();
            if (tv) return tv;
          }
          var row = target.closest ? target.closest('[data-testid="conversation-row-sidebar"]') : null;
          if (row) {
            var rowId = (row.getAttribute("data-cascade-id") || "").trim();
            if (rowId) return rowId;
            var aInRow = row.querySelector ? row.querySelector('a[href^="/c/"]') : null;
            if (aInRow) {
              var idFromRowHref = extractConversationIdFromPath(aInRow.getAttribute("href") || "");
              if (idFromRowHref) return idFromRowHref;
            }
          }
          var anchor = target.closest ? target.closest('a[href^="/c/"]') : null;
          if (anchor) {
            var idFromAnchor = extractConversationIdFromPath(anchor.getAttribute("href") || "");
            if (idFromAnchor) return idFromAnchor;
          }
          return "";
        }

        function recordCascadeInteraction(ev) {
          var id = extractCascadeIdFromTarget(ev && ev.target);
          if (id) {
            moveState.lastCascadeId = id;
            moveState.lastCascadeAt = Date.now();
          }
        }

        function resolveMenuCascadeId() {
          if (moveState.lastCascadeId && (Date.now() - moveState.lastCascadeAt) < 15000) {
            return moveState.lastCascadeId;
          }
          var fromPath = extractConversationIdFromPath(location.pathname);
          if (fromPath) return fromPath;
          return moveState.lastCascadeId || "";
        }

        function resolveCurrentProjectInfo(cascadeId) {
          var raw = cascadeId ? state.itemsMap[cascadeId] : null;
          var pid = "";
          var uri = "";
          if (raw && typeof raw === "object") {
            var meta = raw.trajectoryMetadata && typeof raw.trajectoryMetadata === "object" ? raw.trajectoryMetadata : null;
            if (meta && typeof meta.projectId === "string") {
              pid = meta.projectId.trim();
            }
            if (pid === OUTSIDE_PROJECT_ID) {
              return { projectId: "", workspaceUri: "", inProject: false };
            }
            if (meta && Array.isArray(meta.workspaceUris) && meta.workspaceUris.length > 0 && typeof meta.workspaceUris[0] === "string") {
              uri = meta.workspaceUris[0].trim();
            }
            if (!uri && Array.isArray(raw.workspaces) && raw.workspaces.length > 0 && raw.workspaces[0]) {
              uri = String(raw.workspaces[0].workspaceFolderAbsoluteUri || raw.workspaces[0].uri || "").trim();
            }
          }
          var normUri = normalizeComparableUri(uri);
          return {
            projectId: pid,
            workspaceUri: normUri,
            inProject: Boolean(pid || normUri)
          };
        }

        function fetchProjectsForMove(force) {
          var fresh = Array.isArray(moveState.projects) && (Date.now() - moveState.projectsLoadedAt) < 5000;
          if (!force && fresh) {
            return Promise.resolve(moveState.projects);
          }
          if (moveState.projectsFetching) {
            return moveState.projectsFetching;
          }
          var req = fetch("/gateway/projects", {
            method: "GET",
            credentials: "same-origin"
          }).then(function(res) {
            if (!res || !res.ok) throw new Error("http " + (res ? res.status : 0));
            return res.json();
          }).then(function(list) {
            var clean = [];
            if (Array.isArray(list)) {
              for (var i = 0; i < list.length; i++) {
                var item = list[i];
                if (!item || typeof item !== "object") continue;
                var label = String(item.alias || item.name || "").trim();
                var rawName = String(item.name || "").trim();
                var pid = String(item.id || "").trim();
                var uri = String(item.uri || "").trim();
                var pth = String(item.path || "").trim();
                if (!label || (!pid && !uri)) continue;
                if (pid === OUTSIDE_PROJECT_ID) continue;
                clean.push({
                  id: pid,
                  name: label,
                  rawName: rawName,
                  uri: uri,
                  path: pth,
                  normUri: normalizeComparableUri(uri)
                });
              }
            }
            moveState.projects = clean;
            moveState.projectsLoadedAt = Date.now();
            refreshContextBarLabels();
            syncProjectRunningIndicators();
            return clean;
          }).catch(function() {
            return Array.isArray(moveState.projects) ? moveState.projects : [];
          }).finally(function() {
            moveState.projectsFetching = null;
          });
          moveState.projectsFetching = req;
          return req;
        }

        function cancelCloseMoveSubmenu() {
          if (moveState.closeTimer) {
            clearTimeout(moveState.closeTimer);
            moveState.closeTimer = null;
          }
        }

        function closeMoveSubmenu() {
          cancelCloseMoveSubmenu();
          if (moveState.activeTrigger) {
            moveState.activeTrigger.classList.remove("is-open");
            moveState.activeTrigger.setAttribute("aria-expanded", "false");
          }
          if (moveState.submenuEl && moveState.submenuEl.parentNode) {
            moveState.submenuEl.parentNode.removeChild(moveState.submenuEl);
          }
          moveState.submenuEl = null;
          moveState.activeTrigger = null;
          moveState.activeMenu = null;
          moveState.activeCascadeId = "";
        }

        function scheduleCloseMoveSubmenu(delayMs) {
          cancelCloseMoveSubmenu();
          moveState.closeTimer = setTimeout(function() {
            moveState.closeTimer = null;
            closeMoveSubmenu();
          }, typeof delayMs === "number" ? delayMs : 120);
        }

        function closeNativeContextMenu(menu) {
          closeMoveSubmenu();
          try {
            var escInit = { key: "Escape", code: "Escape", keyCode: 27, which: 27, bubbles: true, cancelable: true };
            var target = (menu && menu.isConnected) ? menu : (document.activeElement || document.body || document);
            if (target && typeof target.dispatchEvent === "function") {
              target.dispatchEvent(new KeyboardEvent("keydown", escInit));
            }
            document.dispatchEvent(new KeyboardEvent("keydown", escInit));
          } catch (_) {}
          setTimeout(function() {
            if (!menu || !menu.isConnected) return;
            try {
              var body = document.body;
              if (body && typeof body.dispatchEvent === "function") {
                if (typeof PointerEvent === "function") {
                  body.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, cancelable: true, clientX: 0, clientY: 0 }));
                }
                body.dispatchEvent(new MouseEvent("mousedown", { bubbles: true, cancelable: true, clientX: 0, clientY: 0 }));
              }
            } catch (_) {}
          }, 24);
        }

        function positionMoveSubmenu(trigger, submenu) {
          if (!trigger || !submenu) return;
          var rect = trigger.getBoundingClientRect ? trigger.getBoundingClientRect() : { left: 0, right: 180, top: 0, bottom: 28, width: 180, height: 28 };
          var vw = window.innerWidth || document.documentElement.clientWidth || 1024;
          var vh = window.innerHeight || document.documentElement.clientHeight || 768;
          var subRect = submenu.getBoundingClientRect ? submenu.getBoundingClientRect() : { width: 200, height: 180 };
          var subW = subRect.width || 200;
          var subH = subRect.height || 180;

          var left = rect.right - 4;
          if (left + subW > vw - 8) {
            left = rect.left - subW + 4;
          }
          if (left < 8) {
            left = Math.max(8, vw - subW - 8);
          }

          var top = rect.top - 4;
          if (top + subH > vh - 8) {
            top = vh - subH - 8;
          }
          if (top < 8) {
            top = 8;
          }

          submenu.style.left = Math.round(left) + "px";
          submenu.style.top = Math.round(top) + "px";
        }

        function applyOptimisticMoveLocally(cascadeId, targetProjectId, targetWorkspaceUri, targetWorkspaceName) {
          var existing = state.itemsMap[cascadeId];
          if (!existing || typeof existing !== "object") return;
          if (!existing.trajectoryMetadata || typeof existing.trajectoryMetadata !== "object") {
            existing.trajectoryMetadata = {};
          }
          if (targetProjectId === OUTSIDE_PROJECT_ID) {
            existing.trajectoryMetadata.projectId = OUTSIDE_PROJECT_ID;
            delete existing.trajectoryMetadata.workspaceUris;
            delete existing.trajectoryMetadata.workspaces;
            delete existing.workspaces;
            delete existing.workspaceName;
          } else {
            if (targetProjectId) {
              existing.trajectoryMetadata.projectId = targetProjectId;
            }
            if (targetWorkspaceUri) {
              existing.trajectoryMetadata.workspaceUris = [targetWorkspaceUri];
              existing.workspaces = [{ workspaceFolderAbsoluteUri: targetWorkspaceUri }];
            }
            if (targetWorkspaceName) {
              existing.workspaceName = targetWorkspaceName;
            }
          }
          renderTasksPanel(true);
          syncProjectRunningIndicators();
        }

        function submitMoveConversationProject(cascadeId, targetProjectId, targetWorkspaceUri, targetWorkspaceName, menu) {
          if (!cascadeId || moveState.submitting) return;
          moveState.submitting = true;
          if (menu) {
            closeNativeContextMenu(menu);
          } else {
            closeMoveSubmenu();
            closeContextPopover();
          }

          var payload = {
            cascadeId: cascadeId,
            projectId: targetProjectId || ""
          };
          if (targetWorkspaceUri) {
            payload.workspaceUri = targetWorkspaceUri;
          }

          var headers = {
            "Content-Type": "application/json"
          };
          var csrf = getCsrfToken();
          if (csrf) headers["x-codeium-csrf-token"] = csrf;

          fetch("/gateway/conversations/move-project", {
            method: "POST",
            headers: headers,
            credentials: "same-origin",
            body: JSON.stringify(payload)
          }).then(function(res) {
            if (!res || !res.ok) throw new Error("http " + (res ? res.status : 0));
            return res.json();
          }).then(function(data) {
            var resPID = (data && typeof data.projectId === "string" && data.projectId.trim()) ? data.projectId.trim() : targetProjectId;
            var resURI = resPID === OUTSIDE_PROJECT_ID
              ? ""
              : ((data && typeof data.workspaceUri === "string" && data.workspaceUri.trim()) ? data.workspaceUri.trim() : targetWorkspaceUri);
            var resName = resPID === OUTSIDE_PROJECT_ID
              ? ""
              : ((data && typeof data.workspaceName === "string" && data.workspaceName.trim()) ? data.workspaceName.trim() : targetWorkspaceName);
            moveState.projectsLoadedAt = 0;
            applyOptimisticMoveLocally(cascadeId, resPID, resURI, resName);
            onConversationProjectMoved(cascadeId, resPID, resURI, resName);
            fetchTrajectories(false);
          }).catch(function(err) {
            try {
              console.warn("[AnGe-Gravity] move-project failed:", err);
            } catch (_) {}
          }).finally(function() {
            moveState.submitting = false;
          });
        }

        function buildMoveOptionButton(opts) {
          var btn = document.createElement("button");
          btn.type = "button";
          btn.setAttribute("role", "menuitem");
          btn.className = "agy-overlay-item mgy-move-item group w-full pr-2 pl-2 [&:has(>svg:first-child)]:pl-1.5 py-1 text-left text-compact cursor-pointer outline-none no-focus-ring transition-colors select-none flex items-center rounded-md gap-1.5 text-secondary-foreground hover:bg-secondary hover:text-foreground";
          if (opts.testId) btn.setAttribute("data-testid", opts.testId);
          if (opts.projectId) btn.setAttribute("data-project-id", opts.projectId);
          if (opts.workspaceUri) btn.setAttribute("data-workspace-uri", opts.workspaceUri);

          if (opts.disabled) {
            btn.disabled = true;
            btn.setAttribute("aria-disabled", "true");
            btn.setAttribute("data-disabled", "true");
          }

          if (opts.icon) {
            btn.appendChild(opts.icon);
          }
          var labelSpan = document.createElement("span");
          labelSpan.className = "truncate flex-1 min-w-0";
          labelSpan.textContent = opts.label;
          btn.appendChild(labelSpan);

          if (opts.checked) {
            btn.appendChild(createCheckIcon());
          }

          btn.addEventListener("pointerdown", function(e) {
            e.stopPropagation();
          });
          btn.addEventListener("click", function(e) {
            e.preventDefault();
            e.stopPropagation();
            if (opts.disabled) return;
            if (typeof opts.onSelect === "function") opts.onSelect();
          });
          return btn;
        }

        function renderMoveSubmenuContent(submenu, cascadeId, menu, trigger, projects, loading) {
          submenu.textContent = "";
          var cur = resolveCurrentProjectInfo(cascadeId);

          if (loading && (!projects || projects.length === 0)) {
            var loadEl = document.createElement("div");
            loadEl.className = "mgy-move-empty";
            loadEl.textContent = I18N.moveLoading;
            submenu.appendChild(loadEl);
            positionMoveSubmenu(trigger, submenu);
            return;
          }

          var list = Array.isArray(projects) ? projects : [];
          if (list.length === 0 && !cur.inProject) {
            var emptyEl = document.createElement("div");
            emptyEl.className = "mgy-move-empty";
            emptyEl.textContent = I18N.moveNoProjects;
            submenu.appendChild(emptyEl);
            positionMoveSubmenu(trigger, submenu);
            return;
          }

          for (var i = 0; i < list.length; i++) {
            (function(prj) {
              var isCurrent = false;
              if (prj.id && cur.projectId && prj.id === cur.projectId) {
                isCurrent = true;
              } else if (!cur.projectId && !prj.id && prj.normUri && cur.workspaceUri && prj.normUri === cur.workspaceUri) {
                isCurrent = true;
              }
              submenu.appendChild(buildMoveOptionButton({
                label: prj.name,
                icon: createFolderIcon(),
                checked: isCurrent,
                disabled: isCurrent,
                projectId: prj.id,
                workspaceUri: prj.uri,
                testId: "conversation-move-project-option",
                onSelect: function() {
                  submitMoveConversationProject(cascadeId, prj.id, prj.uri, prj.name, menu);
                }
              }));
            })(list[i]);
          }

          if (cur.inProject) {
            if (list.length > 0) {
              var sep = document.createElement("div");
              sep.className = "mgy-move-sep h-px bg-border my-1 mx-1";
              sep.setAttribute("role", "separator");
              submenu.appendChild(sep);
            }
            submenu.appendChild(buildMoveOptionButton({
              label: I18N.moveOut,
              icon: createMoveOutIcon(),
              checked: false,
              disabled: false,
              projectId: OUTSIDE_PROJECT_ID,
              testId: "conversation-move-outside-option",
              onSelect: function() {
                submitMoveConversationProject(cascadeId, OUTSIDE_PROJECT_ID, "", "", menu);
              }
            }));
          }

          positionMoveSubmenu(trigger, submenu);
        }

        function openMoveSubmenu(menu, trigger, cascadeId) {
          cancelCloseMoveSubmenu();
          closeContextPopover();
          if (moveState.submenuEl && moveState.activeTrigger === trigger) {
            positionMoveSubmenu(trigger, moveState.submenuEl);
            return;
          }
          closeMoveSubmenu();
          ensureStyles();

          var submenu = document.createElement("div");
          submenu.id = MOVE_SUBMENU_ID;
          submenu.setAttribute("role", "menu");
          submenu.setAttribute("data-testid", "conversation-move-submenu-popup");
          submenu.setAttribute("data-native-scrollbar", "");
          submenu.className = "agy-overlay surface-glass bg-card text-foreground rounded-xl border border-border shadow-md min-w-[180px] max-w-[260px] max-h-[min(360px,calc(100dvh-16px))] overflow-y-auto p-1 flex flex-col gap-px mgy-move-submenu";
          submenu.setAttribute("data-mgy-theme", detectDarkTheme(findSidebar()) ? "dark" : "light");

          submenu.addEventListener("pointerenter", cancelCloseMoveSubmenu);
          submenu.addEventListener("mouseenter", cancelCloseMoveSubmenu);
          submenu.addEventListener("pointerleave", function() { scheduleCloseMoveSubmenu(120); });
          submenu.addEventListener("mouseleave", function() { scheduleCloseMoveSubmenu(120); });
          submenu.addEventListener("contextmenu", function(e) {
            e.preventDefault();
            e.stopPropagation();
          });

          document.body.appendChild(submenu);

          moveState.submenuEl = submenu;
          moveState.activeTrigger = trigger;
          moveState.activeMenu = menu;
          moveState.activeCascadeId = cascadeId;
          trigger.classList.add("is-open");
          trigger.setAttribute("aria-expanded", "true");

          var hasCached = Array.isArray(moveState.projects);
          renderMoveSubmenuContent(submenu, cascadeId, menu, trigger, moveState.projects, !hasCached);

          fetchProjectsForMove(false).then(function(list) {
            if (moveState.submenuEl !== submenu || !submenu.isConnected) return;
            renderMoveSubmenuContent(submenu, cascadeId, menu, trigger, list, false);
          });
        }

        function isSeparatorElement(el) {
          if (!el || el.nodeType !== 1) return false;
          if (el.getAttribute("role") === "separator") return true;
          var cls = typeof el.className === "string" ? el.className : "";
          return cls.indexOf("h-px") !== -1 || cls.indexOf("separator") !== -1;
        }

        function createMoveTriggerElement(menu, cascadeId) {
          var trigger = document.createElement("div");
          trigger.setAttribute("role", "menuitem");
          trigger.setAttribute("tabindex", "-1");
          trigger.setAttribute("aria-haspopup", "menu");
          trigger.setAttribute("aria-expanded", "false");
          trigger.setAttribute("data-testid", MOVE_TRIGGER_TESTID);
          trigger.setAttribute("data-cascade-id", cascadeId);
          trigger.className = "agy-overlay-item group w-full pr-2 pl-2 [&:has(>svg:first-child)]:pl-1.5 text-left text-compact cursor-pointer outline-none no-focus-ring transition-colors select-none flex items-center rounded-md py-1 gap-1.5 text-secondary-foreground hover:bg-secondary hover:text-foreground mgy-move-trigger";

          trigger.appendChild(createFolderMoveIcon());
          var labelSpan = document.createElement("span");
          labelSpan.className = "truncate flex-1 min-w-0";
          labelSpan.textContent = I18N.moveTo;
          trigger.appendChild(labelSpan);
          trigger.appendChild(createChevronRightIcon());

          trigger.addEventListener("pointerenter", function() {
            openMoveSubmenu(menu, trigger, cascadeId);
          });
          trigger.addEventListener("mouseenter", function() {
            openMoveSubmenu(menu, trigger, cascadeId);
          });
          trigger.addEventListener("pointerleave", function() {
            scheduleCloseMoveSubmenu(120);
          });
          trigger.addEventListener("mouseleave", function() {
            scheduleCloseMoveSubmenu(120);
          });
          trigger.addEventListener("pointerdown", function(e) {
            e.stopPropagation();
          });
          trigger.addEventListener("click", function(e) {
            e.preventDefault();
            e.stopPropagation();
            if (moveState.submenuEl && moveState.activeTrigger === trigger) {
              closeMoveSubmenu();
            } else {
              openMoveSubmenu(menu, trigger, cascadeId);
            }
          });
          return trigger;
        }

        function injectMoveMenuItemIntoOverlay(menu) {
          if (!menu || menu.nodeType !== 1) return;
          if (menu.id === MOVE_SUBMENU_ID) return;

          var renameItem = menu.querySelector('[data-testid="conversation-rename-menu-item"]');
          if (!renameItem) return;
          if (menu.querySelector('[data-testid="conversation-restore-menu-item"]')) return;
          if (menu.getAttribute(MOVE_INJECTED_ATTR) === "1" && menu.querySelector('[data-testid="' + MOVE_TRIGGER_TESTID + '"]')) {
            return;
          }

          var cascadeId = resolveMenuCascadeId();
          if (!cascadeId) return;

          ensureStyles();
          menu.setAttribute(MOVE_INJECTED_ATTR, "1");

          var trigger = createMoveTriggerElement(menu, cascadeId);
          var splitItem = menu.querySelector('[data-testid="conversation-split-submenu"]');
          if (splitItem && splitItem.parentElement) {
            splitItem.parentElement.insertBefore(trigger, splitItem.nextSibling);
          } else {
            var archiveItem = menu.querySelector('[data-testid="conversation-archive-menu-item"]');
            if (archiveItem && archiveItem.parentElement) {
              var prev = archiveItem.previousElementSibling;
              if (isSeparatorElement(prev)) {
                archiveItem.parentElement.insertBefore(trigger, prev);
              } else {
                archiveItem.parentElement.insertBefore(trigger, archiveItem);
              }
            } else if (renameItem.parentElement) {
              renameItem.parentElement.appendChild(trigger);
            }
          }

          // Close our custom submenu immediately when hovering any other native sibling menu item
          // so it never overlaps native submenus like "Copy >" or "Split View >".
          if (menu.getAttribute("data-mgy-move-hover-bound") !== "1") {
            menu.setAttribute("data-mgy-move-hover-bound", "1");
            menu.addEventListener("pointerover", function(e) {
              if (!moveState.submenuEl || moveState.activeMenu !== menu) return;
              var item = e.target && e.target.closest ? e.target.closest('[role="menuitem"], .agy-overlay-item') : null;
              if (item && item !== moveState.activeTrigger && menu.contains(item)) {
                closeMoveSubmenu();
              }
            });
          }

          // Quietly warm up /gateway/projects cache so hovering "Move to >" opens instantaneously.
          fetchProjectsForMove(false);
        }

        function scanConversationMenus() {
          if (moveState.submenuEl) {
            if (!moveState.activeMenu || !moveState.activeMenu.isConnected || !moveState.activeTrigger || !moveState.activeTrigger.isConnected) {
              closeMoveSubmenu();
            }
          }
          var overlays = document.querySelectorAll('.agy-overlay, [role="menu"]');
          for (var i = 0; i < overlays.length; i++) {
            injectMoveMenuItemIntoOverlay(overlays[i]);
          }
        }

        function scheduleMoveMenuScan() {
          if (moveState.scanScheduled) return;
          moveState.scanScheduled = true;
          Promise.resolve().then(function() {
            moveState.scanScheduled = false;
            scanConversationMenus();
          });
        }

        function installMoveMenuListeners() {
          document.addEventListener("pointerdown", function(e) {
            recordCascadeInteraction(e);
            if (moveState.submenuEl) {
              var t = e.target;
              var insideSub = t && t.closest && t.closest("#" + MOVE_SUBMENU_ID);
              var insideTrig = t && t.closest && t.closest('[data-testid="' + MOVE_TRIGGER_TESTID + '"]');
              if (!insideSub && !insideTrig) {
                closeMoveSubmenu();
              }
            }
          }, true);
          document.addEventListener("mousedown", recordCascadeInteraction, true);
          document.addEventListener("contextmenu", recordCascadeInteraction, true);
          document.addEventListener("keydown", function(e) {
            if (e && e.key === "Escape") {
              closeMoveSubmenu();
              return;
            }
            if (e && (e.key === "Enter" || e.key === " ")) {
              recordCascadeInteraction(e);
            }
          }, true);
          window.addEventListener("resize", function() {
            if (moveState.submenuEl && moveState.activeTrigger && moveState.activeTrigger.isConnected) {
              positionMoveSubmenu(moveState.activeTrigger, moveState.submenuEl);
            } else if (moveState.submenuEl) {
              closeMoveSubmenu();
            }
          });
          window.addEventListener("scroll", function(e) {
            if (!moveState.submenuEl) return;
            if (e && e.target && (e.target === moveState.submenuEl || (moveState.submenuEl.contains && moveState.submenuEl.contains(e.target)))) {
              return;
            }
            if (moveState.activeTrigger && moveState.activeTrigger.isConnected) {
              positionMoveSubmenu(moveState.activeTrigger, moveState.submenuEl);
            } else {
              closeMoveSubmenu();
            }
          }, true);
        }

        // -------------------------------------------------------------------
        // Desktop Existing Conversation Context Bar (Location / Project / Git Branch)
        // -------------------------------------------------------------------
        var CTX_BAR_ID = "mgy-convo-context-bar";
        var CTX_POPOVER_ID = "mgy-convo-context-popover";
        var CTX_COMPOSER_ID = "antigravity.agentSidePanelInputBox";
        var CTX_GIT_CACHE_TTL_MS = 30000;
        var CTX_STATUS_CACHE_TTL_MS = 30000;

        var MAT_MONITOR_PATH = "M263.85-140v-70.77l35.38-35.38H172.31q-30.31,0-51.31-21t-21-51.31V-747.69Q100-778 121-799t51.31-21H787.69Q818-820 839-799t21,51.31v429.23q0,30.31-21,51.31t-51.31,21H660.77l35.38,35.38V-140H263.85ZM172.31-306.15H787.69q4.62,0 8.46-3.85t3.85-8.46V-747.69q0-4.62-3.85-8.46T787.69-760H172.31q-4.62,0-8.46,3.85T160-747.69v429.23q0,4.62 3.85,8.46t8.46,3.85Zm-12.31,0q0,0 0-3.85t0-8.46V-747.69q0-4.62 0-8.46t0-3.85t0,3.85t0,8.46v429.23q0,4.62 0,8.46t0,3.85Z";
        var MAT_FOLDER_PATH = "M172.31-180Q142-180 121-201t-21-51.31V-707.69Q100-738 121-759t51.31-21H391.92l80,80H787.69Q818-700 839-679t21,51.31v375.38Q860-222 839-201t-51.31,21H172.31Zm0-60H787.69q5.39,0 8.85-3.46t3.46-8.85V-627.69q0-5.39-3.46-8.85T787.69-640H447.38l-80-80H172.31q-5.39,0-8.85,3.46T160-707.69v455.38q0,5.39 3.46,8.85t8.85,3.46ZM160-240q0,0 0-3.46t0-8.85V-707.69q0-5.39 0-8.85t0-3.46v80q0,0 0,3.46t0,8.85v375.38q0,5.39 0,8.85t0,3.46Z";
        var MAT_GIT_BRANCH_PATH = "M286.99-100.39q-44.68,0-76.03-31.3t-31.35-76.01q0-36.31 21.92-64.81t55.38-37.81V-650.46q-33.46-9.31-55.38-37.81t-21.92-64.81q0-44.55 31.28-75.74T286.86-860t76.03,31.3t31.35,76.01q0,36.31-21.73,64.61t-55.58,37.61v192q23.85-24 55.69-37.96t68.92-13.96h76.92q51.76,0 88-36.73t36.23-88.65v-14.69q-33.46-9.31-55.19-37.61t-21.73-64.61q0-44.71 31.2-76.01T672.74-860t76.11,31.3t31.54,76.01q0,36.31-21.92,64.61t-55.77,37.61v14.69q0,76.93-53.89,131.16T518.46-450.39H441.54q-51.92,0-88.27,36.68t-36.35,89.09v14.31Q350.77-301 372.5-272.5t21.73,64.81q0,44.71-31.28,76.01t-75.96,31.3Zm0.12-605.38q19.88,0 33.5-13.6t13.62-33.69t-13.6-33.71t-33.71-13.62q-19.69,0-33.5,13.81t-13.81,33.5t13.81,33.5t33.69,13.81Zm385.77,0q19.88,0 33.5-13.6T720-753.06t-13.6-33.71t-33.71-13.62q-19.69,0-33.5,13.81t-13.81,33.5t13.81,33.5t33.69,13.81ZM287.12-160.38q19.88,0 33.5-13.6t13.62-33.69t-13.6-33.71T286.92-255q-19.69,0-33.5,13.81t-13.81,33.5t13.81,33.5t33.69,13.81Zm-0.19-592.69Zm385.77,0ZM286.92-207.69Z";
        var MAT_CHEVRON_DOWN_PATH = "M480-357.85L253.85-584L296-626.15l184,184l184-184L706.15-584L480-357.85Z";

        var ctxState = {
          barEl: null,
          locationBtn: null,
          locationLabel: null,
          projectBtn: null,
          projectLabel: null,
          branchBtn: null,
          branchLabel: null,
          activeCascadeId: "",
          popoverEl: null,
          popoverKind: "",
          popoverTrigger: null,
          popoverCascadeId: "",
          copyFeedbackTimer: null,
          syncScheduled: false,
          branchSwitching: false,
          gatewayStatus: null,
          gatewayStatusLoadedAt: 0,
          gatewayStatusFetching: null,
          gitStatusById: Object.create(null),
          gitStatusFetching: Object.create(null),
          gitGenById: Object.create(null),
          projectOverrideById: Object.create(null)
        };

        function safeRemoveNode(el) {
          if (!el) return;
          if (typeof el.remove === "function") {
            el.remove();
            return;
          }
          var p = el.parentNode || el.parentElement;
          if (p && typeof p.removeChild === "function") {
            p.removeChild(el);
            return;
          }
          if (p && Array.isArray(p.childNodes)) {
            var idx = p.childNodes.indexOf(el);
            if (idx >= 0) p.childNodes.splice(idx, 1);
            el.parentElement = null;
          }
        }

        function isNodeConnected(el) {
          if (!el) return false;
          if (typeof el.isConnected === "boolean") return el.isConnected;
          return Boolean(document.documentElement && document.documentElement.contains && document.documentElement.contains(el));
        }

        function isOwnContextNode(n) {
          if (!n || n.nodeType !== 1) return false;
          if (n.id === CTX_BAR_ID || n.id === CTX_POPOVER_ID) return true;
          return Boolean(n.closest && (n.closest("#" + CTX_BAR_ID) || n.closest("#" + CTX_POPOVER_ID)));
        }

        function isOwnContextMutation(m) {
          if (!m) return false;
          if (isOwnContextNode(m.target)) return true;
          if (m.type === "childList") {
            var added = m.addedNodes || [];
            var removed = m.removedNodes || [];
            if (added.length === 0 && removed.length === 0) return false;
            for (var i = 0; i < added.length; i++) {
              if (!isOwnContextNode(added[i])) return false;
            }
            for (var j = 0; j < removed.length; j++) {
              if (!isOwnContextNode(removed[j])) return false;
            }
            return true;
          }
          return false;
        }

        function createMaterialSvgIcon(size, pathD, extraClass) {
          var svg = typeof document.createElementNS === "function"
            ? document.createElementNS(SVG_NS, "svg")
            : document.createElement("svg");
          svg.setAttribute("xmlns", SVG_NS);
          svg.setAttribute("width", String(size));
          svg.setAttribute("height", String(size));
          svg.setAttribute("viewBox", "0 -960 960 960");
          svg.setAttribute("fill", "currentColor");
          svg.setAttribute("aria-hidden", "true");
          if (extraClass) svg.setAttribute("class", extraClass);
          var p = typeof document.createElementNS === "function"
            ? document.createElementNS(SVG_NS, "path")
            : document.createElement("path");
          p.setAttribute("d", pathD);
          svg.appendChild(p);
          return svg;
        }

        function createMonitorIcon() {
          return createMaterialSvgIcon(16, MAT_MONITOR_PATH, "shrink-0");
        }

        function createMaterialFolderIcon() {
          return createMaterialSvgIcon(16, MAT_FOLDER_PATH, "shrink-0");
        }

        function createGitBranchIcon(extraClass) {
          return createMaterialSvgIcon(14, MAT_GIT_BRANCH_PATH, extraClass || "shrink-0");
        }

        function createChevronDownIcon() {
          return createMaterialSvgIcon(14, MAT_CHEVRON_DOWN_PATH, "shrink-0 -ml-0.5");
        }

        function fileUriToPath(uri) {
          var s = String(uri || "").trim();
          if (!s) return "";
          if (s.indexOf("file://") === 0) {
            var rest = s.slice(7);
            if (/^localhost\//i.test(rest)) {
              rest = rest.slice(9);
            }
            try {
              rest = decodeURIComponent(rest);
            } catch (_) {}
            if (/^\/[A-Za-z]:\//.test(rest)) {
              rest = rest.slice(1);
            }
            return rest;
          }
          return s;
        }

        function formatPlatformLabel(raw) {
          var v = String(raw || "").trim().toLowerCase();
          if (!v) return "";
          if (v === "darwin" || v === "macos") return "macOS";
          if (v === "windows" || v === "win32") return "Windows";
          if (v === "linux") return "Linux";
          return String(raw || "").trim();
        }

        function isInsideAuxPane(el) {
          var cur = el;
          while (cur && cur.nodeType === 1) {
            var id = String((cur.getAttribute && cur.getAttribute("id")) || cur.id || "").toLowerCase();
            var cls = typeof cur.className === "string" ? cur.className.toLowerCase() : "";
            var tid = String((cur.getAttribute && cur.getAttribute("data-testid")) || "").toLowerCase();
            var pane = String((cur.getAttribute && cur.getAttribute("data-pane")) || "").toLowerCase();
            // Main conversation lives inside the outer split container [data-testid="aux-pane-split"];
            // once we reach [data-testid="conversation-view"], this composer is definitively the primary chat input.
            if (tid === "conversation-view") {
              return false;
            }
            if (tid === "aux-pane-split" || id === "aux-pane-split") {
              cur = cur.parentElement;
              continue;
            }
            if (
              id.indexOf("aux-pane") !== -1 ||
              cls.indexOf("aux-pane") !== -1 ||
              tid.indexOf("aux-pane") !== -1 ||
              pane.indexOf("aux") !== -1
            ) {
              return true;
            }
            cur = cur.parentElement;
          }
          return false;
        }

        function isArchivedComposerBox(box) {
          if (!box || typeof box.querySelector !== "function") return false;
          return Boolean(
            box.querySelector('[data-testid="conversation-restore-menu-item"]') ||
            box.querySelector('[data-testid="archived-conversation-banner"]') ||
            box.querySelector('[data-testid="conversation-archived-banner"]')
          );
        }

        function hasNativeContextToolbar(box) {
          if (!box || typeof box.querySelector !== "function") return false;
          return Boolean(
            box.querySelector('[data-testid="input-box-bottom-toolbar"]') ||
            box.querySelector('[data-testid="location-selector-trigger"]') ||
            box.querySelector('[data-testid="project-selector-trigger"]')
          );
        }

        function findComposerCard(box) {
          if (!box) return null;
          var children = box.children || [];
          for (var i = 0; i < children.length; i++) {
            var ch = children[i];
            if (ch && ch.classList && ch.classList.contains("surface-composer-card")) {
              return ch;
            }
          }
          if (typeof box.querySelector === "function") {
            return box.querySelector(".surface-composer-card");
          }
          return null;
        }

        function findMainComposerBox() {
          var candidates = [];
          try {
            var list = document.querySelectorAll('[id="' + CTX_COMPOSER_ID + '"]');
            for (var i = 0; i < list.length; i++) {
              candidates.push(list[i]);
            }
          } catch (_) {}
          if (candidates.length === 0) {
            var byId = document.getElementById(CTX_COMPOSER_ID);
            if (byId) candidates.push(byId);
          }
          for (var j = 0; j < candidates.length; j++) {
            var box = candidates[j];
            if (!box || box.nodeType !== 1) continue;
            if (isInsideAuxPane(box)) continue;
            if (isArchivedComposerBox(box)) continue;
            var card = findComposerCard(box);
            if (!card || !card.parentElement) continue;
            return { box: box, card: card };
          }
          return null;
        }

        function isIgnoredBreadcrumbText(txt) {
          if (!txt) return true;
          if (txt === "/" || txt === ">" || txt === "-" || txt === "|") return true;
          if (txt === BRAND_NAME || BRAND_WORDMARK_EXACT_RE.test(txt)) return true;
          if (TOP_BAR_BTN_ARIA_RE.test(txt)) return true;
          return false;
        }

        function extractProjectNameFromBreadcrumbNode(el, isExplicitProjectNode) {
          if (!el) return "";
          if (isExplicitProjectNode) {
            var directTxt = String(el.textContent || "").trim();
            if (directTxt && !isIgnoredBreadcrumbText(directTxt)) return directTxt;
          }
          var segments = [];
          var children = el.children || [];
          for (var i = 0; i < children.length; i++) {
            var ch = children[i];
            if (!ch || ch.tagName === "SVG") continue;
            var aria = String((ch.getAttribute && ch.getAttribute("aria-label")) || "").trim();
            if (aria && TOP_BAR_BTN_ARIA_RE.test(aria)) continue;
            var t = String(ch.textContent || "").trim();
            if (!isIgnoredBreadcrumbText(t)) {
              segments.push(t);
            }
          }
          if (segments.length >= 2) {
            return segments[0];
          }
          if (segments.length === 1 && Array.isArray(moveState.projects)) {
            for (var p = 0; p < moveState.projects.length; p++) {
              if (moveState.projects[p].name === segments[0]) {
                return segments[0];
              }
            }
          }
          return "";
        }

        function resolveProjectNameFromBreadcrumb(sidebar) {
          var explicitSelectors = [
            '[data-testid="conversation-project-breadcrumb"]',
            '[data-testid="breadcrumb-project"]',
            '[data-testid="header-project-name"]',
            '[data-testid="project-breadcrumb"]',
            '[data-testid="workspace-breadcrumb"]'
          ];
          for (var s = 0; s < explicitSelectors.length; s++) {
            var explicitEls = [];
            try {
              explicitEls = document.querySelectorAll(explicitSelectors[s]);
            } catch (_) {
              continue;
            }
            for (var ei = 0; ei < explicitEls.length; ei++) {
              var el = explicitEls[ei];
              if (!el || isOwnContextNode(el)) continue;
              if (sidebar && sidebar.contains(el)) continue;
              if (el.closest && (el.closest("#" + HOST_ID) || el.closest("#" + MOVE_SUBMENU_ID))) continue;
              var name1 = extractProjectNameFromBreadcrumbNode(el, true);
              if (name1) return name1;
            }
          }

          var containerSelectors = [
            '[data-testid="conversation-breadcrumb"]',
            '[data-testid="conversation-header"]',
            'nav[aria-label="Breadcrumb"]',
            'nav[aria-label="breadcrumb"]',
            "header"
          ];
          for (var c = 0; c < containerSelectors.length; c++) {
            var contEls = [];
            try {
              contEls = document.querySelectorAll(containerSelectors[c]);
            } catch (_) {
              continue;
            }
            for (var ci = 0; ci < contEls.length; ci++) {
              var cel = contEls[ci];
              if (!cel || isOwnContextNode(cel)) continue;
              if (sidebar && sidebar.contains(cel)) continue;
              if (cel.closest && (cel.closest("#" + HOST_ID) || cel.closest("#" + MOVE_SUBMENU_ID))) continue;
              var name2 = extractProjectNameFromBreadcrumbNode(cel, false);
              if (name2) return name2;
            }
          }

          var title = String(document.title || "").trim();
          if (title) {
            var parts = title.split(/\s+[-·|]\s+/);
            if (parts.length >= 3) {
              var last = parts[parts.length - 1].trim();
              if (last === BRAND_NAME || BRAND_WORDMARK_EXACT_RE.test(last)) {
                var mid = parts[parts.length - 2].trim();
                if (mid && !isIgnoredBreadcrumbText(mid)) {
                  return mid;
                }
              }
            }
          }
          return "";
        }

        function matchProjectFromCache(projectId, normUri, nameHint) {
          var list = Array.isArray(moveState.projects) ? moveState.projects : [];
          for (var i = 0; i < list.length; i++) {
            if (projectId && list[i].id && list[i].id === projectId) return list[i];
          }
          for (var j = 0; j < list.length; j++) {
            if (normUri && list[j].normUri && list[j].normUri === normUri) return list[j];
          }
          if (nameHint) {
            var lowerHint = String(nameHint).trim().toLowerCase();
            for (var k = 0; k < list.length; k++) {
              if (list[k].name && list[k].name.toLowerCase() === lowerHint) return list[k];
            }
          }
          return null;
        }

        function resolveConversationContextProject(cascadeId) {
          var pid = "";
          var rawUri = "";
          var name = "";
          var explicitOutside = false;

          var ov = cascadeId ? ctxState.projectOverrideById[cascadeId] : null;
          if (ov && (Date.now() - ov.at) < 15000) {
            if (ov.projectId === OUTSIDE_PROJECT_ID) {
              explicitOutside = true;
            } else {
              pid = ov.projectId || "";
              rawUri = ov.workspaceUri || "";
              name = ov.workspaceName || "";
            }
          }

          if (!explicitOutside && !pid && !rawUri && !name) {
            var raw = cascadeId ? state.itemsMap[cascadeId] : null;
            if (raw && typeof raw === "object") {
              var meta = raw.trajectoryMetadata && typeof raw.trajectoryMetadata === "object" ? raw.trajectoryMetadata : null;
              if (meta && typeof meta.projectId === "string") {
                pid = meta.projectId.trim();
              }
              if (pid === OUTSIDE_PROJECT_ID) {
                explicitOutside = true;
                pid = "";
              } else {
                if (meta && Array.isArray(meta.workspaceUris) && meta.workspaceUris.length > 0 && typeof meta.workspaceUris[0] === "string") {
                  rawUri = meta.workspaceUris[0].trim();
                }
                if (!rawUri && Array.isArray(raw.workspaces) && raw.workspaces.length > 0 && raw.workspaces[0]) {
                  rawUri = String(raw.workspaces[0].workspaceFolderAbsoluteUri || raw.workspaces[0].uri || "").trim();
                }
                name = resolveProjectName(raw);
              }
            }
          }

          if (explicitOutside) {
            return {
              inProject: false,
              projectId: "",
              uri: "",
              normUri: "",
              path: "",
              name: "",
              displayName: I18N.ctxNoProject
            };
          }

          var normUri = normalizeComparableUri(rawUri);
          var matched = matchProjectFromCache(pid, normUri, name);
          var path = "";
          if (matched) {
            name = matched.name || name;
            pid = matched.id || pid;
            rawUri = matched.uri || rawUri;
            normUri = matched.normUri || normUri;
            path = matched.path || fileUriToPath(rawUri);
          } else {
            path = fileUriToPath(rawUri);
          }

          // Layer 3 fallback: page top-bar breadcrumb / title when Layer 1 & 2 have no project yet
          if (!name && !pid && !normUri) {
            var breadName = resolveProjectNameFromBreadcrumb(findSidebar());
            if (breadName) {
              name = breadName;
              var matchedBread = matchProjectFromCache("", "", breadName);
              if (matchedBread) {
                name = matchedBread.name || breadName;
                pid = matchedBread.id || "";
                rawUri = matchedBread.uri || "";
                normUri = matchedBread.normUri || "";
                path = matchedBread.path || fileUriToPath(rawUri);
              }
            }
          }

          var inProject = Boolean(name || pid || normUri);
          return {
            inProject: inProject,
            projectId: pid,
            uri: rawUri,
            normUri: normUri,
            path: path,
            name: name,
            displayName: name || I18N.ctxNoProject
          };
        }

        function invalidateContextGitCache(cascadeId) {
          if (!cascadeId) return;
          ctxState.gitGenById[cascadeId] = (ctxState.gitGenById[cascadeId] || 0) + 1;
          delete ctxState.gitStatusById[cascadeId];
          delete ctxState.gitStatusFetching[cascadeId];
        }

        function applyGitBranchUI(cascadeId) {
          if (!ctxState.branchBtn || !ctxState.branchLabel) return;
          var entry = cascadeId ? ctxState.gitStatusById[cascadeId] : null;
          if (entry && entry.hasRepo && entry.branch) {
            ctxState.branchLabel.textContent = entry.branch;
            ctxState.branchBtn.removeAttribute("title");
            ctxState.branchBtn.classList.remove("mgy-ctx-hidden");
            ctxState.branchBtn.style.display = "";
            ctxState.branchBtn.setAttribute("data-branch", entry.branch);
          } else {
            ctxState.branchLabel.textContent = "";
            ctxState.branchBtn.removeAttribute("title");
            ctxState.branchBtn.classList.add("mgy-ctx-hidden");
            ctxState.branchBtn.style.display = "none";
            ctxState.branchBtn.removeAttribute("data-branch");
            if (ctxState.popoverEl && ctxState.popoverKind === "branch") {
              closeContextPopover();
            }
          }
        }

        function fetchGitStatusForContext(cascadeId, force) {
          if (!cascadeId) return Promise.resolve(null);
          var cached = ctxState.gitStatusById[cascadeId];
          if (!force && cached && (Date.now() - cached.loadedAt) < CTX_GIT_CACHE_TTL_MS) {
            if (ctxState.activeCascadeId === cascadeId) {
              applyGitBranchUI(cascadeId);
            }
            return Promise.resolve(cached);
          }
          if (!force && ctxState.gitStatusFetching[cascadeId]) {
            return ctxState.gitStatusFetching[cascadeId];
          }
          if (force) {
            ctxState.gitGenById[cascadeId] = (ctxState.gitGenById[cascadeId] || 0) + 1;
          }
          var gen = ctxState.gitGenById[cascadeId] || 0;
          var headers = { "Content-Type": "application/json" };
          var csrf = getCsrfToken();
          if (csrf) headers["x-codeium-csrf-token"] = csrf;

          var req = fetch("/gateway/git/status", {
            method: "POST",
            headers: headers,
            credentials: "same-origin",
            body: JSON.stringify({ cascadeId: cascadeId })
          }).then(function(res) {
            if (!res || !res.ok) return null;
            return res.json();
          }).then(function(data) {
            var branch = data && typeof data.branch === "string" ? data.branch.trim() : "";
            var entry = {
              branch: branch,
              repoName: data && typeof data.repoName === "string" ? data.repoName.trim() : "",
              detached: Boolean(data && data.detached),
              hasRepo: Boolean(branch),
              loadedAt: Date.now()
            };
            if ((ctxState.gitGenById[cascadeId] || 0) === gen) {
              ctxState.gitStatusById[cascadeId] = entry;
              if (ctxState.activeCascadeId === cascadeId) {
                applyGitBranchUI(cascadeId);
              }
            }
            return entry;
          }).catch(function() {
            var fallback = { branch: "", repoName: "", detached: false, hasRepo: false, loadedAt: Date.now() };
            if ((ctxState.gitGenById[cascadeId] || 0) === gen) {
              ctxState.gitStatusById[cascadeId] = fallback;
              if (ctxState.activeCascadeId === cascadeId) {
                applyGitBranchUI(cascadeId);
              }
            }
            return fallback;
          }).finally(function() {
            if (ctxState.gitStatusFetching[cascadeId] === req) {
              delete ctxState.gitStatusFetching[cascadeId];
            }
          });

          ctxState.gitStatusFetching[cascadeId] = req;
          return req;
        }

        function fetchGatewayStatusForContext(force) {
          var fresh = ctxState.gatewayStatus && (Date.now() - ctxState.gatewayStatusLoadedAt) < CTX_STATUS_CACHE_TTL_MS;
          if (!force && fresh) {
            return Promise.resolve(ctxState.gatewayStatus);
          }
          if (ctxState.gatewayStatusFetching) {
            return ctxState.gatewayStatusFetching;
          }
          var req = fetch("/gateway/status", {
            method: "GET",
            credentials: "same-origin"
          }).then(function(res) {
            if (!res || !res.ok) throw new Error("http " + (res ? res.status : 0));
            return res.json();
          }).then(function(data) {
            var parsed = {
              gatewayName: data && typeof data.gateway_name === "string" ? data.gateway_name.trim() : "",
              status: data && typeof data.status === "string" ? data.status.trim() : "connected",
              os: data && typeof data.os === "string" ? data.os.trim() : (data && typeof data.platform === "string" ? data.platform.trim() : "")
            };
            ctxState.gatewayStatus = parsed;
            ctxState.gatewayStatusLoadedAt = Date.now();
            return parsed;
          }).catch(function() {
            if (ctxState.gatewayStatus) return ctxState.gatewayStatus;
            return { gatewayName: "", status: "disconnected", os: "" };
          }).finally(function() {
            ctxState.gatewayStatusFetching = null;
          });
          ctxState.gatewayStatusFetching = req;
          return req;
        }

        function fetchGitBranchesForContext(cascadeId) {
          var headers = { "Content-Type": "application/json" };
          var csrf = getCsrfToken();
          if (csrf) headers["x-codeium-csrf-token"] = csrf;
          return fetch("/gateway/git/branches", {
            method: "POST",
            headers: headers,
            credentials: "same-origin",
            body: JSON.stringify({ cascadeId: cascadeId })
          }).then(function(res) {
            if (!res || !res.ok) throw new Error("http " + (res ? res.status : 0));
            return res.json();
          }).then(function(data) {
            var rawList = data && Array.isArray(data.branches) ? data.branches : [];
            var branches = [];
            var seen = Object.create(null);
            for (var i = 0; i < rawList.length; i++) {
              var item = rawList[i];
              var name = typeof item === "string" ? item.trim() : (item && typeof item.name === "string" ? item.name.trim() : "");
              if (name && !seen[name]) {
                seen[name] = true;
                branches.push(name);
              }
            }
            var current = data && typeof data.current === "string" ? data.current.trim() : "";
            if (!current) {
              var cached = ctxState.gitStatusById[cascadeId];
              if (cached && cached.branch) current = cached.branch;
            }
            if (current && !seen[current]) {
              branches.unshift(current);
            }
            return { branches: branches, current: current };
          });
        }

        function checkoutGitBranchForContext(cascadeId, branch) {
          var headers = { "Content-Type": "application/json" };
          var csrf = getCsrfToken();
          if (csrf) headers["x-codeium-csrf-token"] = csrf;
          return fetch("/gateway/git/checkout", {
            method: "POST",
            headers: headers,
            credentials: "same-origin",
            body: JSON.stringify({ cascadeId: cascadeId, branch: branch })
          }).then(function(res) {
            return res.json().catch(function() { return {}; }).then(function(data) {
              if (!res || !res.ok || (data && data.ok === false)) {
                var msg = (data && (data.error || data.message)) || I18N.ctxBranchSwitchFailed;
                throw new Error(String(msg));
              }
              return data;
            });
          });
        }

        function copyTextToClipboard(text) {
          if (!text) return Promise.resolve(false);
          try {
            if (typeof navigator !== "undefined" && navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
              return Promise.resolve(navigator.clipboard.writeText(text)).then(function() {
                return true;
              }, function() {
                return fallbackCopyText(text);
              });
            }
          } catch (_) {}
          return Promise.resolve(fallbackCopyText(text));
        }

        function fallbackCopyText(text) {
          try {
            var ta = document.createElement("textarea");
            ta.value = text;
            ta.setAttribute("readonly", "readonly");
            ta.style.position = "fixed";
            ta.style.opacity = "0";
            ta.style.pointerEvents = "none";
            (document.body || document.documentElement).appendChild(ta);
            if (typeof ta.select === "function") ta.select();
            var ok = typeof document.execCommand === "function" ? Boolean(document.execCommand("copy")) : false;
            safeRemoveNode(ta);
            return ok;
          } catch (_) {
            return false;
          }
        }

        function closeContextPopover() {
          if (ctxState.copyFeedbackTimer) {
            clearTimeout(ctxState.copyFeedbackTimer);
            ctxState.copyFeedbackTimer = null;
          }
          if (ctxState.popoverTrigger) {
            ctxState.popoverTrigger.classList.remove("is-open");
            ctxState.popoverTrigger.setAttribute("aria-expanded", "false");
          }
          if (ctxState.popoverEl) {
            safeRemoveNode(ctxState.popoverEl);
          }
          if (typeof window !== "undefined" && window.AgySelect && typeof window.AgySelect.close === "function" && ctxState.popoverKind === "project") {
            try { window.AgySelect.close(); } catch (_) {}
          }
          ctxState.popoverEl = null;
          ctxState.popoverKind = "";
          ctxState.popoverTrigger = null;
          ctxState.popoverCascadeId = "";
          ctxState.branchSwitching = false;
        }

        function positionContextPopover(trigger, popover) {
          if (!trigger || !popover) return;
          var rect = trigger.getBoundingClientRect ? trigger.getBoundingClientRect() : { left: 24, right: 144, top: 400, bottom: 428, width: 120, height: 28 };
          var vw = window.innerWidth || (document.documentElement && document.documentElement.clientWidth) || 1024;
          var vh = window.innerHeight || (document.documentElement && document.documentElement.clientHeight) || 768;
          var popRect = popover.getBoundingClientRect ? popover.getBoundingClientRect() : { width: 220, height: 180 };
          var popW = popRect.width || 220;
          var popH = popRect.height || 180;

          var left = rect.left;
          if (left + popW > vw - 8) {
            left = vw - popW - 8;
          }
          if (left < 8) {
            left = 8;
          }

          var top = rect.top - popH - 6;
          if (top < 8) {
            var below = rect.bottom + 6;
            if (below + popH <= vh - 8) {
              top = below;
            } else {
              top = 8;
            }
          }

          popover.style.left = Math.round(left) + "px";
          popover.style.top = Math.round(top) + "px";
        }

        function createContextPopoverShell(kind, testId, trigger, cascadeId) {
          closeMoveSubmenu();
          closeContextPopover();
          ensureStyles();

          var pop = document.createElement("div");
          pop.id = CTX_POPOVER_ID;
          pop.setAttribute("role", "menu");
          pop.setAttribute("data-testid", testId);
          pop.setAttribute("data-mgy-popover-kind", kind);
          pop.setAttribute("data-native-scrollbar", "");
          pop.className = "agy-overlay surface-glass bg-card text-foreground rounded-xl border border-border shadow-md min-w-[200px] max-w-[320px] max-h-[min(340px,calc(100dvh-16px))] overflow-y-auto p-1 flex flex-col gap-px";
          pop.setAttribute("data-mgy-theme", detectDarkTheme(findSidebar()) ? "dark" : "light");

          pop.addEventListener("pointerdown", function(e) {
            e.stopPropagation();
          });

          (document.body || document.documentElement).appendChild(pop);
          ctxState.popoverEl = pop;
          ctxState.popoverKind = kind;
          ctxState.popoverTrigger = trigger;
          ctxState.popoverCascadeId = cascadeId;
          trigger.classList.add("is-open");
          trigger.setAttribute("aria-expanded", "true");
          return pop;
        }

        function renderLocationPopoverContent(pop, trigger, cascadeId, gwStatus) {
          pop.textContent = "";
          var proj = resolveConversationContextProject(cascadeId);
          var hostTitle = (gwStatus && gwStatus.gatewayName) ? gwStatus.gatewayName : I18N.ctxThisComputer;
          var isConnected = !gwStatus || gwStatus.status === "connected" || gwStatus.status === "";
          var statusText = isConnected ? I18N.ctxConnected : I18N.ctxDisconnected;
          var platLabel = gwStatus ? formatPlatformLabel(gwStatus.os) : "";

          var header = document.createElement("div");
          header.className = "mgy-ctx-loc-header";
          header.setAttribute("data-testid", "mgy-convo-location-host");
          header.appendChild(createMonitorIcon());

          var info = document.createElement("div");
          info.className = "mgy-ctx-loc-info";
          var titleEl = document.createElement("div");
          titleEl.className = "mgy-ctx-loc-title";
          titleEl.textContent = hostTitle;
          info.appendChild(titleEl);

          var subEl = document.createElement("div");
          subEl.className = "mgy-ctx-loc-sub";
          var dot = document.createElement("span");
          dot.className = "mgy-ctx-status-dot " + (isConnected ? "is-connected" : "is-disconnected");
          subEl.appendChild(dot);
          var subText = document.createElement("span");
          subText.textContent = platLabel ? (statusText + " · " + platLabel) : statusText;
          subEl.appendChild(subText);
          info.appendChild(subEl);

          header.appendChild(info);
          header.appendChild(createCheckIcon());
          pop.appendChild(header);

          var sep = document.createElement("div");
          sep.className = "mgy-move-sep h-px bg-border my-1 mx-1";
          sep.setAttribute("role", "separator");
          pop.appendChild(sep);

          if (proj.path) {
            var copyBtn = document.createElement("button");
            copyBtn.type = "button";
            copyBtn.setAttribute("role", "menuitem");
            copyBtn.setAttribute("data-testid", "mgy-convo-copy-path-btn");
            copyBtn.setAttribute("data-path", proj.path);
            copyBtn.className = "agy-overlay-item mgy-move-item mgy-ctx-path-btn text-secondary-foreground hover:bg-secondary hover:text-foreground";
            copyBtn.setAttribute("data-mgy-tip", proj.path);

            var pathSpan = document.createElement("span");
            pathSpan.className = "mgy-ctx-path-text";
            pathSpan.textContent = proj.path;
            copyBtn.appendChild(pathSpan);

            var badgeSpan = document.createElement("span");
            badgeSpan.className = "mgy-ctx-copy-badge";
            badgeSpan.textContent = I18N.ctxCopyPath;
            copyBtn.appendChild(badgeSpan);

            copyBtn.addEventListener("pointerdown", function(e) {
              e.stopPropagation();
            });
            copyBtn.addEventListener("click", function(e) {
              e.preventDefault();
              e.stopPropagation();
              copyTextToClipboard(proj.path).then(function() {
                if (ctxState.popoverEl !== pop || !isNodeConnected(pop)) return;
                badgeSpan.textContent = I18N.ctxCopied;
                if (ctxState.copyFeedbackTimer) clearTimeout(ctxState.copyFeedbackTimer);
                ctxState.copyFeedbackTimer = setTimeout(function() {
                  ctxState.copyFeedbackTimer = null;
                  if (ctxState.popoverEl === pop && isNodeConnected(pop)) {
                    badgeSpan.textContent = I18N.ctxCopyPath;
                  }
                }, 1500);
              });
            });
            pop.appendChild(copyBtn);
          } else {
            var noPath = document.createElement("div");
            noPath.className = "mgy-move-empty";
            noPath.textContent = I18N.ctxNoPath;
            pop.appendChild(noPath);
          }

          positionContextPopover(trigger, pop);
        }

        function openLocationPopover(trigger, cascadeId) {
          if (ctxState.popoverEl && ctxState.popoverKind === "location") {
            closeContextPopover();
            return;
          }
          var pop = createContextPopoverShell("location", "mgy-convo-location-popover", trigger, cascadeId);
          renderLocationPopoverContent(pop, trigger, cascadeId, ctxState.gatewayStatus);
          fetchGatewayStatusForContext(false).then(function(gwStatus) {
            if (ctxState.popoverEl !== pop || !isNodeConnected(pop)) return;
            renderLocationPopoverContent(pop, trigger, cascadeId, gwStatus);
          });
        }

        function renderProjectPopoverContent(pop, trigger, cascadeId, projects, loading) {
          pop.textContent = "";
          var cur = resolveConversationContextProject(cascadeId);
          var list = Array.isArray(projects) ? projects : [];
          if (loading && list.length === 0) {
            var loadEl = document.createElement("div");
            loadEl.className = "mgy-move-empty";
            loadEl.textContent = I18N.moveLoading;
            pop.appendChild(loadEl);
            positionContextPopover(trigger, pop);
            return;
          }
          if (list.length === 0 && !cur.inProject) {
            var emptyEl = document.createElement("div");
            emptyEl.className = "mgy-move-empty";
            emptyEl.textContent = I18N.moveNoProjects;
            pop.appendChild(emptyEl);
          }
          for (var i = 0; i < list.length; i++) {
            (function(prj) {
              var isCurrent = Boolean(
                (prj.id && cur.projectId && prj.id === cur.projectId) ||
                (prj.normUri && cur.normUri && prj.normUri === cur.normUri) ||
                (!cur.projectId && !cur.normUri && cur.name && prj.name === cur.name)
              );
              pop.appendChild(buildMoveOptionButton({
                label: prj.name,
                icon: createFolderIcon(),
                checked: isCurrent,
                disabled: isCurrent,
                projectId: prj.id,
                workspaceUri: prj.uri,
                testId: "mgy-convo-project-option",
                onSelect: function() {
                  submitMoveConversationProject(cascadeId, prj.id, prj.uri, prj.name, null);
                }
              }));
            })(list[i]);
          }
          var sepNew = document.createElement("div");
          sepNew.className = "mgy-move-sep h-px bg-border my-1 mx-1";
          sepNew.setAttribute("role", "separator");
          pop.appendChild(sepNew);
          pop.appendChild(buildMoveOptionButton({
            label: I18N.newProject || "新建项目",
            icon: createNewProjectIcon(),
            checked: false,
            disabled: false,
            testId: "mgy-convo-project-new-option",
            onSelect: function() {
              closeContextPopover();
              if (typeof window.__mgyOpenNewProjectModal === "function") {
                window.__mgyOpenNewProjectModal({
                  cascadeId: cascadeId,
                  onCreated: function(createdProj) {
                    moveState.projects = null;
                    fetchProjectsForMove(true);
                    if (createdProj && createdProj.id && cascadeId) {
                      submitMoveConversationProject(cascadeId, createdProj.id, createdProj.uri || "", createdProj.name || "", null);
                    }
                  }
                });
              }
            }
          }));
          if (cur.inProject) {
            var sepOut = document.createElement("div");
            sepOut.className = "mgy-move-sep h-px bg-border my-1 mx-1";
            sepOut.setAttribute("role", "separator");
            pop.appendChild(sepOut);
            pop.appendChild(buildMoveOptionButton({
              label: I18N.moveOut,
              icon: createMoveOutIcon(),
              checked: false,
              disabled: false,
              projectId: OUTSIDE_PROJECT_ID,
              testId: "mgy-convo-project-outside-option",
              onSelect: function() {
                submitMoveConversationProject(cascadeId, OUTSIDE_PROJECT_ID, "", "", null);
              }
            }));
          }
          positionContextPopover(trigger, pop);
        }

        function openProjectPopoverWithAgySelect(trigger, cascadeId, projects, loading, replaceOpen) {
          var cur = resolveConversationContextProject(cascadeId);
          var list = Array.isArray(projects) ? projects : [];
          var currentVal = "";
          var byVal = {};
          var items = [];
          if (loading && list.length === 0) {
            items.push({ value: "__loading__", label: I18N.moveLoading, disabled: true });
          } else {
            for (var i = 0; i < list.length; i++) {
              var prj = list[i];
              var val = prj.id || prj.uri || prj.name || ("p_" + i);
              var isCurrent = Boolean(
                (prj.id && cur.projectId && prj.id === cur.projectId) ||
                (prj.normUri && cur.normUri && prj.normUri === cur.normUri) ||
                (!cur.projectId && !cur.normUri && cur.name && prj.name === cur.name)
              );
              if (isCurrent) currentVal = val;
              byVal[val] = prj;
              items.push({
                value: val,
                label: prj.name,
                searchText: [prj.name || "", prj.alias || "", prj.path || ""].join(" "),
                leadingIcon: AGY_FOLDER_ICON_SVG
              });
            }
          }
          var footerItems = [
            {
              label: I18N.newProject || "新建项目",
              leadingIcon: AGY_NEW_PROJ_ICON_SVG,
              hideArrow: true,
              testId: "mgy-convo-project-new-option",
              onClick: function() {
                if (typeof window.__mgyOpenNewProjectModal === "function") {
                  window.__mgyOpenNewProjectModal({
                    cascadeId: cascadeId,
                    onCreated: function(createdProj) {
                      moveState.projects = null;
                      fetchProjectsForMove(true);
                      if (createdProj && createdProj.id && cascadeId) {
                        submitMoveConversationProject(cascadeId, createdProj.id, createdProj.uri || "", createdProj.name || "", null);
                      }
                    }
                  });
                }
              }
            }
          ];
          if (cur.inProject) {
            footerItems.push({
              divider: true,
              label: I18N.moveOut,
              leadingIcon: AGY_MOVE_OUT_ICON_SVG,
              hideArrow: true,
              testId: "mgy-convo-project-outside-option",
              onClick: function() {
                submitMoveConversationProject(cascadeId, OUTSIDE_PROJECT_ID, "", "", null);
              }
            });
          }

          var prevSearch = "";
          if (replaceOpen) {
            var curSearch = document.querySelector('#mgy-sc-select-popover [data-testid="mgy-convo-project-search-input"]');
            if (curSearch) prevSearch = String(curSearch.value || "");
          }

          ctxState.popoverKind = "project";
          ctxState.popoverTrigger = trigger;
          ctxState.popoverCascadeId = cascadeId;
          trigger.classList.add("is-open");
          trigger.setAttribute("aria-expanded", "true");

          window.AgySelect.open({
            trigger: trigger,
            preferPlacement: "top",
            minWidth: 236,
            maxWidth: 320,
            maxHeight: 380,
            value: currentVal,
            items: items,
            searchable: true,
            searchPlaceholder: I18N.searchProjectsPlaceholder || "搜索工程项目",
            searchTestId: "mgy-convo-project-search-input",
            initialSearch: prevSearch,
            emptyText: I18N.noMatchingProjects || I18N.moveNoProjects,
            autoFocus: true,
            replaceOpen: Boolean(replaceOpen),
            ariaLabel: I18N.tabProjects || "项目",
            footer: footerItems,
            onSelect: function(val) {
              if (val && val === currentVal) return;
              var picked = byVal[val];
              if (!picked) return;
              submitMoveConversationProject(cascadeId, picked.id, picked.uri, picked.name, null);
            },
            onClose: function() {
              if (ctxState.popoverKind === "project" && ctxState.popoverTrigger === trigger) {
                trigger.classList.remove("is-open");
                trigger.setAttribute("aria-expanded", "false");
                ctxState.popoverKind = "";
                ctxState.popoverTrigger = null;
                ctxState.popoverCascadeId = "";
              }
            }
          });
        }

        function openProjectPopover(trigger, cascadeId) {
          var hasAgySelect = typeof window !== "undefined" && window.AgySelect && typeof window.AgySelect.open === "function";
          if (hasAgySelect) {
            if (typeof window.AgySelect.isOpenFor === "function" && window.AgySelect.isOpenFor(trigger)) {
              window.AgySelect.close();
              return;
            }
            closeMoveSubmenu();
            closeContextPopover();
            var hasCachedSel = Array.isArray(moveState.projects);
            openProjectPopoverWithAgySelect(trigger, cascadeId, moveState.projects, !hasCachedSel, false);
            fetchProjectsForMove(false).then(function(list) {
              if (!window.AgySelect || typeof window.AgySelect.isOpenFor !== "function" || !window.AgySelect.isOpenFor(trigger)) return;
              openProjectPopoverWithAgySelect(trigger, cascadeId, list, false, true);
            });
            return;
          }
          if (ctxState.popoverEl && ctxState.popoverKind === "project") {
            closeContextPopover();
            return;
          }
          var pop = createContextPopoverShell("project", "mgy-convo-project-popover", trigger, cascadeId);
          var hasCached = Array.isArray(moveState.projects);
          renderProjectPopoverContent(pop, trigger, cascadeId, moveState.projects, !hasCached);
          fetchProjectsForMove(false).then(function(list) {
            if (ctxState.popoverEl !== pop || !isNodeConnected(pop)) return;
            renderProjectPopoverContent(pop, trigger, cascadeId, list, false);
          });
        }

        function renderBranchPopoverContent(pop, trigger, cascadeId, branches, current, opts) {
          pop.textContent = "";
          var stateOpts = opts || {};

          if (stateOpts.loading) {
            var loadEl = document.createElement("div");
            loadEl.className = "mgy-move-empty";
            loadEl.textContent = stateOpts.switching ? I18N.ctxBranchSwitching : I18N.ctxBranchLoading;
            pop.appendChild(loadEl);
            positionContextPopover(trigger, pop);
            return;
          }

          if (stateOpts.error) {
            var errEl = document.createElement("div");
            errEl.className = "mgy-ctx-error";
            errEl.setAttribute("data-testid", "mgy-convo-branch-error");
            errEl.textContent = stateOpts.error;
            pop.appendChild(errEl);
          }

          var list = Array.isArray(branches) ? branches : [];
          if (list.length === 0) {
            var emptyEl = document.createElement("div");
            emptyEl.className = "mgy-move-empty";
            emptyEl.textContent = I18N.ctxNoBranches;
            pop.appendChild(emptyEl);
            positionContextPopover(trigger, pop);
            return;
          }

          for (var i = 0; i < list.length; i++) {
            (function(branchName) {
              var isCurrent = branchName === current;
              var btn = buildMoveOptionButton({
                label: branchName,
                icon: createGitBranchIcon("shrink-0 text-muted-foreground"),
                checked: isCurrent,
                disabled: isCurrent || ctxState.branchSwitching,
                testId: "mgy-convo-branch-option",
                onSelect: function() {
                  if (ctxState.branchSwitching || isCurrent) return;
                  ctxState.branchSwitching = true;
                  renderBranchPopoverContent(pop, trigger, cascadeId, list, current, { loading: true, switching: true });
                  checkoutGitBranchForContext(cascadeId, branchName).then(function(resData) {
                    var nextBranch = (resData && typeof resData.current === "string" && resData.current.trim())
                      ? resData.current.trim()
                      : branchName;
                    ctxState.gitGenById[cascadeId] = (ctxState.gitGenById[cascadeId] || 0) + 1;
                    ctxState.gitStatusById[cascadeId] = {
                      branch: nextBranch,
                      repoName: (ctxState.gitStatusById[cascadeId] && ctxState.gitStatusById[cascadeId].repoName) || "",
                      detached: false,
                      hasRepo: true,
                      loadedAt: Date.now()
                    };
                    if (ctxState.activeCascadeId === cascadeId) {
                      applyGitBranchUI(cascadeId);
                    }
                    closeContextPopover();
                  }).catch(function(err) {
                    ctxState.branchSwitching = false;
                    if (ctxState.popoverEl !== pop || !isNodeConnected(pop)) return;
                    var errMsg = (err && err.message) ? err.message : I18N.ctxBranchSwitchFailed;
                    renderBranchPopoverContent(pop, trigger, cascadeId, list, current, { error: errMsg });
                  });
                }
              });
              btn.setAttribute("data-branch", branchName);
              pop.appendChild(btn);
            })(list[i]);
          }

          positionContextPopover(trigger, pop);
        }

        function openBranchPopover(trigger, cascadeId) {
          if (ctxState.popoverEl && ctxState.popoverKind === "branch") {
            closeContextPopover();
            return;
          }
          var pop = createContextPopoverShell("branch", "mgy-convo-branch-popover", trigger, cascadeId);
          renderBranchPopoverContent(pop, trigger, cascadeId, [], "", { loading: true });
          fetchGitBranchesForContext(cascadeId).then(function(res) {
            if (ctxState.popoverEl !== pop || !isNodeConnected(pop)) return;
            renderBranchPopoverContent(pop, trigger, cascadeId, res.branches, res.current, {});
          }).catch(function(err) {
            if (ctxState.popoverEl !== pop || !isNodeConnected(pop)) return;
            var msg = (err && err.message) ? err.message : I18N.ctxNoBranches;
            renderBranchPopoverContent(pop, trigger, cascadeId, [], "", { error: msg });
          });
        }

        function createContextBarElement() {
          var bar = document.createElement("div");
          bar.id = CTX_BAR_ID;
          bar.setAttribute("data-testid", CTX_BAR_ID);
          bar.setAttribute("data-mgy-context-bar", "1");
          bar.className = "relative z-[1] flex w-full items-center justify-between py-1 gap-2 text-sm pl-1 pr-2";

          var wrap1 = document.createElement("div");
          wrap1.className = "flex items-center gap-0.5 min-w-0 flex-1";
          var wrap2 = document.createElement("div");
          wrap2.className = "no-focus-agent-input min-w-0";
          var wrap3 = document.createElement("div");
          wrap3.className = "flex items-center gap-0.5 flex-wrap min-w-0";

          // 1. Host / Environment trigger
          var locBtn = document.createElement("button");
          locBtn.type = "button";
          locBtn.setAttribute("data-testid", "mgy-convo-location-trigger");
          locBtn.setAttribute("data-mgy-ctx-trigger", "1");
          locBtn.setAttribute("aria-haspopup", "menu");
          locBtn.setAttribute("aria-expanded", "false");
          locBtn.className = "agy-button agy-button-custom inline-flex items-center font-medium transition-colors select-none outline-none cursor-pointer justify-center disabled:opacity-50 bg-transparent text-muted-foreground hover:text-foreground hover:bg-secondary focus-visible:text-foreground focus-visible:bg-secondary py-1 text-base rounded-full gap-1 pl-2 pr-1.5 max-w-[200px] w-fit select-none font-normal text-foreground hover:text-foreground mgy-ctx-trigger";
          locBtn.appendChild(createMonitorIcon());
          var locLabel = document.createElement("span");
          locLabel.className = "truncate";
          locLabel.textContent = I18N.ctxThisComputer;
          locBtn.appendChild(locLabel);
          locBtn.appendChild(createChevronDownIcon());
          locBtn.addEventListener("pointerdown", function(e) { e.stopPropagation(); });
          locBtn.addEventListener("click", function(e) {
            e.preventDefault();
            e.stopPropagation();
            if (!ctxState.activeCascadeId) return;
            openLocationPopover(locBtn, ctxState.activeCascadeId);
          });

          // 2. Project trigger
          var projBtn = document.createElement("button");
          projBtn.type = "button";
          projBtn.setAttribute("data-testid", "mgy-convo-project-trigger");
          projBtn.setAttribute("data-mgy-ctx-trigger", "1");
          projBtn.setAttribute("aria-haspopup", "menu");
          projBtn.setAttribute("aria-expanded", "false");
          projBtn.className = "agy-button agy-button-custom inline-flex items-center font-medium transition-colors select-none outline-none cursor-pointer justify-center disabled:opacity-50 bg-transparent text-muted-foreground hover:text-foreground hover:bg-secondary focus-visible:text-foreground focus-visible:bg-secondary py-1 text-base rounded-full gap-1 pl-2 pr-1.5 max-w-[300px] min-w-0 w-fit select-none font-normal text-foreground hover:text-foreground mgy-ctx-trigger";
          projBtn.appendChild(createMaterialFolderIcon());
          var projLabel = document.createElement("span");
          projLabel.className = "truncate";
          projLabel.textContent = I18N.ctxNoProject;
          projBtn.appendChild(projLabel);
          projBtn.appendChild(createChevronDownIcon());
          projBtn.addEventListener("pointerdown", function(e) { e.stopPropagation(); });
          projBtn.addEventListener("click", function(e) {
            e.preventDefault();
            e.stopPropagation();
            if (!ctxState.activeCascadeId) return;
            openProjectPopover(projBtn, ctxState.activeCascadeId);
          });

          // 3. Git Branch trigger (hidden by default until Git repo branch resolves)
          var branchBtn = document.createElement("button");
          branchBtn.type = "button";
          branchBtn.setAttribute("data-testid", "mgy-convo-branch-trigger");
          branchBtn.setAttribute("data-mgy-ctx-trigger", "1");
          branchBtn.setAttribute("aria-haspopup", "menu");
          branchBtn.setAttribute("aria-expanded", "false");
          branchBtn.className = "agy-button agy-button-custom inline-flex items-center font-medium transition-colors select-none outline-none cursor-pointer justify-center disabled:opacity-50 bg-transparent text-muted-foreground hover:text-foreground hover:bg-secondary focus-visible:text-foreground focus-visible:bg-secondary w-fit min-w-0 h-7 px-1.5 gap-1 font-normal rounded-full text-base mgy-ctx-trigger mgy-ctx-hidden";
          branchBtn.style.display = "none";
          branchBtn.appendChild(createGitBranchIcon("shrink-0"));
          var branchLabel = document.createElement("span");
          branchLabel.className = "truncate max-w-[180px]";
          branchBtn.appendChild(branchLabel);
          branchBtn.appendChild(createChevronDownIcon());
          branchBtn.addEventListener("pointerdown", function(e) { e.stopPropagation(); });
          branchBtn.addEventListener("click", function(e) {
            e.preventDefault();
            e.stopPropagation();
            if (!ctxState.activeCascadeId) return;
            openBranchPopover(branchBtn, ctxState.activeCascadeId);
          });

          wrap3.appendChild(locBtn);
          wrap3.appendChild(projBtn);
          wrap3.appendChild(branchBtn);
          wrap2.appendChild(wrap3);
          wrap1.appendChild(wrap2);
          bar.appendChild(wrap1);

          ctxState.barEl = bar;
          ctxState.locationBtn = locBtn;
          ctxState.locationLabel = locLabel;
          ctxState.projectBtn = projBtn;
          ctxState.projectLabel = projLabel;
          ctxState.branchBtn = branchBtn;
          ctxState.branchLabel = branchLabel;
          return bar;
        }

        function removeContextBar() {
          closeContextPopover();
          ctxState.activeCascadeId = "";
          if (ctxState.barEl) {
            safeRemoveNode(ctxState.barEl);
          }
          try {
            var leftovers = document.querySelectorAll('[data-mgy-context-bar="1"], #' + CTX_BAR_ID);
            for (var i = 0; i < leftovers.length; i++) {
              safeRemoveNode(leftovers[i]);
            }
          } catch (_) {}
        }

        function refreshContextBarLabels() {
          if (!ctxState.barEl || !isNodeConnected(ctxState.barEl) || !ctxState.activeCascadeId) return;
          var proj = resolveConversationContextProject(ctxState.activeCascadeId);
          if (ctxState.locationLabel && ctxState.locationLabel.textContent !== I18N.ctxThisComputer) {
            ctxState.locationLabel.textContent = I18N.ctxThisComputer;
          }
          if (ctxState.projectLabel && ctxState.projectLabel.textContent !== proj.displayName) {
            ctxState.projectLabel.textContent = proj.displayName;
          }
          if (ctxState.projectBtn) {
            if (ctxState.projectBtn.removeAttribute) ctxState.projectBtn.removeAttribute("title");
            var nextTip = (proj.path && proj.path !== proj.displayName) ? proj.path : "";
            if (nextTip) {
              if (ctxState.projectBtn.getAttribute("data-mgy-tip") !== nextTip) {
                ctxState.projectBtn.setAttribute("data-mgy-tip", nextTip);
              }
            } else if (ctxState.projectBtn.getAttribute("data-mgy-tip")) {
              ctxState.projectBtn.removeAttribute("data-mgy-tip");
            }
          }
          var themeTarget = detectDarkTheme(findSidebar()) ? "dark" : "light";
          if (ctxState.barEl.getAttribute("data-mgy-theme") !== themeTarget) {
            ctxState.barEl.setAttribute("data-mgy-theme", themeTarget);
          }
        }

        function onConversationProjectMoved(cascadeId, resPID, resURI, resName) {
          if (!cascadeId) return;
          ctxState.projectOverrideById[cascadeId] = {
            projectId: resPID || "",
            workspaceUri: resURI || "",
            workspaceName: resName || "",
            at: Date.now()
          };
          invalidateContextGitCache(cascadeId);
          if (ctxState.activeCascadeId === cascadeId && ctxState.barEl && isNodeConnected(ctxState.barEl)) {
            refreshContextBarLabels();
            applyGitBranchUI(cascadeId);
            fetchGitStatusForContext(cascadeId, true);
          }
        }

        function mountOrSyncContextBar() {
          var cascadeId = extractConversationIdFromPath(location.pathname);
          if (!cascadeId) {
            removeContextBar();
            return false;
          }

          var found = findMainComposerBox();
          if (!found || hasNativeContextToolbar(found.box)) {
            removeContextBar();
            return false;
          }

          ensureStyles();

          var bar = ctxState.barEl || createContextBarElement();

          // Deduplicate any stray bars outside our tracked bar element
          try {
            var existingBars = document.querySelectorAll('[data-mgy-context-bar="1"], #' + CTX_BAR_ID);
            for (var i = 0; i < existingBars.length; i++) {
              if (existingBars[i] !== bar) {
                safeRemoveNode(existingBars[i]);
              }
            }
          } catch (_) {}

          if (bar.parentElement !== found.card.parentElement || bar.nextElementSibling !== found.card) {
            found.card.parentElement.insertBefore(bar, found.card);
          }

          var routeSwitched = ctxState.activeCascadeId !== cascadeId;
          if (routeSwitched) {
            closeContextPopover();
            ctxState.activeCascadeId = cascadeId;
          }

          refreshContextBarLabels();
          applyGitBranchUI(cascadeId);

          if (!Array.isArray(moveState.projects)) {
            fetchProjectsForMove(false);
          }

          var cachedGit = ctxState.gitStatusById[cascadeId];
          if (!cachedGit || (Date.now() - cachedGit.loadedAt) >= CTX_GIT_CACHE_TTL_MS) {
            fetchGitStatusForContext(cascadeId, false);
          }

          return true;
        }

        function scheduleContextBarSync() {
          if (ctxState.syncScheduled) return;
          ctxState.syncScheduled = true;
          Promise.resolve().then(function() {
            ctxState.syncScheduled = false;
            mountOrSyncContextBar();
          });
        }

        var tasksDismissShield = null;
        var tasksShieldSeq = 0;
        var tasksShieldInstalled = false;

        function ensureTasksDismissShieldInstalled() {
          if (tasksShieldInstalled || typeof document.addEventListener !== "function") return;
          tasksShieldInstalled = true;
          var swallowEnd = function(ev) {
            if (!tasksDismissShield) return;
            if (Date.now() > tasksDismissShield.until) {
              tasksDismissShield = null;
              return;
            }
            if (tasksDismissShield.seq !== tasksShieldSeq) return;
            tasksDismissShield.ended = true;
            tasksDismissShield.until = Date.now() + 420;
            if (ev && ev.cancelable !== false && typeof ev.preventDefault === "function") ev.preventDefault();
            if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
            if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
          };
          document.addEventListener("mousedown", function(ev) {
            if (!tasksDismissShield || Date.now() > tasksDismissShield.until || tasksDismissShield.seq !== tasksShieldSeq) return;
            if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
            if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
            if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
          }, true);
          document.addEventListener("pointerup", swallowEnd, true);
          document.addEventListener("mouseup", swallowEnd, true);
          document.addEventListener("touchend", swallowEnd, { capture: true, passive: false });
          document.addEventListener("click", function(ev) {
            if (!tasksDismissShield) return;
            if (Date.now() > tasksDismissShield.until) {
              tasksDismissShield = null;
              return;
            }
            if (tasksDismissShield.seq !== tasksShieldSeq) return;
            if (ev && typeof ev.preventDefault === "function") ev.preventDefault();
            if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
            if (ev && typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
            tasksDismissShield = null;
          }, true);
        }

        function armTasksDismissShield(ev) {
          ensureTasksDismissShieldInstalled();
          tasksShieldSeq += 1;
          tasksDismissShield = { seq: tasksShieldSeq, ended: false, until: Date.now() + 420 };
          if (ev) {
            if (typeof ev.preventDefault === "function") ev.preventDefault();
            if (typeof ev.stopPropagation === "function") ev.stopPropagation();
            if (typeof ev.stopImmediatePropagation === "function") ev.stopImmediatePropagation();
          }
        }

        function installContextBarListeners() {
          ensureTasksDismissShieldInstalled();
          document.addEventListener("pointerdown", function(e) {
            if (tasksDismissShield && (tasksDismissShield.ended || Date.now() > tasksDismissShield.until)) {
              tasksDismissShield = null;
            }
            if (!ctxState.popoverEl) return;
            var t = e && e.target;
            var insidePop = t && t.closest && t.closest("#" + CTX_POPOVER_ID);
            if (!insidePop) {
              closeContextPopover();
              armTasksDismissShield(e);
            }
          }, true);

          document.addEventListener("keydown", function(e) {
            if (e && e.key === "Escape" && ctxState.popoverEl) {
              closeContextPopover();
            }
          }, true);

          window.addEventListener("resize", function() {
            if (ctxState.popoverEl) {
              closeContextPopover();
            }
          });
        }

        // -------------------------------------------------------------------
        // Desktop System Settings Modal: AnGe-Gravity Nav Item & Native Panel
        // -------------------------------------------------------------------
        var ANGE_NAV_TESTID = "settings-nav-item-ange-gravity";
        var ANGE_NAV_WRAP_ATTR = "data-mgy-ange-nav-wrap";
        var ANGE_PANEL_ID = "mgy-ange-settings-panel";
        var ANGE_DISMISS_POPOVER_ID = "mgy-ange-dismiss-popover";
        var ANGE_HIDDEN_ATTR = "data-mgy-hidden-by-ange";
        var ANGE_PREV_DISPLAY_ATTR = "data-mgy-ange-prev-display";
        var ANGE_SIDEBAR_ACTIVE_ATTR = "data-mgy-ange-active";
        var ANGE_SIDEBAR_BOUND_ATTR = "data-mgy-ange-bound";
        var SETTINGS_SEARCH_PH_RE = /^Search settings(\.\.\.)?$/i;

        var angeSettingsState = {
          active: false,
          sidebarEl: null,
          contentRootEl: null,
          navWrapEl: null,
          navBtnEl: null,
          panelEl: null,
          dismissTriggerEl: null,
          dismissLabelEl: null,
          dismissPopoverEl: null,
          presetBtns: [],
          decBtnEl: null,
          incBtnEl: null,
          radiusInputEl: null,
          resetBtnEl: null,
          summaryEl: null,
          syncScheduled: false
        };

        function isOwnSettingsNode(n) {
          if (!n || n.nodeType !== 1) return false;
          if (n.id === ANGE_PANEL_ID || n.id === ANGE_DISMISS_POPOVER_ID) return true;
          if (typeof n.getAttribute === "function") {
            if (n.getAttribute(ANGE_NAV_WRAP_ATTR) === "1") return true;
            if (n.getAttribute("data-testid") === ANGE_NAV_TESTID) return true;
          }
          if (n.closest) {
            if (n.closest("#" + ANGE_PANEL_ID)) return true;
            if (n.closest("#" + ANGE_DISMISS_POPOVER_ID)) return true;
            if (n.closest('[' + ANGE_NAV_WRAP_ATTR + '="1"]')) return true;
            if (n.closest('[data-testid="' + ANGE_NAV_TESTID + '"]')) return true;
          }
          return false;
        }

        function isOwnSettingsMutation(m) {
          if (!m) return false;
          if (isOwnSettingsNode(m.target)) return true;
          if (m.type === "childList") {
            var added = m.addedNodes || [];
            var removed = m.removedNodes || [];
            if (added.length === 0 && removed.length === 0) return false;
            for (var i = 0; i < added.length; i++) {
              if (!isOwnSettingsNode(added[i])) return false;
            }
            for (var j = 0; j < removed.length; j++) {
              if (!isOwnSettingsNode(removed[j])) return false;
            }
            return true;
          }
          return false;
        }

        function createSelectChevronIcon() {
          return createSvgIcon(14, [
            "M6 9l6 6 6-6"
          ], "mgy-ange-select-chevron shrink-0", "1.6");
        }

        function getAngeDismissOptions(currentVal) {
          var list = [
            { value: "0", label: I18N.angeDismissOpt0 },
            { value: "5", label: I18N.angeDismissOpt5 },
            { value: "15", label: I18N.angeDismissOpt15 },
            { value: "30", label: I18N.angeDismissOpt30 },
            { value: "60", label: I18N.angeDismissOpt60 },
            { value: "120", label: I18N.angeDismissOpt120 },
            { value: "1440", label: I18N.angeDismissOpt1440 },
            { value: "-1", label: I18N.angeDismissOptNever }
          ];
          var curStr = String(clampDismissMinutes(currentVal));
          var found = false;
          for (var i = 0; i < list.length; i++) {
            if (list[i].value === curStr) {
              found = true;
              break;
            }
          }
          if (!found) {
            list.push({
              value: curStr,
              label: I18N.angeDismissCustomMin.replace("{n}", curStr),
              custom: true
            });
          }
          return list;
        }

        function resolveAngeDismissLabel(val) {
          var str = String(clampDismissMinutes(val));
          var opts = getAngeDismissOptions(val);
          for (var i = 0; i < opts.length; i++) {
            if (opts[i].value === str) return opts[i].label;
          }
          return I18N.angeDismissCustomMin.replace("{n}", str);
        }

        function closeAngeDismissPopover(restoreFocus) {
          var trigger = angeSettingsState.dismissTriggerEl;
          if (trigger) {
            trigger.classList.remove("is-open");
            trigger.setAttribute("aria-expanded", "false");
          }
          if (angeSettingsState.dismissPopoverEl) {
            safeRemoveNode(angeSettingsState.dismissPopoverEl);
          }
          var stray = document.getElementById(ANGE_DISMISS_POPOVER_ID);
          if (stray) safeRemoveNode(stray);
          angeSettingsState.dismissPopoverEl = null;
          if (restoreFocus && trigger && typeof trigger.focus === "function") {
            try { trigger.focus(); } catch (_) {}
          }
        }

        function positionAngeDismissPopover(trigger, popover) {
          if (!trigger || !popover) return;
          var rect = trigger.getBoundingClientRect ? trigger.getBoundingClientRect() : { left: 240, right: 420, top: 200, bottom: 234, width: 180, height: 34 };
          var vw = window.innerWidth || (document.documentElement && document.documentElement.clientWidth) || 1024;
          var vh = window.innerHeight || (document.documentElement && document.documentElement.clientHeight) || 768;
          var minW = Math.max(184, Math.round(rect.width || 184));
          popover.style.minWidth = minW + "px";
          var popRect = popover.getBoundingClientRect ? popover.getBoundingClientRect() : { width: minW, height: 260 };
          var popW = Math.max(minW, popRect.width || minW);
          var popH = popRect.height || 260;

          var left = rect.right - popW;
          if (left + popW > vw - 8) left = vw - popW - 8;
          if (left < 8) left = 8;

          var top = rect.bottom + 6;
          if (top + popH > vh - 8) {
            var above = rect.top - popH - 6;
            if (above >= 8) {
              top = above;
            } else {
              top = Math.max(8, vh - popH - 8);
            }
          }
          popover.style.left = Math.round(left) + "px";
          popover.style.top = Math.round(top) + "px";
        }

        function focusAngeDismissOption(indexDelta, fromSelected) {
          var pop = angeSettingsState.dismissPopoverEl;
          if (!pop || typeof pop.querySelectorAll !== "function") return;
          var items = pop.querySelectorAll('[role="option"]');
          if (!items || items.length === 0) return;
          var targetIdx = 0;
          if (fromSelected) {
            for (var i = 0; i < items.length; i++) {
              if (items[i].getAttribute("aria-selected") === "true") {
                targetIdx = i;
                break;
              }
            }
            if (indexDelta === -1) targetIdx = items.length - 1;
          } else {
            var activeIdx = -1;
            for (var j = 0; j < items.length; j++) {
              if (items[j] === document.activeElement) {
                activeIdx = j;
                break;
              }
            }
            if (activeIdx < 0) {
              targetIdx = indexDelta < 0 ? items.length - 1 : 0;
            } else {
              targetIdx = (activeIdx + indexDelta + items.length) % items.length;
            }
          }
          var el = items[targetIdx];
          if (el && typeof el.focus === "function") {
            try { el.focus(); } catch (_) {}
          }
        }

        function renderAngeDismissPopoverOptions(pop) {
          if (!pop) return;
          pop.textContent = "";
          var curStr = String(clampDismissMinutes(uiPrefsState.completedTaskDismissMinutes));
          var options = getAngeDismissOptions(uiPrefsState.completedTaskDismissMinutes);
          for (var i = 0; i < options.length; i++) {
            (function(opt) {
              var isSelected = opt.value === curStr;
              var btn = document.createElement("button");
              btn.type = "button";
              btn.className = "mgy-ange-select-option" + (isSelected ? " is-selected" : "");
              btn.setAttribute("role", "option");
              btn.setAttribute("aria-selected", isSelected ? "true" : "false");
              btn.setAttribute("data-testid", "mgy-ange-dismiss-option");
              btn.setAttribute("data-value", opt.value);

              var lbl = document.createElement("span");
              lbl.className = "truncate flex-1 min-w-0";
              lbl.textContent = opt.label;
              btn.appendChild(lbl);

              if (isSelected) {
                btn.appendChild(createCheckIcon());
              }

              btn.addEventListener("pointerdown", function(e) {
                e.stopPropagation();
              });
              btn.addEventListener("click", function(e) {
                e.preventDefault();
                e.stopPropagation();
                var nextVal = clampDismissMinutes(opt.value);
                closeAngeDismissPopover(true);
                updateUIPrefsLocallyAndSync({ completedTaskDismissMinutes: nextVal }, 0);
              });
              btn.addEventListener("keydown", function(e) {
                if (!e) return;
                if (e.key === "ArrowDown") {
                  e.preventDefault();
                  e.stopPropagation();
                  focusAngeDismissOption(1, false);
                } else if (e.key === "ArrowUp") {
                  e.preventDefault();
                  e.stopPropagation();
                  focusAngeDismissOption(-1, false);
                } else if (e.key === "Home") {
                  e.preventDefault();
                  e.stopPropagation();
                  var first = pop.querySelector('[role="option"]');
                  if (first && typeof first.focus === "function") first.focus();
                } else if (e.key === "End") {
                  e.preventDefault();
                  e.stopPropagation();
                  var all = pop.querySelectorAll('[role="option"]');
                  var last = all && all.length > 0 ? all[all.length - 1] : null;
                  if (last && typeof last.focus === "function") last.focus();
                } else if (e.key === "Escape") {
                  e.preventDefault();
                  e.stopPropagation();
                  closeAngeDismissPopover(true);
                } else if (e.key === "Tab") {
                  closeAngeDismissPopover(false);
                } else if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  e.stopPropagation();
                  var nextVal2 = clampDismissMinutes(opt.value);
                  closeAngeDismissPopover(true);
                  updateUIPrefsLocallyAndSync({ completedTaskDismissMinutes: nextVal2 }, 0);
                }
              });
              pop.appendChild(btn);
            })(options[i]);
          }
        }

        function openAngeDismissPopover(trigger) {
          closeMoveSubmenu();
          closeContextPopover();
          closeAngeDismissPopover(false);
          if (!trigger) return;
          ensureStyles();

          var pop = document.createElement("div");
          pop.id = ANGE_DISMISS_POPOVER_ID;
          pop.setAttribute("role", "listbox");
          pop.setAttribute("data-testid", ANGE_DISMISS_POPOVER_ID);
          pop.setAttribute("aria-label", I18N.angeDismissTitle);
          pop.className = "agy-overlay surface-glass mgy-ange-select-popover";
          pop.setAttribute("data-mgy-theme", detectDarkTheme(angeSettingsState.sidebarEl || findSidebar()) ? "dark" : "light");
          pop.addEventListener("pointerdown", function(e) { e.stopPropagation(); });

          renderAngeDismissPopoverOptions(pop);
          (document.body || document.documentElement).appendChild(pop);

          angeSettingsState.dismissPopoverEl = pop;
          trigger.classList.add("is-open");
          trigger.setAttribute("aria-expanded", "true");
          positionAngeDismissPopover(trigger, pop);
        }

        function installAngeDismissListeners() {
          ensureTasksDismissShieldInstalled();
          document.addEventListener("pointerdown", function(e) {
            if (!angeSettingsState.dismissPopoverEl) return;
            var t = e && e.target;
            var insidePop = t && t.closest && t.closest("#" + ANGE_DISMISS_POPOVER_ID);
            var insideTrig = t && t.closest && t.closest('[data-testid="mgy-ange-dismiss-trigger"]');
            if (!insidePop && !insideTrig) {
              closeAngeDismissPopover(false);
              armTasksDismissShield(e);
            }
          }, true);
          document.addEventListener("keydown", function(e) {
            if (e && e.key === "Escape" && angeSettingsState.dismissPopoverEl) {
              e.stopPropagation();
              closeAngeDismissPopover(true);
            }
          }, true);
          window.addEventListener("resize", function() {
            if (angeSettingsState.dismissPopoverEl) {
              closeAngeDismissPopover(false);
            }
          });
          window.addEventListener("scroll", function(e) {
            if (!angeSettingsState.dismissPopoverEl) return;
            var t = e && e.target;
            if (t && (t === angeSettingsState.dismissPopoverEl || (angeSettingsState.dismissPopoverEl.contains && angeSettingsState.dismissPopoverEl.contains(t)))) {
              return;
            }
            var trig = document.querySelector('[data-testid="mgy-ange-dismiss-trigger"]');
            if (
              trig &&
              t &&
              t !== window &&
              t !== document &&
              t !== document.documentElement &&
              t !== document.body &&
              typeof t.contains === "function" &&
              !t.contains(trig)
            ) {
              return;
            }
            closeAngeDismissPopover(false);
          }, true);
        }

        function isModalCloseControl(el) {
          if (!el || el.nodeType !== 1) return false;
          if (el.tagName === "BUTTON") {
            var aria = String((el.getAttribute && el.getAttribute("aria-label")) || "").trim().toLowerCase();
            var tid = String((el.getAttribute && el.getAttribute("data-testid")) || "").trim().toLowerCase();
            if (aria === "close" || aria === "关闭" || aria === "關閉" || aria === "閉じる" || tid.indexOf("close") !== -1) {
              return true;
            }
          }
          return false;
        }

        function translateTextNodesInSubtree(root, mapObj) {
          if (!root || !mapObj) return;
          var nodes = root.childNodes || [];
          for (var i = 0; i < nodes.length; i++) {
            var ch = nodes[i];
            if (!ch) continue;
            if (ch.nodeType === 3) {
              var raw = ch.nodeValue || "";
              var trimmed = raw.trim();
              if (trimmed && Object.prototype.hasOwnProperty.call(mapObj, trimmed)) {
                var rep = mapObj[trimmed];
                if (rep && rep !== trimmed) {
                  var idx = raw.indexOf(trimmed);
                  ch.nodeValue = raw.slice(0, idx) + rep + raw.slice(idx + trimmed.length);
                }
              }
            } else if (ch.nodeType === 1 && ch.tagName !== "SVG" && ch.tagName !== "SCRIPT" && ch.tagName !== "STYLE") {
              translateTextNodesInSubtree(ch, mapObj);
            }
          }
        }

        function localizeSettingsSidebar(settingsSidebar) {
          if (!settingsSidebar) return;
          var navMap = I18N.settingsNavMap;
          var searchPh = I18N.settingsSearchPlaceholder || "";
          var hasMap = navMap && typeof navMap === "object" && Object.keys(navMap).length > 0;
          if (!hasMap && !searchPh) return;

          if (searchPh && typeof settingsSidebar.querySelectorAll === "function") {
            var inputs = settingsSidebar.querySelectorAll("input");
            for (var i = 0; i < inputs.length; i++) {
              var inp = inputs[i];
              var ph = inp.getAttribute("placeholder") || "";
              if (ph && SETTINGS_SEARCH_PH_RE.test(ph.trim()) && ph !== searchPh) {
                inp.setAttribute("placeholder", searchPh);
              }
            }
          }

          if (hasMap && typeof settingsSidebar.querySelectorAll === "function") {
            var btns = settingsSidebar.querySelectorAll("button");
            for (var b = 0; b < btns.length; b++) {
              var btn = btns[b];
              var tid = btn.getAttribute("data-testid") || "";
              if (tid === ANGE_NAV_TESTID) continue;
              if (tid.indexOf("settings-nav-item-") !== 0) continue;
              if (tid.indexOf("settings-nav-item-project-") === 0) continue;
              translateTextNodesInSubtree(btn, navMap);
            }
            var sectionHeadKeys = { Projects: navMap.Projects, App: navMap.App, Workspace: navMap.Workspace };
            var headers = settingsSidebar.querySelectorAll("span, div, p, h2, h3");
            for (var h = 0; h < headers.length; h++) {
              var hel = headers[h];
              if (!hel || (hel.closest && hel.closest("button"))) continue;
              if (hel.children && hel.children.length > 0) continue;
              var ht = String(hel.textContent || "").trim();
              if (ht && sectionHeadKeys[ht] && sectionHeadKeys[ht] !== ht) {
                translateTextNodesInSubtree(hel, sectionHeadKeys);
              }
            }
          }
        }

        function findSettingsNavButtons(settingsSidebar) {
          var out = [];
          if (!settingsSidebar || typeof settingsSidebar.querySelectorAll !== "function") return out;
          var btns = settingsSidebar.querySelectorAll("button");
          for (var i = 0; i < btns.length; i++) {
            var tid = btns[i].getAttribute("data-testid") || "";
            if (tid.indexOf("settings-nav-item-") === 0) {
              out.push(btns[i]);
            }
          }
          return out;
        }

        function findBrowserNavAnchor(settingsSidebar) {
          if (!settingsSidebar) return null;
          var browserBtn = settingsSidebar.querySelector('[data-testid="settings-nav-item-Browser"]');
          if (!browserBtn) {
            var allBtns = findSettingsNavButtons(settingsSidebar);
            for (var i = 0; i < allBtns.length; i++) {
              var tid = allBtns[i].getAttribute("data-testid") || "";
              if (tid === "settings-nav-item-Browser") {
                browserBtn = allBtns[i];
                break;
              }
            }
          }
          if (!browserBtn || !browserBtn.parentElement) return null;

          var parent = browserBtn.parentElement;
          var wrapped = false;
          var row = browserBtn;
          if (parent !== settingsSidebar && parent.parentElement && settingsSidebar.contains(parent.parentElement)) {
            var pCls = typeof parent.className === "string" ? parent.className : "";
            var navBtnsInParent = findSettingsNavButtons(parent);
            if (pCls.indexOf("group/nav-item") !== -1 || (navBtnsInParent.length === 1 && parent.tagName === "DIV")) {
              row = parent;
              wrapped = true;
            }
          }
          return {
            browserBtn: browserBtn,
            row: row,
            parent: row.parentElement,
            wrapped: wrapped
          };
        }

        function findGrowContentSubtree(pane, settingsSidebar) {
          if (!pane || pane.nodeType !== 1) return null;
          var cls = typeof pane.className === "string" ? pane.className : "";
          var isGrow = cls.indexOf("grow") !== -1 || cls.indexOf("flex-1") !== -1;
          var isScroll = cls.indexOf("overflow-y-auto") !== -1 || cls.indexOf("overflow-auto") !== -1;
          if (isGrow && (cls.indexOf("w-full") !== -1 || isScroll)) {
            return pane;
          }
          var children = pane.children || [];
          for (var i = 0; i < children.length; i++) {
            var ch = children[i];
            if (!ch || ch === settingsSidebar || containsAny(ch, settingsSidebar)) continue;
            var chCls = typeof ch.className === "string" ? ch.className : "";
            if ((chCls.indexOf("grow") !== -1 && chCls.indexOf("w-full") !== -1) || chCls.indexOf("overflow-y-auto") !== -1) {
              return ch;
            }
          }
          return pane;
        }

        function findSettingsContentRoot(settingsSidebar) {
          if (!settingsSidebar) return null;
          var cur = settingsSidebar;
          for (var depth = 0; cur && cur.parentElement && cur.parentElement !== document.body && cur.parentElement !== document.documentElement && depth < 4; depth++) {
            var parent = cur.parentElement;
            var siblings = parent.children || [];
            var best = null;
            var fallback = null;
            for (var i = 0; i < siblings.length; i++) {
              var sib = siblings[i];
              if (!sib || sib === cur || sib.tagName === "STYLE" || sib.tagName === "SCRIPT" || isModalCloseControl(sib)) continue;
              if (containsAny(sib, settingsSidebar)) continue;
              var cls = typeof sib.className === "string" ? sib.className : "";
              var tid = (sib.getAttribute && sib.getAttribute("data-testid")) || "";
              if (
                cls.indexOf("grow") !== -1 ||
                cls.indexOf("flex-1") !== -1 ||
                cls.indexOf("overflow-y-auto") !== -1 ||
                sib.tagName === "MAIN" ||
                tid.indexOf("settings-content") !== -1 ||
                tid.indexOf("settings-main") !== -1
              ) {
                best = sib;
                break;
              }
              if (!fallback && sib.tagName !== "BUTTON") {
                fallback = sib;
              }
            }
            if (best) {
              return findGrowContentSubtree(best, settingsSidebar);
            }
            if (fallback && siblings.length <= 3) {
              return findGrowContentSubtree(fallback, settingsSidebar);
            }
            cur = parent;
          }
          return null;
        }

        function buildAngeNavButtonClass(anchor) {
          var refBtn = anchor && anchor.browserBtn ? anchor.browserBtn : null;
          var raw = (refBtn && typeof refBtn.className === "string") ? refBtn.className : "";
          if (!raw) {
            return "flex items-center gap-1.5 w-full px-2 py-1 rounded-lg cursor-pointer border-none text-left transition-all outline-none hover:bg-sidebar-muted";
          }
          var cleaned = raw
            .replace(/\bbg-sidebar-secondary\b/g, "")
            .replace(/\bbg-secondary\b/g, "")
            .replace(/\bfont-medium\b/g, "")
            .replace(/\bfont-semibold\b/g, "")
            .replace(/\s+/g, " ")
            .trim();
          if (cleaned.indexOf("hover:bg-") === -1) {
            cleaned = (cleaned ? cleaned + " " : "") + "hover:bg-sidebar-muted";
          }
          return cleaned;
        }

        function buildAngeNavWrapClass(anchor) {
          var refRow = anchor && anchor.wrapped && anchor.row ? anchor.row : null;
          var raw = (refRow && typeof refRow.className === "string") ? refRow.className.trim() : "";
          return raw || "relative group/nav-item mx-2";
        }

        function syncAngeNavAlignment(anchor, wrapEl, btnEl) {
          if (!anchor || !btnEl) return;
          var isActive = btnEl.classList.contains("is-active");
          var nextBtnCls = buildAngeNavButtonClass(anchor) + (isActive ? " is-active" : "");
          if (btnEl.className !== nextBtnCls) {
            btnEl.className = nextBtnCls;
          }
          if (anchor.wrapped && wrapEl && wrapEl !== btnEl) {
            var nextWrapCls = buildAngeNavWrapClass(anchor);
            if (wrapEl.className !== nextWrapCls) {
              wrapEl.className = nextWrapCls;
            }
          }
        }

        function createAngeNavElement(anchor) {
          var btn = document.createElement("button");
          btn.type = "button";
          btn.setAttribute("data-testid", ANGE_NAV_TESTID);
          btn.setAttribute("data-no-i18n", "1");
          btn.className = buildAngeNavButtonClass(anchor);
          var lbl = document.createElement("span");
          lbl.className = "transition-colors select-none truncate flex-1 text-secondary-foreground group-hover/nav-item:text-foreground";
          lbl.textContent = BRAND_NAME;
          btn.appendChild(lbl);

          btn.addEventListener("click", function(e) {
            e.preventDefault();
            e.stopPropagation();
            var sb = document.querySelector('[data-testid="settings-sidebar"]');
            if (sb) activateAngeSettingsPanel(sb);
          });

          angeSettingsState.navBtnEl = btn;

          if (anchor && anchor.wrapped) {
            var wrap = document.createElement("div");
            wrap.className = buildAngeNavWrapClass(anchor);
            wrap.setAttribute(ANGE_NAV_WRAP_ATTR, "1");
            wrap.appendChild(btn);
            angeSettingsState.navWrapEl = wrap;
            return wrap;
          }
          btn.setAttribute(ANGE_NAV_WRAP_ATTR, "1");
          angeSettingsState.navWrapEl = btn;
          return btn;
        }

        function syncAngeSettingsPanelUI() {
          var panel = angeSettingsState.panelEl;
          if (!panel) return;

          var isDark = detectDarkTheme(angeSettingsState.contentRootEl || angeSettingsState.sidebarEl || findSidebar() || panel);
          var themeTarget = isDark ? "dark" : "light";
          if (panel.getAttribute("data-mgy-theme") !== themeTarget) {
            panel.setAttribute("data-mgy-theme", themeTarget);
          }

          var dismissVal = clampDismissMinutes(uiPrefsState.completedTaskDismissMinutes);
          var dismissStr = String(dismissVal);
          var trigger = angeSettingsState.dismissTriggerEl;
          if (trigger) {
            trigger.setAttribute("data-mgy-dismiss-value", dismissStr);
            trigger.setAttribute("data-value", dismissStr);
            if (angeSettingsState.dismissLabelEl) {
              angeSettingsState.dismissLabelEl.textContent = resolveAngeDismissLabel(dismissVal);
            }
          }
          if (angeSettingsState.dismissPopoverEl && isNodeConnected(angeSettingsState.dismissPopoverEl)) {
            angeSettingsState.dismissPopoverEl.setAttribute("data-mgy-theme", themeTarget);
            renderAngeDismissPopoverOptions(angeSettingsState.dismissPopoverEl);
          }

          var radius = clampCornerRadius(uiPrefsState.globalCornerRadius);
          var tiers = computeCornerRadiusTiers(radius);

          var presetBtns = angeSettingsState.presetBtns || [];
          for (var p = 0; p < presetBtns.length; p++) {
            var pb = presetBtns[p];
            var pv = parseInt(pb.getAttribute("data-radius-preset") || "0", 10);
            var active = pv === radius;
            pb.classList.toggle("is-active", active);
            pb.setAttribute("aria-pressed", active ? "true" : "false");
          }

          if (angeSettingsState.radiusInputEl) {
            if (String(angeSettingsState.radiusInputEl.value) !== String(radius)) {
              angeSettingsState.radiusInputEl.value = String(radius);
            }
            angeSettingsState.radiusInputEl.setAttribute("value", String(radius));
          }

          if (angeSettingsState.decBtnEl) {
            angeSettingsState.decBtnEl.disabled = radius <= 0;
          }
          if (angeSettingsState.incBtnEl) {
            angeSettingsState.incBtnEl.disabled = radius >= 32;
          }

          if (angeSettingsState.resetBtnEl) {
            var isDefault = radius === DEFAULT_CORNER_RADIUS;
            angeSettingsState.resetBtnEl.style.display = isDefault ? "none" : "";
            angeSettingsState.resetBtnEl.setAttribute("aria-hidden", isDefault ? "true" : "false");
          }

          if (angeSettingsState.summaryEl) {
            angeSettingsState.summaryEl.textContent = I18N.angeRadiusSummary
              .replace("{field}", String(tiers.field))
              .replace("{card}", String(tiers.card))
              .replace("{panel}", String(tiers.panel));
          }
        }

        function createAngeSettingsPanel() {
          var panel = document.createElement("div");
          panel.id = ANGE_PANEL_ID;
          panel.setAttribute("data-testid", ANGE_PANEL_ID);
          panel.setAttribute("data-no-i18n", "1");

          // Header
          var header = document.createElement("div");
          header.className = "mgy-ange-header";
          var title = document.createElement("h1");
          title.className = "mgy-ange-title";
          title.textContent = BRAND_NAME;
          var subtitle = document.createElement("p");
          subtitle.className = "mgy-ange-subtitle";
          subtitle.textContent = I18N.angeSubtitle;
          header.appendChild(title);
          header.appendChild(subtitle);
          panel.appendChild(header);

          // Section 1: Task List
          var secTasks = document.createElement("div");
          secTasks.className = "mgy-ange-section";
          var secTasksTitle = document.createElement("div");
          secTasksTitle.className = "mgy-ange-sec-title";
          secTasksTitle.textContent = I18N.angeSecTasks;
          secTasks.appendChild(secTasksTitle);

          var taskCard = document.createElement("div");
          taskCard.className = "mgy-ange-card";
          var taskRow = document.createElement("div");
          taskRow.className = "mgy-ange-row";

          var taskCopy = document.createElement("div");
          taskCopy.className = "mgy-ange-copy";
          var taskLabel = document.createElement("div");
          taskLabel.className = "mgy-ange-label";
          taskLabel.textContent = I18N.angeDismissTitle;
          var taskDesc = document.createElement("div");
          taskDesc.className = "mgy-ange-desc";
          taskDesc.textContent = I18N.angeDismissDesc;
          taskCopy.appendChild(taskLabel);
          taskCopy.appendChild(taskDesc);

          var selectWrap = document.createElement("div");
          selectWrap.className = "mgy-ange-select-wrap";
          var dismissTrigger = document.createElement("button");
          dismissTrigger.type = "button";
          dismissTrigger.className = "mgy-ange-select-trigger";
          dismissTrigger.setAttribute("data-testid", "mgy-ange-dismiss-trigger");
          dismissTrigger.setAttribute("aria-haspopup", "listbox");
          dismissTrigger.setAttribute("aria-expanded", "false");
          dismissTrigger.setAttribute("aria-label", I18N.angeDismissTitle);

          var dismissLabel = document.createElement("span");
          dismissLabel.className = "mgy-ange-select-label";
          dismissLabel.textContent = resolveAngeDismissLabel(uiPrefsState.completedTaskDismissMinutes);
          dismissTrigger.appendChild(dismissLabel);
          dismissTrigger.appendChild(createSelectChevronIcon());

          dismissTrigger.addEventListener("pointerdown", function(e) {
            e.stopPropagation();
          });
          dismissTrigger.addEventListener("click", function(e) {
            e.preventDefault();
            e.stopPropagation();
            if (angeSettingsState.dismissPopoverEl) {
              closeAngeDismissPopover(false);
            } else {
              openAngeDismissPopover(dismissTrigger);
            }
          });
          dismissTrigger.addEventListener("keydown", function(e) {
            if (!e) return;
            if (e.key === "ArrowDown" || e.key === "ArrowUp" || e.key === "Enter" || e.key === " ") {
              e.preventDefault();
              e.stopPropagation();
              if (!angeSettingsState.dismissPopoverEl) {
                openAngeDismissPopover(dismissTrigger);
              }
              focusAngeDismissOption(e.key === "ArrowUp" ? -1 : 0, true);
            } else if (e.key === "Escape" && angeSettingsState.dismissPopoverEl) {
              e.preventDefault();
              e.stopPropagation();
              closeAngeDismissPopover(true);
            }
          });

          selectWrap.appendChild(dismissTrigger);
          taskRow.appendChild(taskCopy);
          taskRow.appendChild(selectWrap);
          taskCard.appendChild(taskRow);
          secTasks.appendChild(taskCard);
          panel.appendChild(secTasks);

          // Section 2: Global Corner Radius (Open-Box 3-Tier)
          var secRadius = document.createElement("div");
          secRadius.className = "mgy-ange-section";
          var secRadiusTitle = document.createElement("div");
          secRadiusTitle.className = "mgy-ange-sec-title";
          secRadiusTitle.textContent = I18N.angeSecRadius;
          secRadius.appendChild(secRadiusTitle);

          var radiusCard = document.createElement("div");
          radiusCard.className = "mgy-ange-card";

          var radiusTop = document.createElement("div");
          radiusTop.className = "mgy-ange-row-col";

          var radiusHead = document.createElement("div");
          radiusHead.className = "mgy-ange-row-head";
          var radiusCopy = document.createElement("div");
          radiusCopy.className = "mgy-ange-copy";
          var radiusLabel = document.createElement("div");
          radiusLabel.className = "mgy-ange-label";
          radiusLabel.textContent = I18N.angeRadiusTitle;
          var radiusDesc = document.createElement("div");
          radiusDesc.className = "mgy-ange-desc";
          radiusDesc.textContent = I18N.angeRadiusDesc;
          radiusCopy.appendChild(radiusLabel);
          radiusCopy.appendChild(radiusDesc);

          var resetBtn = document.createElement("button");
          resetBtn.type = "button";
          resetBtn.className = "mgy-ange-reset-btn";
          resetBtn.setAttribute("data-testid", "mgy-ange-radius-reset");
          resetBtn.textContent = I18N.angeRadiusReset;
          resetBtn.addEventListener("click", function() {
            updateUIPrefsLocallyAndSync({ globalCornerRadius: DEFAULT_CORNER_RADIUS }, 0);
          });

          radiusHead.appendChild(radiusCopy);
          radiusHead.appendChild(resetBtn);
          radiusTop.appendChild(radiusHead);

          var controlsBar = document.createElement("div");
          controlsBar.className = "mgy-ange-radius-controls";

          // 3-preset segmented control
          var segGroup = document.createElement("div");
          segGroup.className = "mgy-ange-seg-group";
          segGroup.setAttribute("role", "group");
          segGroup.setAttribute("data-testid", "mgy-ange-radius-presets");

          var presets = [
            { val: 12, label: I18N.angeRadiusCompact },
            { val: 18, label: I18N.angeRadiusStandard },
            { val: 24, label: I18N.angeRadiusLarge }
          ];
          var presetBtns = [];
          for (var pi = 0; pi < presets.length; pi++) {
            (function(preset) {
              var pbtn = document.createElement("button");
              pbtn.type = "button";
              pbtn.className = "mgy-ange-seg-btn";
              pbtn.setAttribute("data-radius-preset", String(preset.val));
              pbtn.setAttribute("data-testid", "mgy-ange-radius-preset-" + preset.val);
              pbtn.textContent = preset.label;
              pbtn.addEventListener("click", function() {
                updateUIPrefsLocallyAndSync({ globalCornerRadius: preset.val }, 0);
              });
              segGroup.appendChild(pbtn);
              presetBtns.push(pbtn);
            })(presets[pi]);
          }

          // Open-Box precision stepper
          var stepper = document.createElement("div");
          stepper.className = "mgy-ange-stepper";
          stepper.setAttribute("data-testid", "mgy-ange-radius-stepper");

          var decBtn = document.createElement("button");
          decBtn.type = "button";
          decBtn.className = "mgy-ange-step-btn";
          decBtn.setAttribute("data-testid", "mgy-ange-radius-dec");
          decBtn.setAttribute("aria-label", I18N.angeRadiusDecAria);
          decBtn.textContent = "−";
          decBtn.addEventListener("click", function() {
            var next = clampCornerRadius(uiPrefsState.globalCornerRadius - 1);
            updateUIPrefsLocallyAndSync({ globalCornerRadius: next }, 200);
          });

          var valWrap = document.createElement("span");
          valWrap.className = "mgy-ange-step-val";
          var radiusInput = document.createElement("input");
          radiusInput.type = "number";
          radiusInput.className = "mgy-ange-radius-input";
          radiusInput.setAttribute("min", "0");
          radiusInput.setAttribute("max", "32");
          radiusInput.setAttribute("step", "1");
          radiusInput.setAttribute("data-testid", "mgy-ange-radius-input");
          radiusInput.setAttribute("aria-label", I18N.angeRadiusInputAria);
          radiusInput.addEventListener("input", function() {
            var rawStr = String(radiusInput.value || "").trim();
            if (rawStr === "") return;
            var parsed = parseInt(rawStr, 10);
            if (isNaN(parsed)) return;
            updateUIPrefsLocallyAndSync({ globalCornerRadius: clampCornerRadius(parsed) }, 200);
          });
          radiusInput.addEventListener("change", function() {
            var parsed = parseInt(String(radiusInput.value || ""), 10);
            var next = isNaN(parsed) ? uiPrefsState.globalCornerRadius : clampCornerRadius(parsed);
            radiusInput.value = String(next);
            updateUIPrefsLocallyAndSync({ globalCornerRadius: next }, 0);
          });
          radiusInput.addEventListener("blur", function() {
            var parsed = parseInt(String(radiusInput.value || ""), 10);
            var next = isNaN(parsed) ? uiPrefsState.globalCornerRadius : clampCornerRadius(parsed);
            radiusInput.value = String(next);
            if (uiPrefsState.pendingPatch) flushSaveUIPrefs();
          });

          var unitSpan = document.createElement("span");
          unitSpan.className = "mgy-ange-unit";
          unitSpan.textContent = "px";
          valWrap.appendChild(radiusInput);
          valWrap.appendChild(unitSpan);

          var incBtn = document.createElement("button");
          incBtn.type = "button";
          incBtn.className = "mgy-ange-step-btn";
          incBtn.setAttribute("data-testid", "mgy-ange-radius-inc");
          incBtn.setAttribute("aria-label", I18N.angeRadiusIncAria);
          incBtn.textContent = "+";
          incBtn.addEventListener("click", function() {
            var next = clampCornerRadius(uiPrefsState.globalCornerRadius + 1);
            updateUIPrefsLocallyAndSync({ globalCornerRadius: next }, 200);
          });

          stepper.appendChild(decBtn);
          stepper.appendChild(valWrap);
          stepper.appendChild(incBtn);

          controlsBar.appendChild(segGroup);
          controlsBar.appendChild(stepper);
          radiusTop.appendChild(controlsBar);
          radiusCard.appendChild(radiusTop);

          // Hairline divider
          var divider = document.createElement("div");
          divider.className = "mgy-ange-divider";
          radiusCard.appendChild(divider);

          // Compact 3-tier live preview bar
          var previewBar = document.createElement("div");
          previewBar.className = "mgy-ange-preview-bar";

          var summaryEl = document.createElement("div");
          summaryEl.className = "mgy-ange-preview-summary";
          summaryEl.setAttribute("data-testid", "mgy-ange-radius-summary");

          var previewPanel = document.createElement("div");
          previewPanel.className = "mgy-ange-preview-panel";
          previewPanel.setAttribute("data-testid", "mgy-ange-radius-preview");

          var previewCard = document.createElement("div");
          previewCard.className = "mgy-ange-preview-card";

          var previewLines = document.createElement("div");
          previewLines.className = "mgy-ange-preview-lines";
          var pl1 = document.createElement("div");
          pl1.className = "mgy-ange-preview-line";
          var pl2 = document.createElement("div");
          pl2.className = "mgy-ange-preview-line is-short";
          previewLines.appendChild(pl1);
          previewLines.appendChild(pl2);

          var previewBtn = document.createElement("span");
          previewBtn.className = "mgy-ange-preview-btn";
          previewBtn.textContent = I18N.angeRadiusPreviewBtn;

          previewCard.appendChild(previewLines);
          previewCard.appendChild(previewBtn);
          previewPanel.appendChild(previewCard);

          previewBar.appendChild(summaryEl);
          previewBar.appendChild(previewPanel);
          radiusCard.appendChild(previewBar);

          secRadius.appendChild(radiusCard);
          panel.appendChild(secRadius);

          angeSettingsState.panelEl = panel;
          angeSettingsState.dismissTriggerEl = dismissTrigger;
          angeSettingsState.dismissLabelEl = dismissLabel;
          angeSettingsState.presetBtns = presetBtns;
          angeSettingsState.decBtnEl = decBtn;
          angeSettingsState.incBtnEl = incBtn;
          angeSettingsState.radiusInputEl = radiusInput;
          angeSettingsState.resetBtnEl = resetBtn;
          angeSettingsState.summaryEl = summaryEl;
          syncAngeSettingsPanelUI();
          return panel;
        }

        function restoreHiddenNativeSettingsNodes(root) {
          var scope = root || document;
          try {
            var hidden = scope.querySelectorAll('[' + ANGE_HIDDEN_ATTR + '="1"]');
            for (var i = 0; i < hidden.length; i++) {
              var el = hidden[i];
              var prev = el.getAttribute(ANGE_PREV_DISPLAY_ATTR);
              el.style.display = prev !== null ? prev : "";
              el.removeAttribute(ANGE_HIDDEN_ATTR);
              el.removeAttribute(ANGE_PREV_DISPLAY_ATTR);
            }
          } catch (_) {}
          if (scope !== document) {
            try {
              var stray = document.querySelectorAll('[' + ANGE_HIDDEN_ATTR + '="1"]');
              for (var j = 0; j < stray.length; j++) {
                var sel = stray[j];
                var prev2 = sel.getAttribute(ANGE_PREV_DISPLAY_ATTR);
                sel.style.display = prev2 !== null ? prev2 : "";
                sel.removeAttribute(ANGE_HIDDEN_ATTR);
                sel.removeAttribute(ANGE_PREV_DISPLAY_ATTR);
              }
            } catch (_) {}
          }
        }

        function deactivateAngeSettingsPanel() {
          if (uiPrefsState.pendingPatch) flushSaveUIPrefs();
          closeAngeDismissPopover(false);
          var hadPanel = Boolean(angeSettingsState.panelEl);
          var wasActive = angeSettingsState.active;

          if (angeSettingsState.panelEl) {
            safeRemoveNode(angeSettingsState.panelEl);
          }
          var leftover = document.getElementById(ANGE_PANEL_ID);
          if (leftover) safeRemoveNode(leftover);

          restoreHiddenNativeSettingsNodes(angeSettingsState.contentRootEl);

          if (angeSettingsState.sidebarEl) {
            angeSettingsState.sidebarEl.removeAttribute(ANGE_SIDEBAR_ACTIVE_ATTR);
          }
          var curSidebar = document.querySelector('[data-testid="settings-sidebar"]');
          if (curSidebar) {
            curSidebar.removeAttribute(ANGE_SIDEBAR_ACTIVE_ATTR);
          }
          if (angeSettingsState.navBtnEl) {
            angeSettingsState.navBtnEl.classList.remove("is-active");
            angeSettingsState.navBtnEl.removeAttribute("aria-current");
          }

          angeSettingsState.active = false;
          angeSettingsState.contentRootEl = null;
          if (hadPanel || wasActive) {
            angeSettingsState.panelEl = null;
            angeSettingsState.dismissTriggerEl = null;
            angeSettingsState.dismissLabelEl = null;
            angeSettingsState.dismissPopoverEl = null;
            angeSettingsState.presetBtns = [];
            angeSettingsState.decBtnEl = null;
            angeSettingsState.incBtnEl = null;
            angeSettingsState.radiusInputEl = null;
            angeSettingsState.resetBtnEl = null;
            angeSettingsState.summaryEl = null;
          }
        }

        function activateAngeSettingsPanel(settingsSidebar) {
          if (!settingsSidebar) return;
          ensureStyles();

          var contentRoot = findSettingsContentRoot(settingsSidebar);
          if (!contentRoot) return;

          if (angeSettingsState.contentRootEl && angeSettingsState.contentRootEl !== contentRoot) {
            restoreHiddenNativeSettingsNodes(angeSettingsState.contentRootEl);
          }

          angeSettingsState.active = true;
          angeSettingsState.sidebarEl = settingsSidebar;
          angeSettingsState.contentRootEl = contentRoot;

          settingsSidebar.setAttribute(ANGE_SIDEBAR_ACTIVE_ATTR, "1");
          var navBtn = settingsSidebar.querySelector('[data-testid="' + ANGE_NAV_TESTID + '"]') || angeSettingsState.navBtnEl;
          if (navBtn) {
            angeSettingsState.navBtnEl = navBtn;
            navBtn.classList.add("is-active");
            navBtn.setAttribute("aria-current", "page");
          }

          var children = contentRoot.children || [];
          for (var i = 0; i < children.length; i++) {
            var ch = children[i];
            if (!ch || ch.id === ANGE_PANEL_ID || isModalCloseControl(ch)) continue;
            if (ch.getAttribute(ANGE_HIDDEN_ATTR) !== "1") {
              ch.setAttribute(ANGE_PREV_DISPLAY_ATTR, ch.style.display || "");
              ch.setAttribute(ANGE_HIDDEN_ATTR, "1");
            }
            ch.style.display = "none";
          }

          var panel = angeSettingsState.panelEl;
          if (!panel) {
            panel = createAngeSettingsPanel();
          }
          if (panel.parentElement !== contentRoot) {
            contentRoot.appendChild(panel);
          }
          try {
            if (typeof contentRoot.scrollTop === "number") contentRoot.scrollTop = 0;
          } catch (_) {}
          syncAngeSettingsPanelUI();
          fetchUIPrefsFromServer(false);
        }

        function bindSettingsSidebarEvents(settingsSidebar) {
          if (!settingsSidebar || settingsSidebar.getAttribute(ANGE_SIDEBAR_BOUND_ATTR) === "1") return;
          settingsSidebar.setAttribute(ANGE_SIDEBAR_BOUND_ATTR, "1");
          settingsSidebar.addEventListener("click", function(e) {
            if (!angeSettingsState.active) return;
            var t = e && e.target;
            if (!t || t.nodeType !== 1) return;
            var btn = t.closest ? t.closest("button, a, [role='button']") : null;
            if (!btn || !settingsSidebar.contains(btn)) return;
            if (btn.getAttribute("data-testid") === ANGE_NAV_TESTID) return;
            deactivateAngeSettingsPanel();
          }, true);
        }

        function unmountAngeSettingsTab() {
          if (uiPrefsState.pendingPatch) flushSaveUIPrefs();
          closeAngeDismissPopover(false);
          if (angeSettingsState.panelEl) {
            safeRemoveNode(angeSettingsState.panelEl);
          }
          var leftover = document.getElementById(ANGE_PANEL_ID);
          if (leftover) safeRemoveNode(leftover);
          angeSettingsState.active = false;
          angeSettingsState.contentRootEl = null;
          angeSettingsState.panelEl = null;
          angeSettingsState.dismissTriggerEl = null;
          angeSettingsState.dismissLabelEl = null;
          angeSettingsState.dismissPopoverEl = null;
          angeSettingsState.presetBtns = [];
          angeSettingsState.decBtnEl = null;
          angeSettingsState.incBtnEl = null;
          angeSettingsState.radiusInputEl = null;
          angeSettingsState.resetBtnEl = null;
          angeSettingsState.summaryEl = null;
        }

        function mountAngeSettingsTab(container) {
          if (!container) return;
          ensureStyles();
          closeAngeDismissPopover(false);
          if (angeSettingsState.panelEl) {
            safeRemoveNode(angeSettingsState.panelEl);
            angeSettingsState.panelEl = null;
          }
          var leftover = document.getElementById(ANGE_PANEL_ID);
          if (leftover) safeRemoveNode(leftover);

          var panel = createAngeSettingsPanel();
          panel.classList.add("is-embedded");
          angeSettingsState.active = true;
          angeSettingsState.contentRootEl = container;
          container.appendChild(panel);
          syncAngeSettingsPanelUI();
          fetchUIPrefsFromServer(false);
        }

        try {
          window.__mgyMountAngeSettingsTab = mountAngeSettingsTab;
          window.__mgyUnmountAngeSettingsTab = unmountAngeSettingsTab;
        } catch (_) {}

        function mountOrSyncSettingsModal() {
          var settingsSidebar = document.querySelector('[data-testid="settings-sidebar"]');
          if (!settingsSidebar) {
            angeSettingsState.sidebarEl = null;
            if (angeSettingsState.active && angeSettingsState.panelEl && !isNodeConnected(angeSettingsState.panelEl)) {
              unmountAngeSettingsTab();
            } else if (angeSettingsState.active && angeSettingsState.panelEl) {
              syncAngeSettingsPanelUI();
            }
            return false;
          }

          ensureStyles();
          angeSettingsState.sidebarEl = settingsSidebar;
          var themeTarget = detectDarkTheme(settingsSidebar) ? "dark" : "light";
          if (settingsSidebar.getAttribute("data-mgy-theme") !== themeTarget) {
            settingsSidebar.setAttribute("data-mgy-theme", themeTarget);
          }

          // 保留原生设置侧栏汉化兜底；AnGe-Gravity 专属设置已全部收敛至统一设置中心，不再向原生侧栏注入入口
          localizeSettingsSidebar(settingsSidebar);

          var legacyBtn = settingsSidebar.querySelector('[data-testid="' + ANGE_NAV_TESTID + '"]');
          if (legacyBtn) {
            var legacyWrap = legacyBtn.getAttribute(ANGE_NAV_WRAP_ATTR) === "1"
              ? legacyBtn
              : (legacyBtn.parentElement && legacyBtn.parentElement.getAttribute(ANGE_NAV_WRAP_ATTR) === "1" ? legacyBtn.parentElement : legacyBtn);
            safeRemoveNode(legacyWrap);
          }

          if (angeSettingsState.active && angeSettingsState.panelEl) {
            if (!isNodeConnected(angeSettingsState.panelEl)) {
              unmountAngeSettingsTab();
            } else {
              syncAngeSettingsPanelUI();
            }
          }

          return true;
        }

        function scheduleSettingsSync() {
          if (angeSettingsState.syncScheduled) return;
          angeSettingsState.syncScheduled = true;
          Promise.resolve().then(function() {
            angeSettingsState.syncScheduled = false;
            mountOrSyncSettingsModal();
          });
        }

        function onNativeSendShortcutChanged(rawVal) {
          if (applyingRemoteSendShortcut) return;
          var norm = normalizeSendMessageShortcut(rawVal);
          if (!norm) norm = "enter";
          if (norm === uiPrefsState.sendMessageShortcut) return;
          updateUIPrefsLocallyAndSync({ sendMessageShortcut: norm }, 0);
        }

        function installSendMessageShortcutBridge() {
          try {
            var proto = (typeof Storage !== "undefined" && Storage && Storage.prototype) ? Storage.prototype : null;
            if (proto && typeof proto.setItem === "function" && !proto.__mgyShortcutPatched) {
              var origProtoSet = proto.setItem;
              var origProtoRemove = proto.removeItem;
              proto.setItem = function(k, v) {
                origProtoSet.apply(this, arguments);
                if (this === window.localStorage && k === SEND_SHORTCUT_STORAGE_KEY) {
                  onNativeSendShortcutChanged(v);
                }
              };
              if (typeof origProtoRemove === "function") {
                proto.removeItem = function(k) {
                  origProtoRemove.apply(this, arguments);
                  if (this === window.localStorage && k === SEND_SHORTCUT_STORAGE_KEY) {
                    onNativeSendShortcutChanged("enter");
                  }
                };
              }
              proto.__mgyShortcutPatched = true;
              return;
            }
            if (typeof localStorage !== "undefined" && localStorage && typeof localStorage.setItem === "function" && !localStorage.__mgyShortcutPatched) {
              var origLocalSet = localStorage.setItem.bind(localStorage);
              var origLocalRemove = typeof localStorage.removeItem === "function" ? localStorage.removeItem.bind(localStorage) : null;
              localStorage.setItem = function(k, v) {
                origLocalSet(k, v);
                if (k === SEND_SHORTCUT_STORAGE_KEY) {
                  onNativeSendShortcutChanged(v);
                }
              };
              if (origLocalRemove) {
                localStorage.removeItem = function(k) {
                  origLocalRemove(k);
                  if (k === SEND_SHORTCUT_STORAGE_KEY) {
                    onNativeSendShortcutChanged("enter");
                  }
                };
              }
              localStorage.__mgyShortcutPatched = true;
            }
          } catch (_) {}
        }

        var conversationWidthSyncTimer = null;
        function syncNativeConversationWidthNow() {
          conversationWidthSyncTimer = null;
          var w = readNativeConversationWidth();
          if (!w || w === uiPrefsState.conversationWidth) return;
          updateUIPrefsLocallyAndSync({ conversationWidth: w }, 120);
        }
        function scheduleConversationWidthSync() {
          if (conversationWidthSyncTimer) return;
          conversationWidthSyncTimer = setTimeout(syncNativeConversationWidthNow, 120);
        }

        function installUIPrefsListeners() {
          installSendMessageShortcutBridge();
          scheduleConversationWidthSync();
          window.addEventListener("storage", function(e) {
            if (!e) return;
            if (e.key === SEND_SHORTCUT_STORAGE_KEY) {
              onNativeSendShortcutChanged(e.newValue);
              return;
            }
            if (e.key !== UI_PREFS_STORAGE_KEY) return;
            var latest = loadLocalUIPrefs();
            applyUIPrefsUpdate(latest, false);
          });
          window.addEventListener("message", function(e) {
            if (!e || !e.data || typeof e.data !== "object") return;
            if (window.location && window.location.origin && e.origin && e.origin !== window.location.origin) return;
            if (e.data.type === "mgy:admin-updated" && e.data.kind === "ui-prefs" && e.data.payload) {
              applyUIPrefsUpdate(e.data.payload, true);
            }
          });
        }

        function isOwnRunningIndicatorAttrMutation(m) {
          if (!m || m.type !== "attributes") return false;
          var attr = m.attributeName;
          return attr === "data-mgy-running" || attr === "data-mgy-has-running" || attr === "data-mgy-theme" || attr === AUX_SPLIT_OPEN_ATTR;
        }

        function nodeContainsIframe(n) {
          if (!n || n.nodeType !== 1) return false;
          if (n.tagName === "IFRAME") return true;
          return Boolean(typeof n.querySelector === "function" && n.querySelector("iframe"));
        }

        function start() {
          // 延迟到微任务后挂载 fetch 观测器，确保位于同页内联的 desktopRPCMuxJS 之后
          Promise.resolve().then(installFetchObserver);
          installHistoryObserver();
          installMoveMenuListeners();
          installContextBarListeners();
          installAngeDismissListeners();
          installUIPrefsListeners();
          ensureStyles();
          applyGlobalCornerRadius(uiPrefsState.globalCornerRadius);
          syncAuxPaneSplitState();
          window.addEventListener("resize", scheduleAuxPaneSplitSync);
          document.addEventListener("transitionend", scheduleAuxPaneSplitSync, true);
          mountOrSyncSidebar();
          scanConversationMenus();
          mountOrSyncContextBar();
          mountOrSyncSettingsModal();
          fetchUIPrefsFromServer(false);
          fetchTrajectories(true);
          connectEventsWS();

          if (typeof MutationObserver !== "undefined" && document.documentElement) {
            var OWN_UI_CLOSEST_SEL = "#" + HOST_ID + ", #" + MOBILE_BRAND_ID + ", #" + MOVE_SUBMENU_ID + ", #" + CTX_BAR_ID + ", #" + CTX_POPOVER_ID + ", #" + ANGE_PANEL_ID + ", #" + ANGE_DISMISS_POPOVER_ID + ", #mgy-desktop-lang-popover, [" + ANGE_NAV_WRAP_ATTR + '="1"]';
            var auxSplitAttrObs = null;
            var auxSplitObservedNodes = [];
            var sidebarAttrObs = null;
            var sidebarAttrNode = null;

            function syncAuxSplitStyleObserver() {
              try {
                var splits = document.querySelectorAll ? document.querySelectorAll('[data-testid="aux-pane-split"]') : [];
                var nextNodes = [];
                for (var si = 0; si < splits.length; si++) {
                  var sp = splits[si];
                  if (!sp) continue;
                  nextNodes.push(sp);
                  var ch = sp.children || [];
                  for (var ci = 0; ci < ch.length; ci++) {
                    if (ch[ci]) nextNodes.push(ch[ci]);
                  }
                }
                var same = nextNodes.length === auxSplitObservedNodes.length;
                if (same) {
                  for (var ki = 0; ki < nextNodes.length; ki++) {
                    if (nextNodes[ki] !== auxSplitObservedNodes[ki]) { same = false; break; }
                  }
                }
                if (same) return;
                if (auxSplitAttrObs && typeof auxSplitAttrObs.disconnect === "function") {
                  auxSplitAttrObs.disconnect();
                }
                auxSplitObservedNodes = nextNodes;
                if (!nextNodes.length) {
                  auxSplitAttrObs = null;
                  return;
                }
                if (!auxSplitAttrObs) {
                  auxSplitAttrObs = new MutationObserver(function(muts) {
                    for (var j = 0; j < muts.length; j++) {
                      var sm = muts[j];
                      if (sm && sm.type === "attributes" && sm.attributeName === "style") {
                        scheduleAuxPaneSplitSync();
                        break;
                      }
                    }
                  });
                }
                for (var ni = 0; ni < nextNodes.length; ni++) {
                  auxSplitAttrObs.observe(nextNodes[ni], { attributes: true, attributeFilter: ["style"] });
                }
              } catch (_) {}
            }

            function syncSidebarAttrObserver(sidebar) {
              if (sidebar === sidebarAttrNode && (!sidebar || sidebar.isConnected !== false)) return;
              if (sidebarAttrObs && typeof sidebarAttrObs.disconnect === "function") {
                sidebarAttrObs.disconnect();
              }
              sidebarAttrNode = sidebar || null;
              if (!sidebarAttrNode) {
                sidebarAttrObs = null;
                return;
              }
              if (!sidebarAttrObs) {
                sidebarAttrObs = new MutationObserver(function() {
                  scheduleMountSync();
                });
              }
              sidebarAttrObs.observe(sidebarAttrNode, { attributes: true, attributeFilter: ["class", "data-theme"] });
            }

            function handleDomMutations(mutations) {
              var sidebar = findSidebar();
              var host = document.getElementById(HOST_ID);
              var needSync = !sidebar || !host || !sidebar.contains(host);
              var sawChildList = false;
              var sawExternalChildList = false;
              var sawExternalContextChange = false;
              var sawAddedIframe = false;

              for (var mi = 0; mi < mutations.length; mi++) {
                var mm = mutations[mi];
                if (!mm) continue;
                if (isOwnContextMutation(mm) || isOwnSettingsMutation(mm) || isOwnRunningIndicatorAttrMutation(mm)) continue;
                var mt = mm.target;
                if (!mt || mt.nodeType !== 1) {
                  if (mm.type === "childList") {
                    sawChildList = true;
                    sawExternalChildList = true;
                    sawExternalContextChange = true;
                  }
                  continue;
                }
                if (mt.closest && mt.closest(OWN_UI_CLOSEST_SEL)) {
                  if (mm.type === "childList") sawChildList = true;
                  continue;
                }

                if (mm.type === "childList") {
                  sawChildList = true;
                  sawExternalChildList = true;
                  sawExternalContextChange = true;
                  if (mt.tagName === "TITLE") {
                    needSync = true;
                  }
                  if (!sawAddedIframe && mm.addedNodes) {
                    for (var ai = 0; ai < mm.addedNodes.length; ai++) {
                      if (nodeContainsIframe(mm.addedNodes[ai])) {
                        sawAddedIframe = true;
                        break;
                      }
                    }
                  }
                  if (!needSync && sidebar && sidebar.contains(mt)) {
                    needSync = true;
                  }
                } else if (mm.type === "attributes" && (mt === document.documentElement || mt === document.body)) {
                  sawExternalContextChange = true;
                  needSync = true;
                }
              }

              if (sawAddedIframe) {
                broadcastCornerRadiusToIframes(clampCornerRadius(uiPrefsState.globalCornerRadius));
              }
              if (sawExternalChildList) {
                syncAuxSplitStyleObserver();
                syncSidebarAttrObserver(sidebar);
                scheduleAuxPaneSplitSync();
                scheduleMoveMenuScan();
              } else if (moveState.submenuEl && (!moveState.activeMenu || !moveState.activeMenu.isConnected)) {
                closeMoveSubmenu();
              }
              if (sawExternalContextChange) {
                scheduleContextBarSync();
                scheduleSettingsSync();
              } else if (ctxState.popoverEl && (!ctxState.popoverTrigger || !isNodeConnected(ctxState.popoverTrigger))) {
                closeContextPopover();
              }
              if (!needSync && sawChildList && (hasUnsyncedTopBrandWordmark(sidebar) || hasUnsyncedMobileTitleBar())) {
                needSync = true;
              }
              if (sawChildList) {
                scheduleConversationWidthSync();
              }
              if (needSync) scheduleMountSync();
            }

            // Keep subtree observer strictly on childList; theme/class and split-pane style attributes
            // are observed directly on their specific nodes to avoid waking up on every inline style animation.
            var obs = new MutationObserver(handleDomMutations);
            obs.observe(document.documentElement, {
              childList: true,
              subtree: true
            });
            var themeAttrObs = new MutationObserver(handleDomMutations);
            themeAttrObs.observe(document.documentElement, {
              attributes: true,
              attributeFilter: ["class", "data-theme"]
            });
            if (document.body) {
              themeAttrObs.observe(document.body, {
                attributes: true,
                attributeFilter: ["class", "data-theme"]
              });
            }
            syncAuxSplitStyleObserver();
            syncSidebarAttrObserver(findSidebar());
          }

          document.addEventListener("visibilitychange", function() {
            if (document.visibilityState === "visible") {
              connectEventsWS();
              fetchUIPrefsFromServer(false);
              if (state.dirtyWhileHidden || !state.wsConnected) {
                state.dirtyWhileHidden = false;
                fetchTrajectories(false);
              }
            }
          });

          state.pollTimer = setInterval(function() {
            if (document.visibilityState !== "visible") return;
            if (!state.wsConnected) {
              fetchTrajectories(false);
            }
          }, 10000);

          state.relTimeTimer = setInterval(function() {
            if (document.visibilityState !== "visible" || !state.loadedOnce) return;
            if (state.activeTab === "projects") {
              // When Tasks panel is hidden, only refresh the lightweight numeric badge if auto-dismiss is enabled
              if (clampDismissMinutes(uiPrefsState.completedTaskDismissMinutes) > 0) {
                var badgeEl = document.getElementById("mgy-desktop-tasks-tab-count");
                if (badgeEl) {
                  var classified = classifyTasks(state.itemsMap);
                  var totalCount = classified.inProgress.length + classified.completedUnread.length;
                  var nextTxt = totalCount > 0 ? String(totalCount) : "";
                  if (badgeEl.textContent !== nextTxt) badgeEl.textContent = nextTxt;
                }
              }
              return;
            }
            renderTasksPanel();
          }, 20000);
        }

        if (document.readyState === "loading") {
          document.addEventListener("DOMContentLoaded", start);
        } else {
          start();
        }
      })();`
