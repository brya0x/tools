package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"grove/internal/git"
)

// LinkSecrets links the files of <root>/.secrets/<repo>/ into the clone or worktree wt, at the
// same relative path, and adds them to .git/info/exclude so git ignores them. It never reads their
// contents. The clone is the parent of the common git dir (so app worktrees inside a clone work
// too), its folder name is the repo, and the workspace is found by walking up to grove.toml.
// Folders outside a workspace, or clones of repos not in grove.toml, are left alone.
func LinkSecrets(wt string) error {
	common, err := git.Run(wt, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	common = strings.TrimSpace(common)
	clone := filepath.Dir(common)
	w, err := Open(clone)
	if err != nil {
		return nil
	}
	name := filepath.Base(clone)
	if _, ok := w.Find(name); !ok {
		return nil
	}
	src := filepath.Join(w.Root, ".secrets", name)
	if _, err := os.Stat(src); err != nil {
		return nil
	}
	exclude := filepath.Join(common, "info", "exclude")
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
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
		dst := filepath.Join(wt, rel)
		if _, err := os.Lstat(dst); err == nil {
			return nil // already exists (file or link): never overwritten
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.Symlink(p, dst); err != nil {
			return err
		}
		if _, err := git.Run(wt, "check-ignore", "-q", rel); err != nil { // not ignored: hide it from git
			return AppendLine(exclude, "/"+filepath.ToSlash(rel))
		}
		return nil
	})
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
