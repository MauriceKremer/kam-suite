# Research: MeshCore KISS modem commands and what KAM should build next

| | |
|---|---|
| Question | Which modem commands does the MeshCore KISS firmware offer, which of them does KAM implement, and which are worth building? |
| Verified on | 2026-12-12, against MeshCore `main` at `0ec9083` (2026-12-10): `examples/kiss_modem/KissModem.h`, `KissModem.cpp`, `main.cpp` and `docs/kiss_modem_protocol.md` |
| Result | Upstream is at firmware version **2** and KAM's reference doc ([FeatureKissModem.md](../FeatureKissModem.md)) predates it: seven sub-commands are missing (`0x1B`-`0x21`), plus one error code (`0x08` Unsupported) that KAM currently reports as a 502. Only two items are worth building without a feature pulling them: the `0x08` mapping and `GetCapabilities`. |

## Summary

The command surface is still one page. `0x01`-`0x1A` are exactly as
[FeatureKissModem.md §2.3](../FeatureKissModem.md) describes them; nothing was
removed or renumbered, and the framing, the `|0x80` response convention and the
error table up to `0x07` are unchanged. Everything new sits at the end of the
`SetHardware` range, added for boards that can control their own analog front
end:

| Sub | Command | Response | Data |
|---|---|---|---|
| `0x1B` | GetCapabilities | `0x9B` | uint32 LE feature bits |
| `0x1C` | SetAgcResetInterval | `0x9D` | u16 LE seconds |
| `0x1D` | GetAgcResetInterval | `0x9D` | u16 LE seconds |
| `0x1E` | SetFemState | `0x9F` | apply mask, value mask |
| `0x1F` | GetFemState | `0x9F` | cap mask, value mask |
| `0x20` | SetRxBoostedGain | `0xA1` | 0 = power-saving, 1 = boosted |
| `0x21` | GetRxBoostedGain | `0xA1` | 0/1 |

`KISS_FIRMWARE_VERSION` is now `2`. That matters because of what it unlocks:
`GetCapabilities` is the supported way to find out what a board can do, and it
makes the doc's existing advice — send an unknown sub-command and watch for
`UnknownCmd` — obsolete. The protocol document says it outright: "Hosts should
probe capabilities rather than infer them from the firmware version: boards
running the same version expose different hardware controls"
(`docs/kiss_modem_protocol.md`, "Capabilities").

Two smaller changes matter more than the commands themselves:

- `HW_ERR_UNSUPPORTED 0x08` exists now, with a meaning distinct from `0x03`
  NoCallback and `0x05` UnknownCmd: the command is known, this board cannot do
  it (`[KissModem.h@0ec9083]`). `SetFemState` and `SetRxBoostedGain` are the
  commands that answer it.
- The modem now declares its own TX failures. `startSendRaw` returning false
  queues `TxDone(0x00)`, and a send that overruns `1.5 x` estimated airtime is
  also reported as `TxDone(0x00)` (`[KissModem.cpp@0ec9083]` `processTx`,
  `TX_DELAY` / `TX_SENDING` cases). KAM's writer already releases the gate on
  any `TxDone`, so this is compatible — but KAM's own gate timeout formula
  (§4.5 KM-TX-2) is now a second, independent guess at the same thing.

## 1. Inventory

Status is what KAM implements today (`kam/internal/kiss/cmd_radio.go`,
`cmd_diagnostics.go`, `protocol.go`).

### Standard KISS parameters — all implemented

| Type | Command | Status |
|---|---|---|
| `0x00` | Data | implemented (writer + gate) |
| `0x01` | TXDELAY | implemented (`SetTxDelay`) |
| `0x02` | Persistence | implemented (`SetPersistence`) |
| `0x03` | SlotTime | implemented (`SetSlotTime`) |
| `0x04` | TXtail | implemented, not exposed as config (G9 still holds: `_txtail` is stored at `[KissModem.cpp]` line 311 and never read in `processTx`) |
| `0x05` | FullDuplex | implemented (`SetFullDuplex`) |
| `0xFF` | Return | no-op in firmware, ignored by KAM |

### `SetHardware` sub-commands

| Sub | Command | KAM | Note |
|---|---|---|---|
| `0x01` | GetIdentity | constants only | deferred |
| `0x02` | GetRandom | constants only | deferred |
| `0x03` | VerifySignature | constants only | deferred |
| `0x04` | SignData | constants only | deferred |
| `0x05` | EncryptData | constants only | deferred |
| `0x06` | DecryptData | constants only | deferred |
| `0x07` | KeyExchange | constants only | deferred |
| `0x08` | Hash | constants only | deferred |
| `0x09` | SetRadio | implemented | |
| `0x0A` | SetTxPower | implemented | |
| `0x0B` | GetRadio | implemented | host cache (G2 still holds) |
| `0x0C` | GetTxPower | implemented | host cache |
| `0x0D` | GetCurrentRssi | implemented | |
| `0x0E` | IsChannelBusy | implemented | |
| `0x0F` | GetAirtime | implemented | |
| `0x10` | GetNoiseFloor | implemented | |
| `0x11` | GetVersion | implemented | now answers `2` |
| `0x12` | GetStats | implemented | |
| `0x13` | GetBattery | implemented | |
| `0x14` | GetMCUTemp | implemented | |
| `0x15` | GetSensors | implemented (raw CayenneLPP) | |
| `0x16` | GetDeviceName | implemented | |
| `0x17` | Ping | implemented | |
| `0x18` | Reboot | constants only | deferred |
| `0x19` | SetSignalReport | implemented | replies `0x9A`, as documented |
| `0x1A` | GetSignalReport | implemented | |
| `0x1B` | GetCapabilities | **missing** | new |
| `0x1C` | SetAgcResetInterval | **missing** | new |
| `0x1D` | GetAgcResetInterval | **missing** | new |
| `0x1E` | SetFemState | **missing** | new |
| `0x1F` | GetFemState | **missing** | new |
| `0x20` | SetRxBoostedGain | **missing** | new |
| `0x21` | GetRxBoostedGain | **missing** | new |

### Events and error codes

`TxDone 0xF8`, `RxMeta 0xF9`, `OK 0xF0` and `Error 0xF1` are unchanged. Error
codes `0x01`-`0x07` are unchanged; `0x08` Unsupported is new and missing from
`kam/internal/kiss/protocol.go`.

### New command semantics

- **Capabilities** — `06 1B` → `06 9B <u32 LE>`. Bit 0 (AGC reset control) is
  always set (`handleGetCapabilities` starts from `HW_CAP_AGC_RESET`). Bit 1 =
  FEM RX gain, bit 2 = FEM TX gain, bit 3 = radio-chip boosted RX gain. Reserved
  bits are zero. A board on firmware 1 answers `UnknownCmd`, which is the same
  answer KAM already treats as unsupported.
- **AGC reset interval** — `06 1C <u16 LE secs>` → `06 9D <u16 LE effective>`.
  `0` disables. Above `1020` is `InvalidParam`. The value is rounded **down** to
  a multiple of 4, so 1-3 disable the reset. Not persisted; the default is 32 s.
  KAM's doc still says a fixed 30 s AGC reset (G10).
- **FEM state** — `06 1E <apply> <value>` → `06 9F <caps> <values>`. Bit 0 RX
  gain, bit 1 TX gain. Any apply bit outside the board's capability mask is
  `Unsupported` and nothing changes. Applied state is read back, so a mismatch
  means the change did not take. A request that arrives during a TX waits for
  `TxDone`; up to four queue, beyond that `TxBusy`. Not persisted.
- **RX boosted gain** — `06 20 <00|01>` → `06 A1 <00|01>`. Answered with the
  value read back from the radio. `Unsupported` when the driver has no such
  control (SX127x, STM32WLx and the like). `TxBusy` while a packet is on air or
  host output is backed up, because applying it may drop the radio to standby.
  Not persisted.

## 2. Corrections for FeatureKissModem.md

1. **§2.3 table is incomplete.** Add `0x1B`-`0x21` with the data layouts above.
   The `Deferred` tier stays as it is for `0x01`-`0x08` and `0x18`.
2. **§2.3, feature detection.** "the single firmware version value
   (`KISS_FIRMWARE_VERSION 1`) cannot be used for feature detection" is stale:
   the value is `2`, and `GetCapabilities` is the supported probe. The
   unknown-sub-command trick still works against firmware 1 but should be
   described as the legacy fallback.
3. **§2.4 error table** is missing `0x08 Unsupported`. This is the one that
   bites today: `ModemError.Is` (`cmd_radio.go:35`) and `modemUnsupportedReason`
   (`node/modem.go:430`) both switch on `0x03` and `0x05` only, so a board
   answering `Unsupported` produces `ModemErrorRejected` / 502 instead of
   `supported:false`. Any KAM caller that probes an optional command gets a red
   error for a normal "this board can't".
4. **G10** ("the driver zeroes its noise floor after begin and after every AGC
   reset (every 30 s when idle)") now reads 32 s by default, settable through
   `0x1C`. The "0 means not calibrated" reading is unchanged.
5. **§4.5 KM-TX-2** should note that the firmware reports its own TX timeout as
   `TxDone(0x00)` at `1.5 x` estimated airtime. KAM's gate formula stays as a
   backstop for a modem that stops answering, but the doc should say the modem
   is the first line of defence now.
6. **Reference stamp.** `Reference firmware: MeshCore main, files read
   2026-10-10` needs the new SHA and date.

## 3. Capability candidates

### (a) Build now — small, no new feature needed

**`0x08` Unsupported mapping.** `MODEM_ERROR_UNSUPPORTED = 0x08` in
`protocol.go`, a case in `ModemError.Is` returning `ErrUnsupported` alongside
`0x03`/`0x05`, and a `"Unsupported"` case in `modemUnsupportedReason`. Without
it, the two new gain commands are unusable from the query endpoint: the honest
board answer becomes an error. Cost: a handful of lines, plus extending
`TestUnsupportedModemErrorsMatchSentinel`. Risk: none — the code is currently
unmapped, so no behaviour changes for existing commands.

**GetCapabilities.** One typed method, one more allowlisted query command, one
`uint32` in the refresh batch and the snapshot. Consumer: the modem status page
and the startup sequence, which can then stop guessing per board. Once it is in,
KAM knows whether `radio.agc_reset_interval_s` or `radio.rx_boosted_gain` would
even be sendable, so this is the prerequisite for everything in (b). Cost: the
existing `exchange` + a 4-byte decoder + golden test, matching `GetStats`. Risk:
low. Firmware 1 answers `UnknownCmd`, which the query endpoint already renders
as `supported:false`.

### (b) Only with the feature that needs it

**SetAgcResetInterval / GetAgcResetInterval.** Would need a `radio:` config key
and a re-send after every reset detected by the 30 s probe (the setting is not
persisted). What it buys: a node that does not periodically blank its noise
floor, so `GetNoiseFloor` readings stay meaningful. KAM uses the noise floor for
display only. No consumer today; build it when someone complains that the
reported noise floor is unreliable.

**SetRxBoostedGain / GetRxBoostedGain.** A config key `radio.rx_boosted_gain`
plus a capability check. Real value for a fixed node with a marginal antenna;
nothing in the room server or Starlark changes either way. Defer until an
operator asks. Note the `TxBusy` retry requirement and that applying it can drop
a packet being received.

**SetFemState / GetFemState.** Board-specific analog front end. There is no way
for KAM to choose a sensible default — the FEM is either board-managed or an
operator decision — and no consumer. Leave out.

### (c) Do not build

**Crypto block (`0x01`-`0x08`).** KAM has no crypto in the radio path: rooms use
MeshCore group text as the modem sends it, and identities live in the firmware.
Wiring `SignData`/`EncryptData` through would put a signing oracle on KAM's
local, unauthenticated REST API for no feature. Keep the constants, add no
methods.

**Reboot (`0x18`).** The link drops by design; recovering it means running the
startup probe again, and systemd already owns process restarts. An operator who
wants a reboot has a power switch. Not worth a restart path inside KAM.

**KISS v2 / port handling.** Firmware ignores non-zero ports; KAM ignores
non-zero ports. Nothing to do.

## Not verified

- No hardware run. The Heltec V3 from the original doc answers `06 1B` with
  either `9B <caps>` (firmware 2) or `F1 05` (firmware 1); one frame settles
  which firmware the test unit is on and whether §3(b) is testable at all.
- Whether any board KAM users actually run sets capability bits 1-3. The
  protocol document names RAK3401 as reporting none; nothing else was checked.
- `KissModem.cpp` behaviour while the host output queue is full for the FEM and
  RX-gain paths is read from source, not exercised.
- The firmware's own `1.5 x` TX timeout was not compared against KAM's gate
  formula on a real transmission budget.
