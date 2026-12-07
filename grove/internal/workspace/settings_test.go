package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteSettingsBlocksSecrets(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".claude", "settings.json")
	if err := WriteSettings(p, "/Users/x/ws", nil, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatalf("invalid JSON:\n%s", data)
	}
	s := string(data)
	for _, want := range []string{`"Read(//Users/x/ws/.secrets/**)"`, `"Edit(//Users/x/ws/.secrets/**)"`, `"allowWrite": []`, `"failIfUnavailable": true`} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s in:\n%s", want, s)
		}
	}
}
