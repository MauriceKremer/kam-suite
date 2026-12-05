# Decisions

Every decision has an id, an outcome and the reason. Ids are namespaced by the
feature that took them, because each feature once numbered its own table from
D1 and a bare `D5` named four different decisions. Cite them as `RS-D5`.

Ids keep the number they had in their feature's table, so old references stay
traceable.

## KAM API

Recorded 2026-10-11.

| ID | Decision | Outcome |
|---|---|---|
| API-D1 | How KAMmon receives live data | **Cursor pull over REST.** `GET /v1/events?after=N`, polled every 1-2 s. No streaming. |
| API-D2 | What survives a KAMmon restart | **Nothing on disk.** KAMmon backfills from the KAM event ring and labels its history start. |
| API-D3 | Local admin versus web viewer | **One listener, roles by user**, in KAMmon. Admin actions are accepted only from loopback. Not a KAM concern. |
| API-D4 | Where the endpoints live | **A separate monitoring listener** on KAM, default `127.0.0.1:8766`. The script routes stay on 8765. *(Superseded by UA-D1: one listener serves both.)* |
| API-D5 | Modem changes | **Apply, then save to `kam.yml`.** One source of truth; the reset probe reuses the saved values. |
| API-D6 | Room client management | **List and remove clients.** Existing password-granted radio roles are shown read-only; no add-by-key or role-editing API.  |
| API-D7 | What web viewers see | **Per-channel `admin_only` setting in `kam.yml`.** KAM always returns full data and marks each channel and message `viewable` (the opposite of `admin_only`); a client decides what it shows to whom.  |
| API-D8 | Chart history | **Event ring of 8192 events**; the 24 h range fills while KAMmon runs. |
| API-D9 | KAMmon UI | **Go templates and htmx.** KAM is not affected. |
| API-D10 | Starlark build tools | **Dry run plus in-memory run information.** |
| API-D11 | Web roles versus MeshCore room roles | **Preserve existing MeshCore room behavior.** KAMmon owns web authentication and web-user roles. KAM keeps room passwords and radio sessions; the previously proposed pinned roles are withdrawn. |
| API-D12 | Default state of the monitoring listener | **On by default**, reads and changes both, loopback only (the recommendation was off by default). `monitor.enabled: false` removes it completely. *(The bind location is superseded by API-D20: the operator may move it off loopback.)* |
| API-D13 | List responses | **Named envelopes**, such as `{"channels":[]}`. Empty lists are arrays, never `null`. |
| API-D14 | Event pagination | **Keep `last_seq` and add `next_after`.** The first describes KAM's ring, the second tells a client where to continue. |
| API-D15 | Failed modem changes | **Restore on failure**, including save failure. If restoration fails, report uncertainty and pause TX while RX continues. |
| API-D16 | Signal reporting | **Always enabled**, as today. Read-only status; no new YAML field or editable switch. |
| API-D17 | Recording cost | **Short lock, bounded copy.** Encode JSON and write responses after releasing it; test contention rather than promise zero waiting. |
| API-D18 | Dry runs | **Synchronous and bounded:** 500 ms default, 3000 ms maximum, one at a time, at most 16 replies and 4096 UTF-8 bytes in captured channel names and text. |
| API-D19 | Naming | **KAM API.** The API is not limited to KAMmon: any local program may use it, so it is named after KAM, not after its first client. Earlier text and file names said "Monitor API for KAMmon"; renamed 2026-10-23. |
| API-D20 | Where the listener binds | **Loopback by default; the operator may move it.** `monitor.listen` can name any IP address of KAM's interface, or an empty host for all interfaces; hostnames are rejected, and the `Host` guard refuses domain names while accepting address headers. Serving the unauthenticated listener beyond loopback is the operator's choice, not KAM's to prevent. |

## Unified local REST API

Recorded 2026-10-23.

| ID | Question | Options considered | Outcome |
|---|---|---|---|
| UA-D1 | One listener where? | Monitor's `8766`; script's fixed `8765`; a new fixed port | **The monitor's listener (default `127.0.0.1:8766`).** It is the configurable one, it is default-on (API-D12), and monitoring routes keep their address — the smallest possible change for the largest client (KAMmon) |
| UA-D2 | Keep `monitor.*` config keys? | Keep; rename to `api.*` | **Keep.** Renaming buys a prettier key at the cost of every existing `kam.yml` and doc. Revisit only if a second listener ever appears |
| UA-D3 | What does `monitor.enabled: false` mean after the merge? | Disables everything; always-on listener regardless | **Disables everything.** Today's split leaves a write-capable, unauthenticated script listener up even with monitoring "off" (API-D12 accepted that posture); one knob with one meaning is simpler, and the security posture is unchanged either way.  |
| UA-D4 | Script paths under `/v1`? | Keep `/scripts` shapes; fold into `/v1/scripts` | **Keep the shapes.** A client change is unavoidable (port); a path change adds nothing. The `/v1` prefix stays monitor-historical, documented once |
| UA-D5 | Where does the ring live? | Stay in the merged package; `internal/events` with `models.MonitorEvent`; read-only interface in `api` | **`internal/events`; the handler sees `api.EventsSource`, node wraps the ring.** The original hand-off — concrete `*events.Ring` passed to `api` — failed the feature's own guard test on its first run: the parameter required an `internal/events` import into `internal/api` (UA-T-1). The seam won by the mechanism UA-D10 built to enforce the rule; `events.Page` sheds its JSON tags because wire shapes live in `api` |
| UA-D6 | How does the handler get scripts? | `api` imports `db` directly; consumer interface + node adapter; `automation` returns `api` own DTOs | **Consumer interface `api.Scripts` + adapter in `node`.** First two options violate UA-T-1 or invert ownership; the adapter cost (~30 lines, same pattern as channels/rooms) is the price of the boundary |
| UA-D7 | Who applies `timeout_ms` defaults? | Handler (today); capability | **Capability.** It is resource policy, not HTTP shape; `db.DefaultAutomationTimeout` already names the value one level below the handler today |
| UA-D8 | Which sentinels does the handler map? | `db.Err*` directly (today); automation-owned domain sentinels | **Automation owned, classified at the seam.** The handler should not know which storage engine backs a capability — and it cannot name `automation`'s sentinels either, because UA-T-1 forbids the import (the same guard-test logic that settled UA-D5). So `automation` aliases its sentinels (`ErrScriptNotFound`, `ErrScriptConflict`, `ErrScriptNameTaken`), node's adapter wraps them into `*api.ScriptError` (class plus the capability's own message text, so the wire keeps today's bodies), and the handler maps class → status |
| UA-D9 | Script routes when automation is off? | Omit routes; serve `503` | **Serve `503 {"error":"automation is disabled"}`.** Matches rooms' existing disabled pattern, keeps port discovery stable, and the index stays truthful |
| UA-D10 (alias for UA-T-2) | Enforce the dependency rule how? | Convention only; guard test; external linter dependency | **Guard test.** Convention-only is what failed before; a linter dependency fails the philosophy bar for what a 40-line stdlib test does |
| UA-D11 | One middleware stack or per-route? | Stack the monitors globally; keep per-API stacks | **Global.** Two middleware stacks were the mechanism of drift. Script operations are SQLite-plus-compile, far inside the 5 s deadline |
| UA-D12 | Index payload after the merge? | Combined list, drop `script_api`; keep both fields | **Combined, field dropped.** `script_api` is a pointer to a listener that will not exist; no client reads `script_api` |

## KISS modem command layer

Recorded 2026-10-10; D2 and D8 differ from the recommendation.

| ID | Decision | Options | Recommendation | Outcome |
|---|---|---|---|---|
| KM-D1 | **Command scope** | Tier 1 now with crypto and `Reboot` deferred; all 26 typed; radio, power and events only | Tier 1 now. No consumer for modem crypto exists after RS-D1. | **Tier 1 now.** Tier 1 = radio, TX power, signal report, standard KISS parameters, diagnostics, events. |
| KM-D2 | **Request tracking** | One `exchange()` helper over the registry; per-method logic; Manager/router-owned tracking | Helper over the registry | **Manager/router-owned tracking** (differs). |
| KM-D3 | **Stale responses** | `Ping` barrier; quiesce window; accept the risk | `Ping` barrier | **`Ping` barrier after a timeout.** |
| KM-D4 | **`TxDone`/`TxBusy`** | Events plus writer-level gating; events only; blocking `Transmit` API | Events plus writer-level gating | **Events plus writer-level gating.** |
| KM-D5 | **Startup sequence** | Full sequence with three fatal steps; keep `SetRadio` + `GetRadio`; every step fatal | Full sequence | **Full sequence.** |
| KM-D6 | **Config and validation** | `tx_power_dbm` + `csma` block; `tx_power_dbm` only; none | Both, validated | **Both, validated.** Refinement: `tx_tail_ms` omitted from YAML. |
| KM-D7 | **Link loss and resets** | Fail-stop plus probe; fail-stop only; out of scope | Fail-stop plus probe | **Fail-stop plus 30 s probe.** `Reboot` stays deferred. |
| KM-D8 | **Operator exposure** | Read-only `GET /radio/status`; none yet; read and write endpoints | Read-only endpoint | **No HTTP surface yet** (differs). |
| KM-D9 | **Busy attribution** (added 2026-10-18) | Mirror busy errors to the TX gate while a request holds the slot; slot only, drop at gate timeout; drop both frames immediately | Mirror to the gate | **Mirror to the gate.** The 2026-10-18 hardware run showed that with a request slot open, the busy reply was consumed by the slot and the in-flight frame died at its gate timeout. The gate now sees every busy-classified error and KM-TX-3's backoff-and-resend runs. Worst case accepted: a duplicate transmission. |

## MeshCore room server

Recorded 2026-10-10; some entries differ from the recommendation that preceded them.

| ID | Decision | Options | Recommendation | Outcome |
|---|---|---|---|---|
| RS-D1 | **Identity custody** (hard to reverse: the public key is the room's address) | (A) KAM-held software identity. (B) Modem's own identity via `GetIdentity`/`SignData`/`KeyExchange`. | **A.** The modem protocol has no set-identity command and generates a key on first boot, so replacing or erasing the modem would silently change the room's address. Modem `EncryptData`/`DecryptData` take a caller-supplied key, so offloading them (as [SYSTEM_DESIGN.md §10.10](SYSTEM_DESIGN.md) suggests) gains nothing; only B's key exchange and signing need the modem. Keep an identity interface so B stays possible. | **A.** |
| RS-D2 | **Post retention and backlog** | Mirror the 32-post RAM queue, or durable store with a backlog window | Durable store; keep all posts within configured count/age; each login receives at most the newest N (default 32). | **Accepted.** |
| RS-D3 | **Role semantics** | Mirror the reference (`READ_ONLY` can post) or enforce intent | Enforce intent: only `READ_WRITE` and `ADMIN` post. Document the deviation. | **Accepted.** |
| RS-D4 | **Session persistence** | RAM only (reference) or persist | Persist role, cursor, out path and last client timestamp; recompute secrets. | **Accepted.** |
| RS-D5 | **Over-the-air CLI** | None, subset, full | None in v1; administer through the KAM API. | **Accepted.** |
| RS-D6 | **Region scoping** | Default scope plus known regions, or unscoped only | Support both; require the operator to choose, and warn when unscoped. Confirm key-name format first (R5). | **Accepted.** The key format is confirmed against the reference firmware. |
| RS-D7 | **Rooms per instance** | One, or N identities on one radio | One in v1. Key all state by identity so N later is additive. | **Decided: multiple rooms in v1** (recommendation was one). |
| RS-D8 | **Channel bridging** | In scope or later | Later. | **Accepted.** |
| RS-D9 | **Clock source in an outage** (no NTP, possibly no RTC) | Trust host clock, or guard with high-water marks | Guard with high-water marks; document the operator requirement. | **Decided: trust the host clock only** (recommendation was a guard). |
| RS-D10 | **Open rooms** | Allow blank guest password silently, or require explicit opt-in | Require `open_room: true`. A blank guest password already means anyone logs in as read-write under the reference `strcmp` rule (inferred from `RS.cpp`; the CLI doc lists the default as blank). | **Accepted.** |
| RS-D11 | **Where passwords live** (RS-CFG-2) | (A) environment variables, (B) a `0600` secrets file, (C) plain text in `kam.yml` | A: keeps secrets out of a file that `SaveKamConfig` rewrites at `0644`. | **C, plain text in `kam.yml`.** Consistent with the README Philosophy (enthusiast project, pragmatism over hardening) and with explicit channel `key_hex`, which is already plain text there. `SaveKamConfig` is unchanged. |
| RS-D12 | **Identity storage** (refines RS-D1) | Key file per room; inside SQLite; environment variable | Key file per room, mode `0600`. | **Key file per room** at `<database directory>/rooms/<id>.key`. The seed is generated, not hand-written, and KAM rewrites `kam.yml` (dropping comments), so it stays out of the yml. |
| RS-D13 | **Room limit** (RS-MULTI-5) | 2, 4 or 8 rooms | 4, a constant that can be raised after airtime measurement. | **4, raised to 10.** |
| RS-D14 | **Advert defaults** (RS-ADV-3) | Reference defaults; conservative (10 min / 12 h); minimal | Reference defaults. | **Zero-hop every 2 minutes, flood every 47 hours, plus one flood advert at start-up.** |
| RS-D15 | **Duty-cycle cap in this round** (RS-TX-3) | Basic cap in the scheduler; or document the gap | Basic cap. | **Basic cap:** sliding one-hour estimate, default 10%, defers pushes and adverts only. |
| RS-D16 | **Retention defaults** (RS-POST-7) | 1000 posts / 30 days; 200 / 7 days; unlimited | 1000 / 30. | **1000 posts / 30 days**; 0 means unlimited. |
| RS-D17 | **Operator access in this round** (RS-ID-3, RS-ADV-4, RS-OPS-2) | Log + CLI; log only; CLI + loopback API | Log + CLI. | **Start-up log and `kam room show`**; the HTTP endpoints followed in a later round. |
| RS-D18 | **Management writes in the loopback API** (RS-OPS-2, RS-ADV-4, refines D17) | Three routes: client removal, post deletion, forced advert | The management routes were added in a later round. | **Accepted (2026-11-15).** Role editing stays out: API-D11 leaves room roles to the radio login. Creating rooms and editing posts stay CLI/config work. |

## System details in the status response

| D | Topic | Alternatives considered | Decision |
|---|---|---|---|
| SS-D1 | How to opt in | (a) query flag on `/v1/status`; (b) new endpoint `GET /v1/system` | **(a) The flag** — the feature was requested as part of status, pollers keep one endpoint, no new route or index row. The existing index convention already carries query params in purpose/path text (`PUT /v1/modem/radio?preview=true`). |
| SS-D2 | Inside the throttle window | (a) serve cached snapshot; (b) reject with `429` | **(a) Cache** — a fast poller must not be punished; no new error class; `collected_at` makes staleness visible. Rejection adds an error surface nothing needs (AGENTS philosophy: simplest thing that works). |
| SS-D3 | Collection dependency | (a) stdlib-only, per-OS build files, Windows `null`; (b) `gopsutil` | **(a) stdlib-only** — six numbers, two well-known OS surfaces, no new dependency (AGENTS: no new dependency unless it clearly pays off). Switch trigger: when a real Windows (or BSD/other) node needs full parity, replace the per-OS files' internals with the metrics library behind the same `Collect` signature — the package boundary makes that a contained swap. |
| SS-D4 | Throttle scope | (a) whole `/v1/status`; (b) `system` section only | **(b) section only** — today's status fields are in-memory counters; only collection is worth metering. |
| SS-D5 | CPU signal | (a) load averages + cores (+ model), no percentages; (b) add usage `%` via sampled deltas in the cache; (c) per-core breakdown | **(a)** — percentages need two samples in time (extra state or a sleep inside the request) and per-OS code (Mach calls on macOS); load average is the portable top-summary signal and answers "is the machine overloaded". A later `usage_percent` (Linux `/proc/stat` delta across the cache window) is an additive field if wanted. |
| SS-D6 | Database size source | (a) `os.Stat` of db + WAL files; (b) `PRAGMA page_count * page_size` | **(a)** — one stat call, includes the WAL naturally, never touches the database handle from a request path. |
| SS-D7 | Disk scope | (a) filesystem of the DB; (b) all mounts; (c) configured filesystem | **(a)** — the only mount KAM can exhaust is the one it writes to (`kam.db`, WAL, room keys, logs). |
| SS-D8 | Knob name and default | `system_interval_sec` / `stats_interval_sec` / `system_throttle_sec`; default 5 vs 2 | **`system_interval_sec: 5`** — reads as "collect at most every x seconds", matches the block's `_sec` suffixes; 5 s is fast enough for a monitor dashboard, slow enough that even a 1 s poller cannot spin the disk. |

## Starlark periodic posts

| # | Decision | Rationale |
|---|---|---|
| AU-D1 | The interval is declared in script source as a module-level integer literal (`timer_interval_minutes`), not stored as a column and not configurable in `kam.yml`. | Source already is the single definition of a script's behavior; a column would add a migration and a second place scripts diverge from settings. The literal is machine-checkable at compile time. |
| AU-D2 | Timer floor is 1 minute, compile-enforced. | A typo must not become a tight loop hammering the radio, and minutes make the floor self-evident — no second-to-minute conversion to explain or get wrong. |
| AU-D3 | Timer entry is a separate `on_timer(now)` handler, and the group-text message dict is unchanged. | Reusing `on_group_text` for timer fires would make the name and the argument lie for scripts that never see group texts; a second entry point costs one compile check. |
| AU-D4 | Timer fires go through the existing bounded worker queue; no parallel dispatch. | Preserves the sequential-execution invariant and reuses timeout/freeze/snapshot logic verbatim; fire-and-recompute (no catch-up) keeps bursts impossible. |
| AU-D5 | `rest_get` returns `(body, status)`, GET-only, no allowlist/private-IP rules, no returned headers, 1 MiB cap. | The tuple mirrors how scripts read HTTP; the caps are correctness guards. KAM is single-operator; its scripts are trusted code, matching the README philosophy. |
| AU-D6 | Script posts are authored by the room's own identity, via a new bounded command channel into the room worker. | Room state is worker-owned (existing invariant); the room key is the anticipated author for system posts (db schema comment), and delivery/backlog/push then work with zero new mesh code. |
| AU-D7 | `room_post` resolves success at enqueue, not at persist; persist errors are logged and returned to the waiting script when the worker gets there within the caller's deadline, otherwise the post may still land. | The script's timeout budget should not be hostage to the room worker's push cadence; the documented race (ctx-first → post may still store) is harmless for periodic content. |
| AU-D8 | `json` and `time` are predeclared module values, not `load()`ed, and both host functions are compiled-in names even when the corresponding seam is nil (runtime call fails with a clear message). | No new dependency, no filesystem access, keeps `hostFunctions` a static table; nil-seam scripts fail loudly at the call site, not mysteriously at compile. |
| AU-D9 | The API script object gains one read-only `timer_interval_minutes` field derived from compiled state; no request-side handling. | Operators and dashboards should not parse Starlark to know a script's cadence; requests can't set it because storage never owns it. |
| AU-D10 | No database schema change; no `kam.yml` change. | The interval lives in source (D1); timers need no persistence beyond the script itself (Non-goals). |

## Starlark timer schedules

| # | Decision | Rationale |
|---|---|---|
| TS-D1 | Add a sibling declaration instead of replacing `timer_interval_minutes`. | Existing timer scripts keep working without migration and keep their tested behavior; the cost is a both-lines rejection rule, not a dual grammar forever — the runtime maps both onto one `timerPeriod` seam. |
| TS-D2 | Cron parsing via `robfig/cron/v3`, `@`-descriptors excluded. | The library handles the "next slot ≥ 1 s" computation correctly across DST; excluding `@every` keeps the floor structural (cron's smallest unit is a second) instead of adding a duration check to police. |
| TS-D3 | No seconds-less revalidation floor; one second is the floor. | The existing 1-minute floor applied to the interval literal; cron granularity is coarser than the guard, so the guard would be unreachable — and seconds are what tests and chatty operators legitimately want. |
| TS-D4 | Schedule text lives in source; the API reports it read-only (`timer_schedule`). | Same reasoning as the interval (AU-D1): source is the single definition, storage needs no column, and dashboards should not parse Starlark. |
| TS-D5 | Missed cron slots are skipped, matching the interval's no-catch-up rule. | The fire loop computes "next after now"; a worker restart cannot produce a burst of stale fires on an airtime-capped radio. |

## Starlark automations

- KAM API uses loopback HTTP only.
- The per-script timeout is the only operator-configurable execution limit. It defaults to 500 ms, must be positive, and has no application-imposed maximum; the system administrator accepts responsibility for tuning it.
- There are no product-level v1 caps on script count, source length, or reply rate. The event queue remains internally bounded to protect packet routing.
- Default `runtime_status` to `READY`. Persist current status and `last_error` for `BROKEN`/`FROZEN`; clear `last_error` when status changes to `READY`. Also log errors to the console; do not persist error history.
- Keep a version journal (`automation_script_journal`) of superseded script revisions, written when a revision is replaced or deleted. It is separate from `last_error`: successful invocations and status-only changes still write no history.
- If automation schema setup fails, continue core radio ingestion/persistence with automation disabled.
- Weather is post-v1. The Remote API and its authentication/authorization model must be designed separately before remote exposure.

## Requirement ids

Requirement ids (`API-*`, `KM-*`, `RS-*`, `SS-*`, `UA-*`, `AU-*`, `TS-*`) stay in
the feature doc they belong to, next to the behaviour they describe. The decision
ids above are what code comments cite.
