//go:build !windows

package auth

// InitConsole is a no-op on systems with native UTF-8 console support.
func InitConsole() {}
