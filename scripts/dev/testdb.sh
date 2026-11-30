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

# A linked worktree must never reset the primary checkout's shared test
# database. This script DROPS and recreates its target on every run, so two
# worktrees pointed at one database wipe each other's schema mid-run — the
# failures look random and land in whichever run loses the race.
#
# This happened during mission v0-01: three lanes had no .env of their own and
# silently fell back to the shared default. The naming convention in AGENTS.md
# was correct and documented; nothing verified it. This check is that
# verification. In a linked worktree, `git rev-parse --git-dir` and
# `--git-common-dir` differ, which is how we detect one.
git_dir="$(git rev-parse --git-dir 2>/dev/null || true)"
git_common_dir="$(git rev-parse --git-common-dir 2>/dev/null || true)"
if [[ -n "${git_dir}" && "${git_dir}" != "${git_common_dir}" ]]; then
  if [[ "${db_name}" == "${SHARED_TEST_DB:-techlatam_test}" ]]; then
    echo "testdb.sh: refusing to reset \"${db_name}\" from a linked worktree." >&2
    echo "  This worktree has no test database of its own, so it fell back to the" >&2
    echo "  shared one. Resetting it would corrupt any run in another worktree." >&2
    echo "  Fix: set TEST_DATABASE_URL in this worktree's .env to a name that is" >&2
    echo "  unique per MISSION and per lane, e.g." >&2
    echo "    TEST_DATABASE_URL=postgres://techlatam:techlatam@localhost:5432/techlatam_test_<mission>_lane_<x>?sslmode=disable" >&2
    echo "  A lane-only name such as techlatam_test_lane_a is NOT enough: two" >&2
    echo "  missions running in parallel both have a lane-a." >&2
    exit 1
  fi
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
exec go run "${repo_root}/scripts/dev/testdbtool" "${TEST_DATABASE_URL}"
