# Releasing

One tag produces one GitHub release containing all three binaries. There are no
per-component releases.

## What a release contains

| Asset | Purpose |
|---|---|
| `kam_<version>_linux_<arch>.tar.gz` | KAM binary, `kam.yml`, `LICENSE`, `README.md` |
| `kammon_<version>_linux_<arch>.tar.gz` | KAMmon binary, `kammon.yml`, `LICENSE`, `README.md` |
| `kamstack_<version>_linux_<arch>.tar.gz` | kamstack binary |
| `kamstack_linux_<arch>` | Stable raw kamstack binary used by `install.sh` |
| `install.sh` | Bootstrap script attached to every release |
| `manifest.json` | Versions, URLs and SHA-256 values that `kamstack update` reads |
| `SHA256SUMS` | Checksums of every archive, the stable binaries and `install.sh` |

`<arch>` is `amd64`, `arm64` or `armv7`. `<version>` has no leading `v`.

The KAM API contract is versioned with the monorepo tag. There is no separate
`KAM_COMMIT` pin file any more; the release tag names the exact source of both
KAM and KAMmon.

## How it is built

- [`.goreleaser.yaml`](../.goreleaser.yaml) builds `kam`, `kammon` and
  `kamstack` for `linux/amd64`, `linux/arm64` and `linux/armv7`, writes the
  archives and `SHA256SUMS`, and creates the GitHub release.
- [`.github/workflows/release.yml`](../.github/workflows/release.yml) runs
  GoReleaser on a `v*` tag, smoke-checks the amd64 archives, creates the stable
  `kamstack_linux_<arch>` assets, generates `manifest.json` from the archives in
  `dist/`, and uploads the extra assets.
- [`kamstack/tools/manifest`](../kamstack/tools/manifest/main.go) writes the
  manifest. It fails the release when a target archive or checksum is missing.

## Procedure

1. Merge the work to `main` and let CI pass.
2. Tag once:

   ```sh
   ./scripts/release.sh 0.9.0
   ```

   Or by hand:

   ```sh
   git tag -a v0.9.0 -m "kam-suite v0.9.0"
   git push origin v0.9.0
   ```

3. The release workflow builds and publishes one release. Wait for it to finish.
4. On each Pi:

   ```sh
   sudo kamstack update --check   # exit 0 current, 2 outdated
   sudo kamstack update           # backup, stop, swap, start, health check, rollback
   ```

A fresh machine installs with the release's `install.sh`.

## Docs-only changes

Manuals and other files under `docs/` deploy to GitHub Pages on a push to
`main`. No tag and no Pi update is involved.

One-time repository setting: **Settings → Pages → Source: GitHub Actions**.
The `Pages` workflow uploads the `docs/` directory as the site root.

## Rolling back

`kamstack update` keeps the previous binaries as `kam.prev` and `kammon.prev`
and rolls back automatically if the health check fails. To roll back by hand, see
[skills/kamstack-rollback.md](../skills/kamstack-rollback.md).

## Why GoReleaser

The three binaries used to be released by three repositories with three
workflows. GoReleaser in one workspace builds the same target matrix from one
tag, while the workflow keeps the stable asset names and the manifest that
`kamstack update` already depends on.
