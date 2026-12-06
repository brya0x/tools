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
	Repos []repo // orden de repos.txt = orden de merge de los PR
}

var repoNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Nombres que chocan con la estructura del workspace.
var reservedRepoNames = map[string]bool{"branches": true, ".secrets": true}

// parseRepos lee repos.txt: una línea "<nombre> <url-git>" por repo; # comenta.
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
			return nil, fmt.Errorf("repos.txt línea %d: se esperaba \"<nombre> <url-git>\"", i+1)
		}
		name, url := f[0], f[1]
		if !repoNameRe.MatchString(name) || reservedRepoNames[name] {
			return nil, fmt.Errorf("repos.txt línea %d: nombre de repo no válido %q", i+1, name)
		}
		if strings.HasPrefix(url, "-") {
			return nil, fmt.Errorf("repos.txt línea %d: url no válida %q", i+1, url)
		}
		if seen[name] {
			return nil, fmt.Errorf("repos.txt línea %d: repo %q repetido", i+1, name)
		}
		seen[name] = true
		out = append(out, repo{name, url})
	}
	if len(out) == 0 {
		return nil, errors.New("repos.txt no tiene ningún repo")
	}
	return out, nil
}

// openWorkspace sube desde dir hasta encontrar repos.txt (como hacía ws.sh).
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
			return nil, failf("no hay repos.txt en %s ni más arriba", dir)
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

// branchRepos devuelve los repos con worktree en bdir (en orden de repos.txt) y las entradas
// de bdir que no son worktrees de repos conocidos (se ignora .claude).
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
		// un worktree tiene un archivo .git (no carpeta)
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
