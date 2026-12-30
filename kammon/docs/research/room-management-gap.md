# Room server coverage and room management from the web

Date: 2026-12-05. Primary sources: the MeshCore firmware room server as served from `meshcore-dev/MeshCore` on `main` (the old `ripplebiz/MeshCore` path answers there) and this checkout. Implementation wins over plan: every KAM claim below is read out of the Go code, and where a plan document disagrees the code is cited and the drift is listed in §4. No prototype or proposed API is included; §3 names files and seams, not code.

## 1. Firmware room-server behaviour vs KAM

The reference is `examples/simple_room_server/MyMesh.cpp` plus `MyMesh.h`, `src/helpers/ClientACL.cpp` and `ClientACL.h`. `FeatureRoomServer.md` pins commit `a366955` (2026-09-30); `main` has moved since (`examples/simple_room_server/RoomAuth.h`, `TXT_TYPE_CLI_COMMAND`), so the rows that differ say so.

| Behaviour | Firmware | KAM status | Evidence |
|---|---|---|---|
| Login plaintext `ts(4) \| sync_since(4) \| password`, NUL-terminated | `onAnonDataRecv` copies `data[0:4]`, `data[4:8]`, password from `data[8]`, then `data[len] = 0` | Implemented | [room.go](../../../kam/internal/room/room.go#L481) parses the same three fields and cuts at the first NUL |
| Password → role, silence on failure | admin password → `ADMIN`, `guest_password` → `READ_WRITE`, `allow_read_only` → `GUEST`, else `return` with no packet | Implemented | [authorize](../../../kam/internal/room/room.go#L271) uses constant-time compares and returns `ok=false`; [onLogin](../../../kam/internal/room/room.go#L502) then counts `logins_failed` and sends nothing |
| Blank password resumes a known client without re-checking | `if (data[8] == 0) client = acl.getClient(...)`, then role, secret, cursor and failures are left alone | Implemented | [room.go](../../../kam/internal/room/room.go#L491) looks the key up and only refreshes activity; the state reset sits in the password branch |
| Login reply, 13 bytes, `byte6` legacy admin flag, `byte7` permissions, 4 random bytes, firmware level 1 | `reply_data[4..12]`, sent after `SERVER_RESPONSE_DELAY`; flood logins wrapped in a `PATH` return | Implemented | [loginResponse](../../../kam/internal/room/room.go#L562) builds the same 13 bytes; the flood/direct split is at [room.go](../../../kam/internal/room/room.go#L544) |
| Roles `GUEST 0 / READ_ONLY 1 / READ_WRITE 2 / ADMIN 3`; `READ_ONLY` is never granted by a login | `PERM_ACL_*` masks in `ClientACL.h`; no login path yields 1 | Deliberately-different (stored, not granted) | [room.go](../../../kam/internal/room/room.go#L20) defines all four; `restoreClient` can bring a stored 1 back, no login path produces it |
| Only `GUEST` is refused a post in the firmware, so `READ_ONLY` can post | `if ((client->permissions & PERM_ACL_ROLE_MASK) == PERM_ACL_GUEST) { send_ack = false; }` | Deliberately-different | [room.go](../../../kam/internal/room/room.go#L619) refuses `role < RoleReadWrite`, so `READ_ONLY` cannot post (RS-D3) |
| Replay: `ts < last` dropped, `ts == last` is a retry re-ACKed without a second store | `sender_timestamp >= client->last_timestamp`, `is_retry` skips `addPost` | Implemented | [room.go](../../../kam/internal/room/room.go#L609), [room.go](../../../kam/internal/room/room.go#L631) |
| Post text: 151-byte buffer, `StrHelper::strncpy` keeps 150 bytes | `MAX_POST_TEXT_LEN (160-9)`, `posts[idx].text[MAX_POST_TEXT_LEN+1]` | Implemented (UTF-8 safe) | [room.go](../../../kam/internal/room/room.go#L36) caps at 150 and [room.go](../../../kam/internal/room/room.go#L664) truncates on a UTF-8 boundary, so a multi-byte character is never split |
| Post storage: 32-slot RAM ring, overwritten by the 33rd post, lost on reboot | `PostInfo posts[MAX_UNSYNCED_POSTS]` (32), `next_post_idx` wraps | Deliberately-different | SQLite tables in `roomSchemaDdl` [db/rooms.go](../../../kam/internal/db/rooms.go), backlog slice trimmed at [room.go](../../../kam/internal/room/room.go#L672), retention prune at [room.go](../../../kam/internal/room/room.go#L235) |
| ACK after the post is accepted, no durability guarantee | `addPost()` writes RAM, then `send_ack = true` | Deliberately-different (stronger) | KAM stores first and ACKs only on success: [room.go](../../../kam/internal/room/room.go#L651) and [room.go](../../../kam/internal/room/room.go#L631) |
| Push sync: round robin, one unacknowledged push per client, posts ≥6 s old, 1200 ms after a push, 150 ms otherwise | `loop()` with `next_client_idx`, `POST_SYNC_DELAY_SECS 6`, `SYNC_PUSH_INTERVAL 1200`, `SYNC_PUSH_INTERVAL / 8` | Implemented | [push.go](../../../kam/internal/room/push.go#L25), [push.go](../../../kam/internal/room/push.go#L64) |
| ACK timeouts `12000` flood / `4000 + 2000×(hops+1)` direct; 3 failures stop pushing to that client until it shows activity | `PUSH_ACK_TIMEOUT_FLOOD`, `PUSH_TIMEOUT_BASE`, `PUSH_ACK_TIMEOUT_FACTOR`, `push_failures < 3` | Implemented | [push.go](../../../kam/internal/room/push.go#L45) expires overdue pushes, [push.go](../../../kam/internal/room/push.go#L77) records the expected ACK and deadline |
| After 3 failures the firmware does **not** drop the out path | `loop()` only increments `push_failures` and clears `pending_ack` | Deliberately-different | [push.go](../../../kam/internal/room/push.go#L60) clears the route so the next exchange rediscovers it (RS-PUSH-6) |
| ACK accepted from `ACK`, MULTIPART ACK, and the `extra` of a `PATH` | `processAck` called from `onAckRecv`, the multipart path and `onPeerPathRecv` | Implemented | [service.go](../../../kam/internal/room/service.go#L407) accepts all three; [room.go](../../../kam/internal/room/room.go#L591) handles the `PATH` extra |
| Keep-alive: direct only, optional `forceSince`, clears the pending ACK, replies ACK + one unsynced-count byte, only when the path is known | `REQ_TYPE_KEEP_ALIVE` branch of `onPeerDataRecv` | Implemented | [room.go](../../../kam/internal/room/room.go#L709), [room.go](../../../kam/internal/room/room.go#L740) |
| Status (`0x01`), telemetry (`0x03`), access list (`0x05`, admins only) answered from `handleRequest` | `ServerStats`, CayenneLPP, 7-byte ACL entries | Missing | [room.go](../../../kam/internal/room/room.go#L722) counts `unsupportedRequests` and returns; RS-REQ-2 still waits for a capture |
| Over-the-air CLI for admins: `setperm`, `get acl` (serial only), `room.post`, plus `CommonCLI` | `handleCommand` reached from `TXT_TYPE_CLI_DATA` and `TXT_TYPE_CLI_COMMAND` when `client->isAdmin()` | Missing (deliberate) | [room.go](../../../kam/internal/room/room.go#L619) treats `CLI_DATA` as an unsupported text type for every role (RS-D5) |
| `TXT_TYPE_CLI_COMMAND` accepted (new on `main`) | `flags == TXT_TYPE_PLAIN \|\| TXT_TYPE_CLI_DATA \|\| TXT_TYPE_CLI_COMMAND` | Missing (newer than the pin) | [room.go](../../../kam/internal/room/room.go#L604) accepts only `Plain` and `CLIData` |
| Up to two MULTIPART ACKs before the direct ACK when `multi_acks` is set | `getExtraAckTransmitCount()` → `createMultiAck` | Missing (minor) | KAM sends one ACK per accepted post: [room.go](../../../kam/internal/room/room.go#L643) |
| Client table: `MAX_CLIENTS` 20, least recently active non-admin evicted; a full table of admins overwrites the last slot | `ClientACL::putClient` scans for the smallest `last_activity` among non-admins | Partial, deliberately-different | [room.go](../../../kam/internal/room/room.go#L293) takes `max_clients` from config (1-100, default 20) and [room.go](../../../kam/internal/room/room.go#L312) never evicts an admin: when only admins remain the login is refused |
| Session persistence: admins only, written 5 s after a change, shared secrets recomputed on load | `saveFilter` returns `client->isAdmin()`; `dirty_contacts_expiry = LAZY_CONTACTS_WRITE_DELAY` | Deliberately-different | All sessions persist every 5 s and on shutdown, secrets recomputed: [room.go](../../../kam/internal/room/room.go#L208), [room.go](../../../kam/internal/room/room.go#L178) |
| Room adverts: zero-hop every `advert_interval × 2` minutes, flood every `flood_advert_interval` hours, scoped, no advert at boot | `updateAdvertTimer`, `updateFloodAdvertTimer`, `sendFloodScoped(default_scope, …, path_hash_mode+1)` | Implemented, plus two extras | [advert.go](../../../kam/internal/room/advert.go#L43) keeps both timers and adds a staggered startup advert (RS-ADV-6); [advert.go](../../../kam/internal/room/advert.go#L15) builds the signed `ROOM` advert |
| Advert on demand | CLI `advert`, admin only | Deliberately-different | `POST /v1/rooms/{id}/advert` on the local API instead: [rooms.go](../../../kam/internal/api/rooms.go#L195) |
| Forwarding: `disable_fwd = 1` by default but operator-changeable | `allowPacketForward` consults `_prefs.disable_fwd` and the flood hop limits | Deliberately-different | KAM never forwards or retransmits a received packet (RS-RX-6); the "for us" rule is [service.go](../../../kam/internal/room/service.go#L437) |
| Login throttling: none (`// TODO: Throttle KEEP_ALIVE requests!` in the firmware) | — | Implemented (extra) | [room.go](../../../kam/internal/room/room.go#L415) rate-limits per source key before any decrypt |
| Admin operations: `setperm`, `room.post`, ACL dump | `handleCommand` | Partial | REST instead of radio: delete client, delete post, force advert, system post (via Starlark `room_post`): [admin.go](../../../kam/internal/room/admin.go#L19), [api/rooms.go](../../../kam/internal/api/rooms.go#L148). No role setter, no REST post route |
| `_reply_echo` guard so the server does not treat its own CLI reply as a post | `_reply_echo.matches(...)` in `onPeerDataRecv` | Not applicable | KAM never sends CLI replies |

Summary of part 1: the protocol surface a client actually uses is implemented — login, roles, posts with commit-before-ACK, push sync with per-post ACKs, keep-alive, PATH handling, adverts, eviction, session persistence. Missing by design or by scope: status/telemetry/access-list replies, the over-the-air CLI (so no `setperm` and no `room.post` from a radio), multi-ACK transmit, and the newer `CLI_COMMAND` type. The deliberate differences are durability, `READ_ONLY`, the out-path reset and persisting every session.

## 2. Room management from the web: what exists, what is missing

### 2.1 What KAM can do over REST for rooms today

Six routes, all on the one local listener ([api/rooms.go](../../../kam/internal/api/rooms.go#L73)):

| Route | Line | What it does |
|---|---|---|
| `GET /v1/rooms` | [74](../../../kam/internal/api/rooms.go#L74) | per-room summary, counters, retained posts, last activity |
| `GET /v1/rooms/{id}/clients` | [89](../../../kam/internal/api/rooms.go#L89) | remembered clients with role, push state, label |
| `GET /v1/rooms/{id}/posts?limit=` | [114](../../../kam/internal/api/rooms.go#L114) | newest retained posts |
| `DELETE /v1/rooms/{id}/clients/{key}` | [148](../../../kam/internal/api/rooms.go#L148) | forget one session (not a ban) |
| `DELETE /v1/rooms/{id}/posts/{post}` | [179](../../../kam/internal/api/rooms.go#L179) | delete one stored post |
| `POST /v1/rooms/{id}/advert` | [195](../../../kam/internal/api/rooms.go#L195) | queue a flood advert now |

The seam is `RoomSource` ([api/rooms.go](../../../kam/internal/api/rooms.go#L52)), implemented by `apiRooms` in [node/rooms.go](../../../kam/internal/node/rooms.go#L15), which reads snapshots from the room worker and rows from the room repository. Contract: [FeatureKamApi.md §4.3](../../../docs/kam-api/FeatureKamApi.md#L195).

There is no route that creates, deletes or reconfigures a room, and no route that returns or sets a password. `API-F-4` forbids returning a password at all, and `API-RM-4`/`API-RM-6` record that role editing was withdrawn ([FeatureKamApi.md](../../../docs/kam-api/FeatureKamApi.md) §5.1 and §5.4). `RS-D18` says it outright: "Creating rooms and editing posts stay CLI/config work" ([DECISIONS.md](../../../kam/docs/DECISIONS.md), row RS-D18).

### 2.2 What is missing, precisely

Four gaps, in the order they bite:

1. **No create/delete route at all.** `RoomSource` has no such method ([api/rooms.go](../../../kam/internal/api/rooms.go#L52)), so the transport cannot express it without a new seam method and a new adapter method.
2. **No write path for the `rooms:` list.** *One* route does write `kam.yml` today — `PUT /v1/modem/radio` — but only the `radio:` block. It goes through `models.SaveKamConfig` after re-reading the file and refusing a concurrent edit ([node/modem.go](../../../kam/internal/node/modem.go#L978), save at [1004](../../../kam/internal/node/modem.go#L1004)). Nothing writes `rooms:`.
3. **Passwords are config-only.** `RoomConfig.AdminPassword` and `GuestPassword` come from YAML ([models/rooms.go](../../../kam/internal/models/rooms.go#L99)), are validated for length and the firmware default ([models/rooms.go](../../../kam/internal/models/rooms.go#L152)), and are copied into the room's state at load. A password change today means editing `kam.yml` **and restarting KAM**, because nothing re-reads the room list.
4. **Settings are read at start, once.** The config watcher's reload step only applies channels ([node.go](../../../kam/internal/node/node.go#L532), watcher started at [node.go](../../../kam/internal/node/node.go#L441)). Rooms are resolved once in `New` ([node.go](../../../kam/internal/node/node.go#L188)).

### 2.3 How KAM writes `kam.yml` elsewhere (the seam to reuse)

Two writers exist, both standard library only:

- **Channels:** `config.UpsertRuntimeChannelAndApply` behind `Node.UpsertChannel` ([node.go](../../../kam/internal/node/node.go#L526), helper at [config/bootstrap.go](../../../kam/internal/config/bootstrap.go#L40)), which writes the channel into YAML and applies it to the parser registry without a restart. This is the closest existing analogue to "change one list entry and apply it live", but it is channel-shaped and only knows channels.
- **Radio:** `models.SaveKamConfig` ([models/models.go](../../../kam/internal/models/models.go#L206)): marshal, write a temp file in the same directory, chmod `0644`, rename over the target. Comments are lost on every rewrite. The radio path wraps it in a read-modify-write with a byte-compare conflict check ([node/modem.go](../../../kam/internal/node/modem.go#L978)).

A room route should follow the radio pattern, not the channel one: load the file, compare with the bytes read at the start of the request, mutate only `cfg.Rooms`, validate the whole list, save. `SaveKamConfig` is the helper; no new config machinery is needed. The comment-dropping cost is already accepted for channels and radio, and `RS-D12` accepts it for room identity (which is why the key is not in YAML).

### 2.4 What the room service would need to add or remove a room at runtime

`Service` does not support it today, at four levels:

- **Bound at construction.** `Options.Rooms []Spec` is copied into `s.rooms` inside `NewService` ([service.go](../../../kam/internal/room/service.go#L196)). `NewService` refuses an empty room list outright ([service.go](../../../kam/internal/room/service.go#L199)), and `node.New` only builds the service when at least one room resolved ([node.go](../../../kam/internal/node/node.go#L188)). So "create the first room" on a node that has none needs the service, the repository, the packet subscription and the API seam to appear at runtime.
- **One worker owns the slice.** `s.rooms` is a plain `[]*roomState` ([service.go](../../../kam/internal/room/service.go#L151)) mutated only on the worker's goroutine ([service.go](../../../kam/internal/room/service.go#L403)). The management channel already exists: `adminIn` plus `adminRequest{roomID, apply func(*roomState) error}` ([admin.go](../../../kam/internal/room/admin.go#L19), send at [33](../../../kam/internal/room/admin.go#L33), worker case at [service.go](../../../kam/internal/room/service.go#L403)). That shape only mutates an *existing* roomState, so add/remove needs a variant that takes or drops a whole roomState rather than an `apply`.
- **Per-room state is built by `loadRoom`.** Registration in `rooms`, backlog load, client load and the startup advert stagger all happen there ([room.go](../../../kam/internal/room/room.go#L131)); it needs the service, an index (for `startupAdvertGap`) and the identity. Reusable for a runtime add, which is the good news.
- **Identity is a file per room.** `KeyDir(dbPath)` → `<db dir>/rooms/<id>.key` ([identity.go](../../../kam/internal/room/identity.go#L12)), loaded or generated for the whole list at startup by `LoadIdentities` ([identity.go](../../../kam/internal/room/identity.go#L29)), which keeps a `taken` map so two rooms never share the first public-key byte. A runtime add must reproduce that check against the rooms already running; a runtime delete must decide whether the key file goes too — it is the room's address, so deleting it is irreversible (RS-D1, RS-D12).
- **The DB has no room-level delete.** `RoomRepository` can delete a post and a client, not a room ([db/rooms.go](../../../kam/internal/db/rooms.go#L306), `DeleteClient` and `DeletePost` at [314](../../../kam/internal/db/rooms.go#L314) are the only deletes). Leaving `rooms`, `room_posts` and `room_clients` rows behind means a re-created room id inherits the old posts — including the "host clock is earlier than the newest stored post" warning at [room.go](../../../kam/internal/room/room.go#L156) and its effect on push eligibility.
- **Two runtime values are computed once.** `MonitorAddresses()` ([service.go](../../../kam/internal/room/service.go#L299)) feeds the KISS monitor's hash→room map at `startAPI` time ([node/api.go](../../../kam/internal/node/api.go#L29)), and `startAPI` also takes a static `roomCount` for the status snapshot ([node/api.go](../../../kam/internal/node/api.go#L14)). Adding or removing a room leaves both stale until they are republished — and KAMmon reads that status flag to decide whether to say "Rooms are not enabled" ([resources.go](../../../kammon/internal/web/resources.go#L347), the `data.Selected == ""` switch at [344](../../../kammon/internal/web/resources.go#L344)).

What is *not* missing: the worker-loop shape (one goroutine, bounded input queues, `storeContext` timeouts), the repository handle, and the config writer. The pieces that need care are all lifecycle, not protocol.

### 2.5 The KAMmon side

- **Page:** the Rooms page is `roomsPage` and `rooms()` in [resources.go](../../../kammon/internal/web/resources.go#L295). It reads the store only (`s.store.Rooms()`), never KAM, and it is admin-only.
- **Routes:** `{"GET /rooms", admin, s.roomsPage}` plus `GET /ui/room-posts` and `GET /ui/room-metrics` in the route table ([server.go](../../../kammon/internal/web/server.go#L197)); the table starts at [server.go](../../../kammon/internal/web/server.go#L178). Change routes in this app are admin routes that take a `POST`/`DELETE` with an `HX-Request` header and an Origin check, exactly like `POST /ui/web-users/save` and `DELETE /ui/web-users` ([server.go](../../../kammon/internal/web/server.go#L202)). That is the pattern a room create/delete control follows.
- **Access rule:** D34 makes Rooms an administrator page; the route answers 403 to every other role and the sidebar item carries a lock ([DECISIONS.md](../DECISIONS.md), row D34). "Hiding the link is only marking; the route is the guard."
- **Audit:** `audit.Log.Append` takes `Record{Actor, Role, Action, Target{Type, ID, Name}, Changes, Outcome, Detail}` and never stores secrets ([audit/audit.go](../../../kammon/internal/audit/audit.go#L48)). A room create/delete/password action fits without new plumbing; a password change must record `Changes` without the value. `room.client.remove` is already reserved in the plan ([AuditTrail.md](../requirements/AuditTrail.md) §9).
- **Today it cannot be offered honestly:** the pages read the poller's store, and `Rooms.md` lists "Creating, deleting or renaming rooms (those are `kam.yml` settings read at start)" as a non-goal ([Rooms.md](../requirements/Rooms.md#L25)). `RoomAccounts.md` repeats "Changing room passwords or room settings. Those stay in `kam.yml`." The operator's request is a scope change, not a bug fix; both requirement pages would need an edit.

## 3. Smallest path to create/remove rooms and set passwords

### 3.1 KAM: three routes and one config write

Routes, added to `registerRoomRoutes` ([api/rooms.go](../../../kam/internal/api/rooms.go#L73)) and to the `RoomSource` seam ([api/rooms.go](../../../kam/internal/api/rooms.go#L52)):

| Route | Body | Answer |
|---|---|---|
| `POST /v1/rooms` | `{"id","name","admin_password","guest_password","open_room","allow_read_only","max_clients",…}` | `201` with the created room, `409` when the id exists, `422` on validation |
| `PUT /v1/rooms/{id}` | the mutable subset: `name`, `admin_password`, `guest_password`, `open_room`, `allow_read_only` | `200` with the room, `404` unknown, `422` invalid |
| `DELETE /v1/rooms/{id}` | `?keep_history=true` optional | `204`, `404` unknown |

Rules to keep: never return a password (API-F-4); reuse `RoomConfig.Validate` ([models/rooms.go](../../../kam/internal/models/rooms.go#L152)) so the API and `kam.yml` agree; refuse an `id` that fails the id pattern; refuse a create that would exceed `MaxRooms` ([models/rooms.go](../../../kam/internal/models/rooms.go#L16)).

The node-level handler does what `mergeAndSave` does ([node/modem.go](../../../kam/internal/node/modem.go#L978)): read the file, `models.LoadKamConfig`, byte-compare to catch a concurrent hand edit (`409`), mutate `cfg.Rooms`, `ResolveRooms` + `Validate`, `models.SaveKamConfig`, then apply at runtime. `Node` already has the config path ([node.go](../../../kam/internal/node/node.go#L48)), the room service and the repository.

### 3.2 `room.Service`: two worker commands

- `AddRoom(ctx, spec Spec) error` and `RemoveRoom(ctx, id string) (bool, error)`, each a bounded request on a queue the worker selects on, in the shape of `adminRequest`/`admin` ([admin.go](../../../kam/internal/room/admin.go#L19), worker case at [service.go](../../../kam/internal/room/service.go#L403)).
- Add: reject a duplicate id or a matching identity hash, `loadRoom(spec, len(s.rooms), now)`, append to `s.rooms`. `loadRoom` already registers the room, loads backlog and clients, and sets the advert stagger ([room.go](../../../kam/internal/room/room.go#L131)).
- Remove: for each client of the room, detach it (drop the table entry, cancel its queued push, decrement `s.clients` — [room.go](../../../kam/internal/room/room.go#L336)), then drop the room from `s.rooms`. Flushing pending client state first (`flushClients(now, true)`, [room.go](../../../kam/internal/room/room.go#L208)) keeps the batch writer from writing rows for a room that is gone.
- One blocker to remove first: `NewService` refuses `len(opts.Rooms) == 0` ([service.go](../../../kam/internal/room/service.go#L199)). Allowing zero rooms costs nothing (tick, snapshot, stop and `HasRoom` all handle an empty slice) and is what makes "create the first room" possible without rebuilding the service.
- Also needed: a way to republish the monitor address map after a change. Either expose `MonitorAddresses` to the node and call `manager.SetMonitor` again, or give the room service the callback.

Settings changes (name, passwords, open/read-only) are cheaper than add/remove: a `cfg` swap on the worker plus, for the name, an advert ([advert.go](../../../kam/internal/room/advert.go#L15)) so clients see it instead of waiting for the next interval. Clients do not need to re-login for a password change; the new password applies to the next login and an existing session keeps its role until it logs in again — worth saying in the UI.

### 3.3 DB and identity on delete

Add `DeleteRoom(ctx, roomID)` to the repository, deleting from `room_clients`, `room_posts` and `rooms` in one transaction. `?keep_history=true` can skip the post rows, but then the id must be retired or the next create will adopt them. The key file (`rooms/<id>.key`) is the room's address: deleting it is the irreversible part, and the honest UI wording is "this room's address disappears from the mesh; clients keep a contact that no longer answers".

### 3.4 KAMmon

- Two admin routes next to the existing ones (`POST /ui/room`, `DELETE /ui/room`), reusing the `web-users` shape ([server.go](../../../kammon/internal/web/server.go#L202)).
- A form on the Rooms page ([resources.go](../../../kammon/internal/web/resources.go#L295)); passwords typed twice, never echoed back, never in the audit `Changes` ([audit.go](../../../kammon/internal/audit/audit.go#L48)).
- Audit actions `room.create`, `room.update`, `room.delete`, with the room id as `Target.ID`.
- After a successful call, the page waits for the next `/v1/rooms` poll (10 s per MON-RM-1) or triggers a refresh; KAMmon keeps no room state of its own.

### 3.5 The cheap alternative worth naming

If runtime add/remove is too much for one slice: write `kam.yml` from the route, validate, answer `202`, and let the operator restart KAM (kamstack owns restarts). That removes every room-service change above and leaves the risky part — deleting an identity and its rows — for later. It also matches `RS-D18` as it stands, so it needs no new decision; the runtime version does.

### 3.6 Where the risk actually is

Not the HTTP layer and not the YAML write; both patterns exist. The risk is lifecycle:

1. **First room on a node with none.** Needs `NewService` to accept zero rooms, or a service constructed outside `node.New`.
2. **Delete is destructive and outward-facing.** The identity file is the room's address (RS-D1); the DB rows outlive a naive delete and poison a re-used id ([room.go](../../../kam/internal/room/room.go#L156)).
3. **Two computed-once values go stale.** The monitor's hash→room map and the status `rooms` flag are set in `startAPI` ([node/api.go](../../../kam/internal/node/api.go#L29)) and drive KAMmon's "Rooms are not enabled" branch.
4. **Config write concurrency.** `SaveKamConfig` rewrites the whole file and drops comments, so a browser save can quietly discard a hand edit unless the byte-compare from `mergeAndSave` is reused.
5. **Airtime.** A new room adds a startup flood advert and two periodic adverts; ten rooms is the current cap for that reason (RS-MULTI-5, `MaxRooms`).

Honest size: KAM roughly 300-400 lines including tests (three routes, three seam methods, two worker commands, one repository method, one `NewService` relaxation, monitor republish), KAMmon roughly 150-250 lines (two routes, a form, templates, audit and tests). The cheap version is under 100 lines in KAM, no changes to the room service, and one restart per change.

## 4. Doc drift and open questions

- **"§7" does not exist in the contract.** `RoomAccounts.md` points at `docs/kam-api/FeatureKamApi.md §7.3 / §7.4` ([RoomAccounts.md](../requirements/RoomAccounts.md), header), but the rooms material lives in §4.3, §4.4 and §5.4 and the file ends at §5. Links should name §4.3/§4.4.
- **REQ replay uses a separate firmware watermark.** `FeatureRoomServer.md` §3.9 says the `REQ` replay boundary is "the same boundary as `TXT_MSG`", but `main` keeps a separate `client->last_req_timestamp` for `REQ`. KAM follows the doc and shares one watermark for both ([room.go](../../../kam/internal/room/room.go#L711)), so a keep-alive can push the text watermark forward and a later post with an older timestamp is then dropped as a replay. The doc and the code agree with each other and disagree with upstream.
- **The firmware is newer than the pinned commit.** `FeatureRoomServer.md` pins `a366955`; `main` now has `RoomAuth.h` (which refuses a blank configured admin/guest password — the same intent as KAM's `open_room` rule, RS-D10) and accepts `TXT_TYPE_CLI_COMMAND`. The pinned-commit statements still hold for the protocol KAM implements; a doc pass should say which commit each claim came from.
- **DeepWiki's out-path reset claim is wrong, the repo doc is right.** DeepWiki says the reference resets `out_path_len` after three failures; `loop()` on `main` does not. KAM's reset is a deliberate improvement (RS-PUSH-6).
- **Two copies of the API contract.** `kam/docs/FeatureKamApi.md` and `docs/kam-api/FeatureKamApi.md` are byte-identical today (`diff -q` clean). One of them will drift; the repo says `docs/kam-api/` is the source of truth (`AGENTS.md`), so the other should become a pointer.
- **`Rooms.md` says settings are read at start; the API contract does not.** The watcher only applies channels ([node.go](../../../kam/internal/node/node.go#L532)), so a hand-edited password or name needs a restart — true today, but not written where a UI author would look.
- **Open question: what "delete" means for clients.** The firmware has no room-delete verb, so there is no reference behaviour. Whether KAM advertises a tombstone, silently stops, or reuses the `rooms` row to detect a changed identity is undecided.
- **Open question: who owns the identity backup.** `RS-ID-4` asks for identity export and `kam room show` prints the public key and advert; a delete button that throws the private key away without an export path is a one-click loss of the room's address.
- **Room removal in KAMmon needs its requirement pages edited first.** `Rooms.md` §2 and `RoomAccounts.md` both declare room settings out of scope, and `RoomAccounts.md` is "Requirements only. Nothing is built." The code gap is smaller than the scope gap.

## Sources

- Kept: `meshcore-dev/MeshCore` `examples/simple_room_server/MyMesh.cpp` and `MyMesh.h` — the behaviour table's firmware column; read on `main` 2026-12-05.
- Kept: `meshcore-dev/MeshCore` `src/helpers/ClientACL.cpp` (`putClient`, `save`, `applyPermissions`) — eviction, admin-only persistence, guest removal.
- Kept: `docs.domca.nl` room-server chapters — used only to cross-check constants and line references from a different commit; not treated as primary.
- Kept: [FeatureRoomServer.md](../../../kam/docs/FeatureRoomServer.md) — the pinned-commit extraction; checked against the code for every row.
- Kept: [FeatureKamApi.md](../../../docs/kam-api/FeatureKamApi.md), [DECISIONS.md](../../../kam/docs/DECISIONS.md), [APP_STRUCTURE.md](../../../kam/docs/APP_STRUCTURE.md) — contract, decisions (`RS-D5`, `RS-D11`, `RS-D12`, `RS-D18`) and file map.
- Kept: [Rooms.md](../requirements/Rooms.md), [RoomAccounts.md](../requirements/RoomAccounts.md), [DECISIONS.md](../DECISIONS.md) — current scope and D34.
- Rejected: DeepWiki's room-server page — it repeats the out-path reset claim that `loop()` contradicts.
- Rejected: `meshycord` PROTOCOL-NOTES — useful for the companion side, but its room-server statements are second-hand and one line reference (`MyMesh.cpp:481`) does not match `main`.
