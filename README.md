# tools

Small command-line tools for day-to-day development, built for people and AI agents alike.

Each tool lives in its own folder with its own Go module, README and tests, so it can be built,
versioned and replaced without touching the others.

## Tools

| Tool | What it does |
|---|---|
| [connectors](connectors/) | Lists the MCP connectors Claude Code sees, adds http, stdio and GraphQL ones, and runs a GraphQL MCP server whose header secrets live in the macOS Keychain, where no agent can read them. Comes with a Claude Code skill so Claude knows how to use it. |
| [grove](grove/) | Manages multi-repo workspaces: clones the repos listed in `repos.txt`, creates one git worktree per repo for a feature branch, keeps secrets linked but unreadable, and pushes and opens linked PRs in merge order. |

## Conventions

- **One folder per tool.** Layout: `cmd/<tool>/` for the entry point, `internal/` for the code.
- **Go, standard library first**: a dependency only when a tool really needs one (grove has one; connectors uses cgo on macOS for the Keychain).
- **For people and agents.** Every command has `--help`, readable text output, `--json` for machines,
  and distinct exit codes.
- **Texts apart from code.** User-facing messages live in one file per tool (e.g. `grove/internal/msg/en.json`).

## Install

```bash
./install.sh              # builds grove and connectors, links them into ~/.local/bin, links the connectors skill
./install.sh --test       # runs each tool's tests first
./install.sh --no-skill   # skip the skill
BIN_DIR=/usr/local/bin ./install.sh
```

Needs Go. Safe to run again. Builds use `-trimpath -buildvcs=false`, so the same source gives the same binary:
that matters for connectors, whose Keychain secrets trust the exact binary that stored them: after an update that
changes the code, the Keychain asks once per secret (Always Allow, for `connectors` only; nothing is retyped).

The skill is `connectors/skill/SKILL.md`, linked as `~/.claude/skills/connectors`: it tells Claude which command does
what and that secrets are typed by you (`! connectors secret set …`), never through the chat.

## Build by hand

```bash
cd grove && go build -o bin/grove ./cmd/grove
go test ./...
```

Binaries go in each tool's `bin/` folder, which git ignores.
