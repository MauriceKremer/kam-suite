# Research: Repeater Quality Features and What Fits KAM

| | |
|---|---|
| Question | What quality features come with MeshCore repeaters (regional filtering, loop protection, collision control), and which of them fit a KAM-hosted repeater? |
| Verified on | 2026-12-30, against `meshcore-dev/MeshCore` `docs/cli_commands.md` (main), the local MeshCore snapshot at `/Users/maurice/git/MeshCore` (v1.16.0), and KAM's own source (`kam/internal/mesh/`, `kam/internal/kiss/`, `kam/internal/models/rooms.go`) |
| Result | The MeshCore **repeater firmware role** ships real quality features: regional scoping, loop detection, collision-avoidance delays, hop limits and a duty-cycle budget. KAM already owns several of the seams (region keys, dedup, duty-cycle TxScheduler). A KAM-hosted repeater would reuse those and add the forwarding logic the KISS modem does not have. Hardware-level settings (interference threshold, CAD, RX gain, power saving) belong to the modem firmware, not KAM. |

## Correction to the earlier note

An earlier version of this file claimed the firmware is a "plain repeater with
no filtering" and that regional filtering is application-layer only. That is
wrong. The official CLI reference lists region management, loop detection,
retransmit delays and hop limits as first-class repeater settings. This file
replaces that claim.

## What the MeshCore repeater firmware actually offers

From `docs/cli_commands.md` (meshcore-dev/MeshCore, main):

| Feature | CLI | What it does |
|---|---|---|
| Repeater role toggle | `set repeat on/off` | Enables/disables forwarding. Default on for repeater, off for room server. |
| Regional scoping | `region allowf` / `region denyf`, `region home` | Names regions, allows or denies flooding per region, up to 8 levels deep. Wildcard `*` covers unscoped packets. |
| Unscoped flood cap | `set flood.max.unscoped <n>` | Limits how far packets *without* a region scope propagate, so a noisy neighbour cannot flood a local region. |
| Loop detection | `set loop.detect off/minimal/moderate/strict` | Drops flood packets whose own path hash already appears too many times. Added to stop a single bad node causing a storm. |
| Flood hop limit | `set flood.max <n>` | Hard cap on flood forwarding hops (default 64). |
| Advert hop limit | `set flood.max.advert <n>` | Cap on advert flooding (default 8). |
| Collision delay (flood) | `set txdelay <f>` | Random retransmit window so nearby repeaters do not all fire at once. |
| Collision delay (direct) | `set direct.txdelay <f>` | Same window for routed traffic. |
| Signal-strength delay | `set rxdelay <b>` (experimental) | Weak-signal packets queued behind strong-signal ones, cutting redundant retransmits. |
| Duty cycle | `set dutycycle <pct>` (v1.15+), older `set af <f>` | Caps airtime per hour. Default 50%; EU 868 MHz needs 10%. |
| Interference threshold | `set int.thresh <db>` | Treats the channel as busy above a noise level. |
| Channel activity detection | `set cad on/off` | Hardware scan before transmitting; defers if busy. |
| Power saving | `powersaving on/off` | Sleep between transmissions (repeater only). |
| Neighbour table | `neighbors`, `neighbor.remove` | See and prune nearby repeaters heard via zero-hop adverts. |

Two of these are **hardware/radio** settings the repeater firmware owns directly:
`int.thresh`, `cad`, `radio.rxgain`, `agc.reset.interval`, `powersaving`. They
control the radio chip and the board, not the forwarding decision.

## Which features fit a KAM-hosted repeater

KAM is a KISS host, not the repeater firmware. It sees every demodulated packet
(the KISS modem is a dumb TNC with no routing — see
[kam-as-repeater.md](kam-as-repeater.md)) and it owns one transmit scheduler.
So the split is:

**Fits KAM (forwarding logic KAM can own):**

| Feature | Why it fits | KAM seam that exists today |
|---|---|---|
| Repeat on/off | The `kam.yml` toggle the whole feature hangs on. | New `mesh.repeater` block; nothing yet. |
| Regional scoping | KAM already derives region keys and transport codes. | `mesh.RegionKey`, `mesh/scope.go`, `MeshConfig.Regions` / `DefaultScope`. |
| Loop detection | KAM already hashes packets the same way MeshCore does. | `kiss/dedup.go` (SHA-256, 8 bytes, path excluded). Needs a path-hash count check on top. |
| Collision delay | KAM's TxScheduler already orders by priority and gates on airtime. | `kiss/scheduler.go`; needs a random delay window for repeats. |
| Duty cycle | KAM already caps airtime for deferrable traffic. | `MeshConfig.DutyCyclePercent` (default 10%). |
| Hop limit | KAM parses the path; it can count hops before re-emitting. | `mesh.Parse` path handling. |

**Does not fit KAM (hardware/radio settings the modem firmware owns):**

| Feature | Why it does not fit |
|---|---|
| `int.thresh`, `cad`, `radio.rxgain`, `agc.reset.interval` | These tune the radio chip and board. KAM talks KISS over serial; it cannot reach the chip's gain or CAD. They stay in the modem's own config. |
| `powersaving` | Board sleep between transmissions. A hardware concern, not a forwarding decision. |
| `neighbors` table | A repeater-firmware command. KAM can *observe* adverts and report neighbours, but it does not manage the firmware's neighbour table. |

## What kam.yml would need

The smallest honest set, reusing what KAM already has:

```yaml
mesh:
  # existing, already in kam.yml:
  #   path_hash_size: 1
  #   default_scope: "#europe"
  #   regions: ["#europe", "#nl"]
  #   duty_cycle_percent: 10

  # new, for the repeater role:
  repeater:
    enabled: false        # the on/off toggle
    # loop_detect: moderate   # optional; KAM already dedups, this adds path-hash counting
    # txdelay: 0.5            # optional; collision-avoidance window for repeats
```

`enabled` is the only required new field. Region scoping, duty cycle and dedup
already exist and a repeater would reuse them. `loop_detect` and `txdelay` are
optional refinements that mirror the firmware's own knobs.

## Summary

The MeshCore repeater role is not a plain mirror — it has regional scoping,
loop detection, collision delays and hop limits. A KAM-hosted repeater reuses
KAM's existing region keys, dedup and duty-cycle scheduler, and adds the
forwarding logic plus an `enabled` toggle. The hardware-level radio settings
stay with the modem firmware; KAM cannot and should not own them.

## References

| Source | Note |
|---|---|
| `meshcore-dev/MeshCore` `docs/cli_commands.md` (main) | Region management, loop detection, txdelay/direct.txdelay/rxdelay, dutycycle/af, flood.max, repeat toggle, int.thresh, cad, powersaving, neighbors. |
| `/Users/maurice/git/MeshCore/src/Mesh.cpp` | `allowPacketForward`, `hasSeen`, path-hash matching, `getRetransmitDelay` — the forwarding logic a repeater runs. |
| `kam/internal/mesh/scope.go` | `RegionKey`, transport codes — KAM already derives region keys. |
| `kam/internal/models/rooms.go` | `MeshConfig` with `Regions`, `DefaultScope`, `DutyCyclePercent`, `PathHashSize`. |
| `kam/internal/kiss/dedup.go` | SHA-256 8-byte dedup, same identity as MeshCore `calculatePacketHash`. |
| `kam/internal/kiss/scheduler.go` | `TxPriority` classes and airtime-gated scheduling. |
| [kam-as-repeater.md](kam-as-repeater.md) | The KISS modem has no routing; KAM-as-repeater is a new KAM feature, not a firmware toggle. |
