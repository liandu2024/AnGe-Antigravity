package notifier

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	apnsProdBaseURL    = "https://api.push.apple.com"
	apnsSandboxBaseURL = "https://api.sandbox.push.apple.com"
	defaultAPNSBundle  = "com.ange.gravity"
)

// directAPNsProvider authenticates and delivers HTTP/2 push requests directly to Apple APNs
// using an ECDSA P-256 .p8 auth key without any third-party relay server.
type directAPNsProvider struct {
	key      *ecdsa.PrivateKey
	keyID    string
	teamID   string
	bundleID string

	// Optional endpoint overrides for unit tests.
	prodBaseURL    string
	sandboxBaseURL string

	jwtMu       sync.Mutex
	cachedJWT   string
	cachedJWTAt time.Time
}

// NewAPNsDirectClient creates an APNsRelayClient configured for direct HTTP/2 delivery to Apple APNs.
func NewAPNsDirectClient(keyPath, keyID, teamID, bundleID string, store *PushDeviceStore) (*APNsRelayClient, error) {
	prov, err := newDirectAPNsProvider(keyPath, keyID, teamID, bundleID)
	if err != nil {
		return nil, err
	}
	c := NewAPNsRelayClient("", store)
	c.direct = prov
	c.client = &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     90 * time.Second,
		},
	}
	return c, nil
}

func newDirectAPNsProvider(keyPath, keyID, teamID, bundleID string) (*directAPNsProvider, error) {
	keyPath = strings.TrimSpace(keyPath)
	keyID = strings.TrimSpace(keyID)
	teamID = strings.TrimSpace(teamID)
	bundleID = strings.TrimSpace(bundleID)
	if bundleID == "" {
		bundleID = defaultAPNSBundle
	}
	if keyPath == "" || keyID == "" || teamID == "" {
		return nil, fmt.Errorf("direct apns requires APNS_KEY_PATH, APNS_KEY_ID, and APNS_TEAM_ID")
	}
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read apns .p8 key: %w", err)
	}
	priv, err := parseAPNsPrivateKeyPEM(raw)
	if err != nil {
		return nil, err
	}
	return &directAPNsProvider{
		key:            priv,
		keyID:          keyID,
		teamID:         teamID,
		bundleID:       bundleID,
		prodBaseURL:    apnsProdBaseURL,
		sandboxBaseURL: apnsSandboxBaseURL,
	}, nil
}

func parseAPNsPrivateKeyPEM(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("invalid PEM data in apns .p8 key")
	}
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		ecKey, ok := parsed.(*ecdsa.PrivateKey)
		if !ok || ecKey.Curve != elliptic.P256() {
			return nil, fmt.Errorf("apns .p8 key must be ECDSA P-256")
		}
		return ecKey, nil
	}
	ecKey, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse apns private key: %w", err)
	}
	if ecKey.Curve != elliptic.P256() {
		return nil, fmt.Errorf("apns .p8 key must be ECDSA P-256")
	}
	return ecKey, nil
}

func signES256JWT(priv *ecdsa.PrivateKey, headerObj, payloadObj any) (string, error) {
	hdrBytes, err := json.Marshal(headerObj)
	if err != nil {
		return "", err
	}
	payBytes, err := json.Marshal(payloadObj)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString(hdrBytes) + "." + enc.EncodeToString(payBytes)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		return "", err
	}
	var rawSig [64]byte
	r.FillBytes(rawSig[:32])
	s.FillBytes(rawSig[32:])
	return signingInput + "." + enc.EncodeToString(rawSig[:]), nil
}

func (p *directAPNsProvider) bearerToken(now time.Time) (string, error) {
	p.jwtMu.Lock()
	defer p.jwtMu.Unlock()
	if p.cachedJWT != "" && now.Sub(p.cachedJWTAt) < 45*time.Minute {
		return p.cachedJWT, nil
	}
	tok, err := signES256JWT(
		p.key,
		map[string]string{"alg": "ES256", "kid": p.keyID},
		map[string]any{"iss": p.teamID, "iat": now.Unix()},
	)
	if err != nil {
		return "", err
	}
	p.cachedJWT = tok
	p.cachedJWTAt = now
	return tok, nil
}

func (p *directAPNsProvider) endpointForEnv(env, deviceToken string) string {
	base := p.prodBaseURL
	if strings.EqualFold(strings.TrimSpace(env), "sandbox") || strings.EqualFold(strings.TrimSpace(env), "development") {
		base = p.sandboxBaseURL
	}
	return strings.TrimRight(base, "/") + "/3/device/" + strings.TrimSpace(deviceToken)
}

func (p *directAPNsProvider) send(ctx context.Context, httpClient *http.Client, path string, body any, now time.Time) (*APNsRelayResponse, error) {
	var (
		deviceToken string
		env         string
		pushType    string
		priority    string
		collapseID  string
		topic       = p.bundleID
		payloadObj  map[string]any
	)

	switch v := body.(type) {
	case APNsRelayAlertRequest:
		deviceToken = v.DeviceToken
		env = v.Env
		pushType = "alert"
		priority = "10"
		collapseID = v.CollapseID

		alertDict := map[string]any{
			"title": v.Title,
			"body":  v.Body,
		}
		if v.Subtitle != "" {
			alertDict["subtitle"] = v.Subtitle
		}
		aps := map[string]any{
			"alert": alertDict,
			"sound": "default",
		}
		if v.InterruptionLevel != "" {
			aps["interruption-level"] = v.InterruptionLevel
		}
		if v.ThreadID != "" {
			aps["thread-id"] = v.ThreadID
		}
		if v.Category != "" {
			aps["category"] = v.Category
		}
		payloadObj = map[string]any{"aps": aps}
		if v.CascadeID != "" {
			payloadObj["cascade_id"] = v.CascadeID
		}
		if v.NodeID != "" {
			payloadObj["node_id"] = v.NodeID
		}
		if v.EventID != "" {
			payloadObj["event_id"] = v.EventID
		}
		if v.GatewayID != "" {
			payloadObj["gateway_id"] = v.GatewayID
		}
		if v.URL != "" {
			payloadObj["url"] = v.URL
		}

	case APNsRelayBackgroundRequest:
		deviceToken = v.DeviceToken
		env = v.Env
		pushType = "background"
		priority = "5"
		collapseID = v.CollapseID
		payloadObj = map[string]any{
			"aps":    map[string]any{"content-available": 1},
			"action": v.Action,
		}
		if v.CascadeID != "" {
			payloadObj["cascade_id"] = v.CascadeID
		}
		if v.NodeID != "" {
			payloadObj["node_id"] = v.NodeID
		}
		if v.EventID != "" {
			payloadObj["event_id"] = v.EventID
		}
		if v.GatewayID != "" {
			payloadObj["gateway_id"] = v.GatewayID
		}

	case APNsLiveActivityRequest:
		deviceToken = v.PushToken
		env = v.Env
		pushType = "liveactivity"
		priority = "10"
		if v.Priority > 0 {
			priority = fmt.Sprintf("%d", v.Priority)
		}
		collapseID = v.CollapseID
		topic = p.bundleID + ".push-type.liveactivity"
		aps := map[string]any{
			"timestamp":     v.Timestamp,
			"event":         v.Event,
			"content-state": v.ContentState,
		}
		if v.StaleDate > 0 {
			aps["stale-date"] = v.StaleDate
		}
		if v.DismissalDate > 0 {
			aps["dismissal-date"] = v.DismissalDate
		}
		if v.AttributesType != "" {
			aps["attributes-type"] = v.AttributesType
		}
		if v.Attributes != nil {
			aps["attributes"] = v.Attributes
		}
		if v.Alert != nil {
			aps["alert"] = v.Alert
		}
		payloadObj = map[string]any{"aps": aps}

	default:
		return nil, fmt.Errorf("unsupported direct apns payload type for path %s", path)
	}

	if strings.TrimSpace(deviceToken) == "" {
		return &APNsRelayResponse{OK: false, Status: http.StatusBadRequest, Reason: "MissingDeviceToken", Source: "apns"}, nil
	}

	jwtToken, err := p.bearerToken(now)
	if err != nil {
		return nil, fmt.Errorf("sign apns jwt: %w", err)
	}
	payloadBytes, err := json.Marshal(payloadObj)
	if err != nil {
		return nil, fmt.Errorf("marshal apns payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointForEnv(env, deviceToken), bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create direct apns request: %w", err)
	}
	req.Header.Set("authorization", "bearer "+jwtToken)
	req.Header.Set("apns-topic", topic)
	req.Header.Set("apns-push-type", pushType)
	req.Header.Set("apns-priority", priority)
	req.Header.Set("content-type", "application/json")
	if collapseID != "" {
		req.Header.Set("apns-collapse-id", collapseID)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("direct apns request: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))

	out := &APNsRelayResponse{
		OK:     resp.StatusCode == http.StatusOK,
		Status: resp.StatusCode,
		APNsID: strings.TrimSpace(resp.Header.Get("apns-id")),
		Source: "apns",
	}
	if !out.OK {
		var apnsErr struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(respBody, &apnsErr)
		out.Reason = strings.TrimSpace(apnsErr.Reason)
		if resp.StatusCode == http.StatusGone || isPermanentTokenRejection(out.Reason) {
			out.Unregistered = true
		}
	}
	return out, nil
}
