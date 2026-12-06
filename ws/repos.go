package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type repo struct{ Name, URL string }

type workspace struct {
	Root  string
	Repos []repo // repos.txt order = PR merge order
}

var repoNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Names that clash with the workspace layout.
var reservedRepoNames = map[string]bool{"branches": true, ".secrets": true}

// parseRepos reads repos.txt: one "<name> <git-url>" line per repo; # starts a comment.
func parseRepos(src string) ([]repo, error) {
	var out []repo
	seen := map[string]bool{}
	for i, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Fields(t)
		if len(f) != 2 {
			return nil, fmt.Errorf("repos.txt line %d: expected \"<name> <git-url>\"", i+1)
		}
		name, url := f[0], f[1]
		if !repoNameRe.MatchString(name) || reservedRepoNames[name] {
			return nil, fmt.Errorf("repos.txt line %d: invalid repo name %q", i+1, name)
		}
		if strings.HasPrefix(url, "-") {
			return nil, fmt.Errorf("repos.txt line %d: invalid url %q", i+1, url)
		}
		if seen[name] {
			return nil, fmt.Errorf("repos.txt line %d: duplicate repo %q", i+1, name)
		}
		seen[name] = true
		out = append(out, repo{name, url})
	}
	if len(out) == 0 {
		return nil, errors.New("repos.txt has no repos")
	}
	return out, nil
}

// openWorkspace walks up from dir until it finds repos.txt (as ws.sh did).
func openWorkspace(dir string) (*workspace, error) {
	for d := dir; ; {
		data, err := os.ReadFile(filepath.Join(d, "repos.txt"))
		if err == nil {
			repos, err := parseRepos(string(data))
			if err != nil {
				return nil, err
			}
			return &workspace{Root: d, Repos: repos}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(d)
		if parent == d {
			return nil, failf("no repos.txt in %s or any parent directory", dir)
		}
		d = parent
	}
}

func (w *workspace) find(name string) (repo, bool) {
	for _, r := range w.Repos {
		if r.Name == name {
			return r, true
		}
	}
	return repo{}, false
}

// branchRepos returns the repos with a worktree in bdir (in repos.txt order) and the entries of
// bdir that are not worktrees of known repos (.claude is ignored).
func (w *workspace) branchRepos(bdir string) ([]repo, []string, error) {
	entries, err := os.ReadDir(bdir)
	if err != nil {
		return nil, nil, err
	}
	have := map[string]bool{}
	extra := []string{}
	for _, e := range entries {
		n := e.Name()
		if n == ".claude" {
			continue
		}
		// a worktree has a .git file (not a folder)
		if _, err := os.Stat(filepath.Join(bdir, n, ".git")); err == nil {
			have[n] = true
		} else {
			extra = append(extra, n)
		}
	}
	var out []repo
	for _, r := range w.Repos {
		if have[r.Name] {
			out = append(out, r)
			delete(have, r.Name)
		}
	}
	for n := range have {
		extra = append(extra, n)
	}
	return out, extra, nil
}
