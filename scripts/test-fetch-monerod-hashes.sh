#!/usr/bin/env bash
# Prove that an unsigned line prepended to a clearsigned hashes.txt is ignored.
# gpg --verify still succeeds on such a file; only the decrypted payload is safe
# to parse.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
export GNUPGHOME="$WORK/gnupg"
mkdir -p "$GNUPGHOME"
chmod 700 "$GNUPGHOME"

# Throwaway signing key for this test only.
gpg --batch --passphrase '' --quick-gen-key 'FreedomXMR test <test@localhost>' default default never >/dev/null 2>&1
FPR=$(gpg --batch --with-colons --fingerprint | awk -F: '/^fpr:/ { print $10; exit }')
[ -n "$FPR" ] || { echo "failed to generate test key" >&2; exit 1; }

REAL_HASH="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
FAKE_HASH="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
ARCHIVE="monero-linux-x64-v0.18.5.5.tar.bz2"

cat > "$WORK/payload.txt" <<EOF
# signed payload
$REAL_HASH $ARCHIVE
EOF
gpg --batch --yes --clearsign --output "$WORK/hashes.txt" "$WORK/payload.txt"

# Prepend an unsigned line that names the same archive with a different hash.
# The old parser (grep the raw file) would select this line.
{
  echo "$FAKE_HASH $ARCHIVE"
  cat "$WORK/hashes.txt"
} > "$WORK/hashes.tampered.txt"

# Document the old bug: --verify still succeeds, and a raw grep picks the fake.
gpg --batch --verify "$WORK/hashes.tampered.txt" >/dev/null 2>&1 \
  || { echo "expected gpg --verify to succeed on a prepended clearsigned file" >&2; exit 1; }
raw=$(grep -F " $ARCHIVE" "$WORK/hashes.tampered.txt" | awk '{print $1}' | head -1)
[ "$raw" = "$FAKE_HASH" ] || { echo "test setup failed: raw parse did not pick the prepended hash" >&2; exit 1; }

# The fixed verifier must write only the signed payload.
bash "$ROOT/scripts/verify-monero-hashes.sh" "$WORK/hashes.tampered.txt" "$WORK/hashes.verified" "$FPR"
if grep -q "$FAKE_HASH" "$WORK/hashes.verified"; then
  echo "verified payload still contains the unsigned prepended hash" >&2
  exit 1
fi
got=$(grep -F " $ARCHIVE" "$WORK/hashes.verified" | awk '{print $1}' | head -1)
[ "$got" = "$REAL_HASH" ] || { echo "verified payload hash is $got, want $REAL_HASH" >&2; exit 1; }

echo "unsigned prepended hashes.txt line was ignored"
