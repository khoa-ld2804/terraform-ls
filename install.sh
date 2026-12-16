#!/bin/sh
# terraform-ls fast-completion installer: download, verify, install.
#
#   curl -fsSL https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/install.sh | sh
#   curl -fsSL .../install.sh | sh -s -- --version 0.39.1-fast.6 --bin-dir /usr/local/bin
#
# Linux, macOS, FreeBSD, OpenBSD, Solaris; Git Bash / MSYS2 / Cygwin hand off
# to install.ps1.
#
# 1. picks the release archive for your OS and CPU and checks its SHA-256
#    against the release's SHA256SUMS
# 2. installs it as <bin-dir>/terraform-ls (default ~/.local/bin), the name
#    editors start; a terraform-ls already there that isn't this fork is kept
#    as terraform-ls.before-fast (uninstall.sh puts it back)
# 3. adds <bin-dir> to PATH in your bash/zsh/fish rc files if it's missing
#
# Flags: --version X  --bin-dir DIR  -h
# Env:   TFLS_FAST_VERSION  TFLS_FAST_BIN_DIR

set -eu

REPO="khoa-ld2804/terraform-ls"
RAW_BASE="https://raw.githubusercontent.com/$REPO/fast-completion"
VERSION="${TFLS_FAST_VERSION:-}"
BIN_DIR="${TFLS_FAST_BIN_DIR:-$HOME/.local/bin}"

say()  { printf 'terraform-ls: %s\n' "$*"; }
warn() { printf 'terraform-ls: warning: %s\n' "$*" >&2; }
die()  { printf 'terraform-ls: error: %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
    case "$1" in
        --version) VERSION="${2:-}"; shift 2 ;;
        --version=*) VERSION="${1#*=}"; shift ;;
        --bin-dir) BIN_DIR="${2:-}"; shift 2 ;;
        --bin-dir=*) BIN_DIR="${1#*=}"; shift ;;
        -h|--help) sed -n '2,20p' "$0" 2>/dev/null || true; exit 0 ;;
        *) die "unknown flag: $1 (try --help)" ;;
    esac
done

case "$(uname -s)" in
    Linux) OS=linux ;;
    Darwin) OS=darwin ;;
    FreeBSD) OS=freebsd ;;
    OpenBSD) OS=openbsd ;;
    SunOS) OS=solaris ;;
    MINGW*|MSYS*|CYGWIN*)
        command -v powershell.exe >/dev/null 2>&1 || die "powershell.exe not found; run install.ps1 from PowerShell"
        [ -n "$VERSION" ] && export TFLS_FAST_VERSION="$VERSION"
        say "Windows detected, running install.ps1"
        exec powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "irm $RAW_BASE/install.ps1 | iex"
        ;;
    *) die "unsupported OS: $(uname -s)" ;;
esac
case "$(uname -m)" in
    x86_64|amd64|i86pc) ARCH=amd64 ;;
    i386|i686) ARCH=386 ;;
    aarch64|arm64) ARCH=arm64 ;;
    armv6*|armv7*|arm) ARCH=arm ;;
    *) die "unsupported CPU: $(uname -m)" ;;
esac
case "$OS/$ARCH" in
    linux/386|linux/amd64|linux/arm|linux/arm64|darwin/amd64|darwin/arm64|\
    freebsd/386|freebsd/amd64|freebsd/arm|openbsd/386|openbsd/amd64|solaris/amd64) ;;
    *) die "no prebuilt binary for $OS/$ARCH" ;;
esac

if command -v curl >/dev/null 2>&1; then
    get() { curl -fsSL "$1" -o "$2"; }
    get_stdout() { curl -fsSL "$1"; }
elif command -v wget >/dev/null 2>&1; then
    get() { wget -qO "$2" "$1"; }
    get_stdout() { wget -qO- "$1"; }
else
    die "need curl or wget"
fi

sha256() {
    if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | awk '{print $1}'
    elif command -v sha256 >/dev/null 2>&1; then sha256 -q "$1"
    elif command -v digest >/dev/null 2>&1; then digest -a sha256 "$1"
    else die "no SHA-256 tool found (sha256sum, shasum, sha256 or digest)"
    fi
}

if [ -z "$VERSION" ]; then
    VERSION="$(get_stdout "https://api.github.com/repos/$REPO/releases/latest" \
        | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([^"]*\)".*/\1/p' | head -1)"
    [ -n "$VERSION" ] || die "could not find the latest release (set TFLS_FAST_VERSION)"
fi
ASSET="terraform-ls_${VERSION}_${OS}_${ARCH}.tar.gz"
BASE="https://github.com/$REPO/releases/download/v$VERSION"
say "version $VERSION ($OS/$ARCH)"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
get "$BASE/$ASSET" "$TMP/$ASSET" || die "download failed: $BASE/$ASSET"
get "$BASE/SHA256SUMS" "$TMP/SHA256SUMS" || die "download failed: $BASE/SHA256SUMS"
EXPECTED="$(awk -v f="$ASSET" '$2 == f || $2 == "*" f {print tolower($1)}' "$TMP/SHA256SUMS" | head -1)"
[ -n "$EXPECTED" ] || die "$ASSET is not in SHA256SUMS"
[ "$(sha256 "$TMP/$ASSET")" = "$EXPECTED" ] || die "checksum mismatch for $ASSET"
say "checksum ok"
(cd "$TMP" && tar -xzf "$ASSET" terraform-ls) || die "could not unpack $ASSET"

mkdir -p "$BIN_DIR"
TARGET="$BIN_DIR/terraform-ls"
# KEY: editors start "terraform-ls", so that's the name; another build that
# is already there (an official one) is kept aside, not overwritten.
if [ -e "$TARGET" ] && ! "$TARGET" version 2>/dev/null | grep -q -- '-fast'; then
    mv "$TARGET" "$TARGET.before-fast"
    say "kept the existing terraform-ls as $TARGET.before-fast"
fi
cp "$TMP/terraform-ls" "$TARGET.new" && chmod 0755 "$TARGET.new" && mv "$TARGET.new" "$TARGET"
say "installed $("$TARGET" version | head -1) -> $TARGET"

case ":$PATH:" in
    *":$BIN_DIR:"*) ;;
    *)
        added=0
        for rc in "$HOME/.bashrc" "$HOME/.zshrc" "$HOME/.config/fish/config.fish"; do
            [ -f "$rc" ] || continue
            grep -Fq '>>> terraform-ls-fast path >>>' "$rc" && continue
            case "$rc" in
                *.fish) line="fish_add_path -g $BIN_DIR" ;;
                *) line="case \":\$PATH:\" in *\":$BIN_DIR:\"*) ;; *) export PATH=\"$BIN_DIR:\$PATH\" ;; esac" ;;
            esac
            printf '\n# >>> terraform-ls-fast path >>>\n%s\n# <<< terraform-ls-fast path <<<\n' "$line" >> "$rc"
            say "added $BIN_DIR to PATH in $rc"
            added=1
        done
        [ "$added" = "1" ] || warn "$BIN_DIR is not on your PATH; add it so editors find terraform-ls"
        ;;
esac

say "done. Editors that start terraform-ls from PATH (Neovim, Helix, ...) use it after a restart."
say "VS Code / openvscode (HashiCorp Terraform extension): set \"terraform.languageServer.path\": \"$TARGET\""
say "uninstall: curl -fsSL $RAW_BASE/uninstall.sh | sh"
