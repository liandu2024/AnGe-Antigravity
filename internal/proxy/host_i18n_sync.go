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
	loadedAt     time.Time
	sourcePath   string
	sourceMtime  int64
	exact        map[string]string
	bundleExact  map[string]string // JSON-escaped safe UI subset for main.js static translation
	patterns     []hostI18nPattern
	sidecarJS    map[bool]string
	desktopDomJS string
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

func escapeJSStringContent(s string) string {
	b, err := json.Marshal(s)
	if err != nil || len(b) < 2 {
		return ""
	}
	return string(b[1 : len(b)-1])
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
	bundleExact := make(map[string]string, 256)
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
						if isSafeBundleHostI18nEntry(k, v) {
							if esc := escapeJSStringContent(v); esc != "" {
								bundleExact[k] = esc
							}
						}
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

	// Always guarantee key desktop UI labels that upstream may leave untranslated even without host-i18n pack.
	for k, v := range builtinDesktopExtraExact(norm) {
		if _, exists := exact[k]; !exists {
			exact[k] = v
		}
		if _, exists := bundleExact[k]; !exists && isSafeBundleHostI18nEntry(k, v) {
			if esc := escapeJSStringContent(v); esc != "" {
				bundleExact[k] = esc
			}
		}
	}

	entry := &cachedHostI18nPack{
		loadedAt:    now,
		sourcePath:  foundPath,
		sourceMtime: foundMtime,
		exact:       exact,
		bundleExact: bundleExact,
		patterns:    patterns,
		sidecarJS:   make(map[bool]string, 2),
	}

	hostI18nCacheMu.Lock()
	hostI18nCache[norm] = entry
	hostI18nCacheMu.Unlock()
	return entry
}

// lookupHostI18nBundleLiteral looks up a double-quoted JS literal in the synced local Mac host-i18n pack.
// Callers must only invoke this inside safe UI contexts (uiKey || ctx.child) and never for compare/call.
func lookupHostI18nBundleLiteral(lang, rawLiteral string) (string, bool) {
	pack := loadHostI18nPack(lang)
	if pack == nil || len(pack.bundleExact) == 0 {
		return "", false
	}
	tr, ok := pack.bundleExact[rawLiteral]
	return tr, ok
}

// builtinDesktopExtraExact ensures high-visibility desktop labels and settings/browser phrases
// are always translated even on hosts without a local usage-monitor host-i18n pack.
func builtinDesktopExtraExact(lang string) map[string]string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return map[string]string{
			"Projects":                 "项目",
			"This Computer":            "本机",
			"This computer":            "本机",
			"This Machine":             "本机",
			"This machine":             "本机",
			"Local Computer":           "本机",
			"Local computer":           "本机",
			"Local Machine":            "本机",
			"Local machine":            "本机",
			"此计算机":                     "本机",
			"本机电脑":                     "本机",
			"Switch to This Computer":  "切换到本机",
			"Switch to this computer":  "切换到本机",
			"切换到此计算机":                  "切换到本机",
			"切换到本机电脑":                  "切换到本机",
			"Clone from This Computer": "从本机克隆",
			"Clone from this computer": "从本机克隆",
			"从此计算机克隆":                  "从本机克隆",
			"从本机电脑克隆":                  "从本机克隆",
			"Runs on this computer":    "在本机运行",
			"在此计算机上运行":                 "在本机运行",
			"在此计算机运行":                  "在本机运行",
			"在本机电脑上运行":                 "在本机运行",
			"在本机电脑运行":                  "在本机运行",
			"Waiting for subagent": "正在等待子智能体",
			"Open the Swarm UI":    "Open the Swarm UI",
			"Search settings":      "搜索设置",
			"Search settings...":   "搜索设置...",
			"Browser Subagent":     "浏览器子智能体",
			"Configure built-in browser, link opening, and browser subagent preferences.": "配置内置浏览器、链接打开方式与浏览器子智能体偏好。",
			"Browser JavaScript execution policy":                                         "浏览器 JavaScript 执行策略",
			"Browser Javascript Execution Policy":                                         "浏览器 JavaScript 执行策略",
			"Browser JS execution policy":                                                 "浏览器 JS 执行策略",
			"Browser actuation rules":                                                     "浏览器操作规则",
			"Browser Actuation Rules":                                                     "浏览器操作规则",
			"Knowledge Work":                                                              "日常工作",
			"Simplified interface for research, writing, and everyday tasks.":             "适用于研究、写作和日常任务的简洁界面。",
			"Software Engineering":                                                        "软件开发",
			"Full interface for coding, developer tools, and managing agents.":            "提供编程、开发工具和智能体管理功能的完整界面。",
			"Browser Actuation Permissions":                                               "浏览器操控权限",
			"Built-in Browser":                                                            "内置浏览器",
			"Built-in browser":                                                            "内置浏览器",
			"Link Settings":                                                               "链接设置",
			"Open links in":                                                               "链接打开方式",
			"Enable Browser Tools":                                                        "启用浏览器工具",
			"Enable browser agent":                                                        "启用浏览器智能体",
			"Browsing data":                                                               "浏览数据",
			"Browsing history":                                                            "浏览历史记录",
			"Cookies by Site":                                                             "按网站查看 Cookie",
			"Cookies and site data":                                                       "Cookie 和网站数据",
			"Cookies and other site data":                                                 "Cookie 及其他网站数据",
			"Browser CDP Port":                                                            "浏览器 CDP 端口",
			"Browser CDP port":                                                            "浏览器 CDP 端口",
			"Browser User Profile Path":                                                   "浏览器用户配置文件路径",
			"Browser user profile path":                                                   "浏览器用户配置文件路径",
			"Chrome Binary Path":                                                          "Chrome 二进制文件路径",
			"Chrome binary path":                                                          "Chrome 二进制文件路径",
			"Browser allowlisted URLs":                                                    "浏览器允许名单中的 URL",
			"Browser downloads":                                                           "浏览器下载内容",
			"Site Allowlist":                                                              "站点允许名单",
			"Allow full browser script execution without prompting.":                      "允许在无需提示的情况下执行完整浏览器脚本。",
			"Prompt for approval before running browser scripts.":                         "运行浏览器脚本前请求批准。",
			"Block all browser JavaScript execution.":                                     "阻止所有浏览器 JavaScript 执行。",
			"Configure allowed and denied URLs for reading.":                              "配置允许和禁止读取的 URL。",
			"Configure allowed and denied URLs for browser actuation.":                    "配置允许和禁止浏览器操控的 URL。",
			"Allow/deny agent browser actuation access to specific URLs.":                 "允许/拒绝智能体浏览器对特定 URL 的操控访问权限。",
			"Allow/deny agent browser file downloads from specific sites.":                "允许/拒绝智能体浏览器从特定站点下载文件。",
			"Allow/deny agent read access to specific URLs or domains.":                   "允许/拒绝智能体对特定 URL 或域名的读取权限。",
			"URLs the agent can actuate on using the browser.":                            "智能体可通过浏览器操控的 URL。",
			"URLs the agent can read or open in the browser.":                             "智能体可在浏览器中读取或打开的 URL。",
			"Clear history, cookies and site data from the built-in browser, or manage cookies for each site.":              "清除内置浏览器的历史记录、Cookie 和网站数据，或管理各个网站的 Cookie。",
			"Clear visited URLs and autocomplete suggestions from the built-in browser.":                                    "清除内置浏览器中已访问的 URL 和自动补全建议。",
			"Cookies, site storage and cache. Signs you out of all sites in the built-in browser and reloads its open tabs.": "Cookie、网站存储和缓存。将退出内置浏览器中所有网站的登录状态，并重新加载已打开的标签页。",
			"Path to the Chrome/Chromium executable. Leave empty for auto-detection.":                                       "Chrome/Chromium 可执行文件的路径。留空则自动检测。",
			"Port number for Chrome DevTools Protocol remote debugging. Leave empty for default (9222).":                    "Chrome DevTools Protocol 远程调试的端口号。留空则使用默认值 (9222)。",
			"Custom path for the browser user profile directory. Leave empty for default (~/.gemini/antigravity-browser-profile).": "浏览器用户配置文件目录的自定义路径。留空则使用默认值 (~/.gemini/antigravity-browser-profile)。",
			"Manage your plan, credentials, and general preferences.":          "管理您的方案、凭据和常规偏好设置。",
			"Manage your keybinding scheme and customize shortcuts in VS Code.": "在 VS Code 中管理快捷键方案并自定义快捷键。",
			"Manage your notification preferences.":                            "管理您的通知偏好设置。",
			"Manage your model quota and credits.":                             "管理您的模型配额与额度。",
			"Manage project folders, agent settings, and permissions.":         "管理项目文件夹、智能体设置和权限。",
			"Manage workspace folders, agent settings, and permissions.":       "管理工作区文件夹、智能体设置和权限。",
		}
	case i18n.LangZhHant:
		return map[string]string{
			"Projects":             "專案",
			"Waiting for subagent": "正在等待子智能體",
			"Search settings":      "搜尋設定",
			"Search settings...":   "搜尋設定...",
			"Browser Subagent":     "瀏覽器子代理",
			"Configure built-in browser, link opening, and browser subagent preferences.": "設定內建瀏覽器、連結開啟方式與瀏覽器子代理偏好設定。",
			"Browser JavaScript execution policy":                                         "瀏覽器 JavaScript 執行策略",
			"Browser Javascript Execution Policy":                                         "瀏覽器 JavaScript 執行策略",
			"Browser JS execution policy":                                                 "瀏覽器 JS 執行策略",
			"Browser actuation rules":                                                     "瀏覽器操控規則",
			"Browser Actuation Rules":                                                     "瀏覽器操控規則",
			"Browser Actuation Permissions":                                               "瀏覽器操控權限",
			"Built-in Browser":                                                            "內建瀏覽器",
			"Built-in browser":                                                            "內建瀏覽器",
			"Link Settings":                                                               "連結設定",
			"Open links in":                                                               "連結開啟方式",
			"Enable Browser Tools":                                                        "啟用瀏覽器工具",
			"Enable browser agent":                                                        "啟用瀏覽器智能體",
			"Browsing data":                                                               "瀏覽資料",
			"Browsing history":                                                            "瀏覽歷史記錄",
			"Cookies by Site":                                                             "依網站檢視 Cookie",
			"Cookies and site data":                                                       "Cookie 與網站資料",
			"Cookies and other site data":                                                 "Cookie 與其他網站資料",
			"Browser CDP Port":                                                            "瀏覽器 CDP 連接埠",
			"Browser CDP port":                                                            "瀏覽器 CDP 連接埠",
			"Browser User Profile Path":                                                   "瀏覽器使用者設定檔路徑",
			"Browser user profile path":                                                   "瀏覽器使用者設定檔路徑",
			"Chrome Binary Path":                                                          "Chrome 執行檔路徑",
			"Chrome binary path":                                                          "Chrome 執行檔路徑",
			"Browser allowlisted URLs":                                                    "瀏覽器允許清單中的 URL",
			"Browser downloads":                                                           "瀏覽器下載內容",
			"Site Allowlist":                                                              "網站允許清單",
			"Allow full browser script execution without prompting.":                      "允許在無需提示的情況下執行完整瀏覽器指令碼。",
			"Prompt for approval before running browser scripts.":                         "執行瀏覽器指令碼前要求核准。",
			"Block all browser JavaScript execution.":                                     "封鎖所有瀏覽器 JavaScript 執行。",
			"Configure allowed and denied URLs for reading.":                              "設定允許與禁止讀取的 URL。",
			"Configure allowed and denied URLs for browser actuation.":                    "設定允許與禁止瀏覽器操控的 URL。",
			"Allow/deny agent browser actuation access to specific URLs.":                 "允許/拒絕智能體瀏覽器對特定 URL 的操控權限。",
			"Allow/deny agent browser file downloads from specific sites.":                "允許/拒絕智能體瀏覽器從特定網站下載檔案。",
			"Allow/deny agent read access to specific URLs or domains.":                   "允許/拒絕智能體對特定 URL 或網域的讀取權限。",
			"URLs the agent can actuate on using the browser.":                            "智能體可透過瀏覽器操控的 URL。",
			"URLs the agent can read or open in the browser.":                             "智能體可在瀏覽器中讀取或開啟的 URL。",
			"Clear history, cookies and site data from the built-in browser, or manage cookies for each site.":              "清除內建瀏覽器的歷史記錄、Cookie 與網站資料，或管理各網站的 Cookie。",
			"Clear visited URLs and autocomplete suggestions from the built-in browser.":                                    "清除內建瀏覽器中已造訪的 URL 與自動完成建議。",
			"Cookies, site storage and cache. Signs you out of all sites in the built-in browser and reloads its open tabs.": "Cookie、網站儲存空間與快取。將登出內建瀏覽器中所有網站並重新載入已開啟的分頁。",
			"Path to the Chrome/Chromium executable. Leave empty for auto-detection.":                                       "Chrome/Chromium 執行檔路徑。留空則自動偵測。",
			"Port number for Chrome DevTools Protocol remote debugging. Leave empty for default (9222).":                    "Chrome DevTools Protocol 遠端偵錯連接埠號。留空則使用預設值 (9222)。",
			"Custom path for the browser user profile directory. Leave empty for default (~/.gemini/antigravity-browser-profile).": "瀏覽器使用者設定檔目錄的自訂路徑。留空則使用預設值 (~/.gemini/antigravity-browser-profile)。",
			"Manage your plan, credentials, and general preferences.":          "管理您的方案、憑證與一般偏好設定。",
			"Manage your keybinding scheme and customize shortcuts in VS Code.": "在 VS Code 中管理快速鍵配置並自訂快速鍵。",
			"Manage your notification preferences.":                            "管理您的通知偏好設定。",
			"Manage your model quota and credits.":                             "管理您的模型配額與額度。",
			"Manage project folders, agent settings, and permissions.":         "管理專案資料夾、智能體設定與權限。",
			"Manage workspace folders, agent settings, and permissions.":       "管理工作區資料夾、智能體設定與權限。",
		}
	case i18n.LangJa:
		return map[string]string{
			"Projects":             "プロジェクト",
			"Waiting for subagent": "サブエージェントを待機中",
			"Search settings":      "設定を検索",
			"Search settings...":   "設定を検索...",
			"Browser Subagent":     "ブラウザサブエージェント",
			"Configure built-in browser, link opening, and browser subagent preferences.": "内蔵ブラウザ、リンクの開き方、ブラウザサブエージェントの設定を行います。",
			"Browser JavaScript execution policy":                                         "ブラウザ JavaScript 実行ポリシー",
			"Browser Javascript Execution Policy":                                         "ブラウザ JavaScript 実行ポリシー",
			"Browser JS execution policy":                                                 "ブラウザ JS 実行ポリシー",
			"Browser actuation rules":                                                     "ブラウザ操作ルール",
			"Browser Actuation Rules":                                                     "ブラウザ操作ルール",
			"Browser Actuation Permissions":                                               "ブラウザ操作権限",
			"Built-in Browser":                                                            "内蔵ブラウザ",
			"Built-in browser":                                                            "内蔵ブラウザ",
			"Link Settings":                                                               "リンク設定",
			"Open links in":                                                               "リンクの開き方",
			"Enable Browser Tools":                                                        "ブラウザツールを有効にする",
			"Enable browser agent":                                                        "ブラウザエージェントを有効にする",
			"Browsing data":                                                               "閲覧データ",
			"Browsing history":                                                            "閲覧履歴",
			"Cookies by Site":                                                             "サイト別の Cookie",
			"Cookies and site data":                                                       "Cookie とサイトデータ",
			"Cookies and other site data":                                                 "Cookie とその他のサイトデータ",
			"Browser CDP Port":                                                            "ブラウザ CDP ポート",
			"Browser CDP port":                                                            "ブラウザ CDP ポート",
			"Browser User Profile Path":                                                   "ブラウザユーザープロファイルパス",
			"Browser user profile path":                                                   "ブラウザユーザープロファイルパス",
			"Chrome Binary Path":                                                          "Chrome バイナリパス",
			"Chrome binary path":                                                          "Chrome バイナリパス",
			"Browser allowlisted URLs":                                                    "ブラウザ許可リストの URL",
			"Browser downloads":                                                           "ブラウザダウンロード",
			"Site Allowlist":                                                              "サイト許可リスト",
			"Allow full browser script execution without prompting.":                      "確認なしでブラウザスクリプトの完全実行を許可します。",
			"Prompt for approval before running browser scripts.":                         "ブラウザスクリプトを実行する前に承認を求めます。",
			"Block all browser JavaScript execution.":                                     "すべてのブラウザ JavaScript 実行をブロックします。",
			"Configure allowed and denied URLs for reading.":                              "読み取りを許可または拒否する URL を設定します。",
			"Configure allowed and denied URLs for browser actuation.":                    "ブラウザ操作を許可または拒否する URL を設定します。",
			"Allow/deny agent browser actuation access to specific URLs.":                 "特定の URL に対するエージェントのブラウザ操作アクセスを許可/拒否します。",
			"Allow/deny agent browser file downloads from specific sites.":                "特定サイトからのエージェントのファイルダウンロードを許可/拒否します。",
			"Allow/deny agent read access to specific URLs or domains.":                   "特定の URL またはドメインへのエージェントの読み取りアクセスを許可/拒否します。",
			"URLs the agent can actuate on using the browser.":                            "エージェントがブラウザで操作できる URL。",
			"URLs the agent can read or open in the browser.":                             "エージェントがブラウザで読み取りまたは開ける URL。",
			"Clear history, cookies and site data from the built-in browser, or manage cookies for each site.":              "内蔵ブラウザの履歴・Cookie・サイトデータを消去するか、サイトごとの Cookie を管理します。",
			"Clear visited URLs and autocomplete suggestions from the built-in browser.":                                    "内蔵ブラウザの訪問済み URL とオートコンプリート候補を消去します。",
			"Cookies, site storage and cache. Signs you out of all sites in the built-in browser and reloads its open tabs.": "Cookie、サイトストレージ、キャッシュ。内蔵ブラウザのすべてのサイトからサインアウトし、開いているタブを再読み込みします。",
			"Path to the Chrome/Chromium executable. Leave empty for auto-detection.":                                       "Chrome/Chromium 実行ファイルのパス。空にすると自動検出されます。",
			"Port number for Chrome DevTools Protocol remote debugging. Leave empty for default (9222).":                    "Chrome DevTools Protocol リモートデバッグのポート番号。空にすると既定値 (9222) を使用します。",
			"Custom path for the browser user profile directory. Leave empty for default (~/.gemini/antigravity-browser-profile).": "ブラウザユーザープロファイルディレクトリのカスタムパス。空にすると既定値 (~/.gemini/antigravity-browser-profile) を使用します。",
			"Manage your plan, credentials, and general preferences.":          "プラン、認証情報、一般設定を管理します。",
			"Manage your keybinding scheme and customize shortcuts in VS Code.": "VS Code でキーバインド設定を管理し、ショートカットをカスタマイズします。",
			"Manage your notification preferences.":                            "通知の設定を管理します。",
			"Manage your model quota and credits.":                             "モデルのクォータとクレジットを管理します。",
			"Manage project folders, agent settings, and permissions.":         "プロジェクトフォルダ、エージェント設定、権限を管理します。",
			"Manage workspace folders, agent settings, and permissions.":       "ワークスペースフォルダ、エージェント設定、権限を管理します。",
		}
	default:
		return nil
	}
}

// builtinDesktopSettingsExact provides single-word and dialog-scoped settings labels that should
// only be translated inside the Settings sidebar/dialog ([data-testid="settings-sidebar"] / [role="dialog"])
// so user project folders named e.g. "Models" or "Browser" are never altered.
func builtinDesktopSettingsExact(lang string) map[string]string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return map[string]string{
			"General":          "常规",
			"Appearance":       "外观",
			"Shortcuts":        "快捷键",
			"Notifications":    "通知",
			"Models":           "模型",
			"Browser":          "浏览器",
			"Projects":         "项目",
			"Account":          "账号",
			"Agent":            "智能体",
			"Editor":           "编辑器",
			"Terminal":         "终端",
			"Privacy":          "隐私",
			"Advanced":         "高级",
			"Developer":        "开发者",
			"Labs":             "实验室",
			"About":            "关于",
			"App":              "应用",
			"Workspace":        "工作区",
			"Settings":         "设置",
			"Search settings":  "搜索设置",
			"Search settings...": "搜索设置...",
			"Always Ask":       "始终询问",
			"Always ask":       "始终询问",
			"Request Review":   "请求审查",
			"Always Proceed":   "始终继续",
			"Disabled":         "已禁用",
			"Off":              "关闭",
			"Strict":           "严格",
			"Allowlist":        "允许名单",
			"Denylist":         "禁止名单",
		}
	case i18n.LangZhHant:
		return map[string]string{
			"General":          "常規",
			"Appearance":       "外觀",
			"Shortcuts":        "快速鍵",
			"Notifications":    "通知",
			"Models":           "模型",
			"Browser":          "瀏覽器",
			"Projects":         "專案",
			"Account":          "帳號",
			"Agent":            "智能體",
			"Editor":           "編輯器",
			"Terminal":         "終端機",
			"Privacy":          "隱私權",
			"Advanced":         "進階",
			"Developer":        "開發者",
			"Labs":             "實驗室",
			"About":            "關於",
			"App":              "應用程式",
			"Workspace":        "工作區",
			"Settings":         "設定",
			"Search settings":  "搜尋設定",
			"Search settings...": "搜尋設定...",
			"Always Ask":       "始終詢問",
			"Always ask":       "始終詢問",
			"Request Review":   "要求審查",
			"Always Proceed":   "始終繼續",
			"Disabled":         "已停用",
			"Off":              "關閉",
			"Strict":           "嚴格",
			"Allowlist":        "允許清單",
			"Denylist":         "禁止清單",
		}
	case i18n.LangJa:
		return map[string]string{
			"General":          "一般",
			"Appearance":       "外観",
			"Shortcuts":        "ショートカット",
			"Notifications":    "通知",
			"Models":           "モデル",
			"Browser":          "ブラウザ",
			"Projects":         "プロジェクト",
			"Account":          "アカウント",
			"Agent":            "エージェント",
			"Editor":           "エディター",
			"Terminal":         "ターミナル",
			"Privacy":          "プライバシー",
			"Advanced":         "詳細設定",
			"Developer":        "開発者",
			"Labs":             "ラボ",
			"About":            "情報",
			"App":              "アプリ",
			"Workspace":        "ワークスペース",
			"Settings":         "設定",
			"Search settings":  "設定を検索",
			"Search settings...": "設定を検索...",
			"Always Ask":       "常に確認",
			"Always ask":       "常に確認",
			"Request Review":   "レビューをリクエスト",
			"Always Proceed":   "常に続行",
			"Disabled":         "無効",
			"Off":              "オフ",
			"Strict":           "厳格",
			"Allowlist":        "許可リスト",
			"Denylist":         "拒否リスト",
		}
	default:
		return nil
	}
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

// desktopDynamicHostI18nPatterns covers runtime-interpolated strings in Desktop Workbench
// (e.g. mixed relative time "38 分钟 ago", tool step summaries, and subagent status lines).
func desktopDynamicHostI18nPatterns(lang string) []hostI18nPattern {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return []hostI18nPattern{
			{Source: `^(\d+)\s*(秒|分钟|小时|天|周|个月|年)\s*ago$`, Replace: `$1 $2前`},
			{Source: `^(\d+)\s+seconds?\s+ago$`, Replace: `$1 秒前`},
			{Source: `^(\d+)\s+minutes?\s+ago$`, Replace: `$1 分钟前`},
			{Source: `^(\d+)\s+hours?\s+ago$`, Replace: `$1 小时前`},
			{Source: `^(\d+)\s+days?\s+ago$`, Replace: `$1 天前`},
			{Source: `^Waiting for subagent$`, Replace: `正在等待子智能体`},
			{Source: `^Error\s+Agent execution terminated due to error\.$`, Replace: `错误：智能体执行因异常终止。`},
			{Source: `^Agent execution terminated due to error\.$`, Replace: `智能体执行因异常终止。`},
		}
	case i18n.LangZhHant:
		return []hostI18nPattern{
			{Source: `^(\d+)\s*(秒|分鐘|小時|天|週|個月|年)\s*ago$`, Replace: `$1 $2前`},
			{Source: `^Waiting for subagent$`, Replace: `正在等待子智能體`},
			{Source: `^Agent execution terminated due to error\.$`, Replace: `智能體執行因錯誤而終止。`},
		}
	case i18n.LangJa:
		return []hostI18nPattern{
			{Source: `^(\d+)\s*(秒|分|時間|日|週間|か月|年)\s*ago$`, Replace: `$1$2前`},
			{Source: `^Waiting for subagent$`, Replace: `サブエージェントを待機中`},
		}
	default:
		return nil
	}
}

// desktopHostI18nSyncJS returns a lightweight runtime DOM sync script injected into the Desktop
// Workbench HTML to catch dynamically concatenated strings (e.g. "Projects", "38 分钟 ago",
// "Waiting for subagent", "Explored files, ran N 条命令, edited files") without touching chat prose or code.
func desktopHostI18nSyncJS(lang string) string {
	norm := i18n.NormalizeLang(lang)
	if norm == i18n.LangEn {
		return ""
	}
	pack := loadHostI18nPack(norm)
	if pack != nil && pack.desktopDomJS != "" {
		return pack.desktopDomJS
	}

	exact := map[string]string{}
	for k, v := range builtinDesktopExtraExact(norm) {
		if k != v {
			exact[k] = v
		}
	}
	settingsExact := map[string]string{}
	for k, v := range builtinDesktopSettingsExact(norm) {
		if k != v {
			settingsExact[k] = v
		}
	}
	// Sync concise common UI labels from local Mac host-i18n pack if present (keep payload light).
	if pack != nil {
		for _, k := range []string{
			"Projects", "Workspaces", "All Conversations", "Waiting for subagent",
			"Explored files", "Edited files", "Ran commands",
			"No conversations yet", "Compare with now", "Agent execution terminated due to error.",
			"Browser Subagent", "Configure built-in browser, link opening, and browser subagent preferences.",
			"Browser JavaScript execution policy", "Browser actuation rules",
		} {
			if _, already := exact[k]; already {
				continue
			}
			if v, ok := pack.exact[k]; ok && v != "" && v != k {
				exact[k] = v
			}
		}
	}

	pats := desktopDynamicHostI18nPatterns(norm)
	exactJSON, _ := json.Marshal(exact)
	settingsExactJSON, _ := json.Marshal(settingsExact)
	patsJSON, _ := json.Marshal(pats)
	if len(exactJSON) == 0 {
		exactJSON = []byte("{}")
	}
	if len(settingsExactJSON) == 0 {
		settingsExactJSON = []byte("{}")
	}
	if len(patsJSON) == 0 {
		patsJSON = []byte("[]")
	}

	script := strings.NewReplacer(
		"__EXACT_JSON__", string(exactJSON),
		"__SETTINGS_EXACT_JSON__", string(settingsExactJSON),
		"__PATS_JSON__", string(patsJSON),
		"__IS_ZH__", func() string {
			if norm == i18n.LangZh {
				return "true"
			}
			return "false"
		}(),
	).Replace(desktopHostI18nSyncTemplate)

	if pack != nil {
		hostI18nCacheMu.Lock()
		pack.desktopDomJS = script
		hostI18nCacheMu.Unlock()
	}
	return script
}

const desktopHostI18nSyncTemplate = `      // Desktop Workbench Dynamic Host-i18n Sync (catches runtime-concatenated UI phrases & settings modal copy)
      (() => {
        if (window.__MGY_DESKTOP_HOST_I18N__) return;
        window.__MGY_DESKTOP_HOST_I18N__ = true;
        var EXACT = __EXACT_JSON__;
        var SETTINGS_EXACT = __SETTINGS_EXACT_JSON__;
        var RAW_PATS = __PATS_JSON__;
        var IS_ZH = __IS_ZH__;
        var PATS = [];
        for (var i = 0; i < RAW_PATS.length; i++) {
          try {
            PATS.push({ re: new RegExp(RAW_PATS[i].source, RAW_PATS[i].flags || ""), rep: RAW_PATS[i].replace });
          } catch (_) {}
        }
        var SKIP_TAGS = { SCRIPT: 1, STYLE: 1, CODE: 1, PRE: 1, TEXTAREA: 1, INPUT: 1, NOSCRIPT: 1 };
        var busy = false;
        function isProtected(el) {
          var cur = el;
          while (cur && cur.nodeType === 1) {
            if (SKIP_TAGS[cur.tagName]) return true;
            if (cur.isContentEditable) return true;
            if (cur.getAttribute && (cur.getAttribute("data-no-i18n") === "1" || cur.getAttribute("contenteditable") === "true")) return true;
            if (cur.hasAttribute && (cur.hasAttribute("data-markdown-root") || cur.hasAttribute("data-markdown-scope"))) return true;
            var id = cur.id || "";
            if (id === "mgy-desktop-tasks-host" || id === "mgy-convo-context-bar" || id === "mgy-convo-context-popover" || id === "mgy-move-project-submenu" || id === "mgy-ange-settings-panel") return true;
            var cls = typeof cur.className === "string" ? cur.className : "";
            if (cls.indexOf("prose") !== -1 || cls.indexOf("markdown") !== -1 || cls.indexOf("monaco") !== -1 || cls.indexOf("xterm") !== -1) return true;
            cur = cur.parentElement;
          }
          return false;
        }
        function isInSettingsContext(el) {
          if (!el || el.nodeType !== 1 || typeof el.closest !== "function") return false;
          if (el.closest('[data-testid="settings-sidebar"]') || el.closest('[role="dialog"]')) return true;
          return false;
        }
        function normalizeZhHostCompound(s) {
          return s
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)(?:上运行|运行)/g, "在本机运行")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上或/g, "在本机或")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上的/g, "在本机的")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上登录/g, "在本机登录")
            .replace(/在(?:此计算机|本机电脑|本地计算机|本地电脑)上检测/g, "在本机检测")
            .replace(/(?:此计算机|本机电脑|本地计算机|本地电脑)/g, "本机");
        }
        function translateText(raw, inSettings) {
          if (!raw || raw.length > 260) return raw;
          var trimmed = raw.trim();
          if (!trimmed) return raw;
          var lead = raw.slice(0, raw.indexOf(trimmed));
          var trail = raw.slice(raw.indexOf(trimmed) + trimmed.length);
          if (Object.prototype.hasOwnProperty.call(EXACT, trimmed)) {
            return lead + EXACT[trimmed] + trail;
          }
          if (inSettings && Object.prototype.hasOwnProperty.call(SETTINGS_EXACT, trimmed)) {
            return lead + SETTINGS_EXACT[trimmed] + trail;
          }
          for (var i = 0; i < PATS.length; i++) {
            if (PATS[i].re.test(trimmed)) {
              var next = trimmed.replace(PATS[i].re, PATS[i].rep);
              if (next !== trimmed) {
                if (IS_ZH && /(?:此计算机|本机电脑|本地计算机|本地电脑)/.test(next)) {
                  next = normalizeZhHostCompound(next);
                }
                return lead + next + trail;
              }
            }
          }
          if (IS_ZH && /(?:此计算机|本机电脑|本地计算机|本地电脑)/.test(trimmed)) {
            var hostNorm = normalizeZhHostCompound(trimmed);
            if (hostNorm !== trimmed) return lead + hostNorm + trail;
          }
          if (IS_ZH && (trimmed.indexOf("Explored ") === 0 || trimmed.indexOf("edited files") !== -1 || trimmed.indexOf("ran ") !== -1)) {
            var seg = trimmed
              .replace(/^Explored files\b/, "已探索文件")
              .replace(/^Explored\s+(\d+)\s+files?\b/, "已探索 $1 个文件")
              .replace(/\bran\s+(\d+)\s+commands?\b/g, "运行了 $1 条命令")
              .replace(/\bran\s+条命令\b/g, "运行了命令")
              .replace(/\bedited files\b/g, "编辑了文件")
              .replace(/\bedited\s+(\d+)\s+files?\b/g, "编辑了 $1 个文件")
              .replace(/,\s*/g, "、");
            if (seg !== trimmed) return lead + seg + trail;
          }
          return raw;
        }
        function translateInputPlaceholder(el) {
          if (!el || el.nodeType !== 1 || el.tagName !== "INPUT") return;
          if (el.getAttribute("data-no-i18n") === "1") return;
          if (el.parentElement && isProtected(el.parentElement)) return;
          var ph = el.getAttribute("placeholder");
          if (!ph || !ph.trim()) return;
          var next = translateText(ph, isInSettingsContext(el));
          if (next !== ph) el.setAttribute("placeholder", next);
        }
        function walk(root) {
          if (!root || busy) return;
          busy = true;
          try {
            if (root.nodeType === 3) {
              if (root.parentElement && !isProtected(root.parentElement)) {
                var nv = translateText(root.nodeValue, isInSettingsContext(root.parentElement));
                if (nv !== root.nodeValue) root.nodeValue = nv;
              }
              return;
            }
            if (root.nodeType !== 1) return;
            if (root.tagName === "INPUT") {
              translateInputPlaceholder(root);
              return;
            }
            if (isProtected(root)) return;
            if (typeof root.querySelectorAll === "function") {
              var inputs = root.querySelectorAll("input[placeholder]");
              for (var ii = 0; ii < inputs.length; ii++) {
                translateInputPlaceholder(inputs[ii]);
              }
            }
            var tw = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, null);
            var n;
            while ((n = tw.nextNode())) {
              if (!n.parentElement || isProtected(n.parentElement)) continue;
              var val = n.nodeValue;
              if (!val || !val.trim()) continue;
              var tr = translateText(val, isInSettingsContext(n.parentElement));
              if (tr !== val) n.nodeValue = tr;
            }
          } finally {
            busy = false;
          }
        }
        var scheduled = false;
        var pendingRoots = [];
        var needFullRescan = false;
        function flush() {
          scheduled = false;
          if (needFullRescan) {
            needFullRescan = false;
            pendingRoots.length = 0;
            if (document.body) walk(document.body);
            return;
          }
          var list = pendingRoots.splice(0, pendingRoots.length);
          for (var i = 0; i < list.length; i++) walk(list[i]);
        }
        function enqueue(node) {
          if (!node) return;
          if (pendingRoots.length < 32) pendingRoots.push(node);
          else needFullRescan = true;
          if (!scheduled) {
            scheduled = true;
            Promise.resolve().then(flush);
          }
        }
        function boot() {
          if (document.body) walk(document.body);
          if (typeof MutationObserver === "undefined" || !document.documentElement) return;
          var obs = new MutationObserver(function(muts) {
            if (busy) return;
            for (var i = 0; i < muts.length; i++) {
              var m = muts[i];
              if (m.type === "characterData" && m.target) {
                enqueue(m.target);
              } else if (m.type === "attributes" && m.target && m.target.tagName === "INPUT") {
                enqueue(m.target);
              } else if (m.addedNodes && m.addedNodes.length) {
                for (var j = 0; j < m.addedNodes.length; j++) enqueue(m.addedNodes[j]);
              }
            }
          });
          obs.observe(document.documentElement, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["placeholder"] });
        }
        if (document.readyState === "loading") {
          document.addEventListener("DOMContentLoaded", boot, { once: true });
        } else {
          boot();
        }
      })();`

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
