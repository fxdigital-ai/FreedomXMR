**Beta.** First public build of FreedomXMR: run a pruned Monero node on Windows or macOS with one click. No mining, no telemetry, and nothing runs until you click Start.

## Download

| Your computer | File |
|---|---|
| Windows 10/11 (64-bit) | `FreedomXMR-*-windows-x64.msi` (installer) or `*-windows-x64-portable.zip` |
| Mac with Apple silicon (M1 or later) | `FreedomXMR-*-macos-arm64.dmg` |
| Mac with Intel | `FreedomXMR-*-macos-amd64.dmg` |

Not sure which Mac you have? Apple menu → About This Mac. "Chip: Apple M…" means Apple silicon.

You need about **100 GB of free disk**. The first sync takes from several hours to a couple of days.

## First launch: these builds are not code-signed yet

- **Windows:** if you see "Windows protected your PC", click **More info**, then **Run anyway**.
- **macOS:** open the DMG and drag FreedomXMR to Applications. The first time, **right-click** FreedomXMR → **Open** → **Open**. On macOS 15 or later, if there's no Open button, go to System Settings → Privacy & Security and click **Open Anyway** next to FreedomXMR.

## Beta status

This is the first release. The automated build and tests pass on Windows and macOS, but the app has not yet been tested by people on many real computers. Please report problems in [Issues](https://github.com/fxdigital-ai/FreedomXMR/issues).

## What's inside

- The official Monero `monerod` and Tor `tor`. Both are downloaded from their projects and their signatures are checked during the public build.
- Phone wallet pairing (off by default): a QR code for your home network, and a private Tor address for when you're away.

Check your download against `SHA256SUMS.txt` below. See [VERIFY.md](https://github.com/fxdigital-ai/FreedomXMR/blob/main/VERIFY.md) for signatures, build provenance and reproducible builds.
