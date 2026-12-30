.PHONY: build run test clean tmux-start tmux-stop pair list clear clear-all install-local

BIN_NAME := aggy
# Version derives from the latest git tag (leading 'v' stripped); falls back to the default baked into main.go.
VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')
LDFLAGS := -s -w $(if $(VERSION),-X 'main.Version=$(VERSION)')
AGY_CODESIGN_ID ?=
AGY_CODESIGN_IDENTIFIER ?= com.ange.gravity.agy
ifeq ($(OS),Windows_NT)
  BIN_NAME := aggy.exe
endif

# Build the unified single binary with embedded web assets
build:
	@mkdir -p bin
	go build -ldflags="$(LDFLAGS)" -o bin/$(BIN_NAME) ./cmd/gateway
ifeq ($(OS),Windows_NT)
	@echo Build complete: bin/$(BIN_NAME)
else
	@ln -sf aggy bin/gateway
	@AGY_CODESIGN_ID="$(AGY_CODESIGN_ID)" AGY_CODESIGN_IDENTIFIER="$(AGY_CODESIGN_IDENTIFIER)" ./scripts/codesign-macos.sh bin/aggy
	@echo "Build complete: bin/aggy (symlinked as bin/gateway)"
endif

# Build for Linux x86_64
build-linux:
	@mkdir -p bin
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="$(LDFLAGS)" -o bin/aggy-linux-amd64 ./cmd/gateway
	@echo "Build complete: bin/aggy-linux-amd64"


# Install aggy to user PATH (and ~/Applications/AnGe-Gravity.app on macOS) with backup, codesign, managed service restart, health check, and automatic rollback
install-local: build
ifeq ($(OS),Windows_NT)
	@powershell -ExecutionPolicy Bypass -File scripts/install.ps1
else
	@set -eu; \
	INSTALL_BIN_DIR="$(HOME)/.local/bin"; \
	TARGET_BIN="$$INSTALL_BIN_DIR/aggy"; \
	BACKUP_BIN="$$INSTALL_BIN_DIR/aggy.install.bak"; \
	mkdir -p "$$INSTALL_BIN_DIR"; \
	OS_NAME="$$(uname -s 2>/dev/null || echo Unknown)"; \
	IS_DARWIN=0; \
	APP_DIR="$(HOME)/Applications/AnGe-Gravity.app"; \
	STAGE_APP="$(HOME)/Applications/.AnGe-Gravity.app.new"; \
	BACKUP_APP="$(HOME)/Applications/.AnGe-Gravity.app.install.bak"; \
	APP_BIN="$$APP_DIR/Contents/MacOS/AnGe-Gravity"; \
	STAGE_BIN="$$INSTALL_BIN_DIR/aggy.new"; \
	if [ "$$OS_NAME" = "Darwin" ]; then \
		IS_DARWIN=1; \
		mkdir -p "$(HOME)/Applications"; \
		rm -rf "$$STAGE_APP"; \
		mkdir -p "$$STAGE_APP/Contents/MacOS" "$$STAGE_APP/Contents/Resources"; \
		STAGE_BIN="$$STAGE_APP/Contents/MacOS/AnGe-Gravity"; \
		trap 'rm -rf "$$STAGE_APP"' EXIT; \
		install -m 0755 bin/aggy "$$STAGE_BIN"; \
		BUNDLE_ID="$(AGY_CODESIGN_IDENTIFIER)"; \
		if [ -z "$$BUNDLE_ID" ]; then BUNDLE_ID="com.ange.gravity.agy"; fi; \
		BUNDLE_VER="$(VERSION)"; \
		if [ -z "$$BUNDLE_VER" ]; then BUNDLE_VER="1.0.0"; fi; \
		printf '%s\n' \
			'<?xml version="1.0" encoding="UTF-8"?>' \
			'<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">' \
			'<plist version="1.0">' \
			'<dict>' \
			'	<key>CFBundleDevelopmentRegion</key>' \
			'	<string>en</string>' \
			'	<key>CFBundleDisplayName</key>' \
			'	<string>AnGe-Gravity</string>' \
			'	<key>CFBundleExecutable</key>' \
			'	<string>AnGe-Gravity</string>' \
			'	<key>CFBundleIconFile</key>' \
			'	<string>AppIcon</string>' \
			'	<key>CFBundleIdentifier</key>' \
			"	<string>$$BUNDLE_ID</string>" \
			'	<key>CFBundleInfoDictionaryVersion</key>' \
			'	<string>6.0</string>' \
			'	<key>CFBundleName</key>' \
			'	<string>AnGe-Gravity</string>' \
			'	<key>CFBundlePackageType</key>' \
			'	<string>APPL</string>' \
			'	<key>CFBundleShortVersionString</key>' \
			"	<string>$$BUNDLE_VER</string>" \
			'	<key>CFBundleVersion</key>' \
			"	<string>$$BUNDLE_VER</string>" \
			'	<key>LSMinimumSystemVersion</key>' \
			'	<string>12.0</string>' \
			'	<key>LSUIElement</key>' \
			'	<true/>' \
			'	<key>NSHighResolutionCapable</key>' \
			'	<true/>' \
			'</dict>' \
			'</plist>' > "$$STAGE_APP/Contents/Info.plist"; \
		if [ -f "internal/macosapp/AppIcon.icns" ]; then cp "internal/macosapp/AppIcon.icns" "$$STAGE_APP/Contents/Resources/AppIcon.icns"; fi; \
		AGY_REQUIRE_STABLE_SIGNATURE=1 AGY_CODESIGN_ID="$(AGY_CODESIGN_ID)" AGY_CODESIGN_IDENTIFIER="$(AGY_CODESIGN_IDENTIFIER)" ./scripts/codesign-macos.sh "$$STAGE_APP"; \
	else \
		trap 'rm -f "$$STAGE_BIN"' EXIT; \
		install -m 0755 bin/aggy "$$STAGE_BIN"; \
		AGY_REQUIRE_STABLE_SIGNATURE=1 AGY_CODESIGN_ID="$(AGY_CODESIGN_ID)" AGY_CODESIGN_IDENTIFIER="$(AGY_CODESIGN_IDENTIFIER)" ./scripts/codesign-macos.sh "$$STAGE_BIN"; \
	fi; \
	status_json() { AGY_SERVICE_STATUS_FORMAT=json AGY_SERVICE_STATUS_EXIT_CODE=0 AGY_VERIFY_SERVICE_HEALTH=0 AGY_EXPECTED_VERSION="" "$$1" service status; }; \
	parse_status() { \
		python3 -c "$$(printf '%s\n' \
			'import json, sys' \
			's = json.load(sys.stdin)' \
			'installed, running, pid = s["installed"], s["running"], s["pid"]' \
			'if type(installed) is not bool or type(running) is not bool or type(pid) is not int:' \
			'    sys.exit("Invalid service status fields")' \
			'code = 4 if not installed else 0 if running else 3' \
			'if type(s["exit_code"]) is not int or s["exit_code"] != code:' \
			'    sys.exit("Inconsistent service exit code")' \
			'if (running and (not installed or pid <= 0)) or (not running and pid != 0):' \
			'    sys.exit("Invalid service PID")' \
			'expected = s.get("expected_version")' \
			'if installed and (not isinstance(expected, str) or not expected.strip()):' \
			'    sys.exit("Missing gateway target version")' \
			'if len(sys.argv) == 1:' \
			'    print(pid if installed else -1)' \
			'else:' \
			'    prev = json.loads(sys.argv[1])' \
			'    if not running or pid == prev["pid"] or s["healthy"] is not True:' \
			'        sys.exit("No healthy replacement process")' \
			'    if s["version_match"] is not True or s["version"] != expected or expected != prev["expected_version"]:' \
			'        sys.exit("Gateway target version mismatch")')" "$$@"; \
	}; \
	BEFORE="$$(status_json "$$STAGE_BIN")"; \
	PREVIOUS="$$(printf '%s' "$$BEFORE" | parse_status)"; \
	HAD_PREV_FILE=0; \
	HAD_PREV_LINK=0; \
	PREV_LINK=""; \
	HAD_PREV_APP=0; \
	if [ -L "$$TARGET_BIN" ]; then \
		PREV_LINK="$$(readlink "$$TARGET_BIN")"; \
		HAD_PREV_LINK=1; \
	elif [ -f "$$TARGET_BIN" ]; then \
		cp -p "$$TARGET_BIN" "$$BACKUP_BIN"; \
		HAD_PREV_FILE=1; \
	fi; \
	if [ "$$IS_DARWIN" -eq 1 ]; then \
		[ ! -d "$$TARGET_BIN" ] || { echo "Invalid CLI target directory: $$TARGET_BIN" >&2; exit 1; }; \
		CLI_STAGE="$$(mktemp -d "$$INSTALL_BIN_DIR/.aggy-link.XXXXXX")"; \
		trap 'rm -rf "$$STAGE_APP" "$$CLI_STAGE"' EXIT; \
		ln -s "$$APP_BIN" "$$CLI_STAGE/aggy"; \
		rm -rf "$$BACKUP_APP"; \
		if [ -d "$$APP_DIR" ]; then mv "$$APP_DIR" "$$BACKUP_APP"; HAD_PREV_APP=1; fi; \
		if ! mv "$$STAGE_APP" "$$APP_DIR" || ! mv -f "$$CLI_STAGE/aggy" "$$TARGET_BIN"; then \
			if [ ! -d "$$STAGE_APP" ]; then rm -rf "$$APP_DIR"; fi; \
			if [ "$$HAD_PREV_APP" -eq 1 ]; then mv "$$BACKUP_APP" "$$APP_DIR"; fi; \
			if [ "$$HAD_PREV_FILE" -eq 1 ]; then rm -f "$$BACKUP_BIN"; fi; \
			echo "ERROR: could not replace macOS application or CLI" >&2; exit 1; \
		fi; \
		LSREG="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"; \
		if [ -x "$$LSREG" ] && [ -f "$$APP_DIR/Contents/Resources/AppIcon.icns" ]; then "$$LSREG" -f "$$APP_DIR" >/dev/null 2>&1 || true; fi; \
	else \
		mv -f "$$STAGE_BIN" "$$TARGET_BIN"; \
	fi; \
	rollback_install() { \
		echo "ERROR: service restart or health verification failed. Rolling back $$TARGET_BIN" >&2; \
		if [ "$$PREVIOUS" -eq 0 ]; then "$$TARGET_BIN" service stop || echo "WARNING: failed to restore stopped state" >&2; fi; \
		if [ "$$IS_DARWIN" -eq 1 ]; then \
			rm -rf "$$APP_DIR"; \
			if [ "$$HAD_PREV_APP" -eq 1 ] && [ -d "$$BACKUP_APP" ]; then mv "$$BACKUP_APP" "$$APP_DIR"; fi; \
		fi; \
		if [ "$$HAD_PREV_FILE" -eq 1 ]; then \
			rm -f "$$TARGET_BIN"; \
			mv -f "$$BACKUP_BIN" "$$TARGET_BIN"; \
			if [ "$$PREVIOUS" -gt 0 ]; then "$$TARGET_BIN" service restart || echo "WARNING: previous service restart failed" >&2; fi; \
		elif [ "$$HAD_PREV_LINK" -eq 1 ]; then \
			ln -sfn "$$PREV_LINK" "$$TARGET_BIN"; \
			if [ "$$PREVIOUS" -gt 0 ]; then "$$TARGET_BIN" service restart || echo "WARNING: previous service restart failed" >&2; fi; \
		else \
			rm -f "$$TARGET_BIN"; \
		fi; \
		exit 1; \
	}; \
	if [ "$$PREVIOUS" -ge 0 ]; then \
		BACKUP_ENV=""; \
		TARGET_ENV="$$TARGET_BIN"; \
		if [ "$$IS_DARWIN" -eq 1 ]; then \
			TARGET_ENV="$$APP_BIN"; \
			if [ "$$HAD_PREV_APP" -eq 1 ] && [ -f "$$BACKUP_APP/Contents/MacOS/AnGe-Gravity" ]; then BACKUP_ENV="$$BACKUP_APP/Contents/MacOS/AnGe-Gravity"; fi; \
		elif [ "$$HAD_PREV_FILE" -eq 1 ]; then \
			BACKUP_ENV="$$BACKUP_BIN"; \
		fi; \
		AGY_UPGRADE_BACKUP_BIN="$$BACKUP_ENV" AGY_UPGRADE_TARGET_BIN="$$TARGET_ENV" AGY_VERIFY_SERVICE_HEALTH=1 AGY_EXPECTED_VERSION="" "$$TARGET_BIN" service restart || rollback_install; \
		AFTER="$$(status_json "$$TARGET_BIN")" || rollback_install; \
		printf '%s' "$$AFTER" | parse_status "$$BEFORE" || rollback_install; \
	fi; \
	if [ -n "$(AGY_INSTALL_HEALTH_CMD)" ]; then "$(AGY_INSTALL_HEALTH_CMD)" || rollback_install; fi; \
	rm -f "$$BACKUP_BIN"; \
	rm -rf "$$BACKUP_APP"; \
	if [ "$$IS_DARWIN" -eq 1 ]; then \
		echo "Installed AnGe-Gravity.app to $$APP_DIR (CLI symlink: $$TARGET_BIN)"; \
	else \
		echo "Installed aggy to $$TARGET_BIN"; \
	fi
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
	./bin/aggy -port $(PORT) $(ARGS)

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
	@./bin/aggy pair

# List all paired mobile devices (works online & offline)
list: build
	@./bin/aggy list

# Clear paired devices (supports: make clear all, make clear-all, make clear)
clear-all: build
	@./bin/aggy clear all

clear: build
	@./bin/aggy clear $(if $(DEVICE),$(DEVICE),$(filter-out clear,$(MAKECMDGOALS)))

# Prevent make error when user executes `make clear all`
ifeq (clear,$(firstword $(MAKECMDGOALS)))
  all:
	@:
endif

