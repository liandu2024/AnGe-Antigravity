package auth

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUsersStoreInitAdminAndMigration(t *testing.T) {
	// 1. Fresh install: InitAdmin succeeds once, second call fails with ErrAlreadyInitialized.
	dir := t.TempDir()
	st, err := NewUsersStore(dir)
	if err != nil {
		t.Fatalf("NewUsersStore: %v", err)
	}
	if st.IsInitialized() {
		t.Fatal("fresh store should not be initialized")
	}
	if _, err := st.InitAdmin("short", "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("expected ErrWeakPassword, got %v", err)
	}
	admin, err := st.InitAdmin("StrongPass123!", "StrongPass123!")
	if err != nil {
		t.Fatalf("InitAdmin failed: %v", err)
	}
	if admin.ID != BuiltInAdminUserID || admin.Role != RoleAdmin {
		t.Fatalf("unexpected admin record: %+v", admin)
	}
	if _, err := st.InitAdmin("AnotherPass123!", "AnotherPass123!"); !errors.Is(err, ErrAlreadyInitialized) {
		t.Fatalf("expected ErrAlreadyInitialized on second init, got %v", err)
	}

	// Authenticate with valid and invalid credentials.
	if _, err := st.AuthenticatePassword("admin", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
	authed, err := st.AuthenticatePassword("ADMIN", "StrongPass123!")
	if err != nil || authed.ID != BuiltInAdminUserID {
		t.Fatalf("expected admin auth success, got %v %v", authed, err)
	}

	// 2. Legacy v1.9.x admin_console.json migration (including 4-char legacy password).
	legacyDir := t.TempDir()
	salt := []byte("0123456789abcdef")
	legacyHash := hashAdminPassword("1234", salt)
	legacyPayload, _ := json.Marshal(AdminConsoleConfig{
		PasswordSalt:    hex.EncodeToString(salt),
		PasswordHash:    legacyHash,
		PasswordVersion: 3,
	})
	if err := os.WriteFile(filepath.Join(legacyDir, AdminConsoleConfigFilename), legacyPayload, 0600); err != nil {
		t.Fatal(err)
	}

	migrated, err := NewUsersStore(legacyDir)
	if err != nil {
		t.Fatalf("migrated NewUsersStore: %v", err)
	}
	if !migrated.IsInitialized() {
		t.Fatal("expected migrated store to be initialized")
	}
	if _, err := os.Stat(filepath.Join(legacyDir, AdminConsoleConfigFilename+".v1.bak")); err != nil {
		t.Fatalf("expected v1 backup file, got %v", err)
	}
	if u, err := migrated.AuthenticatePassword("admin", "1234"); err != nil || u.PasswordVersion != 3 {
		t.Fatalf("legacy migrated password failed auth: user=%v err=%v", u, err)
	}
}

func TestUsersStoreOIDCProvisioningConflictAndSecretSealing(t *testing.T) {
	dir := t.TempDir()
	st, err := NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InitAdmin("AdminPass1234", "AdminPass1234"); err != nil {
		t.Fatal(err)
	}

	// Configure OIDC with sealed secret.
	en := true
	iss := "https://auth.example.com/o/agy/"
	cid := "client-1"
	sec := "super-oidc-secret-xyz"
	view, inv, err := st.SetOIDCConfig(UpdateOIDCInput{
		Enabled:      &en,
		IssuerURL:    &iss,
		ClientID:     &cid,
		ClientSecret: &sec,
	})
	if err != nil {
		t.Fatalf("SetOIDCConfig: %v", err)
	}
	if inv != 0 || !view.HasClientSecret || view.ClientSecretMask == "" {
		t.Fatalf("unexpected OIDC view: %+v", view)
	}
	if revealed, err := st.RevealOIDCSecret(); err != nil || revealed != sec {
		t.Fatalf("RevealOIDCSecret mismatch: %q err=%v", revealed, err)
	}

	// Updating other fields with empty secret must preserve existing secret.
	dn := "Authentik SSO"
	if _, _, err := st.SetOIDCConfig(UpdateOIDCInput{DisplayName: &dn}); err != nil {
		t.Fatal(err)
	}
	if revealed, err := st.RevealOIDCSecret(); err != nil || revealed != sec {
		t.Fatalf("secret overwritten on blank update: %q err=%v", revealed, err)
	}

	// 1. First-time external OIDC login with no duplicate auto-creates zero-permission user.
	alice, created, err := st.FindOrProvisionOIDCUser(iss, "sub-alice-1", "alice", "Alice", "alice@studio.dev", true)
	if err != nil || !created {
		t.Fatalf("expected auto-provisioned alice, created=%v err=%v", created, err)
	}
	if alice.Permissions.Platforms.Antigravity || alice.Permissions.Platforms.ChatGPT || alice.Permissions.ProjectMode != ProjectModeNone {
		t.Fatalf("new OIDC user must have zero permissions, got %+v", alice.Permissions)
	}

	// 2. Subsequent login with same (issuer, sub) returns existing user without recreating.
	alice2, created2, err := st.FindOrProvisionOIDCUser(iss, "sub-alice-1", "alice", "Alice", "alice@studio.dev", true)
	if err != nil || created2 || alice2.ID != alice.ID {
		t.Fatalf("expected existing alice on repeat login, created=%v err=%v", created2, err)
	}

	// 3. Duplicate username ("admin") or duplicate email ("alice@studio.dev") from different sub must REJECT (no silent merge).
	var conflictErr *OIDCConflictError
	if _, _, err := st.FindOrProvisionOIDCUser(iss, "sub-attacker", "admin", "Attacker", "evil@example.com", true); !errors.As(err, &conflictErr) || conflictErr.Field != "username" {
		t.Fatalf("expected username conflict error, got %v", err)
	}
	if _, _, err := st.FindOrProvisionOIDCUser(iss, "sub-attacker-2", "alice2", "Alice2", "alice@studio.dev", true); !errors.As(err, &conflictErr) || conflictErr.Field != "email" {
		t.Fatalf("expected email conflict error, got %v", err)
	}

	// 4. Changing Issuer URL invalidates old bindings.
	newIss := "https://keycloak.example.com/realms/main"
	_, invalidated, err := st.SetOIDCConfig(UpdateOIDCInput{IssuerURL: &newIss})
	if err != nil || invalidated != 1 {
		t.Fatalf("expected 1 invalidated binding on issuer change, got %d err=%v", invalidated, err)
	}
	reloadedAlice, ok := st.GetUserByID(alice.ID)
	if !ok || reloadedAlice.OIDCBinding != nil {
		t.Fatalf("expected alice OIDC binding cleared, got %+v", reloadedAlice)
	}
}

func TestUsersStoreProtectBuiltInAdminAndAutoGrantProject(t *testing.T) {
	dir := t.TempDir()
	st, err := NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InitAdmin("AdminPass1234", "AdminPass1234"); err != nil {
		t.Fatal(err)
	}

	f := false
	if _, _, _, err := st.UpdateUser(BuiltInAdminUserID, UpdateUserInput{Enabled: &f}); !errors.Is(err, ErrCannotModifyBuiltInAdmin) {
		t.Fatalf("expected ErrCannotModifyBuiltInAdmin disabling admin, got %v", err)
	}
	if err := st.DeleteUser(BuiltInAdminUserID); !errors.Is(err, ErrCannotModifyBuiltInAdmin) {
		t.Fatalf("expected ErrCannotModifyBuiltInAdmin deleting admin, got %v", err)
	}

	bob, err := st.CreateUser(CreateUserInput{
		Username: "bob",
		Password: "BobPassword123",
		Permissions: UserPermissions{
			Platforms:        PlatformPermissions{Antigravity: true, ChatGPT: true},
			ProjectMode:      ProjectModeSelected,
			CanCreateProject: true,
		},
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	projDir := t.TempDir()
	key := CanonicalLocalProjectKey(LocalNodeID, projDir)
	updated, err := st.AppendUserProjectKey(bob.ID, key)
	if err != nil {
		t.Fatalf("AppendUserProjectKey: %v", err)
	}
	if updated.ACLVersion <= bob.ACLVersion || len(updated.Permissions.ProjectKeys) != 1 || updated.Permissions.ProjectKeys[0] != key {
		t.Fatalf("unexpected updated bob: %+v", updated)
	}
}

func TestResetUserPasswordByIDDoesNotMatchUsername(t *testing.T) {
	store, err := NewUsersStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.InitAdmin("admin value", "admin value"); err != nil {
		t.Fatal(err)
	}
	// A username that happens to look like an ID must not route a reset to that account.
	member, err := store.CreateUser(CreateUserInput{Username: "usr_member", Password: "original value"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ResetUserPasswordByID(member.Username, "changed value"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown ID unexpectedly matched a username: %v", err)
	}
	target, err := store.CreateUser(CreateUserInput{Username: "other", Password: "other value"})
	if err != nil {
		t.Fatal(err)
	}
	// Model a persisted record whose ID is exactly the earlier user's login name.
	store.data.Users[2].ID = member.Username
	updated, err := store.ResetUserPasswordByID(member.Username, "changed value")
	if err != nil || updated.Username != target.Username {
		t.Fatalf("expected a reset for the ID owner: %v", err)
	}
	if _, err := store.AuthenticatePassword(member.Username, "original value"); err != nil {
		t.Fatalf("unrelated account changed: %v", err)
	}
	if _, err := store.AuthenticatePassword(target.Username, "changed value"); err != nil {
		t.Fatalf("selected account did not change: %v", err)
	}
}
