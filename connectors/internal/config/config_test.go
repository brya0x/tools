package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTripAndMode(t *testing.T) {
	t.Setenv("CONNECTORS_CONFIG", filepath.Join(t.TempDir(), "sub", "connectors.json"))
	f, err := Load()
	if err != nil || len(f.Connectors) != 0 {
		t.Fatalf("missing file: %v %v", f, err)
	}
	f.Connectors["kanvas"] = Connector{Kind: "graphql", URL: "https://x.dev/graphql", Headers: []string{"A"}, Mutations: "block"}
	if err := Save(f); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got.Connectors["kanvas"].URL != "https://x.dev/graphql" {
		t.Fatalf("got %v %v", got, err)
	}
	st, _ := os.Stat(Path())
	if st.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v", st.Mode().Perm())
	}
	dir, _ := os.Stat(filepath.Dir(Path()))
	if dir.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", dir.Mode().Perm())
	}
}

func TestURLAndOrigin(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://api.x.dev/graphql":     true,
		"http://localhost:8080/graphql": true,
		"http://127.0.0.1/graphql":      true,
		"http://example.com/graphql":    false,
		"http://localhost.evil.com/x":   false,
		"ftp://x.dev":                   false,
	} {
		if ValidURL(url) != ok {
			t.Errorf("ValidURL(%q) = %v, want %v", url, !ok, ok)
		}
	}
	o, err := Origin("HTTPS://API.X.dev:8443/graphql?a=1")
	if err != nil || o != "https://api.x.dev:8443" {
		t.Errorf("Origin = %q, %v", o, err)
	}
	if _, err := Origin("nope"); err == nil {
		t.Error("Origin(nope) should fail")
	}
}
