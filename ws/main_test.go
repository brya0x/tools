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

// Los flags valen antes o después del argumento posicional (agentes los ponen de las dos formas).
func TestParseCmdFlagsAnywhere(t *testing.T) {
	pos, o, err := parseCmd("status", "status <rama>", []string{"saludo", "--json"}, false)
	if err != nil || !o.json || len(pos) != 1 || pos[0] != "saludo" {
		t.Fatalf("pos=%v o=%+v err=%v", pos, o, err)
	}
	pos, o, err = parseCmd("push", "push <rama>", []string{"--dry-run", "feat", "--json"}, true)
	if err != nil || !o.json || !o.dry || len(pos) != 1 || pos[0] != "feat" {
		t.Fatalf("pos=%v o=%+v err=%v", pos, o, err)
	}
}

func TestParseCmdUnknownFlag(t *testing.T) {
	if _, _, err := parseCmd("status", "status <rama>", []string{"x", "--dry-run"}, false); err == nil {
		t.Fatal("--dry-run no debe existir en status")
	}
}

func TestWantsJSON(t *testing.T) {
	if !wantsJSON([]string{"pr", "x", "--json"}) || wantsJSON([]string{"pr", "x"}) {
		t.Fatal("wantsJSON")
	}
}
