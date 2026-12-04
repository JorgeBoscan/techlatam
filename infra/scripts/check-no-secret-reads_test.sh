#!/usr/bin/env bash
# check-no-secret-reads_test.sh — proves check-no-secret-reads.sh fails for
# the right reason on every failing fixture and passes on the passing one.
#
# Each folder under testdata/no-secret-reads is an infra root:
#   pass*   must exit 0
#   fail-*  must exit non-zero AND print the text in its `expect` file (a rule
#           tag such as SSM_READ), so a fixture cannot "fail" for an
#           unrelated reason. Every failing fixture must have an `expect`.
# One more case is built here instead of committed, because `terraform fmt`
# rewrites unquoted block labels: the same read, with unquoted labels.
# It also requires at least one passing and one failing fixture to exist.
#
# Usage: infra/scripts/check-no-secret-reads_test.sh
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-no-secret-reads.sh"
FIXTURES="$SCRIPT_DIR/testdata/no-secret-reads"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

PASSED=0
FAILED_AS_EXPECTED=0
BAD=0

# expect_fail <name> <folder> <text that must appear in the output>
expect_fail() {
  local out rc=0
  out="$("$CHECK" "$2" 2>&1)" || rc=$?
  if [[ "$rc" -eq 0 ]]; then
    echo "FAIL $1: the check passed but must fail"
    BAD=$((BAD + 1))
  elif [[ "$out" != *"$3"* ]]; then
    echo "FAIL $1: the check failed, but not for the expected reason ($3); output: $out"
    BAD=$((BAD + 1))
  else
    FAILED_AS_EXPECTED=$((FAILED_AS_EXPECTED + 1))
  fi
}

for dir in "$FIXTURES"/*/; do
  name="$(basename "$dir")"
  case "$name" in
    pass*)
      if "$CHECK" "$dir" >/dev/null 2>&1; then
        PASSED=$((PASSED + 1))
      else
        echo "FAIL $name: the check failed but must pass"
        BAD=$((BAD + 1))
      fi
      ;;
    fail-*)
      if [[ ! -s "$dir/expect" ]]; then
        echo "FAIL $name: a failing fixture needs an expect file"
        BAD=$((BAD + 1))
        continue
      fi
      expect_fail "$name" "$dir" "$(head -n1 "$dir/expect")"
      ;;
    *)
      echo "FAIL $name: a fixture folder must start with pass or fail-"
      BAD=$((BAD + 1))
      ;;
  esac
done

mkdir -p "$WORK/unquoted/modules/data" "$WORK/unquoted/envs"
printf 'data aws_ssm_parameter database_url {\n  name = "/example"\n}\n' >"$WORK/unquoted/modules/data/main.tf"
expect_fail "unquoted-labels (built here)" "$WORK/unquoted" "SSM_READ"

if [[ "$PASSED" -lt 1 || "$FAILED_AS_EXPECTED" -lt 2 ]]; then
  echo "FAIL: need at least one passing and one failing fixture (found $PASSED / $FAILED_AS_EXPECTED)"
  BAD=$((BAD + 1))
fi
if [[ "$BAD" -gt 0 ]]; then
  echo "check-no-secret-reads_test.sh: $BAD problem(s)"
  exit 1
fi
echo "check-no-secret-reads_test.sh: PASS ($PASSED passing, $FAILED_AS_EXPECTED failing fixtures behaved as required)"
