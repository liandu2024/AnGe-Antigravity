package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/config"
)

func getReview23AdminConfig(ac *AdminConsole, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	ac.HandleHTTP(rec, req)
	return rec
}

func TestReview23R3_B4C_A01_RuntimeEnvFallbackPreservedOnOmittedPatchAndExplicitClearWorks(t *testing.T) {
	ac, cookie, dir := setupInitializedReview23Admin(t)
	t.Chdir(dir)

	envPath := filepath.Join(dir, ".env")
	pub := "https://env.example.org"
	ddns := "env.example.org"
	if err := os.WriteFile(envPath, []byte("MULTIGRAVITY_PUBLIC_URL="+pub+"\nDDNS_HOST="+ddns+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTIGRAVITY_PUBLIC_URL", pub)
	t.Setenv("DDNS_HOST", ddns)
	ac.SetDetectedNetwork("192.168.10.10", ddns, pub)
	ac.envUpdater = config.UpdateEnvVariables

	// 1. Omitted public_url / ddns_host when patching qr_compat_mode MUST preserve runtime & .env values.
	r1 := postReview23AdminConfig(ac, cookie, `{"qr_compat_mode":"e2ee"}`)
	if r1.Code != http.StatusOK {
		t.Fatalf("QR-only patch expected HTTP 200, got %d: %s", r1.Code, r1.Body.String())
	}
	if got := ac.PublicURL(); got != pub {
		t.Fatalf("QR-only patch wiped ac.PublicURL(): got %q, want %q", got, pub)
	}
	if got := ac.DDNSHost(); got != ddns {
		t.Fatalf("QR-only patch wiped ac.DDNSHost(): got %q, want %q", got, ddns)
	}
	envBytes1, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(envBytes1), "MULTIGRAVITY_PUBLIC_URL="+pub) || !strings.Contains(string(envBytes1), "DDNS_HOST="+ddns) {
		t.Fatalf("QR-only patch clobbered .env:\n%s", string(envBytes1))
	}

	// 2. Patching prefer_public_direct or lan_host while omitting public_url / ddns_host MUST also keep them intact.
	r2 := postReview23AdminConfig(ac, cookie, `{"prefer_public_direct":false,"lan_host":"192.168.10.22"}`)
	if r2.Code != http.StatusOK {
		t.Fatalf("prefer_public_direct+lan_host patch expected HTTP 200, got %d: %s", r2.Code, r2.Body.String())
	}
	if gotPub, gotPref := ac.PublicURL(), ac.cfg.PreferPublicDirect; gotPub != pub || gotPref != false {
		t.Fatalf("expected PublicAccess=(%q, false), got (%q, %v)", pub, gotPub, gotPref)
	}
	if got := ac.DDNSHost(); got != ddns {
		t.Fatalf("lan_host patch wiped ac.DDNSHost(): got %q, want %q", got, ddns)
	}
	envBytes2, _ := os.ReadFile(envPath)
	if !strings.Contains(string(envBytes2), "MULTIGRAVITY_PUBLIC_URL="+pub) || !strings.Contains(string(envBytes2), "DDNS_HOST="+ddns) {
		t.Fatalf("partial network patch clobbered .env:\n%s", string(envBytes2))
	}

	// GET snapshot must reflect merged effective public_url.
	snapRec := getReview23AdminConfig(ac, cookie)
	if snapRec.Code != http.StatusOK {
		t.Fatalf("GET config expected 200, got %d", snapRec.Code)
	}
	var snap map[string]any
	if err := json.Unmarshal(snapRec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap["public_url"] != pub {
		t.Fatalf("GET config snapshot mismatch: public_url=%v", snap["public_url"])
	}

	// 3. Explicit empty strings {"public_url":"","ddns_host":""} MUST clear config, .env, and runtime without bouncing back on reload.
	rClear := postReview23AdminConfig(ac, cookie, `{"public_url":"","ddns_host":""}`)
	if rClear.Code != http.StatusOK {
		t.Fatalf("explicit clear expected HTTP 200, got %d: %s", rClear.Code, rClear.Body.String())
	}
	if got := ac.PublicURL(); got != "" {
		t.Fatalf("explicit clear failed to clear ac.PublicURL(): got %q", got)
	}
	if got := ac.DDNSHost(); got != "" {
		t.Fatalf("explicit clear failed to clear ac.DDNSHost(): got %q", got)
	}
	envBytesClear, _ := os.ReadFile(envPath)
	if strings.Contains(string(envBytesClear), pub) || strings.Contains(string(envBytesClear), ddns) {
		t.Fatalf("explicit clear failed to remove old values from .env:\n%s", string(envBytesClear))
	}

	// Simulate fresh restart where detected network still has old fallback: explicit clear must hold.
	reloadedAC, err := NewAdminConsole(dir, 58900, "2.0.0-test")
	if err != nil {
		t.Fatalf("reload NewAdminConsole: %v", err)
	}
	reloadedAC.SetDetectedNetwork("192.168.10.22", ddns, pub)
	t.Cleanup(reloadedAC.Close)
	if reloadedAC.PublicURL() != "" || reloadedAC.DDNSHost() != "" {
		t.Fatalf("explicitly cleared public_url/ddns_host bounced back after reload: pub=%q ddns=%q",
			reloadedAC.PublicURL(), reloadedAC.DDNSHost())
	}
}

func TestReview23R3_B4C_A02_SlowPreflightRejectsStaleNetworkFieldOverwrite(t *testing.T) {
	ac, cookie, dir := setupInitializedReview23Admin(t)
	t.Chdir(dir)
	ac.envUpdater = config.UpdateEnvVariables

	start := make(chan struct{})
	finish := make(chan struct{})
	done := make(chan *httptest.ResponseRecorder, 1)

	ac.SetEngineHooks(func(_ context.Context, e, _ string) map[string]EnginePreflightResult {
		if e == EngineChatGPT {
			close(start)
			<-finish
		}
		return map[string]EnginePreflightResult{
			EngineAntigravity: {Engine: EngineAntigravity, State: "ready", CanEnable: true},
			EngineChatGPT:     {Engine: EngineChatGPT, State: "ready", CanEnable: true},
		}
	}, nil, nil)

	go func() {
		done <- postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true,"public_url":"https://slow.example.org"}`)
	}()

	<-start
	fastResp := postReview23AdminConfig(ac, cookie, `{"public_url":"https://new.example.org"}`)
	if fastResp.Code != http.StatusOK {
		close(finish)
		t.Fatalf("fast network update expected HTTP 200, got %d: %s", fastResp.Code, fastResp.Body.String())
	}
	close(finish)

	slowResp := <-done
	if slowResp.Code != http.StatusConflict {
		t.Fatalf("slow preflight carrying stale public_url MUST be rejected with 409 Conflict, got %d: %s (final PublicURL=%q)",
			slowResp.Code, slowResp.Body.String(), ac.PublicURL())
	}
	var payload map[string]any
	if err := json.Unmarshal(slowResp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal 409 response: %v", err)
	}
	if payload["code"] != "config_conflict" {
		t.Fatalf("expected code=config_conflict, got %v", payload)
	}

	// Runtime, environment, .env, and disk config must all equal https://new.example.org.
	const wantURL = "https://new.example.org"
	if got := ac.PublicURL(); got != wantURL {
		t.Fatalf("ac.PublicURL() = %q, want %q", got, wantURL)
	}
	if got := os.Getenv("MULTIGRAVITY_PUBLIC_URL"); got != wantURL {
		t.Fatalf("env MULTIGRAVITY_PUBLIC_URL = %q, want %q", got, wantURL)
	}
	envBytes, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatalf("read .env: %v", err)
	}
	if !strings.Contains(string(envBytes), "MULTIGRAVITY_PUBLIC_URL="+wantURL) || strings.Contains(string(envBytes), "slow.example.org") {
		t.Fatalf("unexpected .env content after stale rejection:\n%s", string(envBytes))
	}

	reloadedAC, err := NewAdminConsole(dir, 58900, "2.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reloadedAC.Close)
	if got := reloadedAC.PublicURL(); got != wantURL {
		t.Fatalf("reloaded disk config PublicURL = %q, want %q", got, wantURL)
	}
}
