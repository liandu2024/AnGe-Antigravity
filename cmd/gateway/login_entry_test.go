package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestLoginAliasesAndFirstSetupPreserveTarget(t *testing.T) {
	dir := t.TempDir()
	users, err := auth.NewUsersStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := auth.NewSessionStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sessions.Close()
	handler := auth.NewAccountHandler(users, sessions, "test")
	defer handler.Close()
	insp := inspector.NewInspector(time.Hour)
	router := buildRouter(users, sessions, handler, proxy.NewProxy(insp), insp, time.Now(), web.Handler(), auth.AccountAuthPolicy{})
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "127.0.0.1:58900"
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
		return rr
	}
	for _, path := range []string{"/auth", "/login", "/login/"} {
		rr := get(path)
		if rr.Code != 200 || !strings.Contains(rr.Header().Get("Content-Type"), "text/html") || !strings.Contains(rr.Body.String(), "auth.js") {
			t.Fatalf("%s did not serve auth page: %d", path, rr.Code)
		}
	}
	failure := get("/?auth_error=oidc_conflict&conflict_field=email")
	dest, err := url.Parse(failure.Header().Get("Location"))
	if err != nil || failure.Code != http.StatusFound || dest.Path != "/auth" ||
		dest.Query().Get("auth_error") != "oidc_conflict" || dest.Query().Get("conflict_field") != "email" || dest.Query().Has("next") {
		t.Fatal("OIDC error hidden by root redirect")
	}
	for _, path := range []string{"/admin", "/chatgpt?thread=work&node=node-b", "/desktop?x=1"} {
		rr := get(path)
		got, err := url.Parse(rr.Header().Get("Location"))
		if err != nil || rr.Code != 302 || got.Path != "/auth" || got.Query().Get("next") != path {
			t.Fatalf("%s redirect=%q status=%d", path, rr.Header().Get("Location"), rr.Code)
		}
	}
}
