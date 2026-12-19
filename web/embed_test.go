package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func get(t *testing.T, h http.Handler, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlerETagAndGzip(t *testing.T) {
	h := Handler()

	plain := get(t, h, "/js/e2ee.js", nil)
	if plain.Code != 200 || plain.Header().Get("ETag") == "" || plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("plain: code=%d etag=%q enc=%q", plain.Code, plain.Header().Get("ETag"), plain.Header().Get("Content-Encoding"))
	}

	gz := get(t, h, "/js/e2ee.js", map[string]string{"Accept-Encoding": "gzip"})
	if gz.Header().Get("Content-Encoding") != "gzip" || gz.Header().Get("Content-Length") == "" {
		t.Fatalf("gzip headers: %v", gz.Header())
	}
	zr, err := gzip.NewReader(gz.Body)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(zr)
	if string(got) != plain.Body.String() {
		t.Fatal("gunzipped body differs from identity body")
	}
	if gz.Header().Get("ETag") == plain.Header().Get("ETag") {
		t.Fatal("gzip and identity representations must have distinct ETags")
	}

	// Conditional request -> 304 with no body.
	cond := get(t, h, "/js/e2ee.js", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": gz.Header().Get("ETag")})
	if cond.Code != http.StatusNotModified || cond.Body.Len() != 0 {
		t.Fatalf("conditional: code=%d bodyLen=%d", cond.Code, cond.Body.Len())
	}

	// Range bypasses gzip.
	rng := get(t, h, "/js/e2ee.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"})
	if rng.Code != http.StatusPartialContent || rng.Header().Get("Content-Encoding") != "" {
		t.Fatalf("range: code=%d enc=%q", rng.Code, rng.Header().Get("Content-Encoding"))
	}
}

func TestHandlerManifestsAnd404(t *testing.T) {
	h := Handler()
	if rec := get(t, h, "/some/unknown/route", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown route must 404: %d", rec.Code)
	}
	if rec := get(t, h, "/missing.js", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: %d", rec.Code)
	}
	if rec := get(t, h, "/sw.js", nil); rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache, must-revalidate" {
		t.Fatalf("sw.js code=%d cache-control=%q", rec.Code, rec.Header().Get("Cache-Control"))
	} else {
		swBody := rec.Body.String()
		if !containsAll(swBody, `ange-gravity-v2`, `application/json`) {
			t.Fatalf("sw.js must bump cache version and guard JSON assets against poisoned HTML caching")
		}
	}
	if rec := get(t, h, "/js/e2ee.js", nil); rec.Code != http.StatusOK || !containsAll(rec.Body.String(), `pathname.startsWith("/i18n/")`) {
		t.Fatalf("e2ee.js must bypass /i18n/ public static catalogs")
	}
	for _, p := range []string{
		"/manifest.json",
		"/manifest-zh-hant.json",
		"/manifest-en.json",
		"/manifest-ja.json",
		"/manifest-tr.json",
		"/manifest-desktop.json",
		"/manifest-desktop-zh-hant.json",
		"/manifest-desktop-en.json",
		"/manifest-desktop-ja.json",
		"/manifest-desktop-tr.json",
		"/js/e2ee.js",
		"/favicon.ico",
		"/icons/icon-192.png",
		"/admin.html",
	} {
		rec := get(t, h, p, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", p, rec.Code)
		}
		if len(p) > 9 && p[:9] == "/manifest" {
			body := rec.Body.String()
			if !containsAll(body, `"name": "AnGe-Gravity"`, `"short_name": "AnGe-Gravity"`, `"start_url": "/"`) {
				t.Fatalf("manifest %s missing unified AnGe-Gravity fields: %s", p, body)
			}
		}
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
