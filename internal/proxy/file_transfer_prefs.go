package proxy

import (
	"antigravity-mobile/internal/config"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	DefaultMaxUploadMB   = 0 // 0 means unlimited on direct connections (localhost / LAN / public IP reverse proxy); Relay stays hard-capped at 64 MiB
	DefaultMaxPreviewMB  = 0 // 0 means unlimited on direct connections (localhost / LAN / public IP reverse proxy); Relay stays hard-capped at 64 MiB
	DefaultMaxDownloadMB = 0 // 0 means unlimited on direct HTTP streaming (Relay stays hard-capped at 64 MiB)
)

// FileTransferPrefs stores user-configurable file upload, inline preview, and download size limits (in MiB).
// MaxUploadMB caps single-file uploads on direct connections (0 = unlimited, streamed to disk within inbox quota);
// over E2EE relay transport, uploads are always hard-capped at 64 MiB regardless of this setting.
// MaxPreviewMB caps in-browser / inline file preview (0 = unlimited on direct connections, including
// localhost, LAN, and public-IP reverse proxies); when set > 0, oversized files are blocked from
// preview and offered as direct disk-streamed downloads instead.
// MaxDownloadMB caps single-file downloads on direct connections (0 = unlimited); over E2EE relay
// transport, single-file preview and download are always hard-capped at 64 MiB regardless of this setting.
type FileTransferPrefs struct {
	MaxUploadMB   int   `json:"maxUploadMB"`
	MaxPreviewMB  int   `json:"maxPreviewMB"`
	MaxDownloadMB int   `json:"maxDownloadMB"`
	UpdatedAtMs   int64 `json:"updatedAtMs"`
}

type FileTransferPrefsPatch struct {
	MaxUploadMB   *int `json:"maxUploadMB,omitempty"`
	MaxPreviewMB  *int `json:"maxPreviewMB,omitempty"`
	MaxDownloadMB *int `json:"maxDownloadMB,omitempty"`
}

// Missing inherits MGY_MAX_UPLOAD_MB. An explicitly saved zero disables the cap.
type fileTransferPrefsDisk struct {
	MaxUploadMB   *int  `json:"maxUploadMB,omitempty"`
	MaxPreviewMB  int   `json:"maxPreviewMB"`
	MaxDownloadMB int   `json:"maxDownloadMB"`
	UpdatedAtMs   int64 `json:"updatedAtMs"`
}

var (
	fileTransferPrefsMu             sync.Mutex
	fileTransferPrefsLoaded         bool
	fileTransferPrefsPath           string
	fileTransferPrefsUploadExplicit bool
	fileTransferPrefsState          = FileTransferPrefs{
		MaxUploadMB:   DefaultMaxUploadMB,
		MaxPreviewMB:  DefaultMaxPreviewMB,
		MaxDownloadMB: DefaultMaxDownloadMB,
	}
)

func fileTransferPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "file_transfer_prefs.json")
}

func normalizeMaxUploadMB(v int) int {
	if v <= 0 {
		return 0 // 0 = unlimited on direct connections (Relay remains hard-capped at 64 MiB)
	}
	if v < 5 {
		return 5
	}
	if v > 102400 { // 100 GiB sanity ceiling
		return 102400
	}
	return v
}

func normalizeMaxPreviewMB(v int) int {
	if v <= 0 {
		return 0 // 0 = unlimited on direct connections (Relay remains hard-capped at 64 MiB)
	}
	if v < 5 {
		return 5
	}
	if v > 2048 {
		return 2048
	}
	return v
}

func normalizeMaxDownloadMB(v int) int {
	if v <= 0 {
		return 0 // 0 = unlimited
	}
	if v < 10 {
		return 10
	}
	if v > 102400 { // 100 GiB sanity ceiling
		return 102400
	}
	return v
}

func ensureFileTransferPrefsLoadedLocked() {
	wantPath := fileTransferPrefsFilePath()
	if fileTransferPrefsLoaded && fileTransferPrefsPath == wantPath {
		return
	}
	fileTransferPrefsPath = wantPath
	fileTransferPrefsUploadExplicit = false
	fileTransferPrefsState = FileTransferPrefs{
		MaxUploadMB:   DefaultMaxUploadMB,
		MaxPreviewMB:  DefaultMaxPreviewMB,
		MaxDownloadMB: DefaultMaxDownloadMB,
	}
	fileTransferPrefsLoaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var disk fileTransferPrefsDisk
	if json.Unmarshal(data, &disk) != nil {
		return
	}
	if disk.MaxUploadMB != nil {
		fileTransferPrefsState.MaxUploadMB = normalizeMaxUploadMB(*disk.MaxUploadMB)
		fileTransferPrefsUploadExplicit = true
	}
	fileTransferPrefsState.MaxPreviewMB = normalizeMaxPreviewMB(disk.MaxPreviewMB)
	fileTransferPrefsState.MaxDownloadMB = normalizeMaxDownloadMB(disk.MaxDownloadMB)
	if fileTransferPrefsState.MaxDownloadMB > 0 && (fileTransferPrefsState.MaxPreviewMB == 0 || fileTransferPrefsState.MaxPreviewMB > fileTransferPrefsState.MaxDownloadMB) {
		fileTransferPrefsState.MaxPreviewMB = fileTransferPrefsState.MaxDownloadMB
	}
	fileTransferPrefsState.UpdatedAtMs = disk.UpdatedAtMs
}

func saveFileTransferPrefsLocked() error {
	if fileTransferPrefsPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(fileTransferPrefsPath), 0o700); err != nil {
		return err
	}
	disk := fileTransferPrefsDisk{
		MaxPreviewMB:  fileTransferPrefsState.MaxPreviewMB,
		MaxDownloadMB: fileTransferPrefsState.MaxDownloadMB,
		UpdatedAtMs:   fileTransferPrefsState.UpdatedAtMs,
	}
	if fileTransferPrefsUploadExplicit {
		disk.MaxUploadMB = &fileTransferPrefsState.MaxUploadMB
	}
	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	tmp := fileTransferPrefsPath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600)
	if err := os.Rename(tmp, fileTransferPrefsPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// GetActiveFileTransferPrefs returns the current upload, inline preview, and download size limits.
// When maxUploadMB has not been explicitly saved in Gateway Settings yet, a positive MGY_MAX_UPLOAD_MB
// environment override is reflected so CLI/env deployments and admin UI stay consistent.
func GetActiveFileTransferPrefs() FileTransferPrefs {
	fileTransferPrefsMu.Lock()
	defer fileTransferPrefsMu.Unlock()
	ensureFileTransferPrefsLoadedLocked()
	return effectiveFileTransferPrefsLocked()
}

func effectiveFileTransferPrefsLocked() FileTransferPrefs {
	res := fileTransferPrefsState
	if !fileTransferPrefsUploadExplicit {
		res.MaxUploadMB = min(envInt("MGY_MAX_UPLOAD_MB", 0), 102400)
	}
	return res
}

// ResetFileTransferPrefsCache reloads file_transfer_prefs.json on next access (used in tests).
func ResetFileTransferPrefsCache() {
	fileTransferPrefsMu.Lock()
	fileTransferPrefsLoaded = false
	fileTransferPrefsPath = ""
	fileTransferPrefsUploadExplicit = false
	fileTransferPrefsMu.Unlock()
}

// ApplyFileTransferPrefsPatch updates and persists file upload/preview/download limits.
func (p *Proxy) ApplyFileTransferPrefsPatch(patch FileTransferPrefsPatch) (FileTransferPrefs, error) {
	fileTransferPrefsMu.Lock()
	defer fileTransferPrefsMu.Unlock()
	ensureFileTransferPrefsLoadedLocked()

	prev := fileTransferPrefsState
	prevExplicit := fileTransferPrefsUploadExplicit
	if patch.MaxUploadMB != nil {
		fileTransferPrefsState.MaxUploadMB = normalizeMaxUploadMB(*patch.MaxUploadMB)
		fileTransferPrefsUploadExplicit = true
	}
	if patch.MaxPreviewMB != nil {
		fileTransferPrefsState.MaxPreviewMB = normalizeMaxPreviewMB(*patch.MaxPreviewMB)
	}
	if patch.MaxDownloadMB != nil {
		fileTransferPrefsState.MaxDownloadMB = normalizeMaxDownloadMB(*patch.MaxDownloadMB)
	}
	if fileTransferPrefsState.MaxDownloadMB > 0 && (fileTransferPrefsState.MaxPreviewMB == 0 || fileTransferPrefsState.MaxPreviewMB > fileTransferPrefsState.MaxDownloadMB) {
		fileTransferPrefsState.MaxPreviewMB = fileTransferPrefsState.MaxDownloadMB
	}

	changed := fileTransferPrefsState.MaxUploadMB != prev.MaxUploadMB ||
		fileTransferPrefsUploadExplicit != prevExplicit ||
		fileTransferPrefsState.MaxPreviewMB != prev.MaxPreviewMB ||
		fileTransferPrefsState.MaxDownloadMB != prev.MaxDownloadMB ||
		fileTransferPrefsState.UpdatedAtMs == 0

	if changed {
		nowMs := time.Now().UnixMilli()
		if nowMs <= fileTransferPrefsState.UpdatedAtMs {
			nowMs = fileTransferPrefsState.UpdatedAtMs + 1
		}
		fileTransferPrefsState.UpdatedAtMs = nowMs
		if err := saveFileTransferPrefsLocked(); err != nil {
			fileTransferPrefsState = prev
			fileTransferPrefsUploadExplicit = prevExplicit
			return effectiveFileTransferPrefsLocked(), err
		}
	}

	return effectiveFileTransferPrefsLocked(), nil
}

// HandleFileLimits serves GET and POST /gateway/file-limits.
func (p *Proxy) HandleFileLimits(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, GetActiveFileTransferPrefs())
	case http.MethodPost:
		var patch FileTransferPrefsPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		resp, err := p.ApplyFileTransferPrefsPatch(patch)
		if err != nil {
			writeJSONError(w, "failed to save file limits: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONOK(w, resp)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
