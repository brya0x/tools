# ws

Workspace multi-repo en Go (solo stdlib). Sustituye a `~/.claude/skills/ws/scripts/ws.sh` y a `feature.sh`.

Un workspace es una carpeta con `repos.txt` (una línea `<nombre> <url-git>` por repo; `#` comenta).
Cada repo es un checkout git independiente. Una feature en varios repos vive en `branches/<rama>/`,
con un `git worktree` por repo, todos en la misma rama.

**Orden de merge = orden de `repos.txt`.** Pon primero lo que no depende de nada (librería, luego API,
luego web). `ws pr` lo escribe en cada PR.

## Compilar

```bash
cd ~/code/tools/ws && go build -o bin/ws .
go test ./...
```

Añade `bin/ws` a tu PATH o llámalo con ruta. Todo se ejecuta desde dentro del workspace (o de cualquier subcarpeta: sube hasta `repos.txt`).

## Comandos

| Comando | Qué hace |
|---|---|
| `ws init` | Clona los repos que falten, crea `.secrets/<repo>/`, `branches/`, `.gitignore`, `CLAUDE.md` (si no existe) y el bloqueo de secrets. |
| `ws branch <rama> <repo>...` | Crea `branches/<rama>/<repo>/` (worktree). La rama: local si existe, de `origin` si existe, o nueva desde HEAD. Repetible para añadir repos. |
| `ws status <rama>` | Por repo: rama, cambios sin commit, commits sin subir y PR existente (`gh`). Un fallo de `gh` no para el resto. |
| `ws status` | Sin rama: lista las carpetas de `branches/` y los worktrees que dejó la app en `<repo>/.claude/worktrees/`, para limpiar. |
| `ws link-secrets [carpeta]` | Enlaza secrets en un worktree. Pensado como hook SessionStart: lee `cwd` del JSON de stdin. Siempre sale con 0. |
| `ws push <rama> [--dry-run]` | `git push -u origin <rama>` en cada repo, en orden. Para en el primer error. |
| `ws pr <rama> [--dry-run]` | Un PR por repo con `gh`. Cada cuerpo enlaza a los demás y dice el orden de merge. Reutiliza el PR abierto si ya existe. |
| `ws install <rama> [--dry-run]` | Instala dependencias en cada worktree: `go mod download`, `npm`/`pnpm`/`yarn`, `composer`. Sin manifiesto, no hace nada. |
| `ws rm <rama>` | Quita los worktrees y borra la carpeta. Mira todos antes; si alguno tiene cambios sin commit, no quita nada. Nunca fuerza. Las ramas de git se quedan. |
| `ws publish <repo>` | **STUB.** Sale con código 3: el mecanismo de publicación no está decidido. |

Todos aceptan `--help`. Los flags valen antes o después del argumento (`ws status saludo --json` = `ws status --json saludo`).

### Salida y códigos

- Por defecto, texto para humanos en stdout; errores en stderr con prefijo `ws:`.
- `--json`: JSON en stdout, también en errores: `{"error": {"code": "...", "message": "..."}}`.
- Códigos de salida: `0` ok · `1` fallo (git, gh, repo no encontrado, cambios sin commit) · `2` uso (argumentos mal dados, nombre de rama inválido) · `3` sin implementar (`publish`).

## Ejemplos para humanos

```bash
cd ~/code/example
ws init                              # una vez, tras rellenar repos.txt y copiar secrets a .secrets/<repo>/
ws branch saludo example-3 example-2 example-1
cd branches/saludo                   # abre aquí la sesión de Claude / el editor
ws status saludo
ws push saludo --dry-run             # revisa antes de subir
ws push saludo
ws pr saludo --dry-run               # revisa títulos y cuerpos
ws pr saludo
ws rm saludo                         # al terminar, cuando los PR estén fusionados o cerrados
```

## Ejemplos para agentes

Usa siempre `--json` y lee el código de salida. Los agentes no deben usar `git -C` entre repos ni enlazar paquetes por ruta.

```bash
ws status saludo --json              # {"branch", "dir", "repos":[{"repo","branch","dirty":[...],"ahead","prs":[...],"problem"}], "extra"}
ws push saludo --dry-run --json
ws pr saludo --dry-run --json        # cuerpos en "prs[].body" (solo con --dry-run)
ws install saludo --json
ws publish example-3 --json; echo $? # 3 = sin implementar: no reintentar, avisar al usuario
```

Reglas del workspace que el tool respeta (y que un agente debe respetar):

- Commits por repo: un commit solo contiene cambios de un repo. El tool no hace commits.
- `push` y `pr` solo cuando el usuario lo pide explícitamente.
- Nunca rutas entre repos (`../example-3/...`, `file:../`, `npm link`) en un commit.
- Los `.env` son enlaces a `.secrets/<repo>/`; no se leen. El tool no lee el contenido de los secrets: solo crea enlaces y los excluye de git.

## Notas de diseño

- `ws branch` y `ws rm` solo tocan `branches/<rama>/`. Los nombres de rama se validan antes (sin `..`, rutas absolutas ni guion inicial), así `rm` no puede salir de `branches/`.
- Una rama nueva sale del HEAD del checkout del repo (normalmente `main`), igual que hacía `ws.sh`.
- `.claude/settings.json` de cada carpeta de rama: deny para `.env` y `.secrets`, sandbox con escritura en los `.git` de los repos de la rama. Un `settings.local.json` propio de un repo no se sobrescribe (se avisa).
- `install` ejecuta scripts del repo (npm, composer). Es lo que se pide con el comando.
- `pr` no se interrumpe por el primer fallo: si falla un PR, avisa de cuáles ya se crearon.

## Hook SessionStart (worktrees de la app)

Sustituye a `~/.claude/hooks/link-secrets.sh` cuando se decida. Comando del hook (ruta absoluta al binario):

```bash
/Users/bastacio/code/tools/ws/bin/ws link-secrets
```

Mientras estén los dos, no pasa nada malo (un enlace existente no se pisa), pero conviene dejar solo uno.

## Tests

`go test ./...` cubre parseo de repos.txt, nombres de rama, flags, cuerpo de PR, settings.json (JSON válido con reglas `//`), y un flujo real sobre repos git temporales (init, branch con `/`, secrets enlazados, rm con y sin cambios, status de worktrees de la app).

## Pendiente

- `publish`: decidir el registro (npm privado, GitHub Packages u otro) y sustituir el cuerpo de `cmdPublish` en `cmd_install.go`.
- `ws branch` no hace `git fetch` antes; confía en lo que ya tiene el clon.
- Sin verificar: si el `.claude/settings.local.json` del repo principal (no commiteado) se aplica a los worktrees de la app.
