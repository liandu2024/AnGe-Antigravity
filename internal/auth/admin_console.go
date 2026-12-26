package auth

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
)

const (
	// AdminSessionCookieName stores the long-lived HMAC-signed admin session cookie.
	AdminSessionCookieName = "mgy_admin_sess"
	// AdminSessionHeaderName carries the in-memory admin session token inside E2EE RPC tunnels where cookies are omitted.
	AdminSessionHeaderName = "X-Admin-Session"
	// AdminSessionMaxAge keeps the administrator logged in persistently across browser restarts (365 days).
	AdminSessionMaxAge = 86400 * 365
	// AdminConsoleConfigFilename is stored under the Multigravity data dir (~/.multigravity/) with mode 0600.
	AdminConsoleConfigFilename = "admin_console.json"

	adminPBKDF2Iterations = 120000
	adminPBKDF2KeyLen     = 32
	adminMinPasswordRunes = 4
)

// AdminConsoleConfig represents the persisted configuration of the standalone /admin console.
type AdminConsoleConfig struct {
	PasswordHash       string    `json:"password_hash,omitempty"`
	PasswordSalt       string    `json:"password_salt,omitempty"`
	PasswordVersion    int       `json:"password_version,omitempty"`
	SessionSecret      string    `json:"session_secret,omitempty"`
	PublicURL          string    `json:"public_url,omitempty"`
	PublicURLCleared   bool      `json:"public_url_cleared,omitempty"`
	DDNSHost           string    `json:"ddns_host,omitempty"`
	DDNSHostCleared    bool      `json:"ddns_host_cleared,omitempty"`
	LANHost            string    `json:"lan_host,omitempty"`
	LANHostCleared     bool      `json:"lan_host_cleared,omitempty"`
	PreferPublicDirect bool      `json:"prefer_public_direct"`
	QRCompatMode       string    `json:"qr_compat_mode,omitempty"` // "compat" (default) | "e2ee"
	AntigravityEnabled *bool     `json:"antigravityEnabled,omitempty"`
	ChatGPTEnabled     *bool     `json:"chatgptEnabled,omitempty"`
	DefaultEngine      string    `json:"defaultEngine,omitempty"` // "antigravity" | "chatgpt"
	CodexBinPath       string    `json:"codexBinPath,omitempty"`
	UpdatedAt          time.Time `json:"updated_at,omitempty"`
}

// AdminConsole manages password setup, persistent cookie sessions, dynamic network config,
// multi-engine preflight/toggle state, and Android high-compatibility QR pairing for /admin.
type AdminConsole struct {
	mu          sync.RWMutex
	callbackMu  sync.Mutex
	configPath  string
	authHandler *AuthHandler
	gatewayPort int
	version     string
	cfg         AdminConsoleConfig
	// Digest of the last version actually loaded or committed. A snapshot taken
	// after an engine preflight alone cannot detect edits during the preflight.
	savedConfigHash        [32]byte
	fieldVer               map[string]uint64
	limiter                *RateLimiter
	envUpdater             func(map[string]string) (string, error)
	testBeforeConfigRename func()
	preflightFn            EnginePreflightFunc
	takeoverFn             EngineTakeoverFunc
	onEngineChanged        EngineConfigChangedFunc
	engineGen              uint64
	lastAppliedEngineGen   uint64
}

type adminSessionPayload struct {
	V   int   `json:"v"`
	IAT int64 `json:"iat"`
	EXP int64 `json:"exp"`
}

// NewAdminConsole initializes the admin console backed by `<dataDir>/admin_console.json`.
// It intentionally does NOT create a default password file on first boot so users can complete
// the two-step password initialization on first visit to /admin.
func NewAdminConsole(dataDir string, authHandler *AuthHandler, gatewayPort int, version string) (*AdminConsole, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.GetDataDir()
	}
	if gatewayPort <= 0 && authHandler != nil {
		gatewayPort = authHandler.Port()
	}
	if gatewayPort <= 0 {
		gatewayPort = 58900
	}

	ac := &AdminConsole{
		configPath:  filepath.Join(dataDir, AdminConsoleConfigFilename),
		authHandler: authHandler,
		gatewayPort: gatewayPort,
		version:     strings.TrimSpace(version),
		cfg: AdminConsoleConfig{
			PreferPublicDirect: true,
			QRCompatMode:       "compat",
		},
		fieldVer:   make(map[string]uint64),
		limiter:    NewRateLimiter(),
		envUpdater: config.UpdateEnvVariables,
	}

	if data, err := os.ReadFile(ac.configPath); err == nil {
		ac.savedConfigHash = sha256.Sum256(data)
		var loaded AdminConsoleConfig
		if err := json.Unmarshal(data, &loaded); err == nil {
			if loaded.QRCompatMode == "" {
				loaded.QRCompatMode = "compat"
			}
			_, healedCfg, healed, _ := NormalizeEngineConfig(loaded, true)
			ac.cfg = healedCfg
			if healed {
				_ = ac.saveLocked()
			}
		}
	}

	ac.applySavedRuntimeConfigLocked()
	return ac, nil
}

// Close releases background rate-limiter resources.
func (ac *AdminConsole) Close() {
	if ac != nil && ac.limiter != nil {
		ac.limiter.Close()
	}
}

func (ac *AdminConsole) isInitializedLocked() bool {
	return strings.TrimSpace(ac.cfg.PasswordHash) != "" && strings.TrimSpace(ac.cfg.PasswordSalt) != ""
}

func (ac *AdminConsole) effectivePublicURLLocked(cfg AdminConsoleConfig) string {
	if pub := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/"); pub != "" {
		return pub
	}
	if cfg.PublicURLCleared {
		return ""
	}
	if ac.authHandler != nil {
		if pub := strings.TrimRight(strings.TrimSpace(ac.authHandler.PublicURL()), "/"); pub != "" {
			return pub
		}
	}
	if raw := strings.TrimSpace(os.Getenv("MULTIGRAVITY_PUBLIC_URL")); raw != "" {
		if norm, _, err := normalizePublicURL(raw); err == nil && norm != "" {
			return norm
		}
	}
	return ""
}

func (ac *AdminConsole) effectiveDDNSHostLocked(cfg AdminConsoleConfig) string {
	if d := strings.TrimSpace(cfg.DDNSHost); d != "" {
		return d
	}
	if cfg.DDNSHostCleared {
		return ""
	}
	if pub := strings.TrimSpace(cfg.PublicURL); pub != "" {
		if _, hostOnly, err := normalizePublicURL(pub); err == nil && hostOnly != "" {
			return hostOnly
		}
	}
	if ac.authHandler != nil {
		if d := strings.TrimSpace(ac.authHandler.DDNSHost()); d != "" {
			return d
		}
	}
	return strings.TrimSpace(os.Getenv("DDNS_HOST"))
}

func (ac *AdminConsole) effectiveLANHostLocked(cfg AdminConsoleConfig) string {
	if lan := strings.TrimSpace(cfg.LANHost); lan != "" {
		return lan
	}
	if cfg.LANHostCleared {
		return ""
	}
	if ac.authHandler != nil {
		return strings.TrimSpace(ac.authHandler.LANHost())
	}
	return ""
}

func cloneFieldVersions(src map[string]uint64) map[string]uint64 {
	out := make(map[string]uint64, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (ac *AdminConsole) applySavedRuntimeConfigLocked() {
	if ac.authHandler == nil {
		return
	}
	effPub := ac.effectivePublicURLLocked(ac.cfg)
	effDDNS := ac.effectiveDDNSHostLocked(ac.cfg)
	effLAN := ac.effectiveLANHostLocked(ac.cfg)

	if ac.cfg.LANHost != "" || ac.cfg.LANHostCleared || ac.cfg.DDNSHost != "" || ac.cfg.DDNSHostCleared || ac.cfg.PublicURL != "" || ac.cfg.PublicURLCleared {
		ac.authHandler.SetEndpoints(effLAN, effDDNS)
		if ac.cfg.LANHost != "" {
			_ = os.Setenv("MULTIGRAVITY_LAN_IPV4", effLAN)
		} else if ac.cfg.LANHostCleared {
			_ = os.Setenv("MULTIGRAVITY_LAN_IPV4", "")
		}
		if ac.cfg.DDNSHost != "" {
			_ = os.Setenv("DDNS_HOST", effDDNS)
		} else if ac.cfg.DDNSHostCleared {
			_ = os.Setenv("DDNS_HOST", "")
		}
	}
	if effPub != "" {
		ac.authHandler.SetPublicAccess(effPub, ac.cfg.PreferPublicDirect)
		if !ac.cfg.DDNSHostCleared && strings.TrimSpace(ac.cfg.DDNSHost) == "" {
			if _, hostOnly, err := normalizePublicURL(effPub); err == nil && hostOnly != "" {
				_ = os.Setenv("DDNS_HOST", hostOnly)
			}
		}
		ensureEnvAllowedOrigin(effPub)
	} else if ac.cfg.PublicURLCleared {
		ac.authHandler.SetPublicAccess("", ac.cfg.PreferPublicDirect)
		_ = os.Setenv("MULTIGRAVITY_PUBLIC_URL", "")
	} else {
		ac.authHandler.SetPublicAccess(ac.authHandler.PublicURL(), ac.cfg.PreferPublicDirect)
	}
}

func (ac *AdminConsole) saveLocked() error {
	origID, origBytes, errCap := config.CaptureEnvFileIdentity(ac.configPath)
	if errCap != nil {
		return errCap
	}
	if origID.SHA256 != ac.savedConfigHash {
		return config.ErrEnvConcurrentConflict
	}
	resolvedPath := origID.ResolvedPath
	if resolvedPath == "" {
		resolvedPath = filepath.Clean(ac.configPath)
	}
	writeDir := filepath.Dir(resolvedPath)
	if err := os.MkdirAll(writeDir, 0700); err != nil {
		return err
	}
	targetMode := os.FileMode(0600)
	if origID.Exists && origID.Mode != 0 {
		targetMode = origID.Mode
	}
	data, err := json.MarshalIndent(ac.cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmpFile, err := os.CreateTemp(writeDir, AdminConsoleConfigFilename+".tmp.*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Chmod(targetMode); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	now, raw, err := config.CaptureEnvFileIdentity(ac.configPath)
	if err != nil || !envIdentitiesMatch(origID, origBytes, now, raw) {
		_ = os.Remove(tmpPath)
		if err != nil {
			return err
		}
		return config.ErrEnvConcurrentConflict
	}
	if err := os.Rename(tmpPath, resolvedPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	ac.savedConfigHash = sha256.Sum256(data)
	return nil
}

// pbkdf2SHA256 derives key material per RFC 2898 using HMAC-SHA256 from Go stdlib only.
func pbkdf2SHA256(password, salt []byte, iterations, keyLen int) []byte {
	const hashLen = 32
	numBlocks := (keyLen + hashLen - 1) / hashLen
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		prf := hmac.New(sha256.New, password)
		_, _ = prf.Write(salt)
		var be [4]byte
		be[0] = byte(block >> 24)
		be[1] = byte(block >> 16)
		be[2] = byte(block >> 8)
		be[3] = byte(block)
		_, _ = prf.Write(be[:])
		u := prf.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)

		for i := 2; i <= iterations; i++ {
			prf.Reset()
			_, _ = prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func hashAdminPassword(password string, salt []byte) string {
	dk := pbkdf2SHA256([]byte(password), salt, adminPBKDF2Iterations, adminPBKDF2KeyLen)
	return hex.EncodeToString(dk)
}

func verifyAdminPassword(password, saltHex, hashHex string) bool {
	salt, err1 := hex.DecodeString(strings.TrimSpace(saltHex))
	want, err2 := hex.DecodeString(strings.TrimSpace(hashHex))
	if err1 != nil || err2 != nil || len(salt) == 0 || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, adminPBKDF2Iterations, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func randomHexBytes(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (ac *AdminConsole) issueSessionTokenLocked() (string, error) {
	if strings.TrimSpace(ac.cfg.SessionSecret) == "" {
		sec, err := randomHexBytes(32)
		if err != nil {
			return "", err
		}
		ac.cfg.SessionSecret = sec
	}
	secretBytes, err := hex.DecodeString(ac.cfg.SessionSecret)
	if err != nil || len(secretBytes) == 0 {
		sec, err := randomHexBytes(32)
		if err != nil {
			return "", err
		}
		ac.cfg.SessionSecret = sec
		secretBytes, _ = hex.DecodeString(sec)
	}

	now := time.Now().Unix()
	payload := adminSessionPayload{
		V:   ac.cfg.PasswordVersion,
		IAT: now,
		EXP: now + AdminSessionMaxAge,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, secretBytes)
	_, _ = mac.Write([]byte(encoded))
	sig := hex.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (ac *AdminConsole) verifySessionToken(rawToken string) bool {
	if ac == nil {
		return false
	}
	tok := strings.TrimSpace(rawToken)
	if tok == "" {
		return false
	}
	parts := strings.SplitN(tok, ".", 2)
	if len(parts) != 2 {
		return false
	}
	encoded, gotSigHex := parts[0], parts[1]

	ac.mu.RLock()
	initialized := ac.isInitializedLocked()
	secretHex := ac.cfg.SessionSecret
	pwdVer := ac.cfg.PasswordVersion
	ac.mu.RUnlock()

	if !initialized || secretHex == "" {
		return false
	}
	secretBytes, err := hex.DecodeString(secretHex)
	if err != nil || len(secretBytes) == 0 {
		return false
	}
	gotSig, err := hex.DecodeString(gotSigHex)
	if err != nil || len(gotSig) == 0 {
		return false
	}

	mac := hmac.New(sha256.New, secretBytes)
	_, _ = mac.Write([]byte(encoded))
	wantSig := mac.Sum(nil)
	if subtle.ConstantTimeCompare(gotSig, wantSig) != 1 {
		return false
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	var payload adminSessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	if payload.V != pwdVer {
		return false
	}
	if time.Now().Unix() > payload.EXP {
		return false
	}
	return true
}

// HasValidSession validates either the HttpOnly mgy_admin_sess cookie or an X-Admin-Session header.
func (ac *AdminConsole) HasValidSession(r *http.Request) bool {
	if ac == nil || r == nil {
		return false
	}
	if c, err := r.Cookie(AdminSessionCookieName); err == nil && strings.TrimSpace(c.Value) != "" {
		if ac.verifySessionToken(c.Value) {
			return true
		}
	}
	if hdrTok := strings.TrimSpace(r.Header.Get(AdminSessionHeaderName)); hdrTok != "" {
		return ac.verifySessionToken(hdrTok)
	}
	return false
}

func (ac *AdminConsole) verifySessionCookie(r *http.Request) bool {
	return ac.HasValidSession(r)
}

func setAdminSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     AdminSessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
		MaxAge:   AdminSessionMaxAge,
	})
}

func clearAdminSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     AdminSessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
		MaxAge:   -1,
	})
}

func writeAdminJSON(w http.ResponseWriter, status int, v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeAdminError(w http.ResponseWriter, status int, msg string) {
	writeAdminJSON(w, status, map[string]string{"error": msg})
}

func normalizePublicURL(raw string) (normalized string, hostOnly string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, parseErr := url.Parse(s)
	if parseErr != nil {
		return "", "", fmt.Errorf("公网地址格式无效")
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", "", fmt.Errorf("公网地址必须以 http:// 或 https:// 开头")
	}
	if u.User != nil {
		return "", "", fmt.Errorf("公网地址不允许包含用户名或密码")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" || strings.ContainsAny(host, " \t\r\n/\\") {
		return "", "", fmt.Errorf("公网域名或 IP 无效")
	}
	u.Path = ""
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	u.Scheme = scheme
	norm := strings.TrimRight(u.String(), "/")
	return norm, strings.Trim(host, "[]"), nil
}

func normalizeLANHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || strings.TrimSpace(u.Hostname()) == "" {
			return "", fmt.Errorf("局域网地址格式无效")
		}
		s = strings.TrimSpace(u.Hostname())
	} else {
		// Strip accidental path suffix before host:port splitting
		if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
		if h, _, err := net.SplitHostPort(s); err == nil && strings.TrimSpace(h) != "" {
			s = strings.TrimSpace(h)
		}
	}
	s = strings.Trim(s, "[]")
	if s == "" || strings.ContainsAny(s, " \t\r\n/\\?#") {
		return "", fmt.Errorf("局域网 IP 或主机名无效")
	}
	return s, nil
}

func normalizeDDNSHost(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || strings.TrimSpace(u.Hostname()) == "" {
			return "", fmt.Errorf("DDNS 域名格式无效")
		}
		s = strings.TrimSpace(u.Hostname())
	} else {
		if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
		if h, _, err := net.SplitHostPort(s); err == nil && strings.TrimSpace(h) != "" {
			s = strings.TrimSpace(h)
		}
	}
	s = strings.Trim(s, "[]")
	if s == "" || strings.ContainsAny(s, " \t\r\n/\\?#") {
		return "", fmt.Errorf("DDNS 域名无效")
	}
	return s, nil
}

func ensureEnvAllowedOrigin(origin string) {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return
	}
	cur := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS"))
	var items []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(cur, ",") {
		p := strings.TrimRight(strings.TrimSpace(part), "/")
		if p != "" && !seen[strings.ToLower(p)] {
			seen[strings.ToLower(p)] = true
			items = append(items, p)
		}
	}
	if !seen[strings.ToLower(origin)] {
		items = append(items, origin)
		_ = os.Setenv("MULTIGRAVITY_ALLOWED_ORIGINS", strings.Join(items, ","))
	}
}

func computeMergedAllowedOrigins(curRaw, oldOrigin, newOrigin string) string {
	oldLower := strings.ToLower(strings.TrimRight(strings.TrimSpace(oldOrigin), "/"))
	newClean := strings.TrimRight(strings.TrimSpace(newOrigin), "/")
	cur := strings.TrimSpace(curRaw)

	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(cur, ",") {
		p := strings.TrimRight(strings.TrimSpace(part), "/")
		if p == "" {
			continue
		}
		lower := strings.ToLower(p)
		if oldLower != "" && lower == oldLower && strings.ToLower(newClean) != oldLower {
			continue
		}
		if !seen[lower] {
			seen[lower] = true
			out = append(out, p)
		}
	}
	if newClean != "" && !seen[strings.ToLower(newClean)] {
		out = append(out, newClean)
	}
	return strings.Join(out, ",")
}

func mergeAllowedOriginsEnv(oldOrigin, newOrigin string) string {
	return computeMergedAllowedOrigins(os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS"), oldOrigin, newOrigin)
}

type envVarSnapshot struct {
	val     string
	existed bool
}

func captureEnvSnapshot(keys []string) map[string]envVarSnapshot {
	snap := make(map[string]envVarSnapshot, len(keys))
	for _, k := range keys {
		v, ok := os.LookupEnv(k)
		snap[k] = envVarSnapshot{val: v, existed: ok}
	}
	return snap
}

func restoreEnvSnapshot(snap map[string]envVarSnapshot) {
	for k, s := range snap {
		if s.existed {
			_ = os.Setenv(k, s.val)
		} else {
			_ = os.Unsetenv(k)
		}
	}
}

func (ac *AdminConsole) isDefaultEnvUpdater() bool {
	if ac == nil || ac.envUpdater == nil {
		return false
	}
	return reflect.ValueOf(ac.envUpdater).Pointer() == reflect.ValueOf(config.UpdateEnvVariables).Pointer()
}

type customEnvPreSnap struct {
	captured bool
	id       config.EnvFileIdentity
	bytes    []byte
}

func canonicalizeEnvLookupKey(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = filepath.Clean(p)
	dir := filepath.Dir(p)
	if evalDir, err := filepath.EvalSymlinks(dir); err == nil && evalDir != "" {
		return filepath.Join(evalDir, filepath.Base(p))
	}
	return p
}

func envIdentitiesMatch(a config.EnvFileIdentity, aBytes []byte, b config.EnvFileIdentity, bBytes []byte) bool {
	if a.Exists != b.Exists {
		return false
	}
	if !a.Exists {
		return true
	}
	if a.IsSymlink != b.IsSymlink || a.LinkTarget != b.LinkTarget {
		return false
	}
	if a.FileInfo != nil && b.FileInfo != nil && !os.SameFile(a.FileInfo, b.FileInfo) {
		return false
	}
	if a.ModTimeNano != b.ModTimeNano || a.Size != b.Size {
		return false
	}
	return bytes.Equal(aBytes, bBytes)
}

func parseActiveEnvPairs(raw []byte) map[string]string {
	out := make(map[string]string)
	if len(raw) == 0 {
		return out
	}
	for _, rawLine := range strings.Split(string(raw), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if parts := strings.SplitN(line, "=", 2); len(parts) == 2 {
			k := strings.TrimSpace(parts[0])
			if k != "" {
				out[k] = parts[1]
			}
		}
	}
	return out
}

func envBytesContainAppliedUpdate(preExisted bool, preBytes, curBytes []byte, envUpdates map[string]string) bool {
	if len(curBytes) == 0 && (!preExisted || len(preBytes) > 0) {
		return true
	}
	preMap := parseActiveEnvPairs(preBytes)
	curMap := parseActiveEnvPairs(curBytes)
	for k, wantVal := range envUpdates {
		if gotVal, ok := curMap[k]; ok && gotVal == wantVal {
			if !preExisted || preMap[k] != wantVal {
				return true
			}
		}
	}
	return false
}

func restoreMissingConfigFileOnly(path string, origExisted bool, origBytes []byte) {
	if !origExisted || strings.TrimSpace(path) == "" {
		return
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(path), AdminConsoleConfigFilename+".rollback.*")
	if err != nil {
		return
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(origBytes); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return
	}
	_ = tmpFile.Chmod(0600)
	_ = tmpFile.Close()
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err := os.Rename(tmpPath, path); err != nil {
			_ = os.Remove(tmpPath)
		}
	} else {
		_ = os.Remove(tmpPath)
	}
}

func cloneAdminConsoleConfig(src AdminConsoleConfig) AdminConsoleConfig {
	dst := src
	if src.AntigravityEnabled != nil {
		dst.AntigravityEnabled = boolPtr(*src.AntigravityEnabled)
	}
	if src.ChatGPTEnabled != nil {
		dst.ChatGPTEnabled = boolPtr(*src.ChatGPTEnabled)
	}
	return dst
}

func (ac *AdminConsole) dispatchEngineChanged(targetGen uint64) {
	if targetGen == 0 {
		return
	}
	ac.callbackMu.Lock()
	defer ac.callbackMu.Unlock()

	ac.mu.RLock()
	latestGen := ac.engineGen
	latestCfg, _, _, _ := NormalizeEngineConfig(ac.cfg, true)
	fn := ac.onEngineChanged
	ac.mu.RUnlock()

	if fn == nil || latestGen == 0 || ac.lastAppliedEngineGen >= latestGen {
		return
	}
	ac.lastAppliedEngineGen = latestGen
	fn(latestCfg)
}

func isHostLoopbackOrPrivate(host string) bool {
	h := strings.Trim(strings.TrimSpace(host), "[]")
	if h == "" || strings.EqualFold(h, "localhost") || strings.HasSuffix(strings.ToLower(h), ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	return false
}

func detectSuggestedPublicURL(r *http.Request, ddnsHost string) string {
	for _, envName := range []string{"MULTIGRAVITY_PUBLIC_URL", "MGY_PUBLIC_URL", "PUBLIC_URL"} {
		if raw := strings.TrimSpace(os.Getenv(envName)); raw != "" {
			if norm, hostOnly, err := normalizePublicURL(raw); err == nil && norm != "" && !isHostLoopbackOrPrivate(hostOnly) {
				return norm
			}
		}
	}
	for _, envName := range []string{"MULTIGRAVITY_ALLOWED_ORIGINS", "ALLOWED_ORIGINS"} {
		for _, item := range strings.Split(os.Getenv(envName), ",") {
			if norm, hostOnly, err := normalizePublicURL(item); err == nil && norm != "" && !isHostLoopbackOrPrivate(hostOnly) {
				return norm
			}
		}
	}
	if ddnsHost != "" && !isHostLoopbackOrPrivate(ddnsHost) {
		if norm, _, err := normalizePublicURL(ddnsHost); err == nil && norm != "" {
			return norm
		}
	}
	if envDDNS := strings.TrimSpace(os.Getenv("DDNS_HOST")); envDDNS != "" && !isHostLoopbackOrPrivate(envDDNS) {
		if norm, _, err := normalizePublicURL(envDDNS); err == nil && norm != "" {
			return norm
		}
	}
	if r != nil {
		effHost := EffectiveRequestHost(r)
		if effHost == "" {
			effHost = strings.TrimSpace(r.Host)
		}
		if effHost != "" {
			hostname := effHost
			if h, _, err := net.SplitHostPort(hostname); err == nil {
				hostname = h
			}
			if !isHostLoopbackOrPrivate(hostname) {
				scheme := "http://"
				if IsHTTPSRequest(r) {
					scheme = "https://"
				}
				if norm, _, err := normalizePublicURL(scheme + effHost); err == nil && norm != "" {
					return norm
				}
			}
		}
	}
	return ""
}

func (ac *AdminConsole) canSetupFromRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_ALLOW_REMOTE_ADMIN_SETUP"))); v == "1" || v == "true" || v == "yes" {
		return true
	}
	if adminTok := strings.TrimSpace(GetAdminToken()); adminTok != "" && ConstantTimeTokenEquals(BearerToken(r), adminTok) {
		return true
	}
	if IsProxiedRequest(r) {
		return false
	}
	return IsLoopbackAddr(r.RemoteAddr) || IsPrivateLANAddr(r.RemoteAddr)
}

// HandleHTTP serves all `/api/v1/admin/*` endpoints with independent password session auth.
func (ac *AdminConsole) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	if ac == nil {
		writeAdminError(w, http.StatusServiceUnavailable, "admin console disabled")
		return
	}
	setJSONReadDeadline(w)

	switch r.URL.Path {
	case "/api/v1/admin/status":
		ac.handleStatus(w, r)
	case "/api/v1/admin/setup":
		ac.handleSetup(w, r)
	case "/api/v1/admin/login":
		ac.handleLogin(w, r)
	case "/api/v1/admin/logout":
		ac.handleLogout(w, r)
	case "/api/v1/admin/password":
		ac.handleChangePassword(w, r)
	case "/api/v1/admin/config":
		ac.handleConfig(w, r)
	case "/api/v1/admin/engines/preflight":
		ac.handleEnginesPreflight(w, r)
	case "/api/v1/admin/engines/chatgpt/takeover":
		ac.handleChatGPTTakeover(w, r)
	case "/api/v1/admin/pair":
		ac.handlePair(w, r)
	default:
		if strings.HasPrefix(r.URL.Path, "/api/v1/admin/devices/") {
			ac.handleDeleteDevice(w, r)
			return
		}
		http.NotFound(w, r)
	}
}

func (ac *AdminConsole) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	ac.mu.RLock()
	initialized := ac.isInitializedLocked()
	ac.mu.RUnlock()

	authed := initialized && ac.verifySessionCookie(r)
	gwName := ""
	if ac.authHandler != nil {
		_, gwName = ac.authHandler.GatewayIdentity()
	}
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"initialized":   initialized,
		"authenticated": authed,
		"setup_allowed": initialized || ac.canSetupFromRequest(r),
		"version":       ac.version,
		"port":          ac.gatewayPort,
		"gateway_name":  gwName,
	})
}

func (ac *AdminConsole) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !CookieWriteCSRFOK(r) {
		writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
		return
	}
	if !ac.canSetupFromRequest(r) {
		writeAdminError(w, http.StatusForbidden, "出于安全限制，请在本机或私网直连打开 /admin 完成首次管理员密码初始化（或携带 MULTIGRAVITY_ADMIN_TOKEN）")
		return
	}
	rateKey := RateLimitKeyIP(ExtractClientIP(r))
	if ac.limiter != nil && !ac.limiter.Allow("admin-setup:"+rateKey, 10, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeAdminError(w, http.StatusTooManyRequests, "操作过于频繁，请稍后再试")
		return
	}

	var req struct {
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "请求参数无效")
		return
	}

	// 仅限制长度 >= 4 位，不强制任何大小写或特殊字符策略
	if utf8.RuneCountInString(req.Password) < adminMinPasswordRunes {
		writeAdminError(w, http.StatusBadRequest, "密码长度至少需要 4 位")
		return
	}
	if req.Password != req.ConfirmPassword {
		writeAdminError(w, http.StatusBadRequest, "两次输入的密码不一致")
		return
	}

	saltBytes := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, saltBytes); err != nil {
		writeAdminError(w, http.StatusInternalServerError, "无法生成随机盐")
		return
	}
	saltHex := hex.EncodeToString(saltBytes)
	hashHex := hashAdminPassword(req.Password, saltBytes)

	ac.mu.Lock()
	if ac.isInitializedLocked() {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusConflict, "管理员密码已初始化，请直接登录")
		return
	}
	previous := ac.cfg
	ac.cfg.PasswordSalt = saltHex
	ac.cfg.PasswordHash = hashHex
	ac.cfg.PasswordVersion = 1
	ac.cfg.UpdatedAt = time.Now()
	token, err := ac.issueSessionTokenLocked()
	if err == nil {
		err = ac.saveLocked()
	}
	if err != nil {
		ac.cfg = previous
	}
	ac.mu.Unlock()

	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存管理员配置失败: %v", err))
		return
	}

	setAdminSessionCookie(w, r, token)
	resp := map[string]any{
		"ok":            true,
		"initialized":   true,
		"authenticated": true,
	}
	if e2ee.IsE2EEDecrypted(r.Context()) {
		resp["session_token"] = token
	}
	writeAdminJSON(w, http.StatusOK, resp)
}

func (ac *AdminConsole) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !CookieWriteCSRFOK(r) {
		writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
		return
	}
	rateKey := RateLimitKeyIP(ExtractClientIP(r))
	if ac.limiter != nil && !ac.limiter.Allow("admin-login:"+rateKey, 10, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeAdminError(w, http.StatusTooManyRequests, "登录尝试过于频繁，请 1 分钟后再试")
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "请求参数无效")
		return
	}

	ac.mu.Lock()
	if !ac.isInitializedLocked() {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusConflict, "请先初始化管理员密码")
		return
	}
	ok := verifyAdminPassword(req.Password, ac.cfg.PasswordSalt, ac.cfg.PasswordHash)
	if !ok {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusUnauthorized, "密码不正确")
		return
	}
	previous := ac.cfg
	var saveNeeded bool
	if strings.TrimSpace(ac.cfg.SessionSecret) == "" {
		saveNeeded = true
	}
	token, err := ac.issueSessionTokenLocked()
	if err == nil && saveNeeded {
		err = ac.saveLocked()
	}
	if err != nil {
		ac.cfg = previous
	}
	ac.mu.Unlock()

	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("签发会话失败: %v", err))
		return
	}

	setAdminSessionCookie(w, r, token)
	resp := map[string]any{
		"ok":            true,
		"authenticated": true,
	}
	if e2ee.IsE2EEDecrypted(r.Context()) {
		resp["session_token"] = token
	}
	writeAdminJSON(w, http.StatusOK, resp)
}

func (ac *AdminConsole) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !CookieWriteCSRFOK(r) {
		writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
		return
	}
	clearAdminSessionCookie(w, r)
	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"authenticated": false,
	})
}

func (ac *AdminConsole) requireAuthenticated(w http.ResponseWriter, r *http.Request, checkCSRF bool) bool {
	hasExplicitAdminHeader := r != nil && strings.TrimSpace(r.Header.Get(AdminSessionHeaderName)) != ""
	if checkCSRF {
		if (!hasExplicitAdminHeader && !CookieWriteCSRFOK(r)) || (hasExplicitAdminHeader && (r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "") && !CookieWriteCSRFOK(r)) {
			writeAdminError(w, http.StatusForbidden, "跨站请求已被拒绝")
			return false
		}
	}
	if !ac.HasValidSession(r) {
		writeAdminError(w, http.StatusUnauthorized, "未登录或登录态已失效，请重新输入管理密码")
		return false
	}
	return true
}

func (ac *AdminConsole) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, true) {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeAdminError(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	if utf8.RuneCountInString(req.NewPassword) < adminMinPasswordRunes {
		writeAdminError(w, http.StatusBadRequest, "新密码长度至少需要 4 位")
		return
	}
	if req.NewPassword != req.ConfirmPassword {
		writeAdminError(w, http.StatusBadRequest, "两次输入的新密码不一致")
		return
	}

	saltBytes := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, saltBytes); err != nil {
		writeAdminError(w, http.StatusInternalServerError, "无法生成随机盐")
		return
	}
	saltHex := hex.EncodeToString(saltBytes)
	hashHex := hashAdminPassword(req.NewPassword, saltBytes)

	ac.mu.Lock()
	if !verifyAdminPassword(req.CurrentPassword, ac.cfg.PasswordSalt, ac.cfg.PasswordHash) {
		ac.mu.Unlock()
		writeAdminError(w, http.StatusUnauthorized, "当前密码不正确")
		return
	}
	previous := ac.cfg
	ac.cfg.PasswordSalt = saltHex
	ac.cfg.PasswordHash = hashHex
	ac.cfg.PasswordVersion++
	if ac.cfg.PasswordVersion <= 0 {
		ac.cfg.PasswordVersion = 1
	}
	ac.cfg.UpdatedAt = time.Now()
	token, err := ac.issueSessionTokenLocked()
	if err == nil {
		err = ac.saveLocked()
	}
	if err != nil {
		ac.cfg = previous
	}
	ac.mu.Unlock()

	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("修改密码失败: %v", err))
		return
	}

	setAdminSessionCookie(w, r, token)
	resp := map[string]any{
		"ok": true,
	}
	if e2ee.IsE2EEDecrypted(r.Context()) {
		resp["session_token"] = token
	}
	writeAdminJSON(w, http.StatusOK, resp)
}

type adminDeviceView struct {
	DeviceID   string    `json:"device_id"`
	DeviceName string    `json:"device_name"`
	Platform   string    `json:"platform"`
	LastSeenIP string    `json:"last_seen_ip"`
	LastSeenAt time.Time `json:"last_seen_at"`
	CreatedAt  time.Time `json:"created_at"`
	E2EEReady  bool      `json:"e2ee_ready"`
}

func (ac *AdminConsole) listDeviceViews() []adminDeviceView {
	if ac.authHandler == nil {
		return []adminDeviceView{}
	}
	raw := ac.authHandler.ListPairedDevices()
	out := make([]adminDeviceView, 0, len(raw))
	for _, d := range raw {
		out = append(out, adminDeviceView{
			DeviceID:   d.DeviceID,
			DeviceName: d.DeviceName,
			Platform:   d.Platform,
			LastSeenIP: d.LastSeenIP,
			LastSeenAt: d.LastSeenAt,
			CreatedAt:  d.CreatedAt,
			E2EEReady:  d.E2EEReady,
		})
	}
	return out
}

func (ac *AdminConsole) buildConfigSnapshot(r *http.Request) map[string]any {
	ac.mu.RLock()
	cfg := ac.cfg
	effPub := ac.effectivePublicURLLocked(cfg)
	effDDNS := ac.effectiveDDNSHostLocked(cfg)
	effLAN := ac.effectiveLANHostLocked(cfg)
	ac.mu.RUnlock()

	ifaces := DetectAllLANInterfaces(ac.gatewayPort)
	lanHost := effLAN
	if lanHost == "" && !cfg.LANHostCleared && len(ifaces) > 0 {
		lanHost = ifaces[0].IP
	}

	lanURL := ""
	if cleanLAN := strings.Trim(lanHost, "[]"); cleanLAN != "" {
		lanURL = formatPairingEndpointURL(cleanLAN, ac.gatewayPort, false)
	}

	gwID, gwName := "", ""
	if ac.authHandler != nil {
		gwID, gwName = ac.authHandler.GatewayIdentity()
	}

	detectedPublicURL := detectSuggestedPublicURL(r, effDDNS)
	savedPublicURL := effPub
	compatMode := strings.ToLower(strings.TrimSpace(cfg.QRCompatMode))
	if compatMode != "e2ee" {
		compatMode = "compat"
	}

	engineCfg, _, _, _ := NormalizeEngineConfig(cfg, true)
	ctx := r.Context()
	preflight := ac.runPreflightSnapshot(ctx, "", engineCfg.CodexBinPath)

	return map[string]any{
		"public_url":           savedPublicURL,
		"detected_public_url":  detectedPublicURL,
		"ddns_host":            effDDNS,
		"lan_host":             lanHost,
		"lan_url":              lanURL,
		"prefer_public_direct": cfg.PreferPublicDirect,
		"qr_compat_mode":       compatMode,
		"interfaces":           ifaces,
		"devices":              ac.listDeviceViews(),
		"port":                 ac.gatewayPort,
		"version":              ac.version,
		"gateway_id":           gwID,
		"gateway_name":         gwName,
		"engines":              engineCfg,
		"preflight":            preflight,
	}
}

type adminConfigPatch struct {
	PublicURL          *string
	normPublicURL      string
	normHostOnly       string
	DDNSHost           *string
	normDDNSHost       string
	LANHost            *string
	normLANHost        string
	PreferPublicDirect *bool
	QRCompatMode       *string
	normQRCompatMode   string

	AntigravityEnabled *bool
	ChatGPTEnabled     *bool
	DefaultEngine      *string
	normDefaultEngine  string
	CodexBinPath       *string
	normCodexBinPath   string

	hasNetworkField bool
	hasEngineField  bool
}

func mergePatchOntoConfig(base AdminConsoleConfig, patch adminConfigPatch) (AdminConsoleConfig, EngineRuntimeConfig, int, map[string]any) {
	cand := cloneAdminConsoleConfig(base)
	if patch.PublicURL != nil {
		cand.PublicURL = patch.normPublicURL
		cand.PublicURLCleared = patch.normPublicURL == ""
		if patch.DDNSHost == nil && patch.normPublicURL != "" {
			cand.DDNSHost = patch.normHostOnly
			cand.DDNSHostCleared = false
		}
	}
	if patch.DDNSHost != nil {
		cand.DDNSHost = patch.normDDNSHost
		cand.DDNSHostCleared = patch.normDDNSHost == ""
	}
	if patch.LANHost != nil {
		cand.LANHost = patch.normLANHost
		cand.LANHostCleared = patch.normLANHost == ""
	}
	if patch.PreferPublicDirect != nil {
		cand.PreferPublicDirect = *patch.PreferPublicDirect
	}
	if patch.QRCompatMode != nil {
		if patch.normQRCompatMode != "" {
			cand.QRCompatMode = patch.normQRCompatMode
		}
	}
	if cand.QRCompatMode == "" {
		cand.QRCompatMode = "compat"
	}

	if !patch.hasEngineField {
		rt, _, _, _ := NormalizeEngineConfig(cand, true)
		return cand, rt, 0, nil
	}

	if patch.AntigravityEnabled != nil {
		cand.AntigravityEnabled = boolPtr(*patch.AntigravityEnabled)
	}
	if patch.ChatGPTEnabled != nil {
		cand.ChatGPTEnabled = boolPtr(*patch.ChatGPTEnabled)
	}
	if patch.DefaultEngine != nil {
		cand.DefaultEngine = patch.normDefaultEngine
	}
	if patch.CodexBinPath != nil {
		cand.CodexBinPath = patch.normCodexBinPath
	}

	agy := true
	if cand.AntigravityEnabled != nil {
		agy = *cand.AntigravityEnabled
	}
	chatgpt := false
	if cand.ChatGPTEnabled != nil {
		chatgpt = *cand.ChatGPTEnabled
	}
	if !agy && !chatgpt {
		return AdminConsoleConfig{}, EngineRuntimeConfig{}, http.StatusBadRequest, map[string]any{
			"code":  ErrCodeAtLeastOneEngineRequired,
			"error": ErrAtLeastOneEngineRequired.Error(),
		}
	}
	if patch.DefaultEngine != nil && patch.normDefaultEngine != "" {
		if (patch.normDefaultEngine == EngineAntigravity && !agy) || (patch.normDefaultEngine == EngineChatGPT && !chatgpt) {
			return AdminConsoleConfig{}, EngineRuntimeConfig{}, http.StatusBadRequest, map[string]any{
				"code":  "invalid_default_engine",
				"error": "默认平台必须处于启用状态",
			}
		}
	}

	nextEngineCfg, normalizedCand, _, normErr := NormalizeEngineConfig(cand, false)
	if normErr != nil {
		return AdminConsoleConfig{}, EngineRuntimeConfig{}, http.StatusBadRequest, map[string]any{
			"code":  ErrCodeAtLeastOneEngineRequired,
			"error": ErrAtLeastOneEngineRequired.Error(),
		}
	}
	cand.AntigravityEnabled = boolPtr(nextEngineCfg.AntigravityEnabled)
	cand.ChatGPTEnabled = boolPtr(nextEngineCfg.ChatGPTEnabled)
	cand.DefaultEngine = normalizedCand.DefaultEngine
	cand.CodexBinPath = normalizedCand.CodexBinPath
	return cand, nextEngineCfg, 0, nil
}

func (ac *AdminConsole) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if !ac.requireAuthenticated(w, r, false) {
			return
		}
		writeAdminJSON(w, http.StatusOK, ac.buildConfigSnapshot(r))

	case http.MethodPost:
		if !ac.requireAuthenticated(w, r, true) {
			return
		}
		rawBody, err := io.ReadAll(io.LimitReader(r.Body, 32*1024))
		if err != nil {
			writeAdminError(w, http.StatusBadRequest, "配置请求体无效")
			return
		}
		var rawKeys map[string]json.RawMessage
		if err := json.Unmarshal(rawBody, &rawKeys); err != nil || rawKeys == nil {
			writeAdminError(w, http.StatusBadRequest, "配置请求体无效")
			return
		}
		type enginePatchFields struct {
			AntigravityEnabled *bool   `json:"antigravityEnabled"`
			ChatGPTEnabled     *bool   `json:"chatgptEnabled"`
			DefaultEngine      *string `json:"defaultEngine"`
			CodexBinPath       *string `json:"codexBinPath"`
		}
		var req struct {
			PublicURL          *string            `json:"public_url"`
			DDNSHost           *string            `json:"ddns_host"`
			LANHost            *string            `json:"lan_host"`
			PreferPublicDirect *bool              `json:"prefer_public_direct"`
			PreferDirect       *bool              `json:"prefer_direct"`
			QRCompatMode       *string            `json:"qr_compat_mode"`
			QRMode             *string            `json:"qr_mode"`
			AntigravityEnabled *bool              `json:"antigravityEnabled"`
			ChatGPTEnabled     *bool              `json:"chatgptEnabled"`
			DefaultEngine      *string            `json:"defaultEngine"`
			CodexBinPath       *string            `json:"codexBinPath"`
			Engines            *enginePatchFields `json:"engines"`
		}
		if err := json.Unmarshal(rawBody, &req); err != nil {
			writeAdminError(w, http.StatusBadRequest, "配置请求体无效")
			return
		}
		if req.PreferPublicDirect == nil && req.PreferDirect != nil {
			req.PreferPublicDirect = req.PreferDirect
		}
		if req.QRCompatMode == nil && req.QRMode != nil {
			req.QRCompatMode = req.QRMode
		}
		if req.Engines != nil {
			if req.AntigravityEnabled == nil {
				req.AntigravityEnabled = req.Engines.AntigravityEnabled
			}
			if req.ChatGPTEnabled == nil {
				req.ChatGPTEnabled = req.Engines.ChatGPTEnabled
			}
			if req.DefaultEngine == nil {
				req.DefaultEngine = req.Engines.DefaultEngine
			}
			if req.CodexBinPath == nil {
				req.CodexBinPath = req.Engines.CodexBinPath
			}
		}

		patch := adminConfigPatch{
			PublicURL:          req.PublicURL,
			DDNSHost:           req.DDNSHost,
			LANHost:            req.LANHost,
			PreferPublicDirect: req.PreferPublicDirect,
			QRCompatMode:       req.QRCompatMode,
			AntigravityEnabled: req.AntigravityEnabled,
			ChatGPTEnabled:     req.ChatGPTEnabled,
			DefaultEngine:      req.DefaultEngine,
			CodexBinPath:       req.CodexBinPath,
		}
		if patch.PublicURL != nil {
			normPub, hostOnly, err := normalizePublicURL(*patch.PublicURL)
			if err != nil {
				writeAdminError(w, http.StatusBadRequest, err.Error())
				return
			}
			patch.normPublicURL = normPub
			patch.normHostOnly = hostOnly
			patch.hasNetworkField = true
		}
		if patch.DDNSHost != nil {
			normDDNS, err := normalizeDDNSHost(*patch.DDNSHost)
			if err != nil {
				writeAdminError(w, http.StatusBadRequest, err.Error())
				return
			}
			patch.normDDNSHost = normDDNS
			patch.hasNetworkField = true
		}
		if patch.LANHost != nil {
			normLAN, err := normalizeLANHost(*patch.LANHost)
			if err != nil {
				writeAdminError(w, http.StatusBadRequest, err.Error())
				return
			}
			patch.normLANHost = normLAN
			patch.hasNetworkField = true
		}
		if patch.PreferPublicDirect != nil {
			patch.hasNetworkField = true
		}
		if patch.QRCompatMode != nil {
			mode := strings.ToLower(strings.TrimSpace(*patch.QRCompatMode))
			if mode != "" && mode != "compat" && mode != "e2ee" {
				writeAdminError(w, http.StatusBadRequest, "二维码兼容模式仅支持 compat 或 e2ee")
				return
			}
			patch.normQRCompatMode = mode
			patch.hasNetworkField = true
		}
		if patch.AntigravityEnabled != nil || patch.ChatGPTEnabled != nil {
			patch.hasEngineField = true
		}
		if patch.DefaultEngine != nil {
			d := strings.ToLower(strings.TrimSpace(*patch.DefaultEngine))
			if d != "" && d != EngineAntigravity && d != EngineChatGPT {
				writeAdminJSON(w, http.StatusBadRequest, map[string]any{
					"code":  "invalid_default_engine",
					"error": "默认平台仅支持 antigravity 或 chatgpt",
				})
				return
			}
			patch.normDefaultEngine = d
			patch.hasEngineField = true
		}
		if patch.CodexBinPath != nil {
			patch.normCodexBinPath = strings.TrimSpace(*patch.CodexBinPath)
			patch.hasEngineField = true
		}

		// Phase 1: Snapshot baseline under RLock and run required slow preflights outside lock.
		ac.mu.RLock()
		baseCfg := cloneAdminConsoleConfig(ac.cfg)
		baseFieldVer := cloneFieldVersions(ac.fieldVer)
		baseEffPub := ac.effectivePublicURLLocked(baseCfg)
		baseEffDDNS := ac.effectiveDDNSHostLocked(baseCfg)
		baseEffLAN := ac.effectiveLANHostLocked(baseCfg)
		preflightFn := ac.preflightFn
		defaultEnv := ac.isDefaultEnvUpdater()
		ac.mu.RUnlock()

		baseEngineCfg, _, _, _ := NormalizeEngineConfig(baseCfg, true)
		_, candEngineCfg, errStatus, errPayload := mergePatchOntoConfig(baseCfg, patch)
		if errStatus != 0 {
			writeAdminJSON(w, errStatus, errPayload)
			return
		}

		needPreflightAgy := patch.hasEngineField && (!baseEngineCfg.AntigravityEnabled && candEngineCfg.AntigravityEnabled)
		needPreflightChatGPT := patch.hasEngineField && ((!baseEngineCfg.ChatGPTEnabled && candEngineCfg.ChatGPTEnabled) ||
			(candEngineCfg.ChatGPTEnabled && patch.CodexBinPath != nil && candEngineCfg.CodexBinPath != baseEngineCfg.CodexBinPath))
		preflightCodexBin := candEngineCfg.CodexBinPath
		ranSlowPreflight := preflightFn != nil && (needPreflightAgy || needPreflightChatGPT)
		var envBaseline *config.EnvEditBaseline
		if ranSlowPreflight && defaultEnv && (patch.PublicURL != nil || patch.LANHost != nil || patch.DDNSHost != nil) {
			var err error
			envBaseline, err = config.CaptureEnvEditBaseline(config.GetActiveEnvPath())
			if err != nil {
				writeAdminError(w, http.StatusConflict, "预检前无法确认 .env 配置，请核对后重试")
				return
			}
		}

		if preflightFn != nil {
			if needPreflightAgy {
				pfMap := preflightFn(r.Context(), EngineAntigravity, preflightCodexBin)
				if pf, ok := pfMap[EngineAntigravity]; ok && !pf.CanEnable {
					reason := strings.TrimSpace(pf.Summary)
					if reason == "" {
						reason = "Antigravity 运行条件未就绪"
					}
					writeAdminJSON(w, http.StatusBadRequest, map[string]any{
						"code":       ErrCodeEnginePreflightFailed,
						"error":      reason,
						"engine":     EngineAntigravity,
						"reason":     reason,
						"reasonCode": pf.ReasonCode,
						"preflight":  pf,
					})
					return
				}
			}
			if needPreflightChatGPT {
				pfMap := preflightFn(r.Context(), EngineChatGPT, preflightCodexBin)
				if pf, ok := pfMap[EngineChatGPT]; ok && !pf.CanEnable {
					reason := strings.TrimSpace(pf.Summary)
					if reason == "" {
						reason = "ChatGPT · Codex 运行条件未就绪"
					}
					writeAdminJSON(w, http.StatusBadRequest, map[string]any{
						"code":       ErrCodeEnginePreflightFailed,
						"error":      reason,
						"engine":     EngineChatGPT,
						"reason":     reason,
						"reasonCode": pf.ReasonCode,
						"preflight":  pf,
					})
					return
				}
			}
		}

		// Phase 2: Re-read latest state under write lock, merge only carried fields, detect preflight conflicts,
		// and commit both config and .env files atomically with full rollback on error.
		ac.mu.Lock()
		latestCfg := cloneAdminConsoleConfig(ac.cfg)
		latestEngineCfg, _, _, _ := NormalizeEngineConfig(latestCfg, true)
		mergedCfg, mergedEngineCfg, errStatus, errPayload := mergePatchOntoConfig(latestCfg, patch)
		if errStatus != 0 {
			ac.mu.Unlock()
			writeAdminJSON(w, errStatus, errPayload)
			return
		}

		writeSet := make(map[string]bool, 9)
		if patch.PublicURL != nil {
			writeSet["public_url"] = true
			if patch.DDNSHost == nil {
				writeSet["ddns_host"] = true
			}
		}
		if patch.DDNSHost != nil {
			writeSet["ddns_host"] = true
		}
		if patch.LANHost != nil {
			writeSet["lan_host"] = true
		}
		if patch.PreferPublicDirect != nil {
			writeSet["prefer_public_direct"] = true
		}
		if patch.QRCompatMode != nil {
			writeSet["qr_compat_mode"] = true
		}
		if patch.AntigravityEnabled != nil {
			writeSet["antigravityEnabled"] = true
		}
		if patch.ChatGPTEnabled != nil {
			writeSet["chatgptEnabled"] = true
		}
		if patch.DefaultEngine != nil {
			writeSet["defaultEngine"] = true
		}
		if patch.CodexBinPath != nil {
			writeSet["codexBinPath"] = true
		}

		if ranSlowPreflight || (ac.preflightFn != nil && patch.hasEngineField) {
			nowNeedsAgy := !latestEngineCfg.AntigravityEnabled && mergedEngineCfg.AntigravityEnabled
			nowNeedsChatGPT := (!latestEngineCfg.ChatGPTEnabled && mergedEngineCfg.ChatGPTEnabled) ||
				(mergedEngineCfg.ChatGPTEnabled && patch.CodexBinPath != nil && mergedEngineCfg.CodexBinPath != latestEngineCfg.CodexBinPath)
			latestEffPub := ac.effectivePublicURLLocked(latestCfg)
			latestEffDDNS := ac.effectiveDDNSHostLocked(latestCfg)
			latestEffLAN := ac.effectiveLANHostLocked(latestCfg)
			fieldChangedSinceBase := func(f string) bool {
				if ac.fieldVer[f] != baseFieldVer[f] {
					return true
				}
				switch f {
				case "public_url":
					return latestEffPub != baseEffPub
				case "ddns_host":
					return latestEffDDNS != baseEffDDNS
				case "lan_host":
					return latestEffLAN != baseEffLAN
				case "prefer_public_direct":
					return latestCfg.PreferPublicDirect != baseCfg.PreferPublicDirect
				case "qr_compat_mode":
					return latestCfg.QRCompatMode != baseCfg.QRCompatMode
				case "antigravityEnabled":
					return latestEngineCfg.AntigravityEnabled != baseEngineCfg.AntigravityEnabled
				case "chatgptEnabled":
					return latestEngineCfg.ChatGPTEnabled != baseEngineCfg.ChatGPTEnabled
				case "defaultEngine":
					return latestEngineCfg.DefaultEngine != baseEngineCfg.DefaultEngine
				case "codexBinPath":
					return latestEngineCfg.CodexBinPath != baseEngineCfg.CodexBinPath
				}
				return false
			}
			sameFieldMutated := false
			if ranSlowPreflight {
				for f := range writeSet {
					if fieldChangedSinceBase(f) {
						sameFieldMutated = true
						break
					}
				}
			}
			depChanged := (nowNeedsAgy && !needPreflightAgy) ||
				(nowNeedsChatGPT && (!needPreflightChatGPT || mergedEngineCfg.CodexBinPath != preflightCodexBin)) ||
				(needPreflightChatGPT && mergedEngineCfg.CodexBinPath != preflightCodexBin)
			if sameFieldMutated || depChanged {
				ac.mu.Unlock()
				writeAdminJSON(w, http.StatusConflict, map[string]any{
					"code":      "config_conflict",
					"retryable": true,
					"error":     "配置在预检期间发生并发变更，请刷新后重试",
				})
				return
			}
		}

		prevEffPub := ac.effectivePublicURLLocked(latestCfg)
		prevEffDDNS := ac.effectiveDDNSHostLocked(latestCfg)
		envUpdates := make(map[string]string)
		if patch.PublicURL != nil {
			envUpdates["MULTIGRAVITY_PUBLIC_URL"] = patch.normPublicURL
			envUpdates["MULTIGRAVITY_ALLOWED_ORIGINS"] = computeMergedAllowedOrigins(os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS"), prevEffPub, patch.normPublicURL)
			if patch.DDNSHost == nil {
				if patch.normPublicURL != "" {
					envUpdates["DDNS_HOST"] = patch.normHostOnly
				} else if _, prevPubHost, errH := normalizePublicURL(prevEffPub); errH == nil && prevPubHost != "" && strings.EqualFold(prevEffDDNS, prevPubHost) {
					mergedCfg.DDNSHost = ""
					mergedCfg.DDNSHostCleared = true
					envUpdates["DDNS_HOST"] = ""
				}
			}
		}
		if patch.DDNSHost != nil {
			envUpdates["DDNS_HOST"] = patch.normDDNSHost
		}
		if patch.LANHost != nil {
			envUpdates["MULTIGRAVITY_LAN_IPV4"] = patch.normLANHost
		}
		hasEnvFileUpdates := len(envUpdates) > 0

		mergedCfg.UpdatedAt = time.Now()
		cfgDir := filepath.Dir(ac.configPath)
		if err := os.MkdirAll(cfgDir, 0700); err != nil {
			ac.mu.Unlock()
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
			return
		}
		cfgBytes, err := json.MarshalIndent(mergedCfg, "", "  ")
		if err != nil {
			ac.mu.Unlock()
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
			return
		}
		cfgBytes = append(cfgBytes, '\n')

		origCfgID, origCfgBytes, origCfgErr := config.CaptureEnvFileIdentity(ac.configPath)
		if origCfgErr != nil {
			ac.mu.Unlock()
			if errors.Is(origCfgErr, config.ErrEnvConcurrentConflict) {
				writeAdminJSON(w, http.StatusConflict, map[string]any{
					"code":      "config_concurrent_conflict",
					"retryable": true,
					"error":     fmt.Sprintf("管理配置发生并发修改，请重试: %v", origCfgErr),
				})
				return
			}
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("读取现有配置失败: %v", origCfgErr))
			return
		}
		if origCfgID.SHA256 != ac.savedConfigHash {
			ac.mu.Unlock()
			writeAdminJSON(w, http.StatusConflict, map[string]any{
				"code": "config_concurrent_conflict", "retryable": false,
				"error": "管理配置已被外部修改，请核对磁盘配置并重新加载后再保存",
			})
			return
		}
		origCfgExisted := origCfgID.Exists
		resolvedCfgPath := origCfgID.ResolvedPath
		if resolvedCfgPath == "" {
			resolvedCfgPath = filepath.Clean(ac.configPath)
		}
		cfgWriteDir := filepath.Dir(resolvedCfgPath)
		if err := os.MkdirAll(cfgWriteDir, 0700); err != nil {
			ac.mu.Unlock()
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
			return
		}
		cfgTargetMode := os.FileMode(0600)
		if origCfgExisted && origCfgID.Mode != 0 {
			cfgTargetMode = origCfgID.Mode
		}
		cfgTmpFile, errTmp := os.CreateTemp(cfgWriteDir, AdminConsoleConfigFilename+".tmp.*")
		if errTmp != nil {
			ac.mu.Unlock()
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", errTmp))
			return
		}
		cfgTmpPath := cfgTmpFile.Name()
		if _, errW := cfgTmpFile.Write(cfgBytes); errW != nil {
			_ = cfgTmpFile.Close()
			_ = os.Remove(cfgTmpPath)
			ac.mu.Unlock()
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", errW))
			return
		}
		if errChmod := cfgTmpFile.Chmod(cfgTargetMode); errChmod != nil {
			_ = cfgTmpFile.Close()
			_ = os.Remove(cfgTmpPath)
			ac.mu.Unlock()
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", errChmod))
			return
		}
		if errC := cfgTmpFile.Close(); errC != nil {
			_ = os.Remove(cfgTmpPath)
			ac.mu.Unlock()
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", errC))
			return
		}

		envKeys := []string{"MULTIGRAVITY_PUBLIC_URL", "MULTIGRAVITY_ALLOWED_ORIGINS", "DDNS_HOST", "MULTIGRAVITY_LAN_IPV4"}
		var (
			envSnap    map[string]envVarSnapshot
			envReceipt *config.EnvWriteReceipt
		)
		if hasEnvFileUpdates {
			envSnap = captureEnvSnapshot(envKeys)
			if ac.isDefaultEnvUpdater() {
				targetEnvPath := config.GetActiveEnvPath()
				receipt, errEnv := envBaseline.Apply(targetEnvPath, envUpdates)
				if errEnv != nil {
					_ = os.Remove(cfgTmpPath)
					restoreEnvSnapshot(envSnap)
					ac.mu.Unlock()
					if errors.Is(errEnv, config.ErrEnvConcurrentConflict) {
						writeAdminJSON(w, http.StatusConflict, map[string]any{
							"code":      "env_concurrent_conflict",
							"retryable": true,
							"error":     fmt.Sprintf(".env 配置发生并发变更，已保留最新内容: %v", errEnv),
						})
						return
					}
					writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("同步 .env 配置失败: %v", errEnv))
					return
				}
				envReceipt = receipt
			} else if ac.envUpdater != nil {
				preSnaps := make(map[string]customEnvPreSnap, 2)
				for _, cand := range []string{filepath.Join(cfgDir, ".env"), config.GetActiveEnvPath()} {
					k := canonicalizeEnvLookupKey(cand)
					if k == "" {
						continue
					}
					if _, seen := preSnaps[k]; seen {
						continue
					}
					if id, data, errCap := config.CaptureEnvFileIdentity(cand); errCap == nil {
						preSnaps[k] = customEnvPreSnap{captured: true, id: id, bytes: data}
					}
				}

				wp, errEnv := ac.envUpdater(envUpdates)
				cleanWP := strings.TrimSpace(wp)
				if errEnv != nil {
					_ = os.Remove(cfgTmpPath)
					if errors.Is(errEnv, config.ErrEnvConcurrentConflict) {
						restoreEnvSnapshot(envSnap)
						ac.mu.Unlock()
						writeAdminJSON(w, http.StatusConflict, map[string]any{
							"code":      "env_concurrent_conflict",
							"retryable": true,
							"error":     fmt.Sprintf(".env 配置发生并发变更，已保留最新内容: %v", errEnv),
						})
						return
					}
					if cleanWP != "" {
						pre, hasPre := preSnaps[canonicalizeEnvLookupKey(cleanWP)]
						if curID, curBytes, curErr := config.CaptureEnvFileIdentity(cleanWP); curErr == nil {
							unchanged := hasPre && envIdentitiesMatch(pre.id, pre.bytes, curID, curBytes)
							if !unchanged && curID.Exists {
								preExisted := hasPre && pre.id.Exists
								if !envBytesContainAppliedUpdate(preExisted, pre.bytes, curBytes, envUpdates) {
									restoreEnvSnapshot(envSnap)
									ac.mu.Unlock()
									writeAdminJSON(w, http.StatusConflict, map[string]any{
										"code":      "env_concurrent_conflict",
										"retryable": true,
										"error":     "目标 .env 文件发生外部并发修改，已保留最新内容",
									})
									return
								}
								origMode := os.FileMode(0600)
								if preExisted && pre.id.Mode != 0 {
									origMode = pre.id.Mode
								}
								partialReceipt := &config.EnvWriteReceipt{
									Path:          cleanWP,
									ResolvedPath:  curID.ResolvedPath,
									Touched:       true,
									ExistedBefore: preExisted,
									OrigBytes:     pre.bytes,
									OrigMode:      origMode,
									BeforeID:      pre.id,
									AfterID:       curID,
									WrittenBytes:  curBytes,
								}
								if rbErr := config.RollbackEnvWrite(partialReceipt); errors.Is(rbErr, config.ErrEnvConcurrentConflict) {
									restoreEnvSnapshot(envSnap)
									ac.mu.Unlock()
									writeAdminJSON(w, http.StatusConflict, map[string]any{
										"code":      "env_concurrent_conflict",
										"retryable": true,
										"error":     fmt.Sprintf(".env 回滚检测到并发修改，已保留最新内容: %v", rbErr),
									})
									return
								}
							}
						}
					}
					restoreEnvSnapshot(envSnap)
					ac.mu.Unlock()
					writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("同步 .env 配置失败: %v", errEnv))
					return
				}
				if cleanWP != "" {
					pre, hasPre := preSnaps[canonicalizeEnvLookupKey(cleanWP)]
					if afterID, afterBytes, afterErr := config.CaptureEnvFileIdentity(cleanWP); afterErr == nil && afterID.Exists {
						unchanged := hasPre && envIdentitiesMatch(pre.id, pre.bytes, afterID, afterBytes)
						if !unchanged {
							preExisted := hasPre && pre.id.Exists
							origMode := os.FileMode(0600)
							if preExisted && pre.id.Mode != 0 {
								origMode = pre.id.Mode
							}
							envReceipt = &config.EnvWriteReceipt{
								Path:          cleanWP,
								ResolvedPath:  afterID.ResolvedPath,
								Touched:       true,
								ExistedBefore: preExisted,
								OrigBytes:     pre.bytes,
								OrigMode:      origMode,
								BeforeID:      pre.id,
								AfterID:       afterID,
								WrittenBytes:  afterBytes,
							}
						}
					}
				}
			}
		}

		if ac.testBeforeConfigRename != nil {
			ac.testBeforeConfigRename()
		}

		if hasEnvFileUpdates && envReceipt != nil && strings.TrimSpace(envReceipt.Path) != "" {
			curEnvID, curEnvBytes, curEnvErr := config.CaptureEnvFileIdentity(envReceipt.Path)
			if curEnvErr != nil || !envIdentitiesMatch(envReceipt.AfterID, envReceipt.WrittenBytes, curEnvID, curEnvBytes) {
				_ = os.Remove(cfgTmpPath)
				// A second writer can add unrelated settings between the two
				// renames. Undo only our unchanged fields, never the newer file.
				var undoErr error
				if curEnvErr == nil {
					undoErr = config.RollbackUnchangedEnvFields(envReceipt, curEnvID, curEnvBytes)
				} else {
					undoErr = curEnvErr
				}
				restoreEnvSnapshot(envSnap)
				ac.mu.Unlock()
				if undoErr != nil {
					writeAdminJSON(w, http.StatusConflict, map[string]any{
						"code": "env_concurrent_conflict", "retryable": false, "partial": true,
						"error": "无法确认 .env 已完整回滚，请核对 .env 与管理台配置后重新加载",
					})
					return
				}
				writeAdminJSON(w, http.StatusConflict, map[string]any{
					"code":      "env_concurrent_conflict",
					"retryable": true,
					"error":     ".env 配置在提交阶段发生外部并发修改，已保留外部最新内容",
				})
				return
			}
		}

		curCfgID, curCfgBytes, curCfgErr := config.CaptureEnvFileIdentity(ac.configPath)
		if curCfgErr != nil || !envIdentitiesMatch(origCfgID, origCfgBytes, curCfgID, curCfgBytes) {
			_ = os.Remove(cfgTmpPath)
			var rbErr error
			if hasEnvFileUpdates {
				rbErr = config.RollbackEnvWrite(envReceipt)
				restoreEnvSnapshot(envSnap)
			}
			ac.mu.Unlock()
			if rbErr != nil {
				writeAdminJSON(w, http.StatusConflict, map[string]any{
					"code":      "env_concurrent_conflict",
					"retryable": false, "partial": true,
					"error": fmt.Sprintf("管理配置未保存，.env 未完整回滚，请检查后重新加载: %v", rbErr),
				})
				return
			}
			if curCfgErr != nil && !errors.Is(curCfgErr, config.ErrEnvConcurrentConflict) {
				writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("重新读取管理配置失败: %v", curCfgErr))
				return
			}
			writeAdminJSON(w, http.StatusConflict, map[string]any{
				"code":      "config_concurrent_conflict",
				"retryable": true,
				"error":     "管理配置文件在提交阶段发生外部并发修改，已保留外部最新内容",
			})
			return
		}

		if err := os.Rename(cfgTmpPath, resolvedCfgPath); err != nil {
			_ = os.Remove(cfgTmpPath)
			restoreMissingConfigFileOnly(resolvedCfgPath, origCfgExisted, origCfgBytes)
			var rbErr error
			if hasEnvFileUpdates {
				rbErr = config.RollbackEnvWrite(envReceipt)
				restoreEnvSnapshot(envSnap)
			}
			ac.mu.Unlock()
			if rbErr != nil {
				writeAdminJSON(w, http.StatusConflict, map[string]any{
					"code":      "env_concurrent_conflict",
					"retryable": false, "partial": true,
					"error": fmt.Sprintf("配置保存失败，.env 未完整回滚，请检查后重新加载: %v", rbErr),
				})
				return
			}
			writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("保存配置失败: %v", err))
			return
		}

		// Commit in-memory config, per-field revision counters, process env, and live AuthHandler endpoints.
		ac.cfg = mergedCfg
		ac.savedConfigHash = sha256.Sum256(cfgBytes)
		if ac.fieldVer == nil {
			ac.fieldVer = make(map[string]uint64)
		}
		for f := range writeSet {
			ac.fieldVer[f]++
		}

		if hasEnvFileUpdates {
			for k, v := range envUpdates {
				_ = os.Setenv(k, v)
			}
		}
		if patch.hasNetworkField && ac.authHandler != nil {
			effPub := ac.effectivePublicURLLocked(mergedCfg)
			effDDNS := ac.effectiveDDNSHostLocked(mergedCfg)
			effLAN := ac.effectiveLANHostLocked(mergedCfg)
			if patch.LANHost != nil || patch.DDNSHost != nil || patch.PublicURL != nil {
				ac.authHandler.SetEndpoints(effLAN, effDDNS)
			}
			if patch.PublicURL != nil || patch.PreferPublicDirect != nil {
				ac.authHandler.SetPublicAccess(effPub, mergedCfg.PreferPublicDirect)
			}
		}

		engineChanged := latestEngineCfg != mergedEngineCfg
		var notifyGen uint64
		if engineChanged {
			ac.engineGen++
			notifyGen = ac.engineGen
		}
		ac.mu.Unlock()

		if engineChanged {
			ac.dispatchEngineChanged(notifyGen)
		}

		resp := ac.buildConfigSnapshot(r)
		resp["ok"] = true
		writeAdminJSON(w, http.StatusOK, resp)

	default:
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (ac *AdminConsole) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, true) {
		return
	}

	var req struct {
		Mode      string `json:"mode"`
		PublicURL string `json:"public_url"`
		LANHost   string `json:"lan_host"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
	}

	if ac.authHandler == nil {
		writeAdminError(w, http.StatusServiceUnavailable, "pairing service unavailable")
		return
	}

	ac.mu.RLock()
	cfg := ac.cfg
	ac.mu.RUnlock()

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "compat" && mode != "e2ee" {
		mode = strings.ToLower(strings.TrimSpace(cfg.QRCompatMode))
	}
	if mode != "e2ee" {
		mode = "compat"
	}

	pubURL := strings.TrimSpace(req.PublicURL)
	if pubURL != "" {
		if norm, _, err := normalizePublicURL(pubURL); err == nil {
			pubURL = norm
		}
	} else {
		pubURL = strings.TrimSpace(cfg.PublicURL)
		if pubURL == "" {
			pubURL = detectSuggestedPublicURL(r, ac.authHandler.DDNSHost())
		}
		if pubURL == "" {
			if p := strings.TrimSpace(ac.authHandler.PublicURL()); p != "" {
				pubURL = p
			}
		}
	}

	lanHost := strings.TrimSpace(req.LANHost)
	if lanHost != "" {
		if normLAN, err := normalizeLANHost(lanHost); err == nil {
			lanHost = normLAN
		}
	} else {
		lanHost = strings.TrimSpace(cfg.LANHost)
		if lanHost == "" {
			lanHost = ac.authHandler.LANHost()
		}
		if lanHost == "" {
			if ifaces := DetectAllLANInterfaces(ac.gatewayPort); len(ifaces) > 0 {
				lanHost = ifaces[0].IP
			}
		}
	}

	session, err := ac.authHandler.IssuePairingSession(DefaultPairingTTL)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("生成配对码失败: %v", err))
		return
	}

	gatewayID, _ := ac.authHandler.GatewayIdentity()
	uri, resolvedPubURL, resolvedLANURL := BuildAdminPairingURI(AdminPairingURIOptions{
		GatewayID:   gatewayID,
		Code:        session.Code,
		PublicURL:   pubURL,
		LANHost:     lanHost,
		GatewayPort: ac.gatewayPort,
		E2EEPubKey:  ac.authHandler.E2EEPubKey(),
		CompatMode:  mode,
	})

	svg, matrixSize, err := GenerateHighCompatQRSVG(uri)
	if err != nil {
		writeAdminError(w, http.StatusInternalServerError, fmt.Sprintf("生成二维码失败: %v", err))
		return
	}

	expiresInSec := int(time.Until(session.ExpiresAt).Seconds())
	if expiresInSec < 1 {
		expiresInSec = int(DefaultPairingTTL.Seconds())
	}

	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"code":               session.Code,
		"uri":                uri,
		"svg":                svg,
		"matrix_size":        matrixSize,
		"mode":               mode,
		"expires_at":         session.ExpiresAt,
		"expires_in_seconds": expiresInSec,
		"public_url":         resolvedPubURL,
		"lan_url":            resolvedLANURL,
	})
}

func (ac *AdminConsole) handleDeleteDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeAdminError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !ac.requireAuthenticated(w, r, true) {
		return
	}
	if ac.authHandler == nil {
		writeAdminError(w, http.StatusServiceUnavailable, "device store unavailable")
		return
	}

	targetID := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/devices/"))
	if targetID == "" {
		writeAdminError(w, http.StatusBadRequest, "device_id is required")
		return
	}
	if err := ac.authHandler.RemovePairedDevice(targetID); err != nil {
		writeAdminError(w, http.StatusNotFound, err.Error())
		return
	}

	writeAdminJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"device_id": targetID,
		"devices":   ac.listDeviceViews(),
	})
}
