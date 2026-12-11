package main

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

type desktopPairingCopy struct {
	htmlLang      string
	pageTitle     string
	heading       string
	desc          string
	placeholder   string
	submit        string
	hint          string
	errEmpty      string
	errHttpPrefix string
	errExpired    string
	autoLangLabel string
	langAriaLabel string
}

type desktopPairingRenderState struct {
	effectiveLang string // "zh" | "zh-Hant" | "en" | "ja" | "tr"
	selectedPref  string // "auto" | "zh" | "zh-Hant" | "en" | "ja" | "tr"
	cornerRadius  int    // 0..32
	themeMode     string // "system" | "light" | "dark"
}

func desktopPairingCopyFor(lang string) desktopPairingCopy {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return desktopPairingCopy{
			htmlLang:      "zh-CN",
			pageTitle:     "AnGe-Gravity - 设备配对",
			heading:       "需要配对此设备",
			desc:          `网关已开启局域网 / 公网访问验证。请输入配对码或配对链接（<code>agy://pair?...&amp;code=...</code>）后继续使用桌面工作台。`,
			placeholder:   "配对码 / 配对链接",
			submit:        "配对并进入",
			hint:          "配对码可在运行网关的电脑终端查看（二维码下方），或在已配对的手机客户端中生成。",
			errEmpty:      "请输入有效的配对码或配对链接",
			errHttpPrefix: "配对失败 (HTTP ",
			errExpired:    "配对失败，请检查配对码是否过期",
			autoLangLabel: "自动",
			langAriaLabel: "切换语言",
		}
	case i18n.LangZhHant:
		return desktopPairingCopy{
			htmlLang:      "zh-Hant",
			pageTitle:     "AnGe-Gravity - 裝置配對",
			heading:       "需要配對此裝置",
			desc:          `閘道已開啟區域網路 / 公網存取驗證。請輸入配對碼或配對連結（<code>agy://pair?...&amp;code=...</code>）後繼續使用桌面工作台。`,
			placeholder:   "配對碼 / 配對連結",
			submit:        "配對並進入",
			hint:          "配對碼可在執行閘道的電腦終端機檢視（QR Code 下方），或在已配對的手機用戶端中產生。",
			errEmpty:      "請輸入有效的配對碼或配對連結",
			errHttpPrefix: "配對失敗 (HTTP ",
			errExpired:    "配對失敗，請檢查配對碼是否過期",
			autoLangLabel: "自動",
			langAriaLabel: "切換語言",
		}
	case i18n.LangJa:
		return desktopPairingCopy{
			htmlLang:      "ja",
			pageTitle:     "AnGe-Gravity - デバイスのペアリング",
			heading:       "このデバイスをペアリング",
			desc:          `ゲートウェイで LAN / リモート認証が有効です。ペアリングコードまたはリンク（<code>agy://pair?...&amp;code=...</code>）を入力して続行してください。`,
			placeholder:   "ペアリングコード / リンク",
			submit:        "ペアリングして開始",
			hint:          "ペアリングコードはゲートウェイを起動した PC のターミナル（QR コード下）、またはペアリング済みスマホアプリから確認できます。",
			errEmpty:      "有効なペアリングコードまたはリンクを入力してください",
			errHttpPrefix: "ペアリングに失敗しました (HTTP ",
			errExpired:    "ペアリングに失敗しました。コードの有効期限を確認してください。",
			autoLangLabel: "自動",
			langAriaLabel: "言語を切り替え",
		}
	case i18n.LangTr:
		return desktopPairingCopy{
			htmlLang:      "tr",
			pageTitle:     "AnGe-Gravity - Cihaz Eşleştirme",
			heading:       "Bu Cihazı Eşleştir",
			desc:          `Gateway yerel ağ / uzak erişim doğrulaması etkin. Masaüstü çalışma alanına devam etmek için eşleştirme kodunu veya bağlantısını (<code>agy://pair?...&amp;code=...</code>) girin.`,
			placeholder:   "Eşleştirme kodu / bağlantısı",
			submit:        "Eşleştir ve Devam Et",
			hint:          "Eşleştirme kodunu agy'nin çalıştığı terminalde (QR kodun altında) görebilir veya eşleştirilmiş mobil uygulamadan oluşturabilirsiniz.",
			errEmpty:      "Lütfen geçerli bir eşleştirme kodu veya bağlantısı girin",
			errHttpPrefix: "Eşleştirme başarısız (HTTP ",
			errExpired:    "Eşleştirme başarısız. Kodun süresinin dolup dolmadığını kontrol edin.",
			autoLangLabel: "Otomatik",
			langAriaLabel: "Dili değiştir",
		}
	default:
		return desktopPairingCopy{
			htmlLang:      "en",
			pageTitle:     "AnGe-Gravity - Device Pairing",
			heading:       "Pair This Device",
			desc:          `Gateway LAN / remote authentication is enabled. Enter a pairing code or link (<code>agy://pair?...&amp;code=...</code>) to continue to the desktop workbench.`,
			placeholder:   "Pairing code / link",
			submit:        "Pair & Continue",
			hint:          "Find the pairing code in the terminal running agy (below the QR code) or generate one from a paired mobile app.",
			errEmpty:      "Please enter a valid pairing code or link",
			errHttpPrefix: "Pairing failed (HTTP ",
			errExpired:    "Pairing failed. Check whether the code has expired.",
			autoLangLabel: "Auto",
			langAriaLabel: "Switch language",
		}
	}
}

func normalizePairingThemeMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "dark", "nord":
		return "dark"
	case "light":
		return "light"
	default:
		return "system"
	}
}

func clampPairingCornerRadius(r int) int {
	if r < proxy.MinGlobalCornerRadius {
		return proxy.MinGlobalCornerRadius
	}
	if r > proxy.MaxGlobalCornerRadius {
		return proxy.MaxGlobalCornerRadius
	}
	return r
}

func pairingRadiusInlineStyle(raw int) string {
	r := clampPairingCornerRadius(raw)
	if r == 0 {
		return "--agy-radius-base:0px;--agy-radius-field:0px;--agy-radius-card:0px;--agy-radius-panel:0px;--agy-radius-micro:0px"
	}
	field := r
	card := r + 1
	panel := r + 3
	micro := int(math.Round(float64(r) * 0.45))
	if micro < 4 {
		micro = 4
	} else if micro > 8 {
		micro = 8
	}
	return fmt.Sprintf(
		"--agy-radius-base:%dpx;--agy-radius-field:%dpx;--agy-radius-card:%dpx;--agy-radius-panel:%dpx;--agy-radius-micro:%dpx",
		r, field, card, panel, micro,
	)
}

// resolveDesktopPairingState resolves effective language, selected language dropdown preference,
// global corner radius, and theme mode by honoring explicit request overrides first and falling
// back to the persisted AnGe-Gravity settings (ui_prefs.json & ui_preferences.json).
func resolveDesktopPairingState(r *http.Request) desktopPairingRenderState {
	roam := proxy.GetActiveUIPreferences()
	uiPrefs := proxy.GetActiveUIPrefs()

	state := desktopPairingRenderState{
		effectiveLang: proxy.ResolveDesktopLang(r),
		selectedPref:  "auto",
		cornerRadius:  clampPairingCornerRadius(uiPrefs.GlobalCornerRadius),
		themeMode:     normalizePairingThemeMode(roam.AppTheme),
	}

	// 1. Language precedence: ?lang= > mgy_lang cookie > AnGe-Gravity AppLanguage > Accept-Language > gateway i18n.GetLang()
	explicitLangHandled := false
	if r != nil {
		if q := strings.TrimSpace(r.URL.Query().Get("lang")); q != "" {
			explicitLangHandled = true
			if strings.EqualFold(q, "auto") || strings.EqualFold(q, "system") {
				state.selectedPref = "auto"
				state.effectiveLang = proxy.ResolveDesktopLang(r)
			} else if norm := i18n.NormalizeLang(q); norm != "" {
				state.selectedPref = norm
				state.effectiveLang = norm
			} else {
				state.selectedPref = i18n.LangEn
				state.effectiveLang = i18n.LangEn
			}
		} else if ck, err := r.Cookie(proxy.DesktopLangCookieName); err == nil && ck != nil {
			if v := strings.TrimSpace(ck.Value); v != "" {
				explicitLangHandled = true
				if strings.EqualFold(v, "auto") || strings.EqualFold(v, "system") {
					state.selectedPref = "auto"
					state.effectiveLang = proxy.ResolveDesktopLang(r)
				} else if norm := i18n.NormalizeLang(v); norm != "" {
					state.selectedPref = norm
					state.effectiveLang = norm
				} else {
					state.selectedPref = i18n.LangEn
					state.effectiveLang = i18n.LangEn
				}
			}
		}
	}
	if !explicitLangHandled {
		savedLang := strings.TrimSpace(roam.AppLanguage)
		if savedLang != "" && !strings.EqualFold(savedLang, "system") && !strings.EqualFold(savedLang, "auto") {
			if norm := i18n.NormalizeLang(savedLang); norm != "" {
				state.selectedPref = norm
				state.effectiveLang = norm
			}
		}
	}

	// 2. Theme precedence: ?hostTheme= / ?theme= > mgy_theme cookie > AnGe-Gravity AppTheme > system
	if r != nil {
		if qTheme := strings.TrimSpace(r.URL.Query().Get("hostTheme")); qTheme != "" {
			if norm := normalizePairingThemeMode(qTheme); norm != "system" {
				state.themeMode = norm
			}
		} else if qTheme := strings.TrimSpace(r.URL.Query().Get("theme")); qTheme != "" {
			state.themeMode = normalizePairingThemeMode(qTheme)
		} else if ck, err := r.Cookie("mgy_theme"); err == nil && ck != nil {
			if v := strings.TrimSpace(ck.Value); v != "" {
				state.themeMode = normalizePairingThemeMode(v)
			}
		}
	}

	if state.effectiveLang == "" {
		state.effectiveLang = i18n.LangEn
	}
	return state
}

func desktopPairingLangDisplayLabel(pref string, c desktopPairingCopy) string {
	switch pref {
	case "auto", "system", "":
		return c.autoLangLabel
	case i18n.LangZh:
		return "简体中文"
	case i18n.LangZhHant:
		return "繁體中文"
	case i18n.LangJa:
		return "日本語"
	case i18n.LangTr:
		return "Türkçe"
	default:
		return "English"
	}
}

func desktopPairingLangDropdownHTML(selectedPref string, c desktopPairingCopy) string {
	type langOpt struct {
		val   string
		label string
	}
	opts := []langOpt{
		{"auto", c.autoLangLabel},
		{i18n.LangEn, "English"},
		{i18n.LangJa, "日本語"},
		{i18n.LangTr, "Türkçe"},
		{i18n.LangZh, "简体中文"},
		{i18n.LangZhHant, "繁體中文"},
	}
	curLabel := desktopPairingLangDisplayLabel(selectedPref, c)
	var b strings.Builder
	b.WriteString(`<div class="lang-select" id="langSelect">`)
	b.WriteString(fmt.Sprintf(`<button type="button" class="lang-trigger" id="langTrigger" aria-haspopup="listbox" aria-expanded="false" aria-label="%s" data-lang-pref="%s">`, c.langAriaLabel, selectedPref))
	b.WriteString(`<svg class="lang-globe" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9.5"/><path d="M2.5 12h19"/><path d="M12 2.5a14.5 14.5 0 0 1 0 19"/><path d="M12 2.5a14.5 14.5 0 0 0 0 19"/></svg>`)
	b.WriteString(fmt.Sprintf(`<span class="lang-trigger-label" id="langLabel">%s</span>`, curLabel))
	b.WriteString(`<svg class="lang-chevron" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>`)
	b.WriteString(`</button>`)
	b.WriteString(fmt.Sprintf(`<div class="lang-menu" id="langMenu" role="listbox" aria-label="%s">`, c.langAriaLabel))
	for _, opt := range opts {
		selected := opt.val == selectedPref
		cls := "lang-option"
		ariaSel := "false"
		if selected {
			cls = "lang-option is-selected"
			ariaSel = "true"
		}
		b.WriteString(fmt.Sprintf(
			`<button type="button" class="%s" role="option" aria-selected="%s" data-lang="%s"><span>%s</span><svg class="lang-check" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg></button>`,
			cls, ariaSel, opt.val, opt.label,
		))
	}
	b.WriteString(`</div></div>`)
	return b.String()
}

func desktopPairingSharedCSS() string {
	return `
  :root {
    color-scheme: light dark;
    --agy-font-sans: "Google Sans Flex", "Google Sans", -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang TC", "PingFang SC", "Hiragino Sans", "Microsoft JhengHei", "Microsoft YaHei", sans-serif;
    --agy-font-mono: "Google Sans Code", "SF Mono", "JetBrains Mono", ui-monospace, Menlo, Monaco, Consolas, monospace;
    --bg: #fafafa;
    --card: #ffffff;
    --field-bg: #f4f4f5;
    --popover: #ffffff;
    --fg: #18181b;
    --sub: #52525b;
    --muted: #71717a;
    --line: #e4e4e7;
    --line-strong: #d4d4d8;
    --accent: #0f766e;
    --accent-hover: #0d6861;
    --accent-fg: #ffffff;
    --ring: rgba(15, 118, 110, 0.22);
    --hover-bg: rgba(24, 24, 27, 0.055);
    --selected-bg: rgba(24, 24, 27, 0.075);
    --card-shadow: 0 12px 32px -12px rgba(24, 24, 27, 0.09), 0 2px 6px -2px rgba(24, 24, 27, 0.04);
    --pop-shadow: 0 12px 28px -6px rgba(24, 24, 27, 0.14), 0 4px 10px -4px rgba(24, 24, 27, 0.06);
    --err: #dc2626;
  }
  @media (prefers-color-scheme: dark) {
    html:not([data-theme="light"]) {
      --bg: #131c2e;
      --card: #1e293b;
      --field-bg: #263449;
      --popover: #2b3b52;
      --fg: #edf2f7;
      --sub: #c5d1e0;
      --muted: #94a3b8;
      --line: rgba(148, 179, 218, 0.22);
      --line-strong: rgba(148, 179, 218, 0.34);
      --accent: #2dd4bf;
      --accent-hover: #5eead4;
      --accent-fg: #0f172a;
      --ring: rgba(45, 212, 191, 0.28);
      --hover-bg: rgba(148, 179, 218, 0.12);
      --selected-bg: rgba(74, 93, 128, 0.38);
      --card-shadow: 0 22px 54px -12px rgba(4, 10, 22, 0.62), inset 0 1px 0 rgba(255, 255, 255, 0.05);
      --pop-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);
      --err: #f87171;
    }
  }
  html[data-theme="dark"] {
    color-scheme: dark;
    --bg: #131c2e;
    --card: #1e293b;
    --field-bg: #263449;
    --popover: #2b3b52;
    --fg: #edf2f7;
    --sub: #c5d1e0;
    --muted: #94a3b8;
    --line: rgba(148, 179, 218, 0.22);
    --line-strong: rgba(148, 179, 218, 0.34);
    --accent: #2dd4bf;
    --accent-hover: #5eead4;
    --accent-fg: #0f172a;
    --ring: rgba(45, 212, 191, 0.28);
    --hover-bg: rgba(148, 179, 218, 0.12);
    --selected-bg: rgba(74, 93, 128, 0.38);
    --card-shadow: 0 22px 54px -12px rgba(4, 10, 22, 0.62), inset 0 1px 0 rgba(255, 255, 255, 0.05);
    --pop-shadow: 0 24px 60px rgba(4, 10, 22, 0.72), 0 0 0 1px rgba(148, 179, 218, 0.22), inset 0 1px 0 rgba(255, 255, 255, 0.08);
    --err: #f87171;
  }
  html[data-theme="light"] {
    color-scheme: light;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    min-height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 20px;
    background: var(--bg);
    color: var(--fg);
    font-family: var(--agy-font-sans);
    -webkit-font-smoothing: antialiased;
  }
  .card {
    width: min(444px, 100%);
    background: var(--card);
    border: 1px solid var(--line);
    border-radius: var(--agy-radius-panel, 21px);
    box-shadow: var(--card-shadow);
    padding: 28px;
    position: relative;
  }
  .card-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin: 0 0 18px;
  }
  .brand-mark {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    font-size: 14.5px;
    font-weight: 600;
    letter-spacing: -0.015em;
    color: var(--fg);
    white-space: nowrap;
    flex-shrink: 0;
  }
  .brand-badge {
    width: 30px;
    height: 30px;
    border-radius: var(--agy-radius-micro, 8px);
    border: 1px solid var(--line);
    background: var(--field-bg);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
  .brand-badge img { width: 18px; height: 18px; display: block; }
  .lang-select { position: relative; flex-shrink: 0; }
  .lang-trigger {
    appearance: none;
    -webkit-appearance: none;
    height: 32px;
    padding: 0 10px;
    border-radius: var(--agy-radius-field, 18px);
    border: 1px solid var(--line);
    background: var(--field-bg);
    color: var(--fg);
    font-family: inherit;
    font-size: 12.5px;
    font-weight: 500;
    line-height: 1;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: pointer;
    white-space: nowrap;
    transition: background-color 140ms ease, border-color 140ms ease, box-shadow 140ms ease;
  }
  .lang-trigger:hover { border-color: var(--line-strong); background: var(--hover-bg); }
  .lang-trigger:focus-visible,
  .lang-trigger.is-open {
    outline: none;
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--ring);
  }
  .lang-globe { color: var(--muted); flex-shrink: 0; }
  .lang-chevron {
    color: var(--muted);
    flex-shrink: 0;
    transition: transform 160ms cubic-bezier(0.16, 1, 0.3, 1);
  }
  .lang-trigger.is-open .lang-chevron { transform: rotate(180deg); }
  .lang-menu {
    position: absolute;
    top: calc(100% + 6px);
    right: 0;
    min-width: 152px;
    padding: 4px;
    border-radius: var(--agy-radius-card, 19px);
    background: var(--popover);
    border: 1px solid var(--line-strong);
    box-shadow: var(--pop-shadow);
    display: flex;
    flex-direction: column;
    gap: 2px;
    z-index: 40;
    opacity: 0;
    visibility: hidden;
    pointer-events: none;
    transform: translateY(-4px) scale(0.98);
    transition: opacity 150ms cubic-bezier(0.16, 1, 0.3, 1), transform 170ms cubic-bezier(0.16, 1, 0.3, 1), visibility 0s linear 150ms;
  }
  .lang-menu.is-open {
    opacity: 1;
    visibility: visible;
    pointer-events: auto;
    transform: translateY(0) scale(1);
    transition: opacity 150ms cubic-bezier(0.16, 1, 0.3, 1), transform 170ms cubic-bezier(0.16, 1, 0.3, 1), visibility 0s linear 0s;
  }
  .lang-option {
    appearance: none;
    -webkit-appearance: none;
    border: none;
    margin: 0;
    width: 100%;
    min-height: 32px;
    padding: 6px 10px;
    border-radius: var(--agy-radius-field, 18px);
    background: transparent;
    color: var(--fg);
    font-family: inherit;
    font-size: 13px;
    font-weight: 400;
    line-height: 1.25;
    text-align: left;
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    transition: background-color 120ms ease;
  }
  .lang-option:hover,
  .lang-option:focus-visible { background: var(--hover-bg); outline: none; }
  .lang-option.is-selected { font-weight: 500; background: var(--selected-bg); }
  .lang-check { opacity: 0; color: var(--accent); flex-shrink: 0; }
  .lang-option.is-selected .lang-check { opacity: 1; }
  h1 { font-size: 20px; font-weight: 600; letter-spacing: -0.02em; margin: 0 0 8px; color: var(--fg); }
  p { margin: 0 0 16px; font-size: 13.5px; line-height: 1.58; color: var(--sub); }
  .spinner {
    width: 26px;
    height: 26px;
    border: 2.5px solid var(--line);
    border-top-color: var(--accent);
    border-radius: 50%;
    animation: spin .8s linear infinite;
    margin-bottom: 14px;
  }
  @keyframes spin { to { transform: rotate(360deg); } }
  .hidden { display: none !important; }
  input {
    width: 100%;
    height: 44px;
    padding: 0 14px;
    font-size: 14.5px;
    border: 1px solid var(--line-strong);
    border-radius: var(--agy-radius-field, 18px);
    background: var(--field-bg);
    color: var(--fg);
    font-family: var(--agy-font-mono);
    transition: border-color 150ms ease, box-shadow 150ms ease, background-color 150ms ease;
  }
  input::placeholder { color: var(--muted); font-family: var(--agy-font-sans); }
  input:focus {
    outline: none;
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--ring);
  }
  button.primary {
    width: 100%;
    height: 44px;
    margin-top: 12px;
    padding: 0 16px;
    font-family: inherit;
    font-size: 14.5px;
    font-weight: 600;
    border: 0;
    border-radius: var(--agy-radius-field, 18px);
    background: var(--accent);
    color: var(--accent-fg);
    cursor: pointer;
    transition: background-color 150ms ease, transform 120ms ease, opacity 150ms ease;
  }
  button.primary:hover:not(:disabled) { background: var(--accent-hover); }
  button.primary:active:not(:disabled) { transform: scale(0.99); }
  button.primary:disabled { opacity: .52; cursor: default; }
  .row { display: flex; gap: 10px; margin-top: 14px; }
  .row button { flex: 1 1 auto; margin-top: 0; }
  button.secondary {
    height: 44px;
    padding: 0 14px;
    font-family: inherit;
    font-size: 14px;
    font-weight: 500;
    border: 1px solid var(--line-strong);
    border-radius: var(--agy-radius-field, 18px);
    background: var(--field-bg);
    color: var(--fg);
    cursor: pointer;
    transition: background-color 140ms ease, border-color 140ms ease;
  }
  button.secondary:hover { background: var(--hover-bg); }
  #err, #bootErr { margin-top: 10px; font-size: 13px; line-height: 1.45; color: var(--err); word-break: break-word; }
  #err:empty, #bootErr:empty { display: none; }
  .hint { margin-top: 16px; font-size: 12.5px; line-height: 1.55; color: var(--muted); }
  code {
    font-family: var(--agy-font-mono);
    font-size: 0.92em;
    padding: 1px 5px;
    border-radius: var(--agy-radius-micro, 8px);
    background: var(--field-bg);
    border: 1px solid var(--line);
    color: var(--fg);
  }`
}

func desktopPairingBootHeadScript(themeMode string) string {
	return fmt.Sprintf(`<script>
(function () {
  var serverTheme = %q;
  var resolved = serverTheme;
  if (resolved !== "dark" && resolved !== "light") {
    try {
      var saved = localStorage.getItem("antigravity_theme") || "";
      if (saved === "nord") saved = "dark";
      if (saved === "dark" || saved === "light") resolved = saved;
    } catch (_) {}
  }
  var root = document.documentElement;
  var cs = document.querySelector('meta[name="color-scheme"]');
  if (resolved === "dark" || resolved === "light") {
    root.setAttribute("data-theme", resolved);
    if (cs) cs.setAttribute("content", resolved);
  }
  var isDark = resolved === "dark" || (resolved !== "light" && window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches);
  var tc = document.getElementById("meta-theme-color");
  if (tc) tc.setAttribute("content", isDark ? "#131c2e" : "#fafafa");
})();
</script>`, themeMode)
}

func desktopPairingLangDropdownJS(effectiveLang, selectedPref string) string {
	return fmt.Sprintf(`  var curLang = %q;
  var curLangPref = %q;
  (function initLangDropdown() {
    var wrap = document.getElementById("langSelect");
    var trig = document.getElementById("langTrigger");
    var menu = document.getElementById("langMenu");
    if (!wrap || !trig || !menu) return;
    var opts = Array.prototype.slice.call(menu.querySelectorAll(".lang-option[data-lang]"));
    function setOpen(open, restoreFocus) {
      trig.classList.toggle("is-open", open);
      menu.classList.toggle("is-open", open);
      trig.setAttribute("aria-expanded", open ? "true" : "false");
      if (!open && restoreFocus) {
        try { trig.focus(); } catch (_) {}
      }
    }
    trig.addEventListener("click", function (ev) {
      ev.preventDefault();
      ev.stopPropagation();
      var nextOpen = !menu.classList.contains("is-open");
      setOpen(nextOpen, false);
      if (nextOpen) {
        var sel = menu.querySelector(".lang-option.is-selected") || opts[0];
        if (sel && sel.focus) { try { sel.focus(); } catch (_) {} }
      }
    });
    opts.forEach(function (opt, idx) {
      opt.addEventListener("click", function (ev) {
        ev.preventDefault();
        ev.stopPropagation();
        var l = opt.getAttribute("data-lang") || "auto";
        var sec = location.protocol === "https:" ? "; Secure" : "";
        if (l === "auto") {
          document.cookie = "mgy_lang=auto; Path=/; Max-Age=31536000; SameSite=Lax" + sec;
          try { localStorage.removeItem("antigravity_language"); } catch (_) {}
        } else {
          document.cookie = "mgy_lang=" + l + "; Path=/; Max-Age=31536000; SameSite=Lax" + sec;
          try { localStorage.setItem("antigravity_language", l === "zh" ? "zh-CN" : l); } catch (_) {}
        }
        setOpen(false, false);
        try {
          var u = new URL(location.href);
          u.searchParams.delete("lang");
          location.replace(u.toString());
        } catch (_) {
          location.reload();
        }
      });
      opt.addEventListener("keydown", function (ev) {
        if (ev.key === "ArrowDown") {
          ev.preventDefault();
          opts[(idx + 1) %% opts.length].focus();
        } else if (ev.key === "ArrowUp") {
          ev.preventDefault();
          opts[(idx - 1 + opts.length) %% opts.length].focus();
        } else if (ev.key === "Home") {
          ev.preventDefault();
          opts[0].focus();
        } else if (ev.key === "End") {
          ev.preventDefault();
          opts[opts.length - 1].focus();
        } else if (ev.key === "Escape") {
          ev.preventDefault();
          setOpen(false, true);
        }
      });
    });
    document.addEventListener("pointerdown", function (ev) {
      if (menu.classList.contains("is-open") && !wrap.contains(ev.target)) {
        setOpen(false, false);
      }
    }, true);
    document.addEventListener("keydown", function (ev) {
      if (ev.key === "Escape" && menu.classList.contains("is-open")) {
        setOpen(false, true);
      }
    });
  })();`, effectiveLang, selectedPref)
}

func desktopPairingHTMLTagAttrs(htmlLang, themeMode string, cornerRadius int) string {
	themeAttr := ""
	if themeMode == "dark" || themeMode == "light" {
		themeAttr = fmt.Sprintf(` data-theme="%s"`, themeMode)
	}
	return fmt.Sprintf(`lang="%s"%s style="%s"`, htmlLang, themeAttr, pairingRadiusInlineStyle(cornerRadius))
}

func desktopManifestHrefForLang(lang string) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return "/manifest.json"
	case i18n.LangZhHant:
		return "/manifest-zh-hant.json"
	case i18n.LangJa:
		return "/manifest-ja.json"
	case i18n.LangTr:
		return "/manifest-tr.json"
	default:
		return "/manifest-en.json"
	}
}

func renderDesktopPairingHTMLWithState(st desktopPairingRenderState) string {
	c := desktopPairingCopyFor(st.effectiveLang)
	curLang := i18n.NormalizeLang(st.effectiveLang)
	if curLang == "" {
		curLang = i18n.LangEn
	}
	selPref := st.selectedPref
	if selPref == "" {
		selPref = "auto"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html %s>
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" id="meta-theme-color" content="#fafafa">
<meta name="apple-mobile-web-app-capable" content="yes" />
<meta name="apple-mobile-web-app-status-bar-style" content="default" />
<meta name="apple-mobile-web-app-title" content="AnGe-Gravity" />
<meta name="application-name" content="AnGe-Gravity" />
<title>%s</title>
<link rel="manifest" href="%s?v=7" />
<link rel="icon" type="image/x-icon" href="/favicon.ico?v=6" />
<link rel="icon" type="image/svg+xml" href="/icons/icon.svg?v=6" />
<link rel="apple-touch-icon" href="/icons/apple-touch-icon.png?v=6" />
%s
<style>%s
</style>
</head>
<body>
<form class="card" id="f" autocomplete="off">
  <div class="card-top">
    <div class="brand-mark"><span class="brand-badge" aria-hidden="true"><img src="/icons/icon.svg?v=6" alt="" /></span><span>AnGe-Gravity</span></div>
    %s
  </div>
  <h1>%s</h1>
  <p>%s</p>
  <input id="code" placeholder="%s" autofocus spellcheck="false">
  <button class="primary" id="btn" type="submit">%s</button>
  <div id="err" role="alert"></div>
  <div class="hint">%s</div>
</form>
<script>
(function () {
%s
  var input = document.getElementById("code"), err = document.getElementById("err"), btn = document.getElementById("btn");
  var qs = new URLSearchParams(location.search);
  var pre = qs.get("pair_code") || qs.get("code");
  if (pre) { input.value = pre; history.replaceState({}, "", location.pathname + location.hash); }
  function deviceKey() {
    try {
      var k = localStorage.getItem("agy_device_key");
      if (!k) {
        k = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : (Date.now().toString(36) + Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2));
        if (k.length < 16) k += "0000000000000000";
        localStorage.setItem("agy_device_key", k);
      }
      return k;
    } catch (_) { return ""; }
  }
  function parse(raw) {
    raw = (raw || "").trim();
    if (raw.indexOf("agy://") === 0) {
      var m = raw.match(/[?&]code=([A-Za-z0-9_-]+)/);
      if (m) return m[1];
    }
    return raw;
  }
  document.getElementById("f").addEventListener("submit", function (e) {
    e.preventDefault();
    var code = parse(input.value);
    if (!code) { err.textContent = %q; return; }
    btn.disabled = true; err.textContent = "";
    fetch("/api/v1/auth/pair", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ pairing_code: code, device_name: "Web Browser (Desktop)", platform: "web", device_key: deviceKey() })
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || (%q + r.status + ")"));
        try { localStorage.setItem("agy_device_id", d.device_id || ""); } catch (_) {}
        location.replace(location.pathname === "/desktop" ? "/desktop" : "/");
      });
    }).catch(function (ex) {
      err.textContent = ex.message || %q;
      btn.disabled = false;
    });
  });
})();
</script>
</body>
</html>`,
		desktopPairingHTMLTagAttrs(c.htmlLang, st.themeMode, st.cornerRadius),
		c.pageTitle,
		desktopManifestHrefForLang(curLang),
		desktopPairingBootHeadScript(st.themeMode),
		desktopPairingSharedCSS(),
		desktopPairingLangDropdownHTML(selPref, c),
		c.heading,
		c.desc,
		c.placeholder,
		c.submit,
		c.hint,
		desktopPairingLangDropdownJS(curLang, selPref),
		c.errEmpty,
		c.errHttpPrefix,
		c.errExpired,
	)
}

func renderDesktopPairingHTML(lang string) string {
	norm := i18n.NormalizeLang(lang)
	if norm == "" {
		norm = i18n.LangEn
	}
	roam := proxy.GetActiveUIPreferences()
	uiPrefs := proxy.GetActiveUIPrefs()
	return renderDesktopPairingHTMLWithState(desktopPairingRenderState{
		effectiveLang: norm,
		selectedPref:  norm,
		cornerRadius:  clampPairingCornerRadius(uiPrefs.GlobalCornerRadius),
		themeMode:     normalizePairingThemeMode(roam.AppTheme),
	})
}

func serveDesktopPairingPage(w http.ResponseWriter, r *http.Request) {
	st := resolveDesktopPairingState(r)
	body := []byte(renderDesktopPairingHTMLWithState(st))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Vary", "Cookie, Accept-Language")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func renderDesktopRelayShellHTMLWithState(st desktopPairingRenderState) string {
	c := desktopPairingCopyFor(st.effectiveLang)
	curLang := i18n.NormalizeLang(st.effectiveLang)
	if curLang == "" {
		curLang = i18n.LangEn
	}
	selPref := st.selectedPref
	if selPref == "" {
		selPref = "auto"
	}
	loadingTitle := "Connecting to Workbench..."
	loadingDesc := "Loading the desktop workbench over your end-to-end encrypted relay channel."
	retryLabel := "Retry"
	repairLabel := "Re-pair Browser"
	switch curLang {
	case i18n.LangZh:
		loadingTitle = "正在通过端到端加密通道加载工作台…"
		loadingDesc = "所有会话内容与指令均在浏览器本地加解密，中继节点无法读取明文。"
		retryLabel = "重试"
		repairLabel = "重新配对"
	case i18n.LangZhHant:
		loadingTitle = "正在透過端到端加密通道載入工作台…"
		loadingDesc = "所有對話內容與指令皆在瀏覽器本地加解密，中繼節點無法讀取明文。"
		retryLabel = "重試"
		repairLabel = "重新配對"
	case i18n.LangJa:
		loadingTitle = "E2EE 暗号化チャネルでワークベンチを読み込み中…"
		loadingDesc = "会話や操作はすべてブラウザ内でエンドツーエンド暗号化されます。"
		retryLabel = "再試行"
		repairLabel = "再ペアリング"
	case i18n.LangTr:
		loadingTitle = "Çalışma Alanına Bağlanılıyor…"
		loadingDesc = "Masaüstü çalışma alanı uçtan uca şifreli (E2EE) Relay kanalı üzerinden yükleniyor."
		retryLabel = "Tekrar Dene"
		repairLabel = "Tarayıcıyı Yeniden Eşleştir"
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html %s>
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" id="meta-theme-color" content="#fafafa">
<meta name="apple-mobile-web-app-capable" content="yes" />
<meta name="apple-mobile-web-app-status-bar-style" content="default" />
<meta name="apple-mobile-web-app-title" content="AnGe-Gravity" />
<meta name="application-name" content="AnGe-Gravity" />
<title>%s</title>
<link rel="manifest" href="%s?v=7" />
<link rel="icon" type="image/x-icon" href="/favicon.ico?v=6" />
<link rel="icon" type="image/svg+xml" href="/icons/icon.svg?v=6" />
<link rel="apple-touch-icon" href="/icons/apple-touch-icon.png?v=6" />
%s
<script src="/js/e2ee.js?v=3"></script>
<style>%s
</style>
</head>
<body>
<div class="card">
  <div class="card-top">
    <div class="brand-mark"><span class="brand-badge" aria-hidden="true"><img src="/icons/icon.svg?v=6" alt="" /></span><span>AnGe-Gravity</span></div>
    %s
  </div>

  <div id="bootView" class="hidden">
    <div id="bootSpin" class="spinner"></div>
    <h1>%s</h1>
    <p>%s</p>
    <div id="bootErr" role="alert"></div>
    <div id="bootActions" class="row hidden">
      <button type="button" class="primary" id="retryBootBtn">%s</button>
      <button type="button" class="secondary" id="repairBtn">%s</button>
    </div>
  </div>

  <form id="pairForm" class="hidden" autocomplete="off">
    <h1>%s</h1>
    <p>%s</p>
    <input id="code" placeholder="%s" autofocus spellcheck="false">
    <button class="primary" id="btn" type="submit">%s</button>
    <div id="err" role="alert"></div>
    <div class="hint">%s</div>
  </form>
</div>
<script>
(function () {
%s

  var bootView = document.getElementById("bootView");
  var bootSpin = document.getElementById("bootSpin");
  var bootErr = document.getElementById("bootErr");
  var bootActions = document.getElementById("bootActions");
  var pairForm = document.getElementById("pairForm");
  var input = document.getElementById("code"), err = document.getElementById("err"), btn = document.getElementById("btn");

  var qs = new URLSearchParams(location.search);
  var pre = qs.get("pair_code") || qs.get("code");
  if (pre) { input.value = pre; history.replaceState({}, "", location.pathname + location.hash); }

  function showPair(msg) {
    bootView.classList.add("hidden");
    pairForm.classList.remove("hidden");
    err.textContent = msg || "";
    btn.disabled = false;
    try { input.focus(); } catch (_) {}
  }

  function showBoot() {
    pairForm.classList.add("hidden");
    bootView.classList.remove("hidden");
    bootSpin.classList.remove("hidden");
    bootErr.textContent = "";
    bootActions.classList.add("hidden");
  }

  function deviceKey() {
    try {
      var k = localStorage.getItem("agy_device_key");
      if (!k || k.length < 16) {
        k = (window.crypto && crypto.randomUUID) ? crypto.randomUUID() : (Date.now().toString(36) + Math.random().toString(36).slice(2) + "0000000000000000");
        localStorage.setItem("agy_device_key", k);
      }
      return k;
    } catch (_) { return ""; }
  }

  function parse(raw) {
    raw = (raw || "").trim();
    if (raw.indexOf("agy://") === 0) {
      var m = raw.match(/[?&]code=([A-Za-z0-9_-]+)/);
      if (m) return m[1];
    }
    return raw;
  }

  async function ensureSWReady() {
    if (!("serviceWorker" in navigator)) return;
    try {
      await navigator.serviceWorker.register("/sw.js");
      if (window.__MGY_E2EE__ && window.__MGY_E2EE__.syncSW) {
        await window.__MGY_E2EE__.syncSW();
      }
    } catch (_) {}
  }

  async function loadDesktopWorkbench() {
    showBoot();
    await ensureSWReady();
    try {
      var target = "/desktop" + (location.search || "");
      var r = await window.fetch(target, { headers: { "Accept": "text/html" } });
      if (r.status === 401 || r.status === 403) {
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
        showPair("");
        return;
      }
      if (r.status === 503) {
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.autoHealOnOffline) {
          var healed = await window.__MGY_E2EE__.autoHealOnOffline();
          if (healed) return;
        }
        throw new Error("Gateway offline (HTTP 503)");
      }
      if (!r.ok) {
        throw new Error("HTTP " + r.status);
      }
      var html = await r.text();
      if (!html || html.indexOf("<") === -1) {
        throw new Error("Empty desktop document");
      }
      document.open();
      document.write(html);
      document.close();
    } catch (ex) {
      bootSpin.classList.add("hidden");
      bootErr.textContent = (ex && ex.message) ? ex.message : "Failed to load workbench";
      bootActions.classList.remove("hidden");
    }
  }

  document.getElementById("retryBootBtn").addEventListener("click", loadDesktopWorkbench);
  document.getElementById("repairBtn").addEventListener("click", function () {
    if (window.__MGY_E2EE__ && window.__MGY_E2EE__.clearCreds) window.__MGY_E2EE__.clearCreds();
    showPair("");
  });

  pairForm.addEventListener("submit", function (e) {
    e.preventDefault();
    var code = parse(input.value);
    if (!code) { err.textContent = %q; return; }
    btn.disabled = true; err.textContent = "";
    window.fetch("/api/v1/auth/pair", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ pairing_code: code, device_name: "Web Browser (Desktop)", platform: "web", device_key: deviceKey() })
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || (%q + r.status + ")"));
        try { localStorage.setItem("agy_device_id", d.device_id || ""); } catch (_) {}
        if (window.__MGY_E2EE__ && window.__MGY_E2EE__.syncCredsToPortal && window.__MGY_E2EE__.syncCredsToPortal(true)) {
          showBoot();
          return;
        }
        loadDesktopWorkbench();
      });
    }).catch(function (ex) {
      err.textContent = (ex && ex.message) || %q;
      btn.disabled = false;
    });
  });

  if (window.__MGY_E2EE__ && window.__MGY_E2EE__.isPortalRedirecting && window.__MGY_E2EE__.isPortalRedirecting()) {
    showBoot();
  } else if (window.__MGY_E2EE__ && window.__MGY_E2EE__.getCreds && window.__MGY_E2EE__.getCreds()) {
    loadDesktopWorkbench();
  } else {
    showPair("");
  }
})();
</script>
</body>
</html>`,
		desktopPairingHTMLTagAttrs(c.htmlLang, st.themeMode, st.cornerRadius),
		c.pageTitle,
		desktopManifestHrefForLang(curLang),
		desktopPairingBootHeadScript(st.themeMode),
		desktopPairingSharedCSS(),
		desktopPairingLangDropdownHTML(selPref, c),
		loadingTitle,
		loadingDesc,
		retryLabel,
		repairLabel,
		c.heading,
		c.desc,
		c.placeholder,
		c.submit,
		c.hint,
		desktopPairingLangDropdownJS(curLang, selPref),
		c.errEmpty,
		c.errHttpPrefix,
		c.errExpired,
	)
}

func renderDesktopRelayShellHTML(lang string) string {
	norm := i18n.NormalizeLang(lang)
	if norm == "" {
		norm = i18n.LangEn
	}
	roam := proxy.GetActiveUIPreferences()
	uiPrefs := proxy.GetActiveUIPrefs()
	return renderDesktopRelayShellHTMLWithState(desktopPairingRenderState{
		effectiveLang: norm,
		selectedPref:  norm,
		cornerRadius:  clampPairingCornerRadius(uiPrefs.GlobalCornerRadius),
		themeMode:     normalizePairingThemeMode(roam.AppTheme),
	})
}

func serveDesktopRelayShellPage(w http.ResponseWriter, r *http.Request) {
	st := resolveDesktopPairingState(r)
	body := []byte(renderDesktopRelayShellHTMLWithState(st))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Vary", "Cookie, Accept-Language")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
