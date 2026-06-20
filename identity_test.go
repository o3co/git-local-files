package main

import (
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
	// Readable prefix retained (slashes -> underscores, hyphens kept), with a
	// hash suffix appended.
	const sample = "/home/acme/my-project"
	id := pathFallbackID(sample)
	if !strings.HasPrefix(id, "_home_acme_my-project-") {
		t.Errorf("pathFallbackID(%q) = %q; missing readable prefix", sample, id)
	}
}

func TestResolveIdentityNameWins(t *testing.T) {
	if got := resolveIdentity("explicit-name"); got != "explicit-name" {
		t.Errorf("resolveIdentity with --name = %q; want explicit-name", got)
	}
}
