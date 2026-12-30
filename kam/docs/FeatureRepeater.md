# FeatureRepeater: MeshCore Repeater Mode

## Overview

KAM can act as a MeshCore repeater, forwarding flood packets it hears to extend mesh coverage. This feature is disabled by default and must be explicitly enabled in `kam.yml`.

## Configuration

Add a `repeater` block to `kam.yml`:

```yaml
repeater:
  enabled: true
  loop_detect: moderate        # off|minimal|moderate|strict
  flood_max: 64                 # 0-64, max hops for flood packets
  flood_max_advert: 8           # 0-64, separate hop limit for adverts
  txdelay: 0.5                  # 0-2 seconds, random delay before retransmission
```

### Fields

- **enabled**: Turn repeater mode on or off. Default: `false`.
- **loop_detect**: Loop detection strictness. Default: `"moderate"`.
  - `off`: No loop detection, forward all flood packets.
  - `minimal`: Reject only after 4+ path matches (1-byte hashes), 2+ (2-byte), or 1+ (3-byte).
  - `moderate`: Reject after 1+ path matches (all hash sizes).
  - `strict`: Reject after 1+ path matches (all hash sizes), same as moderate.
- **flood_max**: Maximum hop count for flood packets. Packets with hop count ≥ this value are not forwarded. Default: `64`.
- **flood_max_advert**: Maximum hop count for advert packets. Separate limit for adverts. Default: `8`.
- **txdelay**: Random delay (0-2 seconds) before retransmitting to avoid collisions. Default: `0.5`.

## Behavior

When enabled, KAM:

1. Receives flood packets via the radio.
2. Checks if the packet should be forwarded:
   - Rejects if hop count exceeds `flood_max` (or `flood_max_advert` for adverts).
   - Rejects if loop detection finds the repeater's own hash in the path (based on `loop_detect` mode).
3. Appends its own hash to the packet path.
4. Submits the packet to the transmit scheduler with `TxPriorityRepeat` priority.
5. Waits for a random delay (0-2 seconds based on `txdelay`) before retransmitting.

## Identity

The repeater generates a random 1-byte identity hash at startup. This hash is appended to forwarded packets and used for loop detection. The hash is not persisted; it changes on every restart.

## Integration

The repeater integrates with KAM's existing components:

- **Transmit scheduler**: Repeater packets use `TxPriorityRepeat`, which is deferrable and waits for duty-cycle budget like pushes and adverts.
- **Dedup cache**: Duplicate packets are dropped before repeater forwarding, so the repeater never re-emits packets it has already seen.
- **Duty cycle**: Repeater forwarding respects the duty-cycle budget configured in the `mesh` block.

## Limitations

- **Single identity**: The repeater has one identity hash that changes on restart. This is intentional for a minimal implementation; persistent identities would require storing the hash in `kam.yml` or a separate file.
- **No region filtering**: The repeater forwards all flood packets regardless of region. Region-aware forwarding would require integration with the mesh region system.
- **No selective forwarding**: All flood packets are forwarded if they pass loop detection and hop limits. There is no filtering by channel, sender, or content.

## Testing

The repeater feature is tested in:

- `internal/models/repeater_test.go`: Configuration validation and YAML round-trip.
- `internal/mesh/repeater_test.go`: Loop detection modes, hop cap checks, and path hash appending.

## Requirements

- KAM-REP-001: Repeater can be enabled/disabled via `kam.yml`.
- KAM-REP-002: Repeater forwards flood packets with loop detection.
- KAM-REP-003: Repeater respects duty-cycle budget.
- KAM-REP-004: Repeater never re-emits duplicate packets.
