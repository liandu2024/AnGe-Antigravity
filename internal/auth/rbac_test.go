package auth

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRBACProjectAccessAndPathJail(t *testing.T) {
	root := t.TempDir()
	allowedRepo := filepath.Join(root, "allowed-repo")
	secretRepo := filepath.Join(root, "secret-repo")
	if err := os.MkdirAll(filepath.Join(allowedRepo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(secretRepo, 0o755); err != nil {
		t.Fatal(err)
	}
	// Symlink inside allowedRepo pointing outside to secretRepo.
	escapeLink := filepath.Join(allowedRepo, "escape")
	if err := os.Symlink(secretRepo, escapeLink); err != nil {
		t.Fatal(err)
	}

	key := CanonicalLocalProjectKey(LocalNodeID, allowedRepo)
	user := UserRecord{
		ID:       "usr_bob",
		Username: "bob",
		Role:     RoleUser,
		Enabled:  true,
		Permissions: UserPermissions{
			Platforms:                PlatformPermissions{Antigravity: true, ChatGPT: false},
			ProjectMode:              ProjectModeSelected,
			ProjectKeys:              []string{key},
			CanCreateProject:         true,
			AntigravityMaxPermission: AGPermAuto,
			CodexMaxSandbox:          CodexSandboxWorkspaceWrite,
		},
	}
	p := NewPrincipalFromUser(user, "sess_1")

	if !p.CanAccessPlatform(EngineAntigravity) || p.CanAccessPlatform(EngineChatGPT) {
		t.Fatal("unexpected platform access")
	}
	if p.CanAccessUnassigned() {
		t.Fatal("selected mode must deny projectless/unassigned conversations")
	}
	if !p.CanAccessProject(LocalNodeID, "any-id", allowedRepo, nil) {
		t.Fatal("expected access to allowedRepo")
	}
	if p.CanAccessProject(LocalNodeID, "any-id", secretRepo, nil) {
		t.Fatal("must deny access to secretRepo")
	}
	if !p.CanAccessPath(LocalNodeID, filepath.Join(allowedRepo, "src", "main.go")) {
		t.Fatal("expected access to child path inside allowedRepo")
	}
	if p.CanAccessPath(LocalNodeID, filepath.Join(escapeLink, "secret.env")) {
		t.Fatal("symlink escape outside allowedRepo must be blocked")
	}

	// Selected-mode CanCreateProjectAt jail tests:
	workspacesRoot := filepath.Join(root, "workspaces")
	existingDir := filepath.Join(workspacesRoot, "existing-project")
	if err := os.MkdirAll(existingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existingDir, "README.md"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Valid new subdirectory inside allowed root.
	newDir := filepath.Join(workspacesRoot, "brand-new")
	resolved, err := p.CanCreateProjectAt([]string{workspacesRoot}, newDir, true)
	if err != nil {
		t.Fatalf("expected new dir under allowed root to pass, got %v", err)
	}
	if resolved == "" {
		t.Fatal("expected non-empty resolved path")
	}

	// 2. Existing non-empty directory inside allowed root must be rejected (no arbitrary host attachment).
	if _, err := p.CanCreateProjectAt([]string{workspacesRoot}, existingDir, true); !errors.Is(err, ErrProjectAlreadyExists) {
		t.Fatalf("expected ErrProjectAlreadyExists, got %v", err)
	}

	// 3. Registering the root itself must be rejected.
	if _, err := p.CanCreateProjectAt([]string{workspacesRoot}, workspacesRoot, true); !errors.Is(err, ErrProjectRootJailBlocked) {
		t.Fatalf("expected ErrProjectRootJailBlocked for root itself, got %v", err)
	}

	// 4. Path outside allowed root must be rejected.
	if _, err := p.CanCreateProjectAt([]string{workspacesRoot}, secretRepo, true); !errors.Is(err, ErrProjectRootJailBlocked) {
		t.Fatalf("expected ErrProjectRootJailBlocked outside root, got %v", err)
	}

	// 5. Missing configured roots must fail closed.
	if _, err := p.CanCreateProjectAt(nil, newDir, true); !errors.Is(err, ErrNoAllowedProjectRoots) {
		t.Fatalf("expected ErrNoAllowedProjectRoots, got %v", err)
	}
}

func TestRBACPermissionCeilings(t *testing.T) {
	u := UserRecord{
		ID:   "usr_1",
		Role: RoleUser,
		Permissions: UserPermissions{
			AntigravityMaxPermission: AGPermAuto,
			CodexMaxSandbox:          CodexSandboxWorkspaceWrite,
		},
	}
	p := NewPrincipalFromUser(u, "sess_1")

	if clamped, exceeded := p.ClampAntigravityMode(AGPermTurbo); clamped != AGPermAuto || !exceeded {
		t.Fatalf("expected turbo -> auto (exceeded=true), got %s %v", clamped, exceeded)
	}
	if clamped, exceeded := p.ClampAntigravityMode(AGPermStrict); clamped != AGPermStrict || exceeded {
		t.Fatalf("expected strict -> strict (exceeded=false), got %s %v", clamped, exceeded)
	}
	if !p.AntigravityPresetExceedsCeiling(AGPermTurbo) || p.AntigravityPresetExceedsCeiling(AGPermAuto) {
		t.Fatal("unexpected AntigravityPresetExceedsCeiling result")
	}

	if clamped, exceeded := p.ClampCodexSandbox(CodexSandboxFullAccess); clamped != CodexSandboxWorkspaceWrite || !exceeded {
		t.Fatalf("expected full-access -> workspace-write (exceeded=true), got %s %v", clamped, exceeded)
	}
	if clamped, exceeded := p.ClampCodexSandbox(CodexSandboxReadOnly); clamped != CodexSandboxReadOnly || exceeded {
		t.Fatalf("expected read-only -> read-only (exceeded=false), got %s %v", clamped, exceeded)
	}
}
