//go:build darwin

package macosapp

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed AppIcon.icns
var embeddedIconICNS []byte

// IconICNS returns a copy of the embedded macOS AppIcon.icns bytes.
func IconICNS() []byte {
	out := make([]byte, len(embeddedIconICNS))
	copy(out, embeddedIconICNS)
	return out
}

// EnsureBundleMetadata writes Contents/Info.plist and Contents/Resources/AppIcon.icns
// inside bundlePath atomically so the macOS bundle always carries up-to-date metadata and icon.
func EnsureBundleMetadata(bundlePath, version, identifier string) error {
	root := strings.TrimSpace(bundlePath)
	if root == "" {
		return fmt.Errorf("bundle path is required")
	}
	macOSDir := filepath.Join(root, "Contents", "MacOS")
	resDir := filepath.Join(root, "Contents", "Resources")
	if err := os.MkdirAll(macOSDir, 0755); err != nil {
		return fmt.Errorf("create bundle MacOS dir: %w", err)
	}
	if err := os.MkdirAll(resDir, 0755); err != nil {
		return fmt.Errorf("create bundle Resources dir: %w", err)
	}

	plistData := []byte(RenderInfoPlist(version, identifier))
	if err := atomicWriteFile(InfoPlistPathInBundle(root), plistData, 0644); err != nil {
		return fmt.Errorf("write Info.plist: %w", err)
	}
	if len(embeddedIconICNS) > 0 {
		if err := atomicWriteFile(IconPathInBundle(root), embeddedIconICNS, 0644); err != nil {
			return fmt.Errorf("write AppIcon.icns: %w", err)
		}
	}
	return nil
}

// PopulateBundleFromBinary copies srcBin into bundlePath/Contents/MacOS/AnGe-Gravity
// and writes Info.plist + embedded AppIcon.icns. Caller is responsible for code-signing bundlePath.
func PopulateBundleFromBinary(srcBin, bundlePath, version, identifier string) (string, error) {
	if err := EnsureBundleMetadata(bundlePath, version, identifier); err != nil {
		return "", err
	}
	dstExe := ExecutablePathInBundle(bundlePath)
	if err := copyExecutableAtomic(srcBin, dstExe); err != nil {
		return "", err
	}
	return dstExe, nil
}

// RegisterLaunchServices notifies macOS LaunchServices of the .app bundle so System Settings
// and Finder immediately pick up the AnGe-Gravity display name and icon.
func RegisterLaunchServices(bundlePath string) {
	root := strings.TrimSpace(bundlePath)
	if root == "" {
		return
	}
	const lsregister = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
	if _, err := os.Stat(lsregister); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, lsregister, "-f", root).Run()
}

func atomicWriteFile(dest string, data []byte, perm os.FileMode) error {
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func copyExecutableAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open source binary %s: %w", src, err)
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("create staged executable %s: %w", tmp, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("copy binary into bundle: %w", err)
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0755); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
