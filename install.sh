#!/bin/sh
set -eu

REPOSITORY="bloom-and-co/slack-watch"
REPOSITORY_URL="https://github.com/$REPOSITORY"
PROGRAM="slack-watch"
DOWNLOAD_DIR=""
STAGING_FILE=""

fail() {
  printf 'slack-watch installer: %s\n' "$*" >&2
  exit 1
}

cleanup() {
  if [ -n "$STAGING_FILE" ]; then
    rm -f "$STAGING_FILE"
  fi
  if [ -n "$DOWNLOAD_DIR" ]; then
    rm -rf "$DOWNLOAD_DIR"
  fi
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

trap cleanup EXIT
trap 'exit 1' HUP INT TERM

OS="$(uname -s)" || fail "failed to detect operating system"
ARCH="$(uname -m)" || fail "failed to detect CPU architecture"

case "$OS/$ARCH" in
  Darwin/arm64)
    PLATFORM="darwin_arm64"
    ;;
  Linux/arm64|Linux/aarch64)
    PLATFORM="linux_arm64"
    ;;
  Linux/amd64|Linux/x86_64)
    PLATFORM="linux_amd64"
    ;;
  *)
    fail "unsupported platform: $OS/$ARCH"
    ;;
esac

command -v curl >/dev/null 2>&1 || fail "curl is required"

VERSION="${SLACK_WATCH_VERSION:-}"
if [ -z "$VERSION" ]; then
  LATEST_URL="$(curl -fsSL -o /dev/null -w '%{url_effective}' \
    "$REPOSITORY_URL/releases/latest")" ||
    fail "failed to resolve the latest release"
  case "$LATEST_URL" in
    "$REPOSITORY_URL/releases/tag/"*)
      VERSION="${LATEST_URL#"$REPOSITORY_URL/releases/tag/"}"
      ;;
    *)
      fail "failed to resolve the latest release"
      ;;
  esac
fi
case "$VERSION" in
  v[0-9A-Za-z]*)
    ;;
  *)
    fail "invalid version: $VERSION"
    ;;
esac
case "$VERSION" in
  *[!A-Za-z0-9._-]*)
    fail "invalid version: $VERSION"
    ;;
esac

if [ -n "${SLACK_WATCH_INSTALL_DIR:-}" ]; then
  INSTALL_DIR="$SLACK_WATCH_INSTALL_DIR"
else
  [ -n "${HOME:-}" ] || fail "HOME is not set"
  INSTALL_DIR="$HOME/.local/bin"
fi
[ -n "$INSTALL_DIR" ] || fail "install directory is empty"

ARCHIVE="${PROGRAM}_${PLATFORM}.tar.gz"
DOWNLOAD_DIR="$(mktemp -d "${TMPDIR:-/tmp}/slack-watch-install.XXXXXX")" ||
  fail "failed to create temporary directory"

RELEASE_URL="$REPOSITORY_URL/releases/download/$VERSION"
if ! curl -fsSL -o "$DOWNLOAD_DIR/$ARCHIVE" "$RELEASE_URL/$ARCHIVE"; then
  rm -f "$DOWNLOAD_DIR/$ARCHIVE"
  fail "failed to download $ARCHIVE for $VERSION"
fi
if ! curl -fsSL -o "$DOWNLOAD_DIR/checksums.txt" "$RELEASE_URL/checksums.txt"; then
  rm -f "$DOWNLOAD_DIR/checksums.txt"
  fail "failed to download checksums.txt for $VERSION"
fi

[ -f "$DOWNLOAD_DIR/$ARCHIVE" ] ||
  fail "downloaded release is missing $ARCHIVE"
[ -f "$DOWNLOAD_DIR/checksums.txt" ] ||
  fail "downloaded release is missing checksums.txt"

set -- $(awk -v name="$ARCHIVE" '
  $2 == name && length($1) == 64 && $1 !~ /[^0-9A-Fa-f]/ { print tolower($1) }
' "$DOWNLOAD_DIR/checksums.txt")
[ "$#" -eq 1 ] ||
  fail "checksums.txt must contain exactly one SHA-256 entry for $ARCHIVE"
EXPECTED_CHECKSUM="$1"
ACTUAL_CHECKSUM="$(checksum_file "$DOWNLOAD_DIR/$ARCHIVE" | tr '[:upper:]' '[:lower:]')"
[ "$ACTUAL_CHECKSUM" = "$EXPECTED_CHECKSUM" ] ||
  fail "checksum mismatch for $ARCHIVE"

ARCHIVE_CONTENTS="$(tar -tzf "$DOWNLOAD_DIR/$ARCHIVE")" ||
  fail "failed to inspect $ARCHIVE"
[ "$ARCHIVE_CONTENTS" = "$PROGRAM" ] ||
  fail "$ARCHIVE must contain only $PROGRAM"
tar -xzf "$DOWNLOAD_DIR/$ARCHIVE" -C "$DOWNLOAD_DIR" ||
  fail "failed to extract $ARCHIVE"
[ -f "$DOWNLOAD_DIR/$PROGRAM" ] ||
  fail "$ARCHIVE did not contain $PROGRAM"

mkdir -p "$INSTALL_DIR" || fail "failed to create install directory: $INSTALL_DIR"
STAGING_FILE="$(mktemp "$INSTALL_DIR/.slack-watch.tmp.XXXXXX")" ||
  fail "failed to create staging file in $INSTALL_DIR"
cp "$DOWNLOAD_DIR/$PROGRAM" "$STAGING_FILE" ||
  fail "failed to stage $PROGRAM in $INSTALL_DIR"
chmod 0755 "$STAGING_FILE" || fail "failed to make staged binary executable"
mv "$STAGING_FILE" "$INSTALL_DIR/$PROGRAM" ||
  fail "failed to install $PROGRAM into $INSTALL_DIR"
STAGING_FILE=""

printf 'installed %s %s to %s\n' "$PROGRAM" "$VERSION" "$INSTALL_DIR/$PROGRAM"
