package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ManagedFile describes one environment-dependent local file.
type ManagedFile struct {
	Path    string `json:"path"`              // repo-relative path, e.g. ".env.local"
	Mode    string `json:"mode,omitempty"`    // octal string, e.g. "0600"
	Example string `json:"example,omitempty"` // optional scaffold source, e.g. ".env.example"
}

// Manifest is the authoritative record of a project, stored in the store as
// manifest.json (cleartext) and mirrored into the repo as a regenerable .glf
// cache. It carries only non-secret settings.
type Manifest struct {
	Project string        `json:"project"`
	Encrypt string        `json:"encrypt,omitempty"` // "aes-256-gcm" (default) or "plain"
	Store   string        `json:"store,omitempty"`   // store backend URL; omitted for the local default
	Files   []ManagedFile `json:"files"`
}

// addOrUpdate registers f, returning true if it was newly added (false if an
// existing entry was updated in place).
func (m *Manifest) addOrUpdate(f ManagedFile) bool {
	for i := range m.Files {
		if m.Files[i].Path == f.Path {
			if f.Mode != "" {
				m.Files[i].Mode = f.Mode
			}
			if f.Example != "" {
				m.Files[i].Example = f.Example
			}
			return false
		}
	}
	if f.Mode == "" {
		f.Mode = "0600"
	}
	m.Files = append(m.Files, f)
	return true
}

func (m *Manifest) find(path string) ManagedFile {
	for _, f := range m.Files {
		if f.Path == path {
			return f
		}
	}
	return ManagedFile{Path: path}
}

func (m *Manifest) remove(path string) {
	out := m.Files[:0]
	for _, f := range m.Files {
		if f.Path != path {
			out = append(out, f)
		}
	}
	m.Files = out
}

func (m *Manifest) paths() []string {
	out := make([]string, 0, len(m.Files))
	for _, f := range m.Files {
		out = append(out, f.Path)
	}
	return out
}

func loadManifest(path string) (*Manifest, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if unsafeRelPath(m.Project) {
		return nil, fmt.Errorf("%s: unsafe project id %q", path, m.Project)
	}
	for _, f := range m.Files {
		if unsafeRelPath(f.Path) {
			return nil, fmt.Errorf("%s: unsafe managed path %q", path, f.Path)
		}
		if f.Example != "" && unsafeRelPath(f.Example) {
			return nil, fmt.Errorf("%s: unsafe example path %q", path, f.Example)
		}
	}
	return &m, nil
}

// unsafeRelPath reports whether p must be rejected as a managed path or project
// id: empty, absolute, "." (the root itself), or escaping its root via "..".
// Backslashes are normalized first so a manifest authored on Windows is judged
// the same way on a POSIX runner (and vice versa).
func unsafeRelPath(p string) bool {
	if p == "" {
		return true
	}
	q := strings.ReplaceAll(p, "\\", "/")
	if strings.HasPrefix(q, "/") {
		return true
	}
	// Reject any ".." segment before cleaning collapses it (e.g. "a/../b" → "b"),
	// which would otherwise let aliased / unnormalized paths through.
	for _, seg := range strings.Split(q, "/") {
		if seg == ".." {
			return true
		}
	}
	clean := path.Clean(q)
	return clean == "." || clean == ".."
}

func saveManifest(path string, m *Manifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}

func patchrcPath(repo string) string { return filepath.Join(repo, ".glf") }

const defaultEncrypt = "aes-256-gcm"

// effectiveEncrypt resolves a manifest's encrypt mode, defaulting empty to the
// default cipher. Centralizes the "empty means default" rule.
func effectiveEncrypt(m *Manifest) string {
	if m == nil || m.Encrypt == "" {
		return defaultEncrypt
	}
	return m.Encrypt
}

// encryptOn reports whether a project's contents are stored encrypted (the
// default; only an explicit "plain" mode opts out).
func encryptOn(man *Manifest) bool { return man == nil || man.Encrypt != "plain" }
