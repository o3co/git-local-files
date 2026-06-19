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

// wireGit makes the managed paths invisible to git in an idempotent way.
func wireGit(repo string, paths []string) error {
	// .glf is itself a generated, git-ignored artifact, so it is always ignored —
	// even for a freshly-init'd project that has no managed files yet.
	ignore := append(append([]string{}, paths...), ".glf")
	if err := writeManagedBlock(filepath.Join(repo, ".gitignore"), ignore); err != nil {
		return err
	}
	gitDir := filepath.Join(repo, ".git")
	if st, err := os.Stat(gitDir); err == nil && st.IsDir() {
		_ = os.MkdirAll(filepath.Join(gitDir, "info"), 0o755)
		if err := writeManagedBlock(filepath.Join(gitDir, "info", "exclude"), ignore); err != nil {
			return err
		}
		// Always rewrite the attributes block (with the current set, possibly
		// empty) so removing the last managed file clears stale "-text" markers.
		attrs := make([]string, len(paths))
		for i, p := range paths {
			attrs[i] = p + " -text" // extensibility point: tweak attributes here
		}
		if err := writeManagedBlock(filepath.Join(gitDir, "info", "attributes"), attrs); err != nil {
			return err
		}
	}
	return nil
}

const (
	blockStart = "# >>> git-local-files managed >>>"
	blockEnd   = "# <<< git-local-files managed <<<"
)

// writeManagedBlock inserts or replaces a marker-delimited block of lines.
func writeManagedBlock(path string, lines []string) error {
	var existing string
	if b, err := os.ReadFile(path); err == nil {
		existing = string(b)
	}
	block := blockStart + "\n" + strings.Join(lines, "\n") + "\n" + blockEnd + "\n"

	s := blockStart
	e := blockEnd
	if i := strings.Index(existing, s); i >= 0 {
		if j := strings.Index(existing[i:], e); j >= 0 {
			end := i + j + len(e)
			for end < len(existing) && existing[end] == '\n' {
				end++
			}
			existing = existing[:i] + existing[end:]
		}
	}
	existing = strings.TrimRight(existing, "\n")
	if existing != "" {
		existing += "\n\n"
	}
	out := existing + block
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(out), 0o644)
}
