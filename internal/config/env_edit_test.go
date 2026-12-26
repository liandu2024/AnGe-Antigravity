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
