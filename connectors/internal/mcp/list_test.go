package mcp

import (
	"reflect"
	"testing"
)

// Sample lines are copied from a real `claude mcp list`.
const sample = `Checking MCP server health…

claude.ai Claude Data: https://api.anthropic.com/api/dashboards/mcp - ✔ Connected
claude.ai Slack: https://mcp.slack.com/mcp - ! Needs authentication
claude.ai edl: https://n8n.edl.la:24089/mcp/REDACTED - ✘ Failed to connect — HTTP 502: SdkHttpError dialing https://n8n.edl.la:24089/mcp/REDACTED (CLIENT_HTTP_NOT_IMPLEMENTED)
plugin:supabase:supabase: https://mcp.supabase.com/mcp?features=docs (HTTP) - ! Needs authentication
filesystem: npx -y @modelcontextprotocol/server-filesystem /Users/x - ✔ Connected
`

func TestParse(t *testing.T) {
	want := []Entry{
		{Name: "Claude Data", Kind: "claude.ai", Status: "connected", Target: "https://api.anthropic.com/api/dashboards/mcp", Detail: "✔ Connected"},
		{Name: "Slack", Kind: "claude.ai", Status: "auth", Target: "https://mcp.slack.com/mcp", Detail: "! Needs authentication"},
		{Name: "edl", Kind: "claude.ai", Status: "failed", Target: "https://n8n.edl.la:24089/mcp/REDACTED", Detail: "✘ Failed to connect — HTTP 502: SdkHttpError dialing https://n8n.edl.la:24089/mcp/REDACTED (CLIENT_HTTP_NOT_IMPLEMENTED)"},
		{Name: "supabase:supabase", Kind: "plugin", Status: "auth", Target: "https://mcp.supabase.com/mcp?features=docs", Detail: "! Needs authentication"},
		{Name: "filesystem", Kind: "stdio", Status: "connected", Target: "npx -y @modelcontextprotocol/server-filesystem /Users/x", Detail: "✔ Connected"},
	}
	got := Parse(sample)
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("entry %d:\n got  %+v\n want %+v", i, got[i], want[i])
		}
	}
}

func TestRedact(t *testing.T) {
	cases := map[string]string{
		"https://n8n.edl.la:24089/mcp/40fba8cd-bc79-4180-bd41-a351f94a45e9": "https://n8n.edl.la:24089/mcp/…",
		"https://mcp.supabase.com/mcp?features=docs":                        "https://mcp.supabase.com/mcp?features=docs",
		"https://x.dev/mcp?api_key=abc123&team=a":                           "https://x.dev/mcp?api_key=…&team=a",
		"https://api.anthropic.com/api/dashboards/mcp":                      "https://api.anthropic.com/api/dashboards/mcp",
		"npx -y server-filesystem /Users/x":                                 "npx -y server-filesystem /Users/x",
	}
	for in, want := range cases {
		if got := redact(in); got != want {
			t.Errorf("redact(%q)\n got  %q\n want %q", in, got, want)
		}
	}
}
