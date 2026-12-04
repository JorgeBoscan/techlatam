#!/usr/bin/env bash
# addresses.sh — from the API hostname, prints the three addresses the website
# is built with, as NAME=value lines the workflow appends to $GITHUB_ENV.
#
# Usage: scripts/deploy/addresses.sh <api-hostname>
#   The hostname is the existing DEV_/PROD_ API hostname variable: `api.` then
#   the site's own hostname, no scheme, path, port or space.
#
# Prints, for api.example.test:
#   NEXT_PUBLIC_API_BASE_URL=https://api.example.test
#   NEXT_PUBLIC_SITE_URL=https://example.test
#   NEXT_PUBLIC_MCP_URL=https://mcp.example.test/mcp
# Only the leading `api.` is removed, so api.api.example.test gives the site
# api.example.test. Anything that does not look like a plain hostname stops the
# script with nothing printed; a value with a newline in it would otherwise
# write extra lines into $GITHUB_ENV.
set -euo pipefail

die() {
  echo "addresses.sh: $*" >&2
  exit 1
}

[ "$#" -eq 1 ] || die "usage: addresses.sh <api-hostname>"
HOST="$1"
[ -n "$HOST" ] || die "the API hostname is empty"

# api. then one or more labels of letters, digits and inner hyphens.
LABEL='[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?'
HOST_RE="^api\\.($LABEL\\.)*$LABEL\$"
[[ "$HOST" =~ $HOST_RE ]] || die "the API hostname must be api.<site hostname>, with no scheme, path, port or space"

SITE="${HOST#api.}"
printf 'NEXT_PUBLIC_API_BASE_URL=https://%s\n' "$HOST"
printf 'NEXT_PUBLIC_SITE_URL=https://%s\n' "$SITE"
printf 'NEXT_PUBLIC_MCP_URL=https://mcp.%s/mcp\n' "$SITE"
