package gql

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOverviewAndType(t *testing.T) {
	over, err := Overview([]byte(`{"data":{"__schema":{"queryType":{"name":"Query"},"mutationType":null,
		"types":[{"name":"Query","kind":"OBJECT"},{"name":"Company","kind":"OBJECT"},{"name":"__Type","kind":"OBJECT"},{"name":"String","kind":"SCALAR"}]}}}`))
	if err != nil || !strings.Contains(over, "query root: Query") || !strings.Contains(over, "OBJECT (2): Company, Query") || strings.Contains(over, "__Type") || strings.Contains(over, "mutation root") {
		t.Fatalf("overview:\n%s\n%v", over, err)
	}
	det, err := TypeDetail([]byte(`{"data":{"__type":{"name":"Company","kind":"OBJECT","description":"A tenant.","fields":[
		{"name":"id","args":[],"type":{"kind":"NON_NULL","ofType":{"kind":"SCALAR","name":"ID"}}},
		{"name":"users","args":[{"name":"first","type":{"kind":"SCALAR","name":"Int"}}],"type":{"kind":"LIST","ofType":{"kind":"OBJECT","name":"User"}}}]}}}`))
	want := "# A tenant.\nobject Company {\n  id: ID!\n  users(first: Int): [User]\n}\n"
	if err != nil || det != want {
		t.Fatalf("type detail:\n%q\nwant\n%q\n%v", det, want, err)
	}
	if _, err := TypeDetail([]byte(`{"data":{"__type":null}}`)); err == nil {
		t.Error("an unknown type should be an error")
	}
	if _, err := Overview([]byte(`{"errors":[{"message":"introspection is disabled"}]}`)); err == nil || !strings.Contains(err.Error(), "introspection is disabled") {
		t.Errorf("errors answer: %v", err)
	}
}

func TestRedact(t *testing.T) {
	got := Redact("token abc123 and abc123456 and abc", []string{"abc", "abc123", "abc123456", ""})
	if got != "token [hidden] and [hidden] and [hidden]" {
		t.Errorf("Redact = %q", got)
	}
}

func TestDoSendsHeadersAndBody(t *testing.T) {
	var gotKey, gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotCT = r.Header.Get("X-Key"), r.Header.Get("Content-Type")
		b := make([]byte, 400)
		n, _ := r.Body.Read(b)
		gotBody = string(b[:n])
		w.Write([]byte(`{"data":{"ok":true}}`))
	}))
	defer srv.Close()
	status, body, err := Client{URL: srv.URL, Headers: map[string]string{"X-Key": "v1"}, HTTP: NewHTTP()}.Do(context.Background(), "{ok}", map[string]any{"a": 1}, "")
	if err != nil || status != 200 || string(body) != `{"data":{"ok":true}}` {
		t.Fatalf("%d %s %v", status, body, err)
	}
	if gotKey != "v1" || gotCT != "application/json" || !strings.Contains(gotBody, `"query":"{ok}"`) || !strings.Contains(gotBody, `"variables":{"a":1}`) {
		t.Errorf("key=%q ct=%q body=%q", gotKey, gotCT, gotBody)
	}
}

func TestDoDoesNotFollowRedirects(t *testing.T) {
	hits := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	_, _, err := Client{URL: srv.URL, Headers: map[string]string{"X-Key": "v1"}, HTTP: NewHTTP()}.Do(context.Background(), "{a}", nil, "")
	if err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("err = %v", err)
	}
	if hits != 0 {
		t.Fatalf("the redirect target was reached %d times", hits)
	}
}
