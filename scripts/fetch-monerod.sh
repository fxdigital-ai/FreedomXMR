#!/usr/bin/env bash
# Download the official Monero CLI release for one platform and verify it:
#   1. binaryFate's signing key must match the pinned fingerprint,
#   2. hashes.txt must carry a valid signature from that key,
#   3. only the GPG-verified signed payload is parsed for SHA-256,
#   4. the archive's SHA-256 must match both the signed hashes and the pin.
# Then copy monerod (and Monero's LICENSE) into OUT_DIR.
#
# Usage: scripts/fetch-monerod.sh <platform> <out-dir>
#   platform: win-x64 | mac-armv8 | mac-x64 | linux-x64 | linux-armv8 | android-armv8
# Prints MONERO_V=<version> on the last line.
set -euo pipefail

PLATFORM="$1"
OUT="$(mkdir -p "$2" && cd "$2" && pwd)"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# Fingerprint from https://www.getmonero.org/resources/user-guides/verification-allos-advanced.html
FPR="${MONERO_SIGNER_FPR:-81AC591FE9C4B65C5806AFC3F0AF4D462A0BDF92}"
PINNED_V=$(tr -d '[:space:]' < "$ROOT/MONERO_VERSION")
[ -n "$PINNED_V" ] && [ "$PINNED_V" != "latest" ] \
  || { echo "MONERO_VERSION must pin an exact version (got '$PINNED_V')" >&2; exit 1; }

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
cd "$WORK"
export GNUPGHOME="$WORK/gnupg"
mkdir -p "$GNUPGHOME"
chmod 700 "$GNUPGHOME" 2>/dev/null || true  # mkdir -m fails on Windows Git Bash

curl -fsSL -o hashes.txt https://www.getmonero.org/downloads/hashes.txt
curl -fsSL -o binaryfate.asc https://raw.githubusercontent.com/monero-project/monero/master/utils/gpg_keys/binaryfate.asc
# --import can exit non-zero over third-party signatures we don't have; the
# fingerprint check is what authenticates the key.
gpg --batch --import binaryfate.asc >/dev/null 2>&1 || true
bash "$ROOT/scripts/verify-monero-hashes.sh" hashes.txt hashes.verified "$FPR"

# Parse only the cryptographically verified payload.
listed=$(grep -oE "monero-$PLATFORM-${PINNED_V}\.(zip|tar\.bz2)" hashes.verified | head -1 || true)
[ -n "$listed" ] || { echo "no $PLATFORM $PINNED_V entry in verified hashes.txt" >&2; exit 1; }
V=$(sed -E "s/monero-$PLATFORM-(v[0-9.]+)\..*/\1/" <<<"$listed")
if [ "$PINNED_V" != "$V" ]; then
  echo "MONERO_VERSION is $PINNED_V but the signed hashes list $V. Update the pin." >&2
  exit 1
fi

want=$(grep -F " $listed" hashes.verified | awk '{print $1}' | head -1)
pinned_sum=$(awk -v f="$listed" '$2 == f { print $1; exit }' "$ROOT/scripts/monero-archives.sha256")
[ -n "$want" ] || { echo "no SHA-256 for $listed in verified hashes" >&2; exit 1; }
[ -n "$pinned_sum" ] || { echo "no pinned SHA-256 for $listed" >&2; exit 1; }
[ "$want" = "$pinned_sum" ] || { echo "pinned checksum does not match signed hashes for $listed" >&2; exit 1; }

curl -fsSLO "https://downloads.getmonero.org/cli/$listed"
if command -v sha256sum >/dev/null; then got=$(sha256sum "$listed" | awk '{print $1}')
else got=$(shasum -a 256 "$listed" | awk '{print $1}'); fi
[ "$want" = "$got" ] || { echo "sha256 mismatch: want=$want got=$got" >&2; exit 1; }

extract_zip() {
  local archive="$1"
  if command -v unzip >/dev/null 2>&1; then
    unzip -q "$archive"
  elif command -v 7z >/dev/null 2>&1; then
    7z x -y "$archive" >/dev/null
  elif command -v python3 >/dev/null 2>&1; then
    python3 -m zipfile -e "$archive" .
  elif command -v python >/dev/null 2>&1; then
    python -m zipfile -e "$archive" .
  else
    tar -xf "$archive"
  fi
}

case "$listed" in
  *.zip) extract_zip "$listed" ;;
  *) tar -xjf "$listed" ;;
esac
bin=monerod; [[ "$PLATFORM" == win-* ]] && bin=monerod.exe
src=$(find . -type f -name "$bin" | head -1)
[ -n "$src" ] || { echo "$bin not found in $listed" >&2; exit 1; }
cp "$src" "$OUT/"
chmod +x "$OUT/$bin"
lic=$(find . -maxdepth 3 -type f -name LICENSE | head -1 || true)
if [ -n "$lic" ]; then cp "$lic" "$OUT/MONERO-LICENSE.txt"
else echo "Monero is BSD-3-Clause licensed: https://github.com/monero-project/monero/blob/master/LICENSE" > "$OUT/MONERO-LICENSE.txt"; fi
echo "monerod $V for $PLATFORM verified: $got" >&2
echo "MONERO_V=$V"
