#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${1:-}"
OUTPUT_DIR="${2:-$ROOT_DIR/dist}"
BUILD_ROOT="$(mktemp -d)"
trap 'rm -rf "$BUILD_ROOT"' EXIT

fail() {
  echo "release build failed: $*" >&2
  exit 1
}

checksum_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    fail "SHA-256 tool not found (need sha256sum or shasum)"
  fi
}

[ -n "$VERSION" ] || fail "usage: scripts/build-release.sh vVERSION [output-dir]"
case "$VERSION" in
  v[0-9A-Za-z]*)
    ;;
  *)
    fail "version must start with v and contain only release-safe characters"
    ;;
esac
case "$VERSION" in
  *[!A-Za-z0-9._-]*)
    fail "version must start with v and contain only release-safe characters"
    ;;
esac

command -v go >/dev/null 2>&1 || fail "Go is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"

export LC_ALL=C
cd "$ROOT_DIR"
DIST_STAGE="$BUILD_ROOT/dist"
mkdir -p "$DIST_STAGE"

while read -r goos goarch platform; do
  payload_dir="$BUILD_ROOT/$platform"
  archive="$DIST_STAGE/slack-watch_$platform.tar.gz"
  mkdir -p "$payload_dir"
  echo "building slack-watch $VERSION for $goos/$goarch"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags="-s -w" \
      -o "$payload_dir/slack-watch" ./cmd/slack-watch
  [ -s "$payload_dir/slack-watch" ] ||
    fail "$goos/$goarch build did not produce a binary"
  chmod 0755 "$payload_dir/slack-watch"
  tar -czf "$archive" -C "$payload_dir" slack-watch
  [ "$(tar -tzf "$archive")" = slack-watch ] ||
    fail "$archive must contain only slack-watch"
done <<'TARGETS'
darwin arm64 darwin_arm64
linux arm64 linux_arm64
linux amd64 linux_amd64
TARGETS

: >"$DIST_STAGE/checksums.txt"
for archive in "$DIST_STAGE"/slack-watch_*.tar.gz; do
  printf '%s  %s\n' \
    "$(checksum_file "$archive")" \
    "$(basename "$archive")" >>"$DIST_STAGE/checksums.txt"
done
[ "$(wc -l <"$DIST_STAGE/checksums.txt" | tr -d ' ')" = 3 ] ||
  fail "checksums.txt must contain exactly 3 entries"

mkdir -p "$OUTPUT_DIR"
for output_name in \
  slack-watch_darwin_arm64.tar.gz \
  slack-watch_linux_arm64.tar.gz \
  slack-watch_linux_amd64.tar.gz \
  checksums.txt; do
  mv "$DIST_STAGE/$output_name" "$OUTPUT_DIR/$output_name"
done

echo "release assets written to $OUTPUT_DIR"
