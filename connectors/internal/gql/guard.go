// Package gql holds what the GraphQL connector needs besides the server: telling operations apart,
// the HTTP client, and turning introspection answers into short text.
package gql

// Operations returns the operation types ("query", "mutation", "subscription") that doc defines at its top
// level; an anonymous { ... } counts as a query, and fragments are skipped. Comments and strings are
// ignored, so a string that says "mutation" is not one. It reads tokens, it does not validate the document.
func Operations(doc string) []string {
	var ops []string
	depth, parens := 0, 0
	expect := true // at the start of a definition
	for i := 0; i < len(doc); {
		c := doc[i]
		switch {
		case c == '#':
			for i < len(doc) && doc[i] != '\n' {
				i++
			}
		case c == '"':
			if i+2 < len(doc) && doc[i:i+3] == `"""` {
				i += 3
				for i < len(doc) && !(i+2 < len(doc) && doc[i:i+3] == `"""` && doc[i-1] != '\\') {
					i++
				}
				i += 3
			} else {
				i++
				for i < len(doc) && doc[i] != '"' {
					if doc[i] == '\\' {
						i++
					}
					i++
				}
				i++
			}
		case c == '(':
			parens++
			i++
		case c == ')':
			if parens > 0 {
				parens--
			}
			i++
		case c == '{':
			if parens == 0 {
				if depth == 0 && expect {
					ops = append(ops, "query")
					expect = false
				}
				depth++
			}
			i++
		case c == '}':
			if parens == 0 && depth > 0 {
				depth--
				if depth == 0 {
					expect = true
				}
			}
			i++
		case isNameStart(c):
			j := i
			for j < len(doc) && isNameChar(doc[j]) {
				j++
			}
			if depth == 0 && parens == 0 && expect {
				switch word := doc[i:j]; word {
				case "query", "mutation", "subscription":
					ops = append(ops, word)
					expect = false
				case "fragment":
					expect = false
				}
			}
			i = j
		default:
			i++
		}
	}
	return ops
}

func isNameStart(c byte) bool { return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isNameChar(c byte) bool  { return isNameStart(c) || (c >= '0' && c <= '9') }
