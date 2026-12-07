package gql

import (
	"reflect"
	"testing"
)

func TestOperations(t *testing.T) {
	cases := []struct {
		doc  string
		want []string
	}{
		{`{ me { id } }`, []string{"query"}},
		{`query Q { a }`, []string{"query"}},
		{`mutation M { a }`, []string{"mutation"}},
		{`query { a } mutation { b }`, []string{"query", "mutation"}},
		{`query { a(s: "mutation { x }") }`, []string{"query"}},
		{"# mutation { x }\nquery { a }", []string{"query"}},
		{`fragment F on Mutation { a } query { ...F }`, []string{"query"}},
		{`subscription S { a }`, []string{"subscription"}},
		{`query ($i: In = {a: 1}) { a }`, []string{"query"}},
		{`mutation ($i: In = {a: 1}) { a }`, []string{"mutation"}},
		{`query A { a } query B { b } mutation C { c }`, []string{"query", "query", "mutation"}},
		{`query { a(s: """mutation { x }""") }`, []string{"query"}},
		{`mutation{a}`, []string{"mutation"}},
		{``, nil},
	}
	for _, c := range cases {
		if got := Operations(c.doc); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Operations(%q) = %v, want %v", c.doc, got, c.want)
		}
	}
}
