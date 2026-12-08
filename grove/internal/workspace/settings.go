package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WriteSettings writes the secrets lock: deny rules for Claude's Read and Edit tools. There is no sandbox: it
// slowed the work down (git push and gh could not reach the Keychain or macOS certificates), so a Bash command
// can read .secrets/. links are the paths that secrets are linked to (each [[secrets]] `to` in a clone of the
// branch): each one gets an exact deny rule, so that versioned .env* files stay usable by git.
// The whole .secrets/ folder is denied too.
func WriteSettings(path, root string, links []string) error {
	secrets := filepath.Join(root, ".secrets")
	deny := []string{"Read(/" + secrets + "/**)", "Edit(/" + secrets + "/**)"} // "//path" = absolute path in permission rules
	for _, l := range links {
		deny = append(deny, "Read(/"+l+")", "Edit(/"+l+")")
	}
	s := map[string]any{"permissions": map[string]any{"deny": deny}}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
