package notifier

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempP8Key(t *testing.T) (string, *ecdsa.PrivateKey) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	p := filepath.Join(t.TempDir(), "AuthKey_TESTKEY123.p8")
	if err := os.WriteFile(p, pemBytes, 0600); err != nil {
		t.Fatal(err)
	}
	return p, priv
}

func TestAPNsDirectClient_SendAlertAndVerifyJWT(t *testing.T) {
	keyPath, priv := writeTempP8Key(t)

	var (
		gotPath     string
		gotAuth     string
		gotTopic    string
		gotPushType string
		gotBody     map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("authorization")
		gotTopic = r.Header.Get("apns-topic")
		gotPushType = r.Header.Get("apns-push-type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("apns-id", "apns-test-uuid-1")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	en := true
	const tok64 = "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	if err := store.UpsertAlertToken("ios-1", "ios", tok64, "sandbox", &en, nil); err != nil {
		t.Fatal(err)
	}

	client, err := NewAPNsDirectClient(keyPath, "TESTKEY123", "TEAM123456", "com.ange.gravity", store)
	if err != nil {
		t.Fatal(err)
	}
	client.direct.sandboxBaseURL = srv.URL
	client.direct.prodBaseURL = srv.URL
	client.client = srv.Client()

	if err := client.Send(context.Background(), PushPayload{
		Title:     "任务已完成",
		Body:      "构建并部署成功",
		Category:  "antigravity_complete",
		CascadeID: "abc-123",
	}); err != nil {
		t.Fatalf("direct apns send failed: %v", err)
	}

	if gotPath != "/3/device/"+tok64 {
		t.Fatalf("unexpected APNs path: %q", gotPath)
	}
	if gotTopic != "com.ange.gravity" || gotPushType != "alert" {
		t.Fatalf("unexpected headers: topic=%q pushType=%q", gotTopic, gotPushType)
	}
	if !strings.HasPrefix(gotAuth, "bearer ") {
		t.Fatalf("missing bearer JWT: %q", gotAuth)
	}
	jwtParts := strings.Split(strings.TrimPrefix(gotAuth, "bearer "), ".")
	if len(jwtParts) != 3 {
		t.Fatalf("invalid JWT format: %q", gotAuth)
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(jwtParts[2])
	if err != nil || len(sigBytes) != 64 {
		t.Fatalf("invalid ES256 signature bytes: err=%v len=%d", err, len(sigBytes))
	}
	digest := sha256.Sum256([]byte(jwtParts[0] + "." + jwtParts[1]))
	r := new(big.Int).SetBytes(sigBytes[:32])
	s := new(big.Int).SetBytes(sigBytes[32:])
	if !ecdsa.Verify(&priv.PublicKey, digest[:], r, s) {
		t.Fatal("APNs ES256 JWT signature failed verification")
	}
	aps, _ := gotBody["aps"].(map[string]any)
	if aps == nil || aps["sound"] != "default" {
		t.Fatalf("unexpected aps payload: %#v", gotBody)
	}
	if gotBody["cascade_id"] != "abc-123" {
		t.Fatalf("missing cascade_id in APNs payload: %#v", gotBody)
	}
}

func TestAPNsDirectClient_UnregisteredCleansToken(t *testing.T) {
	keyPath, _ := writeTempP8Key(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte(`{"reason":"Unregistered"}`))
	}))
	defer srv.Close()

	store, err := NewPushDeviceStore(filepath.Join(t.TempDir(), "push_devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	en := true
	_ = store.UpsertAlertToken("ios-stale", "ios", "deadbeef0123456789abcdef01234567deadbeef0123456789abcdef01234567", "production", &en, nil)

	client, err := NewAPNsDirectClient(keyPath, "TESTKEY123", "TEAM123456", "com.ange.gravity", store)
	if err != nil {
		t.Fatal(err)
	}
	client.direct.prodBaseURL = srv.URL
	client.client = srv.Client()

	if err := client.Send(context.Background(), PushPayload{Title: "Done", Body: "ok", Category: "antigravity_complete"}); err != nil {
		t.Fatalf("unexpected err on 410 cleanup: %v", err)
	}
	if store.HasAlertTargets() {
		t.Fatal("expected 410 Unregistered token to be removed from PushDeviceStore")
	}
}
