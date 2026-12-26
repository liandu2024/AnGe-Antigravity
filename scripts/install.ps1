# AnGe-Gravity (aggy) Windows One-Line Installer (zh / en / ja)
# Usage:
#   irm https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.ps1 | iex
#   $env:MGY_LANG="ja"; irm https://raw.githubusercontent.com/liandu2024/AnGe-Antigravity/main/scripts/install.ps1 | iex
param(
    [string]$Lang = ""
)

$ErrorActionPreference = "Stop"

# 1. Force UTF-8 console & stream encoding to prevent garbled CJK/emoji output on PowerShell 5.1
try {
    [Console]::InputEncoding = [System.Text.Encoding]::UTF8
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    $OutputEncoding = [System.Text.Encoding]::UTF8
} catch {}

# 0. Native i18n (zh / en / ja)
function Normalize-MgyLang([string]$Raw) {
    if ([string]::IsNullOrWhiteSpace($Raw)) { return "" }
    $s = $Raw.Trim().ToLowerInvariant()
    if ($s -match '^(zh($|[-_])|cn$|chinese$)') { return "zh" }
    if ($s -match '^(ja($|[-_])|jp$|jpn$|japanese$)') { return "ja" }
    if ($s -match '^(en($|[-_])|english$)') { return "en" }
    return ""
}

function Get-UiLang([string]$ExplicitLang) {
    $n = Normalize-MgyLang $ExplicitLang
    if ($n) { return $n }

    foreach ($envVal in @($env:MGY_LANG, $env:MULTIGRAVITY_LANG)) {
        $n = Normalize-MgyLang $envVal
        if ($n) { return $n }
    }

    foreach ($locVal in @($env:LC_ALL, $env:LC_MESSAGES, $env:LANG, $env:LANGUAGE)) {
        if ([string]::IsNullOrWhiteSpace($locVal)) { continue }
        $first = ($locVal -split ':')[0].Trim().ToLowerInvariant()
        if ($first -in @("utf-8", "utf8")) { continue }
        if ($first -match '^(c|posix|c\.)') { return "en" }
        $n = Normalize-MgyLang $first
        if ($n) { return $n }
        return "en"
    }

    try {
        $uiCulture = [System.Globalization.CultureInfo]::CurrentUICulture.Name
        $n = Normalize-MgyLang $uiCulture
        if ($n) { return $n }
    } catch {}

    return "en"
}

$uiLang = Get-UiLang $Lang

function Get-Msg([string]$Zh, [string]$En, [string]$Ja) {
    switch ($uiLang) {
        "zh" { return $Zh }
        "ja" { return $Ja }
        default { return $En }
    }
}

$preferMirror = $false
if ($env:MGY_USE_MIRROR -match '^(?i)(1|true|yes)$') {
    $preferMirror = $true
} elseif ($env:MGY_USE_MIRROR -match '^(?i)(0|false|no)$') {
    $preferMirror = $false
} elseif ($uiLang -eq "zh") {
    $preferMirror = $true
}

Write-Host "==================================================" -ForegroundColor Cyan
Write-Host (Get-Msg `
    "  📱 AnGe-Gravity (aggy) - Windows 一键安装与配置 " `
    "  📱 AnGe-Gravity (aggy) - Windows Installer      " `
    "  📱 AnGe-Gravity (aggy) - Windows インストーラー  ") -ForegroundColor Cyan
Write-Host "==================================================" -ForegroundColor Cyan

# 2. 架构检测 (Windows 优先使用 amd64 预编译包，ARM64 系统通过内置仿真无缝运行)
$arch = $env:PROCESSOR_ARCHITECTURE
$pkgArch = "amd64"
$archDesc = "Windows x86_64"
if ($arch -match "(?i)ARM64") {
    $archDesc = Get-Msg "Windows ARM64 (amd64 仿真)" "Windows ARM64 (amd64 emulation)" "Windows ARM64 (amd64 エミュレーション)"
}
Write-Host (Get-Msg `
    "🖥️  检测到系统架构: $archDesc ($pkgArch)" `
    "🖥️  Detected architecture: $archDesc ($pkgArch)" `
    "🖥️  システムアーキテクチャを検出: $archDesc ($pkgArch)") -ForegroundColor Cyan

# 3. 准备安装与配置目录 (收紧当前用户专属 ACL 权限，100% 沿用 ~/.agy)
$installDir = "$HOME\.local\bin"
$confDir = "$HOME\.agy"
if (!(Test-Path $installDir)) { New-Item -ItemType Directory -Path $installDir -Force | Out-Null }
if (!(Test-Path "$confDir\logs")) { New-Item -ItemType Directory -Path "$confDir\logs" -Force | Out-Null }
try {
    if ($env:USERNAME) {
        & icacls.exe $confDir /inheritance:r /grant:r "$($env:USERNAME):(OI)(CI)F" "SYSTEM:(OI)(CI)F" "Administrators:(OI)(CI)F" | Out-Null
    }
} catch {}

# 4. 初始化默认配置 .env (若不存在)
if (!(Test-Path "$confDir\.env")) {
    if ($uiLang -eq "zh") {
        $defaultEnv = @"
# AnGe-Gravity 全局环境变量配置文件
# 保存路径: ~/.agy/.env

# 网关监听端口 (默认 58900)
MULTIGRAVITY_PORT=58900

# 网关监听主机/IP (默认留空绑定所有 IPv4 网卡，设为 127.0.0.1 仅限本机)
# MULTIGRAVITY_HOST=127.0.0.1

# 🔀 反向代理配置（Nginx / Caddy / Traefik，可选）
# MULTIGRAVITY_PUBLIC_URL=https://agy.example.com
# MULTIGRAVITY_TRUSTED_PROXIES=127.0.0.1/32
# MGY_FORCE_E2EE=0

# 局域网免配对信任模式 (0: 需配对码[默认推荐], 1: 信任私网免配对直连)
# 本机 127.0.0.1 始终免配对，经反向代理流量始终强制验证
MULTIGRAVITY_TRUST_LAN=0
"@
    } elseif ($uiLang -eq "ja") {
        $defaultEnv = @"
# AnGe-Antigravity グローバル環境設定ファイル
# 保存先: ~/.agy/.env

# ゲートウェイの待受ポート (デフォルト: 58900)
MULTIGRAVITY_PORT=58900

# 待受ホスト/IP (空欄で全 IPv4 インターフェースにバインド、127.0.0.1 でローカル限定)
# MULTIGRAVITY_HOST=127.0.0.1

# 🔀 リバースプロキシ設定 (Nginx / Caddy / Traefik, 任意)
# MULTIGRAVITY_PUBLIC_URL=https://agy.example.com
# MULTIGRAVITY_TRUSTED_PROXIES=127.0.0.1/32
# MGY_FORCE_E2EE=0

# LAN アクセスセキュリティ設定 (0: ペアリングコード必須 [推奨], 1: LAN を信頼してペアリング不要)
# ローカル 127.0.0.1 は常にペアリング不要、リバースプロキシ経由は常に認証必須
MULTIGRAVITY_TRUST_LAN=0
"@
    } else {
        $defaultEnv = @"
# AnGe-Antigravity Global Environment Configuration
# Path: ~/.agy/.env

# Gateway listen port (default: 58900)
MULTIGRAVITY_PORT=58900

# Gateway bind host/IP (leave empty to bind all IPv4 interfaces; 127.0.0.1 for local only)
# MULTIGRAVITY_HOST=127.0.0.1

# 🔀 Reverse proxy configuration (Nginx / Caddy / Traefik, optional)
# MULTIGRAVITY_PUBLIC_URL=https://agy.example.com
# MULTIGRAVITY_TRUSTED_PROXIES=127.0.0.1/32
# MGY_FORCE_E2EE=0

# LAN access security policy (0: pairing code required [recommended], 1: trust LAN without pairing)
# Local 127.0.0.1 never requires pairing; reverse-proxied traffic always requires pairing
MULTIGRAVITY_TRUST_LAN=0
"@
    }
    [System.IO.File]::WriteAllText("$confDir\.env", $defaultEnv, [System.Text.Encoding]::UTF8)
    try {
        if ($env:USERNAME) {
            & icacls.exe "$confDir\.env" /inheritance:r /grant:r "$($env:USERNAME):F" "SYSTEM:F" "Administrators:F" | Out-Null
        }
    } catch {}
    Write-Host (Get-Msg `
        "📝 已生成全局默认配置: $confDir\.env" `
        "📝 Created default configuration: $confDir\.env" `
        "📝 デフォルト設定ファイルを作成しました: $confDir\.env") -ForegroundColor Green
}

# 5. 下载预编译 Release 包 (多镜像容灾)
$repo = if ($env:MULTIGRAVITY_REPO) { $env:MULTIGRAVITY_REPO } else { "liandu2024/AnGe-Antigravity" }
$zipName = "multigravity-windows-$pkgArch.zip"

# 自动探测本机系统代理 (Windows Internet Settings) 及常用代理端口 (Clash / Clash Verge Rev / v2rayN / NekoBox / Surge 等)
function Resolve-LocalProxyUrl {
    if ($env:HTTPS_PROXY -or $env:HTTP_PROXY -or $env:ALL_PROXY) {
        return $null
    }

    # 1. 优先读取 Windows 系统代理注册表 (HKCU\...\Internet Settings)
    try {
        $inet = Get-ItemProperty -Path "HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings" -ErrorAction SilentlyContinue
        if ($inet -and $inet.ProxyEnable -eq 1 -and -not [string]::IsNullOrWhiteSpace($inet.ProxyServer)) {
            $raw = $inet.ProxyServer.Trim()
            $candidate = $null
            if ($raw -notlike "*=*") {
                $cleaned = $raw.Trim(";").Trim()
                if ($cleaned -match "^socks://(.+)$") {
                    $candidate = "socks5://$($Matches[1])"
                } elseif ($cleaned -match "^(https?|socks5h?)://") {
                    $candidate = $cleaned
                } else {
                    $candidate = "http://$cleaned"
                }
            } else {
                $httpsVal = $null; $httpVal = $null; $socksVal = $null
                foreach ($part in $raw.Split(";")) {
                    $eqIdx = $part.IndexOf("=")
                    if ($eqIdx -le 0) { continue }
                    $k = $part.Substring(0, $eqIdx).Trim().ToLowerInvariant()
                    $v = $part.Substring($eqIdx + 1).Trim()
                    if ([string]::IsNullOrWhiteSpace($v)) { continue }
                    if ($k -eq "https" -and -not $httpsVal) {
                        $httpsVal = if ($v -match "^(https?|socks5h?)://") { $v } else { "http://$v" }
                    } elseif ($k -eq "http" -and -not $httpVal) {
                        $httpVal = if ($v -match "^(https?|socks5h?)://") { $v } else { "http://$v" }
                    } elseif (($k -eq "socks" -or $k -eq "socks5" -or $k -eq "socks5h") -and -not $socksVal) {
                        if ($v -match "^socks://(.+)$") {
                            $socksVal = "socks5://$($Matches[1])"
                        } elseif ($v -match "^socks5h?://") {
                            $socksVal = $v
                        } elseif ($k -eq "socks5h") {
                            $socksVal = "socks5h://$v"
                        } else {
                            $socksVal = "socks5://$v"
                        }
                    }
                }
                if ($httpsVal) { $candidate = $httpsVal }
                elseif ($httpVal) { $candidate = $httpVal }
                elseif ($socksVal) { $candidate = $socksVal }
            }

            if ($candidate) {
                $parsedUri = $null
                if ([System.Uri]::TryCreate($candidate, [System.UriKind]::Absolute, [ref]$parsedUri) -and -not [string]::IsNullOrWhiteSpace($parsedUri.Host)) {
                    $dialHost = $parsedUri.DnsSafeHost
                    $h = $dialHost.ToLowerInvariant()
                    $isLoopback = ($h -eq "127.0.0.1" -or $h -eq "localhost" -or $h -eq "::1")
                    if (-not $isLoopback) {
                        return $candidate
                    }
                    $probePort = $parsedUri.Port
                    if ($probePort -le 0) {
                        if ($parsedUri.Scheme -like "socks*") { $probePort = 1080 }
                        elseif ($parsedUri.Scheme -eq "https") { $probePort = 443 }
                        else { $probePort = 80 }
                    }
                    try {
                        $tcp = New-Object System.Net.Sockets.TcpClient
                        $async = $tcp.BeginConnect($dialHost, $probePort, $null, $null)
                        if ($async.AsyncWaitHandle.WaitOne(150, $false) -and $tcp.Connected) {
                            $tcp.Close()
                            return $candidate
                        }
                        $tcp.Close()
                    } catch {}
                }
            }
        }
    } catch {}

    # 2. 回退探测常见本地代理端口（HTTP/Mixed 端口优先于可能仅 SOCKS5 的端口）
    foreach ($p in @(7890, 7897, 10809, 10808, 2081, 6152, 1080)) {
        try {
            $tcp = New-Object System.Net.Sockets.TcpClient
            $async = $tcp.BeginConnect("127.0.0.1", $p, $null, $null)
            if ($async.AsyncWaitHandle.WaitOne(150, $false) -and $tcp.Connected) {
                $tcp.Close()
                return "http://127.0.0.1:$p"
            }
            $tcp.Close()
        } catch {}
    }
    return $null
}

function Format-SafeProxyUrl {
    param([string]$Url)
    if (-not $Url) { return $Url }
    return ($Url -replace '(://)[^/\s]+@', '$1***@')
}

$proxyUrl = Resolve-LocalProxyUrl
if ($proxyUrl) {
    $safeProxyUrl = Format-SafeProxyUrl $proxyUrl
    if ($preferMirror) {
        Write-Host (Get-Msg `
            "⚡ 检测到本机代理环境 ($safeProxyUrl)，将优先从加速镜像站直连下载（官方源备用加速）" `
            "⚡ Detected local proxy ($safeProxyUrl); trying mirrors first (official source via proxy as fallback)" `
            "⚡ ローカルプロキシ ($safeProxyUrl) を検出しました。加速ミラー優先でダウンロードします（公式ソースはプロキシ経由で予備利用）") -ForegroundColor Cyan
    } else {
        Write-Host (Get-Msg `
            "⚡ 检测到本机代理环境 ($safeProxyUrl)，将通过本机代理加速访问 GitHub 官方源" `
            "⚡ Detected local proxy ($safeProxyUrl); GitHub official downloads will use it" `
            "⚡ ローカルプロキシ ($safeProxyUrl) を検出しました。GitHub 公式ソースのダウンロードに使用します") -ForegroundColor Cyan
    }
}

if ($preferMirror) {
    $urls = @(
        "https://ghfast.top/https://github.com/$repo/releases/latest/download/$zipName",
        "https://ghproxy.net/https://github.com/$repo/releases/latest/download/$zipName",
        "https://github.com/$repo/releases/latest/download/$zipName"
    )
} else {
    $urls = @(
        "https://github.com/$repo/releases/latest/download/$zipName",
        "https://ghfast.top/https://github.com/$repo/releases/latest/download/$zipName",
        "https://ghproxy.net/https://github.com/$repo/releases/latest/download/$zipName"
    )
}

$tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("mgy-" + [System.Guid]::NewGuid().ToString().Substring(0, 8))
New-Item -ItemType Directory -Path $tempDir -Force | Out-Null
$zipFile = Join-Path $tempDir $zipName
$checksumsFile = Join-Path $tempDir "checksums.txt"
$releaseApiFile = Join-Path $tempDir "release-latest.json"
$officialChecksumsUrl = "https://github.com/$repo/releases/latest/download/checksums.txt"
$officialReleaseApiUrl = "https://api.github.com/repos/$repo/releases/latest"

# HIGH-02: 仅从 GitHub 官方 HTTPS 源获取 SHA-256（优先 checksums.txt，失败回退官方 api.github.com 资产 digest）并执行 Fail-Closed 校验
Write-Host (Get-Msg `
    "🔒 正在从 GitHub 官方源获取 SHA-256 校验清单..." `
    "🔒 Fetching official SHA-256 checksums from GitHub..." `
    "🔒 GitHub 公式ソースから SHA-256 チェックサムを取得しています...") -ForegroundColor Cyan
$expectedZipSha = $null
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    if (Get-Command curl.exe -ErrorAction SilentlyContinue) {
        $csArgs = @("-fsSL", "--connect-timeout", "10", "--max-time", "25", "-o", $checksumsFile, $officialChecksumsUrl)
        if ($proxyUrl) {
            $csArgs = @("--proxy", $proxyUrl) + $csArgs
        }
        & curl.exe @csArgs
        if ($LASTEXITCODE -ne 0) { throw "curl checksums failed" }
    } else {
        $wcCs = New-Object System.Net.WebClient
        if ($proxyUrl -and $proxyUrl -match "^https?://") {
            $wcCs.Proxy = New-Object System.Net.WebProxy($proxyUrl)
        }
        $wcCs.DownloadFile($officialChecksumsUrl, $checksumsFile)
    }
    foreach ($csLine in (Get-Content $checksumsFile -ErrorAction SilentlyContinue)) {
        $trimmed = $csLine.Trim()
        if ($trimmed -match "^([0-9a-fA-F]{64})\s+\*?(\./)?(.+)$") {
            $fname = [System.IO.Path]::GetFileName($Matches[3].Trim())
            if ($fname -ieq $zipName) {
                $expectedZipSha = $Matches[1].ToLowerInvariant()
                break
            }
        }
    }
} catch {}

if (-not $expectedZipSha) {
    # 官方二备：GitHub Releases API 原生返回的 assets[].digest (sha256:...)，无需经过 release-assets.githubusercontent.com
    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
        if (Get-Command curl.exe -ErrorAction SilentlyContinue) {
            $apiArgs = @("-fsSL", "--connect-timeout", "10", "--max-time", "20", "-H", "Accept: application/vnd.github+json", "-H", "User-Agent: Multigravity-Installer/1.0", "-o", $releaseApiFile, $officialReleaseApiUrl)
            if ($proxyUrl) {
                $apiArgs = @("--proxy", $proxyUrl) + $apiArgs
            }
            & curl.exe @apiArgs
            if ($LASTEXITCODE -eq 0 -and (Test-Path $releaseApiFile)) {
                $relJson = Get-Content -Path $releaseApiFile -Raw | ConvertFrom-Json
                foreach ($asset in $relJson.assets) {
                    if ($asset.name -ieq $zipName -and $asset.digest -match "^sha256:([0-9a-fA-F]{64})$") {
                        $expectedZipSha = $Matches[1].ToLowerInvariant()
                        break
                    }
                }
            }
        } else {
            $wcApi = New-Object System.Net.WebClient
            $wcApi.Headers.Add("Accept", "application/vnd.github+json")
            $wcApi.Headers.Add("User-Agent", "Multigravity-Installer/1.0")
            if ($proxyUrl -and $proxyUrl -match "^https?://") {
                $wcApi.Proxy = New-Object System.Net.WebProxy($proxyUrl)
            }
            $relJson = $wcApi.DownloadString($officialReleaseApiUrl) | ConvertFrom-Json
            foreach ($asset in $relJson.assets) {
                if ($asset.name -ieq $zipName -and $asset.digest -match "^sha256:([0-9a-fA-F]{64})$") {
                    $expectedZipSha = $Matches[1].ToLowerInvariant()
                    break
                }
            }
        }
    } catch {}
}

if (-not $expectedZipSha) {
    Remove-Item -Path $tempDir -Recurse -Force -ErrorAction SilentlyContinue
    Write-Host (Get-Msg `
        "❌ 安全校验失败: 无法从 GitHub 官方 HTTPS 源获取 $zipName 的 SHA-256 校验值 ($officialChecksumsUrl)。" `
        "❌ Security check failed: unable to fetch official SHA-256 for $zipName from GitHub ($officialChecksumsUrl)." `
        "❌ セキュリティ検証に失敗しました: GitHub 公式 HTTPS から $zipName の SHA-256 を取得できませんでした ($officialChecksumsUrl)。") -ForegroundColor Red
    Write-Host (Get-Msg `
        "💡 排查建议: 请检查网络与代理设置，确认 github.com / githubusercontent.com 走代理，或尝试开启 TUN / 切换全局模式 / 更换节点后重试。" `
        "💡 Tip: Check your network and proxy settings (ensure github.com and githubusercontent.com are proxied), or try enabling TUN / Global mode or switching nodes before retrying." `
        "💡 ヒント: ネットワークとプロキシ設定（github.com / githubusercontent.com のプロキシ対象化）を確認するか、TUN・グローバルモード切替やノード変更をお試しください。") -ForegroundColor Yellow
    exit 1
}

$downloadSuccess = $false
Write-Host (Get-Msg `
    "📥 正在获取 Multigravity ($pkgArch) 最新发行版..." `
    "📥 Downloading latest Multigravity release ($pkgArch)..." `
    "📥 Multigravity ($pkgArch) の最新リリースをダウンロードしています...") -ForegroundColor Cyan

foreach ($url in $urls) {
    $isOfficial = ($url -like "https://github.com/*")
    if ($isOfficial) {
        if ($proxyUrl) {
            Write-Host (Get-Msg `
                "🔗 尝试从 GitHub 官方源（走本机代理加速）下载: $url" `
                "🔗 Downloading from GitHub official source (via local proxy): $url" `
                "🔗 GitHub 公式ソース（ローカルプロキシ経由）からダウンロード中: $url") -ForegroundColor Gray
        } else {
            Write-Host (Get-Msg `
                "🔗 尝试从 GitHub 官方源下载: $url" `
                "🔗 Downloading from GitHub official source: $url" `
                "🔗 GitHub 公式ソースからダウンロード中: $url") -ForegroundColor Gray
        }
    } else {
        Write-Host (Get-Msg `
            "🔗 尝试从加速镜像站直连下载: $url" `
            "🔗 Downloading from mirror: $url" `
            "🔗 加速ミラーからダウンロード中: $url") -ForegroundColor Gray
    }

    try {
        if (Get-Command curl.exe -ErrorAction SilentlyContinue) {
            $curlArgs = @("-fL", "--connect-timeout", "8", "--speed-limit", "10240", "--speed-time", "10", "-#", "-o", $zipFile, $url)
            if ($isOfficial -and $proxyUrl) {
                $curlArgs = @("--proxy", $proxyUrl) + $curlArgs
            } elseif (-not $isOfficial) {
                $curlArgs = @("--noproxy", "*") + $curlArgs
            }
            & curl.exe @curlArgs
            if ($LASTEXITCODE -ne 0) { throw "curl download failed" }
        } else {
            [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
            $wc = New-Object System.Net.WebClient
            if ($isOfficial -and $proxyUrl -and $proxyUrl -match "^https?://") {
                $wc.Proxy = New-Object System.Net.WebProxy($proxyUrl)
            }
            $wc.DownloadFile($url, $zipFile)
        }
        if (Test-Path $zipFile) {
            $gotSha = (Get-FileHash -Path $zipFile -Algorithm SHA256).Hash.ToLowerInvariant()
            if ($gotSha -eq $expectedZipSha) {
                Write-Host (Get-Msg `
                    "🔒 SHA-256 校验通过 ($($gotSha.Substring(0, 12))...)" `
                    "🔒 SHA-256 verified ($($gotSha.Substring(0, 12))...)" `
                    "🔒 SHA-256 検証に成功しました ($($gotSha.Substring(0, 12))...)") -ForegroundColor Green
                $downloadSuccess = $true
                break
            }
            Write-Host (Get-Msg `
                "⚠️  SHA-256 校验不匹配 (got $gotSha)，已丢弃并切换备用源..." `
                "⚠️  SHA-256 mismatch (got $gotSha); discarding and trying next source..." `
                "⚠️  SHA-256 チェックサムが一致しません (got $gotSha)。破棄して次のソースを試行します...") -ForegroundColor Yellow
            Remove-Item $zipFile -Force -ErrorAction SilentlyContinue
        }
    } catch {
        Write-Host (Get-Msg `
            "⚠️  下载异常或连接超时，正在切换下一个镜像源..." `
            "⚠️  Download failed or timed out; trying fallback source..." `
            "⚠️  ダウンロードに失敗またはタイムアウトしました。予備ソースを試行します...") -ForegroundColor Yellow
        if (Test-Path $zipFile) { Remove-Item $zipFile -Force -ErrorAction SilentlyContinue }
    }
}

$hasManagedService = $false
if (Test-Path "$confDir\windows-user-service.json") {
    $hasManagedService = $true
}
if ($downloadSuccess) {
    Write-Host (Get-Msg `
        "📦 校验通过，正在定向提取 aggy.exe..." `
        "📦 Verified. Extracting aggy.exe..." `
        "📦 検証完了。aggy.exe を展開しています...") -ForegroundColor Green

    # 若已注册本项目后台自启任务，先标记并在运行中时暂停防止升级期间文件占用锁（严格校验归属特征，绝不误触无关同名任务）
    foreach ($tName in @("AgyGateway", "MultigravityGateway")) {
        try {
            $taskXmlRaw = & schtasks.exe /Query /TN $tName /XML 2>$null
            if ($LASTEXITCODE -eq 0 -and $taskXmlRaw) {
                $joinedXml = ($taskXmlRaw -join "`n")
                if ($joinedXml -match "(?i)(AnGe-Gravity|Multigravity|-qr=false|\\\.agy|/\.agy|\\\.multigravity|/\.multigravity)") {
                    $hasManagedService = $true
                    $svcTask = Get-ScheduledTask -TaskName $tName -ErrorAction SilentlyContinue
                    if ($svcTask -and ($svcTask.State -eq "Running")) {
                        Stop-ScheduledTask -TaskName $tName -ErrorAction SilentlyContinue
                        Start-Sleep -Milliseconds 300
                    } else {
                        & schtasks.exe /End /TN $tName *> $null
                    }
                }
            }
        } catch {}
    }

    # 停止旧版本本网关进程以防文件占用锁（绝不终止官方 agy.exe）
    Get-Process -Name aggy, mgy -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 200

    # HIGH-02: 仅定向提取单一网关二进制条目（优先 aggy.exe，兼容 agy.exe / mgy.exe / gateway.exe），防止 Zip-Slip 路径穿越
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [System.IO.Compression.ZipFile]::OpenRead($zipFile)
    try {
        $targetEntry = $archive.Entries | Where-Object { ($_.Name -ieq "aggy.exe") -and $_.FullName -notmatch "\.\." } | Select-Object -First 1
        if (-not $targetEntry) {
            $targetEntry = $archive.Entries | Where-Object { ($_.Name -ieq "agy.exe" -or $_.Name -ieq "mgy.exe" -or $_.Name -ieq "gateway.exe") -and $_.FullName -notmatch "\.\." } | Select-Object -First 1
        }
        if (-not $targetEntry) {
            throw (Get-Msg `
                "归档中未找到合法的 aggy.exe" `
                "Valid aggy.exe not found in archive" `
                "アーカイブ内に有効な aggy.exe が見つかりませんでした")
        }
        $stagedExe = "$installDir\aggy.exe.tmp"
        [System.IO.Compression.ZipFileExtensions]::ExtractToFile($targetEntry, $stagedExe, $true)
        Move-Item -Path $stagedExe -Destination "$installDir\aggy.exe" -Force
    } finally {
        $archive.Dispose()
    }
} else {
    Remove-Item -Path $tempDir -Recurse -Force -ErrorAction SilentlyContinue
    Write-Host (Get-Msg `
        "❌ 未能下载并通过官方 SHA-256 校验获取发行包 ($zipName)。" `
        "❌ Failed to download and verify release package ($zipName)." `
        "❌ リリースパッケージ ($zipName) のダウンロードおよび SHA-256 検証に失敗しました。") -ForegroundColor Red
    Write-Host (Get-Msg `
        "   请检查网络连接或前往官方 Release 下载: https://github.com/$repo/releases/latest" `
        "   Please check your network or download manually from GitHub Releases: https://github.com/$repo/releases/latest" `
        "   ネットワーク接続を確認するか、公式 Releases から手動でダウンロードしてください: https://github.com/$repo/releases/latest") -ForegroundColor Yellow
    exit 1
}

# 6. 新安装只保留主程序。已有 WindowsApps 副本仍需同步，兼容旧终端的 PATH。
$windowsApps = "$env:LOCALAPPDATA\Microsoft\WindowsApps"
foreach ($legacyCopy in @("$installDir\mgy.exe", "$windowsApps\aggy.exe", "$windowsApps\mgy.exe")) {
    if (Test-Path -LiteralPath $legacyCopy -PathType Leaf) {
        try {
            $item = Get-Item -LiteralPath $legacyCopy -Force
            if (-not ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
                Copy-Item -LiteralPath "$installDir\aggy.exe" -Destination $legacyCopy -Force
            }
        } catch {
            Write-Warning (Get-Msg "未能同步旧副本 $legacyCopy，当前主程序在 $installDir" "Could not refresh $legacyCopy. Use $installDir instead." "旧コピー $legacyCopy を更新できませんでした。$installDir を使用してください。")
        }
    }
}

# 若检测到已安装本项目后台服务，通过新二进制自动迁移旧二进制路径（如 agy.exe / mgy.exe / gateway.exe）并重启生效
if ($hasManagedService) {
    try {
        & "$installDir\aggy.exe" service restart *> $null
        if ($LASTEXITCODE -eq 0) {
            Write-Host (Get-Msg `
                "🔄 已自动迁移后台自启服务配置并重启切换至新版 aggy.exe" `
                "🔄 Automatically migrated and restarted background service with new aggy.exe" `
                "🔄 バックグラウンドサービス設定を更新し新しい aggy.exe で再起動しました") -ForegroundColor Green
        } else {
            Write-Host (Get-Msg `
                "⚠️  检测到已提权的后台自启任务，请以管理员身份运行: aggy service restart" `
                "⚠️  Elevated background task detected; run 'aggy service restart' as Administrator to apply the new binary." `
                "⚠️  昇格された自動起動タスクを検出しました。管理者として 'aggy service restart' を実行してください。") -ForegroundColor Yellow
        }
    } catch {
        Write-Host (Get-Msg `
            "⚠️  检测到已有后台服务，请执行 `aggy service restart` 完成新版切换" `
            "⚠️  Existing background service detected; run 'aggy service restart' to finish switching." `
            "⚠️  既存のバックグラウンドサービスがあります。'aggy service restart' を実行してください。") -ForegroundColor Yellow
    }
}

# 7. 让新终端和当前会话都优先使用后台服务的主程序，避免命中旧副本。
try {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $otherDirs = @($userPath -split ";" | Where-Object { $_ -and $_.Trim().TrimEnd('\') -ine $installDir })
    $newPath = (@($installDir) + $otherDirs) -join ";"
    if ($newPath -ne $userPath) {
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    }
} catch {
    Write-Warning (Get-Msg "无法写入用户 PATH，请从 $installDir 运行 aggy" "Could not update user PATH. Run aggy from $installDir." "ユーザー PATH を更新できませんでした。$installDir から aggy を実行してください。")
}

# 刷新当前会话的 PATH
$env:PATH = "$installDir;$env:PATH"

# 8.5 首次安装交互式安全向导：局域网配对策略配置
$envFile = "$confDir\.env"
$lanPrefConfigured = $false
if (Test-Path $envFile) {
    $envContent = Get-Content $envFile -Raw -ErrorAction SilentlyContinue
    if ($envContent -and ($envContent -match "(?m)^MULTIGRAVITY_TRUST_LAN=")) {
        $lanPrefConfigured = $true
    }
}

$isInteractive = [Environment]::UserInteractive -and -not [Console]::IsInputRedirected
if (-not $lanPrefConfigured -or ($env:FORCE_CONFIG -eq "1")) {
    if ($isInteractive) {
        Write-Host ""
        Write-Host "==================================================" -ForegroundColor Cyan
        Write-Host (Get-Msg `
            "⚙️  Multigravity 局域网访问安全偏好配置向导" `
            "⚙️  Multigravity LAN Access Security Setup" `
            "⚙️  Multigravity LAN アクセスセキュリティ設定") -ForegroundColor Cyan
        Write-Host "==================================================" -ForegroundColor Cyan
        Write-Host (Get-Msg `
            "当您在手机、iPad 或同局域网其他电脑访问本网关时，是否需要配对码？" `
            "Require a pairing code when phones, iPads, or other devices on your LAN connect?" `
            "スマートフォン・iPad・同一 LAN 内の他端末から接続する際、ペアリングコードを必須にしますか？")
        Write-Host ""
        Write-Host (Get-Msg `
            "  [1] 🔐 开启局域网配对校验（默认推荐）" `
            "  [1] 🔐 Require LAN pairing code (Recommended)" `
            "  [1] 🔐 LAN ペアリング認証を有効にする（推奨・デフォルト）") -ForegroundColor Green
        Write-Host (Get-Msg `
            "      适合办公网络、公共 Wi-Fi 或有多人/访客环境。" `
            "      Best for office networks, public Wi-Fi, or shared environments." `
            "      オフィス・公衆 Wi-Fi・共有ネットワーク環境に最適です。") -ForegroundColor Gray
        Write-Host (Get-Msg `
            "      新设备首次接入必须输入配对码授权。" `
            "      New devices must authorize with a pairing code on first connection." `
            "      新しいデバイスは初回接続時にペアリングコードでの認可が必要です。") -ForegroundColor Gray
        Write-Host ""
        Write-Host (Get-Msg `
            "  [2] 🚀 信任局域网免配对（极简直连）" `
            "  [2] 🚀 Trust LAN without pairing (Instant access)" `
            "  [2] 🚀 LAN を信頼してペアリング不要にする（ダイレクト接続）") -ForegroundColor Yellow
        Write-Host (Get-Msg `
            "      适合家庭纯净内网、私人可控网络。" `
            "      Best for private, trusted home networks." `
            "      自宅など完全に管理されたプライベートネットワーク向けです。") -ForegroundColor Gray
        Write-Host (Get-Msg `
            "      同局域网设备打开网页即可直接进入桌面工作台，反向代理访问仍强制验证。" `
            "      LAN devices connect directly; reverse-proxy access always requires pairing." `
            "      同一 LAN からは即座に接続できます（リバースプロキシ経由は常に認証必須）。") -ForegroundColor Gray
        Write-Host ""

        $lanChoice = Read-Host (Get-Msg `
            "请选择 [1-2] (默认: 1)" `
            "Select [1-2] (default: 1)" `
            "[1-2] を選択してください (デフォルト: 1)")
        if ($lanChoice -eq "2") {
            $trustVal = "1"
            Write-Host (Get-Msg `
                "✅ 已启用局域网信任免配对直连模式 (MULTIGRAVITY_TRUST_LAN=1)" `
                "✅ Enabled trusted LAN direct mode (MULTIGRAVITY_TRUST_LAN=1)" `
                "✅ 信頼済み LAN ダイレクト接続を有効にしました (MULTIGRAVITY_TRUST_LAN=1)") -ForegroundColor Green
        } else {
            $trustVal = "0"
            Write-Host (Get-Msg `
                "✅ 已保持标准安全配对模式 (MULTIGRAVITY_TRUST_LAN=0)" `
                "✅ Kept standard LAN pairing verification (MULTIGRAVITY_TRUST_LAN=0)" `
                "✅ 標準の LAN ペアリング認証を維持しました (MULTIGRAVITY_TRUST_LAN=0)") -ForegroundColor Green
        }

        # 更新或追加到 .env
        if (Test-Path $envFile) {
            $lines = Get-Content $envFile
            $newLines = @()
            $found = $false
            foreach ($line in $lines) {
                if ($line -match "^MULTIGRAVITY_TRUST_LAN=") {
                    $newLines += "MULTIGRAVITY_TRUST_LAN=$trustVal"
                    $found = $true
                } else {
                    $newLines += $line
                }
            }
            if (-not $found) {
                $newLines += "MULTIGRAVITY_TRUST_LAN=$trustVal"
            }
            [System.IO.File]::WriteAllLines($envFile, $newLines, [System.Text.Encoding]::UTF8)
        } else {
            [System.IO.File]::WriteAllText($envFile, "MULTIGRAVITY_TRUST_LAN=$trustVal`n", [System.Text.Encoding]::UTF8)
        }
        Write-Host (Get-Msg `
            "💡 提示: 之后可随时在 $confDir\.env 中修改 MULTIGRAVITY_TRUST_LAN 的值" `
            "💡 Tip: You can change MULTIGRAVITY_TRUST_LAN anytime in $confDir\.env" `
            "💡 ヒント: MULTIGRAVITY_TRUST_LAN はいつでも $confDir\.env で変更できます") -ForegroundColor Gray
    } else {
        # 非交互环境追加默认值
        if (Test-Path $envFile) {
            $raw = Get-Content $envFile -Raw -ErrorAction SilentlyContinue
            if (-not ($raw -match "(?m)^MULTIGRAVITY_TRUST_LAN=")) {
                [System.IO.File]::AppendAllText($envFile, "`nMULTIGRAVITY_TRUST_LAN=0`n", [System.Text.Encoding]::UTF8)
            }
        }
    }
}

# 9. 验证与打印完成信息
$installedVer = & "$installDir\aggy.exe" version 2>$null
if (!$installedVer) { $installedVer = "AnGe-Gravity (aggy)" }

Write-Host ""
Write-Host "==================================================" -ForegroundColor Cyan
Write-Host (Get-Msg `
    "🎉 安装完成！$installedVer" `
    "🎉 Installation complete! $installedVer" `
    "🎉 インストールが完了しました！ $installedVer") -ForegroundColor Green
Write-Host "==================================================" -ForegroundColor Cyan
Write-Host (Get-Msg `
    "📍 二进制安装位置:   $installDir\aggy.exe" `
    "📍 Binary path:      $installDir\aggy.exe" `
    "📍 バイナリ配置先:   $installDir\aggy.exe")
Write-Host (Get-Msg `
    "📁 全局配置与数据:   $confDir\" `
    "📁 Config & data:    $confDir\" `
    "📁 設定・データ:     $confDir\")
Write-Host (Get-Msg `
    "📄 配置文件路径:     $confDir\.env" `
    "📄 Config file:      $confDir\.env" `
    "📄 設定ファイル:     $confDir\.env")
Write-Host ""
Write-Host (Get-Msg "🚀 常用指令:" "🚀 Common commands:" "🚀 主なコマンド:") -ForegroundColor Yellow
Write-Host (Get-Msg "   • 启动网关主服务:   aggy"                 "   • Start gateway server:     aggy"                 "   • ゲートウェイを起動:       aggy") -ForegroundColor White
Write-Host (Get-Msg "   • 开机后台自动接管: aggy service install" "   • Auto-start on boot:       aggy service install" "   • 自動起動サービス登録:     aggy service install") -ForegroundColor White
Write-Host (Get-Msg "   • 终端打印配对码:   aggy pair"            "   • Show pairing QR code:     aggy pair"            "   • ペアリング QR を表示:     aggy pair") -ForegroundColor White
Write-Host (Get-Msg "   • 配置座舱报表:     aggy cockpit"    "   • Configure Cockpit sync:   aggy cockpit"    "   • Cockpit レポート設定:     aggy cockpit") -ForegroundColor White
Write-Host (Get-Msg "   • 配置私网策略:     aggy lan" "   • Configure private LAN:    aggy lan" "   • プライベートLAN設定:      aggy lan") -ForegroundColor White
Write-Host (Get-Msg "   • 查看已连接设备:   aggy list"       "   • List paired devices:      aggy list"       "   • ペアリング済み端末一覧:   aggy list") -ForegroundColor White
Write-Host (Get-Msg "   • 清空已配对设备:   aggy clear all"  "   • Revoke all devices:       aggy clear all"  "   • 全ペアリング端末を解除:   aggy clear all") -ForegroundColor White
Write-Host (Get-Msg "   • 查看命令帮助:     aggy help"       "   • Show CLI help:            aggy help"       "   • コマンドヘルプを表示:     aggy help") -ForegroundColor White
Write-Host (Get-Msg `
    "   💡 非 C 盘项目: 先在桌面端 Antigravity 打开一次，或在 $confDir\.env 配置 ALLOWED_WORKSPACE_ROOTS=~;D:\Projects" `
    "   💡 Non-C: projects: Open once in desktop Antigravity, or set ALLOWED_WORKSPACE_ROOTS=~;D:\Projects in $confDir\.env" `
    "   💡 C ドライブ以外: デスクトップ版 Antigravity で一度開くか、$confDir\.env に ALLOWED_WORKSPACE_ROOTS=~;D:\Projects を設定") -ForegroundColor Gray
Write-Host ""
Write-Host (Get-Msg "📱 访问与客户端:" "📱 Access & clients:" "📱 アクセス方法:") -ForegroundColor Yellow
Write-Host (Get-Msg "   • Web / PWA:       通过私网地址 http://<本机IP>:58900 或反向代理域名直接访问" "   • Web / PWA:       Open http://<LAN-IP>:58900 or your reverse-proxy URL in browser" "   • Web / PWA:       http://<LAN-IP>:58900 またはリバースプロキシ URL をブラウザで開く") -ForegroundColor White
Write-Host "   • Releases:        https://github.com/$repo/releases/latest" -ForegroundColor White
Write-Host (Get-Msg `
    "   打开 App 扫描终端打印的二维码即可完成配对！" `
    "   Open the app and scan the QR code printed in your terminal to pair!" `
    "   アプリを開き、ターミナルに表示される QR コードを読み取ってペアリングしてください！") -ForegroundColor White
Write-Host "==================================================" -ForegroundColor Cyan

# 清理临时文件
Remove-Item -Path $tempDir -Recurse -Force -ErrorAction SilentlyContinue
