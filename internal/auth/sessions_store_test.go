package auth

import (
	"context"
	"testing"
)

func TestSessionStoreLifecycleAndActiveConnCancellation(t *testing.T) {
	dir := t.TempDir()
	st, err := NewSessionStore(dir)
	if err != nil {
		t.Fatalf("NewSessionStore: %v", err)
	}
	defer st.Close()

	rec1, tok1, err := st.CreateSession("usr_bob", "web", "macOS · Chrome", "Mozilla/5.0 Chrome/130", "127.0.0.1:1234")
	if err != nil {
		t.Fatalf("CreateSession 1: %v", err)
	}
	rec2, tok2, err := st.CreateSession("usr_bob", "ios", "", "", "192.168.1.5:5555")
	if err != nil {
		t.Fatalf("CreateSession 2: %v", err)
	}

	if got, ok := st.ValidateToken(tok1); !ok || got.SessionID != rec1.SessionID {
		t.Fatalf("ValidateToken 1 failed: ok=%v got=%+v", ok, got)
	}

	// Register live WS cancel funcs on both sessions.
	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())
	unreg1 := st.ActiveConns().Register("usr_bob", rec1.SessionID, cancel1)
	defer unreg1()
	unreg2 := st.ActiveConns().Register("usr_bob", rec2.SessionID, cancel2)
	defer unreg2()

	// Revoke session 1: cancels ctx1 immediately, keeps ctx2 alive.
	if owner, err := st.RevokeSession(rec1.SessionID); err != nil || owner != "usr_bob" {
		t.Fatalf("RevokeSession: owner=%q err=%v", owner, err)
	}
	if ctx1.Err() == nil {
		t.Fatal("expected ctx1 cancelled on session revocation")
	}
	if ctx2.Err() != nil {
		t.Fatal("ctx2 should remain active")
	}
	if _, ok := st.ValidateToken(tok1); ok {
		t.Fatal("revoked token 1 must not validate")
	}

	// Issue and consume one-time WS ticket on session 2.
	ticket, err := st.IssueWSTicket(rec2.SessionID)
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}
	if got, ok := st.ValidateWSTicket(ticket); !ok || got.SessionID != rec2.SessionID {
		t.Fatalf("ValidateWSTicket failed: ok=%v got=%+v", ok, got)
	}
	if _, ok := st.ValidateWSTicket(ticket); ok {
		t.Fatal("WS ticket must be single-use")
	}

	// Revoke all remaining user sessions -> cancels ctx2.
	removed, err := st.RevokeUserSessions("usr_bob", "")
	if err != nil || removed != 1 {
		t.Fatalf("RevokeUserSessions: removed=%d err=%v", removed, err)
	}
	if ctx2.Err() == nil {
		t.Fatal("expected ctx2 cancelled on user revocation")
	}
	if _, ok := st.ValidateToken(tok2); ok {
		t.Fatal("revoked token 2 must not validate")
	}
}

func TestRateLimiterLRUEvictionPreventsAdminDoS(t *testing.T) {
	rl := NewRateLimiter()
	defer rl.Close()
	rl.maxEntries = 4

	for i := 0; i < 4; i++ {
		if !rl.Allow("ip:"+string(rune('a'+i)), 2, 10*60*1e9) {
			t.Fatalf("expected key %d allowed", i)
		}
	}
	// 5th distinct key must evict oldest instead of denying all new logins.
	if !rl.Allow("admin-ip", 2, 10*60*1e9) {
		t.Fatal("expected new key allowed via LRU eviction at capacity")
	}
}
