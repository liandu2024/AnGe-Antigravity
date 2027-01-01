package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

func runRetiredLegacyAuthCmd(cmd string) {
	fmt.Fprint(os.Stderr, i18n.Sprintf5(
		"⚠️  命令 `aggy %s` 已在 v2.0.0 下线。\n\n"+
			"AnGe-Gravity v2.0.0 已全面升级为「多用户账号 + OIDC 单点登录」模式，旧扫码配对与局域网免密放行已移除：\n"+
			"  1. 浏览器访问网关地址（如 http://127.0.0.1:%d）直接设置或登录 admin 账号\n"+
			"  2. 在「设置 → 用户与权限 / OIDC 登录」中管理成员账号、平台/项目权限与 OIDC\n"+
			"  3. 忘记密码请使用：aggy reset-password [--user <用户名>]\n"+
			"  4. 应急关闭 OIDC 请使用：aggy oidc disable\n",
		"⚠️  指令 `aggy %s` 已在 v2.0.0 下線。\n\n"+
			"AnGe-Gravity v2.0.0 已全面升級為「多使用者帳號 + OIDC 單一登入」模式，舊掃碼配對與區域網路免密放行已移除：\n"+
			"  1. 瀏覽器開啟閘道網址（如 http://127.0.0.1:%d）直接設定或登入 admin 帳號\n"+
			"  2. 在「設定 → 使用者與權限 / OIDC 登入」管理成員帳號與 OIDC\n"+
			"  3. 忘記密碼請使用：aggy reset-password [--user <使用者名稱>]\n"+
			"  4. 緊急關閉 OIDC 請使用：aggy oidc disable\n",
		"⚠️  `aggy %s` was retired in v2.0.0.\n\n"+
			"AnGe-Gravity v2.0.0 uses multi-user accounts and OIDC (legacy QR pairing and TrustLAN were removed):\n"+
			"  1. Open your gateway URL (e.g. http://127.0.0.1:%d) to initialize or sign in as admin\n"+
			"  2. Manage users, permissions, and OIDC under Settings -> Users & Permissions / OIDC\n"+
			"  3. Password recovery: aggy reset-password [--user <username>]\n"+
			"  4. Emergency OIDC disable: aggy oidc disable\n",
		"⚠️  コマンド `aggy %s` は v2.0.0 で廃止されました。\n\n"+
			"AnGe-Gravity v2.0.0 はマルチユーザー認証 + OIDC へ移行しました：\n"+
			"  1. ブラウザでゲートウェイ（例: http://127.0.0.1:%d）を開き admin でログインしてください\n"+
			"  2. ユーザー管理・OIDC 設定は設定画面から行います\n"+
			"  3. パスワード再設定: aggy reset-password [--user <username>]\n"+
			"  4. OIDC 緊急無効化: aggy oidc disable\n",
		"⚠️  `aggy %s` komutu v2.0.0 ile kaldırıldı.\n\n"+
			"AnGe-Gravity v2.0.0 çoklu kullanıcı ve OIDC oturumuna geçti:\n"+
			"  1. Tarayıcıda ağ geçidini açın (örn. http://127.0.0.1:%d) ve admin ile giriş yapın\n"+
			"  2. Kullanıcı ve OIDC ayarlarını Yönetim Panelinden yönetin\n"+
			"  3. Parola sıfırlama: aggy reset-password [--user <kullanıcı>]\n"+
			"  4. OIDC acil kapatma: aggy oidc disable\n",
		cmd, defaultPort(),
	))
	os.Exit(2)
}

func runResetPasswordCmd(args []string) {
	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	username := fs.String("user", "admin", "要重置密码的用户名（默认 admin）")
	passwordFlag := fs.String("password", "", "新密码（可选；留空则交互式输入，至少 8 位）")
	port := fs.Int("port", defaultPort(), "本地运行中网关的端口（用于即时踢出旧会话）")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	targetUser := strings.TrimSpace(*username)
	if targetUser == "" || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "❌ 用法: aggy reset-password [--user <用户名>] [--port <端口>] [--password <新密码>]")
		os.Exit(1)
	}
	newPwd := *passwordFlag
	if newPwd == "" {
		reader := bufio.NewReader(os.Stdin)
		fmt.Print(i18n.Sprintf5(
			"请输入账号 %q 的新密码（至少 8 位）: ",
			"請輸入帳號 %q 的新密碼（至少 8 位）: ",
			"Enter new password for %q (min 8 chars): ",
			"ユーザー %q の新しいパスワード（8文字以上）を入力してください: ",
			"%q için yeni parola girin (en az 8 karakter): ",
			targetUser,
		))
		line1, _ := reader.ReadString('\n')
		newPwd = strings.TrimRight(line1, "\r\n")
		if utf8.RuneCountInString(newPwd) < 8 {
			fmt.Fprintln(os.Stderr, "❌ 密码长度至少需要 8 位")
			os.Exit(1)
		}
		fmt.Print(i18n.T5("请再次输入新密码确认: ", "請再次輸入新密碼確認: ", "Confirm new password: ", "確認のためもう一度入力してください: ", "Yeni parolayı onaylayın: "))
		line2, _ := reader.ReadString('\n')
		confirmPwd := strings.TrimRight(line2, "\r\n")
		if newPwd != confirmPwd {
			fmt.Fprintln(os.Stderr, "❌ 两次输入的密码不一致")
			os.Exit(1)
		}
	} else if utf8.RuneCountInString(newPwd) < 8 {
		fmt.Fprintln(os.Stderr, "❌ 密码长度至少需要 8 位")
		os.Exit(1)
	}

	msg, err := recoverAccount(*port, "/api/v1/internal/cli/reset-password", map[string]string{
		"username":     targetUser,
		"new_password": newPwd,
	}, func(dir string) (string, error) {
		return resetOfflinePassword(dir, targetUser, newPwd)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ 密码恢复未完成: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ %s\n", msg)
}

func resetOfflinePassword(dataDir, targetUser, newPwd string) (string, error) {
	users, err := auth.NewUsersStore(dataDir)
	if err != nil {
		return "", fmt.Errorf("无法加载用户存储: %w", err)
	}
	sessions, err := auth.NewSessionStore(dataDir)
	if err != nil {
		return "", fmt.Errorf("无法加载会话存储: %w", err)
	}
	defer sessions.Close()

	var u *auth.UserRecord
	if strings.EqualFold(targetUser, auth.BuiltInAdminUsername) && !users.IsInitialized() {
		u, err = users.InitAdmin(newPwd, newPwd)
	} else {
		user, found := users.GetUserByUsername(targetUser)
		if !found {
			return "", auth.ErrUserNotFound
		}
		u, err = users.ResetUserPasswordByID(user.ID, newPwd)
	}
	if err != nil {
		return "", err
	}
	revoked, err := sessions.RevokeUserSessions(u.ID, "")
	if err != nil {
		return "", fmt.Errorf("密码已更新，但未能清除旧会话。请检查数据目录并重试: %w", err)
	}
	return fmt.Sprintf("已离线重置账号 %q 的密码（清除 %d 个旧会话）。请启动网关后使用新密码登录。", targetUser, revoked), nil
}

func runOIDCCmd(args []string) {
	if len(args) == 0 || strings.EqualFold(strings.TrimSpace(args[0]), "help") || args[0] == "-h" || args[0] == "--help" {
		fmt.Println("用法:")
		fmt.Println("  aggy oidc disable [--port <port>]    紧急关闭 OIDC 登录（不清空已保存配置）")
		return
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	if sub != "disable" {
		fmt.Fprintf(os.Stderr, "❌ 未知 oidc 子命令: %s（支持: disable）\n", args[0])
		os.Exit(1)
	}
	fs := flag.NewFlagSet("oidc disable", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	port := fs.Int("port", defaultPort(), "本地运行中网关的端口")
	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "❌ 用法: aggy oidc disable [--port <端口>]")
		os.Exit(1)
	}
	msg, err := recoverAccount(*port, "/api/v1/internal/cli/oidc-disable", map[string]any{}, func(dir string) (string, error) {
		users, err := auth.NewUsersStore(dir)
		if err != nil {
			return "", fmt.Errorf("无法加载用户存储: %w", err)
		}
		if err := users.DisableOIDC(); err != nil {
			return "", err
		}
		return "已离线关闭 OIDC 登录（保留既有配置，管理员仍可使用本地密码登录）。", nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ 关闭 OIDC 失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ %s\n", msg)
}

func recoverAccount(port int, endpoint string, payload any, offline func(string) (string, error)) (string, error) {
	if msg, handled, err := callLocalInternalCLI(port, endpoint, payload); handled {
		return msg, err
	}
	// A refused connection could also indicate a different port or bind address.
	// The lock excludes both a running gateway and concurrent offline writers.
	dir := config.GetDataDir()
	lock, err := lockAccountDataDir(dir)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	return offline(dir)
}

func callLocalInternalCLI(port int, endpoint string, payload any) (string, bool, error) {
	return callLocalInternalCLIWithTimeout(port, endpoint, payload, 4*time.Second)
}

// Only a refused connection allows offline recovery. A timeout or a malformed
// response can follow an already completed mutation and must never be retried on disk.
func callLocalInternalCLIWithTimeout(port int, endpoint string, payload any, timeout time.Duration) (msg string, handled bool, err error) {
	if port < 1 || port > 65535 {
		return "", true, errors.New("请检查 --port，端口范围为 1 到 65535")
	}
	addr := net.JoinHostPort(strings.Trim(localControlHost(), "[]"), strconv.Itoa(port))
	connectionError := func(err error) (string, bool, error) {
		if errors.Is(err, accountConnRefused) {
			return "", false, nil
		}
		return "", true, fmt.Errorf("无法确认网关操作结果，请检查服务状态和 --port %d: %w", port, err)
	}
	token := loadAdminTokenForCLI()
	if token == "" {
		// A never-started gateway has no token file. Probe without sending a password.
		conn, err := net.DialTimeout("tcp", addr, timeout)
		if err != nil {
			return connectionError(err)
		}
		conn.Close()
		return "", true, errors.New("本地端口正在监听，但无法读取运维令牌，请检查数据目录和 --port")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", true, err
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", true, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return connectionError(err)
	}
	defer resp.Body.Close()
	var result struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	if err != nil || json.Unmarshal(body, &result) != nil {
		return "", true, fmt.Errorf("本地网关响应无效 (HTTP %d)，请检查 --port %d 和操作结果", resp.StatusCode, port)
	}
	if resp.StatusCode != http.StatusOK || !result.OK {
		return "", true, fmt.Errorf("网关未确认操作 (HTTP %d): %s", resp.StatusCode, result.Error)
	}
	if msg := strings.TrimSpace(result.Message); msg != "" {
		return msg, true, nil
	}
	return "操作已完成（已通知运行中的网关实时生效）", true, nil
}
