package proxy

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func uploadG06Attachment(p *Proxy, name string, payload []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(payload))
	req.Header.Set("X-File-Name", name)
	rec := httptest.NewRecorder()
	p.HandleAttachmentUpload(rec, req)
	return rec
}

func countTmpResidueFiles(t *testing.T, inbox string) int {
	t.Helper()
	tmpDir := filepath.Join(inbox, ".tmp")
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0
		}
		t.Fatalf("ReadDir(%s): %v", tmpDir, err)
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() {
			count++
		}
	}
	return count
}

func TestG06_AttachmentInboxAtomicQuotaReservationAndDedup(t *testing.T) {
	const oneMiB = 1024 * 1024

	t.Run("different_700KiB_twice_under_1MiB_quota", func(t *testing.T) {
		inbox := t.TempDir()
		t.Setenv("MGY_INBOX_DIR", inbox)
		t.Setenv("MGY_INBOX_QUOTA_MB", "1")
		invalidateInboxSizeCache(inbox)

		p := &Proxy{}
		r1 := uploadG06Attachment(p, "a.txt", bytes.Repeat([]byte("a"), 700*1024))
		r2 := uploadG06Attachment(p, "b.txt", bytes.Repeat([]byte("b"), 700*1024))

		if r1.Code != http.StatusOK || r2.Code != http.StatusInsufficientStorage {
			t.Fatalf("G06: expected HTTP 200 then 507, got %d then %d (r2=%s)", r1.Code, r2.Code, r2.Body.String())
		}
		if diskBytes := inboxSizeScan(inbox); diskBytes != 700*1024 || diskBytes > oneMiB {
			t.Fatalf("G06: expected disk usage 716800 (<= 1 MiB), got %d", diskBytes)
		}
		if tmpFiles := countTmpResidueFiles(t, inbox); tmpFiles != 0 {
			t.Fatalf("G06: expected 0 leftover temp files after 507 rejection, got %d", tmpFiles)
		}
	})

	t.Run("identical_700KiB_dedup_succeeds_without_double_quota", func(t *testing.T) {
		inbox := t.TempDir()
		t.Setenv("MGY_INBOX_DIR", inbox)
		t.Setenv("MGY_INBOX_QUOTA_MB", "1")
		invalidateInboxSizeCache(inbox)

		p := &Proxy{}
		payloadA := bytes.Repeat([]byte("d"), 700*1024)
		r1 := uploadG06Attachment(p, "dup1.txt", payloadA)
		r2 := uploadG06Attachment(p, "dup2.txt", payloadA)
		if r1.Code != http.StatusOK || r2.Code != http.StatusOK {
			t.Fatalf("G06: expected identical 700 KiB uploads to deduplicate (200, 200), got (%d, %d)", r1.Code, r2.Code)
		}
		if diskBytes := inboxSizeScan(inbox); diskBytes != 700*1024 {
			t.Fatalf("G06: expected deduplicated disk usage 716800, got %d", diskBytes)
		}
		if tmpFiles := countTmpResidueFiles(t, inbox); tmpFiles != 0 {
			t.Fatalf("G06: expected 0 temp residue after dedup, got %d", tmpFiles)
		}
	})

	t.Run("exact_1MiB_boundary_and_dedup_when_100pct_full", func(t *testing.T) {
		inbox := t.TempDir()
		t.Setenv("MGY_INBOX_DIR", inbox)
		t.Setenv("MGY_INBOX_QUOTA_MB", "1")
		invalidateInboxSizeCache(inbox)

		p := &Proxy{}
		part1 := bytes.Repeat([]byte("x"), 600*1024)
		part2 := bytes.Repeat([]byte("y"), 424*1024) // 600 + 424 = 1024 KiB == 1,048,576 bytes exact!

		r1 := uploadG06Attachment(p, "part1.bin", part1)
		r2 := uploadG06Attachment(p, "part2.bin", part2)
		if r1.Code != http.StatusOK || r2.Code != http.StatusOK {
			t.Fatalf("G06: exact 1 MiB fill must succeed (200, 200), got (%d, %d)", r1.Code, r2.Code)
		}
		if diskBytes := inboxSizeScan(inbox); diskBytes != oneMiB {
			t.Fatalf("G06: expected exact 1048576 bytes on disk, got %d", diskBytes)
		}

		// +1 new byte must fail with 507.
		rOverflow := uploadG06Attachment(p, "extra.bin", []byte("z"))
		if rOverflow.Code != http.StatusInsufficientStorage {
			t.Fatalf("G06: +1 byte over exact 1 MiB must return 507, got %d", rOverflow.Code)
		}

		// Re-uploading an ALREADY-EXISTING 600 KiB file when inbox is 100% full has net-new delta=0 and MUST return 200!
		rDedupAtFull := uploadG06Attachment(p, "part1-again.bin", part1)
		if rDedupAtFull.Code != http.StatusOK {
			t.Fatalf("G06: re-uploading existing SHA-256 attachment at 100%% quota has delta=0 and must return 200, got %d (%s)",
				rDedupAtFull.Code, rDedupAtFull.Body.String())
		}
		if tmpFiles := countTmpResidueFiles(t, inbox); tmpFiles != 0 {
			t.Fatalf("G06: expected 0 temp residue, got %d", tmpFiles)
		}
	})

	t.Run("concurrent_uploads_never_breach_quota_and_concurrent_identical_dedups", func(t *testing.T) {
		inbox := t.TempDir()
		t.Setenv("MGY_INBOX_DIR", inbox)
		t.Setenv("MGY_INBOX_QUOTA_MB", "1")
		invalidateInboxSizeCache(inbox)

		p := &Proxy{}
		const workers = 8
		const fileSize = 300 * 1024 // max 3 distinct files (900 KiB) fit in 1024 KiB

		var okCount atomic.Int32
		var fullCount atomic.Int32
		startGate := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				payload := bytes.Repeat([]byte{byte('A' + idx)}, fileSize)
				<-startGate
				rec := uploadG06Attachment(p, fmt.Sprintf("c-%d.bin", idx), payload)
				switch rec.Code {
				case http.StatusOK:
					okCount.Add(1)
				case http.StatusInsufficientStorage:
					fullCount.Add(1)
				default:
					t.Errorf("unexpected status %d: %s", rec.Code, rec.Body.String())
				}
			}(i)
		}
		close(startGate)
		wg.Wait()

		if okCount.Load() != 3 || fullCount.Load() != 5 {
			t.Fatalf("G06: expected 3x 200 OK and 5x 507 under 1 MiB quota for 8x300 KiB, got ok=%d full=%d",
				okCount.Load(), fullCount.Load())
		}
		if diskBytes := inboxSizeScan(inbox); diskBytes != 3*fileSize || diskBytes > oneMiB {
			t.Fatalf("G06: concurrent disk bytes=%d exceeded expected %d (<= %d)", diskBytes, 3*fileSize, oneMiB)
		}
		if tmpFiles := countTmpResidueFiles(t, inbox); tmpFiles != 0 {
			t.Fatalf("G06: expected 0 temp residue after concurrent uploads, got %d", tmpFiles)
		}

		// Also verify 4 concurrent uploads of the SAME 700 KiB content on a fresh 1 MiB inbox ALL succeed with 200 via atomic dedup!
		inboxDedup := t.TempDir()
		t.Setenv("MGY_INBOX_DIR", inboxDedup)
		invalidateInboxSizeCache(inboxDedup)
		samePayload := bytes.Repeat([]byte("S"), 700*1024)
		var sameOK atomic.Int32
		sameGate := make(chan struct{})
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-sameGate
				rec := uploadG06Attachment(p, fmt.Sprintf("same-%d.bin", idx), samePayload)
				if rec.Code == http.StatusOK {
					sameOK.Add(1)
				}
			}(i)
		}
		close(sameGate)
		wg.Wait()
		if sameOK.Load() != 4 || inboxSizeScan(inboxDedup) != 700*1024 {
			t.Fatalf("G06: expected all 4 concurrent identical 700 KiB uploads to succeed via atomic dedup, got ok=%d bytes=%d",
				sameOK.Load(), inboxSizeScan(inboxDedup))
		}
	})

	t.Run("commit_failure_rolls_back_reserved_quota_for_retry", func(t *testing.T) {
		inbox := t.TempDir()
		t.Setenv("MGY_INBOX_DIR", inbox)
		t.Setenv("MGY_INBOX_QUOTA_MB", "1")
		invalidateInboxSizeCache(inbox)

		// Place a regular file at <inbox>/<YYYY-MM> so os.MkdirAll(monthDir) fails after quota reservation.
		monthPath := filepath.Join(inbox, time.Now().Format("2006-01"))
		if err := os.WriteFile(monthPath, []byte("blocker"), 0o600); err != nil {
			t.Fatalf("write blocker: %v", err)
		}
		// Re-prime tracked size before the failed 700 KiB attempt (blocker itself is 7 bytes; remove it right after).
		p := &Proxy{}
		rFail := uploadG06Attachment(p, "fail-first.bin", bytes.Repeat([]byte("f"), 700*1024))
		if rFail.Code == http.StatusOK {
			t.Fatalf("expected upload to fail while monthDir is blocked by a file, got 200")
		}
		if tmpFiles := countTmpResidueFiles(t, inbox); tmpFiles != 0 {
			t.Fatalf("G06: expected 0 temp residue after failed commit, got %d", tmpFiles)
		}

		// Remove blocker and verify we can still upload 700 KiB + 300 KiB = 1000 KiB (proving the failed 700 KiB reservation rolled back).
		if err := os.Remove(monthPath); err != nil {
			t.Fatalf("remove blocker: %v", err)
		}
		// Account for removing the 7-byte blocker file.
		invalidateInboxSizeCache(inbox)
		// Even stronger: also test rollback without invalidating cache by blocking os.Rename via read-only monthDir!
		if err := os.MkdirAll(monthPath, 0o700); err != nil {
			t.Fatalf("mkdir monthDir: %v", err)
		}
		if err := os.Chmod(monthPath, 0o500); err != nil {
			t.Fatalf("chmod read-only monthDir: %v", err)
		}
		rRenameFail := uploadG06Attachment(p, "rename-fail.bin", bytes.Repeat([]byte("r"), 700*1024))
		_ = os.Chmod(monthPath, 0o700)
		if rRenameFail.Code == http.StatusOK {
			t.Fatalf("expected os.Rename into 0500 monthDir to fail, got 200")
		}
		if tmpFiles := countTmpResidueFiles(t, inbox); tmpFiles != 0 {
			t.Fatalf("G06: expected 0 temp residue after failed os.Rename, got %d", tmpFiles)
		}

		// DO NOT call invalidateInboxSizeCache here — trackedInboxBytes in memory must have rolled back the 700 KiB!
		rAfter1 := uploadG06Attachment(p, "ok700.bin", bytes.Repeat([]byte("g"), 700*1024))
		rAfter2 := uploadG06Attachment(p, "ok300.bin", bytes.Repeat([]byte("h"), 300*1024))
		if rAfter1.Code != http.StatusOK || rAfter2.Code != http.StatusOK {
			t.Fatalf("G06: expected 700 KiB + 300 KiB uploads to succeed after failed os.Rename rollback, got (%d, %d)",
				rAfter1.Code, rAfter2.Code)
		}
	})
}
