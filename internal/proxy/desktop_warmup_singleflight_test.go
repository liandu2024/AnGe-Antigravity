package proxy

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

func TestWarmupDesktopStaticSharesSingleflightWithHandleDesktopStatic(t *testing.T) {
	var upstreamHits atomic.Int32
	gate := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/main.js":
			upstreamHits.Add(1)
			<-gate
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			_, _ = w.Write([]byte(`console.log("singleflight-main-js");`))
		case "/i18n/zh-CN.json":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse server port: %v", err)
	}

	ClearDesktopStaticCache()

	prevLang := i18n.GetLang()
	i18n.SetLang(i18n.LangZh)
	defer i18n.SetLang(prevLang)

	p := NewProxy(inspector.NewInspector(time.Hour))
	p.mu.Lock()
	p.activePort = port
	p.activeToken = "tok"
	p.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		p.WarmupDesktopStatic(port, "tok")
	}()

	// Wait until WarmupDesktopStatic has registered the flight and hit upstream.
	deadline := time.Now().Add(2 * time.Second)
	for upstreamHits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if upstreamHits.Load() != 1 {
		close(gate)
		t.Fatalf("expected WarmupDesktopStatic to hit upstream once, got %d", upstreamHits.Load())
	}

	var rec *httptest.ResponseRecorder
	go func() {
		defer wg.Done()
		req := httptest.NewRequest(http.MethodGet, "/main.js", nil)
		rec = httptest.NewRecorder()
		p.HandleDesktopStatic(rec, req)
	}()

	// Let HandleDesktopStatic join the in-flight warmup before releasing upstream.
	time.Sleep(40 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := upstreamHits.Load(); got != 1 {
		t.Fatalf("expected WarmupDesktopStatic and HandleDesktopStatic to share 1 upstream fetch, got %d", got)
	}
	if rec == nil || rec.Code != http.StatusOK {
		t.Fatalf("expected HandleDesktopStatic 200 OK, got %+v", rec)
	}
}
