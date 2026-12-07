package cli

import (
	"os"
	"syscall"

	"grove/internal/workspace"
)

// cmdRun starts an app of grove.toml in a branch's clone. It replaces grove with the app (exec), so
// signals reach the app and its exit code is the command's. With --json it prints the launch and starts nothing.
func cmdRun(args []string) error {
	pos, o, err := parseCmd("run", "usage.run", args, false, "branch")
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badUsage("usage.run")
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	branch := o.branch
	if branch == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		b, ok := w.BranchAt(wd)
		if !ok {
			return usagef("err.run_no_branch")
		}
		branch = b
	}
	if err := workspace.ValidBranch(branch); err != nil {
		return usagef("err.bad_branch", branch, err)
	}
	l, err := w.Launch(pos[0], branch)
	if err != nil {
		return err
	}
	if o.json {
		return emit(o, l, nil)
	}
	if err := os.Chdir(l.Dir); err != nil {
		return err
	}
	return syscall.Exec("/bin/sh", []string{"sh", "-c", l.Cmd}, l.Env) // returns only on failure
}
