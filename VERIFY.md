# Verifying a FreedomXMR download

FreedomXMR runs software that talks to the Monero network on your computer,
so you should be able to check that what you downloaded is exactly what this
repository built. There are four levels, from quick to thorough.

## 1. Checksum

Every release has `SHA256SUMS.txt`. Compare it with your file:

```sh
# macOS / Linux
shasum -a 256 FreedomXMR-*.dmg
# Windows (PowerShell)
Get-FileHash .\FreedomXMR-*.msi -Algorithm SHA256
```

The hash must match the line for that file in `SHA256SUMS.txt`.

## 2. Build provenance (signed by GitHub, via Sigstore)

Every file in a release, including `SHA256SUMS.txt`, has a signed provenance
attestation. It proves the file was produced by this repository's
[build workflow](.github/workflows/build.yml) from a specific commit, on
GitHub's servers, and not uploaded by hand. With the
[GitHub CLI](https://cli.github.com):

```sh
gh attestation verify FreedomXMR-0.1.0-windows-x64.msi --repo fxdigital-ai/FreedomXMR
gh attestation verify SHA256SUMS.txt --repo fxdigital-ai/FreedomXMR
```

Releases from v0.1.1 onward carry attestations.

## 3. Operating system signatures

Official builds from the `release` branch or a `v*` tag are signed when the
matching secrets are configured (see [SIGNING.md](SIGNING.md)). Pull-request
builds are unsigned.

- **macOS (signed release):** `spctl --assess --type open --context context:primary-signature -v FreedomXMR-*.dmg`
  should say `accepted` and `source=Notarized Developer ID`.
- **Windows:** if the MSI is Authenticode-signed, right-click → Properties →
  Digital Signatures. The signer is the FreedomX organization's Azure Trusted
  Signing identity. Or: `Get-AuthenticodeSignature .\FreedomXMR-*.msi`
  If the Windows build is unsigned, rely on the SHA-256 in `SHA256SUMS.txt`
  (level 1) and the build provenance attestation (level 2).

## 4. Check the bundled Monero and Tor binaries

FreedomXMR does not build `monerod` or `tor`. CI downloads the official
releases and checks their signatures before bundling
([`scripts/fetch-monerod.sh`](scripts/fetch-monerod.sh),
[`scripts/fetch-tor.sh`](scripts/fetch-tor.sh)). The CI log of each build
prints the verified Monero hash. You can compare the bundled `monerod` with
the official one listed in https://www.getmonero.org/downloads/hashes.txt.

On Windows, signing changes the file's bytes, so compare an unsigned
`monerod.exe` from getmonero.org with the bundled one using a tool that ignores
the Authenticode signature (for example `osslsigncode extract-signature` /
`remove-signature`), or check the signed-releases section below.

## Reproducible builds

**Windows app (`FreedomXMR.exe`): reproducible.** It is pure Go
(`CGO_ENABLED=0`) built with `-trimpath -buildvcs=false -buildid=`, so the same
commit and Go version give byte-identical output on any machine. Each release
includes `FreedomXMR-<version>-windows-x64-reproducible.txt` with the commit,
Go version and SHA-256 of the exe *before* code signing. To check it:

```sh
git clone https://github.com/fxdigital-ai/FreedomXMR && cd FreedomXMR
git checkout <commit from the .txt>
cd desktop
# use the Go version from the .txt
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false \
  -ldflags "-H windowsgui -s -w -buildid= -X main.version=<version>" -o FreedomXMR.exe .
sha256sum FreedomXMR.exe   # must equal the sha256 in the .txt
```

To compare with the exe inside a signed MSI, remove its signature first
(`osslsigncode remove-signature -in FreedomXMR.exe -out unsigned.exe`).

**Not yet reproducible:**

- **macOS app.** It uses cgo (Apple's toolchain) for the menu bar, and Apple
  code signatures and notarization tickets include timestamps.
- **MSI and DMG containers.** WiX and `hdiutil` embed timestamps and IDs.

These are on the roadmap. Until then, levels 1 to 3 cover them.
