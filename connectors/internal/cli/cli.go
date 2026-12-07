// Package cli is the connectors command line: subcommands, flags, --json output and exit codes.
// Every user-facing text comes from package msg by key.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"connectors/internal/config"
	"connectors/internal/mcp"
	"connectors/internal/msg"
	"connectors/internal/secret"
	"connectors/internal/server"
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

func failf(key string, a ...any) error  { return &cliErr{exitFail, "error", msg.T(key, a...)} }
func usagef(key string, a ...any) error { return &cliErr{exitUsage, "usage", msg.T(key, a...)} }
func notImpl(key string) error          { return &cliErr{exitNotImpl, "not_implemented", msg.T(key)} }

// errHelp means --help was already printed; it is not a failure.
var errHelp = errors.New("help shown")

type command struct {
	summaryKey string
	run        func(args []string) error
}

var commands = map[string]command{
	"ls":     {"cmd.ls", cmdLs},
	"add":    {"cmd.add", cmdAdd},
	"secret": {"cmd.secret", cmdSecret},
	"serve":  {"cmd.serve", cmdServe},
	"rm":     {"cmd.rm", cmdRm},
}

// claudeMCP runs `claude mcp <args>` and returns its combined output. A variable so tests can fake it.
var claudeMCP = func(args ...string) (string, error) {
	out, err := exec.Command("claude", append([]string{"mcp"}, args...)...).CombinedOutput()
	return string(out), err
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
		fmt.Fprintln(os.Stderr, "connectors: "+ce.msg)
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
		fmt.Fprintf(w, "  %-8s %s\n", n, msg.T(commands[n].summaryKey))
	}
	fmt.Fprint(w, msg.T("help.top_footer"))
}

func wantsJSON(args []string) bool {
	for _, a := range args {
		if a == "--json" || a == "-json" {
			return true
		}
	}
	return false
}

// parseFlags reads the flags of a subcommand (only --json) and returns its positional arguments.
func parseFlags(name, usageKey string, args []string) ([]string, bool, error) {
	var asJSON bool
	fset := flag.NewFlagSet(name, flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	fset.BoolVar(&asJSON, "json", false, "")
	var pos []string
	for {
		if err := fset.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(os.Stdout, msg.T("help.usage", msg.T(usageKey)))
				fmt.Fprint(os.Stdout, msg.T("help.flags"), msg.T("help.flag_json"), msg.T("help.flag_help"))
				return nil, false, errHelp
			}
			return nil, false, usagef("err.bad_flag", err, name)
		}
		rest := fset.Args()
		if len(rest) == 0 {
			return pos, asJSON, nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

func emit(asJSON bool, v any, text func(w io.Writer)) error {
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	text(os.Stdout)
	return nil
}

func cmdLs(args []string) error {
	pos, asJSON, err := parseFlags("ls", "usage.ls", args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return usagef("err.usage", msg.T("usage.ls"))
	}
	out, err := claudeMCP("list")
	list := mcp.Parse(out)
	if len(list) == 0 {
		return failf("err.no_servers", strings.TrimSpace(out)+errText(err))
	}
	if cfg, err := config.Load(); err == nil {
		enrich(list, cfg)
	}
	return emit(asJSON, map[string]any{"connectors": list}, func(w io.Writer) {
		fmt.Fprint(w, msg.T("out.ls_header"))
		for _, e := range list {
			fmt.Fprintf(w, "%-11s %-10s %-25s %s\n", e.Status, e.Kind, e.Name, e.Target)
		}
	})
}

// enrich turns the entries that run `connectors serve <name>` for a connector in the config file into
// graphql entries: the target becomes the API URL and the secrets say which headers are stored.
func enrich(list []mcp.Entry, cfg config.File) {
	for i, e := range list {
		c, ok := cfg.Connectors[e.Name]
		if !ok || e.Kind != "stdio" || !strings.HasSuffix(e.Target, " serve "+e.Name) {
			continue
		}
		list[i].Kind, list[i].Target, list[i].Mutations = "graphql", c.URL, c.Mutations
		list[i].Secrets = []mcp.Secret{}
		for _, h := range c.Headers {
			list[i].Secrets = append(list[i].Secrets, mcp.Secret{Name: h, IsSet: secretExists(e.Name, h)})
		}
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return " (" + err.Error() + ")"
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func cmdAdd(args []string) error {
	if len(args) > 0 && args[0] == "graphql" {
		return cmdAddGraphql(args[1:])
	}
	// Everything after "--" is the stdio command, kept apart from the flags.
	var tail []string
	for i, a := range args {
		if a == "--" {
			args, tail = args[:i], args[i+1:]
			break
		}
	}
	for _, a := range args {
		for _, p := range []string{"--header", "-H", "--env", "-e"} {
			if a == p || strings.HasPrefix(a, p+"=") {
				return notImpl("err.secrets_not_built")
			}
		}
	}
	pos, asJSON, err := parseFlags("add", "usage.add", args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return usagef("err.usage", msg.T("usage.add"))
	}
	kind, name := pos[0], pos[1]
	if !nameRe.MatchString(name) {
		return usagef("err.bad_name", name)
	}
	var claudeArgs []string
	switch {
	case kind == "http" && len(pos) == 3 && len(tail) == 0:
		if !config.ValidURL(pos[2]) {
			return usagef("err.bad_url", pos[2])
		}
		claudeArgs = []string{"add", "--scope", "user", "--transport", "http", name, pos[2]}
	case kind == "stdio" && len(pos) == 2 && len(tail) > 0:
		claudeArgs = append([]string{"add", "--scope", "user", name, "--"}, tail...)
	default:
		return usagef("err.usage", msg.T("usage.add"))
	}
	if out, err := claudeMCP(claudeArgs...); err != nil {
		return failf("err.claude", strings.TrimSpace(out)+errText(err))
	}
	return emit(asJSON, map[string]any{"added": name, "kind": kind, "scope": "user"}, func(w io.Writer) {
		fmt.Fprint(w, msg.T("out.added", name, kind))
	})
}

// readSecret asks for a value on the controlling terminal with echo off. A variable so tests can fake it.
// It never reads stdin: a secret has to be typed by a person, not piped in.
var readSecret = func(prompt string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", failf("err.no_tty")
	}
	defer tty.Close()
	stty := func(flag string) { c := exec.Command("stty", flag); c.Stdin = tty; _ = c.Run() }
	stty("-echo") // before the prompt: a fast paste must not be echoed
	fmt.Fprint(tty, prompt)
	defer func() { stty("echo"); fmt.Fprintln(tty) }()
	line, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil && line == "" {
		return "", failf("err.no_tty")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// binaryPath is the connectors binary, symlinks resolved: the program the Keychain item is made to trust.
var binaryPath = func() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// Seams for the Keychain, so tests never touch it.
var (
	putSecret    = secret.Put
	secretExists = secret.Exists
	delSecret    = secret.Delete
)

// connector loads one graphql connector from the config file.
func connector(name string) (config.Connector, error) {
	f, err := config.Load()
	if err != nil {
		return config.Connector{}, failf("err.config", err)
	}
	c, ok := f.Connectors[name]
	if !ok {
		return c, failf("err.no_connector", name)
	}
	return c, nil
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func cmdAddGraphql(args []string) error {
	var url, mutations string
	var headers multi
	var asJSON bool
	fset := flag.NewFlagSet("add graphql", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	fset.StringVar(&url, "url", "", "")
	fset.StringVar(&mutations, "mutations", "block", "")
	fset.Var(&headers, "header", "")
	fset.BoolVar(&asJSON, "json", false, "")
	var pos []string
	for {
		if err := fset.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(os.Stdout, msg.T("help.usage", msg.T("usage.add")))
				return errHelp
			}
			return usagef("err.bad_flag", err, "add graphql")
		}
		if fset.NArg() == 0 {
			break
		}
		pos = append(pos, fset.Arg(0))
		args = fset.Args()[1:]
	}
	if len(pos) != 1 || url == "" {
		return usagef("err.usage", msg.T("usage.add"))
	}
	name := pos[0]
	switch {
	case !nameRe.MatchString(name):
		return usagef("err.bad_name", name)
	case !config.ValidURL(url):
		return usagef("err.bad_url", url)
	case mutations != "ask" && mutations != "block":
		return usagef("err.bad_mutations", mutations)
	}
	for _, h := range headers {
		if !nameRe.MatchString(h) {
			return usagef("err.bad_header", h)
		}
	}
	exe, err := binaryPath()
	if err != nil {
		return failf("err.claude", err)
	}
	f, err := config.Load()
	if err != nil {
		return failf("err.config", err)
	}
	if f.Connectors == nil {
		f.Connectors = map[string]config.Connector{}
	}
	f.Connectors[name] = config.Connector{Kind: "graphql", URL: url, Headers: headers, Mutations: mutations}
	if err := config.Save(f); err != nil {
		return failf("err.config", err)
	}
	out, err := claudeMCP("add", "--scope", "user", name, "--", exe, "serve", name)
	if err != nil && !strings.Contains(out, "already exists") {
		return failf("err.claude", strings.TrimSpace(out)+errText(err))
	}
	return emit(asJSON, map[string]any{"added": name, "kind": "graphql", "headers": headers, "mutations": mutations}, func(w io.Writer) {
		fmt.Fprint(w, msg.T("out.added", name, "graphql"))
		for _, h := range headers {
			fmt.Fprint(w, msg.T("out.next_secret", name, h))
		}
	})
}

func cmdServe(args []string) error {
	if len(args) != 1 || !nameRe.MatchString(args[0]) {
		return usagef("err.usage", msg.T("usage.serve"))
	}
	return server.Run(context.Background(), server.Default(args[0]), os.Stdin, os.Stdout)
}

func cmdRm(args []string) error {
	pos, asJSON, err := parseFlags("rm", "usage.rm", args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("err.usage", msg.T("usage.rm"))
	}
	name := pos[0]
	c, err := connector(name)
	if err != nil {
		return err
	}
	for _, h := range c.Headers {
		_ = delSecret(name, h) // already gone is fine
	}
	f, _ := config.Load()
	delete(f.Connectors, name)
	if err := config.Save(f); err != nil {
		return failf("err.config", err)
	}
	if out, err := claudeMCP("remove", name, "--scope", "user"); err != nil && !strings.Contains(out, "No MCP server found") {
		return failf("err.claude", strings.TrimSpace(out)+errText(err))
	}
	return emit(asJSON, map[string]any{"removed": name}, func(w io.Writer) { fmt.Fprint(w, msg.T("out.removed", name)) })
}

func cmdSecret(args []string) error {
	pos, asJSON, err := parseFlags("secret", "usage.secret", args)
	if err != nil {
		return err
	}
	if len(pos) < 2 || (pos[0] != "set" && pos[0] != "status") || (pos[0] == "set" && len(pos) != 3) {
		return usagef("err.usage", msg.T("usage.secret"))
	}
	name := pos[1]
	if !nameRe.MatchString(name) {
		return usagef("err.bad_name", name)
	}
	c, err := connector(name)
	if err != nil {
		return err
	}
	if pos[0] == "status" {
		headers := pos[2:]
		if len(headers) == 0 {
			headers = c.Headers
		}
		return secretStatus(asJSON, name, headers)
	}
	header := pos[2]
	known := false
	for _, h := range c.Headers {
		known = known || h == header
	}
	if !known {
		return failf("err.no_header", header, name)
	}
	origin, err := config.Origin(c.URL)
	if err != nil {
		return failf("err.config", err)
	}
	exe, err := binaryPath()
	if err != nil {
		return failf("err.keychain", err)
	}
	value, err := readSecret(msg.T("out.prompt", name+"/"+header, origin))
	if err != nil {
		return err
	}
	if value == "" {
		return failf("err.empty_secret")
	}
	if err := putSecret(name, header, origin, value, exe); err != nil {
		return failf("err.keychain", err)
	}
	return emit(asJSON, map[string]any{"stored": name + "/" + header, "origin": origin}, func(w io.Writer) {
		fmt.Fprint(w, msg.T("out.stored", name+"/"+header, origin))
	})
}

// secretStatus says which of a connector's secrets are stored. The Keychain is asked for attributes only,
// so it never reads a value and never prompts.
func secretStatus(asJSON bool, name string, headers []string) error {
	type row struct {
		Header string `json:"header"`
		IsSet  bool   `json:"isSet"`
	}
	rows := make([]row, 0, len(headers))
	for _, h := range headers {
		rows = append(rows, row{h, secretExists(name, h)})
	}
	return emit(asJSON, map[string]any{"name": name, "secrets": rows}, func(w io.Writer) {
		for _, r := range rows {
			state := msg.T("out.not_set")
			if r.IsSet {
				state = msg.T("out.is_set")
			}
			fmt.Fprint(w, msg.T("out.status_line", r.Header, state))
		}
	})
}
