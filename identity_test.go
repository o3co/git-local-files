package main

import (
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
		// A remote that exists but cannot yield a portable identity must be
		// rejected, so the caller falls through to "pass --name" rather than
		// minting a location-bound key from it.
		{"file:///Users/acme/mirror.git", "", false},          // file scheme, empty host
		{"file://localhost/Users/acme/mirror.git", "", false}, // file scheme, non-empty host
		{"FILE://localhost/Users/acme/mirror.git", "", false}, // file scheme, upper-cased
		{"/Users/acme/mirror.git", "", false},                 // local absolute path (no colon)
		{"C:\\Users\\acme\\mirror", "", false},                // Windows drive path (backslash)
		{"C:/Users/acme/mirror", "", false},                   // Windows drive path (forward slash)
		{"C:repo", "", false},                                 // Windows drive-relative path (no separator)
		{"x:repo", "", false},                                 // single-letter host is never a real remote
		{"vendor/mirror:backup.git", "", false},               // '/' before ':' -> git local path, not scp
		{"./mirror:backup.git", "", false},                    // leading './' local path with a colon
	}
	for _, c := range cases {
		got, ok := normalizeRemote(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("normalizeRemote(%q) = (%q,%v); want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestResolveIdentityNameWins(t *testing.T) {
	got, err := resolveIdentity("explicit-name")
	if err != nil || got != "explicit-name" {
		t.Errorf("resolveIdentity(--name) = (%q,%v); want (explicit-name,nil)", got, err)
	}
}

// A remote-less repo has no portable identity: resolveIdentity must error rather
// than mint a location-bound path key. setupRepo gives us a git repo with no
// origin remote.
func TestResolveIdentityErrsWithoutRemote(t *testing.T) {
	setupRepo(t)
	if got, err := resolveIdentity(""); err == nil {
		t.Errorf("resolveIdentity(\"\") = (%q,nil); want an error (no --name, no remote)", got)
	}
}
