#!/usr/bin/env bash
# check-no-secret-reads.sh — fails when Terraform could read a secret's VALUE.
#
# A data source or ephemeral resource that reads an SSM parameter or a Secrets
# Manager secret puts the decrypted value into state or into the plan, and
# Terraform only ever needs an ARN (built from names, see modules/data). So:
#
#   SSM_READ      `data` or `ephemeral` of aws_ssm_parameter or
#                 aws_ssm_parameters_by_path (any with_decryption value)
#   SECRETS_READ  `data` or `ephemeral` of any aws_secretsmanager_* type
#   SSM_RESOURCE  `resource "aws_ssm_parameter"` (it holds a value in state)
#
# in any *.tf or *.tf.json file under modules/ and envs/. The one allowed
# exception is the two named Google sign-in data sources in
# modules/auth/idp.tf (google_client_id, google_client_secret): a third read
# there, or either of them in another file, fails.
#
# Only full lines that start with `#` or `//` (after spaces) are ignored. There
# is no other comment or heredoc handling, so a read inside a block comment or a
# heredoc is reported, and so is one after `# a/*/b`, `x = 1 # a/*` or
# `x = "a/*"`. A check that scans no file fails: it would otherwise pass on a
# wrong folder.
#
# Known limits (each can hide a read):
#   1. A line that starts with `#` or `//` and closes a block comment before a
#      read on the same line (`# */ data "aws_ssm_parameter" "x" {`) is skipped.
#   2. A comment inside a block header, between its words or labels
#      (`data "aws_ssm_parameter" /* c */ "x" {`), hides the read. `terraform
#      fmt` removes such a comment.
# This scan guards against an accidental read. One hidden on purpose still has
# to be caught in review.
#
# Usage: infra/scripts/check-no-secret-reads.sh [infra-folder]
#   infra-folder defaults to this repository's own infra/. Pass a fixture
#   folder (infra/scripts/testdata/no-secret-reads/<name>) to run the same
#   rules against it; check-no-secret-reads_test.sh does that.
# Exit 0: nothing found. Exit 1: findings (one `[RULE] file:line: text` each)
# or no file scanned.
set -euo pipefail

ROOT_ARG="${1:-$(dirname "${BASH_SOURCE[0]}")/..}"
if [[ ! -d "$ROOT_ARG" ]]; then
  echo "check-no-secret-reads.sh: no such directory: $ROOT_ARG" >&2
  exit 1
fi
ROOT="$(cd "$ROOT_ARG" && pwd)"

ALLOWED_FILE="modules/auth/idp.tf"
ALLOWED_NAMES=" google_client_id google_client_secret "

# Prints "<line> <RULE> <block-type> <resource-type> <name>" for every block
# header that reads or declares a parameter or secret. Only a line that starts
# with # or // (after spaces) is skipped. Everything else is searched for
# headers, wherever they sit in the line, so no comment or heredoc form can hide
# one (block comments and heredocs are not understood on purpose).
scan_hcl() {
  awk '
    {
      t = $0; sub(/^[[:space:]]+/, "", t)
      if (t ~ /^#/ || t ~ /^\/\//) next
      while (match(t, /(^|[^A-Za-z0-9_])(data|ephemeral|resource)[[:space:]]+"?[A-Za-z0-9_]+"?[[:space:]]+"?[A-Za-z0-9_-]+"?/)) {
        header = substr(t, RSTART, RLENGTH); t = substr(t, RSTART + RLENGTH)
        gsub(/"/, "", header); sub(/^[^A-Za-z0-9_]/, "", header)
        split(header, p, /[[:space:]]+/)
        kind = p[1]; type = p[2]; name = p[3]
        rule = ""
        if (kind != "resource" && (type == "aws_ssm_parameter" || type == "aws_ssm_parameters_by_path")) rule = "SSM_READ"
        else if (kind != "resource" && type ~ /^aws_secretsmanager_/) rule = "SECRETS_READ"
        else if (kind == "resource" && type == "aws_ssm_parameter") rule = "SSM_RESOURCE"
        if (rule != "") print NR, rule, kind, type, name
      }
    }
  ' "$1"
}

FINDINGS=0
SCANNED=0
report() {
  FINDINGS=$((FINDINGS + 1))
  printf '[%s] %s:%s: %s\n' "$1" "$2" "$3" "$4"
}

while IFS= read -r -d '' file; do
  rel="${file#"$ROOT"/}"
  SCANNED=$((SCANNED + 1))
  case "$file" in
    *.tf.json)
      # JSON has no comments: any mention of these types is a use of them.
      while IFS=: read -r lineno match; do
        [[ -z "$lineno" ]] && continue
        report "JSON_SECRET_TYPE" "$rel" "$lineno" "$match"
      done < <(grep -noE '"(aws_ssm_parameter|aws_ssm_parameters_by_path|aws_secretsmanager_[a-z_]+)"' "$file" || true)
      ;;
    *)
      while read -r lineno rule kind type name; do
        [[ -z "$lineno" ]] && continue
        if [[ "$rel" == "$ALLOWED_FILE" && "$kind" == data && "$type" == aws_ssm_parameter \
          && "$ALLOWED_NAMES" == *" $name "* ]]; then
          continue
        fi
        report "$rule" "$rel" "$lineno" "$kind $type $name"
      done < <(scan_hcl "$file")
      ;;
  esac
done < <(find "$ROOT/modules" "$ROOT/envs" -type f \( -name '*.tf' -o -name '*.tf.json' \) \
  -not -path '*/.terraform/*' -print0 2>/dev/null | sort -z)

if [[ "$SCANNED" -eq 0 ]]; then
  echo "check-no-secret-reads.sh: no .tf or .tf.json file found under $ROOT/modules or $ROOT/envs; nothing was checked" >&2
  exit 1
fi
if [[ "$FINDINGS" -gt 0 ]]; then
  echo "check-no-secret-reads.sh: $FINDINGS read(s) of a parameter or secret value across $SCANNED file(s)" >&2
  exit 1
fi
echo "check-no-secret-reads.sh: PASS ($SCANNED file(s) scanned, no secret or parameter value read)"
