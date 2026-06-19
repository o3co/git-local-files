package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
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
