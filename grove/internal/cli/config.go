package cli

import (
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// branchConfig is what `grove config` shows of one branch. Slot and ports are null for a branch
// that has none yet (made before slots existed); config never writes, `grove run` or `open` gives one.
type branchConfig struct {
	Branch string         `json:"branch"`
	Slot   *int           `json:"slot"`
	Ports  map[string]int `json:"ports"`
}

// cmdConfig prints the resolved grove.toml and the port slot and ports of each branch. Read-only.
func cmdConfig(args []string) error {
	_, o, err := parseCmd("config", "usage.config", args, false)
	if err != nil {
		return err
	}
	w, err := openHere()
	if err != nil {
		return err
	}
	branches := []branchConfig{}
	for _, b := range w.BranchFolders() {
		bc := branchConfig{Branch: b}
		slot, ok, err := w.StoredSlot(b)
		if err != nil {
			return err
		}
		if ok {
			ports, err := w.PortsOf(slot)
			if err != nil {
				return err
			}
			bc.Slot, bc.Ports = &slot, ports
		}
		branches = append(branches, bc)
	}
	res := map[string]any{"name": w.Name, "root": w.Root, "repos": w.Repos, "secrets": w.Secrets, "ports": w.Ports, "apps": w.Apps, "herdr": w.Herdr, "branches": branches}
	return emit(o, res, func(out io.Writer) {
		enc := toml.NewEncoder(out)
		enc.Indent = ""
		enc.Encode(w.Config)
		for _, b := range branches {
			if b.Slot == nil {
				line(out, "out.config_branch_none", b.Branch)
				continue
			}
			names := make([]string, 0, len(b.Ports))
			for n := range b.Ports {
				names = append(names, n)
			}
			sort.Strings(names)
			parts := make([]string, 0, len(names))
			for _, n := range names {
				parts = append(parts, n+"="+strconv.Itoa(b.Ports[n]))
			}
			line(out, "out.config_branch", b.Branch, *b.Slot, strings.Join(parts, " "))
		}
	})
}
