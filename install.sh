#!/usr/bin/env bash
# Install mcp-cli by downloading the matching release asset from GitHub.
#
#   curl -fsSL https://raw.githubusercontent.com/griffnb/mcp-cli/main/install.sh | bash
#
# Env overrides: MCP_CLI_VERSION (default: latest), INSTALL_DIR (default: ~/.local/bin).
set -euo pipefail

REPO="griffnb/mcp-cli"
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${MCP_CLI_VERSION:-latest}"

err() { echo "install: $*" >&2; exit 1; }

# Detect OS/arch and map to release naming.
os="$(uname -s)"; arch="$(uname -m)"
case "$os" in
  Linux)  os=linux ;;
  Darwin) os=darwin ;;
  *) err "unsupported OS: $os" ;;
esac
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) err "unsupported architecture: $arch" ;;
esac

# Resolve version tag.
if [ "$VERSION" = "latest" ]; then
  VERSION="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
    | grep -m1 '"tag_name"' | cut -d '"' -f4)"
  [ -n "$VERSION" ] || err "could not resolve latest version"
fi
ver_no_v="${VERSION#v}"

asset="mcp-cli_${ver_no_v}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/$VERSION"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $asset ..."
curl -fsSL "$base/$asset" -o "$tmp/$asset" || err "download failed: $base/$asset"

# Verify checksum when available.
if curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" 2>/dev/null; then
  ( cd "$tmp" && grep " $asset\$" checksums.txt | shasum -a 256 -c - >/dev/null 2>&1 ) \
    && echo "Checksum OK" || echo "Warning: checksum verification skipped/failed"
fi

tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$INSTALL_DIR"
install -m 0755 "$tmp/mcp-cli" "$INSTALL_DIR/mcp-cli"
echo "Installed mcp-cli to $INSTALL_DIR/mcp-cli"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "Note: $INSTALL_DIR is not on your PATH. Add it to use 'mcp-cli'." ;;
esac
