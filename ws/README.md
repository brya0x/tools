# ws

Multi-repo workspace tool in Go (standard library only). Replaces `~/.claude/skills/ws/scripts/ws.sh` and `feature.sh`.

A workspace is a folder with a `repos.txt` file (one `<name> <git-url>` line per repo; `#` starts a comment).
Each repo is an independent git checkout. A feature that spans several repos lives in `branches/<branch>/`,
with one `git worktree` per repo, all on the same branch.

**Merge order = order in `repos.txt`.** List what others depend on first (library, then API, then web).
`ws pr` writes that order into each PR.

## Build

```bash
cd ~/code/tools/ws && go build -o bin/ws ./cmd/ws
go test ./...
```

Add `bin/ws` to your PATH or call it by path. Run commands from inside the workspace (or any subfolder: it walks up to `repos.txt`).

## Layout

```
cmd/ws/main.go          entry point: calls cli.Run
internal/cli/           what the user sees: one file per command, flags, --json, exit codes
internal/cli/templates/ CLAUDE.md template written by `ws init`
internal/workspace/     workspace rules: repos.txt, branch names and folders, worktrees, secrets, settings lock
internal/git/           runs git and gh without prompts
internal/msg/en.json    every user-facing text, by key
```

## Texts

Code never contains user-facing text: it uses keys, and the texts live in `internal/msg/en.json`
(embedded in the binary). Keys are grouped by prefix: `cmd.` (command summaries), `usage.`, `help.`,
`err.` (errors), `out.` (human output) and `pr.` (PR body). Values use `fmt` verbs (`%s`, `%d`, `%q`, `%v`).

```go
return failf("err.no_repo", name)      // error from a key
line(out, "out.rm_done", branch)       // one output line from a key
msg.T("pr.body_pending")               // any text
```

To change a text, edit `en.json`. To add one, add the key to `en.json` and use it in code.
`go test ./internal/msg` fails if code uses a key that is not in `en.json`, or if `en.json` has a key no code uses.
JSON output field names and enum values (`dry_run`, `created`…) are an API, not text: they stay in code.

## Commands

| Command | What it does |
|---|---|
| `ws init` | Clones missing repos; creates `.secrets/<repo>/`, `branches/`, `.gitignore`, `CLAUDE.md` (if missing) and the secrets lock. Idempotent. |
| `ws branch <branch> <repo>...` | Creates `branches/<branch>/<repo>` (a worktree). The branch is reused if it exists locally or on origin, otherwise created from HEAD. Repeat to add repos later. |
| `ws status <branch>` | Per repo: branch, uncommitted changes, unpushed commits and existing PR (`gh`). A `gh` failure does not stop the rest. |
| `ws status` | No branch: lists the folders in `branches/` and the worktrees the app left in `<repo>/.claude/worktrees/`, for cleanup. |
| `ws push <branch> [--dry-run]` | `git push -u origin <branch>` in each repo, in order. Stops at the first error. |
| `ws pr <branch> [--dry-run]` | One PR per repo with `gh`. Each body links the others and gives the merge order. Reuses an open PR if one exists. Stops at the first error and reports which PRs were already created. |
| `ws install <branch> [--dry-run]` | Installs dependencies in each worktree: `go mod download`, `npm`/`pnpm`/`yarn`, `composer`. No manifest, nothing to do. |
| `ws rm <branch>` | Removes the worktrees and the folder. Checks all of them first: if any has uncommitted changes, it removes nothing. Never forces. Git branches are kept. |
| `ws link-secrets [folder]` | Links secrets into a worktree. Meant as a SessionStart hook: reads `cwd` from the hook's JSON on stdin. Always exits 0. |
| `ws publish <repo>` | **STUB.** Exits with code 3: the publishing mechanism is not decided yet. |

Every command accepts `--help`. Flags work before or after arguments (`ws status saludo --json` = `ws status --json saludo`).

### Output and exit codes

- Default: human-readable text on stdout; errors on stderr, prefixed with `ws:`.
- `--json`: JSON on stdout, errors included: `{"error": {"code": "...", "message": "..."}}`.
- Exit codes: `0` ok · `1` failure (git, gh, unknown repo, uncommitted changes) · `2` usage (bad arguments, invalid branch name) · `3` not implemented (`publish`).

## Examples for people

```bash
cd ~/code/example
ws init                              # once, after filling repos.txt and copying secrets into .secrets/<repo>/
ws branch saludo example-3 example-2 example-1
cd branches/saludo                   # open your editor or Claude session here
ws status saludo
ws push saludo --dry-run             # check first
ws push saludo
ws pr saludo --dry-run               # review titles and bodies
ws pr saludo
ws rm saludo                         # when the PRs are merged or closed
```

## Examples for agents

Always pass `--json` and check the exit code. Agents must not use `git -C` across repos or link packages by path.

```bash
ws status saludo --json      # {"branch","dir","repos":[{"repo","branch","dirty":[...],"ahead","prs":[...],"problem"}],"extra"}
ws status --json             # {"branches":[...],"app_worktrees":[{"repo","path","branch"}]}
ws push saludo --dry-run --json
ws pr saludo --dry-run --json        # full bodies in "prs[].body" (dry run only)
ws install saludo --json
ws publish example-3 --json; echo $? # 3 = not implemented: do not retry, tell the user
```

JSON enum values: `branch.state` is `local | remote | new | existing`; `push.result` is `pushed | dry_run`; `pr.result` is `created | existing | dry_run`; `install.result` is `ok | dry_run | none`.

Workspace rules the tool follows (and agents must follow too):

- Commits per repo: one commit contains changes from one repo only. The tool never commits.
- `push` and `pr` only when the user asks explicitly.
- Never paths across repos (`../example-3/...`, `file:../`, `npm link`) in a commit.
- `.env` files are links into `.secrets/<repo>/`; they are not read. The tool never reads secret contents: it only creates links and hides them from git.

## Hook (SessionStart, app-created worktrees)

To replace `~/.claude/hooks/link-secrets.sh`, point the SessionStart hook at the absolute path of the binary:

```bash
/Users/bastacio/code/tools/ws/bin/ws link-secrets
```

Running both is harmless (an existing link is never overwritten), but keep only one.

## Design notes

- `ws branch` and `ws rm` only touch `branches/<branch>/`. Branch names are validated first (no `..`, no absolute paths, no leading dash), so `rm` cannot leave `branches/`.
- A new branch starts from the HEAD of the repo checkout (normally `main`), as `ws.sh` did.
- Each branch folder's `.claude/settings.json` denies `.env` and `.secrets` and sandboxes writes to the `.git` of each repo in the branch. A repo's own `settings.local.json` is never overwritten (a warning is printed).
- `install` runs repo scripts (npm, composer). That is what the command is for.

## Tests

`go test ./...` covers `repos.txt` parsing, branch names, flags, PR body text, `install` detection, `settings.json` (valid JSON with `//` rules), and an end-to-end run on temporary git repos (init, branch with `/`, linked secrets, rm with and without changes, status of app worktrees).

## Pending

- `publish`: decide the registry (private npm, GitHub Packages or another) and replace the body of `cmdPublish` in `internal/cli/publish.go`.
- `ws branch` does not `git fetch` first; it uses what the clone already has.
- Unverified: whether a repo's own `settings.local.json` (not committed) applies to app-created worktrees.
- Known limit: when `push`, `pr` or `install` fails midway, the repos already done appear only in the error message. Re-running is safe.
