#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
TEST_ROOT="$(mktemp -d)"
trap 'rm -rf "$TEST_ROOT"' EXIT

checksum_check() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c checksums.txt
  else
    shasum -a 256 -c checksums.txt
  fi
}

assert_file_contains() {
  local file_path="$1"
  local pattern="$2"
  if ! grep -E "$pattern" "$file_path" >/dev/null; then
    echo "release build test failed: expected $pattern in $file_path" >&2
    exit 1
  fi
}

OUTPUT_DIR="$TEST_ROOT/dist"
"$ROOT_DIR/scripts/build-release.sh" v0.1.0 "$OUTPUT_DIR"

expected_files='checksums.txt
slack-watch_darwin_arm64.tar.gz
slack-watch_linux_amd64.tar.gz
slack-watch_linux_arm64.tar.gz'
actual_files="$(find "$OUTPUT_DIR" -maxdepth 1 -type f -exec basename {} \; | sort)"
[ "$actual_files" = "$expected_files" ] || {
  echo "release build test failed: unexpected output files" >&2
  printf 'expected:\n%s\nactual:\n%s\n' "$expected_files" "$actual_files" >&2
  exit 1
}

(
  cd "$OUTPUT_DIR"
  checksum_check
)

while read -r platform file_pattern; do
  archive="$OUTPUT_DIR/slack-watch_$platform.tar.gz"
  listing="$(tar -tzf "$archive")"
  [ "$listing" = slack-watch ] || {
    echo "release build test failed: $archive contains '$listing'" >&2
    exit 1
  }
  extract_dir="$TEST_ROOT/extract-$platform"
  mkdir -p "$extract_dir"
  tar -xzf "$archive" -C "$extract_dir"
  [ -x "$extract_dir/slack-watch" ] || {
    echo "release build test failed: $platform binary is not executable" >&2
    exit 1
  }
  file "$extract_dir/slack-watch" >"$extract_dir/file.txt"
  assert_file_contains "$extract_dir/file.txt" "$file_pattern"
done <<'TARGETS'
darwin_arm64 Mach-O 64-bit executable arm64
linux_arm64 ELF 64-bit.*ARM aarch64
linux_amd64 ELF 64-bit.*x86-64
TARGETS

echo "release build tests: 3 archives passed"
