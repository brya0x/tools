package workspace

import (
	"os"
	"path/filepath"
	"strings"

	"grove/internal/msg"
)

// Workspace is the folder that holds grove.toml, with its loaded configuration.
type Workspace struct {
	Root string
	Config
}

// ParseRepos reads the legacy repos.txt: one "<name> <git-url>" line per repo; # starts a comment.
// Only `grove init` uses it, to convert the file to grove.toml.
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
		out = append(out, Repo{Name: name, URL: url})
	}
	if len(out) == 0 {
		return nil, msg.Err("err.repos_empty")
	}
	return out, nil
}

func (w *Workspace) Find(name string) (Repo, bool) {
	for _, r := range w.Repos {
		if r.Name == name {
			return r, true
		}
	}
	return Repo{}, false
}

// BranchRepos returns the repos with a clone in bdir (in grove.toml order) and the entries of
// bdir that are not clones of known repos (.claude and .grove are grove's own, so ignored).
func (w *Workspace) BranchRepos(bdir string) ([]Repo, []string, error) {
	entries, err := os.ReadDir(bdir)
	if err != nil {
		return nil, nil, err
	}
	have := map[string]bool{}
	extra := []string{}
	for _, e := range entries {
		n := e.Name()
		if n == ".claude" || n == ".grove" || n == ".branch" {
			continue
		}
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
