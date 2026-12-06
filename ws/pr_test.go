package main

import (
	"os"
	"strings"
	"testing"
)

func TestBuildPRBody(t *testing.T) {
	order := []string{"example-3", "example-2", "example-1"}
	urls := map[string]string{"example-3": "https://github.com/o/3/pull/1"}
	b := buildPRBody("example-2", order, urls)
	for _, want := range []string{
		"1. example-3 — https://github.com/o/3/pull/1\n",
		"2. example-2 — (pending)  ← this PR\n",
		"3. example-1 — (pending)\n",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("missing %q in:\n%s", want, b)
		}
	}
}

func TestInstallSteps(t *testing.T) {
	dir := t.TempDir()
	if got := installSteps(dir); len(got) != 0 {
		t.Fatalf("empty repo: %v", got)
	}
	if err := os.WriteFile(dir+"/package.json", []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/package-lock.json", []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := installSteps(dir)
	if len(got) != 1 || strings.Join(got[0], " ") != "npm ci" {
		t.Fatalf("npm with lock: %v", got)
	}
}
