package cli

import (
	"io"
	"os"
	"path/filepath"

	"grove/internal/workspace"
)

type branchStep struct {
	Repo     string `json:"repo"`
	Worktree string `json:"worktree"`
	State    string `json:"state"` // local | remote | new | existing
}

// cmdBranch creates branches/<branch>/ with one worktree per repo, links secrets and writes the lock.
func cmdBranch(args []string) error {
	pos, o, err := parseCmd("branch", "usage.branch", args, false)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return badUsage("usage.branch")
	}
	branch, names := pos[0], pos[1:]
	if err := workspace.ValidBranch(branch); err != nil {
		return usagef("err.bad_branch", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	steps := []branchStep{}
	for _, n := range names {
		r, ok := w.Find(n)
		if !ok {
			return failf("err.no_repo", n)
		}
		repoDir := filepath.Join(w.Root, r.Name)
		if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
			return failf("err.not_cloned", r.Name)
		}
		wt := filepath.Join(bdir, r.Name)
		state, err := workspace.AddWorktree(repoDir, branch, wt)
		if err != nil {
			return failf("err.repo", r.Name, err)
		}
		if err := workspace.LinkSecrets(wt); err != nil {
			return failf("err.secrets", r.Name, err)
		}
		steps = append(steps, branchStep{r.Name, wt, state})
	}
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return err
	}
	allow := make([]string, 0, len(repos))
	wts := make([]string, 0, len(repos))
	for _, r := range repos {
		allow = append(allow, filepath.Join(w.Root, r.Name, ".git"))
		wts = append(wts, filepath.Join(bdir, r.Name))
	}
	if err := workspace.WriteSettings(filepath.Join(bdir, ".claude", "settings.json"), w.Root, wts, allow); err != nil {
		return err
	}
	return emit(o, map[string]any{"branch": branch, "dir": bdir, "repos": steps}, func(out io.Writer) {
		io.WriteString(out, bdir+"\n")
		for _, s := range steps {
			line(out, "out.branch_repo", s.Repo, s.State)
		}
		line(out, "out.branch_open")
	})
}
