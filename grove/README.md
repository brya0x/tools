# grove

Multi-repo workspace tool in Go. The only dependency is `github.com/BurntSushi/toml`, to read `grove.toml`.

A workspace is a folder with a `grove.toml` file: the repos, their setup, the ports, the apps and the Herdr layout.
The workspace keeps no checkout of any repo. A feature that spans several repos lives in `branches/<branch>/`,
with its own clone of each repo, all on the same branch:

```
<ws>/
├── grove.toml       ← the whole configuration (repos in merge order, setup, ports, apps, Herdr)
├── .secrets/        ← one flat file per secret, linked into the clones (see [[secrets]])
└── branches/<branch>/
    ├── .claude/settings.json
    ├── .grove/branch.toml ← the branch's port slot
    ├── .branch      ← dotenv: BRANCH_NAME and GROVE_PORT_<OFFSET> of this branch
    └── <repo>/      ← its own partial clone, made by `grove branch`
```

**Merge order = order of `[[repos]]` in `grove.toml`.** List what others depend on first (library, then API, then web).
`grove pr` writes that order into each PR.

## Build

```bash
cd ~/code/tools/grove && go build -o bin/grove ./cmd/grove
go test ./...
```

Add `bin/grove` to your PATH or call it by path. Run commands from inside the workspace (or any subfolder: it walks up to `grove.toml`).

## Layout

```
cmd/grove/main.go          entry point: calls cli.Run
internal/cli/              what the user sees: one file per command, flags, --json, exit codes
internal/cli/templates/    CLAUDE.md template written by `grove init`
internal/workspace/        workspace rules: grove.toml (load, validate, convert), ports and slots, branch names and folders,
                           clones, launch of apps, secrets, settings lock, trust
internal/workspace/templates/grove.toml   template written by `grove init` (every option, commented)
internal/git/              runs git and gh without prompts
internal/msg/en.json       every user-facing text, by key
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

## grove.toml

The configuration of a workspace. `grove init` writes it with every option shown (commented unless the workspace needs
the value); the reference is below. Parsed with `github.com/BurntSushi/toml`. Unknown keys are errors, so a typo does not pass silently.

```toml
name = "sales-assist"              # used in Herdr space names (default: the folder name)

[[repos]]                          # in merge order: what others depend on comes first
name  = "kanvas-ecosystem-api"     # folder name in branches/<branch>/
url   = "https://github.com/bakaphp/kanvas-ecosystem-api.git"
setup = ["composer install"]       # optional; runs in each fresh clone (see grove branch)

[ports]
base = 20000                       # default 20000; 1024-65535
step = 100                         # default 100; each branch slot is one step wide

[ports.offsets]                    # port of a branch = base + step*slot + offset
console_api = 3                    # offsets: 0 <= offset < step, unique values, lower case names
console_web = 2

[apps.console-api]                 # `grove run console-api`
repo = "jitsubai"                  # a repo of [[repos]]
dir  = "console/api"               # optional, relative to the repo, must stay inside it
cmd  = "pnpm dev --port $GROVE_PORT_CONSOLE_API"

[herdr]
space = "{name}"                   # the workspace's Herdr space; {name} is the workspace name
main  = "principal"                # its first tab, in the workspace folder
argv  = ["claude"]                 # optional: what each branch's tab runs (default: a shell)
```

| Key | Meaning |
|---|---|
| `name` | Workspace name, used in `herdr.space`. Default: the folder name. |
| `[[repos]]` `name`, `url` | Required. The name: letters, digits, `.` `_` `-`; not `branches` or `.secrets`; unique. The URL must not start with `-`. |
| `[[secrets]]` `file`, `repo`, `to` | One secret. `file` is a file directly in `.secrets/` (no `/`, unique). `repo` is a repo of `[[repos]]`. `to` is the path in that repo's clone where the file is linked (relative, no `..`, unique per repo). Example: `file = "jitsubai.extension.env.local"`, `repo = "jitsubai"`, `to = "extension/.env.local"`. |
| `[[repos]]` `setup` | Shell commands (`sh -c`, in the clone, in order). Run by `grove branch` in fresh clones, and by `grove install`. |
| `[ports]` `base`, `step` | Port of a branch's offset = `base + step*slot + offset`. Every port must stay in 1024–65535. |
| `[ports.offsets]` | Name → offset. Names are lower case (`[a-z][a-z0-9_]*`); the env var is `GROVE_PORT_` + upper case name. |
| `[apps.<name>]` `repo`, `dir`, `cmd` | What `grove run <name>` starts. `cmd` runs with `sh -c` in `<branch>/<repo>/<dir>`. |
| `[herdr]` `space` | Name of the workspace's space. `{name}` is replaced by `name`. Default `{name}`. |
| `[herdr]` `main` | Name of the space's first tab, in the workspace folder. Default `principal`. |
| `[herdr]` `argv` | Optional. Command of each branch's tab, in the branch folder. Default: a shell. If it runs `claude` and has no `-n`/`--name`, `grove open` appends `--name <branch>`, so the Herdr tab and the Claude session share a name. |

Validation at load (errors name the key path, and the line for syntax errors): unknown keys, bad repo names, duplicate
repos, empty or dash-led URLs, a secret whose `file` has a `/` or is duplicated, a secret whose `repo` is not listed, a `to` that is
absolute, has `..`, or is repeated in the same repo, ports out of range, bad or duplicate offsets, an offset not below `step`, a base plus the
largest offset above 65535, an app whose repo is not listed, an app with no `cmd`, a `dir` that leaves the repo.

### Port slots

Each branch has a slot: the lowest one not used by another branch folder. It is saved in `branches/<branch>/.grove/branch.toml`
(`slot = N`), so it stays put when the config changes. `grove rm` frees it. Next to it grove writes `branches/<branch>/.branch`,
a dotenv file with `BRANCH_NAME=<branch>` and one `GROVE_PORT_<OFFSET>=<port>` per offset (the same values `grove run` sets),
for apps that read an env file, like the extension. Each `grove branch` rewrites it, so it follows `[ports]` changes. Branches made before slots existed have none until
`grove branch` (run again on them) or `grove run` gives one; `grove config` shows them as `null` and writes nothing.

### Migration from repos.txt

`grove init` in a folder that has `repos.txt` and no `grove.toml` converts it: the repos keep their order, `grove.toml` is written
(and checked by loading it back), then `repos.txt` is deleted. A `repos.txt` in a folder whose `grove.toml` exists is ignored.
Every other command refuses a folder that only has `repos.txt` and says to run `grove init`.

## Commands

| Command | What it does |
|---|---|
| `grove init` | Clones nothing. Without a `grove.toml`: converts `repos.txt` if there is one, else writes a commented `grove.toml`; an existing `grove.toml` is never overwritten. Then checks it loads; creates `.secrets/` (flat: no folder per repo), `branches/`, `.gitignore` and `CLAUDE.md` (if missing); marks the workspace trusted for Claude Code. Drops `/<repo>/` lines that older versions wrote to `.gitignore` when that root folder no longer exists. Idempotent. |
| `grove branch <branch> <repo>... [--no-setup]` | Clones each repo's URL into `branches/<branch>/<repo>` (`git clone --filter=blob:none`). If origin has `<branch>`, checks it out tracking `origin/<branch>`; otherwise creates it from origin's default branch (`origin/HEAD`) with no upstream until `grove push`. Repeat to add repos later; a repo already there is left as is (its setup does not run again). Links secrets, then runs the repo's `setup` in the fresh clone, writes `.claude/settings.json`, saves the branch's port slot, marks the workspace trusted (see Design notes). `--no-setup` skips the setup commands. |
| `grove status <branch>` | Per repo: branch, uncommitted changes, unpushed commits and existing PR (`gh`). A `gh` failure does not stop the rest. |
| `grove status` | No branch: lists the folders in `branches/` and the worktrees the app left in `branches/<branch>/<repo>/.claude/worktrees/`, for cleanup. |
| `grove push <branch> [--dry-run]` | `git push -u origin <branch>` in each repo, in order. Stops at the first error. |
| `grove pr <branch> [--dry-run]` | One PR per repo with `gh`. Each body links the others and gives the merge order. Reuses an open PR if one exists. Stops at the first error and reports which PRs were already created. |
| `grove install <branch> [--dry-run]` | Per repo: runs its `setup` commands if it has any (this is how to finish a branch whose setup failed); otherwise detects `go mod download`, `npm`/`pnpm`/`yarn`, `composer` from the manifests. No manifest, nothing to do. |
| `grove run <app> [--branch b]` | Runs `cmd` of `[apps.<app>]` with `sh -c` in `branches/<b>/<repo>/<dir>`, replacing grove with the process so signals and the exit code go straight to the app. The environment gets `GROVE_PORT_<OFFSET>` for every offset, `GROVE_BRANCH` and `GROVE_ROOT`. The branch defaults to the branch folder you are in. `--json` prints the launch (dir, command, slot, ports) and starts nothing. |
| `grove open <branch> [--dry-run]` | Opens the branch in the workspace's Herdr space (`herdr.space`). The space is found by name with `herdr-app ls`; if it does not exist, `herdr-app do space.new` creates it with its main tab in the workspace folder. Then `herdr-app do tab.new` adds one tab named after the branch, in the branch folder, running `herdr.argv` (a `claude` there gets `--name <branch>` unless it has `-n`/`--name` already). A tab that already exists is not added again. `herdr-app` is looked up on PATH, then in `~/.local/bin`; if neither has it, the command fails. `--dry-run` reads the spaces (`ls`, read-only), prints the calls and runs no `do`; `--json` lists each call's args and the reply Herdr gave. |
| `grove config [--json]` | Read-only. Prints the resolved `grove.toml`, then each branch's slot and ports (`null` for a branch with no slot yet). |
| `grove rm <branch>` | Deletes the branch folder and its clones. Deleting a clone deletes everything only it has, so it first checks every repo, and every worktree inside it, for uncommitted changes (untracked files included), commits not on any remote branch (all local branches and each worktree's HEAD) and stashes. If any repo has any of them, it removes nothing and says which repo and what. Never forces. It does not fetch: "on a remote" means the remote-tracking refs the clone already has. |
| `grove link-secrets [folder]` | Links the `[[secrets]]` of a clone or of a worktree the app made inside one (symlink, never overwrites, hidden from git). A source file missing from `.secrets/` is warned about and skipped. Meant as a SessionStart hook: reads `cwd` from the hook's JSON on stdin. Always exits 0. |
| `grove publish <repo>` | **STUB.** Exits with code 3: the publishing mechanism is not decided yet. |

Every command accepts `--help`. Flags work before or after arguments (`grove status saludo --json` = `grove status --json saludo`).

### Output and exit codes

- Default: human-readable text on stdout; errors on stderr, prefixed with `grove:`. Command output of setup and install goes to stderr, so `--json` stays clean.
- `--json`: JSON on stdout, errors included: `{"error": {"code": "...", "message": "..."}}`.
- Exit codes: `0` ok · `1` failure (git, gh, herdr-app, a setup command, unknown repo, `rm` would lose work, invalid config) · `2` usage (bad arguments, invalid branch name) · `3` not implemented (`publish`).

## Examples for people

```bash
cd ~/code/example
grove init                              # once: converts repos.txt, or writes grove.toml to fill in
                                        # then copy your secrets into .secrets/, one file each
grove branch saludo example-3 example-2 example-1
cd branches/saludo                   # open your editor or Claude session here
grove status saludo
grove run console-api                   # from inside the branch folder: its own ports
grove open saludo                       # a tab "saludo" in the sales-assist space
grove push saludo --dry-run             # check first
grove push saludo
grove pr saludo --dry-run               # review titles and bodies
grove pr saludo
grove rm saludo                         # when everything is pushed; refuses otherwise
```

## Examples for agents

Always pass `--json` and check the exit code. Agents must not use `git -C` across repos or link packages by path.

```bash
grove status saludo --json      # {"branch","dir","repos":[{"repo","branch","dirty":[...],"ahead","prs":[...],"problem"}],"extra"}
grove status --json             # {"branches":[...],"app_worktrees":[{"repo","path","branch"}]}
grove config --json             # {"name","root","repos","ports","apps","herdr","branches":[{"branch","slot","ports"}]}
grove branch saludo example-3 --json   # {"branch","dir","repos":[...],"slot","ports","trusted"}
grove run console-api --json    # {"branch","slot","dir","cmd","ports"}: the launch; starts nothing
grove open saludo --dry-run --json     # {"space","calls":[{"command","args"}],"dry_run":true}
grove push saludo --dry-run --json
grove pr saludo --dry-run --json        # full bodies in "prs[].body" (dry run only)
grove install saludo --json
grove publish example-3 --json; echo $? # 3 = not implemented: do not retry, tell the user
```

JSON enum values: `branch.state` is `remote` (origin had the branch; tracking it) `| new` (created from origin's default branch) `| existing` (the clone was already there; untouched). `local` no longer exists: every branch starts from a fresh clone. `repos[].worktree` is the clone's folder (the name is kept for compatibility). `init.config` is `created | converted | exists`; `init.repos` is a list of repo names; `push.result` is `pushed | dry_run`; `pr.result` is `created | existing | dry_run`; `install.result` is `ok | dry_run | none`.

Workspace rules the tool follows (and agents must follow too):

- Commits per repo: one commit contains changes from one repo only. The tool never commits.
- `push` and `pr` only when the user asks explicitly.
- Never paths across repos (`../example-3/...`, `file:../`, `npm link`) in a commit.
- Secrets are links from `.secrets/<file>` to the `to` path of their `[[secrets]]` entry in each clone; they are not read. The tool never reads secret contents: it only creates links, never overwrites, and hides them from git.
- `run` and `open` start processes and windows: only when the user asks.

## Hook (SessionStart, app-created worktrees)

The hook finds the clone from git's common dir (so a worktree the app made in `branches/<b>/<repo>/.claude/worktrees/` maps to `<repo>`), then walks up to `grove.toml`. A folder outside a workspace, or a clone whose folder name is not in `grove.toml`, is left alone. It also still works for old-layout root checkouts and their worktrees.

To replace `~/.claude/hooks/link-secrets.sh`, point the SessionStart hook at the absolute path of the binary:

```bash
$HOME/code/tools/grove/bin/grove link-secrets
```

Running both is harmless (an existing link is never overwritten), but keep only one.

## Design notes

- `grove.toml` is the only config. It is read by every command, so a workspace is exactly the folder that holds it.
- No root checkouts: each branch owns its clones, so branches never share a git dir and nothing outside `branches/<branch>/` changes when you work in it. The cost: `rm` now deletes the only copy of unpushed work, hence its checks.
- `grove branch` and `grove rm` only touch `branches/<branch>/`. Branch names are validated first (no `..`, no absolute paths, no leading dash), so `rm` cannot leave `branches/`.
- Clones are partial (`--filter=blob:none`): history is fetched, file contents only when needed (checkout, `log -p`, `blame`), which needs access to origin.
- A new branch starts from origin's default branch as just cloned; there is no stale checkout to fetch first. If a step fails after the clone, the fresh clone is deleted, so retrying does not skip it. A failed setup is different: the clone is kept and locked, `grove branch` does not run setup in an existing clone again, so `grove install <branch>` is the way to finish it.
- Secrets: the flat `.secrets/` folder and `[[secrets]]`: a folder per repo could not say where a dot becomes a slash, so the path is written in grove.toml. Deny rules in `.claude/settings.json` cover `.secrets/**` and each `to` path, by exact path, so versioned `.env*` files stay usable by git.
- Setup runs in a fresh clone only, after its secrets are linked, with the environment `grove` was started with (no `GROVE_` variables). Its output goes to stderr.
- Ports come from slots, not from a hash of the branch name: no two live branches share a port, and a slot is reused after `rm`.
- `run` replaces the grove process with the app (`syscall.Exec`): signals and the exit code are the app's. The branch comes from the folder you are in, so the app's ports and paths always match.
- One space per workspace, one tab per branch: the space is the place you look at, the branch tab is where its folder is opened. `open` finds the space by name in `herdr-app ls` and never depends on a reply shape: after `space.new` it lists the spaces again to get the id.
- `init` and `branch` set `projects["<workspace root>"].hasTrustDialogAccepted` in `~/.claude.json` (or `$CLAUDE_CONFIG_DIR/.claude.json`), so Claude Code starts in `branches/<branch>/` without the trust dialog. Claude Code applies a folder's trust to every folder below it, so this one key also covers the clones and the app worktrees inside them. Only that key changes: written atomically, and nothing is written if it is already set, the file is missing, or it does not parse (a warning is printed and the command still succeeds; `--json` reports `"trusted"` and `"trust_warning"`).
- `install` and setup run repo scripts (npm, composer, `sh -c`). That is what the commands are for.

## Tests

`go test ./...` covers: `grove.toml` parsing, defaults, every validation error (key path or line named), the port maths and its range,
`repos.txt` → `grove.toml` conversion and the untouched existing file, port slots (lowest free, reused after `rm`, no free slot at the top of the range,
slots kept for branches with no stored slot), `run`'s environment (a tiny `env` command, run the way `run` execs it, from inside a branch and with `--branch`),
setup running only in fresh clones and not with `--no-setup`, a failing setup (clone kept, locked, exit 1, the recovery message), `install` using setup,
`config --json` (slots, `null` for an old branch, nothing written), `open` through a fake `herdr-app` on PATH (`ls` answers; `do` is logged):
a new space, an existing space reused, a branch tab not added twice, `--dry-run --json` output, and a clear failure without `herdr-app`. Also: branch names, flags, PR body text, `install` detection,
`settings.json`, the trust key in a temporary `~/.claude.json` (never the real one), and an end-to-end run with temporary bare repos as origin
(`file://` URLs, temporary `HOME`): init clones nothing, a new branch from the default branch (partial clone, no upstream), a branch that exists on origin,
the default branch itself, adding a repo later, linked secrets (`[[secrets]]`: links at `to`, a missing source skipped with a warning, no overwrite, nothing shown by git status, the deny rules from the `to` paths), `push` to the bare origin, `rm` refusing for uncommitted changes, for commits only on a local branch and for a stash, `rm` succeeding when everything is pushed, and an app worktree inside a clone (secrets linked by the hook, listed by `status`, blocking `rm` while it has changes).

Tests never run the real `herdr-app`: `open` tests use a fake on PATH, also for `--dry-run` (which calls `ls`).

## Pending

- `publish`: decide the registry (private npm, GitHub Packages or another) and replace the body of `cmdPublish` in `internal/cli/publish.go`.
- `grove branch` on a repo that is already in the branch does not fetch it; run `git fetch` there yourself.
- Unverified: a session whose project folder is a clone (or an app worktree inside one), not `branches/<branch>/`, gets secrets linked by the hook, but grove no longer writes a per-checkout `settings.local.json` lock; whether Claude Code applies `branches/<branch>/.claude/settings.json` there is not known.
- Unverified: on-demand blob fetches (`git log -p`, `blame`, `show` of old commits) need origin; whether they work from a branch folder is not tested.
- Unverified: partial clones from real hosts (GitHub over SSH/HTTPS); tests only use `file://` origins. `pr` and `gh` calls are not tested.
- Unverified: the real Herdr `do` calls. `ls` was read from the real app (spaces with `id`, `name`, `tabs`), but `space.new` and `tab.new` were only run against a fake, so nothing was opened in the real window.
- Unverified: `run` in a real project (`pnpm dev` etc.): the environment is tested with `env`; the app's own use of the ports is not.
- Known limit: a tab renamed by hand in Herdr no longer matches its branch, so the next `open` adds a second tab for it.
- Known limit: a branch whose name is a folder prefix of another (`feat` and `feat/x`) cannot coexist: the folders nest, and branch discovery stops at the outer one.
- Existing workspaces in the old layout (root checkouts with worktrees in `branches/`) are not migrated: `grove branch` no longer needs the root checkout, and `rm` refuses on a branch folder that holds old worktrees (remove those with `git worktree remove`).
- Existing workspaces with `repos.txt` are converted only by `grove init`; the workspace owner runs it. Branches made before this change have no port slot until `grove branch` or `grove run` gives them one.
- Known limit: when `push`, `pr`, `install` or `branch`'s setup fails midway, the repos already done appear only in the error message. Re-running `push`, `pr` and `install` is safe; re-running `branch` does not rerun setup (see Design notes).
