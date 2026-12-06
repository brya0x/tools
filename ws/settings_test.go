package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteSettingsBlocksSecrets(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".claude", "settings.json")
	if err := writeSettings(p, "/Users/x/ws", nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{`"Read(//Users/x/ws/.secrets/**)"`, `"Edit(//Users/x/ws/.secrets/**)"`, `"allowWrite": []`, `"failIfUnavailable": true`} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %s en:\n%s", want, s)
		}
	}
}
