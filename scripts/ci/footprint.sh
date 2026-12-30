#!/usr/bin/env bash
# Footprint checks for CI and local runs.
#
# Hard gate:
#   - static beartd size for linux/amd64 and linux/arm64 < 15,000,000 bytes
#
# Warnings by default (do not fail the job):
#   - daemon idle RSS < 30 MiB
#   - TUI cold start median < 150 ms
#
# Flip the warnings to hard gates:
#   FOOTPRINT_STRICT=1 ./scripts/ci/footprint.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

STRICT="${FOOTPRINT_STRICT:-0}"
OUT_DIR="${FOOTPRINT_OUT_DIR:-$ROOT/bin/footprint}"
mkdir -p "$OUT_DIR"

echo "== Binary size (hard gate) =="
"$ROOT/scripts/ci/check-binary-size.sh"

HOST_ARCH="$(uname -m)"
case "$HOST_ARCH" in
  x86_64|amd64) NATIVE_BIN="$OUT_DIR/beartd-linux-amd64" ;;
  aarch64|arm64) NATIVE_BIN="$OUT_DIR/beartd-linux-arm64" ;;
  *)
    echo "Unsupported host architecture for idle RSS / TUI timing: $HOST_ARCH" >&2
    exit 1
    ;;
esac

echo "== Build release TUI =="
cargo build --release --bin beart-tui
TUI_BIN="$ROOT/target/release/beart-tui"
if [[ ! -x "$TUI_BIN" ]]; then
  echo "missing release TUI binary: $TUI_BIN" >&2
  exit 1
fi

STATE_FILE="$(mktemp "${TMPDIR:-/tmp}/beart-footprint-state.XXXXXX")"
cleanup() {
  if [[ -f "$STATE_FILE" ]]; then
    # shellcheck disable=SC1090
    source "$STATE_FILE" || true
    if [[ -n "${DAEMON_PID:-}" ]] && kill -0 "$DAEMON_PID" 2>/dev/null; then
      kill -TERM "$DAEMON_PID" 2>/dev/null || true
      wait "$DAEMON_PID" 2>/dev/null || true
    fi
    if [[ -n "${WORKDIR:-}" ]]; then
      rm -rf "$WORKDIR"
    fi
    rm -f "$STATE_FILE"
  fi
}
trap cleanup EXIT

echo "== Idle RSS (warning unless FOOTPRINT_STRICT=1) =="
rss_status=0
BEARTD_BIN="$NATIVE_BIN" FOOTPRINT_STATE_FILE="$STATE_FILE" \
  "$ROOT/scripts/ci/measure-idle-rss.sh" || rss_status=$?
if (( rss_status == 1 )); then
  echo "idle RSS measurement failed" >&2
  exit 1
fi

# shellcheck disable=SC1090
source "$STATE_FILE"

echo "== TUI cold start (warning unless FOOTPRINT_STRICT=1) =="
tui_status=0
HOME="$HOME" \
XDG_CONFIG_HOME="$XDG_CONFIG_HOME" \
XDG_DATA_HOME="$XDG_DATA_HOME" \
XDG_RUNTIME_DIR="$XDG_RUNTIME_DIR" \
BEART_CONFIG="$BEART_CONFIG" \
BEART_SOCKET_PATH="$BEART_SOCKET_PATH" \
BEART_TOKEN="$BEART_TOKEN" \
  python3 "$ROOT/scripts/ci/measure-tui-cold-start.py" --binary "$TUI_BIN" || tui_status=$?
if (( tui_status == 1 )); then
  echo "TUI cold-start measurement failed" >&2
  exit 1
fi

soft_fail=0
if (( rss_status == 2 )); then
  soft_fail=1
  msg="Idle RSS exceeded the 30 MiB budget (median=${IDLE_RSS_MEDIAN_BYTES} bytes, max=${IDLE_RSS_MAX_BYTES} bytes)"
  echo "WARNING: $msg"
  if [[ -n "${GITHUB_ACTIONS:-}" ]]; then
    echo "::warning title=Idle RSS::$msg"
  fi
fi
if (( tui_status == 2 )); then
  soft_fail=1
  msg="TUI cold start median exceeded the 150 ms budget"
  echo "WARNING: $msg"
  if [[ -n "${GITHUB_ACTIONS:-}" ]]; then
    echo "::warning title=TUI cold start::$msg"
  fi
fi

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  {
    echo "### Footprint gate mode"
    echo
    if [[ "$STRICT" == "1" ]]; then
      echo "RSS and TUI checks are **hard gates** (\`FOOTPRINT_STRICT=1\`)."
    else
      echo "RSS and TUI checks are **warnings**. Set \`FOOTPRINT_STRICT=1\` to fail the job on overrun."
    fi
    echo
  } >> "$GITHUB_STEP_SUMMARY"
fi

if (( soft_fail )) && [[ "$STRICT" == "1" ]]; then
  echo "FOOTPRINT_STRICT=1: failing because a soft budget was exceeded" >&2
  exit 1
fi

echo "Footprint checks complete (strict=${STRICT})"
exit 0
