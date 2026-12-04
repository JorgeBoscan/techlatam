#!/usr/bin/env bash
# check-concurrency-limits.sh — which reserved-concurrency values each
# environment root accepts (docs/DECISIONS.md, 2026-12-03): dev accepts -1
# (no reservation) and rejects -2; prod rejects -1 and -2; both accept 0.
#
# Runs Terraform's own validation on a copy of each root's
# variables_limits.tf alone, so it needs no provider and no overrides. A
# `terraform test` of the whole root also works offline (each root's
# root.tftest.hcl, run by run-env-tests.sh), but only with the three imported
# Neon resources and the certificates overridden; this file stays the narrow
# check of these limits. It does not cover the root's module wiring: the root
# tests and parity-check.sh do.
#
# Usage: infra/scripts/check-concurrency-limits.sh [infra-root]
set -euo pipefail
ROOT="$(cd "${1:-$(dirname "${BASH_SOURCE[0]}")/..}" && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# write_run <variable> <value> <accept|reject>
write_run() {
  printf 'run "%s_%s_%s" {\n  command = plan\n  variables {\n    %s = %s\n  }\n' "$1" "${2/-/minus_}" "$3" "$1" "$2"
  if [[ "$3" == reject ]]; then
    printf '  expect_failures = [var.%s]\n' "$1"
  fi
  printf '}\n'
}

for env in dev prod; do
  dir="$WORK/$env"
  mkdir "$dir"
  cp "$ROOT/envs/$env/variables_limits.tf" "$dir/"
  if [[ "$env" == dev ]]; then minus_one=accept; else minus_one=reject; fi
  for v in api_reserved_concurrent_executions mcp_reserved_concurrent_executions ingest_reserved_concurrent_executions; do
    write_run "$v" -1 "$minus_one"
    write_run "$v" -2 reject
    write_run "$v" 0 accept
  done >"$dir/limits.tftest.hcl"
  echo "== envs/$env: reserved-concurrency validation =="
  terraform -chdir="$dir" init -backend=false -input=false >/dev/null
  terraform -chdir="$dir" test -no-color
done
