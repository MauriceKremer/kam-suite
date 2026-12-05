# Message summary page — feature plan

**Status:** implemented on `feat/mon/message-summary` — KAM exposes `hop_stations`, the content-derived `share_code` and `GET /v1/messages/{code}`, with `public_url` and the Starlark `message["share_url"]`; KAMmon serves the `/{code}` page with the `hostaddress` link. The share-code scheme chosen is scheme B (§5).
**Scope:** a shareable, per-message summary page in KAMmon with a map of the route the message took through the mesh, the message and intermediate-node details, direction and distance between nodes, a short `{base_url}/{code}` link, and a Starlark capability in KAM that hands a script the link so it can put it in a reply.

Design and style: [DESIGN.md](DESIGN.md). KAM API contract: [docs/kam-api/FeatureKamApi.md](../../docs/kam-api/FeatureKamApi.md). Starlark contract: [kam/docs/FeatureStarlark.md](../../kam/docs/FeatureStarlark.md). Route resolution precedent: [DECISIONS.md](DECISIONS.md) D59/D64 and `internal/web/adverts_map.go`.

## 1. Summary

A **channel message** (group text) is a shared conversation line, for example `PA3M: Signal check` on `#emmen`. KAM stores it in SQLite with the metadata it needs to describe the packet's route: `hop_count` and `hop_stations` (the per-hop path hashes in path order). KAMmon already lists those messages on the Channels page.

This feature adds a **single-message summary page**: a stable, shareable URL that shows one message, a map of the path it took from its sender through the repeaters to KAM, the message details, and the intermediate nodes with the direction and distance between each located pair. Nodes that did not advertise a position are listed but skipped for the distance/direction leg. The link is short — `{base_url}/{code}` — and the base URL comes from a new `hostaddress` key in `kammon.yml`.

Because the same link is useful in an over-the-air reply, KAM's Starlark runtime gains a capability that returns the link for the message a script is currently handling.

Plain words: **route** is how the packet travelled; **hops** is how many repeaters it passed; **hop stations** are the hashes of those repeaters. A hop station is a one-byte-ish hash, not an identity, so the path is *probable*, not proven (this is already said in the adverts map, D59/D64, and it stays).

## 2. Goals and non-goals

**Goals**

- GL-1. Give one channel message its own page with a direct, short, shareable link.
- GL-2. Draw the route the message took (sender → repeaters → KAM) on a map.
- GL-3. Show the message details and the intermediate nodes, with direction (bearing) and distance (km) between each pair of located nodes.
- GL-4. Skip nodes without a GPS position for the distance/direction leg, without silently pretending a coordinate.
- GL-5. Let a KAM Starlark script obtain the link and use it in a `reply(...)`.
- GL-6. Make the base URL a `kammon.yml` setting (`hostaddress`).

**Non-goals**

- Sending messages from KAMmon, or editing channel contents.
- A general URL shortener or a public, unauthenticated web surface beyond what access control already allows.
- Proving a route. The path hashes are one byte and can collide; the page says "probable".
- Storing message text or a second message history in KAMmon: the summary read is on-demand from KAM, exactly like the Channels message list today.
- Any new build step, dependency, or database in KAMmon.

## 3. Current data reality (the gap)

This is what the code holds today and where the feature has to add something.

| Thing | Where it lives today | What is missing |
|---|---|---|
| Message details (`id`, `received_at`, `sender`, `body`, `hop_count`, `snr_db`, `rssi_dbm`) | `GET /v1/channels/{name}/messages`; KAM `internal/api/channels.go` `ChannelMessage`, reader `internal/db/monitor_read.go` `ListChannelMessages` | Nothing; these are already served. |
| The route (hop stations) | Stored in SQLite: `group_texts.hop_stations` (`internal/db/groupTexts_store.go`), parsed into `GroupTextMessage.HopStations` (`internal/kiss/parsers/group_text.go`) | **Not exposed by the API**: `ListChannelMessages` selects `id, received_at, sender, body, hop_count, snr_quarter_db, rssi_dbm` only, and `ChannelMessage` has no `hop_stations` field. |
| A node's GPS position | `adverts` table (`latitude`, `longitude`, `has_location`, `node_hash`, `public_key`); `GET /v1/adverts`; KAMmon polls it into the store | Already available; KAMmon's `store.Adverts()` holds it. |
| Hop station → position | `internal/web/adverts_map.go` `hopRoute` (D59/D64): match each hop hash against a located node's public-key prefix, skip empty/unlocated hops, end at the base | Already implemented for the adverts map; the message page reuses it. |
| A single-message lookup | No endpoint: only the paged list | A way to fetch one message by identity (and its `hop_stations`). |
| A short shareable code | None | A code scheme and a KAMmon `/{code}` route. |
| A base URL | None in `kammon.yml` | `hostaddress`. |
| A Starlark link capability | `hostFunctions` is `reply`, `rest_get`, `room_post` (`internal/automation/runtime.go`) | A `message_url` capability (and a base-URL setting in KAM to build it). |

The two real gaps are therefore: **(1) KAM must expose a message's `hop_stations` and let KAMmon fetch one message by a short identity, and (2) the link/code must be producible by KAM at script time**, which is the subtlety in §6.

## 4. What the page shows

| Area | Content |
|---|---|
| **Header** | Channel name, sender, received time (with date), hop count. |
| **Share link** | The absolute `{base_url}/{code}` URL with a copy control; rendered from `hostaddress`. |
| **Message** | The body text, escaped. |
| **Route map** | A MapLibre (Positron) map — the same surface as `/adverts` (D57) — drawing the resolved route as one GeoJSON `LineString`: sender → located hop stations → base node. Nodes are drawn as dots; the base node is the neutral anchor. No clustering: this is one path. |
| **Route list** | One row per node on the path, in travel order: the node (nickname, or its hash/prefix when unnamed), whether it advertised a position, and the leg to the next located node — direction (compass point + degrees) and distance (km). |
| **Skipped nodes** | Nodes that did not advertise a position are listed with "No position" and are left out of every distance/direction leg; the gap is never filled with an estimate. |
| **Footnote** | "The path follows the packet's hop hashes through nodes that advertised a position. Hop hashes can collide, so the path is probable, not proven. Nodes without a position are listed but not measured." |

### 4.1 Direction and distance

Between every two **consecutive located** nodes (and only those), the page computes:

- **Distance** — haversine great-circle distance, rounded to 0.1 km (or whole km for long legs), labelled `km`.
- **Direction** — the initial bearing from the first node to the second, 0–360°, shown as a compass point (`N`, `NE`, `E`, `SE`, `S`, `SW`, `W`, `NW`) with the numeric degrees, labelled "bearing", never "heading" (the node is not moving; it is the direction of travel of the packet).

Direction is the direction of message travel: sender → repeaters → KAM. A node without a position is skipped, so a leg is measured across the *next* located node, not through the skipped one. If fewer than two nodes on the route have positions, the page says "Not enough positioned nodes to measure distance and direction" instead of inventing a value.

## 5. The short link and the code

The link is `{base_url}/{code}`. The `code` is short, URL-safe, and resolves to exactly one stored message.

There are two viable schemes, and they trade off simplicity against the Starlark requirement in §6. The recommendation is **the content-derived code**, because the Starlark capability needs a code KAM can compute *before* the message is persisted.

- **Scheme A — encode the message id.** `code` is a reversible base58/base64url encoding of `(channel, id)` (or of the globally-unique `id`). KAMmon's `/{code}` route decodes it and calls a new single-message endpoint. This is the simplest, collision-free scheme, **but** KAM cannot build it inside a script, because the SQLite `id` is assigned by the async writer *after* automation runs (§6). So this scheme alone cannot satisfy GL-5.
- **Scheme B — content-derived code (recommended).** KAM computes a short code from the message at parse time (a canonical serialization of `channel`, `sender`, `body`, `timestamp_unix`, `hop_stations`, `public_key_prefix`, hashed and truncated to ~10 base58 characters, ~58 bits), stores it in a new unique `group_texts.share_code` column, and exposes a lookup. KAM and KAMmon both agree because the code is stored in KAM and resolved through KAM. Collision risk at the bounded scale (default 1000 messages/channel) is negligible, and the insert extends the code on the rare collision. This is the only scheme that lets `message_url` work.

Whichever scheme is chosen, the code must be URL-safe (no `+`, `/`, `=`), case-preserving, and short enough to type or send over LoRa. The `/{code}` route is registered at the KAMmon root and guarded by the same visibility rule as channel text: only an admin, or a viewer when KAM marks the message `viewable` (D70; this was the `viewer_text_channels` allow list), may see the message; everyone else gets `403`/`404` (see §11).

## 6. The Starlark `message_url` capability and the id problem

The user-facing need: a script that replies to a message should be able to append "see the route: `{base_url}/{code}`" to its `reply(channel, text)`.

The constraint: automation runs **before persistence**. In `dispatchGroupText` (SYSTEM_DESIGN §4.2) the message is enqueued to the group-text writer *and* handed to `automation.Handle`; the SQLite `id` is assigned by the writer's async batch later. So at script time the `id` does not exist, and a `message_url` capability cannot depend on it.

This is why **Scheme B** is the recommendation: the code is a function of the message content, computable in `parse`/`dispatchGroupText`, before either the writer or the automation worker runs. Concretely:

- KAM gains a `share_code` on the parsed message (computed in the router, next to `HopCount`/`HopStations`).
- The group-text insert persists it; a unique index enforces it.
- The Starlark message dict gains `message["share_url"]` (or a `message_url()` host capability) built from KAM's public base URL and the code; it is the empty string when no base URL is configured.

### 6.1 The base URL lives in two places, deliberately

The page is served by KAMmon, so KAMmon needs `hostaddress` (kammon.yml). The reply is built by KAM, so KAM needs its own base-URL setting. Per the repository rule that KAM never depends on or mentions KAMmon, KAM's key is neutral — `public_url` in `kam.yml` — and its doc wording is "the public base URL of the shareable message-summary pages". The two values must be equal; keeping them equal is a **kamstack** concern (the only place the pair is described), e.g. templated by the installer or checked by `kamstack doctor`. This is the same one-way relationship as `kam_monitor_url`, only pointing the other way.

## 7. KAM API changes (contract first, in KAM before KAMmon)

Following the repo rule "contract changes land in KAM first", the KAM API must grow before KAMmon consumes it:

1. **Expose `hop_stations`** on `GET /v1/channels/{name}/messages` items (a new `hop_stations: []string` field, hex, path order, `[]` when none). `ChannelMessage` and `ListChannelMessages` gain the column read.
2. **A single-message lookup.** `GET /v1/channels/{name}/messages/{id}` (one message with full fields incl. `hop_stations`), and/or the content-derived lookup `GET /v1/messages/{code}` from §5. The exact shape is a contract decision (D-*); both are read-only SQLite reads and add no ingestion or radio work.
3. **`share_code`** (if Scheme B): a `TEXT` column, unique index, computed in the router and written by the existing batch insert.
4. **`public_url`** in `kam.yml` for the Starlark capability (read at startup, like other config).

No response may contain a channel key, room password, or identity seed (API-F-4). `hop_stations` and `share_code` are identifiers, not secrets.

## 8. KAMmon changes

| Area | Change |
|---|---|
| `kammon.yml` / `internal/config` | Add `hostaddress string` (optional http/https URL). Default empty. Validated in `normalize()` like `kam_monitor_url`; trailing `/` normalized away. |
| Route | Register `GET /{code}` (root, single segment) guarded by the channel-text visibility rule; a distinct `/{code}` not colliding with the fixed routes (`/traffic`, `/login`, … — the fixed set wins). |
| Summary handler | Decode the code → fetch the single message from KAM (the new endpoint), resolve its route with the store's adverts (reusing `hopRoute` semantics), compute direction/distance server-side, render the page and the GeoJSON. |
| Map | Reuse MapLibre + Positron (D57); emit a GeoJSON `LineString` for the route and the node dots. Names ride as properties/text, never `template.HTML` (rule 5). |
| Channels page | Add a per-message "summary" link (relative or absolute via `hostaddress`) on each row where the reader may see text. |
| Store | No new stored history; the summary read is on-demand from KAM, like channel text (D29/A2 precedent). |

## 9. Requirements

IDs are stable. KAMmon prefix `MON-MS-*`, KAM API prefix `API-MS-*`, script capability `API-AU-6`.

### 9.1 KAMmon (Message Summary)

| ID | Requirement | Level |
|---|---|---|
| MON-MS-1 | `GET /{code}` serves one message's summary page. The route resolves the code to a stored message through KAM. | MUST |
| MON-MS-2 | The code is short, URL-safe and unambiguous; a malformed or unknown code returns a clear "message not found" page, and an aged-out (pruned) message says so. | MUST |
| MON-MS-3 | The page shows the message details: channel, sender, body, received time (with date) and hop count. Text is escaped; radio text is untrusted (rule 5). | MUST |
| MON-MS-4 | The page draws the route on a MapLibre Positron map (D57): sender → located hop stations → base node, as one LineString with node dots. | MUST |
| MON-MS-5 | For each pair of consecutive located nodes, the page shows distance (km, haversine) and direction (bearing, compass point + degrees). | MUST |
| MON-MS-6 | A node without an advertised position is listed but skipped for every distance/direction leg; no coordinate is estimated. | MUST |
| MON-MS-7 | `hostaddress` in `kammon.yml` sets the base URL for the rendered share link; when unset, the absolute link is omitted and the page notes it. | MUST |
| MON-MS-8 | The summary page is served to an admin, or to a viewer only when KAM marks the message `viewable` (D70); otherwise the message text and route are not shown. | MUST |
| MON-MS-9 | The page labels the path probable (hop hashes can collide) and positions "advertised", never "proven"/"verified"/"online" (rule 6). | MUST |
| MON-MS-10 | The summary read is on-demand from KAM and is not added to the store; memory stays bounded. | MUST |
| MON-MS-11 | The Channels message list offers a link to each message's summary page for roles allowed to read that text. | SHOULD |
| MON-MS-12 | With `guest_access` on, an anonymous visitor may open `/{code}` and its live partial without signing in, as the built-in `Guest` viewer; KAM's `viewable` flag still governs which messages are shown, and with `guest_access` off the route requires a session like any viewer page. | MUST |
| MON-MS-13 | The route map marks every straight segment that spans one or more nodes without a position with a badge at its midpoint showing how many were skipped. The badge carries a count only, and no badge is drawn where no line exists (an unlocated sender at the start, a gap at the end). | MUST |
| MON-MS-14 | When the sender has no position, the map says so in words instead of appearing to start at the first relay; the Nodes table still starts with the sender (D71). | MUST |
| MON-MS-15 | Each direction/distance leg also shows `Hops`, the number of radio hops it covers (`1` for two neighbouring located nodes), so a leg that skipped two relays reads `3` and its map badge reads `2`. | MUST |
| MON-MS-16 | A visit that shows a message writes one `message.view` audit record (`MON-AT-30`, D72); the loading, refused and pruned states write none. | MUST |

### 9.2 KAM API (Message Summary)

| ID | Requirement | Level |
|---|---|---|
| API-MS-1 | Channel messages expose `hop_stations` (hex path hashes, path order, `[]` when none) in `GET /v1/channels/{name}/messages`. | MUST |
| API-MS-2 | A read-only single-message endpoint returns one stored group text with its `hop_stations` (shape per the D-* decision: `/{id}` and/or `/{code}`). | MUST |
| API-MS-3 | If the code scheme is content-derived, `group_texts` gains a unique `share_code` and the lookup `GET /v1/messages/{code}`; the code is computed at parse time, before persistence. | MUST |
| API-MS-4 | No message-summary response contains key material; `hop_stations` and `share_code` are identifiers, not secrets (API-F-4). | MUST |
| API-MS-5 | Message-summary routes read SQLite only and add no ingestion, radio or lock work to the route loop. | MUST |

### 9.3 Starlark capability

| ID | Requirement | Level |
|---|---|---|
| API-AU-6 | A host capability `message_url()` (or `message["share_url"]`) returns the shareable summary URL for the message the script is currently handling, built from `public_url` and the share code; it is the empty string when `public_url` is unset, and it performs no I/O. | MUST |

## 10. Decisions to record

| ID | Decision | Outcome |
|---|---|---|
| D65 | The share code | A short URL-safe token; content-derived at parse time (Scheme B) so KAM's `message_url` can build it before the SQLite `id` exists. KAM stores it in a unique `group_texts.share_code` and serves a lookup; KAMmon's `/{code}` resolves through KAM. |
| D66 | The base URL | `hostaddress` in `kammon.yml` is KAMmon's public base URL for rendering links; KAM gets the neutral `public_url` in `kam.yml` for the script capability. kamstack keeps them equal. |
| D67 | Route resolution reuse | The summary route reuses the adverts map's `hopRoute` rules (D59/D64): match hop hashes against located nodes by public-key prefix, skip empty/unlocated hops, end at the base; no estimate for unlocated nodes. |
| D68 | Direction and distance | Computed server-side only between consecutive located nodes (haversine distance, initial bearing as compass point + degrees); fewer than two located nodes → an honest "not enough positioned nodes" note. |

## 11. Visibility and access

The summary page is a **read** of channel text, so it follows the existing channel-text visibility (Channels §6):

| Element | Viewer | Admin |
|---|---|---|
| Message, sender, route, nodes, direction/distance | Only messages KAM marks `viewable` | Yes |
| The existence of a link | Only where text is allowed | Yes |
| Key material, SNR/RSSI | Never shown (D19) | Never shown (D19) |

A **guest** is the built-in `Guest` viewer (D58). With `guest_access` on, the `/{code}` route and its live partial open for an anonymous visitor without a sign-in; the visitor is still a viewer, so the table above still applies and a message KAM does not mark `viewable` returns "not found". With `guest_access` off, the route requires a session like any viewer page (D69, MON-MS-12).

SNR/RSSI stay out for the same reason as everywhere else (D19): they describe the hop to KAM, not the sender, so they carry no message on this page.

## 12. Slices (implementation order)

Work KAM first, then KAMmon, then the Starlark capability last (it depends on the code scheme).

1. **KAM contract.** Add `hop_stations` to the channel-message read and `ChannelMessage`; add the single-message endpoint (`API-MS-1/2`). Fixtures and tests first.
2. **KAM share code.** Add `share_code` (Scheme B) computed at parse time, the unique column/index, and `GET /v1/messages/{code}` (`API-MS-3`).
3. **KAM public URL.** Add `public_url` to `kam.yml` config (`API-MS-5`).
4. **KAMmon config.** Add `hostaddress` to `kammon.yml` and `internal/config` (`MON-MS-7`).
5. **KAMmon summary page.** `/{code}` route, decode → fetch from KAM, resolve route via the store's adverts (reuse `hopRoute`), compute direction/distance, render page + GeoJSON (`MON-MS-1..6, 8..11`).
6. **Channels link.** Add the per-row summary link (`MON-MS-11`).
7. **Starlark capability.** Add `message_url`/`message["share_url"]` to the runtime and the message dict (`API-AU-6`).
8. **Docs.** Refresh `docs/kam-api/FeatureKamApi.md`, `requirements/MessageSummary.md` (extract the table above), `DECISIONS.md` (D65–D68), `PLAN.md`, and the kamstack pairing note for the two base-URL keys.

## 13. Tests

- KAMmon route map: a gap badge counts the nodes it skipped and sits halfway along the segment, a route without skipped nodes draws none, an unlocated sender adds the explanatory note, and each leg's `Hops` equals the hops it covers (`MON-MS-13..15`).
- KAMmon audit: one summary visit writes one `message.view` record with the code and channel, a guest is recorded as `Guest`, no message text enters it, and the loading, refused and pruned states write none (`MON-MS-16`, `MON-AT-30`).

- KAM: `hop_stations` present in the message read and single-message endpoint; `share_code` computed, persisted, unique, and looked up; no key material in any response; routes read SQLite only.
- KAMmon config: `hostaddress` accepted/validated/normalized; empty is allowed.
- Route resolution: hop stations matched against located nodes, empty/unlocated hops skipped, base appended; reuse of `hopRoute` semantics pinned by test.
- Direction/distance: haversine and bearing against fixed coordinates; skipped-node legs; fewer-than-two-located-nodes note.
- Access: viewer allow-list and admin; hidden text never in the page source for a viewer.
- Escaping: a sender/body with HTML stays escaped (rule 5); names never become `template.HTML`.
- Starlark: `message_url` returns the expected URL when `public_url` is set and empty otherwise.

## 14. Open questions

- **Code scheme final choice.** Confirm Scheme B (content-derived) vs Scheme A (id-encoded) — Scheme B is required for the Starlark capability, but if that capability is deferred, Scheme A is simpler. Also settle the exact code alphabet/length.
- **Single-message endpoint shape.** `GET /v1/channels/{name}/messages/{id}` vs a global `GET /v1/messages/{code}` (or both).
- **Sender position.** The sender's position is generally unknown (only `public_key_prefix` is stored, not a full public key). Confirm whether the sender is drawn only when it matches a located node (like D59) or omitted from the map when unknown; the recommended default is "drawn only when located, otherwise listed".
- **`/{code}` vs fixed routes.** The root single-segment route must not shadow `/login`, `/traffic`, `/adverts`, `/channels`, `/rooms`, `/automations`, `/web-users`, `/audit`, `/static/`, `/ui/…`. Confirm the fixed set always wins and the code alphabet avoids those literals.
- **Base-URL duplication.** Whether kamstack's installer/`doctor` enforces `hostaddress == public_url`, or it is documented operator responsibility only.
- **Demo data.** Whether the `-demo` fake KAM and fixtures grow hop-station/GPS samples for the summary page, and whether demo mode ships the page.
