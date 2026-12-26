# AnGe-Gravity (aggy) Windows Complete Uninstaller (zh / en / ja)
# Stops running aggy processes, removes aggy.exe, and cleans ~/.agy data
param(
    [switch]$KeepConfig,
    [string]$Lang = ""
)

$ErrorActionPreference = "SilentlyContinue"

# Force UTF-8 console output
try {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    $OutputEncoding = [System.Text.Encoding]::UTF8
} catch {}

# Native i18n (zh / en / ja)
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

Write-Host "==================================================" -ForegroundColor Cyan
Write-Host (Get-Msg `
    "  🗑️  AnGe-Gravity (aggy) - Windows 彻底卸载与清理 " `
    "  🗑️  AnGe-Gravity (aggy) - Windows Uninstaller   " `
    "  🗑️  AnGe-Gravity (aggy) - Windows アンインストール") -ForegroundColor Cyan
Write-Host "==================================================" -ForegroundColor Cyan

# 0. 先停止并移除 Windows 开机自启任务（严格核验当前实际可执行程序归属，绝不凭旧名称或描述误停/误删无关任务）
function Split-FirstWindowsToken([string]$Raw) {
    if ([string]::IsNullOrWhiteSpace($Raw)) {
        return @{ Token = ""; Rest = "" }
    }
    $s = $Raw.TrimStart()
    if ($s.StartsWith('"')) {
        $endIdx = $s.IndexOf('"', 1)
        if ($endIdx -lt 1) {
            return @{ Token = ""; Rest = "" }
        }
        return @{
            Token = $s.Substring(1, $endIdx - 1)
            Rest  = $s.Substring($endIdx + 1).TrimStart()
        }
    }
    $m = [regex]::Match($s, '^(\S+)(\s+.*)?$')
    if (-not $m.Success) {
        return @{ Token = ""; Rest = "" }
    }
    return @{
        Token = $m.Groups[1].Value
        Rest  = ([string]$m.Groups[2].Value).TrimStart()
    }
}

function Resolve-TargetWindowsExecutable([string]$ExeRaw, [string]$ArgsRaw) {
    $exeTrim = ([string]$ExeRaw).Trim().Trim('"')
    $argsTrim = [string]$ArgsRaw
    if ([string]::IsNullOrWhiteSpace($exeTrim) -and (-not [string]::IsNullOrWhiteSpace($argsTrim))) {
        $first = Split-FirstWindowsToken $argsTrim
        $exeTrim = $first.Token
        $argsTrim = $first.Rest
    }
    if ([string]::IsNullOrWhiteSpace($exeTrim)) {
        return @{ Exe = ""; Args = "" }
    }
    $leaf = [System.IO.Path]::GetFileName($exeTrim)
    if ($leaf -ieq "conhost.exe") {
        $h = Split-FirstWindowsToken $argsTrim
        if ($h.Token -ieq "--headless") {
            $b = Split-FirstWindowsToken $h.Rest
            return @{ Exe = $b.Token; Args = $b.Rest }
        }
        return @{ Exe = ""; Args = "" }
    }
    return @{ Exe = $exeTrim; Args = $argsTrim }
}

function Test-GatewayMode([string]$Arguments) {
    return ($Arguments -match '^\s*(run|hub|node)\s+' -and $Arguments -match '(?:^|\s)-qr=(false|0)(?:\s|$)')
}

function Test-OwnedAgyExecutableAndArgs([string]$TargetExe, [string]$TargetArgs, [string]$WorkDir) {
    if (-not [System.IO.Path]::IsPathRooted($TargetExe) -or -not (Test-GatewayMode $TargetArgs)) { return $false }
    $leaf = [System.IO.Path]::GetFileName($TargetExe)
    if ($leaf -match '^(aggy|mgy|antigravity-mobile)(\.exe)?$') { return $true }
    if ($WorkDir -match '[\\/]\.(agy|multigravity)([\\/]|$)') { return $true }
    return ($leaf -match '^(agy|gateway)(\.exe)?$' -and
        "$TargetExe $TargetArgs" -match '[\\/]\.(agy|multigravity)([\\/"]|$)')
}

function Test-OwnedAgyScheduledTask($Task, [string]$Name) {
    if (@($Task).Count -ne 1 -or @($Task.Actions).Count -ne 1 -or $Task.TaskName -ine $Name) { return $false }
    $act = @($Task.Actions)[0]
    $resolved = Resolve-TargetWindowsExecutable ([string]$act.Execute) ([string]$act.Arguments)
    return Test-OwnedAgyExecutableAndArgs $resolved.Exe $resolved.Args ([string]$act.WorkingDirectory)
}

function Test-OwnedAgyRunEntry([string]$Name, [string]$CmdLine) {
    $resolved = Resolve-TargetWindowsExecutable "" $CmdLine
    if (-not (Test-GatewayMode $resolved.Args)) { return $false }
    foreach ($specRel in @(".agy\windows-user-service.json", ".multigravity\windows-user-service.json")) {
        $specFile = Join-Path $HOME $specRel
        if (-not (Test-Path -LiteralPath $specFile)) { continue }
        try {
            $spec = Get-Content -Raw -LiteralPath $specFile -ErrorAction Stop | ConvertFrom-Json -ErrorAction Stop
            if ($spec.name -ine $Name) { return $false }
            $specBin = ([string]$spec.binary_path).Trim().Trim('"')
            if (-not $specBin -or $resolved.Exe.Replace('/', '\') -ine $specBin.Replace('/', '\')) { return $false }
            if ($spec.command_line -and $CmdLine.Trim() -cne ([string]$spec.command_line).Trim()) { return $false }
            return ($spec.managed -eq $true -or (Test-OwnedAgyExecutableAndArgs $resolved.Exe $resolved.Args ([string]$spec.data_dir)))
        } catch { return $false }
    }
    return Test-OwnedAgyExecutableAndArgs $resolved.Exe $resolved.Args ""
}

foreach ($taskName in @("AgyGateway", "MultigravityGateway")) {
    $scheduledTask = Get-ScheduledTask -TaskPath "\" -TaskName $taskName -ErrorAction SilentlyContinue
    if ($scheduledTask) {
        if (-not (Test-OwnedAgyScheduledTask $scheduledTask $taskName)) {
            Write-Host (Get-Msg `
                "⚠️  跳过非 AnGe-Gravity 自有 Windows 计划任务: $taskName" `
                "⚠️  Skipping non-AnGe-Gravity Windows scheduled task: $taskName" `
                "⚠️  AnGe-Gravity 管理外の Windows スケジュールタスクをスキップしました: $taskName") -ForegroundColor Yellow
            continue
        }
        Write-Host (Get-Msg `
            "⏹️  正在停止并移除 Windows 开机自启任务: $taskName" `
            "⏹️  Stopping and removing Windows scheduled task: $taskName" `
            "⏹️  Windows 自動起動タスクを停止・削除しています: $taskName") -ForegroundColor Yellow
        Stop-ScheduledTask -TaskPath "\" -TaskName $taskName -ErrorAction SilentlyContinue
        Start-Sleep -Milliseconds 300
        try {
            Unregister-ScheduledTask -TaskPath "\" -TaskName $taskName -Confirm:$false -ErrorAction Stop
            Write-Host (Get-Msg `
                "✅ 已移除 Windows 自启任务: $taskName" `
                "✅ Removed Windows scheduled task: $taskName" `
                "✅ Windows 自動起動タスクを削除しました: $taskName") -ForegroundColor Green
        } catch {
            & schtasks.exe /Delete /TN $taskName /F 2>$null | Out-Null
            if ($LASTEXITCODE -eq 0) {
                Write-Host (Get-Msg `
                    "✅ 已移除 Windows 自启任务: $taskName" `
                    "✅ Removed Windows scheduled task: $taskName" `
                    "✅ Windows 自動起動タスクを削除しました: $taskName") -ForegroundColor Green
            } else {
                Write-Host (Get-Msg `
                    "⚠️  移除自启任务 $taskName 需要管理员权限，请以管理员身份运行后执行: schtasks /Delete /TN $taskName /F" `
                    "⚠️  Administrator privileges required to remove scheduled task $taskName; run elevated: schtasks /Delete /TN $taskName /F" `
                    "⚠️  タスク $taskName の削除には管理者権限が必要です。管理者で次を実行してください: schtasks /Delete /TN $taskName /F") -ForegroundColor Yellow
            }
        }
    }
}

# 0b. 清理免管理员模式可能注册的 HKCU Run 登录自启项与元数据
$runRegPath = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
$skippedForeignRunEntry = $false
foreach ($taskName in @("AgyGateway", "MultigravityGateway")) {
    try {
        $runItem = Get-ItemProperty -Path $runRegPath -Name $taskName -ErrorAction SilentlyContinue
        if ($runItem) {
            $cmdVal = [string]$runItem.$taskName
            if (-not (Test-OwnedAgyRunEntry $taskName $cmdVal)) {
                $skippedForeignRunEntry = $true
                Write-Host (Get-Msg `
                    "⚠️  跳过非 AnGe-Gravity 自有注册表自启项: $runRegPath\$taskName" `
                    "⚠️  Skipping non-AnGe-Gravity startup registry entry: $runRegPath\$taskName" `
                    "⚠️  AnGe-Gravity 管理外の自動起動レジストリ項目をスキップしました: $runRegPath\$taskName") -ForegroundColor Yellow
                continue
            }
            Remove-ItemProperty -Path $runRegPath -Name $taskName -Force -ErrorAction SilentlyContinue
            Write-Host (Get-Msg `
                "✅ 已移除当前用户登录自启注册表项: $runRegPath\$taskName" `
                "✅ Removed current-user startup registry entry: $runRegPath\$taskName" `
                "✅ ユーザー自動起動レジストリ項目を削除しました: $runRegPath\$taskName") -ForegroundColor Green
        }
    } catch {}
}
if (-not $skippedForeignRunEntry) {
    foreach ($specRel in @(".agy\windows-user-service.json", ".multigravity\windows-user-service.json")) {
        $userSvcSpec = Join-Path $HOME $specRel
        if (Test-Path $userSvcSpec) {
            $rawSpec = Get-Content -Raw -Path $userSvcSpec -ErrorAction SilentlyContinue
            if ($rawSpec -match '(?i)("managed"\s*:\s*true|aggy\.exe|mgy\.exe|-qr=false|\\.agy|\\.multigravity)') {
                Remove-Item $userSvcSpec -Force -ErrorAction SilentlyContinue
            }
        }
    }
}

# 1. 停止运行中的 aggy / mgy 进程（严格核对进程实际 ExecutablePath 指向本产品安装目录，绝不凭进程名误杀无关进程或官方 agy.exe）
$ownedInstallRoots = @(
    (Join-Path $HOME ".local\bin\"),
    (Join-Path $HOME ".agy\"),
    (Join-Path $HOME ".multigravity\")
)
if ($env:LOCALAPPDATA) {
    $ownedInstallRoots += (Join-Path $env:LOCALAPPDATA "Microsoft\WindowsApps\")
}
if ($PSScriptRoot) {
    $repoRootForProc = Split-Path -Parent $PSScriptRoot
    $ownedInstallRoots += (Join-Path $repoRootForProc "bin\")
}
function Test-OwnedAgyProcessPath([string]$ProcPath) {
    if ([string]::IsNullOrWhiteSpace($ProcPath)) { return $false }
    $norm = $ProcPath.Trim().Trim('"').Replace('/', '\')
    foreach ($root in $ownedInstallRoots) {
        if ([string]::IsNullOrWhiteSpace($root)) { continue }
        $normRoot = $root.Replace('/', '\')
        if ($norm -ieq ($normRoot + "aggy.exe") -or $norm -ieq ($normRoot + "mgy.exe")) {
            return $true
        }
    }
    return $false
}
$aggyProc = @(Get-CimInstance Win32_Process -Filter "Name='aggy.exe' OR Name='mgy.exe'" -ErrorAction SilentlyContinue | ForEach-Object {
    $path = [string]$_.ExecutablePath
    $first = Split-FirstWindowsToken ([string]$_.CommandLine)
    if ((Test-OwnedAgyProcessPath $path) -and $first.Token -ieq $path -and $first.Rest -match '^(run|hub|node)(\s|$)') {
        $current = Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue
        if ($current -and $current.Path -ieq $path) { $current }
    }
})
if ($aggyProc.Count -gt 0) {
    Write-Host (Get-Msg `
        "⏹️  正在停止运行中的 aggy 进程..." `
        "⏹️  Stopping running aggy processes..." `
        "⏹️  実行中の aggy プロセスを停止しています...") -ForegroundColor Yellow
    $aggyProc | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 300
}

# 2. 删除 aggy.exe（及历史 mgy.exe）执行文件与系统快捷方式（绝不删除官方 agy.exe）
foreach ($exeName in @("aggy.exe", "mgy.exe")) {
    $winAppBin = Join-Path $env:LOCALAPPDATA "Microsoft\WindowsApps\$exeName"
    if (Test-Path $winAppBin) {
        Remove-Item $winAppBin -Force -ErrorAction SilentlyContinue
        Write-Host (Get-Msg `
            "✅ 已删除 WindowsApps 快捷指令: $winAppBin" `
            "✅ Removed WindowsApps shim: $winAppBin" `
            "✅ WindowsApps ショートカットを削除しました: $winAppBin") -ForegroundColor Green
    }

    $localBinExe = Join-Path $HOME ".local\bin\$exeName"
    if (Test-Path $localBinExe) {
        Remove-Item $localBinExe -Force -ErrorAction SilentlyContinue
        Write-Host (Get-Msg `
            "✅ 已删除 aggy 执行文件: $localBinExe" `
            "✅ Removed aggy binary: $localBinExe" `
            "✅ aggy バイナリを削除しました: $localBinExe") -ForegroundColor Green
    }
}

# 3. 删除 ~/.agy 配置与授权凭据目录
$aggyDataDir = Join-Path $HOME ".agy"
if (Test-Path $aggyDataDir) {
    if (-not $KeepConfig) {
        Remove-Item $aggyDataDir -Recurse -Force -ErrorAction SilentlyContinue
        Write-Host (Get-Msg `
            "✅ 已彻底删除配置与凭据目录: $aggyDataDir" `
            "✅ Removed config & credentials directory: $aggyDataDir" `
            "✅ 設定・認証情報ディレクトリを削除しました: $aggyDataDir") -ForegroundColor Green
    } else {
        Write-Host (Get-Msg `
            "💡 已保留配置与凭据目录: $aggyDataDir (-KeepConfig)" `
            "💡 Keeping config & credentials directory: $aggyDataDir (-KeepConfig)" `
            "💡 設定・認証情報ディレクトリを保持しました: $aggyDataDir (-KeepConfig)") -ForegroundColor Gray
    }
}

Write-Host ("`n" + (Get-Msg `
    "🎉 AnGe-Gravity (aggy) 已彻底从本机移除！" `
    "🎉 AnGe-Gravity (aggy) completely uninstalled!" `
    "🎉 AnGe-Gravity (aggy) のアンインストールが完了しました！")) -ForegroundColor Yellow
Write-Host "==================================================" -ForegroundColor Cyan
