package msg

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// keyRe matches string literals that are message keys: a known prefix, then a dot.
var keyRe = regexp.MustCompile(`"((?:cmd|usage|help|err|out)\.[a-z0-9_-]+)"`)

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
	for k := range used {
		if _, ok := texts[k]; !ok {
			t.Errorf("key used in code but missing from en.json: %s", k)
		}
	}
	for k := range texts {
		if !used[k] {
			t.Errorf("key in en.json but never used: %s", k)
		}
	}
}
