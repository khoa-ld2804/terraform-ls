#!/bin/sh
# terraform-ls fast-completion uninstaller: undoes install.sh.
#
#   curl -fsSL https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion/uninstall.sh | sh
#
# Removes <bin-dir>/terraform-ls only if it is this fork's build, puts back a
# terraform-ls the installer kept aside (terraform-ls.before-fast), and drops
# the PATH lines install.sh added to your rc files.
#
# Flags: --bin-dir DIR  -h
# Env:   TFLS_FAST_BIN_DIR

set -eu

RAW_BASE="https://raw.githubusercontent.com/khoa-ld2804/terraform-ls/fast-completion"
BIN_DIR="${TFLS_FAST_BIN_DIR:-$HOME/.local/bin}"

say() { printf 'terraform-ls: %s\n' "$*"; }
die() { printf 'terraform-ls: error: %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
    case "$1" in
        --bin-dir) BIN_DIR="${2:-}"; shift 2 ;;
        --bin-dir=*) BIN_DIR="${1#*=}"; shift ;;
        -h|--help) sed -n '2,11p' "$0" 2>/dev/null || true; exit 0 ;;
        *) die "unknown flag: $1 (try --help)" ;;
    esac
done

case "$(uname -s)" in
    MINGW*|MSYS*|CYGWIN*)
        command -v powershell.exe >/dev/null 2>&1 || die "powershell.exe not found; run uninstall.ps1 from PowerShell"
        say "Windows detected, running uninstall.ps1"
        exec powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "irm $RAW_BASE/uninstall.ps1 | iex"
        ;;
esac

TARGET="$BIN_DIR/terraform-ls"
if [ -e "$TARGET" ]; then
    # KEY: only this fork's build is removed; any other terraform-ls stays.
    "$TARGET" version 2>/dev/null | grep -q -- '-fast' || die "$TARGET is not this fork's build; left it alone"
    rm -f "$TARGET"
    say "removed $TARGET"
else
    say "no terraform-ls in $BIN_DIR"
fi
if [ -e "$TARGET.before-fast" ]; then
    mv "$TARGET.before-fast" "$TARGET"
    say "restored your previous terraform-ls"
fi

for rc in "$HOME/.bashrc" "$HOME/.zshrc" "$HOME/.config/fish/config.fish"; do
    [ -f "$rc" ] && grep -Fq '>>> terraform-ls-fast path >>>' "$rc" || continue
    # Drops the block and the blank line install.sh put before it.
    awk 'skip { if ($0 == "# <<< terraform-ls-fast path <<<") skip = 0; next }
         $0 == "# >>> terraform-ls-fast path >>>" { skip = 1; blank = 0; next }
         blank { print ""; blank = 0 }
         $0 == "" { blank = 1; next }
         { print }
         END { if (blank) print "" }' "$rc" > "$rc.tfls-tmp" && mv "$rc.tfls-tmp" "$rc"
    say "removed the PATH lines from $rc"
done
say "done. Point VS Code's terraform.languageServer.path back if you set it."
