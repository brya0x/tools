package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"ws/internal/workspace"
)

// installSteps decides what to install by looking at the repo's files. It runs nothing.
func installSteps(dir string) [][]string {
	has := func(f string) bool {
		_, err := os.Stat(filepath.Join(dir, f))
		return err == nil
	}
	var steps [][]string
	if has("go.mod") {
		steps = append(steps, []string{"go", "mod", "download"})
	}
	if has("package.json") {
		switch {
		case has("pnpm-lock.yaml"):
			steps = append(steps, []string{"pnpm", "install", "--frozen-lockfile"})
		case has("yarn.lock"):
			steps = append(steps, []string{"yarn", "install", "--frozen-lockfile"})
		case has("package-lock.json"):
			steps = append(steps, []string{"npm", "ci"})
		default:
			steps = append(steps, []string{"npm", "install"})
		}
	}
	if has("composer.json") {
		steps = append(steps, []string{"composer", "install"})
	}
	return steps
}

// runTool runs argv in dir; its output goes to stderr so --json stays clean.
func runTool(dir string, argv ...string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

type installStep struct {
	Repo    string `json:"repo"`
	Command string `json:"command,omitempty"`
	Result  string `json:"result"` // ok | dry_run | none
}

// cmdInstall installs dependencies in each worktree of the branch. Note: npm and composer run
// the repo's scripts; that is what this command is asked to do.
func cmdInstall(args []string) error {
	pos, o, err := parseCmd("install", "install <branch>", args, true)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usagef("usage: ws install <branch> [--dry-run]")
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
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return failf("no branch %s (folder %s): %v", branch, bdir, err)
	}
	steps := []installStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		plan := installSteps(wt)
		if len(plan) == 0 {
			steps = append(steps, installStep{Repo: r.Name, Result: "none"})
			continue
		}
		for _, argv := range plan {
			cmdline := strings.Join(argv, " ")
			if o.dry {
				steps = append(steps, installStep{Repo: r.Name, Command: cmdline, Result: "dry_run"})
				continue
			}
			if err := runTool(wt, argv...); err != nil {
				return failf("%s: `%s` failed: %v", r.Name, cmdline, err)
			}
			steps = append(steps, installStep{Repo: r.Name, Command: cmdline, Result: "ok"})
		}
	}
	return emit(o, map[string]any{"branch": branch, "steps": steps}, func(out io.Writer) {
		for _, s := range steps {
			if s.Command == "" {
				fmt.Fprintf(out, "%s: no install step detected\n", s.Repo)
				continue
			}
			fmt.Fprintf(out, "%s: `%s` %s\n", s.Repo, s.Command, map[string]string{"ok": "done", "dry_run": "dry run"}[s.Result])
		}
	})
}
