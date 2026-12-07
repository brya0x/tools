package cli

import (
	"io"
	"path/filepath"
	"strings"

	"grove/internal/git"
)

type pushStep struct {
	Repo        string `json:"repo"`
	Result      string `json:"result"`      // pushed | dry_run
	Uncommitted int    `json:"uncommitted"` // uncommitted lines: NOT pushed
}

// cmdPush pushes the branch to origin in each repo, in grove.toml order. Stops at the first error.
func cmdPush(args []string) error {
	pos, o, err := parseCmd("push", "usage.push", args, true)
	if err != nil {
		return err
	}
	branch, err := branchArg(pos, "usage.push")
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return failf("err.no_branch", branch, bdir, err)
	}
	steps := []pushStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		step := pushStep{Repo: r.Name}
		if out, err := git.Run(wt, "status", "--porcelain"); err == nil {
			step.Uncommitted = len(git.Lines(out))
		}
		gargs := []string{"push", "-u", "origin", branch}
		step.Result = "pushed"
		if o.dry {
			gargs = append(gargs, "--dry-run")
			step.Result = "dry_run"
		}
		if _, err := git.Run(wt, gargs...); err != nil {
			done := []string{}
			for _, s := range steps {
				done = append(done, s.Repo)
			}
			return failf("err.push", r.Name, strings.Join(done, ", "), err)
		}
		steps = append(steps, step)
	}
	return emit(o, map[string]any{"branch": branch, "repos": steps}, func(out io.Writer) {
		for _, s := range steps {
			if s.Result == "dry_run" {
				line(out, "out.push_dry_run", s.Repo)
			} else {
				line(out, "out.push_pushed", s.Repo)
			}
			if s.Uncommitted > 0 {
				line(out, "out.push_uncommitted", s.Uncommitted)
			}
		}
	})
}
