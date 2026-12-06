package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func branchDir(w *workspace, branch string) string {
	return filepath.Join(w.Root, "branches", branch)
}

// addWorktree crea el worktree de branch en wt: rama local, rama de origin, o rama nueva desde
// el HEAD del checkout del repo. Si wt ya existe, no hace nada.
func addWorktree(repoDir, branch, wt string) (string, error) {
	if _, err := os.Stat(wt); err == nil {
		return "ya existía", nil
	}
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		return "", err
	}
	exists := func(ref string) bool {
		_, err := git(repoDir, "show-ref", "--verify", "--quiet", ref)
		return err == nil
	}
	switch {
	case exists("refs/heads/" + branch):
		_, err := git(repoDir, "worktree", "add", wt, branch)
		return "rama local", err
	case exists("refs/remotes/origin/" + branch):
		_, err := git(repoDir, "worktree", "add", "--track", "-b", branch, wt, "origin/"+branch)
		return "rama de origin", err
	default:
		_, err := git(repoDir, "worktree", "add", "-b", branch, wt)
		return "rama nueva desde HEAD", err
	}
}

type branchStep struct {
	Repo     string `json:"repo"`
	Worktree string `json:"worktree"`
	State    string `json:"state"`
}

// cmdBranch: branches/<rama>/ con un worktree por repo, secrets enlazados y bloqueo de la carpeta.
func cmdBranch(args []string) error {
	pos, o, err := parseCmd("branch", "branch <rama> <repo>...", args, false)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return usagef("uso: ws branch <rama> <repo>...")
	}
	branch, names := pos[0], pos[1:]
	if err := validBranch(branch); err != nil {
		return usagef("rama %q: %v", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := branchDir(w, branch)
	steps := []branchStep{}
	for _, n := range names {
		r, ok := w.find(n)
		if !ok {
			return failf("no hay repo %q en repos.txt", n)
		}
		repoDir := filepath.Join(w.Root, r.Name)
		if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
			return failf("%s no está clonado; ejecuta ws init", r.Name)
		}
		wt := filepath.Join(bdir, r.Name)
		state, err := addWorktree(repoDir, branch, wt)
		if err != nil {
			return failf("%s: %v", r.Name, err)
		}
		if err := linkSecrets(w.Root, wt); err != nil {
			return failf("secrets de %s: %v", r.Name, err)
		}
		steps = append(steps, branchStep{r.Name, wt, state})
	}
	repos, _, err := w.branchRepos(bdir)
	if err != nil {
		return err
	}
	allow := make([]string, 0, len(repos))
	for _, r := range repos {
		allow = append(allow, filepath.Join(w.Root, r.Name, ".git"))
	}
	if err := writeSettings(filepath.Join(bdir, ".claude", "settings.json"), w.Root, allow); err != nil {
		return err
	}
	return emit(o, map[string]any{"branch": branch, "dir": bdir, "repos": steps}, func(out io.Writer) {
		fmt.Fprintln(out, bdir)
		for _, s := range steps {
			fmt.Fprintf(out, "  %s (%s)\n", s.Repo, s.State)
		}
		fmt.Fprintln(out, "Abre una sesión en esa carpeta.")
	})
}

// cmdRm quita los worktrees (sin --force) y borra la carpeta. Si algo falla, no borra la carpeta.
func cmdRm(args []string) error {
	pos, o, err := parseCmd("rm", "rm <rama>", args, false)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("uso: ws rm <rama>")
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
	if !within(filepath.Join(w.Root, "branches"), bdir) {
		return usagef("la rama %q no apunta dentro de branches/", branch)
	}
	if _, err := os.Stat(bdir); err != nil {
		return failf("no existe la rama %s (carpeta %s)", branch, bdir)
	}
	repos, extra, err := w.branchRepos(bdir)
	if err != nil {
		return err
	}
	if len(extra) > 0 {
		return failf("%s tiene archivos que no son worktrees (%s); no borro nada, muévelos tú", bdir, strings.Join(extra, ", "))
	}
	// todo o nada: revisa todos los worktrees antes de quitar ninguno
	var dirty []string
	for _, r := range repos {
		if out, err := git(filepath.Join(bdir, r.Name), "status", "--porcelain"); err != nil {
			return failf("%s: %v", r.Name, err)
		} else if len(lines(out)) > 0 {
			dirty = append(dirty, fmt.Sprintf("%s (%d)", r.Name, len(lines(out))))
		}
	}
	if len(dirty) > 0 {
		return failf("cambios sin commit en %s; no quito nada. Haz commit o descarta tú, y reintenta", strings.Join(dirty, ", "))
	}
	removed := []string{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		if _, err := git(filepath.Join(w.Root, r.Name), "worktree", "remove", wt); err != nil {
			return failf("%s: no se pudo quitar el worktree. Quitados: [%s]. No borro la carpeta. Detalle: %v",
				r.Name, strings.Join(removed, ", "), err)
		}
		removed = append(removed, r.Name)
	}
	if err := os.RemoveAll(bdir); err != nil {
		return failf("worktrees quitados, pero no pude borrar %s: %v", bdir, err)
	}
	// quita las carpetas padre vacías (ramas con "/"), sin salir de branches/
	for p := filepath.Dir(bdir); within(filepath.Join(w.Root, "branches"), p); p = filepath.Dir(p) {
		if os.Remove(p) != nil {
			break
		}
	}
	return emit(o, map[string]any{"branch": branch, "removed": removed}, func(out io.Writer) {
		fmt.Fprintf(out, "rama %s eliminada; las ramas de git se quedan\n", branch)
	})
}
