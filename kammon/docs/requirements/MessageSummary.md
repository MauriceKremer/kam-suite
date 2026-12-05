# KAMmon: Message Summary Page

One channel message gets its own page at `/{code}`: the message, a map of the
route it took through the mesh, and the direction and distance between the
nodes on that route. The code is short enough to send over the air, so an
operator can share a message instead of retyping it.

## What the page shows

| Area | Content |
|---|---|
| Header | Channel name, sender, received time with date, hop count. |
| Share link | The absolute `{base_url}/{code}` URL with a copy control, rendered from `hostaddress`. |
| Message | The body text, escaped. |
| Route map | MapLibre on Positron, the same surface as `/adverts` (D57). Draws the resolved route as one GeoJSON `LineString` from sender through located hops to the base node, with node dots and no clustering. |
| Route list | One row per node in travel order: nickname or hash prefix when unnamed, whether it advertised a position, and the leg to the next located node. |
| Skipped nodes | Listed with "No position", left out of every distance and direction leg. |
| Footnote | The path follows hop hashes through nodes that advertised a position; hashes can collide, so the path is probable, not proven; nodes without a position are listed but not measured. |

Direction and distance are computed server-side between consecutive located
nodes only. Distance is the haversine great-circle value in km, rounded. Direction
is the initial bearing, 0–360°, shown as a compass point plus degrees and labelled
"bearing" — the packet travels, the node does not. A leg is measured across the
next located node, never through a skipped one; with fewer than two positioned
nodes the page says so instead of inventing a value.

The map marks a segment that skips unlocated nodes with a midpoint badge carrying
the count, and says in words when the sender itself has no position (the table
still starts with the sender). Each leg also shows `Hops`: `1` between
neighbouring located nodes, `3` for a leg that skipped two relays, matching the
badge's `2`.

## The code

The code is content-derived: SHA-256 over length-prefixed channel, sender, body,
timestamp, hop stations and key prefix, truncated to eight bytes base64url. The
router computes it at parse time, so it exists before the async writer assigns
the SQLite id; that is what lets a Starlark reply carry the link. It is stored in
`group_texts.share_code` (not unique-enforced — byte-identical messages may share
a code) and resolved through KAM's `GET /v1/messages/{code}`. It is a link token,
never a secret.

An id-encoded code was the alternative and is simpler, but a script cannot build
it: automation runs before persistence, so the id is unknown at script time.

## The base URL lives in two places

KAMmon renders the page, so it needs `hostaddress` in `kammon.yml`. KAM builds
the reply link, so it needs `public_url` in `kam.yml`, worded neutrally because
KAM never mentions KAMmon. The two must be equal. Keeping them equal is a
kamstack concern, the same one-way relationship as `kam_monitor_url` pointing the
other way.

## KAM side

`GET /v1/channels/{name}/messages` exposes `hop_stations` (hex path hashes in path
order, `[]` when none), `GET /v1/messages/{code}` returns one stored group text
with them, and the Starlark message dict gains `message["share_url"]`, empty when
`public_url` is unset and without any I/O. Route resolution reuses the adverts
map's rules (D59, D64): each hop hash is matched against a located node's
public-key prefix, empty and unlocated hops are skipped, the base node ends the
path. No position is estimated. The summary read is on-demand from KAM and never
enters the store, so memory stays bounded.

## Visibility

The page is a read of channel text, so it follows the existing rule: an admin sees
every message, a viewer only those KAM marks `viewable` (D70). With `guest_access`
on, an anonymous visitor may open `/{code}` and its live partial as the built-in
viewer; with it off, a session is required. A visit that actually shows a message
writes one `message.view` audit record (MON-AT-30, D72) — the loading, refused and
pruned states write none. SNR and RSSI stay off the page (D19): they describe the
hop to KAM, not the sender.

## Requirements

| ID | Requirement |
|---|---|
| MON-MS-1 | `GET /{code}` serves one message's summary page, resolving the code through KAM. |
| MON-MS-2 | The code is short, URL-safe and unambiguous; a malformed or unknown code gets a clear "message not found", a pruned message says it aged out. |
| MON-MS-3 | The page shows channel, sender, body, received time with date and hop count. Text is escaped. |
| MON-MS-4 | The route is drawn on the MapLibre Positron map as one LineString with node dots. |
| MON-MS-5 | Each pair of consecutive located nodes shows distance in km and direction as bearing. |
| MON-MS-6 | A node without an advertised position is listed but skipped for every leg; no coordinate is estimated. |
| MON-MS-7 | `hostaddress` in `kammon.yml` sets the base URL of the rendered share link; when unset the absolute link is omitted and the page says so. |
| MON-MS-8 | Served to an admin, or a viewer only for messages KAM marks `viewable`; otherwise the text and route are not shown. |
| MON-MS-9 | The page calls the path probable and positions "advertised", never "proven", "verified" or "online". |
| MON-MS-10 | The read is on-demand from KAM and never added to the store. |
| MON-MS-11 | The Channels message list links to each summary page for roles allowed to read that text. |
| MON-MS-12 | With `guest_access` on, `/{code}` and its live partial open for an anonymous visitor as the built-in viewer; KAM's `viewable` flag still governs. |
| MON-MS-13 | The map marks a segment spanning unlocated nodes with a midpoint badge carrying only a count, and draws no badge where no line exists. |
| MON-MS-14 | An unlocated sender is said in words instead of appearing to start at the first relay; the nodes table still starts with the sender. |
| MON-MS-15 | Each leg shows `Hops`, the number of radio hops it covers. |
| MON-MS-16 | A visit that shows a message writes one `message.view` audit record; loading, refused and pruned write none. |
| API-MS-1 | Channel messages expose `hop_stations` in `GET /v1/channels/{name}/messages`. |
| API-MS-2 | A read-only single-message endpoint returns one stored group text with its `hop_stations`. |
| API-MS-3 | `group_texts` gains `share_code`, computed at parse time, and the lookup `GET /v1/messages/{code}`. |
| API-MS-4 | No summary response contains key material; hop stations and share codes are identifiers, not secrets. |
| API-MS-5 | Summary routes read SQLite only and add no ingestion, radio or lock work to the route loop. |
| API-AU-6 | `message["share_url"]` returns the shareable URL for the message the script is handling, built from `public_url` and the code, empty when `public_url` is unset, no I/O. |

Decisions: D65 (share code), D66 (the two base URLs), D67 (route resolution
reuse), D68 (direction and distance), D71 (unlocated sender), D72 (audit record).
