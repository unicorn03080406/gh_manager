#!/usr/bin/env bash
# Installs ghm for the current user (no sudo): binaries in ~/.local/bin,
# menu entry and icons in ~/.local/share. Run ./install.sh --uninstall to remove.
set -euo pipefail
cd "$(dirname "$0")"
BIN="$HOME/.local/bin"
SHARE="${XDG_DATA_HOME:-$HOME/.local/share}"

if [ "${1:-}" = "--uninstall" ]; then
  rm -f "$BIN/ghm" "$BIN/ghmctl" "$SHARE/applications/ghm.desktop"
  find "$SHARE/icons/hicolor" -name 'ghm.png' -o -name 'ghm.svg' 2>/dev/null | xargs -r rm -f
  echo "ghm removed (your ~/.config/ghm settings are kept; run 'ghmctl uninstall' first to undo its git/shell changes)"
  exit 0
fi

mkdir -p "$BIN" "$SHARE/applications"
install -m 755 ghm ghmctl "$BIN/"
for f in icons/ghm-*.png; do
  n="${f#icons/ghm-}"; n="${n%.png}"
  install -D -m 644 "$f" "$SHARE/icons/hicolor/${n}x${n}/apps/ghm.png"
done
install -D -m 644 icons/ghm.svg "$SHARE/icons/hicolor/scalable/apps/ghm.svg"
sed "s|^Exec=ghm|Exec=$BIN/ghm|" ghm.desktop > "$SHARE/applications/ghm.desktop"
command -v update-desktop-database >/dev/null && update-desktop-database -q "$SHARE/applications" || true
command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q -t "$SHARE/icons/hicolor" || true

echo "Installed ghm and ghmctl to $BIN and added ghm to your app menu."
case ":$PATH:" in *":$BIN:"*) ;; *) echo "Note: add $BIN to your PATH to run ghmctl from a terminal." ;; esac
