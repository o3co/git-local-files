package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveEncryptsStoreApplyDecrypts(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".env.local"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	pass := []byte("pw")

	if err := saveToStore(root, "proj", repo, f, pass, true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(projectFilesDir(root, "proj"), ".env.local"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:4]) != magicEnc {
		t.Errorf("store content not encrypted, header=%q", raw[:4])
	}
	if bytes.Contains(raw, []byte("SECRET=1")) {
		t.Error("plaintext leaked into the store")
	}

	dest := t.TempDir()
	if err := applyFromStore(root, "proj", dest, f, pass, false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dest, ".env.local"))
	if string(got) != "SECRET=1\n" {
		t.Errorf("apply mismatch: %q", got)
	}
}

func TestSavePlainStoresWithHeader(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, ".env.local"), []byte("X=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := ManagedFile{Path: ".env.local", Mode: "0600"}
	if err := saveToStore(root, "p", repo, f, nil, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(projectFilesDir(root, "p"), ".env.local"))
	if string(raw[:4]) != magicPlain {
		t.Errorf("plain store missing GLF0 header: %q", raw[:4])
	}
}

func TestStoreRootDefaultsToGlf(t *testing.T) {
	t.Setenv("GLF_HOME", "")
	t.Setenv("XDG_DATA_HOME", "/tmp/xdg")
	if got := storeRoot(); got != filepath.Join("/tmp/xdg", "glf") {
		t.Errorf("storeRoot with XDG = %q; want /tmp/xdg/glf", got)
	}
	t.Setenv("GLF_HOME", "/custom/store")
	if got := storeRoot(); got != "/custom/store" {
		t.Errorf("storeRoot with GLF_HOME = %q; want /custom/store", got)
	}
}

func TestParseStoreDefaultAndFile(t *testing.T) {
	t.Setenv("GLF_HOME", "/x/store")
	if root, err := parseStore(""); err != nil || root != "/x/store" {
		t.Errorf("default store = %q, %v; want /x/store", root, err)
	}
	if root, err := parseStore("file:///abs/path"); err != nil || root != "/abs/path" {
		t.Errorf("file store = %q, %v; want /abs/path", root, err)
	}
}

func TestParseStoreObjectBackendsStub(t *testing.T) {
	for _, u := range []string{"ssh://host/path", "s3://bucket/prefix"} {
		if _, err := parseStore(u); err == nil {
			t.Errorf("parseStore(%q) should return a stub error", u)
		}
	}
}

// B — apply must not follow a symlinked parent out of the working tree.
func TestApplyRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	repo := t.TempDir()
	outside := t.TempDir()
	// Plant store content for managed path "secrets/.env".
	sealed, _ := sealContent([]byte("DATA\n"), nil, false, "secrets/.env")
	storeFile := filepath.Join(projectFilesDir(root, "p"), "secrets", ".env")
	if err := os.MkdirAll(filepath.Dir(storeFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(storeFile, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	// repo/secrets is a symlink pointing outside the working tree.
	if err := os.Symlink(outside, filepath.Join(repo, "secrets")); err != nil {
		t.Fatal(err)
	}
	f := ManagedFile{Path: "secrets/.env", Mode: "0600"}
	if err := applyFromStore(root, "p", repo, f, nil, false); err == nil {
		t.Error("apply followed a symlinked parent (expected containment error)")
	}
	if _, err := os.Stat(filepath.Join(outside, ".env")); err == nil {
		t.Error("apply wrote outside the working tree via symlink")
	}
}

// C1 — listProjects must surface a nested project even when its parent is also
// a project.
func TestListProjectsIncludesNested(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"a/b", "a/b/c"} {
		m := &Manifest{Project: id, Encrypt: "plain", Files: []ManagedFile{{Path: ".env.local", Mode: "0600"}}}
		if err := saveManifest(manifestPath(root, id), m); err != nil {
			t.Fatal(err)
		}
	}
	got, err := listProjects(root)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, p := range got {
		seen[p] = true
	}
	if !seen["a/b"] || !seen["a/b/c"] {
		t.Errorf("listProjects = %v; want both a/b and a/b/c", got)
	}
}

// C2 — cleaning a project must not delete a nested sibling project.
func TestCleanProjectKeepsNested(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"team", "team/api"} {
		m := &Manifest{Project: id, Encrypt: "plain", Files: []ManagedFile{{Path: ".env.local", Mode: "0600"}}}
		if err := saveManifest(manifestPath(root, id), m); err != nil {
			t.Fatal(err)
		}
		// give each a files/ dir so it looks like a real store
		os.MkdirAll(projectFilesDir(root, id), 0o755)
	}
	if err := cleanProject(root, "team"); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(manifestPath(root, "team/api")); err != nil {
		t.Error("clean team deleted nested project team/api")
	}
	if _, err := os.Stat(manifestPath(root, "team")); err == nil {
		t.Error("clean did not remove team's own manifest")
	}
}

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

// containedWrite must be self-sufficient: it rejects a traversal/absolute rel on
// its own, not relying on upstream validation, so its containment contract holds
// regardless of caller.
func TestContainedWriteRejectsTraversalRel(t *testing.T) {
	anchor := t.TempDir()
	outside := filepath.Join(filepath.Dir(anchor), "glf-escapee")
	t.Cleanup(func() { os.Remove(outside) })

	if err := containedWrite(anchor, "../glf-escapee", []byte("X"), 0o600); err == nil {
		t.Error("containedWrite accepted a .. rel (escaped the anchor)")
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("containedWrite created a file outside the anchor")
	}

	// a legitimate nested rel still works
	if err := containedWrite(anchor, "sub/dir/file", []byte("Y"), 0o600); err != nil {
		t.Errorf("containedWrite rejected a legitimate nested rel: %v", err)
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

func TestParseModeMasksSpecialBits(t *testing.T) {
	if got := parseMode("4755"); got != 0o755 {
		t.Errorf("parseMode(4755) = %o; want 0755 (setuid masked)", got)
	}
	if got := parseMode("2770"); got != 0o770 {
		t.Errorf("parseMode(2770) = %o; want 0770 (setgid masked)", got)
	}
	if got := parseMode("0600"); got != 0o600 {
		t.Errorf("parseMode(0600) = %o; want 0600", got)
	}
}
