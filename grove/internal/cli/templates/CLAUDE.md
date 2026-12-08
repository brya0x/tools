## Where work happens

- **Never in the workspace root**: it holds no code, only `grove.toml` (repos, ports, apps) and `.secrets/`.
- Every change, in one or several repos, goes in a branch folder: `grove branch <branch> <repo>...` creates `branches/<branch>/` with its own clone of each repo, all on `<branch>`. Open a session in that folder.

## Working in a branch folder (`branches/<branch>/`)

- Each subfolder is a different git repo, already on `<branch>`. Do not switch branches or create others.
- Git always per repo: `git -C <repo> status`, `git -C <repo> commit ...`. A commit contains changes from one repo only; commit in each repo that has changes.
- Before committing, review `git -C <repo> diff` for each repo and say which repos changed.
- **Never commit paths into another repo** (`../<repo>/...`, `file:../`, `npm link`). Repos depend on each other by package version or by API. If you need a local link to test, keep it out of the commit and say so.
- Push and PR only when the user asks: one per repo (`git -C <repo> push -u origin <branch>`); each PR links to the others and states the merge order.
- `grove branch` runs each new clone's `setup` commands (grove.toml). If one failed, the clone is kept: fix it, then run `grove install <branch>`.
- When finished, the user removes the folder with `grove rm <branch>`. Deleting a clone deletes its work, so `rm` refuses while anything is uncommitted, unpushed or stashed.

## Secrets

- Secrets are flat files in `.secrets/` (one file each). `grove.toml` `[[secrets]]` links each one into its repo's checkout at a fixed path (`.env` and so on), hidden from git. Deny rules stop the Read and Edit tools on them. Do not read them, by any means.
- Anything that needs secrets (servers, scripts that read `.env`) is started by the user. Tell them the command.
- Apps in grove.toml start with `grove run <app>` from inside the branch folder. Each branch has its own ports: `grove config` lists them, and `GROVE_PORT_<NAME>` is set for `grove run`.
