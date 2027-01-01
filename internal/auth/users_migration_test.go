package auth

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsersStoreRejectsUnreadableOrDamagedSnapshots(t *testing.T) {
	for _, tc := range []struct {
		name string
		file string
		raw  string
	}{
		{"legacy empty", AdminConsoleConfigFilename, ""},
		{"legacy null", AdminConsoleConfigFilename, "null"},
		{"legacy truncated", AdminConsoleConfigFilename, `{"password_hash":`},
		{"legacy incomplete", AdminConsoleConfigFilename, `{"password_salt":"01"}`},
		{"legacy malformed", AdminConsoleConfigFilename, `{"password_hash":"not-hex","password_salt":"01"}`},
		{"current blank", UsersStoreFilename, " \n"},
		{"current truncated", UsersStoreFilename, `{"users":[`},
		{"current null", UsersStoreFilename, "null"},
		{"current missing array", UsersStoreFilename, "{}"},
		{"current missing admin", UsersStoreFilename, `{"users":[{"role":"user"}]}`},
		{"current partial admin", UsersStoreFilename, `{"users":[{"role":"admin","id":"usr_admin","username":"admin","enabled":true}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, tc.file)
			if err := os.WriteFile(file, []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			if users, err := NewUsersStore(dir); users != nil || err == nil || !strings.Contains(err.Error(), tc.file) {
				t.Fatalf("expected initialization error naming %s, got %v", tc.file, err)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != tc.raw {
				t.Fatalf("source changed: %v", err)
			}
			if tc.file == AdminConsoleConfigFilename {
				if _, err := os.Stat(filepath.Join(dir, UsersStoreFilename)); !os.IsNotExist(err) {
					t.Fatalf("migration wrote a user store: %v", err)
				}
			}
		})
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, AdminConsoleConfigFilename), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := NewUsersStore(dir); err == nil {
		t.Fatal("unreadable legacy configuration should prevent startup")
	}
}

func TestUsersStoreMigrationPreservesRollbackCopy(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, AdminConsoleConfigFilename)
	backup := legacy + ".v1.bak"
	current := filepath.Join(dir, UsersStoreFilename)
	raw := []byte(`{"password_hash":"` + strings.Repeat("01", 32) + `","password_salt":"` + strings.Repeat("02", 16) + `","public_url":"https://gateway.test"}`)
	if err := os.WriteFile(legacy, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(backup, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := NewUsersStore(dir); err == nil || !strings.Contains(err.Error(), ".v1.bak") {
		t.Fatalf("expected backup path conflict, got %v", err)
	}
	if err := os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backup, []byte("previous backup"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewUsersStore(dir); err == nil {
		t.Fatal("must not overwrite or silently reuse a different rollback copy")
	}
	if got, err := os.ReadFile(backup); err != nil || string(got) != "previous backup" {
		t.Fatalf("failed migration changed existing backup: %v", err)
	}
	if _, err := os.Stat(current); !os.IsNotExist(err) {
		t.Fatalf("migration persisted despite backup failure: %v", err)
	}
	if err := os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	// Exercise a failed users.json write and subsequent startup with the same backup.
	store := &UsersStore{dataDir: dir, filePath: dir}
	if migrated, err := store.migrateLegacyAdminConsoleLocked(); err == nil || migrated || store.IsInitialized() {
		t.Fatalf("write failure did not abort migration: %v", err)
	}
	retried, err := NewUsersStore(dir)
	if err != nil || !retried.IsInitialized() {
		t.Fatalf("retry failed: %v", err)
	}
	for _, path := range []string{legacy, backup} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(raw, got) {
			t.Fatalf("%s changed during migration: %v", path, err)
		}
	}
}

func TestUsersStoreNoLegacyPasswordAllowsInitialSetup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, AdminConsoleConfigFilename), []byte(`{"public_url":"https://gateway.test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := NewUsersStore(dir)
	if err != nil || store.IsInitialized() {
		t.Fatalf("expected a new installation: %v", err)
	}
	if err := store.DisableOIDC(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewUsersStore(dir)
	if err != nil || reopened.IsInitialized() {
		t.Fatalf("settings saved ahead of setup should be readable: %v", err)
	}
	if _, err := reopened.InitAdmin("test account", "test account"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, UsersStoreFilename), []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := reopened.ReloadFromDisk(); err == nil || !reopened.IsInitialized() {
		t.Fatal("damaged snapshot should not replace the live store")
	}
}
