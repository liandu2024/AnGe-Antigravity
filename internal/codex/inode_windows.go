//go:build windows

package codex

import "os"

func fileInode(_ os.FileInfo) uint64 {
	return 0
}
