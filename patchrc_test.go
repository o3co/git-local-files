package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadManifestRejectsUnsafePaths(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"../escape", "/etc/passwd", "a/../../b"} {
		p := filepath.Join(dir, "m.json")
		if err := os.WriteFile(p, []byte(`{"project":"x","files":[{"path":"`+bad+`"}]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadManifest(p); err == nil {
			t.Errorf("loadManifest accepted unsafe path %q", bad)
		}
	}
}

func TestLoadManifestAcceptsSafePaths(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "m.json")
	if err := os.WriteFile(p, []byte(`{"project":"x","files":[{"path":".env.local"},{"path":"cfg/app.local"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(p); err != nil {
		t.Errorf("loadManifest rejected safe paths: %v", err)
	}
}

func TestManifestRoundTripSettings(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "m.json")
	m := &Manifest{
		Project: "github.com/a/b", Encrypt: "aes-256-gcm", Store: "s3://x",
		Files: []ManagedFile{{Path: ".env.local", Mode: "0600"}},
	}
	if err := saveManifest(p, m); err != nil {
		t.Fatal(err)
	}
	got, err := loadManifest(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Encrypt != "aes-256-gcm" || got.Store != "s3://x" {
		t.Errorf("settings not round-tripped: %+v", got)
	}
}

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
