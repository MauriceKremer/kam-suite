# kamstack: how the node is installed and kept current

A Pi user gets a running, service-managed KAM + KAMmon from one command
(`kamstack setup`) and keeps it current with one more (`kamstack update`).
`kamstack` is not a daemon: it configures the machine, calls `systemctl`, and
exits. systemd owns the services; `journalctl` keeps the logs.

Requirement ids in this file are `DST-n` and local to this module. They exist so
commits and tests can cite them; they are not KAM or KAMmon product requirements.

## Rules this module keeps

- KAM never mentions KAMmon. The pair exists only here.
- KAM and KAMmon stay standalone modules with one static binary each. `kamstack`
  is standard library plus `yaml.v3` and nothing else.
- systemd runs the services. `kamstack` never supervises a process, collects logs
  or rotates them.
- Secrets are plain text in the YAML files, generated at setup and printed once.
  No secrets store, no environment plumbing.
- Update never touches `/etc/kamstack/*` or the data, and never deletes `kam.db`.
- Checksums only, no signing. No auto-update timer until it is asked for.

## Layout on the machine

| Path | Holds |
|---|---|
| `/opt/kamstack/bin` | `kamstack`, `kam`, `kammon` |
| `/etc/kamstack` | `kam.yml`, `kammon.yml`, writable by `kamstack:kamstack` (0660) |
| `/var/lib/kamstack` | `kam.db` and its WAL companions, and `rooms/` |
| `/var/lib/kamstack/backups` | Pre-update archives, newest three kept |

A system user `kamstack` with no login shell owns all of it and is added to
`dialout` when that group exists. Paths are fields on the app struct, so tests
run against a temporary tree.

## Commands

| Command | What it does |
|---|---|
| `setup` | Creates the layout, writes both configs with `db_path` under `/var/lib/kamstack` (room identities derive from it as `<dbdir>/rooms`), asks for the node name (default: hostname), generates the KAMmon `admin` and `viewer` passwords and prints them once, installs the units, `systemctl enable --now`. Flags for scripted use: `--node-name`, `--port`, `--yes`. Copies `kam` and `kammon` from beside `kamstack` when present; otherwise enables the units and warns instead of starting a service with no binary. |
| `usb` | Lists `/dev/serial/by-id/*` with the driver behind each (`cp210x`, `ch341`, `cdc_acm`), marks candidates, prompts when there is more than one, and writes the **by-id path** into `kam.yml`. Offers a `kam` restart. |
| `start`, `stop`, `restart` | Thin `systemctl` wrappers, exit codes passed through. |
| `status` | Unit state, API reachability and modem link in one screen. |
| `logs [-f] [-n N]` | `journalctl -u kamstack-kam -u kamstack-kammon`. |
| `version` | Its own version plus the installed `kam` and `kammon`; a missing binary is reported as not installed, not as an error. |
| `doctor` | Versions, config paths, serial path exists and is readable, unit states, `/v1/status` and KAMmon `/` reachability, disk free, last 20 journal lines. This is the bug-report artifact. |
| `update --check` | Fetches the release manifest, compares with installed versions, prints installed/available, exits `0` when current and `2` when outdated (cron-friendly). `--manifest-url` overrides the source. |
| `update` | The verified swap described below. |

## The systemd units

Both are `WantedBy=multi-user.target`, installed by `setup`:

```ini
# kamstack-kam.service
[Service]
User=kamstack
SupplementaryGroups=dialout
ExecStart=/opt/kamstack/bin/kam -config /etc/kamstack/kam.yml
Restart=on-failure
RestartSec=5
StateDirectory=kamstack
ProtectSystem=strict
ReadWritePaths=/etc/kamstack /var/lib/kamstack

# kamstack-kammon.service
[Service]
User=kamstack
ExecStart=/opt/kamstack/bin/kammon -config /etc/kamstack/kammon.yml
Restart=on-failure
RestartSec=5
ProtectSystem=strict
ReadWritePaths=/etc/kamstack
```

Both units need write access to `/etc/kamstack` because both programs rewrite
their own config at runtime: KAM on a channel upsert or `PUT /v1/modem/radio`,
KAMmon when an admin adds, edits or deletes a web user. Neither needs write access
anywhere else.

KAM's API stays on loopback (`monitor.listen`, default `127.0.0.1:8766`) and
KAMmon's `kam_monitor_url` points at it. A fresh install serves KAMmon on `:8080`
over the LAN with generated passwords (D8, D11); exposing it beyond the LAN means
putting TLS in front — a reverse proxy, or KAMmon's own `tls_cert`/`tls_key`.
`kamstack` manages no certificates, redirects or HSTS.

## Releases and the manifest

One tag in `kam-suite` builds all three binaries with GoReleaser: three target
archives per component (`linux/arm64`, `linux/armv7` with `GOARM=7`,
`linux/amd64`), `CGO_ENABLED=0`, version injected with `-ldflags -X
main.version`. Each archive holds the binary, the Pi default config (`kam.yml`
pointing at `/dev/ttyUSB0`, not the repository's macOS dev config), `LICENSE` and
`README.md`. `SHA256SUMS` sits beside them, and the workflow unpacks the
`linux/amd64` archive and runs `kam version`, so the artifact is proven and not
just the build.

`tools/manifest` reads what GoReleaser produced in `dist/` and writes
`manifest.json` onto the same release: version, and per target a `url` and
`sha256` for both components (D10). A missing archive or checksum fails the
release loudly. The updater reads that one document.

Releases also publish stable `kamstack_linux_<arch>` aliases and `install.sh`
beside the versioned archives (D12), so
`https://github.com/<org>/kam-suite/releases/latest/download/install.sh` can
bootstrap without first discovering the version.

## The update path

Both archives are downloaded to a temp directory and verified against the
manifest before systemd is touched. Then, in order:

1. Stop both units.
2. Back up `kam.db`, `kam.db-wal`, `kam.db-shm` (whichever exist) and `rooms/`
   into `/var/lib/kamstack/backups/<YYYY-MM-DD-HHMM>-<version>.tar.gz`, keeping
   the newest three. Copying files while stopped is the documented safe method
   for a WAL database, and it needs no SQLite dependency — a Pi has no `sqlite3`
   CLI (D7). No state means no empty archive.
3. Swap the binaries, keeping the previous ones as `.prev`.
4. Start the units and health-check: `GET /v1/status` answers 200 and KAMmon's
   `GET /` answers 200 or 303 within 10 s.
5. On failure, restore `.prev`, start again, report the failure and leave the
   backup in place.

The config directory and the data are never modified by an update. A schema
change is not guessed at: `doctor` reports `no such column` in the journal as
"database from an older version; restore the backup or reset the data".

## What is deliberately not here

An auto-update timer, a pre-flashed SD image, `.deb`/apt packaging, Windows or
macOS packaging, release signing, database migrations, a first-run web wizard, a
`version` field in `GET /v1/status`, and anything that phones home. Each returns
to the table when a real need shows up, with a line in
[DECISIONS.md](DECISIONS.md).

## Requirement ids

| Id | Covers |
|---|---|
| DST-1, DST-2, DST-3 | `version` / `-version` in both components, version injected at build, tested non-empty |
| DST-4, DST-9, DST-13 | Archive contents: binary, default config, `LICENSE`, `README.md`; nothing else |
| DST-5 | Root `AGENTS.md` names the third binary |
| DST-6 | One version number for the pair |
| DST-7, DST-8, DST-10, DST-11 | Release workflow: verify then publish, build matrix, `SHA256SUMS`, archive smoke check |
| DST-12 | The KAMmon archive and its smoke check |
| DST-14 | Module scaffold, subcommand dispatch, decisions log, CI, `AGENTS.md` |
| DST-15 | Embedded default configs (`defaults/`, `go:embed`) |
| DST-16 | Layout constants and creation |
| DST-17 | `setup` |
| DST-18 | `usb`, by-id paths only |
| DST-19, DST-20, DST-21 | `start`/`stop`/`restart`/`status`, `logs`, `version` |
| DST-22, DST-23 | `doctor`, and unit tests that need neither Pi nor radio |
| DST-24, DST-25 | Manifest validation and release-side generation (the pair is pinned by the monorepo tag, MONO-03) |
| DST-26 | `update --check` and its exit codes |
| DST-27, DST-28, DST-29, DST-31 | The verified swap: download and verify, backup, health check with rollback, tests with a fake `systemctl` |
| DST-30 | Never touch config or data, never delete `kam.db`; `doctor` names a schema mismatch |
| DST-32, DST-33, DST-34 | `install.sh`, the README, the install sections in the component READMEs |
| DST-35, DST-36 | Decisions recorded: binaries and where the pair lives, versioning, backups, checksums, no timer, systemd, secrets, TLS posture |
| DST-37..DST-41 | Validation on the real Pi: migrate, reboot, replug the radio, upgrade and roll back, capture a `doctor` report |
