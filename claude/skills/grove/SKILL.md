---
name: grove
description: Work in a grove workspace (a folder with grove.toml, branches in branches/<branch>/ with one clone per repo) with the `grove` CLI. Use when the user asks to start a feature branch across repos, add a repo to a branch, see a branch's status, run an app with the branch's ports, open a branch in Herdr, push, open PRs, install dependencies, or remove a branch; or asks which ports a branch uses (.branch).
---

# grove

`grove` (on PATH, source and full reference in `~/code/tools/grove/README.md`) runs from anywhere inside the workspace:
it walks up to `grove.toml`. Always pass `--json` and check the exit code: `0` ok, `1` failure, `2` usage,
`3` not implemented (do not retry, tell the user).

## Layout

```
<ws>/grove.toml                  repos (in merge order), setup, ports, apps, herdr
<ws>/.secrets/                   secret files: never read them
<ws>/branches/<branch>/<repo>/   one clone per repo, all on <branch>
<ws>/branches/<branch>/.branch   dotenv: BRANCH_NAME and GROVE_PORT_<OFFSET>=<port>
```

Each branch has its own port slot, so two branches never share a port. Read ports from `.branch` or
`grove config --json`; never pick a port by hand.

## Commands

| Task | Command |
|---|---|
| New branch, or add repos to one | `grove branch <branch> <repo>... --json` (`--no-setup` skips setup) |
| State of one branch (dirty, ahead, PRs) | `grove status <branch> --json` |
| Branch folders and leftover app worktrees | `grove status --json` |
| Config, slots and ports per branch | `grove config --json` |
| Finish a failed setup / install deps | `grove install <branch> --json` |
| Start an app with the branch's ports | `grove run <app>` (from inside the branch; `--json` only shows the launch) |
| Open the branch tab in Herdr | `grove open <branch>` (`--dry-run --json` first) |
| Push every repo | `grove push <branch> --dry-run --json`, then without `--dry-run` |
| One PR per repo, linked, in merge order | `grove pr <branch> --dry-run --json`, then without `--dry-run` |
| Delete the branch folder | `grove rm <branch> --json` |

## Rules

- `push`, `pr`, `run`, `open` and `rm` only when the user asks. Show the `--dry-run` first for `push` and `pr`.
- `rm` refuses when any repo has uncommitted changes, unpushed commits or stashes. Never work around it: tell the
  user which repo and what, and let them decide.
- One commit holds changes from one repo only. Commit inside each clone; grove never commits.
- No paths across repos in a commit (`../other-repo`, `file:../`, `npm link`), and no `git -C` across repos.
- Secrets are symlinks from `.secrets/` into the clones: do not read, copy or print them.
