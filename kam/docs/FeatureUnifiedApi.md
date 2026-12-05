# Feature: Unified local REST API

KAM's REST surface on the local device: one loopback listener serving script
management *and* the monitoring resources (status, events, channels, rooms), built
as a transport-only package that hands every operation to the capability that
already owns the data. The live service is described in
[APIdetails.md](APIdetails.md); this file explains why the transport is shaped the
way it is, and what it is not allowed to do.

## 1. Summary

KAM once served two REST APIs: a Local Management API on the fixed port 8765
for Starlark scripts, and a monitor API on `monitor.listen` (default 8766) for
status, events, channels and rooms. Two `http.Server`s, two shutdown paths, two
`GET /` indexes, two loopback guards with different `403` texts, two `writeJSON`
helpers. Both are now one listener in `internal/api`, with the ring in
`internal/events` and the seams defined next to the handler.

**The governing rule.** The handler handles requests and hands the processing to
internal capabilities. It implements no KAM capability and decides nothing about
KAM's behaviour: it parses, validates shape, applies transport policy, and
translates between HTTP and capability calls.

Plain words for terms used below:

- **Capability** — the part of KAM that owns something real: the script runtime, SQLite persistence, the event ring, the room worker, the radio.
- **Transport** — the HTTP layer: routing, decoding, status codes, JSON. It owns the shape of responses, not the meaning.
- **Seam** — the narrow interface (or function) through which the handler calls a capability. Defined next to the handler; implemented by the composition root.
- **Composition root** — `internal/node`. It builds the capabilities, writes the adapters that satisfy the seams, and hands the finished handler to one listener.
- **Guard test** — a plain Go test that fails the build when a package violates its dependency rule.

## 2. Design

### 2.1 The governing rule, made observable

The rule "the handler has a very strict responsibility and implements no KAM capability" is only real if it is checkable. Three mechanisms make it so:

1. **A dependency rule written down:** `internal/api` may import the Go standard library and `internal/models` (shared data types) — nothing else from this repository. Capability packages (`kiss`, `room`, `automation`, `db`, `events`) never import `internal/api`. `AGENTS.md` and [APP_STRUCTURE.md](APP_STRUCTURE.md) state the rule (UA-D-3).
2. **A guard test:** [internal/api](../internal/api) carries a test that walks the package's `.go` files with `go/parser` and fails on any import under `kam.bytecoder.nl/internal/` that is not `models` (UA-V-1). Stdlib-only, no new dependency (`AGENTS` philosophy: no new dependency unless it clearly pays off).
3. **A review question recorded once:** does this line make a decision, or translate one? Decisions belong to capabilities; translation belongs to the handler. §2.4 lists the package moves.

### 2.2 What stays in the handler, what a capability owns

| Handler (`internal/api`) keeps | Capability keeps |
|---|---|
| Route table and the single `GET /` discovery index | Starlark compilation, FROZEN/BROKEN state, recovery |
| Loopback Host guard, JSON Content-Type check for POST/PUT | Revision compare-and-set and name-uniqueness rules |
| Body decode with unknown-field rejection, paging limit clamps | `timeout_ms` defaulting (moved here from the handler; UA-D7) |
| Transport policy: ≤ 8 concurrent requests, 5 s deadline, panic recovery | SQLite persistence and writer queues |
| Error → status-code translation (`404`/`409`/`422` from the seam's `ScriptError` classes, written by node's adapter from `automation.ErrScriptNotFound`, `ErrScriptConflict` (see UA-D8)) | Domain error definitions (`ErrScriptNotFound`, `ErrScriptConflict`, …; UA-D8) |
| Wire shapes (JSON structs and tags) for every response | What the resource *is*: scripts, channels, rooms, events, counters |
| The two endpoint contracts that are genuinely HTTP's: a `POST /scripts` create carries revision `0`, and `validate` changes nothing | Everything the response *means* |

The line, applied to today's code: the handler defaulting `timeout_ms` to 500 ([API-A] L69-71, L86-88) is capability policy and moves down; a create carrying `expected_revision: 0` is the endpoint's documented contract (`PAI`) and stays.

### 2.3 The five seams

| Seam | Shape | Implementation | Wired in |
|---|---|---|---|
| Scripts | `api.Scripts` interface: `List`, `Get`, `Save`, `Delete`, `SetEnabled`, `Recover`, `Validate` | Adapter in `internal/node/scripts.go` over `automation.Runtime` (maps `db.AutomationScript` ↔ `api.Script`; UA-D6) | `node.startAPI` |
| Status | `func() api.Status` (plain function) | Status provider assembled in `internal/node/status.go` | `node.startAPI` |
| Events | `api.EventsSource`: `Page` returns the wire shape (`EventsResponse`), `Stats` the ring snapshot | The `internal/events` ring behind a small field-copy adapter in `internal/node/events.go` (UA-D5) | `node.startAPI` |
| Channels | `api.ChannelReader` (exists as `monitor.ChannelReader`, moved unchanged) | Adapter in `internal/node/channels.go` | `node.startAPI` |
| Rooms | `api.RoomSource`: reads, `RemoveClient`, `DeletePost`, `ForceAdvert`; not-found verdicts cross as `api.ErrRoom…` sentinels | Adapter in `internal/node/rooms.go` wraps `room.Service` calls on the room worker | `node.startAPI` |

The ring's seam exists for the dependency rule, not for polymorphism (UA-D5): it has no alternative implementation worth one, the monitor tests exercise the real ring through the same adapter shape node uses, and [FeatureKamApi.md API-EV-10](FeatureKamApi.md) concerns its locking, not its interface. The first attempt handed the concrete `*events.Ring` to the handler, but that parameter forces an `internal/events` import into `internal/api` — the guard test (UA-T-1/UA-D10) failed on its first run and the seam won by the exact mechanism this feature built to enforce its own rule. The same logic settled how script errors cross the seam (UA-D8's refinement): the handler can never apply `errors.Is` against `automation.ErrScriptNotFound` without importing `automation`, so the `Scripts` errors are classified at the seam — node's adapter wraps the capability's sentinels into `*api.ScriptError` (class + the capability's own message), and the handler maps class → status. `MonitorStats` stays on the runtime rather than the seam: the status snapshot is composition-root code, which may name the capability it composes.

Scripts were the original motivator for seams: the automation runtime is the first of several possible script engines, and its current concrete coupling is exactly the drift the guard test now catches.

Today's `API-M` reaches into ring internals (`len(ring.events)` for the capacity in `/v1/status`). After extraction that becomes `ring.Stats()` — same value, no cross-package field access.

### 2.4 Package moves

- `internal/monitor` **dissolves**. Routes, DTOs, middleware, error mapping and the index move to `internal/api`; its `api_test.go` split along the same seam; the ring moves to `internal/events` with its lock behaviour and tests untouched.
- `internal/events` (new, tiny) holds the bounded ring. It imports only `models`. `kiss.Manager` and `room.Service` keep recording `models.MonitorEvent` through the existing `models.MonitorSink` interface — the radio path gains no dependency on any HTTP package (GL-5).
- `internal/automation` keeps the runtime and loses HTTP: `NewAPI`, `ServeLocalAPI`, `ListenLocalAPI`, `listenLoopback`, `LocalAPIAddress` and `requireLocalJSON` leave the package; in their place come the domain sentinels and default application (UA-D7, UA-D8). The loopback/JSON guards move to `internal/api` as the single implementation (UA-D11).
- `internal/node` stays the composition root: it keeps the channel/room adapters, gains the script adapter, and holds the one `http.Server`.
- `internal/models` does not change (UA-D5 rationale: `MonitorEvent` with its JSON tags already lives there and is shared by the recording path).

Final shape:

```mermaid
flowchart TD
    N["internal/node<br/>composition root:<br/>adapters + one listener"] --> API["internal/api<br/>transport only:<br/>routes · decode · validate · middleware<br/>status codes · wire DTOs · discovery index"]
    API -- "stdlib + internal/models only" --> MODELS["internal/models<br/>shared data types"]
    API -- "five seams" --> CAPS["automation · events ·<br/>channels and rooms via readers"]
    N --> CAPS
    CAPS --> E["internal/events<br/>bounded ring"]
    CAPS --> DB["internal/db · kiss · send · room"]
    E --> MODELS
```

### 2.5 The merged listener and its behaviour changes

One `http.Server` on `monitor.listen` (default `127.0.0.1:8766`), built where `monitor.Listen` is built today, with the same server timeouts. The behaviour changes below are stated once, here, and then in the docs (UA-D-*); they are not repeated as warnings elsewhere.

| # | Change | Reason |
|---|---|---|
| 1 | Port 8765 stops listening; scripts move to the monitor's address. Paths stay `/scripts`, `/scripts/{id}`, … — clients change the port only. | UA-D1, UA-D4 |
| 2 | `monitor.enabled: false` now disables script management too (today it stays up on 8765). | UA-D3 |
| 3 | When automation failed to start, script routes answer `503 {"error":"automation is disabled"}` instead of the port being closed. | UA-D9 (rooms' existing pattern) |
| 4 | The 8-slot limit, 5 s deadline and panic recovery now also apply to script endpoints. | UA-D11 |
| 5 | The loopback guard, JSON Content-Type check and unknown-field rejection become rules of the whole listener; the `403`/`415` message texts unify on one wording each. | UA-D11 |
| 6 | `GET /` returns one combined endpoint list; the `script_api` pointer field is dropped. | UA-D12 |
| 7 | Shutdown ordering simplifies to one HTTP shutdown; [SYSTEM_DESIGN.md §6](SYSTEM_DESIGN.md) says so. | follows from UA-UA-D1 |
| 8 | One response writer for the whole listener: script endpoint bodies drop the trailing newline the old writer appended, gain `Cache-Control: no-store`, and are capped at 8 MB like every other response. | UA-D11 (one middleware stack, one writer) |

## 3. Requirements

| ID | Requirement |
|---|---|---|
| **Listener** | |
| UA-L-1 | One loopback listener serves the script and monitoring surfaces; port 8765 no longer opens. |
| UA-L-2 | `monitor.enabled`, `monitor.listen`, `monitor.event_ring` keep their meaning and defaults; `enabled: false` removes the whole listener. |
| UA-L-3 | The listener binds loopback only and refuses a non-loopback bind (existing `listenLoopback` behaviour, moved). *(Bind flexibility superseded by [FeatureKamApi.md](FeatureKamApi.md) API-D20: loopback remains the default; the operator may name any IP address or all interfaces.)* |
| UA-L-4 | One shutdown path; `Node.Run` stops the single server with the existing 5 s grace. |
| **Transport** | |
| UA-T-1 | `internal/api` imports only the standard library and `internal/models`; no capability package imports `internal/api`. |
| UA-T-2 | The import rule is enforced by a guard test that runs in `go test ./...`. |
| UA-T-3 | Loopback Host guard, JSON Content-Type on POST/PUT, unknown-field rejection, 8-slot limit, 5 s deadline and panic recovery wrap the whole surface. |
| UA-T-4 | Error mapping consumes the seam's own error classes — for scripts, `ScriptError` classes written by node's adapter from capability sentinels; transport never names `db.*` or `automation.*` sentinels directly. |
| UA-T-5 | `GET /` serves the single combined index (`api`, `api_version`, `endpoints`, `docs`); no `script_api` field. Endpoints of a disabled capability stay listed and answer `503`. |
| UA-T-6 | No response contains a channel key or room password. |
| **Capabilities** | |
| UA-C-1 | Scripts are served through the `api.Scripts` seam; the handler holds no `*automation.Runtime`, no `db` types. |
| UA-C-2 | `timeout_ms` defaulting (and equivalent `validate` defaulting) is applied by `automation`, not by the handler. |
| UA-C-3 | `automation` exports its domain sentinels (not-found, conflict, name-taken; every unclassified failure is invalid) and the handler maps the seam's `ScriptError` classes to `404`/`409`/`422`. |
| UA-C-4 | The ring lives in `internal/events`, imports only `models`, keeps the short-lock copy/page behaviour and its tests, and exposes `Page`/`Stats`; `kiss` and `room` record through `models.MonitorSink` unchanged. |
| UA-C-5 | The status seam stays a plain function; channel/room reader seams move unchanged. |
| **Behaviour** | |
| UA-B-1 | Script JSON responses are byte-identical to today's (`PAI` script object) modulo the one-writer consequences of §2.5 row 8; monitor responses are byte-identical; index changes are limited to §2.5 row 6. |
| UA-B-2 | When automation is off, script routes answer `503 {"error":"automation is disabled"}`. |
| UA-B-3 | Empty lists are arrays, never `null`, on every route (API-D13). |
| **Documentation (ships in the same change, GL-7)** | |
| UA-D-1 | [APIdetails.md](APIdetails.md) describes one listener: intro, quick-check curls, script and monitor sections merged under the new address, index example without `script_api`. |
| UA-D-2 | [README.md](../README.md) merges the "Backend Monitoring API" and "Local Management API" sections; every 8765 example updated. |
| UA-D-3 | [APP_STRUCTURE.md](APP_STRUCTURE.md): package graph and responsibility rows replaced (`internal/api` transport-only, `internal/events` ring, automation without HTTP); the `MonitorSink`/ownership sentences updated to name the unified listener. |
| UA-D-4 | [SYSTEM_DESIGN.md](SYSTEM_DESIGN.md): goroutine rows 7a and 7d become one row; shutdown ordering shows one HTTP shutdown; module map rows follow. |
| UA-D-5 | [AGENTS.md](../AGENTS.md): the endpoints-slices rule names the single `endpoints` slice in `internal/api`; the §2.1 dependency rule is added to the project docs. |
| UA-D-6 | Corrections recorded: [FeatureKamApi.md](FeatureKamApi.md) UA-D4 superseded, [FeatureStarlark.md](FeatureStarlark.md) address updated, [FeatureKissModem.md](FeatureKissModem.md) KM-UA-D8 shared-mux note marked resolved. |
| UA-D-7 | Docs match the live service: the index response, the reference doc and the README use the same route list. |
