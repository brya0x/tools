## Where work happens

- **Never in the workspace root or directly in the repos** (they are the main-branch checkouts).
- Every change, in one or several repos, goes in a branch folder: `grove branch <branch> <repo>...` creates `branches/<branch>/` with one worktree per repo, all on `<branch>`. Open a session in that folder.

## Working in a branch folder (`branches/<branch>/`)

- Each subfolder is a different git repo, already on `<branch>`. Do not switch branches or create others.
- Git always per repo: `git -C <repo> status`, `git -C <repo> commit ...`. A commit contains changes from one repo only; commit in each repo that has changes.
- Before committing, review `git -C <repo> diff` for each repo and say which repos changed.
- **Never commit paths into another repo** (`../<repo>/...`, `file:../`, `npm link`). Repos depend on each other by package version or by API. If you need a local link to test, keep it out of the commit and say so.
- Push and PR only when the user asks: one per repo (`git -C <repo> push -u origin <branch>`); each PR links to the others and states the merge order.
- After creating a new worktree, run that repo's install step before starting.
- When finished, the user removes the folder with `grove rm <branch>`.

## Secrets

- Secrets live in `.secrets/<repo>/` and appear in each checkout as links (`.env` and so on). They cannot be read (sandbox). Do not try.
- Anything that needs secrets (servers, scripts that read `.env`) is started by the user. Tell them the command.
