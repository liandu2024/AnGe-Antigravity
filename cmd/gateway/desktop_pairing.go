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
	htmlLang         string
	pageTitle        string
	heading          string
	desc             string
	scanTitle        string
	scanSub          string
	pickPhoto        string
	dividerOr        string
	placeholder      string
	pasteLabel       string
	submit           string
	hint             string
	switchHosts      string
	errEmpty         string
	errHttpPrefix    string
	errExpired       string
	errCameraDenied  string
	errQrUnsupported string
	errQrNotFound    string
	scannerTitle     string
	scannerHint      string
	scannerClose     string
	autoLangLabel    string
	langAriaLabel    string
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
			htmlLang:         "zh-CN",
			pageTitle:        "AnGe-Gravity - 设备配对",
			heading:          "需要配对此设备",
			desc:             `网关已开启局域网 / 公网访问验证。扫码即可自动完成设备验证，或手动输入配对码与链接。`,
			scanTitle:        "扫描配对二维码",
			scanSub:          "识别电脑端 aggy pair 二维码",
			pickPhoto:        "从相册识别二维码",
			dividerOr:        "或手动输入",
			placeholder:      "输入配对码或 agy://pair 链接",
			pasteLabel:       "粘贴",
			submit:           "配对并进入",
			hint:             "在电脑终端运行 <code>aggy pair</code> 显示二维码与配对码",
			switchHosts:      "切换主机",
			errEmpty:         "请输入有效的配对码或配对链接",
			errHttpPrefix:    "配对失败 (HTTP ",
			errExpired:       "配对失败，请检查配对码是否过期",
			errCameraDenied:  "无法打开相机，请检查浏览器相机权限，或改用手动输入配对码",
			errQrUnsupported: "当前浏览器暂不支持网页端直接识码，请使用系统相机扫描、App 扫码或粘贴配对链接",
			errQrNotFound:    "未在图片中识别到有效配对二维码",
			scannerTitle:     "扫描配对二维码",
			scannerHint:      "将电脑终端或管理页中的二维码置于框内",
			scannerClose:     "关闭",
			autoLangLabel:    "自动",
			langAriaLabel:    "切换语言",
		}
	case i18n.LangZhHant:
		return desktopPairingCopy{
			htmlLang:         "zh-Hant",
			pageTitle:        "AnGe-Gravity - 裝置配對",
			heading:          "需要配對此裝置",
			desc:             `閘道已開啟區域網路 / 公網存取驗證。掃描 QR Code 即可自動完成裝置驗證，或手動輸入配對碼與連結。`,
			scanTitle:        "掃描配對 QR Code",
			scanSub:          "辨識電腦端 aggy pair 二維碼",
			pickPhoto:        "從相簿辨識 QR Code",
			dividerOr:        "或手動輸入",
			placeholder:      "輸入配對碼或 agy://pair 連結",
			pasteLabel:       "貼上",
			submit:           "配對並進入",
			hint:             "在電腦終端機執行 <code>aggy pair</code> 顯示 QR Code 與配對碼",
			switchHosts:      "切換主機",
			errEmpty:         "請輸入有效的配對碼或配對連結",
			errHttpPrefix:    "配對失敗 (HTTP ",
			errExpired:       "配對失敗，請檢查配對碼是否過期",
			errCameraDenied:  "無法開啟相機，請檢查相機權限，或改用手動輸入配對碼",
			errQrUnsupported: "目前瀏覽器不支援網頁端直接辨識，請改用 App 掃碼或貼上配對連結",
			errQrNotFound:    "未在圖片中辨識到有效配對 QR Code",
			scannerTitle:     "掃描配對 QR Code",
			scannerHint:      "將電腦終端機或管理頁中的 QR Code 置於框內",
			scannerClose:     "關閉",
			autoLangLabel:    "自動",
			langAriaLabel:    "切換語言",
		}
	case i18n.LangJa:
		return desktopPairingCopy{
			htmlLang:         "ja",
			pageTitle:        "AnGe-Gravity - デバイスのペアリング",
			heading:          "このデバイスをペアリング",
			desc:             `ゲートウェイで LAN / リモート認証が有効です。QR コードをスキャンするか、ペアリングコードを入力してください。`,
			scanTitle:        "QR コードをスキャン",
			scanSub:          "PC の aggy pair QR コードを読み取り",
			pickPhoto:        "写真から QR コードを読み取り",
			dividerOr:        "または手動入力",
			placeholder:      "ペアリングコードまたは agy://pair リンク",
			pasteLabel:       "貼り付け",
			submit:           "ペアリングして開始",
			hint:             "PC のターミナルで <code>aggy pair</code> を実行して QR コードを表示",
			switchHosts:      "ホスト切替",
			errEmpty:         "有効なペアリングコードまたはリンクを入力してください",
			errHttpPrefix:    "ペアリングに失敗しました (HTTP ",
			errExpired:       "ペアリングに失敗しました。コードの有効期限を確認してください。",
			errCameraDenied:  "カメラを起動できません。権限を確認するか手動入力をご利用ください。",
			errQrUnsupported: "このブラウザは Web QR 読み取りに未対応です。アプリのスキャンまたはリンク貼り付けをご利用ください。",
			errQrNotFound:    "画像から有効なペアリング QR コードを検出できませんでした",
			scannerTitle:     "QR コードをスキャン",
			scannerHint:      "PC に表示された QR コードを枠内に合わせてください",
			scannerClose:     "閉じる",
			autoLangLabel:    "自動",
			langAriaLabel:    "言語を切り替え",
		}
	case i18n.LangTr:
		return desktopPairingCopy{
			htmlLang:         "tr",
			pageTitle:        "AnGe-Gravity - Cihaz Eşleştirme",
			heading:          "Bu Cihazı Eşleştir",
			desc:             `Gateway yerel ağ / uzak erişim doğrulaması etkin. QR kodu tarayarak veya eşleştirme kodunu girerek devam edin.`,
			scanTitle:        "Eşleştirme QR Kodunu Tara",
			scanSub:          "Bilgisayardaki aggy pair QR kodunu okutun",
			pickPhoto:        "Fotoğraflardan QR Kod Seç",
			dividerOr:        "veya manuel girin",
			placeholder:      "Eşleştirme kodu veya agy://pair bağlantısı",
			pasteLabel:       "Yapıştır",
			submit:           "Eşleştir ve Devam Et",
			hint:             "QR kodu görmek için bilgisayar terminalinde <code>aggy pair</code> çalıştırın",
			switchHosts:      "Sunucu Değiştir",
			errEmpty:         "Lütfen geçerli bir eşleştirme kodu veya bağlantısı girin",
			errHttpPrefix:    "Eşleştirme başarısız (HTTP ",
			errExpired:       "Eşleştirme başarısız. Kodun süresinin dolup dolmadığını kontrol edin.",
			errCameraDenied:  "Kamera açılamadı. Lütfen kamera iznini kontrol edin veya kodu manuel girin.",
			errQrUnsupported: "Bu tarayıcı yerleşik QR taramayı desteklemiyor. Uygulama tarayıcısını kullanın veya bağlantıyı yapıştırın.",
			errQrNotFound:    "Seçilen görselde geçerli bir QR kodu bulunamadı",
			scannerTitle:     "QR Kodu Tara",
			scannerHint:      "Bilgisayardaki QR kodu çerçevenin içine hizalayın",
			scannerClose:     "Kapat",
			autoLangLabel:    "Otomatik",
			langAriaLabel:    "Dili değiştir",
		}
	default:
		return desktopPairingCopy{
			htmlLang:         "en",
			pageTitle:        "AnGe-Gravity - Device Pairing",
			heading:          "Pair This Device",
			desc:             `Gateway authentication is enabled. Scan the pairing QR code to sign in automatically, or enter a code manually.`,
			scanTitle:        "Scan Pairing QR Code",
			scanSub:          "Read the aggy pair QR code on your computer",
			pickPhoto:        "Decode QR from Photos",
			dividerOr:        "or enter manually",
			placeholder:      "Pairing code or agy://pair link",
			pasteLabel:       "Paste",
			submit:           "Pair & Continue",
			hint:             "Run <code>aggy pair</code> on your computer terminal to show the QR code",
			switchHosts:      "Switch Host",
			errEmpty:         "Please enter a valid pairing code or link",
			errHttpPrefix:    "Pairing failed (HTTP ",
			errExpired:       "Pairing failed. Check whether the code has expired.",
			errCameraDenied:  "Unable to access camera. Check camera permissions or enter the pairing code manually.",
			errQrUnsupported: "This browser does not support built-in QR decoding. Use the native app scanner or paste the pairing link.",
			errQrNotFound:    "No valid pairing QR code found in the selected image",
			scannerTitle:     "Scan Pairing QR Code",
			scannerHint:      "Align the QR code shown in your computer terminal inside the frame",
			scannerClose:     "Close",
			autoLangLabel:    "Auto",
			langAriaLabel:    "Switch language",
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

func desktopPairingFormBodyHTML(c desktopPairingCopy) string {
	return fmt.Sprintf(`
  <h1>%s</h1>
  <p class="subtitle">%s</p>

  <div class="qr-actions">
    <button type="button" class="qr-hero-btn" id="scanQrBtn">
      <span class="qr-hero-icon" aria-hidden="true">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><rect x="7" y="7" width="4" height="4" rx="0.6"/><rect x="13" y="7" width="4" height="4" rx="0.6"/><rect x="7" y="13" width="4" height="4" rx="0.6"/><path d="M13 13h2v2h-2z"/><path d="M17 15v2h-2"/></svg>
      </span>
      <span class="qr-hero-copy">
        <span class="qr-hero-title">%s</span>
        <span class="qr-hero-sub">%s</span>
      </span>
      <svg class="qr-hero-arrow" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 18 6-6-6-6"/></svg>
    </button>

    <button type="button" class="qr-photo-btn" id="pickQrImgBtn">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2.5"/><circle cx="9" cy="9" r="1.6"/><path d="m21 15-4.5-4.5a1.5 1.5 0 0 0-2.12 0L6 19"/></svg>
      <span>%s</span>
    </button>
    <input type="file" id="qrFileInput" accept="image/*" class="hidden" aria-hidden="true" tabindex="-1">
  </div>

  <div class="divider" role="separator"><span>%s</span></div>

  <div class="input-wrap">
    <input id="code" placeholder="%s" spellcheck="false" autocomplete="off">
    <button type="button" class="paste-btn" id="pasteBtn">%s</button>
  </div>
  <button class="primary" id="btn" type="submit">%s</button>
  <div id="err" role="alert"></div>

  <div class="card-footer">
    <div class="hint">%s</div>
    <button type="button" class="hosts-btn is-native-only" id="switchHostsBtn">
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="3" width="20" height="7" rx="1.5"/><rect x="2" y="14" width="20" height="7" rx="1.5"/><circle cx="6" cy="6.5" r="0.8" fill="currentColor"/><circle cx="6" cy="17.5" r="0.8" fill="currentColor"/></svg>
      <span>%s</span>
    </button>
  </div>`,
		c.heading,
		c.desc,
		c.scanTitle,
		c.scanSub,
		c.pickPhoto,
		c.dividerOr,
		c.placeholder,
		c.pasteLabel,
		c.submit,
		c.hint,
		c.switchHosts,
	)
}

func desktopPairingScannerModalHTML(c desktopPairingCopy) string {
	return fmt.Sprintf(`
<div class="qr-modal hidden" id="qrModal" role="dialog" aria-modal="true" aria-label="%s">
  <div class="qr-modal-sheet">
    <div class="qr-modal-head">
      <span class="qr-modal-title">%s</span>
      <button type="button" class="qr-modal-close" id="qrModalClose">%s</button>
    </div>
    <div class="qr-stage">
      <video id="qrVideo" playsinline autoplay muted></video>
      <div class="qr-reticle" aria-hidden="true"></div>
    </div>
    <div class="qr-modal-hint" id="qrModalStatus">%s</div>
  </div>
</div>`,
		c.scannerTitle,
		c.scannerTitle,
		c.scannerClose,
		c.scannerHint,
	)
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
    --qr-cta-bg: #18181b;
    --qr-cta-hover: #27272a;
    --qr-cta-fg: #ffffff;
    --qr-cta-sub: rgba(255, 255, 255, 0.72);
    --qr-cta-well: rgba(255, 255, 255, 0.12);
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
      --qr-cta-bg: #f4f4f5;
      --qr-cta-hover: #ffffff;
      --qr-cta-fg: #0f172a;
      --qr-cta-sub: rgba(15, 23, 42, 0.68);
      --qr-cta-well: rgba(15, 23, 42, 0.09);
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
    --qr-cta-bg: #f4f4f5;
    --qr-cta-hover: #ffffff;
    --qr-cta-fg: #0f172a;
    --qr-cta-sub: rgba(15, 23, 42, 0.68);
    --qr-cta-well: rgba(15, 23, 42, 0.09);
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
    min-height: 100dvh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: calc(16px + env(safe-area-inset-top, 0px)) 16px calc(16px + env(safe-area-inset-bottom, 0px));
    background: var(--bg);
    color: var(--fg);
    font-family: var(--agy-font-sans);
    -webkit-font-smoothing: antialiased;
  }
  .card {
    width: min(420px, 100%);
    background: var(--card);
    border: 1px solid var(--line);
    border-radius: var(--agy-radius-panel, 21px);
    box-shadow: var(--card-shadow);
    padding: 24px;
    position: relative;
  }
  .card-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin: 0 0 20px;
  }
  .brand-mark {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    font-size: 15px;
    font-weight: 600;
    letter-spacing: -0.02em;
    color: var(--fg);
    white-space: nowrap;
    flex-shrink: 0;
  }
  .brand-badge {
    width: 32px;
    height: 32px;
    border-radius: var(--agy-radius-micro, 8px);
    border: 1px solid var(--line);
    background: #ffffff;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
  .brand-badge img { width: 20px; height: 20px; display: block; }
  .lang-select { position: relative; flex-shrink: 0; }
  .lang-trigger {
    appearance: none;
    -webkit-appearance: none;
    height: 34px;
    padding: 0 11px;
    border-radius: var(--agy-radius-field, 18px);
    border: 1px solid var(--line);
    background: var(--field-bg);
    color: var(--fg);
    font-family: inherit;
    font-size: 13px;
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
    min-height: 34px;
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
  h1 { font-size: 21px; font-weight: 600; letter-spacing: -0.025em; margin: 0 0 6px; color: var(--fg); line-height: 1.3; }
  p, .subtitle { margin: 0 0 18px; font-size: 13.5px; line-height: 1.55; color: var(--sub); }
  .qr-actions {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .qr-hero-btn {
    appearance: none;
    -webkit-appearance: none;
    width: 100%;
    min-height: 62px;
    padding: 12px 14px;
    border: 0;
    border-radius: var(--agy-radius-card, 19px);
    background: var(--qr-cta-bg);
    color: var(--qr-cta-fg);
    font-family: inherit;
    text-align: left;
    display: flex;
    align-items: center;
    gap: 12px;
    cursor: pointer;
    transition: background-color 150ms cubic-bezier(0.16, 1, 0.3, 1), transform 120ms cubic-bezier(0.16, 1, 0.3, 1);
  }
  .qr-hero-btn:hover { background: var(--qr-cta-hover); }
  .qr-hero-btn:active { transform: scale(0.99); }
  .qr-hero-btn:focus-visible { outline: none; box-shadow: 0 0 0 3px var(--ring); }
  .qr-hero-icon {
    width: 38px;
    height: 38px;
    border-radius: var(--agy-radius-micro, 8px);
    background: var(--qr-cta-well);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
  .qr-hero-copy {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    flex: 1 1 auto;
  }
  .qr-hero-title {
    font-size: 15px;
    font-weight: 600;
    line-height: 1.25;
    letter-spacing: -0.01em;
  }
  .qr-hero-sub {
    font-size: 12.5px;
    line-height: 1.3;
    color: var(--qr-cta-sub);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .qr-hero-arrow { flex-shrink: 0; opacity: 0.72; }
  .qr-photo-btn {
    appearance: none;
    -webkit-appearance: none;
    width: 100%;
    height: 44px;
    padding: 0 14px;
    border: 1px solid var(--line-strong);
    border-radius: var(--agy-radius-field, 18px);
    background: var(--card);
    color: var(--fg);
    font-family: inherit;
    font-size: 14px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    cursor: pointer;
    transition: background-color 140ms ease, border-color 140ms ease, transform 120ms ease;
  }
  .qr-photo-btn:hover { background: var(--hover-bg); border-color: var(--line-strong); }
  .qr-photo-btn:active { transform: scale(0.99); }
  .qr-photo-btn:focus-visible { outline: none; border-color: var(--accent); box-shadow: 0 0 0 3px var(--ring); }
  .divider {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 18px 0 16px;
    color: var(--muted);
    font-size: 12.5px;
  }
  .divider::before,
  .divider::after {
    content: "";
    flex: 1 1 auto;
    height: 1px;
    background: var(--line);
  }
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
  .input-wrap {
    position: relative;
    display: flex;
    align-items: center;
  }
  input#code {
    width: 100%;
    height: 46px;
    padding: 0 64px 0 14px;
    font-size: 14.5px;
    border: 1px solid var(--line-strong);
    border-radius: var(--agy-radius-field, 18px);
    background: var(--field-bg);
    color: var(--fg);
    font-family: var(--agy-font-mono);
    transition: border-color 150ms ease, box-shadow 150ms ease, background-color 150ms ease;
  }
  input#code::placeholder { color: var(--muted); font-family: var(--agy-font-sans); font-size: 13.5px; }
  input#code:focus {
    outline: none;
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--ring);
  }
  .paste-btn {
    position: absolute;
    right: 6px;
    height: 32px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--agy-radius-micro, 8px);
    background: transparent;
    color: var(--accent);
    font-family: inherit;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    transition: background-color 130ms ease;
  }
  .paste-btn:hover { background: var(--hover-bg); }
  button.primary {
    width: 100%;
    height: 46px;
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
  .card-footer {
    margin-top: 18px;
    padding-top: 14px;
    border-top: 1px solid var(--line);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .hint { margin: 0; font-size: 12.5px; line-height: 1.45; color: var(--muted); flex: 1 1 auto; }
  .hosts-btn {
    appearance: none;
    -webkit-appearance: none;
    border: 0;
    padding: 6px 8px;
    margin: -6px -8px -6px 0;
    border-radius: var(--agy-radius-micro, 8px);
    background: transparent;
    color: var(--sub);
    font-family: inherit;
    font-size: 12.5px;
    font-weight: 500;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    cursor: pointer;
    white-space: nowrap;
    flex-shrink: 0;
    transition: background-color 130ms ease, color 130ms ease;
  }
  .hosts-btn:hover { background: var(--hover-bg); color: var(--fg); }
  .is-native-only { display: none; }
  html.is-native-app .is-native-only { display: inline-flex; }
  code {
    font-family: var(--agy-font-mono);
    font-size: 0.92em;
    padding: 1px 5px;
    border-radius: var(--agy-radius-micro, 8px);
    background: var(--field-bg);
    border: 1px solid var(--line);
    color: var(--fg);
  }
  .qr-modal {
    position: fixed;
    inset: 0;
    z-index: 80;
    background: rgba(9, 10, 14, 0.72);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 20px;
  }
  .qr-modal-sheet {
    width: min(380px, 100%);
    background: var(--card);
    border: 1px solid var(--line-strong);
    border-radius: var(--agy-radius-panel, 21px);
    padding: 18px;
    box-shadow: var(--pop-shadow);
  }
  .qr-modal-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 12px;
  }
  .qr-modal-title { font-size: 15px; font-weight: 600; color: var(--fg); }
  .qr-modal-close {
    appearance: none;
    border: 1px solid var(--line);
    background: var(--field-bg);
    color: var(--fg);
    height: 30px;
    padding: 0 12px;
    border-radius: var(--agy-radius-micro, 8px);
    font-family: inherit;
    font-size: 12.5px;
    font-weight: 500;
    cursor: pointer;
  }
  .qr-stage {
    position: relative;
    width: 100%;
    aspect-ratio: 1 / 1;
    border-radius: var(--agy-radius-card, 16px);
    overflow: hidden;
    background: #090a0e;
  }
  .qr-stage video {
    width: 100%;
    height: 100%;
    object-fit: cover;
    display: block;
  }
  .qr-reticle {
    position: absolute;
    inset: 16%;
    border: 2px solid rgba(255, 255, 255, 0.85);
    border-radius: 16px;
    box-shadow: 0 0 0 999px rgba(0, 0, 0, 0.32);
    pointer-events: none;
  }
  .qr-modal-hint {
    margin-top: 12px;
    font-size: 12.5px;
    color: var(--sub);
    text-align: center;
  }
  .toast-container {
    position: fixed;
    top: calc(16px + env(safe-area-inset-top, 0px));
    left: 50%;
    transform: translateX(-50%);
    z-index: 9500;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    width: min(440px, calc(100vw - 24px));
    pointer-events: none;
  }
  .toast {
    pointer-events: auto;
    cursor: pointer;
    max-width: 100%;
    padding: 10px 16px;
    border-radius: var(--agy-radius-field, 14px);
    font-size: 13.5px;
    font-weight: 500;
    line-height: 1.4;
    text-align: center;
    word-break: break-word;
    box-shadow: 0 12px 28px -8px rgba(9, 10, 14, 0.28);
    opacity: 1;
    transform: translateY(0);
    transition: opacity 180ms cubic-bezier(0.16, 1, 0.3, 1), transform 180ms cubic-bezier(0.16, 1, 0.3, 1);
  }
  .toast-success {
    background: #15803d;
    color: #ffffff;
    border: 1px solid rgba(255, 255, 255, 0.16);
  }
  .toast-error {
    background: #dc2626;
    color: #ffffff;
    border: 1px solid rgba(255, 255, 255, 0.18);
  }
  .toast.is-leaving {
    opacity: 0;
    transform: translateY(-8px);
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

func desktopPairingToastHelperJS() string {
	return `  function showToast(msg, isError) {
    if (!msg) return null;
    var errFlag = isError === true || isError === "error";
    var box = document.getElementById("toast-container");
    if (window.AgyToast && typeof window.AgyToast.show === "function") {
      return window.AgyToast.show(box, msg, errFlag, {
        baseClass: "toast",
        successClass: "toast-success",
        errorClass: "toast-error",
        leavingClass: "is-leaving"
      });
    }
    if (!box) return null;
    var item = document.createElement("div");
    item.className = "toast " + (errFlag ? "toast-error" : "toast-success");
    item.setAttribute("role", errFlag ? "alert" : "status");
    item.textContent = String(msg);
    var dismissed = false;
    var timerId = null;
    var dismiss = function () {
      if (dismissed) return;
      dismissed = true;
      if (timerId !== null) { clearTimeout(timerId); timerId = null; }
      if (item.classList) item.classList.add("is-leaving");
      setTimeout(function () {
        if (typeof item.remove === "function") item.remove();
      }, 180);
    };
    item.addEventListener("click", dismiss);
    box.appendChild(item);
    timerId = setTimeout(dismiss, 3000);
    return { element: item, dismiss: dismiss };
  }`
}

func desktopPairingQRAndControlsJS(c desktopPairingCopy, formVar string) string {
	return fmt.Sprintf(`  (function initPairingQRAndControls() {
    var scanBtn = document.getElementById("scanQrBtn");
    var pickBtn = document.getElementById("pickQrImgBtn");
    var fileInput = document.getElementById("qrFileInput");
    var pasteBtn = document.getElementById("pasteBtn");
    var hostsBtn = document.getElementById("switchHostsBtn");
    var modal = document.getElementById("qrModal");
    var modalClose = document.getElementById("qrModalClose");
    var video = document.getElementById("qrVideo");
    var modalStatus = document.getElementById("qrModalStatus");

    var errCamera = %q;
    var errUnsupported = %q;
    var errNotFound = %q;

    function syncNativeClass() {
      if (window.__AGY_NATIVE_APP__ || (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) || window.AgyNative) {
        document.documentElement.classList.add("is-native-app");
      }
    }
    syncNativeClass();
    setTimeout(syncNativeClass, 250);
    setTimeout(syncNativeClass, 800);

    function submitWithRaw(raw) {
      var val = String(raw || "").trim();
      if (!val) return;
      if (!matchesPairingOrigin(val)) {
        if (typeof showToast === "function") showToast(errNotFound, true);
        return;
      }
      input.value = val;
      err.textContent = "";
      var f = %s;
      if (f && typeof f.requestSubmit === "function") {
        f.requestSubmit(btn);
      } else if (btn) {
        btn.click();
      }
    }

    // A complete pairing URI is scoped to its own endpoint. Never strip the
    // code from another gateway and submit it against this document.
    function matchesPairingOrigin(raw) {
      if (!/^(agy|multigravity|antigravity|https?):\/\//i.test(raw)) return true;
      try {
        var page = new URL(window.location.href);
        var link = new URL(raw);
        var q = link.searchParams;
        var ids = [window.__MGY_GATEWAY_ID__];
        [q, page.searchParams].forEach(function (params) {
          ["gw", "gateway_id", "gatewayId"].forEach(function (key) {
            ids = ids.concat(params.getAll(key));
          });
        });
        if (new Set(ids.filter(Boolean)).size > 1) return false;
        if (/^https?:$/.test(link.protocol)) return link.origin === page.origin;
        if (link.hostname !== "pair") return false;
        var host = (q.get("host") || q.get("public") || q.get("lan") || q.get("relay") || q.get("ddns") || "").trim();
        if (/^[a-f0-9:]+$/i.test(host) && host.split(":").length > 2) host = "[" + host + "]";
        if (!host) return false;
        var scheme = /^https?:\/\//i.test(host);
        var ssl = q.get("ssl") || q.get("tls") || q.get("https");
        var port = q.get("port");
        var target = new URL(scheme ? host : "https://" + host);
        var local = /^(?:localhost|127\.|10\.|192\.168\.|172\.(?:1[6-9]|2[0-9]|3[01])\.|100\.(?:6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.)/.test(target.hostname)
          && (target.hostname === "localhost" || /^\d+\.\d+\.\d+\.\d+$/.test(target.hostname));
        local = local || /\.(local|lan|home\.arpa)$/.test(target.hostname) || /^\[(?:::1|f[cd]|fe[89ab])/i.test(target.hostname);
        if (!scheme) {
          var useTLS = ssl !== null ? /^(1|true|yes)$/i.test(ssl) : (port ? port === "443" : !local);
          target.protocol = useTLS ? "https:" : "http:";
          if (!useTLS && !target.port && !port && local) port = "58900";
        }
        if (port) {
          if (!/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535) return false;
          var inline = host.replace(/^https?:\/\//i, "").split("/")[0].match(/:(\d+)$/);
          if (inline && Number(inline[1]) !== Number(port)) return false;
          target.port = port;
        }
        return target.origin === page.origin;
      } catch (_) { return false; }
    }
    window.__agyPairingTargetMatches = matchesPairingOrigin;
    window.__agyReceiveQRCode = function (raw) {
      stopWebScanner();
      submitWithRaw(raw);
    };
    window.__agyReceiveQRError = function (msg) {
      stopWebScanner();
      err.textContent = "";
      showToast(String(msg || errNotFound), true);
    };

    var activeStream = null;
    var scanTimer = 0;

    function stopWebScanner() {
      if (scanTimer) { clearTimeout(scanTimer); scanTimer = 0; }
      if (activeStream) {
        try { activeStream.getTracks().forEach(function (t) { t.stop(); }); } catch (_) {}
        activeStream = null;
      }
      if (video) {
        try { video.srcObject = null; } catch (_) {}
      }
      if (modal) modal.classList.add("hidden");
    }

    async function openWebScanner() {
      if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
        err.textContent = "";
        showToast(errCamera, true);
        return;
      }
      if (typeof window.BarcodeDetector !== "function") {
        err.textContent = "";
        showToast(errUnsupported, true);
        return;
      }
      err.textContent = "";
      try {
        var detector = new window.BarcodeDetector({ formats: ["qr_code"] });
        activeStream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: { ideal: "environment" } },
          audio: false
        });
        video.srcObject = activeStream;
        modal.classList.remove("hidden");
        await video.play();

        var tick = async function () {
          if (!activeStream) return;
          try {
            if (video.readyState >= 2) {
              var codes = await detector.detect(video);
              if (codes && codes.length > 0 && codes[0].rawValue) {
                stopWebScanner();
                submitWithRaw(codes[0].rawValue);
                return;
              }
            }
          } catch (_) {}
          scanTimer = setTimeout(tick, 180);
        };
        scanTimer = setTimeout(tick, 220);
      } catch (_) {
        stopWebScanner();
        err.textContent = "";
        showToast(errCamera, true);
      }
    }

    if (scanBtn) {
      scanBtn.addEventListener("click", function () {
        err.textContent = "";
        if (typeof window.__AGY_NATIVE_SCAN_QR__ === "function") {
          window.__AGY_NATIVE_SCAN_QR__();
          return;
        }
        if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) {
          window.webkit.messageHandlers.agyNative.postMessage({ type: "scanQR" });
          return;
        }
        if (window.AgyNative && typeof window.AgyNative.openQrScanner === "function") {
          window.AgyNative.openQrScanner();
          return;
        }
        openWebScanner();
      });
    }

    if (pickBtn) {
      pickBtn.addEventListener("click", function () {
        err.textContent = "";
        if (typeof window.__AGY_NATIVE_PICK_QR_PHOTO__ === "function") {
          window.__AGY_NATIVE_PICK_QR_PHOTO__();
          return;
        }
        if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) {
          window.webkit.messageHandlers.agyNative.postMessage({ type: "pickQRPhoto" });
          return;
        }
        if (window.AgyNative && typeof window.AgyNative.openQrPhotoPicker === "function") {
          window.AgyNative.openQrPhotoPicker();
          return;
        }
        if (fileInput) {
          fileInput.value = "";
          fileInput.click();
        }
      });
    }

    if (fileInput) {
      fileInput.addEventListener("change", async function () {
        var file = fileInput.files && fileInput.files[0];
        if (!file) return;
        if (typeof window.BarcodeDetector !== "function") {
          err.textContent = "";
          showToast(errUnsupported, true);
          return;
        }
        try {
          var bitmap = await createImageBitmap(file);
          var detector = new window.BarcodeDetector({ formats: ["qr_code"] });
          var codes = await detector.detect(bitmap);
          if (bitmap && typeof bitmap.close === "function") bitmap.close();
          if (codes && codes.length > 0 && codes[0].rawValue) {
            submitWithRaw(codes[0].rawValue);
          } else {
            err.textContent = "";
            showToast(errNotFound, true);
          }
        } catch (_) {
          err.textContent = "";
          showToast(errNotFound, true);
        }
      });
    }

    if (pasteBtn) {
      pasteBtn.addEventListener("click", async function () {
        err.textContent = "";
        try {
          if (navigator.clipboard && navigator.clipboard.readText) {
            var txt = (await navigator.clipboard.readText() || "").trim();
            if (txt) {
              input.value = txt;
              input.focus();
              return;
            }
          }
        } catch (_) {}
        input.focus();
      });
    }

    if (hostsBtn) {
      hostsBtn.addEventListener("click", function () {
        if (typeof window.__AGY_NATIVE_OPEN_HOSTS__ === "function") {
          window.__AGY_NATIVE_OPEN_HOSTS__();
        } else if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.agyNative) {
          window.webkit.messageHandlers.agyNative.postMessage({ type: "openHosts" });
        } else if (window.AgyNative && typeof window.AgyNative.openHostManager === "function") {
          window.AgyNative.openHostManager();
        }
      });
    }

    if (modalClose) modalClose.addEventListener("click", stopWebScanner);
    if (modal) {
      modal.addEventListener("click", function (ev) {
        if (ev.target === modal) stopWebScanner();
      });
    }
    document.addEventListener("keydown", function (ev) {
      if (ev.key === "Escape" && modal && !modal.classList.contains("hidden")) {
        stopWebScanner();
      }
    });
    if (modalStatus) { /* keep reference clean */ }
  })();`, c.errCameraDenied, c.errQrUnsupported, c.errQrNotFound, formVar)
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
<script src="/js/toast.js"></script>
<style>%s
</style>
</head>
<body>
<div id="toast-container" class="toast-container" aria-live="polite"></div>
<form class="card" id="f" autocomplete="off">
  <div class="card-top">
    <div class="brand-mark"><span class="brand-badge" aria-hidden="true"><img src="/icons/icon.svg?v=6" alt="" /></span><span>AnGe-Gravity</span></div>
    %s
  </div>
%s
</form>
%s
<script>
(function () {
%s
%s
  var form = document.getElementById("f");
  var input = document.getElementById("code"), err = document.getElementById("err"), btn = document.getElementById("btn");
  var qs = new URLSearchParams(location.search);
  var pre = qs.get("pair_code") || qs.get("code");
  if (pre) {
    input.value = pre;
    qs.delete("pair_code");
    qs.delete("code");
    var cleanQs = qs.toString();
    history.replaceState({}, "", location.pathname + (cleanQs ? "?" + cleanQs : "") + location.hash);
  }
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
    if (window.__agyPairingTargetMatches && !window.__agyPairingTargetMatches(raw)) return "";
    if (/^(agy|multigravity|antigravity|https?):\/\//i.test(raw)) {
      var m = raw.match(/[?&](?:pair_code|code)=([A-Za-z0-9_-]+)/i);
      if (m) return m[1];
    }
    return raw;
  }
  form.addEventListener("submit", function (e) {
    e.preventDefault();
    err.textContent = "";
    var code = parse(input.value);
    if (!code) { showToast(%q, true); return; }
    btn.disabled = true;
    fetch("/api/v1/auth/pair", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ pairing_code: code, device_name: "Web Browser (Desktop)", platform: "web", device_key: deviceKey() })
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) {
        if (!r.ok) throw new Error(d.error || (%q + r.status + ")"));
        try { localStorage.setItem("agy_device_id", d.device_id || ""); } catch (_) {}
        var pth = location.pathname;
        var dest = (pth === "/desktop" || pth === "/desktop/" || pth === "/chatgpt" || pth === "/chatgpt/") ? pth : "/";
        location.replace(dest + (location.search || "") + (location.hash || ""));
      });
    }).catch(function (ex) {
      err.textContent = "";
      showToast((ex && ex.message) || %q, true);
      btn.disabled = false;
    });
  });
%s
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
		desktopPairingFormBodyHTML(c),
		desktopPairingScannerModalHTML(c),
		desktopPairingLangDropdownJS(curLang, selPref),
		desktopPairingToastHelperJS(),
		c.errEmpty,
		c.errHttpPrefix,
		c.errExpired,
		desktopPairingQRAndControlsJS(c, "form"),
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

// A fresh scan must reach the pairing form even when the WebView still has
// a valid session. Only the pairing response verifies the native profile.
func hasExplicitPairingCode(r *http.Request) bool {
	query := r.URL.Query()
	return strings.TrimSpace(query.Get("pair_code")) != "" || strings.TrimSpace(query.Get("code")) != ""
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
<script>window.__MGY_FORCE_E2EE__ = true;</script>
<script src="/js/e2ee.js?v=4"></script>
<script src="/js/toast.js"></script>
<style>%s
</style>
</head>
<body>
<div id="toast-container" class="toast-container" aria-live="polite"></div>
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
%s
  </form>
</div>
%s
<script>
(function () {
%s
%s

  var bootView = document.getElementById("bootView");
  var bootSpin = document.getElementById("bootSpin");
  var bootErr = document.getElementById("bootErr");
  var bootActions = document.getElementById("bootActions");
  var pairForm = document.getElementById("pairForm");
  var input = document.getElementById("code"), err = document.getElementById("err"), btn = document.getElementById("btn");

  var qs = new URLSearchParams(location.search);
  var pre = qs.get("pair_code") || qs.get("code");
  if (pre) {
    input.value = pre;
    qs.delete("pair_code");
    qs.delete("code");
    var cleanQs = qs.toString();
    history.replaceState({}, "", location.pathname + (cleanQs ? "?" + cleanQs : "") + location.hash);
  }

  function showPair(msg) {
    bootView.classList.add("hidden");
    pairForm.classList.remove("hidden");
    err.textContent = "";
    if (msg) showToast(msg, true);
    btn.disabled = false;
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
    if (window.__agyPairingTargetMatches && !window.__agyPairingTargetMatches(raw)) return "";
    if (/^(agy|multigravity|antigravity|https?):\/\//i.test(raw)) {
      var m = raw.match(/[?&](?:pair_code|code)=([A-Za-z0-9_-]+)/i);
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

  function resolveWorkbenchEntryTarget() {
    var p = String(location.pathname || "/");
    var search = String(location.search || "");
    if (p === "/chatgpt" || p === "/chatgpt/") return "/chatgpt" + search;
    if (p === "/desktop" || p === "/desktop/") return "/desktop" + search;
    return "/" + search;
  }

  function sanitizeLocalRedirectTarget(loc) {
    var s = String(loc || "").trim();
    if (!s) return "";
    if (s.charAt(0) === "/" && s.indexOf("//") !== 0) return s;
    try {
      var u = new URL(s, location.origin);
      if (u.origin === location.origin && u.pathname.charAt(0) === "/" && u.pathname.indexOf("//") !== 0) {
        return u.pathname + (u.search || "") + (u.hash || "");
      }
    } catch (_) {}
    return "";
  }

  function mergePreservedWorkbenchQuery(nextTarget, prevTarget) {
    try {
      var nextUrl = new URL(nextTarget, location.origin);
      var prevUrl = new URL(prevTarget, location.origin);
      ["thread", "cascade", "node", "mgy_node", "gw"].forEach(function (k) {
        if (!nextUrl.searchParams.has(k) && prevUrl.searchParams.has(k)) {
          nextUrl.searchParams.set(k, prevUrl.searchParams.get(k));
        }
      });
      return nextUrl.pathname + (nextUrl.search || "") + (nextUrl.hash || "");
    } catch (_) {
      return nextTarget;
    }
  }

  async function loadDesktopWorkbench() {
    showBoot();
    await ensureSWReady();
    try {
      var target = resolveWorkbenchEntryTarget();
      var finalTarget = target;
      var r = null;
      for (var hop = 0; hop <= 3; hop++) {
        r = await window.fetch(finalTarget, {
          headers: { "Accept": "text/html" },
          redirect: "manual"
        });
        if (r.status === 301 || r.status === 302 || r.status === 303 || r.status === 307 || r.status === 308) {
          if (hop === 3) {
            throw new Error("Too many workbench redirects");
          }
          var loc = r.headers && r.headers.get ? r.headers.get("Location") : "";
          var nextTarget = sanitizeLocalRedirectTarget(loc);
          if (!nextTarget) {
            throw new Error("Invalid workbench redirect target");
          }
          finalTarget = mergePreservedWorkbenchQuery(nextTarget, finalTarget);
          continue;
        }
        break;
      }
      var hdrFinal = r && r.headers && r.headers.get ? sanitizeLocalRedirectTarget(r.headers.get("X-Mgy-Final-Url")) : "";
      if (hdrFinal) {
        finalTarget = mergePreservedWorkbenchQuery(hdrFinal, finalTarget);
      }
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
      window.__MGY_ENTRY_SEARCH__ = (function () {
        var qIdx = finalTarget.indexOf("?");
        if (qIdx === -1) return "";
        var hIdx = finalTarget.indexOf("#", qIdx);
        return hIdx === -1 ? finalTarget.slice(qIdx) : finalTarget.slice(qIdx, hIdx);
      })();
      try {
        var curFull = String(location.pathname || "/") + String(location.search || "") + String(location.hash || "");
        if (finalTarget && finalTarget !== curFull) {
          history.replaceState(history.state, "", finalTarget);
        }
      } catch (_) {}
      document.open();
      document.write(html);
      document.close();
    } catch (ex) {
      bootSpin.classList.add("hidden");
      bootErr.textContent = "";
      showToast((ex && ex.message) ? ex.message : "Failed to load workbench", true);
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
    err.textContent = "";
    var code = parse(input.value);
    if (!code) { showToast(%q, true); return; }
    btn.disabled = true;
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
      err.textContent = "";
      showToast((ex && ex.message) || %q, true);
      btn.disabled = false;
    });
  });

%s

  if (window.__MGY_E2EE__ && window.__MGY_E2EE__.isPortalRedirecting && window.__MGY_E2EE__.isPortalRedirecting()) {
    showBoot();
  } else if (!pre && window.__MGY_E2EE__ && window.__MGY_E2EE__.getCreds && window.__MGY_E2EE__.getCreds()) {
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
		desktopPairingFormBodyHTML(c),
		desktopPairingScannerModalHTML(c),
		desktopPairingLangDropdownJS(curLang, selPref),
		desktopPairingToastHelperJS(),
		c.errEmpty,
		c.errHttpPrefix,
		c.errExpired,
		desktopPairingQRAndControlsJS(c, "pairForm"),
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
