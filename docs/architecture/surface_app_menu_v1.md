# Surface app-menu v1

Status: `DECIDED`.

Decision ID: `ADR-SURFACE-APP-MENU-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

This contract freezes a Tetra-owned, in-window menu snapshot shared by
DisplayList, input and AT-SPI. It is not a marker, global registrar, portal or
native-toolkit substitution.

## 1. Alternatives and selected design

| Design | Score / 1000 | Result |
| --- | ---: | --- |
| feature marker or hard-coded smoke | 361 | rejected |
| global D-Bus registrar | 625 | rejected |
| immutable leased in-window snapshot | 960 | selected |
| native toolkit menu | 613 | rejected |

The selected model has one semantic source, immutable publication, bounded
reader leases and exactly-once actions across pointer, keyboard and AT-SPI.

## 2. Hard constraints and ownership

1. One snapshot exists per live window; live-window cap is four.
2. DisplayList and AT-SPI consume the same exact snapshot digest.
3. Published bytes are R--/NX with no writable alias.
4. Reclamation waits for all fixed readers, scrubs, verifies zero and advances
   a nonwrapping generation.
5. An action is keyed exactly once across all input origins.
6. Timeout after dispatch never retries semantic mutation.
7. Slots, rows, strings, depth, queue and readers are fixed and bounded.

`V1-075` owns snapshot, leases and action integration. `V1-076E` owns the
accessibility projection and real action evidence.

## 3. `SurfaceAppMenuSnapshotV1`

One snapshot is exactly 16,384 bytes:

```text
512-byte header
64 * 128-byte node rows
7,168-byte canonical string/shortcut arena
512-byte required-zero tail
```

### 3.1 Header

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETRAMENUSNAPV1\0` |
| 16 | 4 | header bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | total bytes, 16,384 |
| 28 | 4 | node-row bytes, 128 |
| 32 | 4 | row capacity, 64 |
| 36 | 4 | node count, 1..64 |
| 40 | 4 | root row, zero |
| 44 | 4 | maximum depth, four |
| 48 | 8 | window handle |
| 56 | 8 | snapshot generation |
| 64 | 8 | publication sequence |
| 72 | 4 | flags, 31 |
| 76 | 4 | arena used |
| 80 | 4 | arena offset, 8704 |
| 84 | 4 | zero-tail offset, 15,872 |
| 88 | 8 | source-model generation |
| 96 | 32 | source-model digest |
| 128 | 32 | DisplayList projection digest |
| 160 | 32 | AT-SPI projection digest |
| 192 | 32 | action-contract digest |
| 224 | 32 | lease-contract digest |
| 256 | 32 | producer-identity digest |
| 288 | 32 | policy digest |
| 320 | 32 | self digest, zero while hashing |
| 352 | 32 | node-table digest |
| 384 | 32 | string-arena digest |
| 416 | 32 | root-subtree digest |
| 448 | 64 | zero |

Flags are `IN_WINDOW`, `PUBLISHED_READ_ONLY`, `ONE_ROOT`, `CANONICAL_UTF8` and
`DIGEST_BOUND`.

### 3.2 Node row

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | node ID |
| 8 | 8 | parent ID |
| 16 | 4 | first-child index |
| 20 | 2 | child count |
| 22 | 2 | kind |
| 24 | 4 | flags |
| 28 | 2 | depth |
| 30 | 2 | action count |
| 32 | 4 | label offset |
| 36 | 4 | label bytes |
| 40 | 4 | shortcut offset |
| 44 | 4 | shortcut bytes |
| 48 | 8 | action ID |
| 56 | 8 | radio-group ID |
| 64 | 4 | semantic order |
| 68 | 4 | zero |
| 72 | 32 | row digest |
| 104 | 24 | zero |

Kinds are `ROOT`, `MENU`, `ITEM`, `SEPARATOR`, `CHECK` and `RADIO`.

Row zero is the sole root. Parent precedes child; child rows are one contiguous
range; maximum children is 16 and depth four. IDs are unique, nonzero except
root's parent, nonwrapping and never reused. An actionable row has exactly one
action. Only RADIO may have a radio-group ID. Unused rows are all zero.

### 3.3 Arena

Strings are NFC UTF-8 without NUL. A label is at most 256 bytes and shortcut
at most 32. Aggregate used bytes are at most 7,168. Values pack in row order
with deterministic zero alignment; all unused bytes are zero.

## 4. Slot publication and reclamation

Before H3, Host preallocates exactly three 16-KiB slots for each of four
windows: 12 mappings, 196,608 bytes.

```text
FREE
-> BUILDING_RW
-> PREPARED_RO
-> ACTIVE_RO
-> RETIRING_RO
-> SCRUBBING_RW
-> FREE
```

Only the Host menu coordinator chooses a slot, changes protection, publishes
or reclaims. H3 permits exactly two manifested non-executable `mprotect`
transitions for registered 16-KiB slots: RW→R before publication and R→RW only
after retirement plus zero readers. Any other address, length, protection or
callsite kills.

The four fixed reader slots are DISPLAY, A11Y, COORDINATOR_QUERY and
EVIDENCE_DIGEST_ONLY. Reclamation closes admission, acquire-observes all
readers released, changes to SCRUBBING_RW, zeroes and verifies the slot,
increments its generation and publishes FREE. With three occupied slots,
update admission returns deterministic BUSY without mutation or allocation.

## 5. Action request

`SurfaceAppMenuActionRequestV1` is exactly 192 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETMENUACTREQV1\0` |
| 16 | 4 | record bytes, 192 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | origin |
| 28 | 4 | flags |
| 32 | 8 | request sequence |
| 40 | 8 | window handle |
| 48 | 8 | snapshot generation |
| 56 | 8 | input sequence |
| 64 | 8 | origin serial |
| 72 | 8 | node ID |
| 80 | 8 | action ID |
| 88 | 8 | deadline monotonic ns |
| 96 | 32 | snapshot digest |
| 128 | 32 | source-identity digest |
| 160 | 32 | self digest, zero while hashing |

Origins are pointer release, Enter/Space and AT-SPI `DoAction(0)`.

## 6. Terminal receipt

`SurfaceAppMenuActionReceiptV1` is exactly 192 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETMENUACTRCPTV1` |
| 16 | 4 | record bytes, 192 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | terminal |
| 28 | 4 | flags |
| 32 | 8 | request sequence |
| 40 | 8 | window handle |
| 48 | 8 | request snapshot generation |
| 56 | 8 | input sequence |
| 64 | 8 | node ID |
| 72 | 8 | action ID |
| 80 | 8 | completion monotonic ns |
| 88 | 8 | result snapshot generation |
| 96 | 32 | request digest |
| 128 | 32 | result snapshot digest |
| 160 | 32 | self digest, zero while hashing |

The exactly-once key is:

```text
(window,snapshot_generation,input_sequence,node_id,action_id)
```

```text
RESERVED -> DISPATCHED -> APPLIED|REJECTED|FAILED -> ACKED
```

Timeout before DISPATCHED cancels without mutation. After DISPATCHED it never
retries; the bridge drains to one terminal receipt. An identical duplicate key
returns the cached terminal result; different bytes for the same key are
fatal. Stale, disabled or wrong-generation requests never dispatch.

Limits are one inflight action per window, queue 64 per window and 256
process-wide. Credit is released only after a terminal receipt.

## 7. Failure and negative tests

A build overflow, malformed tree, string violation, protection failure,
generation wrap or digest mismatch does not publish. Tests reject marker-only
evidence, global registrar, cycle, invalid child range, arena/label/shortcut
cap plus one, nonzero unused bytes, DisplayList/AT-SPI digest disagreement,
published writable mapping, writable alias, reclaim with reader, slot wrap,
stale/disabled action, duplicate dispatch, post-dispatch timeout retry and
credit release before terminal receipt.

## 8. Compatibility and change control

Compatibility is exact ABI, byte order, capacities, protection callsites,
reader set, exactly-once key and source projections. Any layout, kind, flag,
limit, action, reader, mapping or evidence change requires a versioned
successor and invalidates DisplayList, accessibility, Host, hardware, package,
RC and final evidence. There is no global-menu or native-toolkit adapter.

## 9. Normative projection

<!-- BEGIN SURFACE_APP_MENU_V1 -->
```text
schema=tetra.surface.app-menu.v1
decision=ADR-SURFACE-APP-MENU-V1
implementation_owner=V1-075
snapshot=SurfaceAppMenuSnapshotV1_EXACT16384
header_bytes=512
node_rows=64_BY_128
arena_bytes=7168
zero_tail_bytes=512
live_windows=4
slots_per_window=3
preallocated_slot_bytes=196608
readers=DISPLAY,A11Y,COORDINATOR_QUERY,EVIDENCE_DIGEST_ONLY
published_mapping=READ_ONLY_NO_WRITABLE_ALIAS
reclaim=ZERO_READERS_THEN_RW_SCRUB_VERIFY_GENERATION_ADVANCE
busy=DETERMINISTIC_NO_ALLOCATION
action_request=SurfaceAppMenuActionRequestV1_EXACT192
action_receipt=SurfaceAppMenuActionReceiptV1_EXACT192
action_once_key=WINDOW_GENERATION_INPUT_NODE_ACTION
post_dispatch_retry=FORBIDDEN
global_registrar=FORBIDDEN
```
<!-- END SURFACE_APP_MENU_V1 -->

The exact inner UTF-8/LF bytes with one final LF form the projection. The P124
agent ID is internal review evidence, not human approval or signature.
