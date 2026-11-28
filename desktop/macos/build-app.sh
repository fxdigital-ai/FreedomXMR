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

# Signing. With a Developer ID (env vars below, set from GitHub secrets) every
# binary is signed inside-out with the hardened runtime, and the DMG is
# notarized by Apple and stapled, so it opens with no warning. Without them
# the app is ad-hoc signed (needed to run on Apple silicon) and users
# right-click → Open the first time.
#   APPLE_DEVELOPER_ID_CERT_P12_BASE64, APPLE_DEVELOPER_ID_CERT_PASSWORD, APPLE_TEAM_ID
#   APPLE_NOTARY_KEY_ID, APPLE_NOTARY_ISSUER_ID, APPLE_NOTARY_KEY_P8_BASE64
SIGNED=0
if [ -n "${APPLE_DEVELOPER_ID_CERT_P12_BASE64:-}" ]; then
  KC="$OUT/signing.keychain-db"; KCPW="$(uuidgen)"
  security create-keychain -p "$KCPW" "$KC"
  security set-keychain-settings -lut 3600 "$KC"
  security unlock-keychain -p "$KCPW" "$KC"
  echo "$APPLE_DEVELOPER_ID_CERT_P12_BASE64" | base64 --decode > "$OUT/cert.p12"
  security import "$OUT/cert.p12" -k "$KC" -P "${APPLE_DEVELOPER_ID_CERT_PASSWORD:-}" -T /usr/bin/codesign
  rm -f "$OUT/cert.p12"
  security set-key-partition-list -S apple-tool:,apple: -s -k "$KCPW" "$KC" >/dev/null
  security list-keychains -d user -s "$KC" $(security list-keychains -d user | tr -d '"')
  trap 'security delete-keychain "$KC" 2>/dev/null || true' EXIT
  ID="Developer ID Application"
  [ -n "${APPLE_TEAM_ID:-}" ] && ID=$(security find-identity -v -p codesigning "$KC" | grep -o "\"Developer ID Application: .*($APPLE_TEAM_ID)\"" | head -1 | tr -d '"')
  [ -n "$ID" ] || { echo "Developer ID identity not found in the certificate" >&2; exit 1; }
  sign() { codesign --force --timestamp --options runtime --sign "$ID" "$@"; }
  for f in "$APP"/Contents/MacOS/tor/*.dylib; do [ -e "$f" ] && sign "$f"; done
  sign "$APP/Contents/MacOS/tor/tor"
  sign --entitlements "$HERE/monerod.entitlements" "$APP/Contents/MacOS/monerod"
  sign "$APP/Contents/MacOS/FreedomXMR"
  sign "$APP"
  codesign --verify --deep --strict --verbose=2 "$APP"
  SIGNED=1
else
  echo "No Developer ID secrets: ad-hoc signing only (users will see a first-launch warning)"
  codesign --force --deep --sign - "$APP"
fi

# Smoke test: the bundled tor must load its libraries from inside the app.
# (The Intel build is checked under Rosetta on Apple silicon runners.)
if [ "$ARCH" = arm64 ] || arch -x86_64 /usr/bin/true 2>/dev/null; then
  "$APP/Contents/MacOS/tor/tor" --version
fi

ln -s /Applications "$OUT/Applications"
hdiutil create -volname "FreedomXMR" -srcfolder "$OUT" -ov -format UDZO \
  "$SRC/dist/FreedomXMR-$VER-macos-$ARCH.dmg" \
  -fs HFS+ >/dev/null 2>&1 || hdiutil create -volname FreedomXMR -srcfolder "$APP" -ov -format UDZO "$SRC/dist/FreedomXMR-$VER-macos-$ARCH.dmg"
DMG="$SRC/dist/FreedomXMR-$VER-macos-$ARCH.dmg"
if [ "$SIGNED" = 1 ]; then
  codesign --force --timestamp --sign "$ID" "$DMG"
  if [ -n "${APPLE_NOTARY_KEY_P8_BASE64:-}" ]; then
    echo "$APPLE_NOTARY_KEY_P8_BASE64" | base64 --decode > "$OUT/notary.p8"
    xcrun notarytool submit "$DMG" --wait --timeout 30m \
      --key "$OUT/notary.p8" --key-id "$APPLE_NOTARY_KEY_ID" --issuer "$APPLE_NOTARY_ISSUER_ID"
    rm -f "$OUT/notary.p8"
    xcrun stapler staple "$DMG"
    spctl --assess --type open --context context:primary-signature --verbose=2 "$DMG"
  else
    echo "Signed but not notarized: APPLE_NOTARY_* secrets missing"
  fi
fi
echo "built dist/FreedomXMR-$VER-macos-$ARCH.dmg"
