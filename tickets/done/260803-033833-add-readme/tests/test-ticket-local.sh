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
sh -n site/index.html
bash -n scripts/build-release.sh \
  scripts/tests/test-installer.sh \
  scripts/tests/test-hosted-bootstrap.sh \
  scripts/tests/test-release-build.sh
ruby -e 'require "yaml"; ARGV.each { |file| YAML.load_file(file) }' \
  .github/workflows/ci.yml .github/workflows/release.yml

assert_text README.md 'https://slack-watch.aboutme.style'
assert_text README.md 'curl --proto "=https" --tlsv1.2 -fsSL -o "$bootstrap"'
assert_text README.md '`curl slack-watch.aboutme.style | sh`'
assert_text README.md "SLACK_WATCH_INSTALL_DIR"
assert_text README.md "SLACK_WATCH_VERSION=v0.1.0"
assert_text README.md '利用者側に `gh` は不要です'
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
assert_text README.md 'slack-watch/config.yaml'
assert_text README.md '.slack-watch.yaml'
assert_text README.md 'permissionを厳密に `0600`'
assert_text README.md 'track済み `.gitignore`'
assert_text README.md 'process environmentへexportしません'
assert_text README.md 'credential fieldは許可されません'
assert_text README.md 'macOS KeychainとLinux Secret Serviceは現在未対応です'
assert_text README.md '全command/option、Slack App要件'
assert_text README.md 'AI agentがSlackの会話を読み書き'
assert_text README.md '`slack-watch update`'
assert_text README.md 'その他の無関係なsecret環境変数は`curl`やdownloadしたbootstrapへ渡しません'
assert_text README.md '## threadの進捗確認と現在の制限'
assert_text README.md '`conversations.replies`'
assert_text README.md '## 次のcommand案（未実装）'
assert_text technical-reference.md 'internal/settings'
assert_text technical-reference.md 'internal/updater'
assert_text technical-reference.md '4 entrypointの同一性'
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
' README.md | rg 'gh (api|auth)|private (repository|GitHub)' >/dev/null; then
  echo 'README installer bootstrap still requires authenticated private access' >&2
  contract_failures=$((contract_failures + 1))
fi

if awk '
  /^## 簡単インストール$/ { in_install = 1; next }
  in_install && /^## / { exit }
  in_install { print }
' README.md | rg '^curl .*\|.*sh$' >/dev/null; then
  echo 'README recommends piping the initial bootstrap fetch directly to sh' >&2
  contract_failures=$((contract_failures + 1))
fi

if rg '\bgh\b' install.sh >/dev/null; then
  echo 'install.sh still depends on GitHub CLI' >&2
  contract_failures=$((contract_failures + 1))
fi

if rg '\bgh\b' site/index.html >/dev/null; then
  echo 'hosted bootstrap depends on GitHub CLI' >&2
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

[ "$contract_failures" -eq 0 ] || exit 1

bash scripts/tests/test-hosted-bootstrap.sh

uses_count="$(rg '^\s*uses:' .github/workflows | wc -l | tr -d ' ')"
[ "$uses_count" = 8 ] || fail "expected 8 pinned action uses, got $uses_count"
if rg '^\s*uses:' .github/workflows |
  rg -v 'actions/(checkout|setup-go)@[0-9a-f]{40} # v[0-9]+\.[0-9]+\.[0-9]+$'; then
  fail "workflow contains an unapproved or unpinned action"
fi

echo "distribution contract checks: 52 passed"
