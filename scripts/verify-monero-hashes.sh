#!/usr/bin/env bash
# Verify a Monero hashes.txt and write ONLY the GPG-verified signed payload.
# Unsigned lines prepended or appended to the clearsigned file are discarded.
#
# Usage: scripts/verify-monero-hashes.sh <hashes.txt> <verified-out> [fingerprint]
set -euo pipefail
IN="$1"
OUT="$2"
FPR="${3:-${MONERO_SIGNER_FPR:-81AC591FE9C4B65C5806AFC3F0AF4D462A0BDF92}}"

[ -f "$IN" ] || { echo "hashes file not found: $IN" >&2; exit 1; }

gpg --batch --with-colons --fingerprint | grep -q "fpr:::::::::$FPR:" \
  || { echo "signer key fingerprint mismatch" >&2; exit 1; }

# --decrypt writes the signed payload only. --verify would succeed even if
# unsigned lines were added around the clearsigned block.
if ! gpg --batch --decrypt --output "$OUT" "$IN" >/dev/null 2>"$OUT.gpgerr"; then
  echo "hashes.txt signature invalid" >&2
  cat "$OUT.gpgerr" >&2 || true
  rm -f "$OUT" "$OUT.gpgerr"
  exit 1
fi
rm -f "$OUT.gpgerr"

# Confirm the good signature came from the pinned key.
gpg --batch --status-fd 1 --verify "$IN" 2>/dev/null | grep -E '^\[GNUPG:\] VALIDSIG ' | grep -q "$FPR" \
  || { echo "hashes.txt signature invalid" >&2; rm -f "$OUT"; exit 1; }

[ -s "$OUT" ] || { echo "verified hashes payload is empty" >&2; exit 1; }
