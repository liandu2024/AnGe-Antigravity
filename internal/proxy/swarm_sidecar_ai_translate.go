package proxy

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"net/http"
)

//go:embed swarm_sidecar_ai_translate.js
var swarmSidecarAITranslateJSRaw string

var swarmSidecarAITranslateJSVersion = func() string {
	sum := sha256.Sum256([]byte(swarmSidecarAITranslateJSRaw))
	return hex.EncodeToString(sum[:6])
}()

// swarmSidecarAITranslateScriptTag returns the script tag injected into the Swarm Sidecar HTML
// so dynamic Swarm titles, goals, threads, member statuses, and board posts auto-translate
// whenever the user enables "Swarm board translation" (swarmTranslateEnabled) in Settings.
func swarmSidecarAITranslateScriptTag() string {
	return `<script src="/gateway/swarm-ai-translate.js?v=` + swarmSidecarAITranslateJSVersion + `" defer></script>`
}

// HandleSwarmSidecarAITranslateJS serves the Swarm sidecar AI translation runtime script.
func (p *Proxy) HandleSwarmSidecarAITranslateJS(w http.ResponseWriter, r *http.Request) {
	etag := `"mgy-swarm-ai-tr-` + swarmSidecarAITranslateJSVersion + `"`
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(swarmSidecarAITranslateJSRaw))
}
