package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Only the per-user install has legacy CLI copies. A portable
// executable in another directory must not update the user's installed CLI.
func windowsGatewayCopies(target string) ([]string, error) {
	home, err := os.UserHomeDir()
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if err != nil || home == "" ||
		!strings.EqualFold(filepath.Dir(target), filepath.Join(home, ".local", "bin")) {
		return nil, nil
	}
	switch strings.ToLower(filepath.Base(target)) {
	case "aggy.exe", "mgy.exe":
	default:
		return nil, nil
	}
	candidates := []string{filepath.Join(home, ".local", "bin", "mgy.exe")}
	if localAppData != "" {
		apps := filepath.Join(localAppData, "Microsoft", "WindowsApps")
		candidates = append(candidates, filepath.Join(apps, "aggy.exe"), filepath.Join(apps, "mgy.exe"))
	}
	var copies []string
	for _, path := range candidates {
		if strings.EqualFold(path, target) {
			continue
		}
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if fi.Mode().IsRegular() {
			copies = append(copies, path)
		}
	}
	return copies, nil
}

func stageWindowsCopy(src, dst string) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".aggy-update-*.exe")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(tmp, in)
	if err == nil {
		err = tmp.Chmod(0755)
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// Running Windows executables can be renamed, but cannot be overwritten. Stage
// every copy on its own volume, then keep the old images until all swaps succeed.
func replaceWindowsGateway(stagedPath, targetPath string) (err error) {
	copies, err := windowsGatewayCopies(targetPath)
	if err != nil {
		return err
	}
	type replacement struct {
		dst, staged         string
		backedUp, installed bool
	}
	files := []replacement{{dst: targetPath, staged: stagedPath}}
	defer func() {
		for i := len(files) - 1; i >= 0; i-- {
			f := files[i]
			if i > 0 && !f.installed {
				_ = os.Remove(f.staged)
			}
			if err == nil {
				// The previous process may still hold the old image open.
				if f.backedUp {
					_ = os.Remove(f.dst + ".old")
				}
				continue
			}
			if f.installed {
				err = errors.Join(err, os.Remove(f.dst))
			}
			if f.backedUp {
				err = errors.Join(err, os.Rename(f.dst+".old", f.dst))
			}
		}
	}()
	for _, dst := range copies {
		tmp, e := stageWindowsCopy(stagedPath, dst)
		if e != nil {
			return fmt.Errorf("stage Windows gateway copy: %w", e)
		}
		files = append(files, replacement{dst: dst, staged: tmp})
	}
	for i := range files {
		f := &files[i]
		if _, e := os.Stat(f.dst); e == nil {
			_ = os.Remove(f.dst + ".old")
			if e := os.Rename(f.dst, f.dst+".old"); e != nil {
				return fmt.Errorf("back up Windows gateway: %w", e)
			}
			f.backedUp = true
		} else if !os.IsNotExist(e) {
			return e
		}
		if e := os.Rename(f.staged, f.dst); e != nil {
			return fmt.Errorf("replace Windows gateway: %w", e)
		}
		f.installed = true
	}
	return nil
}
