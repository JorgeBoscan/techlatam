#!/usr/bin/env bash
# Usage: scripts/dev/testdb.sh
#
# Creates the database named in $TEST_DATABASE_URL if it does not already
# exist, then resets it (drops and recreates the public schema) so a
# previous run cannot leak state into this one. `make test` calls this
# before every test run.
#
# Safe for several worktrees to call at the same moment against the same
# Postgres server: database creation is guarded against the duplicate-
# database error rather than a check-then-create race (see
# scripts/dev/testdbtool), and this script refuses to run against any
# database whose derived name does not contain "_test" — dropping the
# development database because a variable was mis-set must be impossible.
set -euo pipefail

if [[ -z "${TEST_DATABASE_URL:-}" ]]; then
  echo "testdb.sh: TEST_DATABASE_URL is not set" >&2
  exit 1
fi

db_name="${TEST_DATABASE_URL##*/}"
db_name="${db_name%%\?*}"

if [[ "${db_name}" != *_test* ]]; then
  echo "testdb.sh: refusing to touch \"${db_name}\": TEST_DATABASE_URL must name a database with a \"_test\" marker" >&2
  exit 1
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
exec go run "${repo_root}/scripts/dev/testdbtool" "${TEST_DATABASE_URL}"
