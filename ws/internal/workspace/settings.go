package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WriteSettings writes the secrets lock: deny rules for the tools and a sandbox for everything
// that runs. allowWrite lists the extra writable paths (the .git of each repo in a branch, so
// commits work from the branch folder).
func WriteSettings(path, root string, allowWrite []string) error {
	secrets := filepath.Join(root, ".secrets")
	if allowWrite == nil {
		allowWrite = []string{}
	}
	s := map[string]any{
		"permissions": map[string]any{"deny": []string{
			"Read(**/.env*)", "Edit(**/.env*)",
			"Read(/" + secrets + "/**)", "Edit(/" + secrets + "/**)", // "//path" = absolute path in permission rules
		}},
		"sandbox": map[string]any{
			"enabled":                  true,
			"allowUnsandboxedCommands": false,
			"failIfUnavailable":        true,
			"filesystem": map[string]any{
				"denyRead":   []string{secrets},
				"allowWrite": allowWrite,
			},
		},
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
