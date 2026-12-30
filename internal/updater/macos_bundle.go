package updater

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"antigravity-mobile/internal/macosapp"
)

func macSigningIdentifier() string {
	if id := strings.TrimSpace(os.Getenv("AGY_CODESIGN_IDENTIFIER")); id != "" {
		return id
	}
	return macosapp.BundleIdentifier
}

// Stage outside Contents so even a failed update leaves the live signature intact.
func updateLocation(target, goos string) (dir, bundle string, err error) {
	if goos == "darwin" {
		if root, ok := macosapp.BundleRootForExecutable(target); ok {
			if err := macosapp.ValidateGatewayBundle(root, target, macSigningIdentifier(), ""); err != nil {
				return "", "", err
			}
			return filepath.Dir(root), root, nil
		}
	}
	return filepath.Dir(target), "", nil
}

func replaceMacBundle(ctx context.Context, source, root, version string, opts Options) error {
	work, err := os.MkdirTemp(filepath.Dir(root), ".aggy-bundle-*")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(work)
		}
	}()
	stage := filepath.Join(work, macosapp.BundleDirName)
	if err := os.CopyFS(stage, os.DirFS(root)); err != nil {
		return fmt.Errorf("copy gateway bundle: %w", err)
	}
	// Our generated bundle contains no symlinks. Never follow a copied link
	// while writing staged metadata, resources, or the main executable.
	if err := filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symlink in staged gateway bundle: %s", path)
		}
		return nil
	}); err != nil {
		return err
	}

	id := macSigningIdentifier()
	exe, err := macosapp.PopulateBundleFromBinary(source, stage, version, id)
	if err != nil {
		return err
	}
	if err := macosapp.ValidateGatewayBundle(stage, exe, id, version); err != nil {
		return err
	}
	if !opts.SkipDarwinSign {
		if err := prepareDarwinAppBundle(stage, id, hasValidNonAdhocDarwinSignature(root)); err != nil {
			return err
		}
	}
	if !opts.SkipVerifyExec {
		if err := verifyBinaryExecutable(ctx, exe, version); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	backup := filepath.Join(work, "previous.app")
	if err := os.Rename(root, backup); err != nil {
		return fmt.Errorf("back up gateway bundle: %w", err)
	}
	if err := os.Rename(stage, root); err != nil {
		if restoreErr := os.Rename(backup, root); restoreErr != nil {
			cleanup = false
			return fmt.Errorf("install gateway bundle: %w; restore failed: %v; previous bundle retained at %s", err, restoreErr, backup)
		}
		return fmt.Errorf("install gateway bundle: %w", err)
	}
	if !opts.SkipDarwinSign {
		macosapp.RegisterLaunchServices(root)
	}
	return nil
}
