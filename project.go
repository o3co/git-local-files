package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// storeRoot returns the per-machine store base directory.
func storeRoot() string {
	if v := os.Getenv("GLF_HOME"); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			return filepath.Join(v, "glf")
		}
	}
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return filepath.Join(v, "glf")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "glf")
}

// The store layout is rooted at an explicit root (the local default storeRoot()
// or a --store-selected directory), threaded in rather than read from a global.
func projectsDir(root string) string { return filepath.Join(root, "projects") }

func projectStoreDir(root, project string) string {
	return filepath.Join(projectsDir(root), project)
}

func projectFilesDir(root, project string) string {
	return filepath.Join(projectStoreDir(root, project), "files")
}

func manifestPath(root, project string) string {
	return filepath.Join(projectStoreDir(root, project), "manifest.json")
}

// repoRoot returns the git top-level dir, falling back to the cwd.
func repoRoot() string {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err == nil {
		if p := strings.TrimSpace(string(out)); p != "" {
			return p
		}
	}
	cwd, _ := os.Getwd()
	return cwd
}

// resolveIdentity derives a project identity (the store key) when none is cached.
// Order: explicit --name, else the normalized origin remote, else a path fallback.
func resolveIdentity(name string) string {
	if name != "" {
		return name
	}
	if raw, ok := gitRemoteOrigin(); ok {
		if id, ok := normalizeRemote(raw); ok {
			return id
		}
	}
	return pathFallbackID(repoRoot())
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
	} else {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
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

// pathFallbackID encodes a canonical absolute path into a filesystem-safe,
// injective store key: a readable prefix plus a short hash of the full path.
func pathFallbackID(absPath string) string {
	enc := strings.NewReplacer("/", "_", "\\", "_").Replace(absPath)
	sum := sha256.Sum256([]byte(absPath))
	return enc + "-" + hex.EncodeToString(sum[:])[:8]
}
