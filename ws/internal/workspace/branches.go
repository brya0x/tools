package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"ws/internal/git"
)

var branchSegRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// ValidBranch accepts names that are used as-is for the folder branches/<branch>/: segments
// separated by "/", no "..", no absolute paths, no empty segments, no leading dash (so they
// are never mistaken for flags). This keeps `rm` inside branches/.
func ValidBranch(name string) error {
	switch {
	case name == "":
		return errors.New("missing branch name")
	case name == "HEAD":
		return errors.New("HEAD is not a valid branch name")
	case strings.Contains(name, "..") || strings.Contains(name, "//"):
		return errors.New("must not contain \"..\" or \"//\"")
	case strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, "."):
		return errors.New("must not start or end with \"/\" or \".\"")
	}
	for _, seg := range strings.Split(name, "/") {
		if !branchSegRe.MatchString(seg) || strings.HasSuffix(seg, ".lock") {
			return errors.New("only letters, digits, \"_\", \".\" and \"-\" are allowed (and \"/\" between segments)")
		}
	}
	return nil
}

// Within reports whether child is strictly inside parent.
func Within(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// BranchDir is the folder of a branch: <root>/branches/<branch>.
func (w *Workspace) BranchDir(branch string) string {
	return filepath.Join(w.Root, "branches", branch)
}

// AddWorktree creates the worktree for branch at wt: a local branch, an origin branch, or a new
// branch from the repo checkout's HEAD. If wt already exists it does nothing.
func AddWorktree(repoDir, branch, wt string) (string, error) {
	if _, err := os.Stat(wt); err == nil {
		return "existing", nil
	}
	if err := os.MkdirAll(filepath.Dir(wt), 0o755); err != nil {
		return "", err
	}
	exists := func(ref string) bool {
		_, err := git.Run(repoDir, "show-ref", "--verify", "--quiet", ref)
		return err == nil
	}
	switch {
	case exists("refs/heads/" + branch):
		_, err := git.Run(repoDir, "worktree", "add", wt, branch)
		return "local", err
	case exists("refs/remotes/origin/" + branch):
		_, err := git.Run(repoDir, "worktree", "add", "--track", "-b", branch, wt, "origin/"+branch)
		return "remote", err
	default:
		_, err := git.Run(repoDir, "worktree", "add", "-b", branch, wt)
		return "new", err
	}
}

// AppWorktree is a worktree the app created under <repo>/.claude/worktrees/.
type AppWorktree struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

// AppWorktrees lists the worktrees the app leaves in <repo>/.claude/worktrees/ (not the ones in branches/).
func (w *Workspace) AppWorktrees() []AppWorktree {
	out := []AppWorktree{}
	for _, r := range w.Repos {
		repoDir := filepath.Join(w.Root, r.Name)
		list, err := git.Run(repoDir, "worktree", "list", "--porcelain")
		if err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(repoDir) // git reports real paths (e.g. /private/var on macOS)
		if err != nil {
			continue
		}
		prefix := filepath.Join(real, ".claude", "worktrees") + string(filepath.Separator)
		var cur AppWorktree
		flush := func() {
			if strings.HasPrefix(cur.Path, prefix) {
				out = append(out, AppWorktree{r.Name, cur.Path, cur.Branch})
			}
			cur = AppWorktree{}
		}
		for _, l := range git.Lines(list) {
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

// BranchFolders returns the branch folders under branches/ (those containing .claude/settings.json).
func (w *Workspace) BranchFolders() []string {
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
