package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActivateLinuxUnitReportsRestartFailures(t *testing.T) {
	for _, noStart := range []bool{true, false} {
		refused := errors.New("restart refused")
		var calls []string
		err := activateLinuxUnit(context.Background(), noStart, func(_ context.Context, args ...string) (string, error) {
			calls = append(calls, strings.Join(args, " "))
			if args[0] == "restart" {
				return "", refused
			}
			return "", nil
		})
		want := "daemon-reload,enable " + DefaultLinuxUnit
		if !noStart {
			want += ",restart " + DefaultLinuxUnit
		}
		if strings.Join(calls, ",") != want || (noStart && err != nil) || (!noStart && !errors.Is(err, refused)) {
			t.Fatalf("noStart=%t, commands=%v, err=%v", noStart, calls, err)
		}
	}
}

func TestMigrationRollbackSurvivesCanceledHealthCheck(t *testing.T) {
	for _, platform := range []string{"darwin", "windows"} {
		t.Run(platform, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			var actions []string
			env := MigrationEnv{RunCmd: func(ctx context.Context, _ time.Duration, name string, args ...string) (string, error) {
				if err := ctx.Err(); err != nil {
					return "", err
				}
				actions = append(actions, args[0])
				return "", nil
			}}
			var want string
			if platform == "darwin" {
				path := filepath.Join(t.TempDir(), "gateway.plist")
				rollbackDarwinAfterFailure(ctx, env, &darwinRollbackState{origPath: path, destPath: path, origBytes: []byte("old config"), wasLoaded: true}, true)
				want = "bootstrap"
			} else {
				rollbackWindowsTaskAfterFailure(ctx, env, &windowsTaskRollbackState{origTaskName: DefaultWindowsTaskName, origXML: []byte("old config"), wasRunning: true})
				want = "/run"
			}
			if !strings.Contains(strings.Join(actions, " "), want) {
				t.Fatalf("old service not restored after cancellation, actions=%v", actions)
			}
		})
	}
}

func TestMigrationPreservesPlistWhenLaunchctlRefusesStop(t *testing.T) {
	home := t.TempDir()
	legacy := filepath.Join(filepath.Dir(DarwinPlistPath(home)), LegacyDarwinLabel+".plist")
	if err := os.MkdirAll(filepath.Dir(legacy), 0755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(home, ".local", "bin", "aggy")
	plist, err := RenderDarwinPlist(InstallConfig{DataDir: filepath.Join(home, ".agy"), BinaryPath: exe, Mode: "run"}, home)
	if err != nil {
		t.Fatal(err)
	}
	plist = strings.ReplaceAll(plist, DefaultDarwinLabel, LegacyDarwinLabel)
	if err := os.WriteFile(legacy, []byte(plist), 0600); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("cannot boot out")
	rep, err := MigrateDarwinLaunchAgent(context.Background(), MigrationEnv{
		HomeDir: home, NewBinaryPath: exe,
		RunCmd: func(_ context.Context, _ time.Duration, _ string, args ...string) (string, error) {
			if args[0] == "print" {
				return "state = running", nil
			}
			return "", refused
		},
	})
	if !errors.Is(err, refused) || rep.Migrated {
		t.Fatalf("migration ignored failed stop, report=%+v err=%v", rep, err)
	}
	if b, err := os.ReadFile(legacy); err != nil || string(b) != plist {
		t.Fatalf("legacy plist was replaced, err=%v", err)
	}
	if _, err := os.Stat(DarwinPlistPath(home)); !os.IsNotExist(err) {
		t.Fatalf("unexpected replacement manifest, err=%v", err)
	}
}
