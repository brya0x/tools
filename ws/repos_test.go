package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseRepos(t *testing.T) {
	src := "# comment\n\nexample-3 git@x:3.git\n  example-2   https://x/2.git  \n"
	got, err := parseRepos(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []repo{{"example-3", "git@x:3.git"}, {"example-2", "https://x/2.git"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseReposRejects(t *testing.T) {
	cases := map[string]string{
		"empty":          "\n# nothing\n",
		"one field":      "only-name\n",
		"three fields":   "a b c\n",
		"duplicate":      "a u\na v\n",
		"reserved":       "branches u\n",
		"secrets folder": ".secrets u\n",
		"bad name":       "../x u\n",
		"url with dash":  "a -u\n",
	}
	for name, src := range cases {
		if _, err := parseRepos(src); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestOpenWorkspaceWalksUp(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "repos.txt"), []byte("a u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deep := filepath.Join(root, "branches", "x", "a")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	w, err := openWorkspace(deep)
	if err != nil {
		t.Fatal(err)
	}
	if w.Root != root || len(w.Repos) != 1 {
		t.Errorf("root=%s repos=%v", w.Root, w.Repos)
	}
}
