package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const herdrConfig = `name = "sales-assist"

[[repos]]
name = "repo1"
url = "x"

[herdr]
argv = ["claude"]
`

type openResult struct {
	Space string `json:"space"`
	Calls []struct {
		Command string         `json:"command"`
		Args    map[string]any `json:"args"`
		Reply   map[string]any `json:"reply"`
	} `json:"calls"`
	DryRun bool `json:"dry_run"`
}

// fakeHerdr puts a fake herdr-app first on PATH. `ls` prints lsNow; the first space.new replaces it with
// lsAfter (what Herdr shows once the space exists). Every `do` is logged to calls.log. The real herdr-app
// is never run.
func fakeHerdr(t *testing.T, lsNow, lsAfter string) (log string) {
	t.Helper()
	bin := t.TempDir()
	log = filepath.Join(bin, "calls.log")
	must(t, os.WriteFile(filepath.Join(bin, "ls.json"), []byte(lsNow), 0o644))
	must(t, os.WriteFile(filepath.Join(bin, "ls-after.json"), []byte(lsAfter), 0o644))
	script := fmt.Sprintf(`#!/bin/sh
DIR=%q
if [ "$1" = "ls" ]; then cat "$DIR/ls.json"; exit 0; fi
echo "$2 $3" >> %q
case "$2" in
space.new) cp "$DIR/ls-after.json" "$DIR/ls.json"; echo '{"space":"ignored"}' ;;
*) echo '{"tab":"t"}' ;;
esac
`, bin, log)
	must(t, os.WriteFile(filepath.Join(bin, "herdr-app"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

const noSpaces = `{"spaces":[]}`
const withSpace = `{"spaces":[{"id":"sp-1","name":"sales-assist","tabs":[{"name":"principal"}]}]}`
const withBranchTab = `{"spaces":[{"id":"sp-1","name":"sales-assist","tabs":[{"name":"principal"},{"name":"b"}]}]}`
const spaceAfter = `{"spaces":[{"id":"sp-new","name":"sales-assist","tabs":[{"name":"principal"}]}]}`

func openFixture(t *testing.T) string {
	t.Helper()
	root := fixture(t)
	t.Chdir(root)
	setConfig(t, root, herdrConfig)
	must(t, os.MkdirAll(filepath.Join(root, "branches", "b"), 0o755))
	return root
}

func dryOpen(t *testing.T) openResult {
	t.Helper()
	got, err := captureStdout(t, func() error { return cmdOpen([]string{"b", "--dry-run", "--json"}) })
	must(t, err)
	var res openResult
	must(t, json.Unmarshal([]byte(got), &res))
	return res
}

// A new workspace space: space.new with the main tab, then the branch's tab in the space.
func TestOpenPlanNewSpace(t *testing.T) {
	root := openFixture(t)
	fakeHerdr(t, noSpaces, spaceAfter)
	res := dryOpen(t)
	if !res.DryRun || len(res.Calls) != 2 || res.Space != "sales-assist" {
		t.Fatalf("result: %+v", res)
	}
	sp := res.Calls[0]
	if sp.Command != "space.new" || sp.Args["name"] != "sales-assist" || sp.Args["folder"] != root || sp.Args["tab"] != "principal" {
		t.Fatalf("space.new: %+v", sp)
	}
	tab := res.Calls[1]
	argv, _ := tab.Args["argv"].([]any)
	if tab.Command != "tab.new" || tab.Args["name"] != "b" || tab.Args["space"] != spacePlaceholder ||
		tab.Args["folder"] != filepath.Join(root, "branches", "b") || fmt.Sprint(argv) != "[claude --name b]" {
		t.Fatalf("tab.new: %+v", tab)
	}
}

// A space that exists is reused: only the branch's tab is added, with the space's id.
func TestOpenPlanExistingSpace(t *testing.T) {
	openFixture(t)
	fakeHerdr(t, withSpace, withSpace)
	res := dryOpen(t)
	if len(res.Calls) != 1 || res.Calls[0].Command != "tab.new" || res.Calls[0].Args["space"] != "sp-1" {
		t.Fatalf("result: %+v", res)
	}
}

// A branch that already has its tab adds nothing.
func TestOpenTabExistsNoop(t *testing.T) {
	openFixture(t)
	fakeHerdr(t, withBranchTab, withBranchTab)
	if res := dryOpen(t); len(res.Calls) != 0 {
		t.Fatalf("calls: %+v", res.Calls)
	}
}

// Not dry: creates the space, finds it by name afterwards, and adds the branch's tab to it.
func TestOpenCreatesSpaceAndTab(t *testing.T) {
	openFixture(t)
	log := fakeHerdr(t, noSpaces, spaceAfter)
	got, err := captureStdout(t, func() error { return cmdOpen([]string{"b", "--json"}) })
	must(t, err)
	var res openResult
	must(t, json.Unmarshal([]byte(got), &res))
	if res.DryRun || len(res.Calls) != 2 {
		t.Fatalf("result: %s", got)
	}
	data, _ := os.ReadFile(log)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "space.new ") || !strings.Contains(lines[1], `"space":"sp-new"`) {
		t.Fatalf("herdr-app do calls:\n%s", data)
	}
}

func TestOpenWithoutHerdrFails(t *testing.T) {
	openFixture(t)
	t.Setenv("PATH", t.TempDir()) // no herdr-app here; HOME is temporary, so ~/.local/bin is empty too
	if err := cmdOpen([]string{"b"}); err == nil || !strings.Contains(err.Error(), "herdr-app not found") {
		t.Fatalf("expected a clear failure, got %v", err)
	}
}

// A claude branch tab gets --name <branch>, so the Herdr tab and the Claude session share a name.
func TestOpenClaudeTabGetsSessionName(t *testing.T) {
	openFixture(t)
	fakeHerdr(t, withSpace, withSpace)
	argvOf := func(res openResult) []any {
		argv, _ := res.Calls[0].Args["argv"].([]any)
		return argv
	}
	if got := argvOf(dryOpen(t)); fmt.Sprint(got) != "[claude --name b]" {
		t.Fatalf("claude argv = %v, want [claude --name b]", got)
	}
	if got := withSessionName([]string{"/usr/local/bin/claude", "--model", "x"}, "b"); fmt.Sprint(got) != "[/usr/local/bin/claude --model x --name b]" {
		t.Fatalf("absolute path to claude: %v", got)
	}
	for _, argv := range [][]string{{"claude", "-n", "mine"}, {"claude", "--name=mine"}, {"claude", "--name", "mine"}, {"claude", "-n=mine"}} {
		if got := withSessionName(argv, "b"); fmt.Sprint(got) != fmt.Sprint(argv) {
			t.Fatalf("%v already named: got %v", argv, got)
		}
	}
	for _, argv := range [][]string{{"pnpm", "dev"}, {"claudette"}, {"echo", "claude"}} {
		if got := withSessionName(argv, "b"); fmt.Sprint(got) != fmt.Sprint(argv) {
			t.Fatalf("%v is not claude: got %v", argv, got)
		}
	}
}
