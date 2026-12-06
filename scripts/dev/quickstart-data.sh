#!/usr/bin/env bash
# Usage: scripts/dev/quickstart-data.sh
#
# Loads data-sample for a local run, without its invented companies. Those
# companies' career sites do not exist, so every fetch of them fails and
# `make ingest` would exit 1. Get on Board is a board, not a company list, so
# it still collects real public jobs. data-sample itself is not changed.
set -euo pipefail
cd "$(dirname "$0")/../.."
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cp -R data-sample/. "$tmp"
rm -f "$tmp"/settings/companies/*.yaml
# the one company that stays is on Get on Board only; its employer id is invented too
printf -- '- name: Example Labs\n  match: [{ site: getonbrd, id: "1234" }]\n' > "$tmp/settings/companies/sample.yaml"
go run ./cmd/admin load-data "$tmp"
