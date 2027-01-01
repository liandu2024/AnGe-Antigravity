package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/service"
	"antigravity-mobile/internal/updater"
)

const (
	updateStarHintCooldown = 30 * 24 * time.Hour
	updateStarRepoURL      = "https://github.com/liandu2024/AnGe-Antigravity"
	cliHintsStateFilename  = "cli_hints.json"
)

var cliHintsMu sync.Mutex

type cliHintsState struct {
	UpdateStarHintAt      time.Time `json:"update_star_hint_at,omitempty"`
	UpdateStarHintVersion string    `json:"update_star_hint_version,omitempty"`
	FirstPairHintAt       time.Time `json:"first_pair_hint_at,omitempty"`
}

// Go's flag parser stops at the first positional argument. Parse the tail
// too, so "update v1.2.0 --check" cannot silently perform an install.
func parseUpdateArgs(fs *flag.FlagSet, args []string, checkOnly *bool, targetVersion *string) error {
	if err := fs.Parse(args); err != nil {
		return err
	}
	var positional string
	if fs.NArg() > 0 {
		positional = strings.TrimSpace(fs.Arg(0))
		if strings.EqualFold(positional, "help") {
			fs.Usage()
			return flag.ErrHelp
		}
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return err
		}
		if fs.NArg() > 0 || positional == "" || strings.HasPrefix(positional, "-") {
			fs.Usage()
			return fmt.Errorf("invalid update arguments")
		}
	}
	var versionSpecified bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "version" {
			versionSpecified = true
		}
	})
	*targetVersion = strings.TrimSpace(*targetVersion)
	if versionSpecified && (*targetVersion == "" || strings.HasPrefix(*targetVersion, "-")) {
		fs.Usage()
		return fmt.Errorf("missing update version")
	}
	if strings.EqualFold(positional, "check") {
		*checkOnly = true
	} else if positional != "" {
		if *targetVersion != "" {
			fs.Usage()
			return fmt.Errorf("multiple update versions")
		}
		*targetVersion = positional
	}
	return nil
}

func runUpdateCmd(args []string) {
	if len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "help", "-h", "--help":
			runUpdateHelp()
			return
		}
	}

	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = runUpdateHelp

	checkOnly := fs.Bool("check", false, i18n.T5(
		"仅检查是否有新版本，不下载替换",
		"僅檢查是否有新版本，不下載替換",
		"Check for a newer version without downloading or replacing",
		"新しいバージョンの有無のみ確認（ダウンロード・置換しない）",
		"İndirme veya değiştirme yapmadan yalnızca yeni sürümü denetle",
	))
	force := fs.Bool("force", false, i18n.T5(
		"即使已是最新版本也强制重新下载安装",
		"即使已是最新版本也強制重新下載安裝",
		"Force re-download and reinstall even if already up to date",
		"最新バージョンでも強制的に再ダウンロードしてインストール",
		"Güncel olsa bile yeniden indirmeye ve kurmaya zorla",
	))
	allowMajor := fs.Bool("allow-major", false, i18n.T5(
		"允许跨大版本升级（例如 1.x -> 2.x 架构变更）",
		"允許跨大版本升級（例如 1.x -> 2.x 架構變更）",
		"Allow upgrading across a major version boundary (e.g. 1.x -> 2.x)",
		"メジャーバージョンを跨ぐアップグレードを許可する（例: 1.x -> 2.x）",
		"Ana sürüm sınırını aşan yükseltmelere izin ver (örn. 1.x -> 2.x)",
	))
	targetVersion := fs.String("version", "", i18n.T5(
		"指定要安装或回滚的版本号 (例如 v1.2.0)",
		"指定要安裝或回復的版本號 (例如 v1.2.0)",
		"Install or roll back to a specific version (e.g. v1.2.0)",
		"インストールまたはロールバックするバージョンを指定（例: v1.2.0）",
		"Belirli bir sürümü kur veya o sürüme geri dön (örn. v1.2.0)",
	))
	port := fs.Int("port", defaultPort(), i18n.T5(
		"用于探测本地网关是否正在运行的端口",
		"用於偵測本機閘道是否正在執行的連接埠",
		"Port used to probe whether the local gateway is running",
		"ローカルゲートウェイの稼働確認に使うポート",
		"Yerel Gateway'in çalışıp çalışmadığını denetlemek için kullanılan port",
	))

	if err := parseUpdateArgs(fs, args, checkOnly, targetVersion); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	resolvedExec, _ := updater.ResolveExecutablePath("")
	homebrewManaged := updater.IsHomebrewManagedPath(resolvedExec)
	wingetManaged := updater.IsWinGetManagedPath(resolvedExec)
	if homebrewManaged && !*checkOnly && !*force {
		fmt.Print(formatHomebrewManagedNotice(resolvedExec))
		return
	}
	if wingetManaged && !*checkOnly && !*force {
		fmt.Print(formatWinGetManagedNotice(resolvedExec))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	res, err := updater.Run(ctx, updater.Options{
		CurrentVersion: Version,
		TargetVersion:  *targetVersion,
		CheckOnly:      *checkOnly,
		Force:          *force,
		AllowMajor:     *allowMajor,
		Out:            os.Stdout,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T5("❌ 更新失败: %v\n", "❌ 更新失敗: %v\n", "❌ Update failed: %v\n", "❌ 更新に失敗しました: %v\n", "❌ Güncelleme başarısız: %v\n"), err)
		if hint := formatUpdateNetworkHint(err, runtime.GOOS, config.DetectLocalProxy()); hint != "" {
			fmt.Fprintln(os.Stderr, hint)
		}
		os.Exit(1)
	}

	if *checkOnly {
		if res.UpToDate {
			fmt.Printf(i18n.T5("✅ 当前已是最新版本: v%s\n", "✅ 目前已是最新版本: v%s\n", "✅ Already up to date: v%s\n", "✅ すでに最新バージョンです: v%s\n", "✅ Zaten en güncel sürümde: v%s\n"), res.CurrentVersion)
		} else {
			fmt.Printf(i18n.T5("🆕 发现新版本: v%s (当前: v%s)\n", "🆕 發現新版本: v%s (目前: v%s)\n", "🆕 New version available: v%s (current: v%s)\n", "🆕 新しいバージョンが利用可能です: v%s（現在: v%s）\n", "🆕 Yeni sürüm mevcut: v%s (mevcut: v%s)\n"), res.LatestVersion, res.CurrentVersion)
			fmt.Println(formatUpdateCheckUpgradeHintForManager(homebrewManaged, wingetManaged))
		}
		return
	}

	if !res.Updated && res.UpToDate {
		fmt.Printf(i18n.T5(
			"✅ 当前已是最新版本: v%s (如需强制覆盖，可执行 `aggy update -force`)\n",
			"✅ 目前已是最新版本: v%s (如需強制覆寫，可執行 `aggy update -force`)\n",
			"✅ Already up to date: v%s (run `aggy update -force` to reinstall)\n",
			"✅ すでに最新バージョンです: v%s（強制再インストールは `aggy update -force`）\n",
			"✅ Zaten en güncel sürümde: v%s (yeniden kurmak için `aggy update -force` çalıştırın)\n",
		), res.CurrentVersion)
		return
	}

	fmt.Printf(i18n.T5(
		"\n✅ AnGe-Gravity (aggy) 已成功更新: v%s -> v%s\n",
		"\n✅ AnGe-Gravity (aggy) 已成功更新: v%s -> v%s\n",
		"\n✅ AnGe-Gravity (aggy) updated: v%s -> v%s\n",
		"\n✅ AnGe-Gravity (aggy) を更新しました: v%s -> v%s\n",
		"\n✅ AnGe-Gravity (aggy) güncellendi: v%s -> v%s\n",
	), res.CurrentVersion, res.LatestVersion)
	fmt.Printf(i18n.T5("📁 可执行文件: %s\n", "📁 執行檔: %s\n", "📁 Binary: %s\n", "📁 実行ファイル: %s\n", "📁 İkili dosya: %s\n"), res.TargetPath)
	if res.ChecksumVerified {
		fmt.Println(i18n.T5(
			"🔒 校验状态:   SHA-256 校验通过 + 二进制自检通过",
			"🔒 驗證狀態:   SHA-256 驗證通過 + 執行檔自我檢查通過",
			"🔒 Verification: SHA-256 verified + binary self-check passed",
			"🔒 検証状態:   SHA-256 検証済み + バイナリ自己診断OK",
			"🔒 Doğrulama:  SHA-256 doğrulandı + ikili dosya testi geçti",
		))
	} else {
		fmt.Println(i18n.T5(
			"🛡️  校验状态:   归档完整 + 二进制自检通过",
			"🛡️  驗證狀態:   封存檔完整 + 執行檔自我檢查通過",
			"🛡️  Verification: Archive intact + binary self-check passed",
			"🛡️  検証状態:   アーカイブ検証済み + バイナリ自己診断OK",
			"🛡️  Doğrulama:  Arşiv sağlam + ikili dosya testi geçti",
		))
	}

	if runningVer, ok := updater.ProbeRunningGatewayVersion(*port); ok {
		svcRestartHint := i18n.T5("请重启网关以使新版本生效", "請重新啟動閘道以套用新版本", "please restart the gateway to apply the new version", "新しいバージョンを有効にするためゲートウェイを再起動してください", "yeni sürümü uygulamak için lütfen Gateway'i yeniden başlatın")
		if service.IsInstalled(ctx) {
			svcRestartHint = i18n.T5("可执行 `aggy service restart` 重启后台服务使新版本生效", "可執行 `aggy service restart` 重新啟動背景服務以套用新版本", "run `aggy service restart` to restart the background service", "`aggy service restart` でバックグラウンドサービスを再起動してください", "arka plan servisini yeniden başlatmak için `aggy service restart` çalıştırın")
		}
		if runningVer != "" {
			fmt.Printf(i18n.T5(
				"💡 提示: 检测到本地网关仍在运行 (v%s, 端口 %d)，%s。\n",
				"💡 提示: 偵測到本機閘道仍在執行 (v%s, 連接埠 %d)，%s。\n",
				"💡 Tip: Local gateway is still running (v%s, port %d); %s.\n",
				"💡 ヒント: ローカルゲートウェイが稼働中です (v%s, ポート %d)。%s。\n",
				"💡 İpucu: Yerel Gateway hâlâ çalışıyor (v%s, port %d); %s.\n",
			), updater.NormalizeVersion(runningVer), *port, svcRestartHint)
		} else {
			fmt.Printf(i18n.T5(
				"💡 提示: 检测到本地网关仍在运行 (端口 %d)，%s。\n",
				"💡 提示: 偵測到本機閘道仍在執行 (連接埠 %d)，%s。\n",
				"💡 Tip: Local gateway is still running (port %d); %s.\n",
				"💡 ヒント: ローカルゲートウェイが稼働中です (ポート %d)。%s。\n",
				"💡 İpucu: Yerel Gateway hâlâ çalışıyor (port %d); %s.\n",
			), *port, svcRestartHint)
		}
	}

	maybePrintUpdateStarHint(
		os.Stdout,
		res,
		updater.RepoFromEnv(),
		isStdoutInteractiveTTY(),
		time.Now(),
		filepath.Join(config.GetDataDir(), cliHintsStateFilename),
		os.Getenv,
	)
}

func isStdoutInteractiveTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func envFlagTruthy(getenv func(string) string, name string) bool {
	if getenv == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isCLIHintEnvDisabled(getenv func(string) string) bool {
	return envFlagTruthy(getenv, "CI") ||
		envFlagTruthy(getenv, "MGY_NO_TIPS") ||
		envFlagTruthy(getenv, "MULTIGRAVITY_NO_TIPS")
}

func formatUpdateCheckUpgradeHint(homebrewManaged bool) string {
	return formatUpdateCheckUpgradeHintForManager(homebrewManaged, false)
}

func formatUpdateCheckUpgradeHintForManager(homebrewManaged, wingetManaged bool) string {
	if homebrewManaged {
		return i18n.T5(
			"🍺 检测到当前 aggy 由 Homebrew 管理，请执行 `brew upgrade aggy` 升级。",
			"🍺 偵測到目前 aggy 由 Homebrew 管理，請執行 `brew upgrade aggy` 升級。",
			"🍺 Detected Homebrew-managed aggy — run `brew upgrade aggy` to upgrade.",
			"🍺 Homebrew 管理の aggy を検出しました。`brew upgrade aggy` でアップグレードしてください。",
			"🍺 Homebrew tarafından yönetilen aggy algılandı — yükseltmek için `brew upgrade aggy` çalıştırın.",
		)
	}
	if wingetManaged {
		return i18n.T5(
			"📦 检测到当前 aggy 由 WinGet 管理，请执行 `winget upgrade AnGe.Antigravity` 升级。",
			"📦 偵測到目前 aggy 由 WinGet 管理，請執行 `winget upgrade AnGe.Antigravity` 升級。",
			"📦 Detected WinGet-managed aggy — run `winget upgrade AnGe.Antigravity` to upgrade.",
			"📦 WinGet 管理の aggy を検出しました。`winget upgrade AnGe.Antigravity` でアップグレードしてください。",
			"📦 WinGet tarafından yönetilen aggy algılandı — yükseltmek için `winget upgrade AnGe.Antigravity` çalıştırın.",
		)
	}
	return i18n.T5(
		"💡 执行 `aggy update` 即可一键升级。",
		"💡 執行 `aggy update` 即可一鍵升級。",
		"💡 Run `aggy update` to upgrade.",
		"💡 `aggy update` を実行してアップグレードできます。",
		"💡 Yükseltmek için `aggy update` çalıştırın.",
	)
}

func formatHomebrewManagedNotice(targetPath string) string {
	return fmt.Sprintf(i18n.T5(
		"🍺 检测到当前 aggy 由 Homebrew 管理：\n   %s\n\n请使用 Homebrew 升级以避免破坏 Cellar 状态：\n   brew upgrade aggy\n\n提示：仅检查最新版本可执行 `aggy update -check`；如确需强行覆盖当前二进制可执行 `aggy update -force`。\n",
		"🍺 偵測到目前 aggy 由 Homebrew 管理：\n   %s\n\n請使用 Homebrew 升級以避免破壞 Cellar 狀態：\n   brew upgrade aggy\n\n提示：僅檢查最新版本可執行 `aggy update -check`；如確需強行覆寫目前執行檔可執行 `aggy update -force`。\n",
		"🍺 Detected Homebrew-managed aggy installation:\n   %s\n\nPlease upgrade via Homebrew to keep your Cellar consistent:\n   brew upgrade aggy\n\nTip: Run `aggy update -check` to check for updates, or `aggy update -force` to overwrite anyway.\n",
		"🍺 Homebrew で管理されている aggy を検出しました：\n   %s\n\nCellar の整合性を保つため、Homebrew でアップグレードしてください：\n   brew upgrade aggy\n\nヒント：更新確認のみは `aggy update -check`、強制上書きは `aggy update -force` を使用してください。\n",
		"🍺 Homebrew tarafından yönetilen aggy kurulumu algılandı:\n   %s\n\nCellar tutarlılığını korumak için lütfen Homebrew ile yükseltin:\n   brew upgrade aggy\n\nİpucu: Güncellemeleri denetlemek için `aggy update -check`, yine de üzerine yazmak için `aggy update -force` çalıştırın.\n",
	), targetPath)
}

func formatWinGetManagedNotice(targetPath string) string {
	return fmt.Sprintf(i18n.T5(
		"📦 检测到当前 aggy 由 WinGet 管理：\n   %s\n\n请使用 WinGet 升级以避免破坏包管理状态：\n   winget upgrade AnGe.Antigravity\n\n提示：仅检查最新版本可执行 `aggy update -check`；如确需强行覆盖当前二进制可执行 `aggy update -force`。\n",
		"📦 偵測到目前 aggy 由 WinGet 管理：\n   %s\n\n請使用 WinGet 升級以避免破壞套件管理狀態：\n   winget upgrade AnGe.Antigravity\n\n提示：僅檢查最新版本可執行 `aggy update -check`；如確需強行覆寫目前執行檔可執行 `aggy update -force`。\n",
		"📦 Detected WinGet-managed aggy installation:\n   %s\n\nPlease upgrade via WinGet to keep package state consistent:\n   winget upgrade AnGe.Antigravity\n\nTip: Run `aggy update -check` to check for updates, or `aggy update -force` to overwrite anyway.\n",
		"📦 WinGet で管理されている aggy を検出しました：\n   %s\n\nパッケージ管理の整合性を保つため、WinGet でアップグレードしてください：\n   winget upgrade AnGe.Antigravity\n\nヒント：更新確認のみは `aggy update -check`、強制上書きは `aggy update -force` を使用してください。\n",
		"📦 WinGet tarafından yönetilen aggy kurulumu algılandı:\n   %s\n\nPaket durumunu tutarlı tutmak için lütfen WinGet ile yükseltin:\n   winget upgrade AnGe.Antigravity\n\nİpucu: Güncellemeleri denetlemek için `aggy update -check`, yine de üzerine yazmak için `aggy update -force` çalıştırın.\n",
	), targetPath)
}

func formatUpdateNetworkHint(err error, goos string, proxyURL *url.URL) string {
	if !updater.IsNetworkError(err) {
		return ""
	}
	if proxyURL != nil && strings.TrimSpace(proxyURL.Host) != "" {
		scheme := strings.TrimSpace(proxyURL.Scheme)
		if scheme == "" {
			scheme = "http"
		}
		// Omit any embedded credentials before printing to stderr.
		proxyDisplay := scheme + "://" + proxyURL.Host
		return fmt.Sprintf(i18n.T5(
			"💡 排查建议: 请检查网络与代理设置（当前已检测到代理 %s）；若处于规则模式，请确认 github.com / githubusercontent.com 走代理，或尝试开启 TUN、切换全局模式 / 更换节点后重试。",
			"💡 排查建議: 請檢查網路與代理設定（目前已偵測到代理 %s）；若處於規則模式，請確認 github.com / githubusercontent.com 走代理，或嘗試開啟 TUN、切換全域模式 / 更換節點後重試。",
			"💡 Tip: Check your network and proxy settings (detected %s). If using rule mode, ensure github.com and githubusercontent.com are proxied, or try enabling TUN / Global mode or switching nodes before retrying.",
			"💡 ヒント: ネットワークとプロキシ設定を確認してください（検出済み: %s）。ルールモードの場合は github.com / githubusercontent.com をプロキシ対象にするか、TUN・グローバルモードへの切替またはノード変更をお試しください。",
			"💡 İpucu: Ağ ve proxy ayarlarınızı kontrol edin (algılanan: %s). Kural modundaysanız github.com ve githubusercontent.com adreslerinin proxy'den geçtiğinden emin olun veya TUN / Global modu açıp tekrar deneyin.",
		), proxyDisplay)
	}

	envExample := "HTTPS_PROXY=http://127.0.0.1:7890 aggy update"
	if strings.EqualFold(strings.TrimSpace(goos), "windows") {
		envExample = `$env:HTTPS_PROXY="http://127.0.0.1:7890"; aggy update`
	}
	return fmt.Sprintf(i18n.T5(
		"💡 排查建议: 请检查网络连接与代理设置（未检测到本地代理），可开启代理 / TUN 或全局模式，也可手动指定 HTTPS_PROXY（如 %s）后重试。",
		"💡 排查建議: 請檢查網路連線與代理設定（未偵測到本機代理），可開啟代理 / TUN 或全域模式，也可手動指定 HTTPS_PROXY（如 %s）後重試。",
		"💡 Tip: Check your network connection and proxy settings (no local proxy detected). Try enabling a proxy, TUN, or Global mode, or set HTTPS_PROXY (e.g. %s) and retry.",
		"💡 ヒント: ネットワーク接続とプロキシ設定を確認してください（ローカルプロキシ未検出）。プロキシ・TUN・グローバルモードを有効にするか、HTTPS_PROXY（例: %s）を指定して再試行してください。",
		"💡 İpucu: Ağ bağlantınızı ve proxy ayarlarınızı kontrol edin (yerel proxy algılanmadı). Proxy, TUN veya Global modu açın ya da HTTPS_PROXY (örn. %s) ayarlayıp tekrar deneyin.",
	), envExample)
}

func formatUpdateStarHint() string {
	return "\n" + i18n.T5(
		"⭐ 觉得 AnGe-Gravity 好用？欢迎点个 Star 支持开源项目：\n   "+updateStarRepoURL+"\n",
		"⭐ 覺得 AnGe-Gravity 好用？歡迎點個 Star 支持開源專案：\n   "+updateStarRepoURL+"\n",
		"⭐ Finding AnGe-Gravity useful? A GitHub star helps support this MIT project:\n   "+updateStarRepoURL+"\n",
		"⭐ AnGe-Gravity が役立っていますか？GitHub のスターが開発の励みになります：\n   "+updateStarRepoURL+"\n",
		"⭐ AnGe-Gravity işinize yarıyor mu? GitHub yıldızı bu MIT projesini destekler:\n   "+updateStarRepoURL+"\n",
	)
}

func formatFirstPairCommunityHint() string {
	return "\n" + i18n.T5(
		"⭐ 首次配对成功！项目开源仓库：\n   "+updateStarRepoURL+"\n",
		"⭐ 首次配對成功！專案開源倉庫：\n   "+updateStarRepoURL+"\n",
		"⭐ First device paired! Source repository:\n   "+updateStarRepoURL+"\n",
		"⭐ 初回ペアリング完了！リポジトリ：\n   "+updateStarRepoURL+"\n",
		"⭐ İlk cihaz eşleştirildi! Kaynak deposu:\n   "+updateStarRepoURL+"\n",
	)
}

func loadCLIHintsState(path string) cliHintsState {
	if strings.TrimSpace(path) == "" {
		return cliHintsState{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cliHintsState{}
	}
	var st cliHintsState
	if err := json.Unmarshal(data, &st); err != nil {
		return cliHintsState{}
	}
	return st
}

func saveCLIHintsState(path string, st cliHintsState) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".cli_hints.*.tmp")
	if err != nil {
		return os.WriteFile(path, data, 0600)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return os.WriteFile(path, data, 0600)
	}
	cleanup = false
	return nil
}

func maybePrintUpdateStarHint(
	out io.Writer,
	res *updater.Result,
	repo string,
	isTTY bool,
	now time.Time,
	statePath string,
	getenv func(string) string,
) bool {
	if out == nil || res == nil || !res.Updated {
		return false
	}
	if updater.CompareVersions(res.LatestVersion, res.CurrentVersion) <= 0 {
		return false
	}
	if strings.TrimSpace(repo) != updater.DefaultRepo {
		return false
	}
	if !isTTY || isCLIHintEnvDisabled(getenv) {
		return false
	}

	cliHintsMu.Lock()
	defer cliHintsMu.Unlock()

	st := loadCLIHintsState(statePath)
	if !st.UpdateStarHintAt.IsZero() && now.Sub(st.UpdateStarHintAt) < updateStarHintCooldown {
		return false
	}

	if _, err := io.WriteString(out, formatUpdateStarHint()); err != nil {
		return false
	}

	st.UpdateStarHintAt = now.UTC()
	st.UpdateStarHintVersion = updater.NormalizeVersion(res.LatestVersion)
	_ = saveCLIHintsState(statePath, st)
	return true
}

func maybePrintFirstPairCommunityHint(
	out io.Writer,
	repo string,
	isTTY bool,
	now time.Time,
	statePath string,
	getenv func(string) string,
) bool {
	if out == nil {
		return false
	}
	if strings.TrimSpace(repo) != updater.DefaultRepo {
		return false
	}
	if !isTTY || isCLIHintEnvDisabled(getenv) {
		return false
	}

	cliHintsMu.Lock()
	defer cliHintsMu.Unlock()

	st := loadCLIHintsState(statePath)
	if !st.FirstPairHintAt.IsZero() {
		return false
	}

	if _, err := io.WriteString(out, formatFirstPairCommunityHint()); err != nil {
		return false
	}

	st.FirstPairHintAt = now.UTC()
	_ = saveCLIHintsState(statePath, st)
	return true
}

func runUpdateHelp() {
	fmt.Printf(i18n.T5(`AnGe-Gravity (aggy) %s - 检查并一键更新网关二进制

用法:
  aggy update [参数]

常用示例:
  aggy update                  检查并自动升级到最新正式版
  aggy update -check           仅检查是否有新版本，不执行下载替换
  aggy update -force           强制重新下载并覆盖当前版本
  aggy update -version v1.2.0  安装或回滚到指定版本

参数说明:
  -check              仅检查更新
  -force              强制重新安装
  -version <版本号>   指定目标版本 (如 v1.2.0 或 1.2.0)
  -port <端口号>      探测本机运行中网关的端口 (默认: %d)

环境变量:
  MULTIGRAVITY_REPO            自定义 GitHub 仓库 (默认: %s)
  MULTIGRAVITY_UPDATE_CHECK    设为 0/false 可关闭启动时的静默版本检查
`, `AnGe-Gravity (aggy) %s - 檢查並一鍵更新閘道執行檔

用法:
  aggy update [參數]

常用範例:
  aggy update                  檢查並自動升級至最新正式版
  aggy update -check           僅檢查是否有新版本，不執行下載替換
  aggy update -force           強制重新下載並覆寫目前版本
  aggy update -version v1.2.0  安裝或回復至指定版本

參數說明:
  -check              僅檢查更新
  -force              強制重新安裝
  -version <版本號>   指定目標版本 (如 v1.2.0 或 1.2.0)
  -port <連接埠>      偵測本機執行中閘道的連接埠 (預設: %d)

環境變數:
  MULTIGRAVITY_REPO            自訂 GitHub 存放庫 (預設: %s)
  MULTIGRAVITY_UPDATE_CHECK    設為 0/false 可關閉啟動時的靜默版本檢查
`, `AnGe-Gravity (aggy) %s - Check and update the gateway binary

Usage:
  aggy update [flags]

Examples:
  aggy update                  Check and upgrade to the latest release
  aggy update -check           Check for updates without installing
  aggy update -force           Force re-download and reinstall
  aggy update -version v1.2.0  Install or roll back to a specific version

Flags:
  -check              Check for updates only
  -force              Force reinstall
  -version <ver>      Target version (e.g. v1.2.0 or 1.2.0)
  -port <port>        Local gateway port to probe (default: %d)

Environment:
  MULTIGRAVITY_REPO            Custom GitHub repository (default: %s)
  MULTIGRAVITY_UPDATE_CHECK    Set to 0/false to disable startup update checks
`, `AnGe-Gravity (aggy) %s - ゲートウェイバイナリの確認と更新

使い方:
  aggy update [オプション]

使用例:
  aggy update                  最新リリースを確認して自動アップグレード
  aggy update -check           更新の有無のみ確認（インストールしない）
  aggy update -force           強制的に再ダウンロードして上書き
  aggy update -version v1.2.0  指定バージョンへ更新またはロールバック

オプション:
  -check              更新確認のみ
  -force              強制再インストール
  -version <ver>      対象バージョン (例: v1.2.0 または 1.2.0)
  -port <port>        ローカルゲートウェイ確認ポート (既定: %d)

環境変数:
  MULTIGRAVITY_REPO            カスタム GitHub リポジトリ (既定: %s)
  MULTIGRAVITY_UPDATE_CHECK    0/false で起動時の更新チェックを無効化
`, `AnGe-Gravity (aggy) %s - Gateway ikili dosyasını denetle ve güncelle

Kullanım:
  aggy update [bayraklar]

Örnekler:
  aggy update                  En son sürümü denetle ve yükselt
  aggy update -check           Kurmadan yalnızca güncellemeleri denetle
  aggy update -force           Yeniden indirmeye ve kurmaya zorla
  aggy update -version v1.2.0  Belirli bir sürümü kur veya o sürüme geri dön

Bayraklar:
  -check              Yalnızca güncellemeleri denetle
  -force              Yeniden kurmaya zorla
  -version <sürüm>    Hedef sürüm (örn. v1.2.0 veya 1.2.0)
  -port <port>        Denetlenecek yerel Gateway portu (varsayılan: %d)

Ortam Değişkenleri:
  MULTIGRAVITY_REPO            Özel GitHub deposu (varsayılan: %s)
  MULTIGRAVITY_UPDATE_CHECK    Başlangıç güncelleme denetimini kapatmak için 0/false yapın
`), Version, defaultPort(), updater.DefaultRepo)
}
