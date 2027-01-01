package main

import (
	"bytes"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
)

// Invoke the real command handlers in a child so flags, environment loading,
// exit codes and interprocess file locks are tested without touching user data.
func TestAccountRecoveryChild(t *testing.T) {
	if os.Getenv("AGGY_TEST_RECOVERY_CHILD") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg != "--" {
			continue
		}
		switch os.Args[i+1] {
		case "reset-password":
			runResetPasswordCmd(os.Args[i+2:])
		case "oidc":
			runOIDCCmd(os.Args[i+2:])
		default:
			t.Fatal("unexpected recovery command")
		}
		return
	}
	t.Fatal("missing command")
}

func recoveryCommand(t *testing.T, dir string, wantSuccess bool, args ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestAccountRecoveryChild$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "AGGY_TEST_RECOVERY_CHILD=1", "AGY_DATA_DIR="+dir,
		"MULTIGRAVITY_ADMIN_TOKEN=", "MULTIGRAVITY_HOST=127.0.0.1")
	output, err := cmd.CombinedOutput()
	if (err == nil) != wantSuccess {
		t.Fatalf("unexpected recovery command result: %v (%s)", err, output)
	}
	return string(output)
}

func closedAccountPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func TestAccountRecoveryUsesLiveGatewayFromFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	if _, _, err := auth.EnsureAdminToken(true); err != nil {
		t.Fatal(err)
	}
	users, sessions, handler, _, adminRaw := newTestV2Auth(t, dir)
	lock, err := lockAccountDataDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	srv := httptest.NewServer(http.HandlerFunc(handler.HandleInternalCLIRoutes))
	defer srv.Close()
	port := strconv.Itoa(srv.Listener.Addr().(*net.TCPAddr).Port)

	member, err := users.CreateUser(auth.CreateUserInput{Username: "alice", Password: "old-test-pass"})
	if err != nil {
		t.Fatal(err)
	}
	_, memberRaw, err := sessions.CreateSession(member.ID, "web", "member", "test", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	recoveryCommand(t, dir, true, "reset-password", "--user", "alice", "--port", port, "--password", "new-test-pass")
	if _, err := users.AuthenticatePassword("alice", "new-test-pass"); err != nil {
		t.Fatalf("live password did not change: %v", err)
	}
	if _, valid := sessions.ValidateToken(memberRaw); valid {
		t.Fatal("member session was not revoked")
	}
	if _, valid := sessions.ValidateToken(adminRaw); !valid {
		t.Fatal("admin session was not preserved")
	}
	enabled, issuer, client := true, "https://issuer.example", "test-client"
	if _, _, err := users.SetOIDCConfig(auth.UpdateOIDCInput{Enabled: &enabled, IssuerURL: &issuer, ClientID: &client}); err != nil {
		t.Fatal(err)
	}
	recoveryCommand(t, dir, true, "oidc", "disable", "--port", port)
	if view := users.OIDCConfigView(); view.Enabled || view.ClientID != client {
		t.Fatal("live OIDC setting was not disabled in place")
	}
}

func TestAccountRecoveryOfflineAndProcessLock(t *testing.T) {
	dir := t.TempDir()
	port := closedAccountPort(t)
	// A clean install has no token file yet. Offline setup should still work.
	recoveryCommand(t, dir, true, "reset-password", "--port", port, "--password", "initial-test-pass")
	path := filepath.Join(dir, auth.UsersStoreFilename)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "admin_token"), []byte("test-token"), 0600); err != nil {
		t.Fatal(err)
	}
	lock, err := lockAccountDataDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"reset-password", "--password", "wrong-port-reset", "--port", port},
		{"oidc", "disable", "--port", port},
	} {
		if output := recoveryCommand(t, dir, false, args...); !strings.Contains(output, "--port") {
			t.Fatal("missing port guidance on lock conflict")
		}
	}
	lock.Close()
	for _, args := range [][]string{
		{"reset-password", "--password", "misdirected", "--port", port, "alice"},
		{"reset-password", "--password", "misdirected", "--port", port, "--user", ""},
		{"oidc", "disable", "--port", port, "extra"},
	} {
		recoveryCommand(t, dir, false, args...)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(original, after) {
		t.Fatalf("failed recovery changed the account store: %v", err)
	}
	users, err := auth.NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.CreateUser(auth.CreateUserInput{Username: "alice", Password: "first-test-pass"}); err != nil {
		t.Fatal(err)
	}
	recoveryCommand(t, dir, true, "reset-password", "--user", "alice", "--port", port, "--password", "offline-test-pass")
	if err := users.ReloadFromDisk(); err != nil {
		t.Fatal(err)
	}
	if _, err := users.AuthenticatePassword("alice", "offline-test-pass"); err != nil {
		t.Fatal(err)
	}
	if _, err := users.AuthenticatePassword("admin", "initial-test-pass"); err != nil {
		t.Fatal("offline member reset changed admin password")
	}
}

func TestAccountRecoveryUncertainResponseNeverFallsBack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGY_DATA_DIR", dir)
	t.Setenv("MULTIGRAVITY_HOST", "127.0.0.1")
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "test-account-recovery")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/timeout":
			time.Sleep(120 * time.Millisecond)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusTemporaryRedirect)
		case "/ok":
			w.Write([]byte(`{"ok":true}`))
		case "/invalid":
			w.Write([]byte("another service"))
		case "/failed":
			w.Write([]byte(`{"ok":false}`))
		default:
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	for _, path := range []string{"/timeout", "/redirect", "/invalid", "/failed", "/error"} {
		_, handled, err := callLocalInternalCLIWithTimeout(port, path, nil, 50*time.Millisecond)
		if !handled || err == nil {
			t.Errorf("%s should stop recovery after uncertain reply: handled=%t err=%v", path, handled, err)
		}
	}
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	_, err := recoverAccount(port, "/ok", nil, func(string) (string, error) {
		t.Fatal("missing token must not write offline while port is live")
		return "", nil
	})
	if err == nil {
		t.Fatal("expected missing token error")
	}
	if _, err := os.Stat(filepath.Join(dir, auth.UsersStoreFilename)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unexpected account store: %v", err)
	}
}

func TestAccountRecoveryIPv6Loopback(t *testing.T) {
	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	t.Setenv("AGY_DATA_DIR", t.TempDir())
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "account-recovery-fixture")
	t.Setenv("MULTIGRAVITY_HOST", "[::1]")
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	_ = srv.Listener.Close()
	srv.Listener = listener
	srv.Start()
	defer srv.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	if _, handled, err := callLocalInternalCLI(port, "/api/v1/internal/cli/oidc-disable", nil); !handled || err != nil {
		t.Fatalf("IPv6 recovery not handled by the running service: %v", err)
	}
}
