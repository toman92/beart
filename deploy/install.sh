#!/bin/bash
set -euo pipefail

REPO="toman92/beart"
VERSION="${1:-latest}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/install-common.sh
source "$SCRIPT_DIR/lib/install-common.sh"

if [[ "$VERSION" == "latest" ]]; then
    VERSION=$(curl -sL "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name"' | head -1 | sed 's/.*"tag_name": "\(.*\)",/\1/')
fi

ARCH=$(uname -m)
case "$ARCH" in
    x86_64)  ARCH_GO="amd64" ;;
    aarch64) ARCH_GO="arm64" ;;
    *)       echo "Unsupported architecture: $ARCH"; exit 1 ;;
esac

BINDIR="${BINDIR:-$(beart_bindir)}"
SYSTEMD_USER_DIR="${SYSTEMD_USER_DIR:-$(beart_systemd_user_dir)}"
BEART_CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/local-tracker"

echo "Installing Beart v$VERSION ($ARCH_GO)..."

mkdir -p "$BINDIR" "$SYSTEMD_USER_DIR"

TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

for BIN in beart beartd beart-mcp; do
    URL="https://github.com/$REPO/releases/download/$VERSION/${BIN}-linux-${ARCH_GO}"
    echo "  Downloading $BIN..."
    curl -sL -o "$TMPDIR/$BIN" "$URL"
    chmod 0700 "$TMPDIR/$BIN"
done

# Fresh install: daemon not running yet. Use unlink-and-replace for consistency.
stop_beart_daemon
for BIN in beart beartd beart-mcp; do
    echo "  Installing $BIN -> $BINDIR/$BIN"
    install_binary "$TMPDIR/$BIN" "$BINDIR/$BIN"
done

install_systemd_units "$SCRIPT_DIR"

if [ ! -f "$BEART_CONFIG_DIR/config.toml" ]; then
    echo "Running beart init..."
    "$BINDIR/beart" init --systemd
else
    echo "Config already exists at $BEART_CONFIG_DIR/config.toml"
    echo "Upgrade complete. Run: beart doctor"
fi

start_beart_daemon

echo ""
echo "Installation complete!"
echo ""
echo "Next steps:"
echo "  1. beart doctor"
echo ""
echo "  (If this was a fresh install, enable the daemon: systemctl --user enable --now beart-daemon)"
echo ""
echo "To mint an agent token:"
echo "  beart agent add my-agent"
echo ""
echo "To upgrade later (from source):"
echo "  ./deploy/upgrade.sh --tui --restart-mcp"
