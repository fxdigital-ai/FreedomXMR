# Contributing to FreedomXMR

Thanks for helping. A few ground rules keep the app trustworthy:

1. **No telemetry.** The app must never contact anything except the Monero
   network via `monerod`.
2. **Consent first.** Nothing may download, sync or open a port before the user
   clicks Start. Tests in `desktop/node_test.go` and `desktop/ui_test.go` guard this.
3. **Always visible.** The tray / menu bar icon exists for as long as `monerod`
   runs. No hidden service mode.
4. **No mining** in the main app.
5. **Official `monerod` only**, verified by `scripts/fetch-monerod.sh`.

## Development

```sh
cd desktop
gofmt -l .        # must print nothing
go vet ./...
go test -race ./...
GOOS=windows go vet ./...
```

The dashboard is plain HTML/CSS/JS in `desktop/web/`, embedded at build time.

Open a pull request against `main`. CI builds the Windows MSI and macOS DMGs
for every PR so reviewers can try them.

## Releasing

Set the version in `VERSION`, merge to `main`, then push `main` to the
`release` branch (or push a tag like `v0.2.0`). CI builds, signs (see
[SIGNING.md](SIGNING.md)), attests and publishes a GitHub Release with
`SHA256SUMS.txt`. Versions below 1.0 are marked as pre-releases.
