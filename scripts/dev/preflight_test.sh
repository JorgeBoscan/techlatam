#!/usr/bin/env bash
# Usage: scripts/dev/preflight_test.sh
#
# Exercises the port probe in scripts/dev/preflight.sh:
#   1. current state (positive control) -> exit 0, no port complaint. This
#      project's worktrees share one dev stack (AGENTS.md "Worktrees"), so
#      the probed ports are often legitimately held by it; the probe must
#      recognise that rather than needing them free. Without this case, a
#      probe that always reports "occupied" would still pass case 2 below
#      and prove nothing.
#   2. a throwaway listener on a scratch port, with POSTGRES_PORT pointed at
#      it -> exit non-zero, naming both that port and the service that wants
#      it. Uses a scratch port rather than the real 5432/1025/8025: those may
#      legitimately be held by the shared dev stack right now and must not
#      be touched by a test.
#
# Does not exercise the "docker info" check: it depends on the host's
# container runtime state, which this test must not change.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
script="${repo_root}/scripts/dev/preflight.sh"
scratch_port=54329

fail() {
  echo "FAIL: $1" >&2
  exit 1
}

# Skip entirely if Docker is not available/running here: the script would
# fail on the runtime check before ever reaching the port probe, which is
# not what this test is about.
if ! docker info >/dev/null 2>&1; then
  echo "preflight_test.sh: skipping, no running container runtime on this host" >&2
  exit 0
fi

# Case 1 (positive control): current state -> exit 0.
if ! output=$("${script}" 2>&1); then
  fail "case 1 (current state) must exit 0; got: ${output}"
fi

# Case 2: bind a scratch port ourselves with a throwaway listener (not a
# compose service, so it has no compose label), then tell the probe to
# check that port for Postgres and assert it names both the port and the
# service that wants it.
# A python3 socket, not `nc -l`, because the `-l` flag's syntax differs
# between BSD netcat (macOS) and GNU netcat (common on Linux CI runners,
# which needs `-p`); python3's socket module behaves the same everywhere.
python3 -c "
import socket, time
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(('127.0.0.1', ${scratch_port}))
s.listen(1)
time.sleep(30)
" &
listener_pid=$!
cleanup() {
  kill "${listener_pid}" 2>/dev/null || true
  wait "${listener_pid}" 2>/dev/null || true
}
trap cleanup EXIT
sleep 0.3

if output=$(POSTGRES_PORT="${scratch_port}" "${script}" 2>&1); then
  fail "case 2 (port ${scratch_port} occupied by a non-compose listener) must exit non-zero"
fi

if [[ "${output}" != *"${scratch_port}"* ]]; then
  fail "case 2 must name port ${scratch_port}; got: ${output}"
fi
if [[ "${output}" != *"Postgres"* ]]; then
  fail "case 2 must name the service (Postgres) that wants port ${scratch_port}; got: ${output}"
fi

echo "preflight_test.sh: all cases passed"
