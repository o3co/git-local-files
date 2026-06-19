package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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

// #9 — unsafeRelPath normalizes backslashes and rejects ".".
func TestUnsafeRelPathEdgeCases(t *testing.T) {
	for _, p := range []string{`..\x`, ".", "..", `..\..\y`} {
		if !unsafeRelPath(p) {
			t.Errorf("unsafeRelPath(%q) = false; want true", p)
		}
	}
	for _, p := range []string{".env.local", "cfg/app.local"} {
		if unsafeRelPath(p) {
			t.Errorf("unsafeRelPath(%q) = true; want false", p)
		}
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

// #5 — apply must not warn when the working tree is newer but byte-identical.
func TestApplyNoWarnWhenIdenticalNewer(t *testing.T) {
	root := t.TempDir()
	dest := t.TempDir()
	src := t.TempDir()
	write(t, filepath.Join(src, ".env.local"), "X=1\n")
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	if err := saveToStore(root, "p", src, f, nil, false); err != nil {
		t.Fatal(err)
	}
	if err := applyFromStore(root, "p", dest, f, nil, false); err != nil {
		t.Fatal(err)
	}
	// Make the working-tree copy strictly newer than the store, content unchanged.
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(dest, ".env.local"), future, future); err != nil {
		t.Fatal(err)
	}

	old := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w
	err := applyFromStore(root, "p", dest, f, nil, false)
	w.Close()
	os.Stderr = old
	out, _ := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "warn") {
		t.Errorf("apply warned on identical-but-newer file: %q", out)
	}
}

// #5 — but it must still keep (and warn about) a working tree that genuinely differs.
func TestApplyKeepsDifferingNewer(t *testing.T) {
	root := t.TempDir()
	dest := t.TempDir()
	src := t.TempDir()
	write(t, filepath.Join(src, ".env.local"), "FROM=store\n")
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	if err := saveToStore(root, "p", src, f, nil, false); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dest, ".env.local"), "FROM=worktree\n")
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(dest, ".env.local"), future, future)
	if err := applyFromStore(root, "p", dest, f, nil, false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dest, ".env.local"))
	if string(got) != "FROM=worktree\n" {
		t.Errorf("apply clobbered a differing newer working file: %q", got)
	}
}

// #10 — removing the last managed file clears the .git/info/attributes block.
func TestWireGitClearsAttributesWhenEmpty(t *testing.T) {
	repo := t.TempDir()
	if err := exec.Command("git", "-C", repo, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	if err := wireGit(repo, []string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	if err := wireGit(repo, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(repo, ".git", "info", "attributes"))
	if strings.Contains(string(b), ".env.local") {
		t.Errorf("stale attributes after emptying managed set:\n%s", b)
	}
}
