package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// SessionCookieName is the single unified HttpOnly session cookie across Web, iOS, and Android.
	SessionCookieName = "agy_sess"
	// DefaultSessionTTL is the sliding session lifetime (30 days).
	DefaultSessionTTL = 30 * 24 * time.Hour
	// SessionStoreFilename is persisted under <dataDir> with mode 0600.
	SessionStoreFilename = "sessions.json"
)

var errSessionNotFound = errors.New("session not found")

// SessionRecord represents a single revocable login session on one client/device.
type SessionRecord struct {
	SessionID  string    `json:"session_id"`
	UserID     string    `json:"user_id"`
	TokenHash  string    `json:"token_hash,omitempty"`
	ClientType string    `json:"client_type"` // "web" | "ios" | "android"
	ClientName string    `json:"client_name"`
	UserAgent  string    `json:"user_agent,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	LastSeenIP string    `json:"last_seen_ip"`
}

// SessionView is a secret-free projection of SessionRecord for UI display.
type SessionView struct {
	SessionID  string    `json:"session_id"`
	UserID     string    `json:"user_id"`
	ClientType string    `json:"client_type"`
	ClientName string    `json:"client_name"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	LastSeenIP string    `json:"last_seen_ip"`
	Current    bool      `json:"current,omitempty"`
}

type sessionLastSeenUpdate struct {
	sessionID  string
	remoteAddr string
}

// ActiveConnRegistry tracks live streaming connections (WS/SSE) by (userID, sessionID)
// so revocation, password change, user disable, or permission narrowing terminates them immediately.
type ActiveConnRegistry struct {
	mu      sync.Mutex
	bySess  map[string]map[string]context.CancelFunc // sessionID -> connID -> cancel
	byUser  map[string]map[string]string             // userID -> connID -> sessionID
	nextSeq uint64
}

// NewActiveConnRegistry initializes an empty ActiveConnRegistry.
func NewActiveConnRegistry() *ActiveConnRegistry {
	return &ActiveConnRegistry{
		bySess: make(map[string]map[string]context.CancelFunc),
		byUser: make(map[string]map[string]string),
	}
}

// Register attaches a cancellable connection to (userID, sessionID) and returns an unregister cleanup func.
func (r *ActiveConnRegistry) Register(userID, sessionID string, cancel context.CancelFunc) func() {
	if r == nil || cancel == nil || strings.TrimSpace(sessionID) == "" {
		return func() {}
	}
	r.mu.Lock()
	r.nextSeq++
	connID := fmt.Sprintf("c%d", r.nextSeq)
	if r.bySess[sessionID] == nil {
		r.bySess[sessionID] = make(map[string]context.CancelFunc)
	}
	r.bySess[sessionID][connID] = cancel
	if userID != "" {
		if r.byUser[userID] == nil {
			r.byUser[userID] = make(map[string]string)
		}
		r.byUser[userID][connID] = sessionID
	}
	r.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			if m := r.bySess[sessionID]; m != nil {
				delete(m, connID)
				if len(m) == 0 {
					delete(r.bySess, sessionID)
				}
			}
			if userID != "" {
				if m := r.byUser[userID]; m != nil {
					delete(m, connID)
					if len(m) == 0 {
						delete(r.byUser, userID)
					}
				}
			}
			r.mu.Unlock()
		})
	}
}

// CloseSession cancels all active connections belonging to sessionID.
func (r *ActiveConnRegistry) CloseSession(sessionID string) int {
	if r == nil || sessionID == "" {
		return 0
	}
	var cancels []context.CancelFunc
	r.mu.Lock()
	if m := r.bySess[sessionID]; m != nil {
		for _, fn := range m {
			cancels = append(cancels, fn)
		}
		delete(r.bySess, sessionID)
	}
	for uid, um := range r.byUser {
		for cid, sid := range um {
			if sid == sessionID {
				delete(um, cid)
			}
		}
		if len(um) == 0 {
			delete(r.byUser, uid)
		}
	}
	r.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
	return len(cancels)
}

// CloseUser cancels all active connections belonging to userID (optionally keeping keepSessionID).
func (r *ActiveConnRegistry) CloseUser(userID, keepSessionID string) int {
	if r == nil || userID == "" {
		return 0
	}
	var cancels []context.CancelFunc
	r.mu.Lock()
	if um := r.byUser[userID]; um != nil {
		for cid, sid := range um {
			if keepSessionID != "" && sid == keepSessionID {
				continue
			}
			if sm := r.bySess[sid]; sm != nil {
				if fn := sm[cid]; fn != nil {
					cancels = append(cancels, fn)
				}
				delete(sm, cid)
				if len(sm) == 0 {
					delete(r.bySess, sid)
				}
			}
			delete(um, cid)
		}
		if len(um) == 0 {
			delete(r.byUser, userID)
		}
	}
	r.mu.Unlock()
	for _, fn := range cancels {
		fn()
	}
	return len(cancels)
}

// SessionStore persists revocable multi-device user sessions with lock-separated debounced writes.
type SessionStore struct {
	mu              sync.RWMutex
	sessions        map[string]SessionRecord // session_id -> SessionRecord
	tokenMap        map[string]string        // token_hash -> session_id
	cookieRenewedAt map[string]time.Time     // local throttle, never a source of authentication
	saveSeq         uint64
	filePath        string

	saveMu        sync.Mutex
	lastSavedSeq  uint64
	savedLastSeen map[string]time.Time

	lastSeenCh chan sessionLastSeenUpdate
	stopCh     chan struct{}
	workerDone chan struct{}
	closeOnce  sync.Once

	wsTickets       *WSTicketStore
	sidecarSessions *SidecarSessionStore
	conns           *ActiveConnRegistry

	onSessionRevoked func(userID, sessionID string)
	onUserRevoked    func(userID string)
}

// NewSessionStore loads or initializes `<dataDir>/sessions.json`.
func NewSessionStore(dataDir string) (*SessionStore, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	resolved := filepath.Join(ResolvePath(dataDir), SessionStoreFilename)

	// Ensure shared auth salt is initialized for HashToken.
	saltOnce.Do(func() {
		if s := strings.TrimSpace(os.Getenv("AUTH_SALT")); s != "" {
			cachedSalt = s
			return
		}
		cachedSalt = loadOrCreateAuthSalt(resolved)
	})
	if cachedSalt == "" {
		return nil, fmt.Errorf("cryptographic failure: failed to initialize secure auth salt")
	}

	st := &SessionStore{
		sessions:        make(map[string]SessionRecord),
		cookieRenewedAt: make(map[string]time.Time),
		tokenMap:        make(map[string]string),
		savedLastSeen:   make(map[string]time.Time),
		filePath:        resolved,
		lastSeenCh:      make(chan sessionLastSeenUpdate, 128),
		stopCh:          make(chan struct{}),
		workerDone:      make(chan struct{}),
		wsTickets:       NewWSTicketStore(),
		sidecarSessions: NewSidecarSessionStore(),
		conns:           NewActiveConnRegistry(),
	}

	if err := st.load(); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to load sessions store %s: %w", resolved, err)
	}
	_ = os.Chmod(resolved, 0600)

	go st.lastSeenWorker()
	return st, nil
}

// ActiveConns returns the live WS/SSE connection registry tied to this SessionStore.
func (s *SessionStore) ActiveConns() *ActiveConnRegistry {
	if s == nil {
		return nil
	}
	return s.conns
}

// SetRevocationHooks registers callbacks invoked when sessions or users are revoked (e.g. push token cleanup).
func (s *SessionStore) SetRevocationHooks(onSession func(userID, sessionID string), onUser func(userID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onSessionRevoked = onSession
	s.onUserRevoked = onUser
}

// Close stops background workers and waits for any in-flight save.
func (s *SessionStore) Close() {
	if s == nil || s.stopCh == nil {
		return
	}
	s.closeOnce.Do(func() {
		close(s.stopCh)
		<-s.workerDone
		if s.wsTickets != nil {
			s.wsTickets.Close()
		}
		if s.sidecarSessions != nil {
			s.sidecarSessions.Close()
		}
		s.saveMu.Lock()
		s.saveMu.Unlock()
	})
}

func (s *SessionStore) lastSeenWorker() {
	defer close(s.workerDone)
	gcTicker := time.NewTicker(time.Minute)
	defer gcTicker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-gcTicker.C:
			s.PruneExpired()
		case upd := <-s.lastSeenCh:
			select {
			case <-s.stopCh:
				return
			default:
				s.UpdateLastSeen(upd.sessionID, upd.remoteAddr)
			}
		}
	}
}

func (s *SessionStore) load() error {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	var list []SessionRecord
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = make(map[string]SessionRecord, len(list))
	s.tokenMap = make(map[string]string, len(list))
	s.savedLastSeen = make(map[string]time.Time, len(list))
	for _, rec := range list {
		if rec.SessionID == "" || rec.UserID == "" || rec.TokenHash == "" {
			continue
		}
		if !rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt) {
			continue
		}
		s.sessions[rec.SessionID] = rec
		s.tokenMap[rec.TokenHash] = rec.SessionID
		s.savedLastSeen[rec.SessionID] = rec.LastSeenAt
	}
	return nil
}

func (s *SessionStore) persistSnapshotLocked(list []SessionRecord, seq uint64) error {
	if seq < s.lastSavedSeq {
		return nil
	}
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".sessions-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	s.lastSavedSeq = seq
	s.savedLastSeen = make(map[string]time.Time, len(list))
	for _, rec := range list {
		s.savedLastSeen[rec.SessionID] = rec.LastSeenAt
	}
	return nil
}

func (s *SessionStore) editSessions(edit func(map[string]SessionRecord) error) error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.Lock()
	next := maps.Clone(s.sessions)
	s.saveSeq++
	seq := s.saveSeq
	s.mu.Unlock()

	if err := edit(next); err != nil {
		return err
	}
	list := make([]SessionRecord, 0, len(next))
	tokens := make(map[string]string, len(next))
	for id, rec := range next {
		list = append(list, rec)
		if rec.TokenHash != "" {
			tokens[rec.TokenHash] = id
		}
	}
	if err := s.persistSnapshotLocked(list, seq); err != nil {
		return err
	}
	s.mu.Lock()
	s.sessions, s.tokenMap = next, tokens
	for sid := range s.cookieRenewedAt {
		if _, exists := next[sid]; !exists {
			delete(s.cookieRenewedAt, sid)
		}
	}
	s.mu.Unlock()
	return nil
}

func generateOpaqueSessionCredentials() (sessionID, rawToken string, err error) {
	idBytes := make([]byte, 12)
	tokBytes := make([]byte, 32)
	if _, err := rand.Read(idBytes); err != nil {
		return "", "", err
	}
	if _, err := rand.Read(tokBytes); err != nil {
		return "", "", err
	}
	return "sess_" + hex.EncodeToString(idBytes), "agys_" + base64.RawURLEncoding.EncodeToString(tokBytes), nil
}

// CreateSession creates and persists a new revocable session for userID, returning the raw opaque token.
func (s *SessionStore) CreateSession(userID, clientType, clientName, userAgent, ip string) (SessionRecord, string, error) {
	sid, rawTok, err := generateOpaqueSessionCredentials()
	if err != nil {
		return SessionRecord{}, "", err
	}
	now := time.Now()
	ct := strings.ToLower(strings.TrimSpace(clientType))
	if ct != "ios" && ct != "android" {
		ct = "web"
	}
	cn := strings.TrimSpace(clientName)
	if cn == "" {
		cn = summarizeClientName(ct, userAgent)
	}
	rec := SessionRecord{
		SessionID:  sid,
		UserID:     userID,
		TokenHash:  HashToken(rawTok),
		ClientType: ct,
		ClientName: cn,
		UserAgent:  strings.TrimSpace(userAgent),
		CreatedAt:  now,
		ExpiresAt:  now.Add(DefaultSessionTTL),
		LastSeenAt: now,
		LastSeenIP: CleanIP(ip),
	}
	if err := s.editSessions(func(m map[string]SessionRecord) error {
		m[sid] = rec
		return nil
	}); err != nil {
		return SessionRecord{}, "", err
	}
	return rec, rawTok, nil
}

func summarizeClientName(clientType, ua string) string {
	switch clientType {
	case "ios":
		return "iOS 客户端"
	case "android":
		return "Android 客户端"
	}
	low := strings.ToLower(ua)
	browser := "浏览器"
	switch {
	case strings.Contains(low, "edg/"):
		browser = "Edge"
	case strings.Contains(low, "chrome/") && !strings.Contains(low, "edg/"):
		browser = "Chrome"
	case strings.Contains(low, "safari/") && !strings.Contains(low, "chrome/"):
		browser = "Safari"
	case strings.Contains(low, "firefox/"):
		browser = "Firefox"
	}
	osName := ""
	switch {
	case strings.Contains(low, "iphone"):
		osName = "iPhone"
	case strings.Contains(low, "ipad"):
		osName = "iPad"
	case strings.Contains(low, "android"):
		osName = "Android"
	case strings.Contains(low, "mac os") || strings.Contains(low, "macintosh"):
		osName = "macOS"
	case strings.Contains(low, "windows"):
		osName = "Windows"
	case strings.Contains(low, "linux"):
		osName = "Linux"
	}
	if osName != "" {
		return osName + " · " + browser
	}
	return browser
}

// ValidateToken resolves rawToken to an unexpired SessionRecord.
func (s *SessionStore) ValidateToken(rawToken string) (*SessionRecord, bool) {
	if s == nil || strings.TrimSpace(rawToken) == "" {
		return nil, false
	}
	hash := HashToken(rawToken)
	s.mu.RLock()
	sid, ok := s.tokenMap[hash]
	if !ok {
		s.mu.RUnlock()
		return nil, false
	}
	rec, exists := s.sessions[sid]
	s.mu.RUnlock()
	if !exists {
		return nil, false
	}
	if !rec.ExpiresAt.IsZero() && !time.Now().Before(rec.ExpiresAt) {
		return nil, false
	}
	cp := rec
	return &cp, true
}

// GetSession retrieves an active session by sessionID.
func (s *SessionStore) GetSession(sessionID string) (*SessionRecord, bool) {
	if s == nil || sessionID == "" {
		return nil, false
	}
	s.mu.RLock()
	rec, ok := s.sessions[sessionID]
	s.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if !rec.ExpiresAt.IsZero() && !time.Now().Before(rec.ExpiresAt) {
		return nil, false
	}
	cp := rec
	return &cp, true
}

// recordActivity is called only after checking the live user and the request's
// credential. Tickets, bearer tokens and sidecar credentials never set a browser cookie.
func (s *SessionStore) recordActivity(w http.ResponseWriter, r *http.Request, rec *SessionRecord, cookieToken string) {
	ip := ExtractClientIP(r)
	if cookieToken != "" && s.claimCookieRenewal(rec.SessionID, time.Now()) {
		// A full background queue must not extend the cookie without its session.
		s.UpdateLastSeen(rec.SessionID, ip)
		if _, active := s.GetSession(rec.SessionID); active {
			SetSessionCookie(w, r, cookieToken)
		}
		return
	}
	s.EnqueueLastSeen(rec.SessionID, ip)
}

func (s *SessionStore) claimCookieRenewal(id string, now time.Time) bool {
	// Use the last cookie emission, not LastSeenAt, which moves on every active day.
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.sessions[id]
	if !ok || (!rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt)) {
		return false
	}
	last := s.cookieRenewedAt[id]
	if last.IsZero() {
		last = rec.CreatedAt
	}
	if now.Sub(last) < 12*time.Hour {
		return false
	}
	s.cookieRenewedAt[id] = now
	return true
}

// EnqueueLastSeen sends a non-blocking update to the background worker.
func (s *SessionStore) EnqueueLastSeen(sessionID, remoteAddr string) {
	if s == nil || s.lastSeenCh == nil || sessionID == "" {
		return
	}
	select {
	case <-s.stopCh:
		return
	default:
	}
	select {
	case <-s.stopCh:
	case s.lastSeenCh <- sessionLastSeenUpdate{sessionID: sessionID, remoteAddr: remoteAddr}:
	default:
	}
}

// UpdateLastSeen updates last_seen_at/IP and slides expiration with 30s in-memory debounce and 60s disk throttle.
func (s *SessionStore) UpdateLastSeen(sessionID, remoteAddr string) {
	cleanIP := CleanIP(remoteAddr)
	now := time.Now()

	s.mu.RLock()
	rec, ok := s.sessions[sessionID]
	if !ok || (!rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt)) || (now.Sub(rec.LastSeenAt) < 30*time.Second && rec.LastSeenIP == cleanIP) {
		s.mu.RUnlock()
		return
	}
	s.mu.RUnlock()

	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	s.mu.Lock()
	rec, ok = s.sessions[sessionID]
	now = time.Now()
	if !ok || (!rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt)) || now.Before(rec.LastSeenAt) || (now.Sub(rec.LastSeenAt) < 30*time.Second && rec.LastSeenIP == cleanIP) {
		s.mu.Unlock()
		return
	}
	shouldSave := now.Sub(s.savedLastSeen[sessionID]) >= time.Minute || rec.LastSeenIP != cleanIP
	rec.LastSeenAt = now
	rec.LastSeenIP = cleanIP
	rec.ExpiresAt = now.Add(DefaultSessionTTL)
	s.sessions[sessionID] = rec

	var snap []SessionRecord
	var seq uint64
	if shouldSave {
		s.saveSeq++
		seq = s.saveSeq
		snap = make([]SessionRecord, 0, len(s.sessions))
		for _, r := range s.sessions {
			snap = append(snap, r)
		}
	}
	s.mu.Unlock()

	if shouldSave {
		if err := s.persistSnapshotLocked(snap, seq); err != nil {
			slog.Warn("[Auth] 保存会话续期失败", "err", err)
		}
	}
}

// ListUserSessions returns all non-expired sessions for userID sorted newest-active first.
func (s *SessionStore) ListUserSessions(userID, currentSessionID string) []SessionView {
	if s == nil {
		return []SessionView{}
	}
	now := time.Now()
	s.mu.RLock()
	out := make([]SessionView, 0)
	for _, rec := range s.sessions {
		if rec.UserID != userID {
			continue
		}
		if !rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt) {
			continue
		}
		out = append(out, SessionView{
			SessionID:  rec.SessionID,
			UserID:     rec.UserID,
			ClientType: rec.ClientType,
			ClientName: rec.ClientName,
			CreatedAt:  rec.CreatedAt,
			ExpiresAt:  rec.ExpiresAt,
			LastSeenAt: rec.LastSeenAt,
			LastSeenIP: rec.LastSeenIP,
			Current:    rec.SessionID == currentSessionID,
		})
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Current != out[j].Current {
			return out[i].Current
		}
		return out[i].LastSeenAt.After(out[j].LastSeenAt)
	})
	return out
}

// CountUserSessions returns the number of active sessions per userID.
func (s *SessionStore) CountUserSessions() map[string]int {
	counts := make(map[string]int)
	if s == nil {
		return counts
	}
	now := time.Now()
	s.mu.RLock()
	for _, rec := range s.sessions {
		if !rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt) {
			continue
		}
		counts[rec.UserID]++
	}
	s.mu.RUnlock()
	return counts
}

// RevokeSession deletes sessionID, immediately cancels active WS/SSE connections, and fires hooks.
func (s *SessionStore) RevokeSession(sessionID string) (string, error) {
	var ownerID string
	err := s.editSessions(func(m map[string]SessionRecord) error {
		rec, ok := m[sessionID]
		if !ok {
			return errSessionNotFound
		}
		ownerID = rec.UserID
		delete(m, sessionID)
		return nil
	})
	if err != nil {
		return "", err
	}
	s.finishRevocation(ownerID, sessionID)
	return ownerID, nil
}

// Call external hooks only after releasing store locks.
func (s *SessionStore) finishRevocation(ownerID, sessionID string) {
	s.conns.CloseSession(sessionID)
	s.mu.RLock()
	cb := s.onSessionRevoked
	s.mu.RUnlock()
	if cb != nil {
		cb(ownerID, sessionID)
	}
}

// RevokeUserSessions deletes all sessions for userID (optionally keeping keepSessionID),
// immediately closing active WS/SSE connections.
func (s *SessionStore) RevokeUserSessions(userID, keepSessionID string) (int, error) {
	var removedIDs []string
	err := s.editSessions(func(m map[string]SessionRecord) error {
		for sid, rec := range m {
			if rec.UserID != userID {
				continue
			}
			if keepSessionID != "" && sid == keepSessionID {
				continue
			}
			removedIDs = append(removedIDs, sid)
			delete(m, sid)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.conns.CloseUser(userID, keepSessionID)
	s.mu.RLock()
	onSess := s.onSessionRevoked
	onUsr := s.onUserRevoked
	s.mu.RUnlock()
	for _, sid := range removedIDs {
		if onSess != nil {
			onSess(userID, sid)
		}
	}
	if keepSessionID == "" && onUsr != nil {
		onUsr(userID)
	}
	return len(removedIDs), nil
}

// PruneExpired releases connections and registrations just like an explicit logout.
// An expired session is invalid even if saving the smaller snapshot fails. Retry
// the disk cleanup on the next tick and never report a failed save as a removal.
func (s *SessionStore) PruneExpired() int {
	now := time.Now()
	s.mu.RLock()
	hasExpired := false
	for _, rec := range s.sessions {
		if !rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt) {
			hasExpired = true
			break
		}
	}
	s.mu.RUnlock()
	if !hasExpired {
		return 0
	}
	var expired []SessionRecord
	err := s.editSessions(func(m map[string]SessionRecord) error {
		for sid, rec := range m {
			if !rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt) {
				expired = append(expired, rec)
				delete(m, sid)
			}
		}
		if len(expired) == 0 {
			return errNoOpPrune
		}
		return nil
	})
	for _, rec := range expired {
		s.finishRevocation(rec.UserID, rec.SessionID)
	}
	if err != nil && !errors.Is(err, errNoOpPrune) {
		slog.Warn("[Auth] 保存过期会话清理结果失败，将重试", "err", err)
		return 0
	}
	return len(expired)
}

var errNoOpPrune = errors.New("no expired sessions")

// IssueWSTicket creates a 30s single-use ticket bound to sessionID.
func (s *SessionStore) IssueWSTicket(sessionID string) (string, error) {
	if s == nil || s.wsTickets == nil {
		return "", errors.New("ws ticket store unavailable")
	}
	return s.wsTickets.Issue(sessionID)
}

// ValidateWSTicket consumes a one-time ticket and returns the active SessionRecord.
func (s *SessionStore) ValidateWSTicket(ticket string) (*SessionRecord, bool) {
	if s == nil || s.wsTickets == nil || ticket == "" {
		return nil, false
	}
	sid, ok := s.wsTickets.Validate(ticket)
	if !ok || sid == "" {
		return nil, false
	}
	return s.GetSession(sid)
}

// IssueSidecarSession creates a 30m sidecar cookie token bound to sessionID.
func (s *SessionStore) IssueSidecarSession(sessionID string) (string, error) {
	if s == nil || s.sidecarSessions == nil {
		return "", errors.New("sidecar session store unavailable")
	}
	return s.sidecarSessions.Issue(sessionID)
}

// ValidateSidecarSession validates a sidecar cookie token without consuming it.
func (s *SessionStore) ValidateSidecarSession(token string) (*SessionRecord, bool) {
	if s == nil || s.sidecarSessions == nil || token == "" {
		return nil, false
	}
	sid, ok := s.sidecarSessions.Validate(token)
	if !ok || sid == "" {
		return nil, false
	}
	return s.GetSession(sid)
}
