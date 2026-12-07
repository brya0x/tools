package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"grove/internal/git"
	"grove/internal/msg"
	"grove/internal/workspace"
)

// cmdRm deletes the branch folder and its clones. Deleting a clone loses whatever exists only in
// it, so first it checks every repo (and every worktree inside it): if anything would be lost it
// removes nothing and says what. Never forces.
func cmdRm(args []string) error {
	pos, o, err := parseCmd("rm", "usage.rm", args, false)
	if err != nil {
		return err
	}
	branch, err := branchArg(pos, "usage.rm")
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	if !workspace.Within(filepath.Join(w.Root, "branches"), bdir) {
		return usagef("err.branch_outside", branch)
	}
	if _, err := os.Stat(bdir); err != nil {
		return failf("err.no_branch_dir", branch, bdir)
	}
	repos, extra, err := w.BranchRepos(bdir)
	if err != nil {
		return err
	}
	if len(extra) > 0 {
		return failf("err.rm_extra", bdir, strings.Join(extra, ", "))
	}
	// all or nothing: check every clone before removing any
	var risks []string
	for _, r := range repos {
		if fi, err := os.Stat(filepath.Join(bdir, r.Name, ".git")); err != nil || !fi.IsDir() {
			return failf("err.rm_not_clone", r.Name) // old layout: a linked worktree of a root checkout
		}
		found, err := lossRisks(r.Name, filepath.Join(bdir, r.Name))
		if err != nil {
			return failf("err.rm_check", r.Name, err) // a failed check is never read as "clean"
		}
		risks = append(risks, found...)
	}
	if len(risks) > 0 {
		return failf("err.rm_unsafe", strings.Join(risks, "; "))
	}
	removed := []string{}
	for _, r := range repos {
		removed = append(removed, r.Name)
	}
	if err := os.RemoveAll(bdir); err != nil {
		return failf("err.rm_folder", bdir, err)
	}
	// remove empty parent folders (branches with "/"), never leaving branches/
	for p := filepath.Dir(bdir); workspace.Within(filepath.Join(w.Root, "branches"), p); p = filepath.Dir(p) {
		if os.Remove(p) != nil {
			break
		}
	}
	return emit(o, map[string]any{"branch": branch, "removed": removed}, func(out io.Writer) {
		line(out, "out.rm_done", branch)
	})
}

// lossRisks lists what deleting the clone would lose: uncommitted changes in the clone or any of
// its worktrees, commits not on any remote branch (every local branch and every worktree's HEAD,
// so detached commits count) and stashes.
func lossRisks(repo, clone string) ([]string, error) {
	wts, err := workspace.Worktrees(clone)
	if err != nil {
		return nil, err
	}
	var risks []string
	revs := []string{"rev-list", "--count", "--branches"}
	for _, wt := range wts {
		if wt.Head != "" {
			revs = append(revs, wt.Head)
		}
		if _, err := os.Stat(wt.Path); os.IsNotExist(err) {
			continue // folder already deleted by hand (prunable): nothing uncommitted left there
		}
		out, err := git.Run(wt.Path, "status", "--porcelain", "--untracked-files=normal") // overrides a config that hides them
		if err != nil {
			return nil, err
		}
		if n := len(git.Lines(out)); n > 0 {
			risks = append(risks, msg.T("out.rm_uncommitted", repo, n, wt.Path))
		}
	}
	out, err := git.Run(clone, append(revs, "--not", "--remotes")...)
	if err != nil {
		return nil, err
	}
	if n := strings.TrimSpace(out); n != "0" {
		risks = append(risks, msg.T("out.rm_unpushed", repo, n))
	}
	out, err = git.Run(clone, "stash", "list")
	if err != nil {
		return nil, err
	}
	if n := len(git.Lines(out)); n > 0 {
		risks = append(risks, msg.T("out.rm_stash", repo, n))
	}
	return risks, nil
}
