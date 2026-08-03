#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
TEST_ROOT="$(mktemp -d)"
trap 'rm -rf "$TEST_ROOT"' EXIT

PASS_COUNT=0

fail() {
  echo "installer test failed: $*" >&2
  exit 1
}

assert_contains() {
  local file="$1"
  local expected="$2"
  if ! grep -F "$expected" "$file" >/dev/null; then
    fail "expected '$expected' in $file"
  fi
}

checksum_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

apply_fake_command() {
  local path="$1"
  local body="$2"
  printf '%s\n' "$body" >"$path"
  chmod +x "$path"
}

make_fake_commands() {
  local bin_dir="$1"
  mkdir -p "$bin_dir"

  apply_fake_command "$bin_dir/uname" '#!/bin/sh
case "$1" in
  -s) printf "%s\n" "$FAKE_UNAME_S" ;;
  -m) printf "%s\n" "$FAKE_UNAME_M" ;;
  *) exit 2 ;;
esac'

  apply_fake_command "$bin_dir/curl" '#!/bin/sh
printf "%s\n" "$*" >>"$FAKE_CURL_LOG"
output=
write_out=
url=
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o|--output)
      output="$2"
      shift 2
      ;;
    -w|--write-out)
      write_out="$2"
      shift 2
      ;;
    -*)
      shift
      ;;
    *)
      url="$1"
      shift
      ;;
  esac
done

case "$url" in
  https://github.com/bloom-and-co/slack-watch/releases/latest)
    if [ "${FAKE_LATEST_FAIL:-0}" = 1 ]; then
      exit 22
    fi
    [ -z "$output" ] || : >"$output"
    [ "$write_out" = "%{url_effective}" ] || exit 2
    printf "%s\n" \
      "https://github.com/bloom-and-co/slack-watch/releases/tag/$FAKE_RELEASE_VERSION"
    ;;
  https://github.com/bloom-and-co/slack-watch/releases/download/*/*)
    [ -n "$output" ] || exit 2
    asset="${url##*/}"
    if [ "${FAKE_DOWNLOAD_FAIL:-0}" = 1 ]; then
      printf "partial download\n" >"$output"
      exit 22
    fi
    cp "$FAKE_RELEASE_DIR/$asset" "$output"
    ;;
  *)
    exit 2
    ;;
esac'

  apply_fake_command "$bin_dir/gh" '#!/bin/sh
printf "%s\n" "$*" >>"$FAKE_GH_LOG"
exit 97'

  apply_fake_command "$bin_dir/mv" '#!/bin/sh
printf "%s\t%s\n" "$1" "$2" >>"$FAKE_MV_LOG"
exec /bin/mv "$@"'
}

make_release_fixture() {
  local release_dir="$1"
  local platform="$2"
  local archive="slack-watch_${platform}.tar.gz"
  local payload_dir="$TEST_ROOT/payload-$platform"
  mkdir -p "$release_dir" "$payload_dir"
  printf '#!/bin/sh\nprintf "fixture %s\\n"\n' "$platform" >"$payload_dir/slack-watch"
  chmod +x "$payload_dir/slack-watch"
  tar -czf "$release_dir/$archive" -C "$payload_dir" slack-watch
  printf '%s  %s\n' "$(checksum_file "$release_dir/$archive")" "$archive" \
    >>"$release_dir/checksums.txt"
}

run_installer() {
  local case_dir="$1"
  shift
  mkdir -p "$case_dir/home" "$case_dir/install"
  : >"$case_dir/curl.log"
  : >"$case_dir/gh.log"
  : >"$case_dir/mv.log"
  env \
    PATH="$case_dir/bin:$PATH" \
    HOME="$case_dir/home" \
    SLACK_WATCH_INSTALL_DIR="$case_dir/install" \
    FAKE_CURL_LOG="$case_dir/curl.log" \
    FAKE_GH_LOG="$case_dir/gh.log" \
    FAKE_MV_LOG="$case_dir/mv.log" \
    FAKE_RELEASE_DIR="$case_dir/release" \
    FAKE_RELEASE_VERSION="v9.9.9" \
    "$@" \
    sh "$ROOT_DIR/install.sh" >"$case_dir/stdout" 2>"$case_dir/stderr"
}

run_installer_with_default_directory() {
  local case_dir="$1"
  shift
  mkdir -p "$case_dir/home"
  : >"$case_dir/curl.log"
  : >"$case_dir/gh.log"
  : >"$case_dir/mv.log"
  env \
    PATH="$case_dir/bin:$PATH" \
    HOME="$case_dir/home" \
    FAKE_CURL_LOG="$case_dir/curl.log" \
    FAKE_GH_LOG="$case_dir/gh.log" \
    FAKE_MV_LOG="$case_dir/mv.log" \
    FAKE_RELEASE_DIR="$case_dir/release" \
    FAKE_RELEASE_VERSION="v9.9.9" \
    "$@" \
    sh "$ROOT_DIR/install.sh" >"$case_dir/stdout" 2>"$case_dir/stderr"
}

test_supported_platforms_custom_directory_and_atomic_install() {
  local case_name os machine platform case_dir source_path target_path
  while read -r case_name os machine platform; do
    case_dir="$TEST_ROOT/$case_name"
    mkdir -p "$case_dir/release"
    make_fake_commands "$case_dir/bin"
    make_release_fixture "$case_dir/release" "$platform"

    run_installer "$case_dir" FAKE_UNAME_S="$os" FAKE_UNAME_M="$machine"

    [ -x "$case_dir/install/slack-watch" ] || fail "$platform binary was not installed"
    assert_contains "$case_dir/curl.log" \
      "releases/download/v9.9.9/slack-watch_${platform}.tar.gz"
    assert_contains "$case_dir/curl.log" "releases/download/v9.9.9/checksums.txt"
    [ ! -s "$case_dir/gh.log" ] || fail "$platform installer invoked gh"
    IFS=$'\t' read -r source_path target_path <"$case_dir/mv.log"
    [ "$(dirname "$source_path")" = "$(dirname "$target_path")" ] ||
      fail "$platform final rename was not within one directory"
    if find "$case_dir/install" -name '.slack-watch.tmp.*' -print | grep . >/dev/null; then
      fail "$platform left a staging file"
    fi
  done <<'CASES'
darwin-arm64 Darwin arm64 darwin_arm64
linux-arm64 Linux aarch64 linux_arm64
linux-amd64 Linux x86_64 linux_amd64
CASES
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_default_install_directory() {
  local case_dir="$TEST_ROOT/default-directory"
  mkdir -p "$case_dir/release"
  make_fake_commands "$case_dir/bin"
  make_release_fixture "$case_dir/release" darwin_arm64

  run_installer_with_default_directory "$case_dir" \
    FAKE_UNAME_S=Darwin \
    FAKE_UNAME_M=arm64

  [ -x "$case_dir/home/.local/bin/slack-watch" ] ||
    fail "binary was not installed to HOME/.local/bin by default"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_version_override() {
  local case_dir="$TEST_ROOT/version"
  mkdir -p "$case_dir/release"
  make_fake_commands "$case_dir/bin"
  make_release_fixture "$case_dir/release" darwin_arm64

  run_installer "$case_dir" \
    FAKE_UNAME_S=Darwin \
    FAKE_UNAME_M=arm64 \
    SLACK_WATCH_VERSION=v0.1.0

  assert_contains "$case_dir/curl.log" \
    "releases/download/v0.1.0/slack-watch_darwin_arm64.tar.gz"
  if grep -F "releases/latest" "$case_dir/curl.log" >/dev/null; then
    fail "version override unexpectedly queried the latest release"
  fi
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_latest_version_resolution() {
  local case_dir="$TEST_ROOT/latest"
  mkdir -p "$case_dir/release"
  make_fake_commands "$case_dir/bin"
  make_release_fixture "$case_dir/release" darwin_arm64

  run_installer "$case_dir" FAKE_UNAME_S=Darwin FAKE_UNAME_M=arm64

  assert_contains "$case_dir/curl.log" \
    "https://github.com/bloom-and-co/slack-watch/releases/latest"
  assert_contains "$case_dir/curl.log" \
    "releases/download/v9.9.9/slack-watch_darwin_arm64.tar.gz"
  assert_contains "$case_dir/stdout" "installed slack-watch v9.9.9"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_unsupported_platform() {
  local case_dir="$TEST_ROOT/unsupported"
  mkdir -p "$case_dir/release"
  make_fake_commands "$case_dir/bin"

  if run_installer "$case_dir" FAKE_UNAME_S=FreeBSD FAKE_UNAME_M=amd64; then
    fail "unsupported platform unexpectedly succeeded"
  fi
  assert_contains "$case_dir/stderr" "unsupported platform: FreeBSD/amd64"
  [ ! -s "$case_dir/curl.log" ] || fail "unsupported platform attempted a download"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_checksum_mismatch_preserves_existing_binary() {
  local case_dir="$TEST_ROOT/checksum"
  mkdir -p "$case_dir/release" "$case_dir/install"
  make_fake_commands "$case_dir/bin"
  make_release_fixture "$case_dir/release" darwin_arm64
  printf '%064d  slack-watch_darwin_arm64.tar.gz\n' 0 >"$case_dir/release/checksums.txt"
  printf 'existing\n' >"$case_dir/install/slack-watch"

  if run_installer "$case_dir" FAKE_UNAME_S=Darwin FAKE_UNAME_M=arm64; then
    fail "checksum mismatch unexpectedly succeeded"
  fi
  assert_contains "$case_dir/stderr" "checksum mismatch"
  [ "$(cat "$case_dir/install/slack-watch")" = existing ] ||
    fail "checksum mismatch replaced the existing binary"
  [ ! -s "$case_dir/mv.log" ] || fail "checksum mismatch reached the final rename"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_partial_download_failure_preserves_existing_binary() {
  local case_dir="$TEST_ROOT/download"
  mkdir -p "$case_dir/release" "$case_dir/install"
  make_fake_commands "$case_dir/bin"
  make_release_fixture "$case_dir/release" darwin_arm64
  printf 'existing\n' >"$case_dir/install/slack-watch"

  if run_installer "$case_dir" \
    FAKE_UNAME_S=Darwin \
    FAKE_UNAME_M=arm64 \
    FAKE_DOWNLOAD_FAIL=1; then
    fail "partial download failure unexpectedly succeeded"
  fi
  assert_contains "$case_dir/stderr" "failed to download"
  [ "$(cat "$case_dir/install/slack-watch")" = existing ] ||
    fail "partial download replaced the existing binary"
  [ ! -s "$case_dir/mv.log" ] || fail "partial download reached the final rename"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_archive_validation_preserves_existing_binary() {
  local case_dir="$TEST_ROOT/archive"
  local payload_dir="$case_dir/invalid-payload"
  local archive="$case_dir/release/slack-watch_darwin_arm64.tar.gz"
  mkdir -p "$case_dir/release" "$case_dir/install" "$payload_dir"
  make_fake_commands "$case_dir/bin"
  printf 'new\n' >"$payload_dir/slack-watch"
  printf 'extra\n' >"$payload_dir/unexpected"
  tar -czf "$archive" -C "$payload_dir" slack-watch unexpected
  printf '%s  %s\n' "$(checksum_file "$archive")" "$(basename "$archive")" \
    >"$case_dir/release/checksums.txt"
  printf 'existing\n' >"$case_dir/install/slack-watch"

  if run_installer "$case_dir" FAKE_UNAME_S=Darwin FAKE_UNAME_M=arm64; then
    fail "multi-file archive unexpectedly succeeded"
  fi
  assert_contains "$case_dir/stderr" "must contain only slack-watch"
  [ "$(cat "$case_dir/install/slack-watch")" = existing ] ||
    fail "invalid archive replaced the existing binary"
  [ ! -s "$case_dir/mv.log" ] || fail "invalid archive reached the final rename"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_invalid_latest_version_is_rejected() {
  local case_dir="$TEST_ROOT/invalid-latest"
  mkdir -p "$case_dir/release"
  make_fake_commands "$case_dir/bin"

  if run_installer "$case_dir" \
    FAKE_UNAME_S=Darwin \
    FAKE_UNAME_M=arm64 \
    FAKE_RELEASE_VERSION='main;unexpected'; then
    fail "invalid latest version unexpectedly succeeded"
  fi
  assert_contains "$case_dir/stderr" "invalid version"
  if grep -F "releases/download" "$case_dir/curl.log" >/dev/null; then
    fail "invalid latest version attempted an asset download"
  fi
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_supported_platforms_custom_directory_and_atomic_install
test_default_install_directory
test_version_override
test_latest_version_resolution
test_unsupported_platform
test_checksum_mismatch_preserves_existing_binary
test_partial_download_failure_preserves_existing_binary
test_archive_validation_preserves_existing_binary
test_invalid_latest_version_is_rejected

echo "installer tests: $PASS_COUNT passed"
