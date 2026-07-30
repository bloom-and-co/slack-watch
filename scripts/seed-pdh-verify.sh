#!/usr/bin/env bash
# seed-pdh-verify.sh — Local-only seed hook for PDH verify / human-review.
#
# Copy to scripts/seed-pdh-verify.sh and edit for the project.
# Keep this script reproducible and local-only. Do not touch production or
# remote data from this hook.
set -euo pipefail

echo "No local seed is required for the current CLI-only slack-watch surface."
