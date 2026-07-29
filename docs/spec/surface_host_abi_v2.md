# Surface Host ABI v2

Status: frozen implementation contract for Surface 2. This document does not
claim that every target backend is complete.

## Boundary rules

- Every pointer refers to caller-owned memory unless `acquire_frame` explicitly
  returns a leased host mapping.
- A borrow ends when the call returns. The host stores neither caller pointers
  nor callbacks.
- Status is an `i32`: `0` success, positive canonical Surface error. Required
  capacity is written to a dedicated output word and is never overloaded into
  a negative status.
- Window, resource and frame handles include epochs. Cross-window, stale and
  post-destroy handles return `state` before mutation.
- All buffers are bounded and validated before observable state changes.

## Raw symbols

| Symbol | Scalar slots | Contract |
|---|---:|---|
| `abi_version()` | 0 | returns `2` |
| `window_create(spec_ptr, spec_words, out_handle_ptr)` | 3 | creates one real window |
| `window_destroy(window)` | 1 | destroys all target resources |
| `wait_events(out_ptr, out_words, required_ptr, timeout_ms)` | 4 | blocking, batched, caller-owned |
| `acquire_frame(window, min_bytes, out_ptr, out_words)` | 4 | reusable lease and mapping descriptor |
| `frame_mapping(window, lease)` | 2 | returns the mapping only while the exact lease is active |
| `cancel_frame(window, lease)` | 2 | returns an unpresented validated lease to the reusable pool |
| `resource_upload(window, meta_ptr, meta_words, bytes_ptr, bytes_len, out_handle_ptr)` | 6 | immutable content-hash resource |
| `resource_release(window, resource)` | 2 | epoch-checked release |
| `present_damage(window, packet_ptr, packet_len)` | 3 | presents current lease using canonical packet |
| `set_cursor(window, cursor)` | 2 | explicit cursor or unsupported status |
| `clipboard(window, op, bytes_ptr, byte_capacity, required_ptr)` | 5 | read/write text |
| `settings(window, op, key_ptr, key_len, bytes_ptr, byte_capacity, required_ptr)` | 7 | bounded versioned application state |
| `ime(window, op, payload_ptr, payload_words, text_ptr, text_len)` | 6 | surrounding text and cursor rectangle |
| `accessibility(window, generation, bytes_ptr, bytes_len)` | 4 | publishes scene-derived semantics |
| `metrics(window, flags, out_ptr, out_words)` | 4 | scale, size, presentation, counters and execution model |

The compiler maps slice lengths into these scalar slots and removes only the
length of fixed one-word result buffers.

Settings operations are `1=save` and `2=load`. Keys are 1–64 ASCII bytes from
`[a-z0-9._-]`; values are limited to 64 KiB. Load reports the exact required
size before copying and never mutates a short caller buffer. Linux publishes a
same-directory replacement atomically after writing and syncing a mode-0600
temporary file. Web stores a version-tagged byte encoding in origin-scoped
`localStorage`; storage failures return an explicit status and never alter the
previous value.

IME operations are `1=enable`, `2=disable`, `3=update surrounding text and
cursor rectangle`. Update payload words are rectangle `x/y/w/h` followed by
UTF-8 cursor and anchor byte offsets. Every state change is followed by the
protocol `commit` request.

## Window spec

The window spec is an `i32` packet. Words `0..7` are: version (`2`), logical
width 26.6, logical height 26.6, scale 26.6, flags, parent handle, UTF-8 title
byte count and reserved zero. Title bytes follow, packed three bytes per
positive `i32`, least-significant byte first. The host validates UTF-8 before
creating target objects.

## Event packet

The caller passes one `i32` buffer. Its eight-word header is magic `EVP2`,
version, total words, event count, UTF-8 byte count, flags, sequence and
reserved. Each 12-word record contains kind, window, code, x, y, modifiers,
timestamp, flags, serial, text byte offset, text byte length and reserved.
UTF-8 tail bytes use the same three-byte packing as the window title.

`wait_events` may coalesce only adjacent unread pointer-motion records with the
same window and pointer id. Close, key, text and composition records are never
dropped. Zero timeout polls; positive timeout blocks; `-1` blocks indefinitely.

Window metrics flag `0` writes exactly 12 words. Word `11` is the execution
model: `0` means the caller may block in `wait_events`, while `1` means the
browser owns the outer event loop and re-enters an exported application step.
The cooperative bridge schedules at most one microtask for a queued event
batch; it never stores reducer, scene or editor state in JavaScript.

Kind `13` is a logical resize: `x/y` are the new positive 26.6 width/height.
Kind `14` is a scale change: `code` retains the backend-native numerator when
available and `x` is the canonical positive 26.6 device scale. `WindowRuntime`
applies these only to the matching window and preserves the reducer-owned
16.16 text scale. Invalid metrics leave the prior runtime metrics unchanged.

Metrics flag `2` writes an 18-word compositor-correlated frame record. Word 0
is version 2 and word 1 is availability. When unavailable, words 2–17 are
zero. An available record contains: MET2 generation and validity flags;
frame-build/raster microseconds; allocation count/bytes; input timestamp and
serial; persistent-worker wakeups; `wp_presentation` clock id; presented
seconds hi/lo, nanoseconds, sequence hi/lo and presentation flags. Linux binds
MET2 to the exact outstanding presentation-feedback object, so two buffers or
out-of-order feedback cannot associate an input sample with the wrong frame.
Capacity below 18 words fails without partial output.

Host event kind `19` is accessibility activation and kind `21` is an
accessibility focus request. Both carry the canonical node `Key` in `x/y`;
`code` is ignored for semantic dispatch. The reducer reads actions from the
committed scene, while focus is applied only through the event default path and
can therefore be prevented. Kind `20` is reducer-owned submit and is never
originated by a Host backend.

Key code `9` is canonical Tab and modifier bit `1` is Shift on every backend.
The Linux host maps Wayland/evdev navigation keys to browser-compatible codes
before packet creation. Tab and Shift+Tab use the same preventable default
focus traversal as accessibility focus requests.

For printable keys Linux parses the bounded compositor-provided `xkb_keymap`
in-process and stores at most two groups × four levels for 256 physical keys.
Key event `code` is the resulting Unicode scalar; Shift, Caps Lock and Level3
select the canonical level, while serialized Shift/Control/Alt/Super become
modifier bits `1/2/4/8`. Unknown names or absent layouts retain the physical
fallback code. Ukrainian `і/ї/є/ґ`, Cyrillic letters, punctuation and `Uxxxx`
keysyms require no dynamic `libxkbcommon` dependency.

## Frame acquisition and presentation

Linux binds optional `wp_presentation` v1 and requests one feedback object for
each committed frame, with at most the two persistent frame buffers
outstanding. Metrics flags `0` returns the
12-word window/counter snapshot. Flags `1` returns ten presentation words:
version, clock id, `tv_sec_hi`, `tv_sec_lo`, nanoseconds, refresh nanoseconds,
sequence hi/lo, presentation flags and discarded-feedback count. Missing
protocol support leaves the presentation fields zero; it never substitutes a
surface-commit timestamp for compositor feedback.

`acquire_frame` writes six required words: frame lease, reserved zero, mapping
pointer low 32 bits, pointer high 32 bits, byte capacity and stride. The
reserved word keeps the pointer pair naturally aligned in caller memory.
`frame_mapping` validates the window and exact active lease before returning
that pointer; a stale, cancelled, presented or cross-window lease returns null.
Metrics additionally provide width, height, pixel format and scale. The mapping
remains valid until presentation, `cancel_frame`, or window destruction. Only
the trusted scoped presenter constructs a bounded slice over the mapping;
application code never receives a raw Host slice.

Web exports the compiler-owned mutable `__tetra_heap_cursor`. The browser Host
uses it to reserve aligned framebuffer blocks in app linear memory, grows memory
before committing a window, caps active owned frame storage at 64 MiB, and
reuses/coalesces released blocks. A failed create or oversize request leaves the
heap cursor, output handle, and window identity unchanged.

`present_damage` validates Host FramePacket v2, its generation/window, exact
DisplayList and damage sections, resource leases and the current frame lease.
It never reconstructs scene fields or draws components. Linux attaches the
leased persistent `wl_buffer`; Web uploads the leased WASM-memory pixels or
uses the same DisplayList through WebGPU when that backend is active.

## Host FramePacket v2

The header is 256 bytes. It contains identity/metrics, five ordered 8-byte
aligned offset-length pairs (DisplayList, resources, damage, metrics,
accessibility), and three full eight-word SHA-256 chains (scene, DisplayList,
frame). Padding and reserved words are zero. Comparison never rewrites data.

The DisplayList and damage sections are serialized directly from their
committed active banks. The headless/Linux/Web hosts must reject a packet whose
serialized data differs from the live generation being presented.

The optional metrics section is the fixed 48-byte `MET2` record. Its twelve
little-endian words are: magic, version, generation, validity flags,
frame-build microseconds, raster microseconds, allocation count, allocated
bytes, input timestamp milliseconds, input serial, persistent-worker wakeups,
and reserved zero. Validity bits are `1=frame-build/raster timing`,
`2=allocation count/bytes`, and `4=input timestamp/serial`; fields whose bit is
clear must be zero. Worker wakeups are always a valid counter. All counters are non-negative and the generation must equal
the DisplayList/damage/header generation. Tetra validation, the Go packet
decoder and the Linux host all reject malformed or cross-generation metrics
before presentation. A zero validity flag is an explicit unavailable sample,
not measured zero; performance promotion must not infer missing timing,
allocation or input evidence from such a record.
