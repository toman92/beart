#!/bin/bash
set -euo pipefail

REPO="toman92/beart"
VERSION="${1:-latest}"

if [[ "$VERSION" == "latest" ]]; then
    VERSION=$(curl -sL "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name"' | head -1 | sed 's/.*"tag_name": "\(.*\)",/\1/')
fi

ARCH=$(uname -m)
case "$ARCH" in
    x86_64)  ARCH_GO="amd64" ;;
    aarch64) ARCH_GO="arm64" ;;
    *)       echo "Unsupported architecture: $ARCH"; exit 1 ;;
esac

BINDIR="${BINDIR:-$HOME/.local/bin}"
SYSTEMD_USER_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
BEART_CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/local-tracker"

echo "Installing Beart v$VERSION ($ARCH_GO)..."

mkdir -p "$BINDIR" "$SYSTEMD_USER_DIR"

for BIN in beart beartd beart-mcp; do
    URL="https://github.com/$REPO/releases/download/$VERSION/${BIN}-linux-${ARCH_GO}"
    echo "  Downloading $BIN..."
    curl -sL -o "$BINDIR/$BIN" "$URL"
    chmod 0700 "$BINDIR/$BIN"
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [ -f "$SCRIPT_DIR/systemd/beart-daemon.service" ]; then
    cp "$SCRIPT_DIR/systemd/beart-daemon.service" "$SYSTEMD_USER_DIR/"
    cp "$SCRIPT_DIR/systemd/beart-daemon.socket" "$SYSTEMD_USER_DIR/"
else
    echo "WARNING: systemd unit files not found alongside install.sh"
    echo "Downloading from GitHub..."
    curl -sL -o "$SYSTEMD_USER_DIR/beart-daemon.service" \
        "https://raw.githubusercontent.com/$REPO/main/deploy/systemd/beart-daemon.service"
    curl -sL -o "$SYSTEMD_USER_DIR/beart-daemon.socket" \
        "https://raw.githubusercontent.com/$REPO/main/deploy/systemd/beart-daemon.socket"
fi

if [ ! -f "$BEART_CONFIG_DIR/config.toml" ]; then
    echo "Running beart init..."
    "$BINDIR/beart" init --systemd
else
    echo "Config already exists at $BEART_CONFIG_DIR/config.toml"
    echo "Run 'beart init --force' to re-initialize"
fi

echo ""
echo "Installation complete!"
echo ""
echo "Next steps:"
echo "  1. systemctl --user daemon-reload"
echo "  2. systemctl --user enable --now beart-daemon.socket"
echo "  3. systemctl --user start beart-daemon"
echo "  4. beart status"
echo ""
echo "To mint an agent token:"
echo "  beart agent add my-agent"
echo ""
echo "To verify MCP readiness:"
echo "  beart doctor"
echo "  beart mcp config --token <bt_...>"
