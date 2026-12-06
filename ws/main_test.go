package main

import (
	"os"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Flags work before or after the positional argument (agents write them both ways).
func TestParseCmdFlagsAnywhere(t *testing.T) {
	pos, o, err := parseCmd("status", "status <branch>", []string{"saludo", "--json"}, false)
	if err != nil || !o.json || len(pos) != 1 || pos[0] != "saludo" {
		t.Fatalf("pos=%v o=%+v err=%v", pos, o, err)
	}
	pos, o, err = parseCmd("push", "push <branch>", []string{"--dry-run", "feat", "--json"}, true)
	if err != nil || !o.json || !o.dry || len(pos) != 1 || pos[0] != "feat" {
		t.Fatalf("pos=%v o=%+v err=%v", pos, o, err)
	}
}

func TestParseCmdUnknownFlag(t *testing.T) {
	if _, _, err := parseCmd("status", "status <branch>", []string{"x", "--dry-run"}, false); err == nil {
		t.Fatal("--dry-run must not exist for status")
	}
}

func TestWantsJSON(t *testing.T) {
	if !wantsJSON([]string{"pr", "x", "--json"}) || !wantsJSON([]string{"publish", "x", "-json"}) || wantsJSON([]string{"pr", "x"}) {
		t.Fatal("wantsJSON")
	}
}
