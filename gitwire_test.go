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
