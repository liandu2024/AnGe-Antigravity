package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"antigravity-mobile/internal/macosapp"
)

// runBundleMacOSAppCmd populates a macOS AnGe-Gravity.app bundle (Contents/MacOS/AnGe-Gravity,
// Contents/Info.plist, and embedded Contents/Resources/AppIcon.icns) from the current binary.
// Used by scripts/install.sh so remote installations produce a complete signed .app bundle
// without requiring repository icon assets on disk.
func runBundleMacOSAppCmd(args []string) {
	if runtime.GOOS != "darwin" {
		fmt.Fprintln(os.Stderr, "bundle-macos-app is only supported on macOS")
		os.Exit(1)
	}
	fs := flag.NewFlagSet("bundle-macos-app", flag.ContinueOnError)
	destFlag := fs.String("dest", "", "Destination .app bundle path (default ~/Applications/AnGe-Gravity.app)")
	idFlag := fs.String("identifier", macosapp.BundleIdentifier, "CFBundleIdentifier")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return
		}
		os.Exit(1)
	}

	dest := strings.TrimSpace(*destFlag)
	if dest == "" {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			fmt.Fprintf(os.Stderr, "resolve home directory: %v\n", err)
			os.Exit(1)
		}
		dest = macosapp.DefaultBundlePath(home)
	}

	srcExe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve current executable: %v\n", err)
		os.Exit(1)
	}
	if resolved, err := filepath.EvalSymlinks(srcExe); err == nil && resolved != "" {
		srcExe = resolved
	}

	dstExe, err := macosapp.PopulateBundleFromBinary(srcExe, dest, Version, strings.TrimSpace(*idFlag))
	if err != nil {
		fmt.Fprintf(os.Stderr, "populate macOS app bundle: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(dstExe)
}
