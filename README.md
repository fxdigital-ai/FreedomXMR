# FreedomXMR

**Run a Monero node with one click, and make the network stronger.**

FreedomXMR is a small, free, open-source app for **Windows** and **macOS**. It
runs the official Monero daemon (`monerod`) as a **pruned node**, so a normal
computer can relay blocks and transactions, serve other nodes, and
independently check every rule of the network, using about a third of the disk
of a full node.

It does **not** mine. It sends **no telemetry**. Nothing runs until you say so.

## Does this actually help Monero?

Yes, in a specific way. Monero's privacy and censorship resistance depend on
many independent nodes, and especially on **reachable** nodes: ones that accept
incoming connections so new users and wallets can sync from them. Most people
who run a node today do it through the Monero GUI wallet, Gupax, or a home
server like Umbrel or Start9. Those are great, but they are built for people
who want a wallet, mining, or a home server. FreedomXMR does one thing: it
turns an everyday Windows or Mac computer into a reachable, pruned node with
safe limits, in about two clicks.

## Download

Get the latest installer from [Releases](../../releases):

| System | File |
|---|---|
| Windows 10/11 (64-bit) | `FreedomXMR-x.y.z-windows-x64.msi` (or the portable `.zip`) |
| macOS 12+ on Apple silicon (M1 and later) | `FreedomXMR-x.y.z-macos-arm64.dmg` |
| macOS 12+ on Intel | `FreedomXMR-x.y.z-macos-amd64.dmg` |

Check your download against `SHA256SUMS.txt` in the same release, or follow
[VERIFY.md](VERIFY.md) to check signatures, build provenance and reproducible builds.

**Signed macOS releases.** Official macOS builds from the `release` branch or a
`v*` tag are Developer ID signed and notarized. After opening the DMG, drag
FreedomXMR to Applications. Gatekeeper should accept the app.

**Windows.** If a Windows build is Authenticode-signed, the publisher is the
FreedomX organization. If it is unsigned, Windows shows "Windows protected your
PC" (click *More info* → *Run anyway*). Always compare the file's SHA-256 with
`SHA256SUMS.txt`. Unsigned CI builds from pull requests are for testing only.

## What you need

- About **150 GB free disk** (the pruned chain is about 100 GB and the app
  needs headroom; an SSD makes the first sync much faster)
- A home internet connection. Uploads are capped at 1 MB/s by default.
- The first sync takes from several hours to a couple of days.

## How it works

1. Install and open FreedomXMR. A page opens in your browser explaining exactly
   what the node will use: disk, bandwidth, CPU, and the fact that peers can see
   your IP address runs Monero.
2. Click **Start**. An icon appears in the Windows tray or the macOS menu bar
   for as long as the node runs. Its menu shows sync progress and peers, and
   has Pause and Quit.
3. The dashboard shows block height, peers, free disk, every setting, and the
   **exact `monerod` command line** it runs.
4. Quit the app and the node stops. There is no hidden background service.

## Use your own node from your phone wallet

Most Monero wallets are on phones. Turn on **"Let wallets on my home network
use this node"** in the dashboard and FreedomXMR shows your node's address
(like `192.168.1.20:18089`) with a QR code. Add it as a custom node in Cake
Wallet, Monerujo, Stack Wallet, Feather, FreedomX or any Monero wallet, and
your phone syncs and sends through a node you run instead of a stranger's.

Away from home, turn on **"when I'm away from home"** and FreedomXMR starts
a bundled, signature-checked Tor and gives your node a private `.onion`
address with its own QR code. Wallets with Tor support (Cake Wallet, Monerujo
with Orbot, Stack Wallet, Feather, FreedomX) then use your node from anywhere,
without opening anything on your router and without revealing your home IP.

Both are off by default. They open only Monero's restricted wallet RPC on
port 18089: wallets can sync, look up height and fees, and broadcast
transactions. They never open the node's control interface (`127.0.0.1:18081`),
and LAN pairing is not advertised and is not mapped on the router. You can
make a new onion address at any time if the old one leaks.

## Safe defaults

| Setting | Default |
|---|---|
| Pruned blockchain | on (~100 GB of chain data; the app requires 150 GB free) |
| CPU threads | a quarter of your cores, at low priority |
| Upload / download cap | 1 MB/s / 8 MB/s |
| Accept incoming peers (UPnP, port 18080) | your choice on the first screen (ticked) |
| Phone wallets on your home network (port 18089) | off |
| Phone wallets away from home (private Tor address) | off |
| Public RPC for anyone's light wallet (port 18089) | off |
| Pause on battery | on |
| Start when you log in | your choice on the first screen (ticked, since a node helps most when it is online) |
| Mining | not included |

## Trust and verification

- `monerod` is the **official release** from getmonero.org, pinned in
  [`MONERO_VERSION`](MONERO_VERSION). CI checks the signing key fingerprint of
  Monero's release signer (binaryFate), decrypts the GPG-signed `hashes.txt`
  payload, and matches the archive's SHA-256 to both that payload and the
  pinned checksum. Tor is pinned the same way in [`TOR_VERSION`](TOR_VERSION).
  See [`scripts/fetch-monerod.sh`](scripts/fetch-monerod.sh).
- Every installer is built in public by GitHub Actions from this repo. See
  [`.github/workflows/build.yml`](.github/workflows/build.yml).
- The dashboard listens only on `127.0.0.1`, on a random port, with a
  per-launch token, a Host header check and a strict Content Security Policy.

## Repository layout

```
desktop/                 the app (Go): tray / menu bar, node supervisor, dashboard
desktop/web/             dashboard page (embedded in the binary)
desktop/installer/       Windows MSI (WiX 5)
desktop/macos/           macOS .app bundle and .dmg script
scripts/fetch-monerod.sh download + verify official monerod
scripts/fetch-tor.sh     download + verify official tor (Tor Expert Bundle)
MONERO_VERSION           pinned Monero version
TOR_VERSION              pinned Tor Browser / expert-bundle version
```

More detail on the design and trade-offs is in
[`desktop/README.md`](desktop/README.md).

## Build it yourself

You need Go (see `desktop/go.mod`), `gpg`, and `curl`.

```sh
# Windows (from Git Bash)
scripts/fetch-monerod.sh win-x64 desktop/dist
scripts/fetch-tor.sh windows-x86_64 desktop/dist
cd desktop && GOOS=windows go build -ldflags "-H windowsgui" -o dist/FreedomXMR.exe .

# macOS (Xcode command line tools needed for the menu bar)
scripts/fetch-monerod.sh mac-armv8 bin-arm64
scripts/fetch-tor.sh macos-aarch64 bin-arm64
desktop/macos/build-app.sh 0.0.0-dev arm64 bin-arm64
```

## Why not phones?

A pruned Monero node still needs about 150 GB of free disk and has to stay
online to help the network. Phones rarely have that space, and iOS and Android
stop apps that run in the background. FreedomXMR focuses on computers, where a
node can actually make a difference.

## Contributing

Issues and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).
Please report security problems privately as described in
[SECURITY.md](SECURITY.md).

## License

FreedomXMR is released under the [BSD 3-Clause License](LICENSE), the same
license as Monero. Installers bundle the official `monerod`, which is
BSD-3-Clause licensed by The Monero Project, and the official `tor` from the
Tor Project (BSD-3-Clause). Their licenses ship as `MONERO-LICENSE.txt` and
`TOR-LICENSE.txt`.

FreedomXMR is an independent project and is not affiliated with The Monero
Project.
