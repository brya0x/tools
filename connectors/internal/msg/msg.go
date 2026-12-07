// Package msg holds every user-facing text of connectors. Code refers to texts by key (msg.T("err.bad_name", n));
// the texts live in en.json, embedded in the binary.
package msg

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed en.json
var raw []byte

var texts = load(raw)

func load(data []byte) map[string]string {
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		panic("msg: en.json: " + err.Error())
	}
	return m
}

// T returns the text for key, formatted with args (fmt verbs). An unknown key returns the key itself,
// so a mistake is visible instead of silent; the tests make sure that never ships.
func T(key string, args ...any) string {
	s, ok := texts[key]
	if !ok {
		return key
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}
