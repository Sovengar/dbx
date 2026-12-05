# dbx

> **Database x** — TUI database client with native AI integration.

## Build & Install

```bash
make build    # Compile to .local/bin/dbx
make install  # Copy to ~/.local/bin/dbx
make test     # Run tests
make lint     # Run linter
```

## Paso crucial tras cualquier cambio de código

**Desplegar el binario** al terminar la tarea y después de verificar
(`go build ./... && go vet ./... && go test ./...`):

```bash
make install
```

El usuario ejecuta `~/.local/bin/dbx`, no el repo. No hace falta cerrar la TUI:
en Linux el binario se reemplaza en disco y el proceso sigue con la copia en
memoria hasta el próximo arranque.

## New feature → docs/FEATURES.md + skill

Any **new feature** — and any user-visible change to an existing one — must be
documented in `docs/FEATURES.md` **in the same change**: add or update its entry
with what it does and how it is triggered (key, flag or command). A feature that
is not in `docs/FEATURES.md` does not exist for the next reader. Keep it a
concise inventory, not a tutorial: the details live in `README.md` and `docs/`.

The same change must also update the global skill
**`~/.agents/skills/dbx/SKILL.md`** — trigger, commands/flags, JSON shapes and
keybinds that changed. The skill is the runtime contract agents load before
working on dbx; a feature absent from it does not exist for them.

## CI y protección de `main`

`.github/workflows/ci.yml` es la gate: corre en **todo push a cualquier rama** y
en **todo PR**, sin filtros `paths`. Un solo fichero y ningún gemelo "fast": un
push a una rama sin PR recibe la misma señal que un push a `main`. **Tres jobs**,
de los que `Mutation` solo corre en PR no draft:

- **`Lint`** (job 10 min): `make lint` → `fmt-check` (gofmt) + golangci-lint
  **v2.13.2** (set por defecto: errcheck, govet, ineffassign, staticcheck, unused),
  y después `make vulncheck` (govulncheck **v1.10.0**). Las dos versiones viven en
  el `Makefile`, que forma parte de la clave de caché.
- **`Test`** (job 20 min): **primero el artefacto** (`make build` →
  `.local/bin/dbx`); después `go test -race -count=1 -covermode=atomic
  -coverprofile=… ./...` (sin `-short`); después la aceptación
  `scripts/smoke.sh .local/bin/dbx` sobre ESE binario, con un PostgreSQL de
  service container en `DBX_SMOKE_DSN`; después el gate de coverage del **diff**
  contra el merge-base (el total se imprime, nunca se enforza); después el set de
  release cross-compilado con `checksums.txt`; y se sube el artefacto
  `dbx-dist`. `internal/app` levanta su propio PostgreSQL con testcontainers;
  `fd` se instala como dependencia cacheada para el test de integración del
  scanner. Sin `DBX_SKIP_DOCKER`: la suite corre entera en todas partes.
- **`Mutation`**: `scripts/mutate.sh` mide y decide en un paso — colgantes contra
  `.mutation-timeouts`, supervivientes contra `.mutation-allowlist` — con
  `scripts/watchdog.sh` de supervisor. Los suites del gate (`mutate_test.sh`,
  `watchdog_test.sh`) corren en el step `Shell suites`. Presupuesto: cap 180s,
  workers 4, stall 8m, ceiling 13m, reserva 360s, job 20m. Vía local:
  `make mutate-diff` (mismo script).

`.github/workflows/release.yml` corre en `push: tags ['v*']` y **no compila**:
exige que el tag sea alcanzable desde la rama por defecto, descarga el artefacto
`dbx-dist` del run de CI que pasó sobre ese commit, verifica su `checksums.txt`,
lo empaqueta con el número de versión y publica con `gh release create
--verify-tag`. Un tag sin run verde es un rojo, nunca un rebuild.

Ruleset **`protect-main`**, reproducible con `scripts/setup-repo-protection.sh`
(la rama sale del default branch real, no está hardcodeada):

- Merge solo vía PR, con `Lint`, `Test` y `Mutation` en verde. Force-push y
  borrado de la rama por defecto bloqueados. `Build` no es required.
- Existe bypass de admin y es deliberado: el camino de trabajo es siempre el PR.
- `delete_branch_on_merge=true`.

Tras un merge: verificar que el workflow de push de `main` quedó verde y que el
badge del README reporta `passing` (el badge cachea unos segundos).

### Bucle local y hooks

`make pre-push` replica el commit stage con las mismas etapas y el mismo orden que
`ci.yml` (build → fmt-check/lint → vet → vulncheck → suite con `-race` y perfil →
smoke → coverage del diff). `make check` es la versión corta: build + lint +
vulncheck + test + smoke.

Los hooks viven en `.githooks/` y se activan una vez por clon con `make init`
(`git config core.hooksPath .githooks`). `pre-commit` es gofmt + `go vet`
(segundos). `pre-push` es **opt-in** (`git config hooks.prepush true` o
`PREPUSH=1 git push`) y solo llama a `make pre-push`, así que local y CI no
pueden desincronizarse. `but commit` no dispara `pre-commit`; `but push` sí
dispara `pre-push` (`--no-hooks` lo salta).

### Esperar a la CI

`scripts/watch-ci.sh [PR|rama]` (o `make watch-ci ARGS=<PR>`) consulta el forge y
**sale con código**: 0 verde, 1 rojo (imprime `FAIL <check> <url>`), 2 no se pudo
vigilar. Está pensado para lanzarlo como background job: la notificación es el
veredicto. Nunca `sleep` + `gh pr checks`.

### Mutation (`scripts/mutate.sh`)

The gate is CI (the `Mutation` job of `ci.yml`, non-draft PRs, required check).
`scripts/mutate.sh --diff --ci --summary …` measures AND decides in one step;
"could not measure" is a red, never a green, and a red says how to fix it.

- The gitconfig is neutralised (`GIT_CONFIG_GLOBAL`/`GIT_CONFIG_SYSTEM` →
  `/dev/null`, `GIT_CONFIG_NOSYSTEM=1`): gremlins computes its `--diff` ranges
  with a plain `git diff` run with the AMBIENT config, so a dev's
  `diff.algorithm`/`diff.interhunkcontext` would make the local loop measure a
  different mutant set than CI's defaults. Hermetic by construction.
- `EXPECTED_MEASURED` counts the in-scope `RUNNABLE` mutants only (gremlins'
  `mutants_total` = killed + lived + notViable): `SKIPPED` leaves the scope and
  `NOT COVERED` sits in no cover block (Go cover starts a case clause after the
  colon), so neither belongs in the denominator; the verdict publishes the
  exclusion and its reason, and an all-uncoverable diff is the green "nothing
  measurable".
- Committed files that make the gate possible: `.mutation-allowlist` (survivors
  accepted **by line**; missing = red with the seeding command),
  `.mutation-timeouts` (`<file> <ceiling>` for expired mutants),
  `scripts/watchdog.sh` (vendored frozen copy) and
  `scripts/mutate_test.sh` (the gate's red paths, ~1s, the `Shell suites` step).
- Locally mutation is never automatic: `make mutate` (whole module) or
  `make mutate-diff` (diff vs `MUTATE_BASE`), manually and only when needed.

## Stack

- **Go 1.22+** with Bubbletea v2 (TUI)
- **Lipgloss v2** for styling
- **pgx v5** for PostgreSQL
- **Cobra** for CLI
- **Viper** for config

## Structure

```
main.go            # entry point (cobra)
main_test.go       # llama a main() en proceso con --help
internal/
  app/             # App lifecycle, router, messages
  cli/             # CLI commands (ask, pipe, replay…)
  config/          # Viper config, keybindings, scanner
  debuglog/        # escritura de los logs /tmp/dbx_*_debug.log
  drivers/postgres/ # PostgreSQL driver + pgxfake
  ai/              # session logs, NL→SQL, context
  store/           # query history
  theme/           # theme system, styles
  ui/              # bordered + components (explorer, grid, editor, palette, ask…)
  testsupport/     # fixtures y fakes compartidos
```

## Keybind Changes — Checklist obligatorio

La única fuente de verdad de keybinds es el registry: **`internal/config/keybindings_actions.go`** (`defaultActions()`). El panel, el modal `?`, el palette y el dispatch se derivan de esa única entrada.

Cuando se añade, modifica o elimina un keybind:

1. **Registry**: editá `defaultActions()` en `internal/config/keybindings_actions.go` — `ID`, `Keys`, `Section`, `Description`, `Contexts` (vistas donde aplica), `Owner` y `Pending`.
2. **Handler de dispatch**: si es una acción nueva de app, agregá su entrada en la tabla `appActions()` (`internal/app/app.go`). Si la despacha un componente, agregala a su `HandledActions()` y a su switch de `Resolve`.
3. **Nada más**: no hay listas de display paralelas.

Tests que lo protegen: `internal/config/keybindings_test.go` (sección/descripción, colisiones por vista) y `internal/app/keybind_coverage_test.go` (cobertura acción↔handler). El de colisiones falla si dos acciones comparten tecla en la misma vista; el de cobertura falla si una acción no-`Pending` no tiene handler. Para una acción sin handler de TUI todavía, marcá `Pending: true`.

## Conventions

- Use `charm.land/*` import paths for bubbletea, lipgloss, bubbles v2
- View() returns `tea.View` struct, not string
- Mouse mode: `v.MouseMode = tea.MouseModeCellMotion`
- Key events: `tea.KeyPressMsg`

## Debug Logging

- **NEVER remove debug logging** — always keep it, and add MORE when investigating bugs
- Debug logs go to `/tmp/dbx_*.log` files (grid_debug, cell_debug, explorer_debug, app_debug, load_debug)
- Always log: message types received, data counts (rows, columns, widths), key events, state transitions
- Format: `fmt.Fprintf(f, "ComponentName: key=%q value=%d\n", key, value)`
