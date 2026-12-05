# Feature: KAM API

KAM's local REST API: one loopback listener for any program on the machine. KAMmon
is the first consumer, but the API is named after KAM because it is not tied to
one client. This file is the wire contract; the transport rules — one listener,
one middleware stack, a transport-only `internal/api` — are in
[FeatureUnifiedApi.md](FeatureUnifiedApi.md), and the live service is described in
[APIdetails.md](APIdetails.md).

## 1. Summary

The API serves four kinds of thing:

1. **An event ring.** A fixed-size, in-memory list of recent events (packets heard,
   packets sent, room activity, script runs), each with a sequence number. Nothing
   is written to SQLite; the ring is not a packet archive.
2. **Reads** of status, events, channels, rooms, adverts and the modem.
3. **Writes** for room clients and the modem radio, plus the script routes: CRUD,
   validate, enable/disable/recover, and a synchronous dry run with in-memory run
   information.
4. **The advert inventory** over the `adverts` table KAM already stores.

KAMmon polls `GET /v1/events?after=N` every one to two seconds, keeps its own in-memory history, and serves its own web pages. KAM never pushes and never authenticates anyone: it stays unauthenticated and loopback by default (API-D20). KAMmon adds the web login.

**KAM is an open system.** Its purpose is to run the radio, the channels, the rooms and the scripts, unhindered, whether or not anything is watching. KAMmon is one client of this API. It supplies the screens and the authentication, and KAM does not know it exists. Any other program (a shell script with `curl`, a different dashboard) can use the same API in the same way. The transport rules in §2 follow from this.

Plain words for the terms used below:

- **Loopback** means the address `127.0.0.1`, reachable only from the same computer.
- **Event ring** means a list with a fixed size where the oldest entry is dropped when a new one arrives.
- **Epoch** means a random id KAM creates each time it starts, so a client can tell that KAM restarted.

## 2. Conventions

### 2.1 Listener and configuration

```yaml
monitor:
  enabled: true              # default true; false removes the listener and the ring
  listen: "127.0.0.1:8766"   # loopback by default; any IP address may be named
  event_ring: 8192           # 256-65536 events
```

- The listener binds the address in `monitor.listen` — `127.0.0.1:8766` by default. An operator who wants the API from another device names an address of KAM's own interface, or an empty host for all interfaces; a hostname is rejected (API-D20).
- Requests need a `Host` header that is `localhost` or an IP address; a domain name gets `403` (this stops DNS-rebinding pages). `POST`, `PUT` and `DELETE` with a body need `Content-Type: application/json`. Unknown JSON fields are rejected.
- If the listener cannot start, KAM logs the error and keeps ingesting, as it does for automation and rooms.
- Request bodies are limited to 1 MiB.

### 2.2 Format

| Item | Rule |
|---|---|
| Paths | `/v1/...`. Changes inside `v1` only add fields; KAMmon ignores fields it does not know. |
| Lists | Named envelopes with arrays: `channels`, `rooms`, `clients`, `messages`, `posts`. Empty arrays are `[]`. Client and post responses also contain `room`; message responses contain `channel`. |
| Time | RFC 3339, UTC, millisecond precision. Durations are integer milliseconds. |
| Keys | Public keys are 64 lowercase hex characters. Channel names are lowercase with a leading `#`, URL-encoded in paths (`%23emmen`). |
| Radio units | Hertz, as in `kam.yml` (`frequency_hz`, `bandwidth_hz`). KAMmon converts for display. |
| Errors | `{"error": "message"}` with `400` bad request, `404` not found, `409` conflict or busy, `422` validation failed, `502` modem rejected the command, `503` subsystem disabled or link down. |
| Failure details | Errors may add `field` and operation-specific details. A timed-out modem operation uses `504`. Never discard partial apply or recovery outcomes behind a plain success/failure flag. |
| Untrusted text | Names, senders and message bodies come from the radio. KAMmon must escape them. |

### 2.3 Open-system rules

These rules keep KAM independent of any client.

| Rule | Meaning in practice |
|---|---|
| **No client, no change** | With the API off, or on but unused, KAM behaves as before. Existing tests pass unchanged. |
| **KAM stays in charge** | KAM validates every request itself. A client's own checks only give friendlier messages. A client can never put KAM into a state its own config file could not. |
| **Stateless requests** | Each request stands alone. KAM keeps nothing per client; a poller that disappears leaves nothing behind. The cursor (`after`) lives in the client. |
| **Bounded cost** | A request has a deadline and a response size limit, and only a few run at once. A client that reads slowly or never reads cannot hold a lock, a queue slot or a goroutine for long. |
| **Failure stays inside the API** | A panic, a full ring or a listener error is logged and contained. It never reaches the route loop, the writer, the room worker or the script worker. |
| **Generic and documented** | Names follow KAM's own concepts. The API is described in the README next to the script API and works with `curl`. |
| **Web authentication is the client's job** | KAM has no REST users or tokens. KAMmon authenticates web users. Existing MeshCore room password checks and radio client roles remain KAM's responsibility. |

## 3. Event model

### 3.1 Ring and cursor

- Each event has `seq` (a number that starts at 1 for each epoch and only grows) and `at` (when KAM recorded it).
- The ring holds `event_ring` events and drops the oldest. Record size must be measured in Go rather than assumed; memory is bounded by capacity and bounded text fields. Copy a requested page under the lock, then release it before JSON encoding or network writes.
- `GET /v1/events?after=<seq>&epoch=<epoch>&limit=<n>` returns events with `seq` greater than `after`, oldest first. `limit` defaults to 1000, maximum 2000.

```json
{
  "epoch": "7f3a9c2e41b8d605",
  "first_seq": 5931,
  "last_seq": 8123,
  "next_after": 8123,
  "reset": false,
  "events": [
    { "seq": 8123, "at": "2026-10-11T14:59:58.412Z", "kind": "rx",
      "payload_type": "GRP_TXT", "route": "flood", "hops": 2, "len": 87,
      "snr_db": 8.5, "rssi_dbm": -97, "airtime_ms": 312, "duplicate": false,
      "channel": "#emmen", "name": "PA3M" }
  ]
}
```

- `first_seq` and `last_seq` describe the retained ring at the instant its page is copied. They are not paging cursors.
- `next_after` is the sequence of the last event returned. The client sends this as `after` next time. For example, a ring ending at 5000 can return events 1-1000 with `last_seq: 5000` and `next_after: 1000`.
- The first request uses `after=0` without an epoch, starts at the oldest retained event, and returns `reset: false`.
- Subsequent requests send the epoch from the previous response. Check an epoch change before checking whether the old cursor is in range: a restart returns `reset: true` and starts at the oldest available event, even if the previous sequence exceeds the new ring's newest sequence.
- In the current epoch, an `after` older than `first_seq - 1` returns `reset: true` and starts at `first_seq`. Clients mark the missing history; they do not silently treat it as complete.
- When caught up, return `events: []` and `next_after: after`. An empty ring returns `first_seq: 0`, `last_seq: 0`, `next_after: 0`, and `events: []`; an epoch change is still reported by `reset`.
- Reject malformed, negative or overflowing `after`, a non-positive or over-2000 `limit`, and an `after` beyond `last_seq` in the current epoch with `400`. Missing `after` means 0; missing `limit` means 1000. A nonzero `after` requires an epoch. No long polling or server-side client cursors.

### 3.2 Event kinds

All kinds carry `seq`, `at` and `kind`. No event carries payload bytes or a message body.

| Kind | Fields | When it is recorded |
|---|---|---|
| `rx` | `payload_type`, `route`, `hops`, `len`, `snr_db`, `rssi_dbm`, `airtime_ms`, `duplicate`, `dest_hash`, `room`, `channel`, `name`, `advert_role` | Every inbound radio packet that parses, **before** duplicate suppression, including payload types KAM does not handle |
| `tx` | `payload_type`, `route`, `len`, `airtime_ms`, `ok`, `origin`, `room`, `channel` | The modem reports `TxDone`, or the writer gives up (`ok: null`) |
| `room` | `room`, `event`, `client`, `role` | `login_ok`, `login_failed`, `login_rate_limited`, `post`, `push_sent`, `push_acked`, `push_timeout`, `client_removed` |
| `script` | `script`, `ok`, `duration_ms`, `replies`, `error` | A script run ends (including a timeout that freezes it) |
| `modem` | `event` | `link_lost`, `link_restored`, `reset_detected`, `settings_reapplied`, `tx_abandoned` |

Field notes:

- `payload_type` is the MeshCore name (`ADVERT`, `GRP_TXT`, `TXT_MSG`, `REQ`, `RESPONSE`, `ACK`, `PATH`, `ANON_REQ`, `TRACE`, `MULTIPART`, `CONTROL`, `GRP_DATA`, `RAW_CUSTOM`) or `UNKNOWN_n`.
- `route` is `flood`, `direct`, `transport_flood` or `transport_direct`.
- `snr_db` and `rssi_dbm` are `null` when the modem sent no RxMeta frame. Zero must not be used for "unknown" (`has_rx_meta` in `GroupTextMessage`).
- `airtime_ms` is an estimate from `LoRaAirtime` with the active radio settings, or `null` when they are unknown. It counts duplicates: a repeated packet still occupied the channel.
- `duplicate` is `true` when the deduplication cache would drop the packet.
- `channel` is set only for a group text that KAM decrypted. `name` is the decoded sender for such a text, or the advert nickname for an `ADVERT`.
- `room` on `rx` is the room whose one-byte address hash equals `dest_hash`, or `null`. One byte can collide between two nodes, so KAMmon calls this "probable".
- `origin` on `tx` is `automation`, `room`, `advert` or `other`.
- `client` is a public key; for `login_failed` it is the key that tried.
- RX observation happens before deduplication, but publication may wait briefly for RxMeta and decoded attribution. Copy the packet facts into a bounded pending record; append one immutable event after metadata arrives or times out. Preserve the original receipt time in `at`, and assign `seq` at publication. This does not change the existing packet-processing decisions. Duplicates use previously known channel attribution when available, otherwise `channel: null`.
- TX metadata is captured when the writer submits the frame, not reconstructed from `TxDone` alone. Retain the active settings and submission time until completion; `at` is the submission time. Abandoned or failed TX has uncertain RF airtime and returns `airtime_ms: null` rather than counting a guaranteed transmission.
- Optional measurements and attribution are explicitly `null` when unknown. For a matching room-address collision, set `room: null` rather than selecting an arbitrary room. Names are at most 64 UTF-8 bytes and error summaries at most 256 bytes; truncate at a character boundary. Error summaries must not include message bodies or secrets.

## 4. Endpoints

Implemented endpoints from this section are documented with parameters and
responses in [APIdetails.md](APIdetails.md), and each listener serves a
self-describing index at `GET /`. Update APIdetails.md and the index lists when
an endpoint ships.

### 4.1 Status

`GET /v1/status` returns everything KAMmon shows in its header and on the Overview page.

```json
{
  "api_version": 1,
  "epoch": "7f3a9c2e41b8d605",
  "now": "2026-10-11T15:00:00.120Z",
  "started_at": "2026-10-08T00:33:41Z",
  "node_name": "kam",
  "modem": { "link": "up", "device_name": "Emmen KISS", "firmware_version": 1 },
  "radio": { "frequency_hz": 868000000, "bandwidth_hz": 125000, "spreading_factor": 8,
             "coding_rate": 5, "tx_power_dbm": 14, "source": "modem_echo" },
  "duty_cycle": { "configured_percent": 1.0, "used_ms": 21600, "window_s": 3600 },
  "tx": { "queued": 0, "submitted": 38, "sent": 38, "completed": 38, "rejected": 0,
          "evicted": 0, "deferred": 0, "gate_timeouts": 0 },
  "persistence": { "adverts": { "depth": 0, "dropped": 0 }, "group_texts": { "depth": 0, "dropped": 0 } },
  "rooms": { "enabled": true, "count": 3 },
  "automation": { "enabled": true, "scripts_enabled": 2, "queue_depth": 0, "events_dropped": 0 },
  "event_ring": { "capacity": 8192, "first_seq": 5931, "last_seq": 8123 }
}
```

`radio.source` is always `modem_echo`: the values come from the modem's stored copy, not from the radio chip.

### 4.2 Channels

| Endpoint | Purpose |
|---|---|
| `GET /v1/channels` | Configured channels: `name`, `key_strategy` (`public`, `derived`, `explicit`), `enabled`, `viewable`, `stored_messages`, `last_message_at`. Never a key. |
| `GET /v1/channels/{name}/messages?limit=&before_id=&q=` | Stored group texts, newest first: `id`, `received_at`, `sender`, `body`, `hop_count`, `hop_stations`, `share_code`, `sender_hash`, `viewable`, and `snr_db` / `rssi_dbm` when stored. `limit` defaults to 50, maximum 200. `q` is a plain substring match on sender and body. |
| `GET /v1/channels/{name}/messages/{id}` | One stored group text by channel and id, same fields as the list. `404` when the channel or message is unknown. |
| `GET /v1/messages/{code}` | One stored group text by its `share_code` (API-MS-1). Returns `channel` and `message`; the newest match wins. `404` when no message has that code. |

Message counts and airtime per hour come from `rx` events, not from SQLite.

Response examples:

```json
{"channels":[{"name":"#emmen","key_strategy":"derived","enabled":true,"viewable":true,"stored_messages":3120,"last_message_at":"2026-10-11T14:59:58.000Z"}]}
```

```json
{"channel":"#emmen","messages":[{"id":410,"received_at":"2026-10-11T14:59:58.000Z","sender":"PA3M","body":"Signal check","hop_count":2,"hop_stations":["a1","b2"],"share_code":"HvnqsrDEfrE","sender_hash":"aabbccdd","snr_db":8.5,"rssi_dbm":-97,"viewable":true}],"next_before_id":410}
```

`hop_stations` is the packet's per-hop path hashes in path order (hex, `[]` when the packet carried none). A hop hash is a short node hash and may collide, so it names a *probable* relay, not a proven one. `share_code` is a short token derived from the message content and path, computed at parse time; rows written before KAM stored it carry `""`. `sender_hash` is the 4-byte public-key prefix the payload declared for its sender (hex, `""` when the payload carried none, so a client can distinguish an unmarked message from an unmarked sender): identified group texts carry it, plain broadcasts do not. Like a hop hash it names a *probable* sender, not a proven one.

`viewable` says whether the channel's message text may be shown to people other than the operator (API-CH-5). It is the opposite of the channel's optional `admin_only` setting in `kam.yml`; when that is left out, `explicit` channels are admin-only and `#public` and `derived` channels are viewable, because anyone can compute their key. A message carries its channel's current setting, so changing it in `kam.yml` applies to stored history too, without a restart. A message whose channel is no longer configured is `viewable: false`. The flag is advice to clients: KAM still returns the full text.

Message pages are ordered by descending stored `id`, and `before_id` is exclusive. Default `limit` is 50, maximum 200; invalid values return `400`. `q` is at most 200 UTF-8 bytes, uses case-insensitive substring matching, and is bound as a SQL parameter with wildcard characters escaped. Fetch one extra row to detect more results: `next_before_id` is the last returned id when more rows exist, otherwise `null`. An empty page returns `messages: []` and `next_before_id: null`. Missing stored signal metadata is returned as `null`. Counts and histories describe retained records, not a complete record of everything on air.

### 4.3 Rooms

| Endpoint | Purpose |
|---|---|
| `GET /v1/rooms` | Per room: `id`, `name`, `enabled`, `public_key`, `max_clients`, `clients_remembered`, `last_activity_at`, `last_post_at`, `retained_posts`, and counters (`logins_ok`, `logins_failed`, `logins_rate_limited`, `posts_accepted`, `posts_rejected`, `pushes_sent`, `pushes_acked`, `push_timeouts`). |
| `GET /v1/rooms/{id}/clients` | Per client: `public_key`, password-granted `role`, `last_activity_at`, `push_state`, `label`. No pin or role-editing control. |
| `GET /v1/rooms/{id}/posts?limit=` | Latest retained posts, newest first: `id`, `created_at`, `author_key`, `body`. Maximum 200. |
| `DELETE /v1/rooms/{id}/clients/{key}` | Forgets the client's session, cancels its pending pushes and deletes its persisted client record. Returns `204`; unknown clients return `404`. Implemented. |
| `DELETE /v1/rooms/{id}/posts/{post}` | Deletes one stored post from the store and the backlog cache. Returns `204`; unknown posts return `404`. From RS-OPS-2. |
| `POST /v1/rooms/{id}/advert` | Queues a flood advert for the room now. Returns `202`; unknown rooms return `404`. From RS-OPS-2 and RS-ADV-4. |

- `role` is `guest`, `read_only`, `read_write` or `admin`. Only `read_write` and `admin` can post. This describes radio-side room behavior; it does not grant or restrict REST access.
- `last_activity_at` is the last time a valid request from that client was heard. `null` means KAM has no record of hearing this client. See API-RM-9.
- `push_state` is `idle`, `awaiting_ack` or `paused` (three push failures in a row).
- `label` is the newest advert nickname for that public key, or `null`. It is a hint, not an identity.

Response examples:

```json
{"rooms":[{"id":"lobby","name":"Emmen local","enabled":true,"public_key":"8e2cb91aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","max_clients":20,"clients_remembered":9,"last_activity_at":"2026-10-11T14:59:48.000Z","last_post_at":"2026-10-11T14:59:00.000Z","retained_posts":412,"counters":{"logins_ok":41,"logins_failed":2,"logins_rate_limited":0,"posts_accepted":131,"posts_rejected":1,"pushes_sent":320,"pushes_acked":311,"push_timeouts":9}}]}
```

```json
{"room":"lobby","clients":[{"public_key":"ed8342bcaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","role":"admin","last_activity_at":"2026-10-11T14:59:48.000Z","push_state":"idle","label":"Maurice"}]}
```

```json
{"room":"lobby","posts":[{"id":91,"created_at":"2026-10-11T14:59:00.000Z","author_key":"ed8342bcaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","body":"Hello Emmen"}]}
```

Clients are ordered by public key; posts by descending stored id (default 20, maximum 200). Invalid limits return `400`. Lists use `[]` when empty. Disabled rooms are not listed; unknown or inactive room ids return `404`; a disabled room subsystem returns `503`. Counters reset at KAM start. Last activity follows the existing room worker's accepted-input rules, not database update time or a sender's replay timestamp.

### 4.4 Room protocol and web permissions

- Keep current room login behavior: the admin password grants `admin`, the guest password or configured open-room login grants `read_write`, and `allow_read_only` grants `guest` for other passwords. Without that fallback, an unmatched password is refused. Known-client blank-password resumes behave as they do today.
- No `role_pin` column, role setter or new room-account model is introduced by this feature. The earlier pinned-role proposal is withdrawn.
- KAM's local REST callers all have full access to the endpoints this version offers. KAMmon alone handles web logins, web roles and data visibility. Those rules never change the permissions of radios logging into a room.
- **Remove** is not a block. A radio can authenticate again under the existing room rules. Removing a session does not change passwords, revoke previously shared passwords or make an open/read-only room private.

### 4.5 Modem

| Endpoint | Purpose |
|---|---|
| `GET /v1/modem` | Last cached snapshot (refreshed by KAM every 10 s): link, device name, firmware version, radio echo, TX power, signal-report state, CSMA values from the config, and readings (RSSI, noise floor, channel busy, MCU temperature, battery, RX/TX/error counters), plus a list of commands the board does not support. |
| `POST /v1/modem/query` | Runs one read-only command now: `{"command":"GetCurrentRssi"}`. `GetAirtime` takes `length` (1-255); `GetSensors` takes `permissions` (1-7). |
| `PUT /v1/modem/radio` | Validates, applies, checks the echo, then saves `radio:` to `kam.yml`. `?preview=true` returns the planned steps and sends nothing. Signal reporting is always enabled. |

```json
{
  "frequency_hz": 868000000, "bandwidth_hz": 125000,
  "spreading_factor": 8, "coding_rate": 5,
  "tx_power_dbm": 14,
  "csma": { "txdelay_ms": 500, "persistence": 63, "slot_time_ms": 100, "full_duplex": false }
}
```

`tx_power_dbm` and `csma` are optional; leaving one out leaves that setting alone. The serial port and baud rate are not changeable through the API.

Frequency, bandwidth, spreading factor and coding rate are required; omission is not a reset to zero. CSMA, when supplied, is a complete object with all four fields. Use existing KAM validation, not chip-specific or region presets. Signal reporting stays enabled after startup, apply and modem-reset recovery; `signal_report` in a mutation body is an unknown field, rejected with `400`.

`GET /v1/modem` example (readings may be absent without making the snapshot fail):

```json
{
  "at":"2026-10-11T15:00:00.000Z",
  "link":"up",
  "device_name":"Emmen KISS",
  "firmware_version":1,
  "radio":{"frequency_hz":868000000,"bandwidth_hz":125000,"spreading_factor":8,"coding_rate":5,"tx_power_dbm":14,"source":"modem_echo"},
  "signal_report":true,
  "csma":{"txdelay_ms":500,"persistence":63,"slot_time_ms":100,"full_duplex":false},
  "readings":{"rssi_dbm":-106,"noise_floor_dbm":-114,"noise_floor_calibrated":true,"channel_busy":false,"mcu_temp_c":32.4,"battery_mv":null,"stats":{"rx":1246,"tx":38,"errors":0}},
  "unsupported":["GetBattery"],
  "errors":{},
  "tx_paused":false,
  "last_change":null
}
```

`at` is when the snapshot was refreshed, not the HTTP request time. `errors` maps command names to their latest transient error (for example a timeout); an error is not the same as unsupported hardware. Keep the last successful value on a transient failure and do not advance `at` for a wholly failed refresh. Snapshot reads do not trigger modem commands. Refresh hardware readings at most every 10 s; cache device/version at startup and update settings after an apply or reset. Refreshes and the existing reset probe share the radio-operation gate and yield to an explicit setting change.

The query allow list is `Ping`, `GetRadio`, `GetTxPower`, `GetCurrentRssi`, `IsChannelBusy`, `GetAirtime`, `GetNoiseFloor`, `GetVersion`, `GetStats`, `GetBattery`, `GetMCUTemp`, `GetSensors`, `GetDeviceName`, `GetSignalReport`. No raw command bytes or setting commands are accepted. `GetAirtime` requires integer `length` 1-255; `GetSensors` requires integer `permissions` 1-7; other commands accept only `command`. Missing or invalid arguments return `422`; unknown commands or unknown fields return `400`.

Query responses always include `command`, `at`, `duration_ms`, `supported`, and `value`. The value is typed: RSSI/noise floor/temperature/airtime/battery are numbers in dBm/dBm/degrees C/ms/mV; busy and signal report are booleans; device name is a string; version is `{version,reserved}`; stats is `{rx,tx,errors}`; GetRadio is the radio tuple; sensors is `{permissions,data_hex}`; Ping is `"pong"`. Readback values are cached modem state, never chip verification.

```json
{"command":"GetCurrentRssi","at":"2026-10-11T15:00:00.000Z","duration_ms":8,"supported":true,"value":-106}
```

```json
{"command":"GetBattery","at":"2026-10-11T15:00:00.000Z","duration_ms":8,"supported":false,"value":null,"reason":"NoCallback"}
```

`NoCallback`, `UnknownCmd`, and an empty GetSensors response mean unsupported and return `200`; transport failures still return `502`, `503`, or `504` as appropriate. Unknown commands submitted by the caller are not silently sent to discover support.

### 4.5.1 Apply and recovery

1. Validate the entire request before touching the modem. Acquire the single radio-change gate; another change or direct query gets `409` while it is held. Capture previous runtime settings and the current config file contents.
2. Pause new scheduler dispatches (do not discard its bounded queue), wait for the in-flight frame to finish or be abandoned, and suspend reset-probe and diagnostic setting work. Continue RX and normal room/automation intake.
3. Send SetRadio and compare GetRadio; optionally set and compare TX power; ensure SetSignalReport(true) succeeds; optionally send the four CSMA settings followed by Ping. CSMA is `sent_no_reply`, not verified.
4. Re-read `kam.yml` before saving. Preserve non-radio values; if the file changed during this operation, return `409` and restore rather than overwrite somebody else's edit. Atomically save with the existing configuration writer. A save error initiates recovery, not a successful temporary change.
5. Publish the new runtime defaults only after save succeeds, including reset-probe defaults, airtime estimates, gate timeout and scheduler accounting for future frames. Existing airtime entries retain the estimate made when they were submitted. Resume TX and probe work.
6. On any failure after touching the modem, including cancellation, try restoring the previous radio, TX power, signal reporting and CSMA settings. Leave `kam.yml` unchanged. Report the failed step and recovery outcome. A confirmed radio/power echo plus sent CSMA settings permits TX to resume; CSMA is still not independently verified.
7. If recovery fails, retain the previous saved configuration as the desired state, mark current radio state uncertain, keep TX paused and continue RX. Log the error and expose it through `GET /v1/modem`. Do not let the reset probe silently clear this state. A later successful explicit apply, or a KAM restart that successfully reapplies saved startup settings, clears the pause.

Normal API requests have a 5 s deadline. The radio apply is the bounded exception: at most 10 s for waiting/applying/saving and a separate maximum 5 s for recovery, independent of a disconnected HTTP caller. No job registry or client session is introduced. Clients allow at least 15 s for apply; after a disconnect they read the snapshot instead of automatically retrying. The snapshot's `last_change` records the most recent operation only, in memory.

Preview returns `{"preview":true,"steps":[...]}` with the ordered command names and details, and performs validation but no send, pause or save. The actual apply revalidates; preview is not a reservation.

Result of a real apply:

```json
{
  "applied": true, "saved": true, "verified": "modem_echo", "restored": false, "tx_paused": false,
  "steps": [
    { "command": "SetRadio", "detail": "868000000 Hz, 125000 Hz, SF8, CR5", "result": "ok" },
    { "command": "GetRadio", "result": "echo_matches" },
    { "command": "SetTxPower", "detail": "14 dBm", "result": "ok" },
    { "command": "TXDELAY", "detail": "500 ms", "result": "sent_no_reply" },
    { "command": "Ping", "result": "pong" }
  ]
}
```

Snapshot fields that cannot be read return `null` with the command name in `unsupported`, never an error. A noise floor of `0` means "not calibrated yet" and is returned as `null` with `noise_floor_calibrated: false`.

Failed-change examples (returned at the relevant error status, and also stored in `last_change`):

```json
{"error":"Could not save kam.yml","applied":false,"saved":false,"restored":true,"tx_paused":false,"verified":"modem_echo","steps":[{"command":"save","result":"failed"},{"command":"restore","result":"echo_matches"}]}
```

```json
{"error":"Apply and restoration failed","applied":false,"saved":false,"restored":false,"tx_paused":true,"verified":null,"steps":[{"command":"SetRadio","result":"timeout"},{"command":"restore","result":"timeout"}]}
```

`applied: true` means the entire requested change succeeded, not merely that some commands reached the modem. File-write failure is `500`; echo mismatch or modem rejection is `502`; timeout is `504`. Failure responses expose best-known state, never promise that interrupted changes did nothing.

### 4.6 Scripts (now on the unified listener, [FeatureUnifiedApi.md](FeatureUnifiedApi.md))

The routes `GET/POST /scripts`, `GET/PUT/DELETE /scripts/{id}`, `POST /scripts/validate` and `POST /scripts/{id}/enable|disable|recover` stay exactly as they are, with the same revision checks (`expected_revision`, `409` when stale). Two additions, both backward compatible:

- Each script object gains `run`: `{ "runs": 12, "errors": 0, "last_run_at": "...", "last_duration_ms": 2, "last_replies": 1 }`. In memory only; it resets when KAM restarts.
- `POST /scripts/dry-run` runs one script against a fixture without sending anything.

```json
{
  "source": "def on_group_text(message):\n    reply(message[\"channel\"], message[\"body\"])\n",
  "timeout_ms": 500,
  "message": { "channel": "#emmen", "sender": "PA3M", "body": "@kam hello", "hop_count": 2,
               "has_rx_meta": true, "snr_quarter_db": 34, "rssi_dbm": -97, "time_drift_seconds": 0 }
}
```

```json
{ "ok": true, "duration_ms": 1, "replies": [ { "channel": "#emmen", "text": "@kam hello" } ] }
```

A failure returns `ok: false` with `error`. The status is `200` in both cases because the dry run itself worked.

### 4.6.1 Bounded dry-run contract

- `source` is required. `timeout_ms` defaults to 500 when omitted; explicit values must be whole milliseconds from 1 to 3000. This test limit does not cap a live script's configured timeout. Validation errors return `422`; malformed JSON or unknown fields return `400`.
- `message` is required and its `channel` must be an enabled configured channel. Optional fields default to: `sender: "test"`, `body: ""`, `hop_count: 0`, `hop_stations: []`, `timestamp_unix` equal to server time, `has_rx_meta: false`, `snr_quarter_db: 0`, `rssi_dbm: 0`, `time_drift_seconds: 0`. These are fixture values, not measurements. Accept all documented live message fields; validate types and non-negative hop counts, with at most 63 hop stations of 1-3 bytes encoded as hex.
- Use the same compiler, frozen message dictionary, host capabilities and execution semantics as live automation, but a separate invocation with a captured-reply sender. The dry run does not update live run counters, persisted source, enabled state, last_error or FROZEN/BROKEN state.
- At most one dry run executes at a time; another gets `409` immediately, not a queue entry. Respect the shorter of the requested timeout and request cancellation. Compilation and execution share the 3 s maximum execution budget inside the 5 s request deadline.
- Capture at most 16 replies and 4096 total UTF-8 bytes across their channel names and text. The next reply exceeding either limit stops the run with `ok: false` and a clear error; return already captured replies as test output, never transmit them. Each reply still uses normal channel and message-size validation.
- `ok: false` covers compilation failure, script exceptions, timeout and reply-limit failure. The response always contains `ok`, `duration_ms`, `replies` (possibly `[]`) and `error` on failure. HTTP `200` means the test completed and reported its outcome, not that the script passed. Client disconnection cancels work; no asynchronous test job survives it.

### 4.7 Adverts

| Endpoint | Purpose |
|---|---|
| `GET /v1/adverts?limit=` | Stored advert inventory, one record per node, newest heard first. `limit` defaults to 1000, maximum 10000. |

One record per public key: `public_key`, `node_hash`, `nickname`, role flags (`is_chat_node`, `is_repeater`, `is_room_server`, `is_sensor`), `has_location`, `latitude`/`longitude` (`null` unless the node advertised a position), `signature_valid`, `hop_count`, `hop_stations`, `time_drift_seconds`, `advert_timestamp`, `first_received_at` and `last_received_at`.

- The adverts table replaces a reheard node's row, so `received_at` tracks the newest advert and `first_received_at` keeps the original. This endpoint is a node inventory, not a log of every reception.
- `nickname` is the name in the newest advert, or `null` when none was included. It is a hint, not an identity.
- `advert_timestamp` is the clock value inside the advert; `last_received_at` is KAM's reception time. `time_drift_seconds` is the difference between the two as KAM computed it.
- `hop_count` and `hop_stations` describe the packet that delivered the stored advert. Stations are per-hop path hashes in lowercase hex, `[]` when the packet carried none. Node hashes are one byte and can collide, so a station does not prove which node relayed the advert.
- `first_received_at` is `null` only on rows written before KAM stored it.
- Retention follows `adverts.keep_days` and `adverts.max_kept` (defaults: 30 days and 10000 rows). `truncated` is `true` when more stored adverts exist than `limit` returns.
- The route reads SQLite only; it never touches the radio and adds no work to packet ingestion.

Response examples:

```json
{"adverts":[{"public_key":"ed8342bc8aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","node_hash":"8e","nickname":"Canal relay","is_chat_node":false,"is_repeater":true,"is_room_server":false,"is_sensor":false,"has_location":true,"latitude":52.7792,"longitude":6.9069,"signature_valid":true,"hop_count":2,"hop_stations":["a1","b2"],"time_drift_seconds":12,"advert_timestamp":"2026-11-22T11:40:00Z","first_received_at":"2026-11-01T09:00:00Z","last_received_at":"2026-11-22T11:41:03Z"}],"truncated":false}
```

```json
{"adverts":[],"truncated":false}
```

## 5. Requirements

IDs are stable. "From" lists the KAMmon feature document that needs the item (`tmp/KAMmon_Req_<name>.md`).

### 5.1 Foundation

| ID | Requirement |
|---|---|---|---|
| API-F-1 | A `monitor` config block with `enabled`, `listen` and `event_ring`; a listener on the address in `monitor.listen` (loopback by default); an IP-address `Host` check; JSON-only bodies; best-effort start (§2.1). |
| API-F-2 | Routes live under `/v1`; changes inside `v1` only add fields. |
| API-F-3 | Errors use `{"error": "..."}` and the status codes in §2.2. |
| API-F-4 | No response contains a channel key, room password or identity seed. |
| API-F-5 | Handlers read bounded snapshots; all JSON encoding, database work and network writes are outside event-ring locks. Writes go through the owner of the data. |
| API-F-6 | Times are RFC 3339 UTC with milliseconds; public keys are lowercase hex. |
| API-F-7 | KAM holds no client state: no registry, no sessions, no outbound calls to a client, no "client connected" flag. With no client attached KAM behaves as before. |
| API-F-8 | Normal requests have a 5 s deadline and at most 8 MiB encoded response; radio apply has the bounded 10 s operation plus 5 s recovery budget in §4.5.1. Header and write timeouts are set on the listener. No network write holds a shared runtime lock. |
| API-F-9 | At most 8 requests run at once; more get `503` with `{"error":"busy"}`. Writes are serialized by the owner of the data. |
| API-F-10 | A panic or error inside a handler or the recorder is logged and contained. It never reaches the route loop, writer, room worker or script worker. |
| API-F-11 | With `monitor.enabled: false` there is no listener and no ring, and the recording hooks do nothing (a nil check). |
| API-F-12 | KAM validates all input itself, whatever the client. Hand-editing `kam.yml` and the existing commands keep working unchanged. |
| API-F-13 | The API is described in the README beside the script API, with `curl` examples. |
| API-ST-1 | `GET /v1/status` as in §4.1, including `epoch` and `now`. |

### 5.2 Events

| ID | Requirement |
|---|---|---|---|
| API-EV-1 | An in-memory ring of `event_ring` events with `seq` and an `epoch` regenerated at start; the oldest event is dropped when full. |
| API-EV-2 | `GET /v1/events` with `after`, `epoch`, `limit`, `reset` and `next_after` as in §3.1. `last_seq` describes the ring, not the delivered page. |
| API-EV-3 | An `rx` event for every inbound packet that parses, recorded before duplicate suppression and for unhandled payload types too. |
| API-EV-4 | A `tx` event when `TxDone` arrives or the writer abandons a frame. |
| API-EV-5 | `room` events for the kinds in §3.2. |
| API-EV-6 | `script` events at the end of each run. |
| API-EV-7 | `modem` events for link loss, restore and reset. |
| API-EV-8 | `airtime_ms` from `LoRaAirtime` with the active radio settings; `null` when unknown. Duplicates count. |
| API-EV-9 | Events contain no payload bytes and no message bodies. |
| API-EV-10 | Recording uses a preallocated bounded ring and a short lock for copying only. Readers copy at most a page before releasing it. No separate recording worker is needed. Benchmark lock hold time and packet-routing latency under concurrent reads; do not claim zero waiting. |

### 5.3 Channels

| ID | Requirement |
|---|---|---|---|
| API-CH-1 | `GET /v1/channels` as in §4.2, never returning key material. |
| API-CH-2 | `GET /v1/channels/{name}/messages` with paging by `before_id`, a bounded `limit` and a plain substring `q` (wildcards escaped). |
| API-CH-3 | Add nullable `snr_quarter_db` and `rssi_dbm` columns to `group_texts` and store them from `RxMeta`. |
| API-CH-4 | A disabled channel is listed with `enabled: false`; its stored history stays readable. |
| API-CH-5 | Each channel and each channel message carries `viewable` (§4.2): the opposite of the channel's `admin_only` setting in `kam.yml`; `admin_only` defaults to `true` for `explicit` and `false` for `public` and `derived`. A config reload updates it without a restart; a message of an unconfigured channel is `false`. |

### 5.4 Rooms

| ID | Requirement |
|---|---|---|---|
| API-RM-1 | `GET /v1/rooms` with **per-room** counters. Today `room.Stats` is one total for all rooms. |
| API-RM-2 | `GET /v1/rooms/{id}/clients` with existing protocol role, last activity, push state and label. |
| API-RM-3 | `GET /v1/rooms/{id}/posts`; `RoomPost` gains `created_at` (already stored in `room_posts`). |
| API-RM-4 | Withdrawn: no role-editing endpoint in this feature (API-D11). |
| API-RM-5 | `DELETE .../clients/{key}` forgets the session and cancels its pushes; this is not a ban. |
| API-RM-6 | Withdrawn: no pinned-role schema or override (API-D11). |
| API-RM-7 | Removals run on the room worker; delete the database record before removing runtime state, and prevent later batch writes from resurrecting it. A persistence failure leaves the session intact and returns an error. |
| API-RM-8 | `label` comes from the newest `adverts.nickname` for the key; `null` when none. |
| API-RM-9 | Persist the last time each client was heard (`last_heard_at` in `room_clients`) with the existing 5-second batch write, so a restart does not turn every client into "unknown". |

### 5.5 Modem

| ID | Requirement |
|---|---|---|---|
| API-MD-1 | `GET /v1/modem` serves a cached snapshot refreshed every 10 s, never reading the modem inside the request. |
| API-MD-2 | `POST /v1/modem/query` accepts only the read-only commands listed in §4.5. |
| API-MD-3 | `PUT /v1/modem/radio` runs `SetRadio`, `GetRadio` echo check, optional `SetTxPower`, `SetSignalReport`, optional CSMA frames and a final `Ping`; `?preview=true` lists the steps without sending. |
| API-MD-4 | Reuse the existing `RadioConfig` validation. A bad value returns `422` naming the field. |
| API-MD-5 | A shared radio-operation gate serializes changes and suspends new TX dispatch, reset-probe work and diagnostic refresh during apply/recovery. Wait for the active frame before changing settings; preserve queued packets. |
| API-MD-6 | Apply/save/recovery follows §4.5.1. Any failure after a modem change attempts restoration, including YAML-save failure. Failed restoration leaves TX paused and reports uncertainty while RX continues. |
| API-MD-7 | After a successful change, the reset probe, the airtime estimator and the transmit scheduler use the new values. |
| API-MD-8 | Results say `modem_echo`, never "hardware verified". |
| API-MD-9 | The radio client stays unreachable from Starlark. `Reboot` and crypto commands are not exposed. |
| API-MD-10 | An unsupported command (`NoCallback`, empty sensors) returns `supported: false`, not an error. |
| API-MD-11 | Signal reporting is always enabled at startup, apply and reset; expose status only, not a persisted or editable option. |

### 5.6 Scripts

| ID | Requirement |
|---|---|---|---|
| API-AU-1 | Existing `/scripts` routes and their revision rules do not change. |
| API-AU-2 | Each script object gains an in-memory `run` object (§4.6). |
| API-AU-3 | `POST /scripts/dry-run` with a fixture message; `reply` is captured and never sent. |
| API-AU-4 | A dry run changes no live script state, runs separately from the live worker and follows the timeout, fixture, reply and concurrency limits in §4.6.1. |
| API-AU-5 | `GET /v1/status` includes script queue depth and dropped events. |

### 5.7 Adverts

| ID | Requirement |
|---|---|---|---|
| API-MS-1 | Channel messages expose `hop_stations` (hex path hashes in path order, `[]` when none). |
| API-MS-2 | `GET /v1/messages/{code}` returns one stored group text with its `hop_stations`, resolved by the content-derived `share_code`. |
| API-MS-3 | `share_code` is computed at parse time, before persistence, and stored in `group_texts`. |
| API-MS-4 | No message-summary response contains key material; hop stations and share codes are identifiers, not secrets. |
| API-MS-5 | Message-summary routes read SQLite only and add no ingestion, radio or lock work to the route loop. |
| API-AD-1 | `GET /v1/adverts?limit=` returns stored adverts, one per public key, newest heard first, with the fields in §4.7. `limit` defaults to 1000 and must be between 1 and 10000; other values return `400`. |
| API-AD-2 | The route reads only the existing `adverts` table. It adds no schema change, no ingestion work and no radio access. |
| API-AD-3 | The response never contains signature bytes, raw payloads, keys or passwords; the public key and node hash are identifiers, not secrets. |
| API-AD-4 | `nickname`, coordinates, roles, hop count, relay hashes and times are the newest stored advert's values, not proof of identity, position or path; one-byte node hashes may collide. |
| API-AD-5 | Retention follows `adverts.keep_days` and `adverts.max_kept`; `truncated` reports that more rows exist than the returned `limit`. |

### 5.8 Message summary

| ID | Requirement |
|---|---|---|---|
| API-MS-1 | Channel messages expose `hop_stations` and a content-derived `share_code`, and `GET /v1/messages/{code}` returns `{channel, message}` for the newest message with that code. The code is computed at parse time, before SQLite assigns an `id`, so a Starlark script and the stored row agree. Two byte-identical messages may share a code. |
| API-MS-4 | Channel messages expose `sender_hash`, the hex pubkey prefix the payload declared for its sender (`""` when none); no key material beyond this identifier (API-MS-2). |
| API-MS-2 | `share_code` and `hop_stations` are identifiers, not secrets; no key material is returned (API-F-4). |
| API-MS-3 | A top-level `public_url` in `kam.yml` (optional, http/https, no query or fragment) is the base for the Starlark `message["share_url"]` field: `{public_url}/{share_code}`, empty when unset. |
