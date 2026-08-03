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

assert_binary_format() {
  local file_path="$1"
  local platform="$2"

  case "$platform" in
    darwin_arm64)
      assert_file_contains "$file_path" 'Mach-O 64-bit'
      assert_file_contains "$file_path" 'arm64'
      ;;
    linux_arm64)
      assert_file_contains "$file_path" 'ELF 64-bit'
      assert_file_contains "$file_path" 'ARM aarch64'
      ;;
    linux_amd64)
      assert_file_contains "$file_path" 'ELF 64-bit'
      assert_file_contains "$file_path" 'x86-64'
      ;;
    *)
      echo "release build test failed: unsupported test platform $platform" >&2
      exit 1
      ;;
  esac
}

ubuntu_darwin_file_output="$TEST_ROOT/ubuntu-darwin-file.txt"
printf '%s\n' 'slack-watch: Mach-O 64-bit arm64 executable, flags:<NOUNDEFS|DYLDLINK|TWOLEVEL|PIE>' \
  >"$ubuntu_darwin_file_output"
assert_binary_format "$ubuntu_darwin_file_output" darwin_arm64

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

while read -r platform; do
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
  assert_binary_format "$extract_dir/file.txt" "$platform"
done <<'TARGETS'
darwin_arm64
linux_arm64
linux_amd64
TARGETS

echo "release build tests: 3 archives passed"
