package gql

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// OverviewQuery asks for the names of the types, nothing else: a full introspection would be far too big.
const OverviewQuery = `{ __schema { queryType { name } mutationType { name } types { name kind } } }`

// TypeQuery asks for one type with its fields, arguments and enum values.
const TypeQuery = `query ($n: String!) { __type(name: $n) { name kind description
  fields { name description args { name type { ...R } } type { ...R } }
  inputFields { name type { ...R } }
  enumValues { name }
  possibleTypes { name } } }
fragment R on __Type { kind name ofType { kind name ofType { kind name ofType { kind name } } } }`

type typeRef struct {
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	OfType *typeRef `json:"ofType"`
}

func (t *typeRef) String() string {
	switch {
	case t == nil:
		return "?"
	case t.Kind == "NON_NULL":
		return t.OfType.String() + "!"
	case t.Kind == "LIST":
		return "[" + t.OfType.String() + "]"
	}
	return t.Name
}

type gqlErrors struct {
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// firstError returns the GraphQL error messages of an answer, if it has any and no data.
func firstError(body []byte) string {
	var e gqlErrors
	if json.Unmarshal(body, &e) == nil && len(e.Errors) > 0 {
		msgs := make([]string, len(e.Errors))
		for i, x := range e.Errors {
			msgs[i] = x.Message
		}
		return strings.Join(msgs, "; ")
	}
	return ""
}

// Overview turns the answer to OverviewQuery into a short listing of type names by kind.
func Overview(body []byte) (string, error) {
	var r struct {
		Data struct {
			Schema struct {
				Query    *struct{ Name string } `json:"queryType"`
				Mutation *struct{ Name string } `json:"mutationType"`
				Types    []struct{ Name, Kind string }
			} `json:"__schema"`
		}
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", fmt.Errorf("not a GraphQL answer: %w", err)
	}
	if len(r.Data.Schema.Types) == 0 {
		if msg := firstError(body); msg != "" {
			return "", fmt.Errorf("the API refused introspection: %s", msg)
		}
		return "", fmt.Errorf("the answer has no schema")
	}
	var b strings.Builder
	if q := r.Data.Schema.Query; q != nil {
		fmt.Fprintf(&b, "query root: %s\n", q.Name)
	}
	if m := r.Data.Schema.Mutation; m != nil {
		fmt.Fprintf(&b, "mutation root: %s\n", m.Name)
	}
	byKind := map[string][]string{}
	for _, t := range r.Data.Schema.Types {
		if !strings.HasPrefix(t.Name, "__") {
			byKind[t.Kind] = append(byKind[t.Kind], t.Name)
		}
	}
	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		sort.Strings(byKind[k])
		fmt.Fprintf(&b, "\n%s (%d): %s\n", k, len(byKind[k]), strings.Join(byKind[k], ", "))
	}
	b.WriteString("\nAsk for one type by name to see its fields.\n")
	return b.String(), nil
}

// TypeDetail turns the answer to TypeQuery into SDL-like text.
func TypeDetail(body []byte) (string, error) {
	type field struct {
		Name        string
		Description string
		Args        []struct {
			Name string
			Type *typeRef
		}
		Type *typeRef
	}
	var r struct {
		Data struct {
			Type *struct {
				Name          string
				Kind          string
				Description   string
				Fields        []field
				InputFields   []field
				EnumValues    []struct{ Name string }
				PossibleTypes []struct{ Name string }
			} `json:"__type"`
		}
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return "", fmt.Errorf("not a GraphQL answer: %w", err)
	}
	t := r.Data.Type
	if t == nil {
		if msg := firstError(body); msg != "" {
			return "", fmt.Errorf("the API refused: %s", msg)
		}
		return "", fmt.Errorf("no such type")
	}
	var b strings.Builder
	if t.Description != "" {
		fmt.Fprintf(&b, "# %s\n", strings.ReplaceAll(strings.TrimSpace(t.Description), "\n", " "))
	}
	fmt.Fprintf(&b, "%s %s {\n", strings.ToLower(t.Kind), t.Name)
	for _, f := range t.Fields {
		args := ""
		if len(f.Args) > 0 {
			parts := make([]string, len(f.Args))
			for i, a := range f.Args {
				parts[i] = a.Name + ": " + a.Type.String()
			}
			args = "(" + strings.Join(parts, ", ") + ")"
		}
		fmt.Fprintf(&b, "  %s%s: %s\n", f.Name, args, f.Type.String())
	}
	for _, f := range t.InputFields {
		fmt.Fprintf(&b, "  %s: %s\n", f.Name, f.Type.String())
	}
	for _, v := range t.EnumValues {
		fmt.Fprintf(&b, "  %s\n", v.Name)
	}
	for _, p := range t.PossibleTypes {
		fmt.Fprintf(&b, "  | %s\n", p.Name)
	}
	b.WriteString("}\n")
	return b.String(), nil
}
