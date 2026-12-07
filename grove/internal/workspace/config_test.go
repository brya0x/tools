package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fullConfig = `
name = "sales-assist"

[[repos]]
name  = "kanvas-ecosystem-api"
url   = "https://github.com/bakaphp/kanvas-ecosystem-api.git"
setup = ["composer install"]

[[repos]]
name = "jitsubai"
url  = "git@github.com:bakaphp/jitsubai.git"

[ports]
base = 20000
step = 100

[ports.offsets]
console_api = 3
console_web = 2

[apps.console-api]
repo = "jitsubai"
dir  = "console/api"
cmd  = "pnpm dev --port $GROVE_PORT_CONSOLE_API"

[herdr]
space = "{name}"
argv = ["claude"]
`

func TestParseConfigFull(t *testing.T) {
	c, err := ParseConfig(fullConfig)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "sales-assist" || len(c.Repos) != 2 || c.Repos[0].Name != "kanvas-ecosystem-api" {
		t.Fatalf("repos/name: %+v", c)
	}
	if !reflect.DeepEqual(c.Repos[0].Setup, []string{"composer install"}) {
		t.Fatalf("setup: %v", c.Repos[0].Setup)
	}
	if c.Ports.Base != 20000 || c.Ports.Step != 100 || c.Ports.Offsets["console_web"] != 2 {
		t.Fatalf("ports: %+v", c.Ports)
	}
	if a := c.Apps["console-api"]; a.Repo != "jitsubai" || a.Dir != "console/api" {
		t.Fatalf("app: %+v", a)
	}
	if c.Herdr.Space != "{name}" || c.Herdr.Main != "principal" || !reflect.DeepEqual(c.Herdr.Argv, []string{"claude"}) {
		t.Fatalf("herdr: %+v", c.Herdr)
	}
}

func TestParseConfigDefaults(t *testing.T) {
	c, err := ParseConfig("")
	if err != nil {
		t.Fatal(err)
	}
	if c.Ports.Base != defaultBase || c.Ports.Step != defaultStep || c.Herdr.Space != defaultSpace || c.Herdr.Main != defaultMain {
		t.Fatalf("defaults: %+v", c)
	}
}

func TestParseConfigRejects(t *testing.T) {
	cases := map[string]struct{ src, want string }{
		"unknown key":     {"nmae = \"x\"\n", "nmae"},
		"old tabs":        {"[[herdr.tabs]]\nname = \"t\"\n", "herdr.tabs"},
		"syntax line":     {"name = \n", "line 1"},
		"type":            {"[ports]\nbase = \"x\"\n", "base"},
		"reserved repo":   {"[[repos]]\nname = \"branches\"\nurl = \"u\"\n", "repos[1].name"},
		"repo name":       {"[[repos]]\nname = \"a/b\"\nurl = \"u\"\n", "repos[1].name"},
		"duplicate repo":  {"[[repos]]\nname = \"a\"\nurl = \"u\"\n[[repos]]\nname = \"a\"\nurl = \"v\"\n", "repos[2].name"},
		"url with dash":   {"[[repos]]\nname = \"a\"\nurl = \"-u\"\n", "repos[1].url"},
		"empty url":       {"[[repos]]\nname = \"a\"\n", "repos[1].url"},
		"step negative":   {"[ports]\nstep = -5\n", "ports.step"},
		"base too low":    {"[ports]\nbase = 80\n", "ports.base"},
		"offset name":     {"[ports.offsets]\nConsole = 1\n", "ports.offsets.Console"},
		"offset too big":  {"[ports.offsets]\nweb = 100\n", "ports.offsets.web"},
		"offset same":     {"[ports.offsets]\na = 1\nb = 1\n", "ports.offsets.b"},
		"offset dup key":  {"[ports.offsets]\na = 1\na = 2\n", "line"},
		"port overflow":   {"[ports]\nbase = 65000\nstep = 100\n[ports.offsets]\nweb = 600\n", "ports"},
		"app no repo":     {"[apps.x]\nrepo = \"nope\"\ncmd = \"true\"\n", "apps.x"},
		"app no cmd":      {"[[repos]]\nname = \"a\"\nurl = \"u\"\n[apps.x]\nrepo = \"a\"\n", "apps.x"},
		"app dir escapes": {"[[repos]]\nname = \"a\"\nurl = \"u\"\n[apps.x]\nrepo = \"a\"\ncmd = \"true\"\ndir = \"../b\"\n", "apps.x"},
	}
	for name, c := range cases {
		_, err := ParseConfig(c.src)
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not name %q", name, err, c.want)
		}
	}
}

func TestPortsOf(t *testing.T) {
	c, err := ParseConfig(fullConfig)
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.PortsOf(2)
	if err != nil {
		t.Fatal(err)
	}
	if got["console_api"] != 20203 || got["console_web"] != 20202 {
		t.Fatalf("ports of slot 2: %v", got)
	}
	c.Ports.Base, c.Ports.Step = 65000, 100
	if _, err := c.PortsOf(6); err == nil {
		t.Fatal("slot 6 passes 65535 and must fail")
	}
}

// Conversion: repos.txt becomes grove.toml (same repos, same order), and repos.txt is removed.
func TestInitConfigConverts(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "repos.txt"), "# two\nfirst git@x:1.git\nsecond https://x/2.git\n")
	got, state, err := InitConfig(root)
	if err != nil || state != "converted" || got != root {
		t.Fatalf("InitConfig = %q %q %v", got, state, err)
	}
	if _, err := os.Stat(filepath.Join(root, "repos.txt")); !os.IsNotExist(err) {
		t.Fatal("repos.txt not removed")
	}
	w, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Repos) != 2 || w.Repos[0].Name != "first" || w.Repos[1].URL != "https://x/2.git" {
		t.Fatalf("converted repos: %+v", w.Repos)
	}
	if w.Name != filepath.Base(root) {
		t.Fatalf("name %q", w.Name)
	}
}

func TestInitConfigKeepsExisting(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, ConfigFile), "name = \"mine\"\n")
	write(t, filepath.Join(root, "repos.txt"), "a u\n")
	_, state, err := InitConfig(root)
	if err != nil || state != "exists" {
		t.Fatalf("state %q err %v", state, err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, ConfigFile)); string(data) != "name = \"mine\"\n" {
		t.Fatal("existing grove.toml was overwritten")
	}
	if _, err := os.Stat(filepath.Join(root, "repos.txt")); err != nil {
		t.Fatal("repos.txt removed although grove.toml exists")
	}
}

// A fresh folder gets the commented template, which must load (with no repos yet).
func TestInitConfigCreatesTemplate(t *testing.T) {
	root := t.TempDir()
	_, state, err := InitConfig(root)
	if err != nil || state != "created" {
		t.Fatalf("state %q err %v", state, err)
	}
	data, _ := os.ReadFile(filepath.Join(root, ConfigFile))
	for _, section := range []string{"[[repos]]", "[ports]", "[ports.offsets]", "[apps.", "[herdr]", "\"principal\""} {
		if !strings.Contains(string(data), section) {
			t.Errorf("template has no %s", section)
		}
	}
	if _, err := Open(root); err != nil {
		t.Fatalf("template does not load: %v", err)
	}
}

func TestOpenLegacyRepos(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "repos.txt"), "a u\n")
	if _, err := Open(root); err == nil || !strings.Contains(err.Error(), "grove init") {
		t.Fatalf("legacy workspace error: %v", err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseSecrets(t *testing.T) {
	c, err := ParseConfig(`[[repos]]
name = "jitsubai"
url = "u"

[[secrets]]
file = "jitsubai.extension.env.local"
repo = "jitsubai"
to   = "extension/.env.local"
`)
	if err != nil {
		t.Fatal(err)
	}
	got := c.SecretsOf("jitsubai")
	if len(got) != 1 || got[0].To != "extension/.env.local" || len(c.SecretsOf("other")) != 0 {
		t.Fatalf("secrets: %+v", got)
	}
}

func TestParseSecretsRejects(t *testing.T) {
	const repo = "[[repos]]\nname = \"x\"\nurl = \"u\"\n"
	secret := func(file, repoName, to string) string {
		return "\n[[secrets]]\nfile = \"" + file + "\"\nrepo = \"" + repoName + "\"\nto = \"" + to + "\"\n"
	}
	cases := map[string]struct{ src, want string }{
		"file with slash": {repo + secret("a/b.env", "x", ".env"), "secrets[1].file"},
		"file empty":      {repo + secret("", "x", ".env"), "secrets[1].file"},
		"file dup":        {repo + secret("f", "x", "a") + secret("f", "x", "b"), "secrets[2].file"},
		"unknown repo":    {repo + secret("f", "nope", ".env"), "secrets[1].repo"},
		"to absolute":     {repo + secret("f", "x", "/etc/passwd"), "secrets[1].to"},
		"to dotdot":       {repo + secret("f", "x", "../other/.env"), "secrets[1].to"},
		"to dot":          {repo + secret("f", "x", "."), "secrets[1].to"},
		"to dup per repo": {repo + secret("f", "x", ".env") + secret("g", "x", "./.env"), "secrets[2].to"},
	}
	for name, c := range cases {
		_, err := ParseConfig(c.src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want it to name %s", name, err, c.want)
		}
	}
}
