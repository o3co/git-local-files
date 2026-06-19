package main

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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

// parseStore resolves a --store value to a local store root.
//
//   - ""            → the local default (storeRoot()).
//   - file:///abs   → that local directory.
//   - a bare path   → used as-is.
//   - ssh:// , s3:// → recognized but not implemented yet (object backends).
//
// Object backends will serialize a project store as a cleartext manifest beside
// an encrypted content blob; until then they return a stub error so callers can
// surface a clean "not implemented" rather than silently falling back.
func parseStore(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return storeRoot(), nil
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("bad --store URL: %w", err)
	}
	switch u.Scheme {
	case "file":
		if u.Path == "" {
			return "", fmt.Errorf("file:// store needs an absolute path")
		}
		return u.Path, nil
	case "":
		return s, nil // bare local path
	case "ssh":
		return "", fmt.Errorf("ssh:// store backend not implemented yet (stub)")
	case "s3":
		return "", fmt.Errorf("s3:// store backend not implemented yet (stub)")
	default:
		return "", fmt.Errorf("unsupported store scheme %q", u.Scheme)
	}
}

// safeJoin joins rel under root and rejects it if the deepest already-existing
// in-root ancestor resolves (through symlinks) outside root — so a symlinked
// parent cannot escape containment on read or write. Ancestors that do not yet
// exist are safe because MkdirAll creates real directories.
func safeJoin(root, rel string) (string, error) {
	joined := filepath.Join(root, rel)
	cleanRoot := filepath.Clean(root)
	for anc := filepath.Dir(joined); anc == cleanRoot || strings.HasPrefix(anc, cleanRoot+string(os.PathSeparator)); anc = filepath.Dir(anc) {
		real, err := filepath.EvalSymlinks(anc)
		if err != nil {
			continue // not created yet
		}
		rootReal, e := filepath.EvalSymlinks(cleanRoot)
		if e != nil {
			rootReal = cleanRoot
		}
		if real != rootReal && !strings.HasPrefix(real, rootReal+string(os.PathSeparator)) {
			return "", coded(4, fmt.Errorf("%q escapes its root via a symlinked parent", rel))
		}
		break
	}
	return joined, nil
}

func parseMode(s string) os.FileMode {
	if s == "" {
		return 0o600
	}
	v, err := strconv.ParseUint(s, 8, 32)
	if err != nil {
		return 0o600
	}
	// Mask to permission bits so a crafted manifest cannot set setuid/setgid/sticky.
	return os.FileMode(v) & 0o777
}

func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// saveToStore copies a working-tree file (A) into the project store (B),
// sealing the content (encrypted envelope unless doEncrypt is false).
func saveToStore(root, project, repo string, f ManagedFile, pass []byte, doEncrypt bool) error {
	src := filepath.Join(repo, f.Path)
	plain, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("%s does not exist in working tree", f.Path)
	}
	sealed, err := sealContent(plain, pass, doEncrypt, f.Path)
	if err != nil {
		return coded(4, fmt.Errorf("%s: %w", f.Path, err))
	}
	return containedWrite(root, filepath.Join("projects", project, "files", f.Path), sealed, 0o600)
}

// applyFromStore opens a stored file (B) into the working tree (A). The stored
// envelope is self-describing, so plain content needs no key.
func applyFromStore(root, project, repo string, f ManagedFile, pass []byte, force bool) error {
	src, err := safeJoin(projectFilesDir(root, project), f.Path)
	if err != nil {
		return err
	}
	if fi, e := os.Lstat(src); e == nil && fi.Mode()&os.ModeSymlink != 0 {
		return coded(4, fmt.Errorf("store entry %q is a symlink; refusing to read through it", f.Path))
	}
	sealed, err := os.ReadFile(src)
	if err != nil {
		return coded(3, fmt.Errorf("%s is not in the store for project %q (run: git-local-files save)", f.Path, project))
	}
	plain, err := openContent(sealed, pass, f.Path)
	if err != nil {
		return coded(4, fmt.Errorf("%s: %w", f.Path, err))
	}
	dst := filepath.Join(repo, f.Path)
	if fileExists(dst) && !force {
		// Only warn when the working tree is both newer AND genuinely differs;
		// a newer-but-identical file (e.g. just re-applied) is not a conflict.
		if newer, e := worktreeNewer(dst, src); e == nil && newer {
			if cur, e := os.ReadFile(dst); e == nil && !bytes.Equal(cur, plain) {
				fmt.Fprintf(os.Stderr, "warn: %s in the working tree is newer than the store; "+
					"keeping it (run 'git-local-files save' to capture, or 'git-local-files apply --force' to overwrite)\n", f.Path)
				return nil
			}
		}
	}
	return containedWrite(repo, f.Path, plain, parseMode(f.Mode))
}

// containedWrite writes data to anchor/rel, walking each path component and
// refusing to follow any symlink (leaf or directory) — so neither a malicious
// working tree nor a shared store can redirect a write outside its root.
func containedWrite(anchor, rel string, data []byte, mode os.FileMode) error {
	// Self-sufficient containment: reject an absolute or escaping rel here rather
	// than trusting callers to have validated it.
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return coded(4, fmt.Errorf("refusing unsafe path %q", rel))
	}
	cur := anchor
	parts := strings.Split(filepath.ToSlash(clean), "/")
	for i, p := range parts {
		if p == "" || p == "." {
			continue
		}
		cur = filepath.Join(cur, p)
		fi, err := os.Lstat(cur)
		switch {
		case err == nil:
			if fi.Mode()&os.ModeSymlink != 0 {
				return coded(4, fmt.Errorf("refusing to write through symlink %q", cur))
			}
			if i < len(parts)-1 && !fi.IsDir() {
				return coded(4, fmt.Errorf("%q is not a directory", cur))
			}
		case os.IsNotExist(err):
			if i < len(parts)-1 {
				if err := os.Mkdir(cur, 0o755); err != nil {
					return err
				}
			}
		default:
			return err
		}
	}
	if err := os.WriteFile(cur, data, mode); err != nil {
		return err
	}
	return os.Chmod(cur, mode)
}

func worktreeNewer(worktree, store string) (bool, error) {
	a, err := os.Stat(worktree)
	if err != nil {
		return false, err
	}
	b, err := os.Stat(store)
	if err != nil {
		return false, err
	}
	return a.ModTime().After(b.ModTime()), nil
}

// scaffold creates a working-tree file from its example, or an empty file.
func scaffold(repo string, f ManagedFile) error {
	dst := filepath.Join(repo, f.Path)
	if fileExists(dst) {
		return nil
	}
	mode := parseMode(f.Mode)
	if f.Example != "" {
		ex := filepath.Join(repo, f.Example)
		if fileExists(ex) {
			return copyFile(ex, dst, mode)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte{}, mode)
}

// listProjects walks the projects dir, returning nested ids (e.g.
// "github.com/Acme/api") by recursing into directories that hold a manifest.
func listProjects(root string) ([]string, error) {
	base := projectsDir(root)
	var out []string
	var walk func(rel string) error
	walk = func(rel string) error {
		dir := filepath.Join(base, rel)
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		isProject := fileExists(filepath.Join(dir, "manifest.json"))
		if isProject {
			out = append(out, filepath.ToSlash(rel))
			// keep recursing: a project id can be a prefix of a nested one.
		}
		for _, e := range entries {
			// Skip a project's own content dir, but not a path segment that
			// merely happens to be named "files" (e.g. an id like acme/files).
			if e.IsDir() && !(isProject && e.Name() == "files") {
				if err := walk(filepath.Join(rel, e.Name())); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk("."); err != nil {
		return nil, err
	}
	return out, nil
}

func cleanProject(root, project string) error {
	dir := projectStoreDir(root, project)
	if !fileExists(filepath.Join(dir, "manifest.json")) {
		return fmt.Errorf("no store for project %q", project)
	}
	// Remove only this project's own manifest + files, never a nested sibling
	// project that lives under the same prefix dir.
	if err := os.Remove(filepath.Join(dir, "manifest.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, "files")); err != nil {
		return err
	}
	// Prune now-empty dirs upward, stopping at the first non-empty one (e.g. a
	// nested project) and never above the projects root.
	base := projectsDir(root)
	for d := dir; strings.HasPrefix(d, base+string(os.PathSeparator)); d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			break
		}
	}
	return nil
}

func cleanAll(root string) error {
	return os.RemoveAll(projectsDir(root))
}
