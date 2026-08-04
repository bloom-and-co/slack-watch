#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
BOOTSTRAP="$ROOT_DIR/site/index.html"
TEST_ROOT="$(mktemp -d)"
trap 'rm -rf "$TEST_ROOT"' EXIT

PASS_COUNT=0

fail() {
  echo "hosted bootstrap test failed: $*" >&2
  exit 1
}

make_fake_commands() {
  local case_dir="$1"
  mkdir -p "$case_dir/bin"

  cat >"$case_dir/bin/curl" <<'FAKE_CURL'
#!/bin/sh
printf '%s\n' "$*" >>"$FAKE_CURL_LOG"
output=
write_out=
url=
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o|--output) output="$2"; shift 2 ;;
    -w|--write-out) write_out="$2"; shift 2 ;;
    -*) shift ;;
    *) url="$1"; shift ;;
  esac
done

case "$url" in
  https://github.com/bloom-and-co/slack-watch/releases/latest)
    [ "${FAKE_LATEST_FAIL:-0}" = 0 ] || exit 22
    [ "$write_out" = "%{url_effective}" ] || exit 2
    if [ "${FAKE_LATEST_INVALID:-0}" = 1 ]; then
      printf '%s\n' 'https://example.com/not-a-release'
    else
      printf '%s\n' 'https://github.com/bloom-and-co/slack-watch/releases/tag/v9.9.9'
    fi
    ;;
  https://raw.githubusercontent.com/bloom-and-co/slack-watch/*/install.sh)
    [ -n "$output" ] || exit 2
    if [ "${FAKE_INSTALLER_FAIL:-0}" = 1 ]; then
      printf '%s\n' '#!/bin/sh' 'printf partial >"$BOOTSTRAP_MARKER"' >"$output"
      exit 22
    fi
    if [ "${FAKE_INSTALLER_EMPTY:-0}" = 1 ]; then
      : >"$output"
      exit 0
    fi
    if [ "${FAKE_INSTALLER_EXIT:-0}" = 1 ]; then
      printf '%s\n' '#!/bin/sh' 'exit 42' >"$output"
      exit 0
    fi
    cat >"$output" <<'INSTALLER'
#!/bin/sh
printf '%s|%s\n' "$SLACK_WATCH_VERSION" "${SLACK_WATCH_INSTALL_DIR:-}" >"$BOOTSTRAP_MARKER"
INSTALLER
    ;;
  *) exit 2 ;;
esac
FAKE_CURL

  cat >"$case_dir/bin/gh" <<'FAKE_GH'
#!/bin/sh
printf '%s\n' "$*" >>"$FAKE_GH_LOG"
exit 97
FAKE_GH
  chmod +x "$case_dir/bin/curl" "$case_dir/bin/gh"
}

run_bootstrap() {
  local case_dir="$1"
  shift
  mkdir -p "$case_dir/tmp"
  : >"$case_dir/curl.log"
  : >"$case_dir/gh.log"
  make_fake_commands "$case_dir"
  env \
    PATH="$case_dir/bin:$PATH" \
    FAKE_CURL_LOG="$case_dir/curl.log" \
    FAKE_GH_LOG="$case_dir/gh.log" \
    BOOTSTRAP_MARKER="$case_dir/installer-ran" \
    TMPDIR="$case_dir/tmp" \
    "$@" \
    sh "$BOOTSTRAP" >"$case_dir/stdout" 2>"$case_dir/stderr"
}

test_latest_is_resolved_once_and_pinned() {
  local case_dir="$TEST_ROOT/latest"
  run_bootstrap "$case_dir" SLACK_WATCH_INSTALL_DIR="$case_dir/install"

  [ "$(grep -c 'releases/latest' "$case_dir/curl.log")" -eq 1 ] ||
    fail "latest release was not resolved exactly once"
  grep -F 'bloom-and-co/slack-watch/v9.9.9/install.sh' "$case_dir/curl.log" >/dev/null ||
    fail "installer was not pinned to the resolved tag"
  [ "$(grep -c -- '-fsSL' "$case_dir/curl.log")" -eq 2 ] ||
    fail "bootstrap did not require fail-fast redirected HTTPS fetches"
  [ "$(cat "$case_dir/installer-ran")" = "v9.9.9|$case_dir/install" ] ||
    fail "resolved version or install directory was not propagated"
  [ ! -s "$case_dir/gh.log" ] || fail "bootstrap invoked gh"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_version_override_skips_latest() {
  local case_dir="$TEST_ROOT/version"
  run_bootstrap "$case_dir" SLACK_WATCH_VERSION=v0.1.0

  ! grep -F 'releases/latest' "$case_dir/curl.log" >/dev/null ||
    fail "version override queried latest"
  grep -F 'bloom-and-co/slack-watch/v0.1.0/install.sh' "$case_dir/curl.log" >/dev/null ||
    fail "version override did not pin installer"
  [ "$(cat "$case_dir/installer-ran")" = 'v0.1.0|' ] ||
    fail "version override was not propagated"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_latest_fetch_failure_does_not_execute() {
  local case_dir="$TEST_ROOT/latest-failure"
  if run_bootstrap "$case_dir" FAKE_LATEST_FAIL=1; then
    fail "latest fetch failure unexpectedly succeeded"
  fi
  [ ! -e "$case_dir/installer-ran" ] || fail "latest fetch failure executed installer"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_invalid_latest_redirect_does_not_execute() {
  local case_dir="$TEST_ROOT/invalid-latest"
  if run_bootstrap "$case_dir" FAKE_LATEST_INVALID=1; then
    fail "invalid latest redirect unexpectedly succeeded"
  fi
  [ ! -e "$case_dir/installer-ran" ] || fail "invalid latest redirect executed installer"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_partial_installer_fetch_does_not_execute() {
  local case_dir="$TEST_ROOT/partial-installer"
  if run_bootstrap "$case_dir" FAKE_INSTALLER_FAIL=1; then
    fail "partial installer fetch unexpectedly succeeded"
  fi
  [ ! -e "$case_dir/installer-ran" ] || fail "partial installer fetch executed installer"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_invalid_version_does_not_fetch_installer() {
  local case_dir="$TEST_ROOT/invalid-version"
  if run_bootstrap "$case_dir" SLACK_WATCH_VERSION='v0.1.0;exit'; then
    fail "invalid version unexpectedly succeeded"
  fi
  [ ! -e "$case_dir/installer-ran" ] || fail "invalid version executed installer"
  [ ! -s "$case_dir/curl.log" ] || fail "invalid version made a network request"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_empty_installer_does_not_succeed() {
  local case_dir="$TEST_ROOT/empty-installer"
  if run_bootstrap "$case_dir" FAKE_INSTALLER_EMPTY=1; then
    fail "empty installer unexpectedly succeeded"
  fi
  [ ! -e "$case_dir/installer-ran" ] || fail "empty installer executed"
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_installer_failure_is_propagated_and_cleaned() {
  local case_dir="$TEST_ROOT/installer-exit"
  local status=0
  run_bootstrap "$case_dir" FAKE_INSTALLER_EXIT=1 || status=$?
  [ "$status" -eq 42 ] || fail "installer exit status was not propagated: $status"
  if find "$case_dir/tmp" -name 'slack-watch-bootstrap.*' -print | grep . >/dev/null; then
    fail "bootstrap left a temporary installer after child failure"
  fi
  PASS_COUNT=$((PASS_COUNT + 1))
}

test_truncated_bootstrap_does_not_execute() {
  local case_dir="$TEST_ROOT/truncated"
  mkdir -p "$case_dir/tmp"
  : >"$case_dir/curl.log"
  : >"$case_dir/gh.log"
  make_fake_commands "$case_dir"
  if sed '$d' "$BOOTSTRAP" | env \
    PATH="$case_dir/bin:$PATH" \
    FAKE_CURL_LOG="$case_dir/curl.log" \
    FAKE_GH_LOG="$case_dir/gh.log" \
    BOOTSTRAP_MARKER="$case_dir/installer-ran" \
    TMPDIR="$case_dir/tmp" \
    sh 2>"$case_dir/stderr"; then
    fail "truncated bootstrap unexpectedly succeeded"
  fi
  [ ! -e "$case_dir/installer-ran" ] || fail "truncated bootstrap executed installer"
  [ ! -s "$case_dir/curl.log" ] || fail "truncated bootstrap made a network request"
  PASS_COUNT=$((PASS_COUNT + 1))
}

sh -n "$BOOTSTRAP"
test_latest_is_resolved_once_and_pinned
test_version_override_skips_latest
test_latest_fetch_failure_does_not_execute
test_invalid_latest_redirect_does_not_execute
test_partial_installer_fetch_does_not_execute
test_invalid_version_does_not_fetch_installer
test_empty_installer_does_not_succeed
test_installer_failure_is_propagated_and_cleaned
test_truncated_bootstrap_does_not_execute

printf 'hosted bootstrap: %d passed\n' "$PASS_COUNT"
