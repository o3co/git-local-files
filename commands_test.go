package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// setupRepo creates a temp git repo (as cwd) and a temp store, with GLF_KEY set
// so encryption runs without a prompt. Returns the symlink-resolved repo path
// and the store root.
func setupRepo(t *testing.T) (repo, home string) {
	t.Helper()
	raw := t.TempDir()
	resolved, err := filepath.EvalSymlinks(raw)
	if err != nil {
		t.Fatal(err)
	}
	repo = resolved
	home = t.TempDir()
	t.Setenv("GLF_HOME", home)
	t.Setenv("GLF_KEY", "testpw")
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "init", "-q").Run(); err != nil {
		t.Fatalf("git init: %v", err)
	}
	return repo, home
}

// setupNonGitDir creates a temp directory that is NOT a git repo (as cwd), with
// GLF_HOME/GLF_KEY set. It is the negative of setupRepo: used to assert commands
// refuse to operate outside a git work tree.
func setupNonGitDir(t *testing.T) string {
	t.Helper()
	raw := t.TempDir()
	dir, err := filepath.EvalSymlinks(raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GLF_HOME", t.TempDir())
	t.Setenv("GLF_KEY", "testpw")
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// addOrigin sets the repo's origin remote to url (run from the current cwd repo).
func addOrigin(t *testing.T, url string) {
	t.Helper()
	if err := exec.Command("git", "remote", "add", "origin", url).Run(); err != nil {
		t.Fatalf("git remote add origin %q: %v", url, err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestInitThenAddApplyRoundTrip(t *testing.T) {
	repo, home := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".glf")); err != nil {
		t.Fatal(".glf not created by init")
	}
	gi, _ := os.ReadFile(filepath.Join(repo, ".gitignore"))
	if !strings.Contains(string(gi), ".glf") {
		t.Errorf(".glf not git-ignored:\n%s", gi)
	}

	write(t, filepath.Join(repo, ".env.local"), "S=1\n")
	if err := cmdAdd([]string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(home, "projects", "proj", "files", ".env.local"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:4]) != magicEnc {
		t.Errorf("stored content not encrypted: header %q", raw[:4])
	}

	if err := os.Remove(filepath.Join(repo, ".env.local")); err != nil {
		t.Fatal(err)
	}
	if err := cmdApply(nil); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(repo, ".env.local"))
	if string(got) != "S=1\n" {
		t.Errorf("apply restore mismatch: %q", got)
	}
}

func TestInitAdoptDoesNotClobber(t *testing.T) {
	repo, home := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, ".env.local"), "S=1\n")
	if err := cmdAdd([]string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	// Simulate a fresh clone: .glf is gone, but the store survives.
	if err := os.Remove(filepath.Join(repo, ".glf")); err != nil {
		t.Fatal(err)
	}
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	m, err := loadManifest(manifestPath(home, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 1 {
		t.Errorf("adopt clobbered the store manifest: %d files", len(m.Files))
	}
	if _, err := os.Stat(filepath.Join(repo, ".glf")); err != nil {
		t.Error(".glf not regenerated on adopt")
	}
}

func TestInitPlainConflictFails(t *testing.T) {
	repo, _ := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil { // encrypted
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ".glf")); err != nil {
		t.Fatal(err)
	}
	err := cmdInit([]string{"--name", "proj", "--plain"})
	if exitCode(err) != 2 {
		t.Errorf("expected exit 2 on encrypt conflict, got %v (exit %d)", err, exitCode(err))
	}
}

func TestInitBareAdoptsPlainProject(t *testing.T) {
	repo, home := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj", "--plain"}); err != nil {
		t.Fatal(err)
	}
	// Simulate a new worktree / fresh clone: .glf is gone, store survives.
	if err := os.Remove(filepath.Join(repo, ".glf")); err != nil {
		t.Fatal(err)
	}
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatalf("bare init should adopt the existing plain project, got %v (exit %d)", err, exitCode(err))
	}
	m, err := loadManifest(manifestPath(home, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Encrypt != "plain" {
		t.Errorf("adopt changed encrypt: %q; want \"plain\"", m.Encrypt)
	}
}

func TestInitExplicitPlainFalseConflictsWithPlainProject(t *testing.T) {
	repo, _ := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj", "--plain"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ".glf")); err != nil {
		t.Fatal(err)
	}
	err := cmdInit([]string{"--name", "proj", "--plain=false"})
	if exitCode(err) != 2 {
		t.Errorf("expected exit 2 on explicit encrypt conflict, got %v (exit %d)", err, exitCode(err))
	}
}

func TestRmKeepsWorkingFileUnlessPurge(t *testing.T) {
	repo, home := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, ".env.local"), "S=1\n")
	if err := cmdAdd([]string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdRm([]string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".env.local")); err != nil {
		t.Error("rm deleted the working-tree file (should keep it)")
	}
	if _, err := os.Stat(filepath.Join(home, "projects", "proj", "files", ".env.local")); err == nil {
		t.Error("rm left the store copy")
	}
	if m, _ := loadManifest(manifestPath(home, "proj")); len(m.Files) != 0 {
		t.Error("rm left the manifest entry")
	}

	write(t, filepath.Join(repo, ".env.local"), "S=2\n")
	if err := cmdAdd([]string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdRm([]string{"--purge", ".env.local"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".env.local")); err == nil {
		t.Error("rm --purge kept the working-tree file")
	}
}

func TestAddRejectsUnsafePath(t *testing.T) {
	setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdAdd([]string{"../escape"}); exitCode(err) != 2 {
		t.Errorf("expected exit 2 for unsafe path, got %v (exit %d)", err, exitCode(err))
	}
}

func TestAddRequiresInit(t *testing.T) {
	setupRepo(t)
	if err := cmdAdd([]string{".env.local"}); exitCode(err) != 3 {
		t.Errorf("expected exit 3 (no project), got %v (exit %d)", err, exitCode(err))
	}
}

// Q1 — init must refuse a non-git directory (exit 2) and leave no stray files,
// rather than silently writing a useless .gitignore/.glf with a cwd-path key.
func TestInitRefusesNonGitDir(t *testing.T) {
	dir := setupNonGitDir(t)
	if err := cmdInit([]string{"--name", "proj"}); exitCode(err) != 2 {
		t.Errorf("expected exit 2 in non-git dir, got %v (exit %d)", err, exitCode(err))
	}
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); err == nil {
		t.Error("init wrote a stray .gitignore in a non-git dir")
	}
	if _, err := os.Stat(filepath.Join(dir, ".glf")); err == nil {
		t.Error("init wrote a stray .glf in a non-git dir")
	}
}

// Q1 — repo-bound commands must also refuse a non-git directory.
func TestAddRefusesNonGitDir(t *testing.T) {
	setupNonGitDir(t)
	if err := cmdAdd([]string{".env.local"}); exitCode(err) != 2 {
		t.Errorf("expected exit 2 in non-git dir, got %v (exit %d)", err, exitCode(err))
	}
}

// Q2 — a remote-less repo has no portable identity; init without --name must
// fail (exit 2) instead of falling back to a path-derived key.
func TestInitRequiresNameWithoutRemote(t *testing.T) {
	repo, _ := setupRepo(t)
	if err := cmdInit(nil); exitCode(err) != 2 {
		t.Errorf("expected exit 2 without --name/remote, got %v (exit %d)", err, exitCode(err))
	}
	if _, err := os.Stat(filepath.Join(repo, ".glf")); err == nil {
		t.Error("init wrote .glf despite unresolved identity")
	}
}

// Q2 — an origin that exists but is a local path / file:// cannot mint a portable
// identity, so init without --name must still fail.
func TestInitRequiresNameWithLocalOrigin(t *testing.T) {
	setupRepo(t)
	addOrigin(t, "file://"+t.TempDir())
	if err := cmdInit(nil); exitCode(err) != 2 {
		t.Errorf("expected exit 2 for local/file origin without --name, got %v (exit %d)", err, exitCode(err))
	}
}

// A normalizable origin lets init resolve identity with no --name.
func TestInitDerivesFromOrigin(t *testing.T) {
	_, home := setupRepo(t)
	addOrigin(t, "git@github.com:Acme/api.git")
	if err := cmdInit(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(manifestPath(home, "github.com/Acme/api")); err != nil {
		t.Errorf("init did not create manifest under derived identity: %v", err)
	}
}

// Initializing a DIFFERENT explicit identity in a repo whose .glf points at a
// non-default store must NOT silently inherit that store: the cache belongs to
// the previously-decided project, not the new one.
func TestInitDifferentNameDoesNotInheritCachedStore(t *testing.T) {
	repo, _ := setupRepo(t)
	storeA := "file://" + t.TempDir()
	if err := cmdInit([]string{"--name", "A", "--store", storeA}); err != nil {
		t.Fatal(err)
	}
	if err := cmdInit([]string{"--name", "B"}); err != nil { // no --store
		t.Fatal(err)
	}
	glf, err := loadManifest(filepath.Join(repo, ".glf"))
	if err != nil {
		t.Fatal(err)
	}
	if glf.Project != "B" {
		t.Fatalf("re-init left .glf on %q; want B", glf.Project)
	}
	if glf.Store != "" {
		t.Errorf("project B inherited cached store %q; want the default (empty)", glf.Store)
	}
}

// Re-running init in a remote-less repo must reuse the identity AND store cached
// in .glf (the "decided once at init" contract), not require --name again nor
// fall back to the default store.
func TestInitReinitUsesGlfProjectAndStore(t *testing.T) {
	repo, _ := setupRepo(t)
	storeURL := "file://" + t.TempDir()
	if err := cmdInit([]string{"--name", "proj", "--store", storeURL}); err != nil {
		t.Fatal(err)
	}
	if err := cmdInit(nil); err != nil { // bare re-init: no --name, no remote
		t.Fatalf("bare re-init failed: %v", err)
	}
	glf, err := loadManifest(filepath.Join(repo, ".glf"))
	if err != nil {
		t.Fatal(err)
	}
	if glf.Project != "proj" {
		t.Errorf("re-init lost cached project: glf.Project = %q; want proj", glf.Project)
	}
	if glf.Store != storeURL {
		t.Errorf("re-init lost cached store: glf.Store = %q; want %q", glf.Store, storeURL)
	}
}

// #1 — a project identity containing traversal must be rejected before it is
// used to build store paths.
func TestInitRejectsUnsafeName(t *testing.T) {
	setupRepo(t)
	if err := cmdInit([]string{"--name", "../../victim"}); exitCode(err) != 2 {
		t.Errorf("expected exit 2 for unsafe --name, got %v (exit %d)", err, exitCode(err))
	}
}

// #2 — rm must reject unsafe paths before deleting.
func TestRmRejectsUnsafePath(t *testing.T) {
	setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdRm([]string{"../secret"}); exitCode(err) != 2 {
		t.Errorf("expected exit 2 for unsafe rm path, got %v (exit %d)", err, exitCode(err))
	}
}

// #3/#6 — adopt must preserve an explicit --store (and not silently drop it).
func TestInitAdoptPreservesStore(t *testing.T) {
	repo, _ := setupRepo(t)
	storeURL := "file://" + t.TempDir()
	if err := cmdInit([]string{"--name", "proj", "--store", storeURL}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, ".env.local"), "S=1\n")
	if err := cmdAdd([]string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ".glf")); err != nil {
		t.Fatal(err)
	}
	if err := cmdInit([]string{"--name", "proj", "--store", storeURL}); err != nil {
		t.Fatal(err)
	}
	glf, err := loadManifest(filepath.Join(repo, ".glf"))
	if err != nil {
		t.Fatal(err)
	}
	if glf.Store != storeURL {
		t.Errorf("adopt dropped --store: glf.Store = %q; want %q", glf.Store, storeURL)
	}
}

// #4 — an explicit project that is missing must fail, not fall back to the cwd .glf.
func TestExplicitMissingProjectFails(t *testing.T) {
	setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdApply([]string{"other-project"}); exitCode(err) != 3 {
		t.Errorf("expected exit 3 for missing explicit project, got %v (exit %d)", err, exitCode(err))
	}
}

// #8 — clean with no project (all-projects wipe) must require --yes.
func TestCleanAllRequiresYes(t *testing.T) {
	setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	if err := cmdClean(nil); exitCode(err) != 2 {
		t.Errorf("expected exit 2 for clean-all without --yes, got %v (exit %d)", err, exitCode(err))
	}
}

// S3 — init must not clobber an existing manifest that fails to load (e.g. bad JSON).
func TestInitDoesNotClobberCorruptManifest(t *testing.T) {
	repo, home := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	mp := manifestPath(home, "proj")
	if err := os.WriteFile(mp, []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, ".glf")); err != nil {
		t.Fatal(err)
	}
	if err := cmdInit([]string{"--name", "proj"}); err == nil {
		t.Error("init silently proceeded over a corrupt manifest (expected abort)")
	}
	if b, _ := os.ReadFile(mp); string(b) != "{bad json" {
		t.Errorf("init overwrote the existing (corrupt) manifest: %q", b)
	}
}

// D — add must not write file1 to the store when a later arg is unsafe.
func TestAddIsAtomicOnUnsafeArg(t *testing.T) {
	repo, home := setupRepo(t)
	if err := cmdInit([]string{"--name", "proj"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, ".env.local"), "S=1\n")
	if err := cmdAdd([]string{".env.local", "../bad"}); exitCode(err) != 2 {
		t.Fatalf("expected exit 2 for unsafe arg, got %v (exit %d)", err, exitCode(err))
	}
	if _, err := os.Stat(filepath.Join(home, "projects", "proj", "files", ".env.local")); err == nil {
		t.Error("add wrote file1 to the store despite a later unsafe arg (not atomic)")
	}
}
