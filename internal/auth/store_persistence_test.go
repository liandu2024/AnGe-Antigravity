package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuthDeviceWriteFailureKeepsLastSavedState(t *testing.T) {
	for _, op := range []string{"add", "replace", "remove", "clear", "set-key"} {
		t.Run(op, func(t *testing.T) {
			s, err := NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.AddDevice(PairedDevice{DeviceID: "old", DeviceName: "old"}); err != nil {
				t.Fatal(err)
			}
			// A directory cannot be replaced by the atomic file rename.
			s.filePath = t.TempDir()
			switch op {
			case "add":
				err = s.AddDevice(PairedDevice{DeviceID: "new"})
			case "replace":
				err = s.AddDevice(PairedDevice{DeviceID: "old", DeviceName: "new"})
			case "remove":
				err = s.RemoveDevice("old")
			case "clear":
				_, err = s.ClearAll()
			case "set-key":
				err = s.SetDeviceE2EEKey("old", make([]byte, 32))
			}
			if err == nil {
				t.Fatal("expected persistence error")
			}
			list := s.ListDevices()
			if len(list) != 1 || list[0].DeviceID != "old" || list[0].DeviceName != "old" || list[0].E2EEReady {
				t.Fatal("a failed write was visible to subsequent requests")
			}
		})
	}
}

func TestAuthLastSeenPersistedUnderContinuousActivity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	s, err := NewAuthStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const ip = "127.0.0.1"
	start := time.Now().Add(-2 * time.Minute)
	if err := s.AddDevice(PairedDevice{DeviceID: "a", LastSeenIP: ip, LastSeenAt: start}); err != nil {
		t.Fatal(err)
	}
	// A recent update to the in-memory view must not reset the disk deadline.
	s.mu.Lock()
	dev := s.devices["a"]
	dev.LastSeenAt = time.Now().Add(-35 * time.Second)
	s.devices["a"] = dev
	s.mu.Unlock()
	s.UpdateLastSeen("a", ip)
	r, err := NewAuthStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	list := r.ListDevices()
	if len(list) != 1 || time.Since(list[0].LastSeenAt) > time.Minute {
		t.Fatal("persistent activity time never caught up to the in-memory view")
	}
}

func TestAuthDeviceMutationReportsStorageFailure(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "fixture-admin")
	for _, tc := range []struct{ url, method, token string }{
		{"/api/v1/auth/logout", http.MethodPost, "fixture-device"},
		{"/api/v1/auth/unpair", http.MethodPost, "fixture-device"},
		{"/api/v1/auth/unpair?id=a", http.MethodPost, "fixture-admin"},
		{"/api/v1/devices/a", http.MethodDelete, "fixture-admin"},
		{"/api/v1/devices/all", http.MethodDelete, "fixture-admin"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			s, err := NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.AddDevice(PairedDevice{DeviceID: "a", TokenHash: HashToken("fixture-device")}); err != nil {
				t.Fatal(err)
			}
			s.filePath = t.TempDir()
			h := NewAuthHandler(s, nil, "127.0.0.1", 58900, false)
			defer h.Close()
			r := httptest.NewRequest(tc.method, tc.url, nil)
			r.Header.Set("Authorization", "Bearer "+tc.token)
			w := httptest.NewRecorder()
			switch r.URL.Path {
			case "/api/v1/auth/logout":
				h.HandleLogout(w, r)
			case "/api/v1/auth/unpair":
				h.HandleUnpair(w, r)
			default:
				h.HandleDevices(w, r)
			}
			if w.Code != http.StatusInternalServerError || !s.HasDevices() || strings.Contains(w.Body.String(), s.filePath) {
				t.Fatalf("failed mutation returned %d, device still paired=%v", w.Code, s.HasDevices())
			}
		})
	}
}
