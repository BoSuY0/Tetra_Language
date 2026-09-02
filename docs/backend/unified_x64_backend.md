# Unified x64 Backend (Linux / macOS / Windows)

This repository uses an “hourglass” x64 backend: CPU-only logic is implemented once, while OS/ABI
differences are
constrained to a small adapter layer.

Status: the unified backend refactor described below is **implemented** (see `x64core`, `x64abi`,
`x64obj`), and the
platform backends are now thin wrappers.

## What is OS-specific vs CPU-specific

### CPU-only (shared x86_64 logic)

These IR instructions are pure CPU logic and can be shared across Linux/macOS/Windows:

- locals: `IRLoadLocal`, `IRStoreLocal`
- stack-machine arithmetic: `IRAddI32`, `IRSubI32`, `IRNegI32`, `IRCmpEqI32`, `IRCmpLtI32`
- control flow: `IRLabel`, `IRJmp`, `IRJmpIfZero`, `IRReturn`
- calls: `IRCall` (argument packing, stack alignment rules are ABI-dependent, but the IR-level
  behavior is shared)
- constants/literals: `IRConstI32`, `IRStrLit` (data placement differs by platform/linker)
- slices/indexing: `IRMakeSlice*`, `IRIndexLoad*`, `IRIndexStore*`
- Islands model: most checks/manipulation is shared; the OS interactions are not
- capabilities/mmio: semantics are shared (backend emits load/store)

### OS/ABI-specific

These parts depend on either the calling convention or OS services:

- ABI register order + stack rules:
  - SysV (Linux/macOS): args in `RDI, RSI, RDX, RCX, R8, R9`
  - Win64: args in `RCX, RDX, R8, R9`, plus 32-byte shadow space
- process services:
  - exit: Linux `sys_exit=60`, macOS `sys_exit=0x2000001`, Windows `ExitProcess` import
  - write stdout:
    - Linux/macOS `sys_write` (Linux `1`, macOS `0x2000004`)
    - Windows `GetStdHandle` + `WriteFile` imports
- memory mapping used by IR/runtime features:
  - Linux: `mmap=9`, `mprotect=10`, `munmap=11`
  - macOS: `mmap=0x20000C5`, `mprotect=0x200000A`, `munmap=0x2000049`
  - Windows: `VirtualAlloc`, `VirtualFree`, `VirtualProtect` imports

## Historical duplication points (resolved)

### TOBJ object builder is duplicated

Each platform backend used to repeat the pattern:

- emit all funcs into one `x64.Emitter` buffer
- collect:
  - `callPatches` (internal calls patched locally, external become `RelocCallRel32`)
  - `leaPatches` + `dataBlobs` for string data addressing
  - (Windows) IAT patches for imports → `RelocIATDisp32`
- build `tobj.Object{Code, Data, Symbols, Relocs}`

### Data relocation strategy differs by platform linker

- Linux, macOS and Windows linkers all have distinct data sections and support `RelocDataDisp32` to
  patch
  RIP-relative `lea` to point into `.data` / cstring / rdata as appropriate.

## Refactor direction (“hourglass”)

Implemented:
- Shared TOBJ builder: `compiler/internal/backend/x64obj` (data blobs + call/import patches +
  relocs).
- Shared IR emission switch: `compiler/internal/backend/x64core` (single IR → x64 switch).
- ABI/OS services layer: `compiler/internal/backend/x64abi` (SysV Unix vs Win64).

Platform backends are now thin:
- `linux_x64`: ELF executable path + TOBJ object path use `x64core.NewEmitFunc(x64abi.LinuxSysV())`.
- `macos_x64`: TOBJ object path uses `x64core.NewEmitFunc(x64abi.MacSysV())`.
- `windows_x64`: TOBJ object path uses `x64core.NewEmitFunc(x64abi.NewWin64())` with import
  collection enabled.

## Intel CPUID target-profile foundation

The shared x64 backend has an Intel-only host-profile boundary in
`compiler/internal/backend/x64`:

- host assembly captures CPUID leaves `0`, `1`, and `7` plus `XCR0` when the
  operating system enables XSAVE;
- `IntelCPUIDSnapshot` separates machine capture from deterministic policy;
- `CaptureHostIntelTargetEvidence` seals one raw snapshot with the exact
  profile resolved from it. Accessors return copies, and
  `CanonicalSnapshot` supplies the durable canonical bytes.
  `CanonicalSnapshotSHA256` supplies their stable receipt identity. Receipt
  validation recomputes that stored identity from all raw snapshot fields, so
  drift in a CPUID bit ignored by the derived profile still fails closed;
- `CaptureHostIntelCPUIDSnapshot` exposes validated raw evidence for durable
  storage. `DetectHostIntelTargetProfile` uses the same receipt path;
- `ParseIntelHostEvidenceSnapshot` strictly rehydrates the sealed raw/profile
  receipt from canonical persisted snapshot bytes without probing the current
  host. Snapshot files remain bounded at 4 KiB;
- `WriteIntelHostEvidenceSnapshotFile` is an explicit API. Builds never call
  it implicitly. It writes canonical raw CPUID evidence by atomic replacement,
  uses mode `0600`, rejects symlink parents or outputs, and reads the result
  back to verify its fingerprint;
- `ReadIntelHostEvidenceSnapshotFile` accepts only a bounded regular
  non-symlink file and returns the rehydrated sealed receipt;
- `ResolveIntelTargetProfile` accepts only the `GenuineIntel` vendor ID and
  rejects an incomplete x64 SSE2 baseline;
- SSE4.1 follows its CPUID feature bit;
- every snapshot with OSXSAVE must include the architecturally mandatory x87
  state bit in `XCR0`; impossible persisted evidence fails closed;
- AVX2 is usable only when hardware reports AVX2, SSE4.1 tier evidence is
  present, and `XCR0` enables x87, XMM, and YMM state;
- AVX-512F capability is usable only when hardware reports AVX-512F, the
  SSE4.1 and AVX2 tier chain is present, and `XCR0` enables x87, XMM, YMM,
  opmask, ZMM-hi256, and hi16-ZMM state. Partial AVX-512 state fails closed;
- the resolver assigns one guarded internal tier: `intel_x64_baseline`,
  `intel_sse4_1`, `intel_avx2`, or `intel_avx512f`;
- `IntelCodegenPolicy` requires an explicit tier, permits a lower reproducible
  tier, rejects both unsupported tiers and preconfigured feature input, and
  deep-copies the validated host profile instead of retaining a caller slice;
- the shared `x64core` entry point validates target-feature provenance before
  it emits any machine bytes;
- `buildnative.IntelCodegenSelectionForProfile` is the explicit integration
  boundary for an x64 target, a validated profile, a selected tier, and the
  typed `cache.CodegenCacheVariant` that must accompany target-specific output;
- `IntelCodegenSelectionForCapturedHost` returns an opaque
  `BoundIntelCodegenSelection`. An unexported proof binds its target, cache
  discriminator, and canonical receipt SHA-256. Selection and receipt
  accessors validate the proof and return independent values;
- `IntelCodegenSelectionForCurrentHost` captures one receipt and still
  requires the caller to name the tier. Neither helper chooses a maximum tier
  or dispatches implicitly;
- `CodegenSelection` keeps its options and cache variant private, returns a
  copied feature slice, binds the target triple, and validates all identities;
- variant-aware object-cache APIs hash that discriminator and separate the
  portable baseline from Intel baseline, SSE4.1, AVX2, and AVX-512F variants;
- module planning, module codegen, cache load, and cache store share one sealed
  selection identity. The plan stores the canonical target triple and exact
  cache variant; compilation rejects drift in either value before codegen;
- `nativeBuildTarget` stores that same selection. The executable path uses it
  for module planning, module codegen, and compiler-owned runtime codegen.
  `CodegenSelection.WithBuildOptions` refreshes derived non-feature options
  without losing the sealed Intel feature proof or cache identity;
- TOBJ v9 embeds the codegen cache variant and emitted ISA requirement. A
  shared Intel target-binding guard accepts only a canonical Intel tier on a
  target with 64-bit x64 registers. Cache load rejects and removes an object
  that violates this binding, whose requirement exceeds its variant, or that
  was copied into another variant path. The TOBJ reader requires exact EOF
  after the relocation table, so an appended payload invalidates the whole
  attested envelope and the cache removes it as corrupt;
- module-plan extraction requires each produced object to have the exact plan
  target and variant, rejects a non-canonical or cross-target Intel binding,
  and rejects an emitted ISA requirement above it. This blocks an unattested,
  foreign, cross-target, or under-tier object before final linking;
- the shared x64 linker rejects different non-empty variant attestations in
  one object set, rejects a cross-target Intel binding, and rechecks each
  durable ISA requirement against its variant;
- compiler-owned runtime, glue, entry, and embedded memory-provider objects get
  the same attestation. External link inputs and externally supplied runtime
  objects are not falsely stamped; empty legacy inputs remain opaque and do
  not supply compatibility proof;
- the compiler cache ABI includes the TOBJ v9 variant and emitted-ISA
  attestation boundary;
- the public build path currently constructs the portable selection. The
  explicit internal pipeline accepts an Intel selection without cache aliasing;
- the internal full executable entry accepts that selection across planning,
  runtime generation, and linking. `BuildStats.CodegenCacheVariant` reports the
  exact identity. `BuildStats.NativeArtifactISARequirement` reports the exact
  highest durable object requirement only when all inputs attest; otherwise it
  reports `opaque`. The public entry still selects the portable baseline;
- the bound Intel full-build entry carries the exact receipt through the same
  pipeline. Before it returns, it reloads the output through the bound
  manifest/file guard. `BuildStats.IntelHostCPUIDSnapshotSHA256` reports the
  receipt identity, and `BuildStats.NativeArtifactSHA256` matches the validated
  manifest digest;
- that entry also writes the canonical
  `tetra.intel_artifact_compatibility.v2` receipt and reports its path in
  `BuildStats.IntelArtifactCompatibilityReceiptPath`. The sealed handoff
  returns copied canonical receipt bytes and their stable SHA-256 identity.
  The entry reports that identity in
  `BuildStats.IntelArtifactCompatibilityReceiptSHA256`. Public portable builds
  leave all four Intel receipt fields empty. The entry reloads and validates
  the persisted three-file handoff before it reports success. Later path
  changes cannot alter its sealed receipt bytes or digest. A final sealed
  `ValidateBuildStats` guard requires the reported variant, artifact ISA
  requirement, compiler, manifest and receipt paths, artifact digest, host
  digest, and receipt digest to match that same handoff;
- the proof-backed `copy []u8` and `memset_zero []u8` machine paths use
  16-byte SSE2, 32-byte AVX2, or 64-byte AVX-512F chunks;
- the proof-backed `map_add_const []i32` and `slice_sum []i32` paths use four
  SSE2, eight AVX2, or sixteen AVX-512F lanes;
- all AVX2 paths require the validated `intel_avx2` policy and emit
  `vzeroupper` before the scalar tail or a later call;
- the AVX-512F copy form uses foundation-only `VMOVDQU32` ZMM moves. The
  memset form uses foundation-only `VPXORD` zeroing and `VMOVDQU32` stores.
  The map form uses foundation-only `VPBROADCASTD`, `VMOVDQU32`, and `VPADDD`.
  The sum form uses a foundation-only ZMM accumulator and `VEXTRACTI64X4`,
  then reduces through the required AVX2 and SSE2 tier chain. All four keep
  scalar tails and emit `vzeroupper` before the tail or a later call;
- `AllowsIntelAVX512FCodegen` accepts only sealed Intel CPUID provenance, not
  portable or explicit features. No other lowerings consume the AVX-512F
  query, and no AVX-512 performance claim exists;
- typed AVX2 and AVX-512F emitter methods monotonically record the highest
  `EmittedISARequirement`. `x64obj` validates the final ledger against the
  sealed `CodegenOptions` before it returns an object. AVX-512F authority can
  cover inherited AVX2 reduction instructions, but portable, explicit, and
  AVX2-only authority cannot cover AVX-512F emission;
- one canonical parser maps each exact emitted-ISA wire value to its typed
  requirement and minimum Intel tier. Profile and artifact checks share one
  tier order. A cross-package test keeps the TOBJ wire names equal to the typed
  x64 contract;
- compiler-owned attestation, variant-aware cache load/store, and the x64
  linker recheck the durable TOBJ v9 requirement against its variant. A lower
  requirement is valid under a higher variant. Empty pre-v9 or external
  requirements remain opaque and do not supply proof;
- after runtime and memory-provider selection, the native linker input
  aggregator combines every object with a sealed native-link requirement. The
  linker derives its entry-stub part from the typed emitter ledger and adds an
  explicit executable-format boundary for loader, PLT, import, relocation, and
  header code. A registry test requires every executable backend to provide
  this contract. The linker requirement must fit the sealed codegen variant
  before linking. The aggregator computes the exact maximum only when every
  input supplies a durable requirement. One empty object makes the artifact
  requirement `opaque`. It does not infer a tier from machine bytes;
- the ledger is not a byte-stream disassembler. Direct `Emitter.Emit` remains
  an internal untracked boundary. The private `emitISA` helper updates the
  ledger and emits instruction bytes in one call. A production-source audit
  rejects a direct VEX or EVEX prefix literal outside this helper or with the
  wrong Intel emitter file or tier. New Intel-specific instructions must use a
  typed method that records their tier;
- Linux, macOS, and Windows object tests verify that the shared x64 core emits
  the same guarded AVX2 and AVX-512F copy, memset, map, and sum instructions
  through each platform ABI. Host-gated Linux execution tests check the
  64-byte or 16-lane bodies and scalar tails against the portable results;
- an unexported proof binds `intel_cpuid` provenance to its exact canonical
  feature set, so a copied profile cannot gain features by mutation;
- a second unexported full-profile proof binds the Intel vendor, decoded
  signature, maximum CPUID leaf, AVX hardware and OS-state evidence, resolved
  tier, and sealed feature proof. Tier and host-policy consumers reject any
  copied profile with mutated identity or evidence;
- `IntelTargetProfile.ValidatedCopy` rechecks that proof and deep-copies the
  feature slice. Captured evidence, codegen policies, and artifact handoffs use
  this boundary so later caller mutation cannot change their stored profile;
- serialization intentionally drops both proofs. Persist a CPUID snapshot and
  resolve it again instead of trusting a serialized derived profile;
- `tetra.intel_cpuid_snapshot.v1` is the canonical durable snapshot format. It
  has a 4 KiB input bound and rejects duplicate or unknown fields, trailing
  data, non-canonical JSON, invalid schemas, and invalid evidence;
- snapshot resolution rejects contradictory raw evidence, including leaf 7
  data below `MaxBasicLeaf=7`, XCR0 data without OSXSAVE, OSXSAVE or AVX
  without XSAVE, OSXSAVE without mandatory x87 XCR0 state, AVX2 without AVX,
  and YMM state without XMM or AVX;
- `CodegenSelection.SupportsIntelHost` compares the required sealed tier with a
  freshly validated host profile before a target-specific artifact runs;
- receipt-aware selection, artifact-variant, manifest, and file-loader guards
  validate `CapturedIntelHostEvidence` directly instead of detaching the
  compatibility decision from its raw snapshot;
- `BoundIntelCodegenSelection` routes artifact-variant, manifest, and file
  validation through its sealed selection/receipt pair. It rejects a replaced
  selection or a different valid host receipt before compatibility checks;
- `IntelISATierForTargetFeatureCacheDiscriminator` recognizes only the four
  canonical persisted Intel variants. It derives the artifact requirement and
  never selects the host maximum or dispatches code. Its reverse mapping uses
  the same sealed tier-to-feature codegen path, so wire strings are not
  duplicated in the resolver;
- `CodegenSelection.ValidateArtifactForIntelHost` also requires the exact
  `BuildStats` variant before it accepts that host. It rejects attestation drift,
  an under-tier Intel profile, and a mutated host profile without probing or
  dispatching automatically;
- `tetra.native_artifact_codegen.v2` is the strict canonical durable manifest.
  It binds the target, variant, final artifact ISA requirement, compiler
  version, and executable SHA-256. Its
  parser rejects duplicate or unknown fields, trailing values, non-canonical
  JSON, schema drift, and digest tampering. The manifest validator recognizes
  Intel CPUID source claims through the central discriminator schema, requires
  one of the four canonical Intel variants, and rejects an Intel variant on a
  target without 64-bit x64 registers. Host validation also rejects a manifest
  from a different compiler version;
- Intel manifest and file guards use a concrete final requirement for host
  compatibility. An AVX-512F build variant whose complete artifact requirement
  is AVX2 can run on a validated AVX2 Intel host. An `opaque` artifact keeps the
  selected variant tier and cannot claim this reduction;
- internal explicit executable builds atomically write the `.tcodegen.json`
  sidecar and return its path in `BuildStats`. Public portable builds do not
  create this sidecar;
- `ValidateNativeArtifactManifestForCurrentIntelHost` explicitly captures a
  fresh Intel CPUID profile and returns it as evidence after validation. It
  does not execute or dispatch the artifact;
- the `...ForCurrentIntelHostEvidence` manifest and file-loader forms return
  the sealed single-capture receipt as well. Callers can persist its canonical
  raw snapshot instead of losing the evidence behind the compatibility result;
- `LoadAndValidateNativeArtifactForIntelHost` reads the artifact and only its
  derived sibling manifest. Both must be regular files with no symbolic-link
  path component. The artifact is bounded at 256 MiB and the sidecar at 4 KiB.
  It returns a sealed interface whose byte and host accessors return copies.
  The handoff covers the returned digest-checked bytes; its diagnostic path is
  not an execution authorization;
- `LoadAndValidateNativeArtifactForCurrentIntelHost` combines that exact-file
  handoff with fresh Intel CPUID capture;
- `ResolveIntelNativeArtifactForCapturedHost` derives a required tier from the
  concrete manifest value or, for `opaque`, from the
  persisted Intel variant. It binds the supplied host receipt but does not
  reconstruct or expose codegen authority. It rejects portable, explicit,
  non-canonical, tampered, and under-tier inputs. It also requires a 64-bit
  x64 register target, so an x86 target cannot borrow an Intel x64 variant;
- `LoadAndResolveIntelNativeArtifactForCapturedHost` reads the regular artifact
  and exact sibling once, then returns a self-describing sealed handoff. Its
  validated accessors return copied bytes, the manifest, and the host receipt
  without a caller-supplied tier;
- the in-memory and file-backed `...ForCurrentHost` resolvers each capture one
  fresh receipt, derive the exact requirement or conservative variant fallback,
  and return it inside the sealed handoff. They do not execute or dispatch the
  artifact;
- `tetra.intel_artifact_compatibility.v2` binds the target, Intel variant,
  artifact ISA requirement, compiler version, artifact SHA-256, canonical
  artifact-manifest SHA-256, and host CPUID snapshot SHA-256. Its strict 4 KiB
  parser rejects duplicate,
  unknown, trailing, non-canonical, or malformed data;
- the resolver and compatibility receipts require a 64-bit x64 register
  target. A persisted Intel variant paired with x86 or an unrelated target
  fails closed;
- the compatibility receipt stores only the host snapshot digest, not raw
  CPUID data. Validation requires the exact self-describing handoff. The path
  writer rechecks the regular artifact and exact sibling manifest before an
  atomic sidecar replacement. The receipt does not authorize later execution;
- `ValidatedIntelArtifactCompatibility` seals the exact artifact bytes,
  codegen manifest, captured host evidence, and compatibility receipt. Its
  accessors validate the pair and return copied bytes or immutable evidence;
- `LoadAndValidateIntelArtifactCompatibilityForCapturedHost` reads all three
  regular exact siblings and rejects receipt, manifest, artifact, or host
  drift. The current-host form captures one fresh receipt. Neither form
  executes the artifact, and later path changes do not alter the sealed bytes;
- durable-snapshot compatibility forms accept canonical snapshot bytes or a
  regular non-symlink snapshot file. They rehydrate the exact sealed host
  evidence through the shared reader, reject fingerprint or format drift, and
  perform no host probe;
- explicit feature evidence cannot enable the Intel AVX2 machine paths.

This profile and policy are internal code-generation inputs. They do not expose
a public target flag or automatically enable target-specific rewrites.
Non-Intel hosts fail closed at this boundary. No AMD detection or dispatch path
is part of this slice. The compatibility guard is explicit; the public compiler
does not perform automatic host dispatch in this slice.

## Native x64 verification matrix (v0.2.0 / Epic 09)

### Object-level contracts

- shared emitter/x64 core emits deterministic rel32 patch points and validates rel32 bounds.
- TOBJ writer/reader preserves `target/module/code/data/symbols/relocs` and rejects invalid
  magic/version/header strings.
- x64 object builder keeps deterministic symbol ordering and emits only valid reloc kinds:
  - `RelocCallRel32` for unresolved calls,
  - `RelocDataDisp32` for literal/data LEA fixups,
  - `RelocIATDisp32` only on Windows import paths.

### ABI edge cases

- SysV and Win64 argument spilling is validated for 0..10 parameters.
- Call lowering validates stack/register argument boundaries (including stack-argument cases above
  register windows).
- Return-slot layouts (`0/1/2`) are validated on both ABIs.
- Shared `ctx_switch` lowering has explicit SysV/Win64 emission checks.

### Mismatch diagnostics

- shared emission fails early on missing ABI/emitter buffers and unsupported return-slot layouts.
- ABI helpers fail with explicit diagnostics for missing context pointers and stack underflow.
- native linkers reject cross-target objects with a clear `linker target mismatch` diagnostic before
  format writing.

### Build-only target expectations

- native build smoke is verified for `linux-x64`, `macos-x64`, `windows-x64` on object/executable
  paths without requiring
  cross-host execution.
- execution evidence remains host-bound (`host == target`); non-host targets are build-verified
  only.

## Remaining OS-specific areas

- **ABI/OS services**: syscalls vs imports, stack alignment, and calling conventions are handled in
  `x64abi`.
- **Executable format writers**: ELF/Mach-O/PE are format-specific by nature (they sit on top of
  `linkcore`).
- **Runtime objects**: some runtime components (for example actors) are currently emitted as TOBJ
  objects and still have
  low-level, ABI-aware code paths that should stay thin and well-documented.

## Notes on future architectures (e.g. ARM64)

This “hourglass” split makes it much easier to share *OS-agnostic* compiler logic across targets,
but adding a new CPU
architecture is still substantial work:

- a new IR → ISA emitter (analogous to `x64core`)
- an ABI/OS services adapter for that ISA (analogous to `x64abi`)
- relocation rules and tests for the new ISA
- (optionally) object builder/writer abstractions if the ISA has different patch/reloc needs

In other words: the codebase is architecturally prepared for additional architectures, but they are
not “trivial”.
