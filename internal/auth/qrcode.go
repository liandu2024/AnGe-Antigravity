package auth

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"antigravity-mobile/internal/i18n"

	"github.com/skip2/go-qrcode"
)

var consoleMu sync.Mutex

type synchronizedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (sw *synchronizedWriter) Write(p []byte) (n int, err error) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return sw.w.Write(p)
}

// InitConsoleSync configures the standard logger to synchronize with terminal QR code output,
// preventing concurrent background log messages from tearing or cutting into the QR code.
// On Windows, it also switches console code page to UTF-8 and enables virtual terminal processing.
func InitConsoleSync() {
	initConsoleOS()
	log.SetFlags(log.Ltime)
	cur := log.Writer()
	log.SetOutput(&synchronizedWriter{
		mu: &consoleMu,
		w:  cur,
	})
}

// ConsoleLock acquires the console lock to safely print uninterrupted text.
func ConsoleLock() func() {
	consoleMu.Lock()
	return consoleMu.Unlock
}

var (
	defaultE2EEPubMu  sync.RWMutex
	defaultE2EEPubKey string
)

// SetDefaultE2EEPubKey registers the gateway's P-256 public key so generated pairing QR URIs embed `&pk=...`.
func SetDefaultE2EEPubKey(pubB64 string) {
	defaultE2EEPubMu.Lock()
	defer defaultE2EEPubMu.Unlock()
	defaultE2EEPubKey = strings.TrimSpace(pubB64)
}

func getDefaultE2EEPubKey() string {
	defaultE2EEPubMu.RLock()
	defer defaultE2EEPubMu.RUnlock()
	return defaultE2EEPubKey
}

// CompressHost normalizes a host for pairing URIs without rewriting private or custom domains.
func CompressHost(h string) string {
	return strings.TrimSpace(h)
}

// ExpandHost normalizes a host from pairing URIs without appending third-party relay suffixes,
// preserving single-label internal DNS hostnames (e.g. "nas", "macbook").
func ExpandHost(h string) string {
	return strings.TrimSpace(h)
}

// MultiHostPairingParams specifies parameters for generating multi-endpoint pairing URIs.
type MultiHostPairingParams struct {
	PrimaryHost string
	Port        int
	Code        string
	SSL         bool
	LANHost     string
	DDNSHost    string
	RelayHost   string
	E2EEPubKey  string
	GatewayID   string
}

// GenerateMultiHostPairingURI formats the pairing URI according to the agy schema specification
// embedding candidate network endpoints in standardized order:
// code, host (public/primary), lan (local), platform, followed by port/ssl only if non-default.
func GenerateMultiHostPairingURI(p MultiHostPairingParams) string {
	sep := ":" + "//"
	cleanHost := strings.TrimSpace(p.PrimaryHost)
	if cleanHost == "" {
		cleanHost = "127.0.0.1"
	}

	displayHost := CompressHost(cleanHost)
	effPort := p.Port
	if effPort == 0 && p.SSL {
		effPort = 443
	}
	primaryEndpointURL := formatPairingEndpointURL(cleanHost, effPort, p.SSL)
	isAmbiguousLocal := isAmbiguousLocalPairingHost(cleanHost)
	explicitLocalHTTPS := p.SSL && isAmbiguousLocal

	type paramItem struct {
		key   string
		value string
	}

	var items []paramItem
	// 1. code
	items = append(items, paramItem{"code", p.Code})
	// 2. host (public / primary)
	items = append(items, paramItem{"host", displayHost})
	// 3. lan (local LAN endpoint, if present and distinct from primary host)
	if lan := strings.TrimSpace(p.LANHost); lan != "" && lan != primaryEndpointURL && (lan != cleanHost || strings.Contains(cleanHost, ":")) {
		items = append(items, paramItem{"lan", lan})
	}
	// 4. port (omitted only for unambiguous public HTTPS 443; local-looking HTTPS hosts and plain-HTTP port 443 encode port=443 explicitly)
	omitPort := effPort == 0 || (effPort == 443 && p.SSL && !isAmbiguousLocal)
	if !omitPort {
		items = append(items, paramItem{"port", fmt.Sprintf("%d", effPort)})
	}
	// 5. ssl (explicitly encoded when non-default or when host/port could otherwise default to the opposite protocol)
	if !p.SSL && (effPort == 443 || !isAmbiguousLocal) {
		items = append(items, paramItem{"ssl", "0"})
	} else if p.SSL && (effPort != 443 || explicitLocalHTTPS) {
		items = append(items, paramItem{"ssl", "1"})
	}
	// 6. platform
	items = append(items, paramItem{"platform", runtime.GOOS})

	// Optional endpoints
	if ddns := strings.TrimSpace(p.DDNSHost); ddns != "" && ddns != cleanHost {
		items = append(items, paramItem{"ddns", ddns})
	}
	if relay := strings.TrimSpace(p.RelayHost); relay != "" && relay != cleanHost {
		items = append(items, paramItem{"relay", relay})
	}
	if gw := strings.TrimSpace(p.GatewayID); gw != "" {
		items = append(items, paramItem{"gw", gw})
	}
	pk := strings.TrimSpace(p.E2EEPubKey)
	if pk == "" {
		pk = getDefaultE2EEPubKey()
	}
	if pk != "" {
		items = append(items, paramItem{"pk", pk})
	}

	var pairs []string
	for _, it := range items {
		pairs = append(pairs, fmt.Sprintf("%s=%s", url.QueryEscape(it.key), url.QueryEscape(it.value)))
	}

	return fmt.Sprintf("agy%spair?%s", sep, strings.Join(pairs, "&"))
}

// GeneratePairingURI formats the pairing URI according to the agy schema specification.
func GeneratePairingURI(host string, port int, code string, ssl bool) string {
	return GenerateMultiHostPairingURI(MultiHostPairingParams{
		PrimaryHost: host,
		Port:        port,
		Code:        code,
		SSL:         ssl,
	})
}

// BuildMultiHostPairingParams constructs MultiHostPairingParams by automatically classifying
// candidate network endpoints (LAN IPv4, DDNS, Cloud Relay) from primaryHost and extraHosts.
func BuildMultiHostPairingParams(primaryHost string, port int, code string, ssl bool, extraHosts ...string) MultiHostPairingParams {
	var lanHost, ddnsHost, relayHost string

	isPrivateIPv4 := func(ip4 net.IP) bool {
		if len(ip4) != 4 {
			return false
		}
		if ip4[0] == 10 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 168 {
			return true
		}
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			return true
		}
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		return false
	}

	classifyHost := func(h string) {
		h = strings.TrimSpace(h)
		if h == "" || strings.EqualFold(h, "localhost") || h == "127.0.0.1" || strings.Contains(h, ":") {
			return
		}
		if parsed := net.ParseIP(h); parsed != nil {
			ip4 := parsed.To4()
			if ip4 == nil {
				return
			}
			if isPrivateIPv4(ip4) {
				if lanHost == "" {
					lanHost = h
				}
			} else if ip4.IsGlobalUnicast() && !(ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19)) {
				if relayHost == "" {
					relayHost = h
				}
			}
		} else if strings.Count(h, ".") == 3 && !strings.ContainsAny(h, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-") {
			return
		} else {
			if ddnsHost == "" {
				ddnsHost = h
			}
		}
	}

	classifyHost(primaryHost)
	for _, eh := range extraHosts {
		classifyHost(eh)
	}

	return MultiHostPairingParams{
		PrimaryHost: primaryHost,
		Port:        port,
		Code:        code,
		SSL:         ssl,
		LANHost:     lanHost,
		DDNSHost:    ddnsHost,
		RelayHost:   relayHost,
	}
}

func qrSupportsANSI() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	return consoleSupportsANSI()
}

// isLegacyCJKConsoleFontName reports whether a Windows conhost.exe font face name
// is a legacy CJK or raster font (such as NSimSun / 新宋体) whose U+2584 ('▄') glyph
// is double-width or leaves a 1px descender hairline.
func isLegacyCJKConsoleFontName(face string) bool {
	trimmed := strings.TrimSpace(face)
	if trimmed == "" {
		// Legacy Raster Fonts report an empty face name in CONSOLE_FONT_INFOEX.
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, needle := range []string{
		"nsimsun", "simsun", "新宋体", "宋体",
		"ms gothic", "ｍｓ ゴシック",
		"mingliu", "細明體", "细明体",
		"gulimche", "굴림체",
		"terminal",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// renderTerminalQRCode renders qr as compact half-height terminal output using only
// ASCII space (' ') and LOWER HALF BLOCK ('▄', U+2584) with explicit ANSI black/bright-white
// foreground and background colors.
//
// go-qrcode's ToSmallString emits UPPER HALF BLOCK ('▀', U+2580), which is absent from the
// GBK charset and therefore missing from Simplified Chinese Windows' legacy conhost.exe
// default font (NSimSun / 新宋体), turning ~25% of modules and the entire bottom border into
// hollow missing-glyph boxes ('▯') and making the QR code unscannable. Using '▄' (present
// in GBK / NSimSun) with inverted ANSI colors eliminates '▀' completely while also ensuring
// high-contrast black-on-white rendering on both dark and light terminal themes.
//
// Crucially, under UTF-8 (CP65001) on Windows conhost.exe with NSimSun, '▄' advances 1 cell
// logically while its GBK glyph paints 2 cells wide. If a trailing space cell (' ') shares
// the same TextAttribute (or background color) as the preceding '▄', GdiEngine merges them
// into one ExtTextOutW run and the wide '▄' bleeds 1 full module right, erasing the right
// edge of all three finder patterns and leaking black dots into the quiet zone. Giving WW/BB
// space cells strictly distinct foreground (and on Windows, 1/255-distinct TrueColor
// background) forces a new ExtTextOutW(ETO_OPAQUE) run so the adjacent cell cleanly clips
// any horizontal glyph overflow.
func renderTerminalQRCode(qr *qrcode.QRCode) string {
	if qr == nil {
		return ""
	}
	if !qrSupportsANSI() {
		return qr.ToSmallString(false)
	}
	return renderANSIHalfBlockQR(qr.Bitmap())
}

type qrANSIPalette struct {
	ww string // white top + white bottom (' ')
	bb string // black top + black bottom (' ')
	bw string // black top + white bottom ('▄')
	wb string // white top + black bottom ('▄')
}

var (
	// Standard 16-color palette (POSIX / macOS Terminal.app / Linux TTY safe):
	// explicit fg on space states prevents inheriting the preceding '▄' cell's fg.
	qrPalette16 = qrANSIPalette{
		ww: "\x1b[107;97m",
		bb: "\x1b[40;30m",
		bw: "\x1b[40;97m",
		wb: "\x1b[107;30m",
	}

	// Windows TrueColor distinct-background palette (Win10 1703+ / Win11 conhost.exe & WT):
	// space states use a 1/255-distinct background RGB (#FEFEFE vs #FFFFFF, #010101 vs #000000)
	// AND distinct foreground RGB, guaranteeing conhost GdiEngine splits ExtTextOutW runs
	// even under background-only blank-space coalescing while rendering uniform pure B/W.
	qrPaletteDistinctSpaceBG = qrANSIPalette{
		ww: "\x1b[48;2;254;254;254;38;2;255;255;255m",
		bb: "\x1b[48;2;1;1;1;38;2;0;0;0m",
		bw: "\x1b[48;2;0;0;0;38;2;255;255;255m",
		wb: "\x1b[48;2;255;255;255;38;2;0;0;0m",
	}
)

func renderANSIHalfBlockQR(bits [][]bool) string {
	return renderANSIHalfBlockQRWithPalette(bits, consoleUsesDistinctSpaceBG())
}

func renderANSIHalfBlockQRWithPalette(bits [][]bool, distinctSpaceBG bool) string {
	if len(bits) == 0 {
		return ""
	}
	const sgrReset = "\x1b[0m"
	pal := qrPalette16
	if distinctSpaceBG {
		pal = qrPaletteDistinctSpaceBG
	}

	var b strings.Builder
	for y := 0; y < len(bits); y += 2 {
		topRow := bits[y]
		var botRow []bool
		if y+1 < len(bits) {
			botRow = bits[y+1]
		}

		lastSGR := ""
		for x := range topRow {
			topBlack := topRow[x]
			botBlack := false // odd final row pairs with white quiet-zone padding
			if x < len(botRow) {
				botBlack = botRow[x]
			}

			var sgr, ch string
			switch {
			case !topBlack && !botBlack:
				sgr, ch = pal.ww, " "
			case topBlack && botBlack:
				sgr, ch = pal.bb, " "
			case topBlack && !botBlack:
				sgr, ch = pal.bw, "▄"
			default: // !topBlack && botBlack
				sgr, ch = pal.wb, "▄"
			}

			if sgr != lastSGR {
				b.WriteString(sgr)
				lastSGR = sgr
			}
			b.WriteString(ch)
		}
		if lastSGR != "" {
			b.WriteString(sgrReset)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// FormatPairingQRCode renders the complete pairing banner, ANSI QR code, and URI instructions
// into a single formatted string.
func FormatPairingQRCode(primaryHost string, port int, code string, ssl bool, extraHosts ...string) string {
	params := BuildMultiHostPairingParams(primaryHost, port, code, ssl, extraHosts...)
	return FormatMultiHostPairingQRCode(params)
}

// FormatMultiHostPairingQRCode renders the complete pairing banner, ANSI QR code, and URI instructions
// directly from pre-normalized MultiHostPairingParams.
func FormatMultiHostPairingQRCode(params MultiHostPairingParams) string {
	primaryHost := params.PrimaryHost
	port := params.Port
	ssl := params.SSL
	uri := GenerateMultiHostPairingURI(params)

	var b strings.Builder

	qr, err := qrcode.New(uri, qrcode.Medium)
	if err != nil {
		fmt.Fprintf(&b, i18n.T5(
			"\n⚠️  无法生成配对二维码: %v\n🔗 配对链接: %s\n\n",
			"\n⚠️  無法產生配對 QR Code: %v\n🔗 配對連結: %s\n\n",
			"\n⚠️  Failed to generate pairing QR code: %v\n🔗 Pairing URL: %s\n\n",
			"\n⚠️  ペアリング QR コードの生成に失敗しました: %v\n🔗 ペアリング URL: %s\n\n",
			"\n⚠️  Eşleştirme QR kodu oluşturulamadı: %v\n🔗 Eşleştirme URL'si: %s\n\n",
		), err, uri)
		return b.String()
	}

	b.WriteString(i18n.T5(
		"\n  📱 AnGe-Gravity 客户端扫码一键配对 (5分钟内有效)\n",
		"\n  📱 AnGe-Gravity 用戶端掃碼一鍵配對 (5 分鐘內有效)\n",
		"\n  📱 AnGe-Gravity Mobile One-Tap Pairing (Valid for 5 mins)\n",
		"\n  📱 AnGe-Gravity モバイルワンタップペアリング (5分間有効)\n",
		"\n  📱 AnGe-Gravity Mobil Tek Dokunuşla Eşleştirme (5 dakika geçerli)\n",
	))
	qrStr := renderTerminalQRCode(qr)
	b.WriteString(qrStr)
	if !strings.HasSuffix(qrStr, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(i18n.T5(
		"  请使用 AnGe-Gravity 手机客户端扫描上方二维码\n",
		"  請使用 AnGe-Gravity 手機用戶端掃描上方 QR Code\n",
		"  Scan the QR code above using AnGe-Gravity mobile app\n",
		"  AnGe-Gravity モバイルアプリで上の QR コードをスキャンしてください\n",
		"  AnGe-Gravity mobil uygulamasıyla yukarıdaki QR kodu tarayın\n",
	))
	b.WriteString(terminalQRRescueTip())

	scheme := "http://"
	if ssl {
		scheme = "https://"
	}
	displayHost := primaryHost
	if strings.Contains(displayHost, ":") && !strings.HasPrefix(displayHost, "[") {
		displayHost = "[" + displayHost + "]"
	}
	if port != 80 && port != 443 && port != 0 {
		fmt.Fprintf(&b, i18n.T5("  🌐 访问地址: %s%s:%d\n", "  🌐 存取位址: %s%s:%d\n", "  🌐 Access URL: %s%s:%d\n", "  🌐 アクセス URL: %s%s:%d\n", "  🌐 Erişim URL'si: %s%s:%d\n"), scheme, displayHost, port)
	} else {
		fmt.Fprintf(&b, i18n.T5("  🌐 访问地址: %s%s\n", "  🌐 存取位址: %s%s\n", "  🌐 Access URL: %s%s\n", "  🌐 アクセス URL: %s%s\n", "  🌐 Erişim URL'si: %s%s\n"), scheme, displayHost)
	}
	primaryEndpointURL := formatPairingEndpointURL(primaryHost, port, ssl)
	if params.LANHost != "" && !strings.EqualFold(params.LANHost, primaryHost) && !strings.EqualFold(params.LANHost, primaryEndpointURL) {
		fmt.Fprintf(&b, i18n.T5("  🏠 私网地址: %s\n", "  🏠 私網位址: %s\n", "  🏠 Private LAN: %s\n", "  🏠 プライベート LAN: %s\n", "  🏠 Özel Ağ: %s\n"), params.LANHost)
	}

	fmt.Fprintf(&b, i18n.T5("  🔗 配对 URI: %s\n\n", "  🔗 配對 URI: %s\n\n", "  🔗 Pairing URI: %s\n\n", "  🔗 ペアリング URI: %s\n\n", "  🔗 Eşleştirme URI: %s\n\n"), uri)
	return b.String()
}

// PrintPairingQRCode generates and renders an ANSI QR code to stdout encoding all candidate
// network endpoints (e.g. Cloudflare, LAN IPv4), and displays informative pairing instructions.
// It executes atomically under console synchronization to prevent concurrent log statements from corrupting the QR code.
func PrintPairingQRCode(primaryHost string, port int, code string, ssl bool, extraHosts ...string) {
	output := FormatPairingQRCode(primaryHost, port, code, ssl, extraHosts...)

	consoleMu.Lock()
	defer consoleMu.Unlock()

	_, _ = os.Stdout.WriteString(output)
}

// PrintMultiHostPairingQRCode renders an ANSI QR code directly from pre-normalized MultiHostPairingParams.
func PrintMultiHostPairingQRCode(params MultiHostPairingParams) {
	output := FormatMultiHostPairingQRCode(params)

	consoleMu.Lock()
	defer consoleMu.Unlock()

	_, _ = os.Stdout.WriteString(output)
}

// GenerateMultiHostQRCodePNG generates a PNG byte slice for the given multi-host pairing parameters.
func GenerateMultiHostQRCodePNG(p MultiHostPairingParams, size int) ([]byte, error) {
	if size <= 0 {
		size = 256
	}
	uri := GenerateMultiHostPairingURI(p)
	return qrcode.Encode(uri, qrcode.Medium, size)
}

// GenerateQRCodePNG generates a PNG byte slice for the pairing URI, supporting multi-endpoint resolution via extraHosts.
func GenerateQRCodePNG(host string, port int, code string, ssl bool, size int, extraHosts ...string) ([]byte, error) {
	if size <= 0 {
		size = 256
	}
	params := BuildMultiHostPairingParams(host, port, code, ssl, extraHosts...)
	return GenerateMultiHostQRCodePNG(params, size)
}

func formatRawPairingQRCode(code string, uri string) string {
	var b strings.Builder
	qr, err := qrcode.New(uri, qrcode.Medium)
	if err != nil {
		fmt.Fprintf(&b, i18n.T5(
			"\n⚠️  无法生成配对二维码: %v\n🔗 配对链接: %s\n\n",
			"\n⚠️  無法產生配對 QR Code: %v\n🔗 配對連結: %s\n\n",
			"\n⚠️  Failed to generate pairing QR code: %v\n🔗 Pairing URL: %s\n\n",
			"\n⚠️  ペアリング QR コードの生成に失敗しました: %v\n🔗 ペアリング URL: %s\n\n",
			"\n⚠️  Eşleştirme QR kodu oluşturulamadı: %v\n🔗 Eşleştirme URL'si: %s\n\n",
		), err, uri)
	} else {
		b.WriteString(i18n.T5(
			"\n  📱 AnGe-Gravity 客户端扫码一键配对 (5分钟内有效)\n",
			"\n  📱 AnGe-Gravity 用戶端掃碼一鍵配對 (5 分鐘內有效)\n",
			"\n  📱 AnGe-Gravity Mobile One-Tap Pairing (Valid for 5 mins)\n",
			"\n  📱 AnGe-Gravity モバイルワンタップペアリング (5分間有効)\n",
			"\n  📱 AnGe-Gravity Mobil Tek Dokunuşla Eşleştirme (5 dakika geçerli)\n",
		))
		if code != "" {
			fmt.Fprintf(&b, i18n.T5("  🔑 配对码: %s\n", "  🔑 配對碼: %s\n", "  🔑 Pairing Code: %s\n", "  🔑 ペアリングコード: %s\n", "  🔑 Eşleştirme Kodu: %s\n"), code)
		}
		qrStr := renderTerminalQRCode(qr)
		b.WriteString(qrStr)
		if !strings.HasSuffix(qrStr, "\n") {
			b.WriteString("\n")
		}
		b.WriteString(i18n.T5(
			"  请使用 AnGe-Gravity 手机客户端扫描上方二维码\n",
			"  請使用 AnGe-Gravity 手機用戶端掃描上方 QR Code\n",
			"  Scan the QR code above using AnGe-Gravity mobile app\n",
			"  AnGe-Gravity モバイルアプリで上の QR コードをスキャンしてください\n",
			"  AnGe-Gravity mobil uygulamasıyla yukarıdaki QR kodu tarayın\n",
		))
		b.WriteString(terminalQRRescueTip())

		if u, err := url.Parse(uri); err == nil {
			q := u.Query()
			h := q.Get("host")
			pStr := q.Get("port")
			pVal, _ := strconv.Atoi(pStr)
			sVal := q.Get("ssl") == "1" || (q.Get("ssl") == "" && (pVal == 443 || (pVal == 0 && !isAmbiguousLocalPairingHost(h))))

			if h != "" {
				scheme := "http://"
				if sVal {
					scheme = "https://"
				}
				displayHost := h
				if strings.Contains(displayHost, ":") && !strings.HasPrefix(displayHost, "[") {
					displayHost = "[" + displayHost + "]"
				}
				if pVal != 80 && pVal != 443 && pVal != 0 {
					fmt.Fprintf(&b, i18n.T5("  🌐 访问地址: %s%s:%d\n", "  🌐 存取位址: %s%s:%d\n", "  🌐 Access URL: %s%s:%d\n", "  🌐 アクセス URL: %s%s:%d\n", "  🌐 Erişim URL'si: %s%s:%d\n"), scheme, displayHost, pVal)
				} else {
					fmt.Fprintf(&b, i18n.T5("  🌐 访问地址: %s%s\n", "  🌐 存取位址: %s%s\n", "  🌐 Access URL: %s%s\n", "  🌐 アクセス URL: %s%s\n", "  🌐 Erişim URL'si: %s%s\n"), scheme, displayHost)
				}
			}
			if lan := strings.TrimSpace(q.Get("lan")); lan != "" && !strings.EqualFold(lan, h) {
				fmt.Fprintf(&b, i18n.T5("  🏠 私网地址: %s\n", "  🏠 私網位址: %s\n", "  🏠 Private LAN: %s\n", "  🏠 プライベート LAN: %s\n", "  🏠 Özel Ağ: %s\n"), lan)
			}
		}
		fmt.Fprintf(&b, i18n.T5("  🔗 配对 URI: %s\n\n", "  🔗 配對 URI: %s\n\n", "  🔗 Pairing URI: %s\n\n", "  🔗 ペアリング URI: %s\n\n", "  🔗 Eşleştirme URI: %s\n\n"), uri)
	}
	return b.String()
}

// PrintRawPairingQRCode prints the pairing banner, QR code, and instructions for a given URI and code.
func PrintRawPairingQRCode(code string, uri string) {
	output := formatRawPairingQRCode(code, uri)

	consoleMu.Lock()
	defer consoleMu.Unlock()
	_, _ = os.Stdout.WriteString(output)
}

// AdminPairingURIOptions controls pairing URI generation for the /admin web console.
type AdminPairingURIOptions struct {
	GatewayID   string // Stable identity shared with pairing responses and notification payloads.
	Code        string
	PublicURL   string // e.g. "https://gateway.example.com:4433" (optional)
	LANHost     string // e.g. "192.168.1.100" (optional)
	GatewayPort int    // e.g. 58900
	E2EEPubKey  string // optional; embedded only when CompatMode == "e2ee"
	CompatMode  string // "compat" (default, low-density large modules) | "e2ee"
}

// isAmbiguousLocalPairingHost reports whether mobile pairing parsers could classify host as a
// private/local/mDNS endpoint (defaulting omitted port/ssl to plain HTTP :58900 instead of HTTPS :443).
func isAmbiguousLocalPairingHost(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if h == "" || h == "0.0.0.0" || h == "::" {
		return true
	}
	if isHostLoopbackOrPrivate(h) || IsPrivateLANAddr(h) {
		return true
	}
	for _, suffix := range []string{
		".local",
		".lan",
		".home.arpa",
		".internal",
		".intranet",
		".corp",
		".home",
		".localdomain",
		".ts.net",
	} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	if !strings.Contains(h, ".") && !strings.Contains(h, ":") {
		return true
	}
	return false
}

func formatPairingEndpointURL(host string, port int, ssl bool) string {
	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	if cleanHost == "" {
		return ""
	}
	sep := ":" + "//"
	scheme := "http" + sep
	if ssl {
		scheme = "https" + sep
	}
	formattedHost := cleanHost
	if strings.Contains(cleanHost, ":") {
		formattedHost = "[" + cleanHost + "]"
	}
	if (ssl && port == 443) || (!ssl && port == 80) {
		return scheme + formattedHost
	}
	return fmt.Sprintf("%s%s:%d", scheme, formattedHost, port)
}

type pairingEndpointNormalizeInput struct {
	PublicURL    string
	FallbackHost string
	FallbackPort int
	FallbackSSL  bool
	LANHost      string
	GatewayPort  int
}

type normalizedPairingEndpoints struct {
	PrimaryHost       string
	PrimaryPort       int
	PrimarySSL        bool
	PrimaryURL        string
	ResolvedPublicURL string
	ResolvedLANURL    string
	LANParam          string
}

func parseHostPortAndScheme(raw string, defaultPort int, defaultSSL bool) (host string, port int, ssl bool) {
	sep := ":" + "//"
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", defaultPort, defaultSSL
	}
	port = defaultPort
	ssl = defaultSSL
	if strings.Contains(trimmed, sep) {
		if u, err := url.Parse(trimmed); err == nil && u.Hostname() != "" {
			host = strings.Trim(u.Hostname(), "[]")
			ssl = strings.EqualFold(u.Scheme, "https")
			if pStr := u.Port(); pStr != "" {
				if pNum, err := strconv.Atoi(pStr); err == nil && pNum > 0 && pNum <= 65535 {
					port = pNum
				}
			} else if ssl {
				port = 443
			} else {
				port = 80
			}
		}
		return host, port, ssl
	}
	if h, pStr, err := net.SplitHostPort(trimmed); err == nil && strings.TrimSpace(h) != "" {
		host = strings.Trim(strings.TrimSpace(h), "[]")
		if pNum, err := strconv.Atoi(pStr); err == nil && pNum > 0 && pNum <= 65535 {
			port = pNum
		}
		return host, port, ssl
	}
	host = strings.Trim(trimmed, "[]")
	return host, port, ssl
}

// normalizePairingEndpoints unifies public and LAN endpoint normalization across CLI (/api/v1/auth/session)
// and Web Admin (BuildAdminPairingURI) so both entry points emit lossless LAN scheme/port fallbacks.
func normalizePairingEndpoints(in pairingEndpointNormalizeInput) normalizedPairingEndpoints {
	gwPort := in.GatewayPort
	if gwPort <= 0 || gwPort > 65535 {
		gwPort = 58900
	}
	sep := ":" + "//"

	var out normalizedPairingEndpoints
	lanHost, lanPort, lanSSL := parseHostPortAndScheme(in.LANHost, gwPort, false)
	if lanHost != "" {
		out.ResolvedLANURL = formatPairingEndpointURL(lanHost, lanPort, lanSSL)
	}

	pubRaw := strings.TrimRight(strings.TrimSpace(in.PublicURL), "/")
	if pubRaw != "" {
		if !strings.Contains(pubRaw, sep) {
			pubRaw = "https" + sep + pubRaw
		}
		if h, p, s := parseHostPortAndScheme(pubRaw, 443, true); h != "" {
			out.PrimaryHost = h
			out.PrimaryPort = p
			out.PrimarySSL = s
			out.ResolvedPublicURL = formatPairingEndpointURL(h, p, s)
		}
	}

	if out.PrimaryHost == "" {
		fbDefaultPort := in.FallbackPort
		if fbDefaultPort <= 0 || fbDefaultPort > 65535 {
			fbDefaultPort = gwPort
		}
		if fbHost, fbPort, fbSSL := parseHostPortAndScheme(in.FallbackHost, fbDefaultPort, in.FallbackSSL); fbHost != "" {
			out.PrimaryHost = fbHost
			out.PrimaryPort = fbPort
			out.PrimarySSL = fbSSL
		} else if lanHost != "" {
			out.PrimaryHost = lanHost
			out.PrimaryPort = lanPort
			out.PrimarySSL = lanSSL
		} else {
			out.PrimaryHost = "127.0.0.1"
			out.PrimaryPort = gwPort
			out.PrimarySSL = false
		}
	}

	out.PrimaryURL = formatPairingEndpointURL(out.PrimaryHost, out.PrimaryPort, out.PrimarySSL)
	if out.ResolvedLANURL != "" && out.ResolvedLANURL != out.PrimaryURL {
		canUseLegacyShortLAN := !lanSSL &&
			lanPort == 58900 &&
			out.PrimarySSL &&
			out.PrimaryPort == 443 &&
			!isAmbiguousLocalPairingHost(out.PrimaryHost) &&
			!strings.EqualFold(lanHost, out.PrimaryHost) &&
			!strings.Contains(lanHost, ":")
		if canUseLegacyShortLAN {
			out.LANParam = lanHost
		} else {
			out.LANParam = out.ResolvedLANURL
		}
	}
	return out
}

// BuildAdminPairingURI builds a mobile-compatible agy pairing URI carrying both public and LAN
// addresses when configured. In "compat" mode it omits optional metadata and pk so legacy Android
// camera scanners can decode a sparse, high-contrast QR matrix reliably.
func BuildAdminPairingURI(opts AdminPairingURIOptions) (uri, resolvedPublicURL, resolvedLANURL string) {
	sep := ":" + "//"
	norm := normalizePairingEndpoints(pairingEndpointNormalizeInput{
		PublicURL:   opts.PublicURL,
		LANHost:     opts.LANHost,
		GatewayPort: opts.GatewayPort,
	})
	primaryHost := norm.PrimaryHost
	primaryPort := norm.PrimaryPort
	ssl := norm.PrimarySSL
	isAmbiguousLocal := isAmbiguousLocalPairingHost(primaryHost)
	explicitLocalHTTPS := ssl && isAmbiguousLocal

	type paramItem struct {
		key   string
		value string
	}
	var items []paramItem
	items = append(items, paramItem{"code", strings.TrimSpace(opts.Code)})
	items = append(items, paramItem{"host", primaryHost})
	if norm.LANParam != "" {
		items = append(items, paramItem{"lan", norm.LANParam})
	}
	omitPort := primaryPort == 0 || (primaryPort == 443 && ssl && !isAmbiguousLocal)
	if !omitPort {
		items = append(items, paramItem{"port", strconv.Itoa(primaryPort)})
	}
	if !ssl && (primaryPort == 443 || !isAmbiguousLocal) {
		items = append(items, paramItem{"ssl", "0"})
	} else if ssl && (primaryPort != 443 || explicitLocalHTTPS) {
		items = append(items, paramItem{"ssl", "1"})
	}

	if gw := strings.TrimSpace(opts.GatewayID); gw != "" {
		items = append(items, paramItem{"gw", gw})
	}
	mode := strings.ToLower(strings.TrimSpace(opts.CompatMode))
	if mode == "e2ee" || mode == "standard" {
		pk := strings.TrimSpace(opts.E2EEPubKey)
		if pk == "" {
			pk = getDefaultE2EEPubKey()
		}
		if pk != "" {
			items = append(items, paramItem{"pk", pk})
		}
	}

	pairs := make([]string, 0, len(items))
	for _, it := range items {
		pairs = append(pairs, fmt.Sprintf("%s=%s", url.QueryEscape(it.key), url.QueryEscape(it.value)))
	}
	return "agy" + sep + "pair?" + strings.Join(pairs, "&"), norm.ResolvedPublicURL, norm.ResolvedLANURL
}

// GenerateHighCompatQRSVG generates an offline, crisp-edged monochrome SVG QR code with an
// ISO-compliant >= 4 module pure white quiet zone and run-length merged path modules.
func GenerateHighCompatQRSVG(content string) (svg string, matrixSize int, err error) {
	q, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return "", 0, err
	}
	q.DisableBorder = true
	bitmap := q.Bitmap()
	n := len(bitmap)
	if n == 0 {
		return "", 0, fmt.Errorf("empty QR bitmap")
	}

	const quietZone = 4
	total := n + quietZone*2

	var pathBuf strings.Builder
	for y := 0; y < n; y++ {
		row := bitmap[y]
		x := 0
		for x < len(row) {
			if !row[x] {
				x++
				continue
			}
			runStart := x
			for x < len(row) && row[x] {
				x++
			}
			runLen := x - runStart
			fmt.Fprintf(&pathBuf, "M%d %dh%dv1h-%dz", runStart+quietZone, y+quietZone, runLen, runLen)
		}
	}

	svg = fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img" aria-label="Pairing QR Code"><rect width="%d" height="%d" fill="#FFFFFF"/><path fill="#000000" d="%s"/></svg>`,
		total, total, total, total, pathBuf.String(),
	)
	return svg, n, nil
}

func terminalQRRescueTip() string {
	if consoleHasLegacyCJKFont() {
		return i18n.T5(
			"  💡 扫码困难？执行 `aggy pair -open` 在浏览器打开高清二维码，或 `aggy pair -c` 复制链接（也建议改用 Windows Terminal）\n",
			"  💡 掃碼困難？執行 `aggy pair -open` 在瀏覽器開啟高解析度 QR Code，或 `aggy pair -c` 複製連結（亦建議改用 Windows Terminal）\n",
			"  💡 Hard to scan? Run `aggy pair -open` to open a crisp QR in browser, or `aggy pair -c` to copy the link (Windows Terminal recommended)\n",
			"  💡 読み取りにくい場合は `aggy pair -open` でブラウザに高精細 QR を表示、または `aggy pair -c` でコピーしてください（Windows Terminal 推奨）\n",
			"  💡 Taramakta zorlanıyor musunuz? Tarayıcıda net QR açmak için `aggy pair -open`, bağlantıyı kopyalamak için `aggy pair -c` çalıştırın (Windows Terminal önerilir)\n",
		)
	}
	return i18n.T5(
		"  💡 扫码困难？执行 `aggy pair -open` 在浏览器打开高清二维码，或 `aggy pair -c` 复制链接\n",
		"  💡 掃碼困難？執行 `aggy pair -open` 在瀏覽器開啟高解析度 QR Code，或 `aggy pair -c` 複製連結\n",
		"  💡 Hard to scan? Run `aggy pair -open` to open a crisp QR in browser, or `aggy pair -c` to copy the link\n",
		"  💡 読み取りにくい場合は `aggy pair -open` でブラウザに高精細 QR を表示、または `aggy pair -c` でコピーしてください\n",
		"  💡 Taramakta zorlanıyor musunuz? Tarayıcıda net QR açmak için `aggy pair -open`, bağlantıyı kopyalamak için `aggy pair -c` çalıştırın\n",
	)
}
