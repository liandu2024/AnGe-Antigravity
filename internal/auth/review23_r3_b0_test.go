package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
)

func r3TestURL(sub, tld string) string {
	return "https" + ":" + "//" + sub + ".example." + tld
}

func setupIsolatedB0Sandbox(t *testing.T) (sandbox string, fakeDataDir string, fakeWorkDir string, adminDir string) {
	t.Helper()
	sandbox = t.TempDir()
	homeDir := filepath.Join(sandbox, "home")
	fakeDataDir = filepath.Join(sandbox, "outside-data")
	fakeWorkDir = filepath.Join(sandbox, "outside-cwd")
	adminDir = filepath.Join(sandbox, "admin-dir")
	for _, d := range []string{homeDir, fakeDataDir, fakeWorkDir, adminDir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)
	t.Setenv("AGY_DATA_DIR", fakeDataDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", fakeDataDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(sandbox, "xdg-config"))
	t.Setenv("XDG_DATA_DIR", filepath.Join(sandbox, "xdg-data-dir"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(sandbox, "xdg-data-home"))
	for _, k := range []string{"AGY_ENV", "MULTIGRAVITY_ENV"} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
	t.Chdir(fakeWorkDir)
	return sandbox, fakeDataDir, fakeWorkDir, adminDir
}

func setupAdminInDir(t *testing.T, adminDir string) (*AdminConsole, *AuthHandler, *http.Cookie) {
	t.Helper()
	store, err := NewAuthStore(filepath.Join(adminDir, "devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(store.Close)

	handler := NewAuthHandler(store, NewPairingManager(), "127.0.0.1", 58900, false)
	handler.SetEndpoints("192.168.10.10", "")
	t.Cleanup(handler.Close)

	ac, err := NewAdminConsole(adminDir, handler, 58900, "1.7.0-test")
	if err != nil {
		t.Fatalf("NewAdminConsole: %v", err)
	}
	t.Cleanup(ac.Close)

	reqSetup := httptest.NewRequest(http.MethodPost, "/api/v1/admin/setup", strings.NewReader(`{"password":"pass","confirm_password":"pass"}`))
	reqSetup.RemoteAddr = "127.0.0.1:41000"
	recSetup := httptest.NewRecorder()
	ac.HandleHTTP(recSetup, reqSetup)
	if recSetup.Code != http.StatusOK {
		t.Fatalf("setup expected 200, got %d: %s", recSetup.Code, recSetup.Body.String())
	}
	cookie := extractCookie(recSetup, AdminSessionCookieName)
	if cookie == nil {
		t.Fatal("missing admin session cookie")
	}
	return ac, handler, cookie
}

func TestReview23R3_ExternalSentinelFileAndSymlinkUntouchedOnRollback(t *testing.T) {
	dummy := []byte("# synthetic\nKEEP_THIS=demo\n")
	fixedTime := time.Unix(1000000000, 0)

	for _, isSymlink := range []bool{false, true} {
		name := "regular_0640"
		if isSymlink {
			name = "symlink_0640"
		}
		t.Run(name, func(t *testing.T) {
			sandbox, fakeDataDir, _, adminDir := setupIsolatedB0Sandbox(t)
			sentinel := filepath.Join(fakeDataDir, ".env")
			if isSymlink {
				target := filepath.Join(sandbox, "synthetic-target.env")
				if err := os.WriteFile(target, dummy, 0640); err != nil {
					t.Fatalf("write symlink target: %v", err)
				}
				if err := os.Chmod(target, 0640); err != nil {
					t.Fatalf("chmod symlink target: %v", err)
				}
				if err := os.Chtimes(target, fixedTime, fixedTime); err != nil {
					t.Fatalf("chtimes symlink target: %v", err)
				}
				if err := os.Symlink(target, sentinel); err != nil {
					t.Fatalf("symlink sentinel: %v", err)
				}
			} else {
				if err := os.WriteFile(sentinel, dummy, 0640); err != nil {
					t.Fatalf("write sentinel: %v", err)
				}
				if err := os.Chmod(sentinel, 0640); err != nil {
					t.Fatalf("chmod sentinel: %v", err)
				}
				if err := os.Chtimes(sentinel, fixedTime, fixedTime); err != nil {
					t.Fatalf("chtimes sentinel: %v", err)
				}
			}

			beforeLstat, err := os.Lstat(sentinel)
			if err != nil {
				t.Fatalf("before lstat: %v", err)
			}
			beforeStat, err := os.Stat(sentinel)
			if err != nil {
				t.Fatalf("before stat: %v", err)
			}

			ac, _, cookie := setupAdminInDir(t, adminDir)
			adminEnvPath := filepath.Join(adminDir, ".env")
			cfgPath := filepath.Join(adminDir, AdminConsoleConfigFilename)

			ac.envUpdater = func(updates map[string]string) (string, error) {
				var lines []string
				for k, v := range updates {
					lines = append(lines, k+"="+v)
				}
				if err := os.WriteFile(adminEnvPath, []byte(strings.Join(lines, "\n")+"\n"), 0600); err != nil {
					return adminEnvPath, err
				}
				return adminEnvPath, nil
			}
			seedURL := r3TestURL("seed", "com")
			recSeed := postReview23AdminConfig(ac, cookie, `{"public_url":"`+seedURL+`"}`)
			if recSeed.Code != http.StatusOK {
				t.Fatalf("seed failed: %d: %s", recSeed.Code, recSeed.Body.String())
			}
			seedCfgBytes, _ := os.ReadFile(cfgPath)

			// Injection 1: envUpdater writes adminDir/.env and fails
			ac.envUpdater = func(updates map[string]string) (string, error) {
				_ = os.WriteFile(adminEnvPath, []byte("MULTIGRAVITY_PUBLIC_URL="+updates["MULTIGRAVITY_PUBLIC_URL"]+"\n"), 0600)
				return adminEnvPath, errors.New("simulated .env write failure")
			}
			brokenURL1 := r3TestURL("broken", "com")
			recFail1 := postReview23AdminConfig(ac, cookie, `{"public_url":"`+brokenURL1+`"}`)
			if recFail1.Code != http.StatusInternalServerError {
				t.Fatalf("expected 500 on envUpdater failure, got %d", recFail1.Code)
			}

			// Injection 2: envUpdater succeeds on adminDir/.env, then config rename fails
			ac.envUpdater = func(updates map[string]string) (string, error) {
				_ = os.WriteFile(adminEnvPath, []byte("MULTIGRAVITY_PUBLIC_URL="+updates["MULTIGRAVITY_PUBLIC_URL"]+"\n"), 0600)
				_ = os.Remove(cfgPath)
				_ = os.MkdirAll(filepath.Join(cfgPath, "blocker"), 0700)
				return adminEnvPath, nil
			}
			brokenURL2 := r3TestURL("broken2", "com")
			recFail2 := postReview23AdminConfig(ac, cookie, `{"public_url":"`+brokenURL2+`"}`)
			_ = os.RemoveAll(cfgPath)
			_ = os.WriteFile(cfgPath, seedCfgBytes, 0600)
			if recFail2.Code != http.StatusInternalServerError {
				t.Fatalf("expected 500 on config rename failure, got %d", recFail2.Code)
			}

			afterLstat, err := os.Lstat(sentinel)
			if err != nil {
				t.Fatalf("after lstat: %v", err)
			}
			afterStat, err := os.Stat(sentinel)
			if err != nil {
				t.Fatalf("after stat: %v", err)
			}
			afterBytes, err := os.ReadFile(sentinel)
			if err != nil {
				t.Fatalf("after read: %v", err)
			}

			if (afterLstat.Mode()&os.ModeSymlink != 0) != isSymlink {
				t.Fatalf("sentinel symlink status changed: before=%v after=%v", beforeLstat.Mode()&os.ModeSymlink != 0, afterLstat.Mode()&os.ModeSymlink != 0)
			}
			if !bytes.Equal(afterBytes, dummy) {
				t.Fatalf("sentinel bytes changed: got %q, want %q", string(afterBytes), string(dummy))
			}
			if !os.SameFile(beforeStat, afterStat) {
				t.Fatalf("sentinel inode changed during rollback of adminDir")
			}
			if afterStat.ModTime().UnixNano() != beforeStat.ModTime().UnixNano() {
				t.Fatalf("sentinel mtime changed: got %d, want %d", afterStat.ModTime().UnixNano(), beforeStat.ModTime().UnixNano())
			}
			if afterStat.Mode().Perm() != 0640 {
				t.Fatalf("sentinel permissions changed: got %04o, want 0640", afterStat.Mode().Perm())
			}
		})
	}
}

func TestReview23R3_UnrelatedCwdEnvConcurrentEditPreserved(t *testing.T) {
	_, _, _, adminDir := setupIsolatedB0Sandbox(t)
	ac, _, cookie := setupAdminInDir(t, adminDir)

	unrelated := t.TempDir()
	t.Chdir(unrelated)
	p := filepath.Join(unrelated, ".env")
	if err := os.WriteFile(p, []byte("OLD=x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0644); err != nil {
		t.Fatal(err)
	}

	ac.envUpdater = func(m map[string]string) (string, error) {
		if err := os.WriteFile(p, []byte("EDITED=y\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, 0644); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(adminDir, ".env"), errors.New("simulated failure")
	}

	newURL := r3TestURL("new", "org")
	r := postReview23AdminConfig(ac, cookie, `{"public_url":"`+newURL+`"}`)
	if r.Code != http.StatusInternalServerError {
		t.Fatalf("expected HTTP 500, got %d: %s", r.Code, r.Body.String())
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read unrelated .env: %v", err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatalf("stat unrelated .env: %v", err)
	}
	if string(b) != "EDITED=y\n" {
		t.Fatalf("unrelated cwd .env concurrent edit was clobbered by rollback: got %q, want %q", string(b), "EDITED=y\n")
	}
	if fi.Mode().Perm() != 0644 {
		t.Fatalf("unrelated cwd .env permissions changed: got %04o, want 0644", fi.Mode().Perm())
	}
}

func TestReview23R3_TargetEnvConcurrentModificationDuringRollbackReportedAndPreserved(t *testing.T) {
	t.Run("during_failed_custom_updater", func(t *testing.T) {
		_, _, _, adminDir := setupIsolatedB0Sandbox(t)
		ac, _, cookie := setupAdminInDir(t, adminDir)

		envPath := filepath.Join(adminDir, ".env")
		seedURL := r3TestURL("seed", "org")
		if err := os.WriteFile(envPath, []byte("MULTIGRAVITY_PUBLIC_URL="+seedURL+"\n"), 0640); err != nil {
			t.Fatal(err)
		}

		ac.envUpdater = func(updates map[string]string) (string, error) {
			if err := os.WriteFile(envPath, []byte("CONCURRENT_NEW=1\n"), 0640); err != nil {
				return envPath, err
			}
			return envPath, errors.New("envUpdater detected conflict after external write")
		}
		attemptURL := r3TestURL("attempt", "org")
		recA := postReview23AdminConfig(ac, cookie, `{"public_url":"`+attemptURL+`"}`)
		if recA.Code != http.StatusConflict {
			t.Fatalf("expected 409 Conflict when target .env was concurrently modified by external writer, got %d: %s", recA.Code, recA.Body.String())
		}
		gotA, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotA) != "CONCURRENT_NEW=1\n" {
			t.Fatalf("concurrent target .env modification was overwritten on rollback: got %q, want %q", string(gotA), "CONCURRENT_NEW=1\n")
		}
	})

	t.Run("after_env_write_before_config_rename_rollback", func(t *testing.T) {
		ac, _, _, cookie, dir := setupInitializedReview23Admin(t)
		ac.envUpdater = config.UpdateEnvVariables

		envPath := filepath.Join(dir, ".env")
		cfgPath := filepath.Join(dir, AdminConsoleConfigFilename)
		seedURL := r3TestURL("seed2", "org")
		if err := os.WriteFile(envPath, []byte("MULTIGRAVITY_PUBLIC_URL="+seedURL+"\n"), 0640); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(envPath, 0640); err != nil {
			t.Fatal(err)
		}
		seedCfgBytes, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatal(err)
		}

		// After UpdateEnvVariablesTargetTx writes dir/.env and before os.Rename(cfgTmpPath, ac.configPath),
		// an external writer modifies dir/.env to CONCURRENT_NEW=1 and blocks config rename so rollback runs.
		ac.testBeforeConfigRename = func() {
			_ = os.WriteFile(envPath, []byte("CONCURRENT_NEW=1\n"), 0640)
			_ = os.Chmod(envPath, 0640)
			_ = os.Remove(cfgPath)
			_ = os.MkdirAll(filepath.Join(cfgPath, "blocker"), 0700)
		}
		defer func() {
			ac.testBeforeConfigRename = nil
			_ = os.RemoveAll(cfgPath)
			_ = os.WriteFile(cfgPath, seedCfgBytes, 0600)
		}()

		attemptURL := r3TestURL("attempt2", "org")
		recB := postReview23AdminConfig(ac, cookie, `{"public_url":"`+attemptURL+`"}`)
		if recB.Code != http.StatusConflict {
			t.Fatalf("expected 409 Conflict when RollbackEnvWrite detects concurrent edit, got %d: %s", recB.Code, recB.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(recB.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal 409 body: %v", err)
		}
		if payload["code"] != "env_concurrent_conflict" {
			t.Fatalf("expected code env_concurrent_conflict, got %v", payload)
		}
		gotB, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(gotB) != "CONCURRENT_NEW=1\n" {
			t.Fatalf("RollbackEnvWrite clobbered concurrent edit: got %q, want %q", string(gotB), "CONCURRENT_NEW=1\n")
		}
		fiB, err := os.Stat(envPath)
		if err != nil {
			t.Fatal(err)
		}
		if fiB.Mode().Perm() != 0640 {
			t.Fatalf("concurrent file mode changed: got %04o, want 0640", fiB.Mode().Perm())
		}
	})
}

func TestReview23R3_AdminConfig70KCommentLineRetainsTrailingEntries(t *testing.T) {
	_, _, _, adminDir := setupIsolatedB0Sandbox(t)
	ac, _, cookie := setupAdminInDir(t, adminDir)

	t.Chdir(adminDir)
	p := filepath.Join(adminDir, ".env")
	longComment := "#" + strings.Repeat("a", 70000)
	if err := os.WriteFile(p, []byte("FLAG=1\n"+longComment+"\nKEEP_THIS=1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ac.envUpdater = config.UpdateEnvVariables

	newURL := r3TestURL("new", "org")
	r := postReview23AdminConfig(ac, cookie, `{"public_url":"`+newURL+`"}`)
	if r.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", r.Code, r.Body.String())
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "KEEP_THIS=1") {
		t.Fatalf("expected KEEP_THIS=1 retained after 70K comment line, file_size=%d", len(b))
	}
	if !strings.Contains(string(b), "MULTIGRAVITY_PUBLIC_URL="+newURL) {
		t.Fatalf("expected MULTIGRAVITY_PUBLIC_URL=%s in .env", newURL)
	}
}
