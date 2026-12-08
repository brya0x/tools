package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"grove/internal/msg"
)

// The port slot of a branch is kept in branches/<branch>/.grove/branch.toml, as `slot = N`.
// Slots are handed out lowest first among the branches that have one, so `rm` frees its slot.

func (w *Workspace) slotFile(branch string) string {
	return filepath.Join(w.BranchDir(branch), ".grove", "branch.toml")
}

// StoredSlot returns the slot saved for branch; ok is false when it has none (a branch made before
// slots existed, or one not yet given a slot).
func (w *Workspace) StoredSlot(branch string) (slot int, ok bool, err error) {
	data, err := os.ReadFile(w.slotFile(branch))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var f struct {
		Slot *int `toml:"slot"`
	}
	if _, err := toml.Decode(string(data), &f); err != nil || f.Slot == nil || *f.Slot < 0 {
		return 0, false, msg.Err("err.slot_file", w.slotFile(branch))
	}
	return *f.Slot, true, nil
}

// SaveSlot writes the slot of branch, and branches/<branch>/.branch: a dotenv file with BRANCH_NAME and
// the branch's GROVE_PORT_<OFFSET> values, for apps (like the extension) that read env files.
func (w *Workspace) SaveSlot(branch string, slot int) error {
	ports, err := w.PortsOf(slot)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(w.slotFile(branch)), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(w.slotFile(branch), []byte("# written by grove: the port slot of this branch\nslot = "+strconv.Itoa(slot)+"\n"), 0o644); err != nil {
		return err
	}
	env := "# written by grove: rewritten on each `grove branch`\nBRANCH_NAME=" + branch + "\n" + strings.Join(portEnv(ports), "\n") + "\n"
	return os.WriteFile(filepath.Join(w.BranchDir(branch), ".branch"), []byte(env), 0o644)
}

// FreeSlot returns the lowest slot that no other branch has stored and whose ports fit in 1..65535.
func (w *Workspace) FreeSlot(branch string) (int, error) {
	used := map[int]bool{}
	for _, b := range w.BranchFolders() {
		if b == branch {
			continue
		}
		if s, ok, err := w.StoredSlot(b); err != nil {
			return 0, err
		} else if ok {
			used[s] = true
		}
	}
	for s := 0; ; s++ {
		if _, err := w.PortsOf(s); err != nil {
			return 0, err // no slot left below 65535
		}
		if !used[s] {
			return s, nil
		}
	}
}

// EnsureSlot returns the slot of branch and saves a new one when it has none.
func (w *Workspace) EnsureSlot(branch string) (int, error) {
	s, ok, err := w.StoredSlot(branch)
	if err != nil || ok {
		return s, err
	}
	s, err = w.FreeSlot(branch)
	if err != nil {
		return 0, err
	}
	return s, w.SaveSlot(branch, s)
}

// BranchAt returns the branch whose folder contains dir (the deepest one, since names may contain "/").
func (w *Workspace) BranchAt(dir string) (string, bool) {
	best := ""
	for _, b := range w.BranchFolders() {
		bdir := w.BranchDir(b)
		if (dir == bdir || Within(bdir, dir)) && len(b) > len(best) {
			best = b
		}
	}
	return best, best != ""
}
