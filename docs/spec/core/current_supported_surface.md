# Tetra Current Supported Surface

Status: current for `v1.0.0`.

This document records support in the local Tetra source profile. A local release does not
publish a new public release. Feature entries below retain their original support limits.

The typed release-truth path registry is
`docs/schemas/release/canonical-paths.v1.json`, with closed schema
`docs/contracts/release/canonical-paths.schema.json`. It is the executable uniqueness boundary for
current release concepts; root-level historical duplicates and stale generated snapshots cannot
satisfy current support or release claims.

The full production scope and target tiers remain in `docs/release/v1_0/v1_0_scope_decisions.md`.
Phase 9 local promotion uses the portfolio and same-commit Actor audit. It leaves the full
production claims open and does not authorize publication.

## Current Major Scope

The current major line is `v1.0.0`. The local gate runs on Linux x86-64.

- Scope contract: `docs/spec/flow/v1_scope.md`
- Local promotion checklist: `docs/checklists/v1_0_release_gate.md`
- Release gate script: `scripts/release/gate.sh`
- Wider signoff handoff: `docs/release/v1_0/v1_0_final_handoff.md`

## Current Release Gate

- The local gate verifies the Linux release, cross-built archives, and the scoped Actor audit.
- Independent multi-host benchmarks, external security signoff, and native macOS and Windows
  runs remain separate.
- The full v1 safety scope requires a fresh aggregate compiler check:

  ```sh
  safety_re='Ownership|Borrow|Consume|Inout|Lifetime|Resource|Island'
  safety_re="$safety_re|Actor|Task|Unsafe|Capability|Effect"
  safety_re="$safety_re|Privacy|Consent|Budget|MMIO|Mem"
  go test ./compiler/... \
    -run "$safety_re" \
    -count=1
  ```

  It also requires `go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`.
- Historical gate: `scripts/release/v0_4_0/gate.sh` remains for the `v0.4.0` profile.
- Previous gate: `scripts/release/v0_2_0/gate.sh` remains for the immutable `v0.2.0` tag.
- Historical gate: `scripts/release/v0_1_3/gate.sh` remains for the immutable `v0.1.3` tag.
- Historical gate: `scripts/release/v0_1_1/gate.sh` remains for the immutable `v0.1.1` tag.

## Memory/Islands/Surface Scoped Release Truth

The combined Memory/Islands/Surface claim is scoped by
`docs/release/surface/memory_islands_surface_scope.md` and requires the strict
`scripts/release/post_v0_4/memory-islands-surface-production-gate.sh` path. That gate ties
`MemoryFactGraph`-backed memory production reports, `validate-island-proof`, `--islands-debug`
sanitizer smoke, `island-proof-fuzz-summary` mutation evidence, leak/resource finalization evidence,
and `surface-v1-linux-web` Surface release evidence into
`memory-islands-surface-production-manifest.json` plus `artifact-hashes.json`. This is no Memory
100% claim, no arbitrary unsafe external pointer safety claim, no complete formal-methods proof, no
full target
parity claim, no all-target Surface claim, and not a clean release-candidate checkout claim unless a
final release audit proves that separate checkout state.

## Supported Now

- Flow indentation syntax for the examples, standard library sources, runtime sources, and
  self-hosted runtime snippets covered by the release gate.
- Core user compiler workflow: `check` and `build`. `check` is the fast no-artifact semantic pass;
  `build` uses the same language safety contract and emits or links artifacts. Other commands are
  release-covered tooling around that workflow, not optional safety levels: `run`, `fmt`, `test`,
  `doc`, `doctor`, `targets`, `features`, `formats`, `new`, `interface`, `project`, `workspace`,
  `smoke`, `eco`, `clean`, `version`, and `lsp`.
- The current `lsp --stdio` surface is a minimal JSON-RPC `"2.0"` server for editor smoke coverage.
  It accepts request `id` values as JSON numbers or strings and echoes the same value and type in
  success or error responses. Notifications omit `id`. Current request coverage includes initialize,
  shutdown, exit, didOpen/didChange/didClose diagnostics, document symbols, hover, completion,
  definition, references, rename, formatting, and code actions. Unknown request methods return
  JSON-RPC `-32601`; malformed params return `-32602`; invalid request envelopes return `-32600`;
  parse failures return `-32700`. For unopened documents, document symbols, completion, formatting,
  code actions, and references return empty arrays, while hover, definition, and rename return
  `null`.
- LSP positions use zero-based UTF-16 code units. Incoming lookup positions and outgoing diagnostic,
  symbol, navigation, rename, formatting, and quick-fix ranges account for Unicode and CRLF lines.
- LSP rename uses top-level symbols from the open document. It skips line comments, block comments,
  and string literals. Invalid Tetra identifiers in `newName` produce JSON-RPC `-32602`. If local
  bindings or parameters make the edit ambiguous, rename returns `null`.
  Project-wide and cross-module rename are outside the current contract.
  Review the resulting diff before accepting a public API rename.
- Native build/smoke coverage for `linux-x64`, plus build-only coverage for `macos-x64` and
  `windows-x64`.
- Linux native target-family promotion is tracked by
  `docs/plans/2026-05/web-targets/linux_x86_x64_x32_full_support_plan.md`. The current strict matrix
  is: `linux-x64` is the supported production Linux baseline; `linux-x86` is build-only/host-probed
  i386 SysV; `linux-x32` is build-only/host-probed x32 SysV with x86_64 registers and 32-bit
  pointer/native-int facts. The current stdlib/runtime capability matrix lives in
  `docs/spec/standard_library/linux_native_target_stdlib_matrix.md`. `linux-x86` now has a
  build-verified self-host logical time-runtime smoke for time-only programs, bounded two-spawn
  actor/task/task-group smokes, single-spawn typed-task/staged typed-task/typed
  task-group/actor-state smokes, and an x86 filesystem+scheduler composition smoke. x86/x32
  no-runtime executable ABI smokes cover stdout writes plus string-literal data, and the ABI reports
  now include `core.net_write(2)` stderr fd runtime smokes and allocator success/failure executable
  smokes for `core.alloc_bytes` plus raw store/load and checked invalid-size/post-`mmap` error exit
  lowering, raw memory bounds executable smokes for `ptr_add` plus byte store/load, raw pointer-slot
  executable smokes for base and direct-`ptr_add` offset `store_ptr`/`load_ptr`, as well as scoped
  island/free executable smokes in normal and debug modes. `linux-x32` now has ABI-report self-host
  time/ bounded two-spawn actor/task/task-group smokes plus single-spawn typed-task/staged
  typed-task/typed task-group/actor-state runtime smokes, an x32 filesystem+scheduler composition
  smoke, plus an x32 `ctx_switch` object smoke, and minimal `fs_exists` filesystem runtime smokes
  now cover both `linux-x86` and `linux-x32`. Both build-only targets also have networking runtime
  smokes for the current `core.net` runtime ABI: `core.net_socket_tcp4`,
  bind/connect/listen/accept4, read/recv/write/send, epoll create/control/wait,
  `core.net_set_nonblocking`, `core.net_set_reuseport`, `core.net_set_tcp_nodelay`, and
  `core.net_close`, backed by their own syscall ABI (`socketcall` plus
  `read`/`write`/`fcntl`/`int 0x80` on i386, x32 syscall-bit numbers on x32, including x32-specific
  `recvfrom`, `setsockopt`, and epoll numbers). The ABI reports build canonical pointer plus
  `c_int`/`c_uint` `@export` object smokes for x86, x64, and x32; x86/x32 also build canonical
  `rawptr`, `nullable_ptr`, `ref`, and ILP32 native/libc scalar `@export` object smokes for `usize`,
  `isize`, `size_t`, `ssize_t`, `native_int`, `native_uint`, `c_long`, and `c_ulong`, while
  function-pointer FFI spellings and wider/float target-layout scalars still emit target-aware
  diagnostics with no output artifact. `linux-x64` also has explicit filesystem+scheduler
  composition, networking runtime, and scheduler-restriction regression smokes so build-only target
  restrictions cannot leak into the production baseline. Surface, distributed actor, and actor
  fanout above 2 still fail with target-aware diagnostics on x86/x32; the ABI reports include
  Surface/distributed no-output evidence instead of counting these as production support. Full
  x86/x32 allocator/free/panic parity is also still unpromoted; the allocator success/failure, raw
  memory bounds, raw pointer-slot base/offset, and island/free smokes are target-specific build
  evidence, not a production memory-runtime claim. `linux-x86` and `linux-x32` must not be described
  as production targets until runtime, stdlib, FFI, ABI, linker, atomic, smoke, fuzz, brutal,
  runner, and artifact-hash gates pass through `tools/internal/repocmd/validate-linux-native-targets` and the
  target metadata is updated in the same evidence-backed change.
- WASM artifact/import preflight for `wasm32-wasi` and `wasm32-web` through `smoke --run=false`,
  with runtime proof coming from the dedicated WASI and web runner smoke reports validated by the
  gate.
- ABI verification v1 records schema `tetra.abi.verification.v1` with scope `p21.1_abi_verification`
  for `linux-x64`, `linux-x86`, `linux-x32`, `macos-x64`, `windows-x64`, `wasm32-wasi`, and
  `wasm32-web`. The report covers the ABI test corpus, struct/enum/slice/String return validation,
  call boundary validation, and FFI `repr(C)` tests. Native rows reuse the existing x86/x32/x64
  classifier, aggregate, object, and FFI diagnostics; wasm rows validate compiler-owned i32 slot ABI
  metadata and backend call arg/return slot matching. This is evidence/report coverage only: it does
  not claim runtime execution for build-only or wasm targets, C ABI for default structs, native C
  aggregate ABI for wasm, performance, or a safe-semantics change.
- Specialization machine-code evidence v1 records schema
  `tetra.optimizer.specialization_machine_code.v1` with scope `p21.2_specialization_v1_v2` for
  generics, protocol/static conformance, extension methods, enum match known cases, optionals, and
  collections. `BuildP21SpecializationMachineCodeWitness` uses `inline-small-pure` plus
  `machine.ScalarIntFunctionFromStackIR` to show a known direct helper call is present before
  optimization, absent from optimized Stack IR, and absent as `OpCall` from verified scalar Machine
  IR after translation validation. Rows tie this witness to P17.2 generic/protocol/extension/SCCP
  evidence and P19.1 caller-owned collection monomorphization. This is evidence/report coverage
  only: it does not add a public optimizer mode, runtime behavior change, dynamic dispatch claim,
  runtime generic values, allocator-backed production collections, layout/ABI freedom, performance,
  or safe-semantics change.
- Full feature surface audit v1 records schema `tetra.language.feature_surface_audit.v1` with scope
  `p22.0_full_feature_surface_audit` for first-class callables, closures, protocols/trait objects,
  runtime generics, advanced enums/pattern matching, async typed errors, structured concurrency,
  modules/packages, macros/metaprogramming, UI/surface, and Eco/capsules. Rows copy
  `FeatureRegistry()` statuses and preserve bounded current, static-only, experimental, unsupported,
  planned, and post-v1 decisions. This is evidence/report coverage only: it does not claim a full v1
  language guarantee, runtime generic values, trait objects, runtime protocol values, a
  macro/metaprogramming system, or full structured concurrency. No cross-platform production UI
  runtime is claimed. Distributed EcoNet, proof-carrying capsules, performance, runtime behavior
  change, and safe-semantics change are also not claimed.
- Local Eco package lifecycle validation for verify, lock generation/validation through `--lock`
  workflows, pack/unpack, vault, stable local publish metadata, beta publish metadata, target-aware
  downloads, and stable/beta TetraHub store fixtures, including local mirror reports and
  single-origin HTTP(S) fetch into a verified local store.
- JSON reports and validators for diagnostics, tests, smoke lists, targets, doctor output, web UI
  smoke, actor transport evidence, artifact hashes, and release state.
- Target-neutral IR verification before lowering results reach public codegen: main metadata,
  function slot metadata, branch labels, stack heights, local slots, returns, calls, unknown
  instructions, and unsupported lowering paths are reported with structured diagnostics.
- Static monomorphized generic functions: generic functions with inferred value arguments are
  parsed, checked, formatted, documented, and specialized with deterministic names across modules.
  After monomorphization, the internal `inline-small-pure` pass may remove tiny generic
  identity/wrapper calls while preserving ABI, proof, and provenance facts. The current truth
  boundary excludes runtime generic values, explicit type arguments, generic structs, higher-ranked
  generics, full protocol-bound generic dispatch, broad specialization optimization, and any dynamic
  dispatch claim.
- Struct layout / ABI representation policy: plain `struct Foo` carries the default Tetra
  representation and does not promise C field order, padding, or ABI layout to user code.
  `repr(C) struct Foo` parses and checks into ABI-locked metadata. `@export` public ABI aggregate
  boundaries require explicit `repr(C)` and reject default-layout structs before codegen.
  `.layout.json` schema version 2 records policy `p21.0_default_layout_freedom_v1`, including
  `compiler_owned_default`, `abi_locked_repr_c`, and `exported_ffi_explicit_repr_c` decision rows.
  Internal layout policy can permit field reordering, padding removal, packing, hot/cold splitting,
  scalar replacement, or AoS-to-SoA transforms for default structs. The policy report describes
  permission. It does not prove that the compiler applied a transform. Explicit layouts stay locked.
  In raw memory, `Bool?` and default enums with one empty case and one `Bool` case use one byte.
  Zero still represents the first case's zero value. Call slots and explicit representations
  keep their existing layout. `*const T?` is an optional raw pointer. `*const (T?)` points
  to optional storage. Raw pointer options keep a tag because a present pointer can contain zero.
  Optimized Linux x64, Linux and macOS ARM64, and wasm32 builds can store private fixed arrays
  of scalar records as columns. If every write fits in a byte or word, the compiler can use
  that width for `i32` or `u32` storage without changing the field's source type or call slots.
  When a loop uses only some fields of a large record, the compiler can place those fields in
  columns and group the remaining fields in a separate record without adding storage.
  Arrays with observable addresses and explicitly represented records keep their row layout.
  For a local scalar record or tuple that only exposes individual fields, the compiler can skip
  storing unused fields. It still evaluates unused initializers that can have effects.
  When a local row is updated and written back to the same element, the compiler can load
  only the required fields and store only the changed fields. Fields written in place keep
  their original widths, and SIMD loads extend compact fields before computing results.
- Portable vectors: `vec2<T>`, `vec3<T>`, and `vec4<T>` name `simd<T, 2>`,
  `simd<T, 3>`, and `simd<T, 4>`. Use fixed-width integer or floating-point
  lanes and a literal lane count from 1 to 64. Construct a vector with
  `vec3<f32>(1.0, 2.0, 3.0)` or initialize an annotated vector with a list.
  Use `x`, `y`, `z`, and `w` for the first four lanes. Indexing reads or
  writes one lane and traps if the index is outside the vector.
  Arithmetic works on matching vectors, one lane at a time. Integer addition,
  subtraction, and multiplication wrap at the lane width. Division and remainder
  use scalar rules. Integer vectors also support bitwise and shift operators.
  A vector is a by-value Tetra type. Its raw storage has the scalar
  lane alignment and no extra lanes; it does not use a C vector calling convention.
  The x64, ARM64, and Wasm backends emit packed arithmetic where supported.
  On x64, the selected CPU tier can use AVX2 or AVX-512F for wide 32-bit integer vectors.
- Long-term verified track evidence: internal P11 libraries now provide a scalar-i32 stable-subset
  differential interpreter that compares source interpreter, stack backend, register backend, and
  optimized backend results; machine-checkable optimizer validation metadata with sha256
  before/after IR hashes; a self-hosting gate that blocks claims until compiler subset, register
  backend, optimizer, allocator/runtime, stdlib, small compiler component, Go-vs-Tetra output
  comparison, deterministic bootstrap, and cross-platform bootstrap evidence are all present; and a
  small formal core spec for values, provenance, borrow/copy, bounds proofs, allocation intent, and
  check-elimination validity; and a security review gate for unsafe APIs, capabilities, memory
  allocator, network runtime, actor runtime, DB protocol, package/Eco system, build scripts, supply
  chain, and required audit artifacts. This is evidence infrastructure, not a public source
  interpreter mode, backend selector, full self-hosting claim, or complete formal-methods proof of
  Tetra, and
  not a security certification or release signoff.
- Static protocol conformance: protocol declarations and `impl Type: Protocol` are checked against
  extension/static methods, including compatible effects, async, throws, parameter ownership
  markers, params, return types, and MVP generic requirement signature shape (`func req<T>(...)`).
  This is static conformance only: no witness tables, trait objects, runtime protocol values, or
  dynamic dispatch model are introduced.
- Generic protocol requirement parsing/checking in MVP form (`func req<T>(...)`) with
  signature-shape conformance checks and no new runtime dispatch model.
- Static protocol-bound generics: generic function type parameters with protocol bounds are
  validated during monomorphization, including same-module and cross-module impl conformance with
  parameter ownership markers, requirement signature shape, and visibility diagnostics. This does
  not introduce calls through generic protocol bounds, witness tables, trait objects, runtime
  protocol values, or dynamic dispatch.
- A named generic function can mark a parameter `move T`, where `T` is one of its type
  parameters. Scalar instances copy the value. Other instances use the existing `consume` mode.
- P22.2 records the protocol / trait-object decision as an evidence-only report,
  `tetra.language.protocol_trait_object_decision.v1` / `p22.2_protocol_trait_object_decision`, with
  decision `keep_static_conformance_only`. The report validates rows for static conformance fast
  path, static protocol-bound generics, runtime existential decision, explicit dynamic-dispatch
  gate, specialization static abstraction, witness-table boundary, trait-object boundary, and
  registry/docs alignment. Its live witnesses parse/check/lower a static protocol impl direct
  `Vec2.draw` `IRCall`, a protocol-bound concrete `id__T_Vec2` direct call, runtime protocol value
  rejection with `unknown type 'Drawable'`, generic-bound requirement-call rejection, and P17/P21
  known-direct specialization evidence. Runtime protocol values, trait objects, witness tables,
  dynamic dispatch, conformance-table lookup, runtime existential ABI, broad protocol
  specialization, performance, runtime behavior changes, and safe-program semantic changes are not
  promoted or claimed.
- Enum payload constructors and exhaustive enum match/catch coverage: positional enum payload
  constructors and payload bindings are supported for match/catch/if-let, with exhaustive unguarded
  enum match/catch checks and stable diagnostics for arity, type, duplicate, default-order, and
  payload syntax errors. Cross-module enum constructor/match paths are checked and lowered; advanced
  ADT constructors, nested destructuring patterns, richer payload algebra, and guard expansion
  remain future/post-v1.
- Function type references in type positions (`fn(T1, T2) -> R`) plus the current Level 0 callable
  MVP for direct local calls of let-bound non-capturing closure values, plus callback-parameter
  calls in callees when the call-site passes a known symbol-backed function-typed local or a direct
  named non-generic non-throwing function/closure symbol. The current safe subset also allows
  returning direct named or otherwise symbol-backed non-generic non-throwing function values from
  functions with function-typed returns, function-typed local-to-local binding
  (`let g: fn(...) -> ... = f`) when signatures match, including snapshot copies from mutable
  function-typed locals, symbol-backed same-module and namespace/selective imported public
  function-typed globals for direct calls plus local function-typed
  initialization/reassignment/direct callback arguments, non-capturing closure-literal
  function-typed globals, same-module mutable global reassignment with direct calls or synchronous
  callback arguments, stable diagnostics for imported mutable function-typed globals that would
  require cross-module global-data ABI, and actor/task boundary diagnostics when a worker directly
  dispatches through a same-module mutable function-typed global, an imported immutable
  function-typed global whose target touches mutable globals, or passes it as a synchronous callback
  argument, passes a same-module or imported symbol-backed callback argument whose target touches
  mutable globals, passes a same-module or imported direct function-typed return-call callback
  argument whose returned target or multi-return target set touches mutable globals, preserves that
  classification through local/field alias returns and returned struct/enum aggregate fields or
  payloads across module boundaries, and inferable same-module/imported generic-symbol initializers,
  and signature-compatible mutable local reassignment among supported function-typed values,
  including target-set-backed parameter-return calls such as `identity(captured)` or
  `callbacks.identity(captured)`. Closure literals assigned to a declared function type or passed
  directly as callback arguments must match the declared parameter arity exactly before lowering.
  Capturing closure literals carry conservative lifetime/ABI evidence through the Level 2 `fnptr`
  fast path and the full-callable handle path described below. `fnptr` remains the compact
  direct-call ABI for up to eight captured environment slots; larger safe by-value captures use a
  fixed 4-slot callable handle for local storage, mutable local reassignment, function-typed
  returns, same-module global snapshots, struct fields, enum payloads, synchronous callback
  arguments, cross-module returned values, aliases, and generated `.t4i` metadata. Mutable
  by-reference captures, pointer/resource captures, and thread-boundary callable escape keep stable
  diagnostics until an explicit ownership/synchronization transfer model exists. Function type
  references may declare a typed-error edge with `fn(...) -> R throws E`; the current runtime
  support for throwing callables is limited to explicitly declared immutable local direct-try
  bindings to concrete symbols or captured closure literals, such as
  `let cb: fn(Int) -> Int throws Boom = risky` or
  `let cb: fn(Int) -> Int throws Boom = fn(x: Int) -> Int throws Boom: ...` followed by
  `try cb(41)`. Captured throwing closure literals are also covered for mutable local reassignment,
  direct callback arguments, function-typed returns, and immutable local struct-field or
  enum-payload direct-try dispatch or aliases, plus mutable local struct-field/enum-payload
  reassignment direct-try dispatch when the declared `fn(...) -> R throws E` signature matches
  exactly. The concrete-symbol slice additionally supports declared function-typed returns of a
  concrete throwing symbol such as `func pick() -> fn(Int) -> Int throws Boom: return risky`
  followed by local direct-try dispatch, plus immutable local struct-field direct-try dispatch and
  enum-payload pattern-bound direct-try dispatch for concrete throwing symbols, plus immutable
  same-module or imported-public function-typed global direct-try dispatch, local aliases, mutable
  local reassignment, direct callback arguments, local struct-field initializer/reassignment, and
  enum-payload reassignment for concrete throwing symbols, plus same-module mutable function-typed
  global direct-try dispatch and direct throwing callback arguments, plus local
  struct-field/enum-payload storage direct-try after compatible concrete throwing-symbol
  initialization or reassignment, plus direct synchronous callback-parameter dispatch through
  `try cb(...)` when the callback parameter type declares the same throws type. Direct calls through
  function-typed locals report unsupported explicit type arguments, arity mismatches, type
  mismatches, and mixed labeled/unlabeled argument lists against the visible callback name; captured
  `fnptr` local semantic-clause violations use the same visible `function-typed callback` phrase.
  Direct calls through function-typed struct fields report unsupported explicit type arguments and
  arity mismatches against the visible field path. Pattern-bound function-typed enum payload calls
  report the same call-shape ownership, and semantic-clause diagnostics against the visible payload
  binding.
- Semantic-clause checker phase 1 for `noalloc`/`noblock`/`realtime`: resolved direct calls,
  closure-symbol calls, and function-typed callback arguments are validated against clause
  contracts. Callback parameters and target-set-backed function-typed values use their declared
  function-type effects when a single concrete symbol is not available; direct calls through
  function-typed locals, struct fields, and globals report violations against the user-visible
  callable name, with captured `fnptr` locals using the visible `function-typed callback` phrase;
  function-typed local, struct-field, and immutable/mutable global callback arguments report
  violations against the visible argument name, and function-typed return-call callback arguments
  use the visible call form such as `pick()`; direct closure literal callback arguments report
  signature/effect/unsupported-throwing diagnostics as `closure literal`, including generic closure
  capture rejections; `realtime` requires `noalloc` and `noblock`.
- Effects and `uses` checker MVP: stable effect names and groups are checked, function calls
  propagate callee effects transitively across resolved direct, generic, protocol, and supported
  callable paths, and missing `uses` declarations are diagnostics. PLIR exposes only
  checker-enforced optimization facts (`pure_call`, `no_heap_allocation`, `no_mem_write`,
  `no_actor_send`, and `no_unknown_escape`) derived from normalized declared effects and mutable
  global analysis. This is a static MVP; it does not infer effects or claim proof-level
  effect-system guarantees.
- Capabilities and unsafe boundary MVP: `cap.io` and `cap.mem` are opaque tokens obtained only
  inside `unsafe` blocks; raw memory/MMIO operations require the matching `uses` effects, an
  `unsafe` boundary, the required capability argument, and capsule permissions for attenuated
  capability groups. Raw slice headers can be constructed only by the audited unsafe
  `core.raw_slice_*_from_parts(ptr, len, cap.mem)` builtin family; those values are treated as
  external provenance until stronger facts are proven. This is compile-time gating with minimal
  current backend lowering, not a broad safe-code capability construction model. On `wasm32-wasi`
  and `wasm32-web`, raw unsafe allocation, capability-token construction, raw memory access, MMIO,
  pointer arithmetic, and context switching are blocked by compile-time target diagnostics before
  WASM backend emission; safe slices and the current compile-compatible scoped island path remain
  available.
- Safe slice and String byte view constructors: `xs.window(start, count)`, `xs.prefix(count)`,
  `xs.suffix(start)`, `xs.borrow()`, `xs.copy()`, and `xs.copy_into(dst)` are supported for `[]u8`,
  `[]u16`, `[]i32`, and `[]bool`; `String` supports the same byte-oriented
  `window`/`prefix`/`suffix`, `borrow()`, `copy()`, and `copy_into(dst: inout []u8)` surface. Views
  operate on byte offsets and byte lengths, not Unicode scalars or grapheme clusters. Checked view
  constructors reject negative inputs and out-of-range windows before constructing the view, derive
  provenance from the source value, preserve `len_stable` when the source provenance is known, and
  never make slice or String `ptr`/`len` assignable in safe code. Explicit `borrow()` creates a
  no-allocation immutable view with `borrowed_imm`, `no_escape`, and preserved `derived_window` PLIR
  facts. Borrowed return signatures are supported for the same slice view types and for
  byte-oriented `String` via `-> borrow []u8`, `-> borrow []u16`, `-> borrow []i32`,
  `-> borrow []bool`, and `-> borrow String`; generated interfaces preserve that return ownership
  across module boundaries. A borrowed return must come from one safe nonlocal source such as a
  parameter or compatible borrowed return. Borrowed views cannot escape through owned returns,
  global storage, actor boundaries, the current typed task transfer surface, closure escape, consume
  parameters, or hidden struct/enum/optional/generic aggregate payloads unless copied. Explicit
  `copy()` creates owned storage with new known provenance, and `copy_into` writes into a
  caller-owned destination after checking the destination length. Bounds reports show proof-tagged
  check removal for `for` loops over valid views when the loop guard dominates the indexed load;
  allocation/proof reports distinguish borrowed no-allocation views and borrowed returns from owned
  copy allocation intent; statically invalid String view constructors do not receive false
  `index_in_range` facts. This is not a named-lifetime system, generic lifetime parameter model,
  arbitrary borrowed aggregate return surface, full Unicode String model, or Rust-like borrow
  checker.
- Slice constructor allocation-length contract: `core.make_u8`, `core.make_u16`, `core.make_i32`,
  `core.make_bool`, and the matching `core.island_make_*` constructors treat the argument as a
  logical element count. `n == 0` returns a valid empty slice (`len == 0`, pointer `0` on the
  implemented empty fast paths), `n < 0` traps or rejects before allocation, and byte-size overflow
  traps or rejects before allocation. On island constructors the negative, zero, and byte-size
  overflow checks run before island metadata access where the native backend implements island
  storage. PLIR records element type, element size, length expression, and zero/negative/overflow
  guard status; allocation reports distinguish valid empty, normal, rejected negative, rejected
  overflow, and runtime-guarded dynamic lengths. These semantics do not depend on `--explain` or
  report flags.
- Privacy and consent checker MVP: `uses privacy` requires a `privacy` semantic clause, recursive
  signature detection (parameter/return/throws) unwraps `?` and `[]` layers and treats `secret.*` as
  secret-bearing, such signatures require `consent(<token>)`, the consent parameter must have
  `consent.token` type, and privacy builtins require the privacy effect plus consent token. Lowering
  currently uses a minimal local contract (`consent_token` lowers to an opaque runtime sentinel,
  consent clauses validate exact sentinel equality, and `secret_seal_i32`/`secret_unseal_i32`
  preserve payload value while evaluating token arguments). This is static auditing and
  call-shape/lowering-shape enforcement, not cryptographic isolation or distributed consent
  enforcement.
- Budget clause lowering MVP: `budget(<non-negative integer constant>)` requires `uses budget`, and
  lowering emits deterministic budget guard instructions with stable local-slot metadata. The
  checker also applies a conservative static cross-edge guardrail: direct calls, `core.spawn`, and
  `core.task_spawn_*` edges into `budget(N)` functions/workers require a caller budget context of at
  least `N`; the edge call charge remains covered by the caller's local lowering guard. `budget(0)`
  remains a deterministic local failure-before-call path. Budget exhaustion has a stable local ABI:
  non-throwing functions return zero/default result slots, while throwing functions return
  zero/default error payload slots with trap status `1`. This is deterministic local lowering plus
  static edge validation, not aggregate runtime-wide accounting, process abort semantics, or
  distributed budget enforcement.
- Safety production core is current for the `v0.4.0` local profile. The release-covered core
  combines ownership/lifetime/borrow/consume/inout checks, resource finalization with stable
  `TETRA2101` JSON diagnostics for resource use-after-free, double-join, ambiguous-provenance, and
  same-module/cross-module struct-field and enum-payload alias use-after-free, including
  same-module/cross-module struct-field and enum-payload alias use-after-free with stable
  `TETRA2101` JSON diagnostic evidence, plus island transfer non-local-payload cases, callable
  escape diagnostics, effects/capabilities/ privacy/consent/budget policy, unsafe boundaries,
  actor/task transfer safety, and pointer/MMIO/memory capability gates. Unsupported distributed,
  cryptographic, formal-proof, runtime-wide, and broader synchronization claims remain explicit
  boundaries rather than hidden promises.
- Top-level globals (`var`/`val`/`property`) in the current global pipeline: compile-time constant
  initializers for scalar MVP types plus `String`/`str` when the initializer is a string literal.
  Function-typed globals may be initialized with a same-module or imported direct named function
  symbol, called directly, assigned into local function-typed values, used as mutable local
  reassignment sources, and passed as synchronous callback arguments. Direct calls through
  function-typed globals enforce the declared global function type's argument count, positional type
  checks, and positional ownership markers, effect/semantic-clause checks, and report diagnostics
  against the user-visible global callable name; explicit type arguments on those value calls are
  rejected against the same user-visible global callable. Same-module mutable function-typed globals
  may be reassigned to compatible direct named function symbols and then called directly or passed
  through synchronous callback arguments, returned from function-typed return paths, or snapshotted
  into local or nested local struct fields or enum payloads for supported direct calls or
  synchronous callback arguments, including through known returned struct fields or enum payloads.
  Imported mutable function-typed globals are rejected with a stable boundary diagnostic until
  cross-module global-data ABI exists. Imported functions may accept structs with function-typed
  fields and call those fields when the caller passes a known local struct value or direct
  namespace/selective imported struct constructor carrying a closure literal or captured `ptr`
  closure local within the Level 2 `fnptr` envelope. Imported functions may also accept enums with
  function-typed payloads and call pattern-bound payload callbacks when the caller passes a known
  local enum value, direct enum-returning call, or direct namespace/selective imported enum
  constructor argument carrying a supported callable target. Mutable non-function globals reject
  direct assignment from borrowed `ptr` parameters, and the same global-assignment escape diagnostic
  is used for region-backed borrowed values when those values are present in a supported assignment
  source. Other non-constant/non-literal and unsupported-type initializers remain rejected.
- Top-level `property` declarations mapped onto the current global pipeline.
- Top-level language `capsule` declarations accepted as compile-time metadata only
  (duplicate-key/key-shape/value-shape checks; no runtime/codegen impact).
- Native-first `[]u16` slice support including `make_u16` and `core.island_make_u16`.
- `[]bool` slice support including `make_bool` and `core.island_make_bool`. In the current MVP
  lowering path, bool-slice allocation reuses the existing i32-width slice layout. `make_bool` is
  available on native and WASM targets, while `core.island_make_bool` follows the current island
  runtime boundary (native runtime scope); WASM targets provide compile-compatible island IR
  fallback (`island_new` handle token, `island_make_*` mapped to linear heap slice allocation by
  element width, `island_free` no-op).
- Ownership markers MVP for `borrow`, `inout`, and `consume` call-site contracts. The current
  checker covers local-call marker validation, ownership-path alias rejection,
  same-module/cross-module struct-field and enum-payload partial consume with sibling-path reuse and
  whole-value call/let/return rejection with stable `TETRA2101` CLI JSON diagnostics, including
  stable CLI JSON evidence for same-module/cross-module whole-copy rejection after partial
  struct/enum consume, same-module/cross-module enum wrapper-constructor rejection after partial
  consume with stable `TETRA2101` CLI JSON evidence, mutable struct-field, whole-struct, or
  whole-enum reinitialization after partial field/payload consume, same-module/cross-module
  optional-payload whole-value rejection after payload consume/free with stable TETRA2101 JSON
  diagnostic evidence, use-after-`consume`, same-module and cross-module interprocedural
  enum-payload and if-let/match optional-payload return resource alias double-free, including nested
  struct-field and enum-payload optional resource wrappers with stable same-module/cross-module
  `TETRA2101` CLI JSON evidence, same-module/cross-module task-handle/task-group if-let/match
  optional-payload join/close aliases with stable TETRA2101 CLI JSON evidence, and borrow escape
  diagnostics for returns, owned/inout calls, and supported mutable global assignment boundaries,
  including borrowed `ptr` parameters, same-module/cross-module scalar `ptr` `consume` and `inout`
  assignment, same-module/cross-module borrowed ptr-containing aggregate parameters including nested
  inout/global assignment paths, including same-module/cross-module whole-aggregate global
  assignment with stable `TETRA2102` JSON diagnostic evidence, same-module/cross-module
  ptr-containing enum whole-value global assignment with stable `TETRA2102` JSON diagnostic
  evidence, and stable same-module/cross-module global field target assignment with stable
  `TETRA2102` JSON diagnostic evidence, same-module/cross-module aggregate and nested-aggregate
  global field escapes with stable `TETRA2102` JSON diagnostic evidence, same-module/cross-module
  pattern-bound enum payload aliases and if-let/match optional payload aliases including scalar
  return, owned/consume/inout call, inout-assignment, and global-assignment escapes, with stable
  TETRA2102 JSON diagnostic evidence for same-module/cross-module ptr enum-payload
  return/global/inout assignment escapes, same-module/cross-module ptr optional-payload
  return/global/inout assignment escapes with stable TETRA2102 JSON diagnostic evidence plus
  same-module/cross-module ptr-containing/nested aggregate owned/consume/inout call rejections with
  stable TETRA2101 JSON diagnostic evidence, same-module/cross-module ptr enum-payload
  owned/consume/inout call rejections with stable TETRA2101 JSON diagnostic evidence,
  same-module/cross-module ptr optional-payload owned/consume/inout call rejections with stable
  TETRA2101 JSON diagnostic evidence, and same-module/cross-module slice optional-payload
  owned/consume/inout call rejections with stable TETRA2101 JSON diagnostic evidence, and
  same-module/cross-module borrowed scalar `ptr` escapes through ptr-containing struct `inout`
  assignment, same-module/cross-module fixed-array alias return plus direct global assignment,
  optional global assignment, and inout-assignment escapes with stable `TETRA2102` diagnostic
  evidence and borrowed string alias return/global assignment escapes with stable `TETRA2102` CLI
  JSON evidence, slice-containing struct literal/alias/nested struct/enum-payload return, struct
  `inout` assignment, and enum direct/alias return escapes with stable same-module/cross-module
  `TETRA2102` CLI JSON evidence, slice-containing struct/enum owned/consume/inout call escapes with
  stable same-module/cross-module and imported direct `TETRA2101` CLI JSON evidence, function-typed
  value/struct-field/enum-payload callback slice-containing struct/enum owned/consume/inout call
  rejections with stable TETRA2101 JSON diagnostic evidence, ptr/slice optional assignment
  return/owned/consume/inout escape, including stable same-module/cross-module
  `TETRA2101`/`TETRA2102` CLI JSON evidence for slice optional assignment owned/consume/inout and
  return escapes, same-module/cross-module slice optional payload binding owned/consume/inout call,
  `inout` assignment, and global assignment escapes with stable `TETRA2101`/`TETRA2102` CLI JSON
  evidence, same-module/cross-module direct slice global assignment with stable `TETRA2102` JSON
  diagnostic evidence, same-module/cross-module optional ptr global assignment with stable
  `TETRA2102` JSON diagnostic evidence, and same-module/cross-module optional aggregate global
  assignment with stable TETRA2102 JSON diagnostic evidence, same-module/cross-module ptr optional
  assignment if-let/match global escape with stable TETRA2102 JSON diagnostic evidence,
  same-module/cross-module slice optional-payload inout/global assignment escapes with stable
  TETRA2102 JSON diagnostic evidence, same-module/cross-module nested slice enum-payload
  return/inout/global assignment escapes with stable TETRA2102 JSON diagnostic evidence,
  same-module/cross-module nested slice struct return/inout/global assignment escapes with stable
  TETRA2102 JSON diagnostic evidence, same-module/cross-module ptr enum alias return escape with
  stable TETRA2102 JSON diagnostic evidence, and same-module/cross-module ptr-containing aggregate
  whole/field/alias/nested-field return escapes with stable TETRA2102 JSON diagnostic evidence,
  same-module/cross-module whole-aggregate global assignment with stable `TETRA2102` JSON diagnostic
  evidence, same-module/cross-module generic slice-containing struct/enum aggregate
  owned/consume/inout instantiations with stable `TETRA2101` CLI JSON evidence, local aliases
  returned directly, inside ptr-containing aggregate literals, or through ptr-containing
  struct-field or enum-payload aggregate aliases, passed as ptr-containing struct/enum aggregate
  arguments to direct owned/consume/inout parameters, including same-module/cross-module
  monomorphized generic aggregate parameters and optional `ptr?` generic owned/consume/inout
  instantiations with stable `TETRA2101` CLI JSON evidence plus same-module/cross-module generic
  borrow-aggregate/optional-ptr return diagnostics with stable `TETRA2102` CLI JSON evidence and
  imported direct owned/consume/inout call boundaries for optional ptr, struct, enum-payload, and
  nested ptr-containing aggregate arguments, including imported direct ptr-containing/nested
  aggregate owned/consume/inout call rejections with stable TETRA2101 JSON diagnostic evidence,
  same-module/cross-module protocol impl parameter ownership matching plus same-module/cross-module
  protocol impl parameter ownership mismatch diagnostics with stable TETRA2001 CLI JSON evidence,
  and same-module/cross-module generic protocol requirement parameter ownership mismatch diagnostics
  with stable TETRA2001 JSON diagnostic evidence, or function-typed callback
  value/struct-field/enum-payload owned/consume/inout parameters including same-module/cross-module
  function-typed value/struct-field/enum-payload optional `ptr?` owned/consume/inout arguments with
  stable `TETRA2101` CLI JSON evidence, assigned into ptr-containing `inout` aggregate parameters,
  or assigned to globals.
- Resource lifetime MVP for task handles, task groups, island handles, region-backed slices,
  optional region wrappers, and structs containing those resources. Common local scopes and
  control-flow merges are checked conservatively; branch/match/loop task-handle maybe-joined,
  task-group maybe-closed, and island maybe-freed merge diagnostics, branch/match/loop resource
  finalization merge diagnostics with stable `TETRA2101` JSON evidence, stable `TETRA2101`
  task-group use-after-close CLI JSON diagnostics, same-module/cross-module struct-field and
  enum-payload alias use-after-free CLI JSON diagnostics, double-use, same-module/cross-module
  nested struct-field and enum-payload optional resource-wrapper alias use-after-free CLI JSON
  diagnostics, same-module/cross-module task-handle/task-group struct-field/enum-payload join/close
  aliases including same-module/cross-module task-handle struct-field/enum-payload alias join
  diagnostics with stable TETRA2101 JSON diagnostic evidence and same-module/cross-module task-group
  struct-field/enum-payload alias close diagnostics with stable TETRA2101 JSON diagnostic evidence,
  same-module/cross-module enum-constructor return resource aliases with stable TETRA2101 CLI JSON
  evidence, same-module/cross-module monomorphized generic struct task-handle/task-group/island
  resource aliases with stable TETRA2101 CLI JSON evidence, same-module/cross-module transitive
  interprocedural task-handle/task-group/island resource aliases with stable TETRA2101 CLI JSON
  evidence, same-module/cross-module task-handle/task-group optional-payload join/close aliases with
  stable TETRA2101 CLI JSON evidence, ambiguous provenance, and ambiguous lifetime merges are
  diagnostics rather than proof obligations solved by a full SSA analysis.
- Lifetime SSA local join solver is current since `v0.4.0` for branch, match, and loop flow
  snapshots over ownership consume state, resource finalization state, optional region-wrapper
  escapes with stable `TETRA2102` diagnostics, same-module and interface-only cross-module per-field
  interprocedural region summaries for aggregate returns from multiple island parameters, including
  optional aggregate wrappers, enum payload wrappers, branch aggregate wrappers, match aggregate
  wrappers, if-let aggregate wrappers, mixed safe/provenance aggregate branch and match returns, and
  optional mixed safe/provenance aggregate branch merges, and maybe-consumed diagnostics. Broader
  interprocedural lifetime proofs, broad alias modeling, race proofs, and full formal lifetime
  guarantees remain under full-v1 scope.
- Mutable by-reference captures, including callable mutable-capture global-escape and heap-escape,
  callable pointer/resource capture escape, function-typed storage/return unsupported capture
  rejection, captured callable or function-typed parameter global-storage escape, unsupported
  function-value escape outside the fnptr ABI, capturing closure raw-ptr escape, captured closure
  explicit type-arg rejection, function-typed explicit type-arg rejection, unsupported
  function-value call, generic closure capture and generic callback-closure capture rejection,
  generic closure pointer/direct-call rejection, imported mutable function-typed global boundary
  diagnostics, and thread-boundary callable escape keep `stable JSON diagnostics` until a separate
  synchronization and ownership-transfer model is release-gated.
- Actor/task transfer safety MVP for local worker entrypoints, sendable scalar and supported
  structural results, handle transfer, actor/task use-after-transfer diagnostics with stable
  `TETRA2101` CLI JSON evidence, island transfer non-local-payload rejection with stable `TETRA2101`
  CLI JSON evidence, branch/match/loop actor consume reuse diagnostics with stable `TETRA2101` CLI
  JSON evidence, same-module/cross-module transitive actor consume alias diagnostics with stable
  `TETRA2101` CLI JSON evidence, same-module/cross-module monomorphized generic struct actor consume
  alias diagnostics with stable `TETRA2101` CLI JSON evidence, same-module/cross-module actor/task
  if-let/match optional-payload alias transfer diagnostics with stable TETRA2101 JSON diagnostic
  evidence, same-module/cross-module actor if-let/match optional-payload, struct-field, and
  enum-payload consume alias diagnostics including same-module/cross-module actor
  struct-field/enum-payload alias transfer diagnostics with stable TETRA2101 JSON diagnostic
  evidence, same-module/cross-module task-handle struct-field/enum-payload alias transfer
  diagnostics with stable TETRA2101 JSON diagnostic evidence plus same-module/cross-module
  task-handle struct-field/enum-payload alias join diagnostics with stable TETRA2101 JSON diagnostic
  evidence, release-covered cooperative `core.task_group_cancel` wake/join behavior,
  same-module/cross-module task_group_cancel return provenance diagnostics with stable TETRA2101 CLI
  JSON evidence, and task group lifecycle status/close smokes. Worker entrypoints are additionally
  checked at the declared effect boundary: actor/runtime scheduling effects remain allowed for the
  MVP scheduler surface, while raw memory allocation/access, capability, MMIO, islands,
  linker/control, and privacy effects are conservative diagnostics when present on the worker effect
  surface. IO and budget remain covered by their existing effect and budget-context checkers. For
  typed actor messages, P6.1 sendability requires small scalars to copy, borrowed `String`/slice
  views to use explicit `.copy()`, and unknown unsafe provenance to have an audited unsafe send
  contract. Checked ownership transfer applies to `island` payload paths, and the local typed
  mailbox now supports a narrow zero-copy move for an island-backed slice when the same payload
  carries the owning `island`; sender-side use after send is rejected and `--explain` writes
  actor-transfer evidence. P6.2 actor-transfer evidence includes typed-mailbox `message_schema`,
  fixed local capacity/backpressure metadata, and per-payload copy/move ownership rows. Actor/task
  handles in typed message payloads, unknown raw pointers, and distributed pointer/region zero-copy
  transfer remain outside this transfer contract and are rejected by the current value-only payload
  rule. This is a conservative local MVP; it does not claim distributed actor safety, full
  race-safety proofs, full cancellation semantics, or structured concurrency.
- Typed task handle wrappers support slot counts `2..8` on the builtin runtime path (`2..4` direct,
  `5..8` staged). `--runtime=auto` selects builtin for this surface, while `--runtime=selfhost`
  currently rejects typed task handles. Layouts above `8` are rejected.

## Future Or Limited

- Full `v1.0.0` language guarantees remain future work.
- The `v0.4.0` scope contract lives in `docs/spec/flow/v0_4_scope.md`. It records the promoted
  slices and the candidates that remain experimental or reporting-only.
- Distributed EcoNet, hosted production TetraHub publishing, global trust scoring, hub federation,
  and proof-carrying capsules remain post-v1 unless explicitly promoted.
- `actors.distributed-runtime` is current for the Linux-x64 runtime path. The production claim
  covers the builtin Linux-x64 lowering/runtime integration with the `actornet` loopback TCP broker,
  distributed node identity, remote actor handles, network mailbox send/receive for i32, tagged, and
  typed frames, missing-node failure/status propagation, and compatibility with the existing
  cooperative task cancel/join handles.
- Distributed actor evidence must be executable evidence:
  `scripts/release/v0_4_0/distributed-actors-linux-x64-smoke.sh` builds a fresh CLI, starts
  `tetra actor-net`, compiles and runs Linux-x64 actor nodes, writes a
  `tetra.actors.distributed-runtime.v1` report, and validates it with
  `go run ./tools/cmd/repo validate-distributed-actor-runtime`. A `tetra.actors.transport.v1` report or
  `validate-actor-transport` run remains transport-only evidence and is insufficient by itself.
- Non-Linux-x64 distributed actor targets, multi-threaded scheduling, and broader
  structured-concurrency guarantees beyond the documented cooperative task group handles remain
  outside this claim unless separately promoted.
- P6.3 per-core actor scheduling is represented by a checked prototype model in
  `compiler/runtime/parallelrt` and by required `tetra.parallel.production.v1` benchmark rows. That
  evidence covers single-core compatibility, two-core work stealing, bounded typed mailboxes, actor
  ping-pong/fanout comparison, and zero-copy owned-region message transfer; it does not promote the
  production runtime to a full per-core worker scheduler.
- A full TechEmpower-compatible web stack is still broader than the current stable Tetra source
  surface: no production HTTP server, full HTTP header/body parser, full event-loop abstraction,
  io_uring path, per-core worker runtime, broad socket-option API, or PostgreSQL socket/database
  runtime is supported by the current `v0.4.0` profile. `lib.core.net` now provides executable
  linux-x64 TCP socket open/bind/connect/listen/accept/read/recv/write/send/nonblocking/close
  helpers, `SO_REUSEPORT` and `TCP_NODELAY` helpers, plus epoll
  create/add-read/add-read-write/mod-read/mod-read-write/delete/wait-one and wait-one-into readiness
  flag helpers, `SOCK_NONBLOCK`/`SOCK_CLOEXEC` accept helpers, and
  `EPOLLIN`/`EPOLLOUT`/`EPOLLERR`/`EPOLLHUP` predicates for local client/server slices.
  `lib.core.http` now provides executable HTTP/1.1 String and byte-buffer request-line routing,
  byte-buffer request-head framing for pipelined local server slices, and response byte-buffer
  helpers. `lib.core.json` provides executable JSON byte-buffer helpers for response body
  construction. `lib.core.postgres` now provides executable PostgreSQL wire-frame byte-buffer
  helpers for startup, simple query, extended-query Parse/Bind/Describe/Execute/Sync,
  RowDescription/DataRow/CommandComplete/ReadyForQuery inspection, and terminate messages. Real
  transport and full database APIs remain separate from `lib.core.networking` policy helpers and
  still require broader `lib.core.net` event-loop/socket-option expansion and `lib.core.postgres`
  driver/pool layers.
- The internal P7 runtime evidence includes `compiler/runtime/stdlibrt` region-aware
  collection/buffer storage planning, `jsonrt.ParseValueView` borrowed JSON string/byte views with
  region copies for escaped strings, `httprt.ParseRequestView` allocation-free request-head parsing
  with borrowed header views, and `pgrt` borrowed DataRow/binary int4 helpers. These are runtime
  evidence paths for the local web stack. The stable generic collection source surface is limited to
  caller-owned slice views in `lib.core.collections.Vec<T>` and `HashMap<K,V>` plus narrow common
  lookup specializations. P19.1 also has a checked truth-bench-harness dry-run
  `p19.1_generic_collections` hash-table artifact with Tetra/C++/Rust rows, matching algorithm/input
  metadata, and Tetra proof/allocation/bounds/perf report paths. This does not promote
  allocator-backed production `Vec<T>`/`HashMap<K,V>` runtimes, generic hashing/equality, or
  measured C++/Rust speed parity. It makes no external benchmark claim for TechEmpower. P21.2
  specialization machine-code evidence may cite these rows only for caller-owned monomorphized
  collection helper evidence; it does not promote a broader collection runtime.
- P19.2 foundation evidence adds `tetra.stdlib.http_json.production_stack.v1` coverage for HTTP/1.1
  request-head parsing, pipelined request heads, headers/body/keep-alive metadata, zero-heap
  request-view evidence, JSON parse/stringify, response building, an internal per-server UTC-second
  Date cache helper, Linux `netrt.Writev`/`netrt.Sendfile` helper evidence, and a checked
  `p19.2_http_json_source_first` truth-bench-harness dry-run artifact. That artifact has Tetra-only
  `HTTP plaintext` and `HTTP JSON` rows and Tetra proof/allocation/bounds/P19.2 coverage paths. It
  is not a full production web-stack promotion. It makes no official result claim for TechEmpower,
  no PostgreSQL production-stack claim, no P20 performance matrix claim, no C++/Rust parity claim,
  no source-level cached-date API claim, no cross-worker Date cache claim, no `webrt.flush`
  scatter/gather integration claim, no HTTP static-file sendfile path claim, no zero-copy production
  file-serving claim, no non-Linux writev/sendfile parity claim, and no measured speed comparison
  claim.
- P19.3 closure evidence adds `tetra.stdlib.postgresql.production_driver.v1` coverage for
  startup/SCRAM, prepared statements, binary int4 helpers, pooling/backpressure, borrowed DataRow
  decode, local `/db`, `/queries`, `/updates`, and `/fortunes` endpoint correctness, and a checked
  `p19.3_postgres_source_first` truth-bench-harness dry-run artifact. That artifact has Tetra-only
  `DB single query`, `DB multiple queries`, `DB updates`, and `DB fortunes` rows plus Tetra
  proof/allocation/bounds/P19.3 coverage paths. The closure also requires
  `validate-techempower-report` to accept the checked local SCRAM semantic report, `/db` matrix
  report, and `/queries`/`/updates`/`/fortunes` matrix report. It is not a full source-level
  PostgreSQL driver API or external production database deployment. It makes no official result
  claim for TechEmpower, no production database benchmark claim, no P20 performance matrix claim, no
  C++/Rust parity claim, no measured speed comparison claim, and no runtime behavior change claim.
- P8 benchmark evidence is tooling-level claim discipline, not a new language semantic mode.
  `tools/cmd/truth-bench-harness` validates the default full local Tetra/C/C++/Rust benchmark matrix
  with compiler-version, target-CPU, binary-size, runtime, proof, allocation, and bounds report
  evidence. It also validates named bounded scopes such as `p19.1_generic_collections` and
  `p19.2_http_json_source_first` when a slice needs a checked artifact before the full P20 matrix.
  Compiler `.perf.json` reports list performance blockers, and no fastest-language claim, no
  C++/Rust parity claim, no production-web-stack claim, and no external benchmark claim for
  TechEmpower may be made without matching official evidence.
- P11 verified-track evidence is intentionally internal. The stable scalar-i32 subset lives in
  `compiler/driver/differential`; it interprets stack IR and Machine IR for small scalar/loop
  cases, compares them with a source interpreter and optimized stack IR, and rejects lane
  mismatches. The translation-validation metadata builder in `compiler/ir/validation` records
  machine-checkable hashes and validation counters for optimization passes, while
  `compiler/driver/selfhostgate` keeps self-hosting blocked until compiler subset, backend,
  optimizer, allocator/runtime, stdlib, compiler component, output comparison, deterministic
  bootstrap, and cross-platform bootstrap evidence are present. `compiler/ir/formalcore`
  validates the small formal-core concept/rule inventory for values, provenance, regions,
  borrow/copy, bounds proofs, allocation length contracts, allocation intent, raw pointer bounds
  metadata, and check-elimination validity; it is not a full language formalization.
- P23.0 translation validation v2 is current as internal evidence: `tetra.translation.validation.v2`
  records registered optimizer pass coverage, symbolic scalar equivalence, supported i32 slice
  memory samples, loop and call/inlining differential samples, bounds proof preservation, allocation
  plan preservation, and sha256 before/after optimization metadata. It is not a complete
  formal-methods proof,
  exhaustive optimizer completeness claim, broad memory/alias model, broad loop theorem prover,
  performance claim, runtime behavior change, or safe-program semantics change.
- P23.1 fuzz/property/differential expansion is current as internal evidence:
  `tetra.fuzz.property.differential.v1` records generated parser/checker programs, PLIR/lowering
  verifier cases, backend differential matrix randomized samples, host-supported Linux x64 native
  differential evidence or an explicit unavailable boundary, runtime allocator properties,
  actor-transfer stress diagnostics, fuzz nightly summary gate artifacts, and reduced single-sample
  mismatch reproducers. It is not exhaustive fuzzing, a full program-correctness proof, a full
  native differential suite for every target, a performance claim, a runtime behavior change, or a
  safe-program semantics change.
- P23.2 formal core v1 is current as internal evidence: `tetra.formal_core.v1` records values,
  borrows and owned/copy, provenance and regions, bounds proof id semantics, allocation length
  contracts, allocation intent lowering, raw pointer bounds metadata, and check-elimination validity
  through existing machine checks. This is not a complete formal-methods proof claim, no broad
  language theorem prover,
  unsafe-policy change, runtime behavior change, safe-program-semantics change, performance claim,
  public source interpreter, or public backend selector.
- P23.3 self-hosting gate v1 is current as internal evidence: `tetra.self_hosting.gate.v1` records
  the self-host subset boundary, current backend/optimizer/allocator/runtime/stdlib evidence, and
  explicit blockers for small compiler component compile, Go compiler output vs Tetra-compiled
  output comparison, deterministic bootstrap chain, and cross-platform bootstrap story. The current
  report requires `SelfHostingClaimed=false` and `GateDecision.Allowed=false`; it is not a
  self-hosting claim, deterministic bootstrap chain, cross-platform bootstrap story, runtime
  behavior change, safe-program-semantics change, performance claim, public backend selector, or
  public source interpreter.
- P24.0 security review gate v1 is current as internal audit evidence:
  `tetra.security.review_gate.v1` records unsafe API surface, capability surface, memory allocator,
  network runtime, actor runtime, DB protocol, package/Eco system, build scripts, supply chain, and
  the required artifacts `docs/audits/security/security-review.md`,
  `docs/audits/security/threat-model.md`, `docs/audits/security/unsafe-surface-map.md`, and
  `docs/audits/security/capability-surface-map.md`. It reuses existing validators for runtime
  allocation contracts, raw-pointer bounds metadata, IO readiness coverage, actor production
  boundaries, PostgreSQL protocol coverage, Eco validator paths, release security-review scripts,
  and artifact presence. It is not security certification, an external penetration test, CVE-free
  status, release security signoff, runtime behavior change, safe-program-semantics change, or a
  performance claim.
- Networking runtime boundary: TechEmpower-compatible web stack evidence has no production HTTP
  server, full HTTP header/body parser, full event-loop abstraction, io_uring path, per-core worker
  runtime, or database deployment claim. `lib.core.net` now provides executable linux-x64 TCP socket
  open/bind/connect/listen/accept/read/recv/write/send/nonblocking/close helpers, `SO_REUSEPORT`
  and `TCP_NODELAY` helpers, plus epoll
  create/add-read/add-read-write/mod-read/mod-read-write/delete/wait-one,
  wait-one-into readiness flag helpers, `SOCK_NONBLOCK`/`SOCK_CLOEXEC`, and
  `EPOLLIN`/`EPOLLOUT`/`EPOLLERR`/`EPOLLHUP` predicates. `lib.core.http` now provides executable
  HTTP/1.1 String and byte-buffer request-line routing, byte-buffer request-head framing, and
  response byte-buffer helpers. `lib.core.json` provides executable JSON response byte-buffer
  helpers. `lib.core.postgres` provides wire-frame byte-buffer helpers for
  Parse/Bind/Describe/Execute/Sync and RowDescription/DataRow/CommandComplete/ReadyForQuery.
  `lib.core.net` event-loop/socket-option expansion remains future work.
  Networking parser nonclaims: parser, full event-loop abstraction, io_uring path, per-core worker
  runtime.
- P24.1 runtime hardening v1 is current as internal audit evidence: `tetra.runtime.hardening.v1`
  records deterministic traps, OOM policy, the stack overflow guard boundary, integer overflow
  semantics, allocator corruption instrumentation, region double-free/use-after-free
  instrumentation, actor mailbox overflow policy, and network parser limits. It reuses current
  allocation contracts, region/small-heap runtime ABI evidence, typed mailbox overflow evidence,
  actor production-boundary audit, HTTP/PostgreSQL parser limits, backend trap/stack-depth checks,
  and optimizer overflow-semantics checks. It is not a full runtime-hardening proof, full
  stack-overflow protection, OOM recovery guarantee, full allocator-corruption detection proof,
  production actor-mailbox promotion, runtime behavior change, safe-program-semantics change, or a
  performance claim.
- P24.2 compatibility/stability v1 is current as internal audit evidence:
  `tetra.compatibility.stability.v1` records stable diagnostic codes, versioned report schemas,
  manifest compatibility checks, a breaking-change migration guide, and a deprecation policy. It
  reuses `DiagnosticCodeRegistry`, `tools/internal/repocmd/validate-diagnostic`, P21-P24 schema constants,
  `tools/internal/repocmd/validate-manifest`, `docs/generated/manifest.json`,
  `docs/spec/policy/api_diff_policy.md`, `docs/release/policy/breaking-change-migration-guide.md`,
  `docs/release/policy/deprecation_policy.md`, `docs/release/v1_0/v1_0_x_maintenance_policy.md`, and
  `docs/spec/standard_library/stdlib_naming_versioning.md`. It is not a full backward compatibility
  guarantee for all future versions, diagnostic-message freeze, automatic migration promise,
  manifest/runtime ABI stability promise, runtime behavior change, safe-program-semantics change, or
  a performance claim.
- Callable Level 1 is current since `v0.4.0`: the production claim covers non-capturing,
  symbol-backed function-typed locals, immutable aliases, target-set-backed aliases of
  function-typed parameters, callback parameters, function-typed parameter storage into local struct
  fields with direct field calls or synchronous callback arguments, function-typed parameter storage
  into enum payloads with direct payload calls, mutable local enum reassignment, returned enum
  propagation, or synchronous callback arguments, direct named function/closure symbols,
  symbol-backed function-typed returns, declared function-typed local initializers, symbol-backed
  same-module and namespace/selective imported public function-typed globals for direct calls, local
  function-typed initialization/reassignment, direct callback arguments, same-module mutable global
  initializers from non-capturing closure literals, same-module mutable global reassignment with
  direct calls or synchronous callback arguments and local or nested local struct-field/enum-payload
  storage/reassignment, and inferable same-module/imported generic-symbol initializers,
  function-typed returns including target-set-backed function-typed parameter returns, mutable local
  or nested struct field reassignment, function-typed nested struct field initializers, and enum
  payload initializers or mutable enum-payload reassignments from non-capturing generic closure
  literals or same-module/imported generic function symbols whose type parameters are fully inferred
  from the declared `fn(...) -> ...` type, callback parameter type, global type, return type, target
  type, field type, or payload type, mutable local or nested struct field reassignment from
  same-module or imported generic function symbols whose type parameters are fully inferred from the
  target's declared function type, function-typed nested struct field initializers for same-module
  or imported generic function symbols whose type parameters are fully inferred from the field type,
  enum payload initializers or mutable enum-payload reassignments for same-module or imported
  generic function symbols whose type parameters are fully inferred from the payload type, optional
  argument labels on function-typed value and field calls with mixed labeled/unlabeled lists
  rejected, and stable diagnostics for unsupported movement. Callable Level 2 is current since
  `v0.4.0` for captured closure function-typed locals backed by the nine-slot `fnptr` value. Local
  `Int`/`Bool`/`String` values and simple structs without pointer or resource fields may be
  snapshotted by value into up to eight environment slots, called directly, including direct calls
  that use labels for the explicit closure parameters and direct function-typed global calls that
  use labels as call-site documentation, with mixed labeled/unlabeled lists rejected against the
  user-visible callable value and explicit type arguments rejected before synthetic closure-symbol
  lowering, passed to synchronous function-typed callback parameters as function-typed locals or
  direct closure-literal arguments, including imported callback callees, returned through
  function-typed return paths as function-typed locals or direct closure-literal returns, including
  multiple known function return-path targets from direct symbols, local aliases, captured closure
  literals, or function-typed parameters propagated through direct local calls and synchronous
  callback arguments, including across imported module boundaries, alias let-bound captured `ptr`
  closure values into function-typed locals or reassign compatible mutable function-typed locals,
  store them in local struct fields or enum payloads, including direct closure-literal container
  initializers with module-qualified synthetic closure targets, return them directly from
  function-typed return paths, and pass them as direct synchronous callback arguments when their
  environment fits the eight-slot `fnptr` envelope, including through imported function-typed
  parameter-return helpers such as `identity(cb) -> cb`; imported returns that ignore a captured
  callback and return a concrete symbol do not inherit the ignored argument's captures, assigned
  into mutable function-typed locals, and reassigned through supported mutable local, struct-field,
  or enum-payload paths, and stored in immutable local struct fields or enum payloads, including
  direct closure-literal initializers. Larger safe immutable environments are handled by the v0.4.0
  full-callable 4-slot handle path for aliases, callback passing, function-typed returns, local or
  same-module global storage, struct fields, enum payloads, and cross-module returned values, with
  generated `.t4i` interface-only stubs preserving the corresponding returned direct enum or
  aggregate payload metadata for API-only validation. Heap/global escape for safe by-value callable
  captures is now covered by the full first-class callable handle model. By-reference mutable
  capture, pointer/resource capture, unsupported dynamic callable movement, imported mutable
  global-data escape, and thread escape without a synchronization/ownership transfer model are
  rejected with stable diagnostics. Throwing function values are supported in the explicitly
  declared direct-try, callback, return, local/global, and aggregate paths described above; broader
  throwing callable movement remains a diagnostic boundary. Imported mutable function-typed globals
  that require cross-module global-data ABI are rejected with stable diagnostics, and actor/task
  workers that dispatch through same-module mutable function-typed globals, imported immutable
  function-typed globals whose targets touch mutable globals, imported direct function-typed
  return-call callback arguments, or imported returned struct/enum aggregate fields or payloads
  whose known targets touch mutable globals are treated as touching mutable global state before they
  can cross the boundary. Direct captured closure literals, let-bound captured `ptr` closure locals,
  direct same-module/imported function-typed return calls, immutable local aliases initialized from
  those return calls, mutable function-typed locals, local struct fields, local enum payloads, whole
  local or nested structs with function fields reassigned from struct literals containing direct
  closure literals or direct return calls, whole local enums reassigned from enum constructors
  containing direct closure literals or direct return calls, or same-module or source-imported
  returned enum payloads or returned struct enum payloads carrying direct closure literals, or
  generated `.t4i` interface-only stubs preserving the corresponding returned direct enum or
  aggregate payload metadata for API-only validation, or return alias chains that return captured
  closure snapshots assigned into same-module mutable global function-typed values are stored as
  bounded by-value `fnptr` snapshots and may be called later through that global, passed as
  synchronous callback arguments, returned from same-module or imported functions, passed as
  callback arguments or reassigned into mutable locals after cross-module returns, stored in local
  struct fields or enum payloads, or dispatched through `try cb(...)` when the global type declares
  the same throws type. Captured `fnptr` values reached through mutable function-typed whole-struct
  reassignments not backed by direct closure or direct return-call field initializers, unsupported
  assignment sources, or parameter escapes remain outside the production claim until broader
  heap/lifetime evidence is available. Function-typed parameters also cannot be stored into mutable
  global function-typed values in the current profile and report a dedicated parameter-to-global
  escape diagnostic, including when the parameter is first routed through a local alias, mutable
  local reassignment, direct same-module or imported function-typed return call, helper return
  alias, helper struct-field return, local struct field, enum payload binding, same-module returned
  struct field, same-module or imported returned nested struct field path, same-module or imported
  whole struct-parameter return, or same-module or imported whole enum-parameter return, or
  same-module or imported returned enum payload, and captured values passed through direct, inline,
  imported source, or generated `.t4i` interface-only function-typed parameter-return calls such as
  `identity(f) -> f`, through direct same-module, imported source, or generated `.t4i`
  interface-only struct-parameter field returns such as `pick(holder) -> holder.cb` and nested paths
  such as `pick(box) -> box.holder.cb`, same-module, imported source, or generated `.t4i`
  interface-only whole struct-parameter returns such as `echo(box) -> box` that preserve nested
  function-field target sets, same-module or imported enum-parameter payload returns or whole
  enum-parameter returns such as `echo(choice) -> choice`, returns, including inline imported
  struct/enum constructors carrying captured closure literals, with those returned captured `fnptr`
  values usable for local direct calls or direct synchronous callback arguments, function-typed
  returns from local struct-field aliases or reassignments, enum-payload bindings or reassignments,
  or through returned struct fields including nested paths and enum payloads built from
  function-typed parameters, local aliases of those parameters, or local struct-field aliases
  carrying those parameters, including returned structs such as
  `makeBox(f) -> Box(choice: MaybeCallback.some(f))`, are rejected at the global assignment
  boundary. Direct `ptr` closure calls reject mutable captures with a stable diagnostic because that
  path would observe mutable locals by reference; use an explicit function-typed `fnptr` binding for
  the supported by-value snapshot model. Captured callback arguments, including direct
  closure-literal callback arguments and captured `ptr` aliases, use the 4-slot handle path when the
  environment exceeds the eight-slot `fnptr` envelope and the captures are safe by-value captures.
  Generated `.t4i` stubs for direct returned function values preserve capture count, heap escape
  kind, handle flag, function target identity, and 4-slot return handle metadata for that handle
  slice. Mutable captures and pointer/resource captures that would escape through heap/global
  callable handles report stable diagnostics; thread-boundary mutable/resource escape diagnostics
  are fixed at the classifier boundary until a source-level function-value-to-thread transfer
  surface exists. Captured closure initializers and reassignments for function-typed local storage,
  struct fields, and enum payloads use the `fnptr` fast path for bounded environments and the 4-slot
  handle path for larger safe immutable by-value environments. P22.1 records this callable model as
  an evidence-only report, `tetra.language.first_class_callables.v1` /
  `p22.1_first_class_callables_v1`. The report validates rows for the bounded `fnptr` fast path, the
  fat callable handle, capture safety classification, mutable-capture diagnostics, resource/thread
  escape diagnostics, fixed ABI width, cross-module interface metadata, and storage/callback paths.
  Its live witnesses parse, check, and lower a one-capture 9-slot `fnptr` value without heap
  environment allocation and a nine-capture fixed 4-slot handle with one `IRAllocBytes`, nine
  `IRMemWritePtrOffset` writes, nine `IRMemReadPtrOffset` reads, and call arg/ret slots `10/1`;
  generated `.t4i` metadata is checked for `ReturnFunctionHandleValue`, heap escape kind, capture
  count, target identity, and `ReturnSlots = 4`. This report does not claim variable-width callable
  ABI, exploding return slots, mutable by-reference capture support, pointer/resource capture
  support, thread-boundary callable transfer, runtime generic callable polymorphism, dynamic
  callable dispatch, unsafe lifetime relaxation, performance, runtime behavior changes, or
  safe-program semantic changes.
- Function-typed struct fields support the current safe callable model: local struct values may
  store non-capturing symbol-backed function values, captured `fnptr` values with up to eight
  environment slots, or handle-backed larger immutable by-value captured values, and call them
  directly through `value.field(...)`, alias them into function-typed locals, or pass them as
  supported callback arguments. These field values may also be initialized from function-typed
  parameters when call-site target sets are known, with subsequent direct field calls or synchronous
  callback arguments dispatching over those propagated targets; cache dependency collection treats
  those field calls as callable storage, not external function symbols. Direct field calls enforce
  positional function-type ownership markers with the same borrow/consume/inout aliasing and
  mutability diagnostics as local callback calls. They may also be initialized from direct closure
  literals, other immutable symbol-backed struct fields, symbol-backed enum payload bindings, or
  from known function-typed returns with stable targets or target-set-backed function-typed
  parameter-return calls such as `Holder(cb: identity(captured))` or
  `Holder(cb: callbacks.identity(captured))`, including multi-target return target sets with
  mutable-global-target classification, returned from function-typed return paths, preserved through
  known struct returns that carry stable function-field metadata, including after local struct field
  reassignment before return, and through nested struct literal initializers such as
  `Box(holder: makeHolder())`. Known struct returns may collect multiple function-field targets
  across return paths and preserve them for subsequent direct field calls or synchronous callback
  arguments. They may be reassigned on mutable local structs from supported named functions, closure
  literals, known function-typed returns, or target-set-backed parameter-return calls such as
  `holder.cb = identity(captured)`, including imported forms such as
  `holder.cb = callbacks.identity(captured)`, and nested local field paths such as
  `box.holder.cb = callbacks.identity(captured)`, with dynamic dispatch over known target sets,
  including subsequent local struct-field snapshots, whole-struct local aliases that preserve
  function-field metadata, whole-struct local reassignments such as
  `holder = Holder(cb: callbacks.identity(captured))`, struct-valued field reassignments such as
  `box.holder = Holder(cb: callbacks.identity(captured))`, whole nested-struct reassignments such as
  `box = Box(holder: Holder(cb: callbacks.identity(captured)))`, local function aliases, and
  synchronous callback arguments. Direct calls, reassignment, and callback arguments may use nested
  local struct field paths such as `box.holder.cb`. Semantic-clause diagnostics for direct field
  calls use the visible field path.
- Function-typed enum payloads support the current safe callable model: immutable local enum values
  constructed with non-capturing symbol-backed function values, captured `fnptr` values with up to
  eight environment slots, or handle-backed larger immutable by-value captured values may bind the
  payload in `match`, call it directly, alias it into function-typed locals, or pass it as a
  supported callback argument. Whole-enum local aliases preserve function-payload metadata before
  pattern binding. These payloads may also be initialized from function-typed parameters when
  call-site target sets are known; those targets propagate through local constructor bindings,
  mutable local enum reassignment, returned enum values, direct payload calls, and synchronous
  callback arguments. They may also be initialized from direct closure literals, immutable
  symbol-backed struct fields or symbol-backed enum payload bindings, or known function-typed
  returns with stable targets or target-set-backed function-typed parameter-return calls such as
  `MaybeCallback.some(identity(captured))` or `MaybeCallback.some(callbacks.identity(captured))`,
  including multi-target return target sets with mutable-global-target classification, preserved
  through known enum returns carrying stable function-payload metadata for local bindings and direct
  `match makeChoice()` scrutinees, including multiple known targets collected across return paths
  and later passed through synchronous callback arguments, or reassigned through same-module or
  imported parameter-return calls while preserving captured metadata for direct `match` calls and
  global-escape diagnostics. That reassignment metadata is preserved for mutable enum locals and for
  enum values stored behind mutable local struct fields, including
  `box.choice = MaybeCallback.some(callbacks.identity(captured))`. Returned structs whose fields
  contain enum payloads, such as `makeBox(f) -> Box(choice: MaybeCallback.some(f))`, preserve
  payload metadata after call-site substitution from imported parameter-return arguments, including
  after whole-struct local reassignment such as `box = makeBox(callbacks.identity(captured))` and
  through nested returned struct initializers such as `makeOuter(f) -> Outer(box: makeBox(f))`.
  Returned-struct enum-payload target sets may collect multiple known return-path targets and
  dispatch direct `match box.choice` payload calls through the runtime-selected branch target.
  Payload bindings may be returned from function-typed return paths. Mutable local enum values may
  be reassigned from supported enum constructors carrying direct named functions, direct closure
  literals, known function-typed returns with stable targets including multi-target return target
  sets with mutable-global-target classification, or whole-enum aliases before a local `match`;
  multiple known branch targets dispatch through the same stable symbol-address target-set path used
  by callback values, including when the pattern-bound payload is passed to a synchronous
  function-typed callback parameter. Direct calls through pattern-bound payloads use the same
  positional ownership checks as callback calls and allow labels as call-site documentation.
  Non-symbol-backed, heap/global/thread-escaped function values in enum payloads remain outside the
  current claim.
- Supported symbol-backed struct-field and enum-payload callback paths are checked for cross-module
  callback calls; same-module enum constructors are treated as type construction, not external
  callable dependencies, for cache dependency hashing.
- Arbitrary callable/function-pointer semantics remain outside the current support claim when they
  require mutable by-reference capture, pointer or resource capture, thread-boundary escape,
  unsupported dynamic/generic callable movement, or ABI behavior beyond the v0.4.0 safe by-value
  callable handle model.
- Generic structs, explicit type arguments, higher-ranked generics, runtime generic values, full
  protocol-bound generic dispatch, calls through generic requirement bounds, broad specialization
  optimization beyond the small-pure monomorphic inline path, witness tables, trait objects, runtime
  protocol values, and protocol dynamic dispatch remain outside the current `v0.4.0` support claim
  unless separately promoted by a later gate.
- Advanced ADT constructors, nested destructuring patterns, richer enum payload algebra, and guard
  expansion remain future/post-v1 unless separately promoted.
- Broad formal lifetime proofs, distributed race-safety proofs, and synchronization-aware
  heap/global/thread escape analysis remain future work beyond the current local lifetime SSA
  solver.
- Effect inference, proof-level effect guarantees, broad safe-code capability construction,
  cryptographic privacy isolation, distributed consent enforcement, aggregate runtime-wide budget
  accounting beyond the static cross-edge guardrail, and distributed budget enforcement remain
  outside the current `v0.4.0` support claim.
- Non-Linux-x64 distributed actor targets, full async cancellation/structured concurrency, GTK/Qt/OS
  UI toolkit backends, broad native UI input/change/focus behavior, and platform accessibility
  integration remain outside the current `v0.4.0` support claim.
- UI metadata v1 (`ui.metadata-v1`) is promoted for the `v0.4.0` legacy metadata compatibility
  contract: checked state/view declarations, deterministic `tetra.ui.v1` JSON, wasm32-web
  command-dispatch preview sidecars for lowered scalar state operations, and native shell
  command-dispatch text plus `tetra.ui.native-shell.v1` JSON trace sidecars for lowered scalar state
  operations and deterministic native shell widget-tree artifacts, including direct assignment and
  integer increment/decrement updates, including supported `+=`/`-=` compound assignments, with
  scalar assignment hydration and same-state field-copy assignment in command order. The web preview
  mirrors supported style and accessibility metadata into DOM preview attributes, but this legacy
  metadata compatibility path is not the new Tetra Surface runtime, not platform-native widgets, not
  a full styling/layout engine, not platform accessibility API integration, and not `v1.0.0`
  readiness without the full release gate.
- Tetra Surface v1 is current for the bounded `surface-v1-linux-web` release scope: pure-Tetra UI,
  tiny Surface Host ABI, headless as a release evidence target, linux-x64 real-window Wayland shm
  presentation, scoped Linux app-shell evidence, and wasm32-web browser-canvas presentation. macOS
  Surface, Windows Surface, and wasm32-wasi Surface UI are unsupported in this release.

  Surface feature records:

  - Feature: Surface core
    - Status: current.
    - Scope: pure-Tetra UI, Host ABI.
  - Feature: Surface Block System
    - Status: experimental.
    - Scope:
      Block-first Surface architecture; `lib.core.block` exists; Block is the
      core Surface primitive direction. Helpers are recipes/compatibility.
      Same-commit `tetra.surface.block-system.gate.v1` reports include
      `block_system.memory_budget` under `reports/surface-block/p18-budget`.
      This is not production support and no production Block claim.
  - Feature: Surface Morph Capsule
    - Status: experimental.
    - Scope:
      `lib.core.morph` capsule/token/material/affordance/recipe layer over
      Block. Eleven recipes expand to Block evidence for five
      `examples/apps/surface/morph_core/surface_morph_*.tetra` reference apps.
      `tetra.surface.morph.gate.v1` is deterministic headless evidence only
      and includes token graph plus recipe expansion validation. This is not
      production support.
  - Feature: Headless Surface
    - Status: current/test.
    - Scope: deterministic evidence target.
  - Feature: Linux-x64 Surface
    - Status: current.
    - Scope: Wayland shm real-window release path.
  - Feature: Linux app-shell subset
    - Status: current.
    - Scope:
      `linux-app-shell-subset-v1` lifecycle, multi-window notes, resize/DPI,
      cursor, clipboard, IME, accessibility bridge, scoped app-menu, and
      blocked-pass dialog/notification evidence.
  - Feature: Surface developer fast loop
    - Status: current.
    - Scope:
      `tetra surface dev` emits `tetra.surface.dev-workflow.v1` and
      `surface-dev-workflow-v1` fast rebuild evidence for initial, warm-cache,
      token-change, recipe-change, and source-change steps with source
      diagnostics.
  - Feature: Surface inspector
    - Status: current.
    - Scope:
      `tools/cmd/surface-inspector` emits `tetra.surface.inspector.v1` and
      `surface-inspector-v1` static JSON plus optional HTML tool reports for
      Block tree, Morph tokens, layout, paint, accessibility, event routes,
      focus, perf counters, source locations, and hidden-state scan evidence.
  - Feature: Surface project templates
    - Status: current.
    - Scope:
      `tetra new surface-app --template <kind>` generates command palette,
      settings, dashboard, editor shell, studio shell, multi-window notes, and
      web-canvas Block/Morph projects. `surface-template-smoke-v1` checks
      generation, build/run, inspection, visual diff, and tar package
      artifacts.
  - Feature: Surface reference app suite
    - Status: current.
    - Scope:
      `surface-reference-app-suite-v1` validates ten Block/Morph product
      shapes: command palette, settings, dashboard, editor shell, file
      manager/list-detail, dialog/notification, localized form,
      accessibility-heavy form, multi-window notes, and migration. Every app
      checks, builds, runs, resolves Morph recipes to Block, and records
      visual/interaction/accessibility/performance evidence for headless,
      linux-x64 real-window, and wasm32-web browser-canvas targets.
  - Feature: Surface packaging and update story
    - Status: current.
    - Scope:
      `surface-package-v1` packages the command-palette reference app and the
      product-slice `studio-shell` flagship source as linux-x64 and wasm32-web
      tar.gz artifacts. It verifies package manifests, local asset hashes,
      installed linux-x64 binary execution, web bundle HTML/wasm/compiler-owned
      loader output, and a hash-pinned update channel manifest. Signing,
      notarization, automatic runtime update, and network update fetching are
      nonclaims without platform/runtime evidence.
  - Feature: Surface crash recovery and error reporting
    - Status: current.
    - Scope:
      `surface-crash-report-v1` records bounded linux-x64 command failure,
      host crash diagnostic capture, local ring-buffer trace/log collection,
      redacted `tetra.surface.diagnostic.v1` artifacts, and scoped restart
      evidence. Validators reject user data leaks, network upload, Electron
      crash reporter dependency, docs-only crash claims, and restart claims
      without before/report/after proof.
  - Feature: Surface internationalization and localization
    - Status: current.
    - Scope:
      `surface-i18n-v1` records bounded string tables, `uk-UA` locale
      selection, `en-US` fallback, missing-key diagnostics, deterministic
      formatting hooks, localized-form reference app execution, and RTL
      placeholder nonclaim evidence. Validators reject full ICU, full bidi
      shaping, RTL production text layout, third-party intl runtime, platform
      locale dependency, docs-only localization, and silent missing-key
      fallback.
  - Feature: Surface widget migration compatibility
    - Status: current.
    - Scope:
      `surface-widget-migration-v1` keeps `lib.core.widgets` supported as a
      Surface v1 compatibility layer, preserves the release widget set, proves
      Panel/Button/TextBox equivalence rows against Morph recipes that resolve
      to Block, runs the migration reference app, and rejects future core
      widget primitive promotion, primary future-widget-core claims, breaking
      API changes, docs-only migration, and platform toolkit/runtime claims.
  - Feature: wasm32-web Surface
    - Status: current.
    - Scope: browser canvas release path.
  - Feature: Surface toolkit v1
    - Status: current.
    - Scope:
      Text/Label/Button/TextBox/Checkbox/Row/Column/Panel/Stack/Scroll/Spacer.
  - Feature: Surface text input v1
    - Status: current.
    - Scope:
      UTF-8/invalid-UTF-8/multiline/caret/selection/clipboard/composition
      scoped baseline.
  - Feature: Surface accessibility v1
    - Status: current.
    - Scope: metadata plus platform bridge for supported targets.
  - Feature: macOS Surface
    - Status: unsupported.
    - Scope: no production target evidence.
  - Feature: Windows Surface
    - Status: unsupported.
    - Scope: no production target evidence.
  - Feature: wasm32-wasi Surface UI
    - Status: unsupported.
    - Scope: no production UI runtime evidence.

  Surface claim tiers use this vocabulary:

  Tier records:

  - Tier: `PROD_STABLE_SCOPED`.
    - Meaning:
      current production claim only inside the named evidence scope, currently
      `surface-v1-linux-web`.
  - Tier: `BETA_TARGET_HOST`.
    - Meaning:
      target-host evidence may exist, but it is not part of the production
      Surface v1 claim.
  - Tier: `EXPERIMENTAL`.
    - Meaning:
      implementation/evidence track that must not be described as production
      support.
  - Tier: `UNSUPPORTED`.
    - Meaning: no current release support or production target evidence.
  - Tier: `NONCLAIM`.
    - Meaning:
      explicit boundary language used to prevent implied Electron, React, CSS,
      platform, or target claims.

  P28 docs governance requires this vocabulary to stay present in the Surface release docs,
  generated manifest references, examples index, and user guide. The docs gate is:
  `go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`; the claim scanner is
  `go run ./tools/cmd/repo validate-surface-claims --root .`; and the scoped product evidence gate is
  `bash scripts/release/surface/product-gate.sh --report-dir reports/surface-product-v1`. That
  product gate is mandatory product evidence, but it is not the final `PROD_STABLE_SCOPED` verdict;
  P29 owns the final same-commit audit. The same claim-tier boundary is mirrored by
  `scripts/release/surface/contracts/surface-release-v1.json`; its dry-run
  command checks the machine-readable validation/report/upload plan when the
  report directory is empty:

  ```sh
  go run ./tools/cmd/repo run-gate \
    --contract scripts/release/surface/contracts/surface-release-v1.json \
    --report-dir reports/surface-product-v1 \
    --dry-run \
    --json
  ```

  The shell gate remains the evidence producer, preserving `NONCLAIM`
  boundaries for remote CI execution and unsupported macOS/Windows runtime
  support.

  Historical feature IDs `ui.surface-minimal-toolkit`, `ui.surface-toolkit-reuse-v1`, and
  `ui.surface-accessibility-metadata-tree-v1` remain experimental evidence layers absorbed by
  `ui.surface-toolkit-v1` and `ui.surface-accessibility-v1`; they are not separate current release
  APIs. The experimental `ui.surface-block-system` row is the implementation track for moving
  Surface from the current component/tree/widget helper layer to Block as the core primitive. The
  current code slice is `lib.core.block` plus the Block-system scenes and reports validated by
  `scripts/release/surface/block-system-gate.sh --report-dir reports/surface-block/p18-budget`. That
  gate emits same-commit headless, linux-x64 real-window, and wasm32-web browser-canvas Block
  reports, artifact hashes, and bounded `block_system.memory_budget` evidence. This is not
  production support and carries no production Block claim. Existing widget helpers remain
  release-scoped Surface v1 helpers and are documented as recipes/compatibility over Block rather
  than required core primitives. Button/Card/TextField/Sidebar/Modal are not core Surface
  primitives. The current developer loop is `tetra surface dev`. It writes `surface-dev-workflow-v1`
  evidence for a scoped fast rebuild flow over token, recipe, and source changes, with warm-cache
  cache-hit proof and positioned diagnostics tied to the changed Surface paths. When a validated
  Morph rendered beauty report is attached, the dev report also exposes the Morph-to-pixels chain
  from token graph and recipe expansion through Block scene, render command stream, frame artifact,
  golden artifact, and diff metrics. This is not hot reload, not an Electron dev server, and not
  React Fast Refresh; a full process restart remains documented as fast rebuild until a real reload
  loop has evidence. The current inspector is `tools/cmd/surface-inspector`. It aggregates validated
  runtime reports into `surface-inspector-v1` evidence for Block, Morph, layout, paint,
  accessibility, event routes, focus, and perf counters. With a Morph rendered beauty input it also
  reports recipe expansions, Block scene nodes, render commands, frame artifacts, golden diff
  result, and the source-linked Morph-to-pixels hash chain. The optional HTML output is a static
  tool report. It is not browser devtools, React devtools, DOM runtime UI, hidden app state, or
  target-host accessibility proof by itself. The current project template path is
  `tetra new surface-app --template`. It writes Block/Morph project sources for command palette,
  settings, dashboard, editor shell, studio shell, multi-window notes, and web-canvas starts. The
  `surface-template-smoke-v1` gate checks generated app paths end to end: generate, check, build,
  run, inspect, visual diff, and tar package evidence. Template source does not import
  `lib.core.widgets`, platform widgets, React, Electron, user JavaScript app logic, or a CSS
  runtime. The current reference app suite is
  `scripts/release/surface/surface-reference-apps-smoke.sh`. It writes
  `tetra.surface.reference-app-suite.v1` and `tetra.surface.visual-regression.v1` evidence for ten
  Block/Morph product shapes across headless, linux-x64 real-window, and wasm32-web browser-canvas
  targets. It rejects screenshot-only evidence and allows `lib.core.widgets` only in the migration
  compatibility example. `docs/spec/surface/surface_block_contract.md` and
  `docs/spec/surface/surface_block_contract.json` freeze the Block ABI and renderer contract:
  `Block` is the only core primitive, `BlockProps` stays within the current compact ABI slot budget,
  and Block graph reports must include paint, layout, and accessibility evidence. Block layout
  hardening now requires report-level constraints, layout passes, overflow/clip policy, scroll
  bounds, aspect sizing, resize evidence, target density, pixel snapping, and stable
  `integer-half-up-v1` rounding evidence under `layout_density`; this remains scoped experimental
  app-shell layout evidence, not CSS flexbox/grid parity. Block renderer/compositor evidence now
  requires the report-level `tetra.surface.renderer-feature.v1` schema for the `software-rgba`
  backend: deterministic paint command order through fill, gradient, image fill, border, radius
  clip, shadow, overlay, outline, text, and icon; compositor layers; dirty rects; invalidations;
  bounded renderer cache stats; deterministic frame checksums; and explicit rejection of unsupported
  renderer acceleration claims for GPU paths, blur, and backdrop-blur. This is software renderer
  baseline evidence for
  the Block track, not a GPU renderer claim, not a CSS/browser compositor claim, and not a broad
  Electron renderer parity claim. The experimental visual regression gate is
  `scripts/release/surface/visual-gate.sh --report-dir reports/surface-visual/gate`. It writes
  `tetra.surface.visual-regression.v1` evidence for
  `examples/apps/surface/block_core/surface_block_system.tetra` plus the five polished Block-only
  examples from `surface-block-examples.json` across headless, linux-x64 real-window, and wasm32-web
  browser-canvas reports, with deterministic frame/golden/diff rows, token/theme evidence, layout
  evidence, accessibility evidence, performance evidence, same-commit golden heads, and negative
  guards for screenshot-only, stale golden, major drift, missing Block graph, missing layout,
  missing accessibility, and missing performance evidence. This is visual infrastructure evidence
  only; it is not a production beauty claim or broad Electron renderer parity claim. The
  experimental `ui.surface-morph-capsule` row sits one layer above Block: `lib.core.morph` records
  scoped capsule tokens, materials, seven affordances, state lenses, motion presets, and eleven
  recipes that expand into Block graph evidence for
  `examples/apps/surface/morph_core/surface_morph_command_palette.tetra`,
  `examples/apps/surface/morph_core/surface_morph_project_dashboard.tetra`,
  `examples/apps/surface/morph_core/surface_morph_settings.tetra`,
  `examples/apps/surface/morph_core/surface_morph_editor_shell.tetra`, and
  `examples/apps/surface/morph_core/surface_morph_glass_panel.tetra`. Its gate is
  `scripts/release/surface/morph-gate.sh --report-dir reports/surface-morph/gate` and writes
  `tetra.surface.morph.gate.v1` plus artifact hashes. The same gate validates
  `docs/spec/surface/surface_token_graph_contract.json` through `validate-surface-token-graph`,
  requiring the scoped token graph diagnostics and fixed override order before Morph evidence is
  accepted. It also validates `morph.recipe_expansions` and `morph.recipe_apps` through
  `validate-surface-morph-report`, requiring recipe output to stay `Block` and rejecting hidden app
  state, React/Electron/DOM runtime use, platform widgets, and non-`Block` output primitives. This
  is headless experimental evidence and carries no production Morph claim. The component-model slice
  now includes static component evidence plus experimental component-tree helper API evidence:
  runtime reports prove ordinary structs with `measure`, `layout`, `draw`, `event`, `focus`,
  `text_input`, host text payload copy into caller-owned buffers, and accessibility metadata
  abilities plus a `CounterApp`/`CounterButton` parent-child hierarchy and child-target event
  dispatch. Reports include component layout bounds and root-to-child `dispatch_path` entries, and
  the strict validator rejects pointer dispatch evidence that misses the reported target component
  bounds. `examples/apps/surface/runtime/surface_text_input.tetra` adds a pure-Tetra `TextBox` fixture
  that stores deterministic host text payload bytes in component-owned `[]u8` storage and builds for
  both Linux-x64 and wasm32-web Surface host paths, but
  `examples/apps/surface/runtime/surface_textbox_app.tetra` now adds the first editable pure-Tetra
  TextBox layer: click focuses the TextBox, Tab moves focus to a button, keyboard events route only
  to the focused component, text bytes insert into component-owned storage, caret/backspace/delete
  mutate the buffer, resize preserves focused state, and redraw changes the RGBA frame.
  `examples/apps/surface/toolkit/surface_tree_app.tetra` adds a `ComponentTree`/`TreeNode` milestone with
  stable node IDs, parent IDs, child positions, layout bounds, draw order, focus order, root-to-leaf
  click paths for TextBox/Submit/Reset, exact TextBox -> SubmitButton -> ResetButton -> TextBox Tab
  cycling, TextBox text routing only while focused, keyboard-routed Button actions through focused
  root-to-leaf paths, reset clear, resize relayout from 320x200 to 400x240, and changed frame
  checksums on headless, linux real-window, and browser-canvas evidence levels. The API-hardening
  reports add `component_tree_api` schema `tetra.surface.component-tree-api.v1` with
  `api_level = builder-layout-dispatch-v1`, `manual_bookkeeping:false`,
  `tree_add_root`/`tree_add_child` builder evidence, `tree_validate` invariant evidence, Column/Row
  layout helper evidence, helper-routed hit tests, focus helper wrap evidence, and
  `tree_build_dispatch_path` output. `examples/apps/surface/toolkit/surface_toolkit_form.tetra` adds the
  first reusable toolkit layer: ordinary `lib.core.widgets` Text/Button/TextBox/Row/Column/Panel
  structs and helper functions build a Panel -> Column form with TextBox, Submit/Reset buttons, and
  StatusText over the same ComponentTree API. Reports add `tetra.surface.toolkit.v1` with
  `toolkit_level = minimal-widgets-v1`, `module = lib.core.widgets`, `experimental:true`,
  `production_claim:false`, `uses_component_tree_api:true`, and `manual_bookkeeping:false`, plus
  widget evidence and headless/linux-real-window/browser-canvas runtime evidence for focus, text
  editing, button routing, status updates, resize, and changed frame checksums.
  `examples/apps/surface/toolkit/surface_toolkit_settings.tetra` proves toolkit reuse across a second app
  shape using the same `lib.core.widgets` module. Toolkit reuse reports use
  `toolkit_level = toolkit-reuse-v1` and `reuse_level = multi-form-widget-reuse-v1`, cover both
  `examples/apps/surface/toolkit/surface_toolkit_form.tetra` and
  `examples/apps/surface/toolkit/surface_toolkit_settings.tetra`, require two independently routed
  TextBoxes, Save/Reset buttons, StatusText updates, resize relayout from 320x240 to 480x320,
  changed frame checksums, `production_claim:false`, `manual_bookkeeping:false`,
  `demo_specific_widget_structs:false`, no DOM UI, no user JavaScript app logic, no platform
  widgets, and no magic compiler widgets across headless, linux real-window, and wasm32-web
  browser-canvas evidence levels. `examples/apps/surface/toolkit/surface_accessibility_settings.tetra`
  adds a metadata-only accessibility tree over `lib.core.accessibility`, `lib.core.widgets`, and the
  same ComponentTree API. Reports add `tetra.surface.accessibility-tree.v1` with
  `accessibility_level = metadata-tree-v1`, exact 12-node settings-tree alignment,
  NameLabel/EmailLabel label relationships, NameTextBox -> EmailTextBox -> SaveButton -> ResetButton
  focus order, reading order, edit/press/save/reset actions, status updates, snapshots, metadata
  checksum changes, bounds checksum changes after resize to 480x320, changed frame checksums,
  `production_claim:false`, `platform_host_integration:false`, `dom_aria_integration:false`,
  `screen_reader_evidence:false`, `manual_bookkeeping:false`, no DOM UI, no user JavaScript app
  logic, no platform widgets, no platform accessibility host claim, and no legacy sidecars across
  headless, linux real-window, and wasm32-web browser-canvas evidence levels. Full dynamic
  trait-object child lists, full String-level IME editor behavior, rich text, bidi shaping,
  grapheme-cluster caret movement, platform accessibility integration, screen-reader support
  evidence, widget-toolkit promotion claims, accessibility promotion claims, and witness-table
  dispatch are not claimed and remain future work. The headless starter gate
  `scripts/release/surface/surface-headless-smoke.sh` now emits `tetra.surface.runtime.v1` evidence
  with deterministic pre/post frame/event/checksum data, a positive
  `host-provided pointer event dispatch` case, a positive `host event buffer poll_event` case, a
  positive `pre/post event frame sequence` case, a positive `component hierarchy dispatch` case, a
  positive `component text input scalar dispatch` case, a positive `host text payload buffer` case,
  a positive `component focus dispatch` case, a positive `component accessibility metadata` case,
  and a positive `no legacy UI sidecar artifacts` case for
  `examples/apps/surface/runtime/surface_counter.tetra`; the Linux-x64 starter gate
  `scripts/release/surface/surface-linux-x64-smoke.sh` now builds and runs the counter plus a
  pure-Tetra host probe requiring kernel-backed open/present/close behavior and a pure-Tetra
  event-sequence probe requiring pointer, key, then resize records from `surface_poll_event_into`
  behind the Surface Host ABI, with the same no-legacy-sidecar artifact scan, and records a third
  frame checksum read back from a pure-Tetra 2x2 app-presented RGBA probe through the kernel memfd.
  The counter app consumes the starter host-provided pointer event through the Surface Host ABI
  rather than constructing its own click. The Linux-x64 real-window gate
  `scripts/release/surface/surface-linux-x64-real-window-smoke.sh` builds and runs
  `examples/apps/surface/runtime/surface_window_counter.tetra`, opens a real Wayland shm Linux window
  through the smoke probe, presents a 400x240 RGBA frame, records click/key/resize/text/close event
  evidence, validates `host_evidence.level:"linux-x64-real-window"`, and rejects headless,
  memfd-only, docs-only, metadata-only, legacy `.ui.*`, DOM/web-only, fake, or stale evidence for
  that promotion level. The legacy `scripts/release/surface/surface-wasm32-web-smoke.sh` and
  `scripts/release/surface/surface-wasm32-web-browser-canvas-smoke.sh` wrappers call the retired
  `tools/cmd/surface-runtime-smoke`. Web wrappers that still call it do not produce current
  Surface 2 evidence. The standalone Node runner is separate from the Surface browser canvas/input
  evidence level. That level requires a real Chromium-compatible browser, presentation and
  readback of Tetra-owned RGBA pixels, and pointer/key/resize/text dispatch through the Surface
  Host ABI. The report records `host_evidence.level:"wasm32-web-browser-canvas-input"` and
  `tetra.surface.browser-canvas-trace.v1` source/canvas checksums, and rejects Node-only,
  DOM-only, user-JS, metadata-only, fake, stale, or legacy sidecar evidence for that level. The
  TextBox focus/text input gates
  `scripts/release/surface/surface-headless-text-focus-input-smoke.sh`,
  `scripts/release/surface/surface-linux-x64-real-window-text-focus-input-smoke.sh`, and
  `scripts/release/surface/surface-wasm32-web-browser-canvas-text-focus-input-smoke.sh` emit strict
  `tetra.surface.runtime.v1` reports for the same TextBox app on headless, linux real-window, and
  browser-canvas evidence levels. The component-tree gates
  `scripts/release/surface/surface-headless-component-tree-smoke.sh`,
  `scripts/release/surface/surface-linux-x64-real-window-component-tree-smoke.sh`, and
  `scripts/release/surface/surface-wasm32-web-browser-canvas-component-tree-smoke.sh` emit strict
  reports for `examples/apps/surface/toolkit/surface_tree_app.tetra`; the component-tree API gates
  `scripts/release/surface/surface-headless-component-tree-api-smoke.sh`,
  `scripts/release/surface/surface-linux-x64-real-window-component-tree-api-smoke.sh`, and
  `scripts/release/surface/surface-wasm32-web-browser-canvas-component-tree-api-smoke.sh` add helper
  API evidence for the same source. The minimal toolkit gates
  `scripts/release/surface/surface-headless-minimal-toolkit-smoke.sh`,
  `scripts/release/surface/surface-linux-x64-real-window-minimal-toolkit-smoke.sh`, and
  `scripts/release/surface/surface-wasm32-web-browser-canvas-minimal-toolkit-smoke.sh` emit strict
  reports for `examples/apps/surface/toolkit/surface_toolkit_form.tetra`. The toolkit reuse gates
  `scripts/release/surface/surface-headless-toolkit-reuse-smoke.sh`,
  `scripts/release/surface/surface-linux-x64-real-window-toolkit-reuse-smoke.sh`, and
  `scripts/release/surface/surface-wasm32-web-browser-canvas-toolkit-reuse-smoke.sh` emit strict
  reports for `examples/apps/surface/toolkit/surface_toolkit_settings.tetra`. The accessibility metadata
  gates `scripts/release/surface/surface-headless-accessibility-metadata-smoke.sh`,
  `scripts/release/surface/surface-linux-x64-real-window-accessibility-metadata-smoke.sh`, and
  `scripts/release/surface/surface-wasm32-web-browser-canvas-accessibility-metadata-smoke.sh` emit
  strict reports for `examples/apps/surface/toolkit/surface_accessibility_settings.tetra`. The validator
  rejects missing/fake tree evidence, missing/fake API evidence, manual bookkeeping, paths that skip
  parent containers, TextBox mutation while a Button is focused, missing/fake toolkit evidence,
  production toolkit claims, resize claims without changed bounds, unchanged frame checksums,
  missing/fake accessibility tree evidence, fake platform accessibility host claims, unsupported
  DOM/ARIA or screen-reader claims, Node-only browser evidence, DOM/user-JS, platform-widget claims,
  and legacy sidecars. Surface apps must not require user JavaScript, generated HTML/DOM UI, React,
  Qt, GTK, WinUI, Cocoa, or platform widget code as the user-facing model. The only platform
  boundary is the tiny Surface Host ABI described in `docs/spec/surface/surface_v1.md`. The scoped
  Linux app-shell gate `scripts/release/surface/surface-linux-x64-release-app-shell-smoke.sh` builds
  `examples/apps/surface/toolkit/surface_linux_app_shell_notes.tetra` and emits
  `surface-linux-x64-release-app-shell.json` with `tetra.surface.linux-app-shell.v1` evidence. That
  report is current only for `linux-app-shell-subset-v1`: lifecycle open/close/reopen, two presented
  windows, resize/DPI/cursor traces, clipboard and IME/composition bridge traces, accessibility
  platform bridge evidence, a scoped app-menu adapter, `surface-security-permission-v1` default-deny
  filesystem/network permission evidence, capability-checked IPC/process boundaries, local hashed
  asset/font/image safety, `surface-performance-budget-v1` local startup/frame/
  memory/RSS/cache/framebuffer/binary-size/CPU-proxy evidence, and blocked-pass nonclaims for file
  dialog and notification. The validator rejects GTK/Qt/ native widget UI, Electron/React runtimes,
  DOM UI, user JavaScript app logic, platform widgets, unrestricted filesystem/network access,
  remote asset fetching, unsupported Electron speed comparisons, build-only evidence, docs-only
  evidence, and missing local artifact hashes. This is a bounded Linux Surface app-shell subset, not
  all-platform desktop-shell parity or an external benchmark claim.

- UI native runtime (`ui.native-runtime`) is promoted only for the Linux-x64 production slice. The
  release gate runs `bash scripts/release/v0_4_0/native-ui-linux-x64-smoke.sh`, which builds the
  current `tetra` CLI, builds `examples/apps/ui/ui_native_shell_smoke.tetra` for `linux-x64`, runs the
  resulting native executable, loads the checked `tetra.ui.native-shell.v1` sidecar as runtime
  input, creates native runtime widget instances with stable IDs, hierarchy, bounds, text/value,
  enabled, and visible state, dispatches click events through lowered command operations, records
  before/after state and widget updates, covers runtime close, and writes
  `reports/v0.4.0/native-ui-linux-x64.json` using the strict `tetra.ui.native-runtime.v1` schema.
  The validator rejects metadata-only, web-only, native-shell sidecar-only, synthetic-only, missing
  event execution, and missing state-transition evidence.
- For WASM runtime execution, `wasm32-wasi` uses `run_mode: "wasi_runner"` with `wasmtime` or the
  Node WASI fallback. For `wasm32-web`, `tetra run` and `tetra smoke --run=true` use a
  Chromium-compatible browser that passes the headless probe. `targets --format=json` reports
  `run_mode: "web_runner"` and sets `run_supported` based on that probe; it does not assert that
  a module ran. `scripts/tools/web_run_module.mjs` is a separate Node runner, not a CLI fallback.
  Browser UI smoke has its own evidence and validator; neither a CLI runner probe nor a build-only
  artifact establishes UI runtime behavior. These runner modes do not expand the Linux-x64
  production scope in `docs/spec/flow/v0_4_scope.md`. Linux-x64 native UI runtime evidence remains a
  separate `ui.native-runtime` release artifact and does not promote macOS/Windows native UI claims.
- Cross-platform UI runtime promotion is tracked by `ui.platform-runtime` and the separate
  `tetra.ui.platform-runtime.v1` evidence contract. Target metadata records `ui_runtime_status`:
  `linux-x64` and `wasm32-web` are production-backed by their current runtime smokes, `windows-x64`
  and `macos-x64` require real target-host reports before production claims, and `wasm32-wasi` plus
  build-only Linux x86/x32 targets are unsupported for UI event-dispatch runtime behavior. The full
  gate at `scripts/release/full_platform/ui-runtime-gate.sh` may import real Windows/macOS
  target-host reports through `TETRA_WINDOWS_UI_RUNTIME_REPORT` and `TETRA_MACOS_UI_RUNTIME_REPORT`;
  blocked reports from a Linux host, build-only artifacts, metadata-only bundles, native-shell
  sidecars, fake/mock/placeholder reports, runtime-less reports, and `startup_failure` diagnostics
  are explicit blockers rather than production evidence.
- Build-only Linux x86/x32 target metadata uses `run_mode: "host_probed"`: `run_supported` is true
  only when the current host can execute that exact ABI (`i386` compatibility for x86, Linux x32 ABI
  support for x32), and false results must carry an explicit `run_unsupported_reason` with the host
  identity, `runner_probe_command`, and no-host-fallback reason. Their broader runtime/stdlib/FFI
  limitations remain in `unsupported_reason`. Linux native target metadata also records explicit
  promotion-gate fields: `runtime_status`, `stdlib_status`, `ffi_status`, `runner_probe_command`,
  `release_gate`, and `evidence_artifacts`. The current x86/x32 values are `partial_build_only` for
  runtime/stdlib and `ilp32_scalar_object_smokes_partial` for FFI, while `linux-x64` remains the
  `production` runtime/stdlib baseline with partial scalar-object FFI evidence. Passing Linux native
  runner reports contain target-scoped arithmetic, allocator/raw-memory, filesystem, stderr fd,
  time, network socket open/close, network options, and task-join smoke results; unsupported x86/x32
  runner environments use the diagnostic path instead. The same metadata records the canonical Linux
  syscall pack: `linux-x64` uses `syscall` with x86_64 numbering, `linux-x86` uses `int 0x80` with
  i386 numbering and `eax,ebx,ecx,edx,esi,edi,ebp`, and `linux-x32` uses `syscall` with x32
  syscall-bit numbering and x86_64 argument registers. `linux-x32` must keep `arch: "x64"`,
  `abi: "x32-sysv"`, `data_model: "x32"`, 32-bit pointer/native-int widths, and 64-bit register
  width; `linux-x86` must keep `arch: "x86"`, `abi: "i386-sysv"`, and 32-bit
  pointer/native-int/register widths.
- Any feature labeled `planned`, `beta`, `deferred-post-v1`, or `blocked-by-prerequisite` in release
  docs must not be marketed as stable.

Language note:

- Source-language `capsule ...` declarations are not Eco package manifests. Eco packaging still uses
  project manifest files (`Capsule.t4`, `Tetra.capsule`) and corresponding `tetra eco` workflows.

## Patch-Line Rule

`v0.4.x` releases are allowed to clean, stabilize, document, and harden the current profile.
Breaking language or project compatibility changes belong in a later `x.0.0` line, and large feature
updates belong in a later `0.x.0` line.
