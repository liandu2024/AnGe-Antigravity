package auth

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretSealerRoundTripAndAAD(t *testing.T) {
	dir := t.TempDir()
	sealer := NewSecretSealer(dir)

	sealed, err := sealer.Seal("oidc:client_secret", "super-secret-value-12345")
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	if !strings.HasPrefix(sealed, "sealv1:") {
		t.Fatalf("unexpected prefix: %s", sealed)
	}
	if strings.Contains(sealed, "super-secret") {
		t.Fatal("plaintext leaked in sealed token")
	}

	// Verify key file permissions are 0600.
	info, err := os.Stat(filepath.Join(dir, secretSealKeyFilename))
	if err != nil {
		t.Fatalf("missing sealing key file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Fatalf("expected 0600 key perm, got %o", perm)
	}

	// Fresh sealer instance reloads key from disk and decrypts properly.
	reloaded := NewSecretSealer(dir)
	plain, err := reloaded.Open("oidc:client_secret", sealed)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	if plain != "super-secret-value-12345" {
		t.Fatalf("unexpected plaintext: %q", plain)
	}

	// Wrong AAD must fail decryption.
	if _, err := reloaded.Open("wrong:aad", sealed); err == nil {
		t.Fatal("expected decryption failure on mismatched AAD")
	}
}

func TestMaskSecret(t *testing.T) {
	if got := MaskSecret(""); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
	if got := MaskSecret("abc"); got != "••••" {
		t.Fatalf("unexpected short mask: %q", got)
	}
	if got := MaskSecret("sk_live_1234567890"); got != "sk_••••7890" {
		t.Fatalf("unexpected long mask: %q", got)
	}
}
