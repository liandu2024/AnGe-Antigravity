package notifier

import (
	"os"
	"path/filepath"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestCanDeliverPushToUserRBACAndRevocation(t *testing.T) {
	tmpDir := t.TempDir()
	projAllowed := filepath.Join(tmpDir, "workspace", "allowed")
	projDenied := filepath.Join(tmpDir, "workspace", "denied")
	_ = os.MkdirAll(projAllowed, 0o755)
	_ = os.MkdirAll(projDenied, 0o755)

	users, err := auth.NewUsersStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	adminUser, err := users.InitAdmin("AdminPass123!", "AdminPass123!")
	if err != nil {
		t.Fatal(err)
	}
	alice, err := users.CreateUser(auth.CreateUserInput{
		Username: "alice",
		Password: "AlicePass123!",
		Permissions: auth.UserPermissions{
			Platforms:   auth.PlatformPermissions{Antigravity: true, ChatGPT: false},
			ProjectMode: auth.ProjectModeSelected,
			ProjectKeys: []string{auth.CanonicalLocalProjectKey(auth.LocalNodeID, projAllowed)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	resolver := func(cascadeID, sourceNodeID string) (string, string, string, []string, bool) {
		switch cascadeID {
		case "cid-allowed":
			return auth.EngineAntigravity, "p-allowed", projAllowed, nil, true
		case "cid-denied":
			return auth.EngineAntigravity, "p-denied", projDenied, nil, true
		case "cx_thread1":
			return auth.EngineChatGPT, "p-allowed", projAllowed, nil, true
		default:
			return "", "", "", nil, false
		}
	}

	// 1. Admin receives everything, including quota/admin-only alerts.
	if !CanDeliverPushToUser(users, resolver, adminUser.ID, PushPayload{Category: "quota_alert", AdminOnly: true}) {
		t.Fatal("admin should receive quota alert")
	}
	// 2. Non-admin never receives admin-only / quota alerts.
	if CanDeliverPushToUser(users, resolver, alice.ID, PushPayload{Category: "quota_alert", AdminOnly: true}) {
		t.Fatal("non-admin must not receive quota alert")
	}
	// 3. Legacy unowned device fails closed when UsersStore is active.
	if CanDeliverPushToUser(users, resolver, "", PushPayload{CascadeID: "cid-allowed"}) {
		t.Fatal("unowned device must fail closed")
	}
	// 4. Alice receives allowed Antigravity project push, denied other project & ChatGPT & unknown cascade.
	if !CanDeliverPushToUser(users, resolver, alice.ID, PushPayload{CascadeID: "cid-allowed"}) {
		t.Fatal("alice should receive push for allowed project")
	}
	if CanDeliverPushToUser(users, resolver, alice.ID, PushPayload{CascadeID: "cid-denied"}) {
		t.Fatal("alice must not receive push for denied project")
	}
	if CanDeliverPushToUser(users, resolver, alice.ID, PushPayload{CascadeID: "cx_thread1"}) {
		t.Fatal("alice must not receive ChatGPT push when platform disabled")
	}
	if CanDeliverPushToUser(users, resolver, alice.ID, PushPayload{CascadeID: "cid-unknown"}) {
		t.Fatal("alice must fail closed on unresolved cascade project")
	}

	// 5. PushDeviceStore session/user purge works atomically.
	ps, err := NewPushDeviceStore(filepath.Join(tmpDir, "push_devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	enabled := true
	err = ps.UpsertFCMToken("dev-1", "fcm-token-123456789012345678901234567890", "en", &enabled)
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.BindOwner("dev-1", alice.ID, "sess-1"); err != nil {
		t.Fatal(err)
	}
	if removed := ps.DeleteBySessionID("sess-1"); removed != 1 {
		t.Fatalf("expected 1 device removed by session, got %d", removed)
	}
	if len(ps.ListFCMTargets()) != 0 {
		t.Fatal("expected 0 remaining FCM targets after session purge")
	}
}
