package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWireGitIgnoresGlf(t *testing.T) {
	repo := t.TempDir()
	if err := wireGit(repo, []string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(repo, ".gitignore"))
	if !strings.Contains(string(b), ".glf") {
		t.Errorf(".gitignore missing .glf:\n%s", b)
	}
	if !strings.Contains(string(b), ".env.local") {
		t.Errorf(".gitignore missing .env.local:\n%s", b)
	}
}

// gitOut runs git in dir and returns trimmed stdout, failing the test on error.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return strings.TrimSpace(string(out))
}

// A linked worktree has a .git FILE (a gitdir pointer), not a directory, so the
// old `.git` stat-and-skip left worktrees with no info/exclude+attributes wiring
// even though worktree restore is an advertised use case. wireGit must write to
// the location git itself resolves for these metadata files.
func TestWireGitWiresLinkedWorktree(t *testing.T) {
	main := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		if err := exec.Command("git", append([]string{"-C", main}, args...)...).Run(); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	wt := filepath.Join(t.TempDir(), "wt")
	if err := exec.Command("git", "-C", main, "worktree", "add", "-q", wt).Run(); err != nil {
		t.Fatalf("git worktree add: %v", err)
	}
	// Sanity: the worktree's .git is a file, not a dir (the case the old code skipped).
	if st, err := os.Stat(filepath.Join(wt, ".git")); err != nil || st.IsDir() {
		t.Fatalf("expected linked worktree .git to be a file; err=%v", err)
	}

	if err := wireGit(wt, []string{".env.local"}); err != nil {
		t.Fatal(err)
	}
	excl := gitOut(t, wt, "rev-parse", "--git-path", "info/exclude")
	attr := gitOut(t, wt, "rev-parse", "--git-path", "info/attributes")
	if !filepath.IsAbs(excl) {
		excl = filepath.Join(wt, excl)
	}
	if !filepath.IsAbs(attr) {
		attr = filepath.Join(wt, attr)
	}
	if b, _ := os.ReadFile(excl); !strings.Contains(string(b), ".env.local") {
		t.Errorf("linked worktree info/exclude missing managed file (%s):\n%s", excl, b)
	}
	if b, _ := os.ReadFile(attr); !strings.Contains(string(b), ".env.local -text") {
		t.Errorf("linked worktree info/attributes missing -text marker (%s):\n%s", attr, b)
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
