package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	secretSealKeyFilename = "secret_seal.key"
	secretSealKeyBytes    = 32
	secretSealNonceBytes  = 12
)

// SecretSealer encrypts and decrypts host-local secrets (such as OIDC client_secret)
// using AES-256-GCM with a persistent 0600 host key that never travels in config exports.
type SecretSealer struct {
	mu      sync.Mutex
	keyPath string
	key     []byte
}

// NewSecretSealer creates a SecretSealer storing its 32-byte host key under dataDir.
func NewSecretSealer(dataDir string) *SecretSealer {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	return &SecretSealer{
		keyPath: filepath.Join(ResolvePath(dataDir), secretSealKeyFilename),
	}
}

func (s *SecretSealer) loadOrCreateKeyLocked() ([]byte, error) {
	if len(s.key) == secretSealKeyBytes {
		return s.key, nil
	}
	if raw, err := os.ReadFile(s.keyPath); err == nil {
		decoded, decErr := base64.RawURLEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if decErr == nil && len(decoded) == secretSealKeyBytes {
			_ = os.Chmod(s.keyPath, 0600)
			s.key = decoded
			return s.key, nil
		}
		return nil, fmt.Errorf("corrupt host sealing key at %s", s.keyPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read host sealing key: %w", err)
	}

	key := make([]byte, secretSealKeyBytes)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("generate host sealing key: %w", err)
	}
	dir := filepath.Dir(s.keyPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create sealing key dir: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(key) + "\n"
	tmp, err := os.CreateTemp(dir, ".seal-key-*")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.WriteString(encoded); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	if err := os.Rename(tmpPath, s.keyPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}
	s.key = key
	return s.key, nil
}

// Seal encrypts plaintext with AES-256-GCM bound to aad and returns a base64url token.
func (s *SecretSealer) Seal(aad, plaintext string) (string, error) {
	if s == nil {
		return "", errors.New("secret sealer unavailable")
	}
	s.mu.Lock()
	key, err := s.loadOrCreateKeyLocked()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, secretSealNonceBytes)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := make([]byte, secretSealNonceBytes, secretSealNonceBytes+len(plaintext)+gcm.Overhead())
	copy(out, nonce)
	sealed := gcm.Seal(out, nonce, []byte(plaintext), []byte(aad))
	return "sealv1:" + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open decrypts a base64url token produced by Seal using the same aad.
func (s *SecretSealer) Open(aad, sealed string) (string, error) {
	if s == nil {
		return "", errors.New("secret sealer unavailable")
	}
	raw := strings.TrimSpace(sealed)
	if raw == "" {
		return "", nil
	}
	if !strings.HasPrefix(raw, "sealv1:") {
		return "", errors.New("unsupported sealed secret format")
	}
	frame, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(raw, "sealv1:"))
	if err != nil {
		return "", fmt.Errorf("decode sealed secret: %w", err)
	}

	s.mu.Lock()
	key, err := s.loadOrCreateKeyLocked()
	s.mu.Unlock()
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(frame) < secretSealNonceBytes+gcm.Overhead() {
		return "", errors.New("sealed secret truncated")
	}
	plain, err := gcm.Open(nil, frame[:secretSealNonceBytes], frame[secretSealNonceBytes:], []byte(aad))
	if err != nil {
		return "", fmt.Errorf("unseal secret: %w", err)
	}
	return string(plain), nil
}

// MaskSecret returns a redacted prefix/suffix preview safe for API listings.
func MaskSecret(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	n := len(runes)
	switch {
	case n <= 4:
		return "••••"
	case n <= 8:
		return string(runes[:1]) + "••••" + string(runes[n-1:])
	default:
		return string(runes[:3]) + "••••" + string(runes[n-4:])
	}
}
