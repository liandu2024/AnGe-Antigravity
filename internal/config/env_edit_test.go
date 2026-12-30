package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInterruptedSavePreservesNewerFields(t *testing.T) {
	for _, tc := range []struct {
		name, initial, edited, want string
		ambiguous                   bool
	}{
		{"appended", "# URL=old\r\nOTHER=x\r\n", "URL=new\nOTHER=changed\nADDED=local\nEXTERNAL=1\n", "# URL=old\r\nOTHER=changed\nEXTERNAL=1\n", false},
		{"replaced", "URL=old", "URL=external\nADDED=local\n", "URL=external\n", false},
		{"same-value", "URL=old\n", " URL = 'new'\r\nOTHER=kept\r\nADDED=local", "URL=old\nOTHER=kept\r\n", false},
		{"removed", "URL=old", "ADDED=local\nOTHER=y\n", "OTHER=y\n", false},
		{"duplicate", "", "URL=new\nURL=external\nADDED=local\n", "URL=new\nURL=external\n", true},
		{"no-newline", "URL=old", "URL=new\nADDED=local\nEXTERNAL=1\n", "URL=old\nEXTERNAL=1\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), ".env")
			if err := os.WriteFile(p, []byte(tc.initial), 0600); err != nil {
				t.Fatal(err)
			}
			r, err := UpdateEnvVariablesTargetTx(p, map[string]string{"URL": "new", "ADDED": "local"}, false)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(tc.edited), 0600); err != nil {
				t.Fatal(err)
			}
			id, raw, err := CaptureEnvFileIdentity(p)
			if err != nil {
				t.Fatal(err)
			}
			err = RollbackUnchangedEnvFields(r, id, raw)
			if (tc.ambiguous && !errors.Is(err, ErrEnvConcurrentConflict)) || (!tc.ambiguous && err != nil) {
				t.Fatalf("rollback=%v", err)
			}
			got, err := os.ReadFile(p)
			if err != nil || string(got) != tc.want {
				t.Fatalf("got=%q want=%q err=%v", got, tc.want, err)
			}
		})
	}
}

func TestLoadDotEnvRejectsEntireBinaryFile(t *testing.T) {
	dataDir, _ := isolateConfigTestEnv(t)
	path := filepath.Join(dataDir, ".env")
	t.Setenv("TEST_ENV_PREFIX", "")
	if err := os.WriteFile(path, []byte("TEST_ENV_PREFIX=ignored\ninvalid\x00binary\n"), 0600); err != nil {
		t.Fatal(err)
	}
	LoadDotEnv(path)
	if got := os.Getenv("TEST_ENV_PREFIX"); got != "" {
		t.Fatalf("corrupted file changed process environment: %q", got)
	}
}

func TestConcurrentEnvUpdatesKeepEveryField(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	const keys = "ABCDEFGHIJKL"
	start := make(chan struct{})
	done := make(chan error, len(keys))
	for _, key := range keys {
		go func() {
			<-start
			_, err := UpdateEnvVariablesTargetTx(path, map[string]string{string(key): "saved"}, false)
			done <- err
		}()
	}
	close(start)
	for range keys {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != len(keys)*len("A=saved\n") {
		t.Fatalf("concurrent edits lost updates: %s", b)
	}
}
