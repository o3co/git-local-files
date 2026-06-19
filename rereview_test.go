package main

import (
	"os"
	"path/filepath"
	"testing"
)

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
