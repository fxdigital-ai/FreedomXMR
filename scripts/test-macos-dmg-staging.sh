#!/usr/bin/env bash
# Static check: macOS signing material must never be written into the DMG
# source folder, and the DMG must be built from a clean staging directory.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/desktop/macos/build-app.sh"
fail() { echo "FAIL: $*" >&2; exit 1; }

[ -f "$SCRIPT" ] || fail "missing $SCRIPT"

# Temporary keychain / cert / notary key must not live under $OUT.
if grep -nE '\$OUT/signing\.keychain|\$OUT/cert\.p12|\$OUT/notary\.p8' "$SCRIPT"; then
  fail "signing material is still written under \$OUT"
fi
grep -q 'mktemp -d' "$SCRIPT" || fail "signing/staging directories must be created with mktemp -d"
grep -q 'chmod 700' "$SCRIPT" || fail "temporary signing directory must be chmod 700"
grep -q 'trap cleanup EXIT' "$SCRIPT" || fail "signing directory must be removed by an EXIT trap"

# DMG must be created from a staging folder, never from $OUT or a fallback of $APP only
# that could skip the Applications symlink.
if grep -nE 'hdiutil create.*-srcfolder "\$OUT"' "$SCRIPT"; then
  fail "DMG is still built from \$OUT"
fi
if grep -nE 'hdiutil create.*-srcfolder "\$APP"' "$SCRIPT"; then
  fail "DMG fallback still builds from \$APP alone"
fi
grep -q 'srcfolder "$STAGE"' "$SCRIPT" || fail "DMG must be built from the staging folder"
grep -q 'FreedomXMR.app' "$SCRIPT" || fail "staging must include FreedomXMR.app"
grep -q 'ln -s /Applications' "$SCRIPT" || fail "staging must include the Applications symlink"

# The CI verifier must exist and reject signing leftovers.
VERIFY="$ROOT/desktop/macos/verify-dmg.sh"
[ -f "$VERIFY" ] || fail "missing $VERIFY"
grep -q 'keychain' "$VERIFY" || fail "verify-dmg.sh must look for keychain files"
grep -q '\.p12' "$VERIFY" || fail "verify-dmg.sh must look for .p12 files"
grep -q '\.p8' "$VERIFY" || fail "verify-dmg.sh must look for .p8 files"

echo "macOS DMG staging checks passed"
