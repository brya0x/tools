package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grove/internal/git"
)

// secretsWorkspace makes a workspace with one repo, two [[secrets]] (one of them with no source file)
// and a clone of the repo made by `git init`. Returns the real root and the clone.
func secretsWorkspace(t *testing.T) (root, clone string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, ConfigFile), `[[repos]]
name = "api"
url = "u"

[[secrets]]
file = "api.env.local"
repo = "api"
to   = "extension/.env.local"

[[secrets]]
file = "api.absent"
repo = "api"
to   = "absent.env"

[[secrets]]
file = "api.other"
repo = "api"
to   = "other.env"
`)
	if err := os.MkdirAll(filepath.Join(root, ".secrets"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, ".secrets", "api.env.local"), "TOKEN=1\n")
	write(t, filepath.Join(root, ".secrets", "api.other"), "FROM=secrets\n")
	clone = filepath.Join(root, "branches", "b", "api")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Run(clone, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	return root, clone
}

func TestLinkSecretsLinksHidesAndWarns(t *testing.T) {
	root, clone := secretsWorkspace(t)
	// a file that is already in the clone is never overwritten
	write(t, filepath.Join(clone, "other.env"), "MINE\n")

	missing, err := LinkSecrets(clone)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "absent.env" {
		t.Fatalf("missing = %v, want [absent.env]", missing)
	}
	if _, err := os.Lstat(filepath.Join(clone, "absent.env")); !os.IsNotExist(err) {
		t.Fatal("a missing source was linked")
	}
	link := filepath.Join(clone, "extension", ".env.local")
	target, err := os.Readlink(link)
	if err != nil || target != filepath.Join(root, ".secrets", "api.env.local") {
		t.Fatalf("link %s -> %q (%v)", link, target, err)
	}
	if data, _ := os.ReadFile(filepath.Join(clone, "other.env")); string(data) != "MINE\n" {
		t.Fatalf("existing file overwritten: %q", data)
	}
	if _, err := git.Run(clone, "check-ignore", "-q", "extension/.env.local"); err != nil {
		t.Fatal("linked secret is not ignored by git")
	}
	excl, _ := os.ReadFile(filepath.Join(clone, ".git", "info", "exclude"))
	if !strings.Contains(string(excl), "/extension/.env.local\n") {
		t.Fatalf("exclude:\n%s", excl)
	}

	// a second run changes nothing and does not fail
	if _, err := LinkSecrets(clone); err != nil {
		t.Fatalf("second run: %v", err)
	}
	out, _ := git.Run(clone, "status", "--porcelain", "--untracked-files=all")
	if strings.Contains(out, "extension") || strings.Contains(out, "absent") {
		t.Fatalf("secrets show in git status:\n%s", out) // other.env is the user's own file, not a secret
	}
}

func TestWriteSettingsDenyRulesFromLinks(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "branches", "b", "api", "extension", ".env.local")
	p := filepath.Join(root, ".claude", "settings.json")
	if err := WriteSettings(p, root, []string{link}, nil); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	s := string(data)
	for _, want := range []string{
		`"Read(/` + filepath.Join(root, ".secrets") + `/**)"`,
		`"Read(/` + link + `)"`,
		`"Edit(/` + link + `)"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in:\n%s", want, s)
		}
	}
}
