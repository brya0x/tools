package cli

import (
	"connectors/internal/config"
	"connectors/internal/mcp"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fake replaces `claude mcp` for one test and returns what it was called with.
func fake(t *testing.T, out string, err error) *[][]string {
	t.Helper()
	var calls [][]string
	old := claudeMCP
	claudeMCP = func(args ...string) (string, error) {
		calls = append(calls, args)
		return out, err
	}
	t.Cleanup(func() { claudeMCP = old })
	return &calls
}

func TestAddHTTPAndStdio(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"http", "sentry", "https://mcp.sentry.dev/mcp"},
			[]string{"add", "--scope", "user", "--transport", "http", "sentry", "https://mcp.sentry.dev/mcp"}},
		{[]string{"http", "local", "http://localhost:8080/mcp"},
			[]string{"add", "--scope", "user", "--transport", "http", "local", "http://localhost:8080/mcp"}},
		{[]string{"stdio", "fs", "--", "npx", "-y", "server-filesystem", "~/code"},
			[]string{"add", "--scope", "user", "fs", "--", "npx", "-y", "server-filesystem", "~/code"}},
	}
	for _, c := range cases {
		calls := fake(t, "", nil)
		if code := Run(append([]string{"add"}, c.args...)); code != 0 {
			t.Fatalf("%v: exit %d", c.args, code)
		}
		if !reflect.DeepEqual(*calls, [][]string{c.want}) {
			t.Errorf("%v:\n got  %v\n want %v", c.args, *calls, c.want)
		}
	}
}

func TestAddRefusals(t *testing.T) {
	cases := []struct {
		args []string
		exit int
	}{
		{[]string{"add", "graphql", "kanvas"}, exitUsage},                                        // needs --url
		{[]string{"add", "graphql", "kanvas", "--url", "http://example.com/graphql"}, exitUsage}, // http only for localhost
		{[]string{"add", "graphql", "kanvas", "--url", "https://x/graphql", "--mutations", "yes"}, exitUsage},
		{[]string{"add", "graphql", "kanvas", "--url", "https://x/graphql", "--header", "bad header"}, exitUsage},
		{[]string{"serve"}, exitUsage},
		{[]string{"rm"}, exitUsage},
		{[]string{"add", "http", "x", "https://x", "--header", "A: b"}, exitNotImpl},
		{[]string{"add", "stdio", "x", "--env", "K=v", "--", "cmd"}, exitNotImpl},
		{[]string{"add", "http", "x", "http://example.com/mcp"}, exitUsage}, // http only for localhost
		{[]string{"add", "http", "bad name", "https://x"}, exitUsage},
		{[]string{"add", "http", "x"}, exitUsage},
		{[]string{"add", "stdio", "x"}, exitUsage}, // stdio needs a command after "--"
		{[]string{"add", "ftp", "x", "https://x"}, exitUsage},
		{[]string{"secret", "get", "x", "Authorization"}, exitUsage},
		{[]string{"secret", "set", "bad name", "Authorization"}, exitUsage},
		{[]string{"nope"}, exitUsage},
	}
	for _, c := range cases {
		calls := fake(t, "", nil)
		if code := Run(c.args); code != c.exit {
			t.Errorf("%v: exit %d, want %d", c.args, code, c.exit)
		}
		if len(*calls) != 0 {
			t.Errorf("%v: claude was called: %v", c.args, *calls)
		}
	}
}

func TestAddClaudeFailure(t *testing.T) {
	fake(t, "boom", errors.New("exit status 1"))
	if code := Run([]string{"add", "http", "x", "https://x"}); code != exitFail {
		t.Errorf("exit %d, want %d", code, exitFail)
	}
}

func TestLs(t *testing.T) {
	fake(t, "claude.ai Slack: https://mcp.slack.com/mcp - ! Needs authentication\n", nil)
	if code := Run([]string{"ls", "--json"}); code != 0 {
		t.Errorf("exit %d", code)
	}
	fake(t, "nothing useful", errors.New("exit status 1"))
	if code := Run([]string{"ls"}); code != exitFail {
		t.Errorf("empty list: exit %d, want %d", code, exitFail)
	}
}

// rig points the config file at a temp dir and replaces the Keychain with a map.
type rig struct {
	store map[string]string // "name/header" -> origin
	calls *[][]string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	t.Setenv("CONNECTORS_CONFIG", filepath.Join(t.TempDir(), "connectors.json"))
	r := &rig{store: map[string]string{}, calls: fake(t, "", nil)}
	oldP, oldE, oldD, oldB, oldR := putSecret, secretExists, delSecret, binaryPath, readSecret
	t.Cleanup(func() { putSecret, secretExists, delSecret, binaryPath, readSecret = oldP, oldE, oldD, oldB, oldR })
	binaryPath = func() (string, error) { return "/opt/connectors", nil }
	putSecret = func(name, header, origin, value, exe string) error {
		if value == "" || exe != "/opt/connectors" {
			t.Errorf("putSecret(%q, %q)", value, exe)
		}
		r.store[name+"/"+header] = origin
		return nil
	}
	secretExists = func(name, header string) bool { _, ok := r.store[name+"/"+header]; return ok }
	delSecret = func(name, header string) error { delete(r.store, name+"/"+header); return nil }
	return r
}

func TestAddGraphqlSecretSetStatusRm(t *testing.T) {
	r := newRig(t)
	if code := Run([]string{"add", "graphql", "kanvas", "--url", "https://api.example.com/graphql", "--header", "X-Key", "--header", "X-App"}); code != 0 {
		t.Fatalf("add: exit %d", code)
	}
	want := []string{"add", "--scope", "user", "kanvas", "--", "/opt/connectors", "serve", "kanvas"}
	if !reflect.DeepEqual((*r.calls)[0], want) {
		t.Errorf("claude called with %v", (*r.calls)[0])
	}
	cfg, _ := os.ReadFile(os.Getenv("CONNECTORS_CONFIG"))
	if !strings.Contains(string(cfg), `"mutations": "block"`) || !strings.Contains(string(cfg), "X-Key") {
		t.Errorf("config: %s", cfg)
	}

	// secret set: only for a header the connector lists; the value is stored with the approved origin.
	readSecret = func(prompt string) (string, error) {
		if !strings.Contains(prompt, "https://api.example.com") {
			t.Errorf("prompt does not show the origin: %q", prompt)
		}
		return "v", nil
	}
	if code := Run([]string{"secret", "set", "kanvas", "X-Key"}); code != 0 {
		t.Fatalf("set: exit %d", code)
	}
	if r.store["kanvas/X-Key"] != "https://api.example.com" {
		t.Errorf("store: %v", r.store)
	}
	if code := Run([]string{"secret", "set", "kanvas", "Other"}); code != exitFail {
		t.Errorf("unknown header: exit %d", code)
	}
	if code := Run([]string{"secret", "set", "ghost", "X-Key"}); code != exitFail {
		t.Errorf("unknown connector: exit %d", code)
	}
	readSecret = func(string) (string, error) { return "", nil }
	if code := Run([]string{"secret", "set", "kanvas", "X-App"}); code != exitFail || len(r.store) != 1 {
		t.Errorf("empty value: exit %d store %v", code, r.store)
	}
	if code := Run([]string{"secret", "status", "kanvas", "--json"}); code != 0 {
		t.Errorf("status: exit %d", code)
	}

	if code := Run([]string{"rm", "kanvas"}); code != 0 {
		t.Fatalf("rm: exit %d", code)
	}
	if len(r.store) != 0 {
		t.Errorf("secrets left: %v", r.store)
	}
	if last := (*r.calls)[len(*r.calls)-1]; !reflect.DeepEqual(last, []string{"remove", "kanvas", "--scope", "user"}) {
		t.Errorf("claude called with %v", last)
	}
	if code := Run([]string{"rm", "kanvas"}); code != exitFail {
		t.Errorf("second rm: exit %d", code)
	}
}

func TestAddGraphqlToleratesExisting(t *testing.T) {
	newRig(t)
	fake(t, "MCP server kanvas already exists in user config", errors.New("exit status 1"))
	if code := Run([]string{"add", "graphql", "kanvas", "--url", "http://127.0.0.1:9/graphql", "--mutations", "ask"}); code != 0 {
		t.Errorf("exit %d", code)
	}
	fake(t, "boom", errors.New("exit status 1"))
	if code := Run([]string{"add", "graphql", "other", "--url", "https://x/graphql"}); code != exitFail {
		t.Errorf("claude failure: exit %d", code)
	}
}

func TestEnrich(t *testing.T) {
	r := newRig(t)
	r.store["kanvas/X-Key"] = "o"
	list := mcp.Parse("kanvas: /opt/connectors serve kanvas - ✔ Connected\nplain: /bin/x serve plain - ✔ Connected\n")
	enrich(list, config.File{Connectors: map[string]config.Connector{
		"kanvas": {Kind: "graphql", URL: "https://api.example.com/graphql", Headers: []string{"X-Key", "X-App"}, Mutations: "block"},
	}})
	k := list[0]
	if k.Kind != "graphql" || k.Target != "https://api.example.com/graphql" || k.Mutations != "block" ||
		!reflect.DeepEqual(k.Secrets, []mcp.Secret{{Name: "X-Key", IsSet: true}, {Name: "X-App"}}) {
		t.Errorf("kanvas: %+v", k)
	}
	if list[1].Kind != "stdio" {
		t.Errorf("a server not in the config must stay stdio: %+v", list[1])
	}
}
