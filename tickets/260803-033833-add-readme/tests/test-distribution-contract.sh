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

assert_text README.md "repos/bloom-and-co/slack-watch/contents/install.sh"
assert_text README.md "SLACK_WATCH_INSTALL_DIR"
assert_text README.md "SLACK_WATCH_VERSION=v0.1.0"
assert_text README.md "slack-watch_darwin_arm64.tar.gz"
assert_text README.md "slack-watch_linux_arm64.tar.gz"
assert_text README.md "slack-watch_linux_amd64.tar.gz"
assert_text .github/workflows/ci.yml "pull_request:"
assert_text .github/workflows/ci.yml "contents: read"
assert_text .github/workflows/release.yml 'tags:'
assert_text .github/workflows/release.yml 'contents: write'
assert_text .github/workflows/release.yml 'gh release create'

uses_count="$(rg '^\s*uses:' .github/workflows | wc -l | tr -d ' ')"
[ "$uses_count" = 8 ] || fail "expected 8 pinned action uses, got $uses_count"
if rg '^\s*uses:' .github/workflows |
  rg -v 'actions/(checkout|setup-go)@[0-9a-f]{40} # v[0-9]+\.[0-9]+\.[0-9]+$'; then
  fail "workflow contains an unapproved or unpinned action"
fi

echo "distribution contract checks: 12 passed"
