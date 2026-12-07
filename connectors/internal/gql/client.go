package gql

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// maxBody is how much of an answer is read; the server cuts what it shows the model further.
const maxBody = 1 << 20

// NewHTTP is the HTTP client for connectors. It follows no redirect (Go would forward custom headers such as
// X-API-Key to the new host) and uses no proxy from the environment.
func NewHTTP() *http.Client {
	return &http.Client{
		Timeout:       30 * time.Second,
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Client posts GraphQL documents to one URL with fixed headers.
type Client struct {
	URL     string
	Headers map[string]string
	HTTP    *http.Client
}

// Do posts the document and returns the status and the (capped) body. A redirect is an error.
func (c Client) Do(ctx context.Context, query string, vars map[string]any, operation string) (int, []byte, error) {
	body := map[string]any{"query": query}
	if len(vars) > 0 {
		body["variables"] = vars
	}
	if operation != "" {
		body["operationName"] = operation
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "connectors-mcp/0.1")
	for k, v := range c.Headers {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, errors.New(Redact(err.Error(), c.values()))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return resp.StatusCode, nil, fmt.Errorf("the API answered with a redirect (%d) and redirects are not followed", resp.StatusCode)
	}
	return resp.StatusCode, data, nil
}

func (c Client) values() []string {
	out := make([]string, 0, len(c.Headers))
	for _, v := range c.Headers {
		out = append(out, v)
	}
	return out
}

// Redact replaces every occurrence of each secret value with [hidden]. Longest first, so a value that
// contains another is hidden whole.
func Redact(text string, values []string) string {
	vs := append([]string(nil), values...)
	sort.Slice(vs, func(i, j int) bool { return len(vs[i]) > len(vs[j]) })
	for _, v := range vs {
		if v != "" {
			text = strings.ReplaceAll(text, v, "[hidden]")
		}
	}
	return text
}
