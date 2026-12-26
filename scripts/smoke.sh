#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="${V2EX_BIN:-$ROOT/bin/v2ex}"
JQ="${JQ:-jq}"

if [[ ! -x "$BIN" ]]; then
  echo "smoke: binary not found or not executable: $BIN (run 'make build' first)" >&2
  exit 1
fi
if ! command -v "$JQ" >/dev/null 2>&1; then
  echo "smoke: jq is required" >&2
  exit 1
fi

# Read-only smoke checks rely on the CLI finding V2EX_TOKEN via the process
# environment or the repository's .env file. This script never sources or
# prints the token.
cd "$ROOT"

TMP_ROOT="${TMPDIR:-/tmp}"
ERR_FILE="$(mktemp "$TMP_ROOT/v2ex-smoke-err.XXXXXX")"
trap 'rm -f "$ERR_FILE"' EXIT

check_ok() {
  local name="$1" filter="$2"
  shift 2
  local output status
  set +e
  output="$("$BIN" --format json "$@" 2>"$ERR_FILE")"
  status=$?
  set -e
  if [[ $status -ne 0 ]]; then
    echo "FAIL  $name (exit $status)" >&2
    cat "$ERR_FILE" >&2
    exit 1
  fi
  if ! "$JQ" -e "$filter" >/dev/null 2>&1 <<<"$output"; then
    echo "FAIL  $name (unexpected JSON shape)" >&2
    printf '%s\n' "$output" | "$JQ" 'if type == "object" then keys else type end' >&2 || true
    exit 1
  fi
  echo "ok    $name"
}

check_err() {
  local name="$1" want_exit="$2" want_code="$3"
  shift 3
  local output status
  set +e
  output="$("$BIN" --format json "$@" 2>"$ERR_FILE")"
  status=$?
  set -e
  if [[ $status -ne $want_exit ]]; then
    echo "FAIL  $name (exit $status, want $want_exit)" >&2
    cat "$ERR_FILE" >&2
    exit 1
  fi
  if [[ -n "$output" ]]; then
    echo "FAIL  $name (stdout should be empty on error)" >&2
    exit 1
  fi
  if ! "$JQ" -e --arg code "$want_code" '.success == false and .error.code == $code' >/dev/null 2>&1 <"$ERR_FILE"; then
    echo "FAIL  $name (unexpected error JSON)" >&2
    cat "$ERR_FILE" >&2
    exit 1
  fi
  echo "ok    $name"
}

echo "Read-only checks:"
check_ok "member" '.success == true and (.result.id | type == "number") and (.result.username | length > 0)' member
check_ok "token show (redacted)" '.success == true and (.result.scope | length > 0) and (.result.expiration | type == "number")' token show --select scope,expiration,good_for_days,total_used
check_ok "notifications" '.success == true and (.result | type == "array") and (.message | type == "string")' notifications --select id,member.username,created,text
check_ok "nodes get python" '.success == true and .result.name == "python" and (.result.topics | type == "number")' nodes get python
check_ok "nodes topics python page 2" '.success == true and (.result | length > 0) and .pagination.per_page == 20' nodes topics python --page 2 --select id,title,url,replies,last_touched
check_ok "topics get 1" '.success == true and .result.id == 1 and (.result.title | length > 0)' topics get 1 --select id,title,url,node.name,member.username,replies
check_ok "topics replies 1 page 2" '.success == true and (.result | length > 0) and .pagination.per_page == 20' topics replies 1 --page 2 --select id,member.username,content,created

echo "Error-path checks:"
if ! "$BIN" --help >/dev/null 2>"$ERR_FILE"; then
  echo "FAIL  help" >&2
  cat "$ERR_FILE" >&2
  exit 1
fi
echo "ok    help"

set +e
V2EX_TOKEN=invalid-token-for-smoke "$BIN" member --format json >/dev/null 2>"$ERR_FILE"
status=$?
set -e
if [[ $status -ne 1 ]] || ! "$JQ" -e '.success == false and .error.code == "unauthorized"' >/dev/null 2>&1 <"$ERR_FILE"; then
  echo "FAIL  invalid token is rejected (exit $status)" >&2
  cat "$ERR_FILE" >&2
  exit 1
fi
echo "ok    invalid token is rejected"

check_err "confirmation required (no request sent)" 2 "confirmation_required" notifications delete 123456
check_err "invalid topic id is rejected locally" 2 "invalid_id" topics get abc

echo "Smoke checks passed."
