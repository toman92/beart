#!/usr/bin/env bash
# Build static beartd for linux/amd64 and linux/arm64 and fail if either
# is not under the 15,000,000 byte budget from docs/testing.md.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

LIMIT_BYTES="${BEARTD_SIZE_LIMIT_BYTES:-15000000}"
OUT_DIR="${FOOTPRINT_OUT_DIR:-$ROOT/bin/footprint}"
mkdir -p "$OUT_DIR"

build_one() {
  local arch="$1"
  local out="$OUT_DIR/beartd-linux-${arch}"
  echo "Building static beartd for linux/${arch} -> ${out}"
  GOFLAGS=-trimpath GOOS=linux GOARCH="$arch" CGO_ENABLED=0 \
    go build -ldflags='-s -w' -o "$out" ./cmd/beartd/
  local size
  size="$(wc -c < "$out" | tr -d ' ')"
  echo "beartd linux/${arch}: ${size} bytes (limit ${LIMIT_BYTES})"
  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    {
      echo "### beartd linux/${arch}"
      echo
      echo "- Size: **${size}** bytes"
      echo "- Limit: ${LIMIT_BYTES} bytes"
      echo
    } >> "$GITHUB_STEP_SUMMARY"
  fi
  if (( size >= LIMIT_BYTES )); then
    echo "ERROR: beartd linux/${arch} is ${size} bytes, not under ${LIMIT_BYTES}" >&2
    return 1
  fi
}

fail=0
build_one amd64 || fail=1
build_one arm64 || fail=1
exit "$fail"
