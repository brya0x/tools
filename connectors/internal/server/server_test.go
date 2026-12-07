package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectors/internal/config"
	"connectors/internal/gql"
	"connectors/internal/secret"
)

type rig struct {
	hits    int
	lastKey string
	lastDoc string
	secrets map[string]string
	conn    config.Connector
	srv     *httptest.Server
	deps    Deps
}

func newRig(t *testing.T, mutations string) *rig {
	r := &rig{secrets: map[string]string{"X-Key": "s3cr3t-value"}}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.hits++
		r.lastKey = req.Header.Get("X-Key")
		var b struct{ Query string }
		json.NewDecoder(req.Body).Decode(&b)
		r.lastDoc = b.Query
		if strings.Contains(b.Query, "echo") { // an API that leaks the key back
			w.Write([]byte(`{"data":{"echo":"` + r.lastKey + `"}}`))
			return
		}
		if strings.Contains(b.Query, "__schema") {
			w.Write([]byte(`{"data":{"__schema":{"queryType":{"name":"Query"},"types":[{"name":"Query","kind":"OBJECT"}]}}}`))
			return
		}
		w.Write([]byte(`{"data":{"ok":true}}`))
	}))
	t.Cleanup(r.srv.Close)
	r.conn = config.Connector{Kind: "graphql", URL: r.srv.URL, Headers: []string{"X-Key"}, Mutations: mutations}
	r.deps = Deps{
		Name:      "t",
		Connector: func() (config.Connector, error) { return r.conn, nil },
		Secret: func(name, header, origin string) (string, error) {
			if o, _ := config.Origin(r.srv.URL); o != origin {
				return "", secret.ErrOrigin
			}
			v, ok := r.secrets[header]
			if !ok {
				return "", secret.ErrNotSet
			}
			return v, nil
		},
		HTTP: func() gql.Client { return gql.Client{HTTP: gql.NewHTTP()} },
	}
	return r
}

// rpc sends one request and returns the decoded response.
func (r *rig) rpc(t *testing.T, method string, params any) map[string]any {
	p, _ := json.Marshal(params)
	in := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":` + string(p) + "}\n"
	var out strings.Builder
	if err := Run(context.Background(), r.deps, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(out.String()), &resp); err != nil {
		t.Fatalf("bad response %q: %v", out.String(), err)
	}
	return resp
}

// call runs a tool and returns its text and isError.
func (r *rig) call(t *testing.T, tool string, args map[string]any) (string, bool) {
	resp := r.rpc(t, "tools/call", map[string]any{"name": tool, "arguments": args})
	res := resp["result"].(map[string]any)
	return res["content"].([]any)[0].(map[string]any)["text"].(string), res["isError"].(bool)
}

func toolNames(t *testing.T, r *rig) []string {
	var names []string
	for _, x := range r.rpc(t, "tools/list", nil)["result"].(map[string]any)["tools"].([]any) {
		names = append(names, x.(map[string]any)["name"].(string))
	}
	return names
}

func TestInitializeAndList(t *testing.T) {
	r := newRig(t, "block")
	init := r.rpc(t, "initialize", map[string]any{"protocolVersion": "2025-06-18"})["result"].(map[string]any)
	if init["protocolVersion"] != "2025-06-18" {
		t.Errorf("initialize: %v", init)
	}
	if got := strings.Join(toolNames(t, r), ","); got != "schema,query" {
		t.Errorf("tools with block = %s", got)
	}
	r.conn.Mutations = "ask"
	if got := strings.Join(toolNames(t, r), ","); got != "schema,query,mutate" {
		t.Errorf("tools with ask = %s", got)
	}
	if r.hits != 0 {
		t.Error("listing tools must not reach the API")
	}
}

func TestQuerySendsHeader(t *testing.T) {
	r := newRig(t, "block")
	text, isErr := r.call(t, "query", map[string]any{"query": "{ ok }"})
	if isErr || text != `{"data":{"ok":true}}` || r.lastKey != "s3cr3t-value" {
		t.Fatalf("text=%q err=%v key=%q", text, isErr, r.lastKey)
	}
}

func TestSecretIsRedacted(t *testing.T) {
	r := newRig(t, "block")
	text, _ := r.call(t, "query", map[string]any{"query": "{ echo }"})
	if strings.Contains(text, "s3cr3t-value") || !strings.Contains(text, "[hidden]") {
		t.Errorf("answer leaks the secret: %q", text)
	}
}

func TestMutationRefusedWithoutHTTP(t *testing.T) {
	r := newRig(t, "block")
	for _, doc := range []string{"mutation { x }", "subscription { s }", "{ a } mutation { x }"} {
		text, isErr := r.call(t, "query", map[string]any{"query": doc})
		if !isErr || r.hits != 0 {
			t.Errorf("%q: isErr=%v hits=%d text=%q", doc, isErr, r.hits, text)
		}
	}
	if _, isErr := r.call(t, "mutate", map[string]any{"query": "mutation { x }"}); !isErr || r.hits != 0 {
		t.Error("mutate is not listed with block and must be refused")
	}
	r.conn.Mutations = "ask"
	if _, isErr := r.call(t, "mutate", map[string]any{"query": "{ a }"}); !isErr || r.hits != 0 {
		t.Error("mutate must refuse a query")
	}
	if _, isErr := r.call(t, "mutate", map[string]any{"query": "mutation { x }"}); isErr || r.hits != 1 {
		t.Error("mutate should run a mutation when policy is ask")
	}
}

func TestMissingSecretAndOrigin(t *testing.T) {
	r := newRig(t, "block")
	delete(r.secrets, "X-Key")
	text, isErr := r.call(t, "query", map[string]any{"query": "{ a }"})
	if !isErr || !strings.Contains(text, "connectors secret set t X-Key") || r.hits != 0 {
		t.Errorf("missing secret: %q hits=%d", text, r.hits)
	}
	r.secrets["X-Key"] = "v"
	r.conn.URL = "https://evil.example/graphql"
	text, isErr = r.call(t, "query", map[string]any{"query": "{ a }"})
	if !isErr || !strings.Contains(text, "changed") || r.hits != 0 {
		t.Errorf("origin change: %q hits=%d", text, r.hits)
	}
}

func TestSchemaTool(t *testing.T) {
	r := newRig(t, "block")
	text, isErr := r.call(t, "schema", nil)
	if isErr || !strings.Contains(text, "query root: Query") {
		t.Errorf("schema: %q %v", text, isErr)
	}
}

func TestUnknownTool(t *testing.T) {
	r := newRig(t, "block")
	if _, isErr := r.call(t, "nope", nil); !isErr {
		t.Error("unknown tool should be an error")
	}
}

func TestKeychainErrorIsShown(t *testing.T) {
	r := newRig(t, "block")
	r.deps.Secret = func(string, string, string) (string, error) {
		return "", errors.New("keychain: User canceled the operation. (OSStatus -128)")
	}
	text, isErr := r.call(t, "query", map[string]any{"query": "{ a }"})
	if !isErr || !strings.Contains(text, "OSStatus -128") || r.hits != 0 {
		t.Errorf("text=%q hits=%d", text, r.hits)
	}
}
