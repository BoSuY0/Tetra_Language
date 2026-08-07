# Surface accessibility v1

Status: `DECIDED`.

Decision ID: `ADR-SURFACE-ACCESSIBILITY-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

This document freezes the dedicated AT-SPI transport, source-generated policy,
ACL, parser limits, object-path model and Orca evidence boundary. It preserves
the complete v1 accessibility journey without granting a generic session bus.

## 1. Problem and alternatives

The predecessor named a size and a subset of methods but did not close
direction, signature, sender ACL, properties, signals, message bounds or output
reservation. It also assumed 64 live windows while the Surface contract permits
four.

| Transport | Score / 1000 | Result |
| --- | ---: | --- |
| parent-connected generic session bus | 532 | rejected |
| Host self-connect to dedicated AT-SPI bus | 938 | selected |
| separate relay process | 721 | rejected |
| custom accessibility protocol | 575 | rejected |

## 2. Hard constraints and ownership

1. Host connects fd195 after trace receipt and before H3.
2. A construction-only session-bus connection resolves the dedicated bus and
   then closes permanently.
3. Runtime has no generic session bus, Unix-FD negotiation or ancillary FDs.
4. Every interface, method, direction, peer, signature, property and signal is
   generated from exact pinned source and a closed selection manifest.
5. Parser, rings, calls, events, paths, frames and deadlines are bounded.
6. The reactor reserves the terminal reply/error before semantic mutation.
7. Orca evidence exercises the actual dedicated transport, not a mock.

`V1-050` owns the codec/policy substrate. `V1-051` owns real Orca navigation.
`V1-076E` owns text/accessibility end-to-end evidence.

## 3. Discovery and authentication

A construction-only session-bus connection may perform exactly:

1. resolve `org.a11y.Bus`;
2. sample owner credentials;
3. call `GetAddress`;
4. re-sample owner;
5. validate exactly `unix:path=/run/user/<uid>/at-spi/bus`;
6. close permanently.

Lists, abstract/TCP addresses, escapes, parameters, DISPLAY suffixes and
substitutions reject. DISPLAY is absent and XWayland disabled.

On dedicated fd195 Host performs EXTERNAL auth, does not negotiate Unix FDs,
sends BEGIN, calls Hello and binds the returned unique Host name. It resolves
and pins Registry and Orca unique names, credentials, pid/starttime and
executable identity. Big-endian messages, ancillary data, reconnect and name
owner rebind are terminal.

## 4. Closed 64-method grammar

The policy generator assigns method rows in the following exact group and
listed order.

### 4.1 Bus daemon, outbound

1. `Hello`
2. `AddMatch`
3. `RemoveMatch`
4. `GetNameOwner`
5. `GetConnectionCredentials`

### 4.2 `org.freedesktop.DBus.Properties`, inbound

6. `Get`, pinned Orca only
7. `GetAll`, pinned Orca only
8. `Set`, pinned Registry only and only `Application.Id` variant `i`, once

### 4.3 Accessible, inbound from Orca

9. `GetChildAtIndex`
10. `GetChildren`
11. `GetIndexInParent`
12. `GetRelationSet`
13. `GetRole`
14. `GetRoleName`
15. `GetLocalizedRoleName`
16. `GetState`
17. `GetAttributes`
18. `GetApplication`
19. `GetInterfaces`

### 4.4 Cache and Component, inbound from Orca

20. `Cache.GetItems`
21. `Component.Contains`
22. `Component.GetAccessibleAtPoint`
23. `Component.GetExtents`
24. `Component.GetPosition`
25. `Component.GetSize`
26. `Component.GrabFocus`

### 4.5 Text, inbound from Orca

27. `GetStringAtOffset`
28. `GetText`
29. `SetCaretOffset`
30. `GetTextBeforeOffset`
31. `GetTextAtOffset`
32. `GetTextAfterOffset`
33. `GetCharacterAtOffset`
34. `GetAttributeValue`
35. `GetAttributes`
36. `GetDefaultAttributes`
37. `GetCharacterExtents`
38. `GetOffsetAtPoint`
39. `GetNSelections`
40. `GetSelection`
41. `AddSelection`
42. `RemoveSelection`
43. `SetSelection`
44. `GetRangeExtents`
45. `GetBoundedRanges`
46. `GetAttributeRun`
47. `GetDefaultAttributeSet`
48. `ScrollSubstringTo`
49. `ScrollSubstringToPoint`

### 4.6 EditableText, inbound from Orca

50. `SetTextContents`
51. `InsertText`
52. `CopyText`
53. `CutText`
54. `DeleteText`
55. `PasteText`

### 4.7 Action, inbound from Orca

56. `GetDescription`
57. `GetName`
58. `GetLocalizedName`
59. `GetKeyBinding`
60. `GetActions`
61. `DoAction`

### 4.8 Registry and Socket, outbound

62. `Registry.GetRegisteredEvents`
63. `Socket.Embed`
64. `Socket.Unembed`

Pinned `GetRegisteredEvents` reply is `a(ss)`; legacy `a(ssas)` rejects.
Signatures come directly from the pinned XML source bytes. The implementer
does not transcribe or select them.

Excluded methods include Application locale/bus-address, Registry event
mutation, `Socket.Embedded`, Component layer/MDI/alpha, Component geometry
mutation and Component scrolling.

## 5. Signals and properties

Received from the bus daemon only: `NameOwnerChanged`, `NameAcquired` and
terminal `NameLost`. Received from Registry only:
`EventListenerRegistered` and `EventListenerDeregistered`.

Emitted signals are:

- Cache: `AddAccessible`, `RemoveAccessible`;
- Event.Object: `PropertyChange`, `BoundsChanged`, `StateChanged`,
  `ChildrenChanged`, `VisibleDataChanged`, `SelectionChanged`,
  `ActiveDescendantChanged`, `TextSelectionChanged`, `TextChanged`,
  `TextAttributesChanged`, `TextCaretMoved`;
- Event.Focus: `Focus`; and
- Event.Window: `Create`, `Destroy`, `Activate`, `Deactivate`, `Close`, `Move`,
  `Resize`.

Served properties are all eight pinned Accessible properties; Application
ToolkitName, Version, ToolkitVersion, AtspiVersion, InterfaceVersion and Id;
Cache version; Action version and NActions; Component version; Text version,
CharacterCount and CaretOffset; and EditableText version. Application.Id is
initially unset, set once by pinned Registry and never changed.

## 6. `HostAtspiPolicyV1`

The policy is exactly 4,096 bytes:

```text
512-byte header
14 * 64-byte interface rows
64 * 40-byte method rows
128 required-zero bytes
```

The fourteen interfaces, in order, are BusDaemon, Properties, Accessible,
Cache, Component, Text, EditableText, Action, Registry, Socket, Application,
Event.Object, Event.Focus and Event.Window.

An interface row is:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 2 | interface ID |
| 2 | 2 | flags |
| 4 | 4 | inbound sender mask |
| 8 | 4 | outbound destination mask |
| 12 | 2 | first method |
| 14 | 2 | method count |
| 16 | 8 | property allow mask |
| 24 | 8 | property set mask |
| 32 | 8 | signal emit mask |
| 40 | 8 | signal receive mask |
| 48 | 4 | name-table ordinal |
| 52 | 4 | source-XML ordinal |
| 56 | 8 | zero |

A method row is:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 2 | interface ID |
| 2 | 2 | member ordinal |
| 4 | 1 | direction |
| 5 | 1 | peer class |
| 6 | 2 | flags |
| 8 | 4 | sender/destination mask |
| 12 | 2 | input-signature ID |
| 14 | 2 | output-signature ID |
| 16 | 4 | maximum request bytes |
| 20 | 4 | maximum reply bytes |
| 24 | 4 | deadline ms |
| 28 | 4 | semantic action class |
| 32 | 4 | reply reservation/error class |
| 36 | 4 | zero |

The generator collects raw input/output signature byte strings, sorts unique
values lexicographically, assigns empty ID zero and contiguous IDs 1..N.
Property and signal bits follow pinned XML source order. Collision, duplicate
generated identifier, source drift or table overflow fails generation.

Every dispatch validates endian, type, sender, destination, path class,
interface, member, signature, serial, reply serial, generation and zero FD
count before variable payload parsing.

## 7. Exact resource model

```text
live_windows=4
text_nodes_per_window=64
menu_nodes_per_window=64
object_paths=517
document_utf8_bytes=1000000
object_path_bytes=255
message_bytes=1048576
input_ring_bytes=1114112
output_ring_bytes=1114112
complete_parser_frames_resident=1
pending_calls_global=16
pending_calls_per_window=4
events_per_window=64
events_process=256
dispatches_per_pump=64
deadline_ms=100
serial_max=0xfffffffe
container_depth=16
signature_bytes=255
header_fields=16
a11y_name_bytes=4096
menu_string_arena_bytes=7168
menu_depth=4
```

Before semantic mutation, the reactor reserves the complete reply or terminal
error, pending-call row, event rows and text/menu credits. A legal one-megabyte
reply may occupy the output ring alone. Lack of room disables EPOLLIN and uses
socket backpressure. Serial exhaustion, overflow or deadline miss closes the
bridge fail-closed without corrupting committed application state.

## 8. Object paths and lifecycle

The exact path cap is one application root, four window roots, 256 text nodes
and 256 menu nodes. IDs contain Host generation, window handle and nonreused
node ID; stale generation rejects before lookup. No path is synthesized from a
pointer, address, PID or TID.

```text
DISCOVERED
-> CONNECTED
-> AUTHENTICATED
-> NAMES_PINNED
-> POLICY_VERIFIED
-> REGISTERED
-> SERVING
-> DRAINING
-> CLOSED
```

`NameLost`, rebind, parser failure, limit breach or missed deadline goes to
CLOSED. There is no reconnect within the Host generation.

## 9. Producer and evidence

The producer command shape is:

```text
tetra generate-atspi-policy \
  --archive at-spi2-core-2.60.5.tar.xz \
  --selection docs/contracts/surface/atspi-v1-selection.json \
  --out docs/contracts/surface/host-atspi-policy.v1.bin \
  --source-manifest docs/contracts/surface/atspi-source-manifest.v1.json
```

An independent parser regenerates all names/signatures/rows from the archive
and selection, compares exact bytes and mutates every header/row/bit. `V1-051`
runs the pinned Orca journey against the actual Host. `V1-076E` closes text,
menu and accessibility end-to-end evidence.

## 10. Negative tests

Tests reject a surviving session bus, Unix-FD negotiation, big-endian frame,
ancillary FD, unlisted member/signature, wrong peer, second Application.Id set,
Registry mutation, excluded method, owner rebind, reply-serial drift, wrap,
ring/call/event/path/depth cap plus one, mutation without terminal reservation,
one-megabyte double residency, deadline miss, source XML drift and producer
verdict without independent replay.

## 11. Provenance and change control

at-spi2-core 2.60.5 archive SHA-256:
`6059a77d507438ff6c8d6d06025f8f9f5774fa0f8eabe9c9b059b1cc41e1bbc0`.

Orca 50.2 archive SHA-256:
`0714421cde8ec4baf47f18e4b4a12b4e5c4a3cfe3b161569e070fe037713fd04`.

D-Bus 1.16.2 archive SHA-256:
`0ba2a1a4b16afe7bceb2c07e9ce99a8c2c3508e5dec290dbb643384bd6beb7e2`.

Selected source digests and exact archive paths are recorded in the generated
source manifest and independently recomputed. A source, selection, signature,
ACL, row, property, signal, limit, codec, object path or evidence change
requires a versioned successor and invalidates Host, Orca, hardware, package,
RC and final descendants.

## 12. Normative projection

<!-- BEGIN SURFACE_ACCESSIBILITY_V1 -->
```text
schema=tetra.surface.accessibility.v1
decision=ADR-SURFACE-ACCESSIBILITY-V1
transport=DEDICATED_ATSPI_BUS_FD195
connect=HOST_POST_TRACE_PRE_H3
session_bus=CONSTRUCTION_ONLY_THEN_CLOSED
runtime_unix_fds=FORBIDDEN
policy=HostAtspiPolicyV1_EXACT4096
interfaces=14
methods=64_SOURCE_GENERATED_CLOSED
method_directions=EXACT_PEER_ACL
properties=SOURCE_ORDERED_CLOSED
signals=SOURCE_ORDERED_CLOSED
live_windows=4
object_paths=517
message_bytes=1048576
input_ring_bytes=1114112
output_ring_bytes=1114112
pending_calls=16_GLOBAL_4_PER_WINDOW
events=256_GLOBAL_64_PER_WINDOW
deadline_ms=100
semantic_mutation=AFTER_TERMINAL_OUTPUT_RESERVATION_ONLY
reconnect=FORBIDDEN
```
<!-- END SURFACE_ACCESSIBILITY_V1 -->

The exact inner UTF-8/LF bytes with one final LF form the projection. The P124
agent ID is internal review evidence, not a human approval or signature.
