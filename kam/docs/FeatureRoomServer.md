# Feature: MeshCore Room Server

What KAM does to appear and behave as a MeshCore **room server** (advert type
`ROOM`) to unmodified MeshCore clients, plus the extras the reference firmware
does not offer: durable posts, a bounded transmit path, and operations that never
stop the radio. The protocol reference below was derived from the reference
firmware, which wins wherever the published wire formats disagree with it. The
status reply (`RS-REQ-2`) still waits for a capture from a real room server;
interoperability is validated by subscribing to KAM while it runs, with the rooms
advertised at start-up (`RS-ADV-6`).

**Reference firmware:** MeshCore `main` at commit `a366955` (2026-09-30), `FIRMWARE_VERSION` `v1.17.1` in `MyMesh.h`.

[SYSTEM_DESIGN.md §10](SYSTEM_DESIGN.md) narrates the login, post and push
flow. This document does not repeat it: it records the protocol facts the
requirements rest on, then the requirements themselves.

## 1. Summary

KAM before this work decoded adverts and group texts. A room server is a different protocol surface: clients address the node by public key, authenticate with a login, post with ECDH-encrypted direct messages, and the server pushes stored posts back one at a time, gated on per-post ACKs. None of that traffic reached KAM's pipeline.

Findings that shaped the implementation:

1. **No single spec exists.** Wire formats are in `payloads.md` / `packet_format.md`; the server state machine exists only in the reference firmware source (`examples/simple_room_server`). The requirements below are derived from both, and the source wins where they differ.
2. **The room logic is the smaller part of the work.** The larger gaps are plumbing: a general packet tap that keeps route type, transport codes and path; a TX path gated on the modem's `TxDone`; a correct dedup window; commit-before-ACK persistence; and an identity with Ed25519 signing and X25519 ECDH.
3. **KAM can beat the reference on durability** (posts survive restart, more than 32 posts, sessions survive restart) **but not on protocol limits**: post text is capped at 150 bytes, one push per client is in flight at a time, and each push costs about 0.5 s of airtime at KAM's current radio settings.
4. **Four decisions are hard to reverse** and need sign-off before build: identity custody, post retention/backlog policy, role semantics, and region scoping.
5. **Several statements in existing notes and in DeepWiki do not match the current source**.

## 2. Terminology

| Term | Meaning here |
|---|---|
| **Room server** | A MeshCore node whose advert type is `ROOM` (3). A bulletin board: clients log in, post, and receive pushed posts. |
| **Room** | The post history of one room server. One identity = one room. |
| **Channel / group text** | Shared-key broadcast chat. Not a room. KAM already handles it. |
| **Client** | A MeshCore node (companion app/radio) that has logged in. |
| **Post** | A text stored by the room, with author pubkey and a server-assigned timestamp. |
| **Push** | The server sending a stored post to one client as a signed-plain `TXT_MSG`, then waiting for the client's ACK. |
| **Sync cursor** (`sync_since`) | Per-client timestamp; posts newer than it are still owed to the client. |
| **Out path** | The stored direct route from server to a client. Unknown means flood. |
| **Scope / region** | A transport-code namespace on flood packets (`ROUTE_TYPE_TRANSPORT_FLOOD`). |
| **Role** | `GUEST` 0, `READ_ONLY` 1, `READ_WRITE` 2, `ADMIN` 3 (low 2 bits of permissions). |

This document uses "room" only in the MeshCore sense above. Mirroring channels into a room is out of scope. (An earlier draft design doc's "aggregate and serve group-text rooms" wording caused this clarification; that doc has been removed.)

## 3. Reference behaviour

Only facts that the requirements rely on are listed.

### 3.1 Addressing and envelope

- Node hash is the first byte of the public key `[PAY]`. Identity generation rejects keys whose first byte is `0x00` or `0xFF` `[ID]`.
- Peer datagrams (`REQ`, `RESPONSE`, `TXT_MSG`, `PATH`): `dest_hash(1) | src_hash(1) | MAC(2) | ciphertext` `[PAY]`.
- `ANON_REQ`: `dest_hash(1) | sender_pubkey(32) | MAC(2) | ciphertext` `[PAY]`.
- `ACK`: 4-byte checksum. `MULTIPART`: first byte is `remaining<<4 | inner_type`; an inner ACK carries 4 more bytes `[PAY, MESH]`.
- 1-byte hashes collide. The receiver matches `dest_hash` to its own first key byte, then tries **every** known client with matching `src_hash` until a MAC verifies `[MESH]`.
- Frame: `header | [transport_codes(4)] | path_len | path(≤64) | payload(≤184)`; KISS data frames are ≤255 bytes `[PKT-DOC, KISS, CORE]`. `path_len` bits 0-5 are hop count, bits 6-7 are hash size minus 1; code `0b11` is invalid `[PKT-DOC, PKT]`.
- Duplicate key is `SHA-256(payload_type | payload)` truncated to 8 bytes; the path is excluded `[PKT, CORE]`.
- A **direct** packet with a non-empty remaining path belongs to a forwarder, not to the final destination. The only exception is an ACK, which is processed early `[MESH]`. Flood packets are always processed.

### 3.2 Cryptography

- Identity: Ed25519. Public key 32 B, private key 64 B, seed 32 B `[CORE]`. The first 32 bytes of the private key are the ECDH scalar `[KX]`.
- Shared secret: clamp the first 32 bytes of the private key (`e[0]&=248; e[31]&=63; e[31]|=64`), convert the peer's Edwards `y` to Montgomery `u = (1+y)/(1-y)`, run the X25519 ladder, output 32 B `[KX]`.
- Envelope: AES-128-ECB with key `secret[0:16]`, zero-padded to 16 B blocks; MAC is `HMAC-SHA-256(key = all 32 secret bytes, data = ciphertext)[0:2]`; wire form `MAC | ciphertext` `[UTIL]`. KAM's [group_text.go](../internal/kiss/parsers/group_text.go) already implements the same primitives for channel secrets.
- ACK hash: `SHA-256(plaintext_prefix | pubkey)[0:4]` `[UTIL, RS.cpp, BCM]`.
- Advert signature: Ed25519 over `pubkey | timestamp(4) | appdata` `[MESH]`.
- `Identity.cpp` embeds a known-good client keypair and a symmetric ECDH check, usable as a test vector `[ID]`.

### 3.3 Advert

- Payload `pubkey(32) | ts(4 LE) | sig(64) | appdata`; appdata `flags | [lat int32 | lon int32] | [feat1(2)] | [feat2(2)] | name`. Flags: low nibble `3` = room; `0x10` location; `0x80` name `[PAY, ADV]`.
- `MAX_ADVERT_DATA_SIZE` is 32; names fit 31 B, or 23 B with location `[CORE, CLI]`.
- Clients ignore an advert whose timestamp is not newer than the last one stored for that contact `[BCM]`. Whether a client auto-adds a room depends on its own policy and hop limit; manual import of a shared advert is the fallback `[BCM]`.
- Reference cadence for a room server: zero-hop every `advert_interval x 2` min (constructor default 1), flood every `flood_advert_interval` h (constructor default 47; `CLI` lists 12 for repeaters, range 3-168) `[RS.cpp, CLI]`. Repeaters cap flood adverts at 8 hops by default `[CLI, POL]`.

### 3.4 Login (`ANON_REQ`)

Plaintext: `timestamp(4) | sync_since(4) | password` (NUL-terminated; the reference client truncates passwords to 15 bytes) `[PAY, BCM]`.

| Condition | Outcome `[RS.cpp]` |
|---|---|
| Blank password and sender already in the client table | Accepted without re-checking; no state reset |
| Password equals admin password | `ADMIN` |
| Password equals guest password | `READ_WRITE` |
| Otherwise, `allow_read_only` on | `GUEST` |
| Otherwise | **No response** (client times out) |
| New login with `timestamp <= last_timestamp` | Dropped as replay |

On success the server stores `sync_since`, clears `pending_ack` and `push_failures`, stores the shared secret, delays the next push by 2000 ms, and clears the out path if the request arrived by flood.

Response plaintext (13 B): `server_ts(4) | 0x00 (LOGIN_OK) | 0x00 (legacy keep-alive) | (admin ? 1 : permissions==0 ? 2 : 0) | permissions | random(4) | firmware_level=1`. If the request was flood, it is wrapped in a `PATH` return (path as received, extra type `RESPONSE`); otherwise it is a `RESPONSE` datagram sent direct (known out path) or flood `[RS.cpp, MESH]`.

### 3.5 Roles and client table

- Roles `GUEST 0`, `READ_ONLY 1`, `READ_WRITE 2`, `ADMIN 3`; `setperm <pubkey> <0-3>` `[ACL, CLI]`.
- `MAX_CLIENTS` is 20. When full, the least recently active **non-admin** is evicted `[ACL]`.
- Only admins are persisted (`saveFilter`), written 5 s after change; shared secrets are recomputed on load. Guests and read-write clients live in RAM only `[RS.cpp, ACL]`.
- A client that is not in the table cannot be decrypted and gets no reply to anything but a login `[MESH]`.
- Posting check is `(permissions & ROLE_MASK) == GUEST` only, so **`READ_ONLY` (1) can post** in the reference code `[RS.cpp]`.

### 3.6 Posting (client to server)

- `TXT_MSG`, plaintext `timestamp(4) | (txt_type<<2 | attempt)(1) | text`; `len > 5`. Handled types: `PLAIN` (post) and `CLI_DATA` (admin command, no ACK either way). A `GUEST` post gets no ACK `[PAY, RS.cpp]`.
- Replay: `timestamp < last_timestamp` is dropped; equal means retry (ACK again, do not add again) `[RS.cpp]`.
- Stored: author pubkey, `post_timestamp = getCurrentTimeUnique()` (strictly increasing: `if t <= last then ++last`), text copied with `StrHelper::strncpy(dest, src, MAX_POST_TEXT_LEN)`. That helper copies at most `buf_sz-1` bytes, so **at most 150 bytes** are kept although the constant is 151 `[RS.cpp, RS.h, CORE, TXT]`.
- ACK: `SHA-256(plaintext[0 : 5+strlen(text)] | client_pubkey)[0:4]`, sent after 200 ms; direct if an out path is known, else a plain flood ACK `[RS.cpp, BCM]`.
- Cyclic queue of 32 posts, **RAM only**; lost on reboot `[RS.h, RS.cpp]`.

### 3.7 Push sync (server to client)

```mermaid
stateDiagram-v2
    [*] --> Idle: login OK
    Idle --> AwaitingAck: unsynced post >= 6 s old, client's turn
    AwaitingAck --> Idle: matching ACK (cursor advances)
    AwaitingAck --> Idle: ACK timeout (failures + 1)
    Idle --> Starved: failures >= 3
    Starved --> Idle: client activity (login, TXT, REQ)
```

- Round-robin over clients; a client is eligible when `pending_ack == 0`, `last_activity != 0`, `push_failures < 3`. After a push the next pass is 1200 ms away; otherwise 150 ms `[RS.cpp]`.
- Candidate post: `post_timestamp > sync_since`, `author != client`, `now >= post_timestamp + 6 s`; scanned oldest first `[RS.cpp]`.
- Push plaintext: `post_ts(4) | (TXT_TYPE_SIGNED_PLAIN<<2 | random 2 bits) | author_pubkey[0:4] | text`. Fits one packet: 160 B plaintext, 164 B payload `[RS.cpp, TXT]`.
- Expected ACK: `SHA-256(push_plaintext | client_pubkey)[0:4]`. A client computes it from its own pubkey `[BCM]`.
- Route: direct via out path (ACK wait `4000 + 2000 x (hops+1)` ms), else scoped flood (12000 ms) `[RS.cpp]`.
- ACK accepted from an `ACK` packet, a `MULTIPART` ACK, or the `extra` of a `PATH` `[MESH, RS.cpp]`. On match: clear pending, clear failures, `sync_since = pushed post timestamp`.
- The reference does **not** reset the out path after 3 failures (DeepWiki says it does; the current `loop()` does not) `[RS.cpp]`.
- Any authenticated `TXT_MSG`/`REQ` from the client resets `push_failures` `[RS.cpp]`.

### 3.8 Paths

- A client that receives a flooded server packet sends a **reciprocal `PATH`** (direct) carrying the route it saw; the server stores it as the out path and also processes an ACK in `extra` `[MESH, BCM, RS.cpp]`.
- `PATH` plaintext: `path_len(1) | path | extra_type(1, low nibble) | extra`; with no extra it is `0xFF | random(4)` `[MESH]`.
- The server never sends a reciprocal path back (`return false`) `[RS.cpp]`.
- `createPathReturn` fails if `path bytes + extra_len + 5 > 166` `[MESH]`.

### 3.9 Keep-alive and requests

- `REQ`: `timestamp(4) | type(1) | data`. Types: `0x01` status, `0x02` keep-alive, `0x03` telemetry, `0x05` access list (admin) `[PAY, RS.cpp]`.
- Keep-alive is honoured on **direct** routes only. It refreshes activity, may force `sync_since` (optional 4 B, ignored if 0), clears `pending_ack`, and replies with an ACK `SHA-256(first 9 bytes | pubkey)[0:4]` plus one trailing byte: the unsynced-post count. It replies only when an out path is known `[RS.cpp]`.
- Status reply: `reflected_ts(4)` followed by the `ServerStats` struct memcpy'd from firmware (battery, TX queue, noise floor, RSSI, packet counters, airtime, uptime, flood/direct counts, errors, SNR x4, dup counts, `n_posted`, `n_post_push`). The layout is defined only by the C struct; no spec doc covers it `[RS.cpp, PAY]`.
- `REQ` replay rule: `timestamp < last_timestamp` is dropped, the same boundary as `TXT_MSG`; an equal timestamp is processed again rather than treated as a retry `[RS.cpp]`.

### 3.10 Routing scope

- Scoped flood is `ROUTE_TYPE_TRANSPORT_FLOOD` (0) with `transport_codes[0]` set and `[1] = 0`. Code is `HMAC-SHA-256(key = region_key(16), data = payload_type | payload)[0:2]` read as a little-endian `uint16` (the firmware writes the native `uint16`; every supported MCU is little endian: inferred), with `0x0000 -> 0x0001` and `0xFFFF -> 0xFFFE`. The key of a public region is the first 16 bytes of `SHA-256("#" + name)`: a name that already starts with `#` is hashed as is and one without gets the `#` prepended; matching by name ignores a single leading `#` `[TKS, RGN, PKT-DOC]`. Names starting with `$` are private regions with stored keys, which KAM does not support `[RGN]`. Packets are serialised as `header | codes[0] LE | codes[1] LE | path_len | path | payload` `[PKT]`.
- Reply scope rule `[POL, RS.cpp]`: request scope resolved -> reuse it; request was an unscoped flood -> unscoped; else default scope if configured; else unscoped. Repeaters can drop unscoped floods at hop 0 (`flood.max.unscoped = 0`), so an unscoped reply may never travel `[RS.cpp, CLI]`.
- Own flood sends use `path_hash_mode + 1` as hash size; replies mirror the request's hash size. Firmware 1.13 and older drops multi-byte path hashes `[RS.cpp, CLI]`.

### 3.11 Constants

| Constant | Value |
|---|---|---|
| `MAX_UNSYNCED_POSTS` | 32 |
| `MAX_POST_TEXT_LEN` (effective stored text) | 151 (150 B) |
| `MAX_CLIENTS` | 20 |
| `PUSH_NOTIFY_DELAY_MILLIS` / `SYNC_PUSH_INTERVAL` | 2000 / 1200 ms |
| `POST_SYNC_DELAY_SECS` | 6 |
| `PUSH_ACK_TIMEOUT_FLOOD` | 12000 ms |
| `PUSH_TIMEOUT_BASE` / `FACTOR` | 4000 / 2000 ms |
| `SERVER_RESPONSE_DELAY` / `TXT_ACK_DELAY` | 300 / 200 ms |
| `MAX_PACKET_PAYLOAD` / `MAX_PATH_SIZE` / `MAX_TRANS_UNIT` | 184 / 64 / 255 |
| Password length used by clients | 15 B |

## 4. Requirements

**Priority:** MUST = needed for client interoperability or safety. SHOULD = clear robustness or operability gain; deviation needs a reason. MAY = optional.

### 4.1 Identity and advertising

| ID | Requirement |
|---|---|---|---|
| RS-ID-1 | Generate a persistent Ed25519 identity per room on first enable. Store each generated private key in its own file next to the database, created with mode `0600`. Reject a generated key whose public key starts with `0x00` or `0xFF`. |
| RS-ID-2 | ECDH must be byte-compatible with `ed25519_key_exchange`, proven by vectors including the `Identity.cpp` test keypair. |
| RS-ID-3 | Show the public key to the operator; never log the private key. |
| RS-ID-4 | Provide identity backup/export. Importing a MeshCore 64-byte private key is optional. |
| RS-ADV-1 | Emit signed `ROOM` adverts (type nibble `3`, name flag `0x80`, plus location flag `0x10` when a location is set). Validate name length at config load (31 B, 23 B with location). |
| RS-ADV-2 | Advert timestamps strictly increase within a run. Across restarts they rely on the host clock (RS-D9). |
| RS-ADV-3 | Zero-hop and flood advert intervals are configurable and counted in the airtime budget. |
| RS-ADV-4 | Advert on name/location change and on demand. Expose the current signed advert (hex) for manual contact import. |
| RS-ADV-5 | Flood adverts use the configured hash size and default scope. |
| RS-ADV-6 | At start-up, advert every hosted room so a client can discover it and subscribe while KAM is running: one flood advert per room (a zero-hop advert when the flood interval is off), staggered across rooms. Setting both advert intervals to 0 opts a room out of advertising. |

### 4.2 Receive pipeline

| ID | Requirement |
|---|---|---|---|
| RS-RX-1 | Route `REQ`, `TXT_MSG`, `ACK`, `ANON_REQ`, `PATH`, `MULTIPART` through a general packet tap that carries route type, transport codes, `path_len`/hash size, path bytes, payload and RxMeta. Advert and group-text handling is unchanged. |
| RS-RX-2 | Process peer payloads only when `dest_hash` equals our first key byte and the "for us" rule holds (direct with remaining path is ignored, except ACK). |
| RS-RX-3 | Dedup on `(payload_type, payload)` over a time-bounded window sized for retry timescales. Retries with different attempt/random bytes must pass. A direct packet overheard with hops left must not suppress the final copy. |
| RS-RX-4 | On `src_hash` collision, try every candidate. `ANON_REQ` derives its secret from the supplied pubkey. |
| RS-RX-5 | Short, malformed or undecryptable packets are dropped silently with bounded work and without panics (fuzz-tested). |
| RS-RX-6 | Never forward or retransmit any received packet. |
| RS-RX-7 | Process an ACK on a direct route with remaining path as an early ACK. |

### 4.3 Authentication and sessions

| ID | Requirement |
|---|---|---|---|
| RS-AUTH-1 | Decrypt and parse login; apply the decision table in 5.4. A failed login produces no response. |
| RS-AUTH-2 | Refuse to enable the room when the admin password is empty or the reference default `password`. A blank guest password is accepted only with an explicit `open_room: true`. |
| RS-AUTH-3 | Compare passwords in constant time. Validate configured passwords at 15 bytes or less (clients truncate at 15). |
| RS-AUTH-4 | Per-client replay protection on the client's clock: login drops `<= last`; `TXT_MSG` and `REQ` drop `< last`; equal on `TXT_MSG` is a retry. |
| RS-AUTH-5 | Login response uses the 13-byte layout in 5.4 with a 300 ms response delay, wrapped in a `PATH` return when the request was flood. |
| RS-AUTH-6 | A successful password login sets the cursor to the request value, clears pending ACK and failures, and clears the out path when the request was flood. A blank-password resume by a known client changes none of that state. |
| RS-AUTH-7 | Bounded client table (default 20, configurable) with least-recently-active eviction of non-admins. |
| RS-AUTH-8 | Rate-limit login attempts per source key and globally. Bound the shared-secret cache. Log failures with a short key prefix only. |
| RS-AUTH-9 | Persist sessions (pubkey, role, cursor, out path, last client timestamp) so a restart does not force re-login. Secrets are recomputed, not stored. |
| RS-AUTH-10 | Role changes made through the API take effect immediately and persist. |

### 4.4 Posts

| ID | Requirement |
|---|---|---|---|
| RS-POST-1 | Accept `TXT_MSG` with `txt_type` `PLAIN` from roles allowed to post (RS-D3). Store author pubkey, server timestamp, and text up to the first NUL, truncated to 150 bytes at a UTF-8 boundary. |
| RS-POST-2 | Post timestamps are strictly increasing, unique `uint32` seconds within a run (bump by 1 when the clock repeats). Across restarts they rely on the host clock (RS-D9). |
| RS-POST-3 | ACK is the first 4 bytes of `SHA-256` over the plaintext prefix (5 + length of the text as received) followed by the client pubkey, sent only **after** the post is durably committed. A retry with an equal client timestamp is re-ACKed and not re-added. No ACK for roles that cannot post. |
| RS-POST-4 | ACK route: direct when an out path is known, else a plain flood ACK with the scope rule; 200 ms delay. |
| RS-POST-5 | A client never receives its own posts. |
| RS-POST-6 | Post storage is transactional and ordered. It must not use the drop-on-full batch queues used for adverts and group texts. |
| RS-POST-7 | Retention is configurable by count and age, with the default of at least the newest 32 posts. |
| RS-POST-8 | System posts authored by the room identity (API now, Starlark later) share the same limits. |
| RS-POST-9 | `TXT_TYPE_SIGNED_PLAIN` from clients and unknown text types are ignored and logged. `CLI_DATA` from non-admins gets no reply and no ACK. |

### 4.5 Push sync

| ID | Requirement |
|---|---|---|---|
| RS-PUSH-1 | Push posts newer than the client's cursor, oldest first, excluding the client's own, and only once they are at least 6 s old. |
| RS-PUSH-2 | At most one unacknowledged push per client; clients are served round-robin; cadence is no faster than the reference (1200 ms after a push, 150 ms idle scan). |
| RS-PUSH-3 | Push uses the layout in 5.7 with random attempt bits per retry so packet hash and ACK differ. Expected ACK is recorded before sending. |
| RS-PUSH-4 | Accept ACKs from `ACK`, `MULTIPART` ACK, and `PATH` extra; match against every client's pending ACK; on match advance the cursor to the pushed post and clear failures. |
| RS-PUSH-5 | ACK timeout is 12 s for flood and `4 s + 2 s x (hops+1)` for direct; each timeout increments failures; at 3 failures stop pushing until the client shows authenticated activity. |
| RS-PUSH-6 | After 3 failures also drop the out path so the next exchange rediscovers it. This is a deliberate improvement over the reference. |
| RS-PUSH-7 | Backlog window: a new or returning client receives at most the newest N posts (default 32), regardless of how old its cursor is. |
| RS-PUSH-8 | Login `sync_since` and keep-alive `forceSince > 0` override the stored cursor. |
| RS-PUSH-9 | The push engine runs on an injectable clock so it is deterministic under test. |

### 4.6 Paths and replies

| ID | Requirement |
|---|---|---|---|
| RS-PATH-1 | Handle `PATH`: decrypt, validate encoded `path_len` (hash size 4 or more than 64 path bytes is invalid), store the out path, process an ACK in `extra`. Never send a reciprocal path. |
| RS-PATH-2 | Replies to flood-received `REQ` and login are `PATH` returns carrying the path as received, with `extra_type` `RESPONSE`; drop when the combined size exceeds 166 B. |
| RS-PATH-3 | Replies mirror the request's path hash size. |
| RS-PATH-4 | Store the out path in its encoded `path_len` form so any hash size round-trips. |

### 4.7 Requests and keep-alive

| ID | Requirement |
|---|---|---|---|
| RS-REQ-1 | Keep-alive on direct routes: refresh activity, apply `forceSince`, clear pending ACK, reply with ACK plus unsynced-count byte, only when an out path is known. |
| RS-REQ-2 | Status request returns a `ServerStats`-compatible reply. Layout is validated against a capture from a real room server before release. |
| RS-REQ-3 | Telemetry (base values only for `GUEST`) and access-list (admin only). Unknown request types get no reply. |
| RS-REQ-4 | Over-the-air CLI subset (`ver`, `clock`, `advert`, `room.post`, `setperm`). |

### 4.8 Transmission

| ID | Requirement |
|---|---|---|---|
| RS-TX-1 | One TX scheduler owns the radio data path for all producers (group-text sender, automation, room). It sends one data frame at a time, waits for `TxDone` (`0xF8`) with a timeout, and retries on `Error/TxBusy` (`0xF1`, `0x07`) with backoff. |
| RS-TX-2 | Priorities: direct ACK and replies, then flood replies and `PATH`, then pushes, then adverts. Support per-packet delay (200/300 ms rules) and cancellation of obsolete pushes. |
| RS-TX-3 | Configurable duty-cycle cap with accounting (estimate from the LoRa formula or `GetAirtime` `0x0F`). Over budget, defer pushes and adverts first; never silently drop ACKs or login replies. |
| RS-TX-4 | Validate frame bounds before send: payload at most 184 B, path at most 64 B, frame at most 255 B. |
| RS-TX-5 | Set the modem `TXDELAY` at startup to a configured value (KISS default is 500 ms) and record the effect on client timeouts. |
| RS-TX-6 | Build packets with transport codes and any path hash size. |
| RS-TX-7 | The outbound queue is bounded with counters; room traffic and automation replies cannot starve each other. |

### 4.9 Scoping

| ID | Requirement |
|---|---|---|---|
| RS-SCOPE-1 | Configure a default scope region and a list of known regions. Derive keys and transport codes as in §3.10. |
| RS-SCOPE-2 | Resolve a request's scope by matching `transport_codes[0]` against configured regions; choose the reply scope with the rule in §3.10. |
| RS-SCOPE-3 | With no region configured, send unscoped floods and warn at startup that scoped meshes may not carry them. |

### 4.10 Persistence

| ID | Requirement |
|---|---|---|---|
| RS-DB-1 | A room repository on its own SQLite connection (same pattern as `AutomationRepository`) with versioned migrations for rooms, posts and clients, all keyed by room id. |
| RS-DB-2 | A post is committed (WAL) before its ACK is sent. Restart must not lose an acknowledged post. |
| RS-DB-3 | Retention pruning is a background job with size and age metrics. |

### 4.11 Configuration

| ID | Requirement |
|---|---|---|---|
| RS-CFG-1 | A `rooms:` list in `kam.yml`. Per room: enabled, name, location, advert intervals, passwords, `allow_read_only`, `open_room`, `max_clients`, history limits. Shared: `default_scope`, `regions`, `path_hash_size`, `duty_cycle_percent`, `txdelay`. An invalid room stays disabled; other rooms and ingestion keep running. |
| RS-CFG-2 | Hand-written secrets (passwords) are plain text in `kam.yml`, like explicit channel keys (RS-D11). The generated identity key is not: it has its own file (RS-ID-1), because storing it in `kam.yml` would mean KAM rewrites the hand-edited file and drops its comments. KAM does not police the file mode. |
| RS-CFG-3 | `path_hash_size` defaults to 1 for compatibility with firmware 1.13 and older. |

### 4.12 Operations

| ID | Requirement |
|---|---|---|---|
| RS-OPS-1 | Counters: logins ok/failed/rate-limited, posts accepted/rejected, pushes sent/acked/timed-out, active clients, per-client backlog, TX queue depth and defers, airtime used, dedup drops. |
| RS-OPS-2 | KAM API endpoints (loopback, same posture as automation): list clients, set role or remove, list/create/delete posts, force advert, show pubkey and advert, show stats. |
| RS-OPS-3 | Ordered shutdown: stop intake, stop the room worker (flush commits), stop TX, then the manager. |
| RS-OPS-4 | A room failure never stops radio ingestion. |
| RS-OPS-5 | Log a warning when the host time at startup is earlier than the newest stored post or advert timestamp. Do not refuse to run (RS-D9). |

### 4.13 Multiple rooms (RS-D7)

| ID | Requirement |
|---|---|---|---|
| RS-MULTI-1 | Each room has its own identity, client table, post store, cursors, passwords and advert. All state is keyed by room id. |
| RS-MULTI-2 | The receive path tries every room whose first key byte matches `dest_hash`; the first MAC that verifies wins. `ANON_REQ` is tried against each matching room. |
| RS-MULTI-3 | Reject and regenerate a new identity whose first key byte equals another room's. |
| RS-MULTI-4 | All rooms share one TX scheduler and one airtime budget. Pushes are scheduled fairly across rooms; adverts are staggered. |
| RS-MULTI-5 | The number of rooms is bounded by configuration; the current limit is 10 and was set after measuring airtime. |
