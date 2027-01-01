package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// LoadOrCreateGatewayID returns a stable, non-secret gateway identifier ("gw_<16 hex>") persisted
// under dataDir/gateway_id. When upgrading from v1.x, if gateway_id does not yet exist but legacy
// e2ee_identity.json exists, it derives the exact same gateway ID from the legacy public key hash
// so existing Hub/mobile bindings preserve continuity without retaining the E2EE stack.
func LoadOrCreateGatewayID(dataDir string) string {
	dir := strings.TrimSpace(dataDir)
	idPath := filepath.Join(dir, "gateway_id")
	if b, err := os.ReadFile(idPath); err == nil {
		if s := strings.TrimSpace(string(b)); strings.HasPrefix(s, "gw_") && len(s) >= 8 {
			return s
		}
	}

	// Best-effort upgrade continuity from legacy e2ee_identity.json.
	legacyPath := filepath.Join(dir, "e2ee_identity.json")
	if data, err := os.ReadFile(legacyPath); err == nil {
		var saved struct {
			PublicB64 string `json:"public_b64"`
		}
		if json.Unmarshal(data, &saved) == nil && strings.TrimSpace(saved.PublicB64) != "" {
			if raw := decodeB64Flexible(saved.PublicB64); len(raw) == 65 {
				sum := sha256.Sum256(raw)
				id := "gw_" + hex.EncodeToString(sum[:8])
				_ = os.MkdirAll(dir, 0700)
				_ = os.WriteFile(idPath, []byte(id+"\n"), 0600)
				return id
			}
		}
	}

	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	id := "gw_" + hex.EncodeToString(raw)
	_ = os.MkdirAll(dir, 0700)
	_ = os.WriteFile(idPath, []byte(id+"\n"), 0600)
	return id
}

func decodeB64Flexible(s string) []byte {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, enc := range []*base64.Encoding{
		base64.RawURLEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.StdEncoding,
	} {
		if raw, err := enc.DecodeString(s); err == nil {
			return raw
		}
	}
	return nil
}
