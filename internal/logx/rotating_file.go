package logx

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	// DefaultLogMaxBytes is the default single-file rotation threshold (10 MiB).
	DefaultLogMaxBytes int64 = 10 * 1024 * 1024
	// DefaultLogMaxBackups is the default number of rotated backup files retained (.1 .. .3),
	// bounding total default log disk consumption to (1 + 3) * 10 MiB = 40 MiB.
	DefaultLogMaxBackups = 3
	// DefaultBootErrMaxBytes bounds any sibling service.boot.err file captured by OS service stderr.
	DefaultBootErrMaxBytes int64 = 256 * 1024
)

// RotatingFileWriter writes log output to a file with bounded multi-backup size rotation
// (e.g. service.log -> service.log.1 -> ... -> service.log.N, pruning >N) and restricted
// permissions (0600 file / 0700 dir).
type RotatingFileWriter struct {
	mu         sync.Mutex
	path       string
	maxBytes   int64
	maxBackups int
	file       *os.File
	size       int64
}

// NewRotatingFileWriter opens (or creates) path for appending with DefaultLogMaxBackups (3),
// rotating immediately if the existing file already meets or exceeds maxBytes.
func NewRotatingFileWriter(path string, maxBytes int64) (*RotatingFileWriter, error) {
	return NewRotatingFileWriterWithBackups(path, maxBytes, DefaultLogMaxBackups)
}

// NewRotatingFileWriterWithBackups opens (or creates) path for appending with an explicit
// backup retention count (maxBackups >= 0), pruning any excess numbered backups on open and rotation.
func NewRotatingFileWriterWithBackups(path string, maxBytes int64, maxBackups int) (*RotatingFileWriter, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("log file path is empty")
	}
	if maxBytes <= 0 {
		maxBytes = DefaultLogMaxBytes
	}
	if maxBackups < 0 {
		maxBackups = 0
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve log file path: %w", err)
	}
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create log directory %s: %w", dir, err)
	}
	capSiblingBootErrFile(filepath.Join(dir, "service.boot.err"), DefaultBootErrMaxBytes)

	w := &RotatingFileWriter{
		path:       absPath,
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
	}
	w.pruneBackupsAboveLocked(w.maxBackups)
	if err := w.openLocked(); err != nil {
		return nil, err
	}
	return w, nil
}

// ResolveLogOutput returns a single-write io.Writer that never duplicates log lines:
//   - When rot is nil, logs go to console (or io.Discard if console is nil).
//   - When backgroundService is true (e.g. -qr=false service mode), logs write solely to rot.
//   - Even in interactive CLI mode, if console (or os.Stdout) points to the exact same underlying
//     file inode as rot.Path() (shell redirection or legacy OS manifest), logs write solely to rot.
func ResolveLogOutput(console *os.File, rot *RotatingFileWriter, backgroundService bool) io.Writer {
	if rot == nil {
		if console != nil {
			return console
		}
		return io.Discard
	}
	if backgroundService || console == nil {
		return rot
	}
	if rotInfo, err := os.Stat(rot.Path()); err == nil {
		if conInfo, cErr := console.Stat(); cErr == nil && os.SameFile(rotInfo, conInfo) {
			return rot
		}
	}
	return io.MultiWriter(console, rot)
}

func capSiblingBootErrFile(bootErrPath string, maxBytes int64) {
	if maxBytes <= 0 {
		return
	}
	fi, err := os.Stat(bootErrPath)
	if err != nil || fi.IsDir() || fi.Size() <= maxBytes {
		return
	}
	f, err := os.Open(bootErrPath)
	if err != nil {
		return
	}
	keep := maxBytes / 2
	var tail []byte
	if _, sErr := f.Seek(fi.Size()-keep, io.SeekStart); sErr == nil {
		tail, _ = io.ReadAll(io.LimitReader(f, keep))
	}
	_ = f.Close()
	_ = os.WriteFile(bootErrPath, tail, 0600)
}

func (w *RotatingFileWriter) openLocked() error {
	if fi, err := os.Stat(w.path); err == nil && fi.Size() >= w.maxBytes {
		_ = w.rotateBackupsLocked()
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("open log file %s: %w", w.path, err)
	}
	_ = os.Chmod(w.path, 0600)
	var size int64
	if fi, err := f.Stat(); err == nil {
		size = fi.Size()
	}
	w.file = f
	w.size = size
	return nil
}

// pruneBackupsAboveLocked removes numbered backup files `<base>.<k>` where k > keepMax.
func (w *RotatingFileWriter) pruneBackupsAboveLocked(keepMax int) {
	dir := filepath.Dir(w.path)
	prefix := filepath.Base(w.path) + "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		suffix := strings.TrimPrefix(name, prefix)
		if idx, err := strconv.Atoi(suffix); err == nil && idx > keepMax {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

func (w *RotatingFileWriter) rotateBackupsLocked() error {
	if w.maxBackups <= 0 {
		w.pruneBackupsAboveLocked(0)
		return os.Remove(w.path)
	}
	// Remove backup at maxBackups and any stale files above maxBackups (>= maxBackups).
	w.pruneBackupsAboveLocked(w.maxBackups - 1)

	for i := w.maxBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", w.path, i)
		dst := fmt.Sprintf("%s.%d", w.path, i+1)
		_ = os.Remove(dst)
		_ = os.Rename(src, dst)
	}
	first := w.path + ".1"
	_ = os.Remove(first)
	return os.Rename(w.path, first)
}

func (w *RotatingFileWriter) rotateAndReopenLocked() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	_ = w.rotateBackupsLocked()
	return w.openLocked()
}

// Write implements io.Writer with thread-safe size-based multi-backup rotation.
func (w *RotatingFileWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		if err := w.openLocked(); err != nil {
			return 0, err
		}
	}

	totalWritten := 0
	rem := p
	for len(rem) > 0 {
		if w.size > 0 && w.size+int64(len(rem)) > w.maxBytes {
			// If even an empty file cannot fit rem in one piece (len(rem) > maxBytes),
			// fill or rotate cleanly in maxBytes-bounded chunks so no file ever exceeds maxBytes.
			if int64(len(rem)) <= w.maxBytes {
				if err := w.rotateAndReopenLocked(); err != nil {
					return totalWritten, err
				}
			} else {
				avail := w.maxBytes - w.size
				if avail <= 0 {
					if err := w.rotateAndReopenLocked(); err != nil {
						return totalWritten, err
					}
					avail = w.maxBytes
				}
				chunk := rem[:avail]
				n, err := w.file.Write(chunk)
				w.size += int64(n)
				totalWritten += n
				if err != nil {
					return totalWritten, err
				}
				rem = rem[n:]
				continue
			}
		}

		chunk := rem
		if int64(len(chunk)) > w.maxBytes {
			chunk = rem[:w.maxBytes]
		}
		n, err := w.file.Write(chunk)
		w.size += int64(n)
		totalWritten += n
		if err != nil {
			return totalWritten, err
		}
		rem = rem[n:]
		if len(rem) > 0 && w.size >= w.maxBytes {
			if err := w.rotateAndReopenLocked(); err != nil {
				return totalWritten, err
			}
		}
	}
	return totalWritten, nil
}

// MaxBackups returns the configured number of rotated backup files retained.
func (w *RotatingFileWriter) MaxBackups() int {
	return w.maxBackups
}

// MaxBytes returns the configured single-file rotation threshold in bytes.
func (w *RotatingFileWriter) MaxBytes() int64 {
	return w.maxBytes
}

// Close closes the underlying log file.
func (w *RotatingFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// Path returns the resolved absolute path of the active log file.
func (w *RotatingFileWriter) Path() string {
	return w.path
}
