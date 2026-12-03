#!/usr/bin/env bash
# check-no-private-values.sh — fails when a value that does not belong in a
# public folder shows up under infra/ (spec FR-018, C-005; infra/AGENTS.md's
# "Nothing private in this folder").
#
# Usage: infra/scripts/check-no-private-values.sh [root]
#   root defaults to this repository's own infra/ directory. Pass a
#   different root to run the exact same rules against a fixture tree
#   instead, e.g.:
#     infra/scripts/check-no-private-values.sh infra/scripts/testdata/private-values
#
# Five named rules, each reported separately so a reader sees *which*
# shape matched, not just that something did:
#   ACCOUNT_ID    a bare 12-digit AWS account id
#   DOMAIN        a domain-shaped token outside the allowed/AWS-owned set
#   EMAIL         an email address outside the allowed domain set
#   NEON_ID       a Neon-shaped project/branch/endpoint id (word-word-hex8)
#   CONN_STRING   a Postgres connection string (highest severity)
#
# What is scanned and what is not (read this before "fixing" a false
# positive by loosening a pattern instead):
#   - *.tf, *.tfvars, *.hcl, *.md, *.sh, *.yml under the root (T048 step 3),
#     via `git ls-files` (tracked + untracked-but-not-gitignored) rather
#     than a bare recursive walk, so a build artifact under .terraform/
#     can never produce a false positive or a false sense of coverage.
#   - Comment-blanking (and, in *.md, backtick code-span blanking) is
#     lifted entirely for CONN_STRING, ACCOUNT_ID and NEON_ID: all three
#     scan the file's RAW content, never the awk/sed-blanked view DOMAIN
#     and EMAIL use below. A credentialed connection string or account id
#     pasted into a `#` comment is exactly the leak FR-018 exists to
#     catch, not the domain/account-id illustrative-example noise the
#     blanking exists for (review cycle 1 finding; a raw-content scan was
#     checked by hand to add no real-tree false positive for any of the
#     three).
#   - The *.tftest.hcl exclusion is lifted for CONN_STRING and ACCOUNT_ID
#     (also checked by hand against the real tree: zero false
#     positives — any real account id inside a .tftest.hcl is already
#     either the one documented allowlist entry or the repeated-digit
#     fake shape, and no real tree .tftest.hcl contains a connection
#     string) but is KEPT for NEON_ID: every merged module's own
#     `terraform test` mocks realistic-looking Neon ids
#     (modules/data/data.tftest.hcl's shiny-cell-00000001 and siblings)
#     that do not end in a repeated character, so is_allowed_neon_id's
#     allowlist does not cover them, and lifting the exclusion here would
#     fail the real tree (Objectives criterion 4). NEON_ID still gets the
#     comment-blanking lift above — only the *.tftest.hcl skip stays.
#     DOMAIN and EMAIL keep both the *.tftest.hcl skip and the
#     comment-blanking, exactly as before: those are Terraform's own
#     test-fixture files (`run`/`variables`/`assert` blocks), realistic
#     by design (ARN account ids, the project's own hostname shape), and
#     every such value already lives nowhere a plan or apply can read it.
#     Treating them as production config would make DOMAIN/EMAIL fail on
#     every module's own merged test suite, which is not the leak FR-018
#     cares about. (The repeated-digit account ids and the literal
#     project hostname embedded in modules/*/*.tftest.hcl are exactly
#     that; see scripts/testdata/private-values/ for the shapes this
#     check DOES reject.)
#   - `#`-comments, and the `description`/`error_message` attribute of a
#     variable/output/validation block (single-line or heredoc), are
#     blanked before matching — for DOMAIN and EMAIL only, in
#     .tf/.tfvars/.hcl/.sh/.yml files. Those are documentation, never a
#     value Terraform sends anywhere, and this codebase's own convention
#     is to use the real, already-public project domain (README.md,
#     docs/PRD.md) as an illustrative "e.g." inside exactly these fields,
#     every one of them captioned "(C-005)". The same distinction
#     check-no-forbidden-types.sh draws between a resource declaration
#     and a comment about one.
#   - In *.md files, inline `` `code spans` `` are blanked for the DOMAIN/
#     EMAIL rules for the same reason — this repository's module READMEs
#     reference the project's own hostname inside backticks as an
#     example, never as a configured value. Prose outside backticks is
#     still fully scanned by every rule: a real account id or connection
#     string pasted into a README by mistake is exactly the kind of leak
#     this check exists to catch.
#   - scripts/testdata/private-values/ and scripts/testdata/forbidden-types/
#     are excluded by their explicit path when the root is the real infra/
#     tree (never by a bare "testdata" directory-name match), so they
#     never make the real suite fail; pointing this script AT one of them
#     (as the Test Strategy does) scans it in full.
#
# Residual false-positive/false-negative risk (T048's edge cases; recorded
# here rather than guessed away): a legitimate 12-digit number that is not
# an account id (a port range, an unlucky hash fragment) would still be
# flagged — tightened here only as far as real values in this tree need
# (word boundaries, so a hex hash's embedded digits never match; see
# ACCOUNT_ID below). A domain using a TLD outside DOMAIN_TLD's curated list
# would NOT be caught; the list is deliberately small (the shapes this
# project's own values and AWS's service domains actually use), not
# exhaustive, and widening it is a one-line change here, not a redesign.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

ROOT_ARG="${1:-infra}"
if [[ ! -d "$REPO_ROOT/$ROOT_ARG" && ! -d "$ROOT_ARG" ]]; then
  echo "check-no-private-values.sh: no such directory: $ROOT_ARG" >&2
  exit 1
fi
if [[ -d "$ROOT_ARG" ]]; then
  ABS_ROOT="$(cd "$ROOT_ARG" && pwd)"
else
  ABS_ROOT="$(cd "$REPO_ROOT/$ROOT_ARG" && pwd)"
fi
case "$ABS_ROOT" in
  "$REPO_ROOT"/*) REL_ROOT="${ABS_ROOT#"$REPO_ROOT"/}" ;;
  "$REPO_ROOT") REL_ROOT="." ;;
  *)
    echo "check-no-private-values.sh: root must be inside the repository: $ABS_ROOT" >&2
    exit 1
    ;;
esac

# Only exclude our own fixture directories when scanning the real tree.
# Pointing this script directly at one of them (Test Strategy) must scan
# it in full, not exclude itself.
EXCLUDE_OWN_FIXTURES=1
case "$REL_ROOT" in
  */scripts/testdata/private-values*|scripts/testdata/private-values*) EXCLUDE_OWN_FIXTURES=0 ;;
  */scripts/testdata/forbidden-types*|scripts/testdata/forbidden-types*) EXCLUDE_OWN_FIXTURES=0 ;;
esac

FINDINGS=0

report() {
  # rule, file, line, matched text
  FINDINGS=$((FINDINGS + 1))
  printf '%s [%s] %s:%s: %s\n' "${4:-}" "$1" "$2" "$3" "${5:-}"
}

# --- allowlists, one line each, with a reason (T048 step 5) ---------------
# Any domain ending in one of these, or exactly one of these, is a
# documented, AWS-owned or RFC-reserved allowance — never a weakened
# pattern on the rule itself.
is_allowed_domain() {
  local d
  d="$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')"
  case "$d" in
    example.com) return 0 ;;   # spec's documented allowed fake domain
    example.org) return 0 ;;   # spec's documented allowed fake domain
    *.invalid) return 0 ;;     # RFC 2606 reserved-invalid TLD, spec's "*.invalid"
    # AWS's own service/ARN/principal domains (bare or any subdomain) —
    # fixed, publicly documented, never customer-controlled.
    amazonaws.com | *.amazonaws.com) return 0 ;;
    amazoncognito.com | *.amazoncognito.com) return 0 ;; # Cognito's default hosted-domain suffix
    cloudfront.net | *.cloudfront.net) return 0 ;;       # CloudFront's default distribution domain
    # GitHub's own domains, structurally required and never per-environment:
    # infra/.tflint.hcl's plugin `source` and deploy-identity's GitHub
    # Actions OIDC issuer (token.actions.githubusercontent.com) are the
    # same fixed, publicly documented endpoints for every GitHub repo
    # using OIDC federation with AWS — not a private value.
    github.com | *.github.com) return 0 ;;
    githubusercontent.com | *.githubusercontent.com) return 0 ;;
    # Terraform's own provider registry hostname, present in every
    # .terraform.lock.hcl by construction (not an identifier this project
    # controls).
    registry.terraform.io) return 0 ;;
    # Google's public sign-in endpoints, the same for every Cognito pool
    # (infra/modules/auth/idp.tf). Exact hosts only, never *.google.com.
    accounts.google.com | people.googleapis.com | www.googleapis.com) return 0 ;;
    *) return 1 ;;
  esac
}

# The one real-but-not-ours account id this project's config legitimately
# references: AWS's own publisher account for the Lambda Web Adapter
# layer (research R4), named in infra/modules/api's ARN. Not a weakened
# pattern — one commented allowlist entry for one documented external
# account.
ADAPTER_LAYER_ACCOUNT_ID="753240598075"

# True if every character in $1 is the same (not via a regex
# backreference: this platform's bash/libc regex engine mishandles
# `^(.)\1*$` for some repeated characters — confirmed by hand, "00" and
# "000000000000" false-NOMATCH while "11" and "111111111111" correctly
# match the exact same pattern — so this is plain substring removal,
# which has no such platform quirk).
is_repeated_char() {
  local s="$1" first stripped
  first="${s:0:1}"
  stripped="${s//$first/}"
  [[ -z "$stripped" ]]
}

is_allowed_account_id() {
  local id="$1"
  [[ "$id" == "$ADAPTER_LAYER_ACCOUNT_ID" ]] && return 0
  # Obviously-fake placeholder shape: all twelve digits the same
  # (000000000000, 111111111111, ...). AWS assigns account ids at random,
  # so a real one is never a single repeated digit; this project's own
  # module tests use exactly this convention for fake ARNs.
  is_repeated_char "$id" && return 0
  return 1
}

is_allowed_neon_id() {
  # example-project-00000000 / example-branch-00000000 /
  # example-endpoint-00000000 (infra/example.tfvars): the documented fake
  # shape always ends in a single repeated character, same convention as
  # the account-id allowance above.
  local suffix="${1##*-}"
  is_repeated_char "$suffix" && return 0
  return 1
}

# --- per-file preprocessing: blank out documentation, keep line numbers ---
scannable() {
  local file="$1"
  case "$file" in
    *.md)
      # Inline `code spans` are this repo's convention for "illustrative
      # example", exactly like a comment elsewhere.
      sed -E 's/`[^`]*`//g' "$file"
      ;;
    *)
      awk '
        BEGIN { skip = 0; term = "" }
        skip {
          t = $0
          sub(/^[[:space:]]*/, "", t)
          sub(/[[:space:]]*$/, "", t)
          if (t == term) { skip = 0 }
          print ""
          next
        }
        /^[[:space:]]*#/ { print ""; next }
        /^[[:space:]]*(description|error_message)[[:space:]]*=[[:space:]]*<<-?[A-Za-z_]+[[:space:]]*$/ {
          line = $0
          sub(/^.*<<-?/, "", line)
          gsub(/[[:space:]]/, "", line)
          term = line
          skip = 1
          print ""
          next
        }
        /^[[:space:]]*(description|error_message)[[:space:]]*=/ { print ""; next }
        { print }
      ' "$file"
      ;;
  esac
}

# --- enumerate files: tracked + untracked-but-not-ignored, under ROOT -----
while IFS= read -r -d '' rel; do
  case "$rel" in
    *.tf|*.tfvars|*.hcl|*.md|*.sh|*.yml) : ;;
    *) continue ;;
  esac
  # *.tftest.hcl is excluded from DOMAIN/EMAIL only (see header), never
  # from the whole file — CONN_STRING/ACCOUNT_ID/NEON_ID still scan it.
  IS_TFTEST_HCL=0
  case "$rel" in
    *.tftest.hcl) IS_TFTEST_HCL=1 ;;
  esac
  case "$rel" in
    infra/scripts/check-no-private-values.sh|infra/scripts/check-no-forbidden-types.sh)
      # These two scripts' own source necessarily contains the shapes
      # they detect, as literal allowlist/pattern text (e.g. the
      # `amazonaws.com` case arm above) — never a deployed value. They
      # are tooling (infra/scripts/), not an infrastructure definition
      # (FR-018's "the infrastructure folder"), and real .tf/.tfvars/
      # .hcl/.md files are still fully scanned.
      continue
      ;;
  esac
  if [[ "$EXCLUDE_OWN_FIXTURES" -eq 1 ]]; then
    case "$rel" in
      */scripts/testdata/private-values/*|scripts/testdata/private-values/*) continue ;;
      */scripts/testdata/forbidden-types/*|scripts/testdata/forbidden-types/*) continue ;;
    esac
  fi

  file="$REPO_ROOT/$rel"
  [[ -f "$file" ]] || continue

  # --- BACKEND_HCL_TRACKED ------------------------------------------
  # infra/envs/*/versions.tf keeps the state bucket/key as partial
  # backend config, supplied at `terraform init` time; a local
  # backend.hcl holding the REAL bucket name is how the runbook (WP12)
  # tells the maintainer to supply it. .gitignore excludes it from a
  # future `git add`, but this is the check that actually fails a build
  # if one is committed anyway (e.g. `git add -f`) — a day-6 "runbook
  # says don't" is not a gate. Matched on the enumeration above, not a
  # separate `git ls-files` call, so it is caught whether this file is
  # already tracked or merely present-and-unignored right now.
  if [[ "$(basename "$rel")" == "backend.hcl" ]]; then
    report "BACKEND_HCL_TRACKED" "$rel" "-" "FAIL" "a real backend.hcl must never be committed"
  fi

  # Raw content: what CONN_STRING/ACCOUNT_ID/NEON_ID scan — never
  # blanked, never skipped for *.tftest.hcl (see header; review cycle 1
  # finding).
  raw_content="$(cat "$file")"

  # --- CONN_STRING (highest severity) --------------------------------
  while IFS=: read -r lineno rest; do
    [[ -z "$lineno" ]] && continue
    report "CONN_STRING" "$rel" "$lineno" "CRITICAL" "$(printf '%s' "$rest" | head -c 200)"
  done < <(printf '%s\n' "$raw_content" | grep -noE 'postgres(ql)?://[^[:space:]"'"'"'\`]*' 2>/dev/null || true)

  # --- ACCOUNT_ID -----------------------------------------------------
  while IFS=: read -r lineno match; do
    [[ -z "$lineno" ]] && continue
    is_allowed_account_id "$match" && continue
    report "ACCOUNT_ID" "$rel" "$lineno" "FAIL" "$match"
  done < <(printf '%s\n' "$raw_content" | grep -noE '\b[0-9]{12}\b' 2>/dev/null || true)

  # --- NEON_ID (Neon's project/branch/endpoint id shape) -------------
  # Comment-blanking is lifted (scans raw_content, not the awk-blanked
  # $content, unlike DOMAIN/EMAIL below) — a Neon id pasted into a `#`
  # comment is exactly the credential-shaped leak this rule exists to
  # catch, and no such comment exists in the real tree (checked by
  # hand). The *.tftest.hcl exclusion, however, stays for NEON_ID only:
  # unlike CONN_STRING and ACCOUNT_ID (verified zero real-tree false
  # positives with the exclusion fully lifted), every merged module's
  # own `terraform test` mocks realistic-looking Neon ids
  # (modules/data/data.tftest.hcl's shiny-cell-00000001 and friends) that
  # do NOT end in a repeated character, so is_allowed_neon_id's allowlist
  # does not cover them — lifting the .tftest.hcl skip here would fail
  # the real tree, which Objectives criterion 4 forbids.
  if [[ "$IS_TFTEST_HCL" -eq 0 ]]; then
    while IFS=: read -r lineno match; do
      [[ -z "$lineno" ]] && continue
      is_allowed_neon_id "$match" && continue
      report "NEON_ID" "$rel" "$lineno" "FAIL" "$match"
    done < <(printf '%s\n' "$raw_content" | grep -noE '\b[a-z]+-[a-z]+-[0-9a-f]{8}\b' 2>/dev/null || true)
  fi

  # DOMAIN and EMAIL keep the comment/description/backtick blanking and
  # the *.tftest.hcl exclusion (see header: documented noise only).
  if [[ "$IS_TFTEST_HCL" -eq 0 ]]; then
    content="$(scannable "$file")"

    # --- DOMAIN -------------------------------------------------------
    # Label chars + dot, repeated, ending in a TLD from the curated list
    # (see header's residual-risk note).
    while IFS=: read -r lineno match; do
      [[ -z "$lineno" ]] && continue
      is_allowed_domain "$match" && continue
      report "DOMAIN" "$rel" "$lineno" "FAIL" "$match"
    done < <(printf '%s\n' "$content" | grep -noiE '\b[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.(com|org|net|dev|io|co|app|info|biz|me|gov|edu|invalid|us)\b' 2>/dev/null || true)

    # --- EMAIL ----------------------------------------------------------
    while IFS=: read -r lineno match; do
      [[ -z "$lineno" ]] && continue
      domain_part="${match#*@}"
      is_allowed_domain "$domain_part" && continue
      report "EMAIL" "$rel" "$lineno" "FAIL" "$match"
    done < <(printf '%s\n' "$content" | grep -noE '\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b' 2>/dev/null || true)
  fi

done < <(git -C "$REPO_ROOT" ls-files --cached --others --exclude-standard -z -- "$REL_ROOT")

if [[ "$FINDINGS" -gt 0 ]]; then
  echo
  echo "check-no-private-values: $FINDINGS finding(s) under $ABS_ROOT" >&2
  exit 1
fi

echo "check-no-private-values: clean (0 findings) under $ABS_ROOT"
