# Feature: System details in `GET /v1/status`

An opt-in `system` section on `GET /v1/status`: machine memory, CPU information,
free disk space and the SQLite database size, collected only when a request asks
for it, with a configured minimum interval between collections. The rest of the
status response stays unchanged, so a poller that does not ask pays nothing.

**Related:** [APIdetails.md](APIdetails.md) (status contract), [FeatureUnifiedApi.md](FeatureUnifiedApi.md) §2 (transport rules and the dependency rule), [FeatureKamApi.md](FeatureKamApi.md) (status consumers, KAMmon), [README.md](../README.md) (the `monitor` block).

## 1. Summary

`GET /v1/status` today reports only KAM's own state: modem, radio, scheduler, queues, rooms, automation ([APIdetails.md](APIdetails.md) "GET /v1/status"). Everything it needs is already in memory, so it is cheap and answered on every poll.

The machine around KAM becomes a separate, opt-in section:

- **memory** used / available on the machine,
- **CPU** information (model, core count, load averages — the numbers `top`'s summary line shows),
- **disk** used / available on the filesystem that holds the database,
- **database** size of `kam.db` including its WAL companion file.

Two rules keep it cheap:

1. **On request only.** The section is served only when the caller passes `?system=true` (or `?system=1`). The default pollers — KAMmon asks every one to two seconds ([FeatureKamApi.md](FeatureKamApi.md)) — keep receiving today's small response.
2. **At most one collection per `monitor.system_interval_sec` seconds.** Requests inside the window receive the cached snapshot with its `collected_at` timestamp; they are never rejected. `0` disables the throttle. There is no background sampler and nothing is collected when nobody asks.

Wire change is additive: `api_version` stays `1`, the status contract's "new fields are only ever added" holds.

## 2. Behaviour

### 2.1 Request

| Request | Result |
|---|---|
| `GET /v1/status` | today's response, without `system` |
| `GET /v1/status?system=true` | response with the `system` section (may be the cached snapshot) |
| `GET /v1/status?system=1` | same as `system=true` |
| `GET /v1/status?system=<anything else>` | `400 {"error":"system must be 1 or true"}` |

### 2.2 Response — the `system` section

```json
{
  "api_version": 1,
  "epoch": "...",
  "now": "2026-11-07T10:00:00.123Z",
  "...": "today's fields, unchanged",
  "system": {
    "collected_at": "2026-11-07T09:59:56.118Z",
    "memory": {
      "total_bytes": 17179869184,
      "available_bytes": 6442450944,
      "used_bytes": 10737418240,
      "used_percent": 62.5
    },
    "cpu": {
      "model": "Apple M1 Pro",
      "cores": 8,
      "load_1m": 0.52,
      "load_5m": 0.41,
      "load_15m": 0.33
    },
    "disk": {
      "path": "/home/pi",
      "total_bytes": 62500000000,
      "available_bytes": 25000000000,
      "used_bytes": 37500000000,
      "used_percent": 60.0
    },
    "database": {
      "path": "kam.db",
      "size_bytes": 1048576,
      "wal_size_bytes": 409664
    }
  }
}
```

| Field | Meaning |
|---|---|
| `collected_at` | When this snapshot was actually gathered; RFC 3339 UTC with milliseconds, same time style as `now`/`started_at`. Inside the throttle window it is older than `now` — that is the staleness signal. |
| `memory.*` | Machine RAM in bytes: `total`, `available` (the Linux `MemAvailable` semantics: probably-available, not just free), `used` = total − available, `used_percent` rounded to one decimal. |
| `cpu.model` | CPU brand string, when the OS reports one (`null` otherwise). |
| `cpu.cores` | `runtime.NumCPU()` — usable cores, all platforms. |
| `cpu.load_1m`, `load_5m`, `load_15m` | Load averages, when the OS provides them; `null` otherwise. No CPU percentage (SS-D5). |
| `disk.*` | The filesystem holding the SQLite database (SS-D7): `total`, `available` (free to non-root users), `used`, `used_percent`. `path` is the directory that was measured. |
| `database.*` | `path` as KAM resolved it (DBPATH), `size_bytes` from `os.Stat` of the DB file, `wal_size_bytes` of the `-wal` companion (`0` or `null` when there is none right now — WAL checkpoints make it shrink and grow). |

All four groups are objects even when a platform cannot fill them; unsupported values are `null`, never omitted fields and never an error (§2.5, SS-COL-4). The section only appears when requested (SS-API-3).

### 2.3 On-request collection and throttling

- Collection happens **only inside a request that asks for the section**. There is no background goroutine and no timer (SS-API-2).
- A tiny throttled cache wraps the collector: the first request inside an interval collects fresh; later requests within the window receive the cached snapshot unchanged.
- `monitor.system_interval_sec` (default `5`) sets the window; `0` collects on every request (SS-CFG-1).
- The cache holds exactly one snapshot; it is always the newest possible data at the throttled rate. A caller wanting fresher data polls slower, not faster.
- The throttle applies only to the `system` section. Today's unconditional status fields keep their current behaviour on every request (SS-D4).

### 2.4 Fields by platform

| Section | Linux | macOS | Windows (first delivery) |
|---|---|---|---|
| `memory` | `/proc/meminfo`: `MemTotal`, `MemAvailable` | `hw.memsize` + `vm.page_free_count` + `vm.page_speculative_count` (fallback `vm.stats.vm.*` on older hosts); approximate: available ≈ free + speculative, matching `top`'s "unused" | `null` |
| `cpu.model` | `/proc/cpuinfo` `model name` | `machdep.cpu.brand_string` | `null` |
| `cpu.cores` | `runtime.NumCPU()` | `runtime.NumCPU()` | `runtime.NumCPU()` |
| `cpu.load_*` | `/proc/loadavg` | `vm.loadavg` sysctl, decoded raw as kernel `struct loadavg` (fixed-point counters / fscale) | `null` |
| `disk` | `syscall.Statfs` | `syscall.Statfs` | `null` |
| `database` | `os.Stat` of db and `-wal` files | same | same |

`database` is pure Go on every platform, so even a Windows node reports DB size from day one. The Darwin memory figure is approximate by OS design (kernel keeps precise accounting in Mach calls the standard library does not expose); it is marked approximate here, and if it proves misleading the field becomes `null` until SS-D3's better source is chosen.

### 2.5 Error and degraded behaviour

- Any single collection error (unreadable `/proc` entry, stat failure, path gone) degrades that field or group to `null` and is logged at debug level; the rest of the section and the rest of the response are served normally (SS-COL-4).
- Collection cost is a handful of syscalls and two small file reads: microseconds to low milliseconds, far inside the 5-second request deadline ([FeatureUnifiedApi.md](FeatureUnifiedApi.md) §2). At the throttled rate the cost is noise.
- A missing or unreadable database file yields `null` sizes; `database.path` still shows the configured path. No new error surface is added to the API.

## 3. Design

### 3.1 Ownership and the dependency rule

[internal/api](../internal/api) stays transport-only. Each piece sits where its invariant lives:

| Piece | Owner | Why |
|---|---|---|
| `system` wire shape (`SystemStatus` struct) | `internal/api` | all wire shapes live with the transport ([FeatureUnifiedApi.md](FeatureUnifiedApi.md) §2) |
| Collecting machine metrics | new `internal/systemstats` | capability, stdlib-only, build-tagged per OS |
| Throttle policy (interval, cache, clock) | `internal/systemstats` | it is about collection cost, not HTTP |
| The "only when requested" decision | `internal/api` handler | it is the one who reads the query flag |
| Translating snapshot → wire shape and wiring | `internal/node` | composition root, same as today's status closure |

Consequences:

- `internal/systemstats` must not import `internal/api` (capability packages never import the API layer); its snapshot is a plain struct, and node's closure copies it into `api.SystemStatus` — the same field-copy-adapter pattern the events seam uses ([FeatureUnifiedApi.md](FeatureUnifiedApi.md) §2).
- `internal/api` imports nothing new; the guard test ([FeatureUnifiedApi.md](FeatureUnifiedApi.md) UA-V-1) keeps passing.
- Seam change: `NewHandlerWithResources` gains a `system func() api.SystemStatus` parameter — the same "plain function" seam shape as the existing `status func() api.Status`. `nil` means the section is omitted even when requested (degenerate builds, tests).

### 3.2 `internal/systemstats`

```
internal/systemstats/
  systemstats.go   // Snapshot struct, Throttled wrapper, doc
  linux.go         // /proc/meminfo, /proc/loadavg, /proc/cpuinfo, Statfs
  darwin.go        // sysctl hw.memsize, vm.page_* counts (fallback vm.stats.vm.*), vm.loadavg, brand_string, Statfs
  other.go         // nulls everywhere (windows, plan9, ...)
```

- One `Collect() Snapshot` per OS file chosen by build tag; `Snapshot` holds plain values (`nil`-able for the unsupported ones).
- Parsers are separated from I/O with injected readers so `/proc` fixtures can be golden-tested on any host (the `/proc/meminfo` of a Raspberry Pi can be a test fixture, for example).
- `Throttled` wraps a collector with the interval, a mutex, a fake-clock seam and the cached snapshot. It is where the "one request every x seconds" invariant lives and is unit-testable without HTTP or a real OS.

### 3.3 Configuration

One new knob in the existing `monitor` block ([internal/models/monitor.go](../internal/models/monitor.go)):

```yaml
monitor:
  enabled: true
  listen: "127.0.0.1:8766"
  event_ring: 8192
  system_interval_sec: 5   # at most one system-details collection per 5 s; 0 = collect on every request
```

- Default `5` when the key is absent (the block's `UnmarshalYAML` already seeds defaults before decoding).
- `Validate` range: `0–86400`.
- The whole `monitor` block is startup-read, so changing the knob follows the existing rule: **restart required** (README).

### 3.4 Composition in node

- `node.New` receives `dbPath`, stores it on the node beside `configPath`, and
  `startAPI` takes it from there.
- `startAPI` builds `systemSnapshot func() api.SystemStatus`: throttle
  (`monitor.system_interval_sec`) → `systemstats.Collect` → map into
  `api.SystemStatus`, with `database.path` from the resolved DB path and
  `disk.path` from its directory. The status provider itself lives in
  `internal/node/status.go`.
- The closure is passed as the seam argument; `nil` means the section is omitted
  even when requested, which only happens in tests.

## 4. Requirements

| ID | Requirement |
|---|---|---|---|
| SS-API-1 | `GET /v1/status?system=true` / `?system=1` serve the `system` section; any other value is `400` with the error text of §2.1; no flag leaves the response unchanged. |
| SS-API-2 | The system snapshot is collected only inside a request that asks for the section; no background sampler exists. |
| SS-API-3 | The `system` key is absent from responses that did not request it. |
| SS-COL-1 | Collection uses the Go standard library only, one OS file per build tag; unsupported fields are `null`. |
| SS-COL-2 | Field semantics as §2.2: memory available = Linux `MemAvailable` semantics; load averages from the OS; disk from the DB's filesystem; DB size from the real files including `-wal`. |
| SS-COL-3 | Throttle: first request inside an interval collects fresh; others get the cached snapshot; interval from `monitor.system_interval_sec`; `0` disables. |
| SS-COL-4 | Collection errors degrade the affected fields to `null` and never fail the status request. |
| SS-CFG-1 | `monitor.system_interval_sec` defaults to `5`, validates `0–86400`, requires a restart to change. |
| SS-DOC-1 | APIdetails' status section documents the flag, the field table and the throttle; README's monitor block and KAM API rules gain the knob. The `GET /` index row mentions the flag in its purpose text. |
| SS-TST-1 | Golden parser tests from `/proc` fixtures, host integration tests on the development OSes, `GOOS=windows` compile check, guard test stays green. |
