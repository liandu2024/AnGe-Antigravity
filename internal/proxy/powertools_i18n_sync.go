package proxy

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/web"
)

const powertoolsProtectedSelectors = `[data-no-i18n],[data-mgy-tasks-root],#mgy-ange-settings-panel,#mgy-tasks-tab-bar,#mgy-tasks-panel,#mgy-desktop-lang-select,#mgy-desktop-lang-popover,#mgy-desktop-account-btn,#mgy-desktop-logout-btn,#mgy-ange-dismiss-popover,#mgy-convo-context-bar,#mgy-convo-context-popover,#mgy-ag-engine-switcher,#mgy-ag-engine-popover,`

type cachedPowertoolsI18nBundle struct {
	loadedAt time.Time
	stamp    string
	version  string
	etag     string
	rawBody  []byte
	gzipBody []byte
}

var (
	powertoolsI18nMu    sync.RWMutex
	powertoolsI18nCache = make(map[string]*cachedPowertoolsI18nBundle)
)

func resetPowertoolsI18nCache() {
	powertoolsI18nMu.Lock()
	powertoolsI18nCache = make(map[string]*cachedPowertoolsI18nBundle)
	powertoolsI18nMu.Unlock()
}

func powertoolsTargetLocale(lang string) string {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return "zh-CN"
	case i18n.LangZhHant:
		return "zh-TW"
	case i18n.LangJa:
		return "ja"
	default:
		return ""
	}
}

func powertoolsLibDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "config", "plugins", "agy-powertools", "lib")
}

func powertoolsDataDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity", "plugin_data", "agy-powertools")
}

func statFileStamp(path string) string {
	if path == "" {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano())
}

// patchPowertoolsNativeI18nSource appends MultiGravity's own custom UI selectors to
// native-i18n.js excluded / attrExcluded lists so our brand, tasks tab, custom dropdowns,
// and AnGe-Gravity settings panel are never mutated while 100% of upstream UI is translated.
func patchPowertoolsNativeI18nSource(src string) string {
	const marker = "[data-agy-powertools-root],"
	if strings.Contains(src, marker) {
		return strings.ReplaceAll(src, marker, marker+powertoolsProtectedSelectors)
	}
	return src
}

func normalizePowertoolsZhHostSource(src, locale string) string {
	if locale != "zh-CN" || src == "" {
		return src
	}
	out, _ := normalizeZhLocalHostCopy(src)
	return out
}

// loadPowertoolsCustomI18nJSON reads optional user custom translation overrides from
// agy-powertools plugin_data if present.
func loadPowertoolsCustomI18nJSON(dataDir, locale string) string {
	if dataDir == "" || locale == "" {
		return "null"
	}
	candidates := []string{
		filepath.Join(dataDir, "custom-i18n."+locale+".json"),
		filepath.Join(dataDir, "custom-i18n.json"),
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil || len(raw) == 0 {
			continue
		}
		var parsed interface{}
		if json.Unmarshal(raw, &parsed) != nil {
			continue
		}
		// If file is keyed by locale (e.g. {"zh-CN": {...}}), unwrap matching locale.
		if obj, ok := parsed.(map[string]interface{}); ok {
			if sub, hasSub := obj[locale]; hasSub {
				if b, err := json.Marshal(sub); err == nil {
					return string(b)
				}
			}
		}
		if b, err := json.Marshal(parsed); err == nil {
			return string(b)
		}
	}
	return "null"
}

// loadPowertoolsNativeI18nBundle loads and caches the Mac local agy-powertools native-i18n.js
// complete localization runtime (plus zh-tw.mjs and locales/ja.mjs when needed), automatically
// hot-reloading whenever the local plugin updates.
func loadPowertoolsNativeI18nBundle(lang string) *cachedPowertoolsI18nBundle {
	norm := i18n.NormalizeLang(lang)
	locale := powertoolsTargetLocale(norm)
	if locale == "" {
		return nil
	}

	libDir := powertoolsLibDir()
	if libDir == "" {
		return nil
	}
	nativePath := filepath.Join(libDir, "native-i18n.js")
	nativeStamp := statFileStamp(nativePath)
	if nativeStamp == "" {
		return nil
	}

	zhTwPath := filepath.Join(libDir, "zh-tw.mjs")
	localePackPath := ""
	if locale == "ja" {
		localePackPath = filepath.Join(libDir, "locales", "ja.mjs")
	}
	dataDir := powertoolsDataDir()
	stamp := strings.Join([]string{
		locale,
		nativeStamp,
		statFileStamp(zhTwPath),
		statFileStamp(localePackPath),
		statFileStamp(filepath.Join(dataDir, "custom-i18n."+locale+".json")),
		statFileStamp(filepath.Join(dataDir, "custom-i18n.json")),
	}, "|")

	now := time.Now()
	powertoolsI18nMu.RLock()
	cached := powertoolsI18nCache[norm]
	if cached != nil && cached.stamp == stamp && now.Sub(cached.loadedAt) < 15*time.Second {
		powertoolsI18nMu.RUnlock()
		return cached
	}
	powertoolsI18nMu.RUnlock()

	nativeRaw, err := os.ReadFile(nativePath)
	if err != nil || len(nativeRaw) == 0 {
		return nil
	}

	var buf bytes.Buffer
	buf.Grow(len(nativeRaw) + 16*1024)
	buf.WriteString("/* MultiGravity synced host native-i18n (" + locale + ") */\n")
	buf.WriteString("globalThis.__agyInitialSettings=")
	initJSON, _ := json.Marshal(map[string]interface{}{
		"enabled":  true,
		"language": locale,
	})
	buf.Write(initJSON)
	buf.WriteString(";\n")
	buf.WriteString(`globalThis.__agyLanguages={"zh-CN":"简体中文","zh-TW":"繁體中文","ja":"日本語","en":"English"};` + "\n")
	buf.WriteString("globalThis.__agyCustomI18n=" + normalizePowertoolsZhHostSource(loadPowertoolsCustomI18nJSON(dataDir, locale), locale) + ";\n")

	if localePackPath != "" {
		if packRaw, err := os.ReadFile(localePackPath); err == nil && len(packRaw) > 0 {
			packSrc := strings.TrimSpace(string(packRaw))
			if strings.HasPrefix(packSrc, "export default") {
				packSrc = "globalThis.__agyLocalePack=" + strings.TrimSpace(strings.TrimPrefix(packSrc, "export default"))
				if !strings.HasSuffix(packSrc, ";") {
					packSrc += ";"
				}
				buf.WriteString(packSrc)
				buf.WriteByte('\n')
			}
		}
	} else {
		buf.WriteString("globalThis.__agyLocalePack=null;\n")
	}

	if zhTwRaw, err := os.ReadFile(zhTwPath); err == nil && len(zhTwRaw) > 0 {
		zhTwSrc := strings.ReplaceAll(string(zhTwRaw), "export function", "function")
		buf.WriteString(zhTwSrc)
		buf.WriteByte('\n')
	}

	buf.WriteString(normalizePowertoolsZhHostSource(patchPowertoolsNativeI18nSource(string(nativeRaw)), locale))
	buf.WriteByte('\n')

	rawBytes := buf.Bytes()
	sum := sha256.Sum256(rawBytes)
	ver := hex.EncodeToString(sum[:6])
	etag := `"` + ver + `"`

	var gzBuf bytes.Buffer
	if gw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestSpeed); err == nil {
		_, _ = gw.Write(rawBytes)
		_ = gw.Close()
	}

	bundle := &cachedPowertoolsI18nBundle{
		loadedAt: now,
		stamp:    stamp,
		version:  ver,
		etag:     etag,
		rawBody:  rawBytes,
		gzipBody: gzBuf.Bytes(),
	}
	powertoolsI18nMu.Lock()
	powertoolsI18nCache[norm] = bundle
	powertoolsI18nMu.Unlock()
	return bundle
}

// powertoolsNativeI18nVersion returns the content hash version of the synced host native-i18n
// bundle for cache-busting desktop index HTML, or "" if unavailable.
func powertoolsNativeI18nVersion(lang string) string {
	b := loadPowertoolsNativeI18nBundle(lang)
	if b == nil {
		return ""
	}
	return b.version
}

// powertoolsNativeI18nScriptTag returns a <script src="/gateway/host-native-i18n.js?..."> tag
// when the host has agy-powertools native-i18n.js installed and lang is non-English.
func powertoolsNativeI18nScriptTag(lang string) string {
	norm := i18n.NormalizeLang(lang)
	if norm == i18n.LangEn {
		return ""
	}
	b := loadPowertoolsNativeI18nBundle(norm)
	if b == nil {
		return ""
	}
	q := url.Values{}
	q.Set("lang", norm)
	q.Set("v", b.version)
	return `<script src="/gateway/host-native-i18n.js?` + q.Encode() + `"></script>`
}

// HandleHostNativeI18nJS serves the synced Mac agy-powertools native-i18n.js localization bundle.
func (p *Proxy) HandleHostNativeI18nJS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	lang := strings.TrimSpace(r.URL.Query().Get("lang"))
	if lang == "" {
		lang = resolveRequestUILang(r)
	}
	bundle := loadPowertoolsNativeI18nBundle(lang)
	if bundle == nil {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte("/* host native-i18n unavailable */\n"))
		}
		return
	}

	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("ETag", bundle.etag)
	w.Header().Set("Vary", "Accept-Encoding")
	if r.URL.Query().Get("v") == bundle.version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if match := strings.TrimSpace(r.Header.Get("If-None-Match")); match != "" && match == bundle.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	if web.AcceptsGzip(r) && len(bundle.gzipBody) > 0 {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(bundle.gzipBody)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(bundle.gzipBody)
		}
		return
	}
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(bundle.rawBody)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(bundle.rawBody)
	}
}
