# Plan — CI/CD pipeline aligned with the rubric

Source of truth: `CI-CD pipeline, rubrica y checklist.md` (37 criteria, 128 weight).
Reference implementation: the `tsk` repository.

## Gaps found in dbx

| Criterion | Gap |
| --- | --- |
| A6, H2, I (twin workflows) | `ci-fast.yml` is a second, advisory pipeline; a branch push gets a different, reduced signal (`DBX_SKIP_DOCKER=1`) |
| A3, D1, G4 | No artifact is built and kept; nothing downloadable per commit |
| B3, C2 | The build is not the first step, and no acceptance stage ever runs the real binary |
| C3 | `scripts/coverage-floor` gates the project TOTAL at 100.00 (hard antipattern) |
| D1, D2 | No release workflow at all |
| E3 | `concurrency` groups by `github.ref`, so a push and a PR of the same branch run twice |
| F1, F2 | No `make pre-push`, no versioned hooks |
| F3 | No watchdog for the remote verdict |
| G3 | Dependabot watches actions only; no vulnerability scan |
| H3 | No per-stage timing in the step summary |

## Changes

1. One `.github/workflows/ci.yml`: `push: branches ['**']` (tags excluded) + `pull_request` + `workflow_dispatch`; `concurrency` by branch. `ci-fast.yml` deleted.
2. `Test` job, in this order: build artifact (`make build`) -> full suite with `-race` and atomic profile -> `scripts/smoke.sh` on that artifact (PostgreSQL service container supplies a real DSN) -> diff-only coverage gate -> cross-compile the release set -> upload one artifact with `checksums.txt`.
3. `release.yml` on `push: tags ['v*']`: refuses tags unreachable from the default branch and existing releases, then DOWNLOADS the CI artifact of that commit instead of rebuilding.
4. `scripts/smoke.sh`: hermetic XDG tree, happy path and error path on the real binary; the database tier runs only when `DBX_SMOKE_DSN` is set.
5. `diff-coverage.sh` drops the total floor; `scripts/coverage-floor` deleted.
6. `make pre-push` (same stages, same order as CI), `.githooks/pre-commit` + `pre-push` (opt-in), `scripts/init.sh`, `scripts/watch-ci.sh`.
7. Lint job gains `govulncheck` (pinned in the Makefile); dependabot gains the `gomod` ecosystem.
8. Documentation updated in the same change: `AGENTS.md`, `README.md`, the `dbx` skill.

## Budget

- Lint: 10m job timeout, seconds in practice.
- Test: 20m job timeout; the suite plus smoke plus coverage measured locally.
- Mutation: unchanged (13m ceiling, 8m stall, 20m job, 360s reserve).
- Release: 15m, promotion only (no compile).
