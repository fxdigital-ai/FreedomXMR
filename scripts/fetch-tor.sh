#!/usr/bin/env bash
# Download the official Tor Expert Bundle for one platform and verify it:
#   1. the version is pinned in TOR_VERSION (not taken from a live "latest" URL),
#   2. the Tor Browser Developers signing key must match the pinned fingerprint,
#   3. the bundle's detached signature must be valid for that key,
#   4. the archive's SHA-256 must match the pinned checksum.
# Then copy the tor binary (and its libraries and license) into OUT_DIR/tor.
#
# Usage: scripts/fetch-tor.sh <platform> <out-dir>
#   platform: windows-x86_64 | macos-aarch64 | macos-x86_64 | linux-x86_64
# Prints TOR_V=<version> on the last line.
set -euo pipefail

PLATFORM="$1"
OUT="$(mkdir -p "$2" && cd "$2" && pwd)"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# Tor Browser Developers (signing key), https://support.torproject.org/tbb/how-to-verify-signature/
FPR="${TOR_SIGNER_FPR:-EF6E286DDA85EA2A4BA7DE684E2C6E8793298290}"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
cd "$WORK"
export GNUPGHOME="$WORK/gnupg"
mkdir -p "$GNUPGHOME"
chmod 700 "$GNUPGHOME" 2>/dev/null || true

V=$(tr -d '[:space:]' < "$ROOT/TOR_VERSION")
[ -n "$V" ] || { echo "TOR_VERSION must pin an exact Tor Browser version" >&2; exit 1; }
F="tor-expert-bundle-$PLATFORM-$V.tar.gz"
pinned_sum=$(awk -v f="$F" '$2 == f { print $1; exit }' "$ROOT/scripts/tor-archives.sha256")
[ -n "$pinned_sum" ] || { echo "no pinned SHA-256 for $F" >&2; exit 1; }

BASE="https://dist.torproject.org/torbrowser/$V"
curl -fsSLO "$BASE/$F"
curl -fsSLO "$BASE/$F.asc"

if command -v sha256sum >/dev/null; then got=$(sha256sum "$F" | awk '{print $1}')
else got=$(shasum -a 256 "$F" | awk '{print $1}'); fi
[ "$got" = "$pinned_sum" ] || { echo "tor sha256 mismatch: want=$pinned_sum got=$got" >&2; exit 1; }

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
echo "tor from Tor Browser $V for $PLATFORM verified: $got" >&2
echo "TOR_V=$V"
