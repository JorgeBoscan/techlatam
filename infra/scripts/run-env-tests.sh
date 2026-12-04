#!/usr/bin/env bash
# run-env-tests.sh — runs each environment root's `terraform test` (mock
# providers, `command = plan`; no credential, no state, no AWS or Neon call).
#
# Fails when dev or prod has no *.tftest.hcl file, when its test run reports
# anything but passed tests, or when it runs zero tests: a deleted or emptied
# test file must not look like a pass.
#
# The roots' tests read cmd/*/main.go through a relative path, so run this
# against a real checkout only; a fixture tree has no cmd/.
#
# Usage: infra/scripts/run-env-tests.sh [infra-root]
set -euo pipefail
shopt -s nullglob

ROOT_ARG="${1:-$(dirname "${BASH_SOURCE[0]}")/..}"
if [[ ! -d "$ROOT_ARG" ]]; then
  echo "run-env-tests.sh: no such directory: $ROOT_ARG" >&2
  exit 1
fi
ROOT="$(cd "$ROOT_ARG" && pwd)"

for env in dev prod; do
  dir="$ROOT/envs/$env"
  tests=("$dir"/*.tftest.hcl)
  if [[ ! -d "$dir" || "${#tests[@]}" -eq 0 ]]; then
    echo "FAIL envs/$env: no *.tftest.hcl file" >&2
    exit 1
  fi
  echo "== envs/$env: terraform init -backend=false / test =="
  terraform -chdir="$dir" init -backend=false -input=false >/dev/null \
    || { echo "FAIL envs/$env: terraform init -backend=false failed" >&2; exit 1; }
  rc=0
  out="$(terraform -chdir="$dir" test -no-color 2>&1)" || rc=$?
  echo "$out"
  if [[ "$rc" -ne 0 ]]; then
    echo "FAIL envs/$env: terraform test failed" >&2
    exit 1
  fi
  passed="$(printf '%s\n' "$out" | sed -nE 's/^Success! ([0-9]+) passed, 0 failed.*/\1/p' | tail -n1)"
  if [[ -z "$passed" || "$passed" -lt 1 ]]; then
    echo "FAIL envs/$env: terraform test ran no passing test" >&2
    exit 1
  fi
  echo "PASS envs/$env: $passed test run(s) passed"
done
