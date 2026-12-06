package cli

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"grove/internal/git"
	"grove/internal/msg"
	"grove/internal/workspace"
)

type prInfo struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	State  string `json:"state"`
	Title  string `json:"title"`
}

type repoStatus struct {
	Repo    string   `json:"repo"`
	Branch  string   `json:"branch"`
	Dirty   []string `json:"dirty"`
	Ahead   *int     `json:"ahead"` // unpushed commits; null when the branch has no upstream
	PRs     []prInfo `json:"prs"`
	Problem string   `json:"problem,omitempty"`
}

// repoStatusOf never fails the whole command: a problem is recorded in the repo's Problem field.
func repoStatusOf(r workspace.Repo, wt string) repoStatus {
	st := repoStatus{Repo: r.Name, Dirty: []string{}, PRs: []prInfo{}}
	b, err := git.Run(wt, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		st.Problem = err.Error()
		return st
	}
	st.Branch = strings.TrimSpace(b)
	if out, err := git.Run(wt, "status", "--porcelain"); err == nil {
		st.Dirty = append(st.Dirty, git.Lines(out)...)
	}
	if out, err := git.Run(wt, "rev-list", "--count", "@{u}..HEAD"); err == nil {
		n, _ := strconv.Atoi(strings.TrimSpace(out))
		st.Ahead = &n
	}
	out, err := git.Exec(wt, "gh", "pr", "list", "--head", st.Branch, "--state", "all", "--json", "number,url,state,title")
	if err != nil {
		st.Problem = msg.T("out.gh_problem", err)
	} else if err := json.Unmarshal([]byte(out), &st.PRs); err != nil {
		st.Problem = msg.T("out.gh_unexpected")
	}
	return st
}

// cmdStatus shows, per repo, the branch, changes, unpushed commits and existing PRs.
// Without a branch it lists branch folders and app worktrees instead.
func cmdStatus(args []string) error {
	pos, o, err := parseCmd("status", "usage.status", args, false)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return statusAll(o)
	}
	branch, err := branchArg(pos, "usage.status")
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	repos, extra, err := w.BranchRepos(bdir)
	if err != nil {
		return failf("err.no_branch", branch, bdir, err)
	}
	statuses := []repoStatus{}
	for _, r := range repos {
		statuses = append(statuses, repoStatusOf(r, filepath.Join(bdir, r.Name)))
	}
	return emit(o, map[string]any{"branch": branch, "dir": bdir, "repos": statuses, "extra": extra}, func(out io.Writer) {
		line(out, "out.status_branch", branch, bdir)
		for _, s := range statuses {
			io.WriteString(out, "\n"+s.Repo+"  ["+s.Branch+"]\n")
			if len(s.Dirty) == 0 {
				line(out, "out.status_clean")
			} else {
				line(out, "out.status_dirty", len(s.Dirty))
				for _, l := range s.Dirty {
					io.WriteString(out, "    "+l+"\n")
				}
			}
			if s.Ahead != nil {
				line(out, "out.status_ahead", *s.Ahead)
			} else {
				line(out, "out.status_no_upstream")
			}
			if len(s.PRs) == 0 {
				line(out, "out.status_no_pr")
			}
			for _, p := range s.PRs {
				line(out, "out.status_pr", p.Number, p.State, p.URL)
			}
			if s.Problem != "" {
				line(out, "out.warning", s.Problem)
			}
		}
		if len(extra) > 0 {
			line(out, "out.status_extra", strings.Join(extra, ", "))
		}
	})
}

// statusAll lists the branches under branches/ and the worktrees left by the app, for cleanup.
func statusAll(o cmdOpts) error {
	w, err := openHere()
	if err != nil {
		return err
	}
	branches := w.BranchFolders()
	app := w.AppWorktrees()
	return emit(o, map[string]any{"branches": branches, "app_worktrees": app}, func(out io.Writer) {
		line(out, "out.status_branches", len(branches))
		for _, b := range branches {
			io.WriteString(out, "  "+b+"\n")
		}
		line(out, "out.status_app", len(app))
		for _, a := range app {
			io.WriteString(out, "  "+a.Repo+"  ["+a.Branch+"]  "+a.Path+"\n")
		}
		if len(app) > 0 {
			line(out, "out.status_cleanup")
		}
	})
}
