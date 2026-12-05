#!/usr/bin/env bash
# Acceptance smoke test for the built artifact.
#
# This is the acceptance stage of the pipeline: it runs the REAL binary (never the
# sources) in a throwaway XDG tree and asserts the CLI contract twice -- once as a
# happy path, once as a negative path. Seconds, not minutes, on purpose: a CLI has
# no browser journeys to walk.
#
# Two tiers:
#
#   1. Offline, always: help, completion and the connection-resolution errors. No
#      server, no network, no config file.
#   2. Database, when DBX_SMOKE_DSN is set: creates its own project .dbx.toml in a
#      temporary directory, writes rows through one process and reads them back
#      through another, so the assertion is on real persistence and not on memory
#      state. CI sets the variable from its PostgreSQL service container; a
#      developer without a server gets a loud SKIP, never a silent green.
#
# Usage: scripts/smoke.sh [path-to-binary]   (default: .local/bin/dbx)
set -euo pipefail

BIN="${1:-.local/bin/dbx}"
case "$BIN" in
  /*) ;;
  *) BIN="$PWD/$BIN" ;;
esac
[ -x "$BIN" ] || { echo "smoke: not an executable: $BIN" >&2; exit 1; }

command -v jq >/dev/null || { echo "smoke: jq is required" >&2; exit 1; }

ROOT="$(mktemp -d)"
trap 'rm -rf "$ROOT"' EXIT
# Hermetic: no real config, session log or history can leak in, and nothing this
# script does can touch the user's state.
export XDG_CONFIG_HOME="$ROOT/config" XDG_DATA_HOME="$ROOT/data" XDG_STATE_HOME="$ROOT/state"
WORK="$ROOT/work"
mkdir -p "$WORK"
cd "$WORK"

fail() { echo "smoke: FAIL: $*" >&2; exit 1; }
ok()   { echo "smoke: ok: $*"; }

# jqe <json> <jq-filter> <what>: assert on JSON without exporting temp files.
jqe() {
  printf '%s' "$1" | jq -e "$2" >/dev/null 2>&1 || fail "$3 (filter: $2)"
}

# --- tier 1: offline contract -----------------------------------------------
help="$("$BIN" --help)" || fail "--help exited non-zero"
case "$help" in
  *"Available Commands:"*) ;;
  *) fail "--help does not list the commands" ;;
esac
for cmd in query list schema context pipe ask export import replay models; do
  case "$help" in
    *" $cmd "*) ;;
    *) fail "--help does not mention $cmd" ;;
  esac
done
ok "--help lists the commands"

"$BIN" list --help | grep -q 'tables' || fail "list --help does not document its tables subcommand"
"$BIN" list --help | grep -q 'columns' || fail "list --help does not document its columns subcommand"
ok "list advertises tables and columns"

completion="$("$BIN" completion bash)" || fail "completion bash exited non-zero"
[ -n "$completion" ] || fail "completion bash printed nothing"
ok "completion renders"

# --- negative path ----------------------------------------------------------
# An error must be a non-zero exit with a message, never a silent success.
if "$BIN" --no-such-flag >/dev/null 2>&1; then fail "--no-such-flag succeeded"; fi
ok "an unknown flag exits non-zero"

err="$("$BIN" list tables -c smoke-missing 2>&1)" && fail "list tables -c smoke-missing succeeded"
case "$err" in
  *"connection not found"*) ;;
  *) fail "a missing connection did not report 'connection not found' (got: $err)" ;;
esac
if "$BIN" query "SELECT 1" --json >/dev/null 2>&1; then fail "query without a connection succeeded"; fi
ok "a missing connection exits non-zero with the reason"

# --- tier 2: database contract ----------------------------------------------
DSN="${DBX_SMOKE_DSN:-}"
if [ -z "$DSN" ]; then
  echo "smoke: SKIP tier 2 (DBX_SMOKE_DSN is unset): no database, so nothing was queried"
  echo "smoke: PASS (offline contract only, $BIN)"
  exit 0
fi

cat > "$WORK/.dbx.toml" <<TOML
[connections.smoke]
driver = "postgres"
dsn = "$DSN"
TOML

out="$("$BIN" query "SELECT 1 AS one" --json)" || fail "query exited non-zero against the smoke database"
jqe "$out" '.rows[0][0] == 1' "query did not return the value it ran for"
jqe "$out" '.count == 1' "query reported a wrong row count"
ok "query runs against a real server"

"$BIN" query "DROP TABLE IF EXISTS smoke_items" >/dev/null || fail "drop exited non-zero"
"$BIN" query "CREATE TABLE smoke_items (id serial PRIMARY KEY, name text NOT NULL)" >/dev/null \
  || fail "create table exited non-zero"
"$BIN" query "INSERT INTO smoke_items (name) VALUES ('alpha'), ('beta')" >/dev/null \
  || fail "insert exited non-zero"
# A SEPARATE process reads it back: the point is that the server kept it, not that
# this one ever held it.
out="$("$BIN" query "SELECT count(*) FROM smoke_items" --json)" || fail "count query exited non-zero"
jqe "$out" '.rows[0][0] == 2' "the rows written by the previous process are not there"
ok "rows survive across processes"

out="$("$BIN" list tables --json)" || fail "list tables exited non-zero"
jqe "$out" 'any(.[]; .name == "smoke_items")' "list tables does not report the created table"
out="$("$BIN" schema smoke_items --json)" || fail "schema exited non-zero"
jqe "$out" '(.columns | length) == 2' "schema does not report the two columns"
ok "list tables and schema describe the database"

"$BIN" context -o "$ROOT/schema.json" >/dev/null || fail "context exited non-zero"
[ -s "$ROOT/schema.json" ] || fail "context wrote no file"
jq -e . "$ROOT/schema.json" >/dev/null 2>&1 || fail "context wrote invalid JSON"
ok "context exports a JSON schema file"

# The error path against a live server too: a bad statement is a non-zero exit.
if "$BIN" query "SELECT * FROM no_such_table" --json >/dev/null 2>&1; then
  fail "query on a missing table succeeded"
fi
ok "a failing statement exits non-zero"

echo "smoke: PASS (offline and database contract, $BIN)"
