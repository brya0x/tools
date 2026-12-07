// Package mcp reads `claude mcp list`: one connector per line, "<name>: <target> - <status>".
package mcp

import (
	"net/url"
	"regexp"
	"strings"
)

// Entry is one connector as Claude Code lists it.
type Entry struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`   // claude.ai, plugin, http or stdio
	Status string `json:"status"` // connected, auth, failed, pending or unknown
	Target string `json:"target"` // url, or the command line for stdio
	Detail string `json:"detail"` // Claude Code's own status text

	// Only for graphql connectors, filled from the config file.
	Mutations string   `json:"mutations,omitempty"` // ask or block
	Secrets   []Secret `json:"secrets,omitempty"`
}

// Secret says whether one header of a graphql connector has its value stored.
type Secret struct {
	Name  string `json:"name"`
	IsSet bool   `json:"isSet"`
}

// The name runs to the first ": ", the status starts at the last " - " before a status mark.
var lineRe = regexp.MustCompile(`^(.+?): (.+) - ([✔✘!⏸].*)$`)

var transportRe = regexp.MustCompile(` \((HTTP|SSE)\)$`)

// Parse turns `claude mcp list` output into entries; lines that are not connectors are skipped.
func Parse(out string) []Entry {
	var list []Entry
	for _, line := range strings.Split(out, "\n") {
		m := lineRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		e := Entry{Name: m[1], Target: redact(transportRe.ReplaceAllString(m[2], "")), Detail: m[3]}
		switch {
		case strings.HasPrefix(e.Name, "claude.ai "):
			e.Kind, e.Name = "claude.ai", strings.TrimPrefix(e.Name, "claude.ai ")
		case strings.HasPrefix(e.Name, "plugin:"):
			e.Kind, e.Name = "plugin", strings.TrimPrefix(e.Name, "plugin:")
		case strings.HasPrefix(e.Target, "http"):
			e.Kind = "http"
		default:
			e.Kind = "stdio"
		}
		e.Status = status(m[3])
		list = append(list, e)
	}
	return list
}

var (
	opaqueRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{20,}$`)
	sensitiveRe = regexp.MustCompile(`(?i)key|token|secret|auth|sig|pass`)
)

// redact hides what in a URL can be a credential: long opaque path segments (webhook ids, tokens)
// and the value of query parameters named like one. Anything that is not a URL is returned as is.
// shortcut: stdio command lines are not redacted (a --token flag would show); revisit with the server.
func redact(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		return target
	}
	segs := strings.Split(u.Path, "/")
	for i, seg := range segs {
		if opaqueRe.MatchString(seg) {
			segs[i] = "…"
		}
	}
	out := u.Scheme + "://" + u.Host + strings.Join(segs, "/")
	if u.RawQuery != "" {
		var parts []string
		for _, kv := range strings.Split(u.RawQuery, "&") {
			name, _, _ := strings.Cut(kv, "=")
			if sensitiveRe.MatchString(name) {
				kv = name + "=…"
			}
			parts = append(parts, kv)
		}
		out += "?" + strings.Join(parts, "&")
	}
	return out
}

func status(detail string) string {
	switch {
	case strings.Contains(detail, "Connected"):
		return "connected"
	case strings.Contains(detail, "Needs authentication"):
		return "auth"
	case strings.Contains(detail, "Pending approval"):
		return "pending"
	case strings.HasPrefix(detail, "✘") || strings.Contains(detail, "Failed"):
		return "failed"
	}
	return "unknown"
}
