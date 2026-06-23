# Shared install/upgrade helpers for Beart.
# Source from install.sh / upgrade.sh — do not execute directly.
#
# Linux note: overwriting a running executable with cp fails ("Text file busy").
# We unlink the destination path first; running processes keep the old inode until
# they exit. New spawns (daemon restart, MCP reconnect) load the new binary.

_beart_install_common_loaded() { :; }

beart_bindir() {
    printf '%s\n' "${BINDIR:-$HOME/.local/bin}"
}

beart_systemd_user_dir() {
    printf '%s\n' "${SYSTEMD_USER_DIR:-${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user}"
}

# install_binary SRC DEST — replace DEST even if a running process still has the old file open.
install_binary() {
    local src="$1" dest="$2"
    if [[ ! -f "$src" ]]; then
        echo "error: missing binary: $src" >&2
        return 1
    fi
    local destdir
    destdir="$(dirname "$dest")"
    mkdir -p "$destdir"
    local tmp
    tmp="$(mktemp "$destdir/.beart-install.XXXXXX")"
    cp "$src" "$tmp"
    chmod 0700 "$tmp"
    rm -f "$dest"
    mv "$tmp" "$dest"
}

# stop_beart_daemon — stop systemd user service (and legacy socket unit).
stop_beart_daemon() {
    if command -v systemctl >/dev/null 2>&1; then
        systemctl --user stop beart-daemon.service 2>/dev/null || true
        systemctl --user stop beart-daemon.socket 2>/dev/null || true
    fi
}

# configure_beart_daemon — direct service start; socket activation breaks path dial.
configure_beart_daemon() {
    if command -v systemctl >/dev/null 2>&1; then
        systemctl --user disable --now beart-daemon.socket 2>/dev/null || true
        systemctl --user daemon-reload
        systemctl --user enable beart-daemon.service 2>/dev/null || true
    fi
}

# start_beart_daemon — reload units and start daemon.
start_beart_daemon() {
    if command -v systemctl >/dev/null 2>&1; then
        configure_beart_daemon
        systemctl --user start beart-daemon.service 2>/dev/null || \
            systemctl --user start beart-daemon 2>/dev/null || true
    fi
}

# wait_beart_socket PATH [seconds] — poll until the daemon socket accepts connections.
wait_beart_socket() {
    local sock="$1"
    local timeout="${2:-15}"
    local i
    for ((i = 0; i < timeout; i++)); do
        if python3 -c "import socket; s=socket.socket(socket.AF_UNIX); s.settimeout(0.5); s.connect('$sock'); s.close()" 2>/dev/null; then
            return 0
        fi
        sleep 1
    done
    return 1
}

restart_beart_mcp() {
    if ! command -v pgrep >/dev/null 2>&1; then
        return 0
    fi
    local pids
    pids="$(pgrep -x beart-mcp 2>/dev/null || true)"
    if [[ -z "$pids" ]]; then
        return 0
    fi
    echo "  Stopping beart-mcp (pids: $pids)..."
    kill $pids 2>/dev/null || true
    local i
    for i in 1 2 3 4 5; do
        sleep 0.4
        pids="$(pgrep -x beart-mcp 2>/dev/null || true)"
        [[ -z "$pids" ]] && return 0
    done
    echo "  Force-stopping remaining beart-mcp..."
    kill -9 $pids 2>/dev/null || true
}

# install_beart_binaries BIN_DIR [BINDIR] — install core Go binaries from a directory.
install_beart_binaries() {
    local bin_dir="$1"
    local bindir="${2:-$(beart_bindir)}"
    mkdir -p "$bindir"
    local name
    for name in beart beartd beart-mcp; do
        echo "  Installing $name -> $bindir/$name"
        install_binary "$bin_dir/$name" "$bindir/$name"
    done
}

# install_beart_tui BIN_DIR [BINDIR]
install_beart_tui() {
    local bin_dir="$1"
    local bindir="${2:-$(beart_bindir)}"
    if [[ -f "$bin_dir/beart-tui" ]]; then
        echo "  Installing beart-tui -> $bindir/beart-tui"
        install_binary "$bin_dir/beart-tui" "$bindir/beart-tui"
    fi
}

# install_systemd_units SCRIPT_DIR
install_systemd_units() {
    local script_dir="$1"
    local unit_dir
    unit_dir="$(beart_systemd_user_dir)"
    mkdir -p "$unit_dir"
    if [[ -f "$script_dir/systemd/beart-daemon.service" ]]; then
        cp "$script_dir/systemd/beart-daemon.service" "$unit_dir/"
        cp "$script_dir/systemd/beart-daemon.socket" "$unit_dir/"
    fi
}
