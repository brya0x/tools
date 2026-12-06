package main

import (
	"strings"
	"testing"
)

func TestBuildPRBody(t *testing.T) {
	order := []string{"example-3", "example-2", "example-1"}
	urls := map[string]string{"example-3": "https://github.com/o/3/pull/1"}
	b := buildPRBody("example-2", order, urls)
	for _, want := range []string{
		"1. example-3 — https://github.com/o/3/pull/1\n",
		"2. example-2 — (pendiente)  ← este PR\n",
		"3. example-1 — (pendiente)\n",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("falta %q en:\n%s", want, b)
		}
	}
}

func TestInstallSteps(t *testing.T) {
	dir := t.TempDir()
	if got := installSteps(dir); len(got) != 0 {
		t.Fatalf("repo vacío: %v", got)
	}
	writeFile(t, dir+"/package.json", "{}")
	writeFile(t, dir+"/package-lock.json", "{}")
	got := installSteps(dir)
	if len(got) != 1 || strings.Join(got[0], " ") != "npm ci" {
		t.Fatalf("npm con lock: %v", got)
	}
}
