package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"grove/internal/msg"
	"grove/internal/workspace"
)

func printLinkSecretsHelp(w io.Writer) {
	fmt.Fprint(w, msg.T("help.usage", msg.T("usage.link-secrets")))
	fmt.Fprint(w, msg.T("help.link_secrets"))
	fmt.Fprint(w, msg.T("help.flags"))
	fmt.Fprint(w, msg.T("help.flag_help"))
}

// cmdLinkSecrets links the secrets into a worktree created by the app. Meant as a SessionStart hook:
// it reads the "cwd" from the JSON on stdin (in the app CLAUDE_PROJECT_DIR is the main repo, not the worktree).
// It always exits 0 so a failing hook never blocks a session.
func cmdLinkSecrets(args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "-help") {
		printLinkSecretsHelp(os.Stdout)
		return nil
	}
	dir := ""
	if len(args) > 0 {
		dir = args[0]
	} else {
		// on a terminal there is no hook input: show the usage instead of waiting for stdin
		if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			printLinkSecretsHelp(os.Stdout)
			return nil
		}
		var in struct {
			Cwd string `json:"cwd"`
		}
		if data, err := io.ReadAll(os.Stdin); err == nil {
			_ = json.Unmarshal(data, &in)
		}
		dir = in.Cwd
	}
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	missing, err := workspace.LinkSecrets(dir)
	warnMissing(missing)
	if err != nil {
		fmt.Fprintln(os.Stderr, msg.T("out.link_secrets_failed", dir, err))
	}
	return nil
}
