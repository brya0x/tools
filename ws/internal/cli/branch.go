package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"ws/internal/workspace"
)

type branchStep struct {
	Repo     string `json:"repo"`
	Worktree string `json:"worktree"`
	State    string `json:"state"` // local | remote | new | existing
}

// cmdBranch creates branches/<branch>/ with one worktree per repo, links secrets and writes the lock.
func cmdBranch(args []string) error {
	pos, o, err := parseCmd("branch", "branch <branch> <repo>...", args, false)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return usagef("usage: ws branch <branch> <repo>...")
	}
	branch, names := pos[0], pos[1:]
	if err := workspace.ValidBranch(branch); err != nil {
		return usagef("branch %q: %v", branch, err)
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
			return failf("no repo %q in repos.txt", n)
		}
		repoDir := filepath.Join(w.Root, r.Name)
		if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
			return failf("%s is not cloned; run ws init", r.Name)
		}
		wt := filepath.Join(bdir, r.Name)
		state, err := workspace.AddWorktree(repoDir, branch, wt)
		if err != nil {
			return failf("%s: %v", r.Name, err)
		}
		if err := workspace.LinkSecrets(wt); err != nil {
			return failf("secrets of %s: %v", r.Name, err)
		}
		steps = append(steps, branchStep{r.Name, wt, state})
	}
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return err
	}
	allow := make([]string, 0, len(repos))
	for _, r := range repos {
		allow = append(allow, filepath.Join(w.Root, r.Name, ".git"))
	}
	if err := workspace.WriteSettings(filepath.Join(bdir, ".claude", "settings.json"), w.Root, allow); err != nil {
		return err
	}
	return emit(o, map[string]any{"branch": branch, "dir": bdir, "repos": steps}, func(out io.Writer) {
		fmt.Fprintln(out, bdir)
		for _, s := range steps {
			fmt.Fprintf(out, "  %s (%s)\n", s.Repo, s.State)
		}
		fmt.Fprintln(out, "Open a session in that folder.")
	})
}
