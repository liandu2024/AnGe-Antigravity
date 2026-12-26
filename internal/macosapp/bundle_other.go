//go:build !darwin

package macosapp

// IconICNS returns nil on non-macOS platforms.
func IconICNS() []byte { return nil }

// EnsureBundleMetadata is a no-op on non-macOS platforms.
func EnsureBundleMetadata(_, _, _ string) error { return nil }

// PopulateBundleFromBinary is a no-op on non-macOS platforms.
func PopulateBundleFromBinary(_, _, _, _ string) (string, error) { return "", nil }

// RegisterLaunchServices is a no-op on non-macOS platforms.
func RegisterLaunchServices(_ string) {}
