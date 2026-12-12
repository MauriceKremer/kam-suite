# kam-suite

KAM, KAMmon and kamstack are three independent Go programs that work together
around a MeshCore radio node. This repository holds them as three modules in one
workspace, so a single tag builds one matched release.

| Binary | What it is |
|---|---|
| `kam` | The MeshCore node: KISS radio link, SQLite store, room servers, Starlark automation and a loopback REST API. |
| `kammon` | The web monitor for a running KAM: traffic, channels, adverts, rooms, automations and the audit trail. |
| `kamstack` | The setup, service-control, `doctor` and checked-update CLI for a paired KAM + KAMmon install on a Raspberry Pi. |

KAM does not know KAMmon exists. KAMmon is a client of KAM's local REST API.
`kamstack` is the only component that treats the two as one pair.

## Quick start

You need Go 1.25 or newer.

```sh
go work sync
go build all
```

Run each program from its own module:

```sh
# KAM (needs a radio; see kam/README.md)
cd kam && go run .

# KAMmon in demo mode, with a fake KAM and generated traffic
cd kammon && go run ./cmd/kammon -demo

# kamstack CLI
cd kamstack && go run . help
```

Or use the Makefile from the repository root:

```sh
make run     # build, then run KAM and KAMmon together (Ctrl-C stops both)
make demo    # KAMmon demo mode only
make test    # vet and test all three modules
```

`make run` uses `kam/kam.yml` and `kammon/kammon.local.yml` (or `kammon.yml`
if there is no local copy). Override with `KAM_CONFIG=...` and
`KAMMON_CONFIG=...`, relative to each module directory.

KAMmon demo mode listens on <http://127.0.0.1:8080>; sign in as `admin` /
`admin` or `viewer` / `viewer`.

## Install on a Raspberry Pi

```sh
curl -fsSL https://github.com/MauriceKremer/kam-suite/releases/latest/download/install.sh | sudo sh
```

The script picks the right architecture, verifies the SHA-256 of the download,
installs `kamstack`, runs `kamstack setup`, then installs the matching `kam` and
`kammon` from the same release manifest. The `kamstack` binary keeps its name:
the repository is `kam-suite`, the operational tool is still `kamstack`.

Everyday commands:

```sh
sudo kamstack status
sudo kamstack logs -f
sudo kamstack usb
sudo kamstack doctor
sudo kamstack update --check   # exit 0 current, 2 outdated
sudo kamstack update
```

## Documentation

| Path | Content |
|---|---|
| [docs/index.html](docs/index.html) | GitHub Pages landing page |
| [docs/manuals/](docs/manuals/) | User manuals for KAM and KAMmon; KAM Suite, KAM and KAMmon also in Dutch, German, French and Spanish under `nl/`, `de/`, `fr/`, `es/` |
| [docs/kam-api/](docs/kam-api/) | Shared KAM API contract and drift check |
| [AGENTS.md](AGENTS.md) | Working rules for contributors and AI assistants |
| [docs/BRANCHING.md](docs/BRANCHING.md) | Branch and commit conventions |
| [docs/CONVENTIONS.md](docs/CONVENTIONS.md) | Requirement ids, Go style and documentation rules |
| [docs/RELEASING.md](docs/RELEASING.md) | One-tag release procedure |
| [skills/](skills/) | Operational skills for kamstack and release work |

Component-specific plans and decisions stay with their component:

| Component | Plans and decisions |
|---|---|
| KAM | [kam/docs/](kam/docs/) (feature plans, system design, API details) |
| KAMmon | [kammon/docs/DESIGN.md](kammon/docs/DESIGN.md), [requirements/](kammon/docs/requirements/), [DECISIONS.md](kammon/docs/DECISIONS.md) |
| kamstack | [kamstack/docs/DESIGN.md](kamstack/docs/DESIGN.md), [DECISIONS.md](kamstack/docs/DECISIONS.md) |

## Development

```sh
go work sync
go build all
go vet ./kam/... ./kammon/... ./kamstack/...
go test -race ./kam/... ./kammon/... ./kamstack/...
gofmt -l kam kammon kamstack

# KAMmon's browser behaviour: the pause control, the editor's unsaved note, the map
cd e2e && npm ci && npx playwright install chromium && npx playwright test
```

`go.work` makes the three modules one workspace. They remain independent
modules: `kam` must not import `kammon` or `kamstack`, and `kammon` must not
import `kamstack`.

## Licence

MIT. See [LICENSE](LICENSE). The three components are covered by the same
licence.
