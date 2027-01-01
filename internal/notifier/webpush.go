package notifier

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
)

// WebPushSubscription represents a browser / iOS Home Screen PWA PushSubscription (RFC 8030).
type WebPushSubscription struct {
	Endpoint  string    `json:"endpoint"`
	P256DH    string    `json:"p256dh"`
	Auth      string    `json:"auth"`
	DeviceID  string    `json:"device_id,omitempty"`
	UserID    string    `json:"user_id,omitempty"`
	SessionID string    `json:"session_id,omitempty"`
	Lang      string    `json:"lang,omitempty"`
	UserAgent string    `json:"user_agent,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type vapidKeyFile struct {
	PublicKey  string `json:"public_key"`
	PrivateKey string `json:"private_key"`
	Subject    string `json:"subject"`
}

// WebPushClient manages auto-generated VAPID keys, persisted subscriptions, and RFC 8291 aes128gcm delivery.
type WebPushClient struct {
	sessions        *auth.SessionStore
	mu              sync.RWMutex
	vapidPath       string
	subsPath        string
	subject         string
	privKey         *ecdsa.PrivateKey
	pubKeyB64       string
	subs            map[string]WebPushSubscription // keyed by endpoint
	client          *http.Client
	nowFunc         func() time.Time
	allowHTTPURL    bool // test-only override for httptest.Server
	usersStore      *auth.UsersStore
	projectResolver CascadeProjectResolver
}

// SetUsersStore attaches the v2.0.0 UsersStore for per-recipient Web Push ACL filtering.
func (c *WebPushClient) SetUsersStore(users *auth.UsersStore) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.usersStore = users
	c.mu.Unlock()
}

// SetProjectResolver attaches a cascade-to-project lookup for Web Push ACL filtering.
func (c *WebPushClient) SetProjectResolver(fn CascadeProjectResolver) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.projectResolver = fn
	c.mu.Unlock()
}

// DeleteBySessionID removes all Web Push subscriptions bound to sessionID.
func (c *WebPushClient) DeleteBySessionID(sessionID string) int {
	if c == nil {
		return 0
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return 0
	}
	c.mu.Lock()
	removed := 0
	for k, sub := range c.subs {
		if sub.SessionID == sid {
			delete(c.subs, k)
			removed++
		}
	}
	if removed > 0 {
		_ = c.saveSubsLocked()
	}
	c.mu.Unlock()
	return removed
}

// DeleteByUserID removes all Web Push subscriptions bound to userID.
func (c *WebPushClient) DeleteByUserID(userID string) int {
	if c == nil {
		return 0
	}
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return 0
	}
	c.mu.Lock()
	removed := 0
	for k, sub := range c.subs {
		if sub.UserID == uid {
			delete(c.subs, k)
			removed++
		}
	}
	if removed > 0 {
		_ = c.saveSubsLocked()
	}
	c.mu.Unlock()
	return removed
}

// NewWebPushClient loads or generates VAPID keys and loads persisted Web Push subscriptions.
func NewWebPushClient(vapidPath, subsPath, subject string) (*WebPushClient, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		subject = "mailto:push@ange-gravity.local"
	}
	c := &WebPushClient{
		vapidPath: vapidPath,
		subsPath:  subsPath,
		subject:   subject,
		subs:      make(map[string]WebPushSubscription),
		nowFunc:   time.Now,
		client: &http.Client{
			Timeout: 12 * time.Second,
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        16,
				MaxIdleConnsPerHost: 8,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
	if err := c.loadOrCreateVAPID(); err != nil {
		return nil, err
	}
	c.loadSubs()
	return c, nil
}

// PublicKey returns the base64url-encoded 65-byte uncompressed VAPID public key for PushManager.subscribe().
func (c *WebPushClient) PublicKey() string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.pubKeyB64
}

// HasSubscriptions reports whether at least one browser/PWA Web Push subscription is registered.
func (c *WebPushClient) HasSubscriptions() bool {
	if c == nil {
		return false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.subs) > 0
}

// Count returns the number of registered Web Push subscriptions.
func (c *WebPushClient) Count() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.subs)
}

// Upsert validates and persists a Web Push subscription.
func (c *WebPushClient) Upsert(sub WebPushSubscription) error {
	if c == nil {
		return fmt.Errorf("web push client unavailable")
	}
	sub.Endpoint = strings.TrimSpace(sub.Endpoint)
	sub.P256DH = strings.TrimSpace(sub.P256DH)
	sub.Auth = strings.TrimSpace(sub.Auth)
	if sub.Endpoint == "" || sub.P256DH == "" || sub.Auth == "" {
		return fmt.Errorf("endpoint, p256dh, and auth are required")
	}
	if !c.allowHTTPURL {
		if err := validateWebPushEndpoint(sub.Endpoint); err != nil {
			return err
		}
	}
	if _, err := decodeB64URL(sub.P256DH); err != nil {
		return fmt.Errorf("invalid p256dh key: %w", err)
	}
	authBytes, err := decodeB64URL(sub.Auth)
	if err != nil || len(authBytes) < 16 {
		return fmt.Errorf("invalid auth secret")
	}
	sub.UpdatedAt = c.now()

	c.mu.Lock()
	c.subs[sub.Endpoint] = sub
	err = c.saveSubsLocked()
	c.mu.Unlock()
	return err
}

// Remove deletes a Web Push subscription by endpoint.
func (c *WebPushClient) Remove(endpoint string) error {
	if c == nil {
		return nil
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil
	}
	c.mu.Lock()
	if _, exists := c.subs[endpoint]; !exists {
		c.mu.Unlock()
		return nil
	}
	delete(c.subs, endpoint)
	err := c.saveSubsLocked()
	c.mu.Unlock()
	return err
}

// RemoveByDeviceID removes all Web Push subscriptions belonging to deviceID.
func (c *WebPushClient) RemoveByDeviceID(deviceID string) {
	if c == nil || strings.TrimSpace(deviceID) == "" {
		return
	}
	c.mu.Lock()
	changed := false
	for ep, sub := range c.subs {
		if sub.DeviceID == deviceID {
			delete(c.subs, ep)
			changed = true
		}
	}
	if changed {
		_ = c.saveSubsLocked()
	}
	c.mu.Unlock()
}

// Send implements NotificationSender, delivering encrypted RFC 8291 Web Push alerts to all subscribed PWAs/browsers.
func (c *WebPushClient) Send(ctx context.Context, payload PushPayload) error {
	if c == nil || payload.Silent {
		return nil
	}
	c.mu.RLock()
	if len(c.subs) == 0 || c.privKey == nil {
		c.mu.RUnlock()
		return nil
	}
	subs := make([]WebPushSubscription, 0, len(c.subs))
	users := c.usersStore
	resolver := c.projectResolver
	for _, sub := range c.subs {
		if !pushSessionActive(c.sessions, sub.UserID, sub.SessionID) {
			continue
		}
		if users != nil && !CanDeliverPushToUser(users, resolver, sub.UserID, payload) {
			continue
		}
		subs = append(subs, sub)
	}
	privKey := c.privKey
	pubB64 := c.pubKeyB64
	subject := c.subject
	c.mu.RUnlock()
	if len(subs) == 0 {
		return nil
	}

	cascadeID := strings.TrimSpace(payload.CascadeID)
	if cascadeID == "" {
		cascadeID = extractCascadeIDFromURL(payload.URL)
	}
	kind := "done"
	urgency := "normal"
	switch payload.Category {
	case "antigravity_action", "antigravity_action_high", "antigravity_proceed":
		kind = "action"
		urgency = "high"
	case "antigravity_error", "antigravity_stall", "quota_alert":
		kind = "error"
		urgency = "high"
	}
	if strings.EqualFold(payload.Level, "timeSensitive") || strings.EqualFold(payload.Level, "time-sensitive") {
		urgency = "high"
	}

	cleanTitle := truncateString(SanitizePushText(payload.Title), 80)
	cleanBody := truncateString(SanitizePushText(payload.Body), 240)
	nodeID, gwID := extractWebPushRoutingParams(payload)
	openURL := webPushWorkbenchOpenURLWithRouting(cascadeID, nodeID, gwID)
	eventID := strings.TrimSpace(payload.EventID)

	return fanOutPush(ctx, "webpush", subs, func(s WebPushSubscription) string { return nonEmpty(s.DeviceID, s.Endpoint) }, func(s WebPushSubscription) error {
		tTitle := cleanTitle
		tBody := cleanBody
		if payload.Localize != nil && s.Lang != "" {
			locTitle, locBody := payload.Localize(s.Lang)
			if locTitle != "" {
				tTitle = truncateString(SanitizePushText(locTitle), 80)
			}
			if locBody != "" {
				tBody = truncateString(SanitizePushText(locBody), 240)
			}
		}
		msgPayload := map[string]any{
			"title":      tTitle,
			"body":       tBody,
			"kind":       kind,
			"cascade_id": cascadeID,
			"url":        openURL,
			"tag":        "agy-" + nonEmpty(cascadeID, kind),
		}
		if nodeID != "" {
			msgPayload["node"] = nodeID
		}
		if gwID != "" {
			msgPayload["gw"] = gwID
			msgPayload["gateway_id"] = gwID
		}
		if eventID != "" {
			msgPayload["event_id"] = eventID
		}
		msgBytes, err := json.Marshal(msgPayload)
		if err != nil {
			return err
		}
		status, sendErr := c.deliverOne(ctx, privKey, pubB64, subject, s, msgBytes, urgency)
		if sendErr != nil {
			return sendErr
		}
		if status == http.StatusNotFound || status == http.StatusGone {
			slog.Info("[WebPush] 🧹 Removing expired subscription", "device_id", s.DeviceID, "status", status)
			_ = c.Remove(s.Endpoint)
			return nil
		}
		if status < 200 || status >= 300 {
			return fmt.Errorf("webpush endpoint returned status %d", status)
		}
		slog.Info(fmt.Sprintf("[WebPush] 🔔 推送成功: %s", tTitle), "device_id", s.DeviceID)
		return nil
	})
}

func (c *WebPushClient) deliverOne(
	ctx context.Context,
	privKey *ecdsa.PrivateKey,
	pubB64, subject string,
	sub WebPushSubscription,
	plaintext []byte,
	urgency string,
) (int, error) {
	if !c.allowHTTPURL {
		if err := validateWebPushEndpoint(sub.Endpoint); err != nil {
			return 0, err
		}
	}
	uaPub, err := decodeB64URL(sub.P256DH)
	if err != nil {
		return 0, fmt.Errorf("decode p256dh: %w", err)
	}
	authSecret, err := decodeB64URL(sub.Auth)
	if err != nil {
		return 0, fmt.Errorf("decode auth: %w", err)
	}
	ciphertext, err := encryptWebPushAES128GCM(uaPub, authSecret, plaintext)
	if err != nil {
		return 0, fmt.Errorf("encrypt webpush payload: %w", err)
	}

	parsedURL, err := url.Parse(sub.Endpoint)
	if err != nil || parsedURL.Host == "" {
		return 0, fmt.Errorf("invalid subscription endpoint")
	}
	aud := parsedURL.Scheme + "://" + parsedURL.Host
	jwtTok, err := signES256JWT(
		privKey,
		map[string]string{"typ": "JWT", "alg": "ES256"},
		map[string]any{
			"aud": aud,
			"exp": c.now().Add(12 * time.Hour).Unix(),
			"sub": subject,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("sign vapid jwt: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(ciphertext))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", urgency)
	req.Header.Set("Authorization", fmt.Sprintf("vapid t=%s, k=%s", jwtTok, pubB64))

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

// encryptWebPushAES128GCM implements RFC 8291 + RFC 8188 single-record aes128gcm encryption.
func encryptWebPushAES128GCM(uaPubBytes, authSecret, plaintext []byte) ([]byte, error) {
	uaPub, err := ecdh.P256().NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid subscriber p256dh public key: %w", err)
	}
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	asPubBytes := asPriv.PublicKey().Bytes()
	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}

	// RFC 8291 Section 3.3: IKM = HKDF-Expand(HKDF-Extract(auth_secret, ecdh_secret), "WebPush: info\x00" || ua_public || as_public, 32)
	prkKey := hkdfExtractSHA256(authSecret, ecdhSecret)
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm := hkdfExpandSHA256(prkKey, keyInfo, 32)

	// RFC 8291 Section 3.4: CEK (16 bytes) and Nonce (12 bytes)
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

	record := make([]byte, len(plaintext)+1)
	copy(record, plaintext)
	record[len(plaintext)] = 0x02 // final record delimiter (RFC 8188)
	sealed := gcm.Seal(nil, nonce, record, nil)

	// RFC 8188 header: salt(16) || rs(4) || idlen(1) || keyid(65)
	header := make([]byte, 16+4+1+len(asPubBytes))
	copy(header[:16], salt)
	binary.BigEndian.PutUint32(header[16:20], 4096)
	header[20] = byte(len(asPubBytes))
	copy(header[21:], asPubBytes)

	out := make([]byte, 0, len(header)+len(sealed))
	out = append(out, header...)
	out = append(out, sealed...)
	return out, nil
}

func hkdfExtractSHA256(salt, ikm []byte) []byte {
	if len(salt) == 0 {
		salt = make([]byte, sha256.Size)
	}
	mac := hmac.New(sha256.New, salt)
	mac.Write(ikm)
	return mac.Sum(nil)
}

func hkdfExpandSHA256(prk, info []byte, length int) []byte {
	var (
		out  = make([]byte, 0, length)
		prev []byte
	)
	for counter := byte(1); len(out) < length; counter++ {
		mac := hmac.New(sha256.New, prk)
		mac.Write(prev)
		mac.Write(info)
		mac.Write([]byte{counter})
		prev = mac.Sum(nil)
		out = append(out, prev...)
	}
	return out[:length]
}

func validateWebPushEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("web push endpoint must be a valid https URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("web push endpoint cannot target local host")
	}
	return nil
}

func decodeB64URL(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	s = strings.ReplaceAll(s, "+", "-")
	s = strings.ReplaceAll(s, "/", "_")
	return base64.RawURLEncoding.DecodeString(s)
}

func (c *WebPushClient) now() time.Time {
	if c != nil && c.nowFunc != nil {
		return c.nowFunc()
	}
	return time.Now()
}

func (c *WebPushClient) loadOrCreateVAPID() error {
	if c.vapidPath != "" {
		if raw, err := os.ReadFile(c.vapidPath); err == nil {
			var f vapidKeyFile
			if json.Unmarshal(raw, &f) == nil && f.PrivateKey != "" && f.PublicKey != "" {
				if priv, err := parseVAPIDPrivateKeyB64(f.PrivateKey); err == nil {
					c.privKey = priv
					c.pubKeyB64 = f.PublicKey
					if f.Subject != "" {
						c.subject = f.Subject
					}
					return nil
				}
			}
		}
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate vapid keypair: %w", err)
	}
	var privBytes [32]byte
	priv.D.FillBytes(privBytes[:])
	var pubBytes [65]byte
	pubBytes[0] = 0x04
	priv.PublicKey.X.FillBytes(pubBytes[1:33])
	priv.PublicKey.Y.FillBytes(pubBytes[33:65])

	privB64 := base64.RawURLEncoding.EncodeToString(privBytes[:])
	pubB64 := base64.RawURLEncoding.EncodeToString(pubBytes[:])
	c.privKey = priv
	c.pubKeyB64 = pubB64

	if c.vapidPath != "" {
		_ = os.MkdirAll(filepath.Dir(c.vapidPath), 0700)
		data, _ := json.MarshalIndent(vapidKeyFile{
			PublicKey:  pubB64,
			PrivateKey: privB64,
			Subject:    c.subject,
		}, "", "  ")
		_ = os.WriteFile(c.vapidPath, data, 0600)
	}
	return nil
}

func parseVAPIDPrivateKeyB64(privB64 string) (*ecdsa.PrivateKey, error) {
	dBytes, err := decodeB64URL(privB64)
	if err != nil || len(dBytes) != 32 {
		return nil, fmt.Errorf("invalid vapid private key")
	}
	curve := elliptic.P256()
	d := new(big.Int).SetBytes(dBytes)
	x, y := curve.ScalarBaseMult(dBytes)
	return &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{Curve: curve, X: x, Y: y},
		D:         d,
	}, nil
}

func (c *WebPushClient) loadSubs() {
	if c.subsPath == "" {
		return
	}
	raw, err := os.ReadFile(c.subsPath)
	if err != nil {
		return
	}
	var list []WebPushSubscription
	if err := json.Unmarshal(raw, &list); err != nil {
		return
	}
	for _, sub := range list {
		if sub.Endpoint != "" && sub.P256DH != "" && sub.Auth != "" {
			c.subs[sub.Endpoint] = sub
		}
	}
}

func (c *WebPushClient) saveSubsLocked() error {
	if c.subsPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.subsPath), 0700); err != nil {
		return err
	}
	list := make([]WebPushSubscription, 0, len(c.subs))
	for _, sub := range c.subs {
		list = append(list, sub)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.subsPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, c.subsPath)
}

func extractWebPushRoutingParams(payload PushPayload) (nodeID, gwID string) {
	nodeID = strings.TrimSpace(payload.SourceNodeID)
	if strings.EqualFold(nodeID, "local") {
		nodeID = "local"
	}
	gwID = strings.TrimSpace(payload.GatewayID)

	if rawURL := strings.TrimSpace(payload.URL); rawURL != "" {
		if nodeID == "" {
			if urlNodes := ExtractPushURLNodeValues(rawURL); len(urlNodes) == 1 {
				nodeID = urlNodes[0]
			}
		}
		if gwID == "" {
			if urlGWs := extractPushURLGatewayValues(rawURL); len(urlGWs) == 1 {
				gwID = urlGWs[0]
			}
		}
	}
	return nodeID, gwID
}

func webPushWorkbenchOpenURL(cascadeID string) string {
	return webPushWorkbenchOpenURLWithRouting(cascadeID, "", "")
}

func webPushWorkbenchOpenURLWithRouting(cascadeID, nodeID, gwID string) string {
	cid := strings.TrimSpace(cascadeID)
	nodeID = strings.TrimSpace(nodeID)
	gwID = strings.TrimSpace(gwID)

	appendRouting := func(basePath string, pairs [][2]string) string {
		parts := make([]string, 0, len(pairs)+2)
		for _, kv := range pairs {
			if kv[1] != "" {
				parts = append(parts, kv[0]+"="+url.QueryEscape(kv[1]))
			}
		}
		if nodeID != "" {
			parts = append(parts, "node="+url.QueryEscape(nodeID))
		}
		if gwID != "" {
			parts = append(parts, "gw="+url.QueryEscape(gwID))
		}
		if len(parts) == 0 {
			return basePath
		}
		return basePath + "?" + strings.Join(parts, "&")
	}

	if cid == "" {
		return appendRouting("/", nil)
	}
	if strings.HasPrefix(cid, "cx_") {
		tid := strings.TrimSpace(strings.TrimPrefix(cid, "cx_"))
		return appendRouting("/chatgpt", [][2]string{{"thread", tid}})
	}
	return appendRouting("/desktop", [][2]string{{"cascade", cid}})
}

func nonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}
