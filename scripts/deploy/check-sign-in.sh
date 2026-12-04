#!/usr/bin/env bash
# check-sign-in.sh — the first-real-deploy smoke check for website sign-in:
# one signed-in call, GET <api-url>/v1/me, with a real Cognito ID token the
# maintainer supplies. A 200 proves the API accepts tokens from the pool and
# client it was deployed with; a 401 means the region, user pool id or app
# client id behind the API or the website is wrong (or swapped).
#
# Usage: scripts/deploy/check-sign-in.sh <api-url>
#   <api-url> is the NEXT_PUBLIC_API_BASE_URL address addresses.sh prints. It
#   must be https (an http address is accepted only on this machine's own
#   loopback, so a test can use a local fake server).
#
# The token (an ID token, not an access token) is read from the environment
# variable SIGN_IN_ID_TOKEN, or, when that is unset and a terminal is
# attached, typed at a prompt that does not echo. It is never a command-line
# argument (so it is not in shell history or `ps`), is handed to curl on its
# standard input, is never written to a file, and is never printed: not on
# success, not on failure, and neither is the response body (which holds the
# person's email).
#
# Manual only: run it by hand after the first deploy that carries sign-in. It
# is not called by any workflow or test against AWS (a test proves that).
set -euo pipefail

die() {
  echo "check-sign-in.sh: $*" >&2
  exit 1
}

[ "$#" -eq 1 ] || die "usage: check-sign-in.sh <api-url>   (token in \$SIGN_IN_ID_TOKEN, or typed at the prompt)"
API="${1%/}"
[ -n "$API" ] || die "the API address is empty"
API_RE='^https://[A-Za-z0-9.-]+(:[0-9]+)?$|^http://(127\.0\.0\.1|localhost)(:[0-9]+)?$'
[[ "$API" =~ $API_RE ]] || die "the API address must be https://<host> with no path, query or space"

TOKEN="${SIGN_IN_ID_TOKEN:-}"
unset SIGN_IN_ID_TOKEN
if [ -z "$TOKEN" ] && [ -t 0 ]; then
  read -r -s -p "Cognito ID token (not shown): " TOKEN
  echo >&2
fi
[ -n "$TOKEN" ] || die "no token: set SIGN_IN_ID_TOKEN, or run this from a terminal and type it at the prompt"
# A JWT is three dot-separated base64url parts. Checking the shape also keeps a quote or newline out of the config below.
TOKEN_RE='^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$'
if [ "${#TOKEN}" -gt 8192 ] || ! [[ "$TOKEN" =~ $TOKEN_RE ]]; then
  die "the token is not shaped like an ID token (three dot-separated parts); it is not shown here"
fi

# The token goes to curl as a config file on stdin; printf is a shell built-in, so it is never in an argument list.
CODE="$(printf 'header = "Authorization: Bearer %s"\n' "$TOKEN" |
  curl --silent --show-error --max-time 15 --max-redirs 0 --config - \
    --output /dev/null --write-out '%{http_code}' "$API/v1/me")" || die "FAIL: could not reach $API/v1/me"
unset TOKEN

case "$CODE" in
  200) echo "check-sign-in.sh: PASS: GET $API/v1/me accepted the ID token (200)" ;;
  401) die "FAIL: GET $API/v1/me refused the token (401). Wrong region, user pool id or app client id behind the API or the website, or an access token or expired token was used" ;;
  503) die "FAIL: GET $API/v1/me answered 503 auth_unavailable: the API could not load the Cognito signing keys; try again, then check the API's COGNITO_* settings" ;;
  *) die "FAIL: GET $API/v1/me answered $CODE, expected 200" ;;
esac
