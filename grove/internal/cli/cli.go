// Package cli is the grove command line: subcommands, flags, --json output and exit codes.
// Every user-facing text comes from package msg by key.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	"grove/internal/msg"
	"grove/internal/workspace"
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

// failf builds a failure (exit 1) from a message key.
func failf(key string, a ...any) error {
	return &cliErr{exitFail, "error", msg.T(key, a...)}
}

// usagef builds a usage error (exit 2) from a message key.
func usagef(key string, a ...any) error {
	return &cliErr{exitUsage, "usage", msg.T(key, a...)}
}

// badUsage reports wrong positional arguments, showing the command's usage line.
func badUsage(usageKey string) error {
	return usagef("err.usage", msg.T(usageKey))
}

// errHelp means --help was already printed; it is not a failure.
var errHelp = errors.New("help shown")

// cmdOpts holds the flags of a subcommand. Each command reads only the ones it declares.
type cmdOpts struct {
	json    bool
	dry     bool
	noSetup bool   // branch --no-setup
	branch  string // run/open --branch
}

type command struct {
	summaryKey string
	run        func(args []string) error
}

var commands = map[string]command{
	"init":         {"cmd.init", cmdInit},
	"branch":       {"cmd.branch", cmdBranch},
	"rm":           {"cmd.rm", cmdRm},
	"status":       {"cmd.status", cmdStatus},
	"push":         {"cmd.push", cmdPush},
	"pr":           {"cmd.pr", cmdPR},
	"install":      {"cmd.install", cmdInstall},
	"publish":      {"cmd.publish", cmdPublish},
	"link-secrets": {"cmd.link-secrets", cmdLinkSecrets},
	"run":          {"cmd.run", cmdRun},
	"open":         {"cmd.open", cmdOpen},
	"config":       {"cmd.config", cmdConfig},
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
		fmt.Fprintln(os.Stderr, "grove: "+ce.msg)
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
		return usagef("err.unknown_command", args[0])
	}
	if err := cmd.run(args[1:]); err != nil && !errors.Is(err, errHelp) {
		return err
	}
	return nil
}

func printTop(w io.Writer) {
	fmt.Fprint(w, msg.T("help.top"))
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "  %-13s %s\n", n, msg.T(commands[n].summaryKey))
	}
	fmt.Fprint(w, msg.T("help.top_footer"))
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
// usageKey is the message key of the command's usage line. extra names the command's own flags:
// "no-setup" (bool) and "branch" (string); each one has a help.flag_<name> key.
func parseCmd(name, usageKey string, args []string, dryRun bool, extra ...string) ([]string, cmdOpts, error) {
	var o cmdOpts
	fset := flag.NewFlagSet(name, flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	fset.BoolVar(&o.json, "json", false, "") // help text lives in msg (help.flag_*)
	if dryRun {
		fset.BoolVar(&o.dry, "dry-run", false, "")
	}
	for _, x := range extra {
		switch x {
		case "no-setup":
			fset.BoolVar(&o.noSetup, x, false, "")
		case "branch":
			fset.StringVar(&o.branch, x, "", "")
		}
	}
	var pos []string
	for {
		if err := fset.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				printHelp(os.Stdout, usageKey, dryRun, extra...)
				return nil, o, errHelp
			}
			return nil, o, usagef("err.bad_flag", err, name)
		}
		rest := fset.Args()
		if len(rest) == 0 {
			return pos, o, nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

func printHelp(w io.Writer, usageKey string, dryRun bool, extra ...string) {
	fmt.Fprint(w, msg.T("help.usage", msg.T(usageKey)))
	fmt.Fprint(w, msg.T("help.flags"))
	fmt.Fprint(w, msg.T("help.flag_json"))
	if dryRun {
		fmt.Fprint(w, msg.T("help.flag_dry_run"))
	}
	for _, x := range extra {
		switch x {
		case "no-setup":
			fmt.Fprint(w, msg.T("help.flag_no_setup"))
		case "branch":
			fmt.Fprint(w, msg.T("help.flag_branch"))
		}
	}
	fmt.Fprint(w, msg.T("help.flag_help"))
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

// line prints one message line (key + args) followed by a newline.
func line(w io.Writer, key string, a ...any) {
	fmt.Fprintln(w, msg.T(key, a...))
}

// openHere opens the workspace that contains the current directory.
func openHere() (*workspace.Workspace, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return workspace.Open(wd)
}

// branchArg validates the single <branch> argument shared by several commands.
func branchArg(pos []string, usageKey string) (string, error) {
	if len(pos) != 1 {
		return "", badUsage(usageKey)
	}
	if err := workspace.ValidBranch(pos[0]); err != nil {
		return "", usagef("err.bad_branch", pos[0], err)
	}
	return pos[0], nil
}
