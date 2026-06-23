#!/usr/bin/env bash
# Build and install Beart from a git checkout — seamless upgrade, no manual cp.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=lib/install-common.sh
source "$ROOT/deploy/lib/install-common.sh"

BINDIR="${BINDIR:-$(beart_bindir)}"
RESTART_MCP=false
INCLUDE_TUI=false
SKIP_BUILD=false
SKIP_DAEMON=false

usage() {
    cat <<EOF
Usage: $(basename "$0") [options]

Build and install beart, beartd, beart-mcp (and optionally beart-tui) from this
checkout into ~/.local/bin. Uses unlink-and-replace so upgrades work even when
beart-mcp is running — no renaming hacks.

Options:
  --restart-mcp   Stop running beart-mcp processes after install (IDE hosts respawn fresh)
  --tui           Also build and install beart-tui (requires Rust)
  --skip-build    Install existing bin/ and target/release/beart-tui without rebuilding
  --no-daemon     Do not stop/start beart-daemon
  -h, --help      Show this help

Examples:
  ./deploy/upgrade.sh --tui --restart-mcp
  ./deploy/upgrade.sh --skip-build --restart-mcp

After upgrade: beart doctor
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --restart-mcp) RESTART_MCP=true; shift ;;
        --tui) INCLUDE_TUI=true; shift ;;
        --skip-build) SKIP_BUILD=true; shift ;;
        --no-daemon) SKIP_DAEMON=true; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
    esac
done

cd "$ROOT"

if [[ "$SKIP_BUILD" != true ]]; then
    echo "Building Go binaries..."
    go build -o bin/beart ./cmd/beart/
    go build -o bin/beartd ./cmd/beartd/
    go build -o bin/beart-mcp ./cmd/beart-mcp/
    if [[ "$INCLUDE_TUI" == true ]]; then
        echo "Building beart-tui..."
        cargo build --release
        cp target/release/beart-tui bin/beart-tui
    fi
fi

install_systemd_units "$ROOT/deploy"
configure_beart_daemon

if [[ "$SKIP_DAEMON" != true ]]; then
    echo "Stopping beart-daemon..."
    stop_beart_daemon
fi

echo "Installing binaries to $BINDIR..."
install_beart_binaries "$ROOT/bin" "$BINDIR"
if [[ "$INCLUDE_TUI" == true ]]; then
    install_beart_tui "$ROOT/bin" "$BINDIR"
fi

if [[ "$RESTART_MCP" == true ]]; then
    restart_beart_mcp
fi

if [[ "$SKIP_DAEMON" != true ]]; then
    echo "Starting beart-daemon..."
    start_beart_daemon
    SOCK="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/local-tracker/core.sock"
    if ! wait_beart_socket "$SOCK" 15; then
        echo "warning: socket $SOCK not ready after 15s — run: journalctl --user -u beart-daemon -n 20" >&2
    fi
fi

# Prefer new beart for doctor if install succeeded.
if command -v "$BINDIR/beart" >/dev/null 2>&1; then
    echo ""
    if ! "$BINDIR/beart" doctor; then
        echo ""
        echo "If socket/daemon failed: systemctl --user restart beart-daemon && sleep 2 && beart doctor" >&2
    fi
else
    echo ""
    echo "Run: beart doctor"
fi

if [[ "$RESTART_MCP" != true ]] && command -v pgrep >/dev/null 2>&1; then
    if pids="$(pgrep -x beart-mcp 2>/dev/null || true)" && [[ -n "$pids" ]]; then
        echo ""
        echo "Note: beart-mcp still running (pids: $pids)."
        echo "Toggle MCP off/on in your IDE, or re-run with --restart-mcp."
    fi
fi
