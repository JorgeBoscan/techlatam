#!/usr/bin/env bash
# Usage: scripts/dev/spec-kitty-patch_test.sh
#
# Runs scripts/dev/spec-kitty-patch.sh against a throwaway copy of the
# installed upstream file, reversed to its unpatched state first:
#   1. unpatched copy -> "applied", and the file now carries the patch.
#   2. second run     -> "already applied", file unchanged.
#   3. unrelated file -> "FAILED", exit non-zero.
# Skips (exit 0) when the patched upstream file is not installed here.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
script="$repo_root/scripts/dev/spec-kitty-patch.sh"
patchfile="$repo_root/scripts/dev/spec-kitty-patches/single-branch-pin.patch"
rel=specify_cli/cli/commands/agent/mission_finalize_planning_pin.py
site="$(ls -d "$(uv tool dir 2>/dev/null)"/spec-kitty-cli/lib/python3*/site-packages 2>/dev/null | head -1 || true)"
if [ -z "$site" ] || [ ! -f "$site/$rel" ]; then
  echo "skip: spec-kitty-cli not installed"; exit 0
fi

tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/site/$(dirname "$rel")"
cp "$site/$rel" "$tmp/site/$rel"
# Make the copy unpatched whatever state the installed file is in.
patch -d "$tmp/site" -p1 -f -R --silent --no-backup-if-mismatch < "$patchfile" 2>/dev/null || true
grep -q "is_single_branch_meta(stored_mission_meta" "$tmp/site/$rel" && { echo "FAIL: copy still patched"; exit 1; }

out="$("$script" "$tmp/site")"
[[ "$out" == *"applied          single-branch-pin.patch"* ]] || { echo "FAIL 1: $out"; exit 1; }
grep -q "is_single_branch_meta(stored_mission_meta" "$tmp/site/$rel" || { echo "FAIL 1: not patched"; exit 1; }

sum="$(shasum "$tmp/site/$rel")"
out="$("$script" "$tmp/site")"
[[ "$out" == *"already applied"* ]] || { echo "FAIL 2: $out"; exit 1; }
[ "$sum" = "$(shasum "$tmp/site/$rel")" ] || { echo "FAIL 2: file changed"; exit 1; }

printf 'nothing to patch here\n' > "$tmp/site/$rel"
if "$script" "$tmp/site" 2>/dev/null; then echo "FAIL 3: exit 0 on a file it cannot patch"; exit 1; fi

echo "ok: spec-kitty-patch"
