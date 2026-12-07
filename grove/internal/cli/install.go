package cli

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// cmdInstall installs dependencies in each clone of the branch: the repo's setup commands when it has
// any, otherwise what its manifests imply. Note: npm and composer run the repo's scripts; that is
// what this command is asked to do.
func cmdInstall(args []string) error {
	pos, o, err := parseCmd("install", "usage.install", args, true)
	if err != nil {
		return err
	}
	branch, err := branchArg(pos, "usage.install")
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	bdir := w.BranchDir(branch)
	repos, _, err := w.BranchRepos(bdir)
	if err != nil {
		return failf("err.no_branch", branch, bdir, err)
	}
	steps := []installStep{}
	for _, r := range repos {
		wt := filepath.Join(bdir, r.Name)
		if len(r.Setup) > 0 {
			for _, c := range r.Setup {
				if o.dry {
					steps = append(steps, installStep{Repo: r.Name, Command: c, Result: "dry_run"})
					continue
				}
				if err := runTool(wt, "sh", "-c", c); err != nil {
					return failf("err.install", r.Name, c, err)
				}
				steps = append(steps, installStep{Repo: r.Name, Command: c, Result: "ok"})
			}
			continue
		}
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
				return failf("err.install", r.Name, cmdline, err)
			}
			steps = append(steps, installStep{Repo: r.Name, Command: cmdline, Result: "ok"})
		}
	}
	return emit(o, map[string]any{"branch": branch, "steps": steps}, func(out io.Writer) {
		for _, s := range steps {
			switch s.Result {
			case "none":
				line(out, "out.install_none", s.Repo)
			case "dry_run":
				line(out, "out.install_dry_run", s.Repo, s.Command)
			default:
				line(out, "out.install_done", s.Repo, s.Command)
			}
		}
	})
}
