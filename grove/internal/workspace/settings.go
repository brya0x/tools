package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WriteSettings writes the secrets lock: deny rules for the tools and a sandbox for everything
// that runs. links are the paths that secrets are linked to (each [[secrets]] `to` in a clone of
// the branch): each one gets an exact deny rule, so that versioned .env* files stay usable by git.
// The whole .secrets/ folder is denied too. allowWrite lists the extra writable paths (the .git of
// each repo in a branch, so commits work from the branch folder).
func WriteSettings(path, root string, links, allowWrite []string) error {
	secrets := filepath.Join(root, ".secrets")
	if allowWrite == nil {
		allowWrite = []string{}
	}
	deny := []string{"Read(/" + secrets + "/**)", "Edit(/" + secrets + "/**)"} // "//path" = absolute path in permission rules
	for _, l := range links {
		deny = append(deny, "Read(/"+l+")", "Edit(/"+l+")")
	}
	s := map[string]any{
		"permissions": map[string]any{"deny": deny},
		"sandbox": map[string]any{
			"enabled":                  true,
			"allowUnsandboxedCommands": false,
			"failIfUnavailable":        true,
			"filesystem": map[string]any{
				"denyRead":   []string{secrets}, // the kernel follows links, so this also blocks reads through them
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
