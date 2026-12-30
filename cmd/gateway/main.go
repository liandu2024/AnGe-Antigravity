package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/codex"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/netutil"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/power"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/updater"
	"antigravity-mobile/web"
)

// Version represents the AnGe-Antigravity Gateway release version.
var Version = "1.9.0"

// envDisabled reports whether an opt-out switch is explicitly turned off ("0", "false", "off", "no").
func envDisabled(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "0", "false", "off", "no":
		return true
	}
	return false
}

// extractLangFlag extracts --lang or -lang flag from the arguments slice and returns the value.
func extractLangFlag(args *[]string) string {
	var lang string
	filtered := make([]string, 0, len(*args))
	for i := 0; i < len(*args); i++ {
		arg := (*args)[i]
		if arg == "--lang" || arg == "-lang" {
			if i+1 < len(*args) {
				lang = (*args)[i+1]
				i++
				continue
			}
		} else if strings.HasPrefix(arg, "--lang=") {
			lang = strings.TrimPrefix(arg, "--lang=")
			continue
		} else if strings.HasPrefix(arg, "-lang=") {
			lang = strings.TrimPrefix(arg, "-lang=")
			continue
		}
		filtered = append(filtered, arg)
	}
	*args = filtered
	return lang
}

func normalizeTopLevelCommand(arg string) string {
	switch arg {
	case "version", "-v", "-version", "--version":
		return "version"
	case "help", "-h", "-help", "--help":
		return "help"
	default:
		return arg
	}
}

func main() {
	// Fast-path: Antigravity PreInvocation hook (`mgy rehydrate-hook`) must emit pure JSON on stdout
	// with zero console initialization or banner noise.
	if len(os.Args) >= 2 && os.Args[1] == "rehydrate-hook" {
		if err := proxy.RunRehydrateHook(os.Stdin, os.Stdout); err != nil {
			_, _ = io.WriteString(os.Stdout, "{}\n")
		}
		return
	}

	// 0. Initialize console output synchronization so concurrent logs don't tear terminal output
	auth.InitConsoleSync()
	logx.Init(log.Writer())

	// 0.1. Load .env configuration
	config.LoadDotEnv()

	// Strip macOS LaunchServices process serial number flag (e.g. -psn_0_12345) when launched via .app bundle.
	args := make([]string, 0, len(os.Args)-1)
	for _, a := range os.Args[1:] {
		if strings.HasPrefix(a, "-psn_") {
			continue
		}
		args = append(args, a)
	}
	langOverride := extractLangFlag(&args)
	i18n.Init(langOverride)

	if len(args) > 0 {
		switch normalizeTopLevelCommand(args[0]) {
		case "bundle-macos-app":
			runBundleMacOSAppCmd(args[1:])
			return
		case "pair":
			runPairCmd(args[1:])
			return
		case "cockpit":
			cockpit.RunCockpitCmd(args[1:])
			return
		case "lan":
			runLanCmd(args[1:])
			return
		case "list":
			runListCmd(args[1:])
			return
		case "clear":
			runClearCmd(args[1:])
			return
		case "update", "upgrade":
			runUpdateCmd(args[1:])
			return
		case "service", "daemon":
			runServiceCmd(args[1:])
			return
		case "version":
			runVersionCmd()
			return
		case "help":
			runHelpCmd()
			return
		case "run":
			runGatewayServer(args[1:])
			return
		case "hub":
			runHubCmd(args[1:])
			return
		case "node":
			runNodeCmd(args[1:])
			return
		default:
			if strings.HasPrefix(args[0], "-") {
				runGatewayServer(args)
				return
			}
			fmt.Fprintf(os.Stderr, i18n.T5("❌ 未知子命令: %s\n\n", "❌ 未知子指令: %s\n\n", "❌ Unknown subcommand: %s\n\n", "❌ 不明なサブコマンド: %s\n\n", "❌ Bilinmeyen alt komut: %s\n\n"), args[0])
			runHelpCmd()
			os.Exit(1)
		}
	} else {
		runGatewayServer(nil)
	}
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func defaultHost() string {
	return os.Getenv("MULTIGRAVITY_HOST")
}

func defaultPort() int {
	defaultPort := 58900
	envPort := os.Getenv("MULTIGRAVITY_PORT")
	if envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
			defaultPort = p
		}
	}
	return defaultPort
}

// resolveListenSpec determines the TCP network family and net.JoinHostPort address for the gateway listener.
// By default (enableIPv6 == false), non-IPv6 hosts strictly use "tcp4" to preserve the historical IPv4-only baseline.
// When enableIPv6 is true (or host is an explicit IPv6 literal such as "::", "::1", or an IPv6 address),
// it uses "tcp" (OS dual-stack for wildcard / IPv6 socket for explicit IPv6 literals) unless an explicit IPv4 literal was given.
func resolveListenSpec(host string, port int, enableIPv6 bool) (network, addr string, ipv6Active bool) {
	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	addr = net.JoinHostPort(cleanHost, strconv.Itoa(port))

	if cleanHost != "" {
		if ip := net.ParseIP(cleanHost); ip != nil {
			if ip.To4() == nil {
				return "tcp", addr, true
			}
			return "tcp4", addr, false
		}
	}
	if enableIPv6 {
		return "tcp", addr, true
	}
	return "tcp4", addr, false
}

// localControlHost returns the loopback host used by CLI subcommands (`mgy pair`, `mgy list`, `mgy clear`)
// to contact the locally running gateway. Defaults to 127.0.0.1; switches to [::1] only when MULTIGRAVITY_HOST is IPv6 loopback.
func localControlHost() string {
	h := strings.Trim(strings.TrimSpace(defaultHost()), "[]")
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() && ip.To4() == nil {
		return "[" + ip.String() + "]"
	}
	return "127.0.0.1"
}

func runGatewayServer(args []string) {
	runGatewayServerWithMode(modeStandalone, args)
}

func runGatewayServerWithMode(mode gatewayMode, args []string) {
	if restartBinaryPath := runGatewayServerOnce(mode, args); restartBinaryPath != "" {
		performSelfRestart(restartBinaryPath)
	}
}

func runGatewayServerOnce(mode gatewayMode, args []string) string {
	// ==============================================================================
	// 启动项配置参数定义与中文说明
	// 1. host: 监听主机/IP 地址。默认 "" 监听本机所有 IPv4 接口；设为 127.0.0.1 则仅限本机访问
	defaultHost := defaultHost()

	// 2. port: 网关服务 HTTP/WebSocket 监听端口，默认 58900 (可通过 MULTIGRAVITY_PORT 环境变量覆盖)
	defaultPort := defaultPort()

	fsName := "aggy"
	if mode == modeHub {
		fsName = "aggy hub"
	} else if mode == modeNode {
		fsName = "aggy node"
	}
	fs := flag.NewFlagSet(fsName, flag.ExitOnError)
	host := fs.String("host", defaultHost, i18n.T5(
		"网关监听的主机/IP 地址（默认 \"\" 绑定所有 IPv4 网卡，配合 -ipv6 启用 IPv4/IPv6 双栈；设为 127.0.0.1 仅限本机访问）",
		"閘道監聽的主機/IP 位址（預設 \"\" 綁定所有 IPv4 網卡，配合 -ipv6 啟用 IPv4/IPv6 雙堆疊；設為 127.0.0.1 僅限本機存取）",
		"Gateway listening host/IP (default \"\" binds all IPv4 interfaces, or IPv4/IPv6 dual-stack with -ipv6; 127.0.0.1 for local only)",
		"ゲートウェイの待受ホスト/IP（既定 \"\" は全 IPv4 インターフェース、-ipv6 でデュアルスタック、127.0.0.1 でローカル限定）",
		"Gateway dinleme ana bilgisayarı/IP'si (varsayılan \"\" tüm IPv4 arayüzlerine bağlanır, -ipv6 ile çift yığın; yalnızca yerel için 127.0.0.1)",
	))
	port := fs.Int("port", defaultPort, i18n.T5(
		"网关 HTTP/WebSocket 监听端口（默认 58900）",
		"閘道 HTTP/WebSocket 監聽連接埠（預設 58900）",
		"Gateway HTTP/WebSocket listening port (default 58900)",
		"ゲートウェイの HTTP/WebSocket 待受ポート（既定 58900）",
		"Gateway HTTP/WebSocket dinleme portu (varsayılan 58900)",
	))
	enableIPv6 := fs.Bool("ipv6", config.GetEnableIPv6(), i18n.T5(
		"启用 IPv4/IPv6 双栈监听，支持 IPv6 局域网/Tailscale/反代/DDNS 直连（默认关闭仅监听 IPv4，环境变量: MULTIGRAVITY_ENABLE_IPV6=1）",
		"啟用 IPv4/IPv6 雙堆疊監聽，支援 IPv6 區域網路/Tailscale/DDNS 直連（預設關閉僅監聽 IPv4，環境變數: MULTIGRAVITY_ENABLE_IPV6=1）",
		"Enable IPv4/IPv6 dual-stack listening for IPv6 LAN/Tailscale/reverse-proxy/DDNS direct access (default: false/IPv4-only, env: MULTIGRAVITY_ENABLE_IPV6=1)",
		"IPv4/IPv6 デュアルスタック待受を有効化（既定: false/IPv4 のみ、環境変数: MULTIGRAVITY_ENABLE_IPV6=1）",
		"IPv6 LAN/Tailscale/DDNS doğrudan erişimi için IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: false/yalnızca IPv4, ortam değişkeni: MULTIGRAVITY_ENABLE_IPV6=1)",
	))
	tlsCfg := config.GetTLSConfig()
	tlsCertFlag := fs.String("tls-cert", tlsCfg.CertFile, i18n.T5(
		"可选原生 HTTPS 证书文件路径 (PEM，与 -tls-key 配合在独立端口启用原生 TLS，免反代，环境变量: MGY_TLS_CERT)",
		"可選原生 HTTPS 憑證檔案路徑 (PEM，與 -tls-key 配合在獨立連接埠啟用原生 TLS，環境變數: MGY_TLS_CERT)",
		"Optional native HTTPS certificate file path (PEM, pair with -tls-key for reverse-proxy-free TLS, env: MGY_TLS_CERT)",
		"ネイティブ HTTPS 証明書ファイルパス (PEM、-tls-key と併用して専用ポートでネイティブ TLS を有効化、環境変数: MGY_TLS_CERT)",
		"İsteğe bağlı yerel HTTPS sertifika dosyası yolu (PEM, yerel TLS için -tls-key ile birlikte kullanılır, ortam değişkeni: MGY_TLS_CERT)",
	))
	tlsKeyFlag := fs.String("tls-key", tlsCfg.KeyFile, i18n.T5(
		"可选原生 HTTPS 私钥文件路径 (PEM，与 -tls-cert 配合，环境变量: MGY_TLS_KEY)",
		"可選原生 HTTPS 私鑰檔案路徑 (PEM，與 -tls-cert 配合，環境變數: MGY_TLS_KEY)",
		"Optional native HTTPS private key file path (PEM, pair with -tls-cert, env: MGY_TLS_KEY)",
		"ネイティブ HTTPS 秘密鍵ファイルパス (PEM、-tls-cert と併用、環境変数: MGY_TLS_KEY)",
		"İsteğe bağlı yerel HTTPS özel anahtar dosyası yolu (PEM, -tls-cert ile birlikte kullanılır, ortam değişkeni: MGY_TLS_KEY)",
	))
	tlsPortFlag := fs.Int("tls-port", tlsCfg.Port, i18n.T5(
		"可选原生 HTTPS 独立监听端口（默认 58943，仅在配置 -tls-cert 与 -tls-key 时启用，环境变量: MGY_TLS_PORT）",
		"可選原生 HTTPS 獨立監聽連接埠（預設 58943，僅在設定 -tls-cert 與 -tls-key 時啟用，環境變數: MGY_TLS_PORT）",
		"Optional dedicated native HTTPS listening port (default 58943, active only when -tls-cert and -tls-key are set, env: MGY_TLS_PORT)",
		"ネイティブ HTTPS 専用待受ポート（既定 58943、-tls-cert と -tls-key の設定時のみ有効、環境変数: MGY_TLS_PORT）",
		"İsteğe bağlı yerel HTTPS dinleme portu (varsayılan 58943, yalnızca -tls-cert ve -tls-key ayarlandığında etkin, ortam değişkeni: MGY_TLS_PORT)",
	))
	printQR := fs.Bool("qr", false, i18n.T5(
		"启动时是否输出配对二维码（默认: 未配对时自动输出，已配对时默认隐藏）",
		"啟動時是否輸出配對 QR Code（預設: 未配對時自動輸出，已配對時預設隱藏）",
		"Print pairing QR code on startup (default: auto for unpaired, hidden when paired)",
		"起動時にペアリング QR コードを出力（既定: 未ペアリング時は自動出力、ペアリング済み時は非表示）",
		"Başlangıçta eşleştirme QR kodunu yazdır (varsayılan: eşleşmemişken otomatik, eşleşmişken gizli)",
	))
	pollSec := fs.Int("poll", 5, i18n.T5(
		"探测本地 Antigravity 实例与健康检查的轮询间隔秒数（默认 5 秒）",
		"偵測本機 Antigravity 實例與健康檢查的輪詢間隔秒數（預設 5 秒）",
		"Polling interval in seconds for Antigravity health checks (default 5s)",
		"ローカル Antigravity インスタンス検知とヘルスチェックのポーリング間隔（秒、既定 5 秒）",
		"Antigravity durum kontrolleri için yoklama aralığı (saniye, varsayılan 5 sn)",
	))
	publicURLFlag := fs.String("public-url", config.GetPublicURL(), i18n.T5(
		"反向代理或外部直连完整地址 (如 https://agy.example.com 或 https://agy.example.com:8443，环境变量: MULTIGRAVITY_PUBLIC_URL)",
		"反向代理或外部直連完整位址 (如 https://agy.example.com 或 https://agy.example.com:8443，環境變數: MULTIGRAVITY_PUBLIC_URL)",
		"External reverse-proxy or direct HTTPS URL (e.g. https://agy.example.com:8443, env: MULTIGRAVITY_PUBLIC_URL)",
		"リバースプロキシまたは外部直結の完全 URL (例: https://agy.example.com:8443、環境変数: MULTIGRAVITY_PUBLIC_URL)",
		"Ters proxy veya doğrudan dış erişim tam URL'si (örn. https://agy.example.com:8443, ortam: MULTIGRAVITY_PUBLIC_URL)",
	))
	ddnsHost := fs.String("ddns", os.Getenv("DDNS_HOST"), i18n.T5(
		"可选 DDNS 域名，用于反向代理或原生 HTTPS 外部直连（推荐改用 -public-url）",
		"可選 DDNS 網域，用於反向代理或原生 HTTPS 外部直連（建議改用 -public-url）",
		"Optional DDNS hostname for reverse proxy or native HTTPS direct access (prefer -public-url)",
		"リバースプロキシまたはネイティブ HTTPS 用の DDNS ホスト名（-public-url 推奨）",
		"Ters proxy veya yerel HTTPS erişimi için isteğe bağlı DDNS alan adı (-public-url önerilir)",
	))
	trustLAN := fs.Bool("trust-lan", config.GetTrustLAN(), i18n.T5(
		"是否信任局域网访问（允许免配对直接使用，默认: 需配对码）",
		"是否信任區域網路存取（允許免配對直接使用，預設: 需配對碼）",
		"Trust LAN access without pairing code (default: false, pairing code required)",
		"ペアリングコードなしで LAN アクセスを信頼（既定: false、ペアリングコード必須）",
		"Eşleştirme kodu olmadan yerel ağ erişimine güven (varsayılan: false, eşleştirme kodu gerekir)",
	))
	preventSleepDefault := !envDisabled("MGY_PREVENT_SLEEP") && !envDisabled("MULTIGRAVITY_PREVENT_SLEEP")
	preventSleep := fs.Bool("prevent-sleep", preventSleepDefault, i18n.T5(
		"仅在有活跃 Antigravity 任务时自动阻止宿主机空闲休眠（默认开启，MGY_PREVENT_SLEEP=0 可关闭）",
		"僅在有活躍 Antigravity 任務時自動阻止主機閒置休眠（預設開啟，MGY_PREVENT_SLEEP=0 可關閉）",
		"Prevent host idle sleep only while Antigravity sessions are running (default: true, env: MGY_PREVENT_SLEEP=0 to disable)",
		"アクティブな Antigravity セッション実行中のみホストのスリープを防止（既定: true、MGY_PREVENT_SLEEP=0 で無効化）",
		"Yalnızca aktif Antigravity oturumları çalışırken bilgisayarın uyku moduna geçmesini engelle (varsayılan: true, kapatmak için MGY_PREVENT_SLEEP=0)",
	))
	langFlag := fs.String("lang", "", i18n.T5(
		"界面与终端语言 (zh/zh-Hant/en/ja/tr，默认自适应系统)",
		"介面與終端機語言 (zh/zh-Hant/en/ja/tr，預設自動偵測系統)",
		"Interface and terminal language (zh/zh-Hant/en/ja/tr, defaults to system locale)",
		"表示およびターミナル言語 (zh/zh-Hant/en/ja/tr、既定はシステムロケール自動検出)",
		"Arayüz ve terminal dili (zh/zh-Hant/en/ja/tr, varsayılan olarak sistem dilini kullanır)",
	))
	logFileFlag := fs.String("log-file", firstNonEmptyEnv("MULTIGRAVITY_LOG_FILE", "MGY_LOG_FILE"), i18n.T5(
		"将运行日志追加写入指定文件（自动按 10MB 轮转，适合后台服务模式）",
		"將執行日誌附加寫入指定檔案（自動按 10MB 輪替，適合背景服務模式）",
		"Append runtime logs to the specified file with automatic 10MB rotation (ideal for background service mode)",
		"実行ログを指定ファイルに追記し 10MB ごとに自動ローテーション（バックグラウンドサービス向け）",
		"Çalışma günlüklerini otomatik 10MB döndürme ile belirtilen dosyaya ekle (arka plan servis modu için idealdir)",
	))
	cliFlag := fs.Bool("cli", config.GetAutoStartCLI(), i18n.T5(
		"自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve)，环境变量: MGY_AUTO_START_CLI=1",
		"自動託管啟動 Antigravity CLI (agy --csrf_token=<隨機UUID> remote-control serve)，環境變數: MGY_AUTO_START_CLI=1",
		"Automatically launch and supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve), env: MGY_AUTO_START_CLI=1",
		"Antigravity CLI (agy --csrf_token=<ランダムUUID> remote-control serve) を自動起動・管理、環境変数: MGY_AUTO_START_CLI=1",
		"Antigravity CLI'yi otomatik başlat ve yönet (agy --csrf_token=<rastgele-uuid> remote-control serve, ortam değişkeni: MGY_AUTO_START_CLI=1)",
	))

	// Hub / Node cluster flags
	defaultHeadless := os.Getenv("MGY_HUB_HEADLESS") == "1" || strings.EqualFold(os.Getenv("MGY_HUB_HEADLESS"), "true")
	defaultDiscPort := hub.DefaultDiscoveryPort
	if v := strings.TrimSpace(os.Getenv("MGY_HUB_DISCOVERY_PORT")); v != "" {
		if dp, err := strconv.Atoi(v); err == nil && dp > 0 {
			defaultDiscPort = dp
		}
	}
	hubHeadless := fs.Bool("headless", defaultHeadless, i18n.T5(
		"无头 Hub 模式（不依赖本机 Antigravity 实例，适合 NAS/服务器）",
		"無頭 Hub 模式（不依賴本機 Antigravity 實例，適合 NAS/伺服器）",
		"Headless Hub mode (no local Antigravity LS required, ideal for NAS/server)",
		"ヘッドレス Hub モード（ローカル Antigravity 不要、NAS/サーバー向け）",
		"Headless Hub modu (yerel Antigravity örneği gerektirmez, NAS/sunucu için idealdir)",
	))
	hubNameFlag := fs.String("name", firstNonEmptyEnv("MGY_NODE_NAME", "MGY_HUB_NAME"), i18n.T5(
		"Hub 或节点显示名称（用于会话/项目 [名称] 前缀）",
		"Hub 或節點顯示名稱（用於對話/專案 [名稱] 前綴）",
		"Hub or Node display name (used as [name] prefix in sessions/projects)",
		"Hub またはノードの表示名（セッション/プロジェクトの [名前] プレフィックスに使用）",
		"Hub veya düğüm görünen adı (oturum/proje [ad] öneki olarak kullanılır)",
	))
	hubSecretFlag := fs.String("secret", os.Getenv("MGY_HUB_SECRET"), i18n.T5(
		"Hub 集群共享密钥（局域网同密钥节点自动免密加入）",
		"Hub 叢集共享金鑰（區域網路同金鑰節點自動免密加入）",
		"Shared Hub cluster secret for zero-touch LAN auto-join",
		"LAN 自動参加用の Hub クラスター共有シークレット",
		"Yerel ağda otomatik katılım için paylaşılan Hub küme gizli anahtarı",
	))
	hubNodesFlag := fs.String("nodes", os.Getenv("MGY_HUB_NODES"), i18n.T5(
		"逗号分隔静态节点列表，如 M1=http://192.168.50.12:58900",
		"逗號分隔靜態節點清單，如 M1=http://192.168.50.12:58900",
		"Comma-separated static LAN nodes, e.g. M1=http://192.168.50.12:58900",
		"カンマ区切りの静的 LAN ノード一覧（例: M1=http://192.168.50.12:58900）",
		"Virgülle ayrılmış statik yerel ağ düğümleri, örn. M1=http://192.168.50.12:58900",
	))
	hubURLFlag := fs.String("hub", os.Getenv("MGY_HUB_URL"), i18n.T5(
		"目标 Hub 局域网地址，如 http://192.168.50.10:58900",
		"目標 Hub 區域網路位址，如 http://192.168.50.10:58900",
		"Target Hub LAN URL, e.g. http://192.168.50.10:58900",
		"接続先 Hub の LAN URL（例: http://192.168.50.10:58900）",
		"Hedef Hub yerel ağ adresi, örn. http://192.168.50.10:58900",
	))
	hubCodeFlag := fs.String("code", os.Getenv("MGY_HUB_CODE"), i18n.T5(
		"加入 Hub 的 6 位加入码",
		"加入 Hub 的 6 位加入碼",
		"6-char Hub join code",
		"Hub 参加用の 6 文字参加コード",
		"Hub'a katılmak için 6 karakterli katılım kodu",
	))
	discPortFlag := fs.Int("discovery-port", defaultDiscPort, i18n.T5(
		"局域网 UDP 发现端口（默认 58901）",
		"區域網路 UDP 探索連接埠（預設 58901）",
		"LAN UDP discovery port (default 58901)",
		"LAN UDP 自動検出ポート（既定 58901）",
		"Yerel ağ UDP keşif portu (varsayılan 58901)",
	))
	noDiscFlag := fs.Bool("no-discovery", false, i18n.T5(
		"关闭局域网 UDP 自动发现",
		"關閉區域網路 UDP 自動探索",
		"Disable LAN UDP auto-discovery",
		"LAN UDP 自動検出を無効化",
		"Yerel ağ UDP otomatik keşfini kapat",
	))
	_ = fs.Parse(args)

	hubCfg := hubLaunchConfig{
		Mode:             mode,
		Headless:         mode == modeHub && *hubHeadless,
		HubName:          strings.TrimSpace(*hubNameFlag),
		NodeName:         strings.TrimSpace(*hubNameFlag),
		Secret:           strings.TrimSpace(*hubSecretFlag),
		JoinCode:         strings.TrimSpace(*hubCodeFlag),
		HubURL:           strings.TrimSpace(*hubURLFlag),
		DiscoveryPort:    *discPortFlag,
		DisableDiscovery: *noDiscFlag,
	}
	if strings.TrimSpace(*hubNodesFlag) != "" {
		hubCfg.StaticNodes = append(hubCfg.StaticNodes, strings.TrimSpace(*hubNodesFlag))
	}
	// If standalone mgy is explicitly launched with -hub / -code, enable node agent cleanly.
	if hubCfg.Mode == modeStandalone && (hubCfg.HubURL != "" || hubCfg.JoinCode != "") {
		hubCfg.Mode = modeNode
	}

	if *langFlag != "" {
		i18n.SetLang(*langFlag)
	}

	qrExplicitlySet := false
	cliExplicitlySet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "qr":
			qrExplicitlySet = true
		case "cli":
			cliExplicitlySet = true
		}
	})
	if cliExplicitlySet && *cliFlag && firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET") == "" {
		_ = os.Setenv("MGY_PREFER_TARGET", "cli")
	}
	if envQR := os.Getenv("MULTIGRAVITY_QR"); envQR != "" && !qrExplicitlySet {
		if envQR == "1" || strings.ToLower(envQR) == "true" || strings.ToLower(envQR) == "yes" {
			*printQR = true
			qrExplicitlySet = true
		} else if envQR == "0" || strings.ToLower(envQR) == "false" || strings.ToLower(envQR) == "no" {
			*printQR = false
			qrExplicitlySet = true
		}
	}

	backgroundService := qrExplicitlySet && !*printQR
	if logFilePath := strings.TrimSpace(*logFileFlag); logFilePath != "" {
		rotLog, logErr := logx.NewRotatingFileWriter(logFilePath, logx.DefaultLogMaxBytes)
		if logErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️  Failed to open log file %s: %v\n", logFilePath, logErr)
		} else {
			defer rotLog.Close()
			logx.Init(logx.ResolveLogOutput(os.Stderr, rotLog, backgroundService))
		}
	}

	// Bind the TCP listener BEFORE touching ~/.multigravity/admin_token or starting background workers,
	// so a duplicate `mgy` launch fails fast without mutating or rotating credentials owned by the running instance.
	// Defaults to IPv4-only ("tcp4"); opt-in `-ipv6` / MULTIGRAVITY_ENABLE_IPV6=1 (or explicit IPv6 -host) binds dual-stack ("tcp").
	listenNet, listenAddr, ipv6Active := resolveListenSpec(*host, *port, *enableIPv6)
	rawListener, err := net.Listen(listenNet, listenAddr)
	if err != nil {
		log.Fatalf("❌ Failed to bind server address %s (%s): %v", listenAddr, listenNet, err)
	}
	defer rawListener.Close()

	// Optional dedicated native HTTPS listener (when both -tls-cert and -tls-key are configured).
	// Kept on its own port (default 58943) so local CLI (`mgy pair/list/clear`), LAN HTTP, and tunnels remain untouched.
	tlsCertPath := strings.TrimSpace(*tlsCertFlag)
	tlsKeyPath := strings.TrimSpace(*tlsKeyFlag)
	var (
		rawTLSListener net.Listener
		nativeTLSConf  *tls.Config
		tlsListenAddr  string
	)
	if (tlsCertPath != "") != (tlsKeyPath != "") {
		log.Fatalf("❌ Both -tls-cert (MGY_TLS_CERT) and -tls-key (MGY_TLS_KEY) must be configured together")
	}
	if tlsCertPath != "" && tlsKeyPath != "" {
		if *tlsPortFlag <= 0 || *tlsPortFlag > 65535 {
			log.Fatalf("❌ Invalid -tls-port %d (must be 1..65535)", *tlsPortFlag)
		}
		if *tlsPortFlag == *port {
			log.Fatalf("❌ -tls-port (%d) must differ from HTTP -port (%d) so local CLI and LAN HTTP remain reachable", *tlsPortFlag, *port)
		}
		var tlsErr error
		nativeTLSConf, tlsErr = newReloadingTLSConfig(tlsCertPath, tlsKeyPath, tlsCertStatInterval)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to initialize native TLS: %v", tlsErr)
		}
		var tlsNet string
		tlsNet, tlsListenAddr, _ = resolveListenSpec(*host, *tlsPortFlag, *enableIPv6)
		rawTLSListener, tlsErr = net.Listen(tlsNet, tlsListenAddr)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to bind native TLS address %s (%s): %v", tlsListenAddr, tlsNet, tlsErr)
		}
		defer rawTLSListener.Close()
	}

	if _, _, err := auth.EnsureAdminToken(true); err != nil {
		log.Fatalf("❌ Failed to initialize MULTIGRAVITY_ADMIN_TOKEN: %v", err)
	}

	// 1. Initialize Inspector (actual background polling is started on-demand per active engine config)
	insp := inspector.NewInspector(time.Duration(*pollSec) * time.Second)
	preferCLI := strings.EqualFold(firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET"), "cli")

	// 2. Initialize Reverse Proxy & WebSocket handler
	p := proxy.NewProxy(insp)
	p.SetGatewayVersion(Version)
	p.SetUpstreamLaunchConfig(proxy.UpstreamLaunchConfig{
		Headless:           hubCfg.Headless,
		DesktopProxyLoader: cockpit.LoadDesktopLaunchOptions,
	})
	restartCh := make(chan string, 1)
	p.SetSelfRestartFunc(func(binaryPath string) {
		select {
		case restartCh <- binaryPath:
		default:
		}
	}, detectSelfRestartMode(context.Background()))

	// 3. Initialize Auth Store & Pairing Manager
	authStorePath := os.Getenv("AUTH_STORE_PATH")
	authStore, err := auth.NewAuthStore(authStorePath)
	if err != nil {
		log.Fatalf("❌ Failed to initialize auth store: %v", err)
	}
	defer authStore.Close()

	netAddrs := auth.DetectNetworkAddresses()
	qrHost := netAddrs.LANIPv4
	if qrHost == "" {
		qrHost = "127.0.0.1"
	}
	if *host != "" && *host != "0.0.0.0" && *host != "::" && *host != "[::]" {
		qrHost = *host
	}
	var extraHosts []string
	if netAddrs.LANIPv4 != "" && netAddrs.LANIPv4 != qrHost {
		extraHosts = append(extraHosts, netAddrs.LANIPv4)
	}

	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, qrHost, *port, false)
	defer authHandler.Close()
	authHandler.SetEndpoints(netAddrs.LANIPv4, *ddnsHost)
	adminConsole, adminErr := auth.NewAdminConsole(config.GetDataDir(), authHandler, *port, Version)
	if adminErr != nil {
		slog.Warn("⚠️  Failed to initialize /admin console", "err", adminErr)
	} else {
		defer adminConsole.Close()
	}
	authHandler.SetOnDevicePaired(func(_ auth.PairedDevice, _ int) {
		maybePrintFirstPairCommunityHint(
			os.Stdout,
			updater.RepoFromEnv(),
			isStdoutInteractiveTTY(),
			time.Now(),
			filepath.Join(config.GetDataDir(), cliHintsStateFilename),
			os.Getenv,
		)
	})

	gatewayName := config.DefaultGatewayName()
	if hubCfg.Mode == modeHub && hubCfg.HubName != "" {
		gatewayName = hubCfg.HubName
	} else if hubCfg.Mode == modeNode && hubCfg.NodeName != "" {
		gatewayName = hubCfg.NodeName
	}
	var gatewayID string
	if e2eeID, eErr := e2ee.LoadOrCreateIdentity(config.GetDataDir()); eErr != nil {
		slog.Warn(i18n.T5(
			"⚠️  初始化 E2EE 密钥失败，中继加密将不可用",
			"⚠️  初始化 E2EE 金鑰失敗，中繼加密將無法使用",
			"⚠️  Failed to initialize E2EE identity",
			"⚠️  E2EE 鍵の初期化に失敗しました（リレー暗号化は利用不可）",
			"⚠️  E2EE kimliği başlatılamadı, Relay şifrelemesi kullanılamayacak",
		), "err", eErr)
		gatewayID = e2ee.LoadOrCreateFallbackGatewayID(config.GetDataDir())
	} else {
		auth.SetDefaultE2EEPubKey(e2eeID.PublicKeyB64())
		authHandler.SetE2EEIdentity(e2eeID)
		gatewayID = e2eeID.GatewayID()
	}
	authHandler.SetGatewayIdentity(gatewayID, gatewayName)
	p.SetGatewayIdentity(gatewayID, gatewayName)

	qrPort := *port
	qrSSL := false

	// Apply explicit -public-url / MULTIGRAVITY_PUBLIC_URL if /admin has not overridden it.
	if pubRaw := strings.TrimRight(strings.TrimSpace(*publicURLFlag), "/"); pubRaw != "" {
		if authHandler.PublicURL() == "" {
			if !strings.Contains(pubRaw, "://") {
				pubRaw = "https://" + pubRaw
			}
			authHandler.SetPublicAccess(pubRaw, true)
		}
	}
	effectivePublicURL := authHandler.PublicURL()
	if effectivePublicURL != "" {
		raw := effectivePublicURL
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		if u, uErr := url.Parse(raw); uErr == nil && u.Hostname() != "" {
			qrHost = strings.Trim(u.Hostname(), "[]")
			qrSSL = strings.EqualFold(u.Scheme, "https")
			if pStr := u.Port(); pStr != "" {
				if pVal, pErr := strconv.Atoi(pStr); pErr == nil && pVal > 0 && pVal <= 65535 {
					qrPort = pVal
				}
			} else if qrSSL {
				qrPort = 443
			} else {
				qrPort = 80
			}
			extraHosts = nil
			if netAddrs.LANIPv4 != "" && !strings.EqualFold(netAddrs.LANIPv4, qrHost) {
				extraHosts = append(extraHosts, netAddrs.LANIPv4)
			}
		}
	}

	// Optional E2EE hardening for reverse-proxy deployments (MGY_FORCE_E2EE=1)
	forceE2EE := config.GetForceE2EE()
	strictReplay := config.GetStrictE2EEReplay()
	authHandler.SetForceE2EE(forceE2EE)

	// 4. Initialize Push Notification & Background Watcher
	notifCfg := config.GetNotificationConfig()
	watcherCtx, cancelWatcher := context.WithCancel(context.Background())
	proxy.StartInboxJanitor(watcherCtx.Done())
	defer cancelWatcher()

	// Desktop focus watcher, Inspector, CLISupervisor, Watcher & QuotaAlerter are started on-demand by engineCtrl.

	// Periodically cleanup expired pairing sessions
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				pairingMgr.CleanupExpired()
			case <-watcherCtx.Done():
				return
			}
		}
	}()

	notif := notifier.NewNotifier(notifCfg)
	notif.SetGatewayIdentity(gatewayID, gatewayName)
	p.SetNotificationSink(notif)
	alertPrefsStore := notifier.NewAlertPreferencesStore(filepath.Join(config.GetDataDir(), "notification_prefs.json"))
	notif.SetAlertPreferencesStore(alertPrefsStore)
	if cacheMode := notifier.CacheMissAlertMode(); cacheMode != notifier.CacheMissModeOff {
		cacheAuditStatePath := notifier.ResolveCacheMissAuditStatePath(config.GetDataDir())
		cacheAuditReportPath := notifier.ResolveCacheMissAuditReportPath(config.GetDataDir())
		cacheAuditor := notifier.NewCacheMissShadowAuditor(cacheAuditStatePath, cacheAuditReportPath)
		notif.SetCacheMissAuditor(cacheAuditor)
		if err := cacheAuditor.EnsureReport(); err != nil {
			slog.Warn("[CacheMissShadow] Failed to initialize observation report", "path", cacheAuditReportPath, "err", err)
		} else if cacheMode == notifier.CacheMissModeShadow {
			slog.Info("[CacheMissShadow] 🕵️ 缓存连续未命中提醒已切入影子审计模式（仅后台审计并输出报告，不向用户推送）",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		} else {
			slog.Info("[CacheMissShadow] 缓存连续未命中提醒已启用实推模式并同步审计",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		}
	}
	p.SetDeviceIDResolver(func(r *http.Request) string {
		return resolvePairedStreamDeviceID(r, authStore)
	})
	if pushStore, storeErr := notifier.NewPushDeviceStore(notifCfg.PushStorePath); storeErr != nil {
		slog.Warn(i18n.T5(
			"⚠️  初始化设备推送存储失败",
			"⚠️  初始化裝置推播儲存失敗",
			"⚠️  Failed to initialize device push storage",
			"⚠️  デバイスプッシュストレージの初期化に失敗しました",
			"⚠️  Cihaz bildirim deposu başlatılamadı",
		), "err", storeErr)
	} else {
		notif.AttachPushStore(pushStore)
		if notifCfg.APNSEnabled {
			var apnsClient *notifier.APNsRelayClient
			if notifCfg.APNSKeyPath != "" && notifCfg.APNSKeyID != "" && notifCfg.APNSTeamID != "" {
				directClient, derr := notifier.NewAPNsDirectClient(notifCfg.APNSKeyPath, notifCfg.APNSKeyID, notifCfg.APNSTeamID, notifCfg.APNSBundleID, pushStore)
				if derr != nil {
					slog.Warn("[APNs] ⚠️ 初始化直连 APNs 客户端失败，回退至中继模式", "err", derr)
				} else {
					apnsClient = directClient
					slog.Info("[APNs] 🔔 已启用 Apple APNs 直连推送（零第三方中转）", "team_id", notifCfg.APNSTeamID, "key_id", notifCfg.APNSKeyID, "bundle_id", notifCfg.APNSBundleID)
				}
			}
			if apnsClient == nil && notifCfg.APNSRelayURL != "" {
				apnsClient = notifier.NewAPNsRelayClient(notifCfg.APNSRelayURL, pushStore)
			}
			if apnsClient != nil {
				notif.AttachAPNsClient(apnsClient, notifCfg.LiveActivityPushEnabled)
				if la := notif.LiveActivity(); la != nil {
					la.SetDetailsPreprocessor(func(ctx context.Context, details *proxy.TrajectoryDetails, fallbackLang string) {
						p.EnsureLiveTextTranslatedForLiveActivity(ctx, details, fallbackLang)
					})
					la.SetActiveStreamChecker(p.HasActiveDeviceStream)
				}
			}
		}
		if wpClient, wpErr := notifier.NewWebPushClient(notifCfg.WebPushVAPIDPath, notifCfg.WebPushStorePath, notifCfg.WebPushSubject); wpErr != nil {
			slog.Warn("[WebPush] ⚠️ 初始化 Web Push VAPID 失败", "err", wpErr)
		} else {
			notif.AttachWebPushClient(wpClient)
			slog.Info("[WebPush] 🔔 标准 Web Push (VAPID) 已就绪（支持 iOS 主屏 PWA / 浏览器锁屏推送）", "subscriptions", wpClient.Count())
		}
		authStore.SetOnDeviceRemoved(func(deviceID string) {
			pushStore.RemoveDevice(deviceID)
			if wp := notif.WebPushClient(); wp != nil {
				wp.RemoveByDeviceID(deviceID)
			}
		})
		authStore.SetOnClearAll(func() {
			pushStore.ClearAll()
		})
	}

	var powerGuard *power.Guard
	if *preventSleep {
		g := power.NewGuard(nil, power.DefaultReleaseGrace)
		if g.Available() {
			powerGuard = g
			powerGuard.WatchContext(watcherCtx)
			defer powerGuard.Close()
			slog.Info("[Power] 🔋 任务期自动防休眠已就绪（空闲 2m 自动释放，MGY_PREVENT_SLEEP=0 可关闭）", "backend", powerGuard.BackendName())
		}
	}

	// 4.5. Initialize Multi-Engine Runtime Controller, Hub Manager, or Node Agent
	initialEnginesCfg, _, _, _ := auth.NormalizeEngineConfig(auth.AdminConsoleConfig{}, true)
	if adminConsole != nil {
		initialEnginesCfg = adminConsole.EngineConfig()
	}
	engineCtrl := newEngineRuntimeController(engineRuntimeDeps{
		RootCtx:         watcherCtx,
		Headless:        hubCfg.Headless,
		CLIFlag:         *cliFlag,
		PreferCLI:       preferCLI,
		CLIBinPath:      config.GetCLIBinaryPath(),
		DataDir:         config.GetDataDir(),
		LocalBridgeHost: rawListener.Addr().(*net.TCPAddr).IP.String(),
		LocalBridgePort: rawListener.Addr().(*net.TCPAddr).Port,
		Inspector:       insp,
		Proxy:           p,
		Notifier:        notif,
		PowerGuard:      powerGuard,
		Version:         Version,
		QuotaEnabled:    !envDisabled("QUOTA_ALERT_ENABLED"),
	}, initialEnginesCfg)
	defer engineCtrl.Shutdown()
	if adminConsole != nil {
		adminConsole.SetEngineHooks(engineCtrl.Preflight, engineCtrl.TakeoverChatGPT, engineCtrl.ApplyConfig)
	}
	ensureWatcherStarted := func() {
		engineCtrl.RequestAntigravityWatcher()
	}

	lanAdvertiseURL := ""
	if netAddrs.LANIPv4 != "" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(netAddrs.LANIPv4, strconv.Itoa(*port)))
	} else if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(h, strconv.Itoa(*port)))
	}

	listenLoopback := auth.IsListenAddrLoopback(*host)
	disableDiscovery := hubCfg.DisableDiscovery || envDisabled("MGY_DISCOVERY") || os.Getenv("MGY_DISABLE_DISCOVERY") == "1" || strings.EqualFold(os.Getenv("MGY_DISABLE_DISCOVERY"), "true")

	var hubMgr *hub.Hub
	var nodeAgent *hub.NodeAgent
	if hubCfg.Mode == modeHub {
		hm, hErr := hub.NewHub(hub.Options{
			HubID:            gatewayID,
			HubName:          gatewayName,
			Headless:         hubCfg.Headless,
			LocalPort:        *port,
			DataDir:          config.GetDataDir(),
			Secret:           hubCfg.Secret,
			StaticNodes:      hubCfg.StaticNodes,
			DiscoveryPort:    hubCfg.DiscoveryPort,
			DisableDiscovery: disableDiscovery,
			AdvertiseURL:     lanAdvertiseURL,
			Proxy:            p,
			Inspector:        insp,
			Notifier:         notif,
		})
		if hErr != nil {
			log.Fatalf("❌ Failed to initialize Hub manager: %v", hErr)
		}
		hubMgr = hm
		proxy.SetHubDraftChangeSink(hubMgr.BroadcastDraftEvent)
		defer hubMgr.Stop()
	} else {
		passiveStandalone := hubCfg.Mode == modeStandalone
		na, nErr := hub.NewNodeAgent(hub.NodeAgentOptions{
			DataDir:           config.GetDataDir(),
			NodeName:          gatewayName,
			HTTPPort:          *port,
			AdvertiseBaseURL:  lanAdvertiseURL,
			Version:           Version,
			HubURL:            hubCfg.HubURL,
			HubSecret:         hubCfg.Secret,
			JoinCode:          hubCfg.JoinCode,
			DiscoveryPort:     hubCfg.DiscoveryPort,
			DisableDiscovery:  disableDiscovery,
			ListenLoopback:    listenLoopback,
			PassiveStandalone: passiveStandalone,
			IsLSHealthy: func() bool {
				es := engineCtrl.BuildEnginesStatus()
				return (es.Antigravity.Enabled && es.Antigravity.Healthy) || (es.ChatGPT.Enabled && es.ChatGPT.Healthy)
			},
			EnabledEngines:   engineCtrl.EnabledEngines,
			Notifier:         notif,
			OnRelayActivated: ensureWatcherStarted,
		})
		if nErr != nil {
			log.Fatalf("❌ Failed to initialize Node agent: %v", nErr)
		}
		nodeAgent = na
	}

	var pushSummary string
	if !hubCfg.Headless {
		notif.SetWebAlertEventSink(func(ev notifier.WebAlertEvent) {
			if ev.Forwarded {
				return
			}
			enriched := p.EnrichAlert(ev.Kind, ev.CascadeID, ev.Title, ev.Body)
			enriched.EventID = strings.TrimSpace(ev.EventID)
			p.BroadcastAlertEventWithMeta(enriched)
			if hubMgr != nil {
				srcNode := strings.TrimSpace(ev.SourceNodeID)
				if srcNode == "" {
					srcNode = hub.LocalNodeID
				}
				hubMgr.EmitAlertWithID(
					srcNode,
					enriched.Kind,
					enriched.CascadeID,
					ev.EventID,
					enriched.Title,
					enriched.Body,
					enriched.ConversationTitle,
					enriched.WorkspaceName,
					enriched.Summary,
					enriched.StepCount,
				)
			}
		})
	} else if hubMgr != nil {
		notif.SetWebAlertEventSink(func(ev notifier.WebAlertEvent) {
			if ev.Forwarded {
				return
			}
			hubMgr.EmitAlertWithID(ev.SourceNodeID, ev.Kind, ev.CascadeID, ev.EventID, ev.Title, ev.Body, "", "", "", 0)
		})
	}
	if !hubCfg.Headless && (notif.IsEnabled() || notif.CanActivateDynamically()) {
		ensureWatcherStarted()

		var pushes []string
		if apns := notif.APNsClient(); apns != nil {
			if cnt := apns.Store().ActiveDeviceCount(); cnt > 0 {
				pushes = append(pushes, i18n.Sprintf5(
					"APNs 原生 (%d 台 iOS)",
					"APNs 原生 (%d 台 iOS)",
					"APNs Native (%d iOS device(s))",
					"APNs ネイティブ (%d 台の iOS)",
					"Yerel APNs (%d iOS cihazı)",
					cnt,
				))
			} else {
				pushes = append(pushes, i18n.T5(
					"APNs 原生 (等待 iOS 设备注册)",
					"APNs 原生 (等待 iOS 裝置註冊)",
					"APNs Native (Waiting for iOS device registration)",
					"APNs ネイティブ (iOS デバイス登録待ち)",
					"Yerel APNs (iOS cihaz kaydı bekleniyor)",
				))
			}
		}
		if notifCfg.FCMEnabled {
			pushes = append(pushes, "FCM (Android)")
		}
		if len(pushes) > 0 {
			pushSummary = strings.Join(pushes, " + ")
		}
	} else if !hubCfg.Headless && (powerGuard != nil || notif.IsCacheMissMonitoringActive()) {
		// Notifications disabled, still run lightweight watcher to drive sleep guard and/or shadow cache-miss audit.
		ensureWatcherStarted()
	}
	if pushSummary == "" {
		if hubCfg.Mode == modeNode {
			pushSummary = i18n.T5(
				"转发至统一 Hub 推送",
				"轉發至統一 Hub 推播",
				"Relayed via AnGe-Gravity Hub",
				"統合 Hub 経由でプッシュ通知",
				"AnGe-Gravity Hub üzerinden iletilir",
			)
		} else {
			pushSummary = i18n.T5(
				"未配置 (支持 APNs / FCM)",
				"未設定 (支援 APNs / FCM)",
				"Not configured (Supports APNs / FCM)",
				"未設定 (APNs / FCM 対応)",
				"Yapılandırılmadı (APNs / FCM destekler)",
			)
		}
	}
	if notifCfg.PushRedact {
		pushSummary += i18n.T5(
			" [隐私脱敏]",
			" [隱私去識別化]",
			" [Redacted]",
			" [プライバシー保護]",
			" [Gizlilik Maskeli]",
		)
	}

	// 5. Web frontend handler
	webHandler := web.Handler()

	// Start only the background components corresponding to the active engine configuration.
	engineCtrl.ApplyConfig(initialEnginesCfg)

	authPolicy := auth.AuthPolicy{
		ListenLoopback: listenLoopback,
		TrustLAN:       *trustLAN,
	}
	if adminConsole != nil {
		authPolicy.AdminSessionValidator = adminConsole.HasValidSession
	}
	if hubMgr != nil {
		authPolicy.HubTokenValidator = hubMgr.ValidateHubAuthToken
	} else if nodeAgent != nil {
		authPolicy.HubTokenValidator = nodeAgent.ValidateHubRequestToken
	}
	authHandler.SetAuthPolicy(authPolicy)

	if auth.AuthDisabledRequested() && !authPolicy.ListenLoopback {
		log.Fatalf("AUTH_DISABLED is only allowed when the gateway is bound strictly to loopback")
	}

	// 6 & 7. Build combined Root Router with Middleware
	wsDialHost := "127.0.0.1"
	if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		wsDialHost = h
	}
	localWSAddr := net.JoinHostPort(wsDialHost, strconv.Itoa(*port))

	// When MGY_FORCE_E2EE=1 wraps the main HTTP server, bind an isolated loopback-only listener for
	// e2ee.HandleWS internal decrypted WS dialing so HandleWS's injected X-Forwarded-Proto header is
	// never rejected with 426 by ForceE2EE middleware.
	var (
		innerWSListener net.Listener
		innerWSServer   *http.Server
	)
	if forceE2EE {
		var lErr error
		innerWSListener, lErr = net.Listen("tcp4", "127.0.0.1:0")
		if lErr != nil {
			log.Fatalf("❌ Failed to bind internal E2EE WS loopback listener: %v", lErr)
		}
		defer innerWSListener.Close()
		localWSAddr = innerWSListener.Addr().String()
	}

	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), webHandler, authPolicy, routerOptions{
		LocalWSAddr:    func() string { return localWSAddr },
		HubMgr:         hubMgr,
		NodeAgent:      nodeAgent,
		StrictReplay:   strictReplay,
		QuotaAlerterFn: engineCtrl.ActiveQuotaAlerter,
		AdminConsole:   adminConsole,
		CodexService:   engineCtrl.CodexService(),
		EngineConfigFn: engineCtrl.Config,
		Notifier:       notif,
	})

	mainHandler := router
	if forceE2EE {
		mainHandler = wrapForceE2EEHandler(router, false)
	}

	server := &http.Server{
		Addr:    listenAddr,
		Handler: mainHandler,
		// SEC-6: ReadHeaderTimeout and MaxHeaderBytes prevent Slowloris & header memory amplification.
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10,
		// ReadTimeout and WriteTimeout are intentionally 0 (disabled) to avoid cutting off
		// WebSocket and SSE long-lived connections. Non-streaming JSON handlers apply per-request
		// read deadlines via http.ResponseController.
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	trustedProxyCheck := func(a net.Addr) bool {
		return a != nil && auth.IsTrustedProxyPeer(a.String())
	}

	var (
		tlsServer   *http.Server
		tlsListener net.Listener
	)
	if rawTLSListener != nil && nativeTLSConf != nil {
		tlsServer = &http.Server{
			Addr:              tlsListenAddr,
			Handler:           mainHandler,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
		tlsAdaptive := netutil.NewAdaptiveListener(rawTLSListener)
		tlsAdaptive.TrustedProxyCheck = trustedProxyCheck
		tlsListener = tls.NewListener(tlsAdaptive, nativeTLSConf)
		defer tlsListener.Close()
	}

	if innerWSListener != nil {
		innerWSServer = &http.Server{
			Handler:           router,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
	}

	// Wrap the early-bound TCP listener with AdaptiveListener to support transparent PROXY protocol v1/v2 extraction
	// from loopback and MULTIGRAVITY_TRUSTED_PROXIES while preserving direct LAN / private network compatibility.
	listener := netutil.NewAdaptiveListener(rawListener)
	listener.TrustedProxyCheck = trustedProxyCheck
	defer listener.Close()

	// Graceful shutdown channel
	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()
	if tlsServer != nil && tlsListener != nil {
		go func() {
			if err := tlsServer.Serve(tlsListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				log.Fatalf("Native TLS server error: %v", err)
			}
		}()
	}
	if innerWSServer != nil {
		go func() {
			if err := innerWSServer.Serve(innerWSListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				slog.Warn("[E2EE] Internal WS loopback server exited", "err", err)
			}
		}()
	}

	// Brief pause to allow initial upstream detection (give newly launched managed CLI a short warmup window)
	if curCliSup := engineCtrl.CLISupervisor(); curCliSup != nil && !hubCfg.Headless {
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if cur := insp.Current(); cur != nil && cur.IsHealthy {
				break
			}
			st := curCliSup.Status().State
			if st == inspector.CLISupervisorBinaryMissing || st == inspector.CLISupervisorStandby {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
	} else {
		time.Sleep(100 * time.Millisecond)
	}

	// Start Hub discovery/probing or Node LAN responder & registration after listener is live
	var startupDiscovered []hub.DiscoveredNode
	if hubMgr != nil {
		hubMgr.Start(watcherCtx)
		if !disableDiscovery {
			scanCtx, scanCancel := context.WithTimeout(watcherCtx, 1500*time.Millisecond)
			startupDiscovered = hubMgr.ScanLAN(scanCtx, 1200*time.Millisecond)
			scanCancel()
		}
	}
	if nodeAgent != nil {
		nodeAgent.Start(watcherCtx)
	}

	var cliStatus *inspector.CLISupervisorStatus
	if curCliSup := engineCtrl.CLISupervisor(); curCliSup != nil {
		st := curCliSup.Status()
		cliStatus = &st
	}
	externalCLIConflictPIDs := insp.ExternalCLIMissingCSRFPIDs()
	upstreamDesc := formatUpstreamBannerDesc(hubCfg.Headless, insp.Current(), insp.LastFailureReason(), cliStatus)
	cliConflictNotice := formatCLIConflictBanner(hubCfg.Headless, insp.Current(), insp.LastFailureReason(), cliStatus, externalCLIConflictPIDs)

	lanDisplay := netAddrs.LANIPv4
	if lanDisplay == "" && qrHost != "127.0.0.1" && !strings.Contains(qrHost, ":") {
		lanDisplay = qrHost
	}
	lanURL := "-"
	if lanDisplay != "" {
		lanURL = fmt.Sprintf("http://%s:%d", lanDisplay, *port)
	}

	deviceCount := len(authStore.ListDevices())
	deviceDesc := i18n.T5("0 台", "0 台", "0 devices", "0 台", "0 cihaz")
	if deviceCount > 0 {
		deviceDesc = i18n.Sprintf5("%d 台已配对", "%d 台已配對", "%d device(s) paired", "%d 台ペアリング済み", "%d cihaz eşleştirildi", deviceCount)
	}

	// 打印清爽紧凑的启动看板
	fmt.Println()
	fmt.Printf("  AnGe-Gravity (aggy) v%s\n", Version)
	fmt.Println("  --------------------------------------------------")
	fmt.Print(i18n.Sprintf5(
		"  ➜  本地访问:   http://127.0.0.1:%d (免配对)\n",
		"  ➜  本機存取:   http://127.0.0.1:%d (免配對)\n",
		"  ➜  Local:        http://127.0.0.1:%d (No pairing needed)\n",
		"  ➜  ローカル:     http://127.0.0.1:%d (ペアリング不要)\n",
		"  ➜  Yerel:        http://127.0.0.1:%d (Eşleştirme gerekmez)\n",
		*port,
	))
	fmt.Print(i18n.Sprintf5(
		"  ➜  网页配置台: http://127.0.0.1:%d/admin\n",
		"  ➜  網頁設定台: http://127.0.0.1:%d/admin\n",
		"  ➜  Web Admin:    http://127.0.0.1:%d/admin\n",
		"  ➜  管理画面:     http://127.0.0.1:%d/admin\n",
		"  ➜  Web Yönetimi: http://127.0.0.1:%d/admin\n",
		*port,
	))
	if lanURL != "-" {
		if authPolicy.TrustLAN {
			fmt.Print(i18n.Sprintf5(
				"  ➜  局域网络:   %s (已信任免配对)\n",
				"  ➜  區域網路:   %s (已信任免配對)\n",
				"  ➜  LAN:          %s (Trusted, no pairing needed)\n",
				"  ➜  LAN:          %s (信頼済み・ペアリング不要)\n",
				"  ➜  Yerel Ağ:     %s (Güvenilir, eşleştirme gerekmez)\n",
				lanURL,
			))
		} else {
			fmt.Print(i18n.Sprintf5(
				"  ➜  局域网络:   %s (需配对码)\n",
				"  ➜  區域網路:   %s (需配對碼)\n",
				"  ➜  LAN:          %s (Pairing required)\n",
				"  ➜  LAN:          %s (ペアリング必須)\n",
				"  ➜  Yerel Ağ:     %s (Eşleştirme gerekir)\n",
				lanURL,
			))
		}
	}
	if ipv6Active {
		fmt.Print(i18n.Sprintf5(
			"  ➜  双栈监听:   IPv4 / IPv6 双栈已开启 (%s | 支持 Tailscale/反代/DDNS 直连)\n",
			"  ➜  雙堆疊監聽: IPv4 / IPv6 雙堆疊已開啟 (%s | 支援 Tailscale/DDNS 直連)\n",
			"  ➜  Listen Stack: IPv4 / IPv6 dual-stack enabled (%s | Tailscale/proxy/DDNS direct ready)\n",
			"  ➜  待受スタック: IPv4 / IPv6 デュアルスタック有効 (%s | Tailscale/DDNS 直接接続対応)\n",
			"  ➜  Dinleme:      IPv4 / IPv6 çift yığın etkin (%s | Tailscale/DDNS doğrudan hazır)\n",
			listenAddr,
		))
	}
	if tlsServer != nil {
		tlsDisplayHost := strings.TrimSpace(*ddnsHost)
		if tlsDisplayHost == "" {
			tlsDisplayHost = "<your-ddns-domain>"
		}
		cleanDisplayHost := strings.Trim(tlsDisplayHost, "[]")
		tlsDisplayURL := fmt.Sprintf("https://%s", net.JoinHostPort(cleanDisplayHost, strconv.Itoa(*tlsPortFlag)))
		if *tlsPortFlag == 443 {
			if strings.Contains(cleanDisplayHost, ":") {
				tlsDisplayURL = fmt.Sprintf("https://[%s]", cleanDisplayHost)
			} else {
				tlsDisplayURL = "https://" + cleanDisplayHost
			}
		}
		fmt.Print(i18n.Sprintf5(
			"  ➜  原生 HTTPS: %s (TLS 1.2+，证书自动热重载，监听 %s)\n",
			"  ➜  原生 HTTPS: %s (TLS 1.2+，憑證自動熱重新載入，監聽 %s)\n",
			"  ➜  Native HTTPS: %s (TLS 1.2+, auto-reload cert, listening on %s)\n",
			"  ➜  ネイティブ HTTPS: %s (TLS 1.2+、証明書自動リロード、待受 %s)\n",
			"  ➜  Yerel HTTPS:  %s (TLS 1.2+, sertifika otomatik yenilenir, dinlenen: %s)\n",
			tlsDisplayURL, tlsListenAddr,
		))
	}
	if effectivePublicURL != "" {
		fmt.Print(i18n.Sprintf5(
			"  ➜  反向代理:   %s (强制配对)\n",
			"  ➜  反向代理:   %s (強制配對)\n",
			"  ➜  Reverse Proxy: %s (Pairing required)\n",
			"  ➜  リバースプロキシ: %s (ペアリング必須)\n",
			"  ➜  Ters Proxy:   %s (Eşleştirme zorunlu)\n",
			effectivePublicURL,
		))
	} else if *ddnsHost != "" {
		fmt.Print(i18n.Sprintf5(
			"  ➜  外部域名:   %s (强制配对)\n",
			"  ➜  外部網域:   %s (強制配對)\n",
			"  ➜  Custom Host:  %s (Pairing required)\n",
			"  ➜  カスタムドメイン: %s (ペアリング必須)\n",
			"  ➜  Özel Alan Adı: %s (Eşleştirme zorunlu)\n",
			*ddnsHost,
		))
	}
	if trustedProxies := config.GetTrustedProxies(); len(trustedProxies) > 0 {
		fmt.Print(i18n.Sprintf5(
			"  ➜  信任反代:   %s\n",
			"  ➜  信任反代:   %s\n",
			"  ➜  Trusted Proxy: %s\n",
			"  ➜  信頼プロキシ: %s\n",
			"  ➜  Güvenilir Proxy: %s\n",
			strings.Join(trustedProxies, ", "),
		))
	}
	var secFlags []string
	if forceE2EE {
		secFlags = append(secFlags, "FORCE_E2EE")
	}
	if strictReplay {
		secFlags = append(secFlags, "STRICT_REPLAY")
	}
	secSuffix := ""
	if len(secFlags) > 0 {
		secSuffix = " [" + strings.Join(secFlags, ", ") + "]"
	}
	if authPolicy.TrustLAN {
		fmt.Print(i18n.Sprintf5(
			"  ➜  安全策略:   局域网已信任免密放行 (可通过 aggy lan 切换策略)%s\n",
			"  ➜  安全原則:   區域網路已信任免密放行 (可透過 aggy lan 切換原則)%s\n",
			"  ➜  Security:     LAN trusted without pairing (Switch policy via aggy lan)%s\n",
			"  ➜  セキュリティ: LAN ペアリング不要で信頼中 (aggy lan で切替可能)%s\n",
			"  ➜  Güvenlik:     Yerel ağ eşleştirmesiz güvenilir (aggy lan ile değiştirin)%s\n",
			secSuffix,
		))
	} else {
		fmt.Print(i18n.Sprintf5(
			"  ➜  安全策略:   局域网标准安全配对 (可通过 aggy lan 切换策略)%s\n",
			"  ➜  安全原則:   區域網路標準安全配對 (可透過 aggy lan 切換原則)%s\n",
			"  ➜  Security:     LAN standard pairing (Switch policy via aggy lan)%s\n",
			"  ➜  セキュリティ: LAN 標準ペアリング認証 (aggy lan で切替可能)%s\n",
			"  ➜  Güvenlik:     Yerel ağ standart eşleştirme (aggy lan ile değiştirin)%s\n",
			secSuffix,
		))
	}
	fmt.Print(i18n.Sprintf5(
		"  ➜  目标实例:   %s\n",
		"  ➜  目標實例:   %s\n",
		"  ➜  Core Engine:  %s\n",
		"  ➜  接続先:       %s\n",
		"  ➜  Ana Motor:    %s\n",
		upstreamDesc,
	))
	fmt.Print(i18n.Sprintf5(
		"  ➜  远程推送:   %s\n",
		"  ➜  遠端推播:   %s\n",
		"  ➜  Remote Push:  %s\n",
		"  ➜  リモート通知: %s\n",
		"  ➜  Bildirimler:  %s\n",
		pushSummary,
	))
	fmt.Print(i18n.Sprintf5(
		"  ➜  已配设备:   %s\n",
		"  ➜  已配裝置:   %s\n",
		"  ➜  Paired:       %s\n",
		"  ➜  ペア済端末:   %s\n",
		"  ➜  Eşleştirilen: %s\n",
		deviceDesc,
	))
	if hubMgr != nil {
		hubModeLabel := i18n.T5("本机 + 局域网多机聚合", "本機 + 區域網路多機聚合", "Local + LAN Multi-Node", "ローカル + LAN マルチノード集約", "Yerel + Yerel Ağ Çoklu Düğüm")
		if hubMgr.Headless() {
			hubModeLabel = i18n.T5("无头聚合 (Headless)", "無頭聚合 (Headless)", "Headless Aggregator", "ヘッドレス集約 (Headless)", "Headless Toplayıcı")
		}
		fmt.Print(i18n.Sprintf5(
			"  ➜  Hub 模式:   %s (已存节点: %d | 加入码: %s)\n",
			"  ➜  Hub 模式:   %s (已存節點: %d | 加入碼: %s)\n",
			"  ➜  Hub Mode:     %s (Nodes: %d | Join Code: %s)\n",
			"  ➜  Hub モード:   %s (登録ノード: %d | 参加コード: %s)\n",
			"  ➜  Hub Modu:     %s (Düğümler: %d | Katılım Kodu: %s)\n",
			hubModeLabel, len(hubMgr.Store().ListNodes()), hubMgr.JoinCode(),
		))
		joinTarget := lanURL
		if joinTarget == "-" {
			joinTarget = fmt.Sprintf("http://127.0.0.1:%d", *port)
		}
		fmt.Print(i18n.Sprintf5(
			"  ➜  节点接入:   aggy node -hub %s -code %s\n",
			"  ➜  節點接入:   aggy node -hub %s -code %s\n",
			"  ➜  Join Node:    aggy node -hub %s -code %s\n",
			"  ➜  ノード参加:   aggy node -hub %s -code %s\n",
			"  ➜  Düğüm Katıl:  aggy node -hub %s -code %s\n",
			joinTarget, hubMgr.JoinCode(),
		))
		if len(startupDiscovered) > 0 {
			fmt.Print(i18n.Sprintf5(
				"  ➜  局域网发现: 扫到 %d 台待配对 aggy 设备（需 6 位确认码）:\n",
				"  ➜  區域網路探索: 找到 %d 台待配對 aggy 裝置（需 6 位確認碼）:\n",
				"  ➜  LAN Scan:     Found %d aggy host(s) awaiting pairing code:\n",
				"  ➜  LAN 検出:     ペアリング待ちの aggy ホスト %d 台を検出:\n",
				"  ➜  Yerel Ağ Tarama: Eşleştirme kodu bekleyen %d aggy ana bilgisayarı bulundu:\n",
				len(startupDiscovered),
			))
			for _, d := range startupDiscovered {
				fmt.Printf("       • %s (%s)  [aggy hub pair %s]\n", d.Name, d.BaseURL, d.Name)
			}
		} else if !disableDiscovery {
			fmt.Print(i18n.T5(
				"  ➜  局域网发现: 暂未发现新的局域网 aggy（其他电脑运行 aggy 后可执行 aggy hub scan 或 aggy hub pair <名称/IP>）\n",
				"  ➜  區域網路探索: 暫未發現新的區域網路 aggy（其他電腦執行 aggy 後可執行 aggy hub scan 或 aggy hub pair <名稱/IP>）\n",
				"  ➜  LAN Scan:     No new LAN aggy hosts yet (run `aggy hub scan` or `aggy hub pair <name|IP>` anytime)\n",
				"  ➜  LAN 検出:     新しい LAN aggy ホストは未検出（いつでも `aggy hub scan` / `aggy hub pair <名前|IP>` を実行可能）\n",
				"  ➜  Yerel Ağ Tarama: Henüz yeni LAN aggy ana bilgisayarı bulunamadı (istediğiniz zaman `aggy hub scan` veya `aggy hub pair <ad|IP>` çalıştırın)\n",
			))
		}
	} else if hubCfg.Mode == modeNode && nodeAgent != nil {
		hubTarget := nodeAgent.HubURL()
		if hubTarget == "" {
			hubTarget = i18n.T5("局域网自动发现中...", "區域網路自動探索中...", "LAN Auto-Discovering...", "LAN 自動検出中...", "Yerel ağda otomatik keşfediliyor...")
		}
		fmt.Print(i18n.Sprintf5(
			"  ➜  节点模式:   %s (%s) -> Hub: %s\n",
			"  ➜  節點模式:   %s (%s) -> Hub: %s\n",
			"  ➜  Node Mode:    %s (%s) -> Hub: %s\n",
			"  ➜  ノードモード: %s (%s) -> Hub: %s\n",
			"  ➜  Düğüm Modu:   %s (%s) -> Hub: %s\n",
			nodeAgent.NodeName(), nodeAgent.NodeID(), hubTarget,
		))
	} else if nodeAgent != nil && len(nodeAgent.ListHubLinks()) > 0 {
		links := nodeAgent.ListHubLinks()
		names := make([]string, 0, len(links))
		for _, lk := range links {
			names = append(names, lk.HubName)
		}
		fmt.Print(i18n.Sprintf5(
			"  ➜  已连 Hub:   %d 个 (%s | 可用 aggy hub links 管理)\n",
			"  ➜  已連 Hub:   %d 個 (%s | 可用 aggy hub links 管理)\n",
			"  ➜  Linked Hubs:  %d (%s | manage via aggy hub links)\n",
			"  ➜  接続済 Hub:   %d 件 (%s | aggy hub links で管理)\n",
			"  ➜  Bağlı Hub:    %d (%s | aggy hub links ile yönetin)\n",
			len(links), strings.Join(names, ", "),
		))
	}
	fmt.Println("  --------------------------------------------------")
	if cliConflictNotice != "" {
		fmt.Print(cliConflictNotice)
	}

	shouldPrintQR := false
	if qrExplicitlySet {
		shouldPrintQR = *printQR
	} else if hubCfg.Mode == modeNode {
		// LAN nodes rely on the unified Hub for mobile QR pairing.
		shouldPrintQR = false
	} else {
		// 未显式指定 -qr 时：未配对设备自动打印二维码；已有配对设备则保持界面清爽
		shouldPrintQR = deviceCount == 0
	}

	if shouldPrintQR {
		if initialSession, err := pairingMgr.GenerateSession(5 * time.Minute); err == nil {
			auth.PrintPairingQRCode(qrHost, qrPort, initialSession.Code, qrSSL, extraHosts...)
		} else {
			slog.Warn(i18n.T5(
				"⚠️  无法生成初始配对二维码",
				"⚠️  無法產生初始配對 QR Code",
				"⚠️  Failed to generate initial pairing QR code",
				"⚠️  初期ペアリング QR コードの生成に失敗しました",
				"⚠️  Başlangıç eşleştirme QR kodu oluşturulamadı",
			), "err", err)
		}
	} else if deviceCount > 0 {
		fmt.Println(i18n.T5(
			"  💡 提示: 执行 `aggy pair` 可随时申请新设备配对二维码。",
			"  💡 提示: 執行 `aggy pair` 可隨時申請新裝置配對 QR Code。",
			"  💡 Tip: Run `aggy pair` anytime to request a new device pairing QR code.",
			"  💡 ヒント: いつでも `aggy pair` で新しいデバイスのペアリング QR コードを発行できます。",
			"  💡 İpucu: Yeni bir cihaz eşleştirme QR kodu oluşturmak için istediğiniz zaman `aggy pair` çalıştırabilirsiniz.",
		))
		fmt.Println()
	}

	// Non-blocking background check for newer gateway releases (rate-limited to once per 12h)
	updater.StartBackgroundUpdateCheck(watcherCtx, Version)

	var restartBinaryPath string
	select {
	case <-stopCh:
		slog.Info(i18n.T5(
			"🛑 网关正在安全停止...",
			"🛑 閘道正在安全停止...",
			"🛑 Gateway is gracefully shutting down...",
			"🛑 ゲートウェイを安全に停止しています...",
			"🛑 Gateway güvenli şekilde durduruluyor...",
		))
	case restartBinaryPath = <-restartCh:
		slog.Info(i18n.T5(
			"🔄 aggy 网关更新完成，正在优雅重启以加载新版本...",
			"🔄 aggy 閘道更新完成，正在優雅重啟以載入新版本...",
			"🔄 aggy gateway updated, gracefully restarting to load the new version...",
			"🔄 aggy ゲートウェイを更新しました。新バージョンを読み込むため再起動しています...",
			"🔄 aggy Gateway güncellendi, yeni sürümü yüklemek için yeniden başlatılıyor...",
		), "binary", restartBinaryPath)
	}

	// 1. Stop background watchers, inspector polling, and managed CLI subprocess first
	cancelWatcher()
	if hubMgr != nil {
		hubMgr.Stop()
	}
	engineCtrl.Shutdown()

	// 2. Gracefully close all tracked WebSocket connections so server.Shutdown can drain
	p.Shutdown()

	// 3. Shutdown HTTP servers with 10s timeout (hijacked WS conns already closed)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if innerWSServer != nil {
		_ = innerWSServer.Shutdown(ctx)
	}
	if tlsServer != nil {
		if err := tlsServer.Shutdown(ctx); err != nil {
			slog.Warn("Native TLS server shutdown error", "err", err)
		}
	}
	if err := server.Shutdown(ctx); err != nil {
		slog.Warn("Server shutdown error", "err", err)
	}
	slog.Info(i18n.T5(
		"✅ 网关已完全退出。",
		"✅ 閘道已完全退出。",
		"✅ Gateway stopped cleanly.",
		"✅ ゲートウェイを正常に終了しました。",
		"✅ Gateway güvenli şekilde durduruldu.",
	))
	return restartBinaryPath
}

func formatPIDList(pids []int) string {
	if len(pids) == 0 {
		return ""
	}
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		if pid > 0 {
			parts = append(parts, strconv.Itoa(pid))
		}
	}
	return strings.Join(parts, ", ")
}

func mergeExternalConflictPIDs(cur *inspector.InstanceInfo, cliStatus *inspector.CLISupervisorStatus, extra []int) []int {
	seen := make(map[int]struct{})
	excludePID := 0
	if cur != nil && cur.IsHealthy && cur.PID > 0 {
		excludePID = cur.PID
	}
	managedPID := 0
	if cliStatus != nil && cliStatus.PID > 0 {
		managedPID = cliStatus.PID
	}
	addAll := func(in []int) {
		for _, pid := range in {
			if pid <= 0 || pid == excludePID || pid == managedPID {
				continue
			}
			seen[pid] = struct{}{}
		}
	}
	if cliStatus != nil {
		addAll(cliStatus.ExternalConflictPIDs)
	}
	addAll(extra)
	if len(seen) == 0 {
		return nil
	}
	out := make([]int, 0, len(seen))
	for pid := range seen {
		out = append(out, pid)
	}
	sort.Ints(out)
	return out
}

func formatUpstreamBannerDesc(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus) string {
	if headless {
		return i18n.T5(
			"无头 Hub 模式 (仅聚合局域网节点)",
			"無頭 Hub 模式 (僅聚合區域網路節點)",
			"Headless Hub mode (LAN nodes only)",
			"ヘッドレス Hub モード (LAN ノードのみ集約)",
			"Headless Hub modu (yalnızca yerel ağ düğümleri)",
		)
	}
	if cur != nil && cur.IsHealthy {
		if cliStatus != nil && cliStatus.PID > 0 && cur.PID == cliStatus.PID {
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.Sprintf5(
					"已连接 (PID %d, 端口 %d, 托管 CLI | ⚠️ 外部存在无 Token agy PID %s，双进程可能分脑)",
					"已連線 (PID %d, 連接埠 %d, 託管 CLI | ⚠️ 外部存在無 Token agy PID %s，雙行程可能分腦)",
					"Connected (PID %d, Port %d, Managed CLI | ⚠️ external agy PID %s missing --csrf_token; split-brain risk)",
					"接続済み (PID %d, ポート %d, 管理 CLI | ⚠️ 外部に Token なし agy PID %s が存在・二重起動の競合リスク)",
					"Bağlandı (PID %d, Port %d, Yönetilen CLI | ⚠️ harici --csrf_token'siz agy PID %s var; çift süreç riski)",
					cur.PID, cur.Port, formatPIDList(conflictPIDs),
				)
			}
			return i18n.Sprintf5(
				"已连接 (PID %d, 端口 %d, 托管 CLI)",
				"已連線 (PID %d, 連接埠 %d, 託管 CLI)",
				"Connected (PID %d, Port %d, Managed CLI)",
				"接続済み (PID %d, ポート %d, 管理 CLI)",
				"Bağlandı (PID %d, Port %d, Yönetilen CLI)",
				cur.PID, cur.Port,
			)
		}
		return i18n.Sprintf5(
			"已连接 (PID %d, 端口 %d)",
			"已連線 (PID %d, 連接埠 %d)",
			"Connected (PID %d, Port %d)",
			"接続済み (PID %d, ポート %d)",
			"Bağlandı (PID %d, Port %d)",
			cur.PID, cur.Port,
		)
	}
	if cliStatus != nil {
		switch cliStatus.State {
		case inspector.CLISupervisorBinaryMissing:
			return i18n.T5(
				"未找到 agy CLI（请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY）",
				"未找到 agy CLI（請先安裝 agy 或在 .env 中設定 MGY_CLI_BINARY）",
				"agy CLI not found (install agy or set MGY_CLI_BINARY in .env)",
				"agy CLI が見つかりません（agy をインストールするか .env に MGY_CLI_BINARY を設定してください）",
				"agy CLI bulunamadı (agy'yi kurun veya .env içinde MGY_CLI_BINARY ayarlayın)",
			)
		case inspector.CLISupervisorStarting, inspector.CLISupervisorRunning:
			if conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, nil); len(conflictPIDs) > 0 {
				return i18n.Sprintf5(
					"托管 Antigravity CLI (agy) 启动连接中... (⚠️ 检测到外部无 Token agy PID %s，双进程可能分脑)",
					"託管 Antigravity CLI (agy) 啟動連線中... (⚠️ 偵測到外部無 Token agy PID %s，雙行程可能分腦)",
					"Managed Antigravity CLI (agy) starting... (⚠️ external agy PID %s missing --csrf_token; split-brain risk)",
					"管理 Antigravity CLI (agy) を起動中... (⚠️ 外部に Token なし agy PID %s を検出・二重起動リスク)",
					"Yönetilen Antigravity CLI (agy) başlatılıyor... (⚠️ harici --csrf_token'siz agy PID %s algılandı; çift süreç riski)",
					formatPIDList(conflictPIDs),
				)
			}
			return i18n.T5(
				"托管 Antigravity CLI (agy) 启动连接中...",
				"託管 Antigravity CLI (agy) 啟動連線中...",
				"Managed Antigravity CLI (agy) starting and connecting...",
				"管理 Antigravity CLI (agy) を起動・接続中...",
				"Yönetilen Antigravity CLI (agy) başlatılıyor ve bağlanıyor...",
			)
		}
	}
	switch reason {
	case inspector.ReasonCLIMissingCSRF:
		return i18n.T5(
			"检测到外部 agy 未生成 daemon 文件且缺少 --csrf_token（请二选一避免双开：先停旧 agy 再用 aggy -cli / MGY_AUTO_START_CLI=1，或外部带随机 --csrf_token 启动）",
			"偵測到外部 agy 未產生 daemon 檔案且缺少 --csrf_token（請二選一避免雙開：先停舊 agy 再用 aggy -cli / MGY_AUTO_START_CLI=1，或外部帶隨機 --csrf_token 啟動）",
			"External agy running without daemon files or --csrf_token (pick one: stop old agy before `aggy -cli` / MGY_AUTO_START_CLI=1, or start external agy with a random --csrf_token)",
			"外部 agy が daemon ファイルや --csrf_token なしで実行中です（旧 agy を停止後に `aggy -cli` / MGY_AUTO_START_CLI=1、または外部 agy をランダム --csrf_token 付きで起動）",
			"Harici agy daemon dosyaları veya --csrf_token olmadan çalışıyor (eski agy'yi durdurup `aggy -cli` / MGY_AUTO_START_CLI=1 kullanın veya rastgele --csrf_token ile başlatın)",
		)
	case inspector.ReasonLSAccessDenied:
		return i18n.T5(
			"权限隔离：Antigravity 与 aggy 权限不一致（请统一使用普通权限运行）",
			"權限隔離：Antigravity 與 aggy 權限不一致（請統一使用一般權限執行）",
			"Privilege mismatch: Antigravity and aggy are running at different elevation levels",
			"権限の不一致: Antigravity と aggy が異なる権限レベルで実行されています",
			"Yetki uyuşmazlığı: Antigravity ve aggy farklı yetki düzeylerinde çalışıyor",
		)
	}
	return i18n.T5(
		"等待 Antigravity 启动...",
		"等待 Antigravity 啟動...",
		"Waiting for Antigravity...",
		"Antigravity の起動を待機中...",
		"Antigravity bekleniyor...",
	)
}

func formatCLIConflictBanner(headless bool, cur *inspector.InstanceInfo, reason string, cliStatus *inspector.CLISupervisorStatus, externalConflictPIDs []int) string {
	if headless {
		return ""
	}
	conflictPIDs := mergeExternalConflictPIDs(cur, cliStatus, externalConflictPIDs)
	isManagedActive := cliStatus != nil && (cliStatus.State == inspector.CLISupervisorRunning || cliStatus.State == inspector.CLISupervisorStarting)

	if isManagedActive && len(conflictPIDs) > 0 {
		extStr := formatPIDList(conflictPIDs)
		managedPIDStr := strconv.Itoa(cliStatus.PID)
		if cliStatus.PID <= 0 {
			managedPIDStr = "starting"
		}
		return i18n.Sprintf5(
			"  ⚠️  [双进程分脑警告] 检测到外部无 --csrf_token 的 agy (PID %s) 与 aggy 托管 agy (PID %s) 同时运行！\n"+
				"      两个进程共用 ~/.gemini/antigravity-cli/ 但内存状态隔离，可能导致手机端与官方 Remote Control 网页端会话不同步，并额外占用内存。\n"+
				"      请按需二选一（详见 docs/agy_cli_guide.md）：\n"+
				"        • 方案 A（aggy 唯一托管，最省事）：停掉外部旧 agy 服务（如 systemctl --user disable --now <service> 或 agy remote-control stop），仅保留 aggy 托管进程\n"+
				"        • 方案 B（外部独立托管，升级/重启 aggy 不断连）：由 systemd 等外部服务传入随机 --csrf_token 运行唯一 agy，并在 ~/.agy/.env 设为 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [雙行程分腦警告] 偵測到外部無 --csrf_token 的 agy (PID %s) 與 aggy 託管 agy (PID %s) 同時執行！\n"+
				"      兩個行程共用 ~/.gemini/antigravity-cli/ 但記憶體狀態隔離，可能導致手機端與官方 Remote Control 網頁端對話不同步，並額外佔用記憶體。\n"+
				"      請按需二選一（詳見 docs/agy_cli_guide_zh_hant.md）：\n"+
				"        • 方案 A（aggy 唯一託管，最省事）：停掉外部舊 agy 服務（如 systemctl --user disable --now <service> 或 agy remote-control stop），僅保留 aggy 託管行程\n"+
				"        • 方案 B（外部獨立託管，升級/重啟 aggy 不斷線）：由 systemd 等外部服務傳入隨機 --csrf_token 執行唯一 agy，並在 ~/.agy/.env 設為 MGY_PREFER_TARGET=cli 與 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Split-Brain Warning] External agy without --csrf_token (PID %s) and aggy-managed agy (PID %s) are both running!\n"+
				"      Both processes share ~/.gemini/antigravity-cli/ on disk with separate in-memory state, causing mobile vs. official Remote Control web desync and extra RAM usage.\n"+
				"      Choose one ownership model (see docs/agy_cli_guide_en.md):\n"+
				"        • Option A (aggy-managed, simplest): stop the old external agy service (e.g. systemctl --user disable --now <service> or agy remote-control stop) and keep only aggy's managed process\n"+
				"        • Option B (externally managed, survives aggy upgrades/restarts): run a single agy with a random --csrf_token via systemd/service, and set MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 in ~/.agy/.env\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [二重起動・状態競合の警告] --csrf_token なしの外部 agy (PID %s) と aggy 管理の agy (PID %s) が同時に稼働しています！\n"+
				"      2 つのプロセスが ~/.gemini/antigravity-cli/ を共有しつつメモリ状態が分離するため、モバイルと公式 Remote Control Web 間で同期ズレや余分なメモリ消費が発生します。\n"+
				"      運用方式をどちらか 1 つに統一してください（詳細: docs/agy_cli_guide_ja.md）：\n"+
				"        • 方式 A（aggy 単独管理・最も手軽）: 外部の旧 agy サービスを停止（例: systemctl --user disable --now <service> / agy remote-control stop）し、aggy 管理プロセスのみを残す\n"+
				"        • 方式 B（外部サービス単独管理・aggy 更新/再起動でも切断されない）: systemd 等からランダムな --csrf_token 付きで単一の agy を起動し、~/.agy/.env に MGY_PREFER_TARGET=cli と MGY_AUTO_START_CLI=0 を設定\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Çift Süreç Ayrışma Uyarısı] --csrf_token içermeyen harici agy (PID %s) ile aggy yönetimli agy (PID %s) aynı anda çalışıyor!\n"+
				"      İki süreç diskte ~/.gemini/antigravity-cli/ dizinini paylaşıp bellekte ayrı durum tutar; mobil ve resmi Remote Control web arasında senkronizasyon bozulabilir ve ek RAM tüketilir.\n"+
				"      Lütfen tek bir yönetim stratejisi seçin (bkz. docs/agy_cli_guide_tr.md):\n"+
				"        • Seçenek A (yalnızca aggy yönetimi, en kolay): eski harici agy servisini durdurun (örn. systemctl --user disable --now <service> veya agy remote-control stop) ve sadece aggy yönetimli süreci bırakın\n"+
				"        • Seçenek B (harici servis yönetimi, aggy güncelleme/yeniden başlatmada oturum kesilmez): systemd vb. ile rastgele --csrf_token vererek tek bir agy çalıştırın ve ~/.agy/.env içine MGY_PREFER_TARGET=cli ile MGY_AUTO_START_CLI=0 yazın\n"+
				"  --------------------------------------------------\n",
			extStr, managedPIDStr,
		)
	}

	if reason == inspector.ReasonCLIMissingCSRF {
		pidTag := ""
		if len(conflictPIDs) > 0 {
			pidTag = " (PID " + formatPIDList(conflictPIDs) + ")"
		}
		return i18n.Sprintf5(
			"  ⚠️  [Antigravity CLI 防双进程分脑引导] 检测到外部 agy%s 未传入 --csrf_token，aggy 无法直接复用。\n"+
				"      注意：若未停掉旧进程就直接开启 MGY_AUTO_START_CLI=1，aggy 会再拉起第 2 个 agy，导致手机端与官方网页端会话不同步。\n"+
				"      请按需二选一（详见 docs/agy_cli_guide.md）：\n"+
				"        • 方案 A（aggy 唯一托管，最省事）：先停掉外部旧 agy 服务，再配置 MGY_AUTO_START_CLI=1（或运行 aggy -cli）\n"+
				"        • 方案 B（外部独立托管，重启/升级 aggy 不断连）：由 systemd 等传入随机 --csrf_token 启动唯一 agy，并配置 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 防雙行程分腦引導] 偵測到外部 agy%s 未傳入 --csrf_token，aggy 無法直接複用。\n"+
				"      注意：若未停掉舊行程就直接開啟 MGY_AUTO_START_CLI=1，aggy 會再拉起第 2 個 agy，導致手機端與官方網頁端對話不同步。\n"+
				"      請按需二選一（詳見 docs/agy_cli_guide_zh_hant.md）：\n"+
				"        • 方案 A（aggy 唯一託管，最省事）：先停掉外部舊 agy 服務，再設定 MGY_AUTO_START_CLI=1（或執行 aggy -cli）\n"+
				"        • 方案 B（外部獨立託管，重啟/升級 aggy 不斷線）：由 systemd 等傳入隨機 --csrf_token 啟動唯一 agy，並設定 MGY_PREFER_TARGET=cli 與 MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Split-Brain Prevention] External agy%s is running without --csrf_token, so aggy cannot reuse it.\n"+
				"      Note: enabling MGY_AUTO_START_CLI=1 without stopping the old process will launch a 2nd agy and desync mobile vs. official web sessions.\n"+
				"      Choose one ownership model (see docs/agy_cli_guide_en.md):\n"+
				"        • Option A (aggy-managed, simplest): stop the old external agy service first, then enable MGY_AUTO_START_CLI=1 (or run `aggy -cli`)\n"+
				"        • Option B (externally managed, survives aggy upgrades/restarts): start a single external agy with a random --csrf_token (e.g. systemd) and set MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI 二重起動防止ガイド] 外部 agy%s が --csrf_token なしで稼働しており、aggy から直接再利用できません。\n"+
				"      注意: 旧プロセスを止めずに MGY_AUTO_START_CLI=1 を有効にすると 2 つ目の agy が起動し、モバイルと公式 Web 間で同期ズレが発生します。\n"+
				"      運用方式をどちらか 1 つ選択してください（詳細: docs/agy_cli_guide_ja.md）：\n"+
				"        • 方式 A（aggy 単独管理・最も手軽）: まず外部の旧 agy サービスを停止してから MGY_AUTO_START_CLI=1（または `aggy -cli`）を使用\n"+
				"        • 方式 B（外部サービス単独管理・aggy 更新/再起動でも切断されない）: systemd 等でランダムな --csrf_token 付き単一 agy を起動し、MGY_PREFER_TARGET=cli と MGY_AUTO_START_CLI=0 を設定\n"+
				"  --------------------------------------------------\n",
			"  ⚠️  [Antigravity CLI Çift Süreç Önleme Rehberi] Harici agy%s --csrf_token olmadan çalışıyor; aggy bunu doğrudan yeniden kullanamaz.\n"+
				"      Dikkat: eski süreci durdurmadan MGY_AUTO_START_CLI=1 açarsanız 2. bir agy başlatılır ve mobil ile resmi web oturumları senkronize olmaz.\n"+
				"      Lütfen bir yönetim modeli seçin (bkz. docs/agy_cli_guide_tr.md):\n"+
				"        • Seçenek A (yalnızca aggy yönetimi, en kolay): önce eski harici agy servisini durdurun, ardından MGY_AUTO_START_CLI=1 ayarlayın (veya `aggy -cli` çalıştırın)\n"+
				"        • Seçenek B (harici servis yönetimi, aggy güncelleme/yeniden başlatmada kesinti olmaz): systemd vb. ile rastgele --csrf_token vererek tek bir agy çalıştırın ve MGY_PREFER_TARGET=cli + MGY_AUTO_START_CLI=0 ayarlayın\n"+
				"  --------------------------------------------------\n",
			pidTag,
		)
	}
	return ""
}

func runVersionCmd() {
	fmt.Printf("AnGe-Gravity (aggy) %s\n", Version)
}

func runHelpCmd() {
	if i18n.IsZh() {
		fmt.Printf(`AnGe-Gravity (aggy) %s - Antigravity 私网与反向代理远程网关

用法:
  aggy [子命令] [参数]

常用子命令:
  run (默认)        启动网关服务 (支持私网直连 / Tailscale / 反向代理 / 原生 HTTPS)
  hub               以统一 Hub 模式启动或管理多机集群 (支持 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以局域网节点模式启动 aggy 并接入 Hub (支持 -hub/-code/-secret/-name)
  pair              向正在运行的网关申请配对二维码/链接 (支持 -open / -png / -copy / -uri / -hub 6位Hub接入码)
  cockpit           交互式配置 Cockpit 报表服务与安全 Token (支持 status/token/restart)
  lan               交互式配置局域网安全配对策略 (支持 status/trust/pair)
  list              查看所有已配对授权的移动设备 (支持在线与离线查看)
  clear [all|id]    清除已配对的设备授权 (支持: aggy clear all 或 aggy clear <device-id>)
  service           安装与管理开机自动接管后台服务 (install/uninstall/start/stop/restart/status/logs)
  update            检查并一键更新 aggy 网关 (支持 -check/-force/-version)
  version           查看当前版本信息
  help              显示帮助信息

网关运行参数 (用于 aggy 或 aggy run):
  -port <端口号>          HTTP/WebSocket 监听端口 (默认: 58900, 环境变量: MULTIGRAVITY_PORT)
  -host <主机/IP>         监听地址 (默认: "" 全网卡 IPv4 监听, 配合 -ipv6 启用双栈; 设为 127.0.0.1 仅限本机)
  -ipv6                   启用 IPv4/IPv6 双栈监听，供 IPv6 反代/Tailscale 直连 (默认: false, 环境变量: MULTIGRAVITY_ENABLE_IPV6=1)
  -public-url <完整URL>   反向代理或外部直连地址，如 https://agy.example.com:8443 (环境变量: MULTIGRAVITY_PUBLIC_URL)
  -tls-cert <证书路径>    可选原生 HTTPS 证书文件 PEM (与 -tls-key 配合启用独立 HTTPS 端口, 环境变量: MGY_TLS_CERT)
  -tls-key <私钥路径>     可选原生 HTTPS 私钥文件 PEM (支持 ACME 证书自动热重载, 环境变量: MGY_TLS_KEY)
  -tls-port <端口号>      原生 HTTPS 独立监听端口 (默认: 58943, 环境变量: MGY_TLS_PORT)
  -qr=<true|false>        启动时是否打印配对二维码 (默认: false，未配对时自动打印)
  -poll <秒数>            Antigravity 实例轮询间隔 (默认: 5秒)
  -ddns <域名/IP>         可选 DDNS 域名（推荐改用 -public-url）
  -trust-lan=<true|false> 是否信任私网免配对访问 (默认: false, 环境变量: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>   仅在活跃任务期阻止宿主机空闲休眠 (默认: true, 环境变量: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr> 界面与终端语言 (默认: 自适应系统语言, 环境变量: MGY_LANG)
  -log-file <文件路径>    追加写入运行日志并自动按 10MB 轮转 (环境变量: MULTIGRAVITY_LOG_FILE)
  -cli                    自动托管启动 Antigravity CLI (agy --csrf_token=<随机UUID> remote-control serve, 环境变量: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsZhHant() {
		fmt.Printf(`AnGe-Gravity (aggy) %s - Antigravity 私網與反向代理遠端閘道

用法:
  aggy [子指令] [參數]

常用子指令:
  run (預設)        啟動閘道服務 (支援私網直連 / Tailscale / 反向代理 / 原生 HTTPS)
  hub               以統一 Hub 模式啟動或管理多機叢集 (支援 scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              以區域網路節點模式啟動 aggy 並接入 Hub (支援 -hub/-code/-secret/-name)
  pair              向執行中的閘道申請配對 QR Code / 連結 (支援 -open / -png / -copy / -uri / -hub 6 位 Hub 接入碼)
  cockpit           互動式設定 Cockpit 報表服務與安全 Token (支援 status/token/restart)
  lan               互動式設定區域網路安全配對原則 (支援 status/trust/pair)
  list              檢視所有已配對授權的行動裝置 (支援線上與離線檢視)
  clear [all|id]    清除已配對的裝置授權 (支援: aggy clear all 或 aggy clear <device-id>)
  service           安裝與管理開機自動接管背景服務 (install/uninstall/start/stop/restart/status/logs)
  update            檢查並一鍵更新 aggy 閘道 (支援 -check/-force/-version)
  version           檢視目前版本資訊
  help              顯示說明資訊

閘道執行參數 (用於 aggy 或 aggy run):
  -port <連接埠>              HTTP/WebSocket 監聽連接埠 (預設: 58900, 環境變數: MULTIGRAVITY_PORT)
  -host <主機/IP>             監聽位址 (預設: "" 全網卡 IPv4 監聽，配合 -ipv6 啟用雙堆疊；設為 127.0.0.1 僅限本機)
  -ipv6                       啟用 IPv4/IPv6 雙堆疊監聽，供 IPv6 反代/Tailscale 直連 (預設: false, 環境變數: MULTIGRAVITY_ENABLE_IPV6=1)
  -public-url <完整URL>       反向代理或外部直連位址，如 https://agy.example.com:8443 (環境變數: MULTIGRAVITY_PUBLIC_URL)
  -tls-cert <憑證路徑>        可選原生 HTTPS 憑證檔案 PEM (與 -tls-key 配合啟用獨立 HTTPS 連接埠, 環境變數: MGY_TLS_CERT)
  -tls-key <私鑰路徑>         可選原生 HTTPS 私鑰檔案 PEM (支援 ACME 憑證自動熱重新載入, 環境變數: MGY_TLS_KEY)
  -tls-port <連接埠>          原生 HTTPS 獨立監聽連接埠 (預設: 58943, 環境變數: MGY_TLS_PORT)
  -qr=<true|false>            啟動時是否列印配對 QR Code (預設: false)
  -poll <秒數>                Antigravity 實例輪詢間隔 (預設: 5 秒)
  -ddns <網域/IP>             可選 DDNS 網域（建議改用 -public-url）
  -trust-lan=<true|false>     是否信任私網免配對存取 (預設: false, 環境變數: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       僅在活躍任務期間防止主機閒置休眠 (預設: true, 環境變數: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr> 介面與終端機語言 (預設: 自動偵測系統語言, 環境變數: MGY_LANG)
  -log-file <檔案路徑>        附加寫入執行日誌並自動按 10MB 輪替 (環境變數: MULTIGRAVITY_LOG_FILE)
  -cli                        自動託管啟動 Antigravity CLI (agy --csrf_token=<隨機UUID> remote-control serve, 環境變數: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsJa() {
		fmt.Printf(`AnGe-Gravity (aggy) %s - Antigravity プライベートネットワーク＆リバースプロキシ対応ゲートウェイ

使い方:
  aggy [サブコマンド] [オプション]

主なサブコマンド:
  run (既定)        ゲートウェイを起動 (LAN / Tailscale / リバースプロキシ / ネイティブ HTTPS 対応)
  hub               統合 Hub モードでマルチホストを管理 (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              LAN ノードとして起動し Hub に接続 (-hub/-code/-secret/-name)
  pair              ペアリング QR コード/リンクまたは 6 桁 Hub 確認コードを発行 (-open / -png / -copy / -uri / -hub)
  cockpit           Cockpit レポートサービスとトークンを設定 (status/token/restart)
  lan               LAN ペアリングセキュリティポリシーを設定 (status/trust/pair)
  list              ペアリング済みモバイル端末一覧を表示 (オンライン・オフライン対応)
  clear [all|id]    ペアリング済み端末の認可を取り消し (aggy clear all / aggy clear <device-id>)
  service           自動起動バックグラウンドサービスを管理 (install/uninstall/start/stop/restart/status/logs)
  update            aggy ゲートウェイを更新確認・更新 (-check/-force/-version)
  version           現在のバージョンを表示
  help              このヘルプを表示

起動オプション (aggy / aggy run):
  -port <番号>                HTTP/WebSocket 待受ポート (既定: 58900, 環境変数: MULTIGRAVITY_PORT)
  -host <ホスト/IP>           待受アドレス (既定: "" 全 IPv4 インターフェース、-ipv6 でデュアルスタック; 127.0.0.1 でローカル限定)
  -ipv6                       IPv4/IPv6 デュアルスタック待受を有効化 (既定: false, 環境変数: MULTIGRAVITY_ENABLE_IPV6=1)
  -public-url <URL>           リバースプロキシまたは外部直結 URL (例: https://agy.example.com:8443, 環境変数: MULTIGRAVITY_PUBLIC_URL)
  -tls-cert <証明書パス>      ネイティブ HTTPS PEM 証明書 (MGY_TLS_CERT)
  -tls-key <秘密鍵パス>       ネイティブ HTTPS PEM 秘密鍵 (ACME 自動リロード対応, MGY_TLS_KEY)
  -tls-port <番号>            ネイティブ HTTPS 専用ポート (既定: 58943, 環境変数: MGY_TLS_PORT)
  -qr=<true|false>            起動時にペアリング QR コードを表示
  -poll <秒数>                Antigravity インスタンス監視間隔 (既定: 5秒)
  -ddns <ドメイン/IP>         任意の DDNS ドメイン (-public-url 推奨)
  -trust-lan=<true|false>     LAN アクセスをペアリング不要で信頼 (既定: false, 環境変数: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       タスク実行中のみホストのスリープを防止 (既定: true, 環境変数: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr> 表示およびターミナル言語 (既定: システムロケール自動検出, 環境変数: MGY_LANG)
  -log-file <ファイルパス>    実行ログを追記出力し 10MB ごとに自動ローテーション (環境変数: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI (agy --csrf_token=<ランダムUUID> remote-control serve) を自動起動・管理 (環境変数: MGY_AUTO_START_CLI=1)
`, Version)
	} else if i18n.IsTr() {
		fmt.Printf(`AnGe-Gravity (aggy) %s - Antigravity Özel Ağ ve Ters Proxy Ağ Geçidi

Kullanım:
  aggy [alt komut] [bayraklar]

Temel Alt Komutlar:
  run (varsayılan)  Gateway servisini başlat (Doğrudan LAN / Tailscale / Ters Proxy / Yerel HTTPS)
  hub               Birleşik Hub çoklu ana bilgisayar kümesini başlat veya yönet (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              aggy'yi yerel ağ düğümü olarak başlat ve bir Hub'a katıl (-hub/-code/-secret/-name)
  pair              Yeni eşleştirme QR/bağlantısı veya 6 karakterli Hub onay kodu al (-open / -png / -copy / -uri / -hub)
  cockpit           Cockpit rapor servisini ve Token ayarını etkileşimli yapılandır (status/token/restart)
  lan               Yerel ağ eşleştirme güvenlik politikasını etkileşimli yapılandır (status/trust/pair)
  list              Eşleştirilmiş ve yetkilendirilmiş tüm mobil cihazları listele (çevrimiçi ve çevrimdışı)
  clear [all|id]    Eşleştirilmiş cihaz yetkilerini iptal et (aggy clear all veya aggy clear <device-id>)
  service           Otomatik başlayan arka plan servisini kur ve yönet (install/uninstall/start/stop/restart/status/logs)
  update            aggy Gateway sürümünü denetle ve güncelle (-check/-force/-version)
  version           Mevcut sürüm bilgisini göster
  help              Bu yardım mesajını göster

Gateway Başlatma Bayrakları (aggy veya aggy run için):
  -port <numara>              HTTP/WebSocket dinleme portu (varsayılan: 58900, ortam: MULTIGRAVITY_PORT)
  -host <ana bilgisayar/IP>   Dinleme adresi (varsayılan: "" tüm IPv4 arayüzleri, -ipv6 ile çift yığın; yalnızca yerel için 127.0.0.1)
  -ipv6                       IPv4/IPv6 çift yığın dinlemeyi etkinleştir (varsayılan: false, ortam: MULTIGRAVITY_ENABLE_IPV6=1)
  -public-url <url>           Ters proxy veya doğrudan dış erişim URL'si (ortam: MULTIGRAVITY_PUBLIC_URL)
  -tls-cert <sertifika-yolu>  İsteğe bağlı yerel HTTPS PEM sertifika dosyası (-tls-key ile özel HTTPS portu için, ortam: MGY_TLS_CERT)
  -tls-key <anahtar-yolu>     İsteğe bağlı yerel HTTPS PEM özel anahtar dosyası (ACME otomatik yenileme destekli, ortam: MGY_TLS_KEY)
  -tls-port <numara>          Özel yerel HTTPS dinleme portu (varsayılan: 58943, ortam: MGY_TLS_PORT)
  -qr=<true|false>            Başlangıçta eşleştirme QR kodunu yazdır
  -poll <saniye>              Antigravity durum kontrolü yoklama aralığı (varsayılan: 5 sn)
  -ddns <alan-adı/IP>         İsteğe bağlı DDNS alan adı (-public-url önerilir)
  -trust-lan=<true|false>     Eşleştirme kodu olmadan yerel ağ erişimine güven (varsayılan: false, ortam: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Yalnızca görevler çalışırken bilgisayarın uyku moduna geçmesini engelle (varsayılan: true, ortam: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr> Arayüz ve terminal dili (varsayılan: sistem dilini otomatik algıla, ortam: MGY_LANG)
  -log-file <dosya-yolu>      Çalışma günlüklerini otomatik 10MB döndürme ile dosyaya ekle (ortam: MULTIGRAVITY_LOG_FILE)
  -cli                        Antigravity CLI'yi otomatik başlat ve yönet (agy --csrf_token=<rastgele-uuid> remote-control serve, ortam: MGY_AUTO_START_CLI=1)
`, Version)
	} else {
		fmt.Printf(`AnGe-Gravity (aggy) %s - Private Network & Reverse Proxy Gateway for Antigravity

Usage:
  aggy [subcommand] [flags]

Common Subcommands:
  run (default)     Start gateway service (Direct LAN / Tailscale / Reverse Proxy / Native HTTPS)
  hub               Start or manage unified Hub multi-host cluster (scan/pair/status/nodes/links/unlink/add/remove/filter/secret)
  node              Start aggy as a LAN node and join a Hub (-hub/-code/-secret/-name)
  pair              Request a new pairing QR/link or 6-char Hub confirmation code (-open / -png / -copy / -uri / -hub)
  cockpit           Interactively configure Cockpit report service & token (supports status/token/restart)
  lan               Interactively configure LAN pairing security policy (supports status/trust/pair)
  list              List all paired and authorized mobile devices (online & offline)
  clear [all|id]    Revoke paired device credentials (supports: aggy clear all or aggy clear <device-id>)
  service           Install & manage native auto-start background service (install/uninstall/start/stop/restart/status/logs)
  update            Check and update aggy gateway (supports -check/-force/-version)
  version           Show current version information
  help              Show this help message

Gateway Startup Flags (for aggy or aggy run):
  -port <number>              HTTP/WebSocket listening port (default: 58900, env: MULTIGRAVITY_PORT)
  -host <host/IP>             Listening address (default: "" binds all IPv4 interfaces, or dual-stack with -ipv6; 127.0.0.1 for local only)
  -ipv6                       Enable IPv4/IPv6 dual-stack listening for IPv6 proxy/Tailscale direct access (default: false, env: MULTIGRAVITY_ENABLE_IPV6=1)
  -public-url <url>           External reverse-proxy or direct HTTPS URL (e.g. https://agy.example.com:8443, env: MULTIGRAVITY_PUBLIC_URL)
  -tls-cert <cert-path>       Optional native HTTPS PEM cert file (pair with -tls-key for dedicated HTTPS port, env: MGY_TLS_CERT)
  -tls-key <key-path>         Optional native HTTPS PEM private key file (supports ACME auto-reload, env: MGY_TLS_KEY)
  -tls-port <number>          Dedicated native HTTPS listening port (default: 58943, env: MGY_TLS_PORT)
  -qr=<true|false>            Print pairing QR code on startup
  -poll <seconds>             Antigravity instance health check polling interval (default: 5s)
  -ddns <domain/IP>           Optional DDNS hostname (prefer -public-url)
  -trust-lan=<true|false>     Trust private network access without pairing code (default: false, env: MULTIGRAVITY_TRUST_LAN)
  -prevent-sleep=<bool>       Prevent host idle sleep only while tasks run (default: true, env: MGY_PREVENT_SLEEP)
  -lang <zh|zh-Hant|en|ja|tr> Interface and terminal language (default: auto-detect system locale, env: MGY_LANG)
  -log-file <file-path>       Append runtime logs with automatic 10MB rotation (env: MULTIGRAVITY_LOG_FILE)
  -cli                        Auto-launch & supervise Antigravity CLI (agy --csrf_token=<random-uuid> remote-control serve, env: MGY_AUTO_START_CLI=1)
`, Version)
	}
}

func runPairCmd(args []string) {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.T5("网关端口", "閘道連接埠", "Gateway port", "ゲートウェイポート", "Gateway portu"))
	copyFlag := fs.Bool("copy", false, i18n.T5(
		"将生成的配对链接复制到系统剪贴板",
		"將產生的配對連結複製到系統剪貼簿",
		"Copy the generated pairing URI to the system clipboard",
		"生成したペアリング URI をクリップボードにコピー",
		"Oluşturulan eşleştirme URI'sini sistem panosuna kopyala",
	))
	copyShortFlag := fs.Bool("c", false, i18n.T5("-copy 的简写", "-copy 的簡寫", "Shorthand for -copy", "-copy の省略形", "-copy kısaltması"))
	uriOnlyFlag := fs.Bool("uri", false, i18n.T5(
		"仅输出纯净单行配对 URI（不打印二维码）",
		"僅輸出純淨單行配對 URI（不列印 QR Code）",
		"Print only the raw single-line pairing URI without the QR code",
		"QR コードを出力せず 1 行のペアリング URI のみを表示",
		"QR kodu olmadan yalnızca tek satır eşleştirme URI'sini yazdır",
	))
	openFlag := fs.Bool("open", false, i18n.T5(
		"在本地默认浏览器打开离线高清矢量配对二维码页（免疫终端字体与行高失真）",
		"在本機預設瀏覽器開啟離線高畫質向量配對 QR Code 頁（不受終端機字型與行高失真影響）",
		"Generate a local offline vector QR card and open it in the default browser",
		"オフライン高精細ベクター QR カードを生成して既定ブラウザで開く",
		"Yerel çevrimdışı vektör QR kartı oluştur ve varsayılan tarayıcıda aç",
	))
	pngFlag := fs.String("png", "", i18n.T5(
		"将高清配对二维码保存为本地 PNG 图片文件（如 ~/.agy/pair-qr.png）",
		"將高畫質配對 QR Code 儲存為本機 PNG 圖片檔案（如 ~/.agy/pair-qr.png）",
		"Save a crisp pairing QR code PNG image to the specified local path",
		"高精細なペアリング QR コード PNG 画像を指定パスに保存",
		"Net bir eşleştirme QR kodu PNG görselini belirtilen yerel yola kaydet",
	))
	hubFlag := fs.Bool("hub", false, i18n.T5(
		"签发 6 位局域网 Hub 二次确认码（用于将本机接入 aggy hub）",
		"簽發 6 位區域網路 Hub 二次確認碼（用於將本機接入 aggy hub）",
		"Issue a 6-char LAN Hub confirmation code to pair this host with aggy hub",
		"このホストを aggy hub に接続するための 6 文字 LAN Hub 確認コードを発行",
		"Bu ana bilgisayarı aggy hub ile eşleştirmek için 6 karakterli LAN Hub onay kodu üret",
	))
	_ = fs.Parse(args)

	targetPort := *portFlag
	shouldCopy := *copyFlag || *copyShortFlag
	uriOnly := *uriOnlyFlag
	shouldOpen := *openFlag
	pngPath := strings.TrimSpace(*pngFlag)

	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}

	if *hubFlag {
		u := fmt.Sprintf("http://%s:%d/api/v1/hub/pair-code", localControlHost(), targetPort)
		req, err := http.NewRequest(http.MethodPost, u, nil)
		if err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 创建请求失败: %v\n", "❌ 建立請求失敗: %v\n", "❌ Failed to create request: %v\n", "❌ リクエストの作成に失敗しました: %v\n", "❌ İstek oluşturulamadı: %v\n", err))
			os.Exit(1)
		}
		if adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+adminToken)
		}
		resp, err := client.Do(req)
		if err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 无法连接到网关 (端口 %d): %v\n", "❌ 無法連線到閘道 (連接埠 %d): %v\n", "❌ Unable to connect to gateway (port %d): %v\n", "❌ ゲートウェイ (ポート %d) に接続できません: %v\n", "❌ Gateway'e bağlanılamadı (port %d): %v\n", targetPort, err))
			fmt.Fprint(os.Stderr, i18n.T5(
				"   请确认网关是否已在运行 (启动命令: aggy 或 aggy run)\n",
				"   請確認閘道是否已在執行 (啟動指令: aggy 或 aggy run)\n",
				"   Please make sure the gateway is running (start with: aggy or aggy run)\n",
				"   ゲートウェイが起動しているか確認してください (起動コマンド: aggy または aggy run)\n",
				"   Lütfen Gateway'in çalıştığından emin olun (başlatma komutu: aggy veya aggy run)\n",
			))
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		if resp.StatusCode != http.StatusOK {
			fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 签发 Hub 确认码失败 (HTTP %d): %s\n", "❌ 簽發 Hub 確認碼失敗 (HTTP %d): %s\n", "❌ Failed to issue Hub confirmation code (HTTP %d): %s\n", "❌ Hub 確認コードの発行に失敗しました (HTTP %d): %s\n", "❌ Hub onay kodu üretilemedi (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(body))))
			os.Exit(1)
		}
		var codeResp hub.HubPairCodeResponse
		if err := json.Unmarshal(body, &codeResp); err != nil {
			fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 解析返回失败: %v\n", "❌ 解析回應失敗: %v\n", "❌ Failed to parse response: %v\n", "❌ レスポンスの解析に失敗しました: %v\n", "❌ Yanıt ayrıştırılamadı: %v\n", err))
			os.Exit(1)
		}
		target := codeResp.LANURL
		if target == "" {
			target = codeResp.NodeName
		}
		if uriOnly {
			fmt.Println(codeResp.Code)
		} else {
			fmt.Println()
			fmt.Println("  ==================================================================")
			fmt.Print(i18n.Sprintf5(
				"    🔐 Hub 局域网接入确认码 (%s)\n    确认码:  %s   (%d 秒内有效，限试 3 次)\n    在 Hub 端运行:  aggy hub pair %s -code %s\n",
				"    🔐 Hub 區域網路連線確認碼 (%s)\n    確認碼:  %s   (%d 秒內有效，限試 3 次)\n    在 Hub 端執行:  aggy hub pair %s -code %s\n",
				"    🔐 LAN Hub Confirmation Code (%s)\n    Code:  %s   (Valid %ds, max 3 tries)\n    Run on Hub:  aggy hub pair %s -code %s\n",
				"    🔐 LAN Hub 確認コード (%s)\n    コード:  %s   (%d 秒間有効・最大 3 回)\n    Hub 側で実行:  aggy hub pair %s -code %s\n",
				"    🔐 Yerel Ağ Hub Onay Kodu (%s)\n    Kod:  %s   (%d sn geçerli, en fazla 3 deneme)\n    Hub üzerinde çalıştırın:  aggy hub pair %s -code %s\n",
				codeResp.NodeName, codeResp.FormattedCode, codeResp.ExpiresIn, target, codeResp.Code,
			))
			fmt.Println("  ==================================================================")
			fmt.Println()
		}
		if shouldCopy {
			if err := copyTextToClipboard(codeResp.Code); err != nil {
				fmt.Fprintf(os.Stderr, i18n.T5(
					"  ⚠️  未能写入剪贴板: %v\n",
					"  ⚠️  無法寫入剪貼簿: %v\n",
					"  ⚠️  Could not copy to clipboard: %v\n",
					"  ⚠️  クリップボードにコピーできませんでした: %v\n",
					"  ⚠️  Panoya kopyalanamadı: %v\n",
				), err)
			} else {
				fmt.Fprint(os.Stdout, i18n.T5(
					"  ✅ Hub 确认码已复制到剪贴板。\n\n",
					"  ✅ Hub 確認碼已複製到剪貼簿。\n\n",
					"  ✅ Hub confirmation code copied to clipboard.\n\n",
					"  ✅ Hub 確認コードをクリップボードにコピーしました。\n\n",
					"  ✅ Hub onay kodu panoya kopyalandı.\n\n",
				))
			}
		}
		return
	}

	u := fmt.Sprintf("http://%s:%d/api/v1/auth/session", localControlHost(), targetPort)
	req, err := http.NewRequest(http.MethodPost, u, nil)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 创建请求失败: %v\n", "❌ 建立請求失敗: %v\n", "❌ Failed to create request: %v\n", "❌ リクエストの作成に失敗しました: %v\n", "❌ İstek oluşturulamadı: %v\n", err))
		os.Exit(1)
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 无法连接到网关 (端口 %d): %v\n", "❌ 無法連線到閘道 (連接埠 %d): %v\n", "❌ Unable to connect to gateway (port %d): %v\n", "❌ ゲートウェイ (ポート %d) に接続できません: %v\n", "❌ Gateway'e bağlanılamadı (port %d): %v\n", targetPort, err))
		fmt.Fprint(os.Stderr, i18n.T5(
			"   请确认网关是否已在运行 (启动命令: aggy 或 aggy run)\n",
			"   請確認閘道是否已在執行 (啟動指令: aggy 或 aggy run)\n",
			"   Please make sure the gateway is running (start with: aggy or aggy run)\n",
			"   ゲートウェイが起動しているか確認してください (起動コマンド: aggy または aggy run)\n",
			"   Lütfen Gateway'in çalıştığından emin olun (başlatma komutu: aggy veya aggy run)\n",
		))
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 网关拒绝签发配对码 (HTTP %d): %s\n", "❌ 閘道拒絕簽發配對碼 (HTTP %d): %s\n", "❌ Gateway refused to issue pairing code (HTTP %d): %s\n", "❌ ゲートウェイがペアリングコードの発行を拒否しました (HTTP %d): %s\n", "❌ Gateway eşleştirme kodu üretmeyi reddetti (HTTP %d): %s\n", resp.StatusCode, strings.TrimSpace(string(body))))
		if resp.StatusCode == http.StatusUnauthorized {
			fmt.Fprint(os.Stderr, i18n.T5(
				"   提示: 请确认管理员令牌已配置在环境变量 MULTIGRAVITY_ADMIN_TOKEN 或 ~/.agy/admin_token。\n",
				"   提示: 請確認管理員權杖已設定在環境變數 MULTIGRAVITY_ADMIN_TOKEN 或 ~/.agy/admin_token。\n",
				"   Tip: Please ensure admin token is configured in MULTIGRAVITY_ADMIN_TOKEN or ~/.agy/admin_token.\n",
				"   ヒント: MULTIGRAVITY_ADMIN_TOKEN または ~/.agy/admin_token に管理者トークンが設定されているか確認してください。\n",
				"   İpucu: Yönetici Token'ının MULTIGRAVITY_ADMIN_TOKEN ortam değişkeninde veya ~/.agy/admin_token dosyasında tanımlı olduğundan emin olun.\n",
			))
		}
		os.Exit(1)
	}

	var sessionResp struct {
		Code      string    `json:"code"`
		URI       string    `json:"uri"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sessionResp); err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf5("❌ 解析网关返回失败: %v\n", "❌ 解析閘道回應失敗: %v\n", "❌ Failed to parse gateway response: %v\n", "❌ ゲートウェイ応答の解析に失敗しました: %v\n", "❌ Gateway yanıtı ayrıştırılamadı: %v\n", err))
		os.Exit(1)
	}

	outputPairingSessionWithOptions(os.Stdout, os.Stderr, pairingOutputOptions{
		Code:        sessionResp.Code,
		URI:         sessionResp.URI,
		ExpiresAt:   sessionResp.ExpiresAt,
		URIOnly:     uriOnly,
		CopyClip:    shouldCopy,
		OpenBrowser: shouldOpen,
		PNGPath:     pngPath,
		DataDir:     config.GetDataDir(),
		IsTTY:       isInteractiveFile(os.Stdout),
		CopyFn:      copyTextToClipboard,
		OpenFn:      openLocalFileInBrowser,
	})
}

func outputPairingSession(
	out io.Writer,
	errOut io.Writer,
	code string,
	uri string,
	uriOnly bool,
	copyClip bool,
	copyFn func(string) error,
) {
	outputPairingSessionWithOptions(out, errOut, pairingOutputOptions{
		Code:     code,
		URI:      uri,
		URIOnly:  uriOnly,
		CopyClip: copyClip,
		IsTTY:    out == os.Stdout && isInteractiveFile(os.Stdout),
		CopyFn:   copyFn,
	})
}

func runListCmd(args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.T5("网关端口", "閘道連接埠", "Gateway port", "ゲートウェイポート", "Gateway portu"))
	_ = fs.Parse(args)

	targetPort := *portFlag
	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	urlStr := fmt.Sprintf("http://%s:%d/api/v1/devices", localControlHost(), targetPort)

	var devices []auth.PairedDevice
	online := false
	mode := i18n.T5(
		"离线模式 (直接读取本地凭据)",
		"離線模式 (直接讀取本機憑證)",
		"Offline mode (direct read from local credentials)",
		"オフラインモード (ローカル資格情報を直接読込)",
		"Çevrimdışı mod (yerel kimlik bilgileri doğrudan okundu)",
	)

	client := &http.Client{
		Timeout:   2 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}
	req, _ := http.NewRequest(http.MethodGet, urlStr, nil)
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	if resp, err := client.Do(req); err == nil {
		if resp.StatusCode == http.StatusOK {
			online = true
			mode = i18n.T5(
				"在线模式 (网关实时探测)",
				"線上模式 (閘道即時偵測)",
				"Online mode (connected to running gateway)",
				"オンラインモード (稼働中ゲートウェイに接続)",
				"Çevrimiçi mod (çalışan Gateway'e bağlı)",
			)
			_ = json.NewDecoder(resp.Body).Decode(&devices)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}
	if !online {
		store, err := auth.NewAuthStore("")
		if err == nil {
			defer store.Close()
			devices = store.ListDevices()
		}
	}

	printDeviceTable(devices, mode)
}

func printDeviceTable(devices []auth.PairedDevice, mode string) {
	fmt.Println("========================================================================================================")
	if len(devices) == 0 {
		fmt.Print(i18n.Sprintf5(
			"ℹ️  当前暂无已配对设备 (%s)\n",
			"ℹ️  目前尚無已配對裝置 (%s)\n",
			"ℹ️  No paired devices found (%s)\n",
			"ℹ️  ペアリング済みデバイスはありません (%s)\n",
			"ℹ️  Eşleştirilmiş cihaz bulunamadı (%s)\n",
			mode,
		))
		fmt.Println(i18n.T5(
			"💡 提示: 执行 aggy pair 可生成配对二维码与扫码链接。",
			"💡 提示: 執行 aggy pair 可產生配對 QR Code 與掃碼連結。",
			"💡 Tip: Run 'aggy pair' to generate a pairing QR code and link.",
			"💡 ヒント: 'aggy pair' でペアリング QR コードとリンクを生成できます。",
			"💡 İpucu: Eşleştirme QR kodu ve bağlantısı oluşturmak için 'aggy pair' çalıştırın.",
		))
		fmt.Println("========================================================================================================")
		return
	}

	fmt.Print(i18n.Sprintf5(
		"📱 AnGe-Gravity 已配对设备列表 (共 %d 台 | %s)\n",
		"📱 AnGe-Gravity 已配對裝置清單 (共 %d 台 | %s)\n",
		"📱 AnGe-Gravity Paired Devices (%d total | %s)\n",
		"📱 AnGe-Gravity ペアリング済みデバイス一覧 (計 %d 台 | %s)\n",
		"📱 AnGe-Gravity Eşleştirilmiş Cihazlar (Toplam %d | %s)\n",
		len(devices), mode,
	))
	fmt.Println("========================================================================================================")

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, i18n.T5(
		"设备 ID\t设备名称\t平台\t首次配对时间\t最后活跃时间\t最后 IP",
		"裝置 ID\t裝置名稱\t平台\t首次配對時間\t最後活躍時間\t最後 IP",
		"DEVICE ID\tDEVICE NAME\tPLATFORM\tFIRST PAIRED\tLAST ACTIVE\tLAST IP",
		"デバイス ID\tデバイス名\tプラットフォーム\t初回ペアリング\t最終アクティブ\t最終 IP",
		"CİHAZ ID\tCİHAZ ADI\tPLATFORM\tİLK EŞLEŞTİRME\tSON AKTİF\tSON IP",
	))
	fmt.Fprintln(w, "-------\t-----------\t--------\t------------\t------------\t-------")
	for _, dev := range devices {
		created := "-"
		if !dev.CreatedAt.IsZero() {
			created = dev.CreatedAt.Format("2006-01-02 15:04:05")
		}
		lastSeen := "-"
		if !dev.LastSeenAt.IsZero() {
			lastSeen = dev.LastSeenAt.Format("2006-01-02 15:04:05")
		}
		lastIP := dev.LastSeenIP
		if lastIP == "" {
			lastIP = "-"
		}
		name := dev.DeviceName
		if name == "" {
			name = i18n.T5("未知设备", "未知裝置", "Unknown Device", "不明なデバイス", "Bilinmeyen Cihaz")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", dev.DeviceID, name, dev.Platform, created, lastSeen, lastIP)
	}
	w.Flush()
	fmt.Println("========================================================================================================")
	fmt.Println(i18n.T5(
		"💡 提示: 执行 aggy clear all 可清空所有设备授权；执行 aggy pair 可生成新配对二维码。",
		"💡 提示: 執行 aggy clear all 可清空所有裝置授權；執行 aggy pair 可產生新配對 QR Code。",
		"💡 Tip: Run 'aggy clear all' to revoke all device credentials; run 'aggy pair' to generate a new QR code.",
		"💡 ヒント: 'aggy clear all' で全端末の認可を取り消し、'aggy pair' で新しい QR コードを発行できます。",
		"💡 İpucu: Tüm cihaz yetkilerini iptal etmek için 'aggy clear all', yeni QR kod oluşturmak için 'aggy pair' çalıştırın.",
	))
}

func runClearCmd(args []string) {
	target := "all"
	if len(args) > 0 && args[0] != "" {
		if args[0] == "all" && len(args) > 1 {
			target = args[1]
		} else {
			target = args[0]
		}
	}

	targetPort := defaultPort()
	adminToken := auth.GetAdminToken()
	if adminToken == "" {
		if path, _, err := auth.EnsureAdminToken(false); err == nil && path != "" {
			if b, err := os.ReadFile(path); err == nil {
				adminToken = strings.TrimSpace(string(b))
			}
		}
	}

	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}

	urlStr := fmt.Sprintf("http://%s:%d/api/v1/devices/%s", localControlHost(), targetPort, target)
	req, _ := http.NewRequest(http.MethodDelete, urlStr, nil)
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	if resp, err := client.Do(req); err == nil {
		status := resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if status == http.StatusOK || status == http.StatusNoContent {
			if target == "all" {
				fmt.Println(i18n.T5(
					"✅ [在线网关] 已成功清除所有已配对设备授权。",
					"✅ [線上閘道] 已成功清除所有已配對裝置授權。",
					"✅ [Online Gateway] Successfully revoked all paired device authorizations.",
					"✅ [オンラインゲートウェイ] 全ペアリング済みデバイスの認可を取り消しました。",
					"✅ [Çevrimiçi Gateway] Tüm eşleştirilmiş cihaz yetkileri iptal edildi.",
				))
			} else {
				fmt.Print(i18n.Sprintf5(
					"✅ [在线网关] 已成功清除设备 [%s] 的授权。\n",
					"✅ [線上閘道] 已成功清除裝置 [%s] 的授權。\n",
					"✅ [Online Gateway] Successfully revoked authorization for device [%s].\n",
					"✅ [オンラインゲートウェイ] デバイス [%s] の認可を取り消しました。\n",
					"✅ [Çevrimiçi Gateway] [%s] cihazının yetkisi iptal edildi.\n",
					target,
				))
			}
			return
		}
	}

	// Offline fallback
	store, err := auth.NewAuthStore("")
	if err != nil {
		fmt.Fprint(os.Stderr, i18n.Sprintf5(
			"❌ 无法打开设备凭据存储: %v\n",
			"❌ 無法開啟裝置憑證儲存: %v\n",
			"❌ Failed to open device credentials store: %v\n",
			"❌ デバイス資格情報ストアを開けませんでした: %v\n",
			"❌ Cihaz kimlik bilgisi deposu açılamadı: %v\n",
			err,
		))
		os.Exit(1)
	}
	defer store.Close()
	if target == "all" {
		count := len(store.ListDevices())
		store.ClearAll()
		fmt.Print(i18n.Sprintf5(
			"✅ [离线模式] 已清除全部 %d 台已配对设备授权。\n",
			"✅ [離線模式] 已清除全部 %d 台已配對裝置授權。\n",
			"✅ [Offline Mode] Revoked authorizations for all %d paired device(s).\n",
			"✅ [オフラインモード] 全 %d 台のペアリング済みデバイスの認可を取り消しました。\n",
			"✅ [Çevrimdışı Mod] Toplam %d eşleştirilmiş cihazın yetkisi iptal edildi.\n",
			count,
		))
	} else {
		if err := store.RemoveDevice(target); err == nil {
			fmt.Print(i18n.Sprintf5(
				"✅ [离线模式] 已成功清除设备 [%s] 的授权。\n",
				"✅ [離線模式] 已成功清除裝置 [%s] 的授權。\n",
				"✅ [Offline Mode] Successfully revoked authorization for device [%s].\n",
				"✅ [オフラインモード] デバイス [%s] の認可を取り消しました。\n",
				"✅ [Çevrimdışı Mod] [%s] cihazının yetkisi iptal edildi.\n",
				target,
			))
		} else {
			fmt.Print(i18n.Sprintf5(
				"⚠️  [离线模式] 清除设备失败: %v\n",
				"⚠️  [離線模式] 清除裝置失敗: %v\n",
				"⚠️  [Offline Mode] Failed to revoke device: %v\n",
				"⚠️  [オフラインモード] デバイスの認可取り消しに失敗しました: %v\n",
				"⚠️  [Çevrimdışı Mod] Cihaz yetkisi iptal edilemedi: %v\n",
				err,
			))
		}
	}
}

// buildRouter constructs and wraps the HTTP routing mux with middleware.
func buildRouter(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
) http.Handler {
	return buildRouterWithWSAddr(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, nil)
}

func buildRouterWithWSAddr(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
) http.Handler {
	return buildRouterWithHub(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, localWSAddr, nil)
}

type routerOptions struct {
	LocalWSAddr     func() string
	HubMgr          *hub.Hub
	NodeAgent       *hub.NodeAgent
	RelayDisableWeb bool
	StrictReplay    bool
	QuotaAlerter    *cockpit.QuotaAlerterHandle
	QuotaAlerterFn  func() *cockpit.QuotaAlerterHandle
	AdminConsole    *auth.AdminConsole
	CodexService    *codex.Service
	EngineConfigFn  func() auth.EngineRuntimeConfig
	Notifier        *notifier.Notifier
}

// fetchLiveQuota reads the active account and its quota buckets directly from the local
// Antigravity language server. Shared by both the quota panel APIs and the background alerter.
func fetchLiveQuota(p *proxy.Proxy, logWarn bool) (*cockpit.AccountQuota, string, bool) {
	if p == nil {
		return nil, "", false
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, "", false
	}
	acc, err := cockpit.FetchLiveQuota(cockpit.LiveQuotaClient(), p.UpstreamBaseURL(port), token)
	if err != nil {
		if logWarn {
			slog.Warn("[Cockpit] live quota unavailable", "err", err)
		}
		return nil, "", true
	}
	return acc, acc.Email, true
}

// fetchQuotaPanelSnapshot builds the single-source-of-truth quota response used by
// /api/v1/cockpit/quotas, the quota guardian, and the threshold auto-switch engine.
func fetchQuotaPanelSnapshot(p *proxy.Proxy, logWarn bool) (*cockpit.CockpitQuotaResponse, string, bool, error) {
	live, liveEmail, upstreamProbed := fetchLiveQuota(p, logWarn)
	if liveEmail == "" && !upstreamProbed && p != nil {
		liveEmail, _, _ = p.GetActiveUserStatus()
	}
	resp, err := cockpit.BuildQuotaResponse(live, liveEmail)
	return resp, liveEmail, live != nil, err
}

func wrapForceE2EEHandler(router http.Handler, disableWeb bool) http.Handler {
	guarded := e2ee.RelayGuardMiddlewareWithOptions(router, e2ee.RelayGuardOptions{DisableWeb: disableWeb})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requiresE2EE := auth.IsProxiedRequest(r) ||
			(!auth.IsLoopbackAddr(r.RemoteAddr) && !auth.IsPrivateLANAddr(r.RemoteAddr))
		if requiresE2EE {
			r = r.WithContext(e2ee.WithRelayTransport(r.Context()))
			guarded.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	})
}

func buildRouterWithHub(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
	hubMgr *hub.Hub,
) http.Handler {
	return buildRouterWithOptions(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, routerOptions{
		LocalWSAddr:  localWSAddr,
		HubMgr:       hubMgr,
		StrictReplay: config.GetStrictE2EEReplay(),
	})
}

func buildRouterWithOptions(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	opts routerOptions,
) http.Handler {
	if authPolicy.AdminSessionValidator == nil && opts.AdminConsole != nil {
		authPolicy.AdminSessionValidator = opts.AdminConsole.HasValidSession
	}
	localWSAddr := opts.LocalWSAddr
	hubMgr := opts.HubMgr
	relayDisableWeb := opts.RelayDisableWeb
	resolveQuotaAlerter := func() *cockpit.QuotaAlerterHandle {
		if opts.QuotaAlerterFn != nil {
			return opts.QuotaAlerterFn()
		}
		return opts.QuotaAlerter
	}
	resolveEngineCfg := func() auth.EngineRuntimeConfig {
		if opts.EngineConfigFn != nil {
			return opts.EngineConfigFn()
		}
		if opts.AdminConsole != nil {
			return opts.AdminConsole.EngineConfig()
		}
		rt, _, _, _ := auth.NormalizeEngineConfig(auth.AdminConsoleConfig{}, true)
		return rt
	}
	codexHandler := codex.NewHandler(opts.CodexService)
	if opts.Notifier != nil && p != nil {
		p.SetNotificationSink(opts.Notifier)
	}
	resolveNotifier := func() *notifier.Notifier {
		if opts.Notifier != nil {
			if p != nil {
				if cur, _ := p.NotificationSink().(*notifier.Notifier); cur != opts.Notifier {
					p.SetNotificationSink(opts.Notifier)
				}
			}
			return opts.Notifier
		}
		if p != nil {
			if sink, _ := p.NotificationSink().(*notifier.Notifier); sink != nil {
				return sink
			}
		}
		return nil
	}

	rootMux := http.NewServeMux()

	// E2EE transport handler (zero-knowledge relay envelope termination)
	e2eeHandler := &e2ee.Handler{
		Identity: authHandler.E2EEIdentity(),
		LookupKey: func(deviceID string) ([]byte, bool) {
			return authStore.GetDeviceE2EEKey(deviceID)
		},
		ValidateToken: func(rawToken string) (string, bool) {
			dev, ok := authStore.ValidateToken(rawToken)
			if !ok || dev == nil {
				return "", false
			}
			return dev.DeviceID, true
		},
		LocalWSAddr:    localWSAddr,
		PairDispatcher: authHandler.PairFromEncryptedPayload,
		StrictReplay:   opts.StrictReplay,
	}

	// Auth & E2EE endpoints
	rootMux.HandleFunc("/api/v1/auth/pair", authHandler.HandlePair)
	rootMux.HandleFunc("/api/v1/auth/unpair", authHandler.HandleUnpair)
	rootMux.HandleFunc("/api/v1/auth/logout", authHandler.HandleLogout)
	rootMux.HandleFunc("/api/v1/auth/session", authHandler.HandleNewPairingSession)
	rootMux.HandleFunc("/api/v1/auth/endpoints", authHandler.HandleEndpoints)
	rootMux.HandleFunc("POST /api/v1/auth/e2ee/upgrade", authHandler.HandleE2EEUpgrade)
	rootMux.HandleFunc("POST /api/v1/auth/ws-ticket", authHandler.HandleWSTicket)
	rootMux.HandleFunc("/api/v1/e2ee/rpc", e2eeHandler.HandleRPC)
	rootMux.HandleFunc("/api/v1/e2ee/pair", e2eeHandler.HandleEncryptedPair)
	rootMux.HandleFunc("/api/v1/e2ee/ws", e2eeHandler.HandleWS)
	rootMux.HandleFunc("/api/v1/devices/", authHandler.HandleDevices)
	rootMux.HandleFunc("/api/v1/devices", authHandler.HandleDevices)

	// Standalone /admin configuration console routes
	rootMux.HandleFunc("GET /admin", web.ServeAdminPage)
	rootMux.HandleFunc("GET /admin/", web.ServeAdminPage)
	rootMux.HandleFunc("GET /admin.css", web.ServeAdminAsset)
	rootMux.HandleFunc("GET /admin.js", web.ServeAdminAsset)
	if opts.AdminConsole != nil {
		rootMux.HandleFunc("/api/v1/admin/", opts.AdminConsole.HandleHTTP)
	}

	// Mobile push token registration endpoint (supports iOS APNs Alert/LiveActivity & Android FCM)
	setJSONDeadline := func(w http.ResponseWriter) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Second))
	}

	rootMux.HandleFunc("POST /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var req struct {
			Platform              string `json:"platform"`
			TokenType             string `json:"token_type"` // "alert" | "live_activity_start" | "live_activity_update" | "preferences"
			Token                 string `json:"token"`
			FCMToken              string `json:"fcm_token"`
			DeviceToken           string `json:"device_token"`
			APNSEnv               string `json:"apns_env"` // "production" | "sandbox"
			CascadeID             string `json:"cascade_id"`
			DeviceID              string `json:"device_id"`
			NotificationsEnabled  *bool  `json:"notifications_enabled"`
			LiveActivitiesEnabled *bool  `json:"live_activities_enabled"`
			SoundComplete         string `json:"sound_complete"`
			SoundAction           string `json:"sound_action"`
			SoundError            string `json:"sound_error"`
			Lang                  string `json:"lang"`
			ShowGatewayLabel      *bool  `json:"show_gateway_label"`
			GatewayLabel          string `json:"gateway_label"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}

		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to register push tokens"})
			return
		}

		platform := strings.ToLower(strings.TrimSpace(req.Platform))
		tokenType := strings.ToLower(strings.TrimSpace(req.TokenType))
		pushToken := strings.TrimSpace(req.Token)
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.FCMToken)
		}
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.DeviceToken)
		}

		requestedID := strings.TrimSpace(req.DeviceID)
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				// LOW-01: Non-admin paired devices may only register/modify their own device_id.
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot modify another device's push token"})
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}

		// iOS APNs native push & Live Activity registration path
		if platform == "ios" || (platform != "android" && (tokenType == "alert" || tokenType == "live_activity_start" || tokenType == "live_activity_update" || tokenType == "preferences")) {
			if deviceID == "" {
				deviceID = "ios-default"
			}

			sink := resolveNotifier()
			if sink == nil || sink.APNsClient() == nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "apns relay is disabled on gateway"})
				return
			}
			store := sink.APNsClient().Store()
			if tokenType == "" {
				tokenType = "alert"
			}

			var err error
			switch tokenType {
			case "alert":
				err = store.UpsertAlertToken(deviceID, "ios", pushToken, req.APNSEnv, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "" || req.SoundError != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction, req.SoundError)
				}
			case "live_activity_start":
				err = store.UpsertLiveActivityStartToken(deviceID, "ios", pushToken, req.APNSEnv, req.LiveActivitiesEnabled)
			case "live_activity_update":
				err = store.UpsertLiveActivityToken(deviceID, "ios", req.CascadeID, pushToken, req.APNSEnv)
			case "preferences":
				err = store.UpdatePreferences(deviceID, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "" || req.SoundError != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction, req.SoundError)
				}
			default:
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported token_type"})
				return
			}
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if strings.TrimSpace(req.Lang) != "" {
				_ = store.UpdateLanguage(deviceID, req.Lang)
			}
			if req.ShowGatewayLabel != nil || strings.TrimSpace(req.GatewayLabel) != "" {
				_ = store.UpdateGatewayLabel(deviceID, req.ShowGatewayLabel, req.GatewayLabel)
			}

			slog.Info(fmt.Sprintf("[PushToken] 📱 Registered iOS %s token (%s)", tokenType, config.RedactFCMKey(pushToken)),
				"device_id", deviceID, "env", req.APNSEnv)
			writeJSON(w, http.StatusOK, map[string]any{
				"status":     "ok",
				"platform":   "ios",
				"token_type": tokenType,
				"device_id":  deviceID,
			})
			return
		}

		// Multi-device Android FCM registration & preferences path
		if tokenType != "preferences" && pushToken == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "token is required"})
			return
		}
		if deviceID == "" {
			deviceID = "android-default"
		}

		sink := resolveNotifier()
		if sink == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "notifier unavailable"})
			return
		}
		fcmToken := pushToken
		if tokenType == "preferences" {
			fcmToken = ""
		}
		if err := sink.UpsertFCMDeviceWithSounds(
			deviceID,
			fcmToken,
			req.Lang,
			req.NotificationsEnabled,
			req.ShowGatewayLabel,
			req.GatewayLabel,
			req.SoundComplete,
			req.SoundAction,
			req.SoundError,
		); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		respPlatform := strings.TrimSpace(req.Platform)
		if respPlatform == "" {
			respPlatform = "android"
		}
		if tokenType == "preferences" {
			slog.Info("[PushToken] 🔔 Updated Android push preferences",
				"device_id", deviceID,
				"sound_complete", req.SoundComplete,
				"sound_action", req.SoundAction,
				"sound_error", req.SoundError,
			)
			writeJSON(w, http.StatusOK, map[string]string{
				"status":     "ok",
				"platform":   respPlatform,
				"token_type": "preferences",
				"device_id":  deviceID,
				"message":    "push preferences updated successfully",
			})
			return
		}

		slog.Info(fmt.Sprintf("[PushToken] 📱 Registered %s push token: %s", respPlatform, config.RedactFCMKey(pushToken)), "device_id", deviceID)
		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"platform":  respPlatform,
			"device_id": deviceID,
			"message":   "push token registered successfully",
		})
	})

	// Standard Web Push (RFC 8030 + VAPID) subscription endpoints for iOS Home Screen PWA & browsers
	rootMux.HandleFunc("GET /api/v1/push/vapid-key", func(w http.ResponseWriter, r *http.Request) {
		sink := resolveNotifier()
		wp := (*notifier.WebPushClient)(nil)
		if sink != nil {
			wp = sink.WebPushClient()
		}
		if wp == nil || wp.PublicKey() == "" {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"enabled": false, "error": "web push unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":    true,
			"public_key": wp.PublicKey(),
		})
	})

	rootMux.HandleFunc("POST /api/v1/push/web-subscribe", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		sink := resolveNotifier()
		if sink == nil || sink.WebPushClient() == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "web push unavailable"})
			return
		}
		var req struct {
			Endpoint string `json:"endpoint"`
			Keys     struct {
				P256DH string `json:"p256dh"`
				Auth   string `json:"auth"`
			} `json:"keys"`
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
			Lang   string `json:"lang"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		p256dh := strings.TrimSpace(req.Keys.P256DH)
		if p256dh == "" {
			p256dh = strings.TrimSpace(req.P256DH)
		}
		authKey := strings.TrimSpace(req.Keys.Auth)
		if authKey == "" {
			authKey = strings.TrimSpace(req.Auth)
		}
		deviceID := ""
		if authedDev, ok := auth.DeviceFromContext(r.Context()); ok && authedDev != nil {
			deviceID = authedDev.DeviceID
		}
		err := sink.WebPushClient().Upsert(notifier.WebPushSubscription{
			Endpoint:  req.Endpoint,
			P256DH:    p256dh,
			Auth:      authKey,
			DeviceID:  deviceID,
			Lang:      strings.TrimSpace(req.Lang),
			UserAgent: r.UserAgent(),
		})
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		slog.Info("[WebPush] 📱 已注册 Web Push 锁屏推送订阅", "device_id", deviceID, "total", sink.WebPushClient().Count())
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})

	rootMux.HandleFunc("POST /api/v1/push/web-unsubscribe", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		sink := resolveNotifier()
		if sink == nil || sink.WebPushClient() == nil {
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
			return
		}
		var req struct {
			Endpoint string `json:"endpoint"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		_ = sink.WebPushClient().Remove(req.Endpoint)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})

	// Smart notification alert preferences (task completion, stall, cache miss, quota alerts)
	rootMux.HandleFunc("GET /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		if sink := resolveNotifier(); sink != nil {
			writeJSON(w, http.StatusOK, sink.AlertPreferences())
			return
		}
		writeJSON(w, http.StatusOK, notifier.DefaultAlertPreferences())
	})

	rootMux.HandleFunc("POST /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to modify notification preferences"})
			return
		}
		var patch notifier.AlertPreferencesPatch
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
		sink := resolveNotifier()
		if sink == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "notifier unavailable"})
			return
		}
		updated, err := sink.UpdateAlertPreferences(patch)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		slog.Info("[PushPrefs] Updated notification alert preferences",
			"task_completion", updated.TaskCompletion,
			"task_stall", updated.TaskStall,
			"cache_miss", updated.CacheMiss,
			"cache_miss_mode", updated.CacheMissMode,
			"quota_low", updated.QuotaLow,
			"quota_bonus_reset", updated.QuotaBonusReset,
			"quota_anomaly", updated.QuotaAnomaly,
		)
		writeJSON(w, http.StatusOK, updated)
	})

	// Read-only background shadow audit summary for prompt cache miss monitoring
	rootMux.HandleFunc("GET /api/v1/audit/cache-miss", func(w http.ResponseWriter, r *http.Request) {
		if sink := resolveNotifier(); sink != nil {
			if aud := sink.CacheMissAuditor(); aud != nil {
				writeJSON(w, http.StatusOK, aud.Summary())
				return
			}
		}
		writeJSON(w, http.StatusOK, notifier.CacheMissAuditSummary{Mode: notifier.CacheMissAlertMode()})
	})

	// Mobile push token removal endpoint (called when unpairing or disabling notifications/Live Activities)
	rootMux.HandleFunc("DELETE /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: pairing required to remove push tokens"})
			return
		}
		requestedID := strings.TrimSpace(r.URL.Query().Get("device_id"))
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot remove another device's push token"})
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}
		if deviceID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "device_id is required"})
			return
		}
		tokenType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("token_type")))
		cascadeID := strings.TrimSpace(r.URL.Query().Get("cascade_id"))

		if sink := resolveNotifier(); sink != nil {
			if store := sink.PushStore(); store != nil {
				switch tokenType {
				case "live_activity_update":
					if cascadeID != "" {
						store.RemoveLiveActivityToken(deviceID, cascadeID)
					}
				case "alert":
					store.ClearAlertToken(deviceID, "")
				case "fcm":
					store.ClearFCMToken(deviceID, "")
				case "live_activity_start":
					store.ClearLiveActivityStartToken(deviceID, "")
				default:
					store.RemoveDevice(deviceID)
				}
			}
		}

		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"device_id": deviceID,
		})
	})

	// Cockpit endpoints (using the same live quota snapshot helpers as the quota guardian)
	rootMux.Handle("GET /api/v1/cockpit/quotas", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		engCfg := resolveEngineCfg()
		wantOnlyChatGPT := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("engine")), auth.EngineChatGPT)
		var quotas *cockpit.CockpitQuotaResponse
		var liveEmail string
		var hasLive bool
		if engCfg.AntigravityEnabled && !wantOnlyChatGPT {
			var err error
			quotas, liveEmail, hasLive, err = fetchQuotaPanelSnapshot(p, true)
			if err != nil {
				slog.Warn("[Cockpit] GetQuotas failed", "err", err)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load quotas"})
				return
			}
		} else {
			quotas, _ = cockpit.BuildQuotaResponse(nil, "")
			if quotas == nil {
				quotas = &cockpit.CockpitQuotaResponse{UpdatedAt: time.Now().UnixMilli()}
			}
		}
		if opts.CodexService != nil && (engCfg.ChatGPTEnabled || wantOnlyChatGPT) {
			quotas.ChatGPTQuota = opts.CodexService.QuotaSummary(r.Context())
		}
		if liveEmail != "" {
			p.ObserveLiveAccountEmail(liveEmail)
		}
		writeJSON(w, http.StatusOK, quotas)
		if hasLive {
			if qa := resolveQuotaAlerter(); qa != nil {
				go qa.ObserveSnapshot(quotas, liveEmail)
			}
		}
	})))
	rootMux.Handle("GET /api/v1/cockpit/tokens/history", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("force") == "true"
		history, err := cockpit.GetTokenHistory(force)
		if err != nil {
			slog.Warn("[Cockpit] GetTokenHistory failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load token history"})
			return
		}
		writeJSON(w, http.StatusOK, history)
	})))
	rootMux.Handle("POST /api/v1/cockpit/refresh", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		mode := cockpit.ParseRefreshMode(r.URL.Query().Get("mode"))
		live, liveEmail, upstreamProbed := fetchLiveQuota(p, true)
		if liveEmail == "" && !upstreamProbed {
			liveEmail, _, _ = p.GetActiveUserStatus()
		}

		var outcome cockpit.RefreshOutcome
		if cockpit.IsCockpitInstalled() {
			slog.Info("[Cockpit] Triggering backup quota refresh...", "mode", mode)
			_, outcome = cockpit.RefreshBackupQuotas(mode, liveEmail)
			if outcome.Err != nil {
				slog.Warn("[Cockpit] Backup quota refresh warning", "mode", mode, "status", outcome.Status, "err", outcome.Err)
			}
		} else {
			outcome.Status = cockpit.RefreshStatusNoBackups
		}

		quotas, err := cockpit.BuildQuotaResponse(live, liveEmail)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load quotas"})
			return
		}
		quotas.RefreshStatus = outcome.Status
		quotas.CooldownRemainingSec = outcome.CooldownRemainingSec
		slog.Info("[Cockpit] Quota refresh handled", "mode", mode, "status", outcome.Status, "cooldown_remaining_sec", outcome.CooldownRemainingSec)
		if liveEmail != "" {
			p.ObserveLiveAccountEmail(liveEmail)
		}
		if outcome.Status == cockpit.RefreshStatusRefreshed {
			p.BroadcastQuotaChanged(liveEmail, cockpit.CurrentAccountEpoch(), "manual_refresh")
		}
		if opts.CodexService != nil && resolveEngineCfg().ChatGPTEnabled {
			quotas.ChatGPTQuota = opts.CodexService.QuotaSummary(r.Context())
		}
		writeJSON(w, http.StatusOK, quotas)
		if live != nil {
			if qa := resolveQuotaAlerter(); qa != nil {
				go qa.ObserveSnapshot(quotas, liveEmail)
			}
		}
	})))
	rootMux.HandleFunc("POST /api/v1/cockpit/switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var req struct {
			AccountID string `json:"account_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "account_id is required"})
			return
		}
		targetID := strings.TrimSpace(req.AccountID)
		if !cockpit.IsSafeAccountIdentifier(targetID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid account_id"})
			return
		}
		if !cockpit.IsCockpitInstalled() {
			writeJSON(w, http.StatusConflict, map[string]string{"error": cockpit.CockpitInstallHint, "code": "COCKPIT_REQUIRED"})
			return
		}
		slog.Info(fmt.Sprintf("[Cockpit] Switching account to: %s (quit Antigravity first, then Cockpit inject+relaunch)", targetID))
		if err := cockpit.SwitchAccount(targetID); err != nil {
			slog.Warn("[Cockpit] SwitchAccount failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to switch account"})
			return
		}
		if insp != nil {
			if br, ok := insp.(inspector.BackoffResetter); ok {
				br.ResetBackoff()
			}
			if fs, ok := insp.(inspector.ForceScanner); ok {
				fs.ForceScan()
			} else {
				insp.Scan()
			}
		}
		switchedEmail, epoch := p.FinalizeAccountSwitch(r.Context(), targetID, "manual_switch")
		slog.Info(fmt.Sprintf("[Cockpit] Account switched successfully to: %s (epoch=%d)", switchedEmail, epoch))
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        "ok",
			"message":       "account switched successfully",
			"account_id":    targetID,
			"email":         switchedEmail,
			"account_epoch": epoch,
		})
	})
	rootMux.HandleFunc("GET /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		writeJSON(w, http.StatusOK, cockpit.GetAutoSwitchResponse())
	})
	rootMux.HandleFunc("POST /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var patch cockpit.AutoSwitchConfigPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		resp, err := cockpit.UpdateAutoSwitchConfig(patch)
		if err != nil {
			slog.Warn("[AutoSwitch] failed to update config", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save auto-switch config"})
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// File / Artifact reading endpoint
	// Text previews (logs, source, JSON) compress well; images/PDF/video are skipped by GzipHandler.
	rootMux.Handle("GET /api/v1/files/content", web.GzipHandler(http.HandlerFunc(p.HandleFileContent)))
	rootMux.Handle("GET /api/v1/files/raw", web.GzipHandler(http.HandlerFunc(p.HandleFileRaw)))
	rootMux.Handle("GET /api/v1/files/wechat-chat", web.GzipHandler(http.HandlerFunc(p.HandleWeChatChatArchive)))
	rootMux.Handle("GET /api/v1/files/zip-entry", web.GzipHandler(http.HandlerFunc(p.HandleZipEntry)))
	// Chat file attachments (documents, archives, source files) uploaded from mobile clients
	rootMux.HandleFunc("POST /api/v1/attachments", p.HandleAttachmentUpload)
	rootMux.HandleFunc("GET /api/v1/attachments/", p.HandleAttachmentRead)
	rootMux.HandleFunc("HEAD /api/v1/attachments/", p.HandleAttachmentRead)

	// Proxy routes: APIs, WebSocket, Artifacts, Gateway status
	rootMux.Handle("/api/", web.GzipHandler(p))
	rootMux.Handle("GET /gateway/cascade/steps", web.GzipHandler(http.HandlerFunc(p.HandleCascadeSteps)))
	rootMux.Handle("/gateway/git/diff", web.GzipHandler(http.HandlerFunc(p.HandleGitDiff)))
	rootMux.Handle("/gateway/desktop-bundle.js", web.GzipHandler(http.HandlerFunc(p.HandleDesktopBundle)))
	// Standalone fallback for /gateway/hub/status (Hub mode intercepts this in hubMgr.WrapHandler before rootMux).
	rootMux.HandleFunc("GET /gateway/hub/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
			"mode":    "standalone",
			"nodes":   []any{},
		})
	})
	// ChatGPT · Codex engine routes (WebSocket MUST NOT wrap with GzipHandler)
	rootMux.HandleFunc("/gateway/codex/ws", codexHandler.HandleWS)
	rootMux.Handle("/gateway/codex/", web.GzipHandler(codexHandler))

	rootMux.Handle("/gateway/", web.GzipHandler(p))
	rootMux.Handle("/static/artifacts/", web.GzipHandler(p))
	rootMux.Handle("/connect-websocket", p)       // WebSocket: must NOT wrap with GzipHandler
	rootMux.Handle("/voice/ws", p)                // Voice WebSocket: binary Protobuf PCM stream, must NOT wrap with GzipHandler
	rootMux.Handle("/voice/", web.GzipHandler(p)) // Voice REST routes (/voice/chats, /voice/health, etc.)
	rootMux.Handle("/exa.language_server_pb.", web.GzipHandler(p))
	rootMux.Handle("/exa.language_server_pb.LanguageServerService/", web.GzipHandler(p))

	// Version, health and readiness probes
	rootMux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"version":  Version,
			"app_name": "AnGe-Gravity",
			"os":       runtime.GOOS,
		})
	})
	rootMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pk := authHandler.E2EEPubKey()
		if e2ee.IsRelayTransport(r.Context()) && relayDisableWeb {
			if pk != "" {
				w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":        "ok",
				"e2ee":          pk != "",
				"e2ee_required": true,
				"e2ee_caps":     e2ee.SupportedCapsList(),
			})
			return
		}
		resp := map[string]any{
			"status":   "ok",
			"version":  Version,
			"os":       runtime.GOOS,
			"platform": runtime.GOOS,
		}
		if pk != "" {
			w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			resp["e2ee"] = true
			resp["e2ee_pub"] = pk
			resp["e2ee_caps"] = e2ee.SupportedCapsList()
		}
		if e2ee.IsRelayTransport(r.Context()) {
			resp["e2ee_required"] = true
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		engCfg := resolveEngineCfg()
		var cur *inspector.InstanceInfo
		if insp != nil {
			cur = insp.Current()
		}
		agyReady := engCfg.AntigravityEnabled && cur != nil && cur.IsHealthy && cur.Port > 0
		chatgptReady := engCfg.ChatGPTEnabled && opts.CodexService != nil && opts.CodexService.IsHealthy()
		isReady := agyReady || chatgptReady
		status := "ready"
		httpCode := http.StatusOK
		if !isReady {
			status = "not_ready"
			httpCode = http.StatusServiceUnavailable
		}
		writeJSON(w, httpCode, map[string]any{
			"status":          status,
			"version":         Version,
			"os":              runtime.GOOS,
			"platform":        runtime.GOOS,
			"uptime_seconds":  int(time.Since(startTime).Seconds()),
			"enabled_engines": engCfg.EnabledEngines(),
		})
	})

	// Desktop & ChatGPT static assets
	rootMux.HandleFunc("GET /main.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /jetbox.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /compiled_tailwind.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /prism_bundle.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /diff_worker.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /audio_processor.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /icon.png", p.HandleDesktopStatic)
	rootMux.Handle("/symbols-icons/", http.HandlerFunc(p.HandleDesktopStatic))
	rootMux.Handle("/i18n/", http.HandlerFunc(p.HandleDesktopStatic))
	rootMux.Handle("/_chatgpt/", http.HandlerFunc(web.ServeChatGPTAsset))

	// Unified AnGe-Gravity workbench endpoint (Antigravity /desktop)
	desktopIndexGzipHandler := web.GzipHandler(http.HandlerFunc(p.HandleDesktopIndex))
	withQuery := func(basePath string, r *http.Request) string {
		if r != nil && r.URL != nil && r.URL.RawQuery != "" {
			return basePath + "?" + r.URL.RawQuery
		}
		return basePath
	}
	serveUnifiedWorkbench := func(w http.ResponseWriter, r *http.Request) {
		if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			serveDesktopRelayShellPage(w, r)
			return
		}
		if (!e2ee.IsE2EEDecrypted(r.Context()) && hasExplicitPairingCode(r)) || !authHandler.RequestAuthorized(r) {
			if e2ee.IsE2EEDecrypted(r.Context()) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			serveDesktopPairingPage(w, r)
			return
		}
		engCfg := resolveEngineCfg()
		agAvail := engCfg.AntigravityEnabled || (hubMgr != nil && hubMgr.HasRemoteAntigravitySupport())
		cxAvail := engCfg.ChatGPTEnabled || (hubMgr != nil && hubMgr.HasRemoteChatGPTSupport(""))
		if !agAvail && cxAvail {
			http.Redirect(w, r, withQuery("/chatgpt", r), http.StatusFound)
			return
		}
		desktopIndexGzipHandler.ServeHTTP(w, r)
	}

	explicitQueryNode := func(r *http.Request) (string, bool) {
		if r == nil || r.URL == nil {
			return "", false
		}
		return resolveExplicitWorkbenchQueryNode(r.URL)
	}
	isChatGPTWorkbenchAllowed := func(r *http.Request, engCfg auth.EngineRuntimeConfig) bool {
		qNode, conflict := explicitQueryNode(r)
		if conflict {
			return false
		}
		if engCfg.ChatGPTEnabled {
			return true
		}
		return hubMgr != nil && hubMgr.HasRemoteChatGPTSupport(qNode)
	}
	isAntigravityWorkbenchAllowed := func(engCfg auth.EngineRuntimeConfig) bool {
		if engCfg.AntigravityEnabled {
			return true
		}
		return hubMgr != nil && hubMgr.HasRemoteAntigravitySupport()
	}

	// Embedded ChatGPT · Codex workbench endpoint (/chatgpt)
	serveChatGPTWorkbench := func(w http.ResponseWriter, r *http.Request) {
		if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			serveDesktopRelayShellPage(w, r)
			return
		}
		if _, conflict := explicitQueryNode(r); conflict {
			http.Error(w, "conflicting node query parameters", http.StatusBadRequest)
			return
		}
		engCfg := resolveEngineCfg()
		if !isChatGPTWorkbenchAllowed(r, engCfg) {
			http.Redirect(w, r, withQuery("/desktop", r), http.StatusFound)
			return
		}
		if (!e2ee.IsE2EEDecrypted(r.Context()) && hasExplicitPairingCode(r)) || !authHandler.RequestAuthorized(r) {
			if e2ee.IsE2EEDecrypted(r.Context()) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			serveDesktopPairingPage(w, r)
			return
		}
		web.ServeChatGPTPage(w, r)
	}

	rootMux.HandleFunc("GET /desktop", func(w http.ResponseWriter, r *http.Request) {
		if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			serveDesktopRelayShellPage(w, r)
			return
		}
		engCfg := resolveEngineCfg()
		if !isAntigravityWorkbenchAllowed(engCfg) && isChatGPTWorkbenchAllowed(r, engCfg) {
			http.Redirect(w, r, withQuery("/chatgpt", r), http.StatusFound)
			return
		}
		serveUnifiedWorkbench(w, r)
	})
	rootMux.HandleFunc("GET /desktop/", func(w http.ResponseWriter, r *http.Request) {
		if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			serveDesktopRelayShellPage(w, r)
			return
		}
		engCfg := resolveEngineCfg()
		if !isAntigravityWorkbenchAllowed(engCfg) && isChatGPTWorkbenchAllowed(r, engCfg) {
			http.Redirect(w, r, withQuery("/chatgpt", r), http.StatusFound)
			return
		}
		serveUnifiedWorkbench(w, r)
	})
	rootMux.HandleFunc("GET /chatgpt", serveChatGPTWorkbench)
	rootMux.HandleFunc("GET /chatgpt/", serveChatGPTWorkbench)

	// Cross-engine notification deep links: /c/cx_<threadId> -> 302 /chatgpt?thread=<threadId>
	rootMux.HandleFunc("GET /c/", func(w http.ResponseWriter, r *http.Request) {
		rawSeg := strings.Trim(strings.TrimPrefix(r.URL.Path, "/c/"), "/")
		if idx := strings.IndexByte(rawSeg, '/'); idx >= 0 {
			rawSeg = rawSeg[:idx]
		}
		if codex.IsCodexCascadeID(rawSeg) {
			nodeParam, conflict := explicitQueryNode(r)
			if conflict {
				http.Error(w, "conflicting node query parameters", http.StatusBadRequest)
				return
			}
			target := "/chatgpt?thread=" + url.QueryEscape(codex.RawThreadID(rawSeg))
			if nodeParam != "" {
				target += "&node=" + url.QueryEscape(nodeParam)
			}
			if gw := strings.TrimSpace(r.URL.Query().Get("gw")); gw != "" {
				target += "&gw=" + url.QueryEscape(gw)
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		serveUnifiedWorkbench(w, r)
	})

	// Legacy /pwa bookmarks & Home Screen shortcuts redirect cleanly to the unified root workbench
	redirectLegacyPWA := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusFound)
	}
	rootMux.HandleFunc("GET /pwa", redirectLegacyPWA)
	rootMux.HandleFunc("GET /pwa/", redirectLegacyPWA)

	// Proactively redirect /onboarding to root to prevent web clients getting trapped
	rootMux.HandleFunc("GET /onboarding", func(w http.ResponseWriter, r *http.Request) {
		redirectURL := sanitizeLocalRedirect(r.URL.Query().Get("redirect"))
		http.Redirect(w, r, redirectURL, http.StatusTemporaryRedirect)
	})

	// Unified Web frontend: all clients (PC, phone, tablet) share the single AnGe-Gravity workbench.
	adaptiveWebHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// ConnectRPC direct proto calls
		if strings.HasPrefix(path, "/exa.language_server_pb.") {
			web.GzipHandler(p).ServeHTTP(w, r)
			return
		}

		// Embedded shared web assets (E2EE shim, unified manifests, service worker, icons, favicon)
		if strings.HasPrefix(path, "/js/") || strings.HasPrefix(path, "/_chatgpt/") ||
			path == "/manifest.json" || path == "/manifest-en.json" || path == "/manifest-ja.json" || path == "/manifest-zh-hant.json" || path == "/manifest-tr.json" ||
			path == "/manifest-desktop.json" || path == "/manifest-desktop-en.json" || path == "/manifest-desktop-ja.json" || path == "/manifest-desktop-zh-hant.json" || path == "/manifest-desktop-tr.json" ||
			path == "/sw.js" || path == "/favicon.ico" || strings.HasPrefix(path, "/icons/") {
			if strings.HasPrefix(path, "/_chatgpt/") {
				web.ServeChatGPTAsset(w, r)
				return
			}
			webHandler.ServeHTTP(w, r)
			return
		}

		// Desktop static asset fallback
		if proxy.IsDesktopStaticPath(path) {
			web.GzipHandler(http.HandlerFunc(p.HandleDesktopStatic)).ServeHTTP(w, r)
			return
		}

		if path == "/" {
			engCfg := resolveEngineCfg()
			wantEngine := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("engine")))
			deviceEnginePref := ""
			if wantEngine == "" {
				if ck, cErr := r.Cookie("mgy_active_engine"); cErr == nil && ck != nil {
					v := strings.ToLower(strings.TrimSpace(ck.Value))
					if v == auth.EngineAntigravity || v == auth.EngineChatGPT {
						deviceEnginePref = v
					}
				}
			}
			if !hasExplicitPairingCode(r) && authHandler.RequestAuthorized(r) &&
				!(e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context())) {
				agAvail := isAntigravityWorkbenchAllowed(engCfg)
				cxAvail := isChatGPTWorkbenchAllowed(r, engCfg)
				shouldGoChatGPT := false
				if !agAvail && cxAvail {
					shouldGoChatGPT = true
				} else if cxAvail {
					if wantEngine == auth.EngineChatGPT {
						shouldGoChatGPT = true
					} else if wantEngine == "" {
						if deviceEnginePref == auth.EngineChatGPT {
							shouldGoChatGPT = true
						} else if deviceEnginePref == "" && engCfg.EffectiveDefaultEngine == auth.EngineChatGPT {
							shouldGoChatGPT = true
						}
					}
				}
				if shouldGoChatGPT {
					http.Redirect(w, r, withQuery("/chatgpt", r), http.StatusFound)
					return
				}
			}
		}

		serveUnifiedWorkbench(w, r)
	})

	rootMux.Handle("/", adaptiveWebHandler)

	var innerHandler http.Handler = rootMux
	if hubMgr != nil {
		innerHandler = hubMgr.WrapHandler(rootMux)
	} else if opts.NodeAgent != nil {
		innerHandler = opts.NodeAgent.WrapHandler(rootMux)
	}
	endpointHeadersMiddleware := innerHandler

	// Wrap with security headers, authentication policy, and route/transport-aware body ceiling:
	// - Direct (non-relay) authenticated POST /api/v1/attachments: up to 200 MB (streamed to disk)
	// - Outer POST /api/v1/e2ee/rpc: 64 MiB + 64 KiB envelope headroom
	// - All other routes (and relay inner requests): 64 MiB default safety ceiling
	routeBodyLimit := func(r *http.Request) int64 {
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/api/v1/attachments":
				if !e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
					return proxy.DirectAttachmentRouteMaxBytes()
				}
				return e2ee.MaxRelayPayloadBytes
			case "/api/v1/e2ee/rpc":
				return e2ee.MaxEncryptedRPCBytes
			}
		}
		return 64 * 1024 * 1024
	}
	bodyLimitedHandler := auth.MaxBytesMiddlewareFunc(routeBodyLimit, endpointHeadersMiddleware)
	authedRouter := auth.AuthMiddlewareWithPolicy(authStore, bodyLimitedHandler, authPolicy)
	var preAuthRouter http.Handler = authedRouter
	if opts.CodexService != nil {
		preAuthRouter = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, codex.LocalBridgePathPrefix) {
				if e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context()) {
					http.Error(w, "Upgrade Required", http.StatusUpgradeRequired)
					return
				}
				opts.CodexService.HandleLocalDaemonWSBridge(w, r)
				return
			}
			authedRouter.ServeHTTP(w, r)
		})
	}
	finalRouter := auth.SecurityHeadersMiddleware(preAuthRouter)
	e2eeHandler.InnerHandler = finalRouter
	return finalRouter
}

// sanitizeLocalRedirect restricts ?redirect= targets to safe local paths (SEC-06),
// preventing open redirects to external hosts or protocol-relative URLs.
func sanitizeLocalRedirect(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" || !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") || strings.ContainsAny(u, "\\\r\n\t") {
		return "/"
	}
	if u == "/onboarding" || strings.HasPrefix(u, "/onboarding?") || strings.HasPrefix(u, "/onboarding/") {
		return "/"
	}
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Warn("[HTTP] Failed to encode JSON response", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	w.Write(data)
}

// resolvePairedStreamDeviceID extracts the real paired device_id for active WebSocket
// stream tracking (used to suppress redundant foreground Live Activity APNs pushes).
// Under TrustLAN or loopback access, AuthMiddleware injects synthetic IDs ("lan-<ip>"
// or "admin-local") without inspecting Bearer/Cookie/ticket credentials; resolve the
// real paired device_id first so LAN/Wi-Fi foreground suppression matches PushDeviceStore.
func resolvePairedStreamDeviceID(r *http.Request, store *auth.AuthStore) string {
	if r == nil {
		return ""
	}
	var ctxID string
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		ctxID = strings.TrimSpace(dev.DeviceID)
		if ctxID != "" && ctxID != "admin-local" && !strings.HasPrefix(ctxID, "lan-") {
			return ctxID
		}
	}
	if store != nil {
		if tok := auth.ExtractToken(r); tok != "" {
			if dev, ok := store.ValidateToken(tok); ok && dev != nil && strings.TrimSpace(dev.DeviceID) != "" {
				return strings.TrimSpace(dev.DeviceID)
			}
		}
		if r.URL != nil {
			if ticket := strings.TrimSpace(r.URL.Query().Get("ticket")); ticket != "" {
				if dev, ok := store.ValidateWSTicket(ticket); ok && dev != nil && strings.TrimSpace(dev.DeviceID) != "" {
					return strings.TrimSpace(dev.DeviceID)
				}
			}
		}
	}
	return ctxID
}

func resolveExplicitWorkbenchQueryNode(u *url.URL) (nodeID string, conflict bool) {
	if u == nil {
		return "", false
	}
	q := u.Query()
	var unique []string
	seen := make(map[string]struct{})
	for _, key := range []string{"node", "mgy_node"} {
		for _, raw := range q[key] {
			v := strings.TrimSpace(raw)
			if v == "" {
				continue
			}
			if _, dup := seen[v]; !dup {
				seen[v] = struct{}{}
				unique = append(unique, v)
			}
		}
	}
	if len(unique) > 1 {
		return "", true
	}
	if len(unique) == 1 {
		return unique[0], false
	}
	return "", false
}
