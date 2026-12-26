package auth

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"

	"github.com/skip2/go-qrcode"
)

const (
	// DefaultPairingQRPNGSize is the default pixel width/height for exported pairing QR PNG images.
	DefaultPairingQRPNGSize = 512
)

// EncodePairingQRCodePNG renders uri as a crisp high-contrast PNG QR code with a standard
// 4-module white quiet zone. It performs 100% local generation with zero network calls.
func EncodePairingQRCodePNG(uri string, size int) ([]byte, error) {
	cleanURI := strings.TrimSpace(uri)
	if cleanURI == "" {
		return nil, fmt.Errorf("pairing URI is empty")
	}
	if size <= 0 {
		size = DefaultPairingQRPNGSize
	}
	qr, err := qrcode.New(cleanURI, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	qr.DisableBorder = false
	return qr.PNG(size)
}

// RenderPairingQRCodeSVG renders uri as a compact, resolution-independent vector SVG QR code
// with a guaranteed pure-white background and standard 4-module quiet zone.
func RenderPairingQRCodeSVG(uri string) (string, error) {
	cleanURI := strings.TrimSpace(uri)
	if cleanURI == "" {
		return "", fmt.Errorf("pairing URI is empty")
	}
	qr, err := qrcode.New(cleanURI, qrcode.Medium)
	if err != nil {
		return "", err
	}
	qr.DisableBorder = false
	bits := qr.Bitmap()
	n := len(bits)
	if n == 0 {
		return "", fmt.Errorf("empty QR bitmap")
	}

	var path strings.Builder
	for y, row := range bits {
		for x := 0; x < len(row); {
			if !row[x] {
				x++
				continue
			}
			runStart := x
			for x < len(row) && row[x] {
				x++
			}
			runLen := x - runStart
			fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", runStart, y, runLen, runLen)
		}
	}

	var svg strings.Builder
	fmt.Fprintf(&svg,
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="100%%" height="100%%" role="img" aria-label="AnGe-Gravity Pairing QR Code" shape-rendering="crispEdges">`,
		n, n,
	)
	fmt.Fprintf(&svg, `<rect width="%d" height="%d" fill="#ffffff"/>`, n, n)
	fmt.Fprintf(&svg, `<path fill="#000000" d="%s"/>`, path.String())
	svg.WriteString(`</svg>`)
	return svg.String(), nil
}

// WebURLFromPairingURI extracts the browser-accessible HTTP/HTTPS URL encoded in a pairing URI.
func WebURLFromPairingURI(uri string) string {
	u, err := url.Parse(strings.TrimSpace(uri))
	if err != nil {
		return ""
	}
	q := u.Query()
	host := strings.TrimSpace(q.Get("host"))
	if host == "" {
		return ""
	}
	port := strings.TrimSpace(q.Get("port"))
	ssl := q.Get("ssl") == "1" || (q.Get("ssl") == "" && (port == "443" || port == ""))
	scheme := "http"
	if ssl {
		scheme = "https"
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if port != "" && !(ssl && port == "443") && !(!ssl && port == "80") {
		return fmt.Sprintf("%s://%s:%s", scheme, host, port)
	}
	return fmt.Sprintf("%s://%s", scheme, host)
}

type pairingCardCopy struct {
	htmlLang      string
	pageTitle     string
	badge         string
	heading       string
	subtitle      string
	codeLabel     string
	copyBtn       string
	copiedBtn     string
	copyFail      string
	portalLabel   string
	expiresPrefix string
	expiredBadge  string
	expiredTitle  string
	expiredHint   string
	footer        string
}

func pairingCardCopyFor(lang string) pairingCardCopy {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return pairingCardCopy{
			htmlLang:      "zh-CN",
			pageTitle:     "AnGe-Gravity · 扫码配对",
			badge:         "本地生成 · 零外发",
			heading:       "扫码连接 AnGe-Gravity",
			subtitle:      "打开手机端 AnGe-Gravity App 扫描下方高清二维码，或点击按钮复制配对链接后在 App 中选择「粘贴配对链接」。",
			codeLabel:     "配对码",
			copyBtn:       "复制配对链接",
			copiedBtn:     "已复制配对链接",
			copyFail:      "自动复制失败，请手动复制下方链接",
			portalLabel:   "浏览器访问地址（PC / 手机浏览器直达）",
			expiresPrefix: "剩余有效期 ",
			expiredBadge:  "已过期",
			expiredTitle:  "配对二维码已过期",
			expiredHint:   "请重新运行 aggy pair -open 获取新的二维码",
			footer:        "此页面由本机 aggy CLI 离线生成，配对码一次性使用，5 分钟后自动失效。",
		}
	case i18n.LangZhHant:
		return pairingCardCopy{
			htmlLang:      "zh-Hant",
			pageTitle:     "AnGe-Gravity · 掃碼配對",
			badge:         "本機產生 · 零外送",
			heading:       "掃碼連線 AnGe-Gravity",
			subtitle:      "開啟手機端 AnGe-Gravity App 掃描下方高解析度 QR Code，或點擊按鈕複製配對連結後在 App 中選擇「貼上配對連結」。",
			codeLabel:     "配對碼",
			copyBtn:       "複製配對連結",
			copiedBtn:     "已複製配對連結",
			copyFail:      "自動複製失敗，請手動複製下方連結",
			portalLabel:   "瀏覽器存取位址（PC / 手機瀏覽器直達）",
			expiresPrefix: "剩餘有效期 ",
			expiredBadge:  "已過期",
			expiredTitle:  "配對 QR Code 已過期",
			expiredHint:   "請重新執行 aggy pair -open 取得新的 QR Code",
			footer:        "此頁面由本機 aggy CLI 離線產生，配對碼僅限單次使用，5 分鐘後自動失效。",
		}
	case i18n.LangJa:
		return pairingCardCopy{
			htmlLang:      "ja",
			pageTitle:     "AnGe-Gravity · QR ペアリング",
			badge:         "ローカル生成・外部送信なし",
			heading:       "AnGe-Gravity とペアリング",
			subtitle:      "スマホの AnGe-Gravity アプリで下の高精細 QR コードをスキャンするか、ペアリングリンクをコピーしてアプリに貼り付けてください。",
			codeLabel:     "ペアリングコード",
			copyBtn:       "ペアリングリンクをコピー",
			copiedBtn:     "リンクをコピーしました",
			copyFail:      "コピーに失敗しました。下のリンクを手動でコピーしてください",
			portalLabel:   "ブラウザアクセス URL（PC / スマホブラウザ直通）",
			expiresPrefix: "有効期限 残り ",
			expiredBadge:  "期限切れ",
			expiredTitle:  "QR コードの有効期限が切れました",
			expiredHint:   "aggy pair -open を再実行して新しい QR コードを発行してください",
			footer:        "このページはローカルの aggy CLI でオフライン生成されました。コードは 1 回限り・5 分間有効です。",
		}
	case i18n.LangTr:
		return pairingCardCopy{
			htmlLang:      "tr",
			pageTitle:     "AnGe-Gravity · Mobil Eşleştirme",
			badge:         "%100 Yerel · Çevrimdışı Üretildi",
			heading:       "AnGe-Gravity ile Eşleştir",
			subtitle:      "AnGe-Gravity mobil uygulamasıyla aşağıdaki yüksek çözünürlüklü QR kodu tarayın veya eşleştirme bağlantısını kopyalayıp uygulamada \"Eşleştirme bağlantısını yapıştır\" seçeneğine dokunun.",
			codeLabel:     "Eşleştirme Kodu",
			copyBtn:       "Eşleştirme Bağlantısını Kopyala",
			copiedBtn:     "Eşleştirme Bağlantısı Kopyalandı",
			copyFail:      "Kopyalama başarısız — lütfen aşağıdaki URI'yi elle kopyalayın",
			portalLabel:   "Tarayıcı Erişim URL'si (PC / Mobil)",
			expiresPrefix: "Kalan süre: ",
			expiredBadge:  "Süresi Doldu",
			expiredTitle:  "Eşleştirme QR Kodunun Süresi Doldu",
			expiredHint:   "Yeni bir QR kod oluşturmak için aggy pair -open komutunu tekrar çalıştırın",
			footer:        "Yerel aggy CLI tarafından çevrimdışı oluşturuldu. Tek kullanımlık eşleştirme kodu 5 dakika geçerlidir.",
		}
	default:
		return pairingCardCopy{
			htmlLang:      "en",
			pageTitle:     "AnGe-Gravity · Mobile Pairing",
			badge:         "100% Local · Offline Generated",
			heading:       "Scan to Pair AnGe-Gravity",
			subtitle:      "Scan the crisp QR code below with the AnGe-Gravity mobile app, or copy the pairing URI and tap \"Paste pairing link\" in the app.",
			codeLabel:     "Pairing Code",
			copyBtn:       "Copy Pairing Link",
			copiedBtn:     "Pairing Link Copied",
			copyFail:      "Copy failed — please copy the URI below manually",
			portalLabel:   "Dedicated Web URL (PC / Mobile Browser)",
			expiresPrefix: "Expires in ",
			expiredBadge:  "Expired",
			expiredTitle:  "Pairing QR Code Expired",
			expiredHint:   "Run aggy pair -open again to generate a fresh QR code",
			footer:        "Generated offline by local aggy CLI. Single-use pairing code valid for 5 minutes.",
		}
	}
}

// RenderPairingCardHTML generates a self-contained offline HTML pairing card containing a
// resolution-independent vector SVG QR code, live expiration countdown, and one-click URI copy.
func RenderPairingCardHTML(code, uri string, expiresAt time.Time) (string, error) {
	svg, err := RenderPairingQRCodeSVG(uri)
	if err != nil {
		return "", err
	}
	if expiresAt.IsZero() {
		expiresAt = time.Now().Add(DefaultPairingTTL)
	}

	c := pairingCardCopyFor(i18n.GetLang())
	portalURL := WebURLFromPairingURI(uri)

	uriJSON, err := json.Marshal(strings.TrimSpace(uri))
	if err != nil {
		return "", err
	}
	copiedJSON, _ := json.Marshal(c.copiedBtn)
	copyJSON, _ := json.Marshal(c.copyBtn)
	copyFailJSON, _ := json.Marshal(c.copyFail)
	expiresPrefixJSON, _ := json.Marshal(c.expiresPrefix)
	expiredBadgeJSON, _ := json.Marshal(c.expiredBadge)

	var codeBlock string
	if trimmedCode := strings.TrimSpace(code); trimmedCode != "" {
		codeBlock = fmt.Sprintf(
			`<div class="meta-row"><span class="meta-label">%s</span><code class="meta-code">%s</code></div>`,
			html.EscapeString(c.codeLabel),
			html.EscapeString(trimmedCode),
		)
	}

	var portalBlock string
	if portalURL != "" {
		escPortal := html.EscapeString(portalURL)
		portalBlock = fmt.Sprintf(
			`<div class="portal-box"><span class="meta-label">%s</span><a class="portal-link" href="%s" target="_blank" rel="noopener noreferrer">%s</a></div>`,
			html.EscapeString(c.portalLabel),
			escPortal,
			escPortal,
		)
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>%s</title>
<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,%%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 512 512'%%3E%%3Cdefs%%3E%%3ClinearGradient id='g' x1='15%%25' y1='95%%25' x2='85%%25' y2='10%%25'%%3E%%3Cstop offset='0%%25' stop-color='%%233386FF'/%%3E%%3Cstop offset='50%%25' stop-color='%%2345CC67'/%%3E%%3Cstop offset='100%%25' stop-color='%%23FB4D3A'/%%3E%%3C/linearGradient%%3E%%3C/defs%%3E%%3Cg fill='url(%%23g)' transform='translate(256 256) scale(1.38) translate(-256 -252)'%%3E%%3Cpath d='M256 98.16C312.43 98.16 330.19 176.54 349 254.91 362.59 321.79 402.3 374.04 416.93 392.85 421.11 399.12 414.84 406.44 404.39 405.39 399.16 405.39 396.03 403.3 392.89 401.21 316.61 349.53 323.93 239.24 256 239.24 188.07 239.24 195.39 349.53 119.11 401.21 115.97 403.3 112.84 405.39 107.61 405.39 97.16 406.44 90.89 399.12 95.07 392.85 109.7 374.04 149.41 321.79 163 254.91 181.81 176.54 199.57 98.16 256 98.16Z'/%%3E%%3Cpath d='M256 275C288 275 300 312 316 348 326 371 342 386 351 394 355 398 351 404 342 404 335 404 329 400 323 394 296 371 286 332 256 332 226 332 216 371 189 394 183 400 177 404 170 404 161 404 157 398 161 394 170 386 186 371 196 348 212 312 224 275 256 275Z'/%%3E%%3C/g%%3E%%3C/svg%%3E" />
<style>
  :root {
    color-scheme: light dark;
    --bg: #f5f6f8;
    --card: #ffffff;
    --fg: #18181b;
    --sub: #64748b;
    --line: #e2e8f0;
    --surface: #f8fafc;
    --accent: #2563eb;
    --accent-hover: #1d4ed8;
    --ok: #16a34a;
    --warn: #d97706;
    --err: #dc2626;
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg: #0f1115;
      --card: #171a21;
      --fg: #f1f5f9;
      --sub: #94a3b8;
      --line: #272c38;
      --surface: #11141a;
      --accent: #3b82f6;
      --accent-hover: #60a5fa;
      --ok: #22c55e;
      --warn: #f59e0b;
      --err: #f87171;
    }
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    min-height: 100vh;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px 16px;
    background: var(--bg);
    color: var(--fg);
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "PingFang TC", "Hiragino Sans", "Microsoft YaHei", sans-serif;
  }
  .card {
    width: min(440px, 100%%);
    background: var(--card);
    border: 1px solid var(--line);
    border-radius: 20px;
    padding: 28px 26px 24px;
    box-shadow: 0 12px 32px rgba(15, 23, 42, 0.08);
    text-align: center;
  }
  .brand-row {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    margin: 4px 0 12px;
  }
  .brand-badge {
    width: 34px;
    height: 34px;
    border-radius: 10px;
    background: var(--surface);
    border: 1px solid var(--line);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }
  .brand-name {
    font-size: 16px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--fg);
  }
  .top-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 14px;
    flex-wrap: wrap;
  }
  .pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    font-weight: 600;
    padding: 4px 10px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--accent) 12%%, transparent);
    color: var(--accent);
  }
  .timer {
    font-variant-numeric: tabular-nums;
    font-size: 12px;
    font-weight: 600;
    padding: 4px 10px;
    border-radius: 999px;
    background: var(--surface);
    border: 1px solid var(--line);
    color: var(--fg);
  }
  .timer.warn { color: var(--warn); border-color: color-mix(in srgb, var(--warn) 40%%, var(--line)); }
  .timer.expired { color: var(--err); border-color: color-mix(in srgb, var(--err) 40%%, var(--line)); }
  h1 { margin: 0 0 8px; font-size: 21px; font-weight: 700; letter-spacing: -0.01em; }
  .subtitle { margin: 0 0 20px; font-size: 13.5px; line-height: 1.55; color: var(--sub); }
  .qr-stage {
    position: relative;
    width: min(304px, 100%%);
    aspect-ratio: 1 / 1;
    margin: 0 auto 18px;
    padding: 14px;
    background: #ffffff;
    border-radius: 16px;
    border: 1px solid #e2e8f0;
    box-shadow: 0 4px 16px rgba(15, 23, 42, 0.06);
  }
  .qr-stage svg { display: block; width: 100%%; height: 100%%; transition: filter 0.25s ease, opacity 0.25s ease; }
  .qr-stage.expired svg { filter: blur(6px); opacity: 0.22; }
  .expired-overlay {
    position: absolute;
    inset: 0;
    display: none;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 20px;
    border-radius: 16px;
    background: rgba(255, 255, 255, 0.88);
    color: #18181b;
  }
  .qr-stage.expired .expired-overlay { display: flex; }
  .expired-overlay strong { font-size: 15px; color: #dc2626; margin-bottom: 6px; }
  .expired-overlay span { font-size: 12.5px; color: #475569; line-height: 1.5; }
  .meta-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding: 10px 12px;
    margin-bottom: 12px;
    border-radius: 10px;
    background: var(--surface);
    border: 1px solid var(--line);
    text-align: left;
  }
  .meta-label { font-size: 12px; color: var(--sub); flex-shrink: 0; }
  .meta-code {
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 12.5px;
    color: var(--fg);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  button.copy-btn {
    width: 100%%;
    padding: 12px 16px;
    border: 0;
    border-radius: 12px;
    background: var(--accent);
    color: #ffffff;
    font-size: 14.5px;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease, transform 0.1s ease;
  }
  button.copy-btn:hover { background: var(--accent-hover); }
  button.copy-btn:active { transform: scale(0.99); }
  button.copy-btn.copied { background: var(--ok); }
  .copy-status { min-height: 18px; margin: 8px 0 0; font-size: 12px; color: var(--sub); }
  .copy-status.err { color: var(--err); }
  .uri-details {
    margin-top: 10px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--surface);
    border: 1px solid var(--line);
    text-align: left;
  }
  .uri-text {
    display: block;
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 11.5px;
    line-height: 1.45;
    color: var(--sub);
    word-break: break-all;
    user-select: all;
  }
  .portal-box {
    margin-top: 12px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--surface);
    border: 1px solid var(--line);
    display: flex;
    flex-direction: column;
    gap: 4px;
    text-align: left;
  }
  .portal-link {
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 12.5px;
    color: var(--accent);
    text-decoration: none;
    word-break: break-all;
  }
  .portal-link:hover { text-decoration: underline; }
  .footer {
    margin: 16px 0 0;
    font-size: 11.5px;
    line-height: 1.5;
    color: var(--sub);
  }
</style>
</head>
<body>
<main class="card">
  <div class="brand-row">
    <span class="brand-badge" aria-hidden="true">
      <svg width="22" height="22" viewBox="0 0 512 512" fill="none" xmlns="http://www.w3.org/2000/svg">
        <defs>
          <linearGradient id="ag-qr-outer" x1="15%%" y1="95%%" x2="85%%" y2="10%%">
            <stop offset="0%%" stop-color="#2E83FF"/>
            <stop offset="46%%" stop-color="#45CC67"/>
            <stop offset="76%%" stop-color="#FBC418"/>
            <stop offset="100%%" stop-color="#FB4D3A"/>
          </linearGradient>
          <linearGradient id="ag-qr-inner" x1="15%%" y1="90%%" x2="85%%" y2="10%%">
            <stop offset="0%%" stop-color="#2B80FF"/>
            <stop offset="55%%" stop-color="#4DA2FF"/>
            <stop offset="100%%" stop-color="#63BCFF"/>
          </linearGradient>
        </defs>
        <g transform="translate(256 256) scale(1.38) translate(-256 -252)">
          <path fill="url(#ag-qr-outer)" d="M 256.00 98.16 C 312.43 98.16, 330.19 176.54, 349.00 254.91 C 362.59 321.79, 402.30 374.04, 416.93 392.85 C 421.11 399.12, 414.84 406.44, 404.39 405.39 C 399.16 405.39, 396.03 403.30, 392.89 401.21 C 316.61 349.53, 323.93 239.24, 256.00 239.24 C 188.07 239.24, 195.39 349.53, 119.11 401.21 C 115.97 403.30, 112.84 405.39, 107.61 405.39 C 97.16 406.44, 90.89 399.12, 95.07 392.85 C 109.70 374.04, 149.41 321.79, 163.00 254.91 C 181.81 176.54, 199.57 98.16, 256.00 98.16 Z"/>
          <path fill="url(#ag-qr-inner)" d="M 256.00 275.00 C 288.00 275.00, 300.00 312.00, 316.00 348.00 C 326.00 371.00, 342.00 386.00, 351.00 394.00 C 355.00 398.00, 351.00 404.00, 342.00 404.00 C 335.00 404.00, 329.00 400.00, 323.00 394.00 C 296.00 371.00, 286.00 332.00, 256.00 332.00 C 226.00 332.00, 216.00 371.00, 189.00 394.00 C 183.00 400.00, 177.00 404.00, 170.00 404.00 C 161.00 404.00, 157.00 398.00, 161.00 394.00 C 170.00 386.00, 186.00 371.00, 196.00 348.00 C 212.00 312.00, 224.00 275.00, 256.00 275.00 Z"/>
        </g>
      </svg>
    </span>
    <span class="brand-name">AnGe-Gravity</span>
  </div>
  <div class="top-row">
    <span class="pill">%s</span>
    <span id="timer" class="timer">--:--</span>
  </div>
  <h1>%s</h1>
  <p class="subtitle">%s</p>
  <div id="qrStage" class="qr-stage">
    %s
    <div class="expired-overlay">
      <strong>%s</strong>
      <span>%s</span>
    </div>
  </div>
  %s
  <button id="copyBtn" class="copy-btn" type="button">%s</button>
  <div id="copyStatus" class="copy-status" aria-live="polite"></div>
  <div class="uri-details"><code class="uri-text">%s</code></div>
  %s
  <p class="footer">%s</p>
</main>
<script>
(function () {
  var uri = %s;
  var expiresAtMs = %d;
  var labelCopy = %s;
  var labelCopied = %s;
  var labelCopyFail = %s;
  var expiresPrefix = %s;
  var expiredBadge = %s;

  var timerEl = document.getElementById("timer");
  var qrStage = document.getElementById("qrStage");
  var copyBtn = document.getElementById("copyBtn");
  var copyStatus = document.getElementById("copyStatus");

  function pad(n) { return n < 10 ? "0" + n : String(n); }

  function updateCountdown() {
    var leftSec = Math.floor((expiresAtMs - Date.now()) / 1000);
    if (leftSec <= 0) {
      timerEl.textContent = expiredBadge;
      timerEl.className = "timer expired";
      qrStage.classList.add("expired");
      return false;
    }
    var m = Math.floor(leftSec / 60);
    var s = leftSec %% 60;
    timerEl.textContent = expiresPrefix + pad(m) + ":" + pad(s);
    timerEl.className = leftSec <= 60 ? "timer warn" : "timer";
    return true;
  }

  if (updateCountdown()) {
    var iv = setInterval(function () {
      if (!updateCountdown()) clearInterval(iv);
    }, 1000);
  }

  function fallbackCopy(text) {
    var ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    var ok = false;
    try { ok = document.execCommand("copy"); } catch (_) {}
    document.body.removeChild(ta);
    return ok;
  }

  var resetTimer = null;
  function markCopied() {
    copyBtn.textContent = labelCopied;
    copyBtn.classList.add("copied");
    copyStatus.textContent = "";
    copyStatus.className = "copy-status";
    if (resetTimer) clearTimeout(resetTimer);
    resetTimer = setTimeout(function () {
      copyBtn.textContent = labelCopy;
      copyBtn.classList.remove("copied");
    }, 2200);
  }

  copyBtn.addEventListener("click", function () {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(uri).then(markCopied).catch(function () {
        if (fallbackCopy(uri)) {
          markCopied();
        } else {
          copyStatus.textContent = labelCopyFail;
          copyStatus.className = "copy-status err";
        }
      });
      return;
    }
    if (fallbackCopy(uri)) {
      markCopied();
    } else {
      copyStatus.textContent = labelCopyFail;
      copyStatus.className = "copy-status err";
    }
  });
})();
</script>
</body>
</html>
`,
		html.EscapeString(c.htmlLang),
		html.EscapeString(c.pageTitle),
		html.EscapeString(c.badge),
		html.EscapeString(c.heading),
		html.EscapeString(c.subtitle),
		svg,
		html.EscapeString(c.expiredTitle),
		html.EscapeString(c.expiredHint),
		codeBlock,
		html.EscapeString(c.copyBtn),
		html.EscapeString(strings.TrimSpace(uri)),
		portalBlock,
		html.EscapeString(c.footer),
		string(uriJSON),
		expiresAt.UnixMilli(),
		string(copyJSON),
		string(copiedJSON),
		string(copyFailJSON),
		string(expiresPrefixJSON),
		string(expiredBadgeJSON),
	), nil
}
