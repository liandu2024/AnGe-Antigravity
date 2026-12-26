package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/config"
)

func TestReview25ExternalConfigDuringPreflight(t *testing.T) {
	ac, _, _, cookie, _ := setupInitializedReview23Admin(t)
	ac.envUpdater = config.UpdateEnvVariables
	touched := false
	ac.SetEngineHooks(func(_ context.Context, e, b string) map[string]EnginePreflightResult {
		if e == EngineChatGPT && !touched {
			data, err := os.ReadFile(ac.configPath)
			if err != nil {
				t.Fatal(err)
			}
			var m map[string]any
			if err = json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
			m["lan_host"] = "192.168.90.18"
			out, _ := json.Marshal(m)
			if err = os.WriteFile(ac.configPath, out, 0600); err != nil {
				t.Fatal(err)
			}
			touched = true
		}
		return map[string]EnginePreflightResult{EngineChatGPT: {CanEnable: true}}
	}, nil, nil)
	res := postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true}`)
	data, err := os.ReadFile(ac.configPath)
	if err != nil {
		t.Fatal(err)
	}
	kept := strings.Contains(string(data), "192.168.90.18")
	t.Logf("post=%d preflightEdited=%t externalLANRetained=%t", res.Code, touched, kept)
	if res.Code != 409 || !touched || !kept {
		t.Error("external LAN change lost during engine preflight")
	}
}

func TestReview25EnvAppendDuringJSONCommit(t *testing.T) {
	ac, _, handler, cookie, dir := setupInitializedReview23Admin(t)
	ac.envUpdater = config.UpdateEnvVariables
	p := filepath.Join(dir, ".env")
	if err := os.WriteFile(p, []byte("KEEP=1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ac.testBeforeConfigRename = func() {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.WriteString("\nEXTERNAL=kept\n"); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	res := postReview23AdminConfig(ac, cookie, `{"public_url":"https://pending.example.org"}`)
	buf, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(ac.configPath)
	if err != nil {
		t.Fatal(err)
	}
	ours := strings.Contains(string(buf), "pending.example.org")
	outside := strings.Contains(string(buf), "EXTERNAL=kept")
	t.Logf("post=%d externalRetained=%t rejectedURLInEnv=%t rejectedURLInJSON=%t rejectedURLInHandler=%t", res.Code, outside, ours, strings.Contains(string(cfg), "pending.example.org"), strings.Contains(handler.PublicURL(), "pending.example.org"))
	if res.Code != 409 || !outside || ours || strings.Contains(string(cfg), "pending.example.org") || strings.Contains(handler.PublicURL(), "pending.example.org") {
		t.Error("non-committed URL remains in env file or external edit lost")
	}
}

func TestReview25EnvPreflightPreservesConcurrentChanges(t *testing.T) {
	for _, tc := range []struct {
		key    string
		status int
	}{
		{"DDNS_HOST", 409}, {"MULTIGRAVITY_PUBLIC_URL", 409}, {"OTHER", 200},
	} {
		t.Run(tc.key, func(t *testing.T) {
			ac, _, handler, cookie, dir := setupInitializedReview23Admin(t)
			ac.envUpdater = config.UpdateEnvVariables
			p := filepath.Join(dir, ".env")
			external := tc.key + "=external.example.org\n"
			ac.SetEngineHooks(func(_ context.Context, e, b string) map[string]EnginePreflightResult {
				if err := os.WriteFile(p, []byte(external), 0600); err != nil {
					t.Fatal(err)
				}
				return map[string]EnginePreflightResult{EngineChatGPT: {CanEnable: true}}
			}, nil, nil)
			res := postReview23AdminConfig(ac, cookie, `{"chatgptEnabled":true,"public_url":"https://pending.example.org"}`)
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if res.Code != tc.status || !strings.Contains(string(raw), external) || strings.Contains(handler.PublicURL(), "pending.example.org") != (tc.status == 200) {
				t.Fatalf("status=%d body=%s file=%q url=%s", res.Code, res.Body, raw, handler.PublicURL())
			}
		})
	}
}

func TestReview25AdminPairingUsesHandlerGateway(t *testing.T) {
	ac, _, handler, cookie, _ := setupInitializedReview23Admin(t)
	handler.SetGatewayIdentity("GB", "test")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/pair", strings.NewReader(`{"mode":"compat"}`))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	ac.HandleHTTP(rec, req)
	var data struct {
		URI string `json:"uri"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &data) != nil {
		t.Fatalf("pairing status %d", rec.Code)
	}
	u, err := url.Parse(data.URI)
	if err != nil || u.Query().Get("gw") != "GB" {
		t.Fatal("pairing URI missing configured gateway")
	}
}
