package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheFutureTimestampDoesNotSuppressChecks(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := RepoFromEnv()
	for _, background := range []bool{true, false} {
		path := filepath.Join(t.TempDir(), "update_check.json")
		saveUpdateCheckCache(path, updateCheckCache{Repo: repo, LatestTag: "v1.7.0", CheckedAt: now.Add(24 * time.Hour)})
		// A stale temporary path from another writer cannot block our refresh.
		if err := os.Mkdir(path+".tmp", 0700); err != nil {
			t.Fatal(err)
		}
		fetch := func(context.Context) (string, error) { return "v1.8.0", nil }
		if background {
			tag, updated := checkForUpdateWithCache(context.Background(), "1.7.0", path, now, fetch)
			if tag != "v1.8.0" || !updated {
				t.Fatalf("background tag=%q, updated=%v", tag, updated)
			}
		} else {
			tag, _, err := checkLatestWithCache(context.Background(), "1.7.0", repo, path, now, time.Minute, false, fetch)
			if tag != "v1.8.0" || err != nil {
				t.Fatalf("interactive tag=%q, err=%v", tag, err)
			}
		}
		if got := readUpdateCheckCache(path, repo); got.LatestTag != "v1.8.0" || !got.CheckedAt.Equal(now) {
			t.Fatalf("cache not refreshed: %+v", got)
		}
	}
}

func TestCheckLatestWithCache_TTLForceAndOfflineFallback(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "update_check.json")
	t0 := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)

	calls := 0
	fetchOK := func(tag string) func(context.Context) (string, error) {
		return func(context.Context) (string, error) {
			calls++
			return tag, nil
		}
	}

	const repo = "liandu2024/AnGe-Antigravity"

	// 1. Cold cache fetches live
	tag, _, err := checkLatestWithCache(context.Background(), "1.2.7", repo, cachePath, t0, 15*time.Minute, false, fetchOK("v1.2.8"))
	if err != nil || tag != "v1.2.8" || calls != 1 {
		t.Fatalf("cold fetch failed: tag=%q err=%v calls=%d", tag, err, calls)
	}

	// 2. Within TTL hits cache without calling fetch
	tag, _, err = checkLatestWithCache(context.Background(), "1.2.7", repo, cachePath, t0.Add(5*time.Minute), 15*time.Minute, false, fetchOK("v1.2.9"))
	if err != nil || tag != "v1.2.8" || calls != 1 {
		t.Fatalf("cache hit expected: tag=%q err=%v calls=%d", tag, err, calls)
	}

	// 3. Force=true bypasses cache and updates it
	tag, _, err = checkLatestWithCache(context.Background(), "1.2.7", repo, cachePath, t0.Add(6*time.Minute), 15*time.Minute, true, fetchOK("v1.2.9"))
	if err != nil || tag != "v1.2.9" || calls != 2 {
		t.Fatalf("force refresh expected: tag=%q err=%v calls=%d", tag, err, calls)
	}

	// 4. Offline error still returns previously cached tag alongside error
	tag, _, err = checkLatestWithCache(context.Background(), "1.2.7", repo, cachePath, t0.Add(30*time.Minute), 15*time.Minute, false, func(context.Context) (string, error) {
		calls++
		return "", errors.New("dial tcp timeout")
	})
	if err == nil || tag != "v1.2.9" || calls != 3 {
		t.Fatalf("offline fallback expected cached v1.2.9 + error: tag=%q err=%v calls=%d", tag, err, calls)
	}

	// 5. Different repo invalidates stale cache from another repository
	tag, _, err = checkLatestWithCache(context.Background(), "1.2.7", "other/repo", cachePath, t0.Add(31*time.Minute), 15*time.Minute, false, fetchOK("v2.0.0"))
	if err != nil || tag != "v2.0.0" || calls != 4 {
		t.Fatalf("repo switch should invalidate cache: tag=%q err=%v calls=%d", tag, err, calls)
	}
}

func TestInspectSelfUpdateCapability(t *testing.T) {
	writableDir := t.TempDir()
	binPath := filepath.Join(writableDir, "mgy")

	cap := InspectSelfUpdateCapability(binPath, "1.2.7")
	if !cap.CanUpdate {
		t.Fatalf("expected writable temp dir binary to be updatable, got %+v", cap)
	}

	devCap := InspectSelfUpdateCapability(binPath, "dev")
	if devCap.CanUpdate || devCap.Reason == "" {
		t.Fatalf("expected dev build to disable self-update, got %+v", devCap)
	}

	goBuildCap := InspectSelfUpdateCapability(filepath.Join(writableDir, "go-build12345", "b001", "exe", "gateway"), "1.2.7")
	if goBuildCap.CanUpdate || goBuildCap.Reason == "" {
		t.Fatalf("expected go-build path to disable self-update, got %+v", goBuildCap)
	}
}
