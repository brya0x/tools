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

// addWorktree creates the worktree for branch at wt: a local branch, an origin branch, or a new
// branch from the repo checkout's HEAD. If wt already exists it does nothing.
func addWorktree(repoDir, branch, wt string) (string, error) {
	if _, err := os.Stat(wt); err == nil {
		return "existing", nil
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
		return "local", err
	case exists("refs/remotes/origin/" + branch):
		_, err := git(repoDir, "worktree", "add", "--track", "-b", branch, wt, "origin/"+branch)
		return "remote", err
	default:
		_, err := git(repoDir, "worktree", "add", "-b", branch, wt)
		return "new", err
	}
}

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
	if err := validBranch(branch); err != nil {
		return usagef("branch %q: %v", branch, err)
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
			return failf("no repo %q in repos.txt", n)
		}
		repoDir := filepath.Join(w.Root, r.Name)
		if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
			return failf("%s is not cloned; run ws init", r.Name)
		}
		wt := filepath.Join(bdir, r.Name)
		state, err := addWorktree(repoDir, branch, wt)
		if err != nil {
			return failf("%s: %v", r.Name, err)
		}
		if err := linkSecrets(wt); err != nil {
			return failf("secrets of %s: %v", r.Name, err)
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
		fmt.Fprintln(out, "Open a session in that folder.")
	})
}

// cmdRm removes the worktrees (never with --force) and the folder. If anything is dirty, it removes nothing.
func cmdRm(args []string) error {
	pos, o, err := parseCmd("rm", "rm <branch>", args, false)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: ws rm <branch>")
	}
	branch := pos[0]
	if err := validBranch(branch); err != nil {
		return usagef("branch %q: %v", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := branchDir(w, branch)
	if !within(filepath.Join(w.Root, "branches"), bdir) {
		return usagef("branch %q does not resolve inside branches/", branch)
	}
	if _, err := os.Stat(bdir); err != nil {
		return failf("no branch %s (folder %s)", branch, bdir)
	}
	repos, extra, err := w.branchRepos(bdir)
	if err != nil {
		return err
	}
	if len(extra) > 0 {
		return failf("%s has entries that are not worktrees (%s); removed nothing, move them yourself", bdir, strings.Join(extra, ", "))
	}
	// all or nothing: check every worktree before removing any
	var dirty []string
	for _, r := range repos {
		if out, err := git(filepath.Join(bdir, r.Name), "status", "--porcelain"); err != nil {
			return failf("%s: %v", r.Name, err)
		} else if len(lines(out)) > 0 {
			dirty = append(dirty, fmt.Sprintf("%s (%d)", r.Name, len(lines(out))))
		}
	}
	if len(dirty) > 0 {
		return failf("uncommitted changes in %s; removed nothing. Commit or discard them, then retry", strings.Join(dirty, ", "))
	}
	removed := []string{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		if _, err := git(filepath.Join(w.Root, r.Name), "worktree", "remove", wt); err != nil {
			return failf("%s: could not remove the worktree. Removed: [%s]. Keeping the folder. Detail: %v",
				r.Name, strings.Join(removed, ", "), err)
		}
		removed = append(removed, r.Name)
	}
	if err := os.RemoveAll(bdir); err != nil {
		return failf("worktrees removed, but could not delete %s: %v", bdir, err)
	}
	// remove empty parent folders (branches with "/"), never leaving branches/
	for p := filepath.Dir(bdir); within(filepath.Join(w.Root, "branches"), p); p = filepath.Dir(p) {
		if os.Remove(p) != nil {
			break
		}
	}
	return emit(o, map[string]any{"branch": branch, "removed": removed}, func(out io.Writer) {
		fmt.Fprintf(out, "branch %s removed; git branches are kept\n", branch)
	})
}
