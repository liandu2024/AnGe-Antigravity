package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUIPrefsDefaultsUpdateAndReset(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))
	resetUIPrefsCache()
	t.Cleanup(resetUIPrefsCache)

	p := &Proxy{}

	// 1. Default GET returns 30 minutes and 18px global corner radius.
	req := httptest.NewRequest(http.MethodGet, "/gateway/ui-prefs", nil)
	rec := httptest.NewRecorder()
	p.HandleUIPrefs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var got UIPrefs
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if got.CompletedTaskDismissMinutes != 30 || got.GlobalCornerRadius != 18 || got.SendMessageShortcut != "" {
		t.Fatalf("unexpected defaults: %+v", got)
	}

	// 2. Partial PUT updates only globalCornerRadius to 24, preserving 30 minutes.
	putReq := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"globalCornerRadius":24}`))
	putRec := httptest.NewRecorder()
	p.HandleUIPrefs(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT expected 200, got %d: %s", putRec.Code, putRec.Body.String())
	}
	if err := json.Unmarshal(putRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode PUT: %v", err)
	}
	if got.CompletedTaskDismissMinutes != 30 || got.GlobalCornerRadius != 24 || got.UpdatedAt <= 0 {
		t.Fatalf("unexpected partial update result: %+v", got)
	}
	firstTS := got.UpdatedAt

	// 3. Explicit 0 values persist across cache reload (0 minutes + 0px square corners).
	putZero := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"completedTaskDismissMinutes":0,"globalCornerRadius":0}`))
	putZeroRec := httptest.NewRecorder()
	p.HandleUIPrefs(putZeroRec, putZero)
	if putZeroRec.Code != http.StatusOK {
		t.Fatalf("PUT zero expected 200, got %d: %s", putZeroRec.Code, putZeroRec.Body.String())
	}
	resetUIPrefsCache()
	reloaded, err := loadUIPrefs()
	if err != nil {
		t.Fatalf("reload prefs: %v", err)
	}
	if reloaded.CompletedTaskDismissMinutes != 0 || reloaded.GlobalCornerRadius != 0 || reloaded.UpdatedAt <= firstTS {
		t.Fatalf("explicit 0 values did not persist: %+v", reloaded)
	}

	// 4. Never auto-dismiss (-1) is valid; out-of-range values return 400.
	putNever := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"completedTaskDismissMinutes":-1,"globalCornerRadius":12}`))
	putNeverRec := httptest.NewRecorder()
	p.HandleUIPrefs(putNeverRec, putNever)
	if putNeverRec.Code != http.StatusOK {
		t.Fatalf("PUT -1 expected 200, got %d: %s", putNeverRec.Code, putNeverRec.Body.String())
	}

	badRadius := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"globalCornerRadius":99}`))
	badRadiusRec := httptest.NewRecorder()
	p.HandleUIPrefs(badRadiusRec, badRadius)
	if badRadiusRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range radius, got %d", badRadiusRec.Code)
	}

	badDismiss := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"completedTaskDismissMinutes":-2}`))
	badDismissRec := httptest.NewRecorder()
	p.HandleUIPrefs(badDismissRec, badDismiss)
	if badDismissRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range dismissMinutes, got %d", badDismissRec.Code)
	}

	// 4b. Synced native sendMessageShortcut ("enter" | "modEnter") partial updates, persistence, and validation.
	putShortcut := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"sendMessageShortcut":" modenter "}`))
	putShortcutRec := httptest.NewRecorder()
	p.HandleUIPrefs(putShortcutRec, putShortcut)
	if putShortcutRec.Code != http.StatusOK {
		t.Fatalf("PUT sendMessageShortcut expected 200, got %d: %s", putShortcutRec.Code, putShortcutRec.Body.String())
	}
	if err := json.Unmarshal(putShortcutRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode sendMessageShortcut PUT: %v", err)
	}
	if got.SendMessageShortcut != SendMessageShortcutModEnter || got.GlobalCornerRadius != 12 {
		t.Fatalf("unexpected sendMessageShortcut partial update: %+v", got)
	}
	resetUIPrefsCache()
	reloadedShortcut, err := loadUIPrefs()
	if err != nil {
		t.Fatalf("reload shortcut prefs: %v", err)
	}
	if reloadedShortcut.SendMessageShortcut != SendMessageShortcutModEnter {
		t.Fatalf("sendMessageShortcut did not persist across reload: %+v", reloadedShortcut)
	}

	putShortcutEnter := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"sendMessageShortcut":"enter"}`))
	putShortcutEnterRec := httptest.NewRecorder()
	p.HandleUIPrefs(putShortcutEnterRec, putShortcutEnter)
	if putShortcutEnterRec.Code != http.StatusOK {
		t.Fatalf("PUT sendMessageShortcut=enter expected 200, got %d: %s", putShortcutEnterRec.Code, putShortcutEnterRec.Body.String())
	}

	badShortcut := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"sendMessageShortcut":"ctrl_enter"}`))
	badShortcutRec := httptest.NewRecorder()
	p.HandleUIPrefs(badShortcutRec, badShortcut)
	if badShortcutRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid sendMessageShortcut, got %d", badShortcutRec.Code)
	}

	// 4c. Synced native conversationWidth ("40rem" | "48rem" | "60rem" | "100%") partial updates & validation.
	putWidth := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"conversationWidth":"60rem"}`))
	putWidthRec := httptest.NewRecorder()
	p.HandleUIPrefs(putWidthRec, putWidth)
	if putWidthRec.Code != http.StatusOK {
		t.Fatalf("PUT conversationWidth expected 200, got %d: %s", putWidthRec.Code, putWidthRec.Body.String())
	}
	if err := json.Unmarshal(putWidthRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode conversationWidth PUT: %v", err)
	}
	if got.ConversationWidth != ConversationWidthWide || got.GlobalCornerRadius != 12 {
		t.Fatalf("unexpected conversationWidth partial update: %+v", got)
	}
	resetUIPrefsCache()
	reloadedWidth, err := loadUIPrefs()
	if err != nil {
		t.Fatalf("reload conversationWidth prefs: %v", err)
	}
	if reloadedWidth.ConversationWidth != ConversationWidthWide {
		t.Fatalf("conversationWidth did not persist across reload: %+v", reloadedWidth)
	}

	badWidth := httptest.NewRequest(http.MethodPut, "/gateway/ui-prefs", bytes.NewBufferString(`{"conversationWidth":"999px"}`))
	badWidthRec := httptest.NewRecorder()
	p.HandleUIPrefs(badWidthRec, badWidth)
	if badWidthRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid conversationWidth, got %d", badWidthRec.Code)
	}

	// 5. DELETE resets to defaults (30 minutes, 18px, empty sendMessageShortcut, empty conversationWidth) and advances UpdatedAt.
	delReq := httptest.NewRequest(http.MethodDelete, "/gateway/ui-prefs", nil)
	delRec := httptest.NewRecorder()
	p.HandleUIPrefs(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE expected 200, got %d: %s", delRec.Code, delRec.Body.String())
	}
	if err := json.Unmarshal(delRec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode DELETE: %v", err)
	}
	if got.CompletedTaskDismissMinutes != 30 || got.GlobalCornerRadius != 18 || got.SendMessageShortcut != "" || got.ConversationWidth != "" {
		t.Fatalf("DELETE did not restore defaults: %+v", got)
	}

	// Confirm file exists on disk.
	if _, err := os.Stat(getUIPrefsFilePath()); err != nil {
		t.Fatalf("expected ui_prefs.json to exist: %v", err)
	}
}
