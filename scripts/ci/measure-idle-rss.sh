#!/usr/bin/env bash
# Start a real beartd against a temporary HOME/config/data/socket, wait until
# it is ready and idle, then sample VmRSS from /proc/<pid>/status.
# Never touches the caller's real Beart data.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BUDGET_BYTES="${IDLE_RSS_BUDGET_BYTES:-$((30 * 1024 * 1024))}"
SAMPLES="${IDLE_RSS_SAMPLES:-7}"
IDLE_SECONDS="${IDLE_RSS_IDLE_SECONDS:-2}"
SAMPLE_INTERVAL="${IDLE_RSS_SAMPLE_INTERVAL:-0.4}"
READY_TIMEOUT="${IDLE_RSS_READY_TIMEOUT:-15}"
BEARTD_BIN="${BEARTD_BIN:-}"
STATE_FILE="${FOOTPRINT_STATE_FILE:-}"

if [[ -z "$BEARTD_BIN" ]]; then
  echo "BEARTD_BIN is required" >&2
  exit 1
fi
if [[ ! -x "$BEARTD_BIN" ]]; then
  echo "beartd binary is not executable: $BEARTD_BIN" >&2
  exit 1
fi

WORKDIR="$(mktemp -d "${TMPDIR:-/tmp}/beart-footprint-rss.XXXXXX")"
cleanup_workdir=1
DAEMON_PID=""

stop_daemon() {
  if [[ -n "${DAEMON_PID}" ]] && kill -0 "$DAEMON_PID" 2>/dev/null; then
    kill -TERM "$DAEMON_PID" 2>/dev/null || true
    for _ in $(seq 1 20); do
      if ! kill -0 "$DAEMON_PID" 2>/dev/null; then
        break
      fi
      sleep 0.1
    done
    if kill -0 "$DAEMON_PID" 2>/dev/null; then
      kill -KILL "$DAEMON_PID" 2>/dev/null || true
    fi
    wait "$DAEMON_PID" 2>/dev/null || true
  fi
}

on_exit() {
  if [[ "${KEEP_DAEMON:-0}" != "1" ]]; then
    stop_daemon
    if [[ "$cleanup_workdir" == "1" ]]; then
      rm -rf "$WORKDIR"
    fi
  fi
}
trap on_exit EXIT

# Isolate every XDG path so a live personal daemon is never contacted.
export HOME="$WORKDIR/home"
export XDG_CONFIG_HOME="$HOME/.config"
export XDG_DATA_HOME="$HOME/.local/share"
export XDG_RUNTIME_DIR="$WORKDIR/run"
export BEART_CONFIG="$XDG_CONFIG_HOME/local-tracker/config.toml"
unset BEART_REMOTE BEART_AGENT_TOKEN BEART_TOKEN BEART_SOCKET_PATH || true

mkdir -p "$HOME" "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_RUNTIME_DIR"
chmod 700 "$HOME" "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_RUNTIME_DIR"

DATA_DIR="$XDG_DATA_HOME/local-tracker"
SOCKET_PATH="$XDG_RUNTIME_DIR/local-tracker/core.sock"

echo "Initializing isolated beartd under $WORKDIR"
"$BEARTD_BIN" init --data-dir "$DATA_DIR" >"$WORKDIR/init.log" 2>&1

# Rewrite socket_path in case init resolved a host runtime dir.
python3 - "$BEART_CONFIG" "$SOCKET_PATH" "$DATA_DIR" <<'PY'
import pathlib, sys
cfg_path, socket_path, data_dir = sys.argv[1:]
text = pathlib.Path(cfg_path).read_text()
out = []
section = ""
for line in text.splitlines():
    stripped = line.strip()
    if stripped.startswith("[") and stripped.endswith("]"):
        section = stripped[1:-1].strip()
        out.append(line)
        continue
    if section == "daemon" and stripped.startswith("socket_path"):
        out.append(f'socket_path = "{socket_path}"')
        continue
    if section == "daemon" and stripped.startswith("data_dir"):
        out.append(f'data_dir = "{data_dir}"')
        continue
    out.append(line)
pathlib.Path(cfg_path).write_text("\n".join(out) + "\n")
PY

LOG_FILE="$WORKDIR/beartd.log"
echo "Starting $BEARTD_BIN daemon"
"$BEARTD_BIN" daemon >"$LOG_FILE" 2>&1 &
DAEMON_PID=$!

ready=0
deadline=$((SECONDS + READY_TIMEOUT))
while (( SECONDS < deadline )); do
  if ! kill -0 "$DAEMON_PID" 2>/dev/null; then
    echo "beartd exited before becoming ready" >&2
    sed -E 's/bt_[A-Za-z0-9._-]+/bt_[REDACTED]/g' "$LOG_FILE" >&2 || true
    exit 1
  fi
  if python3 - "$SOCKET_PATH" <<'PY'
import socket, sys
path = sys.argv[1]
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s.settimeout(0.2)
try:
    s.connect(path)
except OSError:
    sys.exit(1)
else:
    sys.exit(0)
finally:
    s.close()
PY
  then
    ready=1
    break
  fi
  sleep 0.1
done

if [[ "$ready" != "1" ]]; then
  echo "timed out waiting for beartd socket $SOCKET_PATH" >&2
  sed -E 's/bt_[A-Za-z0-9._-]+/bt_[REDACTED]/g' "$LOG_FILE" >&2 || true
  exit 1
fi

echo "beartd ready (pid $DAEMON_PID); idling ${IDLE_SECONDS}s"
sleep "$IDLE_SECONDS"

read_rss_kb() {
  awk '/^VmRSS:/ { print $2 }' "/proc/${DAEMON_PID}/status"
}

samples=()
for i in $(seq 1 "$SAMPLES"); do
  if ! kill -0 "$DAEMON_PID" 2>/dev/null; then
    echo "beartd exited during RSS sampling" >&2
    exit 1
  fi
  kb="$(read_rss_kb)"
  if [[ -z "$kb" ]]; then
    echo "failed to read VmRSS for pid $DAEMON_PID" >&2
    exit 1
  fi
  samples+=("$kb")
  echo "sample ${i}/${SAMPLES}: VmRSS=${kb} kB"
  if (( i < SAMPLES )); then
    sleep "$SAMPLE_INTERVAL"
  fi
done

# Median and max of the kB samples.
sorted="$(printf '%s\n' "${samples[@]}" | sort -n)"
max_kb="$(printf '%s\n' "$sorted" | tail -n1)"
median_kb="$(printf '%s\n' "$sorted" | awk -v n="$SAMPLES" 'NR==int((n+1)/2){print}')"
max_bytes=$((max_kb * 1024))
median_bytes=$((median_kb * 1024))

echo "idle RSS median: ${median_kb} kB (${median_bytes} bytes)"
echo "idle RSS max:    ${max_kb} kB (${max_bytes} bytes)"
echo "idle RSS budget: ${BUDGET_BYTES} bytes"

over=0
if (( median_bytes > BUDGET_BYTES || max_bytes > BUDGET_BYTES )); then
  over=1
fi

if [[ -n "$STATE_FILE" ]]; then
  TOKEN="$(python3 - "$BEART_CONFIG" <<'PY'
import pathlib, sys, tomllib
data = tomllib.loads(pathlib.Path(sys.argv[1]).read_text())
token = data.get("security", {}).get("user_token", "")
if not token:
    raise SystemExit("user_token missing from config")
print(token)
PY
)"
  umask 077
  {
    printf 'WORKDIR=%q\n' "$WORKDIR"
    printf 'HOME=%q\n' "$HOME"
    printf 'XDG_CONFIG_HOME=%q\n' "$XDG_CONFIG_HOME"
    printf 'XDG_DATA_HOME=%q\n' "$XDG_DATA_HOME"
    printf 'XDG_RUNTIME_DIR=%q\n' "$XDG_RUNTIME_DIR"
    printf 'BEART_CONFIG=%q\n' "$BEART_CONFIG"
    printf 'BEART_SOCKET_PATH=%q\n' "$SOCKET_PATH"
    printf 'BEART_TOKEN=%q\n' "$TOKEN"
    printf 'DAEMON_PID=%q\n' "$DAEMON_PID"
    printf 'IDLE_RSS_MEDIAN_BYTES=%q\n' "$median_bytes"
    printf 'IDLE_RSS_MAX_BYTES=%q\n' "$max_bytes"
    printf 'IDLE_RSS_OVER_BUDGET=%q\n' "$over"
  } > "$STATE_FILE"
  KEEP_DAEMON=1
  cleanup_workdir=0
  trap - EXIT
fi

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  {
    echo "### Daemon idle RSS"
    echo
    echo "- Median: **${median_bytes}** bytes (${median_kb} kB)"
    echo "- Max: **${max_bytes}** bytes (${max_kb} kB)"
    echo "- Budget: ${BUDGET_BYTES} bytes"
    if (( over )); then
      echo "- Result: over budget"
    else
      echo "- Result: within budget"
    fi
    echo
  } >> "$GITHUB_STEP_SUMMARY"
fi

if (( over )); then
  echo "WARNING: idle RSS exceeded ${BUDGET_BYTES} bytes (median=${median_bytes}, max=${max_bytes})"
  exit 2
fi
exit 0
