#!/usr/bin/env bash
# Usage: scripts/dev/env-parity_test.sh
#
# Exercises scripts/dev/env-parity.sh against three fixture pairs:
#   1. matching key sets                                -> exit 0
#   2. .env missing a key that .env.example has          -> exit non-zero, names it
#   3. .env.example missing a key that .env has          -> exit non-zero, names it
# Case 3 is the positive control: a one-directional check would pass it by
# mistake, so it is the case that actually proves the comparison runs both
# ways.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
script="${repo_root}/scripts/dev/env-parity.sh"

tmp_dir="$(mktemp -d)"
trap 'rm -rf "${tmp_dir}"' EXIT

fail() {
  echo "FAIL: $1" >&2
  exit 1
}

# Case 1: matching key sets.
cat >"${tmp_dir}/example.ok" <<'EOF'
FOO=placeholder
BAR=placeholder
EOF
cat >"${tmp_dir}/env.ok" <<'EOF'
FOO=real-value
BAR=real-value
EOF
if ! "${script}" "${tmp_dir}/example.ok" "${tmp_dir}/env.ok" >"${tmp_dir}/case1.out" 2>&1; then
  cat "${tmp_dir}/case1.out" >&2
  fail "case 1 (matching key sets) must exit 0"
fi

# Case 2: .env is missing a key .env.example has.
cat >"${tmp_dir}/example.missing_env" <<'EOF'
FOO=placeholder
BAR=placeholder
EOF
cat >"${tmp_dir}/env.missing_env" <<'EOF'
FOO=real-value
EOF
if output=$("${script}" "${tmp_dir}/example.missing_env" "${tmp_dir}/env.missing_env" 2>&1); then
  fail "case 2 (.env missing BAR) must exit non-zero"
fi
if [[ "${output}" != *"BAR"* ]]; then
  fail "case 2 must name the missing key BAR; got: ${output}"
fi

# Case 3 (positive control): .env.example is missing a key .env has. A
# one-directional (example-vs-env only) implementation gets this wrong.
cat >"${tmp_dir}/example.missing_example" <<'EOF'
FOO=placeholder
EOF
cat >"${tmp_dir}/env.missing_example" <<'EOF'
FOO=real-value
BAZ=real-value
EOF
if output=$("${script}" "${tmp_dir}/example.missing_example" "${tmp_dir}/env.missing_example" 2>&1); then
  fail "case 3 (.env.example missing BAZ) must exit non-zero"
fi
if [[ "${output}" != *"BAZ"* ]]; then
  fail "case 3 must name the missing key BAZ; got: ${output}"
fi

echo "env-parity_test.sh: all three cases passed"
