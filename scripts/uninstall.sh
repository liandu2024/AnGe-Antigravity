#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# AnGe-Gravity (aggy) Complete Uninstaller (macOS / Linux / Windows Git Bash)
# Stops running aggy processes, removes aggy binaries, and cleans config/data directories
# Supports native zh / en / ja auto-detection (override via MGY_LANG or --lang)
#
# Usage:
#   ./scripts/uninstall.sh               # Full uninstall (binaries, configs & account and session data)
#   ./scripts/uninstall.sh --keep-config # Keep config & account and session data directories
#   ./scripts/uninstall.sh --lang en     # Override UI language (zh | en | ja)
# ==============================================================================

INSTALL_DIR="${HOME}/.local/bin"
CONF_DIR="${HOME}/.agy"

KEEP_CONFIG=false
CLI_LANG=""
SHOW_HELP=false

while [ $# -gt 0 ]; do
    case "$1" in
        --keep-config|-k)
            KEEP_CONFIG=true
            ;;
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

    if [ -n "${CLI_LANG}" ]; then
        normalized="$(normalize_lang "${CLI_LANG}")"
        if [ -n "${normalized}" ]; then
            printf '%s' "${normalized}"
            return 0
        fi
    fi

    for candidate in "${MGY_LANG:-}" "${MULTIGRAVITY_LANG:-}"; do
        if [ -n "${candidate}" ]; then
            normalized="$(normalize_lang "${candidate}")"
            if [ -n "${normalized}" ]; then
                printf '%s' "${normalized}"
                return 0
            fi
        fi
    done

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

if [ "${SHOW_HELP}" = "true" ]; then
    msg \
        "AnGe-Gravity (aggy) 卸载工具" \
        "AnGe-Gravity (aggy) Uninstaller" \
        "AnGe-Gravity (aggy) アンインストーラー"
    msg \
        "用法: $0 [选项]" \
        "Usage: $0 [options]" \
        "使い方: $0 [オプション]"
    msg \
        "选项:" \
        "Options:" \
        "オプション:"
    msg \
        "  --keep-config, -k   保留配置目录（包含账号和会话数据与 Token）" \
        "  --keep-config, -k   Keep config directory (account and session data & tokens)" \
        "  --keep-config, -k   設定ディレクトリ（アカウントとセッション情報・トークン）を保持"
    msg \
        "  --lang <zh|en|ja>   指定输出语言（默认自动识别系统语言）" \
        "  --lang <zh|en|ja>   Override output language (default: auto-detect locale)" \
        "  --lang <zh|en|ja>   表示言語を指定（デフォルト: システム言語を自動判別）"
    msg \
        "  --help, -h          显示此帮助信息" \
        "  --help, -h          Show this help message" \
        "  --help, -h          このヘルプを表示"
    exit 0
fi

echo "=================================================="
msg \
    "🗑️  正在彻底卸载 AnGe-Gravity (aggy) 及关联组件..." \
    "🗑️  Uninstalling AnGe-Gravity (aggy) and related components..." \
    "🗑️  AnGe-Gravity (aggy) および関連コンポーネントをアンインストールしています..."
echo "=================================================="

# 0. 先卸载后台自启守护服务（防止 KeepAlive 在卸载中途抢跑复活幽灵进程）
# 注意：仅使用 Bash 3.2 纯内置语法读取与核验清单归属，跳过空行及 # / ; 注释行，确保即使在空 PATH 受限环境下也不误停/误删外部同名 agy 服务。
parse_systemd_exec_start() {
    local raw="$1"
    local val=""
    local rest=""
    PARSE_EXEC_BIN=""
    PARSE_EXEC_ARGS=""
    val="${raw#"${raw%%[![:space:]]*}"}"
    while [ -n "${val}" ]; do
        case "${val}" in
            -*|@*|\+*|\!*|:*)
                val="${val#?}"
                ;;
            *)
                break
                ;;
        esac
    done
    val="${val#"${val%%[![:space:]]*}"}"
    if [ -z "${val}" ]; then
        return 0
    fi
    case "${val}" in
        \"*)
            rest="${val#\"}"
            case "${rest}" in
                *\"*)
                    PARSE_EXEC_BIN="${rest%%\"*}"
                    PARSE_EXEC_ARGS="${rest#*\"}"
                    ;;
                *)
                    PARSE_EXEC_BIN=""
                    PARSE_EXEC_ARGS=""
                    ;;
            esac
            ;;
        \'*)
            rest="${val#\'}"
            case "${rest}" in
                *\'*)
                    PARSE_EXEC_BIN="${rest%%\'*}"
                    PARSE_EXEC_ARGS="${rest#*\'}"
                    ;;
                *)
                    PARSE_EXEC_BIN=""
                    PARSE_EXEC_ARGS=""
                    ;;
            esac
            ;;
        *)
            PARSE_EXEC_BIN="${val%%[[:space:]]*}"
            if [ "${PARSE_EXEC_BIN}" != "${val}" ]; then
                PARSE_EXEC_ARGS="${val#"${PARSE_EXEC_BIN}"}"
            fi
            ;;
    esac
}

# Only accept a single service command. Descriptions, argument values, and
# similarly named environment variables cannot identify an installation.
parse_owned_systemd_manifest() {
    local line="" in_service=0
    while IFS= read -r line || [ -n "${line}" ]; do
        line="${line%$'\r'}"
        line="${line#"${line%%[![:space:]]*}"}"
        case "${line}" in
            "[Service]") in_service=1; continue ;;
            "["*) in_service=0; continue ;;
        esac
        [ "${in_service}" -eq 1 ] || continue
        case "${line}" in
            'Environment=AGY_SERVICE_MANAGED=1'|'Environment="AGY_SERVICE_MANAGED=1"'|"Environment='AGY_SERVICE_MANAGED=1'"|\
            'Environment=AGY_SERVICE_MANAGED=true'|'Environment="AGY_SERVICE_MANAGED=true"'|"Environment='AGY_SERVICE_MANAGED=true'")
                managed=1 ;;
            ExecStart=*)
                [ -z "${exec_bin}" ] || return 1
                parse_systemd_exec_start "${line#ExecStart=}"
                [ -n "${PARSE_EXEC_BIN}" ] || return 1
                exec_bin="${PARSE_EXEC_BIN}"
                local rest="${PARSE_EXEC_ARGS}"
                rest="${rest#"${rest%%[![:space:]]*}"}"
                mode="${rest%%[[:space:]]*}"
                case " ${rest} " in
                    *[[:space:]]-qr=false[[:space:]]*|*[[:space:]]-qr=0[[:space:]]*) qr_off=1 ;;
                esac ;;
            WorkingDirectory=*|StandardOutput=*|StandardError=*)
                case "${line}" in
                    */.agy|*/.agy/*|*/.multigravity|*/.multigravity/*) project_path=1 ;;
                esac ;;
        esac
    done < "$1"
    return 0
}

parse_owned_launch_agent() {
    local line="" key="" in_args=0 arg="" index=0 label=""
    while IFS= read -r line || [ -n "${line}" ]; do
        line="${line%$'\r'}"
        line="${line#"${line%%[![:space:]]*}"}"
        case "${line}" in
            "<key>"*"</key>"*)
                key="${line#<key>}"
                key="${key%%</key>*}"
                line="${line#*</key>}" ;;
            "<!--"*) continue ;;
        esac
        case "${key}" in
            Program) return 1 ;; # overrides ProgramArguments[0]
            MultigravityManaged)
                case "${line}" in "<true/>"|"<true />") managed=1 ;; esac ;;
            AGY_SERVICE_MANAGED)
                case "${line}" in "<string>1</string>"|"<string>true</string>") managed=1 ;; esac ;;
            Label)
                case "${line}" in
                    "<string>"*"</string>") label="${line#<string>}"; label="${label%</string>}" ;;
                esac ;;
            ProgramArguments)
                case "${line}" in "<array>") in_args=1 ;; "</array>") in_args=0 ;; esac
                if [ "${in_args}" -eq 1 ] && [[ "${line}" == "<string>"*"</string>" ]]; then
                    arg="${line#<string>}"; arg="${arg%</string>}"
                    case "${index}" in
                        0) exec_bin="${arg}" ;;
                        1) mode="${arg}" ;;
                        *) case "${arg}" in -qr=false|-qr=0) qr_off=1 ;; esac ;;
                    esac
                    index=$((index+1))
                fi ;;
            WorkingDirectory|StandardOutPath|StandardErrorPath)
                case "${line}" in
                    */.agy"</string>"|*/.agy/*|*/.multigravity"</string>"|*/.multigravity/*) project_path=1 ;;
                esac ;;
        esac
    done < "$1"
    case "${label}" in
        com.agy.gateway|com.multigravity.gateway) [ "${1##*/}" = "${label}.plist" ] ;;
        *) return 1 ;;
    esac
}

is_owned_agy_service_manifest() {
    local exec_bin="" mode="" managed=0 qr_off=0 project_path=0
    [ -f "$1" ] && [ ! -L "$1" ] || return 1
    case "$1" in
        *.plist) parse_owned_launch_agent "$1" || return 1 ;;
        *.service) parse_owned_systemd_manifest "$1" || return 1 ;;
        *) return 1 ;;
    esac
    case "${mode}" in run|hub|node) ;; *) return 1 ;; esac
    [ "${qr_off}" -eq 1 ] || return 1
    case "${exec_bin}" in /*|%h/*) ;; *) return 1 ;; esac
    if [ "${managed}" -eq 1 ]; then return 0; fi
    case "${exec_bin}" in "${HOME}/.local/bin/agy"|%h/.local/bin/agy) project_path=1 ;; esac
    case "${exec_bin##*/}" in
        AnGe-Gravity|aggy|agy|mgy|gateway|antigravity-mobile) [ "${project_path}" -eq 1 ] ;;
        *) return 1 ;;
    esac
}

if [ "$(uname -s 2>/dev/null || true)" = "Darwin" ]; then
    UID_NUM="$(id -u)"
    for plist in "${HOME}/Library/LaunchAgents/com.agy.gateway.plist" "${HOME}/Library/LaunchAgents/"*multigravity*.plist "${HOME}/Library/LaunchAgents/"*mgy*.plist "${HOME}/Library/LaunchAgents/"*aggy*.plist; do
        [ -f "${plist}" ] || continue
        if ! is_owned_agy_service_manifest "${plist}"; then
            msg \
                "⚠️  跳过非 AnGe-Gravity 自有 macOS 服务配置: ${plist}" \
                "⚠️  Skipping non-AnGe-Gravity macOS LaunchAgent: ${plist}" \
                "⚠️  AnGe-Gravity 管理外の macOS サービス設定をスキップしました: ${plist}"
            continue
        fi
        msg \
            "⏹️  正在停止并移除 macOS 自启服务: ${plist}" \
            "⏹️  Stopping and removing macOS LaunchAgent: ${plist}" \
            "⏹️  macOS 自動起動サービスを停止・削除しています: ${plist}"
        launchctl bootout "gui/${UID_NUM}" "${plist}" >/dev/null 2>&1 \
            || launchctl bootout "user/${UID_NUM}" "${plist}" >/dev/null 2>&1 \
            || launchctl unload -w "${plist}" >/dev/null 2>&1 \
            || continue
        rm -f "${plist}" 2>/dev/null || true
    done
elif command -v systemctl >/dev/null 2>&1; then
    for unit_file in "${HOME}/.config/systemd/user/"*.service; do
        [ -f "${unit_file}" ] || continue
        unit="${unit_file##*/}"
        if ! is_owned_agy_service_manifest "${unit_file}"; then
            case "${unit}" in
                agy.service|mgy.service|multigravity.service|*aggy*.service|*multigravity*.service)
                    msg \
                        "⚠️  跳过非 AnGe-Gravity 自有 systemd 服务单元: ${unit_file}" \
                        "⚠️  Skipping non-AnGe-Gravity systemd user unit: ${unit_file}" \
                        "⚠️  AnGe-Gravity 管理外の systemd ユニットをスキップしました: ${unit_file}"
                    ;;
            esac
            continue
        fi
        msg \
            "⏹️  正在停止并移除 systemd 用户服务: ${unit}" \
            "⏹️  Stopping and removing systemd user service: ${unit}" \
            "⏹️  systemd ユーザーサービスを停止・削除しています: ${unit}"
        systemctl --user disable --now "${unit}" >/dev/null 2>&1 || continue
        rm -f "${unit_file}" 2>/dev/null || true
        systemctl --user daemon-reload >/dev/null 2>&1 || true
    done
fi

# 1. 停止运行中的 aggy / mgy 进程并等待彻底退出（按已知安装路径或网关运行特征精确匹配，绝不按裸同名误杀无关进程或官方 agy）
OWNED_PROC_PATTERNS=(AnGe-Gravity aggy mgy)
# pgrep only supplies candidates. Recheck the actual executable and gateway
# mode immediately before each signal, including after a PID may have exited.
is_owned_gateway_pid() {
    local pid="$1" exe="" cmd="" args="" mode=""
    [[ "${pid}" =~ ^[0-9]+$ ]] || return 1
    if [ -L "/proc/${pid}/exe" ]; then
        exe="$(readlink "/proc/${pid}/exe" 2>/dev/null)" || return 1
    else
        exe="$(ps -p "${pid}" -o comm= 2>/dev/null)" || return 1
    fi
    case "${exe}" in
        "${HOME}/Applications/AnGe-Gravity.app/Contents/MacOS/AnGe-Gravity"|"${INSTALL_DIR}/aggy"|"${INSTALL_DIR}/mgy"|/opt/homebrew/bin/aggy|/opt/homebrew/bin/mgy|/usr/local/bin/aggy|/usr/local/bin/mgy) ;;
        *) return 1 ;;
    esac
    cmd="$(ps -p "${pid}" -o command= 2>/dev/null)" || return 1
    case "${cmd}" in
        "${exe} "*) args="${cmd#"${exe} "}" ;;
        "${exe##*/} "*) args="${cmd#"${exe##*/} "}" ;;
        *) return 1 ;;
    esac
    mode="${args%%[[:space:]]*}"
    case "${mode}" in run|hub|node) return 0 ;; *) return 1 ;; esac
}
for proc_name in "${OWNED_PROC_PATTERNS[@]}"; do
    while IFS= read -r pid; do
        if ! is_owned_gateway_pid "${pid}"; then
            msg "跳过归属不明的进程 ${pid}" "Skipping unverified process ${pid}" "所有権不明のプロセス ${pid} をスキップ"
            continue
        fi
        kill -TERM "${pid}" 2>/dev/null || continue
        for _ in 1 2 3 4 5 6; do
            is_owned_gateway_pid "${pid}" || break
            sleep 0.5
        done
        if is_owned_gateway_pid "${pid}"; then kill -KILL "${pid}" 2>/dev/null || true; fi
    done < <(pgrep -x -u "${UID}" "${proc_name}" 2>/dev/null || true)
done
if command -v powershell.exe >/dev/null 2>&1; then
    powershell.exe -NoProfile -Command '
        $roots = @("$HOME\.local\bin\", "$env:LOCALAPPDATA\Microsoft\WindowsApps\", "$HOME\.agy\") | ForEach-Object { $_.ToLowerInvariant() }
        Get-CimInstance Win32_Process -ErrorAction SilentlyContinue | Where-Object {
            $p = ([string]$_.ExecutablePath).ToLowerInvariant()
            $p -and ($roots | Where-Object { $p -eq ($_ + "aggy.exe") -or $p -eq ($_ + "mgy.exe") }) -and
              $_.CommandLine -match ("^" + [char]34 + "?" + [regex]::Escape($p) + [char]34 + "?\s+(run|hub|node)(\s|$)")
        } | ForEach-Object {
            $p = Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue
            if ($p -and $p.Path -ieq $_.ExecutablePath) { $p | Stop-Process -Force -ErrorAction SilentlyContinue }
        }
    ' >/dev/null 2>&1 || true
fi

# Restore only this installation's bridge. Keep the key and backup available
# until both launchd values have been restored. Never source the backup.
restore_codex_bridge_environment() {
    local dir="$1" key="" current="" flag="" old_flag="" old_url="" extra="" sock=""
    local key_file="${dir}/codex_local_bridge.key" backup="${dir}/codex_launchctl.previous"
    local url_name=CODEX_APP_SERVER_WS_URL flag_name=CODEX_APP_SERVER_USE_LOCAL_DAEMON
    local owned_url='^ws://(127\.0\.0\.1|\[::1\]):[0-9]{1,5}/internal/codex-daemon-rpc/([0-9a-f]{64})$'
    local direct_url='^ws[+]unix:///[-A-Za-z0-9/._~@]+/app-server-control/app-server-control\.sock:/rpc$'
    [ -f "$key_file" ] && [ ! -L "$key_file" ] || return 0
    key="$(<"$key_file")" || return 1
    [[ "$key" =~ ^[0-9a-fA-F]{64}$ ]] || return 0
    current="$(launchctl getenv "$url_name" 2>/dev/null || true)"
    flag="$(launchctl getenv "$flag_name" 2>/dev/null || true)"
    if [[ "$current" =~ $owned_url ]]; then
        [ "${BASH_REMATCH[2]}" = "$(printf '%s' "$key" | tr 'A-F' 'a-f')" ] || return 0
    elif [[ "$current" =~ $direct_url ]]; then
        sock="${current#ws+unix://}"
        sock="${sock%:/rpc}"
        case "$sock" in
            *..*|*//*) return 0 ;;
        esac
        [ "${#sock}" -le 100 ] || return 0
        [ -f "$backup" ] && [ ! -L "$backup" ] || return 0
    elif [ -z "$current" ] && [ "$flag" = 1 ] && [ -f "$backup" ] && [ ! -L "$backup" ]; then
        :
    else
        return 0
    fi
    if [ -e "$backup" ] || [ -L "$backup" ]; then
        [ -f "$backup" ] && [ ! -L "$backup" ] || return 1
        {
            IFS= read -r old_flag || return 1
            IFS= read -r old_url || return 1
            if IFS= read -r extra || [ -n "$extra" ]; then return 1; fi
        } < "$backup"
    fi
    if [ "$flag" = 1 ] && [ "$old_flag" != 1 ]; then
        if [ -n "$old_flag" ]; then
            launchctl setenv "$flag_name" "$old_flag" || return 1
        else
            launchctl unsetenv "$flag_name" || return 1
        fi
    fi
    [ "$(launchctl getenv "$url_name" 2>/dev/null)" = "$current" ] || return 0
    if [ -n "$old_url" ]; then
        launchctl setenv "$url_name" "$old_url" || return 1
    else
        launchctl unsetenv "$url_name" || return 1
    fi
    rm -f "$backup"
}

if [ "$(uname -s 2>/dev/null || true)" = "Darwin" ]; then
    restore_codex_bridge_environment "${AGY_DATA_DIR:-${MULTIGRAVITY_DATA_DIR:-${CONF_DIR}}}" || {
        msg "无法恢复 Codex 启动环境，已保留配置以便重试" \
            "Could not restore the Codex launch environment. Configuration kept for retry." \
            "Codex の起動環境を復元できませんでした。再試行用に設定を保持しました。"
        exit 1
    }
fi

# 2. 移除 aggy（及历史 mgy）执行文件与全局软链接（绝不删除可能属于官方 CLI 的 agy 路径）
AGGY_TARGETS=(
    "${INSTALL_DIR}/aggy"
    "${INSTALL_DIR}/aggy.exe"
    "/opt/homebrew/bin/aggy"
    "/usr/local/bin/aggy"
    "${LOCALAPPDATA:-}/Microsoft/WindowsApps/aggy.exe"
    "${INSTALL_DIR}/mgy"
    "${INSTALL_DIR}/mgy.exe"
    "/opt/homebrew/bin/mgy"
    "/usr/local/bin/mgy"
    "${LOCALAPPDATA:-}/Microsoft/WindowsApps/mgy.exe"
)

for target in "${AGGY_TARGETS[@]}"; do
    if [ -n "${target}" ] && ([ -L "${target}" ] || [ -f "${target}" ]); then
        if [ -w "${target}" ] || [ -w "$(dirname "${target}")" ]; then
            rm -f "${target}" 2>/dev/null || true
            msg \
                "✅ 已移除 aggy 执行文件/软链接: ${target}" \
                "✅ Removed aggy binary/symlink: ${target}" \
                "✅ aggy バイナリ/シンボリックリンクを削除しました: ${target}"
        elif sudo -n true 2>/dev/null; then
            sudo rm -f "${target}" 2>/dev/null || true
            msg \
                "✅ 已通过 sudo 移除系统快捷方式: ${target}" \
                "✅ Removed system symlink via sudo: ${target}" \
                "✅ sudo 経由でシステムリンクを削除しました: ${target}"
        fi
    fi
done

if [ "$(uname -s 2>/dev/null || true)" = "Darwin" ] && [ -d "${HOME}/Applications/AnGe-Gravity.app" ]; then
    rm -rf "${HOME}/Applications/AnGe-Gravity.app" 2>/dev/null || true
    msg \
        "✅ 已移除 macOS 应用包: ${HOME}/Applications/AnGe-Gravity.app" \
        "✅ Removed macOS app bundle: ${HOME}/Applications/AnGe-Gravity.app" \
        "✅ macOS アプリバンドルを削除しました: ${HOME}/Applications/AnGe-Gravity.app"
fi

# 3. 清理配置与数据目录 ~/.agy
if [ -d "${CONF_DIR}" ]; then
    if [ "${KEEP_CONFIG}" = false ]; then
        rm -rf "${CONF_DIR}"
        msg \
            "✅ 已彻底清除配置与数据目录: ${CONF_DIR} (包含账号和会话数据、授权令牌与缓存)" \
            "✅ Removed config & data directory: ${CONF_DIR} (account and session data, tokens & cache)" \
            "✅ 設定・データディレクトリを削除しました: ${CONF_DIR}（アカウントとセッション情報・トークン・キャッシュを含む）"
    else
        msg \
            "💡 已保留配置与数据目录: ${CONF_DIR} (--keep-config)" \
            "💡 Keeping config & data directory: ${CONF_DIR} (--keep-config)" \
            "💡 設定・データディレクトリを保持しました: ${CONF_DIR} (--keep-config)"
    fi
fi

echo "=================================================="
msg \
    "🎉 AnGe-Gravity (aggy) 已彻底卸载完成！" \
    "🎉 AnGe-Gravity (aggy) completely uninstalled!" \
    "🎉 AnGe-Gravity (aggy) のアンインストールが完了しました！"
echo "=================================================="
