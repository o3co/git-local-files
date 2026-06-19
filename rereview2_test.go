package main

import (
	"os"
	"path/filepath"
	"testing"
)

// S1a — apply must not write through a leaf symlink in the working tree.
func TestApplyRejectsLeafSymlink(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	outside := t.TempDir()
	target := filepath.Join(outside, "target")
	if err := os.WriteFile(target, []byte("ORIG"), 0o600); err != nil {
		t.Fatal(err)
	}
	sealed, _ := sealContent([]byte("STORE"), nil, false, ".env.local")
	storeFile := filepath.Join(projectFilesDir(root, "p"), ".env.local")
	if err := os.MkdirAll(filepath.Dir(storeFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storeFile, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(repo, ".env.local")); err != nil {
		t.Fatal(err)
	}
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	if err := applyFromStore(root, "p", repo, f, nil, true); err == nil {
		t.Error("apply --force wrote through a leaf symlink (expected rejection)")
	}
	if got, _ := os.ReadFile(target); string(got) != "ORIG" {
		t.Errorf("apply clobbered the symlink target: %q", got)
	}
}

// S1b — save must not write through a symlinked store files dir.
func TestSaveRejectsSymlinkedFilesDir(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".env.local"), []byte("DATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projectStoreDir(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	// projects/p/files -> outside
	if err := os.Symlink(outside, projectFilesDir(root, "p")); err != nil {
		t.Fatal(err)
	}
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	if err := saveToStore(root, "p", repo, f, nil, false); err == nil {
		t.Error("save wrote through a symlinked files dir (expected rejection)")
	}
	if _, err := os.Stat(filepath.Join(outside, ".env.local")); err == nil {
		t.Error("save escaped into the symlink target")
	}
}

// S2 — listProjects must surface a project whose id contains a "files" segment.
func TestListProjectsIdContainingFiles(t *testing.T) {
	root := t.TempDir()
	m := &Manifest{Project: "acme/files", Encrypt: "plain", Files: []ManagedFile{{Path: ".env.local", Mode: "0600"}}}
	if err := saveManifest(manifestPath(root, "acme/files"), m); err != nil {
		t.Fatal(err)
	}
	got, err := listProjects(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range got {
		if p == "acme/files" {
			found = true
		}
	}
	if !found {
		t.Errorf("listProjects hid project id acme/files: %v", got)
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

// S4 — paths/ids with embedded ".." segments are rejected even when they clean
// to something contained.
func TestUnsafeRelPathRejectsEmbeddedDotDot(t *testing.T) {
	for _, p := range []string{"a/../b", "dir/../.env.local", "x/../../y"} {
		if !unsafeRelPath(p) {
			t.Errorf("unsafeRelPath(%q) = false; want true (embedded ..)", p)
		}
	}
}

// AAD — encrypted content is bound to its file path, so a store cannot swap one
// file's blob for another's.
func TestEncryptBindsPath(t *testing.T) {
	pass := []byte("k")
	blob, err := sealContent([]byte("SECRET"), pass, true, "a/.env")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openContent(blob, pass, "b/.env"); err == nil {
		t.Error("openContent decrypted a blob under a different path (AAD not bound)")
	}
	got, err := openContent(blob, pass, "a/.env")
	if err != nil || string(got) != "SECRET" {
		t.Errorf("same-path open failed: err=%v got=%q", err, got)
	}
}
