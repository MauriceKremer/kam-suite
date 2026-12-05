# Feature: Starlark Automations

KAM runs operator-managed Starlark scripts that react to decoded group-text
events and to timers. Scripts are stored in SQLite, compiled and validated into
memory at load, and run outside the KISS route loop by a bounded worker. Each
script has a configurable timeout, 500 ms by default; a script that exceeds it is
frozen until an operator recovers it, and one that fails to compile is marked
broken and never run. The native ECHO service is itself a script.

**Related:** [FeatureUnifiedApi.md](FeatureUnifiedApi.md) (the listener the script
routes serve), [FeatureStarlarkPeriodicPosts.md](FeatureStarlarkPeriodicPosts.md)
(timers, `rest_get`, `room_post`), [FeatureKamApi.md](FeatureKamApi.md) (the script
routes on the wire), [examples/echo.star](examples/echo.star).

## Summary

KAM will support a small number of operator-managed Starlark scripts that react to decoded group-text events. Scripts are persisted in SQLite, compiled and validated into memory at load, and run outside the KISS route loop by a bounded automation worker. Each script record has a configurable timeout, defaulting to 500 ms. A script that exceeds its timeout is frozen and remains inactive until an operator explicitly recovers it. A script that fails compilation or validation is marked broken and is not run.

The first trigger is `group_text`, answered with `reply(channel, text)`. The ECHO mention responder is an example Starlark script ([examples/echo.star](examples/echo.star)) that replaced the former native service. [FeatureStarlarkPeriodicPosts.md](FeatureStarlarkPeriodicPosts.md) added a second trigger (`on_timer` on a declared interval) and two outbound capabilities, `rest_get(url, headers=...)` for HTTP(S) and `room_post(room_id, text)` for KAM's own rooms, plus the `json` and `time` modules ([examples/periodic.star](examples/periodic.star) is the weather post built on them).

YAML remains the source for node, radio, and channel configuration. SQLite becomes the source of truth for automation script definitions and their enabled state. Advert and group-text records remain in SQLite as they are today.

### Implemented Behavior

- Node startup creates the automation schema using a separate SQLite connection. If this setup fails, automation stays disabled while core radio ingestion continues.
- ECHO is an ordinary script. The native `internal/echo` service, `models.EchoConfig`, and the `legacy_echo_v1` migration were removed; databases that already ran the migration keep their `builtin.echo` row, and a leftover `echo:` block in `kam.yml` is ignored.
- A single worker processes a bounded 128-event queue in order. Enabled scripts run sequentially in stable script-ID order. Queue saturation is non-blocking and logged; shutdown cancels the active invocation and drops queued events with a log entry.
- Each invocation initializes fresh Starlark globals from its resident compiled program. Message dictionaries and path lists are frozen copies. The `reply` capability uses the existing sender and a best-effort 500 ms send timeout.
- The script routes listen on the unified local REST API (`monitor.listen`, default `127.0.0.1:8766`) without authentication ([FeatureUnifiedApi.md](FeatureUnifiedApi.md) merged the two listeners, retiring port 8765). The routes are `GET /scripts`, `GET /scripts/{id}`, `POST /scripts`, `POST /scripts/validate`, `PUT /scripts/{id}`, `POST /scripts/{id}/enable`, `POST /scripts/{id}/disable`, `POST /scripts/{id}/recover`, and `DELETE /scripts/{id}?revision=N`. Create/update/action requests carry an `expected_revision`; create uses zero. Create/update payloads wrap the script record in a `script` object. A missing `timeout_ms` defaults to 500, and unknown JSON fields are rejected. `enable` and `disable` change only the desired state: a `FROZEN` or `BROKEN` script stays inactive until `recover` (which recompiles the stored source and may set `timeout_ms`) or a source update. Name collisions and stale revisions return 409; unknown IDs return 404. Validate and save additionally reject string-literal `room_post` and `reply` targets that name an unconfigured room or a channel that is not enabled (computed targets are beyond that check).
- Because the API has no authentication, it serves only `localhost` or IP-address `Host` headers (DNS-rebinding guard) and requires `Content-Type: application/json` on `POST`/`PUT`, which browsers cannot send cross-site without a preflight that the API never answers.
- Journal reads: `GET /scripts/{id}/journal` returns the source fingerprints of superseded revisions (newest first), and `GET /scripts/{id}/journal/{fingerprint}` returns one version. A fingerprint is the first 8 bytes of the revision source's SHA-256, hex-encoded; revisions with identical source share it.
- A timeout freezes the script in memory immediately; if persisting `FROZEN` fails the error is logged and the script stays frozen until restart.
- Host functions are registered in one table (`hostFunctions` in `internal/automation/runtime.go`); compilation only accepts those names as predeclared, and each call receives the invocation context so it shares the script deadline. Adding a capability means adding an entry there, as done for `rest_get` and `room_post`.
- Status changes (`BROKEN`, `FROZEN`) and API mutations (save, enable/disable, delete) are logged to the console, together with queue drops and script errors.

## Proposed Runtime Contract

### Script shape

Each script exports at least one entry point. `on_group_text(message)` runs for every decoded group text; `on_timer(now)` runs on the schedule the source declares — the interval in `timer_interval_minutes` ([FeatureStarlarkPeriodicPosts.md](FeatureStarlarkPeriodicPosts.md)) or the cron expression in `timer_schedule` ([FeatureStarlarkTimerSchedules.md](FeatureStarlarkTimerSchedules.md)); exactly one timer line may be set. A script needs one of the two, or both:

```python
def on_group_text(message):
    pass
```

A script is compiled and checked for its entry points before it can be enabled. Scripts execute with a fresh Starlark thread per invocation; persistent state must not be hidden in module globals. Events are processed sequentially in the first release, so event ordering is deterministic and scripts need no internal locking.

The weather script that shipped is the opposite of this earlier sketch: no coordinate syntax and no provider adapter, just the operator's own API URL on a timer ([examples/periodic.star](examples/periodic.star), described in [FeatureStarlarkPeriodicPosts.md](FeatureStarlarkPeriodicPosts.md)):

```python
timer_interval_minutes = 15
API_URL = "https://api.weatherapi.com/v1/current.json?key=YOUR_KEY&q=Emmen"

def on_timer(now):
    body, status = rest_get(API_URL)
    if status != 200:
        return
    current = json.decode(body)["current"]
    room_post("lobby", "Emmen %s°C, feels %s°C, %s" % (
        current["temp_c"], current["feelslike_c"], current["condition"]["text"]))
```

### Event data

The initial event is a read-only Starlark struct or dictionary with stable, documented fields:

| Field | Type | Meaning |
|---|---|---|
| `channel` | string | Normalized channel name, such as `#public`. |
| `sender` | string | Parsed sender name. |
| `body` | string | Message body after sender-prefix parsing. |
| `timestamp_unix` | integer | Message timestamp in Unix seconds. |
| `hop_count` | integer | Number of relays from the received path. |
| `hop_stations` | list of strings | Hex-encoded path hashes. |
| `has_rx_meta` | bool | Whether modem RxMeta was received. |
| `snr_quarter_db` | integer | Signed SNR value in quarter-dB units; meaningful only when `has_rx_meta`. |
| `rssi_dbm` | integer | Signed RSSI in dBm; meaningful only when `has_rx_meta`. |
| `time_drift_seconds` | integer | Parsed message time drift, used by the example ECHO reply. |
| `share_url` | string | Absolute link to the message's summary page, `public_url + "/" + share_code`; empty when `public_url` is unset. `share_code` is derived from the message content and path at parse time, so it is the same value the stored row carries (API-MS-1, API-MS-3). |

The exposed values must be copied/immutable from the script's perspective. Do not expose Go pointers or mutable parser objects.

### Host capabilities

Host functions are explicit capabilities, not implicit language features:

- `reply(channel, text)`: enqueue a send through `send.Sender`. It must not write to the serial port directly; the existing packet builder enforces the radio frame format.
- `gps_coordinates(text)`: post-v1 helper to parse supported coordinate forms and validate latitude/longitude ranges. It performs no I/O.
- `weather_forecast(latitude, longitude)`: post-v1 capability. KAM selects a configured provider, enforces a strict request timeout and rate limit, validates coordinates, and returns a small normalized result. Scripts cannot choose arbitrary URLs or headers.
- `message["share_url"]`: the shareable message-summary link for the message the script is handling, built from `public_url` in `kam.yml` and the message's content-derived share code (`API-AU-6`). Empty when `public_url` is unset. It performs no I/O.

Host functions that perform I/O receive the invocation context and enforce their own deadlines. Starlark execution-step limits do not bound time spent inside Go host functions.

## SQLite Storage Design

Add an idempotently created `automation_scripts` table. Exact SQL can follow existing SQLite conventions; the proposed logical schema is:

```sql
CREATE TABLE IF NOT EXISTS automation_scripts (
  script_id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  source TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    timeout_ms INTEGER NOT NULL DEFAULT 500 CHECK (timeout_ms > 0),
    runtime_status TEXT NOT NULL DEFAULT 'READY'
        CHECK (runtime_status IN ('READY', 'BROKEN', 'FROZEN')),
    last_error TEXT,
  revision INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS automation_script_journal (
  journal_id INTEGER PRIMARY KEY AUTOINCREMENT,
  script_id TEXT NOT NULL,
  name TEXT NOT NULL,
  source TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  enabled INTEGER NOT NULL,
  timeout_ms INTEGER NOT NULL,
  runtime_status TEXT NOT NULL,
  last_error TEXT,
  revision INTEGER NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  archived_at INTEGER NOT NULL DEFAULT (unixepoch()),
  UNIQUE (script_id, revision)
);
```

Design notes:

- Use stable IDs (for example `builtin.echo`) so API renames do not change identity.
- `name` is a human-facing unique identifier; reject empty names and reserved IDs/names as appropriate.
- `source` stores UTF-8 Starlark source, not compiled bytecode. Compile on startup and on update; bytecode compatibility is not a persistence concern.
- `timeout_ms` is the per-script execution budget in milliseconds. It defaults to 500 and can be tuned by the system administrator through the KAM API. The implementation may use interpreter instruction accounting internally to enforce this wall-clock timeout, but that is not a separate script setting.
- `runtime_status` is persisted as `READY`, `BROKEN`, or `FROZEN`, defaulting to `READY`. `enabled` is the operator's desired state; a script is runnable only when enabled and `runtime_status = 'READY'`.
- `last_error` stores the latest error detail associated with `BROKEN` or `FROZEN`. It is not an error history. Whenever a status transition sets `runtime_status = 'READY'`, clear `last_error` to `NULL` in the same SQLite transaction.
- `revision` increments on every source or enabled-state change and supports optimistic concurrency in the API.
- Do not persist run queues, compiled programs, mutable globals, or per-invocation logs in this table. Persist the latest `last_error` with `BROKEN`/`FROZEN`; also log failures to the console.
- `automation_script_journal` stores superseded revisions. `Save` (also used by enable/disable and recover) copies the revision being replaced into the journal in the same transaction before the update; `Delete` journals the final revision before removing it. A new script writes no journal row until it is first replaced. Each row stores its `fingerprint` (the first 8 bytes of the source's SHA-256, hex), computed in the archive `INSERT` by the registered `kam_source_fingerprint` SQL function. Versions are read newest-first by `revision`, and `UNIQUE (script_id, revision)` keeps archiving idempotent. This is version history, not per-invocation or error history.
- Script reads and writes use a dedicated repository interface. Do not add script methods to `kiss.Persistence`; the router should not know about script storage.
- Use transactions for script update + revision increment. Require a positive timeout; 500 ms is the default and administrators may choose a different value without an application-imposed maximum.
- There are no product-level v1 caps on script count, source length, or per-script reply rate. Administrators accept responsibility for the timeout they configure. The event queue remains bounded as an internal safeguard for packet routing, not as a per-script policy limit.

There is no data-migration registry. The `app_migrations` table that once recorded `legacy_echo_v1` was removed with that migration; add one again when a future data migration needs a durable marker.

## Script Lifecycle and Execution

### Startup

1. Open SQLite and ensure the automation schema exists.
2. Load all script rows and their timeout/status into memory.
3. Compile and validate each script, including the required entry point and allowed host names. Compilation occurs on every process load; compiled programs are process-local and are not stored in SQLite.
4. Mark compile/validation failures `BROKEN`, persist the diagnostic in `last_error`, log it to the console, and leave the script inactive. A broken script must not prevent radio/node startup.
5. Preserve `BROKEN` and `FROZEN` across restart; a successful compile alone must not silently re-enable a failed script. Only enabled `READY` scripts are dispatched.
6. Start the automation worker and subscribe its non-blocking event-enqueue handler to `SubscribeGroupText`.

The API and database are the only writers of script definitions. The existing YAML file watcher remains responsible for channel configuration and must not overwrite automation rows.

### In-memory and storage behavior

- Load each script record from SQLite once during automation startup, then keep its compiled Starlark `Program`, timeout, and status in the in-memory runtime registry for the lifetime of the process (or until that script is updated, disabled, deleted, frozen, or marked broken).
- For each message, invoke the resident compiled program with fresh per-invocation Starlark execution state. Do not reload or recompile the source from SQLite for each event, and do not retain mutable Starlark globals between events.
- Normal event processing performs no reads or writes to the `automation_scripts` table. SQLite access occurs at startup, KAM API mutations, and meaningful status transitions such as marking a script `BROKEN` or `FROZEN`; successful invocations do not write script state. Only the latest `BROKEN`/`FROZEN` error is persisted in `last_error`, not a history.
- An API mutation persists and compiles a candidate once, then replaces the in-memory program only after the DB transaction succeeds. A restart reloads and recompiles scripts from SQLite.

### Event path

```mermaid
flowchart LR
    Router["KISS route loop"] -->|"non-blocking enqueue"| Queue["bounded group-text event queue"]
    Queue --> Worker["single automation worker"]
    Worker --> Dispatch["enabled scripts, sequentially"]
    Dispatch --> Starlark["Resident Starlark program<br/>timeout-controlled invocation"]
    Starlark --> Host["restricted host functions"]
    Host --> Sender["send.Sender / bounded provider client"]
    Sender --> TX["Manager TX queue"]
```

- Use one bounded queue and one worker initially; events and scripts execute sequentially. This matches the expected low, infrequent trigger volume and preserves ordering.
- The route-loop callback must use a non-blocking enqueue. On saturation, drop the automation event and log to the console. Never block packet routing.
- The worker takes a stable snapshot of enabled `READY` programs for each event. A script update compiles first, then atomically replaces that script's active program.
- Apply the script's `timeout_ms` to every invocation. The default is 500 ms; the system administrator may tune it and accepts responsibility for long values. If execution exceeds its timeout, mark that script `FROZEN`, persist the status and error detail in `last_error`, log the error to the console, and do not dispatch future events to it until explicit operator recovery. Interpreter interruption/instruction accounting may be used internally to enforce this timeout, but there is no separate user-configurable execution-step limit.
- Ensure all host capabilities share the invocation deadline. A Go host function that ignores cancellation could defeat the timeout and stall the single worker; host functions must therefore be context-aware and tested for prompt cancellation.
- Log non-timeout runtime errors to the console and continue processing later scripts. Such an error does not change the script status or write to SQLite; only load-time compile/validation failures mark `BROKEN`, and timeout overruns mark `FROZEN`.
- Shutdown stops event intake, then drains or explicitly drops the bounded queue according to a documented shutdown policy, then joins the worker before stopping the manager. Do not let scripts enqueue after the KISS write loop exits.

### API update semantics

For create/update/enable/recover:

1. Accept the request only through the on-device KAM API. This initial API uses a single system-administrator model; it has no per-user script ownership or multi-tenant ACLs. Bind it to loopback HTTP only.
2. Validate ID/name uniqueness, positive timeout, and expected revision.
3. Compile candidate source in memory and verify its required entry point and allowed built-ins.
4. Persist source, enabled state, timeout, status, last_error, and revision in a SQLite transaction.
5. After commit, atomically publish the compiled program. If commit fails, keep the current active program unchanged.
6. Return revision and validation/activation status.

For disable/delete, update persistent state first, then atomically remove the program from the active snapshot. `builtin.echo` is not protected: the system administrator may edit or delete it like any other script. Nothing recreates a deleted ECHO script on later startups. `recover` clears `FROZEN` or `BROKEN` only after the source compiles and validates; it may also update the timeout. A successful recovery or source update sets status to `READY` and clears `last_error` in the same transaction; a newly detected compile/validation failure sets `BROKEN` and records its error. Use optimistic concurrency (for example `If-Match` revision) to prevent lost updates.

## Security and Execution Policy

- Choose the Go Starlark implementation (`go.starlark.net/starlark`) and pin a reviewed module version.
- Scripts receive only predeclared functions and immutable message values. Do not expose `os`, filesystem, sockets, arbitrary URL fetch, shell, Go reflection, database handles, or KISS manager internals.
- Expose script management through loopback HTTP only; do not bind it to LAN interfaces. The first release has one system-administrator trust model, not per-user identities, ownership, or ACLs.
- Do not add product-level caps on script count, source length, reply rate, or administrator-configured timeout in v1. The configured per-script timeout is the execution budget. The bounded event queue is retained only to keep packet routing non-blocking.
- Log compile failures, runtime errors, timeouts, and queue drops to the console. Persist the latest `last_error` with `BROKEN`/`FROZEN`, clear it on `READY`, and do not add an error-history table or per-invocation database writes.
- Weather/provider security controls (TLS, provider allowlisting, response-size limits, caching, and request rate limits) are post-v1 and belong to the provider adapter, not the first-release script runtime.
- Store provider credentials outside script source, preferably environment/secret configuration; never return them to scripts or API reads.
- Treat incoming message text and parsed coordinates as untrusted. Validate coordinate ranges and escape/limit generated replies.

## ECHO as a Script

The former native ECHO service is gone. Its behavior lives in the example script [examples/echo.star](examples/echo.star); an operator edits its three settings (`CHANNELS`, `MENTION`, `NODE_NAME`) and installs it through the KAM API (see the README).

### Behavior

- Match only the configured channels.
- Ignore messages sent by the local node.
- Match the mention only when the next character is not a word character (`[A-Za-z0-9_]`), judged at the first occurrence of the mention in the body.
- Reply with the sender (or `someone`), hop count, SNR/RSSI when RxMeta is present, and time drift, through `reply` with its 500 ms best-effort send budget.

`TestEchoExampleScript` pins these replies, including the cases carried over from the native service's tests.

### Retirement of the native implementation

- Removed: `internal/echo`, `models.EchoConfig` and the `echo:` section of `kam.yml`, and the one-time `legacy_echo_v1` migration with its `app_migrations` table. The migration window was closed explicitly, so nothing reads legacy `echo:` YAML any more: a leftover block is ignored, and a fresh install has no ECHO until the example is installed.
- Databases that already ran the migration keep their `builtin.echo` row. It is an ordinary script: editable, deletable, and never recreated.
- Downgrade: an older binary still reads YAML `echo.enabled`. Restore the `echo:` block only if you intend to run that native service, and disable `builtin.echo` first to avoid duplicate replies.
