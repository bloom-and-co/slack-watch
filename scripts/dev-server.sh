#!/usr/bin/env bash
# dev-server.sh — PDH verify / human-review local dev server entrypoint.
#
# Copy to scripts/dev-server.sh and edit for the project.
# Required common options:
#   --seed          Reset local state and run scripts/seed-pdh-verify.sh before start.
#   --port PORT     Use a fixed local port. If omitted, choose an available port.
#   --persist-to D  Optional project-specific local persistence path.
#   --no-localhost  Expose a non-localhost review URL using the project's safe method.
set -euo pipefail

show_help() {
  cat <<'USAGE'
Usage: ./scripts/dev-server.sh [--seed] [--port PORT] [--persist-to DIR] [--no-localhost]

slack-watch is a CLI project and has no dev server by default.
This helper exists for PDH compatibility. It succeeds after optional local seed.
USAGE
}

seed=false
port=""
persist_to=""
no_localhost=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --seed)
      seed=true
      shift
      ;;
    --port)
      port="${2:-}"
      if [[ -z "$port" ]]; then
        echo "Missing value for --port" >&2
        exit 2
      fi
      shift 2
      ;;
    --persist-to)
      persist_to="${2:-}"
      if [[ -z "$persist_to" ]]; then
        echo "Missing value for --persist-to" >&2
        exit 2
      fi
      shift 2
      ;;
    --no-localhost)
      no_localhost=true
      shift
      ;;
    -h|--help)
      show_help
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      show_help >&2
      exit 2
      ;;
  esac
done

if [[ -z "$port" ]]; then
  port="$((20000 + (RANDOM % 20000)))"
fi

if $seed; then
  ./scripts/seed-pdh-verify.sh
fi

cat <<MSG
slack-watch has no dev server surface.

Parsed options:
  port: $port
  persist_to: ${persist_to:-<not set>}
  no_localhost: $no_localhost
  seed: $seed
MSG
