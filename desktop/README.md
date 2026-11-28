# FreedomXMR

Design notes for the desktop app (Windows tray app and macOS menu bar app).
It runs the official `monerod` as a pruned node with safe defaults. It does
**not** mine. For users, see the [top-level README](../README.md).

## What the user sees (Windows)

1. Double-click `FreedomXMR-x.y.z.msi`. It installs per-user (no admin
   prompt) to `%LOCALAPPDATA%\Programs\FreedomXMR` and opens the app.
2. A local page opens in the browser with a plain-language consent screen: disk
   (~100 GB pruned), bandwidth, CPU, the fact that peers can see the IP runs
   Monero, and that it never mines. **Nothing runs until they click Start.**
3. An orange tray icon appears while the node runs (grey when paused). The tray
   menu shows sync % and peers, and has Open dashboard, Pause/Start, and Quit.
4. The dashboard shows height, peers, free disk, settings, the **exact
   `monerod` command line**, the log path, and a "Delete blockchain data" button.
5. Uninstall from Windows Settings → Apps. The installer closes the app (which
   ends `monerod`) and removes the Start-with-Windows entry.

## What the user sees (macOS)

1. Open `FreedomXMR-x.y.z-macos-<arch>.dmg` and drag FreedomXMR to
   Applications. It is a menu bar app (no Dock icon).
2. The same consent page opens in the browser. Nothing runs until Start.
3. A menu bar icon is shown while the app runs, with the same menu as Windows.
4. Settings and the blockchain live in `~/Library/Application Support/FreedomXMR`.
   "Start when I log in" writes a per-user LaunchAgent
   (`~/Library/LaunchAgents/org.freedomxmr.app.plist`), removed when unticked.

## Defaults (all changeable in the dashboard)

| Setting | Default | Why |
|---|---|---|
| Pruned (`--prune-blockchain --sync-pruned-blocks`) | on | ~1/3 the disk, still fully validates |
| CPU threads (`--max-concurrency`) | cores ÷ 4 | runs at below-normal priority too |
| Upload / download cap | 1 MB/s / 8 MB/s | doesn't swamp home connections |
| Incoming peers via UPnP (port 18080) | on, max 32 | incoming slots are what actually helps the network |
| Public restricted RPC (18089, `--public-node`) | **off** | useful for light wallets but more bandwidth and exposure |
| Pause on battery | on | laptops |
| Start when I log in | ticked on the consent screen | a node helps most when online; the user sees and can untick it before Start (Windows: HKCU Run key; macOS: LaunchAgent) |
| Mining | **not included** | see trade-offs |

Local unrestricted RPC is bound to `127.0.0.1:18081` only, for the status page
and a clean shutdown (`/stop_daemon`).

## Safety and transparency

- Consent gate is in code: `Consented` defaults to false and only `/api/consent`
  sets it (tested in `node_test.go`, `ui_test.go`).
- No hidden mode: the tray icon exists for the whole lifetime of the app, and
  `monerod` lives in a Windows job object with kill-on-close, so if the tray app
  quits or crashes, `monerod` ends too. macOS has no job objects: the app
  records monerod's PID, and if the app ever crashes, the next launch stops
  the leftover `monerod` (only after checking the PID really is `monerod`).
- Dashboard is bound to 127.0.0.1 on a random port, needs a per-launch token
  (passed in the URL fragment, sent as a header), checks the Host header
  (blocks DNS rebinding), and sends a strict CSP.
- Refuses to start if there isn't enough free disk, or if ports 18080/18081 are
  already used by another node.
- `monerod` is the official release, verified at build time by
  `scripts/fetch-monerod.sh`: it checks binaryFate's GPG key fingerprint, the
  signature on `hashes.txt`, and the archive's SHA-256 before bundling. The
  signed `hashes.txt` lists only the current release, so `MONERO_VERSION` is
  `latest` by default; set a version there to pin one, and the build fails if
  it is no longer current.

## Layout

```
main.go              tray icon + menu, wiring
node.go              supervisor: start/stop/backoff, monerod flags, status
rpc.go               get_info / stop_daemon on 127.0.0.1:18081
ui.go, web/          local dashboard (embedded)
config.go            settings JSON in the app data folder
platform_windows.go  job object, priority, disk, battery, Run key, mutex
platform_unix.go     macOS/Linux: process group, nice, PID file, flock, disk
platform_darwin.go   macOS: battery (pmset), LaunchAgent, open, dialogs
pair.go              phone wallet pairing on the home network (QR codes)
tor.go               private Tor address for phone wallets away from home
platform_linux.go    Linux: used for development and CI tests only
installer/Product.wxs  WiX v5 per-user MSI
macos/               Info.plist and build-app.sh (.app + .dmg)
```

CI (`.github/workflows/build.yml`) builds the MSI, a portable zip and two
DMGs (Apple silicon and Intel), and publishes them on a `v*` tag.

## Trade-offs and decisions

**Node vs. mining.** A reachable pruned node is the most useful thing a normal PC
can give Monero: it relays blocks and transactions, serves peers, and adds
independent validation. Mining is left out of v1 because bundling a miner
(XMRig) gets the installer flagged by most antivirus products as a "coin miner",
which would also hurt the FreedomX brand and SmartScreen reputation. If we add it
later, the right shape is **P2Pool** (decentralized, no pool operator) with the
user's own payout address, off by default, separate opt-in, CPU-capped, and
probably as a separate download.

**Pruned vs. full.** Pruned by default (~100 GB vs ~250 GB). Pruned nodes still
validate everything and serve most data; a full-node toggle is in settings.

**Bundled vs. downloaded monerod.** Bundled: one-click works offline, and
verification happens once in CI instead of on every user's machine. Cost: the
MSI is ~40–50 MB and we re-release when Monero updates (re-run the build).

**Tor.** Tor is bundled for one job only: a private onion service that lets
the user's own phone wallet reach the node's restricted RPC from anywhere
(off by default; see `tor.go`). tor is started with `__OwningControllerProcess`
so it exits if the app dies, and `SocksPort 0` so it is not a proxy for
anything else. Relaying Monero P2P traffic over Tor/I2P (`--anonymous-inbound`)
is a candidate for a later version.

**Code signing.** On macOS, builds are ad-hoc signed only. For a smooth
first launch they need an Apple Developer ID ($99/year) plus notarization;
`macos/build-app.sh` has a marked spot. Unsigned MSIs show "Windows protected your PC" (SmartScreen).
Options: Azure Trusted Signing (cheapest, ~$10/month, needs an org with 3+ years
of history or identity validation), or an OV/EV certificate from a CA
(~$200–500/year, hardware token or cloud HSM). The workflow has a marked spot
for the signing step. `monerod.exe` itself ships unsigned by the Monero project.

**Per-user install.** No admin prompt and no service, so the node runs
only while the user is logged in. A Windows service or macOS LaunchDaemon would
run headless, which we deliberately avoid for transparency.

## Measuring success without telemetry

The app sends nothing to FreedomX: no analytics, no pings, no crash reports.
Adoption is measured from data that already exists:

- **Downloads per release.** Push a tag such as `v0.1.0` and CI publishes a
  GitHub Release with the MSI, the portable zip, the DMGs and `SHA256SUMS.txt`.
  GitHub counts downloads per file, and that count is the main metric. GitHub
  sees the downloader's IP, as with any download; FreedomX never does.
- **Monero network context.** Public node counts (for example monero.fail and
  the moneroworld map) show the network as a whole. They can't attribute nodes
  to FreedomXMR, and we deliberately don't fingerprint our nodes to make that
  possible.
