# Effects, Capabilities, Privacy, And Budget v1

This document records the v1 checked surface for effects and policy clauses.

## Effects

Canonical `uses` effect names are `actors`, `alloc`, `budget`, `capability`, `control`, `io`,
`islands`, `link`, `mem`, `mmio`, `privacy`, `runtime`, `capsule.io`, and `capsule.mem`.

Accepted aliases in `uses` are canonicalized by the checker:

- `cap.io` aliases `io`
- `cap.mem` aliases `mem`

Permission keys are separate from effect aliases:

- `capsule.io` and `capsule.mem` are permission keys, not aliases for `io`/`mem`
- declaring `capsule.io` alone does not satisfy `uses io` requirements
- declaring `capsule.mem` alone does not satisfy `uses mem` requirements

Stable groups expand deterministically:

### `effects.memory`

- Members: `alloc`, `islands`, `mem`.

### `effects.cap.io`

- Members: `capability`, `io`, `mmio`.

### `effects.cap.mem`

- Members: `capability`, `mem`.

### `effects.policy`

- Members: `budget`, `privacy`.

### `effects.runtime`

- Members: `actors`, `control`, `link`, `runtime`.

### `effects.all`

- Members: `actors`, `alloc`, `budget`, `capability`, `control`, `io`,
  `islands`, `link`, `mem`, `mmio`, `privacy`, `runtime`.

Function calls propagate callee effects transitively. Missing `uses` declarations are diagnostics;
effect inference is intentionally out of v1 scope.

Stable `lib/core` modules carry a top-level `// Effects:` metadata line. The docs verifier parses
those modules and fails if the metadata does not match the actual union of public `uses`
declarations, so API docs and release review do not drift from the compiler surface.

## Capabilities And Unsafe

`cap.io` and `cap.mem` are opaque capability tokens. They can only be obtained inside `unsafe`
blocks through `core.cap_io()` and `core.cap_mem()`. Raw memory, MMIO, pointer arithmetic,
symbol-address, context-switch, and manual island allocation/free operations require both the
relevant `uses` effects and an `unsafe` block.
Pointer/MMIO/memory operations require matching `uses` effects, explicit unsafe syntax where the
builtin policy requires it, and the corresponding capability token argument.

Capability attenuation permission checks apply only when a function declares an attenuation group
(`effects.cap.mem`, `effects.cap.io`, or `effects.all`) and then calls attenuation-sensitive
builtins. In that mode:

- memory attenuation diagnostics reference `capsule.mem`
- IO attenuation diagnostics reference `capsule.io`
- declaring `mem`/`io` explicitly (including `cap.mem`/`cap.io` aliases) satisfies the boundary
  without an additional capsule permission
- group-expanded `mem`/`io` from attenuation groups are not treated as explicit for this bypass;
  declare `mem`/`io` directly to bypass the capsule permission
- declaring `capsule.mem`/`capsule.io` alone does not clear attenuation diagnostics in the current
  checker path

Top-level source-language `capsule` metadata declarations are compile-time validated only:

- keys must be dot-separated lower-case segments matching `[a-z][a-z0-9_]*` (for each segment)
- duplicate keys are rejected per capsule declaration
- values must be literals (`string`, `number`, or `bool`)
- this metadata has no runtime/codegen coupling in the current MVP

## Unsafe Policy Public API Boundary

Unsafe policy is exported in the public manifest builtins surface as `unsafe_policy` (`never`,
`always`, `conditional`) plus optional `unsafe_details` for conditional cases.

Current conditional policy is `core.island_make_*`: unsafe is required when the island argument is
not a tracked scoped-island variable. Other unsafe-only builtins are `always`.

Boundary: this manifest policy is per builtin entry. It does not add a transitive function-level
`unsafe` effect to user function signatures; `unsafe` is enforced at direct operation sites in
checker semantics.

## Privacy And Consent

The v1 privacy contract implements TD-008-SP1 information-flow control. Privacy classes form the
closed lattice `Public < Internal < Sensitive < Secret < Credential`. A join takes the greater
class, intersects the complete 256-bit purpose masks, and combines bounded provenance. Purpose bits
24..255 are reserved-zero. The compiler and runtime bind the exact purpose-registry and sink-policy
digests; an unknown class, reserved bit, empty required-purpose intersection, stale registry, or
provenance limit rejects before an observable effect.

The frozen registry digest covers all 24 authority rows, but sink 24 (`test.fixture`) and issuer kind
3 are non-promoting test-only branches. Production policy code exposes only sinks 1..23 and issuer
kinds 1..2; the test-only IDs, strings, and branches do not enter a production artifact.

`PrivacyDescriptorV1` is the exact 128-byte, alignment-16 descriptor specified by TD-008-SP1.
Provenance uses the closed SOURCE, TRANSFORM, JOIN, REMOTE_IMPORT, and TRUSTED_REDACTION node kinds,
fanout at most 16, depth at most 64, and the per-function, per-module, live-runtime, and runtime-byte
limits in `docs/architecture/security_privacy_v1.md`. Overflow is a typed failure; truncation,
silent promotion, and use of `cap.mem` as privacy provenance are forbidden.

The checker enforces these source boundaries:

- `uses privacy` requires the semantic clause `privacy`.
- Secret-bearing signature detection is recursive through parameter, return, throws, optional,
  slice, field, aggregate, closure, callback, Actor-state, and async-result shapes.
- The current concrete secret value surface is `secret.i32`/`SecretInt`.
- Secret-bearing signatures require `consent(<token>)`; that parameter must have type
  `consent.token` and consume ownership.
- Explicit and implicit flows propagate through assignment, return, throw, containers, globals,
  Actor state, callbacks, and observable calls. A missing indirect-call summary fails closed as
  Credential with an empty purpose set and `UNKNOWN_DISPATCH` provenance.
- Every function carries `tetra.semantic.function-privacy-summary.v1`. The summary is included in
  FunctionContract v4, serialized by t4iface v6, and bound by each applicable TOBJ symbol contract
  digest. A missing, stale, or digest-mismatched cross-module summary rejects instead of falling
  back to signature-only taint.

`consent.token` is an opaque, runtime-owned `ConsentTokenV1`: exactly 16 bytes, alignment eight, and
four Tetra scalar slots. It is affine/move-only, non-Sendable, and cannot enter globals, Actor state,
async storage, FFI, exports, serializers, remote messages, fork, or exec inheritance. All-zero is
invalid. There is no sentinel, integer conversion, one-slot representation, or token arithmetic.

`core.consent_token()` uses the broker ABI symbol
`__tetra_privacy_token_current_v1` (`0 -> 4` slots). A `consent(token)` clause passes the four opaque
slots to `__tetra_privacy_token_consume_v1` (`4 -> 1` slots) at function entry. The consume result is
zero only for success; `0x5201..0x520f` are stable TD-008-SP1 denials. The compiler does not grant
consent. A privacy-using build must link one exact provider object
with both call symbols and exact signatures. The same object must expose the immutable 32-byte RData
symbols `__tetra_privacy_purpose_registry_sha256_v1` and
`__tetra_privacy_sink_policy_sha256_v1`; their non-overlapping bytes must equal the active purpose
and sink registry digests. Missing, duplicate, mutable, overlapping, out-of-bounds, or stale broker
bindings fail the build before code emission.

On Linux x64, the compiled token gate wraps an already authorized grant with a 128-bit ID from
`getrandom`. It binds the ID to the current process and thread, expires it after at most five
minutes, and removes it atomically before it calls the broker to check the grant. The broker remains
responsible for subject, purpose, and sink authorization. Without a grant, the gate returns the
invalid all-zero token.

The reference policy domain reserves audit credit before lookup and never invokes a sink after a
denial. An expiry observed while a token is ISSUED atomically transitions it to EXPIRED and publishes
that state before returning `PRIVACY_TOKEN_EXPIRED`; the token cannot remain reusable after the
denial.

The consent guard runs before secret operations or sink effects. A denial calls the no-return scalar
trap with the broker status and loops at the failure label if a hostile provider returns. It never
returns a zero/default language value, performs cleanup as a substitute for authorization, or
continues into user code. After the broker has consumed the token, `core.secret_seal_i32` and
`core.secret_unseal_i32` discard all four opaque slots and preserve the value without inspecting or
arithmetically transforming the token.

## Budget

`budget(<non-negative integer constant>)` requires `uses budget`. Lowering emits deterministic
budget guard instructions for functions with the clause. The current cross-function guardrail is
static and conservative: a direct call, `core.spawn`, or `core.task_spawn_*` edge into a `budget(N)`
function/worker requires the caller to declare a non-zero budget context of at least `N`. The
existing lowered `IRCall` guard still charges the caller for entering the edge. This prevents a
smaller caller budget from launching a larger local budget context, while preserving `budget(0)` as
a deterministic local failure-before- call path. It is not aggregate runtime-wide accounting across
repeated calls, task scheduling, or distributed actors. Full runtime-wide and distributed budget
enforcement remain post-v1.

The v1 budget charge table is explicit and local to lowered IR. Each chosen cost-bearing instruction
costs one budget unit and is guarded immediately before the instruction, preserving any operand
stack values through scratch locals when needed.

### `IRWrite`

- Surface sources: `print`.
- Cost: 1.

### `IRCall`

- Surface sources: user calls and runtime builtin calls.
- Cost: 1.

### Allocation And Slice Constructors

- Lowered IR operations: `IRAllocBytes`, `IRMakeSliceU8`, `IRMakeSliceU16`,
  `IRMakeSliceI32`.
- Surface sources: allocation and slice constructors.
- Cost: 1.

### Slice/Index Reads

- Lowered IR operations: `IRIndexLoadI32`, `IRIndexLoadU8`, `IRIndexLoadU16`.
- Surface sources: slice/index reads.
- Cost: 1.

### Slice/Index Writes

- Lowered IR operations: `IRIndexStoreI32`, `IRIndexStoreU8`,
  `IRIndexStoreU16`.
- Surface sources: slice/index writes.
- Cost: 1.

### Island Operations

- Lowered IR operations: `IRIslandNew`, `IRIslandMakeSliceU8`,
  `IRIslandMakeSliceU16`, `IRIslandMakeSliceI32`, `IRIslandReset`.
- Surface sources: island allocation, island slices, and explicit reset.
- Cost: 1.

### Mandatory Ownership Cleanup

- Lowered IR operations: `IRIslandFree`, `IRDropOwned`, `IRReleaseAllocation`.
- Surface sources: compiler-planned explicit and implicit ownership release.
- Cost: 0. These instructions are mandatory lifetime obligations. Budget exhaustion cannot suppress,
  duplicate, or charge for them.

### Capability Token Construction

- Lowered IR operations: `IRCapIO`, `IRCapMem`.
- Surface sources: capability token construction.
- Cost: 1.

### Unsafe Memory Reads

- Lowered IR operations: `IRMemReadI32`, `IRMemReadU8`, `IRMemReadPtr`.
- Surface sources: unsafe memory reads.
- Cost: 1.

### Unsafe Memory Writes And Pointer Arithmetic

- Lowered IR operations: `IRMemWriteI32`, `IRMemWriteU8`, `IRMemWritePtr`,
  `IRPtrAdd`.
- Surface sources: unsafe memory writes and pointer arithmetic.
- Cost: 1.

### MMIO

- Lowered IR operations: `IRMmioReadI32`, `IRMmioWriteI32`.
- Surface sources: MMIO reads and writes.
- Cost: 1.

### Symbol Address

- Lowered IR operation: `IRSymAddr`.
- Surface sources: symbol address materialization and function values.
- Cost: 1.

### Context Switch

- Lowered IR operation: `IRCtxSwitch`.
- Surface sources: explicit context switch operation.
- Cost: 1.

Pure local stack, arithmetic, comparison, local/global load/store, labels, branches, string literal
materialization, returns, and mandatory ownership cleanup are not budget-charged in v1. The cost table is intentionally
deterministic; changing either coverage or cost is a language/runtime policy change that must update
this table and the lowering/verifier tests together.

Budget exhaustion uses the stable local policy-failure ABI. If a function has a canonical release
plan with live owned values, exhaustion is terminal: it passes stable code `0x5001` to the no-return
scalar trap and self-loops if a hostile trap provider returns. It does not invent an unplanned
release, skip a planned release, or coerce denial into a normal zero/default return.

Functions with no live canonical release obligation retain the scalar-result ABI:

- non-throwing functions return their declared result slot shape filled with zero/default scalar
  slots;
- throwing compact results return a zero/default error payload followed by trap status `1`;
- throwing non-compact results return zero/default success slots, zero/default error payload slots,
  and trap status `1`;
- staged typed-task throwing results use the same zero/default payload and trap status shape in the
  staged result buffer.

The trap status is part of the local lowered result ABI, not a process abort, host exception, or
distributed cancellation signal. For enum error payloads, the zero/default payload means ordinal `0`
plus zero/default payload slots.

The deterministic guarantee is local to compiler lowering plus the static cross-edge budget-context
guardrail above: repeated checking/lowering of the same program emits the same diagnostics, budget
guard instruction shape, and local-slot metadata. It is not a promise of aggregate runtime-wide
propagation, distributed budget accounting, or wall-clock resource accounting.

## Async, Task, And Actor Policy Boundaries

The v1 async surface is a checked synchronous lowering MVP: `async func` and `await` are parsed,
type-checked, lowered, and tested, but cancellation, structured concurrency, and async typed-error
behavior beyond the tested boundary remain post-v1. The supported boundary form is
`try await <call>()` for propagating an async throwing call through the current synchronous lowering
path. The alternate spelling `await try <call>()` intentionally produces a stable diagnostic
pointing to `try await`; no broader async/error runtime ABI is claimed here.

The task MVP is `core.task_spawn_i32`, `core.task_spawn_group_i32`, `core.task_join_i32`,
`core.task_join_result_i32`, and task group open/cancel/ close. These builtins require
`uses runtime`, accept typed handles, and reject non-literal, async, throwing, wrong-shape,
mutable-global, and under-budgeted worker targets.

The actor MVP is local-process actor spawn/send/receive with tagged-message support. Distributed
actors and non-host runtime execution evidence remain release-lab or post-v1 items, not a language
guarantee for `v1.0.0`.

Actor/task transfer safety is still part of the conservative local safety MVP. The checker validates
zero-argument synchronous worker targets, rejects wrong-shape and mutable-global targets, checks
typed actor message payloads after module resolution, and preserves use-after-transfer diagnostics
for actors, tasks, islands, and structs containing those handles.

## Epic 06 release evidence

The release-blocking safety slice is:

```sh
go test ./compiler/... \
  -run "Effect|Uses|Capability|Unsafe|Ownership|Borrow|Consume|Inout|Island|Region|Privacy|Budget" \
  -count=1
```

That slice includes positive and negative checks for transitive `uses` propagation, capability
attenuation, unsafe-only builtins, ownership transfer, region escape prevention, privacy consent
clauses, and budget lowering guards.

The Plan250 Epic 04 regression slice is intentionally narrower but more boundary-focused:

```sh
go test ./compiler -run "Plan250Safety|Plan250Runtime|Plan250Link" -count=1
```

It covers branch/loop ownership merges, cross-module actor message sendability, reserved runtime
symbol diagnostics, TOBJ metadata diagnostics, and stable panic/exit result reporting.
