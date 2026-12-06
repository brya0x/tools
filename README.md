# tools

Small command-line tools for day-to-day development, built for people and AI agents alike.

Each tool lives in its own folder with its own Go module, README and tests, so it can be built,
versioned and replaced without touching the others.

## Tools

| Tool | What it does |
|---|---|
| [grove](grove/) | Manages multi-repo workspaces: clones the repos listed in `repos.txt`, creates one git worktree per repo for a feature branch, keeps secrets linked but unreadable, and pushes and opens linked PRs in merge order. |

## Conventions

- **One folder per tool.** Layout: `cmd/<tool>/` for the entry point, `internal/` for the code.
- **Go, standard library only** unless a tool really needs a dependency.
- **For people and agents.** Every command has `--help`, readable text output, `--json` for machines,
  and distinct exit codes.
- **Texts apart from code.** User-facing messages live in one file per tool (e.g. `grove/internal/msg/en.json`).

## Build

```bash
cd grove && go build -o bin/grove ./cmd/grove
go test ./...
```

Binaries go in each tool's `bin/` folder, which git ignores.
