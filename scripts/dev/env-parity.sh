#!/usr/bin/env bash
# Usage: scripts/dev/env-parity.sh [example-file] [env-file]
# Defaults: .env.example and .env, both relative to the repository root.
#
# Compares the KEY SETS of the two files in both directions: a key in
# .env.example missing from .env, and a key in .env missing from
# .env.example. Both directions matter — a key silently dropped from the
# example file is exactly the drift FR-003 exists to catch.
#
# Compares key names only. Never prints or reads a value, so this script is
# safe to run in CI logs (AGENTS.md "Security": never commit secrets).
#
# Exits 0 when the key sets match, non-zero (with the differing key names)
# when they do not.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
example_file="${1:-${repo_root}/.env.example}"
env_file="${2:-${repo_root}/.env}"

keys_of() {
  # Variable assignment lines only: NAME=..., ignoring comments and blanks.
  grep -E '^[A-Za-z_][A-Za-z0-9_]*=' "$1" | sed -E 's/^([A-Za-z_][A-Za-z0-9_]*)=.*/\1/' | sort -u
}

if [[ ! -f "${example_file}" ]]; then
  echo "env-parity.sh: missing example file: ${example_file}" >&2
  exit 1
fi
if [[ ! -f "${env_file}" ]]; then
  echo "env-parity.sh: missing env file: ${env_file}" >&2
  exit 1
fi

example_keys="$(keys_of "${example_file}")"
env_keys="$(keys_of "${env_file}")"

missing_from_env="$(comm -23 <(echo "${example_keys}") <(echo "${env_keys}"))"
missing_from_example="$(comm -13 <(echo "${example_keys}") <(echo "${env_keys}"))"

status=0

if [[ -n "${missing_from_env}" ]]; then
  echo "env-parity.sh: in ${example_file} but missing from ${env_file}:" >&2
  echo "${missing_from_env}" | sed 's/^/  /' >&2
  status=1
fi

if [[ -n "${missing_from_example}" ]]; then
  echo "env-parity.sh: in ${env_file} but missing from ${example_file}:" >&2
  echo "${missing_from_example}" | sed 's/^/  /' >&2
  status=1
fi

exit "${status}"
