package main

import (
	"os"
	"path/filepath"
	"strings"
)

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
