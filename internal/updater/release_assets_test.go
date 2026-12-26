package updater

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type inMemoryTestServer struct {
	URL     string
	handler http.Handler
}

type handlerRoundTripper struct {
	handler http.Handler
}

func (rt handlerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	rec := httptest.NewRecorder()
	rt.handler.ServeHTTP(rec, req)
	resp := rec.Result()
	resp.ContentLength = int64(rec.Body.Len())
	resp.Request = req
	return resp, nil
}

func newInMemoryTestServer(h http.Handler) *inMemoryTestServer {
	return &inMemoryTestServer{
		URL:     "https://github.test.local",
		handler: h,
	}
}

func (s *inMemoryTestServer) Close() {}

func (s *inMemoryTestServer) Client() *http.Client {
	return &http.Client{Transport: handlerRoundTripper{handler: s.handler}}
}

func (s *inMemoryTestServer) ClientWithTimeout(timeout time.Duration) *http.Client {
	return &http.Client{
		Transport: handlerRoundTripper{handler: s.handler},
		Timeout:   timeout,
	}
}

func TestFetchReleaseAssetInfo_SelectsPreferredAPKAndDigest(t *testing.T) {
	srv := newInMemoryTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/test/repo/releases/tags/v1.6.0" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"tag_name": "v1.6.0",
				"published_at": "2026-12-15T10:00:00Z",
				"assets": [
					{"name": "Multigravity-v1.6.0-unsigned.ipa", "size": 1000, "browser_download_url": "https://example.com/a.ipa"},
					{"name": "Multigravity-v1.6.0.apk", "size": 2000, "browser_download_url": "https://example.com/mgy.apk"},
					{"name": "AnGe-Gravity-v1.6.0-android.apk", "size": 1650000, "browser_download_url": "https://example.com/ange.apk", "digest": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
				]
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	info, err := FetchReleaseAssetInfo(context.Background(), "v1.6.0", true, Options{
		Repo:          "test/repo",
		APIBaseURL:    srv.URL,
		GitHubBaseURL: srv.URL,
		MirrorPrefixes: []string{
			"https://mirror.example/",
		},
		HTTPClientFactory: func(_ string, timeout time.Duration) *http.Client {
			return srv.ClientWithTimeout(timeout)
		},
	})
	if err != nil {
		t.Fatalf("FetchReleaseAssetInfo error: %v", err)
	}
	if info.PublishedAt != "2026-12-15" {
		t.Fatalf("unexpected publishedAt: %q", info.PublishedAt)
	}
	if info.AndroidAPKName != "AnGe-Gravity-v1.6.0-android.apk" {
		t.Fatalf("expected AnGe-Gravity APK, got %q", info.AndroidAPKName)
	}
	if info.AndroidAPKSize != 1650000 {
		t.Fatalf("unexpected size: %d", info.AndroidAPKSize)
	}
	if info.AndroidAPKSHA256 != "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" {
		t.Fatalf("unexpected digest: %q", info.AndroidAPKSHA256)
	}
	if len(info.AndroidAPKMirrors) != 1 || !strings.HasPrefix(info.AndroidAPKMirrors[0], "https://mirror.example/") {
		t.Fatalf("unexpected mirrors: %#v", info.AndroidAPKMirrors)
	}
}

func TestOpenAndroidAPKStream_DownloadsAPK(t *testing.T) {
	apkBody := "PK\x03\x04dummy-apk-payload"
	var srv *inMemoryTestServer
	srv = newInMemoryTestServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/test/repo/releases/tags/v1.6.1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"tag_name": "v1.6.1",
				"published_at": "2026-12-15T11:00:00Z",
				"assets": [
					{"name": "AnGe-Gravity-v1.6.1-android.apk", "size": 21, "browser_download_url": "` + srv.URL + `/dl/ange.apk"}
				]
			}`))
		case "/dl/ange.apk":
			w.Header().Set("Content-Type", "application/vnd.android.package-archive")
			_, _ = w.Write([]byte(apkBody))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	rc, info, size, err := OpenAndroidAPKStream(context.Background(), "v1.6.1", Options{
		Repo:           "test/repo",
		APIBaseURL:     srv.URL,
		GitHubBaseURL:  srv.URL,
		MirrorPrefixes: []string{},
		HTTPClientFactory: func(_ string, timeout time.Duration) *http.Client {
			return srv.ClientWithTimeout(timeout)
		},
	})
	if err != nil {
		t.Fatalf("OpenAndroidAPKStream error: %v", err)
	}
	defer rc.Close()
	got, _ := io.ReadAll(rc)
	if string(got) != apkBody {
		t.Fatalf("unexpected APK stream content: %q", string(got))
	}
	if info == nil || info.AndroidAPKName != "AnGe-Gravity-v1.6.1-android.apk" || size != int64(len(apkBody)) {
		t.Fatalf("unexpected metadata: info=%+v size=%d", info, size)
	}
}
