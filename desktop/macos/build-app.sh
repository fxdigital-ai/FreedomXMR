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

# App icon from the tray icon (best effort). Icon leftovers stay in $OUT and
# are never copied into the DMG staging folder.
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
#
# Signing material (temporary keychain, .p12, .p8) lives in a private directory
# outside $OUT and outside the DMG staging folder, and is deleted on exit.
SIGNED=0
SIGN_DIR=""
KC=""
STAGE=""
cleanup() {
  if [ -n "${KC}" ]; then
    security delete-keychain "$KC" 2>/dev/null || true
  fi
  if [ -n "${SIGN_DIR}" ] && [ -d "${SIGN_DIR}" ]; then
    rm -rf "$SIGN_DIR"
  fi
  if [ -n "${STAGE}" ] && [ -d "${STAGE}" ]; then
    rm -rf "$STAGE"
  fi
}
trap cleanup EXIT

if [ -n "${APPLE_DEVELOPER_ID_CERT_P12_BASE64:-}" ]; then
  SIGN_DIR="$(mktemp -d "${TMPDIR:-/tmp}/freedomxmr-sign.XXXXXX")"
  chmod 700 "$SIGN_DIR"
  KC="$SIGN_DIR/signing.keychain-db"
  KCPW="$(uuidgen)"
  security create-keychain -p "$KCPW" "$KC"
  security set-keychain-settings -lut 3600 "$KC"
  security unlock-keychain -p "$KCPW" "$KC"
  echo "$APPLE_DEVELOPER_ID_CERT_P12_BASE64" | base64 --decode > "$SIGN_DIR/cert.p12"
  chmod 600 "$SIGN_DIR/cert.p12"
  security import "$SIGN_DIR/cert.p12" -k "$KC" -P "${APPLE_DEVELOPER_ID_CERT_PASSWORD:-}" -T /usr/bin/codesign
  rm -f "$SIGN_DIR/cert.p12"
  security set-key-partition-list -S apple-tool:,apple: -s -k "$KCPW" "$KC" >/dev/null
  security list-keychains -d user -s "$KC" $(security list-keychains -d user | tr -d '"')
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

# DMG staging contains only the app bundle and the Applications symlink.
STAGE="$(mktemp -d "${TMPDIR:-/tmp}/freedomxmr-dmg.XXXXXX")"
chmod 700 "$STAGE"
cp -R "$APP" "$STAGE/FreedomXMR.app"
ln -s /Applications "$STAGE/Applications"
DMG="$SRC/dist/FreedomXMR-$VER-macos-$ARCH.dmg"
hdiutil create -volname "FreedomXMR" -srcfolder "$STAGE" -ov -format UDZO \
  "$DMG" -fs HFS+ >/dev/null
if [ "$SIGNED" = 1 ]; then
  codesign --force --timestamp --sign "$ID" "$DMG"
  if [ -n "${APPLE_NOTARY_KEY_P8_BASE64:-}" ]; then
    echo "$APPLE_NOTARY_KEY_P8_BASE64" | base64 --decode > "$SIGN_DIR/notary.p8"
    chmod 600 "$SIGN_DIR/notary.p8"
    xcrun notarytool submit "$DMG" --wait --timeout 30m \
      --key "$SIGN_DIR/notary.p8" --key-id "$APPLE_NOTARY_KEY_ID" --issuer "$APPLE_NOTARY_ISSUER_ID"
    rm -f "$SIGN_DIR/notary.p8"
    xcrun stapler staple "$DMG"
    spctl --assess --type open --context context:primary-signature --verbose=2 "$DMG"
  else
    echo "Signed but not notarized: APPLE_NOTARY_* secrets missing"
  fi
fi
echo "built dist/FreedomXMR-$VER-macos-$ARCH.dmg"
