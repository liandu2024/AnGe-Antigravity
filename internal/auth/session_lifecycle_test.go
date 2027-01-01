package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func newLifecycleFixture(t *testing.T) (*AccountHandler, *UserRecord, SessionRecord, string) {
	t.Helper()
	dir := t.TempDir()
	users, err := NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := NewAccountHandler(users, s, "test")
	t.Cleanup(h.Close)
	u, err := users.InitAdmin("example-pass", "example-pass")
	if err != nil {
		t.Fatal(err)
	}
	rec, tok, err := s.CreateSession(u.ID, "web", "fixture", "", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	return h, u, rec, tok
}

func TestExpiredSessionStopsStreamsAndCannotSlide(t *testing.T) {
	s, err := NewSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rec, tok, err := s.CreateSession("member", "web", "fixture", "", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer s.ActiveConns().Register(rec.UserID, rec.SessionID, cancel)()
	called := 0
	s.SetRevocationHooks(func(uid, sid string) {
		called++
		if uid != rec.UserID || sid != rec.SessionID {
			t.Error("unexpected revoked session")
		}
		if _, ok := s.GetSession(sid); ok {
			t.Error("revocation hook saw an active session")
		}
	}, nil)
	s.mu.Lock()
	rec.ExpiresAt = time.Now().Add(-time.Hour)
	s.sessions[rec.SessionID] = rec
	s.mu.Unlock()
	s.UpdateLastSeen(rec.SessionID, "127.0.0.2")
	if _, ok := s.ValidateToken(tok); ok {
		t.Fatal("late activity revived an expired session")
	}
	if s.PruneExpired() != 1 || s.PruneExpired() != 0 || called != 1 || ctx.Err() == nil {
		t.Fatalf("expired session cleanup: calls=%d, cancelled=%t", called, ctx.Err() != nil)
	}
}

func TestSlidingSessionRenewsCookieOnce(t *testing.T) {
	h, _, rec, tok := newLifecycleFixture(t)
	s := h.sessions
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/", h.HandleAuthRoutes)
	mux.HandleFunc("/gateway/protected", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	router := AccountAuthMiddleware(h.users, s, AccountAuthPolicy{}, mux)
	request := func(path string, bearer bool) []*http.Cookie {
		t.Helper()
		req := httptest.NewRequest("GET", "https://test.example"+path, nil)
		req.RemoteAddr = "127.0.0.1:5001"
		if bearer {
			req.Header.Set("Authorization", "Bearer "+tok)
		} else {
			req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tok})
		}
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatalf("%s returned %d", path, rr.Code)
		}
		return rr.Result().Cookies()
	}
	for _, path := range []string{"/gateway/protected", "/api/v1/auth/me", "/api/v1/auth/status"} {
		if len(request(path, false)) != 0 {
			t.Fatal("fresh cookie reissued")
		}
		if err := s.editSessions(func(all map[string]SessionRecord) error {
			r := all[rec.SessionID]
			r.CreatedAt = time.Now().Add(-DefaultSessionTTL + time.Hour)
			r.LastSeenAt = r.CreatedAt
			r.ExpiresAt = r.CreatedAt.Add(DefaultSessionTTL)
			all[r.SessionID] = r
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		s.mu.Lock()
		delete(s.cookieRenewedAt, rec.SessionID)
		s.mu.Unlock()
		if len(request(path, true)) != 0 {
			t.Fatal("bearer wrote a cookie")
		}
		c := request(path, false)
		if len(c) != 1 || c[0].Name != SessionCookieName || c[0].Value != tok || !c[0].Secure || !c[0].HttpOnly || c[0].SameSite != http.SameSiteLaxMode || c[0].MaxAge != int(DefaultSessionTTL.Seconds()) {
			t.Fatalf("%s did not renew the original secure cookie", path)
		}
		now, ok := s.GetSession(rec.SessionID)
		if !ok || time.Until(now.ExpiresAt) < DefaultSessionTTL-time.Minute {
			t.Errorf("%s server expiry did not slide", path)
		}
		if len(request(path, false)) != 0 {
			t.Fatalf("%s renewed twice", path)
		}
	}
}

func TestRevokeWriteErrorsAreNotSuccess(t *testing.T) {
	h, admin, rec, tok := newLifecycleFixture(t)
	s := h.sessions
	member, err := h.users.CreateUser(CreateUserInput{Username: "example-member", Password: "example-pass"})
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := s.CreateSession(member.ID, "ios", "fixture", "", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer s.ActiveConns().Register(m.UserID, m.SessionID, cancel)()
	// Replace the test snapshot with a directory. Atomic rename must fail
	// even on machines where the test process can write read-only files.
	if err := os.Remove(s.filePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.filePath, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "local-test-only")
	base := "/api/v1/admin/users/" + member.ID
	for _, tc := range []struct {
		method, path, body string
		partial            bool
	}{
		{"POST", "/api/v1/auth/logout", "", false},
		{"POST", "/api/v1/auth/password", `{"current_password":"example-pass","new_password":"example-changed","confirm_password":"example-changed"}`, true},
		{"POST", base + "/reset-password", `{"new_password":"changed-again"}`, true},
		{"POST", "/api/v1/internal/cli/reset-password", `{"username":"example-member","new_password":"cli-changed"}`, true},
		{"PATCH", base, `{"enabled":false}`, true},
		{"DELETE", base, "", true},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.RemoteAddr = "127.0.0.1:5100"
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tok})
		rr := httptest.NewRecorder()
		switch {
		case strings.HasPrefix(tc.path, "/api/v1/admin/"):
			h.HandleAdminUserAndOIDCRoutes(rr, req)
		case strings.HasPrefix(tc.path, "/api/v1/internal/"):
			req.Header.Set("Authorization", "Bearer local-test-only")
			h.HandleInternalCLIRoutes(rr, req)
		default:
			h.HandleAuthRoutes(rr, req)
		}
		var result struct {
			Code    string
			Partial bool `json:"partial_success"`
		}
		if rr.Code != 500 || json.Unmarshal(rr.Body.Bytes(), &result) != nil || result.Code != "session_revoke_failed" || result.Partial != tc.partial {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, rr.Code, rr.Body.String())
		}
		if len(rr.Result().Cookies()) != 0 {
			t.Error("failed revoke cleared active cookie")
		}
	}
	if ctx.Err() == nil {
		t.Fatal("account changes did not disconnect live streams")
	}
	if _, ok := s.GetSession(rec.SessionID); !ok {
		t.Fatal("failed save silently removed session")
	}
	if _, err := h.users.AuthenticatePassword(admin.Username, "example-changed"); err != nil {
		t.Fatal("password change did not commit")
	}
	if err := os.Remove(s.filePath); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tok})
	rr := httptest.NewRecorder()
	h.HandleAuthRoutes(rr, req)
	if rr.Code != 200 || len(rr.Result().Cookies()) == 0 {
		t.Fatal("logout retry failed")
	}
	if _, ok := s.GetSession(rec.SessionID); ok {
		t.Fatal("session still active after retry")
	}
}
