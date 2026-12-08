# connectors

See and add the MCP connectors Claude Code can use, including GraphQL APIs whose headers stay in the Keychain. Go (cgo on macOS for the Keychain), no dependencies. It wraps `claude mcp`.

## Build and install

```bash
cd ~/code/tools && ./install.sh   # grove and connectors, plus the `tools` plugin (skills)
cd connectors && go test ./...
```

By hand: `go build -trimpath -buildvcs=false -o bin/connectors ./cmd/connectors` and link `bin/connectors` into your
PATH. Keep those two flags: the Keychain secrets trust the exact binary that stored them.

## Commands

| Command | What it does |
|---|---|
| `connectors ls [--json]` | Lists every connector Claude Code sees (claude.ai, plugins, yours) with kind, status (`connected`, `auth`, `failed`, `pending`) and target. Runs `claude mcp list`, so it takes a few seconds. Credential-like parts of a URL (long opaque path segments, secret-looking query values) are shown as `…`. |
| `connectors add http <name> <url>` | `claude mcp add --scope user --transport http`. The URL must be https (http only for localhost). |
| `connectors add stdio <name> -- <command> [args...]` | `claude mcp add --scope user <name> -- <command>`. |
| `connectors add graphql <name> --url <url> [--header NAME]... [--mutations ask\|block]` | Saves the connector (URL, header **names**, mutation policy) in `~/.config/connectors/connectors.json` and registers `connectors serve <name>` with Claude Code. Default `--mutations block`. No values are typed or stored here. |
| `connectors secret set <name> <header>` | You type the value hidden, on `/dev/tty` only (never stdin, so an agent cannot pipe one in). It goes to the macOS Keychain through the Security API, bound to the connector's URL origin. Prompt shows that origin. |
| `connectors secret status <name> [header...]` | Which secrets are stored (`isSet`). Asks the Keychain for attributes only: never reads a value, never prompts. |
| `connectors rm <name>` | Removes the config entry, the Keychain secrets and the Claude Code registration. |
| `connectors serve <name>` | The MCP server Claude Code starts (stdio). You do not run it. |

`add http|stdio` refuse `--header` and `--env` (exit 3): only graphql connectors keep secrets. Exit codes:
0 ok, 1 failure, 2 usage, 3 not implemented. `--json` on any command. `ls` shows graphql connectors with
kind `graphql`, their URL, mutation policy and which secrets are set.

## The GraphQL server

Tools: `schema` (type names; give `type` for one type's fields), `query`, and `mutate` only when the
connector's policy is `ask`. With `block` there is no `mutate` tool and `query` refuses any document with a
mutation or subscription before any request is made. With `ask`, the only prompt is Claude Code's own
permission prompt for the tool call; the server cannot add one.

How the secrets are kept:

- Stored as `{origin, value}`. If the URL in the config file (which an agent can write) changes origin, the
  server refuses to send the secret; run `secret set` again if the new URL is right.
- Read from the Keychain only inside a tool call, never on startup (`claude mcp list` starts every server).
- The HTTP client follows no redirects and ignores proxy environment variables; every answer and error has the
  secret values replaced by `[hidden]`; answers are capped (1 MiB read, 60 KB shown).
- The Keychain item trusts only the `connectors` binary that stored it (measured: another program such as
  `security -w` waits on a dialog; if a person clicks Allow it prints). **Never click Always Allow** for another
  program. After the binary changes the Keychain asks once per secret: Always Allow for `connectors` only.
- Items made before this version (with `security add-generic-password`) trust `security`: set them again.
- Claude Code deny rules in `~/.claude/settings.json` (`Bash(security:*)`, `Read(~/Library/Keychains/**)`) are a
  second layer only; shell indirection can get around them.

Measured end to end (fake API on localhost, real Keychain, a pty for `secret set`): the value typed in `secret set`
reaches the API as the header, comes back as `[hidden]`, never shows in the terminal, and a changed URL origin makes
`serve` refuse; `rm` leaves nothing. Not verified: that a server started by Claude Code reaches the Keychain without
a dialog (try it in a fresh session). Observed: a binary built from different bytes, even signed with the same
certificate, makes the Keychain ask once per secret. Press Always Allow, for `connectors` only (never for another
program): nothing is retyped. If the dialog is denied or closed the server answers `could not read the secret`; run
`secret set` again then. Rebuilding unchanged code with the flags above gives byte-identical binaries, so running
`install.sh` on its own does not ask again.

Limits: the mutation policy lives in the config file, which an agent can write, so it is a default, not a lock; and an
agent with a shell can start `connectors serve <name>` itself and talk to it without Claude Code's permission prompt.
The origin binding is what keeps the secret from going anywhere else.

## Not built yet

- `off` / `on`: `claude mcp` has no disable, and claude.ai connectors may only be switchable on the web.
- `ls` does not show scope, and stdio command lines are not redacted (`shortcut:` in `internal/mcp/list.go`).

The Claude Code skill is `tools:connectors`, in `../claude/skills/connectors/SKILL.md` (see the root README). The
`/connectors` pane plugin that used to live in `preview/` was removed: it only ran these commands.
