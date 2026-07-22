# Tetra Surface Web Host v1

Status: `DECIDED`

Decision ID: `TD-007-W`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This contract freezes the `wasm32-web` production-UI boundary. It is a target
adapter for TD-007, not a browser version of the Linux Execution Kernel ABI.
TD-007-WM is its normative child for the compiler-owned text semantic mirror,
EditContext association and Chrome accessibility action boundary. That child
does not authorize application DOM or a DOM renderer.

## 1. Provenance and observed state

Decision source is branch `main` at
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. The audited Surface worktree is at
`383384adc0589d7535fc1e236620b72fdf87bc1b`; its dirty bytes are input, not
promotion evidence.

- `compiler/target/target.go`:
  `6d23346da0a10730cfe03f3a3472a1542af843e6f2df68b79e892f3b984a8878`.
- `examples/surface/morph_flagship/surface_morph_rendered_studio_shell.tetra`:
  `bd28f148476b12b6daadb3e8956417f42d45396f9dd685b78d0ce8fd5ad0b976`.
External source root:
`/home/tetra/.codex/worktrees/Tetra_Language/codex-surface-2`

- External relative path:
  `compiler/internal/backend/wasm32_web/surface_host_v2.go`;
  SHA-256: 46315cc63f0a69ed21c537df010582f17ab14d6d4754a65063a5df1e879d3297
- External relative path:
  `compiler/internal/backend/wasm32_web/surface_webgpu_real_test.go`;
  SHA-256: 01ad9af784c144a6b0673dbcf9a1b1706befed7f782d59bd15e1286ec7ddebc9

The current Web code emits JavaScript around Wasm and has WebGPU tests, while
TD-007 specifies Linux-x64 pointer-bearing jobs, Kernel workers, memfd and fd
3/4/5 Host launch. Applying that physical ABI to Web ILP32 is impossible and
would leave lifecycle and authentication to the implementer.

Independent reviewers: `/root/p20_surface_current_audit` and
`/root/p21_surface_repair_design`. Review findings are agent evidence, not
human signatures.

The normative child
`docs/architecture/surface_web_semantic_mirror_v1.md` has canonical contract
SHA-256
`59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c`.
TD-007-W consumes that leaf digest; TD-007-WM names this parent but does not
embed the parent canonical digest, preventing a digest cycle.

## 2. Problem, constraints and weighted alternatives

Problem: the Web target must preserve full Surface semantics and byte-exact GPU output,
but a browser main realm owns DOM, canvas and WebGPU. V1 has no browser threads,
shared Wasm memory, native Kernel, file descriptors, memfd or arbitrary Host
callbacks. Every buffer is bounded before copy, and one owner controls each
frame lifecycle.

Hard constraints: one main-realm owner, target-neutral plan semantics, checked
ILP32 offsets, unshared bounded memory, exact privacy authorization, bounded
nonblocking slices and no JavaScript DisplayList decoder.

Affected modules/contracts: `wasm32_web` code generation, generated Host module,
Surface plan/registry, browser input/canvas/WebGPU adapter, target manifest,
security policy and A11/release evidence.

Weights are correctness 30, security 20, semantic fidelity 20, verifiability
15, performance 10 and migration cost 5.

| Alternative | Correct | Secure | Semantic | Verify | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Browser main-realm Host plus copied handoff | 30 | 20 | 20 | 15 | 8 | 4 | **97** |
| Reuse Linux pointer/fd ABI in Wasm | 3 | 2 | 10 | 2 | 7 | 1 | 25 |
| Let JavaScript decode DisplayList | 8 | 8 | 5 | 5 | 8 | 5 | 39 |
| Worker pool with shared Wasm memory | 18 | 11 | 18 | 7 | 10 | 2 | 66 |

The selected design and invariants are a main-realm Host with copied,
digest-bound target-neutral plan and compiler-owned TD-007-WM semantic
projection.
The other designs introduce an impossible ABI, a second semantic renderer or
unnecessary shared-memory races.

Rejected alternatives: the Linux ABI cannot encode browser capabilities;
JavaScript scene decoding creates a second renderer; shared workers introduce
TLS and memory-order authority absent from the v1 Web target.

## 3. Ownership and lifecycle

The browser main JavaScript realm exclusively owns DOM, up to four canvases,
their four exact compiler-owned TD-007-WM semantic roots, WebGPU
adapter/device/queues, input listeners, `requestAnimationFrame` and
presentation. Wasm owns language state, DisplayList validation, CPU rendering,
text/document semantics and construction of the target-neutral
`PreparedGPUPlanV1`. JavaScript may validate and execute that plan and publish
the copied semantic projection; it never receives or decodes a DisplayList and
never commits text.

Host state is `UNINSTANTIATED -> VERIFIED -> READY -> FRAME_PENDING ->
PRESENTING -> READY -> DRAINING -> CLOSED`. Any authentication, ABI, digest,
privacy, device-loss or generation failure before presentation selects terminal
`FAILED`. There is one live frame generation across all canvases in v1. A
window/canvas record has a slot plus nonzero nonwrapping generation; exhaustion
retires the slot.

Semantic publication shares the sole handoff owner and adds
`READY -> SEMANTIC_PENDING -> READY`. Its nested mirror lifecycle is the exact
TD-007-WM `ABSENT/STAGING/COMMITTING/COMMITTED/DEACTIVATING/DRAINING` state
machine. A semantic failure cannot be retried as a frame or downgraded to a
canvas-only editor; corruption transitions the Host to FAILED.

The main realm calls Wasm only from its event loop and cannot re-enter it while
copying a handoff. Wasm memory is unshared and its maximum is declared at link
time; `memory.grow` during `FRAME_PENDING` is forbidden. One compiler-owned
`MessageChannel` contains zero or one continuation token. Each `poll` call
executes at most 1,024 device pixels or 4,096 Machine-IR instructions, then
returns no work, one terminal handoff or a typed continue result that schedules
the sole token. No Web Worker, pthread, TLS worker identity, recursive callback
or hidden queue exists. The Host copies the entire handoff, full privacy
descriptor and referenced plan or CPU frame into fresh bounded `ArrayBuffer`
values before returning control to Wasm. Those copies are immutable through
acknowledgement. No borrowed `Uint8Array`, Wasm pointer or mutable alias crosses
an asynchronous boundary.

## 4. ILP32 export and handoff ABI

The Wasm module exports exactly one unshared memory and these functions:

```text
memory
tetra_surface_web_contract_v1() -> i32
tetra_surface_web_poll_v1() -> i32
tetra_surface_web_ack_v1(generation_lo:i32,generation_hi:i32,status:i32,detail:i32) -> i32
tetra_surface_web_event_v1(offset:i32,bytes:i32) -> i32
tetra_surface_web_close_v1() -> i32
```

`contract` returns the aligned offset of an immutable 192-byte contract record.
`poll` returns zero for no work or the aligned offset of one immutable
`SurfaceWebHandoffV1`. Offset, length and addition use checked unsigned u32
arithmetic against the current memory byte length before any copy. Return values
are `SurfaceStatusV1`; an unrecognized value is `CORRUPT`. Imports are limited
to the generated memory initializer and fail-closed trap reporter. Time, DOM,
WebGPU, network, random callbacks and arbitrary JavaScript functions are not
Wasm imports.

The 208-byte little-endian handoff is:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 208` |
| 8 | `kind:u32`, GPU plan 1, CPU frame 2 or semantic mirror 3 |
| 12 | `flags:u32 = 0` |
| 16 | `generation:u64`, nonzero and nonwrapping |
| 24 | `payload_offset:u32` |
| 28 | `payload_bytes:u32` |
| 32 | `width:u32` |
| 36 | `height:u32` |
| 40 | `stride:u32` |
| 44 | `pixel_format:u32 = 1` |
| 48 | `backend_mask:u32`, WebGPU bit or zero for CPU |
| 52 | `reserved_zero:u32` |
| 56 | `plan_or_frame_digest[32]` |
| 88 | `source_content_digest[32]` |
| 120 | `descriptor_contract_digest[32]` |
| 152 | `privacy_descriptor_digest[32]` |
| 184 | `window_slot:u32` |
| 188 | `window_generation:u32` |
| 192 | `privacy_descriptor_offset:u32` |
| 196 | `privacy_descriptor_bytes:u32 = 128` |
| 200 | `policy_epoch:u64`, nonzero and nonwrapping |

For `SEMANTIC_MIRROR=3`, payload is one complete TD-007-WM
`WebSemanticMirrorV1`; width, height, stride, pixel format and backend mask are
zero. `plan_or_frame_digest` is the aggregate digest,
`source_content_digest` is the A11y source-set digest and
`descriptor_contract_digest` is the TD-007-WM canonical contract digest. The
Host copies the complete payload and privacy descriptor before returning to
Wasm. The same generation/ack ownership used by frames serializes semantic
publication; there is no second poll queue or callback.

The exact canonical contract preimage is UTF-8 with LF endings and a final LF:

```text
tetra.surface.web-handoff.v1
target|wasm32-web-ilp32
owner|browser-main-realm
memory|one-unshared-bounded-wasm-memory
SurfaceWebHandoffV1|208|16
generation|u64_nonzero_nonwrapping
kind|GPU_PLAN=1|CPU_FRAME=2
kind_extension|SEMANTIC_MIRROR=3|contract_sha256=59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c|payload=WebSemanticMirrorV1
payload|checked_u32_offset_length_then_copy_before_async
digests|plan_or_frame_source_descriptor_privacy_sha256
GPU_PLAN|PreparedGPUPlanV1_target_neutral|backend_mask=4
CPU_FRAME|BGRA8_premultiplied_sRGB|stride=checked_width_times_4
limits|windows=4|live_handoffs=1|payload_bytes=67108864|semantic_subcap=100663296|semantic_committed_plus_staged=5
executor|single_main_realm|message_channel_capacity=1|slice_pixels=1024|slice_ir=4096
exports|contract_poll_ack_event_close
forbidden|shared_memory_threads_native_kernel_fd_memfd_pointer_borrow_display_list_decode_application_DOM_hidden_editor_DOM_renderer
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=6f2ff735c9dddca996ed0302fcca7e7c58eca3749bee5d22abee6070ffd34fa3
payload_sha256=a0c48e644d792e6b97d50917c1c4417336f2db3119a0d9b1231c5af17291536d
-->

Its SHA-256 is
`a0c48e644d792e6b97d50917c1c4417336f2db3119a0d9b1231c5af17291536d`.
The 192-byte contract record contains that digest, the TD-007 descriptor digest,
the GPU micro-operation registry digest, the TD-007-WM digest and the maximum
memory pages. A mismatch rejects before `poll`, event admission, device
creation, semantic publication or nested offset access.

## 5. Frame/semantic execution and authentication

For `GPU_PLAN`, `payload_bytes` equals the complete independently hashed
`PreparedGPUPlanV1`, `backend_mask` is exactly WebGPU 4 and all TD-007 registry,
resource, submission and privacy rules apply. For `CPU_FRAME`, stride is
`checked(width*4)`, byte length is `checked(stride*height)`, backend mask is zero
and the Host only performs byte transport to a BGRA8-compatible staging path;
it does not reconstruct scene semantics. A CPU fallback cannot satisfy a GPU
evidence row.

The generated Host module contains the expected Wasm SHA-256 and contract
digest as literals. It fetches same-origin Wasm with credentials omitted,
requires exact MIME, length and SHA-256, then instantiates it. The package
manifest binds HTML, Host-module and Wasm digests. HTML uses a generated CSP
that allows only the packaged same-origin module and forbids network connect,
workers, frames, plugins and inline script. The Host module is loaded with its
package-manifest integrity value. Redirect, service-worker control, cross-origin
response, extra import/export, shared memory or digest drift rejects before
instantiation. Signing and HTTPS identities are release-layer evidence and do
not alter this runtime contract.

Host first copies the handoff, the exact 128-byte `PrivacyDescriptorV1` and the
payload, then rereads the handoff and requires byte identity before returning
control to Wasm. It hashes the privacy bytes, requires the handoff digest,
authorizes the exact nonwrapping policy epoch and the kind-specific purpose,
and rejects before device, canvas or DOM mutation on any mismatch. Frames
require `local.display`; semantic nodes require `accessibility.local`, and an
IME context additionally requires `ime.local`. After copying and rehashing a
valid frame payload, Host enters `FRAME_PENDING`. WebGPU
execution uses only the embedded registry artifacts, performs exact readback
against the source digest contract and presents at most once during the next
`requestAnimationFrame`. CPU transport likewise presents at most once. Host
then calls `ack` exactly once with the same generation and a typed status.

A valid semantic payload enters `SEMANTIC_PENDING` and executes the complete
TD-007-WM staged transaction. It acknowledges only after the exact DOM tree,
EditContext association, mutation record set, privacy and bounds validate.
Failure restores the prior committed semantic generation or closes the Host
when restoration is uncertain. A stale, duplicate or out-of-order ack is fatal
corruption; a failed frame or semantic publish is never retried as the same
generation. Close stops polling, rejects new events, waits for or terminalizes
the single live handoff, destroys the device exactly once, detaches/scrubs the
semantic mirror, calls `close` once and removes every listener.

Input records are fixed little-endian values no larger than 4 KiB. The Host
normalizes pointer, keyboard, IME, clipboard, accessibility and resize events,
copies one complete record into an agreed Wasm scratch range and synchronously
calls `event`. Event limits and `EVENT_OVERFLOW` drain semantics are identical
to TD-007. Application bytes never become JavaScript code, DOM markup, URLs,
shader source or WebGPU labels.

## 6. Failure behavior, limits, concurrency and ordering

The Web adapter returns only the exact numeric `SurfaceStatusV1` values in
TD-007. `ExecStatusV1` names are not Web ABI values and appear only after the
Kernel join applies `SurfaceToExecStatusV1`. The closed Web mapping is:

| Web failure | `SurfaceStatusV1` |
| --- | --- |
| ABI, contract or registry mismatch | `ABI_MISMATCH(9)` |
| Invalid offset, layout, reserved byte or extent | `INVALID(15)` |
| Per-handoff payload or scratch capacity | `SCRATCH_LIMIT(2)` |
| Canvas, frame/mirror slot or aggregate Host capacity | `PROCESS_LIMIT(3)` |
| Event queue capacity | `EVENT_OVERFLOW(7)` |
| Stale generation | `STALE_GENERATION(10)` |
| Authenticated state or owner substitution | `CORRUPT(14)` |
| Device loss | `DEVICE_LOST(6)` |

An unlisted or nonnumeric status is `CORRUPT(14)`. Every failure occurs before
the mutation named by its guard. Device loss terminalizes the live frame,
destroys the device and leaves the old canvas generation authoritative. There
is no partial-present claim, hidden CPU fallback, canvas-only text downgrade,
hidden editor or second device/semantic owner.

TD-007 caps apply: four canvases, two logical frame slots per canvas, 64 events
and resources per canvas, 16 MiB resource bytes per canvas, 64 MiB per copied
payload, 256 MiB aggregate Host bytes, four WebGPU submissions and 256 MiB GPU
allocations. TD-007-WM additionally charges at most four committed semantic
trees plus one process-wide staged tree under its 96-MiB Host subcap; those
bytes are not added above the 256-MiB aggregate. The build fixes Wasm initial
and maximum pages; total live Wasm, Host-copy, semantic and WebGPU charges are
pre-reserved with checked u64 arithmetic.

Publication order is Wasm immutable write, release of handoff, synchronous Host
copy, Host digest/ABI/privacy validation, WebGPU execution or CPU transport,
readback validation, one presentation, one ack and only then Wasm reuse. The
single JavaScript event loop supplies program order; v1 deliberately has no
Atomics or SharedArrayBuffer memory-order profile.

## 7. Compatibility, migration and negative tests

Linux continues to consume TD-007's pointer-bearing `SurfaceBatchJobV1` and
sealed `SurfaceFrameLeaseWireV1`. Web consumes only this ILP32 handoff and the
target-neutral serialized GPU plan or exact TD-007-WM semantic aggregate. The
two physical adapters share semantic, descriptor, registry, privacy and output
digests; no structure is reinterpreted across targets. Existing Web
command-stream and generic DOM-mirror bridges are replaced, not wrapped. Stale
Web artifacts fail closed and require rebuild; there is no v0 adapter.

Required negatives include offset wrap, out-of-memory range, `memory.grow`
during a live handoff, mutable borrowed view, shared memory, worker creation,
extra import/export, DisplayList decode, plan mutation after copy, wrong
descriptor/registry/privacy/source digest, generation reuse, duplicate ack,
present before validation, double present, event re-entry, queue 65, fifth
canvas, third frame slot, 65 MiB payload, service-worker control, redirect,
cross-origin fetch, MIME/length/digest mismatch, plan-supplied shader, software
adapter, CPU fallback carrying a GPU claim, device loss and close during
`FRAME_PENDING`. Positives cover CPU and WebGPU byte equality, IME and
accessibility, overflow drain, DPR1/DPR2, four canvases and clean device teardown.

The negative matrix asserts the exact returned integer for every row in the
closed mapping above. It also injects `ExecStatusV1` numeric values and the old
names `INVALID_ARGUMENT`, `RESOURCE_EXHAUSTED` and `STALE_HANDLE`; none is
accepted as a Web status or serialized into an ack. Unrecognized integers, aliases
and a correct integer paired with the wrong failure class all fail closed as
`CORRUPT(14)` before presentation.

Evidence must include the exact package manifest, CSP, import/export table,
memory min/max, contract record, ordered lifecycle trace, payload hashes,
WebGPU adapter/artifact digests, readback, compositor screenshot and negative
matrix. Any Host generator, Wasm ABI, Surface descriptor, registry, browser,
schema or validator change invalidates Web evidence.

TD-007-WM adds required negatives for semantic node/UTF-16/subcap overflow,
stale or skipped mirror generations, focus/identity substitution, a second
EditContext, protected-value leakage, unexpected DOM mutation, hidden or
offscreen controls, approximate bounds, action/IME overlap and role/value-only
AX evidence. The Host validator must reject all of them before acknowledging a
semantic generation.

Residual risk: browser and adapter capability must still pass the pinned A11
preflight. This is implementation evidence, not an open design choice.

## 8. Change control

Changing an export, handoff kind, layout, semantic-mirror child digest, owner,
memory-sharing rule, DOM exception, limit, authentication chain, registry or
failure mapping requires a successor decision, new digest, explicit migration,
negative tests and two independent internal agent reviews. No implementation
task may delegate such a choice to the user.
