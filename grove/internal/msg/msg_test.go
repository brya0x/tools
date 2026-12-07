package msg

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// keyRe matches string literals that are message keys: a known prefix, then a dot.
var keyRe = regexp.MustCompile(`"((?:cmd|usage|help|err|out|pr)\.[a-z0-9_-]+)"`)

// Every key used in the code exists in en.json, and every key in en.json is used.
func TestKeysMatchCode(t *testing.T) {
	used := map[string]bool{}
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range keyRe.FindAllStringSubmatch(string(src), -1) {
			used[m[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var missing, unused []string
	for k := range used {
		if _, ok := texts[k]; !ok {
			missing = append(missing, k)
		}
	}
	for k := range texts {
		if !used[k] {
			unused = append(unused, k)
		}
	}
	sort.Strings(missing)
	sort.Strings(unused)
	if len(missing) > 0 {
		t.Errorf("keys used in code but missing from en.json: %v", missing)
	}
	if len(unused) > 0 {
		t.Errorf("keys in en.json not used in code: %v", unused)
	}
}

func TestT(t *testing.T) {
	if got := T("err.no_repo", "x"); got != `no repo "x" in grove.toml` {
		t.Errorf("T = %q", got)
	}
	if got := T("no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key should return itself, got %q", got)
	}
}
