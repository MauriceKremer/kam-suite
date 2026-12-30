# Can KAM act as a MeshCore radio repeater?

**Questions investigated:**

| Question | Verified on | Result |
|----------|-------------|--------|
| Does the MeshCore firmware have an official "repeater" role? | `meshcore-dev/MeshCore` main `0ec908371c9e3e6c9244edff323990cfcf794a88`, `/Users/maurice/git/MeshCore` (snapshot v1.16.0) | Yes — separate firmware build `examples/simple_repeater`; but the same Mesh base code handles routing for client, repeater, room-server, and sensor roles. The `simple_repeater` example is a distinct flash image from the companion/client firmware, though they share the same `Mesh::routeRecvPacket`/`Dispatch` core logic for flood forwarding and loop detection. |
| Does the KISS modem firmware already rebroadcast before handing packets to the host? | `examples/kiss_modem/main.cpp`, `examples/kiss_modem/KissModem.cpp`, `/Users/maurice/git/MeshCore/examples/kiss_modem/*` (snapshot v1.16.0) | **No.** The KISS modem firmware has zero Mesh/Dispatcher routing logic. It is a raw TNC: every packet the radio demodulates goes to the host (`pollRadioRx` → `modem->onPacketReceived` → `queueFrame(KISS_CMD_DATA, packet, len)`). There is no dedup, no path handling, no rebroadcast at the firmware layer. The KISS spec (K3MC/KA9Q "KISS TNC: A simple Host-to-TNC communications protocol", KA9Q 1997) describes a dumb pipe: all frames received on the channel are passed to the host for processing. |
| How would this fit in KAM's seams? (`kam.yml` struct, ingestion path, TxScheduler priority/airtime, loop prevention, channel keys) | `kam/docs/SYSTEM_DESIGN.md`, `kam/internal/models/rooms.go`, `kam/internal/kiss/scheduler.go`, `kam/internal/kiss/dedup.go`, `kam/internal/kiss/kiss_router.go`, `kam/internal/mesh/packet.go` | The capability requires new seams. KAM already has raw packet access from the KISS reader (all packets, including not-addressed to it), parsing with path support, SHA-256-based dedup (same key as MeshCore's `calculatePacketHash` on payload+payload type, 8 bytes), and a duty-cycle-gated TxScheduler. What's missing: a repeatable priority class in the scheduler, an identity hash for appending to flood paths (KAM has room identities but no node-level identity; could use the modem's own identity from `GetIdentity` 0x01), and a "repeater" config block. The KISS firmware does not rebroadcast — it trusts the host entirely. |
| Cost/benefit facts: dedicated repeater device vs KAM-hosted repeater (airtime, half-duplex, scanning) | `src/Dispatcher.cpp` (TX budget), `examples/kiss_modem/main.cpp`, `/Users/maurice/git/MeshCore/docs/faq.md`, `docs/cli_commands.md`, `/Users/maurice/git/MeshCore/src/helpers/AdvertDataHelpers.h` | A dedicated repeater device shares the same half-duplex radio constraint as KAM (while transmitting, reception is blocked). The firmware applies a 1 hour duty-cycle window with an airtime factor of 1.0 → 50% duty cycle on all transmissions (including retransmits). The reader has no address filtering; it receives every packet the radio hears. KAM already shares this limitation with its single radio; adding repeater semantics would simply share that airtime budget between room traffic and repeats. |

## What this means for KAM

The capability **does not** exist in current firmware — the KISS modem has no routing, no dedup, and no rebroadcast. But MeshCore already provides the same flood/relay logic as the companion's `allowPacketForward` (toggling on/off the client-repeat flag). A KAM-hosted repeater is therefore a **new** feature: it does not require a firmware toggle but needs implementation of path appending and re-emit under duty-cycle limits.

### Smallest viable design

1. Add a `repeater:` block in `kam.yml` (or `mesh.repeater_enabled: true`) to KAM config; persist via `kiss.MarkSeen(raw)` for the first transmitted packet.
2. In `internal/kiss/scheduler.go`, add a new `TxPriorityRepeat` constant (between `TxPriorityPush` and `TxPriorityAdvert`, default 0 for path hash, random 0..5*t retransmit delay where t=airtime*tx_delay_factor).
3. Hook the KISS reader to queue packets for repeat **before** dedup drop; use `mesh.Parse` on the raw packet; if parse succeeds and loop-check (`CheckInTransit`) passes, build a new packet with path length +1 (own identity hash appended), then call `Manager.TxChan()` to push.
4. Use the modem's own identity as KAM's repeater identity (via `GetIdentity` 0x01 constant in firmware; read via the existing serial interface). This avoids creating a new node-level key file.
5. Apply the duty-cycle budget to repeat transmissions, since the radio is shared.

### Design notes / caveats

- **No channel keys needed**: Repeater forwards group packets as ciphertext without decryption. KAM's `mesh.Parse` already routes group traffic without decrypt first.
- **Loop prevention exists**: KAM's `dedup.go` uses SHA256(payload type | payload) → 8 bytes, same key as MeshCore. Echoed copies are dropped before dispatch.
- **Half-duplex**: During KAM's transmit, the modem cannot receive (main loop: `if (!modem->isActuallyTransmitting() && !modem->isHostOutputBackedUp())`). This is true for any radio on a single front-end.
- **Direct packet forwarding**: A proper repeater relays direct packets only when its own hash appears first in the path. KAM currently ignores direct traffic not addressed to its rooms; implementing repeat requires matching this `Mesh::routeRecvPacket` logic before dispatch.
- **KAM already sees all overheard packets**: The KISS reader passes every demodulated packet (including floods not addressed to any node) to the host, so input is complete.
- **No firmware change required**: The KISS firmware is a dumb TNC — it hands everything to KAM and trusts KAM. A repeater implementation in KAM is therefore purely software.
- **Advert cadence**: Defaults from CLI docs list 47 hours for flood adverts (repeater mode); code default `flood_advert_interval` is 47h; FAQ notes 12h. Use the firmware's 47h default to keep parity.

## References

| Source | Note |
|--------|------|
| `meshcore-dev/MeshCore` main `0ec908371c9e3e6c9244edff323990cfcf794a88`, `/Users/maurice/git/MeshCore` (snapshot v1.16.0) | KISS firmware has no Mesh instance; pollRadioRx queues raw packets via `queueFrame(KISS_CMD_DATA, packet, len)` with no dedup or path handling. Repeater example is separate flash image but shares base routing logic in `Mesh::routeRecvPacket` and `Dispatch`. |
| `/Users/maurice/git/MeshCore/examples/kiss_modem/main.cpp`, `KissModem.cpp:504-509` | KISS modem receives every packet (`pollRadioRx` → `onPacketReceived`) and queues it as KISS data; no routing or rebroadcast. |
| `/Users/maurice/git/MeshCore/examples/simple_repeater/MyMesh.cpp:562-583`, `Mesh.cpp:344-356` | Flood forwarding gated by `allowPacketForward` and hop limits; append own hash to path, random 0..5*t retransmit delay. |
| `https://www.ax25.net/kiss.aspx` | KISS TNC spec (K3MC/KA9Q 1997): dumb pipe, all frames passed to host. |
| `kam/internal/kiss/dedup.go`, `internal/kiss/scheduler.go`, `docs/SYSTEM_DESIGN.md:284-290` | KAM already has the seams: raw packet access, SHA256 dedup (same key as firmware), duty-cycle-gated TxScheduler. Requires repeat priority and identity hash for append; no existing config field or repeater hook. |
| `docs/FeatureRoomServer.md:76` | Flood advert cadence default 47h; loop detection minimal; repeats cap at 8 hops (same as firmware). |
