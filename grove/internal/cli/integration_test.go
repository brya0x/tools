package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grove/internal/git"
)

// fixture creates a workspace whose repo origin is a local bare repo, and returns the real root path.
func fixture(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(base, "seed")
	must(t, os.Mkdir(seed, 0o755))
	must(t, os.WriteFile(filepath.Join(seed, "README.md"), []byte("hello\n"), 0o644))
	gitT(t, seed, "init", "-q", "-b", "main")
	gitT(t, seed, "add", "-A")
	gitT(t, seed, "commit", "-q", "-m", "initial")
	remote := filepath.Join(base, "remote.git")
	gitT(t, base, "clone", "-q", "--bare", seed, remote)
	root := filepath.Join(base, "ws")
	must(t, os.Mkdir(root, 0o755))
	must(t, os.WriteFile(filepath.Join(root, "repos.txt"), []byte("# test\n\nrepo1 "+remote+"\n"), 0o644))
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
	must(t, cmdInit(nil))

	// test secrets: never read, only the links are checked
	must(t, os.MkdirAll(filepath.Join(root, ".secrets", "repo1", "sub"), 0o700))
	must(t, os.WriteFile(filepath.Join(root, ".secrets", "repo1", ".env"), []byte("X=1"), 0o600))
	must(t, os.WriteFile(filepath.Join(root, ".secrets", "repo1", "sub", "c.json"), []byte("{}"), 0o600))

	// init is idempotent: no duplicated .gitignore lines, links stay intact
	must(t, cmdInit(nil))
	gi, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if n := strings.Count(string(gi), "/repo1/\n"); n != 1 {
		t.Fatalf(".gitignore has %d /repo1/ lines", n)
	}
	if !strings.Contains(string(gi), "/branches/\n") || !strings.Contains(string(gi), "/.secrets/\n") {
		t.Fatalf(".gitignore incomplete:\n%s", gi)
	}

	// new branch with "/" and secrets linked, including subfolders
	must(t, cmdBranch([]string{"feat/x", "repo1"}))
	wt := filepath.Join(root, "branches", "feat", "x", "repo1")
	for _, rel := range []string{".env", "sub/c.json"} {
		fi, err := os.Lstat(filepath.Join(wt, rel))
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s is not a link: %v", rel, err)
		}
	}
	excl, _ := os.ReadFile(filepath.Join(root, "repo1", ".git", "info", "exclude"))
	if !strings.Contains(string(excl), "/.env\n") || !strings.Contains(string(excl), "/sub/c.json\n") {
		t.Fatalf("exclude without the secrets:\n%s", excl)
	}

	// settings.json is valid JSON with absolute "//" rules and allowWrite for each repo .git
	data, err := os.ReadFile(filepath.Join(root, "branches", "feat", "x", ".claude", "settings.json"))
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
	if !contains(s.Sandbox.Filesystem.AllowWrite, filepath.Join(root, "repo1", ".git")) {
		t.Fatalf("allowWrite: %v", s.Sandbox.Filesystem.AllowWrite)
	}

	// repeating branch rewrites an outdated lock from an older grove
	settings := filepath.Join(root, "branches", "feat", "x", ".claude", "settings.json")
	must(t, os.WriteFile(settings, []byte(`{"permissions":{"deny":["Read(**/.env*)"]}}`), 0o644))
	must(t, cmdBranch([]string{"feat/x", "repo1"}))
	if data, _ := os.ReadFile(settings); strings.Contains(string(data), "**/.env*") {
		t.Fatalf("settings not rewritten:\n%s", data)
	}

	// an existing branch is reused, not recreated
	gitT(t, filepath.Join(root, "repo1"), "branch", "otra")
	must(t, cmdBranch([]string{"otra", "repo1"}))
	if got := strings.TrimSpace(gitT(t, filepath.Join(root, "branches", "otra", "repo1"), "rev-parse", "--abbrev-ref", "HEAD")); got != "otra" {
		t.Fatalf("worktree on %q, want otra", got)
	}

	// rm with uncommitted changes: does not force, does not delete
	must(t, os.WriteFile(filepath.Join(wt, "new.txt"), []byte("x"), 0o644))
	if err := cmdRm([]string{"feat/x"}); err == nil {
		t.Fatal("rm should fail with uncommitted changes")
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("rm failed but deleted the worktree")
	}
	must(t, os.Remove(filepath.Join(wt, "new.txt")))

	// clean rm: removes worktree and folder (and empty parents); the git branch stays
	must(t, cmdRm([]string{"feat/x"}))
	if _, err := os.Stat(filepath.Join(root, "branches", "feat")); !os.IsNotExist(err) {
		t.Fatal("branches/feat was left behind")
	}
	gitT(t, filepath.Join(root, "repo1"), "show-ref", "--verify", "refs/heads/feat/x")
}

// status without a branch finds worktrees the app left in <repo>/.claude/worktrees/.
func TestStatusFindsAppWorktrees(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	must(t, cmdInit(nil))
	repo1 := filepath.Join(root, "repo1")
	gitT(t, repo1, "worktree", "add", "-q", "-b", "app1", filepath.Join(repo1, ".claude", "worktrees", "app1"))
	w, err := openHere()
	must(t, err)
	got := w.AppWorktrees()
	if len(got) != 1 || got[0].Branch != "app1" || got[0].Repo != "repo1" {
		t.Fatalf("AppWorktrees = %+v", got)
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
