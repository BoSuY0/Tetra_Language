# P17.4 Target CPU Feature Detection Foundation Design

Status: Approved by active `GOAL.md` P17.4 Bridge. The original batch narrowed
target-cpu work to evidence and contracts. A later Intel-only follow-on now
adds guarded host CPUID capture without changing public compiler semantics.

## Goal

Promote the P17.4 `target_cpu_feature_detection` row from `not_yet_covered` to
`implemented_narrow` by adding a deterministic internal target-feature model,
portable baseline fallback, guarded codegen contract, and negative
safe-semantics tests.

## Observed Facts

- `compiler/internal/opt/pgo_lto.go` owns the
  `tetra.optimizer.pgo_lto_target_cpu.v1` coverage rows.
- `compiler/internal/backend/x64.CodegenOptions` is the internal native x64
  backend option carrier.
- Public `compiler.BuildOptions` has no PGO/profile/LTO/target-cpu semantic
  tuning fields and is guarded by `TestBuildOptionsExposeNoBackendSemanticMode`.
- Existing vectorized linux-x64 paths already use baseline SSE2-style opcodes,
  but P17.4 must not claim performance or target-specific tuning from that.

## Design

Use an explicit internal target-feature input model instead of host CPU probing.
The zero value resolves to a portable baseline. For x64/x32 targets this
baseline records `sse2`; for non-x64 register-width targets it records no SIMD
features and keeps machine-specific feature use disabled.

The feature model is reportable evidence only:

- it validates and canonicalizes target feature names;
- it rejects unknown features and features below the portable baseline;
- it records source as `portable_baseline` or `explicit`;
- it exposes whether a backend may use a named feature;
- it does not flow from public `BuildOptions`;
- it does not change source, IR, validation, or safe-program semantics.

## Implementation Plan

1. Add RED tests in `compiler/internal/backend/x64` for target-feature
   resolution, portable fallback, explicit feature validation, and baseline
   rejection.
2. Add RED tests in `compiler/internal/opt` that the P17.4 target-cpu row is
   `implemented_narrow` only after target-feature model evidence, portable
   baseline fallback, guarded codegen contract, and negative safe-semantics
   evidence exist.
3. Add RED tests in `compiler` that public `BuildOptions` still has no
   target-cpu/profile/LTO semantic field and that native codegen options resolve
   only to the portable baseline by default.
4. Implement the smallest internal x64 target-feature model needed by the
   tests. Keep existing codegen behavior unchanged.
5. Update the P17.4 coverage row, feature registry text, audit/progress docs,
   generated manifest, and goal sidecars with bounded non-claims.

## Verification

Focused RED/GREEN:

```bash
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/internal/backend/x64 \
  ./compiler/internal/opt ./compiler ./compiler/tests/semantics -run \
  'TestTargetFeatureModelUsesPortableBaselineAndRejectsUnsafeDrift|'\
'TestCodegenOptionsTargetFeatureGuardIsEvidenceOnly|'\
'TestPGOLTOTargetCPUCoverageAuditsP17PlanList|'\
'TestNativeCodegenOptionsUsePortableTargetFeatureBaseline|'\
'TestBuildOptionsExposeNoBackendSemanticMode|'\
'TestFeatureRegistryCoversReleaseStatusesAndKeyBoundaries' -count=1
```

Broad relevant gate:

```bash
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/internal/backend/x64 \
  ./compiler/internal/backend/x64core ./compiler/internal/backend/linux_x64 \
  ./compiler/internal/opt ./compiler/internal/validation ./compiler ./compiler/tests/semantics \
  ./tools/cmd/validate-manifest ./tools/cmd/verify-docs
```

After code changes, run `graphify update .`, `git diff --check`, stale/overclaim
scans, scratch scan, and `GOCACHE=$(pwd)/.cache/go-build-ideal-plan go clean
-cache`.

## Non-Claims

- The original P17.4 batch did not implement host CPU detection. The follow-on
  detector accepts only `GenuineIntel` and fails closed for every other vendor.
- The original P17.4 batch added no target-specific rewrite or AVX/AVX2 path.
  The Intel follow-on adds only guarded `copy []u8` and `memset_zero []u8`
  plus `map_add_const []i32` and `slice_sum []i32` AVX2 machine paths. It makes
  no LTO, PGO, performance, or C/Rust parity claim.
- No public target-cpu/profile/LTO flag changes safe-program semantics.

## Intel-only follow-on

The follow-on keeps host capture separate from policy:

1. amd64 assembly captures CPUID leaves `0`, `1`, and `7` and reads `XCR0`
   only when `OSXSAVE` is present.
2. `IntelCPUIDSnapshot` is the stable deterministic input to
   `ResolveIntelTargetProfile`.
   `CaptureHostIntelTargetEvidence` binds one current raw snapshot to the exact
   resolved profile. Its accessors return copies, and it supplies canonical
   durable snapshot bytes plus their stable SHA-256 identity. Receipt
   validation recomputes the stored identity from all raw snapshot fields, so
   even CPUID-bit drift outside the derived profile fails closed.
   `CaptureHostIntelCPUIDSnapshot` exposes the same validated raw evidence to
   durable callers. `ParseIntelHostEvidenceSnapshot` strictly rehydrates the
   sealed raw/profile receipt from those canonical bytes without a host probe.
   Explicit file persistence uses atomic replacement and mode `0600`, rejects
   symlink parents or outputs, and reads the result back to verify the receipt
   fingerprint. Builds never persist raw CPUID data implicitly. The shared
   reader accepts only a bounded regular non-symlink file.
3. The resolver decodes Intel family, model, and stepping. It requires SSE2,
   records SSE4.1 when present, and exposes AVX2 only when the SSE4.1 tier plus
   CPU and OS vector-state requirements pass.
4. The profile selects one guarded internal tier: `intel_x64_baseline`,
   `intel_sse4_1`, or `intel_avx2`.
5. `IntelCodegenPolicy` binds the profile to one explicit tier. It can cap
   output below the host maximum and rejects conflicting feature input. The
   constructor takes a validated deep copy, so caller mutation cannot change
   the stored feature slice. Captured-host receipts and artifact handoffs use
   the same `IntelTargetProfile.ValidatedCopy` boundary.
6. `TargetFeatureCacheDiscriminator` binds the feature source and canonical
   feature set for cache separation when emitted machine bytes differ.
7. `cache.CodegenCacheVariant` validates that discriminator. Variant-aware
   object-cache APIs hash it into the cache key, and build-native selections
   return the typed variant with their codegen options.
8. `buildnative.CodegenSelection` stores its options and variant privately,
   binds the target triple, returns copied feature input, and rejects identity
   or cross-target mismatches.
   Receipt-aware constructors and compatibility guards accept
   `CapturedIntelHostEvidence` directly. They return an opaque
   `BoundIntelCodegenSelection` whose proof binds the target, cache
   discriminator, and canonical snapshot SHA-256. The current-host constructor
   captures one receipt but requires an explicit tier; it does not select the
   host maximum or dispatch automatically. Bound artifact guards reject a
   replaced selection or a different valid receipt.
9. Module planning and compilation consume the same selection identity.
   Variant-aware cache load/store separates Intel and portable objects and
   rejects a mismatched plan before machine code is emitted. The plan stores
   the canonical target triple and exact cache variant; compilation rejects
   drift in either field before codegen. The native build target retains that
   selection for compiler-owned runtime and glue codegen.
   Derived non-feature options refresh through the sealed selection without
   losing Intel proof or cache identity.
10. TOBJ v9 stores the cache-variant attestation and emitted ISA requirement.
    A shared Intel target-binding guard accepts only a canonical Intel tier on
    a target with 64-bit x64 registers. Cache load rejects and removes an
    object with a cross-target Intel binding, copied into another variant path,
    or carrying a requirement above its variant. The TOBJ reader also requires
    exact EOF after the relocation table. An appended payload invalidates the
    full attested envelope and the cache removes it as corrupt. The compiler
    cache ABI includes this wire-format boundary.
11. Module-plan extraction requires the exact selected target and variant on
    every produced object, rejects a non-canonical or cross-target Intel
    binding, and rejects a durable ISA requirement above it. The shared x64 linker rejects different
    non-empty variant attestations in one object set, rejects a cross-target
    Intel binding, and rechecks each requirement against its variant.
    Compiler-owned runtime, glue, entry, and
    embedded memory-provider objects get the same identity. External link and
    runtime inputs are not falsely stamped; empty legacy inputs remain opaque
    and do not supply compatibility proof.
12. An internal full executable entry accepts an explicit sealed selection
    through planning, runtime generation, and linking. `BuildStats` reports the
    exact variant. The public build entry still selects the portable baseline.
    A bound Intel entry carries the exact receipt through that build and
    reloads the output through the bound manifest/file guard before success.
    Its stats report the canonical host-receipt SHA-256 and the validated
    artifact SHA-256. Public portable builds leave both values empty.
13. `TargetFeatureSourceIntelCPUID` carries a sealed proof of the exact
    canonical feature set. A plain or mutated external `TargetFeatures` value
    cannot claim this source. A second sealed full-profile proof binds the
    Intel vendor, signature, maximum CPUID leaf, AVX hardware and OS-state
    evidence, tier, and feature proof. Policy consumers reject field mutation.
14. Derived profile serialization drops both proofs. A durable consumer must
    persist `tetra.intel_cpuid_snapshot.v1` and resolve it again before codegen.
15. The v1 snapshot parser rejects schema drift, duplicate or unknown fields,
    trailing data, non-canonical JSON, documents above 4 KiB, non-Intel
    vendors, and incomplete Intel evidence. Resolution also rejects leaf 7
    evidence below the advertised maximum leaf, XCR0 without OSXSAVE, OSXSAVE
    or AVX without XSAVE, OSXSAVE without mandatory x87 XCR0 state, AVX2
    without AVX, and invalid XMM/YMM dependencies.
16. Explicit feature evidence remains inert for Intel-specific codegen. Only a
    validated Intel policy can enable the four AVX2 machine paths.
17. `CodegenSelection.ValidateArtifactForIntelHost` requires exact agreement
    between the reported `BuildStats` variant and the sealed selection, then
    checks a freshly validated Intel profile. It rejects variant drift and an
    under-tier or mutated host without automatic probing or dispatch.
18. `tetra.native_artifact_codegen.v2` is a strict canonical durable manifest.
    It binds target, variant, final artifact ISA requirement, compiler version,
    and executable SHA-256. Parsing
    rejects duplicate or unknown fields, trailing values, non-canonical JSON,
    schema drift, and artifact tampering. Construction and parsing also reject
    malformed Intel CPUID variant claims and any canonical Intel variant on a
    target without 64-bit x64 registers. The manifest uses the same shared
    target-binding guard as the cache, module plan, and linker. Host validation rejects compiler
    version drift. Internal explicit builds atomically write the
    `.tcodegen.json` sidecar and return its path in `BuildStats`. Public
    portable builds do not create this sidecar.
    Intel host validation uses a concrete complete requirement. An `opaque`
    artifact conservatively requires the selected variant tier.
19. An explicit current-host validator captures fresh Intel CPUID evidence,
    validates the persisted manifest, and returns the host profile. It does not
    execute or dispatch the artifact. Evidence-returning manifest and file
    loader forms also return the sealed single-capture receipt so callers can
    retain the canonical raw snapshot behind the decision.
20. A sealed file handoff reads an artifact and only its derived sibling
    manifest. It accepts only regular files with no symbolic-link path
    component, with a 256 MiB artifact bound and 4 KiB sidecar bound. It
    returns copied digest-covered bytes and copied Intel host evidence. The
    returned path is diagnostic and does not authorize later path-based
    execution. A current-host form adds fresh Intel CPUID capture.
21. A strict persisted-variant resolver recognizes only the canonical
    baseline, SSE4.1, AVX2, and AVX-512F Intel variants. It derives the artifact's
    required tier, not the host maximum, and performs no dispatch. The reverse
    mapping derives every wire identity through the same sealed tier-to-feature
    codegen path, so the resolver does not duplicate strings. A
    self-describing sealed handoff binds that requirement to a captured receipt
    without reconstructing or exposing codegen authority. It rejects portable,
    explicit, non-canonical, tampered, and under-tier inputs. It requires a
    64-bit x64 register target and rejects cross-target Intel variant claims.
    It returns copied exact bytes without requiring the caller to supply a tier. Current-host forms
    capture one fresh receipt and return it without executing or dispatching
    the artifact.
22. `tetra.intel_artifact_compatibility.v2` is a strict canonical audit
    receipt. It binds the target, Intel variant, artifact ISA requirement,
    compiler version, artifact
    SHA-256, canonical artifact-manifest SHA-256, and host CPUID snapshot
    SHA-256. It stores the snapshot digest, not raw CPUID data. Its 4 KiB
    parser rejects schema, duplicate-field, unknown-field, trailing-data,
    non-canonical, and digest drift. The path writer rechecks the regular
    artifact and exact sibling manifest before atomic replacement. A bound
    full build writes this receipt and reports its path and canonical SHA-256;
    a portable build reports neither. A sealed three-file handoff validates
    the artifact, codegen manifest, host evidence, and compatibility receipt as
    one value. It returns copied canonical receipt bytes and their stable
    digest. Captured-
    host and single-capture current-host loaders reject drift without executing
    the artifact. Later changes to diagnostic paths do not alter the sealed
    bytes or receipt digest. The bound full build reloads this persisted
    handoff before success. Its final stats guard correlates the reported
    variant, compiler version, manifest and receipt paths, artifact digest,
    host digest, and receipt digest with that same sealed handoff. It rejects
    empty portable stats or drift in any identity field.
    Durable-snapshot forms accept canonical bytes or a bounded regular
    non-symlink snapshot file. They rehydrate the exact sealed host receipt and
    reject format or fingerprint drift without probing current hardware.
    The resolver and compatibility receipts require a 64-bit x64 register
    target and reject a persisted Intel variant paired with x86 or an
    unrelated target.
    The receipt is audit evidence, not execution authorization.
23. AVX-512F is an explicit sealed tier. It requires the Intel
    AVX-512F CPUID bit, the existing SSE4.1 and AVX2 tier chain, and complete
    x87, XMM, YMM, opmask, ZMM-hi256, and hi16-ZMM state in `XCR0`. Incomplete
    state and under-tier artifact hosts fail closed. The tier has a canonical
    cache and artifact identity. Bounded `copy []u8`, `memset_zero []u8`,
    `map_add_const []i32`, and `slice_sum []i32` lowerings use AVX-512F-only
    `VMOVDQU32`, `VPXORD`, `VPBROADCASTD`, and `VPADDD` body instructions in
    64-byte or 16-lane chunks. Slice sum uses `VEXTRACTI64X4` and then the
    required AVX2 and SSE2 tier chain for exact reduction. They preserve scalar
    tails and emit `VZEROUPPER` at vector transitions. Its guarded query accepts
    only sealed Intel CPUID provenance. Portable and explicit feature evidence
    cannot enable it. No other lowering or AVX-512 performance claim exists.
24. Linux, macOS, and Windows object tests verify that all platform ABIs use
    the same guarded Intel AVX2 and AVX-512F core.
25. Typed AVX2 and AVX-512F emitter methods monotonically record the highest
    emitted ISA requirement. Object finalization rejects that requirement when
    it exceeds the sealed codegen tier. Portable and explicit feature evidence
    cannot authorize Intel emission, while AVX-512F authority covers the
    inherited AVX2 reduction chain. This ledger is not a disassembler. Direct
    raw byte emission remains an internal boundary and cannot supply ISA proof.
    The private `emitISA` helper updates the ledger and emits instruction bytes
    in one call. A production-source audit rejects a direct VEX or EVEX prefix
    literal outside this helper or with the wrong Intel emitter file or tier.
    TOBJ v9 persists the ledger. Compiler attestation, cache load/store,
    module-plan extraction, and the x64 linker reject a durable requirement
    above its variant. A higher variant
    can cover a lower requirement. Empty pre-v9 or external requirements remain
    opaque and do not supply proof. One canonical parser maps exact wire values
    to typed requirements and minimum Intel tiers. Profile and artifact guards
    share one tier order. A drift test keeps TOBJ wire names equal to the typed
    x64 contract.
26. After all runtime, glue, linked, entry, and memory-provider objects are
    selected, native artifact aggregation also includes a sealed native-link
    requirement. Its entry-stub requirement comes from the typed emitter
    ledger. An explicit executable-format boundary covers loader, PLT, import,
    relocation, and header code added outside TOBJ. A registry test requires
    every executable backend to provide this contract. The linker requirement
    must fit the sealed codegen variant before linking. Aggregation reports
    the exact highest durable requirement only when every input attests. One empty
    object produces the explicit `opaque` artifact value, even when the linker
    requirement is exact. `BuildStats`, the v2 artifact manifest, and the v2
    compatibility receipt preserve the same value. Manifest validation rejects
    a concrete requirement above its variant.
27. A complete lower requirement can admit a lower validated Intel host while
    the exact codegen variant identity remains unchanged. `opaque` inputs fall
    back to the variant tier. In-memory, captured-receipt, file, and
    self-describing resolvers use the same mapping and perform no dispatch.

The follow-on does not add AMD support, public target selection, or a new
optimizer pass. Its only ISA-specific lowering is the proof-backed `copy []u8`
and `memset_zero []u8` plus `map_add_const []i32` machine paths selected by
`IntelCodegenPolicy` at the `intel_avx2` tier. The `slice_sum []i32` path uses
the same policy and reduces its upper YMM half before the existing SSE2
horizontal reduction.
The AVX-512F tier widens `copy []u8` and `memset_zero []u8` to 64-byte chunks,
and `map_add_const []i32` and `slice_sum []i32` to 16 lanes. Host-gated
execution tests check all four AVX-512F bodies and scalar tails against the
portable results.
