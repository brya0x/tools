---
name: connectors
description: See, add and remove the MCP connectors Claude Code can use, including GraphQL APIs whose headers live in the macOS Keychain, with the `connectors` CLI. Use when the user asks which connectors or MCP servers are set up, why one is failing or needs auth, or wants to add one (an http/stdio MCP server or a GraphQL API with a token), set or check its secret, or remove it.
---

# connectors

`connectors` (on PATH, source in `~/code/tools/connectors`) wraps `claude mcp` and adds GraphQL connectors whose
header secrets stay in the Keychain. Every command takes `--json`; prefer it when you read the result.

| Task | Command |
|---|---|
| What is set up, and its status | `connectors ls --json` (slow: runs `claude mcp list`) |
| Add an MCP server over http | `connectors add http <name> <https-url>` |
| Add a local MCP server | `connectors add stdio <name> -- <command> [args...]` |
| Add a GraphQL API | `connectors add graphql <name> --url <url> --header <NAME> [--mutations ask\|block]` |
| Which secrets are stored | `connectors secret status <name>` |
| Remove one (config, secrets, registration) | `connectors rm <name>` |

## Secrets: never through you

- `connectors secret set <name> <header>` reads the value from the terminal only. You cannot run it for the user,
  and you never ask for a token, key or password in the chat. Tell the user to type, in this session:
  `! connectors secret set <name> <header>`
- Never read the Keychain (`security`, `~/Library/Keychains`), and never put a secret in a command line, a config
  file or `--header`/`--env` (`add http|stdio` refuse them on purpose).
- If a GraphQL tool answers `could not read the secret`, the user runs `secret set` again. If the Keychain shows a
  dialog for `connectors`, Always Allow is for `connectors` only.

## Choices to leave to the user

- `--mutations` defaults to `block` (no `mutate` tool). Use `ask` only when the user wants writes.
- A new connector appears in the next Claude Code session (or after `/mcp` reconnects).
- Off/on does not exist: `claude mcp` has no disable. Removing is `connectors rm`.
