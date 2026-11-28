#!/usr/bin/env bash
# Download the official Tor Expert Bundle for one platform and verify it:
#   1. the Tor Browser Developers signing key must match the pinned fingerprint,
#   2. the bundle's detached signature must be valid for that key.
# Then copy the tor binary (and its libraries and license) into OUT_DIR/tor.
#
# Usage: scripts/fetch-tor.sh <platform> <out-dir>
#   platform: windows-x86_64 | macos-aarch64 | macos-x86_64 | linux-x86_64
# Prints TOR_V=<version> on the last line.
set -euo pipefail

PLATFORM="$1"
OUT="$(mkdir -p "$2" && cd "$2" && pwd)"
# Tor Browser Developers (signing key), https://support.torproject.org/tbb/how-to-verify-signature/
FPR="${TOR_SIGNER_FPR:-EF6E286DDA85EA2A4BA7DE684E2C6E8793298290}"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
cd "$WORK"
export GNUPGHOME="$WORK/gnupg"
mkdir -p "$GNUPGHOME"
chmod 700 "$GNUPGHOME" 2>/dev/null || true

V=$(curl -fsSL https://aus1.torproject.org/torbrowser/update_3/release/downloads.json \
  | grep -oE '"version" *: *"[0-9.]+"' | head -1 | grep -oE '[0-9][0-9.]*')
[ -n "$V" ] || { echo "could not find the current Tor Browser version" >&2; exit 1; }
F="tor-expert-bundle-$PLATFORM-$V.tar.gz"
BASE="https://dist.torproject.org/torbrowser/$V"
curl -fsSLO "$BASE/$F"
curl -fsSLO "$BASE/$F.asc"

curl -fsSL -o tor.asc "https://keys.openpgp.org/vks/v1/by-fingerprint/$FPR"
gpg --batch --import tor.asc >/dev/null 2>&1 || true
gpg --batch --with-colons --fingerprint | grep -q "fpr:::::::::$FPR:" \
  || { echo "Tor signer key fingerprint mismatch" >&2; exit 1; }
# Signatures are made by a subkey; VALIDSIG ends with the primary key's fingerprint.
gpg --batch --status-fd 1 --verify "$F.asc" "$F" 2>/dev/null | grep -qE "^\[GNUPG:\] VALIDSIG .* $FPR$" \
  || { echo "$F signature invalid" >&2; exit 1; }

mkdir x && tar -xzf "$F" -C x
[ -d x/tor ] || { echo "unexpected bundle layout" >&2; ls -R x | head -50 >&2; exit 1; }
rm -rf "$OUT/tor" && mkdir -p "$OUT/tor"
# Only the tor daemon and the libraries it loads; no pluggable transports.
for f in x/tor/*; do
  case "$(basename "$f")" in
    tor|tor.exe|*.dll|*.dylib|*.so*) cp "$f" "$OUT/tor/" ;;
  esac
done
[ -e "$OUT/tor/tor" ] || [ -e "$OUT/tor/tor.exe" ] || { echo "tor binary not found" >&2; exit 1; }
chmod +x "$OUT/tor/"tor* 2>/dev/null || true
lic=$(find x -type f \( -iname 'LICENSE*' -o -iname 'tor.txt' \) | head -1 || true)
if [ -n "$lic" ]; then cp "$lic" "$OUT/TOR-LICENSE.txt"
else echo "Tor is BSD-3-Clause licensed: https://gitlab.torproject.org/tpo/core/tor/-/blob/main/LICENSE" > "$OUT/TOR-LICENSE.txt"; fi
echo "tor from Tor Browser $V for $PLATFORM verified" >&2
echo "TOR_V=$V"
