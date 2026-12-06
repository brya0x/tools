// Package cli is the ws command line: subcommands, flags, --json output and exit codes.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"ws/internal/workspace"
)

// Exit codes: 0 ok, 1 failure, 2 usage, 3 not implemented.
const (
	exitFail    = 1
	exitUsage   = 2
	exitNotImpl = 3
)

// cliErr is an error with an exit code and a machine-readable code for --json.
type cliErr struct {
	exit int
	code string
	msg  string
}

func (e *cliErr) Error() string { return e.msg }

func failf(format string, a ...any) error {
	return &cliErr{exitFail, "error", fmt.Sprintf(format, a...)}
}

func usagef(format string, a ...any) error {
	return &cliErr{exitUsage, "usage", fmt.Sprintf(format, a...)}
}

// errHelp means --help was already printed; it is not a failure.
var errHelp = errors.New("help shown")

// cmdOpts holds the flags shared by subcommands.
type cmdOpts struct {
	json bool
	dry  bool
}

type command struct {
	summary string
	run     func(args []string) error
}

var commands = map[string]command{
	"init":         {"clone the repos in repos.txt and set up .secrets/, branches/, .gitignore and CLAUDE.md", cmdInit},
	"branch":       {"create branches/<branch>/ with one worktree per repo (new, local or origin branch)", cmdBranch},
	"rm":           {"remove a branch's worktrees and its folder (never forces)", cmdRm},
	"status":       {"branch, uncommitted changes, unpushed commits and PRs per repo; without a branch, lists branch folders and app worktrees", cmdStatus},
	"push":         {"push the branch to origin in each repo (git push -u)", cmdPush},
	"pr":           {"open one PR per repo, linked to each other, with the merge order", cmdPR},
	"install":      {"install dependencies of each repo in the branch (go, npm, pnpm, yarn, composer)", cmdInstall},
	"publish":      {"publish a library (STUB: publishing mechanism not decided yet)", cmdPublish},
	"link-secrets": {"link secrets into a worktree (SessionStart hook: reads cwd from stdin; always exit 0)", cmdLinkSecrets},
}

// Run executes the CLI with args (without the program name) and returns the process exit code.
func Run(args []string) int {
	err := dispatch(args)
	if err == nil {
		return 0
	}
	var ce *cliErr
	if !errors.As(err, &ce) {
		ce = &cliErr{exitFail, "error", err.Error()}
	}
	if wantsJSON(args) {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{"error": map[string]any{"code": ce.code, "message": ce.msg}})
	} else {
		fmt.Fprintln(os.Stderr, "ws: "+ce.msg)
	}
	return ce.exit
}

func dispatch(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printTop(os.Stdout)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return usagef("unknown command %q (see: ws --help)", args[0])
	}
	if err := cmd.run(args[1:]); err != nil && !errors.Is(err, errHelp) {
		return err
	}
	return nil
}

func printTop(w io.Writer) {
	fmt.Fprint(w, "usage: ws <command> [arguments] [--json]\n\ncommands:\n")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "  %-13s %s\n", n, commands[n].summary)
	}
	fmt.Fprint(w, "\nRun 'ws <command> --help' for its flags. --json gives machine-readable output (errors too).\n")
	fmt.Fprint(w, "Exit codes: 0 ok, 1 failure, 2 usage, 3 not implemented.\n")
}

// wantsJSON reports whether --json (or -json) appears anywhere in args.
func wantsJSON(args []string) bool {
	for _, a := range args {
		if a == "--json" || a == "-json" {
			return true
		}
	}
	return false
}

// parseCmd reads a subcommand's flags. Flags are accepted before or after positional arguments.
func parseCmd(name, usage string, args []string, dryRun bool) ([]string, cmdOpts, error) {
	var o cmdOpts
	fset := flag.NewFlagSet(name, flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	fset.BoolVar(&o.json, "json", false, "JSON output (for agents)")
	if dryRun {
		fset.BoolVar(&o.dry, "dry-run", false, "show what would happen, without doing it")
	}
	var pos []string
	for {
		if err := fset.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				printHelp(os.Stdout, usage, dryRun)
				return nil, o, errHelp
			}
			return nil, o, usagef("%v (see: ws %s --help)", err, name)
		}
		rest := fset.Args()
		if len(rest) == 0 {
			return pos, o, nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

func printHelp(w io.Writer, usage string, dryRun bool) {
	fmt.Fprintf(w, "usage: ws %s\n\nflags:\n", usage)
	fmt.Fprintf(w, "  --json      JSON output (for agents)\n")
	if dryRun {
		fmt.Fprintf(w, "  --dry-run   show what would happen, without doing it\n")
	}
	fmt.Fprintf(w, "  --help      show this help\n")
}

// emit writes the result: JSON when requested, otherwise the human text from text.
func emit(o cmdOpts, v any, text func(w io.Writer)) error {
	if o.json {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	text(os.Stdout)
	return nil
}

// openHere opens the workspace that contains the current directory.
func openHere() (*workspace.Workspace, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return workspace.Open(wd)
}
