## Dónde se trabaja

- **Nunca en la raíz del workspace ni en los repos directamente** (son el checkout de la rama principal).
- Todo cambio, en uno o varios repos, va en una carpeta de rama: `/ws branch <rama> <repo>...` crea `branches/<rama>/` con un worktree de cada repo, todos en la rama `<rama>`. Se abre una sesión en esa carpeta.

## Trabajar en una carpeta de rama (`branches/<rama>/`)

- Cada subcarpeta es un repo git distinto, ya en la rama `<rama>`. No cambies de rama ni crees otras.
- Git siempre por repo: `git -C <repo> status`, `git -C <repo> commit ...`. Un commit solo contiene cambios de un repo; haz commit en cada repo que tenga cambios.
- Antes de hacer commit, revisa `git -C <repo> diff` de cada repo y di qué repos cambiaron.
- **Nunca commitees rutas a otro repo** (`../<repo>/...`, `file:../`, `npm link`). Entre repos se depende por versión de paquete o por la API. Si hace falta enlazar en local para probar, no lo incluyas en el commit y dilo.
- Push y PR solo cuando el usuario lo pida: uno por repo (`git -C <repo> push -u origin <rama>`), cada PR enlaza a los otros y dice el orden de merge.
- En un worktree nuevo, corre la instalación del repo antes de empezar.
- Al terminar, el usuario borra la carpeta con `/ws rm <rama>`.

## Secrets

- Los secrets viven en `.secrets/<repo>/` y aparecen en cada checkout como enlaces (`.env` …). No se pueden leer (sandbox). No lo intentes.
- Lo que necesite secrets (servidores, scripts con `.env`) lo arranca el usuario. Dile el comando.
