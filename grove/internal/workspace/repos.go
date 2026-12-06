package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"grove/internal/msg"
)

// Repo is one line of repos.txt.
type Repo struct{ Name, URL string }

// Workspace is a folder with repos.txt.
type Workspace struct {
	Root  string
	Repos []Repo // repos.txt order = PR merge order
}

var repoNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Names that clash with the workspace layout.
var reservedRepoNames = map[string]bool{"branches": true, ".secrets": true}

// ParseRepos reads repos.txt: one "<name> <git-url>" line per repo; # starts a comment.
func ParseRepos(src string) ([]Repo, error) {
	var out []Repo
	seen := map[string]bool{}
	for i, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Fields(t)
		if len(f) != 2 {
			return nil, msg.Err("err.repos_fields", i+1)
		}
		name, url := f[0], f[1]
		if !repoNameRe.MatchString(name) || reservedRepoNames[name] {
			return nil, msg.Err("err.repos_name", i+1, name)
		}
		if strings.HasPrefix(url, "-") {
			return nil, msg.Err("err.repos_url", i+1, url)
		}
		if seen[name] {
			return nil, msg.Err("err.repos_duplicate", i+1, name)
		}
		seen[name] = true
		out = append(out, Repo{name, url})
	}
	if len(out) == 0 {
		return nil, msg.Err("err.repos_empty")
	}
	return out, nil
}

// Open walks up from dir until it finds repos.txt (as ws.sh did).
func Open(dir string) (*Workspace, error) {
	for d := dir; ; {
		data, err := os.ReadFile(filepath.Join(d, "repos.txt"))
		if err == nil {
			repos, err := ParseRepos(string(data))
			if err != nil {
				return nil, err
			}
			return &Workspace{Root: d, Repos: repos}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(d)
		if parent == d {
			return nil, msg.Err("err.no_workspace", dir)
		}
		d = parent
	}
}

func (w *Workspace) Find(name string) (Repo, bool) {
	for _, r := range w.Repos {
		if r.Name == name {
			return r, true
		}
	}
	return Repo{}, false
}

// BranchRepos returns the repos with a worktree in bdir (in repos.txt order) and the entries of
// bdir that are not worktrees of known repos (.claude is ignored).
func (w *Workspace) BranchRepos(bdir string) ([]Repo, []string, error) {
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
	var out []Repo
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
