#!/bin/sh
# Turbine online installer for Linux, macOS, and FreeBSD.
set -eu

REPO="${TURBINE_REPO:-memran/turbine}"
INSTALL_DIR="${TURBINE_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${TURBINE_VERSION:-}"

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

need() {
    command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

need uname
need tar

if command -v curl >/dev/null 2>&1; then
    fetch() { curl -fsSL "$1"; }
    download() { curl -fsSL -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
    fetch() { wget -qO- "$1"; }
    download() { wget -qO "$2" "$1"; }
else
    die "curl or wget is required"
fi

case "$(uname -s)" in
    Linux) OS=linux ;;
    Darwin) OS=darwin ;;
    FreeBSD) OS=freebsd ;;
    *) die "unsupported operating system: $(uname -s). Windows users should run install.ps1." ;;
esac

case "$(uname -m)" in
    x86_64|amd64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    i386|i686) ARCH=386 ;;
    *) die "unsupported architecture: $(uname -m)" ;;
esac

if [ -z "$VERSION" ]; then
    VERSION=$(fetch "https://api.github.com/repos/$REPO/releases/latest" \
        | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' \
        | head -n 1)
    [ -n "$VERSION" ] || die "could not determine the latest Turbine release"
fi

case "$VERSION" in
    v*) ;;
    *) VERSION="v$VERSION" ;;
esac

asset="turbine_${VERSION}_${OS}_${ARCH}.tar.gz"
url="https://github.com/$REPO/releases/download/$VERSION/$asset"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/turbine.XXXXXX")
trap 'rm -rf "$tmp"' EXIT INT TERM

say "Downloading $asset ..."
download "$url" "$tmp/$asset"

# Verify the published SHA-256 checksum when available.
if download "https://github.com/$REPO/releases/download/$VERSION/checksums.txt" "$tmp/checksums.txt" 2>/dev/null; then
    expected=$(grep " $asset\$" "$tmp/checksums.txt" | awk '{print $1}' | head -n 1)
    if [ -n "$expected" ]; then
        if command -v sha256sum >/dev/null 2>&1; then
            actual=$(sha256sum "$tmp/$asset" | awk '{print $1}')
        elif command -v shasum >/dev/null 2>&1; then
            actual=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
        else
            actual=""
            say "warning: no sha256sum/shasum found; skipping checksum verification"
        fi
        if [ -n "$actual" ] && [ "$expected" != "$actual" ]; then
            die "checksum verification failed for $asset"
        fi
    else
        say "warning: checksum entry for $asset not found"
    fi
else
    say "warning: checksums.txt not available; skipping checksum verification"
fi

tar -xzf "$tmp/$asset" -C "$tmp"
[ -f "$tmp/turbine" ] || die "archive did not contain the turbine binary"

mkdir -p "$INSTALL_DIR"
if command -v install >/dev/null 2>&1; then
    install -m 0755 "$tmp/turbine" "$INSTALL_DIR/turbine"
else
    cp "$tmp/turbine" "$INSTALL_DIR/turbine"
fi
chmod 0755 "$INSTALL_DIR/turbine"

say "Installed turbine to $INSTALL_DIR/turbine"
case ":$PATH:" in
    *":$INSTALL_DIR:"*) ;;
    *) say "Add it to your PATH: export PATH=\"$INSTALL_DIR:\$PATH\"" ;;
esac

say "Turbine $VERSION installed. Run 'turbine version' to verify."
exit 0
