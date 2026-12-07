package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grove/internal/git"
	"grove/internal/workspace"
)

// fixture creates a workspace with two repos whose origins are local bare repos (file:// URLs,
// partial clone allowed). Each origin has main and a branch "remote-b". Returns the real root path.
func fixture(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// never the real ~/.claude.json: grove marks the workspace trusted there
	home := filepath.Join(base, "home")
	must(t, os.Mkdir(home, 0o755))
	must(t, os.WriteFile(filepath.Join(home, ".claude.json"), []byte("{}"), 0o600))
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig")) // no user git config in tests
	repos := "# test\n\n"
	for _, name := range []string{"repo1", "repo2"} {
		seed := filepath.Join(base, "seed-"+name)
		must(t, os.Mkdir(seed, 0o755))
		must(t, os.WriteFile(filepath.Join(seed, "README.md"), []byte(name+"\n"), 0o644))
		gitT(t, seed, "init", "-q", "-b", "main")
		gitT(t, seed, "add", "-A")
		gitT(t, seed, "commit", "-q", "-m", "initial")
		gitT(t, seed, "switch", "-q", "-c", "remote-b")
		must(t, os.WriteFile(filepath.Join(seed, "remote.txt"), []byte("r\n"), 0o644))
		gitT(t, seed, "add", "-A")
		gitT(t, seed, "commit", "-q", "-m", "on remote-b")
		gitT(t, seed, "switch", "-q", "main")
		remote := filepath.Join(base, name+".git")
		gitT(t, base, "clone", "-q", "--bare", seed, remote)
		gitT(t, remote, "config", "uploadpack.allowFilter", "true")
		repos += name + " file://" + remote + "\n"
	}
	root := filepath.Join(base, "ws")
	must(t, os.Mkdir(root, 0o755))
	must(t, os.WriteFile(filepath.Join(root, "repos.txt"), []byte(repos), 0o644))
	return root
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git.Run(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t.t"}, args...)...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestInitBranchRm(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	// an old .gitignore line for a root checkout that no longer exists is dropped
	must(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/repo1/\nnode_modules/\n"), 0o644))
	must(t, cmdInit(nil))
	if _, err := os.Stat(filepath.Join(root, "repo1")); !os.IsNotExist(err) {
		t.Fatal("init cloned repo1 at the root")
	}

	// test secrets: flat files in .secrets/, mapped by [[secrets]]; never read, only the links are checked
	must(t, os.WriteFile(filepath.Join(root, ".secrets", "repo1.env"), []byte("X=1"), 0o600))
	must(t, os.WriteFile(filepath.Join(root, ".secrets", "repo1.c.json"), []byte("{}"), 0o600))
	addSecrets(t, root, `
[[secrets]]
file = "repo1.env"
repo = "repo1"
to   = ".env"

[[secrets]]
file = "repo1.c.json"
repo = "repo1"
to   = "sub/c.json"
`)

	// init is idempotent: no duplicated .gitignore lines, no repo lines
	must(t, cmdInit(nil))
	gi, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if string(gi) != "node_modules/\n/.secrets/\n/branches/\n" {
		t.Fatalf(".gitignore:\n%s", gi)
	}

	// new branch with "/": a partial clone, created from origin's default branch, no upstream yet
	must(t, cmdBranch([]string{"feat/x", "repo1"}))
	bdir := filepath.Join(root, "branches", "feat", "x")
	wt := filepath.Join(bdir, "repo1")
	if got := strings.TrimSpace(gitT(t, wt, "rev-parse", "--abbrev-ref", "HEAD")); got != "feat/x" {
		t.Fatalf("clone on %q, want feat/x", got)
	}
	if gitT(t, wt, "rev-parse", "HEAD") != gitT(t, wt, "rev-parse", "origin/main") {
		t.Fatal("new branch does not start at origin/main")
	}
	if _, err := git.Run(wt, "rev-parse", "@{u}"); err == nil {
		t.Fatal("new branch has an upstream before push")
	}
	if got := strings.TrimSpace(gitT(t, wt, "config", "remote.origin.partialclonefilter")); got != "blob:none" {
		t.Fatalf("not a partial clone: filter %q", got)
	}
	for _, rel := range []string{".env", "sub/c.json"} {
		fi, err := os.Lstat(filepath.Join(wt, rel))
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s is not a link: %v", rel, err)
		}
	}
	excl, _ := os.ReadFile(filepath.Join(wt, ".git", "info", "exclude"))
	if !strings.Contains(string(excl), "/.env\n") || !strings.Contains(string(excl), "/sub/c.json\n") {
		t.Fatalf("exclude without the secrets:\n%s", excl)
	}

	// the workspace root is trusted for Claude Code, which covers the branch folders
	cj, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".claude.json"))
	var cfg struct {
		Projects map[string]struct{ HasTrustDialogAccepted bool } `json:"projects"`
	}
	if err := json.Unmarshal(cj, &cfg); err != nil || !cfg.Projects[root].HasTrustDialogAccepted {
		t.Fatalf("root not trusted: %v\n%s", err, cj)
	}

	// adding a repo later: repo2 joins, repo1 is left as is
	must(t, cmdBranch([]string{"feat/x", "repo1", "repo2"}))
	if got := strings.TrimSpace(gitT(t, filepath.Join(bdir, "repo2"), "rev-parse", "--abbrev-ref", "HEAD")); got != "feat/x" {
		t.Fatalf("repo2 on %q", got)
	}

	// settings.json is valid JSON with absolute "//" rules and allowWrite for each clone's .git
	data, err := os.ReadFile(filepath.Join(bdir, ".claude", "settings.json"))
	must(t, err)
	var s struct {
		Permissions struct{ Deny []string } `json:"permissions"`
		Sandbox     struct {
			Enabled    bool `json:"enabled"`
			Filesystem struct {
				DenyRead   []string `json:"denyRead"`
				AllowWrite []string `json:"allowWrite"`
			} `json:"filesystem"`
		} `json:"sandbox"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("settings.json is not valid JSON: %v", err)
	}
	wantDeny := "Read(/" + filepath.Join(root, ".secrets") + "/**)" // "//path" absolute
	// each secret link is denied by exact path; no glob that would also block versioned .env* files
	if !contains(s.Permissions.Deny, wantDeny) || !contains(s.Permissions.Deny, "Read(/"+filepath.Join(wt, "sub", "c.json")+")") ||
		!contains(s.Permissions.Deny, "Edit(/"+filepath.Join(wt, ".env")+")") {
		t.Fatalf("deny: %v", s.Permissions.Deny)
	}
	for _, d := range s.Permissions.Deny {
		if strings.Contains(d, "*/.env") {
			t.Fatalf("glob rule over .env* files: %s", d)
		}
	}
	if !s.Sandbox.Enabled || len(s.Sandbox.Filesystem.DenyRead) != 1 || s.Sandbox.Filesystem.DenyRead[0] != filepath.Join(root, ".secrets") {
		t.Fatalf("sandbox: %+v", s.Sandbox)
	}
	if !contains(s.Sandbox.Filesystem.AllowWrite, filepath.Join(wt, ".git")) || !contains(s.Sandbox.Filesystem.AllowWrite, filepath.Join(bdir, "repo2", ".git")) {
		t.Fatalf("allowWrite: %v", s.Sandbox.Filesystem.AllowWrite)
	}

	// repeating branch rewrites an outdated lock from an older grove
	settings := filepath.Join(bdir, ".claude", "settings.json")
	must(t, os.WriteFile(settings, []byte(`{"permissions":{"deny":["Read(**/.env*)"]}}`), 0o644))
	must(t, cmdBranch([]string{"feat/x", "repo1"}))
	if data, _ := os.ReadFile(settings); strings.Contains(string(data), "**/.env*") {
		t.Fatalf("settings not rewritten:\n%s", data)
	}

	// a branch that exists on origin is reused and tracks it; so is the default branch itself
	must(t, cmdBranch([]string{"remote-b", "repo1"}))
	rb := filepath.Join(root, "branches", "remote-b", "repo1")
	if got := strings.TrimSpace(gitT(t, rb, "rev-parse", "--abbrev-ref", "HEAD@{u}")); got != "origin/remote-b" {
		t.Fatalf("remote-b tracks %q", got)
	}
	if _, err := os.Stat(filepath.Join(rb, "remote.txt")); err != nil {
		t.Fatal("remote-b content missing")
	}
	must(t, cmdBranch([]string{"main", "repo1"}))
	must(t, cmdRm([]string{"remote-b"}))
	must(t, cmdRm([]string{"main"}))

	// rm refuses, removes nothing and names repo and reason, in each case
	refuses := func(what string) {
		t.Helper()
		err := cmdRm([]string{"feat/x"})
		if err == nil || !strings.Contains(err.Error(), "repo1: ") || !strings.Contains(err.Error(), what) {
			t.Fatalf("rm should refuse with %q, got %v", what, err)
		}
		if _, err := os.Stat(filepath.Join(bdir, "repo2")); err != nil {
			t.Fatal("rm refused but deleted a clone")
		}
	}
	// 1. uncommitted (untracked file only)
	must(t, os.WriteFile(filepath.Join(wt, "new.txt"), []byte("x"), 0o644))
	refuses("uncommitted")
	must(t, os.Remove(filepath.Join(wt, "new.txt")))
	// 2. a commit on a local branch that is not checked out, tree clean
	gitT(t, wt, "switch", "-q", "-c", "side")
	gitT(t, wt, "commit", "-q", "--allow-empty", "-m", "local only")
	gitT(t, wt, "switch", "-q", "feat/x")
	refuses("not on any remote")
	gitT(t, wt, "branch", "-q", "-D", "side")
	// 3. a stash, tree clean
	must(t, os.WriteFile(filepath.Join(wt, "README.md"), []byte("changed\n"), 0o644))
	gitT(t, wt, "stash", "-q")
	refuses("stash")
	gitT(t, wt, "stash", "drop", "-q")

	// pushed work counts as safe: commit, push to the bare origin, then rm succeeds
	must(t, os.WriteFile(filepath.Join(wt, "README.md"), []byte("changed\n"), 0o644))
	gitT(t, wt, "commit", "-q", "-am", "change")
	must(t, cmdPush([]string{"feat/x"}))
	must(t, cmdRm([]string{"feat/x"}))
	if _, err := os.Stat(filepath.Join(root, "branches", "feat")); !os.IsNotExist(err) {
		t.Fatal("branches/feat was left behind")
	}
	gitT(t, filepath.Join(filepath.Dir(root), "repo1.git"), "show-ref", "--verify", "refs/heads/feat/x")
}

// status without a branch finds worktrees the app left inside a branch clone, and the
// link-secrets hook links secrets into them.
func TestAppWorktreeInClone(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	must(t, cmdInit(nil))
	must(t, os.WriteFile(filepath.Join(root, ".secrets", "repo1.env"), []byte("X=1"), 0o600))
	addSecrets(t, root, "\n[[secrets]]\nfile = \"repo1.env\"\nrepo = \"repo1\"\nto = \".env\"\n")
	must(t, cmdBranch([]string{"b", "repo1"}))
	clone := filepath.Join(root, "branches", "b", "repo1")
	app := filepath.Join(clone, ".claude", "worktrees", "app1")
	gitT(t, clone, "worktree", "add", "-q", "-b", "app1", app)
	must(t, cmdLinkSecrets([]string{app}))
	if fi, err := os.Lstat(filepath.Join(app, ".env")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf(".env not linked in the app worktree: %v", err)
	}
	if out := gitT(t, app, "status", "--porcelain"); out != "" {
		t.Fatalf("secret link not hidden from git: %s", out)
	}
	w, err := openHere()
	must(t, err)
	got := w.AppWorktrees()
	if len(got) != 1 || got[0].Branch != "app1" || got[0].Repo != "repo1" || got[0].Path != app {
		t.Fatalf("AppWorktrees = %+v", got)
	}
	// old layout: a folder holding a linked worktree (not a clone) is refused, never deleted
	old := filepath.Join(root, "branches", "old", "repo1")
	gitT(t, clone, "worktree", "add", "-q", "-b", "old", old)
	must(t, os.MkdirAll(filepath.Join(root, "branches", "old", ".claude"), 0o755))
	if err := cmdRm([]string{"old"}); err == nil || !strings.Contains(err.Error(), "not a clone") {
		t.Fatalf("rm should refuse an old-layout worktree: %v", err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("rm deleted an old-layout worktree")
	}

	// a failed clone leaves the clones made before it locked
	setConfig(t, root, "[[repos]]\nname = \"repo1\"\nurl = \"file://"+filepath.Join(filepath.Dir(root), "repo1.git")+"\"\n[[repos]]\nname = \"repo2\"\nurl = \"file:///nonexistent.git\"\n")
	if err := cmdBranch([]string{"half", "repo1", "repo2"}); err == nil {
		t.Fatal("branch should fail for repo2")
	}
	if _, err := os.Stat(filepath.Join(root, "branches", "half", ".claude", "settings.json")); err != nil {
		t.Fatal("no settings.json for the clone that worked")
	}
	if _, err := os.Stat(filepath.Join(root, "branches", "half", "repo2")); !os.IsNotExist(err) {
		t.Fatal("failed clone left behind")
	}

	// uncommitted work in the app worktree blocks rm, even with .claude/ ignored by the clone
	must(t, workspace.AppendLine(filepath.Join(clone, ".git", "info", "exclude"), "/.claude/"))
	must(t, os.WriteFile(filepath.Join(app, "wip.txt"), []byte("x"), 0o644))
	if err := cmdRm([]string{"b"}); err == nil || !strings.Contains(err.Error(), app) {
		t.Fatalf("rm should refuse for the app worktree: %v", err)
	}
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// setConfig replaces the workspace's grove.toml with body.
func setConfig(t *testing.T, root, body string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(root, workspace.ConfigFile), []byte(body), 0o644))
}

// remote is the bare origin of a repo made by fixture.
func remote(root, name string) string {
	return "file://" + filepath.Join(filepath.Dir(root), name+".git")
}

// captureStdout runs f and returns what it wrote to stdout.
func captureStdout(t *testing.T, f func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	must(t, err)
	old := os.Stdout
	os.Stdout = w
	ferr := f()
	os.Stdout = old
	w.Close()
	out, err := io.ReadAll(r)
	must(t, err)
	return string(out), ferr
}

// addSecrets appends [[secrets]] entries to the workspace's grove.toml.
func addSecrets(t *testing.T, root, body string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, workspace.ConfigFile))
	must(t, err)
	setConfig(t, root, string(data)+body)
}
