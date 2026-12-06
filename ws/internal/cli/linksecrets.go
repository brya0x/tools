package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"ws/internal/workspace"
)

const linkSecretsUsage = `usage: ws link-secrets [folder]

Links the secrets of a worktree. Meant as a SessionStart hook: with no folder it reads
the "cwd" field from the hook's JSON on stdin. Always exits 0; errors go to stderr.

flags:
  --help      show this help
`

// cmdLinkSecrets links the secrets into a worktree created by the app. Meant as a SessionStart hook:
// it reads the "cwd" from the JSON on stdin (in the app CLAUDE_PROJECT_DIR is the main repo, not the worktree).
// It always exits 0 so a failing hook never blocks a session.
func cmdLinkSecrets(args []string) error {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "-help") {
		fmt.Fprint(os.Stdout, linkSecretsUsage)
		return nil
	}
	dir := ""
	if len(args) > 0 {
		dir = args[0]
	} else {
		// on a terminal there is no hook input: show the usage instead of waiting for stdin
		if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
			fmt.Fprint(os.Stdout, linkSecretsUsage)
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
	if err := workspace.LinkSecrets(dir); err != nil {
		fmt.Fprintf(os.Stderr, "ws link-secrets: %s: %v\n", dir, err)
	}
	return nil
}
