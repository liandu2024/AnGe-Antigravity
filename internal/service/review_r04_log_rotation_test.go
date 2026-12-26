package service

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/logx"
)

func buildDeterministicR04Lines(totalBytes int) []string {
	// Each line is deterministic 256 bytes including trailing newline.
	const targetLineLen = 256
	count := totalBytes / targetLineLen
	lines := make([]string, count)
	for i := 0; i < count; i++ {
		prefix := fmt.Sprintf("2026/12/22 10:00:00 [INFO] seq=%07d msg=background_service_heartbeat_event ", i+1)
		padLen := targetLineLen - 1 - len(prefix)
		if padLen < 0 {
			padLen = 0
		}
		lines[i] = prefix + strings.Repeat("x", padLen) + "\n"
	}
	return lines
}

func sumDirFileBytes(t *testing.T, dir string) (int64, []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", dir, err)
	}
	var total int64
	var names []string
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		fi, err := ent.Info()
		if err != nil {
			t.Fatalf("Info(%s): %v", ent.Name(), err)
		}
		total += fi.Size()
		names = append(names, fmt.Sprintf("%s(%dB)", ent.Name(), fi.Size()))
	}
	return total, names
}

func extractTagValue(xmlDoc, keyName string) string {
	keyTag := "<key>" + keyName + "</key>"
	idx := strings.Index(xmlDoc, keyTag)
	if idx < 0 {
		return ""
	}
	rest := xmlDoc[idx+len(keyTag):]
	openIdx := strings.Index(rest, "<string>")
	if openIdx < 0 {
		return ""
	}
	rest = rest[openIdx+len("<string>"):]
	closeIdx := strings.Index(rest, "</string>")
	if closeIdx < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:closeIdx])
}

func TestR04_ServiceManifestsEnableBoundedRotationWithoutDoubleWrite(t *testing.T) {
	darwinCfg := InstallConfig{
		BinaryPath: "/Users/alice/.local/bin/aggy",
		DataDir:    "/Users/alice/.agy",
		LogPath:    "/Users/alice/.agy/logs/service.log",
		Mode:       "run",
	}
	plist, err := RenderDarwinPlist(darwinCfg, "/Users/alice")
	if err != nil {
		t.Fatalf("RenderDarwinPlist: %v", err)
	}
	stdOutPlist := extractTagValue(plist, "StandardOutPath")
	stdErrPlist := extractTagValue(plist, "StandardErrorPath")
	hasDarwinLogFlag := strings.Contains(plist, "<string>-log-file</string>")

	linuxCfg := InstallConfig{
		BinaryPath: "/home/alice/.local/bin/aggy",
		DataDir:    "/home/alice/.agy",
		LogPath:    "/home/alice/.agy/logs/service.log",
		Mode:       "run",
	}
	unit, err := RenderLinuxUnit(linuxCfg, "/home/alice")
	if err != nil {
		t.Fatalf("RenderLinuxUnit: %v", err)
	}
	hasLinuxLogFlag := strings.Contains(unit, "-log-file /home/alice/.agy/logs/service.log")
	linuxAppendSameOut := strings.Contains(unit, "StandardOutput=append:/home/alice/.agy/logs/service.log")
	linuxAppendSameErr := strings.Contains(unit, "StandardError=append:/home/alice/.agy/logs/service.log")

	winCfg := InstallConfig{
		BinaryPath: `C:\Users\Alice\.local\bin\aggy.exe`,
		DataDir:    `C:\Users\Alice\.agy`,
		LogPath:    `C:\Users\Alice\.agy\logs\service.log`,
		Mode:       "run",
	}
	winXML, err := RenderWindowsTaskXML(winCfg, WindowsTaskSpec{UserID: `DESKTOP\Alice`})
	if err != nil {
		t.Fatalf("RenderWindowsTaskXML: %v", err)
	}
	hasWinLogFlag := strings.Contains(winXML, `-log-file C:\Users\Alice\.agy\logs\service.log`)

	t.Logf("[R04 Manifest Audit] darwin(-log-file=%v stdout=%q stderr=%q) linux(-log-file=%v appendSameOut=%v appendSameErr=%v) windows(-log-file=%v)",
		hasDarwinLogFlag, stdOutPlist, stdErrPlist,
		hasLinuxLogFlag, linuxAppendSameOut, linuxAppendSameErr,
		hasWinLogFlag,
	)

	if !hasDarwinLogFlag {
		t.Errorf("RenderDarwinPlist must pass -log-file %s so launchd uses bounded rotation", darwinCfg.LogPath)
	}
	if stdOutPlist == darwinCfg.LogPath || stdErrPlist == darwinCfg.LogPath {
		t.Errorf("RenderDarwinPlist must not point StandardOutPath(%q)/StandardErrorPath(%q) to LogPath(%q) to prevent unbounded growth & double-write",
			stdOutPlist, stdErrPlist, darwinCfg.LogPath)
	}
	if !hasLinuxLogFlag {
		t.Errorf("RenderLinuxUnit must pass -log-file %s so systemd uses bounded rotation", linuxCfg.LogPath)
	}
	if linuxAppendSameOut || linuxAppendSameErr {
		t.Errorf("RenderLinuxUnit must not append StandardOutput/StandardError directly to LogPath(%q)", linuxCfg.LogPath)
	}
	if !hasWinLogFlag {
		t.Errorf("RenderWindowsTaskXML must pass -log-file %s", winCfg.LogPath)
	}

	// Ownership checks from R02 migration must still recognize newly rendered Darwin & Linux manifests.
	dInfo, err := parseDarwinPlistInspection([]byte(plist))
	if err != nil {
		t.Fatalf("parseDarwinPlistInspection: %v", err)
	}
	if !isOwnedDarwinPlist(DarwinPlistPath("/Users/alice"), "/Users/alice", dInfo) {
		t.Fatalf("newly rendered Darwin plist was not recognized by isOwnedDarwinPlist: %+v", dInfo)
	}
	if _, owned := isOwnedLinuxUnit(LinuxUnitPath("/home/alice"), "/home/alice", unit); !owned {
		t.Fatalf("newly rendered Linux unit was not recognized by isOwnedLinuxUnit:\n%s", unit)
	}
}

func TestR04_BoundedLogRotationNoDoubleWriteAndTailAcrossRotation(t *testing.T) {
	const (
		input25MiB    = 25 * 1024 * 1024 // 26,214,400 B (> 5 rotations at 5 MiB)
		perFile5MiB   = 5 * 1024 * 1024  // 5,242,880 B
		wantMaxBackups = 3               // active + .1 + .2 + .3 => 20 MiB cap
		cap20MiB      = (1 + wantMaxBackups) * perFile5MiB
	)
	lines25M := buildDeterministicR04Lines(input25MiB)

	// Measure legacy unbounded OS redirect (Darwin/Linux before R04: no -log-file, pure append to service.log).
	legacyUnboundedDir := filepath.Join(t.TempDir(), "legacy-unbounded")
	if err := os.MkdirAll(legacyUnboundedDir, 0700); err != nil {
		t.Fatal(err)
	}
	legacyLogPath := filepath.Join(legacyUnboundedDir, "service.log")
	lf, err := os.OpenFile(legacyLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range lines25M {
		if _, err := lf.WriteString(line); err != nil {
			t.Fatal(err)
		}
	}
	_ = lf.Close()
	legacyUnboundedBytes, _ := sumDirFileBytes(t, legacyUnboundedDir)

	// Now test production RotatingFileWriter on the exact same 25 MiB input stream (plus a pre-existing stale .4 file).
	rotDir := filepath.Join(t.TempDir(), "bounded-rot")
	if err := os.MkdirAll(rotDir, 0700); err != nil {
		t.Fatal(err)
	}
	rotPath := filepath.Join(rotDir, "service.log")
	// Seed a stale .4 backup to verify old excess backups are actively pruned on rotation.
	staleBackup4 := rotPath + ".4"
	if err := os.WriteFile(staleBackup4, []byte(strings.Repeat("S", 1024*1024)), 0600); err != nil {
		t.Fatal(err)
	}

	rot, err := logx.NewRotatingFileWriter(rotPath, perFile5MiB)
	if err != nil {
		t.Fatalf("NewRotatingFileWriter: %v", err)
	}
	for _, line := range lines25M {
		if _, err := rot.Write([]byte(line)); err != nil {
			t.Fatalf("rot.Write: %v", err)
		}
	}
	if err := rot.Close(); err != nil {
		t.Fatalf("rot.Close: %v", err)
	}

	afterBytes25M, afterFiles25M := sumDirFileBytes(t, rotDir)
	t.Logf("[R04 25MiB Same-Input Disk Usage] legacy_unbounded=%d B (%.2f MiB) -> current_rotator=%d B (%.2f MiB), files=%v",
		legacyUnboundedBytes, float64(legacyUnboundedBytes)/(1024*1024),
		afterBytes25M, float64(afterBytes25M)/(1024*1024),
		afterFiles25M,
	)

	if _, err := os.Stat(staleBackup4); !os.IsNotExist(err) {
		t.Errorf("expected stale backup %s to be pruned during rotation, stat err=%v", staleBackup4, err)
	}
	// Verify multi-backup retention (.1, .2, .3 should all exist after 25 MiB @ 5 MiB per file, and total <= 20 MiB).
	for _, idx := range []int{1, 2, 3} {
		bp := fmt.Sprintf("%s.%d", rotPath, idx)
		if _, err := os.Stat(bp); err != nil {
			t.Errorf("expected rotated backup %s to be retained (3-backup window), got err=%v", bp, err)
		}
	}
	if afterBytes25M > cap20MiB {
		t.Errorf("total log directory bytes %d exceeded bounded cap %d", afterBytes25M, cap20MiB)
	}

	// Verify zero duplicate sequence IDs across all retained files (.3, .2, .1, active).
	seenSeq := make(map[string]int)
	checkPaths := []string{rotPath + ".3", rotPath + ".2", rotPath + ".1", rotPath}
	totalRetainedLines := 0
	for _, p := range checkPaths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			txt := sc.Text()
			idx := strings.Index(txt, "seq=")
			if idx < 0 || len(txt) < idx+11 {
				continue
			}
			seqID := txt[idx : idx+11]
			seenSeq[seqID]++
			if seenSeq[seqID] > 1 {
				_ = f.Close()
				t.Fatalf("duplicate log line detected (%s seen %d times) in %s", seqID, seenSeq[seqID], p)
			}
			totalRetainedLines++
		}
		_ = f.Close()
	}
	if totalRetainedLines == 0 {
		t.Fatalf("expected retained log lines > 0")
	}

	// Verify default 10 MiB cap (45 MiB input -> strictly <= 40 MiB across active + .1..3).
	defaultDir := filepath.Join(t.TempDir(), "default-40m-cap")
	defaultLogPath := filepath.Join(defaultDir, "service.log")
	lines45M := buildDeterministicR04Lines(45 * 1024 * 1024)
	defRot, err := logx.NewRotatingFileWriter(defaultLogPath, logx.DefaultLogMaxBytes)
	if err != nil {
		t.Fatalf("NewRotatingFileWriter default: %v", err)
	}
	for _, line := range lines45M {
		if _, err := defRot.Write([]byte(line)); err != nil {
			t.Fatalf("defRot.Write: %v", err)
		}
	}
	_ = defRot.Close()
	defaultCapBytes := int64(4) * logx.DefaultLogMaxBytes
	afterDefault45M, defaultFiles := sumDirFileBytes(t, defaultDir)
	t.Logf("[R04 45MiB Default-Cap Disk Usage] input=47185920 B (45.00 MiB) -> disk=%d B (%.2f MiB, cap=40.00 MiB), files=%v",
		afterDefault45M, float64(afterDefault45M)/(1024*1024), defaultFiles)
	if afterDefault45M > defaultCapBytes {
		t.Errorf("45 MiB default log run exceeded 40 MiB cap: got %d B > %d B", afterDefault45M, defaultCapBytes)
	}

	// Verify restart append + TailLogs readability right after a rotation boundary:
	// Fill active file right up to rotation threshold with a critical ERROR line, then reopen and write 2 post-rotation lines.
	tailDir := filepath.Join(t.TempDir(), "tail-across-rotation")
	tailLogPath := filepath.Join(tailDir, "service.log")
	smallRot, err := logx.NewRotatingFileWriter(tailLogPath, 512)
	if err != nil {
		t.Fatalf("NewRotatingFileWriter small: %v", err)
	}
	_, _ = smallRot.Write([]byte(strings.Repeat("P", 320) + "\n"))
	errMarker := "2026/12/22 10:05:00 [ERROR] upstream handshake failed code=E_R04_RECENT_ERR"
	_, _ = smallRot.Write([]byte(errMarker + "\n"))
	_ = smallRot.Close()

	// Reopen (simulating service restart) and write lines that trigger rotation so active service.log only has 2 new lines.
	reopenedRot, err := logx.NewRotatingFileWriter(tailLogPath, 512)
	if err != nil {
		t.Fatalf("reopen NewRotatingFileWriter: %v", err)
	}
	_, _ = reopenedRot.Write([]byte("2026/12/22 10:05:01 [INFO] service restarted pid=4242 (" + strings.Repeat("R", 140) + ")\n"))
	_, _ = reopenedRot.Write([]byte("2026/12/22 10:05:02 [INFO] health probe ready\n"))
	_ = reopenedRot.Close()

	tailed, err := TailLogs(tailLogPath, 10)
	if err != nil {
		t.Fatalf("TailLogs across rotation: %v", err)
	}
	joinedTail := strings.Join(tailed, "\n")
	if !strings.Contains(joinedTail, errMarker) || !strings.Contains(joinedTail, "health probe ready") {
		t.Errorf("TailLogs(10) after rotation lost recent pre-rotation error line:\ngot:\n%s", joinedTail)
	}
}

func TestR04_ResolveLogOutputZeroDoubleWriteEvenUnderSameInodeRedirect(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "service.log")

	rot, err := logx.NewRotatingFileWriter(logPath, 5*1024*1024)
	if err != nil {
		t.Fatalf("NewRotatingFileWriter: %v", err)
	}
	defer rot.Close()

	// Simulate an OS service manager or shell redirecting stderr to the exact same service.log file.
	redirectedStderr, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatalf("open redirectedStderr: %v", err)
	}
	defer redirectedStderr.Close()

	// Both backgroundService=true and backgroundService=false (same inode) must write each line ONCE.
	outBg := logx.ResolveLogOutput(redirectedStderr, rot, true)
	outSameInode := logx.ResolveLogOutput(redirectedStderr, rot, false)
	for i := 1; i <= 50; i++ {
		if _, err := fmt.Fprintf(outBg, "2026/12/22 10:06:00 [INFO] bg_seq=%04d single_write\n", i); err != nil {
			t.Fatalf("write outBg: %v", err)
		}
		if _, err := fmt.Fprintf(outSameInode, "2026/12/22 10:06:00 [INFO] inode_seq=%04d single_write\n", i); err != nil {
			t.Fatalf("write outSameInode: %v", err)
		}
	}
	_ = rot.Close()

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", logPath, err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 100 {
		t.Fatalf("expected exactly 100 unique lines (zero double-writes), got %d lines:\n%s", len(lines), string(raw))
	}
}
