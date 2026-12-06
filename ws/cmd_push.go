package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

type pushStep struct {
	Repo        string `json:"repo"`
	Result      string `json:"result"`
	Uncommitted int    `json:"uncommitted"` // líneas sin commit: NO se suben
}

// cmdPush sube la rama a origin en cada repo, en orden de repos.txt. Se para en el primer error.
func cmdPush(args []string) error {
	pos, o, err := parseCmd("push", "push <rama>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("uso: ws push <rama> [--dry-run]")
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
	repos, _, err := w.branchRepos(bdir)
	if err != nil {
		return failf("no existe la rama %s (carpeta %s): %v", branch, bdir, err)
	}
	steps := []pushStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		step := pushStep{Repo: r.Name}
		if out, err := git(wt, "status", "--porcelain"); err == nil {
			step.Uncommitted = len(lines(out))
		}
		gargs := []string{"push", "-u", "origin", branch}
		result := "subido"
		if o.dry {
			gargs = append(gargs, "--dry-run")
			result = "simulado"
		}
		if _, err := git(wt, gargs...); err != nil {
			done := []string{}
			for _, s := range steps {
				done = append(done, s.Repo)
			}
			return failf("push de %s falló (ya estaban: [%s]): %v", r.Name, strings.Join(done, ", "), err)
		}
		step.Result = result
		steps = append(steps, step)
	}
	return emit(o, map[string]any{"branch": branch, "repos": steps}, func(out io.Writer) {
		for _, s := range steps {
			fmt.Fprintf(out, "%s: %s\n", s.Repo, s.Result)
			if s.Uncommitted > 0 {
				fmt.Fprintf(out, "  aviso: %d cambios sin commit; no se suben\n", s.Uncommitted)
			}
		}
	})
}
