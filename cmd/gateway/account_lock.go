package main

import (
	"fmt"
	"os"
	"path/filepath"

	"antigravity-mobile/internal/auth"
)

// The gateway owns the lock from before account migration until stores are closed.
// Offline recovery must acquire the same lock before loading any mutable state.
// Keep the file in place: deleting it could let another process lock a new inode.
func lockAccountDataDir(dir string) (*os.File, error) {
	dir = auth.ResolvePath(dir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := openAccountLock(filepath.Join(dir, "accounts.lock"))
	if err != nil {
		return nil, fmt.Errorf("cannot lock %s (check running gateway, --port and directory permissions): %w", dir, err)
	}
	return lock, nil
}
