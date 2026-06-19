package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"
)

const usage = `git-local-files — local environment-file manager

Usage:
  git-local-files init                       establish project (identity, git wiring, settings)
       [--name ID] [--store URL] [--plain]
  git-local-files add  <file>...             register file(s): scaffold, wire git, copy to store
  git-local-files rm   <file>... [--purge]   unregister file(s); --purge also deletes the file
  git-local-files apply [project] [--force]  B -> A: copy store into the working tree
  git-local-files save  [project]            A -> B: copy working tree into the store
  git-local-files clean [project] [--store URL] [--yes]
  git-local-files list  [--store URL]

Env:
  GLF_HOME   override the local store location (default: $XDG_DATA_HOME/glf)
  GLF_KEY    passphrase for at-rest encryption (else prompted)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	args := os.Args[2:]
	var err error
	switch os.Args[1] {
	case "init":
		err = cmdInit(args)
	case "add":
		err = cmdAdd(args)
	case "rm":
		err = cmdRm(args)
	case "apply":
		err = cmdApply(args)
	case "save":
		err = cmdSave(args)
	case "clean":
		err = cmdClean(args)
	case "list":
		err = cmdList(args)
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(exitCode(err))
	}
}

type codedError struct {
	code int
	err  error
}

func (e codedError) Error() string { return e.err.Error() }
func coded(code int, err error) error {
	if err == nil {
		return nil
	}
	return codedError{code, err}
}
func exitCode(err error) int {
	if c, ok := err.(codedError); ok {
		return c.code
	}
	return 1
}

// parseArgs lets positionals appear before flags (Go's flag pkg stops at the
// first positional). It pops leading non-flag tokens, parses the flag tail,
// then re-appends any trailing positionals.
func parseArgs(fs *flag.FlagSet, args []string) []string {
	var pos []string
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		pos = append(pos, args[0])
		args = args[1:]
	}
	fs.Parse(args)
	return append(pos, fs.Args()...)
}

func firstArg(a []string) string {
	if len(a) > 0 {
		return a[0]
	}
	return ""
}

func storeLabel(store string) string {
	if store == "" {
		return "local"
	}
	return store
}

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

// zero wipes a byte slice (best-effort passphrase hygiene); tolerates nil.
func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// passphraseFor returns the key only when the project is encrypted.
func passphraseFor(man *Manifest, confirm bool) ([]byte, error) {
	if !encryptOn(man) {
		return nil, nil
	}
	return getKey(confirm)
}

// getKey reads the passphrase from GLF_KEY, else prompts with no-echo input.
func getKey(confirm bool) ([]byte, error) {
	if v := os.Getenv("GLF_KEY"); v != "" {
		return []byte(v), nil
	}
	fmt.Fprint(os.Stderr, "passphrase: ")
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, err
	}
	if confirm {
		fmt.Fprint(os.Stderr, "confirm passphrase: ")
		pw2, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return nil, err
		}
		if string(pw) != string(pw2) {
			return nil, fmt.Errorf("passphrases do not match")
		}
	}
	return pw, nil
}

// resolveProject loads the authoritative project for commands that operate on an
// existing project. Resolution: explicit positional > cwd's .glf > derived
// identity. The store's manifest.json is authoritative; .glf is a cache that is
// refreshed from it when present.
func resolveProject(explicit string) (root, repo string, man *Manifest, err error) {
	repo = repoRoot()
	var glf *Manifest
	if m, e := loadManifest(patchrcPath(repo)); e == nil {
		glf = m
	}
	project, storeURL := explicit, ""
	if glf != nil {
		if project == "" {
			project = glf.Project
		}
		storeURL = glf.Store
	}
	if project == "" {
		project = resolveIdentity("")
	}
	if unsafeRelPath(project) {
		return "", repo, nil, coded(2, fmt.Errorf("unsafe project id %q", project))
	}
	root, perr := parseStore(storeURL)
	if perr != nil {
		return "", repo, nil, coded(4, perr)
	}
	if m, e := loadManifest(manifestPath(root, project)); e == nil {
		_ = saveManifest(patchrcPath(repo), m) // refresh cache from the authority
		return root, repo, m, nil
	}
	// Fall back to the .glf cache only for the derived (non-explicit) project of
	// this repo; an explicit project that is missing must fail, not silently
	// resolve to the current repo's project.
	if explicit == "" && glf != nil && glf.Project == project {
		return root, repo, glf, nil
	}
	return root, repo, nil, coded(3, fmt.Errorf("no project %q in store (run: git-local-files init)", project))
}

// canonStore makes a bare relative local --store absolute so the cached value
// resolves the same from any subdirectory; URLs and the empty default are kept.
func canonStore(s string) string {
	if s == "" || strings.Contains(s, "://") {
		return s
	}
	if abs, err := filepath.Abs(s); err == nil {
		return abs
	}
	return s
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	name := fs.String("name", "", "explicit project identity")
	store := fs.String("store", "", "store backend URL (default: local)")
	plain := fs.Bool("plain", false, "store contents unencrypted")
	fs.Parse(args)

	repo := repoRoot()
	project := resolveIdentity(*name)
	if unsafeRelPath(project) {
		return coded(2, fmt.Errorf("unsafe project id %q", project))
	}
	storeArg := canonStore(*store)
	root, err := parseStore(storeArg)
	if err != nil {
		return coded(4, err)
	}
	mode := defaultEncrypt
	if *plain {
		mode = "plain"
	}

	// Non-destructive: adopt an existing store manifest rather than clobber it.
	// Only a genuinely-absent manifest takes the fresh-init path; a present but
	// unreadable one (bad JSON, failed validation) aborts so it is never lost.
	existing, e := loadManifest(manifestPath(root, project))
	if e != nil && !os.IsNotExist(e) {
		return coded(4, fmt.Errorf("read existing manifest for %q: %w", project, e))
	}
	if e == nil {
		if *plain != (existing.Encrypt == "plain") {
			return coded(2, fmt.Errorf("project %q already exists with encrypt=%q; --plain conflicts", project, existing.Encrypt))
		}
		if storeArg != "" && existing.Store != "" && existing.Store != storeArg {
			return coded(2, fmt.Errorf("project %q already exists with store %q", project, existing.Store))
		}
		changed := false
		if storeArg != "" && existing.Store != storeArg {
			existing.Store, changed = storeArg, true
		}
		existing.Project = project
		if changed {
			if err := saveManifest(manifestPath(root, project), existing); err != nil {
				return err
			}
		}
		if err := saveManifest(patchrcPath(repo), existing); err != nil {
			return err
		}
		if err := wireGit(repo, existing.paths()); err != nil {
			return err
		}
		fmt.Printf("adopted existing project %q (%d file(s)); run 'git-local-files apply' to materialize\n", project, len(existing.Files))
		return nil
	}

	man := &Manifest{Project: project, Encrypt: mode}
	if storeArg != "" {
		man.Store = storeArg
	}
	if err := saveManifest(manifestPath(root, project), man); err != nil {
		return err
	}
	if err := saveManifest(patchrcPath(repo), man); err != nil {
		return err
	}
	if err := wireGit(repo, man.paths()); err != nil {
		return err
	}
	fmt.Printf("initialized project %q (store: %s, encrypt: %s)\n", project, storeLabel(storeArg), mode)
	return nil
}

func cmdAdd(args []string) error {
	if len(args) == 0 {
		return coded(2, fmt.Errorf("add: need at least one file"))
	}
	// Validate every path up front so a later unsafe arg cannot leave earlier
	// files half-written to the store.
	for _, f := range args {
		if unsafeRelPath(f) {
			return coded(2, fmt.Errorf("unsafe path %q", f))
		}
	}
	root, repo, man, err := resolveProject("")
	if err != nil {
		return err
	}
	pass, err := passphraseFor(man, true)
	if err != nil {
		return coded(4, err)
	}
	defer zero(pass)
	enc := encryptOn(man)
	added := 0
	for _, f := range args {
		mf := ManagedFile{Path: f}
		if strings.HasSuffix(f, ".local") {
			mf.Example = strings.TrimSuffix(f, ".local") + ".example"
		}
		if man.addOrUpdate(mf) {
			added++
		}
		stored := man.find(f)
		if err := scaffold(repo, stored); err != nil {
			return err
		}
		if err := saveToStore(root, man.Project, repo, stored, pass, enc); err != nil {
			return err
		}
	}
	if err := saveManifest(manifestPath(root, man.Project), man); err != nil {
		return err
	}
	if err := saveManifest(patchrcPath(repo), man); err != nil {
		return err
	}
	if err := wireGit(repo, man.paths()); err != nil {
		return err
	}
	fmt.Printf("registered %d new file(s); project %q manages %d\n", added, man.Project, len(man.Files))
	return nil
}

func cmdRm(args []string) error {
	fs := flag.NewFlagSet("rm", flag.ExitOnError)
	purge := fs.Bool("purge", false, "also delete the working-tree file")
	files := parseArgs(fs, args)
	if len(files) == 0 {
		return coded(2, fmt.Errorf("rm: need at least one file"))
	}
	for _, f := range files {
		if unsafeRelPath(f) {
			return coded(2, fmt.Errorf("unsafe path %q", f))
		}
	}
	root, repo, man, err := resolveProject("")
	if err != nil {
		return err
	}
	for _, f := range files {
		man.remove(f)
		if err := os.Remove(filepath.Join(projectFilesDir(root, man.Project), f)); err != nil && !os.IsNotExist(err) {
			return coded(4, fmt.Errorf("remove store copy of %s: %w", f, err))
		}
		if *purge {
			if err := os.Remove(filepath.Join(repo, f)); err != nil && !os.IsNotExist(err) {
				return coded(1, fmt.Errorf("remove %s: %w", f, err))
			}
		}
	}
	if err := saveManifest(manifestPath(root, man.Project), man); err != nil {
		return err
	}
	if err := saveManifest(patchrcPath(repo), man); err != nil {
		return err
	}
	if err := wireGit(repo, man.paths()); err != nil {
		return err
	}
	fmt.Printf("removed %d file(s) from project %q\n", len(files), man.Project)
	return nil
}

func cmdApply(args []string) error {
	fs := flag.NewFlagSet("apply", flag.ExitOnError)
	force := fs.Bool("force", false, "overwrite working tree even if newer")
	pos := parseArgs(fs, args)
	root, repo, man, err := resolveProject(firstArg(pos))
	if err != nil {
		return err
	}
	pass, err := passphraseFor(man, false)
	if err != nil {
		return coded(4, err)
	}
	defer zero(pass)
	for _, mf := range man.Files {
		if err := applyFromStore(root, man.Project, repo, mf, pass, *force); err != nil {
			return err
		}
	}
	fmt.Printf("applied %d file(s) for project %q\n", len(man.Files), man.Project)
	return nil
}

func cmdSave(args []string) error {
	fs := flag.NewFlagSet("save", flag.ExitOnError)
	pos := parseArgs(fs, args)
	root, repo, man, err := resolveProject(firstArg(pos))
	if err != nil {
		return err
	}
	pass, err := passphraseFor(man, true)
	if err != nil {
		return coded(4, err)
	}
	defer zero(pass)
	enc := encryptOn(man)
	for _, mf := range man.Files {
		if err := saveToStore(root, man.Project, repo, mf, pass, enc); err != nil {
			return err
		}
	}
	fmt.Printf("saved %d file(s) to store for project %q\n", len(man.Files), man.Project)
	return nil
}

func cmdClean(args []string) error {
	fs := flag.NewFlagSet("clean", flag.ExitOnError)
	yes := fs.Bool("yes", false, "do not prompt")
	store := fs.String("store", "", "target store (default: local)")
	pos := parseArgs(fs, args)
	root, err := parseStore(*store)
	if err != nil {
		return coded(4, err)
	}
	target := firstArg(pos)
	if target != "" && unsafeRelPath(target) {
		return coded(2, fmt.Errorf("unsafe project id %q", target))
	}
	if target == "" {
		// Wiping every project is destructive enough to require an explicit flag,
		// not just a y/N prompt that a mistyped command could satisfy.
		if !*yes {
			return coded(2, fmt.Errorf("clean with no project wipes ALL projects; pass --yes to confirm"))
		}
		return cleanAll(root)
	}
	if !*yes {
		fmt.Printf("This will wipe the store (%s) for project %q. Continue? [y/N] ", storeLabel(*store), target)
		r := bufio.NewReader(os.Stdin)
		line, _ := r.ReadString('\n')
		if !strings.EqualFold(strings.TrimSpace(line), "y") {
			fmt.Println("aborted")
			return nil
		}
	}
	if err := cleanProject(root, target); err != nil {
		return coded(3, err)
	}
	return nil
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	store := fs.String("store", "", "target store (default: local)")
	fs.Parse(args)
	root, err := parseStore(*store)
	if err != nil {
		return coded(4, err)
	}
	projects, err := listProjects(root)
	if err != nil {
		return err
	}
	if len(projects) == 0 {
		fmt.Println("no projects in store")
		return nil
	}
	for _, p := range projects {
		m, err := loadManifest(manifestPath(root, p))
		if err != nil {
			fmt.Printf("%s\t(unreadable manifest)\n", p)
			continue
		}
		fmt.Printf("%s  [%s]\n", p, effectiveEncrypt(m))
		for _, f := range m.Files {
			fmt.Printf("  %-20s mode=%s\n", f.Path, f.Mode)
		}
	}
	return nil
}
