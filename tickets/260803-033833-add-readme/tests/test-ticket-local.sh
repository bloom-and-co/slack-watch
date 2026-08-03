#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

ROOT_DIR="$(cd "$(dirname "$0")/../../.." && pwd)"
cd "$ROOT_DIR"

fail() {
  echo "distribution contract check failed: $*" >&2
  exit 1
}

assert_text() {
  local file_path="$1"
  local text="$2"
  grep -F "$text" "$file_path" >/dev/null ||
    fail "expected '$text' in $file_path"
}

bash scripts/fast-checks.sh
sh -n install.sh
bash -n scripts/build-release.sh \
  scripts/tests/test-installer.sh \
  scripts/tests/test-release-build.sh
ruby -e 'require "yaml"; ARGV.each { |file| YAML.load_file(file) }' \
  .github/workflows/ci.yml .github/workflows/release.yml

assert_text README.md 'https://raw.githubusercontent.com/bloom-and-co/slack-watch/$SLACK_WATCH_VERSION/install.sh'
assert_text README.md "curl -fsSL"
assert_text README.md "releases/latest"
assert_text README.md "SLACK_WATCH_INSTALL_DIR"
assert_text README.md "SLACK_WATCH_VERSION=v0.1.0"
assert_text README.md "slack-watch_darwin_arm64.tar.gz"
assert_text README.md "slack-watch_linux_arm64.tar.gz"
assert_text README.md "slack-watch_linux_amd64.tar.gz"
assert_text README.md '`connections:write`'
assert_text README.md '`message.channels`'
assert_text README.md '`message.groups`'
assert_text README.md '`channels:history`'
assert_text README.md '`channels:read`'
assert_text README.md '`groups:history`'
assert_text README.md '`groups:read`'
assert_text README.md '`public_channel,private_channel`'
assert_text README.md 'public/privateともBotが対象channelに参加している必要があります'
assert_text README.md 'private channelはinvite必須です'
assert_text .github/workflows/ci.yml "pull_request:"
assert_text .github/workflows/ci.yml "contents: read"
assert_text .github/workflows/release.yml 'tags:'
assert_text .github/workflows/release.yml 'contents: write'
assert_text .github/workflows/release.yml 'gh release create'

contract_failures=0

if awk '
  /^## 簡単インストール$/ { in_install = 1; next }
  in_install && /^## / { exit }
  in_install { print }
' README.md | rg '\|.*sh$' >/dev/null; then
  echo 'README installer bootstrap pipes GitHub API output directly to sh' >&2
  contract_failures=$((contract_failures + 1))
fi

if ! grep -F 'bloom-and-co/slack-watch/$SLACK_WATCH_VERSION/install.sh' README.md >/dev/null; then
  echo 'README installer bootstrap does not pin its source ref to SLACK_WATCH_VERSION' >&2
  contract_failures=$((contract_failures + 1))
fi

if awk '
  /^## 簡単インストール$/ { in_install = 1; next }
  in_install && /^## / { exit }
  in_install { print }
' README.md | rg 'gh (api|auth)|private (repository|GitHub)' >/dev/null; then
  echo 'README installer bootstrap still requires authenticated private access' >&2
  contract_failures=$((contract_failures + 1))
fi

if rg '\bgh\b' install.sh >/dev/null; then
  echo 'install.sh still depends on GitHub CLI' >&2
  contract_failures=$((contract_failures + 1))
fi

if awk '
  /^## Source build$/ { in_source_build = 1; next }
  in_source_build && /^## / { in_source_build = 0 }
  !in_source_build { print }
' README.md | grep -F './slack-watch' >/dev/null; then
  echo 'README release usage invokes ./slack-watch instead of the PATH command' >&2
  contract_failures=$((contract_failures + 1))
fi

if ! grep -F '<!-- slack-watch-bootstrap:start -->' README.md >/dev/null ||
   ! grep -F '<!-- slack-watch-bootstrap:end -->' README.md >/dev/null; then
  echo 'README executable bootstrap markers are missing' >&2
  contract_failures=$((contract_failures + 1))
fi

[ "$contract_failures" -eq 0 ] || exit 1

test_root="$(mktemp -d)"
trap 'rm -rf "$test_root"' EXIT HUP INT TERM
mkdir -p "$test_root/bin"

bootstrap_script="$test_root/bootstrap.sh"
awk '
  /<!-- slack-watch-bootstrap:start -->/ { capture = 1; next }
  /<!-- slack-watch-bootstrap:end -->/ { capture = 0 }
  capture && $0 != "```sh" && $0 != "```" { print }
' README.md >"$bootstrap_script"
sh -n "$bootstrap_script"

cat >"$test_root/bin/curl" <<'FAKE_CURL'
#!/bin/sh
printf '%s\n' "$*" >>"$FAKE_CURL_LOG"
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
    [ "$write_out" = "%{url_effective}" ] || exit 2
    printf '%s\n' \
      'https://github.com/bloom-and-co/slack-watch/releases/tag/v9.9.9'
    ;;
  https://raw.githubusercontent.com/bloom-and-co/slack-watch/*/install.sh)
    [ -n "$output" ] || exit 2
    if [ "${FAKE_CURL_FAIL:-0}" = 1 ]; then
      printf '%s\n' 'touch "$BOOTSTRAP_MARKER"' >"$output"
      exit 22
    fi
    cat >"$output" <<'FAKE_INSTALLER'
#!/bin/sh
printf '%s|%s\n' "$SLACK_WATCH_VERSION" "${SLACK_WATCH_INSTALL_DIR:-}" >"$BOOTSTRAP_MARKER"
FAKE_INSTALLER
    ;;
  *)
    exit 2
    ;;
esac
FAKE_CURL
chmod +x "$test_root/bin/curl"

export PATH="$test_root/bin:$PATH"
export FAKE_CURL_LOG="$test_root/curl.log"
export BOOTSTRAP_MARKER="$test_root/installer-ran"

if SLACK_WATCH_VERSION=v0.1.0 FAKE_CURL_FAIL=1 sh "$bootstrap_script"; then
  echo 'README installer bootstrap succeeded after a failed public fetch' >&2
  exit 1
fi
if [ -e "$BOOTSTRAP_MARKER" ]; then
  echo 'README installer bootstrap executed a partial failed response' >&2
  exit 1
fi
grep -F 'bloom-and-co/slack-watch/v0.1.0/install.sh' "$FAKE_CURL_LOG" >/dev/null

: >"$FAKE_CURL_LOG"
SLACK_WATCH_INSTALL_DIR="$test_root/install" sh "$bootstrap_script"
expected_bootstrap_result="v9.9.9|$test_root/install"
actual_bootstrap_result="$(cat "$BOOTSTRAP_MARKER")"
[ "$actual_bootstrap_result" = "$expected_bootstrap_result" ] || {
  echo "README installer bootstrap environment mismatch: $actual_bootstrap_result" >&2
  exit 1
}
grep -F 'releases/latest' "$FAKE_CURL_LOG" >/dev/null
grep -F 'bloom-and-co/slack-watch/v9.9.9/install.sh' "$FAKE_CURL_LOG" >/dev/null

uses_count="$(rg '^\s*uses:' .github/workflows | wc -l | tr -d ' ')"
[ "$uses_count" = 8 ] || fail "expected 8 pinned action uses, got $uses_count"
if rg '^\s*uses:' .github/workflows |
  rg -v 'actions/(checkout|setup-go)@[0-9a-f]{40} # v[0-9]+\.[0-9]+\.[0-9]+$'; then
  fail "workflow contains an unapproved or unpinned action"
fi

echo "distribution contract checks: 30 passed"
