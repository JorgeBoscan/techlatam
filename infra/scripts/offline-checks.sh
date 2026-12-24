#!/usr/bin/env bash
# offline-checks.sh — the whole offline check suite in one command.
#
# No AWS or Neon credential is read anywhere in this script (spec C-002):
# every Terraform `init` below is `-backend=false`, and this script never
# runs `terraform plan` or `terraform apply`.
#
# Usage: infra/scripts/offline-checks.sh [infra-root]
#   infra-root defaults to this repository's own infra/ directory. Pass a
#   different root to run the exact same suite against a fixture tree
#   instead, e.g.:
#     infra/scripts/offline-checks.sh infra/scripts/testdata/unreachable-module
#
# Stages, in order (kitty-specs WP01 T002; reordered once by WP11, stage 7):
#   1. terraform fmt -check -recursive
#   2. terraform init -backend=false / validate, per environment root
#   3. terraform init -backend=false / validate / test, per module
#   4. module reachability (every module has a caller under envs/, FR-017)
#   5. tflint --recursive
#   6. checkov -d, with resources-scanned reported next to findings
#   7. module test coverage (every module ships a *.tftest.hcl) — run
#      LAST, not right after stage 3, so a missing test file never stops
#      tflint/checkov from judging a module's own shape (kitty-specs
#      WP11's "added scope" fix 2; see the comment at this stage below).
#   8. test attributions, 9. reserved-concurrency rules (described where
#      they run, below)
#  10. no read of a secret's value (check-no-secret-reads.sh and, for the
#      real tree, its fixtures)
#  11. each environment root's own `terraform test` (run-env-tests.sh;
#      real tree only)
#
# tflint and checkov are only ever pointed at envs/ and modules/ under the
# chosen root, never at the root itself. That is what keeps this script
# from treating infra/scripts/testdata/ as production definition when it
# is run against the real tree with no argument (see T003 notes) — the
# fixture lives under scripts/, which is outside both subdirectories.
#
# Each module's own `.terraform.lock.hcl`, created by stage 3's `init`
# below, is deliberately left on disk, not deleted by this script — and
# .gitignore (kitty-specs WP11's "added scope" fix 3) ignores it, rather
# than this script cleaning it up, because the lock file is harmless,
# reproducible build output (identical to what the next run would create
# again), and ignoring it is one line instead of a cleanup path that has
# to run on every exit, including a `die()` midway through this stage.
# Only the two environment roots' own `.terraform.lock.hcl` files are
# committed (NFR-006) — a module is never applied standalone, so it has
# no pins of its own to pin.
set -euo pipefail
shopt -s nullglob

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

INFRA_ROOT_ARG="${1:-}"
if [[ -n "$INFRA_ROOT_ARG" ]]; then
  if [[ ! -d "$INFRA_ROOT_ARG" ]]; then
    echo "offline-checks.sh: no such directory: $INFRA_ROOT_ARG" >&2
    exit 1
  fi
  INFRA_ROOT="$(cd "$INFRA_ROOT_ARG" && pwd)"
else
  INFRA_ROOT="$REPO_ROOT/infra"
fi

START_TIME=$(date +%s)
STAGE_NAMES=()
STAGE_RESULTS=()

record() {
  STAGE_NAMES+=("$1")
  STAGE_RESULTS+=("$2")
}

die() {
  local name="$1" msg="$2"
  record "$name" "FAIL — $msg"
  echo "FAIL [$name] $msg" >&2
  exit 1
}

on_exit() {
  local code=$?
  # Clean up the checkov temp file even if a checkov stage died mid-loop
  # (die() exits before the loop body's own `rm -f` runs).
  rm -f "${json_out:-}" 2>/dev/null || true
  local elapsed=$(($(date +%s) - START_TIME))
  echo
  echo "== offline-checks summary ($INFRA_ROOT) =="
  local i
  for i in "${!STAGE_NAMES[@]}"; do
    printf '  %-32s %s\n' "${STAGE_NAMES[$i]}" "${STAGE_RESULTS[$i]}"
  done
  echo "  elapsed: ${elapsed}s (NFR-001 ceiling: 300s)"
  exit "$code"
}
trap on_exit EXIT

# --- 1. formatting ----------------------------------------------------
echo "== terraform fmt -check -recursive =="
if terraform fmt -check -recursive "$INFRA_ROOT"; then
  record "terraform fmt" "PASS"
else
  die "terraform fmt" "one or more files under $INFRA_ROOT are not terraform fmt-clean"
fi

# --- 2. environment roots: init -backend=false, validate --------------
ENV_COUNT=0
for env_dir in "$INFRA_ROOT"/envs/*/; do
  name="$(basename "$env_dir")"
  ENV_COUNT=$((ENV_COUNT + 1))
  echo "== envs/$name: terraform init -backend=false / validate =="
  terraform -chdir="$env_dir" init -backend=false -input=false \
    || die "envs/$name" "terraform init -backend=false failed"
  terraform -chdir="$env_dir" validate \
    || die "envs/$name" "terraform validate failed"
done
record "environment roots" "PASS ($ENV_COUNT checked)"

# --- 3. modules: init -backend=false, validate, test (if present) -----
MODULE_COUNT=0
MISSING_TEST_MODULES=()
ALIAS_VALIDATED_MODULES=()
for module_dir in "$INFRA_ROOT"/modules/*/; do
  [[ -d "$module_dir" ]] || continue
  name="$(basename "$module_dir")"
  MODULE_COUNT=$((MODULE_COUNT + 1))
  echo "== modules/$name: terraform init -backend=false / validate =="
  terraform -chdir="$module_dir" init -backend=false -input=false \
    || die "modules/$name" "terraform init -backend=false failed"

  # A module declaring `configuration_aliases` (e.g. modules/auth's and
  # modules/site's us-east-1 ACM certificate) can never pass a standalone
  # `terraform validate`: Terraform rejects it with "Provider
  # configuration not present", because only a real environment root
  # supplies the aliased provider (confirmed by hand, kitty-specs WP11 —
  # `terraform validate` fails in modules/auth alone while `terraform
  # test` passes 2/2, and envs/dev's own validate, which calls the
  # module with the alias wired in, passes cleanly). So this module is
  # validated at the environment-root level (stage 2) instead — and that
  # is asserted here, not assumed: a module with configuration_aliases
  # that no environment root calls would otherwise skip validation
  # entirely while this stage still reports PASS (the same "green while
  # not running" fault WP01 spent two review cycles closing). Detecting
  # `configuration_aliases` is what makes this rule apply to any future
  # alias-consuming module without a script edit — never hardcode a
  # module name here.
  #
  # Guarded on the glob being non-empty (review cycle 1): under
  # `nullglob` (line 43), a module directory with no *.tf files expands
  # "$module_dir"*.tf to nothing, leaving `grep -r` with no path operand
  # at all — GNU grep (what CI runs) then falls back to recursively
  # searching the current working directory instead of finding nothing,
  # which is not the same as "this module has no configuration_aliases".
  module_tf_files=("$module_dir"*.tf)
  if [[ ${#module_tf_files[@]} -gt 0 ]] && grep -rq 'configuration_aliases' "${module_tf_files[@]}" 2>/dev/null; then
    if ! grep -rlE "modules/${name}\"" "$INFRA_ROOT/envs" >/dev/null 2>&1; then
      die "modules/$name" "declares configuration_aliases but is called by no environment root, so no root validates it in context (a standalone \`terraform validate\` cannot succeed for an alias-consuming module)"
    fi
    ALIAS_VALIDATED_MODULES+=("$name")
    echo "== modules/$name: configuration_aliases present; validated via environment-root validate (stage 2), not standalone =="
  else
    terraform -chdir="$module_dir" validate \
      || die "modules/$name" "terraform validate failed"
  fi

  test_files=("$module_dir"*.tftest.hcl)
  if [[ ${#test_files[@]} -eq 0 ]]; then
    # Missing a test file is a failure, not a skip (convention, T002 step
    # 5) — collected here and reported after tflint and checkov (stages
    # 5-6, below) so a new module's coverage gap never hides whether its
    # own tflint/checkov shape is clean (kitty-specs WP11's "added scope"
    # fix 2: WP02-WP07 each had to run those two checks standalone
    # because this die() used to fire before stage 5 ever started).
    MISSING_TEST_MODULES+=("$name")
  else
    echo "== modules/$name: terraform test =="
    terraform -chdir="$module_dir" test \
      || die "modules/$name" "terraform test failed"
  fi
done
if [[ ${#ALIAS_VALIDATED_MODULES[@]} -gt 0 ]]; then
  record "modules (init/validate/test)" \
    "PASS ($MODULE_COUNT checked; validated via env-root, not standalone: ${ALIAS_VALIDATED_MODULES[*]})"
else
  record "modules (init/validate/test)" "PASS ($MODULE_COUNT checked)"
fi

# --- 4. module reachability: every module has a caller (FR-017) -------
UNCOVERED_MODULES=()
for module_dir in "$INFRA_ROOT"/modules/*/; do
  [[ -d "$module_dir" ]] || continue
  name="$(basename "$module_dir")"
  if ! grep -rlE "modules/${name}\"" "$INFRA_ROOT/envs" >/dev/null 2>&1; then
    UNCOVERED_MODULES+=("$name")
  fi
done
if [[ ${#UNCOVERED_MODULES[@]} -gt 0 ]]; then
  die "module coverage" "module(s) referenced by no environment root: ${UNCOVERED_MODULES[*]}"
fi
record "module coverage (FR-017)" "PASS ($MODULE_COUNT module(s), all referenced)"

# --- 5. tflint ----------------------------------------------------------
# tflint resolves its config per scanned directory in --recursive mode, so
# `--chdir "$dir" --recursive` alone never loads a config sitting at
# $INFRA_ROOT — it is invisible to every subdirectory tflint actually
# walks. Pass it explicitly as an absolute path so the pinned `aws` plugin
# and the FR-022 documentation rules actually run, instead of silently
# falling back to the bundled terraform ruleset's defaults.
TFLINT_CONFIG="$INFRA_ROOT/.tflint.hcl"
if [[ ! -f "$TFLINT_CONFIG" ]]; then
  TFLINT_CONFIG="$REPO_ROOT/infra/.tflint.hcl"
fi
if [[ -f "$TFLINT_CONFIG" ]]; then
  echo "== tflint --init =="
  tflint --init --chdir "$INFRA_ROOT" --config "$TFLINT_CONFIG" \
    || die "tflint --init" "failed to install the plugins pinned in .tflint.hcl"

  TFLINT_FINDINGS=0
  for sub in envs modules; do
    dir="$INFRA_ROOT/$sub"
    [[ -d "$dir" ]] || continue
    echo "== tflint --recursive: $sub (config: $TFLINT_CONFIG) =="
    set +e
    tflint_out="$(tflint --chdir "$dir" --recursive --config "$TFLINT_CONFIG" --format json)"
    tflint_exit=$?
    set -e
    sub_findings=$(jq '.issues | length' <<<"$tflint_out" 2>/dev/null || echo 0)
    TFLINT_FINDINGS=$((TFLINT_FINDINGS + sub_findings))
    if [[ "$tflint_exit" -ne 0 ]]; then
      rule_names="$(jq -r '[.issues[].rule.name] | join(", ")' <<<"$tflint_out" 2>/dev/null)"
      die "tflint ($sub)" "$sub_findings finding(s) under $dir: $rule_names"
    fi
  done
  record "tflint" "PASS ($TFLINT_FINDINGS finding(s), config: $TFLINT_CONFIG)"
else
  # Unreachable in this repository today — the $REPO_ROOT/infra fallback
  # above always finds the real .tflint.hcl — but kept as a hard failure
  # rather than a silent SKIPPED, which used to leave the overall exit
  # code 0 (kitty-specs WP11's "added scope" fix 1): deleting
  # infra/.tflint.hcl would otherwise make this whole suite green with
  # tflint never having run, the same "green while not running" fault
  # WP01 spent two review cycles closing for the module-test-coverage
  # stage below.
  die "tflint" "no .tflint.hcl found at $INFRA_ROOT or $REPO_ROOT/infra — cannot skip this stage silently"
fi

# --- 6. checkov ---------------------------------------------------------
if ! command -v checkov >/dev/null 2>&1; then
  die "checkov" "checkov is not installed on this machine — this stage cannot be skipped silently, install it"
fi
if ! command -v jq >/dev/null 2>&1; then
  die "checkov" "jq is not installed on this machine — required to read checkov's resource/finding counts"
fi

CKV_RESOURCES=0
CKV_PASSED=0
CKV_FAILED=0
for sub in envs modules; do
  dir="$INFRA_ROOT/$sub"
  [[ -d "$dir" ]] || continue
  echo "== checkov -d $sub =="
  json_out="$(mktemp)"
  set +e
  checkov -d "$dir" --quiet --compact -o cli -o json --output-file-path "console,$json_out"
  ckv_exit=$?
  set -e
  # checkov emits a single object with a top-level .summary for one
  # framework, but an array of per-framework reports when more than one
  # framework runs over the scanned directory — not reachable with the
  # terraform-only envs/modules dirs this script scans today, but modules
  # land from WP02 onward, so sum across the array rather than silently
  # reading zero from element [0]'s shape.
  summary="$(jq 'if type == "array"
      then map(.summary // .) | {
        passed: (map(.passed // 0) | add),
        failed: (map(.failed // 0) | add),
        resource_count: (map(.resource_count // 0) | add)
      }
      else (.summary // .)
      end' "$json_out" 2>/dev/null || echo '{}')"
  passed=$(jq -r '.passed // 0' <<<"$summary")
  failed=$(jq -r '.failed // 0' <<<"$summary")
  resources=$(jq -r '.resource_count // 0' <<<"$summary")
  rm -f "$json_out"
  CKV_PASSED=$((CKV_PASSED + passed))
  CKV_FAILED=$((CKV_FAILED + failed))
  CKV_RESOURCES=$((CKV_RESOURCES + resources))
  if [[ "$ckv_exit" -ne 0 ]]; then
    die "checkov ($sub)" "$failed failed check(s) over $resources resource(s) under $dir"
  fi
done
# Print both numbers explicitly: "0 findings over 0 resources" is a true
# statement on today's resource-free tree and a misleading one on any
# other, so the resource count is never left implicit (T002 step 6).
record "checkov" "PASS (scanned $CKV_RESOURCES resource(s), $CKV_PASSED passed, $CKV_FAILED findings)"

# --- 7. module test coverage (deliberately last; kitty-specs WP11's
# "added scope" fix 2) --------------------------------------------------
# Checked here, after every other stage has already run, not right after
# stage 3's module loop: for every module work package before WP09 wired
# the modules in, the coverage gap was the FIRST failure, so the suite
# never reached tflint or checkov — WP02 through WP07 each had to run
# those two checks standalone to get judged at all. Aggregating every
# stage's own die() into a single non-fatal collection would be the other
# option the work package names, but it would mean rewriting every stage
# above (fmt, env validate, module validate/test, reachability, tflint,
# checkov) to stop failing fast — a much larger behavioural change than
# this fix needs. Reordering the one stage that was blocking the other
# two, so every new module's tflint/checkov shape is judged even when its
# coverage is missing, is the narrower fix.
if [[ ${#MISSING_TEST_MODULES[@]} -gt 0 ]]; then
  die "module test coverage" "module(s) with no *.tftest.hcl: ${MISSING_TEST_MODULES[*]}"
fi
record "module test coverage" "PASS ($MODULE_COUNT module(s), all have a *.tftest.hcl)"

# --- 8. test attributions (maintainer-directed 2026-12-02) --------------
# `terraform test` cannot assert that a resource type appears nowhere, so a
# comment crediting a run with an absence guarantee is a claim no run can
# hold. This checker was written and calibrated during WP11 but nothing ran
# it, which makes it read as a gate to the next reader while enforcing
# nothing — strictly worse than its absence. Wired here rather than as a
# fourth CI step because spec C-001 pins ci.yml's terraform job to exactly
# three added checks; this suite is what CI's own step invokes.
if ! command -v python3 >/dev/null 2>&1; then
  die "test attributions" "python3 is not installed on this machine — this stage cannot be skipped silently"
fi
ATTR_SCRIPT="$REPO_ROOT/infra/scripts/check-test-attributions.py"
if [[ ! -f "$ATTR_SCRIPT" ]]; then
  die "test attributions" "check-test-attributions.py is missing from infra/scripts/"
fi
if ! attr_out="$(python3 "$ATTR_SCRIPT" "$REPO_ROOT/infra/modules" 2>&1)"; then
  echo "$attr_out" >&2
  die "test attributions" "comment(s) credit a test run that does not exist, or credit a run with an absence guarantee no run can hold"
fi
ATTR_MODULES="$(sed -n 's/^modules with tests scanned: *//p' <<<"$attr_out" | tail -1)"
record "test attributions" "PASS (${ATTR_MODULES:-0} module(s) scanned, 0 false attributions)"

# --- 9. environment roots' reserved-concurrency rules -------------------
# Skipped only for a fixture tree passed as an argument that has no such
# files; the real tree always has them.
if [[ -z "$INFRA_ROOT_ARG" || -f "$INFRA_ROOT/envs/prod/variables_limits.tf" ]]; then
  "$REPO_ROOT/infra/scripts/check-concurrency-limits.sh" "$INFRA_ROOT" \
    || die "concurrency limits" "an environment root accepts or rejects the wrong reserved-concurrency values"
  record "concurrency limits" "PASS"
fi

# --- 10. Terraform never reads a secret's value -------------------------
# Runs on whichever tree was chosen. Its own fixtures are checked only for
# the real tree, because they are part of this repository's scripts.
"$REPO_ROOT/infra/scripts/check-no-secret-reads.sh" "$INFRA_ROOT" \
  || die "secret reads" "a .tf or .tf.json file reads a parameter or secret value, or none was scanned"
if [[ -z "$INFRA_ROOT_ARG" ]]; then
  "$REPO_ROOT/infra/scripts/check-no-secret-reads_test.sh" \
    || die "secret reads fixtures" "check-no-secret-reads.sh does not fail on every failing fixture"
fi
record "secret reads" "PASS"

# --- 10b. no dashboards (v1-65) ---------------------------------------------
# `terraform test` cannot assert that a resource type appears nowhere, so this is a plain search: a CloudWatch
# dashboard can cost money (US$3 a month beyond the account's free ones; infra/COSTS.md), so none is ever declared.
if dashboards="$(grep -rIl --include='*.tf' --exclude-dir=.terraform 'aws_cloudwatch_dashboard' \
  "$INFRA_ROOT/envs" "$INFRA_ROOT/modules" 2>/dev/null)" && [[ -n "$dashboards" ]]; then
  die "no dashboards" "aws_cloudwatch_dashboard is declared in: $(tr '\n' ' ' <<<"$dashboards")"
fi
record "no dashboards" "PASS"

# --- 10c. public countries and coverage routes (v1-67) ---------------------
# `terraform test` cannot list every aws_apigatewayv2_route resource, so the "no other route matches" guarantee is
# read from the .tf files of modules/api: see the script's header for the rule. Real tree only.
if [[ -z "$INFRA_ROOT_ARG" ]]; then
  routes_out="$(python3 -I "$REPO_ROOT/infra/scripts/check-api-routes.py" "$INFRA_ROOT" 2>&1)" \
    || { echo "$routes_out" >&2; die "api routes" "a route other than the dedicated ANY one matches /v1/public/countries or /v1/public/coverage"; }
  record "api routes" "PASS (${routes_out##*: })"
  "$REPO_ROOT/infra/scripts/check-api-routes_test.sh" \
    || die "api routes fixtures" "check-api-routes.py does not fail on every route shape it should"
fi

# --- 11. environment roots' own tests -------------------------------------
# What each environment hands the API and MCP, from mock providers and
# `command = plan` only. The tests read cmd/*/main.go, so the real tree only.
if [[ -z "$INFRA_ROOT_ARG" ]]; then
  "$REPO_ROOT/infra/scripts/run-env-tests.sh" "$INFRA_ROOT" \
    || die "environment root tests" "an environment root has no test, a failing test, or zero tests"
  record "environment root tests" "PASS"
fi

echo
echo "All offline checks passed."
