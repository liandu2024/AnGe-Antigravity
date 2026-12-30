package config

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

var (
	// Serialise the read, check, rename and process update within this gateway.
	// File identity checks still detect changes made by outside editors.
	envWriteMu sync.Mutex

	// ErrEnvConcurrentConflict reports that the target .env file was modified concurrently.
	ErrEnvConcurrentConflict = errors.New("env file modified concurrently")
	// ErrEnvParseFailed reports that the target .env file contains non-text/binary data or cannot be parsed safely.
	ErrEnvParseFailed = errors.New("env file parse failed")
	// ErrEnvDanglingSymlink reports that the target .env path is a dangling or cyclic symlink.
	ErrEnvDanglingSymlink = errors.New("env file is a dangling or invalid symlink")
	// ErrEnvPathIsDirectory reports that the target .env path points to a directory instead of a file.
	ErrEnvPathIsDirectory = errors.New("env target path is a directory")
)

// EnvFileIdentity captures the exact filesystem identity of a .env path and its resolved target.
type EnvFileIdentity struct {
	Path         string
	ResolvedPath string
	Exists       bool
	IsSymlink    bool
	LinkTarget   string
	Mode         os.FileMode
	Size         int64
	ModTimeNano  int64
	SHA256       [32]byte
	FileInfo     os.FileInfo
	LinkFileInfo os.FileInfo
}

// EnvWriteReceipt records a completed atomic .env write so a multi-file transaction can roll back
// exclusively the exact file it modified without touching unrelated paths, symlinks, or newer concurrent edits.
type EnvWriteReceipt struct {
	Path          string
	ResolvedPath  string
	Touched       bool
	ExistedBefore bool
	OrigBytes     []byte
	OrigMode      os.FileMode
	BeforeID      EnvFileIdentity
	AfterID       EnvFileIdentity
	WrittenBytes  []byte
}

// GetActiveEnvPath finds the single authoritative .env file to update.
// Priority:
// 1. Explicit AGY_ENV or MULTIGRAVITY_ENV override (if non-empty)
// 2. Current working directory .env (if present, including symlinks or unreadable entries)
// 3. Global user data directory (<GetDataDir()>/.env)
func GetActiveEnvPath() string {
	for _, key := range []string{"AGY_ENV", "MULTIGRAVITY_ENV"} {
		if custom := strings.TrimSpace(os.Getenv(key)); custom != "" {
			if abs, err := filepath.Abs(custom); err == nil {
				return abs
			}
			return custom
		}
	}

	lfi, err := os.Lstat(".env")
	if (err == nil && !lfi.IsDir()) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
		if abs, absErr := filepath.Abs(".env"); absErr == nil {
			return abs
		}
		return ".env"
	}

	dataDir := GetDataDir()
	return filepath.Join(dataDir, ".env")
}

// CaptureEnvFileIdentity performs a strictly read-only inspection of path, distinguishing
// non-existence, permission errors, dangling symlinks, directories, and concurrent edits during read.
func CaptureEnvFileIdentity(path string) (EnvFileIdentity, []byte, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return EnvFileIdentity{}, nil, errors.New("empty env file path")
	}
	cleanPath := filepath.Clean(trimmed)

	lfi, err := os.Lstat(cleanPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return EnvFileIdentity{
				Path:         path,
				ResolvedPath: cleanPath,
				Exists:       false,
			}, nil, nil
		}
		return EnvFileIdentity{}, nil, fmt.Errorf("lstat env file %s: %w", path, err)
	}
	if lfi.IsDir() {
		return EnvFileIdentity{}, nil, fmt.Errorf("%w: %s", ErrEnvPathIsDirectory, path)
	}

	isSymlink := lfi.Mode()&os.ModeSymlink != 0
	resolvedPath := cleanPath
	var linkTarget string
	if isSymlink {
		lt, errRL := os.Readlink(cleanPath)
		if errRL != nil {
			return EnvFileIdentity{}, nil, fmt.Errorf("readlink %s: %w", path, errRL)
		}
		linkTarget = lt
		evalPath, errEval := filepath.EvalSymlinks(cleanPath)
		if errEval != nil {
			if errors.Is(errEval, os.ErrPermission) {
				return EnvFileIdentity{}, nil, fmt.Errorf("resolve symlink %s: %w", path, errEval)
			}
			return EnvFileIdentity{}, nil, fmt.Errorf("%w: %s (%v)", ErrEnvDanglingSymlink, path, errEval)
		}
		resolvedPath = evalPath
	}

	fi1, errStat1 := os.Stat(resolvedPath)
	if errStat1 != nil {
		if isSymlink && errors.Is(errStat1, os.ErrNotExist) {
			return EnvFileIdentity{}, nil, fmt.Errorf("%w: %s", ErrEnvDanglingSymlink, path)
		}
		return EnvFileIdentity{}, nil, fmt.Errorf("stat env file %s: %w", resolvedPath, errStat1)
	}
	if fi1.IsDir() {
		return EnvFileIdentity{}, nil, fmt.Errorf("%w: %s", ErrEnvPathIsDirectory, resolvedPath)
	}
	if !fi1.Mode().IsRegular() {
		return EnvFileIdentity{}, nil, fmt.Errorf("%w: non-regular file %s", ErrEnvParseFailed, resolvedPath)
	}

	content, errRead := os.ReadFile(resolvedPath)
	if errRead != nil {
		return EnvFileIdentity{}, nil, fmt.Errorf("read env file %s: %w", resolvedPath, errRead)
	}

	fi2, errStat2 := os.Stat(resolvedPath)
	if errStat2 != nil {
		return EnvFileIdentity{}, nil, fmt.Errorf("re-stat env file %s: %w", resolvedPath, errStat2)
	}
	if !os.SameFile(fi1, fi2) || fi1.Size() != fi2.Size() || fi1.ModTime().UnixNano() != fi2.ModTime().UnixNano() || int64(len(content)) != fi2.Size() {
		return EnvFileIdentity{}, nil, fmt.Errorf("%w: %s changed while reading", ErrEnvConcurrentConflict, path)
	}

	id := EnvFileIdentity{
		Path:         path,
		ResolvedPath: resolvedPath,
		Exists:       true,
		IsSymlink:    isSymlink,
		LinkTarget:   linkTarget,
		Mode:         fi2.Mode().Perm(),
		Size:         fi2.Size(),
		ModTimeNano:  fi2.ModTime().UnixNano(),
		SHA256:       sha256.Sum256(content),
		FileInfo:     fi2,
		LinkFileInfo: lfi,
	}
	return id, content, nil
}

func splitEnvLinesLossless(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return nil, fmt.Errorf("%w: binary NUL byte detected", ErrEnvParseFailed)
	}
	s := string(raw)
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	if s == "" && len(raw) <= 2 {
		return []string{""}, nil
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines, nil
}

func verifyEnvTargetUnchangedBeforeCommit(cleanPath, resolvedPath string, beforeID EnvFileIdentity) error {
	if !beforeID.Exists {
		_, err := os.Lstat(cleanPath)
		if err == nil {
			return fmt.Errorf("%w: %s was created concurrently", ErrEnvConcurrentConflict, cleanPath)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("lstat %s before commit: %w", cleanPath, err)
		}
		return nil
	}

	lfi, err := os.Lstat(cleanPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s was removed concurrently", ErrEnvConcurrentConflict, cleanPath)
		}
		return fmt.Errorf("lstat %s before commit: %w", cleanPath, err)
	}
	curIsSymlink := lfi.Mode()&os.ModeSymlink != 0
	if curIsSymlink != beforeID.IsSymlink {
		return fmt.Errorf("%w: symlink state of %s changed concurrently", ErrEnvConcurrentConflict, cleanPath)
	}
	if curIsSymlink {
		lt, errRL := os.Readlink(cleanPath)
		if errRL != nil || lt != beforeID.LinkTarget {
			return fmt.Errorf("%w: symlink target of %s changed concurrently", ErrEnvConcurrentConflict, cleanPath)
		}
		evalPath, errEval := filepath.EvalSymlinks(cleanPath)
		if errEval != nil || evalPath != resolvedPath {
			return fmt.Errorf("%w: resolved symlink target of %s changed concurrently", ErrEnvConcurrentConflict, cleanPath)
		}
	}

	curFI, errStat := os.Stat(resolvedPath)
	if errStat != nil {
		if errors.Is(errStat, os.ErrNotExist) {
			return fmt.Errorf("%w: %s was removed concurrently", ErrEnvConcurrentConflict, resolvedPath)
		}
		return fmt.Errorf("stat %s before commit: %w", resolvedPath, errStat)
	}
	if !os.SameFile(beforeID.FileInfo, curFI) || curFI.ModTime().UnixNano() != beforeID.ModTimeNano || curFI.Size() != beforeID.Size {
		return fmt.Errorf("%w: %s modified concurrently", ErrEnvConcurrentConflict, cleanPath)
	}
	return nil
}

// UpdateEnvVariablesTargetTx updates or adds key-value pairs in targetPath atomically,
// preserving arbitrarily long lines, comments, symlinks, and file permissions, while detecting
// read/parse errors and concurrent writes.
func UpdateEnvVariablesTargetTx(targetPath string, updates map[string]string, updateProcessEnv bool) (*EnvWriteReceipt, error) {
	return updateEnvVariablesTargetTx(targetPath, updates, updateProcessEnv, nil)
}

// EnvEditBaseline protects edits that span a slow engine preflight. The final
// read/modify/write still uses the latest file so unrelated changes survive.
type EnvEditBaseline struct {
	identity EnvFileIdentity
	lines    []string
}

func CaptureEnvEditBaseline(path string) (*EnvEditBaseline, error) {
	id, data, err := CaptureEnvFileIdentity(path)
	if err != nil {
		return nil, err
	}
	lines, err := splitEnvLinesLossless(data)
	if err != nil {
		return nil, err
	}
	return &EnvEditBaseline{identity: id, lines: lines}, nil
}

// Apply stages the file update without mutating the process environment.
// A nil baseline is appropriate when no preflight was required.
func (b *EnvEditBaseline) Apply(path string, updates map[string]string) (*EnvWriteReceipt, error) {
	return updateEnvVariablesTargetTx(path, updates, false, b)
}

func (b *EnvEditBaseline) matches(id EnvFileIdentity, lines []string, updates map[string]string) bool {
	if b.identity.Path != id.Path || b.identity.ResolvedPath != id.ResolvedPath ||
		b.identity.IsSymlink != id.IsSymlink || b.identity.LinkTarget != id.LinkTarget {
		return false
	}
	if b.identity.SHA256 == id.SHA256 {
		return true
	}
	// Include commented placeholders and duplicates: the writer can change both.
	values := func(src []string) map[string][]string {
		out := make(map[string][]string)
		for _, line := range src {
			k, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "#"), "=")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			if _, ok := updates[k]; ok {
				out[k] = append(out[k], line)
			}
		}
		return out
	}
	before, now := values(b.lines), values(lines)
	for k := range updates {
		if !slices.Equal(before[k], now[k]) {
			return false
		}
	}
	return true
}

func updateEnvVariablesTargetTx(targetPath string, updates map[string]string, updateProcessEnv bool, baseline *EnvEditBaseline) (*EnvWriteReceipt, error) {
	envWriteMu.Lock()
	defer envWriteMu.Unlock()

	if len(updates) == 0 {
		return &EnvWriteReceipt{Path: targetPath, Touched: false}, nil
	}
	trimmed := strings.TrimSpace(targetPath)
	if trimmed == "" {
		return nil, errors.New("empty env target path")
	}
	cleanPath := filepath.Clean(trimmed)

	beforeID, existingContent, err := CaptureEnvFileIdentity(cleanPath)
	if err != nil {
		return nil, err
	}
	beforeID.Path = targetPath

	lines, err := splitEnvLinesLossless(existingContent)
	if err != nil {
		return nil, err
	}

	if baseline != nil && !baseline.matches(beforeID, lines, updates) {
		return nil, ErrEnvConcurrentConflict
	}
	handled := make(map[string]bool, len(updates))
	newLines := make([]string, 0, len(lines)+len(updates))

	for _, line := range lines {
		trimmedLine := strings.TrimSpace(line)

		// Active definition: KEY=VALUE
		if !strings.HasPrefix(trimmedLine, "#") && strings.Contains(trimmedLine, "=") {
			parts := strings.SplitN(trimmedLine, "=", 2)
			k := strings.TrimSpace(parts[0])
			if newVal, ok := updates[k]; ok {
				newLines = append(newLines, fmt.Sprintf("%s=%s", k, newVal))
				handled[k] = true
				continue
			}
		}

		// Commented definition: # KEY=VALUE or # KEY=
		if strings.HasPrefix(trimmedLine, "#") {
			commentContent := strings.TrimSpace(strings.TrimPrefix(trimmedLine, "#"))
			if strings.Contains(commentContent, "=") {
				parts := strings.SplitN(commentContent, "=", 2)
				k := strings.TrimSpace(parts[0])
				if newVal, ok := updates[k]; ok && newVal != "" {
					newLines = append(newLines, fmt.Sprintf("%s=%s", k, newVal))
					handled[k] = true
					continue
				}
			}
		}

		newLines = append(newLines, line)
	}

	remainingKeys := make([]string, 0, len(updates))
	for k, v := range updates {
		if !handled[k] && v != "" {
			remainingKeys = append(remainingKeys, k)
		}
	}
	sort.Strings(remainingKeys)
	for _, k := range remainingKeys {
		newLines = append(newLines, fmt.Sprintf("%s=%s", k, updates[k]))
	}

	var output string
	if len(newLines) > 0 {
		output = strings.Join(newLines, "\n")
		if !strings.HasSuffix(output, "\n") {
			output += "\n"
		}
	}
	outBytes := []byte(output)

	resolvedPath := beforeID.ResolvedPath
	if resolvedPath == "" {
		resolvedPath = cleanPath
	}

	if beforeID.Exists && bytes.Equal(existingContent, outBytes) {
		if updateProcessEnv {
			for k, v := range updates {
				_ = os.Setenv(k, v)
			}
		}
		origCopy := append([]byte(nil), existingContent...)
		return &EnvWriteReceipt{
			Path:          targetPath,
			ResolvedPath:  resolvedPath,
			Touched:       false,
			ExistedBefore: true,
			OrigBytes:     origCopy,
			OrigMode:      beforeID.Mode,
			BeforeID:      beforeID,
			AfterID:       beforeID,
			WrittenBytes:  origCopy,
		}, nil
	}

	writeDir := filepath.Dir(resolvedPath)
	if !beforeID.Exists {
		if err := os.MkdirAll(writeDir, 0700); err != nil {
			return nil, fmt.Errorf("failed to create config dir: %w", err)
		}
	}

	targetMode := os.FileMode(0600)
	if beforeID.Exists && beforeID.Mode != 0 {
		targetMode = beforeID.Mode
	}

	tmpFile, err := os.CreateTemp(writeDir, ".env.tmp.*")
	if err != nil {
		return nil, fmt.Errorf("failed to create tmp env file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(outBytes); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to write tmp env file: %w", err)
	}
	if err := tmpFile.Chmod(targetMode); err != nil {
		_ = tmpFile.Close()
		return nil, fmt.Errorf("failed to chmod tmp env file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("failed to close tmp env file: %w", err)
	}

	if err := verifyEnvTargetUnchangedBeforeCommit(cleanPath, resolvedPath, beforeID); err != nil {
		return nil, err
	}

	if err := os.Rename(tmpPath, resolvedPath); err != nil {
		return nil, fmt.Errorf("failed to rename env file: %w", err)
	}
	cleanupTmp = false

	afterFI, errStatAfter := os.Stat(resolvedPath)
	if errStatAfter != nil {
		return nil, fmt.Errorf("failed to stat updated env file: %w", errStatAfter)
	}
	afterLFI := beforeID.LinkFileInfo
	if !beforeID.IsSymlink {
		afterLFI = afterFI
	}
	afterID := EnvFileIdentity{
		Path:         targetPath,
		ResolvedPath: resolvedPath,
		Exists:       true,
		IsSymlink:    beforeID.IsSymlink,
		LinkTarget:   beforeID.LinkTarget,
		Mode:         afterFI.Mode().Perm(),
		Size:         int64(len(outBytes)),
		ModTimeNano:  afterFI.ModTime().UnixNano(),
		SHA256:       sha256.Sum256(outBytes),
		FileInfo:     afterFI,
		LinkFileInfo: afterLFI,
	}

	if updateProcessEnv {
		for k, v := range updates {
			_ = os.Setenv(k, v)
		}
	}

	var origCopy []byte
	if existingContent != nil {
		origCopy = append([]byte(nil), existingContent...)
	}
	writtenCopy := append([]byte(nil), outBytes...)

	return &EnvWriteReceipt{
		Path:          targetPath,
		ResolvedPath:  resolvedPath,
		Touched:       true,
		ExistedBefore: beforeID.Exists,
		OrigBytes:     origCopy,
		OrigMode:      targetMode,
		BeforeID:      beforeID,
		AfterID:       afterID,
		WrittenBytes:  writtenCopy,
	}, nil
}

// UpdateEnvVariablesTx updates or adds key-value pairs in the active .env file and returns
// an EnvWriteReceipt suitable for conditional transactional rollback via RollbackEnvWrite.
func UpdateEnvVariablesTx(updates map[string]string) (*EnvWriteReceipt, error) {
	if len(updates) == 0 {
		return &EnvWriteReceipt{Touched: false}, nil
	}
	return UpdateEnvVariablesTargetTx(GetActiveEnvPath(), updates, true)
}

// UpdateEnvVariables updates or adds key-value pairs in the active .env file and updates os.Setenv.
func UpdateEnvVariables(updates map[string]string) (string, error) {
	if len(updates) == 0 {
		return "", nil
	}
	targetPath := GetActiveEnvPath()
	receipt, err := UpdateEnvVariablesTargetTx(targetPath, updates, true)
	if err != nil {
		return targetPath, err
	}
	return receipt.Path, nil
}

// RollbackEnvWrite conditionally reverts an EnvWriteReceipt ONLY if the target file was actually
// modified by that receipt and has not been modified concurrently since receipt.AfterID.
func RollbackEnvWrite(receipt *EnvWriteReceipt) error {
	envWriteMu.Lock()
	defer envWriteMu.Unlock()

	if receipt == nil || !receipt.Touched || strings.TrimSpace(receipt.Path) == "" {
		return nil
	}

	curID, curBytes, err := CaptureEnvFileIdentity(receipt.Path)
	if err != nil {
		return err
	}
	if !curID.Exists {
		if !receipt.ExistedBefore {
			return nil
		}
		return fmt.Errorf("%w: %s was removed concurrently before rollback", ErrEnvConcurrentConflict, receipt.Path)
	}

	if receipt.AfterID.IsSymlink != curID.IsSymlink {
		return fmt.Errorf("%w: symlink status of %s changed before rollback", ErrEnvConcurrentConflict, receipt.Path)
	}
	if curID.IsSymlink && receipt.AfterID.LinkTarget != "" && curID.LinkTarget != receipt.AfterID.LinkTarget {
		return fmt.Errorf("%w: symlink target of %s changed before rollback", ErrEnvConcurrentConflict, receipt.Path)
	}
	if receipt.AfterID.FileInfo != nil && !os.SameFile(receipt.AfterID.FileInfo, curID.FileInfo) {
		return fmt.Errorf("%w: inode of %s changed before rollback", ErrEnvConcurrentConflict, receipt.Path)
	}
	if !bytes.Equal(curBytes, receipt.WrittenBytes) {
		return fmt.Errorf("%w: content of %s modified concurrently before rollback", ErrEnvConcurrentConflict, receipt.Path)
	}

	resolvedPath := curID.ResolvedPath
	if resolvedPath == "" {
		resolvedPath = filepath.Clean(receipt.Path)
	}

	if !receipt.ExistedBefore {
		fiCheck, errCheck := os.Stat(resolvedPath)
		if errCheck != nil {
			if errors.Is(errCheck, os.ErrNotExist) {
				return nil
			}
			return errCheck
		}
		if !os.SameFile(curID.FileInfo, fiCheck) || fiCheck.ModTime().UnixNano() != curID.ModTimeNano || fiCheck.Size() != int64(len(receipt.WrittenBytes)) {
			return fmt.Errorf("%w: %s changed during rollback delete", ErrEnvConcurrentConflict, receipt.Path)
		}
		return os.Remove(resolvedPath)
	}

	restoreMode := receipt.OrigMode
	if restoreMode == 0 {
		restoreMode = 0600
	}
	writeDir := filepath.Dir(resolvedPath)
	tmpFile, err := os.CreateTemp(writeDir, ".env.rollback.*")
	if err != nil {
		return fmt.Errorf("create rollback temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(receipt.OrigBytes); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write rollback temp file: %w", err)
	}
	if err := tmpFile.Chmod(restoreMode); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("chmod rollback temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close rollback temp file: %w", err)
	}

	fiCheck, errCheck := os.Stat(resolvedPath)
	if errCheck != nil {
		if errors.Is(errCheck, os.ErrNotExist) {
			return fmt.Errorf("%w: %s removed during rollback", ErrEnvConcurrentConflict, receipt.Path)
		}
		return errCheck
	}
	if !os.SameFile(curID.FileInfo, fiCheck) || fiCheck.ModTime().UnixNano() != curID.ModTimeNano || fiCheck.Size() != int64(len(receipt.WrittenBytes)) {
		return fmt.Errorf("%w: %s modified during rollback", ErrEnvConcurrentConflict, receipt.Path)
	}

	if err := os.Rename(tmpPath, resolvedPath); err != nil {
		return fmt.Errorf("rename rollback temp file: %w", err)
	}
	cleanupTmp = false
	return nil
}

// RollbackUnchangedEnvFields undoes an interrupted admin save after a second
// writer edited the same file. Preserve unrelated lines (including whitespace)
// and never restore a value the other writer replaced or removed. The normal
// writer updates lines in place and appends only previously absent settings.
func RollbackUnchangedEnvFields(receipt *EnvWriteReceipt, current EnvFileIdentity, raw []byte) error {
	if receipt == nil || !receipt.Touched || !current.Exists {
		return nil
	}
	after := receipt.AfterID
	if after.IsSymlink != current.IsSymlink || after.LinkTarget != current.LinkTarget ||
		after.ResolvedPath != current.ResolvedPath || current.FileInfo == nil || after.FileInfo == nil ||
		!os.SameFile(after.FileInfo, current.FileInfo) {
		return ErrEnvConcurrentConflict
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return ErrEnvParseFailed
	}
	before := bytes.SplitAfter(receipt.OrigBytes, []byte("\n"))
	written := bytes.SplitAfter(receipt.WrittenBytes, []byte("\n"))
	type change struct {
		from string
		to   []byte
	}
	byKey := make(map[string][]change)
	for i, line := range written {
		key, value, ok := parseEnvSetting(string(line))
		if !ok {
			continue
		}
		var prev []byte
		if i < len(before) {
			prev = before[i]
		}
		if oldKey, oldValue, _ := parseEnvSetting(string(prev)); oldKey != key || oldValue != value {
			byKey[key] = append(byKey[key], change{from: value, to: prev})
		}
	}
	lines := bytes.SplitAfter(raw, []byte("\n"))
	index := make(map[string][]int)
	for i, line := range lines {
		k, _, _ := parseEnvSetting(string(line))
		if _, ok := byKey[k]; ok {
			index[k] = append(index[k], i)
		}
	}
	ambiguous := false
	for k, changes := range byKey {
		positions := index[k]
		if len(positions) == 0 {
			continue
		}
		if len(positions) != len(changes) {
			// Duplicates have no stable identity. Do not guess which to remove.
			ambiguous = true
			continue
		}
		for n, pos := range positions {
			if _, value, _ := parseEnvSetting(string(lines[pos])); value == changes[n].from {
				replacement := changes[n].to
				if len(replacement) > 0 && !bytes.HasSuffix(replacement, []byte("\n")) && pos+1 < len(lines) {
					replacement = append(bytes.Clone(replacement), '\n')
				}
				lines[pos] = replacement
			}
		}
	}
	merged := bytes.Join(lines, nil)
	if !bytes.Equal(merged, raw) {
		// Reuse the compare-and-rename path with the external edit as the
		// expected version. A third edit must abort this compensation.
		err := RollbackEnvWrite(&EnvWriteReceipt{
			Path: receipt.Path, ResolvedPath: current.ResolvedPath,
			Touched: true, ExistedBefore: true, OrigMode: current.Mode,
			AfterID: current, WrittenBytes: raw, OrigBytes: merged,
		})
		if err != nil {
			return err
		}
	}
	if ambiguous {
		return ErrEnvConcurrentConflict
	}
	return nil
}
