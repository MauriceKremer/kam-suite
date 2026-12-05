# Feature: KISS Modem Command Layer

KAM's typed client for the MeshCore KISS modem: standard KISS parameters,
`SetHardware` sub-commands and unsolicited events, reached through the existing
reader, router and writer. The typed API lives in
[cmd_radio.go](../internal/kiss/cmd_radio.go). The protocol reference below was
read from the reference firmware; the hardware findings come from a Heltec V3
(firmware version 1) on 2026-10-18 and an unplug drill on 2026-11-18. One
older-firmware build is still unverified.

**Reference firmware:** MeshCore `main`, files read 2026-10-10. `examples/kiss_modem` last changed in `3b69e78` (committed 2026-07-18); `docs/kiss_modem_protocol.md` last changed in `448d1b2` (2026-09-18).

## 1. Summary

KAM talks to the modem through [kiss_reader.go](../internal/kiss/kiss_reader.go), [kiss_router.go](../internal/kiss/kiss_router.go) and [kiss_writer.go](../internal/kiss/kiss_writer.go). The typed command client covers the Tier 1 modem surface: 5 standard KISS parameters, radio configuration, TX power, signal reporting, diagnostics and unsolicited events. Crypto/identity commands and `Reboot` remain out of scope.

The implementation: the Manager and router own request tracking (one in-flight
slot, typed errors, a `Ping` barrier after a timeout), the writer paces data
frames on `TxDone`, the typed command API validates every request, startup runs
the probe sequence, and a low-rate probe detects resets and hangs.

Baseline findings addressed by this implementation:

1. **`SetRadio` success proves little.** The modem validates only the payload length. Board callbacks discard the radio driver's error codes, so an unsupported frequency or bandwidth still answers `OK` (G1).
2. **`GetRadio` and `GetTxPower` return a host-supplied cache, not RF state.** The cache is zero until the host sets it. KAM's "set then read back" check confirms an echo; it does not confirm the radio accepted the values (G2). Hardware-backed reads exist only in `GetCurrentRssi`, `GetNoiseFloor`, `IsChannelBusy` and `GetStats`.
3. **Errors could not reach a caller.** The old response registry keyed one waiter by one response code, `Set` waited only for `OK`, and `Error` (`0xF1`) was dropped. A failing command surfaced as a timeout with no reason.
4. **Data frames could be lost silently.** The modem holds one pending transmission. A second data frame was rejected with `Error/TxBusy`, and the original KAM writer neither paced writes nor handled `TxDone` (`0xF8`).
5. **`OK` is ambiguous.** `SetRadio`, `SetTxPower` and `Reboot` all answer `0xF0`, and the modem has no request IDs. A late `OK` after a timeout would be taken for the next command's reply.
6. **Serial loss and modem resets were silent.** `readLoop` returned on any serial error and nothing noticed. A modem reset clears the cache, RxMeta and KISS parameters without any announcement.

## 2. Protocol reference

All multi-byte values are little-endian. Serial is 115200 baud, 8N1, no flow control `[KISS]`.

### 2.1 Framing

Standard KISS framing: `FEND(C0) | type | data (escaped) | FEND`, with `FESC(DB)` + `TFEND(DC)` / `TFESC(DD)` escapes. The type byte is `port<<4 | command`; only port 0 is used and frames with another port are ignored. The maximum unescaped frame is 512 bytes `[KISS, KM.h]`. [Frame](../internal/kiss/kiss_writer.go) and `readLoop` already implement the escaping.

A signed byte can equal `0xC0`: an RxMeta RSSI of -64 dBm is `0xC0`, so it travels as `DB DC`. Golden tests include it.

### 2.2 Standard KISS commands (host to modem)

None has a reply. The modem ignores a frame whose data is shorter than one byte `[KM.cpp]`.

| Type | Name | Data | Default | Notes |
|---|---|---|---|---|
| `0x00` | Data | raw packet, 1-255 B | - | One pending at a time (G5) |
| `0x01` | TXDELAY | 1 B, 10 ms units | 50 (500 ms) | Wait after the channel clears, before keying up |
| `0x02` | Persistence | 1 B, 0-255 | 63 | CSMA; transmit when `random(0-255) <= P` |
| `0x03` | SlotTime | 1 B, 10 ms units | 10 (100 ms) | Wait before the next CSMA attempt |
| `0x04` | TXtail | 1 B, 10 ms units | 0 | Stored but not referenced by the TX state machine (G9) |
| `0x05` | FullDuplex | 1 B | 0 | Non-zero bypasses CSMA; transmit after TXDELAY |
| `0xFF` | Return | - | - | Ignored |

Modem to host: type `0x00` carries a received packet (raw, no metadata).

### 2.3 `SetHardware` (`0x06`) sub-commands

Frame: `FEND | 0x06 | sub-command | data | FEND`. A response is `0x06 | (sub|0x80) | data`; generic replies use `0xF0` and above. Tier is defined in KM-D1.

| Sub | Request | Request data | Response | Error codes | Tier |
|---|---|---|---|---|---|
| `0x01` | GetIdentity | - | `0x81` pubkey(32) | - | Deferred |
| `0x02` | GetRandom | len(1), 1-64 | `0x82` bytes | InvalidLength, InvalidParam | Deferred |
| `0x03` | VerifySignature | pubkey(32), sig(64), data | `0x83` 0/1 | InvalidLength | Deferred |
| `0x04` | SignData | data | `0x84` sig(64) | InvalidLength | Deferred |
| `0x05` | EncryptData | key(32), plaintext | `0x85` MAC(2), ciphertext | InvalidLength, EncryptFailed | Deferred |
| `0x06` | DecryptData | key(32), MAC(2), ciphertext | `0x86` plaintext | InvalidLength, MacFailed | Deferred |
| `0x07` | KeyExchange | remote pubkey(32) | `0x87` secret(32) | InvalidLength | Deferred |
| `0x08` | Hash | data | `0x88` SHA-256(32) | InvalidLength | Deferred |
| `0x09` | SetRadio | freq(4) Hz, bw(4) Hz, sf(1), cr(1) | `0xF0` OK | InvalidLength, NoCallback | 1 (exists) |
| `0x0A` | SetTxPower | dBm(1) | `0xF0` OK | InvalidLength, NoCallback | 1 |
| `0x0B` | GetRadio | - | `0x8B` freq, bw, sf, cr | - | 1 (exists) |
| `0x0C` | GetTxPower | - | `0x8C` dBm(1) | - | 1 |
| `0x0D` | GetCurrentRssi | - | `0x8D` int8 dBm | NoCallback | 1 |
| `0x0E` | IsChannelBusy | - | `0x8E` 0 clear / 1 busy | - | 1 |
| `0x0F` | GetAirtime | packet length(1) | `0x8F` ms(4) | InvalidLength | 1 |
| `0x10` | GetNoiseFloor | - | `0x90` int16 dBm | - | 1 |
| `0x11` | GetVersion | - | `0x91` version(1), reserved(1) | - | 1 |
| `0x12` | GetStats | - | `0x92` rx(4), tx(4), errors(4) | NoCallback | 1 |
| `0x13` | GetBattery | - | `0x93` millivolts(2) | - | 1 |
| `0x14` | GetMCUTemp | - | `0x94` int16 tenths of °C | NoCallback | 1 |
| `0x15` | GetSensors | permissions(1): `1` base, `2` location, `4` environment | `0x95` CayenneLPP (may be empty) | InvalidLength | 1 (raw) |
| `0x16` | GetDeviceName | - | `0x96` UTF-8, no terminator | - | 1 |
| `0x17` | Ping | - | `0x97` | - | 1 |
| `0x18` | Reboot | - | `0xF0` OK, then the link drops | - | Deferred |
| `0x19` | SetSignalReport | enable(1) | `0x9A` status(1) | InvalidLength | 1 |
| `0x1A` | GetSignalReport | - | `0x9A` status(1) | - | 1 |

An unknown sub-command answers `Error/UnknownCmd`. That is how a newer KAM discovers an older firmware; the single firmware version value (`KISS_FIRMWARE_VERSION 1`) cannot be used for feature detection `[KM.h]`.

### 2.4 Events and errors

| Frame | Meaning |
|---|---|
| `0x06 0xF8 result` | **TxDone.** `1` success, `0` failure. Sent once per data frame the modem accepted; retained until it can be queued, never dropped `[KISS]`. |
| `0x06 0xF9 snr rssi` | **RxMeta.** SNR as int8 x4 (0.25 dB), RSSI as int8 dBm. Follows each data frame. On by default; omitted if the data frame cannot be queued. |
| `0x06 0xF1 code` | **Error.** Codes: `01` InvalidLength, `02` InvalidParam, `03` NoCallback, `04` MacFailed, `05` UnknownCmd, `06` EncryptFailed, `07` TxBusy. |

Behaviour that the protocol document does not state, taken from the firmware source:

| # | Behaviour | Consequence for KAM |
|---|---|---|
| G1 | `SetRadio` and `SetTxPower` answer `OK` after the length check and a non-nil callback. The board callbacks (`setParams`, `setTxPower`) ignore RadioLib return codes `[KM-main, RLW]`. | `OK` means "received", not "applied". Validate in KAM (§4.2). |
| G2 | `GetRadio` and `GetTxPower` return `_config`, which starts zeroed and is only written by `SetRadio`/`SetTxPower` `[KM.cpp]`. | Zeros after boot or reset until set. A read-back is an echo. A zero `GetRadio` reveals a reset (KM-D7). |
| G3 | `Error/TxBusy` is also queued when the host-output queue is full and a frame was dropped (`_tx_busy_error_pending`) `[KM.cpp]`. | TxBusy can mean "your response or event was dropped", not only "TX busy". |
| G4 | `OK` is shared by `SetRadio`, `SetTxPower` and `Reboot`. `SetSignalReport` replies with the `GetSignalReport` code `0x9A`, not `0x99`. | Matching a reply needs the exact expected code; `OK` needs the barrier (KM-D3). |
| G5 | A data frame of length 0 or over 255 is discarded with no `Error` and no `TxDone`. A second data frame while one is pending gets `Error/TxBusy`. | Validate length before writing; otherwise the pacing gate would wait for a `TxDone` that never comes. |
| G6 | `GetSensors` with no sensors answers an empty `0x95`, not an error. `GetMCUTemp` answers `NoCallback` when the board has no reading. | Empty and `NoCallback` map to "unsupported". |
| G7 | RxMeta is enabled at boot; a reset restores that default. | Setting it explicitly at startup is cheap insurance. |
| G8 | While the radio transmits, or while host output is backed up, the main loop skips receiving `[KM-main]`. | Keep reading promptly; slow consumption loses inbound packets. |
| G9 | `TXtail` is stored (`_txtail`) but the TX state machine does not read it in the code reviewed. | The method is offered; no config key is exposed until a hardware run shows the effect. |
| G10 | The driver zeroes its noise floor after `begin` and after every AGC reset (every 30 s when idle) `[RLW, KM-main]`. | `GetNoiseFloor` = 0 means "not calibrated yet", not 0 dBm. |

### 2.5 Radio parameter limits

| Field | Wire | MeshCore documented range `[CLI, KISS]` | KAM validation |
|---|---|---|---|
| Frequency | uint32 Hz | 300-2500 MHz | 300 000 000-2 500 000 000 |
| Bandwidth | uint32 Hz | 7.8-500 kHz | 7 800-500 000 |
| Spreading factor | uint8 | 5-12 | 5-12 |
| Coding rate | uint8 | 5-8 | 5-8 |
| TX power | uint8 dBm | 1-22 | 1-22 |

The existing comment on `RadioConfig.SpreadingFactor` says 7-12, which is narrower than the protocol. The SX1262 driver itself accepts only 150-960 MHz and -9 to 22 dBm `[RL]`, and may reject other values per chip; KAM cannot tell which chip is attached, so chip-specific limits are not checked and the RSSI probe is the backstop (KM-D5).

### 2.6 Example frames

Unframed (`FEND` omitted); the sub-command byte follows `06`.

| Exchange | Bytes |
|---|---|
| Ping | `06 17` -> `06 97` |
| GetRadio | `06 0B` -> `06 8B 50 51 KM-D5 33 24 F4 00 00 07 05` |
| SetRadio 869.618 MHz, 62.5 kHz, SF7, CR5 | `06 09 50 51 KM-D5 33 24 F4 00 00 07 05` -> `06 F0` |
| SetTxPower 17 dBm | `06 0A 11` -> `06 F0` |
| TXDELAY 500 ms | `01 32` (no reply) |
| TxDone, success | `06 F8 01` |
| TxBusy | `06 F1 07` |
| RxMeta SNR +7.25 dB, RSSI -64 dBm | `06 F9 1D C0` (on the wire `06 F9 1D DB DC`) |

## 3. Design

### 3.1 Implemented state

| Area | Implemented behavior |
|---|---|---|
| Protocol | Constants are centralized in `protocol.go`; codecs validate response lengths and have golden-frame tests. |
| Request tracking | One context-aware Manager slot serializes requests; timeouts trigger a Ping barrier; the registry and hardware mutex are removed. |
| Errors | `Error` is delivered as `*ModemError` with `errors.Is` sentinels; unmatched responses are counted and dropped. |
| Control send | Control frames use a prioritized queue and complete after the writer reports the serial write. |
| Router | Routes RxMeta, TxDone, TxBusy, faults, Pong barriers and expected replies without blocking on event subscribers. |
| Writer | Sends one data frame at a time, validates 1-255 byte payloads, retries once after TxBusy and releases on TxDone or gate timeout. |
| Commands | Typed Tier 1 methods cover radio/power/signal, standard KISS parameters and diagnostics. |
| Startup | `node.New` probes the modem, applies settings, compares the modem echo and records RSSI, noise-floor and airtime readings. |
| Config | Optional `tx_power_dbm` and `csma` values are range-checked both when YAML is loaded and before programmatic commands are sent. |
| Link health | Serial read/write failures and three consecutive probe timeouts close `Manager.Done`; `Node.Run` returns an error. A 30-second probe reapplies settings after a reset. |

### 3.2 Implemented shape

```mermaid
flowchart LR
    Modem["KISS modem"] -->|"bytes"| Reader["readLoop"]
    Reader -->|"frames"| Router["routeLoop<br/>classify SetHardware frames"]
    Router -->|"RxMeta"| RxMeta["attachRxMeta (unchanged)"]
    Router -->|"response / Error"| Slot["request slot<br/>(one in flight)"]
    Router -->|"TxDone / TxBusy"| Events["modem events<br/>+ TX gate"]
    Cmd["cmd_radio.go<br/>typed commands"] -->|"request(ctx)"| Slot
    Slot -->|"control queue"| Writer["writeLoop"]
    Sender["send.Sender"] -->|"data queue (TxChan)"| Gate["TX gate<br/>one data frame in flight"]
    Events --> Gate
    Gate --> Writer
    Writer -->|"framed bytes"| Modem
    Node["node.New / Run"] --> Cmd
    Node --> Probe["health probe<br/>(30 s)"] --> Cmd
```

**Request slot (KM-D2, KM-D3).** `Manager` holds one pending request: the set of response codes it accepts plus `0xF1`, and a buffered result channel. Acquisition is ctx-aware and replaces `LockDevice`. A command is: acquire the slot, run the barrier if the link is marked unsynced, register, write to the control queue, wait for the result or `ctx.Done()`. On timeout the slot clears and the link is marked unsynced; the next request first sends `Ping` and discards every frame until `Pong`.

**Router classification** of a `0x06` frame, in order:

| Sub-command | Condition | Action |
|---|---|---|
| `0xF9` RxMeta | always | `attachRxMeta` (existing) |
| `0xF8` TxDone | always | publish `TxDone{OK}`; release the TX gate |
| `0x97` Pong | barrier active | end the barrier; drop the frame |
| any | barrier active | drop (stale) |
| `0xF1` Error | request pending | deliver `*ModemError{Code}` to the request |
| `0xF1` Error | no request pending | publish `TxBusy` (or `ModemError` for other codes); gate applies its retry rule |
| expected response | request pending | deliver payload |
| anything else | - | debug log, counter, drop (late or unsolicited) |

Unmatched frames never block the router, and result channels are buffered so delivery cannot stall it.

**Control and data queues.** Control frames (requests, standard KISS parameters, barrier pings) use a dedicated queue the writer always drains first. `TxChan()` stays the data queue used by [send.Sender](../internal/kiss/send/sender.go), so a gated data frame cannot block a command.

**TX gate (KM-D4).**

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> InFlight: write one data frame
    InFlight --> Idle: TxDone
    InFlight --> Idle: gate timeout (log, count)
    InFlight --> Backoff: TxBusy
    Backoff --> InFlight: resend once
    Backoff --> Idle: second TxBusy (drop, count)
```

Gate timeout: `txdelay + 10 x slot_time + 3 x airtime(255)`, with `airtime(255)` read through `GetAirtime` after `SetRadio`. When airtime is unavailable, the gate uses a conservative 1000 ms fallback. The actual timeout still needs hardware measurement. TxBusy is ambiguous (G3), so the writer waits for `TxDone` if one arrives; otherwise it backs off 500 ms, then resends once. A duplicate over the air is dropped by receivers that dedupe on the payload hash ([FeatureRoomServer.md §3.1](FeatureRoomServer.md)); a lost frame is not recoverable.

**Typed commands** live on `RadioClient` in `cmd_radio.go` and `cmd_diagnostics.go`. `GetRadio`/`SetRadio` are the canonical methods; `Get`/`Set` and `ApplyRadioConfig` remain compatibility wrappers. `node.New` uses the full startup routine (§4.3). The sibling files share unexported Manager state within the package.

```go
type ModemError struct{ Code byte }
type ModemEvent interface{ modemEvent() } // TxDone, TxBusy, ModemFault, TxAbandoned
func (m *Manager) SubscribeModemEvents(h ModemEventHandler) (cancel func())
func (m *Manager) Done() <-chan struct{}
func (m *Manager) Counters() ModemCounters

func (c *RadioClient) Ping(ctx context.Context) error
func (c *RadioClient) SetRadio(ctx context.Context, cfg RadioConfig) error
func (c *RadioClient) GetRadio(ctx context.Context) (RadioConfig, error) // cached host-set values (G2)
func (c *RadioClient) SetTxPower(ctx context.Context, dBm uint8) error
func (c *RadioClient) GetTxPower(ctx context.Context) (uint8, error) // cached host-set value
func (c *RadioClient) SetSignalReport(ctx context.Context, on bool) (bool, error)
func (c *RadioClient) GetSignalReport(ctx context.Context) (bool, error)
func (c *RadioClient) SetCSMA(ctx context.Context, cfg CSMAConfig) error // KISS parameter writes, then Ping
func (c *RadioClient) AirtimeMillis(ctx context.Context, length uint8) (uint32, error)
func (c *RadioClient) NoiseFloor(ctx context.Context) (dBm int16, calibrated bool, err error)
func (c *RadioClient) GetCurrentRSSI(ctx context.Context) (int8, error)
func (c *RadioClient) IsChannelBusy(ctx context.Context) (bool, error)
func (c *RadioClient) GetVersion(ctx context.Context) (FirmwareVersion, error)
func (c *RadioClient) GetStats(ctx context.Context) (ModemStats, error)
func (c *RadioClient) BatteryMillivolts(ctx context.Context) (uint16, error)
func (c *RadioClient) MCUTempTenthsCelsius(ctx context.Context) (int16, error)
func (c *RadioClient) Sensors(ctx context.Context, permissions uint8) ([]byte, error)
func (c *RadioClient) DeviceName(ctx context.Context) (string, error)
```

## 4. Requirements

**Priority:** MUST = needed for correctness or safety. SHOULD = clear robustness gain; deviation needs a reason. MAY = optional.

### 4.1 Protocol and request tracking

| ID | Requirement |
|---|---|---|---|
| KM-PROTO-1 | One file holds the protocol constants (standard commands, `SetHardware` sub-commands, response codes, error codes, event codes), named after §2. It replaces the `SUB_*` constants in `kiss_manager.go`. |
| KM-PROTO-2 | Codecs are pure encode/decode functions with golden-frame tests built from §2.6. Responses shorter than the documented layout return `ErrMalformedResponse` and never panic. |
| KM-PROTO-3 | Outgoing standard KISS type bytes use port 0. |
| KM-REQ-1 | The Manager owns one in-flight request slot. Acquisition is ctx-aware. `LockDevice`/`UnlockDevice` and `ResponseRegistry` are removed. |
| KM-REQ-2 | A matching response completes the request. `Error` (`0xF1`) while a request is pending completes it with `*ModemError`; sentinel errors support `errors.Is`. |
| KM-REQ-3 | Requests are written to a control queue with a ctx-aware send. The writer drains it before the data queue. |
| KM-REQ-4 | Frames that match nothing are logged at debug level, counted and dropped. The router never blocks on delivery. |
| KM-REQ-5 | After a request timeout or cancellation the link is marked unsynced. The next request sends `Ping` and discards frames until `Pong`; if `Pong` does not arrive within the caller's ctx, the request fails with `ErrModemUnresponsive`. |
| KM-REQ-6 | Typed commands apply a 1 s timeout when the caller's ctx has no deadline. |
| KM-REQ-7 | Commands without a reply (standard KISS parameters) complete when written. `SetCSMA` ends with a `Ping` round trip, which proves the modem parsed the earlier frames. |

### 4.2 Typed commands and validation

| ID | Requirement |
|---|---|---|---|
| KM-CMD-1 | Every Tier 1 command in §2.3 and the five standard parameters in §2.2 is a method on `RadioClient`. |
| KM-CMD-2 | `RadioConfig`, TX power and `CSMAConfig` validate against §2.5 and §4.4 before any frame is sent. Programmatic callers get the same errors as config load. |
| KM-CMD-3 | `NoCallback` and `UnknownCmd` map to `ErrUnsupported` so optional commands degrade instead of failing startup. |
| KM-CMD-4 | Doc comments on `GetRadio` and `GetTxPower` state that they return the host-set cache. `GetRadio` naming or docs never claim hardware verification. |
| KM-CMD-5 | `NoiseFloor` reports whether the value is calibrated (non-zero). |
| KM-CMD-6 | `GetSensors` returns raw CayenneLPP bytes; an empty payload is a valid "no sensors" result. |
| KM-CMD-7 | `GetCurrentRssi` and `NoiseFloor` are the hardware-backed readings used by the startup probe. |

### 4.3 Startup

| ID | Requirement |
|---|---|---|---|
| KM-START-1 | `node.New` replaces `ApplyRadioConfig` with the sequence below, one request at a time. |
| KM-START-2 | Required steps (1, 3, 7) abort `New` with a wrapped error. Optional steps log a warning and continue, including `ErrUnsupported` from older firmware. |
| KM-START-3 | A summary log line reports device name, firmware version, the radio values the modem echoed, and the RSSI/noise-floor probe. |
| KM-START-4 | The overall startup budget is 10 s; each request keeps its own 1 s timeout. |

| Step | Command | Condition | Failure |
|---|---|---|---|
| 1 | `Ping` | always | fatal: "no KISS modem on `<port>`" |
| 2 | `GetVersion`, `GetDeviceName` | always | warn |
| 3 | `SetRadio` | always | fatal |
| 4 | `SetTxPower` | `tx_power_dbm` set | warn |
| 5 | `SetSignalReport(true)` | always | warn; the router already falls back after the RxMeta timeout |
| 6 | `SetCSMA` (ends with a `Ping` round trip) | `csma` block set | warn |
| 7 | `GetRadio`, compare with step 3 | always | fatal on mismatch (echo check) |
| 8 | `GetCurrentRssi`, `NoiseFloor`, `AirtimeMillis(255)` | always | log; the airtime feeds the TX gate |

### 4.4 Configuration

| ID | Requirement |
|---|---|---|---|
| KM-CFG-1 | New optional keys under `radio:` in `kam.yml`; unset keys leave the modem and board defaults untouched. |
| KM-CFG-2 | Validation runs at config load ([models.go](../internal/models/models.go)) and in the client. A bad value fails load with the key name. |
| KM-CFG-3 | `full_duplex: true` bypasses CSMA on a half-duplex LoRa radio; log a warning at startup. `tx_power_dbm` is limited to 22; the operator remains responsible for local regulations `[CLI]`. |

```yaml
radio:
  # existing: port, baud, frequency_hz, bandwidth_hz, spreading_factor, coding_rate
  tx_power_dbm: 17        # 1-22
  csma:
    txdelay_ms: 500       # multiples of 10, 0-2550
    persistence: 63       # 0-255
    slot_time_ms: 100     # multiples of 10, 0-2550
    full_duplex: false
```

`tx_tail_ms` is not a config key (G9); `SetTxTail` exists on the client only. FeatureRoomServer RS-CFG-1 lists `txdelay` among room-level keys; it moves here because it is a radio setting.

When a `csma` block is present, omitted numeric fields default to the modem defaults (500 ms TXDELAY, persistence 63, 100 ms slot time). Explicit zero values remain valid. With no `csma` block, KAM sends no KISS parameter frames.

### 4.5 Events and data-frame pacing

| ID | Requirement |
|---|---|---|---|
| KM-EVT-1 | The router publishes `TxDone{OK}`, `TxBusy` and `ModemFault{Code}` through `SubscribeModemEvents`. Handlers must not block, as for `SubscribeGroupText`. The writer also publishes `TxAbandoned` when it drops a data frame after a second `TxBusy` or a gate timeout, so a consumer waiting for the modem to become free (the room-server `TxScheduler`) does not stall. |
| KM-TX-1 | The writer sends at most one `CMD_DATA` frame at a time and releases the next on `TxDone`, on the retry outcome, or on gate timeout. |
| KM-TX-2 | Gate timeout is `txdelay + 10 x slot_time + 3 x airtime(255)`. On timeout the gate releases, logs and counts. |
| KM-TX-3 | On `TxBusy` for the in-flight frame: wait for a `TxDone` if one arrives, else back off 500 ms and resend once; a second `TxBusy` drops the frame and counts it. |
| KM-TX-4 | A data payload outside 1-255 bytes is rejected by the writer with a log entry, before it is written. |
| KM-TX-5 | `TxChan()` and `send.Sender` keep their current signatures; producers stay non-blocking. |
| KM-TX-6 | Counters: `tx_done_ok`, `tx_done_failed`, `tx_busy`, `tx_busy_retry`, `tx_gate_timeout`, `tx_rejected_length`, `rx_unmatched_frames`. |

### 4.6 Link health

| ID | Requirement |
|---|---|---|---|
| KM-LINK-1 | `Manager.Done()` closes when `readLoop` exits on a serial error other than a requested stop. `Node.Run` returns an error so a supervisor can restart KAM. |
| KM-LINK-2 | A probe every 30 s sends `Ping` then `GetRadio`. An all-zero or different `GetRadio` means the modem reset: re-run startup steps 3-7 and log a warning. |
| KM-LINK-3 | Three consecutive probe timeouts trip the same fail-stop as KM-LINK-1. |
| KM-LINK-4 | The probe is an ordinary request through the slot; it never interleaves with another command. |

### 4.7 Safety

| ID | Requirement |
|---|---|---|---|
| KM-SAFE-1 | No Starlark host function, and no automation-reachable API, exposes `RadioClient`. |
