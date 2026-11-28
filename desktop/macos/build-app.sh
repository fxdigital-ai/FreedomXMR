#!/usr/bin/env bash
# Build FreedomXMR.app and a .dmg on macOS.
# Usage: desktop/macos/build-app.sh <version> <arch: arm64|amd64> <dir-with-monerod>
set -euo pipefail
VER="$1"; ARCH="$2"; BIN="$(cd "$3" && pwd)"
HERE="$(cd "$(dirname "$0")" && pwd)"
SRC="$HERE/.."
OUT="$SRC/dist/mac-$ARCH"
APP="$OUT/FreedomXMR.app"
rm -rf "$OUT" && mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

(cd "$SRC" && CGO_ENABLED=1 GOOS=darwin GOARCH="$ARCH" go build -trimpath \
  -ldflags "-s -w -X main.version=$VER" -o "$APP/Contents/MacOS/FreedomXMR" .)
cp "$BIN/monerod" "$APP/Contents/MacOS/monerod"
cp -R "$BIN/tor" "$APP/Contents/MacOS/tor"
cp "$BIN/MONERO-LICENSE.txt" "$BIN/TOR-LICENSE.txt" "$APP/Contents/Resources/"
sed "s/__VERSION__/$VER/g" "$HERE/Info.plist" > "$APP/Contents/Info.plist"

# App icon from the tray icon (best effort).
if sips -s format png "$SRC/assets/running.ico" --out "$OUT/icon.png" >/dev/null 2>&1; then
  mkdir "$OUT/AppIcon.iconset"
  for s in 16 32 128 256 512; do
    sips -z $s $s "$OUT/icon.png" --out "$OUT/AppIcon.iconset/icon_${s}x${s}.png" >/dev/null
  done
  iconutil -c icns "$OUT/AppIcon.iconset" -o "$APP/Contents/Resources/AppIcon.icns" || true
fi

# Code signing + notarization go here once a Developer ID exists (see README).
# Without them, users right-click → Open the first time.
codesign --force --deep --sign - "$APP"   # ad-hoc, needed to run on Apple silicon

# Smoke test: the bundled tor must load its libraries from inside the app.
# (The Intel build is checked under Rosetta on Apple silicon runners.)
if [ "$ARCH" = arm64 ] || arch -x86_64 /usr/bin/true 2>/dev/null; then
  "$APP/Contents/MacOS/tor/tor" --version
fi

ln -s /Applications "$OUT/Applications"
hdiutil create -volname "FreedomXMR" -srcfolder "$OUT" -ov -format UDZO \
  "$SRC/dist/FreedomXMR-$VER-macos-$ARCH.dmg" \
  -fs HFS+ >/dev/null 2>&1 || hdiutil create -volname FreedomXMR -srcfolder "$APP" -ov -format UDZO "$SRC/dist/FreedomXMR-$VER-macos-$ARCH.dmg"
echo "built dist/FreedomXMR-$VER-macos-$ARCH.dmg"
