package notifier

import (
	"path/filepath"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestPushReconcileOfflineRevocationsAndCheckLiveSession(t *testing.T) {
	dir := t.TempDir()
	s, err := auth.NewSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _, err := s.CreateSession("member", "web", "one", "", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := s.CreateSession("member", "ios", "two", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevokeSession(a.SessionID); err != nil {
		t.Fatal(err)
	}
	nativePath := filepath.Join(dir, "native.json")
	webPath := filepath.Join(dir, "browser.json")
	ps, err := NewPushDeviceStore(nativePath)
	if err != nil {
		t.Fatal(err)
	}
	wp := &WebPushClient{subs: make(map[string]WebPushSubscription), subsPath: webPath}
	for name, sid := range map[string]string{"valid": b.SessionID, "offline": a.SessionID, "missing": "", "different-owner": b.SessionID} {
		uid := b.UserID
		if name == "different-owner" {
			uid = "another"
		}
		ps.devices[name] = &PushDeviceRecord{UserID: uid, SessionID: sid, DeviceID: name, Platform: "ios", NotificationsEnabled: true, LiveActivitiesEnabled: true, APNSDeviceToken: name, FCMDeviceToken: name, PushToStartToken: name}
		wp.subs[name] = WebPushSubscription{UserID: uid, SessionID: sid, DeviceID: name, Endpoint: name, P256DH: "fixture", Auth: "fixture"}
	}
	n := &Notifier{pushStore: ps, webPush: wp}
	if err := n.BindPushSessions(s); err != nil {
		t.Fatal(err)
	}
	if len(ps.devices) != 1 || ps.devices["valid"] == nil || wp.Count() != 1 || wp.subs["valid"].SessionID != b.SessionID {
		t.Fatal("startup reconciliation kept a stale subscription or lost the valid one")
	}
	reloaded, err := NewPushDeviceStore(nativePath)
	if err != nil {
		t.Fatal(err)
	}
	reloadedWP := &WebPushClient{subs: make(map[string]WebPushSubscription), subsPath: webPath}
	reloadedWP.loadSubs()
	if len(reloaded.devices) != 1 || reloadedWP.Count() != 1 {
		t.Error("reconciliation was not saved")
	}
	if len(ps.ListAlertTargets()) != 1 || len(ps.ListLiveActivityTargets("thread", true)) != 1 || len(ps.ListFCMTargets()) != 1 {
		t.Fatal("active session unexpectedly excluded")
	}
	// No cleanup hook: the delivery paths must check independently.
	if _, err := s.RevokeSession(b.SessionID); err != nil {
		t.Fatal(err)
	}
	if len(ps.ListAlertTargets()) != 0 || len(ps.ListLiveActivityTargets("thread", true)) != 0 || len(ps.ListFCMTargets()) != 0 || pushSessionActive(wp.sessions, b.UserID, b.SessionID) {
		t.Fatal("revoked but not yet purged device eligible for push")
	}
	n.PurgePushBySession(b.SessionID)
	if len(ps.devices) != 0 || wp.Count() != 0 {
		t.Fatal("session cleanup left registrations behind")
	}
}
