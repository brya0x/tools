package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type prInfo struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	State  string `json:"state"`
	Title  string `json:"title"`
}

type repoStatus struct {
	Repo    string   `json:"repo"`
	Branch  string   `json:"branch"`
	Dirty   []string `json:"dirty"`
	Ahead   *int     `json:"ahead"` // commits sin subir; null si la rama no tiene upstream
	PRs     []prInfo `json:"prs"`
	Problem string   `json:"problem,omitempty"`
}

// repoStatusOf nunca falla el comando entero: un problema queda en Problem del repo.
func repoStatusOf(r repo, wt string) repoStatus {
	st := repoStatus{Repo: r.Name, Dirty: []string{}, PRs: []prInfo{}}
	b, err := git(wt, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		st.Problem = err.Error()
		return st
	}
	st.Branch = strings.TrimSpace(b)
	if out, err := git(wt, "status", "--porcelain"); err == nil {
		st.Dirty = append(st.Dirty, lines(out)...)
	}
	if out, err := git(wt, "rev-list", "--count", "@{u}..HEAD"); err == nil {
		n, _ := strconv.Atoi(strings.TrimSpace(out))
		st.Ahead = &n
	}
	out, err := capture(wt, "gh", "pr", "list", "--head", st.Branch, "--state", "all", "--json", "number,url,state,title")
	if err != nil {
		st.Problem = "gh: " + err.Error()
	} else if err := json.Unmarshal([]byte(out), &st.PRs); err != nil {
		st.Problem = "gh: respuesta inesperada"
	}
	return st
}

// cmdStatus: por repo, rama, cambios, commits sin subir y PR existente.
func cmdStatus(args []string) error {
	pos, o, err := parseCmd("status", "status [rama]", args, false)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return statusAll(o)
	}
	if len(pos) != 1 {
		return usagef("uso: ws status [rama]")
	}
	branch := pos[0]
	if err := validBranch(branch); err != nil {
		return usagef("rama %q: %v", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := branchDir(w, branch)
	repos, extra, err := w.branchRepos(bdir)
	if err != nil {
		return failf("no existe la rama %s (carpeta %s): %v", branch, bdir, err)
	}
	statuses := []repoStatus{}
	for _, r := range repos {
		statuses = append(statuses, repoStatusOf(r, filepath.Join(bdir, r.Name)))
	}
	return emit(o, map[string]any{"branch": branch, "dir": bdir, "repos": statuses, "extra": extra}, func(out io.Writer) {
		fmt.Fprintf(out, "rama %s (%s)\n", branch, bdir)
		for _, s := range statuses {
			fmt.Fprintf(out, "\n%s  [%s]\n", s.Repo, s.Branch)
			if len(s.Dirty) == 0 {
				fmt.Fprintln(out, "  cambios sin commit: ninguno")
			} else {
				fmt.Fprintf(out, "  cambios sin commit: %d\n", len(s.Dirty))
				for _, l := range s.Dirty {
					fmt.Fprintf(out, "    %s\n", l)
				}
			}
			if s.Ahead != nil {
				fmt.Fprintf(out, "  commits sin subir: %d\n", *s.Ahead)
			} else {
				fmt.Fprintln(out, "  commits sin subir: (sin upstream: aún no subida)")
			}
			if len(s.PRs) == 0 {
				fmt.Fprintln(out, "  PR: ninguno")
			}
			for _, p := range s.PRs {
				fmt.Fprintf(out, "  PR #%d %s %s\n", p.Number, p.State, p.URL)
			}
			if s.Problem != "" {
				fmt.Fprintf(out, "  aviso: %s\n", s.Problem)
			}
		}
		if len(extra) > 0 {
			fmt.Fprintf(out, "\nno son worktrees: %s\n", strings.Join(extra, ", "))
		}
	})
}

type appWorktree struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

// appWorktrees lista los worktrees que la app deja en <repo>/.claude/worktrees/ (no los de branches/).
func appWorktrees(w *workspace) []appWorktree {
	out := []appWorktree{}
	for _, r := range w.Repos {
		repoDir := filepath.Join(w.Root, r.Name)
		list, err := git(repoDir, "worktree", "list", "--porcelain")
		if err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(repoDir) // git informa rutas reales (p. ej. /private/var en macOS)
		if err != nil {
			continue
		}
		prefix := filepath.Join(real, ".claude", "worktrees") + string(filepath.Separator)
		var cur appWorktree
		flush := func() {
			if strings.HasPrefix(cur.Path, prefix) {
				out = append(out, appWorktree{r.Name, cur.Path, cur.Branch})
			}
			cur = appWorktree{}
		}
		for _, l := range lines(list) {
			switch {
			case strings.HasPrefix(l, "worktree "):
				flush()
				cur.Path = strings.TrimPrefix(l, "worktree ")
			case strings.HasPrefix(l, "branch "):
				cur.Branch = strings.TrimPrefix(strings.TrimPrefix(l, "branch "), "refs/heads/")
			}
		}
		flush()
	}
	return out
}

// branchFolders devuelve las carpetas de rama de branches/ (las que tienen .claude/settings.json).
func branchFolders(w *workspace) []string {
	base := filepath.Join(w.Root, "branches")
	var out []string
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == base || !d.IsDir() {
			return nil
		}
		if _, err := os.Stat(filepath.Join(p, ".claude", "settings.json")); err == nil {
			rel, _ := filepath.Rel(base, p)
			out = append(out, rel)
			return fs.SkipDir
		}
		return nil
	})
	return out
}

// statusAll muestra las ramas de branches/ y los worktrees que dejó la app, para limpiar.
func statusAll(o cmdOpts) error {
	w, err := openHere()
	if err != nil {
		return err
	}
	branches := branchFolders(w)
	app := appWorktrees(w)
	return emit(o, map[string]any{"branches": branches, "app_worktrees": app}, func(out io.Writer) {
		fmt.Fprintf(out, "ramas en branches/: %d\n", len(branches))
		for _, b := range branches {
			fmt.Fprintf(out, "  %s\n", b)
		}
		fmt.Fprintf(out, "worktrees de la app (.claude/worktrees/): %d\n", len(app))
		for _, a := range app {
			fmt.Fprintf(out, "  %s  [%s]  %s\n", a.Repo, a.Branch, a.Path)
		}
		if len(app) > 0 {
			fmt.Fprintln(out, "Limpieza: git -C <repo> worktree remove <ruta> (no fuerza nada); las ramas se borran a mano.")
		}
	})
}
