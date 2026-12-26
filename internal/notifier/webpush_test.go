package notifier

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func decryptWebPushAES128GCMForTest(uaPriv *ecdh.PrivateKey, authSecret, body []byte) ([]byte, error) {
	salt := body[:16]
	_ = binary.BigEndian.Uint32(body[16:20])
	idLen := int(body[20])
	asPubBytes := body[21 : 21+idLen]
	sealed := body[21+idLen:]

	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		return nil, err
	}
	ecdhSecret, err := uaPriv.ECDH(asPub)
	if err != nil {
		return nil, err
	}
	uaPubBytes := uaPriv.PublicKey().Bytes()

	prkKey := hkdfExtractSHA256(authSecret, ecdhSecret)
	keyInfo := append([]byte("WebPush: info\x00"), uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm := hkdfExpandSHA256(prkKey, keyInfo, 32)

	prk := hkdfExtractSHA256(salt, ikm)
	cek := hkdfExpandSHA256(prk, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdfExpandSHA256(prk, []byte("Content-Encoding: nonce\x00"), 12)

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plainWithDelim, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return nil, err
	}
	// Strip trailing 0x02 final-record delimiter and any zero padding
	end := len(plainWithDelim)
	for end > 0 && plainWithDelim[end-1] == 0x00 {
		end--
	}
	if end > 0 && plainWithDelim[end-1] == 0x02 {
		end--
	}
	return plainWithDelim[:end], nil
}

func TestWebPushClient_EncryptDeliverAndPrune(t *testing.T) {
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, authSecret)

	var (
		gotEncoding string
		gotAuthHdr  string
		gotBody     []byte
		return410   bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEncoding = r.Header.Get("Content-Encoding")
		gotAuthHdr = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		if return410 {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	dir := t.TempDir()
	wp, err := NewWebPushClient(filepath.Join(dir, "vapid.json"), filepath.Join(dir, "subs.json"), "mailto:test@example.com")
	if err != nil {
		t.Fatal(err)
	}
	wp.allowHTTPURL = true
	wp.client = srv.Client()

	if wp.PublicKey() == "" {
		t.Fatal("expected auto-generated VAPID public key")
	}

	sub := WebPushSubscription{
		Endpoint: srv.URL + "/push/sub-1",
		P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
		DeviceID: "dev-pwa-1",
		Lang:     "zh",
	}
	if err := wp.Upsert(sub); err != nil {
		t.Fatalf("upsert webpush sub: %v", err)
	}

	if err := wp.Send(context.Background(), PushPayload{
		Title:     "任务已完成",
		Body:      "代码修复已部署完成",
		Category:  "antigravity_complete",
		CascadeID: "casc-999",
	}); err != nil {
		t.Fatalf("webpush send: %v", err)
	}

	if gotEncoding != "aes128gcm" {
		t.Fatalf("expected Content-Encoding: aes128gcm, got %q", gotEncoding)
	}
	if !strings.HasPrefix(gotAuthHdr, "vapid t=") || !strings.Contains(gotAuthHdr, ", k="+wp.PublicKey()) {
		t.Fatalf("unexpected VAPID Authorization header: %q", gotAuthHdr)
	}

	plain, err := decryptWebPushAES128GCMForTest(uaPriv, authSecret, gotBody)
	if err != nil {
		t.Fatalf("RFC 8291 decryption failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(plain, &decoded); err != nil {
		t.Fatalf("decrypted JSON invalid: %v (%q)", err, string(plain))
	}
	if decoded["title"] != "任务已完成" || decoded["cascade_id"] != "casc-999" || decoded["url"] != "/desktop?cascade=casc-999" {
		t.Fatalf("unexpected decrypted payload: %#v", decoded)
	}

	// Verify 410 Gone prunes subscription
	return410 = true
	if err := wp.Send(context.Background(), PushPayload{Title: "Again", Body: "gone", Category: "antigravity_complete"}); err != nil {
		t.Fatalf("unexpected error on 410 prune: %v", err)
	}
	if wp.HasSubscriptions() {
		t.Fatal("expected 410 Gone subscription to be pruned")
	}
}
