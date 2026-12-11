#!/usr/bin/env bash
# upload-site.sh — puts the built website into its bucket, in an order that
# never leaves a page without the scripts it loads.
#
# Usage: scripts/deploy/upload-site.sh <build-folder> <bucket> <distribution-id>
#
# Why not one `s3 sync --delete`: a link goes to /en/faq, but the file is
# en/faq.html, and 76 of the 78 pages share their name with a folder (en.html
# and en/), so a short-address copy cannot exist on disk. Each is a separate
# upload from its .html file. A plain sync with --delete would remove those
# copies, and would also remove the old scripts that cached pages still load.
#
# Steps, in order. Only step 3 deletes.
#   1. _next/static: files named by content hash. Long cache, immutable.
#   2. Every other file except .html and .txt (theme-init.js has no hash in its
#      name, so no-cache; also images, sitemap.xml, third-party/). No delete.
#   3. The whole build folder, with --delete and no-cache. It excludes
#      _next/static/* and every .js file, so old scripts stay, and it excludes
#      each current short address, so those stay, while the copy of a removed
#      page is not excluded and goes.
#   4. One copy per page under its short address, from its local .html file,
#      eight at a time.
# Then a few invalidation paths (never one per page: CloudFront charges after
# 1,000 paths a month), without waiting for them.
#
# Needs bash 3.2 (macOS): no mapfile, no ${x,,}, no empty-array expansion.
set -euo pipefail

die() {
  echo "upload-site.sh: $*" >&2
  exit 1
}

[ "$#" -eq 3 ] || die "usage: upload-site.sh <build-folder> <bucket> <distribution-id>"
BUILD="$1"
BUCKET="$2"
DISTRIBUTION="$3"

# Every check below runs before the first `aws` call.
[ -n "$BUCKET" ] || die "the bucket name is empty"
[ -n "$DISTRIBUTION" ] || die "the distribution id is empty"
BUCKET_RE='^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$'
[[ "$BUCKET" =~ $BUCKET_RE ]] || die "the bucket name is not a plain bucket name"
DISTRIBUTION_RE='^[A-Z0-9]+$'
[[ "$DISTRIBUTION" =~ $DISTRIBUTION_RE ]] || die "the distribution id is not a plain id"
[ -d "$BUILD" ] || die "no build folder: $BUILD"
BUILD="$(cd "$BUILD" && pwd)"

for required in index.html 404.html theme-init.js; do
  [ -f "$BUILD/$required" ] || die "the build has no $required, so it is partial; nothing was uploaded"
done
[ -d "$BUILD/_next/static" ] || die "the build has no _next/static; nothing was uploaded"
if [ -z "$(find "$BUILD/_next/static" -type f -name '*.js' | head -n 1)" ]; then
  die "the build has no .js file under _next/static; nothing was uploaded"
fi

# Pages that get a short address: every .html except the three that have none.
# Paths relative to the build, without ".html", sorted.
# No `|| true` here: a failed find, sed or sort, or a folder that cannot be
# read, must stop the script, not shorten the list. (sed drops the three names
# instead of grep -v, which exits 1 when nothing is left.)
KEYS="$(
  cd "$BUILD" &&
    find . -type f -name '*.html' |
    sed -e 's|^\./||' -e 's|\.html$||' -e '/^index$/d' -e '/^404$/d' -e '/^_not-found$/d' |
    LC_ALL=C sort
)" || die "could not list the pages of the build folder"
[ -n "$KEYS" ] || die "the build has no page to copy; nothing was uploaded"
# A name with anything but these characters could act as a pattern in an
# --exclude, so it stops the deploy.
KEY_RE='^[A-Za-z0-9_][A-Za-z0-9_./-]*$'
while IFS= read -r key; do
  [[ "$key" =~ $KEY_RE ]] || die "a page name has a character that is not safe in an exclude pattern: $key"
done <<EOF
$KEYS
EOF

# Every list the steps below use is built here, before the first `aws` call, so
# a failure to list the build stops the script before anything is deleted or
# copied.
# The excludes of the one sync that deletes: no hashed file, no script, and no
# current short address.
EXCLUDES=(--exclude "_next/static/*" --exclude "*.js")
while IFS= read -r key; do
  EXCLUDES=("${EXCLUDES[@]}" --exclude "$key")
done <<EOF
$KEYS
EOF
# The invalidation paths: the entry points and one wildcard per first folder of
# a page (the languages). Not _next: its files are new addresses each build.
PATHS=(/ /index.html /404.html)
FIRSTS="$(printf '%s\n' "$KEYS" | cut -d/ -f1 | sed -e '/^_next$/d' | LC_ALL=C sort -u)" ||
  die "could not list the languages for the invalidation"
while IFS= read -r first; do
  [ -z "$first" ] || PATHS=("${PATHS[@]}" "/$first*")
done <<EOF
$FIRSTS
EOF

DEST="s3://$BUCKET"
run() {
  # Each argument quoted for a shell (%q), so the line pastes back into bash
  # or zsh with the same arguments: `*.js` and `; charset=utf-8` stay one word.
  # One echo, so lines from the parallel uploads of step 4 never mix.
  line="$(
    printf '+ aws'
    printf ' %q' "$@"
  )"
  echo "$line"
  aws "$@" || die "aws $1 $2 failed"
}

# Always run this from a fresh build. The real `s3 sync` skips a file whose
# size is the same and whose local time is older than the bucket's copy, so
# an old build folder could leave a changed page of the same size unuploaded.
# 1. Hashed files first: a page uploaded later never points at a missing one.
run s3 sync "$BUILD/_next/static" "$DEST/_next/static" \
  --cache-control "public, max-age=31536000, immutable"

# 2. Everything else that is not a page. Its name has no hash, so no-cache.
run s3 sync "$BUILD" "$DEST" \
  --exclude "*.html" --exclude "*.txt" --exclude "_next/static/*" \
  --cache-control "no-cache"

# 3. The pages, and the only deletion. Old scripts and hashed files stay.
run s3 sync "$BUILD" "$DEST" --delete --cache-control "no-cache" "${EXCLUDES[@]}"

# 4. The short addresses, uploaded from the local file.
# Eight at a time: each copy is a small file and most of its time is the
# connection, not the bytes. xargs exits non-zero when any copy failed, and
# then the script stops before the invalidation. Page names were checked
# against KEY_RE above, so they are safe as arguments.
copy_page() {
  run s3 cp "$BUILD/$1.html" "$DEST/$1" \
    --content-type "text/html; charset=utf-8" --cache-control "no-cache"
}
export -f die run copy_page
export BUILD DEST
printf '%s\n' "$KEYS" | xargs -P 8 -I{} bash -c 'copy_page "$1"' _ {} ||
  die "a short-address copy failed"

run cloudfront create-invalidation --distribution-id "$DISTRIBUTION" --paths "${PATHS[@]}"
echo "upload-site.sh: done"
