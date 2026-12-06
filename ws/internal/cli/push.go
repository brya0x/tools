package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"ws/internal/git"
	"ws/internal/workspace"
)

type pushStep struct {
	Repo        string `json:"repo"`
	Result      string `json:"result"`      // pushed | dry_run
	Uncommitted int    `json:"uncommitted"` // uncommitted lines: NOT pushed
}

// cmdPush pushes the branch to origin in each repo, in repos.txt order. Stops at the first error.
func cmdPush(args []string) error {
	pos, o, err := parseCmd("push", "push <branch>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: ws push <branch> [--dry-run]")
	}
	branch := pos[0]
	if err := workspace.ValidBranch(branch); err != nil {
		return usagef("branch %q: %v", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return failf("no branch %s (folder %s): %v", branch, bdir, err)
	}
	steps := []pushStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		step := pushStep{Repo: r.Name}
		if out, err := git.Run(wt, "status", "--porcelain"); err == nil {
			step.Uncommitted = len(git.Lines(out))
		}
		gargs := []string{"push", "-u", "origin", branch}
		result := "pushed"
		if o.dry {
			gargs = append(gargs, "--dry-run")
			result = "dry_run"
		}
		if _, err := git.Run(wt, gargs...); err != nil {
			done := []string{}
			for _, s := range steps {
				done = append(done, s.Repo)
			}
			return failf("push of %s failed (already done: [%s]): %v", r.Name, strings.Join(done, ", "), err)
		}
		step.Result = result
		steps = append(steps, step)
	}
	return emit(o, map[string]any{"branch": branch, "repos": steps}, func(out io.Writer) {
		for _, s := range steps {
			fmt.Fprintf(out, "%s: %s\n", s.Repo, map[string]string{"pushed": "pushed", "dry_run": "dry run"}[s.Result])
			if s.Uncommitted > 0 {
				fmt.Fprintf(out, "  warning: %d uncommitted changes; not pushed\n", s.Uncommitted)
			}
		}
	})
}
