#!/usr/bin/env bash
# Usage: scripts/dev/spec-kitty-patch.sh [site-packages-dir]
#
# Applies the patches in scripts/dev/spec-kitty-patches/ to the installed
# spec-kitty-cli, until upstream fixes them. Run it after every install or
# upgrade of Spec Kitty (SETUP.md section 8); `make spec-kitty-patch` runs it.
# A patch already applied is skipped, so running it twice is safe. A patch
# that no longer applies (upstream changed the code) fails loudly: check
# whether upstream fixed the bug, then delete or update that patch.
#
# Patches are tied to the version in SPEC_KITTY_VERSION; another installed
# version is refused rather than patched blind.
set -euo pipefail

SPEC_KITTY_VERSION=4.0.0rc8
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

site="${1:-}"
if [ -z "$site" ]; then
  installed="$(spec-kitty --version 2>/dev/null | awk '{print $NF}')"
  if [ "$installed" != "$SPEC_KITTY_VERSION" ]; then
    echo "spec-kitty-patch: installed spec-kitty is '${installed:-none}', patches are for $SPEC_KITTY_VERSION" >&2
    exit 1
  fi
  site="$(ls -d "$(uv tool dir)"/spec-kitty-cli/lib/python3*/site-packages 2>/dev/null | head -1)"
  [ -n "$site" ] || { echo "spec-kitty-patch: spec-kitty-cli not found under '$(uv tool dir)'" >&2; exit 1; }
fi

status=0
for p in "$here"/spec-kitty-patches/*.patch; do
  name="$(basename "$p")"
  if patch -d "$site" -p1 -f -R --dry-run --silent < "$p" >/dev/null 2>&1; then
    echo "already applied  $name"
  elif patch -d "$site" -p1 -f --dry-run --silent < "$p" >/dev/null 2>&1; then
    patch -d "$site" -p1 -f --silent --no-backup-if-mismatch < "$p"
    find "$site/specify_cli" -name '__pycache__' -prune -exec rm -rf {} + 2>/dev/null || true
    echo "applied          $name"
  else
    echo "FAILED           $name: does not apply; upstream may have changed or fixed it" >&2
    status=1
  fi
done
exit "$status"
