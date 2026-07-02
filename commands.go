package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func storeLabel(store string) string {
	if store == "" {
		return "local"
	}
	return store
}

// resolveProject loads the authoritative project for commands that operate on an
// existing project. Resolution: explicit positional > cwd's .glf > derived
// identity. The store's manifest.json is authoritative; .glf is a cache that is
// refreshed from it when present.
func resolveProject(explicit string) (root, repo string, man *Manifest, err error) {
	repo, e := repoTop()
	if e != nil {
		return "", "", nil, coded(2, e)
	}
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
		// No explicit target and no cache. Try to derive from a remote; if there
		// is no identity at all the repo was never init'd here — direct the user
		// to init (exit 3) rather than surface the raw "pass --name" error.
		if id, e := resolveIdentity(""); e == nil {
			project = id
		} else {
			return root, repo, nil, coded(3, fmt.Errorf("no project (run: git-local-files init)"))
		}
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

// initIdentity decides the project key for `init`: explicit --name, else the
// identity already cached in .glf (so re-running init is stable even if origin
// changed since), else the normalized origin remote. There is no path fallback,
// so a remote-less repo with no cache must pass --name.
func initIdentity(name string, glf *Manifest) (string, error) {
	if name != "" {
		return name, nil
	}
	if glf != nil && glf.Project != "" {
		return glf.Project, nil
	}
	return resolveIdentity("")
}

func cmdInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	name := fs.String("name", "", "explicit project identity")
	store := fs.String("store", "", "store backend URL (default: local)")
	plain := fs.Bool("plain", false, "store contents unencrypted")
	fs.Parse(args)
	// Encryption is "decided once" at first init, like identity and store. Only
	// an explicit --plain may conflict with an existing project; a bare init
	// adopts whatever was decided. flag defaults are not user intent.
	plainSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "plain" {
			plainSet = true
		}
	})

	repo, err := repoTop()
	if err != nil {
		return coded(2, err)
	}
	// Best-effort .glf cache: identity is "decided once at init", so an existing
	// cache wins over a (possibly later-changed) origin remote. nil if absent or
	// unreadable — the store manifest remains authoritative below.
	var glf *Manifest
	if m, e := loadManifest(patchrcPath(repo)); e == nil {
		glf = m
	}
	project, err := initIdentity(*name, glf)
	if err != nil {
		return coded(2, err)
	}
	if unsafeRelPath(project) {
		return coded(2, fmt.Errorf("unsafe project id %q", project))
	}
	storeArg := canonStore(*store)
	// Adopt the cached store when --store is omitted, so a cached project resolves
	// to its real store rather than the default. Gate on the cache being for THIS
	// project: a different explicit --name must not inherit another project's store.
	if storeArg == "" && glf != nil && glf.Store != "" && project == glf.Project {
		storeArg = glf.Store
	}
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
		if plainSet && *plain != (existing.Encrypt == "plain") {
			return coded(2, fmt.Errorf("project %q already exists with encrypt=%q; --plain=%v conflicts", project, existing.Encrypt, *plain))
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
