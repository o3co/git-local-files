package main

import (
	"os"
	"os/exec"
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
	// Resolve the git-metadata locations via git itself so this works in a linked
	// worktree or submodule, where .git is a FILE (a gitdir pointer), not a
	// directory. Defensive: callers gate on repoTop() so this is reached inside a
	// work tree, but if git metadata can't be resolved the tracked .gitignore
	// above is all we can wire — skip the local-only files rather than fail.
	excl, e1 := gitPath(repo, "info/exclude")
	attr, e2 := gitPath(repo, "info/attributes")
	if e1 != nil || e2 != nil {
		return nil
	}
	if err := writeManagedBlock(excl, ignore); err != nil {
		return err
	}
	// Always rewrite the attributes block (with the current set, possibly empty)
	// so removing the last managed file clears stale "-text" markers.
	attrs := make([]string, len(paths))
	for i, p := range paths {
		attrs[i] = p + " -text" // extensibility point: tweak attributes here
	}
	return writeManagedBlock(attr, attrs)
}

// gitPath resolves the absolute location git uses for a metadata file (e.g.
// "info/exclude") relative to repo, honoring linked worktrees and submodules.
func gitPath(repo, rel string) (string, error) {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--git-path", rel).Output()
	if err != nil {
		return "", err
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", exec.ErrNotFound
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(repo, p)
	}
	return p, nil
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
