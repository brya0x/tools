package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"grove/internal/msg"
	"grove/internal/workspace"
)

type branchStep struct {
	Repo     string `json:"repo"`
	Worktree string `json:"worktree"` // the clone's folder (name kept for JSON compatibility)
	State    string `json:"state"`    // remote | new | existing (clone already there, left as is)
}

// cmdBranch creates branches/<branch>/ with one clone per repo, links secrets, runs each repo's setup
// in its fresh clones, and writes the lock and the port slot. A failure keeps what was made and
// locks it, so the rest of the branch stays protected.
func cmdBranch(args []string) error {
	pos, o, err := parseCmd("branch", "usage.branch", args, false, "no-setup")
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
	for _, n := range names {
		if _, ok := w.Find(n); !ok {
			return failf("err.no_repo", n)
		}
	}
	// early: fail before cloning when no slot is left. The slot itself is decided at the lock step.
	if _, err := w.FreeSlot(branch); err != nil {
		return err
	}

	steps := []branchStep{}
	var failed error
	for _, n := range names {
		r, _ := w.Find(n)
		wt := filepath.Join(bdir, r.Name)
		state, err := workspace.CloneBranch(w.Root, r.URL, branch, wt)
		if err != nil {
			failed = failf("err.clone", r.Name, err)
			break
		}
		missing, err := workspace.LinkSecrets(wt)
		warnMissing(missing)
		if err != nil {
			failed = failf("err.secrets", r.Name, err)
			break
		}
		steps = append(steps, branchStep{r.Name, wt, state})
		if state == "existing" || o.noSetup {
			continue
		}
		for _, c := range r.Setup {
			if err := runTool(wt, "sh", "-c", c); err != nil {
				failed = failf("err.setup", r.Name, c, err, branch)
				break
			}
		}
		if failed != nil {
			break
		}
	}
	// the clones made so far get their lock and slot even when a later step fails
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return err
	}
	if len(repos) == 0 && failed != nil {
		return failed
	}
	allow := make([]string, 0, len(repos))
	links := []string{}
	for _, r := range repos {
		allow = append(allow, filepath.Join(bdir, r.Name, ".git"))
		for _, sc := range w.SecretsOf(r.Name) {
			links = append(links, filepath.Join(bdir, r.Name, sc.To))
		}
	}
	if err := workspace.WriteSettings(filepath.Join(bdir, ".claude", "settings.json"), w.Root, links, allow); err != nil {
		return err
	}
	// shortcut: two branches started at the same moment could pick the same free slot; lock a slot file if that ever happens
	slot, ok, err := w.StoredSlot(branch)
	if err != nil {
		return err
	}
	if !ok {
		if slot, err = w.FreeSlot(branch); err != nil {
			return err
		}
	}
	ports, err := w.PortsOf(slot)
	if err != nil {
		return err
	}
	if err := w.SaveSlot(branch, slot); err != nil {
		return err
	}
	if failed != nil {
		return failed
	}
	trusted, terr := workspace.TrustFolder(w.Root) // covers bdir too: trust is inherited by subfolders
	res := map[string]any{"branch": branch, "dir": bdir, "repos": steps, "trusted": trusted, "slot": slot, "ports": ports}
	if terr != nil {
		res["trust_warning"] = terr.Error()
	}
	return emit(o, res, func(out io.Writer) {
		io.WriteString(out, bdir+"\n")
		for _, s := range steps {
			line(out, "out.branch_repo", s.Repo, s.State)
		}
		if terr != nil {
			line(out, "out.trust_warning", terr)
		}
		line(out, "out.branch_open")
	})
}

// warnMissing says on stderr which secrets were not linked because their file is not in .secrets/.
// It goes to stderr so that --json stdout stays parseable.
func warnMissing(missing []string) {
	for _, to := range missing {
		fmt.Fprintln(os.Stderr, msg.T("out.secret_missing", to))
	}
}
