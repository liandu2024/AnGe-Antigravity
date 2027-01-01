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
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/codex"
	"antigravity-mobile/internal/config"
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
var Version = "2.0.0"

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

	// 0. Initialize console encoding and structured logging
	auth.InitConsole()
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
		case "reset-password":
			runResetPasswordCmd(args[1:])
			return
		case "oidc":
			runOIDCCmd(args[1:])
			return
		case "lan":
			runRetiredLegacyAuthCmd("lan")
			return
		case "list":
			runRetiredLegacyAuthCmd("list")
			return
		case "clear":
			runRetiredLegacyAuthCmd("clear")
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

// localControlHost returns the loopback host used by account recovery and Hub CLI subcommands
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
		"仅兼容旧版服务启动参数，已停止生成配对二维码",
		"僅相容舊版服務啟動參數，已停止產生配對 QR Code",
		"Legacy service flag. Pairing QR codes have been retired.",
		"旧サービス用の互換オプション。ペアリング QR コードは廃止されました",
		"Eski hizmet seçeneği. Eşleştirme QR kodları kaldırıldı.",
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
		"已废弃并忽略，局域网也需登录",
		"已廢棄並忽略，區域網路也需登入",
		"Obsolete and ignored. LAN clients must sign in.",
		"廃止済み。LAN でもログインが必要です",
		"Kullanımdan kaldırıldı. Yerel ağda da oturum açılması gerekir.",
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
	// Kept on its own port (default 58943) so account recovery CLI, LAN HTTP, and tunnels remain untouched.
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

	accountLock, err := lockAccountDataDir(config.GetDataDir())
	if err != nil {
		log.Fatalf("❌ Failed to lock gateway account data: %v", err)
	}
	defer accountLock.Close()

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

	// 3. Initialize Unified v2.0.0 Account, Session, OIDC & Admin Console Stores
	if *trustLAN {
		slog.Warn("⚠️  -trust-lan / MULTIGRAVITY_TRUST_LAN 已在 v2.0.0 废弃并忽略；所有访问均须通过账号密码或 OIDC 登录")
	}
	dataDir := config.GetDataDir()
	usersStore, err := auth.NewUsersStore(dataDir)
	if err != nil {
		log.Fatalf("❌ Failed to initialize users store: %v", err)
	}
	sessionStore, err := auth.NewSessionStore(dataDir)
	if err != nil {
		log.Fatalf("❌ Failed to initialize sessions store: %v", err)
	}
	defer sessionStore.Close()
	p.SetAuthStores(usersStore, sessionStore)

	netAddrs := auth.DetectNetworkAddresses()
	displayHost := netAddrs.LANIPv4
	if displayHost == "" {
		displayHost = "127.0.0.1"
	}
	if *host != "" && *host != "0.0.0.0" && *host != "::" && *host != "[::]" {
		displayHost = *host
	}

	gatewayName := config.DefaultGatewayName()
	if hubCfg.Mode == modeHub && hubCfg.HubName != "" {
		gatewayName = hubCfg.HubName
	} else if hubCfg.Mode == modeNode && hubCfg.NodeName != "" {
		gatewayName = hubCfg.NodeName
	}
	gatewayID := auth.LoadOrCreateGatewayID(dataDir)
	p.SetGatewayIdentity(gatewayID, gatewayName)

	adminConsole, adminErr := auth.NewAdminConsole(dataDir, *port, Version)
	if adminErr != nil {
		slog.Warn("⚠️  Failed to initialize /admin console", "err", adminErr)
	} else {
		defer adminConsole.Close()
		adminConsole.SetGatewayIdentity(gatewayID, gatewayName)
		adminConsole.SetDetectedNetwork(netAddrs.LANIPv4, *ddnsHost, *publicURLFlag)
	}

	accountHandler := auth.NewAccountHandler(usersStore, sessionStore, Version)
	defer accountHandler.Close()
	if adminConsole != nil {
		adminConsole.SetAccountHandler(accountHandler)
	}

	effectivePublicURL := ""
	if adminConsole != nil {
		effectivePublicURL = adminConsole.PublicURL()
	}
	if effectivePublicURL == "" {
		if pubRaw := strings.TrimRight(strings.TrimSpace(*publicURLFlag), "/"); pubRaw != "" {
			if !strings.Contains(pubRaw, "://") {
				pubRaw = "https://" + pubRaw
			}
			effectivePublicURL = pubRaw
		}
	}

	// 4. Initialize Push Notification & Background Watcher
	notifCfg := config.GetNotificationConfig()
	watcherCtx, cancelWatcher := context.WithCancel(context.Background())
	proxy.StartInboxJanitor(watcherCtx.Done())
	defer cancelWatcher()

	notif := notifier.NewNotifier(notifCfg)
	notif.SetGatewayIdentity(gatewayID, gatewayName)
	notif.SetUsersStore(usersStore)
	p.SetNotificationSink(notif)
	alertPrefsStore := notifier.NewAlertPreferencesStore(filepath.Join(dataDir, "notification_prefs.json"))
	notif.SetAlertPreferencesStore(alertPrefsStore)
	if cacheMode := notifier.CacheMissAlertMode(); cacheMode != notifier.CacheMissModeOff {
		cacheAuditStatePath := notifier.ResolveCacheMissAuditStatePath(dataDir)
		cacheAuditReportPath := notifier.ResolveCacheMissAuditReportPath(dataDir)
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
	p.SetDeviceIDResolver(resolveCallerStreamDeviceID)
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
	}
	notif.SetUsersStore(usersStore)
	if err := notif.BindPushSessions(sessionStore); err != nil {
		slog.Warn("[Push] 失效会话订阅已从内存移除，但未能保存清理结果", "err", err)
	}
	sessionStore.SetRevocationHooks(
		func(_ string, sessionID string) {
			notif.PurgePushBySession(sessionID)
		},
		func(userID string) {
			notif.PurgePushByUser(userID)
		},
	)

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

	// 5. Web frontend handler & auth policy wiring
	webHandler := web.Handler()

	// Start only the background components corresponding to the active engine configuration.
	engineCtrl.ApplyConfig(initialEnginesCfg)
	if codexSvc := engineCtrl.CodexService(); codexSvc != nil {
		codexSvc.SetAuthStores(usersStore, sessionStore)
	}
	if hubMgr != nil {
		hubMgr.SetAuthStores(usersStore, sessionStore)
	}

	resolveProject := func(cascadeID, sourceNodeID string) (string, string, string, []string, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if auth.NormalizeNodeID(sourceNodeID) != auth.LocalNodeID {
			if hubMgr != nil {
				return hubMgr.ResolveRemoteProjectInfo(ctx, cascadeID, sourceNodeID)
			}
			return "", "", "", nil, false
		}
		if codex.IsCodexCascadeID(cascadeID) {
			if codexSvc := engineCtrl.CodexService(); codexSvc != nil {
				pid, pPath, roots, ok := codexSvc.ResolveThreadProjectInfo(ctx, cascadeID)
				return auth.EngineChatGPT, pid, pPath, roots, ok
			}
			return auth.EngineChatGPT, "", "", nil, false
		}
		pid, pPath, roots, ok := p.ResolveCascadeProjectInfo(ctx, cascadeID)
		return auth.EngineAntigravity, pid, pPath, roots, ok
	}
	notif.SetProjectResolver(resolveProject)
	p.SetProjectResolver(resolveProject)
	if hubMgr != nil {
		hubMgr.SetProjectResolver(resolveProject)
	}

	accountHandler.SetHooks(
		func() string {
			if adminConsole != nil {
				return adminConsole.PublicURL()
			}
			return effectivePublicURL
		},
		engineCtrl.Config,
		func() (string, string) { return gatewayID, gatewayName },
		func(ctx context.Context) ([]auth.AssignableProjectItem, error) {
			return collectAssignableProjects(ctx, gatewayName, p, engineCtrl.CodexService(), hubMgr), nil
		},
		func(userID string, disabled bool) {
			if disabled {
				notif.PurgePushByUser(userID)
			}
		},
	)

	authPolicy := auth.AccountAuthPolicy{}
	if hubMgr != nil {
		authPolicy.HubTokenValidator = hubMgr.ValidateHubAuthToken
	} else if nodeAgent != nil {
		authPolicy.HubTokenValidator = nodeAgent.ValidateHubRequestToken
	}

	// 6 & 7. Build combined Root Router with Middleware
	router := buildRouterWithOptions(usersStore, sessionStore, accountHandler, p, insp, time.Now(), webHandler, authPolicy, routerOptions{
		HubMgr:         hubMgr,
		NodeAgent:      nodeAgent,
		QuotaAlerterFn: engineCtrl.ActiveQuotaAlerter,
		AdminConsole:   adminConsole,
		CodexService:   engineCtrl.CodexService(),
		EngineConfigFn: engineCtrl.Config,
		Notifier:       notif,
	})

	mainHandler := router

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
	if lanDisplay == "" && displayHost != "127.0.0.1" && !strings.Contains(displayHost, ":") {
		lanDisplay = displayHost
	}
	lanURL := "-"
	if lanDisplay != "" {
		lanURL = fmt.Sprintf("http://%s:%d", lanDisplay, *port)
	}

	userCount := len(usersStore.ListUsers(nil))
	accountDesc := i18n.T5("待初始化（打开网页设置 admin 密码）", "待初始化（開啟網頁設定 admin 密碼）", "Pending setup (open web URL to set admin password)", "未初期化（ブラウザで admin パスワードを設定）", "Kurulum bekliyor (admin parolası için web'i açın)")
	if usersStore.IsInitialized() {
		accountDesc = i18n.Sprintf5("账号密码 / OIDC 模式（共 %d 个账号）", "帳號密碼 / OIDC 模式（共 %d 個帳號）", "Accounts & OIDC (%d user(s))", "アカウント / OIDC モード（計 %d 名）", "Hesap ve OIDC modu (%d kullanıcı)", userCount)
	}

	// 打印清爽紧凑的启动看板
	fmt.Println()
	fmt.Printf("  AnGe-Gravity (aggy) v%s\n", Version)
	fmt.Println("  --------------------------------------------------")
	fmt.Print(i18n.Sprintf5(
		"  ➜  本地访问:   http://127.0.0.1:%d\n",
		"  ➜  本機存取:   http://127.0.0.1:%d\n",
		"  ➜  Local:        http://127.0.0.1:%d\n",
		"  ➜  ローカル:     http://127.0.0.1:%d\n",
		"  ➜  Yerel:        http://127.0.0.1:%d\n",
		*port,
	))
	fmt.Print(i18n.Sprintf5(
		"  ➜  管理后台:   http://127.0.0.1:%d/admin\n",
		"  ➜  管理後台:   http://127.0.0.1:%d/admin\n",
		"  ➜  Web Admin:    http://127.0.0.1:%d/admin\n",
		"  ➜  管理画面:     http://127.0.0.1:%d/admin\n",
		"  ➜  Web Yönetimi: http://127.0.0.1:%d/admin\n",
		*port,
	))
	if lanURL != "-" {
		fmt.Print(i18n.Sprintf5(
			"  ➜  局域网络:   %s\n",
			"  ➜  區域網路:   %s\n",
			"  ➜  LAN:          %s\n",
			"  ➜  LAN:          %s\n",
			"  ➜  Yerel Ağ:     %s\n",
			lanURL,
		))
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
			"  ➜  反向代理:   %s\n",
			"  ➜  反向代理:   %s\n",
			"  ➜  Public URL:   %s\n",
			"  ➜  公開 URL:     %s\n",
			"  ➜  Genel URL:    %s\n",
			effectivePublicURL,
		))
	} else if *ddnsHost != "" {
		fmt.Print(i18n.Sprintf5(
			"  ➜  外部域名:   %s\n",
			"  ➜  外部網域:   %s\n",
			"  ➜  Custom Host:  %s\n",
			"  ➜  カスタムドメイン: %s\n",
			"  ➜  Özel Alan Adı: %s\n",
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
	fmt.Print(i18n.Sprintf5(
		"  ➜  账号认证:   %s\n",
		"  ➜  帳號認證:   %s\n",
		"  ➜  Auth Mode:    %s\n",
		"  ➜  認証方式:     %s\n",
		"  ➜  Kimlik Doğr.: %s\n",
		accountDesc,
	))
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
	if !usersStore.IsInitialized() {
		fmt.Print(i18n.Sprintf5(
			"  💡 首次使用请打开 http://127.0.0.1:%d 设置管理员 admin 密码。\n\n",
			"  💡 首次使用請開啟 http://127.0.0.1:%d 設定管理員 admin 密碼。\n\n",
			"  💡 First boot: open http://127.0.0.1:%d in your browser to set the admin password.\n\n",
			"  💡 初回起動: ブラウザで http://127.0.0.1:%d を開き admin パスワードを設定してください。\n\n",
			"  💡 İlk kurulum: admin parolasını ayarlamak için http://127.0.0.1:%d adresini açın.\n\n",
			*port,
		))
	} else {
		fmt.Println(i18n.T5(
			"  💡 忘记密码可执行 `aggy reset-password`；应急关闭 OIDC 可执行 `aggy oidc disable`。",
			"  💡 忘記密碼可執行 `aggy reset-password`；緊急關閉 OIDC 可執行 `aggy oidc disable`。",
			"  💡 Recovery CLI: `aggy reset-password` / `aggy oidc disable`.",
			"  💡 復旧コマンド: `aggy reset-password` / `aggy oidc disable`",
			"  💡 Kurtarma komutları: `aggy reset-password` / `aggy oidc disable`.",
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
  pair -hub         向正在运行的网关申请 6 位 Hub 节点接入确认码 (客户端二维码配对已在 v2.0 下线)
  reset-password    通过本机回环/离线恢复重置账号密码 (如: aggy reset-password --user admin)
  oidc disable      通过本机回环/离线恢复紧急关闭 OIDC 登录
  cockpit           交互式配置 Cockpit 报表服务与安全 Token (支持 status/token/restart)
  service           安装与管理开机自动接管后台服务 (install/uninstall/start/stop/restart/status/logs)
  update            检查并一键更新 aggy 网关 (支持 -check/-force/-version/-allow-major)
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
  -poll <秒数>            Antigravity 实例轮询间隔 (默认: 5秒)
  -ddns <域名/IP>         可选 DDNS 域名（推荐改用 -public-url）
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
  pair -hub         向執行中的閘道申請 6 位 Hub 節點接入確認碼 (用戶端 QR 配對已在 v2.0 下線)
  reset-password    透過本機回環/離線復原重設帳號密碼 (例如: aggy reset-password --user admin)
  oidc disable      透過本機回環/離線復原緊急停用 OIDC 登入
  cockpit           互動式設定 Cockpit 報表服務與安全 Token (支援 status/token/restart)
  service           安裝與管理開機自動接管背景服務 (install/uninstall/start/stop/restart/status/logs)
  update            檢查並一鍵更新 aggy 閘道 (支援 -check/-force/-version/-allow-major)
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
  -poll <秒數>                Antigravity 實例輪詢間隔 (預設: 5 秒)
  -ddns <網域/IP>             可選 DDNS 網域（建議改用 -public-url）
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
  pair -hub         6 桁の Hub ノード接続確認コードを発行 (クライアント QR ペアリングは v2.0 で廃止)
  reset-password    ローカルループバック/オフライン復旧でアカウントパスワードをリセット (例: aggy reset-password --user admin)
  oidc disable      ローカルループバック/オフライン復旧で OIDC ログインを緊急無効化
  cockpit           Cockpit レポートサービスとトークンを設定 (status/token/restart)
  service           自動起動バックグラウンドサービスを管理 (install/uninstall/start/stop/restart/status/logs)
  update            aggy ゲートウェイを更新確認・更新 (-check/-force/-version/-allow-major)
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
  -poll <秒数>                Antigravity インスタンス監視間隔 (既定: 5秒)
  -ddns <ドメイン/IP>         任意の DDNS ドメイン (-public-url 推奨)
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
  pair -hub         6 karakterli Hub düğüm onay kodu al (istemci QR eşleştirme v2.0 ile kaldırıldı)
  reset-password    Yerel kurtarma ile kullanıcı parolasını sıfırla (örn: aggy reset-password --user admin)
  oidc disable      Yerel kurtarma ile OIDC girişini acil olarak devre dışı bırak
  cockpit           Cockpit rapor servisini ve Token ayarını etkileşimli yapılandır (status/token/restart)
  service           Otomatik başlayan arka plan servisini kur ve yönet (install/uninstall/start/stop/restart/status/logs)
  update            aggy Gateway sürümünü denetle ve güncelle (-check/-force/-version/-allow-major)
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
  -poll <saniye>              Antigravity durum kontrolü yoklama aralığı (varsayılan: 5 sn)
  -ddns <alan-adı/IP>         İsteğe bağlı DDNS alan adı (-public-url önerilir)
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
  pair -hub         Request a 6-char Hub node confirmation code (client QR pairing retired in v2.0)
  reset-password    Reset a user password via loopback/offline recovery (e.g. aggy reset-password --user admin)
  oidc disable      Emergency disable OIDC via loopback/offline recovery
  cockpit           Interactively configure Cockpit report service & token (supports status/token/restart)
  service           Install & manage native auto-start background service (install/uninstall/start/stop/restart/status/logs)
  update            Check and update aggy gateway (supports -check/-force/-version/-allow-major)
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
  -poll <seconds>             Antigravity instance health check polling interval (default: 5s)
  -ddns <domain/IP>           Optional DDNS hostname (prefer -public-url)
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
		"将 Hub 确认码复制到系统剪贴板",
		"將 Hub 確認碼複製到系統剪貼簿",
		"Copy the Hub confirmation code to the clipboard",
		"Hub 確認コードをクリップボードにコピー",
		"Hub onay kodunu panoya kopyala",
	))
	copyShortFlag := fs.Bool("c", false, i18n.T5("-copy 的简写", "-copy 的簡寫", "Shorthand for -copy", "-copy の省略形", "-copy kısaltması"))
	uriOnlyFlag := fs.Bool("uri", false, i18n.T5(
		"仅输出单行 Hub 确认码",
		"僅輸出單行 Hub 確認碼",
		"Print just the Hub confirmation code",
		"Hub 確認コードのみを表示",
		"Yalnızca Hub onay kodunu yazdır",
	))
	retiredQR := i18n.T5("设备扫码配对已停用", "裝置掃碼配對已停用", "Device QR pairing was retired", "端末の QR ペアリングは廃止されました", "Cihaz QR eşleştirmesi kaldırıldı")
	fs.Bool("open", false, retiredQR)
	fs.String("png", "", retiredQR)
	hubFlag := fs.Bool("hub", false, i18n.T5(
		"签发 6 位局域网 Hub 二次确认码（用于将本机接入 aggy hub）",
		"簽發 6 位區域網路 Hub 二次確認碼（用於將本機接入 aggy hub）",
		"Issue a 6-char LAN Hub confirmation code to pair this host with aggy hub",
		"このホストを aggy hub に接続するための 6 文字 LAN Hub 確認コードを発行",
		"Bu ana bilgisayarı aggy hub ile eşleştirmek için 6 karakterli LAN Hub onay kodu üret",
	))
	_ = fs.Parse(args)

	if !*hubFlag {
		runRetiredLegacyAuthCmd("pair")
		return
	}
	targetPort := *portFlag
	shouldCopy := *copyFlag || *copyShortFlag
	uriOnly := *uriOnlyFlag
	adminToken := loadAdminTokenForCLI()
	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: localtls.NewLoopbackTransport(), // SEC-AUDIT M-2: gate InsecureSkipVerify to loopback only
	}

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
}

// buildRouter constructs and wraps the HTTP routing mux with unified v2.0.0 account middleware.
func buildRouter(
	users *auth.UsersStore,
	sessions *auth.SessionStore,
	acctHandler *auth.AccountHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AccountAuthPolicy,
) http.Handler {
	return buildRouterWithOptions(users, sessions, acctHandler, p, insp, startTime, webHandler, authPolicy, routerOptions{})
}

type routerOptions struct {
	HubMgr         *hub.Hub
	NodeAgent      *hub.NodeAgent
	QuotaAlerter   *cockpit.QuotaAlerterHandle
	QuotaAlerterFn func() *cockpit.QuotaAlerterHandle
	AdminConsole   *auth.AdminConsole
	CodexService   *codex.Service
	EngineConfigFn func() auth.EngineRuntimeConfig
	Notifier       *notifier.Notifier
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

func buildRouterWithOptions(
	users *auth.UsersStore,
	sessions *auth.SessionStore,
	acctHandler *auth.AccountHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AccountAuthPolicy,
	opts routerOptions,
) http.Handler {
	hubMgr := opts.HubMgr
	if p != nil && users != nil && sessions != nil {
		p.SetAuthStores(users, sessions)
	}
	if opts.CodexService != nil && users != nil && sessions != nil {
		opts.CodexService.SetAuthStores(users, sessions)
	}
	if hubMgr != nil && users != nil && sessions != nil {
		hubMgr.SetAuthStores(users, sessions)
	}
	if opts.AdminConsole != nil && acctHandler != nil {
		opts.AdminConsole.SetAccountHandler(acctHandler)
	}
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
	if opts.CodexService != nil && p != nil {
		opts.CodexService.SetAutoTitleGenerator(p.GenerateShortConversationTitle)
	}
	if opts.Notifier != nil {
		if users != nil {
			opts.Notifier.SetUsersStore(users)
		}
		if p != nil {
			p.SetNotificationSink(opts.Notifier)
		}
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

	resolvePagePrincipal := func(r *http.Request) *auth.Principal {
		if pr, ok := auth.PrincipalFromContext(r.Context()); ok && pr != nil {
			return pr
		}
		if users == nil || sessions == nil || r == nil {
			return nil
		}
		ck, err := r.Cookie(auth.SessionCookieName)
		if err != nil || strings.TrimSpace(ck.Value) == "" {
			return nil
		}
		sess, ok := sessions.ValidateToken(ck.Value)
		if !ok || sess == nil {
			return nil
		}
		user, exists := users.GetUserByID(sess.UserID)
		if !exists || user == nil || !user.Enabled {
			return nil
		}
		return auth.NewPrincipalFromUser(*user, sess.SessionID)
	}

	rootMux := http.NewServeMux()

	// Unified v2.0.0 Auth / Setup / Pending web page and assets
	rootMux.HandleFunc("GET /auth", web.ServeAuthPage)
	rootMux.HandleFunc("GET /auth/", web.ServeAuthPage)
	rootMux.HandleFunc("GET /login", web.ServeAuthPage)
	rootMux.HandleFunc("GET /login/{$}", web.ServeAuthPage)
	rootMux.HandleFunc("GET /auth.css", web.ServeAuthAsset)
	rootMux.HandleFunc("GET /auth.js", web.ServeAuthAsset)

	// Unified v2.0.0 Auth / OIDC / Session / CLI recovery APIs
	if acctHandler != nil {
		rootMux.HandleFunc("/api/v1/auth/", acctHandler.HandleAuthRoutes)
		rootMux.HandleFunc("/api/v1/internal/cli/", acctHandler.HandleInternalCLIRoutes)
	}
	// Retired v1 E2EE relay & paired-device endpoints return 410 Gone
	rootMux.HandleFunc("/api/v1/e2ee/", auth.HandleRetiredPairing)
	rootMux.HandleFunc("/api/v1/devices/", auth.HandleRetiredPairing)
	rootMux.HandleFunc("/api/v1/devices", auth.HandleRetiredPairing)

	// Unified /admin settings console routes (both admin and normal users; admin sections gated by role)
	serveAdminConsolePage := func(w http.ResponseWriter, r *http.Request) {
		if users != nil && (!users.IsInitialized() || resolvePagePrincipal(r) == nil) {
			http.Redirect(w, r, "/auth?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
			return
		}
		web.ServeAdminPage(w, r)
	}
	rootMux.HandleFunc("GET /admin", serveAdminConsolePage)
	rootMux.HandleFunc("GET /admin/", serveAdminConsolePage)
	rootMux.HandleFunc("GET /admin.css", web.ServeAdminAsset)
	rootMux.HandleFunc("GET /admin.js", web.ServeAdminAsset)
	if opts.AdminConsole != nil {
		rootMux.HandleFunc("/api/v1/admin/", opts.AdminConsole.HandleHTTP)
	} else if acctHandler != nil {
		rootMux.HandleFunc("/api/v1/admin/", func(w http.ResponseWriter, r *http.Request) {
			if !acctHandler.HandleAdminUserAndOIDCRoutes(w, r) {
				http.NotFound(w, r)
			}
		})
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

		pr, _ := auth.PrincipalFromContext(r.Context())
		if pr == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		if !pr.HasAnyAccess() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "account has no platform permissions assigned"})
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
		if deviceID == "" {
			deviceID = pr.SessionID
		}
		if deviceID == "" {
			deviceID = pr.UserID
		}
		// Prevent non-admin users from overwriting another user's push device registration.
		if sink := resolveNotifier(); sink != nil {
			if ps := sink.PushStore(); ps != nil && !pr.IsAdmin() {
				if ownerUID, ok := ps.GetOwnerUserID(deviceID); ok && ownerUID != "" && ownerUID != pr.UserID {
					writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot modify another user's push device"})
					return
				}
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
			_ = store.BindOwner(deviceID, pr.UserID, pr.SessionID)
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
		if ps := sink.PushStore(); ps != nil {
			_ = ps.BindOwner(deviceID, pr.UserID, pr.SessionID)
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
		pr, _ := auth.PrincipalFromContext(r.Context())
		if pr == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		if !pr.HasAnyAccess() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "account has no platform permissions assigned"})
			return
		}
		deviceID := pr.SessionID
		if deviceID == "" {
			deviceID = pr.UserID
		}
		err := sink.WebPushClient().Upsert(notifier.WebPushSubscription{
			Endpoint:  req.Endpoint,
			P256DH:    p256dh,
			Auth:      authKey,
			DeviceID:  deviceID,
			UserID:    pr.UserID,
			SessionID: pr.SessionID,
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

	// Smart notification alert preferences (per-user partitioned in v2.0.0)
	rootMux.HandleFunc("GET /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		pr, _ := auth.PrincipalFromContext(r.Context())
		uid := ""
		if pr != nil {
			uid = pr.UserID
		}
		if sink := resolveNotifier(); sink != nil {
			if uid != "" {
				writeJSON(w, http.StatusOK, sink.AlertPreferencesForUser(uid))
				return
			}
			writeJSON(w, http.StatusOK, sink.AlertPreferences())
			return
		}
		writeJSON(w, http.StatusOK, notifier.DefaultAlertPreferences())
	})

	rootMux.HandleFunc("POST /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		pr, _ := auth.PrincipalFromContext(r.Context())
		if pr == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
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
		updated, err := sink.UpdateAlertPreferencesForUser(pr.UserID, patch)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		slog.Info("[PushPrefs] Updated notification alert preferences",
			"user_id", pr.UserID,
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

	// Read-only background shadow audit summary for prompt cache miss monitoring (Admin-only)
	rootMux.HandleFunc("GET /api/v1/audit/cache-miss", func(w http.ResponseWriter, r *http.Request) {
		if pr, _ := auth.PrincipalFromContext(r.Context()); pr != nil && !pr.IsAdmin() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin permission required"})
			return
		}
		if sink := resolveNotifier(); sink != nil {
			if aud := sink.CacheMissAuditor(); aud != nil {
				writeJSON(w, http.StatusOK, aud.Summary())
				return
			}
		}
		writeJSON(w, http.StatusOK, notifier.CacheMissAuditSummary{Mode: notifier.CacheMissAlertMode()})
	})

	// Mobile push token removal endpoint
	rootMux.HandleFunc("DELETE /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		pr, _ := auth.PrincipalFromContext(r.Context())
		if pr == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		requestedID := strings.TrimSpace(r.URL.Query().Get("device_id"))
		deviceID := requestedID
		if deviceID == "" {
			deviceID = pr.SessionID
		}
		if deviceID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "device_id is required"})
			return
		}
		tokenType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("token_type")))
		cascadeID := strings.TrimSpace(r.URL.Query().Get("cascade_id"))

		if sink := resolveNotifier(); sink != nil {
			if store := sink.PushStore(); store != nil {
				if !pr.IsAdmin() {
					if ownerUID, ok := store.GetOwnerUserID(deviceID); ok && ownerUID != "" && ownerUID != pr.UserID {
						writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden: cannot remove another user's push token"})
						return
					}
				}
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

	requireAdminCockpit := func(w http.ResponseWriter, r *http.Request) bool {
		pr, _ := auth.PrincipalFromContext(r.Context())
		if pr == nil || !pr.IsAdmin() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin permission required"})
			return false
		}
		return true
	}

	// Cockpit endpoints (Admin-only: host account credentials, quotas, and account switching)
	rootMux.Handle("GET /api/v1/cockpit/quotas", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !requireAdminCockpit(w, r) {
			return
		}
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
		if !requireAdminCockpit(w, r) {
			return
		}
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
		if !requireAdminCockpit(w, r) {
			return
		}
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
		if !requireAdminCockpit(w, r) {
			return
		}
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
		if !requireAdminCockpit(w, r) {
			return
		}
		setJSONDeadline(w)
		writeJSON(w, http.StatusOK, cockpit.GetAutoSwitchResponse())
	})
	rootMux.HandleFunc("POST /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		if !requireAdminCockpit(w, r) {
			return
		}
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
			"version":            Version,
			"app_name":           "AnGe-Gravity",
			"os":                 runtime.GOOS,
			"auth_mode":          auth.AuthModeAccountsV2,
			"min_client_version": auth.MinClientVersionV2,
		})
	})
	rootMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":             "ok",
			"version":            Version,
			"os":                 runtime.GOOS,
			"platform":           runtime.GOOS,
			"auth_mode":          auth.AuthModeAccountsV2,
			"min_client_version": auth.MinClientVersionV2,
		})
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

	// Workbench availability includes enabled Hub nodes. Keep local-only
	// engine configuration intact for requests that operate on this host.
	if acctHandler != nil && (hubMgr != nil || opts.EngineConfigFn != nil || opts.AdminConsole != nil) {
		acctHandler.SetWorkbenchEngines(func() auth.EngineRuntimeConfig {
			cfg := resolveEngineCfg()
			cfg.AntigravityEnabled = isAntigravityWorkbenchAllowed(cfg)
			cfg.ChatGPTEnabled = isChatGPTWorkbenchAllowed(nil, cfg)
			return cfg
		})
	}

	requireWebPageAccess := func(w http.ResponseWriter, r *http.Request) (*auth.Principal, bool) {
		if users == nil {
			return nil, true
		}
		pr := resolvePagePrincipal(r)
		if !users.IsInitialized() || pr == nil || !pr.HasAnyAccess() {
			next := "/"
			if r != nil && r.URL != nil && r.URL.RequestURI() != "" {
				next = r.URL.RequestURI()
			}
			http.Redirect(w, r, "/auth?next="+url.QueryEscape(next), http.StatusFound)
			return nil, false
		}
		return pr, true
	}

	serveUnifiedWorkbench := func(w http.ResponseWriter, r *http.Request) {
		pr, ok := requireWebPageAccess(w, r)
		if !ok {
			return
		}
		engCfg := resolveEngineCfg()
		agAvail := isAntigravityWorkbenchAllowed(engCfg) && (pr == nil || pr.CanAccessPlatform(auth.EngineAntigravity))
		cxAvail := isChatGPTWorkbenchAllowed(r, engCfg) && (pr == nil || pr.CanAccessPlatform(auth.EngineChatGPT))
		if !agAvail {
			if cxAvail {
				http.Redirect(w, r, withQuery("/chatgpt", r), http.StatusFound)
				return
			}
			http.Redirect(w, r, "/auth", http.StatusFound)
			return
		}
		if pr != nil {
			r = r.WithContext(auth.WithPrincipal(r.Context(), pr))
		}
		desktopIndexGzipHandler.ServeHTTP(w, r)
	}

	// Embedded ChatGPT · Codex workbench endpoint (/chatgpt)
	serveChatGPTWorkbench := func(w http.ResponseWriter, r *http.Request) {
		if _, conflict := explicitQueryNode(r); conflict {
			http.Error(w, "conflicting node query parameters", http.StatusBadRequest)
			return
		}
		pr, ok := requireWebPageAccess(w, r)
		if !ok {
			return
		}
		engCfg := resolveEngineCfg()
		cxAvail := isChatGPTWorkbenchAllowed(r, engCfg) && (pr == nil || pr.CanAccessPlatform(auth.EngineChatGPT))
		if !cxAvail {
			if (isAntigravityWorkbenchAllowed(engCfg) || hubMgr != nil) && (pr == nil || pr.CanAccessPlatform(auth.EngineAntigravity)) {
				http.Redirect(w, r, withQuery("/desktop", r), http.StatusFound)
				return
			}
			http.Redirect(w, r, "/auth", http.StatusFound)
			return
		}
		web.ServeChatGPTPage(w, r)
	}

	rootMux.HandleFunc("GET /desktop", serveUnifiedWorkbench)
	rootMux.HandleFunc("GET /desktop/", serveUnifiedWorkbench)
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
			// An in-flight callback from a previous gateway may still return
			// an OIDC error at the root. Keep it out of the workbench next URL.
			if q := r.URL.Query(); q.Get("auth_error") != "" {
				result := url.Values{"auth_error": {q.Get("auth_error")}}
				if field := q.Get("conflict_field"); field != "" {
					result.Set("conflict_field", field)
				}
				http.Redirect(w, r, "/auth?"+result.Encode(), http.StatusFound)
				return
			}
			pr, ok := requireWebPageAccess(w, r)
			if !ok {
				return
			}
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
			agAvail := isAntigravityWorkbenchAllowed(engCfg) && (pr == nil || pr.CanAccessPlatform(auth.EngineAntigravity))
			cxAvail := isChatGPTWorkbenchAllowed(r, engCfg) && (pr == nil || pr.CanAccessPlatform(auth.EngineChatGPT))
			if !agAvail && !cxAvail {
				if pr != nil && pr.IsAdmin() {
					http.Redirect(w, r, "/admin", http.StatusFound)
					return
				}
				http.Redirect(w, r, "/auth", http.StatusFound)
				return
			}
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

		serveUnifiedWorkbench(w, r)
	})

	rootMux.Handle("/", adaptiveWebHandler)

	var innerHandler http.Handler = rootMux
	if hubMgr != nil {
		innerHandler = hubMgr.WrapHandler(rootMux)
	} else if opts.NodeAgent != nil {
		innerHandler = opts.NodeAgent.WrapHandler(rootMux)
	}

	// Route-aware body ceiling:
	// - Authenticated POST /api/v1/attachments: streamed to disk up to configured MaxUploadMB (unlimited when 0)
	// - All other routes: 64 MiB default safety ceiling
	routeBodyLimit := func(r *http.Request) int64 {
		if r.Method == http.MethodPost && r.URL.Path == "/api/v1/attachments" {
			return proxy.DirectAttachmentRouteMaxBytes()
		}
		return 64 * 1024 * 1024
	}
	bodyLimitedHandler := auth.MaxBytesMiddlewareFunc(routeBodyLimit, innerHandler)
	authedRouter := auth.AccountAuthMiddleware(users, sessions, authPolicy, bodyLimitedHandler)
	var preAuthRouter http.Handler = authedRouter
	if opts.CodexService != nil {
		preAuthRouter = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, codex.LocalBridgePathPrefix) {
				opts.CodexService.HandleLocalDaemonWSBridge(w, r)
				return
			}
			authedRouter.ServeHTTP(w, r)
		})
	}
	return auth.SecurityHeadersMiddleware(preAuthRouter)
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

// resolveCallerStreamDeviceID returns the active session or device identifier for live WebSocket
// stream tracking (used to suppress redundant foreground Live Activity pushes).
func resolveCallerStreamDeviceID(r *http.Request) string {
	if r == nil {
		return ""
	}
	if pr, ok := auth.PrincipalFromContext(r.Context()); ok && pr != nil {
		if sid := strings.TrimSpace(pr.SessionID); sid != "" {
			return sid
		}
		if uid := strings.TrimSpace(pr.UserID); uid != "" {
			return uid
		}
	}
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		return strings.TrimSpace(dev.DeviceID)
	}
	return ""
}

// collectAssignableProjects aggregates local Antigravity, local ChatGPT/Codex, and Hub remote node
// projects into canonical RBAC keys for the admin console's project allowlist picker.
func collectAssignableProjects(ctx context.Context, localNodeName string, p *proxy.Proxy, codexSvc *codex.Service, hubMgr *hub.Hub) []auth.AssignableProjectItem {
	byKey := make(map[string]*auth.AssignableProjectItem)
	mergeItem := func(it auth.AssignableProjectItem) {
		if strings.TrimSpace(it.ProjectKey) == "" {
			return
		}
		if cur, ok := byKey[it.ProjectKey]; ok {
			for _, eng := range it.Engines {
				seen := false
				for _, e := range cur.Engines {
					if e == eng {
						seen = true
						break
					}
				}
				if !seen {
					cur.Engines = append(cur.Engines, eng)
				}
			}
			if cur.Name == "" && it.Name != "" {
				cur.Name = it.Name
			}
			if cur.Path == "" && it.Path != "" {
				cur.Path = it.Path
			}
			if cur.URI == "" && it.URI != "" {
				cur.URI = it.URI
			}
			if len(cur.RootPaths) == 0 && len(it.RootPaths) > 0 {
				cur.RootPaths = append([]string(nil), it.RootPaths...)
			}
			return
		}
		cp := it
		cp.Engines = append([]string(nil), it.Engines...)
		cp.RootPaths = append([]string(nil), it.RootPaths...)
		byKey[it.ProjectKey] = &cp
	}

	localName := strings.TrimSpace(localNodeName)
	if localName == "" {
		localName = "本机"
	}

	if p != nil {
		if agProjects, err := p.GetProjects(); err == nil {
			for _, proj := range agProjects {
				key := auth.BuildCanonicalProjectKey(auth.LocalNodeID, proj.ID, proj.Path, proj.URI)
				if key == "" && len(proj.RootPaths) > 0 {
					key = auth.BuildCanonicalProjectKey(auth.LocalNodeID, proj.ID, proj.RootPaths[0], "")
				}
				if key == "" {
					continue
				}
				name := strings.TrimSpace(proj.Name)
				if name == "" && proj.Path != "" {
					name = filepath.Base(proj.Path)
				}
				mergeItem(auth.AssignableProjectItem{
					ProjectKey: key,
					NodeID:     auth.LocalNodeID,
					NodeName:   localName,
					Name:       name,
					Path:       strings.TrimSpace(proj.Path),
					URI:        strings.TrimSpace(proj.URI),
					RootPaths:  proj.RootPaths,
					Engines:    []string{auth.EngineAntigravity},
				})
			}
		}
	}

	if codexSvc != nil {
		if snap := codexSvc.ListNativeProjects(ctx); snap != nil {
			for _, np := range snap.Projects {
				key := auth.BuildCanonicalProjectKey(auth.LocalNodeID, np.ID, np.Path, "")
				if key == "" && len(np.RootPaths) > 0 {
					key = auth.BuildCanonicalProjectKey(auth.LocalNodeID, np.ID, np.RootPaths[0], "")
				}
				if key == "" {
					continue
				}
				name := strings.TrimSpace(np.Name)
				if name == "" && np.Path != "" {
					name = filepath.Base(np.Path)
				}
				mergeItem(auth.AssignableProjectItem{
					ProjectKey: key,
					NodeID:     auth.LocalNodeID,
					NodeName:   localName,
					Name:       name,
					Path:       strings.TrimSpace(np.Path),
					RootPaths:  np.RootPaths,
					Engines:    []string{auth.EngineChatGPT},
				})
			}
		}
	}

	if hubMgr != nil {
		for _, remote := range hubMgr.CollectRemoteAssignableProjects(ctx) {
			mergeItem(remote)
		}
	}

	out := make([]auth.AssignableProjectItem, 0, len(byKey))
	for _, it := range byKey {
		sort.Strings(it.Engines)
		out = append(out, *it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NodeID != out[j].NodeID {
			if out[i].NodeID == auth.LocalNodeID {
				return true
			}
			if out[j].NodeID == auth.LocalNodeID {
				return false
			}
			return out[i].NodeName < out[j].NodeName
		}
		if out[i].Name != out[j].Name {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].ProjectKey < out[j].ProjectKey
	})
	return out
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
