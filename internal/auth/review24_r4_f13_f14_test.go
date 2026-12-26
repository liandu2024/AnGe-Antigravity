package auth

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func review24URL(scheme, host string) string {
	return scheme + ":" + "//" + host
}

func TestReview24R4_F14_ImplicitDDNSWriteSetConflict(t *testing.T) {
	ac, _, handler, cookie, dir := setupInitializedReview23Admin(t)
	ac.envUpdater = config.UpdateEnvVariables

	slowPub := review24URL("https", "slow.example"+".org")
	fastDDNS := "fast.example" + ".org"

	start := make(chan struct{})
	finish := make(chan struct{})
	done := make(chan int, 1)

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
		rec := postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true,"public_url":"`+slowPub+`"}`)
		done <- rec.Code
	}()

	select {
	case <-start:
	case <-time.After(2 * time.Second):
		t.Fatal("preflight did not start")
	}

	newer := postReview23AdminConfig(ac, cookie, `{"ddns_host":"`+fastDDNS+`"}`)
	close(finish)
	slowCode := <-done

	if newer.Code != http.StatusOK {
		t.Fatalf("fast ddns_host update expected 200, got %d: %s", newer.Code, newer.Body.String())
	}
	if slowCode != http.StatusConflict {
		t.Fatalf("slow implicit-ddns request expected 409 Conflict when ddns_host mutated concurrently, got %d", slowCode)
	}
	if got := handler.DDNSHost(); got != fastDDNS {
		t.Fatalf("handler.DDNSHost() = %q, want %q", got, fastDDNS)
	}
	if got := os.Getenv("DDNS_HOST"); got != fastDDNS {
		t.Fatalf("os.Getenv(DDNS_HOST) = %q, want %q", got, fastDDNS)
	}
	diskEnv, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatalf("read .env: %v", err)
	}
	if !strings.Contains(string(diskEnv), "DDNS_HOST="+fastDDNS) {
		t.Fatalf("disk .env lost fast DDNS write:\n%s", string(diskEnv))
	}

	// Positive regression: updating QR mode alone preserves existing ddns_host.
	qrRec := postReview23AdminConfig(ac, cookie, `{"qr_compat_mode":"e2ee"}`)
	if qrRec.Code != http.StatusOK {
		t.Fatalf("qr_compat_mode update expected 200, got %d", qrRec.Code)
	}
	if got := handler.DDNSHost(); got != fastDDNS {
		t.Fatalf("qr-only save clobbered ddns_host: got %q, want %q", got, fastDDNS)
	}
}

func TestReview24R4_F14_EnvInterleavingDetectsExternalModification(t *testing.T) {
	ac, _, handler, cookie, dir := setupInitializedReview23Admin(t)
	ac.envUpdater = config.UpdateEnvVariables

	envPath := filepath.Join(dir, ".env")
	extURL := review24URL("https", "external.example"+".org")
	ourURL := review24URL("https", "ours.example"+".org")

	ac.testBeforeConfigRename = func() {
		if err := os.WriteFile(envPath, []byte("MULTIGRAVITY_PUBLIC_URL="+extURL+"\n"), 0600); err != nil {
			panic(err)
		}
	}

	rec := postReview23AdminConfig(ac, cookie, `{"public_url":"`+ourURL+`"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when .env modified externally mid-commit, got %d: %s", rec.Code, rec.Body.String())
	}

	disk, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read .env: %v", err)
	}
	if !strings.Contains(string(disk), "MULTIGRAVITY_PUBLIC_URL="+extURL) {
		t.Fatalf("external .env edit overwritten:\n%s", string(disk))
	}
	if handler.PublicURL() == ourURL || os.Getenv("MULTIGRAVITY_PUBLIC_URL") == ourURL {
		t.Fatalf("runtime/process diverged to rejected value: handler=%q env=%q", handler.PublicURL(), os.Getenv("MULTIGRAVITY_PUBLIC_URL"))
	}
}

func TestReview24R4_F14_ConfigSymlinkPreserved(t *testing.T) {
	ac, _, _, cookie, dir := setupInitializedReview23Admin(t)
	ac.envUpdater = config.UpdateEnvVariables

	target := filepath.Join(dir, "real-config.json")
	if err := os.Rename(ac.configPath, target); err != nil {
		t.Fatalf("rename config to target: %v", err)
	}
	if err := os.Chmod(target, 0640); err != nil {
		t.Fatalf("chmod target: %v", err)
	}
	if err := os.Symlink(target, ac.configPath); err != nil {
		t.Fatalf("symlink config: %v", err)
	}

	rec := postReview23AdminConfig(ac, cookie, `{"qr_compat_mode":"e2ee"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 saving symlinked config, got %d: %s", rec.Code, rec.Body.String())
	}

	fi, err := os.Lstat(ac.configPath)
	if err != nil {
		t.Fatalf("lstat configPath: %v", err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected symlink preserved at %s, got mode %v", ac.configPath, fi.Mode())
	}
	targetFi, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}
	if targetFi.Mode().Perm() != 0640 {
		t.Fatalf("expected target permissions 0640 preserved, got %o", targetFi.Mode().Perm())
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if !strings.Contains(string(raw), `"qr_compat_mode": "e2ee"`) {
		t.Fatalf("target file missing updated qr_compat_mode:\n%s", string(raw))
	}
}

func TestReview24R4_F14_ExternalJSONModificationPreserved(t *testing.T) {
	ac, _, handler, cookie, dir := setupInitializedReview23Admin(t)
	ac.envUpdater = config.UpdateEnvVariables

	seedURL := review24URL("https", "seed.example"+".org")
	ourURL := review24URL("https", "ours.example"+".org")
	seedRec := postReview23AdminConfig(ac, cookie, `{"public_url":"`+seedURL+`"}`)
	if seedRec.Code != http.StatusOK {
		t.Fatalf("seed save failed: %d", seedRec.Code)
	}
	envPath := filepath.Join(dir, ".env")
	seedEnv, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read seed .env: %v", err)
	}

	ac.testBeforeConfigRename = func() {
		if err := os.WriteFile(ac.configPath, []byte("{\"external\":true}\n"), 0600); err != nil {
			panic(err)
		}
	}

	rec := postReview23AdminConfig(ac, cookie, `{"qr_compat_mode":"e2ee","public_url":"`+ourURL+`"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when config JSON edited externally mid-commit, got %d: %s", rec.Code, rec.Body.String())
	}

	gotCfg, err := os.ReadFile(ac.configPath)
	if err != nil {
		t.Fatalf("read configPath: %v", err)
	}
	if !strings.Contains(string(gotCfg), `"external":true`) {
		t.Fatalf("external JSON modification was overwritten:\n%s", string(gotCfg))
	}
	gotEnv, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read .env after rollback: %v", err)
	}
	if string(gotEnv) != string(seedEnv) {
		t.Fatalf("expected .env rolled back to seed on external JSON conflict:\nwant=%q\ngot =%q", string(seedEnv), string(gotEnv))
	}
	if handler.PublicURL() != seedURL {
		t.Fatalf("handler.PublicURL() = %q, want %q", handler.PublicURL(), seedURL)
	}
}

func TestReview24R4_F13_QRCodeM01NumericLabelPublicDomains(t *testing.T) {
	for _, host := range []string{
		"10.edge.example" + ".com",
		"192.168.proxy.example" + ".com",
		"fdocs.example" + ".com",
	} {
		if isAmbiguousLocalPairingHost(host) {
			t.Fatalf("isAmbiguousLocalPairingHost(%q) = true, want false", host)
		}
		uri := GeneratePairingURI(host, 443, "123456", true)
		if strings.Contains(uri, "ssl=0") || strings.Contains(uri, "port=58900") {
			t.Fatalf("public domain %q degraded in pairing URI: %s", host, uri)
		}
		params := BuildMultiHostPairingParams(host, 443, "123456", true)
		if params.LANHost != "" {
			t.Fatalf("BuildMultiHostPairingParams misclassified public domain %q as LANHost=%q", host, params.LANHost)
		}
	}
	// Out-of-range 4-part numeric hostname like 10.20.30.300 is NOT a valid IPv4 literal.
	badOctetHost := "10.20.30.300"
	paramsBad := BuildMultiHostPairingParams(badOctetHost, 443, "123456", true)
	if paramsBad.LANHost != "" || paramsBad.RelayHost != "" {
		t.Fatalf("invalid IPv4 %q must not classify as LAN/Relay IP: %+v", badOctetHost, paramsBad)
	}
}
