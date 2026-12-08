package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// slotWorkspace makes a workspace with grove.toml and no repos (slots need only branch folders).
func slotWorkspace(t *testing.T, config string) *Workspace {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ConfigFile), config)
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// makeBranch creates a branch folder the way `grove branch` leaves it (settings.json), with a stored
// slot when slot >= 0.
func makeBranch(t *testing.T, w *Workspace, branch string, slot int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(w.BranchDir(branch), ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(w.BranchDir(branch), ".claude", "settings.json"), "{}")
	if slot >= 0 {
		if err := w.SaveSlot(branch, slot); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFreeSlotLowestAndReused(t *testing.T) {
	w := slotWorkspace(t, "")
	makeBranch(t, w, "a", 0)
	makeBranch(t, w, "b", 2)
	if s, err := w.FreeSlot("new"); err != nil || s != 1 {
		t.Fatalf("free slot = %d %v, want 1 (the gap)", s, err)
	}
	makeBranch(t, w, "c", 1)
	if s, _ := w.FreeSlot("new"); s != 3 {
		t.Fatalf("free slot = %d, want 3", s)
	}
	// rm deletes the folder: its slot is free again
	if err := os.RemoveAll(w.BranchDir("a")); err != nil {
		t.Fatal(err)
	}
	if s, _ := w.FreeSlot("new"); s != 0 {
		t.Fatalf("after rm, free slot = %d, want 0", s)
	}
}

func TestEnsureSlotGivesAndKeeps(t *testing.T) {
	w := slotWorkspace(t, "")
	makeBranch(t, w, "old", -1) // a branch made before slots existed
	makeBranch(t, w, "x", 0)
	s, err := w.EnsureSlot("old")
	if err != nil || s != 1 {
		t.Fatalf("EnsureSlot = %d %v, want 1", s, err)
	}
	if got, ok, _ := w.StoredSlot("old"); !ok || got != 1 {
		t.Fatalf("slot not saved: %d %v", got, ok)
	}
	if again, _ := w.EnsureSlot("old"); again != 1 {
		t.Fatalf("slot changed to %d", again)
	}
}

func TestNoFreeSlot(t *testing.T) {
	// ports 65500, 65510, 65520, 65530 fit; slot 4 would be 65540
	w := slotWorkspace(t, "[ports]\nbase = 65500\nstep = 10\n")
	for i := range 4 {
		makeBranch(t, w, string(rune('a'+i)), i)
	}
	if _, err := w.FreeSlot("new"); err == nil || !strings.Contains(err.Error(), "no free port slot") {
		t.Fatalf("expected no free slot, got %v", err)
	}
}

func TestBranchAtCwd(t *testing.T) {
	w := slotWorkspace(t, "")
	makeBranch(t, w, "feat/x", -1)
	if b, ok := w.BranchAt(filepath.Join(w.BranchDir("feat/x"), "repo1", "sub")); !ok || b != "feat/x" {
		t.Fatalf("BranchAt = %q %v, want feat/x", b, ok)
	}
	if b, ok := w.BranchAt(w.BranchDir("feat/x")); !ok || b != "feat/x" {
		t.Fatalf("BranchAt(feat/x) = %q %v", b, ok)
	}
	if _, ok := w.BranchAt(w.Root); ok {
		t.Fatal("the workspace root is not in a branch")
	}
}

func TestSaveSlotWritesDotBranch(t *testing.T) {
	w := slotWorkspace(t, "[ports]\nbase = 20000\nstep = 100\n[ports.offsets]\nweb = 2\napi = 3\n")
	makeBranch(t, w, "feat/x", 1)
	got, err := os.ReadFile(filepath.Join(w.BranchDir("feat/x"), ".branch"))
	if err != nil {
		t.Fatal(err)
	}
	want := "BRANCH_NAME=feat/x\nGROVE_PORT_API=20103\nGROVE_PORT_WEB=20102\n"
	if !strings.HasSuffix(string(got), want) {
		t.Fatalf(".branch = %q, want suffix %q", got, want)
	}
}
