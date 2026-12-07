package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrustFolder(t *testing.T) {
	home := t.TempDir() // never the real ~/.claude.json
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	cfg := filepath.Join(home, ".claude.json")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// missing file: not created
	if ok, err := TrustFolder(dir); ok || err == nil {
		t.Fatalf("missing file: ok=%v err=%v", ok, err)
	}
	if _, err := os.Stat(cfg); err == nil {
		t.Fatal("created ~/.claude.json")
	}

	// corrupt file: left byte-identical
	bad := []byte(`{"projects": [`)
	if err := os.WriteFile(cfg, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := TrustFolder(dir); ok || err == nil {
		t.Fatalf("corrupt file: ok=%v err=%v", ok, err)
	}
	if got, _ := os.ReadFile(cfg); !bytes.Equal(got, bad) {
		t.Fatalf("corrupt file changed: %s", got)
	}

	// sets the key, keeps the rest (big numbers, "<>&", sibling keys) and the mode
	orig := `{"numStartups": 12345678901234567890, "tip": "a<b&c>", "projects": {"/other": {"x": 1}, "` + dir + `": {"allowedTools": []}}}`
	if err := os.WriteFile(cfg, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := TrustFolder(dir); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	got, _ := os.ReadFile(cfg)
	for _, want := range []string{"12345678901234567890", `"a<b&c>"`, `"/other"`, `"allowedTools": []`, `"hasTrustDialogAccepted": true`} {
		if !strings.Contains(string(got), want) {
			t.Fatalf("missing %s in:\n%s", want, got)
		}
	}
	if fi, _ := os.Stat(cfg); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}

	// already trusted: no write
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(cfg, old, old); err != nil {
		t.Fatal(err)
	}
	if ok, err := TrustFolder(dir); !ok || err != nil {
		t.Fatalf("again: ok=%v err=%v", ok, err)
	}
	if fi, _ := os.Stat(cfg); !fi.ModTime().Equal(old) {
		t.Fatal("rewrote an already trusted file")
	}
	if left, _ := filepath.Glob(filepath.Join(home, ".claude.json.grove-*")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}
