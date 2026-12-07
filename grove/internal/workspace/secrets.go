package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"grove/internal/git"
)

// LinkSecrets links the [[secrets]] of grove.toml that belong to the clone (or app worktree) wt: a
// symlink from <root>/.secrets/<file> to wt/<to>, and <to> is added to .git/info/exclude when git does
// not ignore it. It never overwrites what is at <to> and never reads the secret. It returns the <to>
// paths whose source file is missing (they are not linked). The clone is the parent of the common
// git dir (so app worktrees inside a clone work too), its folder name is the repo, and the workspace
// is found by walking up to grove.toml. Folders outside a workspace, or clones of repos not in
// grove.toml, are left alone.
func LinkSecrets(wt string) (missing []string, err error) {
	common, err := git.Run(wt, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	common = strings.TrimSpace(common)
	clone := filepath.Dir(common)
	w, err := Open(clone)
	if err != nil {
		return nil, nil
	}
	name := filepath.Base(clone)
	if _, ok := w.Find(name); !ok {
		return nil, nil
	}
	exclude := filepath.Join(common, "info", "exclude")
	for _, sc := range w.SecretsOf(name) {
		src := w.SecretSource(sc)
		if _, err := os.Stat(src); err != nil {
			missing = append(missing, sc.To)
			continue
		}
		dst := filepath.Join(wt, sc.To)
		if _, err := os.Lstat(dst); err == nil {
			continue // already there (file or link): never overwritten
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return missing, err
		}
		if err := os.Symlink(src, dst); err != nil {
			return missing, err
		}
		if _, err := git.Run(wt, "check-ignore", "-q", sc.To); err != nil { // not ignored: hide it from git
			if err := AppendLine(exclude, "/"+filepath.ToSlash(sc.To)); err != nil {
				return missing, err
			}
		}
	}
	return missing, nil
}

// SecretSource is the file of .secrets/ that a secret links to.
func (w *Workspace) SecretSource(s Secret) string {
	return filepath.Join(w.Root, ".secrets", s.File)
}

// AppendLine appends line to file unless it is already an exact line; creates the file if missing.
func AppendLine(file, line string) error {
	data, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, l := range strings.Split(string(data), "\n") {
		if l == line {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	text := line + "\n"
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		text = "\n" + text
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}
