package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture crea un workspace con un repo cuyo origin es un bare local, y devuelve la raíz (ruta real).
func fixture(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	seed := filepath.Join(base, "seed")
	must(t, os.Mkdir(seed, 0o755))
	must(t, os.WriteFile(filepath.Join(seed, "README.md"), []byte("hola\n"), 0o644))
	gitT(t, seed, "init", "-q", "-b", "main")
	gitT(t, seed, "add", "-A")
	gitT(t, seed, "commit", "-q", "-m", "inicial")
	remote := filepath.Join(base, "remote.git")
	gitT(t, base, "clone", "-q", "--bare", seed, remote)
	root := filepath.Join(base, "ws")
	must(t, os.Mkdir(root, 0o755))
	must(t, os.WriteFile(filepath.Join(root, "repos.txt"), []byte("# prueba\n\nrepo1 "+remote+"\n"), 0o644))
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
	out, err := git(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t.t"}, args...)...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestInitBranchRm(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	must(t, cmdInit(nil))

	// secrets de prueba: nunca se leen; solo se comprueba el enlace
	must(t, os.MkdirAll(filepath.Join(root, ".secrets", "repo1", "sub"), 0o700))
	must(t, os.WriteFile(filepath.Join(root, ".secrets", "repo1", ".env"), []byte("X=1"), 0o600))
	must(t, os.WriteFile(filepath.Join(root, ".secrets", "repo1", "sub", "c.json"), []byte("{}"), 0o600))

	// init idempotente: no duplica líneas del .gitignore ni rompe el enlace
	must(t, cmdInit(nil))
	gi, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if n := strings.Count(string(gi), "/repo1/\n"); n != 1 {
		t.Fatalf(".gitignore tiene %d líneas /repo1/", n)
	}
	if !strings.Contains(string(gi), "/branches/\n") || !strings.Contains(string(gi), "/.secrets/\n") {
		t.Fatalf(".gitignore incompleto:\n%s", gi)
	}

	// branch nueva con "/" y secrets enlazados con subcarpetas
	must(t, cmdBranch([]string{"feat/x", "repo1"}))
	wt := filepath.Join(root, "branches", "feat", "x", "repo1")
	for _, rel := range []string{".env", "sub/c.json"} {
		fi, err := os.Lstat(filepath.Join(wt, rel))
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s no es un enlace: %v", rel, err)
		}
	}
	excl, _ := os.ReadFile(filepath.Join(root, "repo1", ".git", "info", "exclude"))
	if !strings.Contains(string(excl), "/.env\n") || !strings.Contains(string(excl), "/sub/c.json\n") {
		t.Fatalf("exclude sin los secrets:\n%s", excl)
	}

	// settings.json válido con reglas absolutas "//" y allowWrite con el .git de cada repo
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
		t.Fatalf("settings.json no es JSON válido: %v", err)
	}
	wantDeny := "Read(/" + filepath.Join(root, ".secrets") + "/**)" // "//ruta" absoluta
	if !contains(s.Permissions.Deny, wantDeny) || !contains(s.Permissions.Deny, "Read(**/.env*)") {
		t.Fatalf("deny: %v", s.Permissions.Deny)
	}
	if !s.Sandbox.Enabled || len(s.Sandbox.Filesystem.DenyRead) != 1 || s.Sandbox.Filesystem.DenyRead[0] != filepath.Join(root, ".secrets") {
		t.Fatalf("sandbox: %+v", s.Sandbox)
	}
	if !contains(s.Sandbox.Filesystem.AllowWrite, filepath.Join(root, "repo1", ".git")) {
		t.Fatalf("allowWrite: %v", s.Sandbox.Filesystem.AllowWrite)
	}

	// rama existente se reutiliza (no se crea de nuevo)
	gitT(t, filepath.Join(root, "repo1"), "branch", "otra")
	must(t, cmdBranch([]string{"otra", "repo1"}))
	if got := strings.TrimSpace(gitT(t, filepath.Join(root, "branches", "otra", "repo1"), "rev-parse", "--abbrev-ref", "HEAD")); got != "otra" {
		t.Fatalf("worktree en %q, want otra", got)
	}

	// rm con cambios sin commit: no fuerza, no borra
	must(t, os.WriteFile(filepath.Join(wt, "nuevo.txt"), []byte("x"), 0o644))
	if err := cmdRm([]string{"feat/x"}); err == nil {
		t.Fatal("rm debería fallar con cambios sin commit")
	}
	if _, err := os.Stat(wt); err != nil {
		t.Fatal("rm falló pero borró el worktree")
	}
	must(t, os.Remove(filepath.Join(wt, "nuevo.txt")))

	// rm limpio: quita worktree y carpeta (y padres vacíos), la rama de git se queda
	must(t, cmdRm([]string{"feat/x"}))
	if _, err := os.Stat(filepath.Join(root, "branches", "feat")); !os.IsNotExist(err) {
		t.Fatal("quedó branches/feat")
	}
	gitT(t, filepath.Join(root, "repo1"), "show-ref", "--verify", "refs/heads/feat/x")
}

// status sin rama detecta worktrees que dejó la app en <repo>/.claude/worktrees/.
func TestStatusFindsAppWorktrees(t *testing.T) {
	root := fixture(t)
	t.Chdir(root)
	must(t, cmdInit(nil))
	repo1 := filepath.Join(root, "repo1")
	gitT(t, repo1, "worktree", "add", "-q", "-b", "app1", filepath.Join(repo1, ".claude", "worktrees", "app1"))
	w, err := openHere()
	must(t, err)
	got := appWorktrees(w)
	if len(got) != 1 || got[0].Branch != "app1" || got[0].Repo != "repo1" {
		t.Fatalf("appWorktrees = %+v", got)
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
