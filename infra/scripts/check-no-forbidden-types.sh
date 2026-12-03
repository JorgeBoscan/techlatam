#!/usr/bin/env bash
# check-no-forbidden-types.sh — fails when the definition declares a
# resource type this mission's shape forbids (spec FR-019, C-004; the
# serverless/no-paid-always-on shape ARCHITECTURE §1 commits to), or
# suppresses a linter/scanner finding without the discipline NFR-002
# requires.
#
# Usage: infra/scripts/check-no-forbidden-types.sh [root]
#   root defaults to this repository's own infra/ directory. Pass a
#   different root to run the exact same rules against a fixture tree,
#   e.g.:
#     infra/scripts/check-no-forbidden-types.sh infra/scripts/testdata/forbidden-types
#
# The forbidden-type list (PRIVATE_NETWORK, NAT_GATEWAY, LOAD_BALANCER,
# RDS, ALWAYS_ON_COMPUTE below) comes from spec C-004 and
# ARCHITECTURE §1's serverless/no-paid-always-on shape. Adding a type to
# the ALLOWED side is an architecture decision for the maintainer, never
# a script edit — this script only ever grows the forbidden side, and
# only when C-004 itself changes.
#
# Rules match `resource "<type>"` DECLARATIONS, never prose: the same
# text in a `#` comment explaining why a type is absent must not fail
# this check (several merged modules do exactly that), so every rule
# below runs against comment-stripped content. T052's suppression rules
# are the one exception — a suppression directive only ever exists
# inside a comment, so those two rules alone read the raw file.
#
# What is scanned: *.tf under the root via `git ls-files` (tracked +
# untracked-but-not-ignored), excluding this repo's own two fixture
# directories by their EXPLICIT path — never by a bare "testdata"
# directory-name exclusion, which would also hide a real declaration
# under any future testdata/ sibling that is not one of these two
# fixtures (T049 step 3's requirement, after WP04's and WP07's reviewers
# both found an absence-check hole a bare-name exclusion would have
# reopened here).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

ROOT_ARG="${1:-infra}"
if [[ -d "$ROOT_ARG" ]]; then
  ABS_ROOT="$(cd "$ROOT_ARG" && pwd)"
elif [[ -d "$REPO_ROOT/$ROOT_ARG" ]]; then
  ABS_ROOT="$(cd "$REPO_ROOT/$ROOT_ARG" && pwd)"
else
  echo "check-no-forbidden-types.sh: no such directory: $ROOT_ARG" >&2
  exit 1
fi
case "$ABS_ROOT" in
  "$REPO_ROOT"/*) REL_ROOT="${ABS_ROOT#"$REPO_ROOT"/}" ;;
  "$REPO_ROOT") REL_ROOT="." ;;
  *)
    echo "check-no-forbidden-types.sh: root must be inside the repository: $ABS_ROOT" >&2
    exit 1
    ;;
esac

EXCLUDE_OWN_FIXTURES=1
case "$REL_ROOT" in
  */scripts/testdata/private-values*|scripts/testdata/private-values*) EXCLUDE_OWN_FIXTURES=0 ;;
  */scripts/testdata/forbidden-types*|scripts/testdata/forbidden-types*) EXCLUDE_OWN_FIXTURES=0 ;;
esac

FINDINGS=0
report() {
  FINDINGS=$((FINDINGS + 1))
  printf '[%s] %s:%s: %s\n' "$1" "$2" "$3" "$4"
}

# Comment-stripped view: blank any line whose first non-blank character
# is `#`, keeping line numbers so reported positions match the real
# file. Resource/attribute rules run against this; the suppression
# rules (T052) run against the raw file instead, further down.
no_comments() {
  awk '{ t = $0; sub(/^[[:space:]]*/, "", t); if (t ~ /^#/) { print ""; next } print }' "$1"
}

while IFS= read -r -d '' rel; do
  case "$rel" in
    *.tf) : ;;
    *) continue ;;
  esac
  case "$rel" in
    infra/scripts/check-no-private-values.sh|infra/scripts/check-no-forbidden-types.sh) continue ;;
  esac
  if [[ "$EXCLUDE_OWN_FIXTURES" -eq 1 ]]; then
    case "$rel" in
      */scripts/testdata/private-values/*|scripts/testdata/private-values/*) continue ;;
      */scripts/testdata/forbidden-types/*|scripts/testdata/forbidden-types/*) continue ;;
      # infra/modules/{cost,ingest}/testdata/absence_fixture/ — each
      # module's own documented, committed "deliberate-break" fixture
      # (cost/README.md's "deliberate-break experiment"; both modules'
      # own comment on this exact file names this grep and this work
      # package as the intended exclusion). Excluded by this EXPLICIT,
      # named substructure, never by a bare "testdata" directory-name
      # match — the risk T049 step 3 calls out is hiding an unrelated
      # future testdata/ sibling that is not one of these two
      # anticipated fixtures.
      */testdata/absence_fixture/*|testdata/absence_fixture/*) continue ;;
    esac
  fi

  file="$REPO_ROOT/$rel"
  [[ -f "$file" ]] || continue
  code="$(no_comments "$file")"

  # --- resource-type rules (declarations only) --------------------------
  # PRIVATE_NETWORK: "and friends" (T049 step 3) = any type beginning
  # with one of these prefixes.
  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "PRIVATE_NETWORK" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE 'resource[[:space:]]+"aws_(vpc|subnet|route_table|internet_gateway|security_group|network_acl|vpn_gateway|customer_gateway)[A-Za-z0-9_]*"' 2>/dev/null || true)

  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "NAT_GATEWAY" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE 'resource[[:space:]]+"aws_nat_gateway"' 2>/dev/null || true)

  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "LOAD_BALANCER" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE 'resource[[:space:]]+"aws_(lb|alb|elb)[A-Za-z0-9_]*"' 2>/dev/null || true)

  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "RDS" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE 'resource[[:space:]]+"aws_(db_instance|rds_cluster)[A-Za-z0-9_]*"' 2>/dev/null || true)

  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "ALWAYS_ON_COMPUTE" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE 'resource[[:space:]]+"aws_(instance|ecs_service|eks_cluster|autoscaling_group|apprunner_service)"' 2>/dev/null || true)

  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "FUNCTION_URL" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE 'resource[[:space:]]+"aws_lambda_function_url"' 2>/dev/null || true)

  # VPC_CONFIG: a `vpc_config` block/attribute, however a Lambda arrives
  # at a VPC without a VPC resource being declared in the same module
  # (T049 step 3).
  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "VPC_CONFIG" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE '^[[:space:]]*vpc_config[[:space:]]*(\{|=)' 2>/dev/null || true)

  # SNS_SUBSCRIBER (T049 step 3c, C-008): a subscription protocol that
  # is not "email" ...
  while IFS=: read -r lineno rawval; do
    [[ -z "$lineno" ]] && continue
    val="$(printf '%s' "$rawval" | tr '[:upper:]' '[:lower:]')"
    [[ "$val" == "email" ]] && continue
    report "SNS_SUBSCRIBER" "$rel" "$lineno" "protocol = \"$rawval\""
  done < <(printf '%s\n' "$code" | grep -noE '^[[:space:]]*protocol[[:space:]]*=[[:space:]]*"[A-Za-z0-9.-]+"' 2>/dev/null \
    | sed -E 's/^([0-9]+):.*"([A-Za-z0-9.-]+)"$/\1:\2/' || true)
  # ... or an endpoint written as a Lambda/SQS ARN (the colon-vs-underscore
  # gap WP07's deliberate-break experiment found: `aws_lambda` never
  # matches `arn:aws:lambda:...`).
  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    report "SNS_SUBSCRIBER" "$rel" "$lineno" "$match"
  done < <(printf '%s\n' "$code" | grep -noE '^[[:space:]]*endpoint[[:space:]]*=.*arn:aws:(lambda|sqs):' 2>/dev/null || true)

  # OUTPUT_LEAK (T049 step 3, C-006): only in outputs.tf, where WP02's
  # review found three shapes that pass Terraform's own sensitivity
  # guard silently — nonsensitive(...), insecure_value, and an endpoint's
  # .host/.host_pooler attribute, any of which can expose exactly the
  # kind of value C-006 forbids an output from ever carrying.
  if [[ "$(basename "$rel")" == "outputs.tf" ]]; then
    while IFS=: read -r lineno match; do
      [[ -z "$lineno" ]] && continue
      report "OUTPUT_LEAK" "$rel" "$lineno" "$match"
    done < <(printf '%s\n' "$code" | grep -noE '^[[:space:]]*value[[:space:]]*=.*(nonsensitive\(|insecure_value|\.host\b|\.host_pooler\b)' 2>/dev/null || true)
  fi

  # --- T052: suppression discipline (NFR-002) ----------------------------
  # Raw file, not comment-stripped: a suppression directive only exists
  # inside a comment, by construction.
  raw="$(cat "$file")"

  while IFS=: read -r lineno rest; do
    [[ -z "$lineno" ]] && continue
    reason="$(printf '%s' "$rest" | sed -E 's/^[^:]*checkov:skip=[A-Za-z0-9_]+:?//')"
    reason_trimmed="$(printf '%s' "$reason" | sed -E 's/^[[:space:]]*//; s/[[:space:]]*$//')"
    if [[ -z "$reason_trimmed" ]]; then
      report "SUPPRESSION_NO_REASON" "$rel" "$lineno" "checkov:skip with no reason"
      continue
    fi
    if ! printf '%s' "$reason" | grep -qE '[0-9]{4}-[0-9]{2}-[0-9]{2}'; then
      report "SUPPRESSION_NO_EXPIRY" "$rel" "$lineno" "checkov:skip (security finding) with no expiry date"
    fi
  done < <(printf '%s\n' "$raw" | grep -noE '#.*checkov:skip=[A-Za-z0-9_]+:.*$' 2>/dev/null || true)

  while IFS=: read -r lineno rest; do
    [[ -z "$lineno" ]] && continue
    # Project convention (infra/modules/data/variables.tf): the reason
    # follows a SECOND `#` after the rule name — tflint itself parses
    # no reason field, so this script enforces the convention, not the
    # tool. $rest already starts at the line's own leading `#`, so a
    # bare "no reason" line still contains exactly one `#` (that leading
    # one) — counting hashes, not grepping for the presence of any `#`,
    # is what tells the two cases apart.
    hashes="${rest//[^#]/}"
    if [[ "${#hashes}" -lt 2 ]]; then
      report "SUPPRESSION_NO_REASON" "$rel" "$lineno" "tflint-ignore with no reason"
    fi
  done < <(printf '%s\n' "$raw" | grep -noE '#[[:space:]]*tflint-ignore:.*$' 2>/dev/null || true)

  while IFS=: read -r lineno rest; do
    [[ -z "$lineno" ]] && continue
    reason="$(printf '%s' "$rest" | sed -E 's/^[^:]*tfsec:ignore:?//')"
    if [[ -z "$(printf '%s' "$reason" | tr -d '[:space:]')" ]]; then
      report "SUPPRESSION_NO_REASON" "$rel" "$lineno" "tfsec:ignore with no reason"
      continue
    fi
    if ! printf '%s' "$reason" | grep -qE '[0-9]{4}-[0-9]{2}-[0-9]{2}'; then
      report "SUPPRESSION_NO_EXPIRY" "$rel" "$lineno" "tfsec:ignore (security finding) with no expiry date"
    fi
  done < <(printf '%s\n' "$raw" | grep -noE '#.*tfsec:ignore.*$' 2>/dev/null || true)

done < <(git -C "$REPO_ROOT" ls-files --cached --others --exclude-standard -z -- "$REL_ROOT")

if [[ "$FINDINGS" -gt 0 ]]; then
  echo
  echo "check-no-forbidden-types: $FINDINGS finding(s) under $ABS_ROOT" >&2
  exit 1
fi

echo "check-no-forbidden-types: clean (0 findings) under $ABS_ROOT"
