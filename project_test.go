package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeRemote(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"git@github.com:Acme/api.git", "github.com/Acme/api", true},
		{"https://github.com/Acme/api.git", "github.com/Acme/api", true},
		{"https://github.com/Acme/api", "github.com/Acme/api", true},
		{"ssh://git@github.com/Acme/api", "github.com/Acme/api", true},
		{"ssh://git@github.com:22/Acme/api.git", "github.com/Acme/api", true},
		{"https://GitHub.com/Acme/api", "github.com/Acme/api", true}, // host lowered, path case kept
		{"git@gitlab.com:group/sub/proj.git", "gitlab.com/group/sub/proj", true},
		{"  https://github.com/Acme/api.git  ", "github.com/Acme/api", true}, // trimmed
		{"", "", false},
		{"not a url", "", false},
	}
	for _, c := range cases {
		got, ok := normalizeRemote(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("normalizeRemote(%q) = (%q,%v); want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestPathFallbackIDInjectiveAndStable(t *testing.T) {
	a := pathFallbackID("/a/b")
	b := pathFallbackID("/a_b")
	if a == b {
		t.Errorf("pathFallbackID collides for /a/b and /a_b: both %q", a)
	}
	if a != pathFallbackID("/a/b") {
		t.Errorf("pathFallbackID not deterministic for /a/b")
	}
	// Readable prefix retained, with a hash suffix appended.
	id := pathFallbackID("/Volumes/Workspace/agents/git-local-files")
	if !strings.HasPrefix(id, "_Volumes_Workspace_agents_git-local-files-") {
		t.Errorf("pathFallbackID(%q) = %q; missing readable prefix", "/Volumes/...", id)
	}
}

func TestResolveIdentityNameWins(t *testing.T) {
	if got := resolveIdentity("explicit-name"); got != "explicit-name" {
		t.Errorf("resolveIdentity with --name = %q; want explicit-name", got)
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

// ensure os import is used even if other tests change
var _ = os.Getenv
