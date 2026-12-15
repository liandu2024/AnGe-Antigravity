.PHONY: build run test clean tmux-start tmux-stop pair list clear clear-all install-local

BIN_NAME := agy
# Version derives from the latest git tag (leading 'v' stripped); falls back to the default baked into main.go.
VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')
LDFLAGS := -s -w $(if $(VERSION),-X 'main.Version=$(VERSION)')
AGY_CODESIGN_ID ?=
AGY_CODESIGN_IDENTIFIER ?= com.ange.gravity.agy
ifeq ($(OS),Windows_NT)
  BIN_NAME := agy.exe
endif

# Build the unified single binary with embedded web assets
build:
	@mkdir -p bin
	go build -ldflags="$(LDFLAGS)" -o bin/$(BIN_NAME) ./cmd/gateway
ifeq ($(OS),Windows_NT)
	@echo Build complete: bin/$(BIN_NAME)
else
	@ln -sf agy bin/gateway
	@AGY_CODESIGN_ID="$(AGY_CODESIGN_ID)" AGY_CODESIGN_IDENTIFIER="$(AGY_CODESIGN_IDENTIFIER)" ./scripts/codesign-macos.sh bin/agy
	@echo "Build complete: bin/agy (symlinked as bin/gateway)"
endif

# Build for Linux x86_64
build-linux:
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o bin/agy-linux-amd64 ./cmd/gateway
	@echo "Build complete: bin/agy-linux-amd64"


# Install agy to user PATH for quick local testing
install-local: build
ifeq ($(OS),Windows_NT)
	@powershell -ExecutionPolicy Bypass -File scripts/install.ps1
else
	@mkdir -p $(HOME)/.local/bin
	@install -m 0755 bin/agy $(HOME)/.local/bin/agy.new
	@AGY_CODESIGN_ID="$(AGY_CODESIGN_ID)" AGY_CODESIGN_IDENTIFIER="$(AGY_CODESIGN_IDENTIFIER)" ./scripts/codesign-macos.sh $(HOME)/.local/bin/agy.new
	@mv -f $(HOME)/.local/bin/agy.new $(HOME)/.local/bin/agy
	@echo "Installed agy to $(HOME)/.local/bin/agy"
endif

# ==============================================================================
# 本地前台运行网关 (make run)
#
# 启动项参数配置说明 (可在执行 make run 时通过环境变量或参数传入覆盖):
#
# 1. 命令行参数 (CLI Flags):
#    -port <端口号>        : 网关服务 HTTP/WebSocket 监听端口，默认 58900 (支持环境变量: MULTIGRAVITY_PORT / GATEWAY_PORT)
#    -host <主机/IP>       : 监听地址，默认 "" 监听本机所有 IPv4 接口 (0.0.0.0)；
#                            若设为 127.0.0.1 则仅限本机访问，推荐配合同机 Nginx/Caddy 反代 (MULTIGRAVITY_HOST)
#    -public-url <完整URL> : 反向代理或外部直连完整地址，如 https://agy.example.com:8443 (MULTIGRAVITY_PUBLIC_URL)
#    -ipv6                 : 启用 IPv4/IPv6 双栈监听 (MULTIGRAVITY_ENABLE_IPV6=1)
#    -qr=<true|false>      : 启动时是否打印配对二维码
#    -poll <秒数>          : 探测本地 Antigravity 实例与健康检查的轮询间隔秒数，默认 5 秒
#
# 2. 常用环境变量 (推荐在 ~/.agy/.env 或项目根目录 .env 中按需配置):
#    MULTIGRAVITY_PUBLIC_URL      : 反向代理外部完整 URL（自动同步配对码与 Origin 白名单）
#    MULTIGRAVITY_TRUSTED_PROXIES : 非本机反代的受信任 IP/CIDR（如 192.168.1.1,172.17.0.0/16）
#    MULTIGRAVITY_ADMIN_TOKEN     : 管理员特权密钥（跨网络管理设备与远程初始化时使用）
#    MULTIGRAVITY_TRUST_LAN       : 是否允许私网直连免配对（默认 0，反代流量永不免密）
#    MGY_FORCE_E2EE               : 设为 1 可为自建反向代理叠加端到端加密（可选）
#    AUTH_STORE_PATH              : 设备凭据持久化存储路径 (默认 ~/.agy/auth_store.json)
#
# 常见运行方式示例:
#    make run                           # 默认启动，监听 58900 端口，并默认打印一次配对二维码
#    make run PORT=58901                # 自定义监听端口为 58901
#    make run ARGS="-qr=false"          # 启动网关但不打印配对二维码
#    make run ARGS="-host 127.0.0.1"    # 仅限本机 loopback 访问
# ==============================================================================
PORT ?= 58900
ARGS ?=

run: build
	./bin/agy -port $(PORT) $(ARGS)

# Run all unit and integration tests
test:
	go test -v ./cmd/... ./internal/...

# Clean artifacts
clean:
	rm -rf bin dist build ios/build ios/DerivedData android/build android/app/build logs/*.log

# Launch gateway in a detached tmux session with log tee
tmux-start: build
	@mkdir -p logs
	@./scripts/tmux-start.sh

# Stop the tmux session
tmux-stop:
	@./scripts/tmux-stop.sh

# Display a fresh pairing QR code and URI in the terminal
pair: build
	@./bin/agy pair

# List all paired mobile devices (works online & offline)
list: build
	@./bin/agy list

# Clear paired devices (supports: make clear all, make clear-all, make clear)
clear-all: build
	@./bin/agy clear all

clear: build
	@./bin/agy clear $(if $(DEVICE),$(DEVICE),$(filter-out clear,$(MAKECMDGOALS)))

# Prevent make error when user executes `make clear all`
ifeq (clear,$(firstword $(MAKECMDGOALS)))
  all:
	@:
endif

