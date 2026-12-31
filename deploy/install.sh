#!/bin/bash
# Install Beart from a GitHub release (Linux amd64/arm64).
#
# Usage: install.sh [--no-tui] [VERSION]
#   VERSION  release tag such as v0.1.0 (default: latest)
#   --no-tui Skip beart-tui (installed by default)
#
# Downloads beart, beartd, beart-mcp (and beart-tui unless --no-tui), verifies
# them against the release's SHA256SUMS, and installs them to ~/.local/bin.
# Works from a checkout or as a standalone download.
set -euo pipefail

REPO="toman92/beart"
VERSION="latest"
INSTALL_TUI=true

usage() {
    cat <<EOF
Usage: $(basename "${BASH_SOURCE[0]:-install.sh}") [--no-tui] [VERSION]

  VERSION   release tag (e.g. v0.1.0); default: latest
  --no-tui  do not install beart-tui
  -h        show this help
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --no-tui) INSTALL_TUI=false; shift ;;
        -h|--help) usage; exit 0 ;;
        -*) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
        *) VERSION="$1"; shift ;;
    esac
done

if [[ "$VERSION" == "latest" ]]; then
    VERSION=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name"' | head -1 | sed 's/.*"tag_name": "\(.*\)",/\1/')
    if [[ -z "$VERSION" ]]; then
        echo "error: could not resolve the latest release tag" >&2
        exit 1
    fi
fi

ARCH=$(uname -m)
case "$ARCH" in
    x86_64)  ARCH_GO="amd64" ;;
    aarch64) ARCH_GO="arm64" ;;
    *)       echo "Unsupported architecture: $ARCH"; exit 1 ;;
esac

TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

# Prefer the helper library from this checkout; otherwise fetch the copy that
# matches the release tag so a standalone install.sh still works.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
if [[ -f "$SCRIPT_DIR/lib/install-common.sh" ]]; then
    LIB="$SCRIPT_DIR/lib/install-common.sh"
else
    LIB="$TMPDIR/install-common.sh"
    curl -fsSL -o "$LIB" "https://raw.githubusercontent.com/$REPO/$VERSION/deploy/lib/install-common.sh"
fi
# shellcheck disable=SC1090  # LIB is a checkout file or a downloaded copy
source "$LIB"

BINDIR="${BINDIR:-$(beart_bindir)}"
SYSTEMD_USER_DIR="${SYSTEMD_USER_DIR:-$(beart_systemd_user_dir)}"
BEART_CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/local-tracker"

BINS=(beart beartd beart-mcp)
if [[ "$INSTALL_TUI" == true ]]; then
    BINS+=(beart-tui)
fi

echo "Installing Beart $VERSION ($ARCH_GO)..."

mkdir -p "$BINDIR" "$SYSTEMD_USER_DIR"

BASE_URL="https://github.com/$REPO/releases/download/$VERSION"
curl -fsSL -o "$TMPDIR/SHA256SUMS" "$BASE_URL/SHA256SUMS"

CHECK="$TMPDIR/to-verify.sha256"
: > "$CHECK"
for BIN in "${BINS[@]}"; do
    ASSET="${BIN}-linux-${ARCH_GO}"
    echo "  Downloading $ASSET..."
    curl -fsSL -o "$TMPDIR/$ASSET" "$BASE_URL/$ASSET"
    line=$(grep -E "[[:space:]]\*?${ASSET}\$" "$TMPDIR/SHA256SUMS" || true)
    if [[ -z "$line" ]]; then
        echo "error: $ASSET is not listed in SHA256SUMS for $VERSION" >&2
        exit 1
    fi
    printf '%s\n' "$line" >> "$CHECK"
done

if ! (cd "$TMPDIR" && sha256sum -c --quiet "$CHECK"); then
    echo "error: checksum verification failed; nothing was installed" >&2
    exit 1
fi
echo "  Checksums verified."

# Fresh install: daemon not running yet. Use unlink-and-replace for consistency.
stop_beart_daemon
for BIN in "${BINS[@]}"; do
    echo "  Installing $BIN -> $BINDIR/$BIN"
    chmod 0700 "$TMPDIR/${BIN}-linux-${ARCH_GO}"
    install_binary "$TMPDIR/${BIN}-linux-${ARCH_GO}" "$BINDIR/$BIN"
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
echo "To upgrade later: re-run this script with the new version tag, e.g. ./install.sh v0.2.0"
echo "To build from a git checkout instead: ./deploy/upgrade.sh --tui --restart-mcp"
