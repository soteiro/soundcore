#!/usr/bin/env bash
# Instala Soundcore Q30 para el usuario actual (sin sudo).
#   scripts/install-linux.sh             compila e instala
#   scripts/install-linux.sh --no-build  instala el binario existente en bin/
#   (desde el .tar.gz de un release basta con ./scripts/install-linux.sh)
#   scripts/install-linux.sh --uninstall desinstala
set -euo pipefail

APP_ID="local.q30control.SoundcoreQ30"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN_DIR="${XDG_BIN_HOME:-$HOME/.local/bin}"
DATA_DIR="${XDG_DATA_HOME:-$HOME/.local/share}"
BIN="$BIN_DIR/soundcore-q30"
DESKTOP="$DATA_DIR/applications/$APP_ID.desktop"
ICON_SVG="$DATA_DIR/icons/hicolor/scalable/apps/$APP_ID.svg"
ICON_PNG="$DATA_DIR/icons/hicolor/256x256/apps/$APP_ID.png"

refresh() {
  update-desktop-database -q "$DATA_DIR/applications" 2>/dev/null || true
  gtk-update-icon-cache -q -t "$DATA_DIR/icons/hicolor" 2>/dev/null || true
}

if [[ "${1:-}" == "--uninstall" ]]; then
  rm -f "$BIN" "$DESKTOP" "$ICON_SVG" "$ICON_PNG"
  refresh
  echo "Soundcore Q30 desinstalado."
  exit 0
fi

# En el paquete de un release no hay código fuente: se instala el binario incluido.
if [[ "${1:-}" != "--no-build" && -f "$ROOT/go.mod" ]]; then
  (cd "$ROOT" && wails3 task build)
fi

install -Dm755 "$ROOT/bin/soundcore" "$BIN"
install -Dm644 "$ROOT/build/linux/icon.svg" "$ICON_SVG"
install -Dm644 "$ROOT/build/appicon.png" "$ICON_PNG"
mkdir -p "$(dirname "$DESKTOP")"
sed "s|@BIN@|$BIN|" "$ROOT/build/linux/$APP_ID.desktop" > "$DESKTOP"
chmod 644 "$DESKTOP"
desktop-file-validate "$DESKTOP" 2>/dev/null || true
refresh

echo "Instalado:"
echo "  binario   $BIN"
echo "  lanzador  $DESKTOP"
echo "Búscalo como «Soundcore Q30» en el menú de aplicaciones."
