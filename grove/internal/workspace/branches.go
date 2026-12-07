package workspace

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"grove/internal/git"
	"grove/internal/msg"
)

var branchSegRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// ValidBranch accepts names that are used as-is for the folder branches/<branch>/: segments
// separated by "/", no "..", no absolute paths, no empty segments, no leading dash (so they
// are never mistaken for flags). This keeps `rm` inside branches/.
func ValidBranch(name string) error {
	switch {
	case name == "":
		return msg.Err("err.branch_empty")
	case name == "HEAD":
		return msg.Err("err.branch_head")
	case strings.Contains(name, "..") || strings.Contains(name, "//"):
		return msg.Err("err.branch_dots")
	case strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, "."):
		return msg.Err("err.branch_edges")
	}
	for _, seg := range strings.Split(name, "/") {
		if !branchSegRe.MatchString(seg) || strings.HasSuffix(seg, ".lock") {
			return msg.Err("err.branch_chars")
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

// CloneBranch clones url into dir as a partial clone (blobs on demand) and checks out branch:
// tracking origin/<branch> if origin has it ("remote"), otherwise new from origin's default branch
// ("new"). If dir already exists it does nothing ("existing"). A failed fresh clone is removed, so
// a retry does not skip it. The clone runs in root, so relative URLs in grove.toml are relative to it.
func CloneBranch(root, url, branch, dir string) (state string, err error) {
	if _, err := os.Stat(dir); err == nil {
		return "existing", nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	if _, err := git.Run(root, "clone", "-q", "--filter=blob:none", "--", url, dir); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir) // only what this call just cloned
		}
	}()
	exists := func(ref string) bool {
		_, err := git.Run(dir, "show-ref", "--verify", "--quiet", ref)
		return err == nil
	}
	switch {
	case exists("refs/heads/" + branch): // the default branch: the clone already tracks it
		return "remote", nil
	case exists("refs/remotes/origin/" + branch):
		_, err = git.Run(dir, "switch", "-q", "--track", "-c", branch, "origin/"+branch)
		return "remote", err
	default: // no upstream until `grove push`, so status says "not pushed yet"
		_, err = git.Run(dir, "switch", "-q", "--no-track", "-c", branch, "origin/HEAD")
		return "new", err
	}
}

// Worktree is one entry of `git worktree list`: the clone itself or a linked worktree.
type Worktree struct {
	Path   string
	Head   string // commit id; empty when unborn
	Branch string // empty when detached
}

// Worktrees lists the worktrees of the repo at dir, the main one first.
func Worktrees(dir string) ([]Worktree, error) {
	list, err := git.Run(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var out []Worktree
	for _, l := range git.Lines(list) {
		switch {
		case strings.HasPrefix(l, "worktree "):
			out = append(out, Worktree{Path: strings.TrimPrefix(l, "worktree ")})
		case len(out) == 0:
		case strings.HasPrefix(l, "HEAD "):
			if h := strings.TrimPrefix(l, "HEAD "); strings.Trim(h, "0") != "" {
				out[len(out)-1].Head = h
			}
		case strings.HasPrefix(l, "branch "):
			out[len(out)-1].Branch = strings.TrimPrefix(l, "branch refs/heads/")
		}
	}
	return out, nil
}

// AppWorktree is a worktree the app created under branches/<b>/<repo>/.claude/worktrees/.
type AppWorktree struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

// AppWorktrees lists the worktrees the app left inside the branch clones.
func (w *Workspace) AppWorktrees() []AppWorktree {
	out := []AppWorktree{}
	for _, b := range w.BranchFolders() {
		bdir := w.BranchDir(b)
		repos, _, err := w.BranchRepos(bdir)
		if err != nil {
			continue
		}
		for _, r := range repos {
			clone := filepath.Join(bdir, r.Name)
			real, err := filepath.EvalSymlinks(clone) // git reports real paths (e.g. /private/var on macOS)
			if err != nil {
				continue
			}
			wts, err := Worktrees(clone)
			if err != nil {
				continue
			}
			prefix := filepath.Join(real, ".claude", "worktrees") + string(filepath.Separator)
			for _, wt := range wts {
				if strings.HasPrefix(wt.Path, prefix) {
					out = append(out, AppWorktree{r.Name, wt.Path, wt.Branch})
				}
			}
		}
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
