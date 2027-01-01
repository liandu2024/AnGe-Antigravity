package auth

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	UsersStoreFilename   = "users.json"
	UsersSchemaVersion   = 2
	BuiltInAdminUserID   = "usr_admin"
	BuiltInAdminUsername = "admin"

	UserPasswordKDF      = "pbkdf2-sha256-120k"
	UserMinPasswordRunes = 8
	MaxPendingOIDCUsers  = 50

	oidcSecretSealAAD = "oidc:client_secret"
)

var (
	ErrAlreadyInitialized           = errors.New("admin account already initialized")
	ErrNotInitialized               = errors.New("admin account not initialized")
	ErrInvalidCredentials           = errors.New("invalid username or password")
	ErrUserDisabled                 = errors.New("user account is disabled")
	ErrUserNotFound                 = errors.New("user not found")
	ErrUserAlreadyExists            = errors.New("username or email already exists")
	ErrInvalidUsername              = errors.New("invalid username")
	ErrWeakPassword                 = errors.New("password must be at least 8 characters")
	ErrPasswordMismatch             = errors.New("passwords do not match")
	ErrCannotModifyBuiltInAdmin     = errors.New("cannot disable, demote, or delete built-in admin account")
	ErrOIDCPendingCapReached        = errors.New("too many pending OIDC accounts awaiting administrator approval")
	ErrOIDCAlreadyBound             = errors.New("this OIDC identity is already linked to another account")
	ErrPasswordRequiredBeforeUnbind = errors.New("set a local password before unlinking OIDC")
	ErrUsersConcurrentConflict      = errors.New("users store changed concurrently on disk")
)

// OIDCConflictError indicates an external OIDC login collided with an existing local user.
type OIDCConflictError struct {
	Field string // "username" | "email"
	Value string
}

func (e *OIDCConflictError) Error() string {
	if e == nil {
		return "oidc account conflict"
	}
	return fmt.Sprintf("oidc login conflict on %s", e.Field)
}

var validUsernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)

// OIDCBinding links a local UserRecord to a single (issuer, sub) pair from the configured OIDC IdP.
type OIDCBinding struct {
	Issuer   string    `json:"issuer"`
	Sub      string    `json:"sub"`
	Email    string    `json:"email,omitempty"`
	LinkedAt time.Time `json:"linked_at"`
}

// OIDCConfig holds the single configured standard OIDC provider settings.
type OIDCConfig struct {
	Enabled               bool      `json:"enabled"`
	DisplayName           string    `json:"display_name,omitempty"`
	IssuerURL             string    `json:"issuer_url,omitempty"`
	ClientID              string    `json:"client_id,omitempty"`
	ClientSecretSealed    string    `json:"client_secret_sealed,omitempty"`
	ClientSecretMask      string    `json:"client_secret_mask,omitempty"`
	Scopes                []string  `json:"scopes,omitempty"`
	AllowPrivateDiscovery bool      `json:"allow_private_discovery,omitempty"`
	UpdatedAt             time.Time `json:"updated_at,omitempty"`
}

// OIDCConfigView is the redacted API projection of OIDCConfig (never includes sealed or plaintext secret).
type OIDCConfigView struct {
	Enabled               bool      `json:"enabled"`
	DisplayName           string    `json:"display_name"`
	IssuerURL             string    `json:"issuer_url"`
	ClientID              string    `json:"client_id"`
	HasClientSecret       bool      `json:"has_client_secret"`
	ClientSecretMask      string    `json:"client_secret_mask,omitempty"`
	Scopes                []string  `json:"scopes"`
	AllowPrivateDiscovery bool      `json:"allow_private_discovery"`
	UpdatedAt             time.Time `json:"updated_at,omitempty"`
}

// UserRecord represents a persisted local or OIDC-linked account.
type UserRecord struct {
	ID              string          `json:"id"`
	Username        string          `json:"username"`
	DisplayName     string          `json:"display_name,omitempty"`
	Email           string          `json:"email,omitempty"`
	Role            string          `json:"role"` // "admin" | "user"
	Enabled         bool            `json:"enabled"`
	PasswordKDF     string          `json:"password_kdf,omitempty"`
	PasswordSalt    string          `json:"password_salt,omitempty"`
	PasswordHash    string          `json:"password_hash,omitempty"`
	PasswordVersion int             `json:"password_version,omitempty"`
	OIDCBinding     *OIDCBinding    `json:"oidc_binding,omitempty"`
	Permissions     UserPermissions `json:"permissions"`
	ACLVersion      uint64          `json:"acl_version"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
	LastLoginAt     *time.Time      `json:"last_login_at,omitempty"`
}

// HasPassword reports whether the user has a local password configured.
func (u UserRecord) HasPassword() bool {
	return strings.TrimSpace(u.PasswordHash) != "" && strings.TrimSpace(u.PasswordSalt) != ""
}

// AuthSource returns "local", "oidc", or "both".
func (u UserRecord) AuthSource() string {
	hasPwd := u.HasPassword()
	hasOIDC := u.OIDCBinding != nil && strings.TrimSpace(u.OIDCBinding.Sub) != ""
	switch {
	case hasPwd && hasOIDC:
		return "both"
	case hasOIDC:
		return "oidc"
	default:
		return "local"
	}
}

// UserPublicView is the secret-free projection of a UserRecord for admin/self APIs.
type UserPublicView struct {
	ID           string          `json:"id"`
	Username     string          `json:"username"`
	DisplayName  string          `json:"display_name"`
	Email        string          `json:"email,omitempty"`
	Role         string          `json:"role"`
	Enabled      bool            `json:"enabled"`
	AuthSource   string          `json:"auth_source"`
	HasPassword  bool            `json:"has_password"`
	OIDCBound    bool            `json:"oidc_bound"`
	OIDCEmail    string          `json:"oidc_email,omitempty"`
	OIDCIssuer   string          `json:"oidc_issuer,omitempty"`
	Permissions  UserPermissions `json:"permissions"`
	HasAnyAccess bool            `json:"has_any_access"`
	ACLVersion   uint64          `json:"acl_version"`
	SessionCount int             `json:"session_count,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	LastLoginAt  *time.Time      `json:"last_login_at,omitempty"`
}

// ToPublicView converts a UserRecord into a safe API view.
func (u UserRecord) ToPublicView(sessionCount int) UserPublicView {
	perms := u.Permissions
	if u.Role == RoleAdmin {
		perms = FullAdminPermissions()
	} else {
		perms = NormalizePermissions(perms)
	}
	hasAccess := u.Role == RoleAdmin || perms.Platforms.Antigravity || perms.Platforms.ChatGPT
	dn := strings.TrimSpace(u.DisplayName)
	if dn == "" {
		dn = u.Username
	}
	v := UserPublicView{
		ID:           u.ID,
		Username:     u.Username,
		DisplayName:  dn,
		Email:        u.Email,
		Role:         u.Role,
		Enabled:      u.Enabled,
		AuthSource:   u.AuthSource(),
		HasPassword:  u.HasPassword(),
		OIDCBound:    u.OIDCBinding != nil && u.OIDCBinding.Sub != "",
		Permissions:  perms,
		HasAnyAccess: hasAccess,
		ACLVersion:   u.ACLVersion,
		SessionCount: sessionCount,
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
		LastLoginAt:  u.LastLoginAt,
	}
	if u.OIDCBinding != nil {
		v.OIDCEmail = u.OIDCBinding.Email
		v.OIDCIssuer = u.OIDCBinding.Issuer
	}
	return v
}

// UsersFile is the on-disk schema of `<dataDir>/users.json`.
type UsersFile struct {
	SchemaVersion       int          `json:"schema_version"`
	AllowedProjectRoots []string     `json:"allowed_project_roots,omitempty"`
	OIDC                OIDCConfig   `json:"oidc"`
	Users               []UserRecord `json:"users"`
}

// CreateUserInput defines payload for creating a new local user.
type CreateUserInput struct {
	Username    string          `json:"username"`
	DisplayName string          `json:"display_name"`
	Email       string          `json:"email"`
	Password    string          `json:"password"`
	Enabled     *bool           `json:"enabled,omitempty"`
	Permissions UserPermissions `json:"permissions"`
}

// UpdateUserInput defines partial updates to an existing user.
type UpdateUserInput struct {
	DisplayName *string          `json:"display_name,omitempty"`
	Email       *string          `json:"email,omitempty"`
	Enabled     *bool            `json:"enabled,omitempty"`
	Permissions *UserPermissions `json:"permissions,omitempty"`
}

// UpdateOIDCInput defines updates to the single OIDC provider config.
type UpdateOIDCInput struct {
	Enabled               *bool     `json:"enabled,omitempty"`
	DisplayName           *string   `json:"display_name,omitempty"`
	IssuerURL             *string   `json:"issuer_url,omitempty"`
	ClientID              *string   `json:"client_id,omitempty"`
	ClientSecret          *string   `json:"client_secret,omitempty"` // empty preserves existing secret unless ClearClientSecret is true
	ClearClientSecret     bool      `json:"clear_client_secret,omitempty"`
	Scopes                *[]string `json:"scopes,omitempty"`
	AllowPrivateDiscovery *bool     `json:"allow_private_discovery,omitempty"`
}

// UsersStore manages persisted users, RBAC rules, allowed project roots, and single OIDC configuration.
type UsersStore struct {
	mu        sync.RWMutex
	dataDir   string
	filePath  string
	sealer    *SecretSealer
	data      UsersFile
	savedHash [32]byte
}

// NewUsersStore loads `<dataDir>/users.json`, migrating a legacy `admin_console.json` password if present.
func NewUsersStore(dataDir string) (*UsersStore, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	dir := ResolvePath(dataDir)
	st := &UsersStore{
		dataDir:  dir,
		filePath: filepath.Join(dir, UsersStoreFilename),
		sealer:   NewSecretSealer(dir),
		data: UsersFile{
			SchemaVersion: UsersSchemaVersion,
			OIDC: OIDCConfig{
				DisplayName: "SSO 单点登录",
				Scopes:      []string{"openid", "profile", "email"},
			},
			Users: []UserRecord{},
		},
	}

	if raw, err := os.ReadFile(st.filePath); err == nil {
		if err := st.loadUsersLocked(raw); err != nil {
			return nil, err
		}
		_ = os.Chmod(st.filePath, 0600)
		return st, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", st.filePath, err)
	}

	// Idempotent migration from v1.9.x admin_console.json if it already had an initialized admin password.
	if migrated, mErr := st.migrateLegacyAdminConsoleLocked(); mErr != nil {
		return nil, fmt.Errorf("migrate %s to %s: %w", AdminConsoleConfigFilename, st.filePath, mErr)
	} else if migrated {
		slog.Info("✅ [UsersStore] Migrated legacy admin_console.json password to built-in admin account")
	}

	return st, nil
}

func validStoredPassword(saltHex, hashHex string) bool {
	salt, saltErr := hex.DecodeString(strings.TrimSpace(saltHex))
	hash, hashErr := hex.DecodeString(strings.TrimSpace(hashHex))
	return saltErr == nil && len(salt) > 0 && hashErr == nil && len(hash) == adminPBKDF2KeyLen
}

// loadUsersLocked validates the complete snapshot before replacing any live data.
func (s *UsersStore) loadUsersLocked(raw []byte) error {
	var loaded UsersFile
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return fmt.Errorf("parse %s: %w", s.filePath, err)
	}
	// An empty array can be written by an offline command before first setup.
	// An absent or null array, on the other hand, is not a user store.
	if loaded.Users == nil {
		return fmt.Errorf("parse %s: missing users array", s.filePath)
	}
	if loaded.SchemaVersion == 0 {
		loaded.SchemaVersion = UsersSchemaVersion
	}
	loaded.AllowedProjectRoots = NormalizeAllowedProjectRoots(loaded.AllowedProjectRoots)
	if len(loaded.OIDC.Scopes) == 0 {
		loaded.OIDC.Scopes = []string{"openid", "profile", "email"}
	}
	hasAdmin := false
	for i := range loaded.Users {
		user := &loaded.Users[i]
		if user.Role == RoleAdmin {
			if user.ID != BuiltInAdminUserID || user.Username != BuiltInAdminUsername ||
				!user.Enabled || !validStoredPassword(user.PasswordSalt, user.PasswordHash) {
				return fmt.Errorf("parse %s: invalid built-in administrator record", s.filePath)
			}
			hasAdmin = true
			user.Permissions = FullAdminPermissions()
		} else {
			user.Permissions = NormalizePermissions(user.Permissions)
		}
		if user.ACLVersion == 0 {
			user.ACLVersion = 1
		}
	}
	if len(loaded.Users) > 0 && !hasAdmin {
		return fmt.Errorf("parse %s: missing built-in administrator", s.filePath)
	}
	s.data = loaded
	s.savedHash = sha256.Sum256(raw)
	return nil
}

// A retry after a failed users.json write can reuse its exact backup. Never
// overwrite a different backup or proceed with an incomplete one.
func backupLegacyAdminConsole(path string, raw []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		existing, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(existing, raw) {
			return fmt.Errorf("existing backup %s differs from %s", path, AdminConsoleConfigFilename)
		}
		return os.Chmod(path, 0600)
	}
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

func (s *UsersStore) migrateLegacyAdminConsoleLocked() (bool, error) {
	legacyPath := filepath.Join(s.dataDir, AdminConsoleConfigFilename)
	raw, err := os.ReadFile(legacyPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	var legacy *AdminConsoleConfig
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return false, err
	}
	if legacy == nil {
		return false, errors.New("expected a legacy configuration object")
	}
	if strings.TrimSpace(legacy.PasswordHash) == "" && strings.TrimSpace(legacy.PasswordSalt) == "" && legacy.PasswordVersion == 0 {
		return false, nil
	}
	if !validStoredPassword(legacy.PasswordSalt, legacy.PasswordHash) {
		return false, errors.New("invalid legacy administrator password record")
	}

	// Keep a 0600 backup copy for rollback safety.
	backupPath := legacyPath + ".v1.bak"
	if err := backupLegacyAdminConsole(backupPath, raw); err != nil {
		return false, fmt.Errorf("back up %s: %w", legacyPath, err)
	}

	now := time.Now()
	pwdVer := legacy.PasswordVersion
	if pwdVer <= 0 {
		pwdVer = 1
	}
	createdAt := legacy.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	admin := UserRecord{
		ID:              BuiltInAdminUserID,
		Username:        BuiltInAdminUsername,
		DisplayName:     "Administrator",
		Role:            RoleAdmin,
		Enabled:         true,
		PasswordKDF:     UserPasswordKDF,
		PasswordSalt:    strings.TrimSpace(legacy.PasswordSalt),
		PasswordHash:    strings.TrimSpace(legacy.PasswordHash),
		PasswordVersion: pwdVer,
		Permissions:     FullAdminPermissions(),
		ACLVersion:      1,
		CreatedAt:       createdAt,
		UpdatedAt:       now,
	}
	s.data.Users = []UserRecord{admin}
	if err := s.saveLocked(); err != nil {
		s.data.Users = []UserRecord{}
		return false, err
	}
	return true, nil
}

// ReloadFromDisk reloads users.json from disk (used when an offline tool updated the file).
func (s *UsersStore) ReloadFromDisk() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	return s.loadUsersLocked(raw)
}

func (s *UsersStore) saveLocked() error {
	if existing, err := os.ReadFile(s.filePath); err == nil {
		if sha256.Sum256(existing) != s.savedHash {
			return ErrUsersConcurrentConflict
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	} else if s.savedHash != ([32]byte{}) {
		return ErrUsersConcurrentConflict
	}

	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	s.data.SchemaVersion = UsersSchemaVersion
	encoded, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')

	tmp, err := os.CreateTemp(dir, ".users-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	s.savedHash = sha256.Sum256(encoded)
	return nil
}

func hashUserPassword(password string) (saltHex, hashHex string, err error) {
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, adminPBKDF2Iterations, adminPBKDF2KeyLen)
	if err != nil {
		return "", "", err
	}
	return hex.EncodeToString(salt), hex.EncodeToString(dk), nil
}

func verifyUserPasswordHash(password, saltHex, hashHex string) bool {
	salt, err1 := hex.DecodeString(strings.TrimSpace(saltHex))
	want, err2 := hex.DecodeString(strings.TrimSpace(hashHex))
	if err1 != nil || err2 != nil || len(salt) == 0 || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, adminPBKDF2Iterations, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

func generateUserID() (string, error) {
	buf := make([]byte, 10)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return "usr_" + hex.EncodeToString(buf), nil
}

// NormalizeUsername trims and lowercases a username.
func NormalizeUsername(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func normalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// IsInitialized reports whether the built-in admin account has been initialized.
func (s *UsersStore) IsInitialized() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.data.Users {
		if u.Role == RoleAdmin && u.HasPassword() {
			return true
		}
	}
	return false
}

// InitAdmin initializes the built-in `admin` superuser once on first setup.
// Concurrent or repeated calls fail atomically with ErrAlreadyInitialized.
func (s *UsersStore) InitAdmin(password, confirmPassword string) (*UserRecord, error) {
	if utf8.RuneCountInString(password) < UserMinPasswordRunes {
		return nil, ErrWeakPassword
	}
	if password != confirmPassword {
		return nil, ErrPasswordMismatch
	}
	saltHex, hashHex, err := hashUserPassword(password)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.data.Users {
		if u.Role == RoleAdmin && u.HasPassword() {
			return nil, ErrAlreadyInitialized
		}
	}

	prev := cloneUsersFile(s.data)
	now := time.Now()
	admin := UserRecord{
		ID:              BuiltInAdminUserID,
		Username:        BuiltInAdminUsername,
		DisplayName:     "Administrator",
		Role:            RoleAdmin,
		Enabled:         true,
		PasswordKDF:     UserPasswordKDF,
		PasswordSalt:    saltHex,
		PasswordHash:    hashHex,
		PasswordVersion: 1,
		Permissions:     FullAdminPermissions(),
		ACLVersion:      1,
		CreatedAt:       now,
		UpdatedAt:       now,
		LastLoginAt:     &now,
	}
	s.data.Users = append([]UserRecord{admin}, s.data.Users...)
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := admin
	return &cp, nil
}

// AuthenticatePassword verifies username + password and returns the active UserRecord.
func (s *UsersStore) AuthenticatePassword(username, password string) (*UserRecord, error) {
	uname := NormalizeUsername(username)
	if uname == "" || password == "" {
		return nil, ErrInvalidCredentials
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.Users) == 0 {
		return nil, ErrNotInitialized
	}
	idx := -1
	for i := range s.data.Users {
		if s.data.Users[i].Username == uname {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrInvalidCredentials
	}
	u := s.data.Users[idx]
	if !u.HasPassword() || !verifyUserPasswordHash(password, u.PasswordSalt, u.PasswordHash) {
		return nil, ErrInvalidCredentials
	}
	if !u.Enabled {
		return nil, ErrUserDisabled
	}
	now := time.Now()
	prev := cloneUsersFile(s.data)
	s.data.Users[idx].LastLoginAt = &now
	if err := s.saveLocked(); err != nil {
		// Non-fatal if last_login_at write hit a transient conflict; still return authenticated user.
		s.data = prev
	}
	cp := s.data.Users[idx]
	return &cp, nil
}

// GetUserByID returns a copy of the user record by ID.
func (s *UsersStore) GetUserByID(id string) (*UserRecord, bool) {
	if s == nil || strings.TrimSpace(id) == "" {
		return nil, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.data.Users {
		if u.ID == id {
			cp := cloneUserRecord(u)
			return &cp, true
		}
	}
	return nil, false
}

// GetUserByUsername returns a copy of the user record by username.
func (s *UsersStore) GetUserByUsername(username string) (*UserRecord, bool) {
	uname := NormalizeUsername(username)
	if s == nil || uname == "" {
		return nil, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.data.Users {
		if u.Username == uname {
			cp := cloneUserRecord(u)
			return &cp, true
		}
	}
	return nil, false
}

// ListUsers returns redacted projections of all users enriched with session counts.
func (s *UsersStore) ListUsers(sessionCounts map[string]int) []UserPublicView {
	if s == nil {
		return []UserPublicView{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]UserPublicView, 0, len(s.data.Users))
	for _, u := range s.data.Users {
		cnt := 0
		if sessionCounts != nil {
			cnt = sessionCounts[u.ID]
		}
		out = append(out, u.ToPublicView(cnt))
	}
	return out
}

// CreateUser creates a new regular user with explicit permissions.
func (s *UsersStore) CreateUser(req CreateUserInput) (*UserRecord, error) {
	uname := NormalizeUsername(req.Username)
	if !validUsernameRe.MatchString(uname) || uname == BuiltInAdminUsername {
		return nil, ErrInvalidUsername
	}
	if utf8.RuneCountInString(req.Password) < UserMinPasswordRunes {
		return nil, ErrWeakPassword
	}
	email := normalizeEmail(req.Email)
	saltHex, hashHex, err := hashUserPassword(req.Password)
	if err != nil {
		return nil, err
	}
	uid, err := generateUserID()
	if err != nil {
		return nil, err
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	dn := strings.TrimSpace(req.DisplayName)
	if dn == "" {
		dn = uname
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.data.Users {
		if u.Username == uname {
			return nil, ErrUserAlreadyExists
		}
		if email != "" && strings.EqualFold(u.Email, email) {
			return nil, ErrUserAlreadyExists
		}
	}
	prev := cloneUsersFile(s.data)
	now := time.Now()
	rec := UserRecord{
		ID:              uid,
		Username:        uname,
		DisplayName:     dn,
		Email:           email,
		Role:            RoleUser,
		Enabled:         enabled,
		PasswordKDF:     UserPasswordKDF,
		PasswordSalt:    saltHex,
		PasswordHash:    hashHex,
		PasswordVersion: 1,
		Permissions:     NormalizePermissions(req.Permissions),
		ACLVersion:      1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	s.data.Users = append(s.data.Users, rec)
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := cloneUserRecord(rec)
	return &cp, nil
}

// applyUserProfileFields validates and applies display_name and email edits shared by
// UpdateUser (admin) and UpdateOwnProfile (self-service).
func (s *UsersStore) applyUserProfileFieldsLocked(idx int, cur *UserRecord, displayName, email *string) error {
	if displayName != nil {
		dn := strings.TrimSpace(*displayName)
		if dn == "" {
			dn = cur.Username
		}
		cur.DisplayName = dn
	}
	if email != nil {
		em := normalizeEmail(*email)
		if em != "" {
			for j, other := range s.data.Users {
				if j != idx && strings.EqualFold(other.Email, em) {
					return ErrUserAlreadyExists
				}
			}
		}
		cur.Email = em
	}
	return nil
}

// UpdateOwnProfile updates only the authenticated user's own display_name and email.
func (s *UsersStore) UpdateOwnProfile(id string, displayName, email *string) (*UserRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.data.Users {
		if s.data.Users[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrUserNotFound
	}
	if !s.data.Users[idx].Enabled {
		return nil, ErrUserDisabled
	}

	prev := cloneUsersFile(s.data)
	cur := s.data.Users[idx]
	if err := s.applyUserProfileFieldsLocked(idx, &cur, displayName, email); err != nil {
		return nil, err
	}
	cur.UpdatedAt = time.Now()
	s.data.Users[idx] = cur

	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := cloneUserRecord(cur)
	return &cp, nil
}

// UpdateUser applies profile, enabled, and RBAC permission updates.
// Returns (updatedUser, aclChanged, disabledNow, error).
func (s *UsersStore) UpdateUser(id string, req UpdateUserInput) (*UserRecord, bool, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i := range s.data.Users {
		if s.data.Users[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, false, false, ErrUserNotFound
	}

	cur := s.data.Users[idx]
	isBuiltInAdmin := cur.ID == BuiltInAdminUserID || cur.Role == RoleAdmin
	if isBuiltInAdmin && req.Enabled != nil && !*req.Enabled {
		return nil, false, false, ErrCannotModifyBuiltInAdmin
	}

	prev := cloneUsersFile(s.data)
	aclChanged := false
	disabledNow := false

	if err := s.applyUserProfileFieldsLocked(idx, &cur, req.DisplayName, req.Email); err != nil {
		return nil, false, false, err
	}
	if req.Enabled != nil && !isBuiltInAdmin {
		if cur.Enabled && !*req.Enabled {
			disabledNow = true
			aclChanged = true
		} else if cur.Enabled != *req.Enabled {
			aclChanged = true
		}
		cur.Enabled = *req.Enabled
	}
	if req.Permissions != nil && !isBuiltInAdmin {
		nextPerms := NormalizePermissions(*req.Permissions)
		cur.Permissions = nextPerms
		aclChanged = true
	}
	if aclChanged {
		cur.ACLVersion++
	}
	cur.UpdatedAt = time.Now()
	s.data.Users[idx] = cur

	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, false, false, err
	}
	cp := cloneUserRecord(cur)
	return &cp, aclChanged, disabledNow, nil
}

// DeleteUser permanently deletes a non-admin user.
func (s *UsersStore) DeleteUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.data.Users {
		if s.data.Users[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrUserNotFound
	}
	if s.data.Users[idx].ID == BuiltInAdminUserID || s.data.Users[idx].Role == RoleAdmin {
		return ErrCannotModifyBuiltInAdmin
	}
	prev := cloneUsersFile(s.data)
	s.data.Users = append(s.data.Users[:idx], s.data.Users[idx+1:]...)
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return err
	}
	return nil
}

// ResetUserPassword replaces a user's password (by ID or username) and bumps password_version.
func (s *UsersStore) ResetUserPassword(idOrUsername, newPassword string) (*UserRecord, error) {
	return s.resetUserPassword(strings.TrimSpace(idOrUsername), NormalizeUsername(idOrUsername), newPassword)
}

// ResetUserPasswordByID targets the selected record even when another user has
// chosen the same string as their username.
func (s *UsersStore) ResetUserPasswordByID(id, newPassword string) (*UserRecord, error) {
	return s.resetUserPassword(strings.TrimSpace(id), "", newPassword)
}

func (s *UsersStore) resetUserPassword(id, username, newPassword string) (*UserRecord, error) {
	if utf8.RuneCountInString(newPassword) < UserMinPasswordRunes {
		return nil, ErrWeakPassword
	}
	saltHex, hashHex, err := hashUserPassword(newPassword)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.data.Users {
		if (id != "" && s.data.Users[i].ID == id) || (username != "" && s.data.Users[i].Username == username) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrUserNotFound
	}
	prev := cloneUsersFile(s.data)
	s.data.Users[idx].PasswordKDF = UserPasswordKDF
	s.data.Users[idx].PasswordSalt = saltHex
	s.data.Users[idx].PasswordHash = hashHex
	s.data.Users[idx].PasswordVersion++
	s.data.Users[idx].UpdatedAt = time.Now()
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := cloneUserRecord(s.data.Users[idx])
	return &cp, nil
}

// ChangeOwnPassword updates a user's password after verifying currentPassword (OIDC-only users without
// a local password may set their initial local password with empty currentPassword).
func (s *UsersStore) ChangeOwnPassword(userID, currentPassword, newPassword, confirmPassword string) (*UserRecord, error) {
	if utf8.RuneCountInString(newPassword) < UserMinPasswordRunes {
		return nil, ErrWeakPassword
	}
	if newPassword != confirmPassword {
		return nil, ErrPasswordMismatch
	}
	saltHex, hashHex, err := hashUserPassword(newPassword)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.data.Users {
		if s.data.Users[i].ID == userID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrUserNotFound
	}
	u := s.data.Users[idx]
	if u.HasPassword() && !verifyUserPasswordHash(currentPassword, u.PasswordSalt, u.PasswordHash) {
		return nil, ErrInvalidCredentials
	}
	prev := cloneUsersFile(s.data)
	s.data.Users[idx].PasswordKDF = UserPasswordKDF
	s.data.Users[idx].PasswordSalt = saltHex
	s.data.Users[idx].PasswordHash = hashHex
	s.data.Users[idx].PasswordVersion++
	s.data.Users[idx].UpdatedAt = time.Now()
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := cloneUserRecord(s.data.Users[idx])
	return &cp, nil
}

// AllowedProjectRoots returns the canonical admin-configured workspace creation roots.
func (s *UsersStore) AllowedProjectRoots() []string {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, len(s.data.AllowedProjectRoots))
	copy(out, s.data.AllowedProjectRoots)
	return out
}

// SetAllowedProjectRoots updates the admin-configured workspace creation roots.
func (s *UsersStore) SetAllowedProjectRoots(roots []string) ([]string, error) {
	norm := NormalizeAllowedProjectRoots(roots)
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := cloneUsersFile(s.data)
	s.data.AllowedProjectRoots = norm
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	out := make([]string, len(norm))
	copy(out, norm)
	return out, nil
}

// AppendUserProjectKey grants a newly created project key to a selected-mode user atomically.
func (s *UsersStore) AppendUserProjectKey(userID, canonicalKey string) (*UserRecord, error) {
	nk := NormalizeProjectKey(canonicalKey)
	if nk == "" {
		return nil, errors.New("invalid project key")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.data.Users {
		if s.data.Users[i].ID == userID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrUserNotFound
	}
	u := s.data.Users[idx]
	if u.Role == RoleAdmin || u.Permissions.ProjectMode != ProjectModeSelected {
		cp := cloneUserRecord(u)
		return &cp, nil
	}
	prev := cloneUsersFile(s.data)
	nextKeys := NormalizeProjectKeys(append(append([]string{}, u.Permissions.ProjectKeys...), nk))
	s.data.Users[idx].Permissions.ProjectKeys = nextKeys
	s.data.Users[idx].ACLVersion++
	s.data.Users[idx].UpdatedAt = time.Now()
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := cloneUserRecord(s.data.Users[idx])
	return &cp, nil
}

// OIDCConfigView returns the redacted OIDC configuration safe for API responses.
func (s *UsersStore) OIDCConfigView() OIDCConfigView {
	if s == nil {
		return OIDCConfigView{Scopes: []string{"openid", "profile", "email"}}
	}
	s.mu.RLock()
	cfg := s.data.OIDC
	s.mu.RUnlock()
	return oidcConfigToView(cfg)
}

func oidcConfigToView(cfg OIDCConfig) OIDCConfigView {
	dn := strings.TrimSpace(cfg.DisplayName)
	if dn == "" {
		dn = "SSO 单点登录"
	}
	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{"openid", "profile", "email"}
	}
	scCopy := make([]string, len(scopes))
	copy(scCopy, scopes)
	return OIDCConfigView{
		Enabled:               cfg.Enabled,
		DisplayName:           dn,
		IssuerURL:             cfg.IssuerURL,
		ClientID:              cfg.ClientID,
		HasClientSecret:       strings.TrimSpace(cfg.ClientSecretSealed) != "",
		ClientSecretMask:      cfg.ClientSecretMask,
		Scopes:                scCopy,
		AllowPrivateDiscovery: cfg.AllowPrivateDiscovery,
		UpdatedAt:             cfg.UpdatedAt,
	}
}

// OIDCConfigRuntime returns the persisted OIDC config along with the unsealed client_secret for server-side OAuth flows.
func (s *UsersStore) OIDCConfigRuntime() (OIDCConfig, string, error) {
	if s == nil {
		return OIDCConfig{}, "", errors.New("users store unavailable")
	}
	s.mu.RLock()
	cfg := s.data.OIDC
	s.mu.RUnlock()
	var secret string
	if strings.TrimSpace(cfg.ClientSecretSealed) != "" {
		var err error
		secret, err = s.sealer.Open(oidcSecretSealAAD, cfg.ClientSecretSealed)
		if err != nil {
			return cfg, "", err
		}
	}
	return cfg, secret, nil
}

// RevealOIDCSecret decrypts the sealed OIDC client_secret for admin-session-only reveal.
func (s *UsersStore) RevealOIDCSecret() (string, error) {
	_, secret, err := s.OIDCConfigRuntime()
	return secret, err
}

// SetOIDCConfig validates, seals, and persists the single OIDC provider settings.
// Returns (redactedView, invalidatedBindingsCount, error).
func (s *UsersStore) SetOIDCConfig(req UpdateOIDCInput) (OIDCConfigView, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev := cloneUsersFile(s.data)
	next := s.data.OIDC
	oldIssuer := normalizeIssuerURL(next.IssuerURL)

	if req.Enabled != nil {
		next.Enabled = *req.Enabled
	}
	if req.DisplayName != nil {
		next.DisplayName = strings.TrimSpace(*req.DisplayName)
	}
	if req.IssuerURL != nil {
		iss := normalizeIssuerURL(*req.IssuerURL)
		if iss != "" {
			u, err := url.Parse(iss)
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				return OIDCConfigView{}, 0, errors.New("Issuer URL 必须为有效的 http(s):// 地址")
			}
		}
		next.IssuerURL = iss
	}
	if req.ClientID != nil {
		next.ClientID = strings.TrimSpace(*req.ClientID)
	}
	if req.ClearClientSecret {
		next.ClientSecretSealed = ""
		next.ClientSecretMask = ""
	} else if req.ClientSecret != nil && strings.TrimSpace(*req.ClientSecret) != "" {
		plain := strings.TrimSpace(*req.ClientSecret)
		sealed, err := s.sealer.Seal(oidcSecretSealAAD, plain)
		if err != nil {
			return OIDCConfigView{}, 0, fmt.Errorf("封存 OIDC Client Secret 失败: %w", err)
		}
		next.ClientSecretSealed = sealed
		next.ClientSecretMask = MaskSecret(plain)
	}
	if req.Scopes != nil {
		cleaned := make([]string, 0, len(*req.Scopes))
		seen := make(map[string]bool)
		hasOpenID := false
		for _, sc := range *req.Scopes {
			t := strings.TrimSpace(sc)
			if t == "" || seen[t] {
				continue
			}
			if t == "openid" {
				hasOpenID = true
			}
			seen[t] = true
			cleaned = append(cleaned, t)
		}
		if !hasOpenID {
			cleaned = append([]string{"openid"}, cleaned...)
		}
		next.Scopes = cleaned
	}
	if len(next.Scopes) == 0 {
		next.Scopes = []string{"openid", "profile", "email"}
	}
	if req.AllowPrivateDiscovery != nil {
		next.AllowPrivateDiscovery = *req.AllowPrivateDiscovery
	}
	if next.Enabled {
		if strings.TrimSpace(next.IssuerURL) == "" || strings.TrimSpace(next.ClientID) == "" {
			return OIDCConfigView{}, 0, errors.New("启用 OIDC 时必须填写 Issuer URL 与 Client ID")
		}
	}
	next.UpdatedAt = time.Now()
	s.data.OIDC = next

	// If Issuer URL changed from a previous value, invalidate stale bindings to prevent cross-IdP sub collisions.
	invalidated := 0
	newIssuer := normalizeIssuerURL(next.IssuerURL)
	if oldIssuer != "" && newIssuer != oldIssuer {
		for i := range s.data.Users {
			if s.data.Users[i].OIDCBinding != nil && normalizeIssuerURL(s.data.Users[i].OIDCBinding.Issuer) == oldIssuer {
				s.data.Users[i].OIDCBinding = nil
				s.data.Users[i].UpdatedAt = time.Now()
				invalidated++
			}
		}
	}

	if err := s.saveLocked(); err != nil {
		s.data = prev
		return OIDCConfigView{}, 0, err
	}
	return oidcConfigToView(next), invalidated, nil
}

// DisableOIDC disables OIDC login immediately (used by CLI emergency recovery).
func (s *UsersStore) DisableOIDC() error {
	f := false
	_, _, err := s.SetOIDCConfig(UpdateOIDCInput{Enabled: &f})
	return err
}

func normalizeIssuerURL(raw string) string {
	// The issuer is an identifier. Discovery and ID tokens must match it exactly,
	// including a trailing slash. go-oidc constructs the discovery URL itself.
	return strings.TrimSpace(raw)
}

func verifiedOIDCEmail(email string, verified bool) string {
	if !verified {
		return ""
	}
	return normalizeEmail(email)
}

func sanitizeOIDCUsernameCandidate(preferred, email, issuer, sub string) string {
	tryClean := func(raw string) string {
		s := strings.ToLower(strings.TrimSpace(raw))
		if idx := strings.Index(s, "@"); idx > 0 {
			s = s[:idx]
		}
		var b strings.Builder
		for _, r := range s {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
				b.WriteRune(r)
			}
		}
		out := strings.Trim(b.String(), "._-")
		if len(out) > 64 {
			out = out[:64]
		}
		if validUsernameRe.MatchString(out) {
			return out
		}
		return ""
	}
	if u := tryClean(preferred); u != "" {
		return u
	}
	if u := tryClean(email); u != "" {
		return u
	}
	sum := sha256.Sum256([]byte(issuer + "|" + sub))
	return "oidc_" + hex.EncodeToString(sum[:6])
}

// FindOrProvisionOIDCUser resolves an external OIDC login strictly by (issuer, sub).
// If unbound:
//   - Rejects with *OIDCConflictError if username or email collides with any existing account (NO silent merge).
//   - Enforces MaxPendingOIDCUsers cap on zero-permission auto-provisioned accounts.
//   - Otherwise auto-creates a new enabled regular user with ZeroPermissions() and returns (user, created=true, nil).
func (s *UsersStore) FindOrProvisionOIDCUser(issuer, sub, preferredUsername, displayName, email string, emailVerified bool) (*UserRecord, bool, error) {
	normIss := normalizeIssuerURL(issuer)
	cleanSub := strings.TrimSpace(sub)
	if normIss == "" || cleanSub == "" {
		return nil, false, errors.New("missing oidc issuer or subject")
	}
	// An unverified claim must not reserve an email or produce a conflicting username.
	normEmail := verifiedOIDCEmail(email, emailVerified)

	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. Exact match on (issuer, sub)
	for i := range s.data.Users {
		u := &s.data.Users[i]
		if u.OIDCBinding != nil && normalizeIssuerURL(u.OIDCBinding.Issuer) == normIss && u.OIDCBinding.Sub == cleanSub {
			if !u.Enabled {
				return nil, false, ErrUserDisabled
			}
			now := time.Now()
			prev := cloneUsersFile(s.data)
			u.LastLoginAt = &now
			if normEmail != "" && u.OIDCBinding.Email != normEmail {
				u.OIDCBinding.Email = normEmail
			}
			if err := s.saveLocked(); err != nil {
				s.data = prev
			}
			cp := cloneUserRecord(*u)
			return &cp, false, nil
		}
	}

	// 2. Duplicate username or email conflict detection (never silently merge!)
	candUser := sanitizeOIDCUsernameCandidate(preferredUsername, normEmail, normIss, cleanSub)
	for _, u := range s.data.Users {
		if u.Username == candUser {
			return nil, false, &OIDCConflictError{Field: "username", Value: candUser}
		}
		if normEmail != "" && u.Email != "" && strings.EqualFold(u.Email, normEmail) {
			return nil, false, &OIDCConflictError{Field: "email", Value: normEmail}
		}
	}

	// 3. Enforce cap on pending zero-permission OIDC users to prevent open-IdP storage DoS.
	pendingCount := 0
	for _, u := range s.data.Users {
		if u.Role == RoleUser && u.OIDCBinding != nil && !u.Permissions.Platforms.Antigravity && !u.Permissions.Platforms.ChatGPT {
			pendingCount++
		}
	}
	if pendingCount >= MaxPendingOIDCUsers {
		return nil, false, ErrOIDCPendingCapReached
	}

	// 4. Auto-create new user with strictly zero permissions.
	uid, err := generateUserID()
	if err != nil {
		return nil, false, err
	}
	dn := strings.TrimSpace(displayName)
	if dn == "" {
		dn = candUser
	}
	now := time.Now()
	rec := UserRecord{
		ID:          uid,
		Username:    candUser,
		DisplayName: dn,
		Email:       normEmail,
		Role:        RoleUser,
		Enabled:     true,
		OIDCBinding: &OIDCBinding{
			Issuer:   normIss,
			Sub:      cleanSub,
			Email:    normEmail,
			LinkedAt: now,
		},
		Permissions: ZeroPermissions(),
		ACLVersion:  1,
		CreatedAt:   now,
		UpdatedAt:   now,
		LastLoginAt: &now,
	}

	prev := cloneUsersFile(s.data)
	s.data.Users = append(s.data.Users, rec)
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, false, err
	}
	cp := cloneUserRecord(rec)
	return &cp, true, nil
}

// BindOIDCToUser explicitly links a verified (issuer, sub) identity to an existing authenticated user.
func (s *UsersStore) BindOIDCToUser(userID, issuer, sub, email string) (*UserRecord, error) {
	normIss := normalizeIssuerURL(issuer)
	cleanSub := strings.TrimSpace(sub)
	if normIss == "" || cleanSub == "" {
		return nil, errors.New("missing oidc issuer or subject")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	targetIdx := -1
	for i, u := range s.data.Users {
		if u.OIDCBinding != nil && normalizeIssuerURL(u.OIDCBinding.Issuer) == normIss && u.OIDCBinding.Sub == cleanSub {
			if u.ID != userID {
				return nil, ErrOIDCAlreadyBound
			}
		}
		if u.ID == userID {
			targetIdx = i
		}
	}
	if targetIdx < 0 {
		return nil, ErrUserNotFound
	}
	prev := cloneUsersFile(s.data)
	now := time.Now()
	s.data.Users[targetIdx].OIDCBinding = &OIDCBinding{
		Issuer:   normIss,
		Sub:      cleanSub,
		Email:    normalizeEmail(email),
		LinkedAt: now,
	}
	s.data.Users[targetIdx].UpdatedAt = now
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := cloneUserRecord(s.data.Users[targetIdx])
	return &cp, nil
}

// UnbindOIDC removes an OIDC link from userID. If selfService is true, requires a local password to exist.
func (s *UsersStore) UnbindOIDC(userID string, selfService bool) (*UserRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.data.Users {
		if s.data.Users[i].ID == userID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, ErrUserNotFound
	}
	if selfService && !s.data.Users[idx].HasPassword() {
		return nil, ErrPasswordRequiredBeforeUnbind
	}
	prev := cloneUsersFile(s.data)
	s.data.Users[idx].OIDCBinding = nil
	s.data.Users[idx].UpdatedAt = time.Now()
	if err := s.saveLocked(); err != nil {
		s.data = prev
		return nil, err
	}
	cp := cloneUserRecord(s.data.Users[idx])
	return &cp, nil
}

func cloneUserRecord(src UserRecord) UserRecord {
	dst := src
	if src.OIDCBinding != nil {
		b := *src.OIDCBinding
		dst.OIDCBinding = &b
	}
	if len(src.Permissions.ProjectKeys) > 0 {
		dst.Permissions.ProjectKeys = append([]string{}, src.Permissions.ProjectKeys...)
	}
	if src.LastLoginAt != nil {
		t := *src.LastLoginAt
		dst.LastLoginAt = &t
	}
	return dst
}

func cloneUsersFile(src UsersFile) UsersFile {
	dst := src
	if len(src.AllowedProjectRoots) > 0 {
		dst.AllowedProjectRoots = append([]string{}, src.AllowedProjectRoots...)
	}
	if len(src.OIDC.Scopes) > 0 {
		dst.OIDC.Scopes = append([]string{}, src.OIDC.Scopes...)
	}
	dst.Users = make([]UserRecord, len(src.Users))
	for i, u := range src.Users {
		dst.Users[i] = cloneUserRecord(u)
	}
	return dst
}
