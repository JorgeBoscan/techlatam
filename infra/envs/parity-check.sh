#!/usr/bin/env bash
# parity-check.sh — structural-parity check between the two environment
# roots (kitty-specs WP09 T041; FR-001: "two environments, one shape").
#
# Interface WP11 (T050) wires this into CI by — do not change without
# updating that caller too:
#   infra/envs/parity-check.sh [dev-root] [prod-root]
#     dev-root  defaults to the directory this script lives in, "dev"
#     prod-root defaults to the directory this script lives in, "prod"
#   Exit 0: no unexplained structural or value drift.
#   Exit 1: drift found; one or more "FAIL" lines on stderr/stdout name
#     exactly what differs.
#   Every line is prefixed PASS, FAIL or EXPECTED (an allowlisted,
#   intended value difference — never silent).
#
# What this checks, in order (WP09's brief, T041 steps 1-4):
#   1. module calls: same set, same order, in both roots            -> FAIL if not
#   2. each module call: same set of argument NAMES in both roots   -> FAIL if not
#   3. variable NAMES declared in variables.tf/variables_limits.tf   -> FAIL if not
#      the same in both roots, except the one named, documented
#      exception (the hosted-zone ownership asymmetry)
#   4. output NAMES declared in outputs.tf                           -> FAIL if not
#      the same in both roots, except the same named exception
#   5. argument VALUES inside module calls: every one that differs
#      between roots must be named on the short allowlist below      -> FAIL if not
#   6. a short list of values that MUST differ between the two roots
#      (data-model.md's Environment table) actually does differ      -> FAIL if not
#      (this is what catches "retention copied from dev" — a value
#      that should differ but was left identical by mistake)
#
# What this does NOT check: that either root is otherwise correct
# Terraform (that is terraform validate's job, run separately — see
# infra/scripts/offline-checks.sh and this work package's own Test
# Strategy).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEV_ROOT="$(cd "${1:-$SCRIPT_DIR/dev}" && pwd)"
PROD_ROOT="$(cd "${2:-$SCRIPT_DIR/prod}" && pwd)"

FAILED=0
fail() {
  echo "FAIL: $1"
  FAILED=1
}
pass() {
  echo "PASS: $1"
}
expected() {
  echo "EXPECTED: $1"
}

tf_files() {
  # *.tf in the root, excluding .terraform/, sorted by filename so both
  # roots concatenate in the same order regardless of which files exist
  # (modules.tf before modules_site.tf; zone.tf only exists in prod and
  # sorts last, after versions.tf, never interleaved with the seven
  # module calls).
  find "$1" -maxdepth 1 -name '*.tf' -print | sort
}

# --- 1 & 2: module calls — names, order, argument names --------------------

module_names() {
  # shellcheck disable=SC2046 # tf_files already quotes/sorts its own output
  grep -h -oE '^module "[^"]+"' $(tf_files "$1") | sed -E 's/^module "([^"]+)"$/\1/'
}

module_args() {
  # Argument names (LHS of "key = value") inside module "$2"'s block in
  # root "$1", via awk's own brace counter — a module block never nests
  # another module block, so counting braces from the matching
  # `module "$2" {` line to its closing `}` is exact, no HCL parser
  # needed.
  # shellcheck disable=SC2046
  awk -v target="module \"$2\" {" '
    $0 == target { depth = 1; next }
    depth > 0 {
      depth += gsub(/{/, "{") - gsub(/}/, "}")
      if (depth <= 0) { exit }
      if (match($0, /^[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]*=/)) {
        line = $0
        sub(/^[[:space:]]+/, "", line)
        sub(/[[:space:]]*=.*/, "", line)
        print line
      }
    }
  ' $(tf_files "$1")
}

module_arg_lines() {
  # Full "key = value" lines (not just the key) inside module "$2"'s
  # block in root "$1", whitespace around "=" normalized to one space
  # so terraform fmt's alignment padding (which differs between the two
  # roots whenever a comment breaks up a block differently) never shows
  # up as a false value difference.
  # shellcheck disable=SC2046
  awk -v target="module \"$2\" {" '
    $0 == target { depth = 1; next }
    depth > 0 {
      depth += gsub(/{/, "{") - gsub(/}/, "}")
      if (depth <= 0) { exit }
      if (match($0, /^[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]*=/)) {
        line = $0
        sub(/^[[:space:]]+/, "", line)
        print line
      }
    }
  ' $(tf_files "$1") | sed -E 's/[[:space:]]+=[[:space:]]+/ = /'
}

DEV_MODULES="$(module_names "$DEV_ROOT")"
PROD_MODULES="$(module_names "$PROD_ROOT")"

if [[ "$DEV_MODULES" == "$PROD_MODULES" ]]; then
  pass "module calls: same set, same order ($(echo "$DEV_MODULES" | wc -l | tr -d ' ') modules)"
else
  fail "module calls differ (order or membership) between dev and prod:
--- dev ---
$DEV_MODULES
--- prod ---
$PROD_MODULES"
fi

while IFS= read -r m; do
  [[ -z "$m" ]] && continue
  if ! grep -qxF "$m" <<<"$PROD_MODULES"; then
    continue # already reported above as a module-set mismatch
  fi
  d_args="$(module_args "$DEV_ROOT" "$m" | sort -u)"
  p_args="$(module_args "$PROD_ROOT" "$m" | sort -u)"
  if [[ "$d_args" == "$p_args" ]]; then
    pass "module \"$m\": same argument names in both roots"
  else
    fail "module \"$m\": argument names differ between dev and prod:
--- dev only ---
$(comm -23 <(echo "$d_args") <(echo "$p_args"))
--- prod only ---
$(comm -13 <(echo "$d_args") <(echo "$p_args"))"
  fi
done <<<"$DEV_MODULES"

# --- 3: variable names -------------------------------------------------------
# One named, documented exception (T041 step 4): hosted_zone_id exists
# only in dev's variables.tf, because prod creates the zone (zone.tf)
# instead of reading its id. Not drift — the hosted-zone ownership
# asymmetry itself (data-model.md's Environment table).
VARIABLE_EXCEPTIONS_DEV_ONLY=("hosted_zone_id")

dev_vars="$(grep -h -oE '^variable "[^"]+"' $(tf_files "$DEV_ROOT") | sed -E 's/^variable "([^"]+)"$/\1/' | sort -u)"
prod_vars="$(grep -h -oE '^variable "[^"]+"' $(tf_files "$PROD_ROOT") | sed -E 's/^variable "([^"]+)"$/\1/' | sort -u)"

dev_only_vars="$(comm -23 <(echo "$dev_vars") <(echo "$prod_vars"))"
prod_only_vars="$(comm -13 <(echo "$dev_vars") <(echo "$prod_vars"))"

unexplained_dev_only_vars="$dev_only_vars"
for e in "${VARIABLE_EXCEPTIONS_DEV_ONLY[@]}"; do
  unexplained_dev_only_vars="$(comm -23 <(echo "$unexplained_dev_only_vars") <(echo "$e"))"
done

if [[ -z "$unexplained_dev_only_vars" && -z "$prod_only_vars" ]]; then
  pass "variable names: identical, except the allowlisted hosted-zone exception (dev-only: ${VARIABLE_EXCEPTIONS_DEV_ONLY[*]})"
else
  [[ -n "$unexplained_dev_only_vars" ]] && fail "variable(s) declared in dev only, not allowlisted: $unexplained_dev_only_vars"
  [[ -n "$prod_only_vars" ]] && fail "variable(s) declared in prod only, not allowlisted: $prod_only_vars"
fi

# --- 4: output names ---------------------------------------------------------
# Same named exception, the other half of it: hosted_zone_id and
# hosted_zone_name_servers exist only in prod's outputs.tf — the zone's
# own id (dev reads it) and nameservers (the maintainer's registrar
# step), neither of which has anything to output in dev.
OUTPUT_EXCEPTIONS_PROD_ONLY=("hosted_zone_id" "hosted_zone_name_servers")

# The dev gate's credential (v0-39): only dev generates and gates with it,
# prod's site has no gate, so there is nothing to output there. The password
# output is sensitive (both live in envs/dev/dev_gate.tf); neither output is ever echoed here.
OUTPUT_EXCEPTIONS_DEV_ONLY=("site_basic_auth_username" "site_basic_auth_password")

dev_outs="$(grep -h -oE '^output "[^"]+"' $(tf_files "$DEV_ROOT") | sed -E 's/^output "([^"]+)"$/\1/' | sort -u)"
prod_outs="$(grep -h -oE '^output "[^"]+"' $(tf_files "$PROD_ROOT") | sed -E 's/^output "([^"]+)"$/\1/' | sort -u)"

dev_only_outs="$(comm -23 <(echo "$dev_outs") <(echo "$prod_outs"))"
for e in "${OUTPUT_EXCEPTIONS_DEV_ONLY[@]}"; do
  dev_only_outs="$(comm -23 <(echo "$dev_only_outs") <(echo "$e"))"
done
prod_only_outs="$(comm -13 <(echo "$dev_outs") <(echo "$prod_outs"))"

unexplained_prod_only_outs="$prod_only_outs"
for e in "${OUTPUT_EXCEPTIONS_PROD_ONLY[@]}"; do
  unexplained_prod_only_outs="$(comm -23 <(echo "$unexplained_prod_only_outs") <(echo "$e"))"
done

if [[ -z "$dev_only_outs" && -z "$unexplained_prod_only_outs" ]]; then
  pass "output names: identical, except the allowlisted exceptions (prod-only: ${OUTPUT_EXCEPTIONS_PROD_ONLY[*]}; dev-only: ${OUTPUT_EXCEPTIONS_DEV_ONLY[*]})"
else
  [[ -n "$dev_only_outs" ]] && fail "output(s) declared in dev only, not allowlisted: $dev_only_outs"
  [[ -n "$unexplained_prod_only_outs" ]] && fail "output(s) declared in prod only, not allowlisted: $unexplained_prod_only_outs"
fi

# --- 5: argument VALUES inside module calls ---------------------------------
# Every "key = value" line inside each module's own block (not the rest
# of either file — comment wording legitimately differs between the two
# roots' explanations, and neither root's variables.tf/outputs.tf text
# is a "module argument value" this check cares about). Normalized so
# the literal words this mission's naming convention always varies by
# environment (dev/prod, tl-dev/tl-prod) never produce noise, then
# diffed per module; every remaining line pair is either on the
# allowlist below (an EXPECTED difference, named) or a FAIL.
normalize_env_tokens() {
  sed -E 's/\btl-dev\b/tl-ENV/g; s/\btl-prod\b/tl-ENV/g; s/\bdev\b/ENV/g; s/\bprod\b/ENV/g'
}

# Each entry: an extended regex matched against a line that appears in
# ONE root's normalized argument-line set but not the other's. One
# comment per entry (T041 step 3), naming which objective-list item it
# is (WP09 brief's Objectives #2) or which of the two named asymmetries.
VALUE_ALLOWLIST=(
  # Zone-ownership asymmetry: dev reads a variable, prod reads the
  # bare zone resource it creates (zone.tf).
  '^hosted_zone_id[[:space:]]*='
  # OIDC-provider asymmetry: dev looks the provider up, prod creates it.
  '^create_oidc_provider[[:space:]]*='
  # Deploy subject condition: dev's ref-based shape vs prod's
  # protected-environment shape (mutually exclusive by design).
  '^deploy_ref[[:space:]]*='
  '^github_environment[[:space:]]*='
  '^allowed_tag_ref_pattern[[:space:]]*='
  # Hostname-driven: prod's custom Cognito domain vs dev's explicit null
  # (constraint 5's null/"" mismatch; research R5).
  '^custom_domain_name[[:space:]]*='
  '^auth_domain_name[[:space:]]*='
  '^auth_target_domain_name[[:space:]]*='
  '^auth_target_hosted_zone_id[[:space:]]*='
  '^auth_certificate_validation_records[[:space:]]*='
  # Dev gate (v0-39): dev passes the generated credential, prod passes
  # null (no gate on prod's site, so prod's plan does not change).
  '^basic_auth[[:space:]]*='
)

any_value_diff=0
any_unexplained_value_diff=0
while IFS= read -r m; do
  [[ -z "$m" ]] && continue
  grep -qxF "$m" <<<"$PROD_MODULES" || continue # already reported in step 1/2

  d_lines="$(module_arg_lines "$DEV_ROOT" "$m" | normalize_env_tokens)"
  p_lines="$(module_arg_lines "$PROD_ROOT" "$m" | normalize_env_tokens)"

  value_diff="$(diff <(echo "$d_lines") <(echo "$p_lines") || true)"
  [[ -z "$value_diff" ]] && continue
  any_value_diff=1

  unexplained=""
  while IFS= read -r diff_line; do
    [[ "$diff_line" =~ ^[\<\>] ]] || continue
    content="${diff_line:2}"
    matched=0
    for pattern in "${VALUE_ALLOWLIST[@]}"; do
      if echo "$content" | grep -qE "$pattern"; then
        matched=1
        break
      fi
    done
    if [[ "$matched" -eq 1 ]]; then
      expected "module \"$m\" argument value: $content"
    else
      unexplained+="$diff_line"$'\n'
    fi
  done <<<"$value_diff"

  if [[ -n "$unexplained" ]]; then
    any_unexplained_value_diff=1
    fail "module \"$m\": unexplained argument value difference(s) (not on the allowlist):
$unexplained"
  fi
done <<<"$DEV_MODULES"

if [[ "$any_value_diff" -eq 0 ]]; then
  pass "module argument values: identical in both roots (no difference at all)"
elif [[ "$any_unexplained_value_diff" -eq 0 ]]; then
  pass "module argument values: every difference is on the allowlist"
fi

# --- 6: values that MUST differ (catches "copied from dev" mistakes) -------
# data-model.md's Environment table, point 2 of the Objectives section:
# name prefix, hostname, throttling/concurrency, log retention, the
# database branch. Compares each root's DEFAULT for the named variable
# (variables.tf / variables_limits.tf) and fails if they are equal.
var_default() {
  (grep -h -A4 "^variable \"$2\" {" $(tf_files "$1") 2>/dev/null || true) | (grep -oE 'default[[:space:]]*=[[:space:]]*.*' || true) | head -1
}

# public_hostname is deliberately NOT on this list: it has no default
# (required, supplied via tfvars — T040), so there is nothing in either
# root's own .tf files for this script to compare; a tfvars-level check
# is outside what a structural-parity check over committed files can do.
MUST_DIFFER=(
  environment
  log_retention_in_days
  # throttling_rate_limit and throttling_burst_limit are off this list: v0-33, DECISIONS 2026-12-09:
  # dev throttle equals prod on purpose.
  # mcp_reserved_concurrent_executions is off this list too: v1-04, DECISIONS 2026-12-11: mcp equal in dev and prod
  # on purpose.
  api_reserved_concurrent_executions
  neon_branch_name
  ingest_schedule_expression
)

for v in "${MUST_DIFFER[@]}"; do
  d="$(var_default "$DEV_ROOT" "$v")"
  p="$(var_default "$PROD_ROOT" "$v")"
  if [[ "$d" == "$p" ]]; then
    fail "variable \"$v\" has the SAME default in both roots ($d) — data-model.md's Environment table says this must differ by environment; looks like a value copied from one root to the other"
  else
    pass "variable \"$v\" differs by environment (dev: $d / prod: $p)"
  fi
done

echo
if [[ "$FAILED" -eq 0 ]]; then
  echo "parity-check: PASS — dev and prod are structurally identical; every value difference is accounted for."
  exit 0
else
  echo "parity-check: FAIL — see FAIL lines above."
  exit 1
fi
