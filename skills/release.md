---
name: release
description: Cut a kam-suite release: one tag, one build, one GitHub release.
---

# When to use

When `main` is ready to ship a version of `kam`, `kammon` and `kamstack`
together.

# Command

```sh
./scripts/release.sh 0.9.0
```

Or by hand:

```sh
git tag -a v0.9.0 -m "kam-suite v0.9.0"
git push origin v0.9.0
```

# What happens

The `Release` workflow verifies the workspace, runs GoReleaser for
`linux/amd64`, `linux/arm64` and `linux/armv7`, smoke-checks the amd64 archives,
creates the stable `kamstack_linux_<arch>` assets, generates `manifest.json` and
`SHA256SUMS`, and publishes one GitHub release.

# Expected assets

- `kam_<version>_linux_<arch>.tar.gz`
- `kammon_<version>_linux_<arch>.tar.gz`
- `kamstack_<version>_linux_<arch>.tar.gz`
- `kamstack_linux_<arch>` (stable, used by `install.sh`)
- `install.sh`, `manifest.json`, `SHA256SUMS`

# Follow-up

On each Pi:

```sh
sudo kamstack update --check
sudo kamstack update
```

Docs-only changes do not need a tag: pushing to `main` under `docs/` deploys
GitHub Pages. Full procedure: [docs/RELEASING.md](../docs/RELEASING.md).
