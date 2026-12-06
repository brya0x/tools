package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"ws/internal/git"
	"ws/internal/workspace"
)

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
	if err := workspace.ValidBranch(branch); err != nil {
		return usagef("branch %q: %v", branch, err)
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	if !workspace.Within(filepath.Join(w.Root, "branches"), bdir) {
		return usagef("branch %q does not resolve inside branches/", branch)
	}
	if _, err := os.Stat(bdir); err != nil {
		return failf("no branch %s (folder %s)", branch, bdir)
	}
	repos, extra, err := w.BranchRepos(bdir)
	if err != nil {
		return err
	}
	if len(extra) > 0 {
		return failf("%s has entries that are not worktrees (%s); removed nothing, move them yourself", bdir, strings.Join(extra, ", "))
	}
	// all or nothing: check every worktree before removing any
	var dirty []string
	for _, r := range repos {
		if out, err := git.Run(filepath.Join(bdir, r.Name), "status", "--porcelain"); err != nil {
			return failf("%s: %v", r.Name, err)
		} else if len(git.Lines(out)) > 0 {
			dirty = append(dirty, fmt.Sprintf("%s (%d)", r.Name, len(git.Lines(out))))
		}
	}
	if len(dirty) > 0 {
		return failf("uncommitted changes in %s; removed nothing. Commit or discard them, then retry", strings.Join(dirty, ", "))
	}
	removed := []string{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		if _, err := git.Run(filepath.Join(w.Root, r.Name), "worktree", "remove", wt); err != nil {
			return failf("%s: could not remove the worktree. Removed: [%s]. Keeping the folder. Detail: %v",
				r.Name, strings.Join(removed, ", "), err)
		}
		removed = append(removed, r.Name)
	}
	if err := os.RemoveAll(bdir); err != nil {
		return failf("worktrees removed, but could not delete %s: %v", bdir, err)
	}
	// remove empty parent folders (branches with "/"), never leaving branches/
	for p := filepath.Dir(bdir); workspace.Within(filepath.Join(w.Root, "branches"), p); p = filepath.Dir(p) {
		if os.Remove(p) != nil {
			break
		}
	}
	return emit(o, map[string]any{"branch": branch, "removed": removed}, func(out io.Writer) {
		fmt.Fprintf(out, "branch %s removed; git branches are kept\n", branch)
	})
}
