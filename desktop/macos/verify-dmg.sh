#!/usr/bin/env bash
# Mount a FreedomXMR DMG and fail if it contains anything other than
# FreedomXMR.app and the Applications symlink, or any signing material.
# Usage: desktop/macos/verify-dmg.sh <path-to.dmg>
set -euo pipefail
DMG="$1"
[ -f "$DMG" ] || { echo "DMG not found: $DMG" >&2; exit 1; }

MNT="$(mktemp -d "${TMPDIR:-/tmp}/freedomxmr-dmg-mnt.XXXXXX")"
cleanup() {
  hdiutil detach "$MNT" -quiet >/dev/null 2>&1 || hdiutil detach "$MNT" -force >/dev/null 2>&1 || true
  rm -rf "$MNT"
}
trap cleanup EXIT

hdiutil attach -nobrowse -readonly -mountpoint "$MNT" "$DMG" >/dev/null

# Signing material must never appear anywhere in the image.
leaks=$(find "$MNT" \( -name '*.keychain' -o -name '*.keychain-db' -o -name '*.p12' -o -name '*.p8' -o -name 'signing.keychain*' -o -name 'cert.p12' -o -name 'notary.p8' \) -print)
if [ -n "$leaks" ]; then
  echo "DMG contains signing material:" >&2
  echo "$leaks" >&2
  exit 1
fi

# Top-level contents: only the app and the Applications symlink.
# hdiutil may add hidden volume metadata; those names are ignored, but any
# other visible or unexpected entry fails the check.
unexpected=0
while IFS= read -r name; do
  case "$name" in
    FreedomXMR.app|Applications) ;;
    .fseventsd|.Trashes|.DS_Store|.Spotlight-V100|.VolumeIcon.icns|.TemporaryItems) ;;
    *)
      echo "unexpected DMG entry: $name" >&2
      unexpected=1
      ;;
  esac
done < <(ls -A "$MNT")

if [ ! -d "$MNT/FreedomXMR.app" ]; then
  echo "DMG is missing FreedomXMR.app" >&2
  exit 1
fi
if [ ! -L "$MNT/Applications" ]; then
  echo "DMG is missing the Applications symlink" >&2
  exit 1
fi
if [ "$unexpected" != 0 ]; then
  echo "DMG contents:" >&2
  ls -la "$MNT" >&2
  exit 1
fi
echo "DMG contents OK: FreedomXMR.app and Applications only"
