// Package server is the MCP server (stdio, newline-delimited JSON-RPC) for one GraphQL connector.
// Nothing is read from the Keychain until a tool is called: Claude Code starts every stdio server on
// `claude mcp list`, and that must never show a dialog.
package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"connectors/internal/config"
	"connectors/internal/gql"
	"connectors/internal/secret"
)

// maxOut is how much of an answer goes back to the model.
const maxOut = 60 << 10

// Deps are the pieces the server needs; tests replace them.
type Deps struct {
	Name      string
	Connector func() (config.Connector, error)
	Secret    func(name, header, origin string) (string, error)
	HTTP      func() gql.Client // URL and Headers are filled by the server
}

// Default wires the real config file and the Keychain.
func Default(name string) Deps {
	return Deps{
		Name: name,
		Connector: func() (config.Connector, error) {
			f, err := config.Load()
			if err != nil {
				return config.Connector{}, err
			}
			c, ok := f.Connectors[name]
			if !ok || c.Kind != "graphql" {
				return config.Connector{}, fmt.Errorf("connector %q is not in the config file", name)
			}
			return c, nil
		},
		Secret: secret.Get,
		HTTP:   func() gql.Client { return gql.Client{HTTP: gql.NewHTTP()} },
	}
}

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func (d Deps) tools(c config.Connector) []tool {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	doc := map[string]any{
		"query":         str("GraphQL document"),
		"variables":     map[string]any{"type": "object", "description": "Variables of the operation"},
		"operationName": str("Which operation to run when the document has several"),
	}
	ts := []tool{
		{"schema", "List the types of this GraphQL API, or the fields of one type when `type` is given.",
			obj(map[string]any{"type": str("Name of a type, e.g. Query")})},
		{"query", "Run a GraphQL query. Mutations and subscriptions are refused.", obj(doc, "query")},
	}
	if c.Mutations == "ask" {
		ts = append(ts, tool{"mutate", "Run a GraphQL mutation. It changes data in the API.", obj(doc, "query")})
	}
	return ts
}

// Run serves until in is closed.
func Run(ctx context.Context, d Deps, in io.Reader, out io.Writer) error {
	r := bufio.NewReaderSize(in, 1<<20)
	enc := json.NewEncoder(out)
	for {
		line, err := r.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			var req request
			if json.Unmarshal(line, &req) == nil {
				if resp := d.handle(ctx, req); resp != nil {
					if e := enc.Encode(resp); e != nil {
						return e
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func reply(id json.RawMessage, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func (d Deps) handle(ctx context.Context, req request) map[string]any {
	if len(req.ID) == 0 { // notification
		return nil
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-03-26"
		}
		return reply(req.ID, map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": d.Name, "version": "0.1"},
		})
	case "ping":
		return reply(req.ID, map[string]any{})
	case "tools/list":
		c, err := d.Connector()
		if err != nil {
			c = config.Connector{} // still list schema/query so the server shows as healthy
		}
		return reply(req.ID, map[string]any{"tools": d.tools(c)})
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		text, err := d.call(ctx, p.Name, p.Arguments)
		if err != nil {
			text = err.Error()
		}
		return reply(req.ID, map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": err != nil})
	}
	return map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"code": -32601, "message": "method not found"}}
}

func (d Deps) call(ctx context.Context, name string, args map[string]any) (string, error) {
	c, err := d.Connector()
	if err != nil {
		return "", err
	}
	isAllowed := false
	for _, t := range d.tools(c) {
		if t.Name == name {
			isAllowed = true
		}
	}
	if !isAllowed {
		return "", fmt.Errorf("unknown tool %q", name)
	}

	str := func(k string) string { s, _ := args[k].(string); return s }
	query, vars, op := str("query"), map[string]any(nil), str("operationName")
	if v, ok := args["variables"].(map[string]any); ok {
		vars = v
	}
	switch name {
	case "schema":
		if t := str("type"); t != "" {
			query, vars = gql.TypeQuery, map[string]any{"n": t}
		} else {
			query = gql.OverviewQuery
		}
	case "query", "mutate":
		if strings.TrimSpace(query) == "" {
			return "", errors.New("`query` is required")
		}
		want := "query"
		if name == "mutate" {
			want = "mutation"
		}
		ops := gql.Operations(query)
		if len(ops) == 0 {
			return "", errors.New("the document has no operation")
		}
		for _, o := range ops {
			if o != want {
				return "", fmt.Errorf("the %s tool runs %s operations only, and this document has a %s", name, want, o)
			}
		}
	}

	origin, err := config.Origin(c.URL)
	if err != nil || !config.ValidURL(c.URL) {
		return "", errors.New("the connector URL in the config file is not valid")
	}
	headers := map[string]string{}
	var values []string
	for _, h := range c.Headers {
		v, err := d.Secret(d.Name, h, origin)
		switch {
		case errors.Is(err, secret.ErrNotSet):
			return "", fmt.Errorf("header %s has no secret yet: run `connectors secret set %s %s` in a terminal", h, d.Name, h)
		case errors.Is(err, secret.ErrOrigin):
			return "", fmt.Errorf("the URL of this connector changed after header %s was approved: run `connectors secret set %s %s` again if the new URL is right", h, d.Name, h)
		case err != nil:
			// The Keychain error is a status code and text, never the value.
			return "", fmt.Errorf("could not read the secret for header %s: %v", h, err)
		}
		headers[h] = v
		values = append(values, v)
	}

	cl := d.HTTP()
	cl.URL, cl.Headers = c.URL, headers
	status, body, err := cl.Do(ctx, query, vars, op)
	if err != nil {
		return "", errors.New(gql.Redact(err.Error(), values))
	}
	if status >= 400 {
		return "", errors.New(gql.Redact(truncate(fmt.Sprintf("HTTP %d: %s", status, body)), values))
	}
	var text string
	switch name {
	case "schema":
		if str("type") != "" {
			text, err = gql.TypeDetail(body)
		} else {
			text, err = gql.Overview(body)
		}
		if err != nil {
			return "", errors.New(gql.Redact(err.Error(), values))
		}
	default:
		text = string(body)
	}
	return gql.Redact(truncate(text), values), nil
}

func truncate(s string) string {
	if len(s) <= maxOut {
		return s
	}
	return s[:maxOut] + "\n[cut: the answer is longer than 60 KB; ask for fewer fields]"
}
