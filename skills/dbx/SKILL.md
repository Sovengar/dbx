---
name: dbx
description: "Trigger: dbx, PostgreSQL client, SQL query, schema export, session replay, database TUI, or .dbx.toml. Operates and configures dbx."
---

## Activation Contract

Load for dbx queries, connections, schema export, replay, TUI use, or configuration.

## Hard Rules

- Confirm the target database before a write operation.
- Use read-only queries first when investigating.
- Preserve dbx JSON output and error data.

## Execution Steps

1. Inspect connection and target context.
2. Run the smallest query or dbx operation that answers the request.
3. Verify changes with a read query when writes are authorized.
4. Report database, command, result, and warnings.

## Operation Guide

Use the TUI for interactive investigation. Use the CLI and JSON output for automation, schema export, or session replay. Keep a query read-only until the user authorizes a write.

## Development & CI

Changing dbx itself: use the repo's own gate, never an ad-hoc command list.

- `make pre-push` mirrors the CI commit stage in order: build `.local/bin/dbx`,
  fmt-check + golangci-lint, `go vet`, `make vulncheck` (govulncheck), the suite
  with `-race` and an atomic profile, `scripts/smoke.sh`, diff coverage.
- `make check` is the short form (build + lint + vulncheck + test + smoke).
- `make smoke` runs `scripts/smoke.sh .local/bin/dbx`; with `DBX_SMOKE_DSN` set
  it also runs real SQL (query, create, insert, cross-process read, schema,
  context export) and asserts a failing statement exits non-zero.
- Coverage: only the DIFF is gated (100% against the merge-base). There is no
  floor on the project total; the total is printed, never enforced.
- CI is one file, `.github/workflows/ci.yml` (push to any branch + PR): `Lint`,
  `Test`, and `Mutation` on non-draft PRs. `.github/workflows/release.yml`
  publishes a `v*` tag by promoting the `dbx-dist` artifact CI tested; it never
  rebuilds.
- Hooks: `make init` wires `.githooks/`. `pre-commit` = gofmt + vet.
  `pre-push` = opt-in (`git config hooks.prepush true` or `PREPUSH=1 git push`).
  `but commit` does not fire `pre-commit`.
- Remote verdict: `make watch-ci ARGS=<PR>` (or `scripts/watch-ci.sh`) blocks and
  exits 0 green / 1 red / 2 could not watch. Never `sleep` + `gh pr checks`.
