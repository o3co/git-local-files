package main

import (
	"os"
	"path/filepath"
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

// A — loadManifest must reject a manifest whose own Project field escapes.
func TestLoadManifestRejectsUnsafeProject(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "m.json")
	if err := os.WriteFile(p, []byte(`{"project":"../../victim","files":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(p); err == nil {
		t.Error("loadManifest accepted a traversal project id")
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

// S4 — paths/ids with embedded ".." segments are rejected even when they clean
// to something contained.
func TestUnsafeRelPathRejectsEmbeddedDotDot(t *testing.T) {
	for _, p := range []string{"a/../b", "dir/../.env.local", "x/../../y"} {
		if !unsafeRelPath(p) {
			t.Errorf("unsafeRelPath(%q) = false; want true (embedded ..)", p)
		}
	}
}

// #11 — the "empty encrypt means default" rule lives in one place.
func TestEffectiveEncrypt(t *testing.T) {
	if got := effectiveEncrypt(nil); got != defaultEncrypt {
		t.Errorf("effectiveEncrypt(nil) = %q; want %q", got, defaultEncrypt)
	}
	if got := effectiveEncrypt(&Manifest{}); got != defaultEncrypt {
		t.Errorf("effectiveEncrypt(empty) = %q; want %q", got, defaultEncrypt)
	}
	if got := effectiveEncrypt(&Manifest{Encrypt: "plain"}); got != "plain" {
		t.Errorf("effectiveEncrypt(plain) = %q; want plain", got)
	}
}

// #12 — addOrUpdate distinguishes a new file from an update so add can report
// an accurate count.
func TestAddOrUpdateReportsNew(t *testing.T) {
	m := &Manifest{}
	if !m.addOrUpdate(ManagedFile{Path: "a"}) {
		t.Error("first add of a path should report new")
	}
	if m.addOrUpdate(ManagedFile{Path: "a"}) {
		t.Error("re-adding the same path should report update, not new")
	}
	if len(m.Files) != 1 {
		t.Errorf("re-add duplicated the entry: %d files", len(m.Files))
	}
}
