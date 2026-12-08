package workspace

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"grove/internal/msg"
)

// Launch is what `grove run <app>` starts: the command in its folder, with the environment that
// tells it where the other apps of the branch are.
type Launch struct {
	Branch string         `json:"branch"`
	Slot   int            `json:"slot"`
	Dir    string         `json:"dir"`
	Cmd    string         `json:"cmd"`
	Ports  map[string]int `json:"ports"`
	Env    []string       `json:"-"` // not printed: it holds the whole environment
}

// Launch resolves app for branch: its clone and folder must exist, and the branch gets its port slot.
// GROVE_PORT_<OFFSET> is set for every offset, plus GROVE_BRANCH and GROVE_ROOT.
func (w *Workspace) Launch(app, branch string) (Launch, error) {
	a, ok := w.Apps[app]
	if !ok {
		return Launch{}, msg.Err("err.no_app", app)
	}
	bdir := w.BranchDir(branch)
	if _, err := os.Stat(filepath.Join(bdir, a.Repo, ".git")); err != nil {
		return Launch{}, msg.Err("err.app_no_clone", branch, a.Repo)
	}
	dir := filepath.Join(bdir, a.Repo, a.Dir)
	if _, err := os.Stat(dir); err != nil {
		return Launch{}, msg.Err("err.app_no_dir", app, dir)
	}
	slot, err := w.EnsureSlot(branch)
	if err != nil {
		return Launch{}, err
	}
	ports, err := w.PortsOf(slot)
	if err != nil {
		return Launch{}, err
	}
	env := append(os.Environ(), "GROVE_BRANCH="+branch, "GROVE_ROOT="+w.Root)
	env = append(env, portEnv(ports)...)
	return Launch{Branch: branch, Slot: slot, Dir: dir, Cmd: a.Cmd, Ports: ports, Env: env}, nil
}

// portEnv returns GROVE_PORT_<OFFSET>=<port> for every offset, sorted by name.
func portEnv(ports map[string]int) []string {
	names := make([]string, 0, len(ports))
	for n := range ports {
		names = append(names, n)
	}
	sort.Strings(names)
	env := make([]string, 0, len(names))
	for _, n := range names {
		env = append(env, "GROVE_PORT_"+strings.ToUpper(n)+"="+strconv.Itoa(ports[n]))
	}
	return env
}
