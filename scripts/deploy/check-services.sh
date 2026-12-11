#!/usr/bin/env bash
# check-services.sh — after a deploy, checks that the API, the MCP server and
# the website answer, and fails naming every one that does not.
#
# Usage: scripts/deploy/check-services.sh <api-url> <site-url> <mcp-url> <build-folder>
#   The first three are the values addresses.sh prints. The MCP one already
#   ends in /mcp and is requested as given. The build folder is the website's
#   export (web/out).
#
#   api   <api-url>/healthz answers 200 and its JSON "status" is exactly "ok".
#   mcp   <mcp-url> answers exactly 401: closed until sign-in exists, but running.
#   site  <site-url>/, <site-url>/en/faq and <site-url>/en/faq/ (a trailing
#         slash) each answer 200 with a text/html content type and a body
#         byte-for-byte equal to index.html, en/faq.html and en/faq.html in the
#         build folder, so an old page, a 404 page or a placeholder cannot
#         pass. <site-url>/en/nope answers 404 with the body of 404.html (a
#         missing page must not be a bare S3 error).
#
# Dev's website is behind HTTP Basic (v0-39). When SITE_BASIC_AUTH ("user:password")
# is set, every request to <site-url> carries it, through a private curl config file
# (never the command line, so it is not in the process list), and it is never
# printed. The api and mcp requests never carry it. Without it a gated site answers
# 401 and the site check fails.
#
# No redirect is followed and no Accept-Encoding is sent. Every round asks all
# three; a service that is not ready yet gets another round until all pass or
# too little of the total is left for a round that can ask every service (see
# CHECK_ROUND_MIN_SECONDS). No request and no wait goes past the total. A
# service whose check could not run for lack of time, or that got no turn in
# its round, failed with the reason "no time left"; only a full successful
# check in the round where it is judged passes. One result line per service,
# then a failure naming each one that failed.
#
# Knobs (tests shorten them; the workflows use the defaults):
#   CHECK_TOTAL_SECONDS     default 120
#   CHECK_REQUEST_SECONDS   default 10, the most one request may take
#   CHECK_INTERVAL_SECONDS  default 5, the wait between rounds
#   CHECK_ROUND_MIN_SECONDS default 9, the least time that must be left for
#                           another round to start. A round asks the api (1
#                           second), the mcp (1) and the site (four requests,
#                           4), and keeps 1 back: 7, plus 2 because the clock
#                           counts whole seconds. A round with less would
#                           starve a healthy service and report it down. So
#                           the last CHECK_ROUND_MIN_SECONDS of the total
#                           start no new round, and the check ends there
#                           with the result of its last round.
# Each is a whole number of seconds above 0.
#
# Exit: 0 all pass, 1 a service failed, 2 wrong arguments (no request made).
# Needs bash 3.2 (macOS), curl, cmp and python3 (for the JSON check).
set -uo pipefail

usage() {
  echo "check-services.sh: $*" >&2
  echo "usage: check-services.sh <api-url> <site-url> <mcp-url> <build-folder>" >&2
  exit 2
}

[ "$#" -eq 4 ] || usage "needs four arguments"
API="${1%/}"
SITE="${2%/}"
MCP="$3"
BUILD="$4"
for url in "$API" "$SITE" "$MCP"; do
  case "$url" in
    http://?* | https://?*) ;;
    *) usage "not an http(s) address: $url" ;;
  esac
done
[ -d "$BUILD" ] || usage "no build folder: $BUILD"
for page in index.html en/faq.html 404.html; do
  [ -f "$BUILD/$page" ] || usage "the build has no $page"
done

TOTAL="${CHECK_TOTAL_SECONDS:-120}"
REQUEST="${CHECK_REQUEST_SECONDS:-10}"
INTERVAL="${CHECK_INTERVAL_SECONDS:-5}"
ROUND_MIN="${CHECK_ROUND_MIN_SECONDS:-9}"
for n in "$TOTAL" "$REQUEST" "$INTERVAL" "$ROUND_MIN"; do
  case "$n" in
    '' | *[!0-9]* | 0) usage "a time limit must be a whole number of seconds above 0: $n" ;;
  esac
done

command -v python3 >/dev/null || usage "python3 is needed for the JSON check"
command -v curl >/dev/null || usage "curl is needed"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# The site's Basic credentials, when given: a curl config file only this user can read.
SITE_AUTH_CONFIG=""
if [ -n "${SITE_BASIC_AUTH:-}" ]; then
  case "$SITE_BASIC_AUTH" in
    *'"'* | *'\'* | *$'\n'*) usage "SITE_BASIC_AUTH must not contain a quote, a backslash or a newline" ;;
  esac
  SITE_AUTH_CONFIG="$WORK/site-auth"
  (umask 077 && printf 'user = "%s"\n' "$SITE_BASIC_AUTH" >"$SITE_AUTH_CONFIG")
fi
START=$SECONDS

# remaining: whole seconds of the total that are left.
remaining() { echo $((TOTAL - (SECONDS - START))); }

# fetch <requests still to make in this check, this one included> <url>: sets
# CODE and CTYPE, writes the body to $WORK/body. The time left before DEADLINE
# is worked out now, for this request, and shared with the ones still to come,
# so a check that makes two requests never uses more than its one allowance.
# A request that gets no answer, or has no time left to start, sets REASON and
# returns 1: a check that could not run is a failure, whatever an earlier round
# found.
fetch() {
  local out limit=$(((DEADLINE - SECONDS + $1 - 1) / $1))
  [ "$limit" -ge 1 ] || { REASON="no time left for this request"; return 1; }
  [ "$limit" -le "$REQUEST" ] || limit="$REQUEST"
  local auth=()
  case "$2" in "$SITE" | "$SITE"/*) [ -z "$SITE_AUTH_CONFIG" ] || auth=(--config "$SITE_AUTH_CONFIG") ;; esac
  out="$(curl --silent --show-error --max-time "$limit" --connect-timeout "$limit" --max-filesize 20000000 \
    ${auth[@]+"${auth[@]}"} --output "$WORK/body" --write-out '%{http_code} %{content_type}' "$2" 2>"$WORK/curl-error")" || {
    REASON="no answer ($(tr -d '\n' <"$WORK/curl-error" | cut -c1-120))"
    return 1
  }
  CODE="${out%% *}"
  CTYPE="${out#* }"
  [ "$CTYPE" != "$out" ] || CTYPE=""
}

# Each check sets REASON and returns 0 (pass) or 1 (fail).
check_api() {
  fetch 1 "$API/healthz" || return 1
  [ "$CODE" = 200 ] || { REASON="/healthz answered $CODE, want 200"; return 1; }
  if ! python3 -I -c 'import json,sys
d = json.load(sys.stdin)
sys.exit(0 if isinstance(d, dict) and d.get("status") == "ok" else 1)' <"$WORK/body" 2>/dev/null; then
    REASON='/healthz did not say {"status":"ok"}'
    return 1
  fi
  REASON="$API/healthz"
}

check_mcp() {
  fetch 1 "$MCP" || return 1
  [ "$CODE" = 401 ] || { REASON="answered $CODE, want 401"; return 1; }
  REASON="$MCP"
}

check_page() { # <requests left, this one included> <path> <file in the build>
  fetch "$1" "$SITE$2" || return 1
  [ "$CODE" = 200 ] || { REASON="$2 answered $CODE, want 200"; return 1; }
  case "$(printf '%s' "$CTYPE" | tr 'A-Z' 'a-z')" in
    text/html | text/html\;*) ;;
    *) REASON="$2 has content type '$CTYPE', want text/html"; return 1 ;;
  esac
  cmp -s "$WORK/body" "$BUILD/$3" || { REASON="$2 is not the page in the build ($3)"; return 1; }
}

# check_missing <requests left>: a page that does not exist answers 404 with the
# build's 404 page (CloudFront maps S3's 403 for a missing object to it).
check_missing() {
  fetch "$1" "$SITE/en/nope" || return 1
  [ "$CODE" = 404 ] || { REASON="/en/nope answered $CODE, want 404"; return 1; }
  cmp -s "$WORK/body" "$BUILD/404.html" || { REASON="/en/nope is not the 404 page in the build"; return 1; }
}

check_site() {
  check_page 4 / index.html || return 1
  check_page 3 /en/faq en/faq.html || return 1
  check_page 2 /en/faq/ en/faq.html || return 1
  check_missing 1 || return 1
  REASON="$SITE"
}

STATUS_api=FAIL REASON_api="not checked"
STATUS_mcp=FAIL REASON_mcp="not checked"
STATUS_site=FAIL REASON_site="not checked"

# set_failed <name> <reason>: the service failed this round.
set_failed() {
  printf -v "STATUS_$1" '%s' FAIL
  printf -v "REASON_$1" '%s' "$2"
}

# run_check <name>: one request-limited try; remembers the result.
run_check() {
  local name="$1" left="$2" rem limit
  rem="$(remaining)"
  # Keep a second back (the clock counts whole seconds) and share what is left
  # between the services still to be asked in this round. The check's requests
  # share that allowance: DEADLINE is when it ends.
  limit=$(((rem - 1) / left))
  [ "$limit" -ge 1 ] || limit=1
  DEADLINE=$((SECONDS + limit))
  REASON=""
  if "check_$name"; then
    printf -v "STATUS_$name" '%s' ok
  else
    printf -v "STATUS_$name" '%s' FAIL
  fi
  printf -v "REASON_$name" '%s' "$REASON"
}

echo "check-services.sh: checking api, mcp and site for up to $TOTAL seconds"
while :; do
  all_ok=1
  left=3
  for name in api mcp site; do
    # A service that gets no turn in this round, for lack of time, fails: it
    # keeps nothing from an earlier round. So does a check that started and
    # ran out of time (see fetch).
    if [ "$(remaining)" -ge 2 ]; then
      run_check "$name" "$left"
    else
      set_failed "$name" "no time left"
    fi
    left=$((left - 1))
    eval "[ \"\$STATUS_$name\" = ok ]" || all_ok=0
  done
  [ "$all_ok" -eq 0 ] || break
  # Another round starts only if, after the wait, it has ROUND_MIN seconds (see
  # the header). The wait never goes past what is left over.
  pause=$(($(remaining) - ROUND_MIN))
  [ "$pause" -ge 1 ] || break
  [ "$pause" -le "$INTERVAL" ] || pause="$INTERVAL"
  sleep "$pause"
done

failed=""
for name in api mcp site; do
  eval "status=\$STATUS_$name reason=\$REASON_$name"
  printf '%-4s %-4s %s\n' "$status" "$name" "$reason"
  [ "$status" = ok ] || failed="$failed $name"
done
if [ -n "$failed" ]; then
  echo "check-services.sh: deploy check failed:$failed" >&2
  exit 1
fi
echo "check-services.sh: all three services answered"
