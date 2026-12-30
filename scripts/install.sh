#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# AnGe-Gravity (aggy) Cross-Platform One-Line Installer (zh / en / ja)
# Supports: macOS (Apple Silicon / Intel), Linux (x86_64 / arm64), Windows (Git Bash / MSYS)
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.sh | bash
#   MGY_LANG=en curl -fsSL https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.sh | bash
#   curl -fsSL https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.sh | bash -s -- --lang ja
# ==============================================================================

REPO="${MULTIGRAVITY_REPO:-liandu2024/AnGe-Antigravity}"
INSTALL_DIR="${HOME}/.local/bin"
CONF_DIR="${HOME}/.agy"

# ------------------------------------------------------------------------------
# 0. Native i18n (zh / en / ja) - Compatible with macOS Bash 3.2+
# ------------------------------------------------------------------------------
CLI_LANG=""
SHOW_HELP=false

while [ $# -gt 0 ]; do
    case "$1" in
        --lang=*)
            CLI_LANG="${1#*=}"
            ;;
        --lang|-l)
            if [ $# -ge 2 ]; then
                CLI_LANG="$2"
                shift
            fi
            ;;
        --help|-h)
            SHOW_HELP=true
            ;;
        *)
            ;;
    esac
    shift
done

normalize_lang() {
    local raw
    raw="$(printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]' | tr -d '[:space:]')"
    case "${raw}" in
        zh|zh_*|zh-*|cn|chinese)
            printf 'zh'
            ;;
        ja|ja_*|ja-*|jp|jpn|japanese)
            printf 'ja'
            ;;
        en|en_*|en-*|english)
            printf 'en'
            ;;
        *)
            printf ''
            ;;
    esac
}

detect_ui_lang() {
    local candidate=""
    local normalized=""
    local lower_cand=""
    local mac_lang=""
    local win_lang=""

    # 1. Explicit CLI flag (--lang)
    if [ -n "${CLI_LANG}" ]; then
        normalized="$(normalize_lang "${CLI_LANG}")"
        if [ -n "${normalized}" ]; then
            printf '%s' "${normalized}"
            return 0
        fi
    fi

    # 2. Explicit environment variables (aligned with mgy CLI)
    for candidate in "${MGY_LANG:-}" "${MULTIGRAVITY_LANG:-}"; do
        if [ -n "${candidate}" ]; then
            normalized="$(normalize_lang "${candidate}")"
            if [ -n "${normalized}" ]; then
                printf '%s' "${normalized}"
                return 0
            fi
        fi
    done

    # 3. Standard POSIX locale variables
    for candidate in "${LC_ALL:-}" "${LC_MESSAGES:-}" "${LANG:-}" "${LANGUAGE:-}"; do
        candidate="${candidate%%:*}"
        if [ -z "${candidate}" ]; then
            continue
        fi
        lower_cand="$(printf '%s' "${candidate}" | tr '[:upper:]' '[:lower:]' | tr -d '[:space:]')"
        case "${lower_cand}" in
            utf-8|utf8)
                continue
                ;;
            c|posix|c.*)
                printf 'en'
                return 0
                ;;
        esac
        normalized="$(normalize_lang "${lower_cand}")"
        if [ -n "${normalized}" ]; then
            printf '%s' "${normalized}"
            return 0
        fi
        printf 'en'
        return 0
    done

    # 4. macOS system preferred language fallback (when terminal doesn't export LANG)
    if [ "$(uname -s 2>/dev/null || true)" = "Darwin" ] && command -v defaults >/dev/null 2>&1; then
        mac_lang="$(defaults read -g AppleLanguages 2>/dev/null | sed -n '2p' | tr -d ' ",' || true)"
        if [ -z "${mac_lang}" ]; then
            mac_lang="$(defaults read -g AppleLocale 2>/dev/null || true)"
        fi
        normalized="$(normalize_lang "${mac_lang}")"
        if [ -n "${normalized}" ]; then
            printf '%s' "${normalized}"
            return 0
        fi
    fi

    # 5. Windows Git Bash fallback via .NET CurrentUICulture
    case "$(uname -s 2>/dev/null || true)" in
        MINGW*|MSYS*|CYGWIN*|Windows_NT)
            if command -v powershell.exe >/dev/null 2>&1; then
                win_lang="$(powershell.exe -NoProfile -Command '[System.Globalization.CultureInfo]::CurrentUICulture.Name' 2>/dev/null | tr -d '\r\n' || true)"
                normalized="$(normalize_lang "${win_lang}")"
                if [ -n "${normalized}" ]; then
                    printf '%s' "${normalized}"
                    return 0
                fi
            fi
            ;;
    esac

    # 6. International default
    printf 'en'
}

UI_LANG="$(detect_ui_lang)"

msg() {
    case "${UI_LANG}" in
        zh) printf '%s\n' "$1" ;;
        ja) printf '%s\n' "$3" ;;
        *)  printf '%s\n' "$2" ;;
    esac
}

tr_str() {
    case "${UI_LANG}" in
        zh) printf '%s' "$1" ;;
        ja) printf '%s' "$3" ;;
        *)  printf '%s' "$2" ;;
    esac
}

if [ "${SHOW_HELP}" = "true" ]; then
    msg \
        "AnGe-Gravity (aggy) 全平台一键安装脚本" \
        "AnGe-Gravity (aggy) One-Line Installer" \
        "AnGe-Gravity (aggy) ワンラインインストーラー"
    msg \
        "用法: install.sh [--lang zh|en|ja] [--help]" \
        "Usage: install.sh [--lang zh|en|ja] [--help]" \
        "使い方: install.sh [--lang zh|en|ja] [--help]"
    msg \
        "环境变量: MGY_LANG=zh|en|ja, MGY_USE_MIRROR=0|1, FORCE_CONFIG=1" \
        "Env vars: MGY_LANG=zh|en|ja, MGY_USE_MIRROR=0|1, FORCE_CONFIG=1" \
        "環境変数: MGY_LANG=zh|en|ja, MGY_USE_MIRROR=0|1, FORCE_CONFIG=1"
    exit 0
fi

# Download source preference:
# Chinese locale defaults to mirror-first (official fallback); English/Japanese defaults to official GitHub first (mirror fallback).
# Override anytime with MGY_USE_MIRROR=1 or MGY_USE_MIRROR=0.
PREFER_MIRROR="false"
case "${MGY_USE_MIRROR:-}" in
    1|true|TRUE|yes|YES)
        PREFER_MIRROR="true"
        ;;
    0|false|FALSE|no|NO)
        PREFER_MIRROR="false"
        ;;
    *)
        if [ "${UI_LANG}" = "zh" ]; then
            PREFER_MIRROR="true"
        fi
        ;;
esac

# 1. 检查操作系统
OS="$(uname -s)"
case "${OS}" in
    Darwin)
        OS_TYPE="darwin"
        OS_DESC="macOS"
        BIN_NAME="aggy"
        PKG_EXT="tar.gz"
        ;;
    MINGW*|MSYS*|CYGWIN*|Windows_NT)
        OS_TYPE="windows"
        OS_DESC="Windows"
        BIN_NAME="aggy.exe"
        PKG_EXT="zip"
        ;;
    Linux)
        OS_TYPE="linux"
        OS_DESC="Linux"
        BIN_NAME="aggy"
        PKG_EXT="tar.gz"
        ;;
    *)
        msg \
            "❌ 暂不支持的操作系统: ${OS} (目前官方正式版支持 macOS, Linux 及 Windows)" \
            "❌ Unsupported operating system: ${OS} (officially supports macOS, Linux, and Windows)" \
            "❌ 未対応の OS です: ${OS}（公式対応: macOS / Linux / Windows）"
        exit 1
        ;;
esac

echo "=================================================="
msg \
    "🚀 正在安装 AnGe-Gravity (aggy) for ${OS_DESC}..." \
    "🚀 Installing AnGe-Gravity (aggy) for ${OS_DESC}..." \
    "🚀 AnGe-Gravity (aggy) (${OS_DESC}) をインストールしています..."
echo "=================================================="

# 2. 探测芯片架构
ARCH="$(uname -m)"
case "${ARCH}" in
    arm64|aarch64)
        if [ "${OS_TYPE}" = "darwin" ]; then
            ARCH_DESC="Apple Silicon"
            PKG_ARCH="arm64"
        elif [ "${OS_TYPE}" = "windows" ]; then
            ARCH_DESC="$(tr_str "Windows ARM64 (amd64 仿真)" "Windows ARM64 (amd64 emulation)" "Windows ARM64 (amd64 エミュレーション)")"
            PKG_ARCH="amd64"
        else
            ARCH_DESC="Linux ARM64"
            PKG_ARCH="arm64"
        fi
        ;;
    x86_64|amd64)
        ARCH_DESC="${OS_DESC} x86_64"
        PKG_ARCH="amd64"
        ;;
    *)
        msg \
            "❌ 暂不支持的系统架构: ${ARCH}" \
            "❌ Unsupported CPU architecture: ${ARCH}" \
            "❌ 未対応の CPU アーキテクチャです: ${ARCH}"
        exit 1
        ;;
esac
if [[ "${ARCH_DESC}" == *"("* ]]; then
    msg \
        "🖥️  检测到系统架构: ${ARCH_DESC}" \
        "🖥️  Detected architecture: ${ARCH_DESC}" \
        "🖥️  システムアーキテクチャを検出: ${ARCH_DESC}"
else
    msg \
        "🖥️  检测到系统架构: ${ARCH_DESC} (${PKG_ARCH})" \
        "🖥️  Detected architecture: ${ARCH_DESC} (${PKG_ARCH})" \
        "🖥️  システムアーキテクチャを検出: ${ARCH_DESC} (${PKG_ARCH})"
fi
if [ "${OS_TYPE}" = "linux" ]; then
    msg \
        "🐧 已识别 Linux 平台环境，原生支持 Antigravity Daemon Discovery 协议与实例自愈" \
        "🐧 Linux detected — native Antigravity Daemon Discovery and instance self-healing supported" \
        "🐧 Linux 環境を検出しました（Antigravity Daemon Discovery とインスタンス自動修復に対応）"
fi

# 3. 准备安装与配置目录 (配置目录严格限制 0700 仅当前用户可访问)
mkdir -p "${INSTALL_DIR}"
mkdir -p -m 700 "${CONF_DIR}" "${CONF_DIR}/logs"
chmod 700 "${CONF_DIR}" "${CONF_DIR}/logs" 2>/dev/null || true

# 4. 初始化全局默认配置文件 ~/.agy/.env (若不存在)
if [ ! -f "${CONF_DIR}/.env" ]; then
    if [ "${UI_LANG}" = "zh" ]; then
        cat << 'ENVEOF' > "${CONF_DIR}/.env"
# AnGe-Gravity 全局环境变量配置文件
# 保存路径: ~/.agy/.env

# 网关监听端口 (默认 58900)
MULTIGRAVITY_PORT=58900

# 🛡️ 局域网访问安全策略 (0: 需配对码; 1: 信任局域网免配对直达工作台)
# 适合家庭纯净内网开启 (1)；办公/公共 Wi-Fi 网络保持标准配对 (0)
MULTIGRAVITY_TRUST_LAN=0

# 🔀 反向代理配置（Nginx / Caddy / Traefik，可选）
# MULTIGRAVITY_PUBLIC_URL=https://agy.example.com
# MULTIGRAVITY_TRUSTED_PROXIES=127.0.0.1/32
# MGY_FORCE_E2EE=0
ENVEOF
    elif [ "${UI_LANG}" = "ja" ]; then
        cat << 'ENVEOF' > "${CONF_DIR}/.env"
# AnGe-Antigravity グローバル環境設定ファイル
# 保存先: ~/.agy/.env

# ゲートウェイの待受ポート (デフォルト: 58900)
MULTIGRAVITY_PORT=58900

# 🛡️ LAN アクセスセキュリティ設定 (0: ペアリングコード必須 / 1: LAN を信頼してペアリング不要)
# 自宅などの信頼できるプライベートネットワーク向け (1)。オフィスや公衆 Wi-Fi では標準 (0) を推奨
MULTIGRAVITY_TRUST_LAN=0

# 🔀 リバースプロキシ設定 (Nginx / Caddy / Traefik, 任意)
# MULTIGRAVITY_PUBLIC_URL=https://agy.example.com
# MULTIGRAVITY_TRUSTED_PROXIES=127.0.0.1/32
# MGY_FORCE_E2EE=0
ENVEOF
    else
        cat << 'ENVEOF' > "${CONF_DIR}/.env"
# AnGe-Antigravity Global Environment Configuration
# Path: ~/.agy/.env

# Gateway listen port (default: 58900)
MULTIGRAVITY_PORT=58900

# 🛡️ LAN access security policy (0: pairing code required; 1: trust LAN without pairing)
# Recommended: 1 for trusted home networks, 0 for office or public Wi-Fi
MULTIGRAVITY_TRUST_LAN=0

# 🔀 Reverse proxy configuration (Nginx / Caddy / Traefik, optional)
# MULTIGRAVITY_PUBLIC_URL=https://agy.example.com
# MULTIGRAVITY_TRUSTED_PROXIES=127.0.0.1/32
# MGY_FORCE_E2EE=0
ENVEOF
    fi
    chmod 600 "${CONF_DIR}/.env" 2>/dev/null || true
    msg \
        "📝 已生成全局默认配置: ${CONF_DIR}/.env" \
        "📝 Created default configuration: ${CONF_DIR}/.env" \
        "📝 デフォルト設定ファイルを作成しました: ${CONF_DIR}/.env"
fi

# 5. 下载并安装对应架构二进制
TMP_DIR="$(mktemp -d)"
STAGED_BIN=""
APP_WORK=""
cleanup_install() {
    rm -rf "${TMP_DIR}"
    if [ -n "${STAGED_BIN}" ]; then rm -f "${STAGED_BIN}"; fi
    if [ -n "${APP_WORK}" ] && [ ! -e "${APP_WORK}/previous.app" ]; then
        rm -rf "${APP_WORK}"
    fi
}
trap cleanup_install EXIT
PKG_FILE="${TMP_DIR}/multigravity.${PKG_EXT}"

# 自动探测本机常用代理端口 (Clash / Clash Verge Rev / v2rayN / NekoBox / Surge 等)
PROXY_PORT=""
if [ -z "${https_proxy:-}" ] && [ -z "${HTTPS_PROXY:-}" ] && [ -z "${http_proxy:-}" ] && [ -z "${HTTP_PROXY:-}" ] && [ -z "${all_proxy:-}" ] && [ -z "${ALL_PROXY:-}" ]; then
    for test_port in 7890 7897 10809 10808 2081 6152 1080; do
        if nc -z -w 1 127.0.0.1 "${test_port}" 2>/dev/null; then
            if [ "${PREFER_MIRROR}" = "true" ]; then
                msg \
                    "⚡ 检测到本机代理环境 (127.0.0.1:${test_port})，将优先从加速镜像站直连下载（官方源备用加速）" \
                    "⚡ Detected local proxy (127.0.0.1:${test_port}); trying mirrors first (official source via proxy as fallback)" \
                    "⚡ ローカルプロキシ (127.0.0.1:${test_port}) を検出しました。加速ミラー優先でダウンロードします（公式ソースはプロキシ経由で予備利用）"
            else
                msg \
                    "⚡ 检测到本机代理环境 (127.0.0.1:${test_port})，将通过本机代理加速访问 GitHub 官方源" \
                    "⚡ Detected local proxy (127.0.0.1:${test_port}); GitHub official downloads will use it" \
                    "⚡ ローカルプロキシ (127.0.0.1:${test_port}) を検出しました。GitHub 公式ソースのダウンロードに使用します"
            fi
            PROXY_PORT="${test_port}"
            break
        fi
    done
fi

# SHA-256 计算辅助函数 (兼容 macOS / Linux / Git Bash)
compute_sha256() {
    local target_file="$1"
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "${target_file}" | awk '{print tolower($1)}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "${target_file}" | awk '{print tolower($1)}'
    elif command -v openssl >/dev/null 2>&1; then
        openssl dgst -sha256 "${target_file}" | awk '{print tolower($NF)}'
    else
        echo ""
        return 1
    fi
}

lookup_checksum_for_asset() {
    local checksums_file="$1"
    local asset_name="$2"
    awk -v asset="${asset_name}" '
        NF >= 2 && $1 ~ /^[0-9a-fA-F]{64}$/ {
            name = $2
            sub(/^\*/, "", name)
            sub(/^\.\//, "", name)
            sub(/^.*\//, "", name)
            if (name == asset) {
                print tolower($1)
                exit 0
            }
        }
    ' "${checksums_file}"
}

ARCH_PKG="multigravity-${OS_TYPE}-${PKG_ARCH}.${PKG_EXT}"
UNIV_PKG="multigravity-darwin-universal.tar.gz"
CHECKSUMS_FILE="${TMP_DIR}/checksums.txt"
OFFICIAL_CHECKSUMS_URL="https://github.com/${REPO}/releases/latest/download/checksums.txt"

# HIGH-02: 仅从 GitHub 官方 HTTPS 源获取 checksums.txt (严禁回退第三方镜像获取校验和，Fail-Closed)
msg \
    "🔒 正在从 GitHub 官方源获取 SHA-256 校验清单..." \
    "🔒 Fetching official SHA-256 checksums from GitHub..." \
    "🔒 GitHub 公式ソースから SHA-256 チェックサムを取得しています..."
CHECKSUM_CURL=(curl -fsSL --connect-timeout 10 --max-time 25)
if [ -n "${PROXY_PORT}" ]; then
    CHECKSUM_CURL+=(--proxy "http://127.0.0.1:${PROXY_PORT}")
fi
if ! "${CHECKSUM_CURL[@]}" -o "${CHECKSUMS_FILE}" "${OFFICIAL_CHECKSUMS_URL}"; then
    msg \
        "❌ 安全校验失败: 无法从 GitHub 官方 HTTPS 源获取 checksums.txt (${OFFICIAL_CHECKSUMS_URL})。" \
        "❌ Security check failed: unable to fetch checksums.txt from GitHub (${OFFICIAL_CHECKSUMS_URL})." \
        "❌ セキュリティ検証に失敗しました: GitHub 公式 HTTPS から checksums.txt を取得できませんでした (${OFFICIAL_CHECKSUMS_URL})。"
    msg \
        "   为防止第三方镜像供应链投毒，安装已安全中止（请检查网络/代理后重试）。" \
        "   Installation aborted to prevent untrusted downloads. Please check your network or proxy and try again." \
        "   サードパーティミラーの改ざん防止のためインストールを中止しました。ネットワークまたはプロキシを確認して再試行してください。"
    exit 1
fi

# 所有下载包均须通过官方 SHA-256 强校验
CANDIDATE_PKGS=("${ARCH_PKG}")
if [ "${OS_TYPE}" = "darwin" ]; then
    CANDIDATE_PKGS+=("${UNIV_PKG}")
fi

DOWNLOAD_SUCCESS=false
SELECTED_PKG=""
msg \
    "📥 正在获取 Multigravity (${OS_DESC} ${PKG_ARCH}) 最新发行版..." \
    "📥 Downloading latest Multigravity release (${OS_DESC} ${PKG_ARCH})..." \
    "📥 Multigravity (${OS_DESC} ${PKG_ARCH}) の最新リリースをダウンロードしています..."

for pkg_name in "${CANDIDATE_PKGS[@]}"; do
    EXPECTED_SHA="$(lookup_checksum_for_asset "${CHECKSUMS_FILE}" "${pkg_name}")"
    if [ -z "${EXPECTED_SHA}" ]; then
        continue
    fi

    if [ "${PREFER_MIRROR}" = "true" ]; then
        PKG_URLS=(
            "https://ghfast.top/https://github.com/${REPO}/releases/latest/download/${pkg_name}"
            "https://ghproxy.net/https://github.com/${REPO}/releases/latest/download/${pkg_name}"
            "https://github.com/${REPO}/releases/latest/download/${pkg_name}"
        )
    else
        PKG_URLS=(
            "https://github.com/${REPO}/releases/latest/download/${pkg_name}"
            "https://ghfast.top/https://github.com/${REPO}/releases/latest/download/${pkg_name}"
            "https://ghproxy.net/https://github.com/${REPO}/releases/latest/download/${pkg_name}"
        )
    fi

    for d_url in "${PKG_URLS[@]}"; do
        CURL_EXTRA_ARGS=()
        if [[ "${d_url}" == https://github.com/* ]]; then
            if [ -n "${PROXY_PORT}" ]; then
                msg \
                    "🔗 尝试从 GitHub 官方源（走本机代理加速）下载: ${d_url}" \
                    "🔗 Downloading from GitHub official source (via local proxy): ${d_url}" \
                    "🔗 GitHub 公式ソース（ローカルプロキシ経由）からダウンロード中: ${d_url}"
                CURL_EXTRA_ARGS=(--proxy "http://127.0.0.1:${PROXY_PORT}")
            else
                msg \
                    "🔗 尝试从 GitHub 官方源下载: ${d_url}" \
                    "🔗 Downloading from GitHub official source: ${d_url}" \
                    "🔗 GitHub 公式ソースからダウンロード中: ${d_url}"
            fi
        else
            msg \
                "🔗 尝试从加速镜像站直连下载: ${d_url}" \
                "🔗 Downloading from mirror: ${d_url}" \
                "🔗 加速ミラーからダウンロード中: ${d_url}"
            CURL_EXTRA_ARGS=(--noproxy "*")
        fi

        CURL_CMD=(curl -fL)
        if [ ${#CURL_EXTRA_ARGS[@]} -gt 0 ]; then
            CURL_CMD+=("${CURL_EXTRA_ARGS[@]}")
        fi
        CURL_CMD+=(--connect-timeout 8 --speed-limit 10240 --speed-time 8 -# -o "${PKG_FILE}" "${d_url}")

        if "${CURL_CMD[@]}"; then
            GOT_SHA="$(compute_sha256 "${PKG_FILE}" || true)"
            if [ -z "${GOT_SHA}" ] || [ "${GOT_SHA}" != "${EXPECTED_SHA}" ]; then
                msg \
                    "⚠️  SHA-256 校验未通过 (expected ${EXPECTED_SHA}, got ${GOT_SHA:-empty})，已丢弃并切换下一个源..." \
                    "⚠️  SHA-256 mismatch (expected ${EXPECTED_SHA}, got ${GOT_SHA:-empty}); discarding and trying next source..." \
                    "⚠️  SHA-256 チェックサムが一致しません (expected ${EXPECTED_SHA}, got ${GOT_SHA:-empty})。破棄して次のソースを試行します..."
                rm -f "${PKG_FILE}"
                continue
            fi
            msg \
                "🔒 SHA-256 校验通过 (${GOT_SHA:0:12}...)" \
                "🔒 SHA-256 verified (${GOT_SHA:0:12}...)" \
                "🔒 SHA-256 検証に成功しました (${GOT_SHA:0:12}...)"
            DOWNLOAD_SUCCESS=true
            SELECTED_PKG="${pkg_name}"
            break
        else
            msg \
                "⚠️  连接超时或速度较慢，正在自动切换备用下载源..." \
                "⚠️  Download failed or timed out; trying fallback source..." \
                "⚠️  接続タイムアウトまたは低速のため、予備ソースへ切り替えます..."
            rm -f "${PKG_FILE}"
        fi
    done

    if [ "${DOWNLOAD_SUCCESS}" = "true" ]; then
        break
    fi
done

if [ "${DOWNLOAD_SUCCESS}" = "true" ]; then
    msg \
        "📦 校验通过，正在定向提取可执行文件..." \
        "📦 Verified. Extracting binary..." \
        "📦 検証完了。実行バイナリを展開しています..."
    STAGED_BIN="${INSTALL_DIR}/.${BIN_NAME}.staged.$$"
    rm -f "${STAGED_BIN}"

    # HIGH-02: 仅定向流式提取单一目标二进制文件（优先 aggy[.exe]，兼容 gateway/agy/mgy），绝不全量解压归档
    if [ "${PKG_EXT}" = "zip" ]; then
        if command -v unzip >/dev/null 2>&1; then
            ZIP_LIST="$(unzip -Z1 "${PKG_FILE}" 2>/dev/null || true)"
            ZIP_MEMBER="$(printf '%s\n' "${ZIP_LIST}" | grep -E '(^|/)aggy\.exe$' | head -n 1 || true)"
            if [ -z "${ZIP_MEMBER}" ]; then
                ZIP_MEMBER="$(printf '%s\n' "${ZIP_LIST}" | grep -E '(^|/)(agy|mgy|gateway)\.exe$' | head -n 1 || true)"
            fi
            [ -n "${ZIP_MEMBER}" ] && unzip -p "${PKG_FILE}" "${ZIP_MEMBER}" > "${STAGED_BIN}"
        elif command -v tar.exe >/dev/null 2>&1; then
            ZIP_LIST="$(tar.exe -tf "${PKG_FILE}" 2>/dev/null || true)"
            ZIP_MEMBER="$(printf '%s\n' "${ZIP_LIST}" | grep -E '(^|/)aggy\.exe$' | head -n 1 || true)"
            if [ -z "${ZIP_MEMBER}" ]; then
                ZIP_MEMBER="$(printf '%s\n' "${ZIP_LIST}" | grep -E '(^|/)(agy|mgy|gateway)\.exe$' | head -n 1 || true)"
            fi
            [ -n "${ZIP_MEMBER}" ] && tar.exe -xOf "${PKG_FILE}" "${ZIP_MEMBER}" > "${STAGED_BIN}"
        elif command -v tar >/dev/null 2>&1; then
            ZIP_LIST="$(tar -tf "${PKG_FILE}" 2>/dev/null || true)"
            ZIP_MEMBER="$(printf '%s\n' "${ZIP_LIST}" | grep -E '(^|/)aggy\.exe$' | head -n 1 || true)"
            if [ -z "${ZIP_MEMBER}" ]; then
                ZIP_MEMBER="$(printf '%s\n' "${ZIP_LIST}" | grep -E '(^|/)(agy|mgy|gateway)\.exe$' | head -n 1 || true)"
            fi
            [ -n "${ZIP_MEMBER}" ] && tar -xOf "${PKG_FILE}" "${ZIP_MEMBER}" > "${STAGED_BIN}"
        else
            msg \
                "❌ 未找到安全的 zip 单文件提取工具 (unzip / tar)。" \
                "❌ No safe single-file zip extractor found (unzip or tar required)." \
                "❌ 安全な zip 単一ファイル展開ツール (unzip / tar) が見つかりません。"
            exit 1
        fi
    else
        TAR_LIST="$(tar -tzf "${PKG_FILE}" 2>/dev/null || true)"
        TAR_MEMBER="$(printf '%s\n' "${TAR_LIST}" | grep -E '(^|/)aggy$' | head -n 1 || true)"
        if [ -z "${TAR_MEMBER}" ]; then
            TAR_MEMBER="$(printf '%s\n' "${TAR_LIST}" | grep -E '(^|/)(agy|mgy|gateway)$' | head -n 1 || true)"
        fi
        if [ -z "${TAR_MEMBER}" ]; then
            msg \
                "❌ 归档中未找到合法的 aggy 可执行文件条目。" \
                "❌ Valid aggy binary entry not found in archive." \
                "❌ アーカイブ内に有効な aggy 実行ファイルが見つかりませんでした。"
            exit 1
        fi
        tar -xOzf "${PKG_FILE}" "${TAR_MEMBER}" > "${STAGED_BIN}"
    fi

    if [ ! -s "${STAGED_BIN}" ]; then
        rm -f "${STAGED_BIN}"
        msg \
            "❌ 提取的可执行文件为空，安装中止。" \
            "❌ Extracted binary is empty; installation aborted." \
            "❌ 展開された実行ファイルが空のため、インストールを中止しました。"
        exit 1
    fi

    # 停止正在运行的旧版本本网关进程以防文件写入锁（绝不终止官方 agy.exe）
    if [ "${OS_TYPE}" = "windows" ]; then
        taskkill //F //IM aggy.exe >/dev/null 2>&1 || true
        taskkill //F //IM mgy.exe >/dev/null 2>&1 || true
    fi

    chmod 755 "${STAGED_BIN}" 2>/dev/null || true
    if [ "${OS_TYPE}" != "darwin" ]; then
        mv -f "${STAGED_BIN}" "${INSTALL_DIR}/${BIN_NAME}"
        chmod +x "${INSTALL_DIR}/${BIN_NAME}" 2>/dev/null || true
    fi
else
    msg \
        "❌ 未能下载并通过官方 SHA-256 校验获取预编译包 (${ARCH_PKG})。" \
        "❌ Failed to download and verify prebuilt package (${ARCH_PKG})." \
        "❌ ビルド済みパッケージ (${ARCH_PKG}) のダウンロードおよび SHA-256 検証に失敗しました。"
    msg \
        "   请检查网络连接或手动访问官方 Release 下载校验安装:" \
        "   Please check your network or download manually from GitHub Releases:" \
        "   ネットワーク接続を確認するか、公式 Releases から手動でダウンロードしてください:"
    echo "   https://github.com/${REPO}/releases/latest"
    exit 1
fi

# 6. Windows / macOS / Linux 平台特性与全局软链接处理
GLOBAL_LINKED=false

if [ "${OS_TYPE}" = "darwin" ]; then
    AGY_SIGN_IDENTIFIER="${AGY_CODESIGN_IDENTIFIER:-com.ange.gravity.agy}"
    AGY_SIGN_ID="${AGY_CODESIGN_ID:-}"
    xattr -d com.apple.quarantine "${STAGED_BIN}" 2>/dev/null || true

    # Wrap the macOS binary into ~/Applications/AnGe-Gravity.app with full Info.plist + AppIcon.icns
    # so macOS Privacy & Security (App Management / Login Items) shows "AnGe-Gravity" and its brand icon
    # instead of a generic terminal exec icon named "aggy".
    APP_BUNDLE_DIR="${HOME}/Applications/AnGe-Gravity.app"
    APP_BUNDLE_BIN="${APP_BUNDLE_DIR}/Contents/MacOS/AnGe-Gravity"
    mkdir -p "${HOME}/Applications"
    APP_WORK="$(mktemp -d "${HOME}/Applications/.aggy-install.XXXXXX")"
    APP_BUNDLE_STAGE="${APP_WORK}/AnGe-Gravity.app"
    codesign --force --sign - --identifier "${AGY_SIGN_IDENTIFIER}" "${STAGED_BIN}" 2>/dev/null || true
    if "${STAGED_BIN}" bundle-macos-app -dest "${APP_BUNDLE_STAGE}" -identifier "${AGY_SIGN_IDENTIFIER}" >/dev/null 2>&1 && \
       [ -x "${APP_BUNDLE_STAGE}/Contents/MacOS/AnGe-Gravity" ]; then
        :
    else
        mkdir -p "${APP_BUNDLE_STAGE}/Contents/MacOS" "${APP_BUNDLE_STAGE}/Contents/Resources"
        cp -p "${STAGED_BIN}" "${APP_BUNDLE_STAGE}/Contents/MacOS/AnGe-Gravity"
        chmod 755 "${APP_BUNDLE_STAGE}/Contents/MacOS/AnGe-Gravity"
        APP_VER="$("${STAGED_BIN}" version | awk 'END {print $NF}')"
        APP_VER="${APP_VER#v}"
        [ -n "${APP_VER}" ] || APP_VER="1.0.0"
        cat > "${APP_BUNDLE_STAGE}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleDisplayName</key>
	<string>AnGe-Gravity</string>
	<key>CFBundleExecutable</key>
	<string>AnGe-Gravity</string>
	<key>CFBundleIconFile</key>
	<string>AppIcon</string>
	<key>CFBundleIdentifier</key>
	<string>${AGY_SIGN_IDENTIFIER}</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>AnGe-Gravity</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>${APP_VER}</string>
	<key>CFBundleVersion</key>
	<string>${APP_VER}</string>
	<key>LSMinimumSystemVersion</key>
	<string>12.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
EOF
    fi

    # Sign the whole .app bundle with a local Apple certificate + stable identifier when available
    # so macOS TCC remembers permissions across updates instead of re-prompting on every CDHash change.
    if [ -z "${AGY_SIGN_ID}" ] && command -v security >/dev/null 2>&1; then
        AGY_IDENTITIES="$(security find-identity -v -p codesigning 2>/dev/null || true)"
        AGY_SIGN_ID="$(printf '%s\n' "${AGY_IDENTITIES}" | awk '/"Developer ID Application:/ {print $2; exit}')"
        if [ -z "${AGY_SIGN_ID}" ]; then
            AGY_SIGN_ID="$(printf '%s\n' "${AGY_IDENTITIES}" | awk '/"Apple Development:/ {print $2; exit}')"
        fi
    fi
    if [ -n "${AGY_SIGN_ID}" ] && [ "${AGY_SIGN_ID}" != "-" ]; then
        codesign --force --sign "${AGY_SIGN_ID}" --identifier "${AGY_SIGN_IDENTIFIER}" --timestamp=none "${APP_BUNDLE_STAGE}" 2>/dev/null || \
            codesign --force --sign - --identifier "${AGY_SIGN_IDENTIFIER}" "${APP_BUNDLE_STAGE}" 2>/dev/null || true
    else
        codesign --force --sign - --identifier "${AGY_SIGN_IDENTIFIER}" "${APP_BUNDLE_STAGE}" 2>/dev/null || true
    fi

    xattr -dr com.apple.quarantine "${APP_BUNDLE_STAGE}" 2>/dev/null || true
    codesign --verify --strict "${APP_BUNDLE_STAGE}"
    "${APP_BUNDLE_STAGE}/Contents/MacOS/AnGe-Gravity" version >/dev/null
    # Keep the live CLI intact until both the signed app and its link are ready.
    [ ! -d "${INSTALL_DIR}/${BIN_NAME}" ] || exit 1
    rm -f "${STAGED_BIN}"
    ln -s "${APP_BUNDLE_BIN}" "${STAGED_BIN}"
    if [ -d "${APP_BUNDLE_DIR}" ]; then
        mv "${APP_BUNDLE_DIR}" "${APP_WORK}/previous.app"
    fi
    if ! mv "${APP_BUNDLE_STAGE}" "${APP_BUNDLE_DIR}" || ! mv -f "${STAGED_BIN}" "${INSTALL_DIR}/${BIN_NAME}"; then
        if [ ! -d "${APP_BUNDLE_STAGE}" ]; then rm -rf "${APP_BUNDLE_DIR}"; fi
        if [ -d "${APP_WORK}/previous.app" ]; then
            mv "${APP_WORK}/previous.app" "${APP_BUNDLE_DIR}" || echo "Previous app retained at ${APP_WORK}/previous.app" >&2
        fi
        exit 1
    fi
    rm -rf "${APP_WORK}/previous.app"
    LSREG="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
    if [ -x "${LSREG}" ]; then
        "${LSREG}" -f "${APP_BUNDLE_DIR}" >/dev/null 2>&1 || true
    fi

    # 尝试将可执行文件软链接至已在默认 PATH 中的全局目录 (当前终端即可直接运行，免 source)
    CANDIDATE_DIRS=("/opt/homebrew/bin" "/usr/local/bin")
    for c_dir in "${CANDIDATE_DIRS[@]}"; do
        if [ -d "${c_dir}" ] && [ -w "${c_dir}" ]; then
            ln -sf "${INSTALL_DIR}/${BIN_NAME}" "${c_dir}/${BIN_NAME}" 2>/dev/null && {
                msg \
                    "🔗 已自动创建全局快捷方式: ${c_dir}/${BIN_NAME} (当前终端即刻可用)" \
                    "🔗 Linked globally: ${c_dir}/${BIN_NAME} (ready in this terminal)" \
                    "🔗 グローバルシンボリックリンクを作成しました: ${c_dir}/${BIN_NAME}（このターミナルですぐ実行できます）"
                GLOBAL_LINKED=true
                break
            }
        fi
    done

    # 若常规目录不可写，尝试从当前有效 PATH 中匹配用户可写的系统 bin 目录
    if [ "${GLOBAL_LINKED}" = "false" ]; then
        IFS=':' read -ra CURRENT_PATHS <<< "${PATH:-}"
        for p_dir in "${CURRENT_PATHS[@]}"; do
            if [ -n "${p_dir}" ] && [ -d "${p_dir}" ] && [ -w "${p_dir}" ] && [ "${p_dir}" != "${INSTALL_DIR}" ]; then
                if [[ "${p_dir}" == *"/bin"* ]] && [[ "${p_dir}" != *"/tmp"* ]] && [[ "${p_dir}" != *".gemini"* ]]; then
                    ln -sf "${INSTALL_DIR}/${BIN_NAME}" "${p_dir}/${BIN_NAME}" 2>/dev/null && {
                        msg \
                            "🔗 已自动链接至现有 PATH 目录: ${p_dir}/${BIN_NAME} (当前终端即刻可用)" \
                            "🔗 Linked into PATH directory: ${p_dir}/${BIN_NAME} (ready in this terminal)" \
                            "🔗 既存の PATH ディレクトリへリンクしました: ${p_dir}/${BIN_NAME}（このターミナルですぐ実行できます）"
                        GLOBAL_LINKED=true
                        break
                    }
                fi
            fi
        done
    fi

    # 若仍未成功且存在 /usr/local/bin，尝试免密 sudo 创建软链接
    if [ "${GLOBAL_LINKED}" = "false" ] && [ -d "/usr/local/bin" ]; then
        if sudo -n true 2>/dev/null; then
            sudo ln -sf "${INSTALL_DIR}/${BIN_NAME}" "/usr/local/bin/${BIN_NAME}" 2>/dev/null && {
                msg \
                    "🔗 已通过免密授权创建全局快捷方式: /usr/local/bin/${BIN_NAME} (当前终端即刻可用)" \
                    "🔗 Linked globally via sudo: /usr/local/bin/${BIN_NAME} (ready in this terminal)" \
                    "🔗 sudo 経由でグローバルリンクを作成しました: /usr/local/bin/${BIN_NAME}（このターミナルですぐ実行できます）"
                GLOBAL_LINKED=true
            }
        fi
    fi

elif [ "${OS_TYPE}" = "linux" ]; then
    # 尝试将可执行文件软链接至已在默认 PATH 中的全局目录
    CANDIDATE_DIRS=("/usr/local/bin" "/usr/bin")
    for c_dir in "${CANDIDATE_DIRS[@]}"; do
        if [ -d "${c_dir}" ] && [ -w "${c_dir}" ]; then
            ln -sf "${INSTALL_DIR}/${BIN_NAME}" "${c_dir}/${BIN_NAME}" 2>/dev/null && {
                msg \
                    "🔗 已自动创建全局快捷方式: ${c_dir}/${BIN_NAME} (当前终端即刻可用)" \
                    "🔗 Linked globally: ${c_dir}/${BIN_NAME} (ready in this terminal)" \
                    "🔗 グローバルシンボリックリンクを作成しました: ${c_dir}/${BIN_NAME}（このターミナルですぐ実行できます）"
                GLOBAL_LINKED=true
                break
            }
        fi
    done

    # 若常规目录不可写，尝试免密 sudo 创建软链接
    if [ "${GLOBAL_LINKED}" = "false" ] && [ -d "/usr/local/bin" ]; then
        if sudo -n true 2>/dev/null; then
            sudo ln -sf "${INSTALL_DIR}/${BIN_NAME}" "/usr/local/bin/${BIN_NAME}" 2>/dev/null && {
                msg \
                    "🔗 已通过免密授权创建全局快捷方式: /usr/local/bin/${BIN_NAME} (当前终端即刻可用)" \
                    "🔗 Linked globally via sudo: /usr/local/bin/${BIN_NAME} (ready in this terminal)" \
                    "🔗 sudo 経由でグローバルリンクを作成しました: /usr/local/bin/${BIN_NAME}（このターミナルですぐ実行できます）"
                GLOBAL_LINKED=true
            }
        fi
    fi

elif [ "${OS_TYPE}" = "windows" ]; then
    # 拷贝一份至 WindowsApps (Windows 默认系统级用户 PATH，开箱即用免重启)
    if [ -n "${LOCALAPPDATA:-}" ] && [ -d "${LOCALAPPDATA}/Microsoft/WindowsApps" ]; then
        cp -f "${INSTALL_DIR}/${BIN_NAME}" "${LOCALAPPDATA}/Microsoft/WindowsApps/${BIN_NAME}" 2>/dev/null || true
        GLOBAL_LINKED=true
    fi
    # 将 ~/.local/bin 追加到 Windows User PATH
    if command -v powershell.exe >/dev/null 2>&1; then
        powershell.exe -NoProfile -ExecutionPolicy Bypass -Command '
            try {
                $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
                $dir = [System.IO.Path]::Combine($env:USERPROFILE, ".local", "bin")
                if ($userPath -notlike "*$dir*") {
                    [Environment]::SetEnvironmentVariable("Path", "$userPath;$dir", "User")
                }
            } catch {}
        ' 2>/dev/null || true
    fi
fi

# 7. 检查并持久化配置 Shell PATH 环境变量 (针对 macOS / Linux)
SHELL_NAME="$(basename "${SHELL:-bash}")"
RC_FILES=()
SHELL_RC_HINT="~/.bashrc"
if [ "${OS_TYPE}" = "darwin" ]; then
    RC_FILES+=("${HOME}/.zshrc" "${HOME}/.zprofile")
    SHELL_RC_HINT="~/.zshrc"
    if [ "${SHELL_NAME}" = "bash" ]; then
        RC_FILES+=("${HOME}/.bash_profile" "${HOME}/.bashrc")
        SHELL_RC_HINT="~/.bash_profile"
    fi
elif [ -f "${HOME}/.zshrc" ] && [ "${SHELL_NAME}" = "zsh" ]; then
    RC_FILES+=("${HOME}/.zshrc")
    SHELL_RC_HINT="~/.zshrc"
else
    RC_FILES+=("${HOME}/.bashrc" "${HOME}/.profile")
    SHELL_RC_HINT="~/.bashrc"
fi

PATH_CONFIGURED=true
if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
    if [ "${GLOBAL_LINKED}" = "false" ]; then
        PATH_CONFIGURED=false
    fi
    for rc_file in "${RC_FILES[@]}"; do
        if [ -f "${rc_file}" ] || [ "${rc_file}" = "${HOME}/.zshrc" ]; then
            touch "${rc_file}" 2>/dev/null || true
            if ! grep -q '\.local/bin' "${rc_file}" 2>/dev/null; then
                echo '' >> "${rc_file}"
                echo '# Multigravity CLI PATH' >> "${rc_file}"
                echo 'export PATH="$HOME/.local/bin:$PATH"' >> "${rc_file}"
                msg \
                    "🔧 已自动将 ~/.local/bin 追加到 ${rc_file}" \
                    "🔧 Added ~/.local/bin to PATH in ${rc_file}" \
                    "🔧 ~/.local/bin を ${rc_file} の PATH に追加しました"
            fi
        fi
    done
fi

# 8.5 首次安装交互式安全向导：局域网配对策略配置
LAN_PREF_CONFIGURED=false
if grep -q "^MULTIGRAVITY_TRUST_LAN=" "${CONF_DIR}/.env" 2>/dev/null && [ "${FORCE_CONFIG:-0}" != "1" ]; then
    LAN_PREF_CONFIGURED=true
fi

# 检查是否支持交互式终端输入
CAN_PROMPT=false
if [ -t 0 ] || [ -c /dev/tty ]; then
    CAN_PROMPT=true
fi

if [ "${LAN_PREF_CONFIGURED}" = "false" ] || [ "${FORCE_CONFIG:-0}" = "1" ]; then
    if [ "${CAN_PROMPT}" = "true" ]; then
        echo ""
        echo "=================================================="
        msg \
            "⚙️  Multigravity 局域网访问安全偏好配置向导" \
            "⚙️  Multigravity LAN Access Security Setup" \
            "⚙️  Multigravity LAN アクセスセキュリティ設定"
        echo "=================================================="
        msg \
            "当您在手机、iPad 或同局域网其他电脑访问本网关时，是否需要配对码？" \
            "Require a pairing code when phones, iPads, or other devices on your LAN connect?" \
            "スマートフォン・iPad・同一 LAN 内の他端末から接続する際、ペアリングコードを必須にしますか？"
        echo ""
        msg \
            "  [1] 🔐 开启局域网配对校验（默认推荐）" \
            "  [1] 🔐 Require LAN pairing code (Recommended)" \
            "  [1] 🔐 LAN ペアリング認証を有効にする（推奨・デフォルト）"
        msg \
            "      适合办公网络、公共 Wi-Fi 或有多人/访客环境。" \
            "      Best for office networks, public Wi-Fi, or shared environments." \
            "      オフィス・公衆 Wi-Fi・共有ネットワーク環境に最適です。"
        msg \
            "      新设备首次接入必须输入配对码授权。" \
            "      New devices must authorize with a pairing code on first connection." \
            "      新しいデバイスは初回接続時にペアリングコードでの認可が必要です。"
        echo ""
        msg \
            "  [2] 🚀 信任局域网免配对（极简直连）" \
            "  [2] 🚀 Trust LAN without pairing (Instant access)" \
            "  [2] 🚀 LAN を信頼してペアリング不要にする（ダイレクト接続）"
        msg \
            "      适合家庭纯净内网、私人可控网络。" \
            "      Best for private, trusted home networks." \
            "      自宅など完全に管理されたプライベートネットワーク向けです。"
        msg \
            "      同局域网设备打开网页即可直接进入桌面工作台，反向代理访问仍强制验证。" \
            "      LAN devices connect directly; reverse-proxy access always requires pairing." \
            "      同一 LAN からは即座に接続できます（リバースプロキシ経由は常に認証必須）。"
        echo ""
        LAN_CHOICE="1"
        LAN_PROMPT="$(tr_str \
            "请选择 [1-2] (默认: 1): " \
            "Select [1-2] (default: 1): " \
            "[1-2] を選択してください (デフォルト: 1): ")"
        if [ -c /dev/tty ]; then
            read -r -p "${LAN_PROMPT}" LAN_CHOICE </dev/tty || LAN_CHOICE="1"
        elif [ -t 0 ]; then
            read -r -p "${LAN_PROMPT}" LAN_CHOICE || LAN_CHOICE="1"
        fi

        case "${LAN_CHOICE}" in
            2|yes|true)
                sed -i.bak '/^MULTIGRAVITY_TRUST_LAN=/d' "${CONF_DIR}/.env" 2>/dev/null || true
                rm -f "${CONF_DIR}/.env.bak" 2>/dev/null || true
                echo "MULTIGRAVITY_TRUST_LAN=1" >> "${CONF_DIR}/.env"
                msg \
                    "✅ 已启用局域网信任免配对直连模式 (MULTIGRAVITY_TRUST_LAN=1)" \
                    "✅ Enabled trusted LAN direct mode (MULTIGRAVITY_TRUST_LAN=1)" \
                    "✅ 信頼済み LAN ダイレクト接続を有効にしました (MULTIGRAVITY_TRUST_LAN=1)"
                ;;
            *)
                sed -i.bak '/^MULTIGRAVITY_TRUST_LAN=/d' "${CONF_DIR}/.env" 2>/dev/null || true
                rm -f "${CONF_DIR}/.env.bak" 2>/dev/null || true
                echo "MULTIGRAVITY_TRUST_LAN=0" >> "${CONF_DIR}/.env"
                msg \
                    "✅ 已保持标准安全配对模式 (MULTIGRAVITY_TRUST_LAN=0)" \
                    "✅ Kept standard LAN pairing verification (MULTIGRAVITY_TRUST_LAN=0)" \
                    "✅ 標準の LAN ペアリング認証を維持しました (MULTIGRAVITY_TRUST_LAN=0)"
                ;;
        esac
        msg \
            "💡 提示: 之后可随时在 ~/.agy/.env 中修改 MULTIGRAVITY_TRUST_LAN 的值" \
            "💡 Tip: You can change MULTIGRAVITY_TRUST_LAN anytime in ~/.agy/.env" \
            "💡 ヒント: MULTIGRAVITY_TRUST_LAN はいつでも ~/.agy/.env で変更できます"
    else
        # 非交互环境保持默认安全策略
        if ! grep -q "^MULTIGRAVITY_TRUST_LAN=" "${CONF_DIR}/.env" 2>/dev/null; then
            echo "MULTIGRAVITY_TRUST_LAN=0" >> "${CONF_DIR}/.env"
        fi
    fi
fi

# 8.8 若已注册本项目后台自启服务，通过新二进制安全迁移旧启动路径（如 agy/mgy/gateway）并重启生效
HAS_MANAGED_BG_SERVICE=false
if [ "${OS_TYPE}" = "darwin" ]; then
    for plist_cand in "${HOME}/Library/LaunchAgents/com.agy.gateway.plist" "${HOME}/Library/LaunchAgents/com.multigravity.gateway.plist"; do
        if [ -f "${plist_cand}" ] && grep -Eq '<string>com\.(agy|multigravity)\.gateway</string>' "${plist_cand}" 2>/dev/null && \
           grep -Eq '(-qr=false|/\.agy|/\.multigravity|com\.multigravity\.gateway)' "${plist_cand}" 2>/dev/null; then
            HAS_MANAGED_BG_SERVICE=true
            break
        fi
    done
elif [ "${OS_TYPE}" = "linux" ]; then
    for unit_cand in "${HOME}/.config/systemd/user/agy.service" "${HOME}/.config/systemd/user/multigravity.service" "${HOME}/.config/systemd/user/mgy.service"; do
        if [ -f "${unit_cand}" ] && grep -Eiq '(AnGe-Gravity|Multigravity|-qr=false|/\.agy|/\.multigravity)' "${unit_cand}" 2>/dev/null; then
            HAS_MANAGED_BG_SERVICE=true
            break
        fi
    done
elif [ "${OS_TYPE}" = "windows" ]; then
    if [ -f "${CONF_DIR}/windows-user-service.json" ]; then
        HAS_MANAGED_BG_SERVICE=true
    elif command -v schtasks.exe >/dev/null 2>&1; then
        for task_cand in "AgyGateway" "MultigravityGateway"; do
            TASK_XML="$(schtasks.exe //Query //TN "${task_cand}" //XML 2>/dev/null || true)"
            if [ -n "${TASK_XML}" ] && printf '%s' "${TASK_XML}" | grep -Eiq '(AnGe-Gravity|Multigravity|-qr=false|\.agy|\.multigravity)'; then
                HAS_MANAGED_BG_SERVICE=true
                break
            fi
        done
    fi
fi

if [ "${HAS_MANAGED_BG_SERVICE}" = "true" ]; then
    if "${INSTALL_DIR}/${BIN_NAME}" service restart >/dev/null 2>&1; then
        msg \
            "🔄 已自动刷新后台服务配置并重启切换至新版 ${BIN_NAME}" \
            "🔄 Migrated and restarted background service with new ${BIN_NAME}" \
            "🔄 バックグラウンドサービス設定を更新し新しい ${BIN_NAME} で再起動しました"
    else
        msg \
            "⚠️  检测到已有后台服务但自动重启未完成，请手动执行: aggy service restart" \
            "⚠️  Existing background service detected; run 'aggy service restart' to apply the update." \
            "⚠️  既存のバックグラウンドサービスを検出しました。'aggy service restart' を実行して反映してください。"
    fi
fi

# 9. 验证安装
INSTALLED_VER="$("${INSTALL_DIR}/${BIN_NAME}" version 2>/dev/null || echo "AnGe-Gravity (aggy)")"

echo ""
echo "=================================================="
msg \
    "🎉 安装完成！${INSTALLED_VER}" \
    "🎉 Installation complete! ${INSTALLED_VER}" \
    "🎉 インストールが完了しました！ ${INSTALLED_VER}"
echo "=================================================="
msg \
    "📍 二进制安装位置:   ${INSTALL_DIR}/${BIN_NAME}" \
    "📍 Binary path:      ${INSTALL_DIR}/${BIN_NAME}" \
    "📍 バイナリ配置先:   ${INSTALL_DIR}/${BIN_NAME}"
msg \
    "📁 全局配置与数据:   ${CONF_DIR}/" \
    "📁 Config & data:    ${CONF_DIR}/" \
    "📁 設定・データ:     ${CONF_DIR}/"
msg \
    "📄 配置文件路径:     ${CONF_DIR}/.env" \
    "📄 Config file:      ${CONF_DIR}/.env" \
    "📄 設定ファイル:     ${CONF_DIR}/.env"
echo ""
msg \
    "🚀 常用指令:" \
    "🚀 Common commands:" \
    "🚀 主なコマンド:"
msg \
    "   • 启动网关主服务:   aggy" \
    "   • Start gateway server:     aggy" \
    "   • ゲートウェイを起動:       aggy"
msg \
    "   • 开机后台自动接管: aggy service install" \
    "   • Auto-start on boot:       aggy service install" \
    "   • 自動起動サービス登録:     aggy service install"
msg \
    "   • 终端打印配对码:   aggy pair" \
    "   • Show pairing QR code:     aggy pair" \
    "   • ペアリング QR を表示:     aggy pair"
msg \
    "   • 配置座舱报表:     aggy cockpit" \
    "   • Configure Cockpit sync:   aggy cockpit" \
    "   • Cockpit レポート設定:     aggy cockpit"
msg \
    "   • 配置私网策略:     aggy lan" \
    "   • Configure private LAN:    aggy lan" \
    "   • プライベートLAN設定:      aggy lan"
msg \
    "   • 查看已连接设备:   aggy list" \
    "   • List paired devices:      aggy list" \
    "   • ペアリング済み端末一覧:   aggy list"
msg \
    "   • 清空已配对设备:   aggy clear all" \
    "   • Revoke all devices:       aggy clear all" \
    "   • 全ペアリング端末を解除:   aggy clear all"
msg \
    "   • 查看命令帮助:     aggy help" \
    "   • Show CLI help:            aggy help" \
    "   • コマンドヘルプを表示:     aggy help"
echo ""
if [ "${GLOBAL_LINKED}" = "true" ]; then
    msg \
        "💡 提示: 已配置全局快捷方式，您可以在当前终端及新终端直接运行: aggy" \
        "💡 Tip: Globally linked — run 'aggy' directly in this or any new terminal." \
        "💡 ヒント: グローバルリンクを設定済みです。このターミナルまたは新しいターミナルでそのまま 'aggy' を実行できます。"
elif [ "${PATH_CONFIGURED}" = "false" ] && [ "${OS_TYPE}" != "windows" ]; then
    msg \
        "💡 提示: 请先在新打开的终端运行，或执行生效环境: source ${SHELL_RC_HINT}" \
        "💡 Tip: Open a new terminal or run: source ${SHELL_RC_HINT}" \
        "💡 ヒント: 新しいターミナルを開くか、次を実行して PATH を反映してください: source ${SHELL_RC_HINT}"
fi
msg \
    "📱 访问与客户端:" \
    "📱 Access & clients:" \
    "📱 アクセス方法:"
msg \
    "   • Web / PWA:       通过私网地址 http://<本机IP>:58900 或反向代理域名直接访问" \
    "   • Web / PWA:       Open http://<LAN-IP>:58900 or your reverse-proxy URL in browser" \
    "   • Web / PWA:       http://<LAN-IP>:58900 またはリバースプロキシ URL をブラウザで開く"
msg \
    "   • 仓库与发布页:    https://github.com/${REPO}/releases/latest" \
    "   • Releases:        https://github.com/${REPO}/releases/latest" \
    "   • リリース:        https://github.com/${REPO}/releases/latest"
msg \
    "   打开 App 扫描终端打印的二维码即可完成配对！" \
    "   Open the app and scan the QR code printed in your terminal to pair!" \
    "   アプリを開き、ターミナルに表示される QR コードを読み取ってペアリングしてください！"
echo "=================================================="
