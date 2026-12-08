package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"grove/internal/workspace"
)

// Setup runs only in fresh clones, in order; a failure keeps the clone, locks it and exits 1.
func TestSetupOnFreshClonesOnly(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	setConfig(t, root, fmt.Sprintf(`[[repos]]
name = "repo1"
url = %q
setup = ['echo ran >> "$HOME/setup.log"']

[[repos]]
name = "repo2"
url = %q
`, remote(root, "repo1"), remote(root, "repo2")))
	logf := filepath.Join(os.Getenv("HOME"), "setup.log")
	lines := func() int {
		data, _ := os.ReadFile(logf)
		return strings.Count(string(data), "ran")
	}

	must(t, cmdBranch([]string{"b", "repo1"}))
	if lines() != 1 {
		t.Fatalf("setup ran %d times on a fresh clone, want 1", lines())
	}
	must(t, cmdBranch([]string{"b", "repo1"})) // the clone is there: left as is
	if lines() != 1 {
		t.Fatalf("setup ran again on an existing clone (%d)", lines())
	}
	must(t, cmdBranch([]string{"c", "repo1", "repo2"}))
	if lines() != 2 {
		t.Fatalf("setup count %d, want 2", lines())
	}
	must(t, cmdBranch([]string{"--no-setup", "d", "repo1"}))
	if lines() != 2 {
		t.Fatalf("--no-setup ran setup (%d)", lines())
	}
	if _, err := os.Stat(filepath.Join(root, "branches", "d", "repo1", ".git")); err != nil {
		t.Fatal("--no-setup still must clone")
	}
}

func TestSetupFailureKeepsCloneAndLock(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	setConfig(t, root, fmt.Sprintf(`[[repos]]
name = "repo1"
url = %q
setup = ["exit 3", 'echo never >> "$HOME/setup.log"']

[[repos]]
name = "repo2"
url = %q
`, remote(root, "repo1"), remote(root, "repo2")))
	err := cmdBranch([]string{"e", "repo1", "repo2"})
	var ce *cliErr
	if !errors.As(err, &ce) || ce.exit != 1 {
		t.Fatalf("want exit 1, got %v", err)
	}
	if !strings.Contains(err.Error(), "`exit 3`") || !strings.Contains(err.Error(), "grove install e") {
		t.Fatalf("setup error should name the command and how to recover: %v", err)
	}
	bdir := filepath.Join(root, "branches", "e")
	if _, err := os.Stat(filepath.Join(bdir, "repo1", ".git")); err != nil {
		t.Fatal("the clone whose setup failed was removed")
	}
	if _, err := os.Stat(filepath.Join(bdir, "repo2")); !os.IsNotExist(err) {
		t.Fatal("repos after the failed setup were cloned")
	}
	settings, err := os.ReadFile(filepath.Join(bdir, ".claude", "settings.json"))
	if err != nil || !strings.Contains(string(settings), ".secrets/**") {
		t.Fatalf("clone not locked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bdir, ".grove", "branch.toml")); err != nil {
		t.Fatal("no slot saved for the branch")
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "setup.log")); !os.IsNotExist(err) {
		t.Fatal("commands after the failed one ran")
	}
}

// run: the environment carries the branch's ports, and the branch defaults to the folder you are in.
func TestRunEnvironmentAndSlots(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	setConfig(t, root, fmt.Sprintf(`[[repos]]
name = "repo1"
url = %q

[ports]
base = 20000
step = 100
[ports.offsets]
console_api = 3
console_web = 2

[apps.env]
repo = "repo1"
cmd = "env"
`, remote(root, "repo1")))
	must(t, cmdBranch([]string{"b", "repo1"}))
	must(t, cmdBranch([]string{"c", "repo1"}))
	w, err := workspace.Open(root)
	must(t, err)

	l, err := w.Launch("env", "b")
	must(t, err)
	if l.Slot != 0 || l.Ports["console_api"] != 20003 {
		t.Fatalf("branch b: slot %d ports %v", l.Slot, l.Ports)
	}
	cmd := exec.Command("sh", "-c", l.Cmd) // what run execs: the command, in Dir, with Env
	cmd.Dir, cmd.Env = l.Dir, l.Env
	out, err := cmd.Output()
	must(t, err)
	for _, want := range []string{"GROVE_PORT_CONSOLE_API=20003", "GROVE_PORT_CONSOLE_WEB=20002", "GROVE_BRANCH=b", "GROVE_ROOT=" + root} {
		if !strings.Contains(string(out), want+"\n") {
			t.Errorf("environment lacks %s", want)
		}
	}
	if l.Dir != filepath.Join(root, "branches", "b", "repo1") {
		t.Fatalf("dir %s", l.Dir)
	}

	// --branch names the branch; the slot is b's
	got0, err := captureStdout(t, func() error { return cmdRun([]string{"env", "--branch", "b", "--json"}) })
	must(t, err)
	var named workspace.Launch
	must(t, json.Unmarshal([]byte(got0), &named))
	if named.Branch != "b" || named.Slot != 0 {
		t.Fatalf("run --branch b: %+v", named)
	}

	// from inside branch c, run needs no --branch and gets the next slot
	t.Chdir(filepath.Join(root, "branches", "c", "repo1"))
	got, err := captureStdout(t, func() error { return cmdRun([]string{"env", "--json"}) })
	must(t, err)
	var res workspace.Launch
	must(t, json.Unmarshal([]byte(got), &res))
	if res.Branch != "c" || res.Slot != 1 || res.Ports["console_api"] != 20103 {
		t.Fatalf("run --json from c: %+v", res)
	}
}

// config: a branch with a slot shows it; a branch from before slots shows null, and config writes nothing.
func TestConfigShowsSlots(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	setConfig(t, root, fmt.Sprintf("[[repos]]\nname = \"repo1\"\nurl = %q\n\n[ports.offsets]\nweb = 2\n", remote(root, "repo1")))
	must(t, cmdBranch([]string{"b", "repo1"}))
	must(t, os.MkdirAll(filepath.Join(root, "branches", "old", ".claude"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "branches", "old", ".claude", "settings.json"), []byte("{}"), 0o644))
	got, err := captureStdout(t, func() error { return cmdConfig([]string{"--json"}) })
	must(t, err)
	var res struct {
		Branches []struct {
			Branch string         `json:"branch"`
			Slot   *int           `json:"slot"`
			Ports  map[string]int `json:"ports"`
		} `json:"branches"`
	}
	must(t, json.Unmarshal([]byte(got), &res))
	found := map[string]any{}
	for _, b := range res.Branches {
		if b.Slot == nil {
			found[b.Branch] = nil
		} else {
			found[b.Branch] = *b.Slot
		}
	}
	if found["b"] != 0 || found["old"] != nil {
		t.Fatalf("branches: %v", found)
	}
	if _, err := os.Stat(filepath.Join(root, "branches", "old", ".grove")); !os.IsNotExist(err) {
		t.Fatal("config wrote a slot file")
	}
}

// install runs the setup commands of a repo that has them (dry run: lists them, runs nothing).
func TestInstallUsesSetup(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	setConfig(t, root, fmt.Sprintf("[[repos]]\nname = \"repo1\"\nurl = %q\nsetup = [\"make deps\", \"make build\"]\n", remote(root, "repo1")))
	must(t, cmdBranch([]string{"--no-setup", "b", "repo1"}))
	got, err := captureStdout(t, func() error { return cmdInstall([]string{"b", "--dry-run", "--json"}) })
	must(t, err)
	var res struct {
		Steps []struct {
			Command string `json:"command"`
			Result  string `json:"result"`
		} `json:"steps"`
	}
	must(t, json.Unmarshal([]byte(got), &res))
	if len(res.Steps) != 2 || res.Steps[0].Command != "make deps" || res.Steps[1].Command != "make build" || res.Steps[0].Result != "dry_run" {
		t.Fatalf("steps: %s", got)
	}
}

// A slot is reused after rm, through the real commands: a, b, rm a, then c takes slot 0.
func TestSlotReusedAfterRm(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	must(t, cmdInit(nil)) // converts the fixture's repos.txt
	must(t, cmdBranch([]string{"a", "repo1"}))
	must(t, cmdBranch([]string{"b", "repo1"}))
	must(t, cmdRm([]string{"a"}))
	must(t, cmdBranch([]string{"c", "repo1"}))
	w, err := workspace.Open(root)
	must(t, err)
	if slot, ok, err := w.StoredSlot("c"); err != nil || !ok || slot != 0 {
		t.Fatalf("c got slot %d %v %v, want 0", slot, ok, err)
	}
	if slot, _, _ := w.StoredSlot("b"); slot != 1 {
		t.Fatalf("b moved to slot %d", slot)
	}
}

// --json: setup output goes to stderr, so stdout is the JSON alone.
func TestBranchJSONStdoutIsOnlyJSON(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	setConfig(t, root, fmt.Sprintf("[[repos]]\nname = \"repo1\"\nurl = %q\nsetup = [\"echo SETUP-OUTPUT; echo more\"]\n", remote(root, "repo1")))
	got, err := captureStdout(t, func() error { return cmdBranch([]string{"--json", "b", "repo1"}) })
	must(t, err)
	var res map[string]any
	if err := json.Unmarshal([]byte(got), &res); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, got)
	}
	if strings.Contains(got, "SETUP-OUTPUT") {
		t.Fatal("setup output on stdout")
	}
}
