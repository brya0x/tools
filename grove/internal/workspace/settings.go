package workspace

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// WriteSettings writes the secrets lock: deny rules for the tools and a sandbox for everything
// that runs. worktrees are the checkouts the settings cover: each link LinkSecrets makes in them
// gets an exact deny rule, so versioned .env* files stay usable by git. allowWrite lists the
// extra writable paths (the .git of each repo in a branch, so commits work from the branch folder).
func WriteSettings(path, root string, worktrees, allowWrite []string) error {
	secrets := filepath.Join(root, ".secrets")
	if allowWrite == nil {
		allowWrite = []string{}
	}
	deny := []string{"Read(/" + secrets + "/**)", "Edit(/" + secrets + "/**)"} // "//path" = absolute path in permission rules
	for _, wt := range worktrees {
		links, err := SecretLinks(root, wt)
		if err != nil {
			return err
		}
		for _, l := range links {
			deny = append(deny, "Read(/"+l+")", "Edit(/"+l+")")
		}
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

// SecretLinks returns the paths in wt where LinkSecrets places the files of
// <root>/.secrets/<base of wt>/. It lists names only and never reads contents.
func SecretLinks(root, wt string) ([]string, error) {
	src := filepath.Join(root, ".secrets", filepath.Base(wt))
	var links []string
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		links = append(links, filepath.Join(wt, rel))
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return links, err
}
