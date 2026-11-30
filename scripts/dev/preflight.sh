#!/usr/bin/env bash
# Usage: scripts/dev/preflight.sh
#
# Checks, before `make up` runs `docker compose`, that the two common local-
# setup failures will surface as a plain sentence instead of a raw Docker or
# bind-address stack trace:
#   1. the container runtime is installed AND running (`docker info`, not
#      merely `command -v docker` -- an installed-but-stopped daemon is the
#      common case and `command -v` would miss it). Must run first: the
#      compose lookup below needs a working daemon too.
#   2. the ports `docker compose up` needs (POSTGRES_PORT, SMTP_PORT, 8025)
#      are free -- unless our own compose services already hold them (a
#      healthy `make up` re-run must stay a no-op).
#
# A port number alone can't say who holds it, so an occupied port is only
# fine when it is one a currently running compose-managed container actually
# publishes; anything else occupying a probed port is a real conflict. Read
# daemon-wide (`docker ps`, not `docker compose ps`): this worktree does not
# necessarily have its own docker-compose.yml checked out (it is a sibling
# work package's file), and worktrees for this project share one
# Postgres/Mailpit stack that may have been started from a different
# worktree's directory (AGENTS.md "Worktrees").
#
# Reports every occupied port in one pass, not just the first, so fixing
# three ports is one restart instead of three. Exits 0 and prints nothing to
# stdout when everything is ready; exits non-zero with one line per problem
# on stderr otherwise.
set -euo pipefail

status=0

if ! docker info >/dev/null 2>&1; then
  echo "preflight.sh: Docker does not appear to be installed or running (the \"docker info\" check failed)." >&2
  echo "preflight.sh: install Docker and make sure it is running, then retry -- see SETUP.md section 3 (\"Containers\")." >&2
  status=1
fi

# Host ports published by any currently running compose-managed container,
# daemon-wide. Empty when the daemon is down or nothing compose-managed is
# running -- every occupied port then falls back to being treated as a
# conflict.
compose_ports="$(docker ps --filter 'label=com.docker.compose.service' --format '{{.Ports}}' 2>/dev/null |
  grep -oE '127\.0\.0\.1:[0-9]+' | cut -d: -f2 || true)"

check_port() {
  local port="$1" service="$2"
  if ! (exec 3<>"/dev/tcp/127.0.0.1/${port}") 2>/dev/null; then
    return
  fi
  if grep -qxF "${port}" <<<"${compose_ports}"; then
    return
  fi
  echo "preflight.sh: port ${port} is already in use, but ${service} needs it -- stop whatever is using port ${port}, then retry." >&2
  status=1
}

check_port "${POSTGRES_PORT:-5432}" "Postgres"
check_port "${SMTP_PORT:-1025}" "Mailpit SMTP"
check_port 8025 "Mailpit inbox"

exit "${status}"
