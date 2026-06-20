package main

import (
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

// repoTop returns the git work-tree root, erroring when the cwd is not inside a
// git work tree. It deliberately does NOT fall back to the cwd: the tool wires
// git metadata and keys its store on repo identity, so operating outside git is
// a usage error, not a silent best-effort.
func repoTop() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("not a git repository (run inside a git work tree)")
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", fmt.Errorf("not a git repository (run inside a git work tree)")
	}
	return p, nil
}

// resolveIdentity derives a portable project identity (the store key) from the
// explicit --name or the normalized origin remote. It has NO path fallback: a
// location-bound path key is not a stable identity (it changes across machines
// and on rename), so a repo with neither --name nor a normalizable remote has no
// identity and this returns an error directing the user to pass --name.
func resolveIdentity(name string) (string, error) {
	if name != "" {
		return name, nil
	}
	if raw, ok := gitRemoteOrigin(); ok {
		if id, ok := normalizeRemote(raw); ok {
			return id, nil
		}
	}
	return "", fmt.Errorf("no project identity: pass --name (no normalizable git remote to derive one from)")
}

// gitRemoteOrigin returns the raw URL of the `origin` remote, if any.
func gitRemoteOrigin() (string, bool) {
	out, err := exec.Command("git", "remote", "get-url", "origin").Output()
	if err != nil {
		return "", false
	}
	s := strings.TrimSpace(string(out))
	return s, s != ""
}

// normalizeRemote canonicalizes a git remote URL to "<host>/<org>/<repo>".
// It unifies scp-form and URL-form, strips a trailing ".git", lower-cases the
// host (path case preserved), and drops any port. ok is false if raw is not a
// recognizable remote.
func normalizeRemote(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	var host, path string
	if !strings.Contains(s, "://") {
		// scp-like: [user@]host:path
		t := s
		if at := strings.Index(t, "@"); at >= 0 {
			t = t[at+1:]
		}
		colon := strings.Index(t, ":")
		if colon < 0 {
			return "", false
		}
		host, path = t[:colon], t[colon+1:]
		// A '/' or '\' before the first colon means git treats the value as a
		// LOCAL PATH ("vendor/mirror:backup.git", "./a:b"), not scp syntax —
		// reject it so a local path never mints a portable identity.
		if strings.ContainsAny(host, `/\`) {
			return "", false
		}
		// A single-letter host is a Windows drive letter (C:\…, C:/…, C:rel),
		// never a real remote host — reject it.
		if len(host) == 1 {
			return "", false
		}
		// Backslashes never appear in a real remote path.
		if strings.Contains(path, `\`) {
			return "", false
		}
	} else {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return "", false
		}
		// file:// is a local path masquerading as a URL (and file://localhost/…
		// even has a non-empty host) — it can never yield a portable identity.
		if strings.EqualFold(u.Scheme, "file") {
			return "", false
		}
		host, path = u.Hostname(), u.Path
	}
	host = strings.ToLower(host)
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if host == "" || path == "" {
		return "", false
	}
	return host + "/" + path, true
}
