# PGO / LTO / Target CPU Evidence v1

Status: P17.4 progress audit for the Ideal Master Plan.

## Summary

`compiler/internal/opt.PGOLTOTargetCPUCoverage()` emits schema
`tetra.optimizer.pgo_lto_target_cpu.v1` for the P17.4 target list. The current bounded slice adds
`tetra.optimizer.profile.v1`, a canonical JSON profile collection format with schema validation,
deterministic function/counter ordering, duplicate identity rejection, and negative counter
rejection.

The format is inert evidence. No optimizer pass consumes profile data in this slice. The optimizer
manager now accepts that validated profile as internal `Options.ProfileInput`, records
`profile_input_policy` in pass reports and translation-validation metadata, and rejects
profile-guided rewrite policy until a dedicated validation hook exists. Target-cpu feature detection
now has a portable baseline plus an Intel-only CPUID profile, explicit ISA-tier policy, and guarded
AVX2 codegen for four proof-backed vector paths. No optimizer target-specific rewrite or public
target-cpu selection is
implemented. The LTO/incremental row now has an internal `tetra.incremental.module_summary.v1`
summary schema with dependency hash contract evidence and an explicit non-consumer boundary.
`PGOLTOTargetCPUSafeSemanticsClosure()` now validates the final P17.4 safe-semantics row and records
negative fake-claim guards. `BuildOptions` still exposes no public PGO/profile/LTO/target-cpu
semantic tuning flag, so safe-program semantics remain unchanged.

## Coverage

- **Target:** profile collection format
  - **Status:** `implemented_narrow`
  - **Evidence:** `ProfileCollection`, `MarshalProfileCollection`, `ParseProfileCollection`,
    `TestProfileCollectionFormatV1RoundTripsAndRejectsUnsafeDrift`
  - **Boundary:** `tetra.optimizer.profile.v1` records canonical JSON function entry counts and
    named counters, rejects duplicate function/counter identity and negative counter JSON, and
    remains inert evidence only.

- **Target:** PGO input to optimizer
  - **Status:** `implemented_narrow`
  - **Evidence:** `Options.ProfileInput`,
    `TestManagerAcceptsProfileInputAsValidatedMetadataWithoutChangingIR`,
    `TestManagerRejectsProfileGuidedRewritePolicyUntilValidationExists`,
    `TestBuildOptimizationValidationMetadataRecordsMachineCheckableEvidence`
  - **Boundary:** Internal optimizer input is limited to validating a canonical profile, recording
    profile digest and `profile_input_policy=unused` in pass reports and validation metadata,
    running normal translation validation for the pass, and rejecting profile-guided rewrite policy.
    No profile-guided rewrite is implemented.

- **Target:** target-cpu feature detection
  - **Status:** `implemented_narrow`
  - **Evidence:** `CodegenOptions.TargetFeatureEvidence`,
    `CodegenOptions.TargetFeatureCacheDiscriminator`,
    `CodegenOptions.AllowsIntelAVX512FCodegen`,
    `cache.CodegenCacheVariant`,
    `buildnative.CodegenSelection.Validate`,
    `buildnative.CodegenSelection.ValidateForTarget`,
    `planNativeModuleBuildWithCodegenSelection`,
    `compileNativeModulePlanWithCodegenSelection`,
    `TestPipelineIntelCodegenCacheVariantSeparatesFromPortable`,
    `tobj.Object.CodegenCacheVariant`,
    `tobj.Object.EmittedISARequirement`,
    `TestObjectRoundTripPreservesV9MetadataSymbolsDigestsAndRelocs`,
    `TestObjectV8ReadLeavesEmittedISARequirementAttestationAbsent`,
    `TestCodegenCacheRejectsEmittedISARequirementAboveVariant`,
    `buildplan.ObjectsFromModulePlan`,
    `TestObjectsFromModulePlanRejectsMixedCodegenVariant`,
    `TestObjectsFromModulePlanRejectsEmittedISARequirementAboveVariant`,
    `TestObjectsFromModulePlanAllowsLowerEmittedISARequirementUnderHigherVariant`,
    `NativeArtifactISARequirementForObjects`,
    `TestNativeArtifactISARequirementForObjectsReturnsExactMaximum`,
    `TestNativeArtifactISARequirementForObjectsKeepsOpaqueInputsOpaque`,
    `linkcore.LinkX64Objects`,
    `TestLinkX64ObjectsRejectsMixedCodegenCacheVariants`,
    `TestLinkX64ObjectsAllowsLegacyObjectBesideAttestedSet`,
    `TestLinkX64ObjectsRejectsEmittedISARequirementAboveVariant`,
    `TestLinkX64ObjectsAllowsLowerEmittedISARequirementUnderHigherVariant`,
    `nativeBuildTarget.selection`,
    `resolveExecutableBuildTarget`,
    `CodegenSelection.WithBuildOptions`,
    `TestConfigureNativeBuildTargetCodegenPreservesIntelSelection`,
    `attestCompilerGeneratedNativeObject`,
    `TestIntelSelectionAttestsCompilerOwnedRuntimeButNotLinkedObject`,
    `TestCompilerGeneratedNativeObjectAttestationRejectsSelectionDrift`,
    `buildFileWithStatsOptAndCodegenSelection`,
    `buildFileWithStatsOptAndBoundIntelSelection`,
    `BuildStats.CodegenCacheVariant`,
    `BuildStats.NativeArtifactISARequirement`,
    `BuildStats.IntelHostCPUIDSnapshotSHA256`, `BuildStats.NativeArtifactSHA256`,
    `BuildStats.IntelArtifactCompatibilityReceiptPath`,
    `BuildStats.IntelArtifactCompatibilityReceiptSHA256`,
    `TestBuildFileWithExplicitIntelSelectionEndToEnd`,
    `TestBoundIntelSelectionBuildBoundaryRejectsMissingOrTargetDrift`,
    `CodegenSelection.ValidateArtifactForIntelHost`,
    `CodegenSelection.ValidateArtifactForCapturedIntelHost`,
    `NativeArtifactCodegenManifest`,
    `ParseNativeArtifactCodegenManifest`,
    `CodegenSelection.ValidateNativeArtifactManifestForIntelHost`,
    `CodegenSelection.ValidateNativeArtifactManifestForCapturedIntelHost`,
    `TestNativeArtifactCodegenManifestRejectsUnsafeDrift`,
    `TestNativeArtifactCodegenManifestBindsExactISARequirement`,
    `nativeArtifactRequiredIntelISATier`,
    `TestNativeArtifactManifestHostGuardUsesExactRequirementAndOpaqueFallback`,
    `WriteNativeArtifactCodegenManifestForFile`,
    `BuildStats.NativeArtifactCodegenManifestPath`,
    `TestWriteNativeArtifactCodegenManifestForFileIsAtomicAndReadable`,
    `CodegenSelection.ValidateNativeArtifactManifestForCurrentIntelHost`,
    `CodegenSelection.ValidateNativeArtifactManifestForCurrentIntelHostEvidence`,
    `TestNativeArtifactManifestCurrentIntelHostValidationReturnsFreshEvidence`,
    `CodegenSelection.LoadAndValidateNativeArtifactForIntelHost`,
    `CodegenSelection.LoadAndValidateNativeArtifactForCapturedIntelHost`,
    `CodegenSelection.LoadAndValidateNativeArtifactForCurrentIntelHost`,
    `CodegenSelection.LoadAndValidateNativeArtifactForCurrentIntelHostEvidence`,
    `TestLoadAndValidateNativeArtifactForIntelHostReturnsSealedByteHandoff`,
    `TestLoadAndValidateNativeArtifactForIntelHostRequiresExactSiblingAndDigest`,
    `TestNativeArtifactFileHandoffRejectsIndirectionAndOversizedInputs`,
    `ResolveIntelTargetProfile`, `NewIntelCodegenPolicy`,
    `TestIntelFeatureProofRejectsMutationOutsideBackendPackage`,
    `TestIntelFullProfileProofRejectsIdentityAndEvidenceMutation`,
    `IntelTargetProfile.ValidatedCopy`,
    `TestIntelTargetProfileValidatedCopyIsDeepAndRejectsMutation`,
    `TestIntelCodegenPolicyDoesNotAliasCallerProfileFeatures`,
    `TestSerializedIntelProfileRequiresSnapshotRevalidation`,
    `MarshalIntelCPUIDSnapshot`, `ParseIntelCPUIDSnapshot`,
    `TestIntelCPUIDSnapshotFormatV1RejectsUnsafeDrift`,
    `TestResolveIntelTargetProfileRejectsInconsistentCPUIDEvidence`,
    `CapturedIntelHostEvidence`, `CaptureHostIntelTargetEvidence`,
    `CaptureHostIntelCPUIDSnapshot`,
    `CapturedIntelHostEvidence.CanonicalSnapshotSHA256`,
    `ParseIntelHostEvidenceSnapshot`,
    `TestCaptureHostIntelTargetEvidenceReturnsCanonicalIndependentCopies`,
    `TestCapturedIntelHostEvidenceRejectsInternalSnapshotOrProfileDrift`,
    `TestCapturedIntelHostEvidenceSealsRawBitsOutsideDerivedProfile`,
    `TestParseIntelHostEvidenceSnapshotRehydratesExactSealedReceipt`,
    `WriteIntelHostEvidenceSnapshotFile`, `ReadIntelHostEvidenceSnapshotFile`,
    `TestIntelHostEvidenceSnapshotFileRoundTripIsPrivateAndSealed`,
    `TestIntelHostEvidenceSnapshotFileRejectsIndirectionAndUnsafeInputs`,
    `IntelCodegenSelectionForCapturedHost`, `IntelCodegenSelectionForCurrentHost`,
    `BoundIntelCodegenSelection`, `BoundIntelCodegenSelection.Validate`,
    `BoundIntelCodegenSelection.ValidateArtifactVariant`,
    `BoundIntelCodegenSelection.ValidateNativeArtifactManifest`,
    `BoundIntelCodegenSelection.LoadAndValidateNativeArtifact`,
    `IntelISATierForTargetFeatureCacheDiscriminator`,
    `IntelTargetFeatureCacheDiscriminatorForISATier`,
    `TestIntelISATierForTargetFeatureCacheDiscriminatorIsStrict`,
    `TestResolveIntelTargetProfileDerivesAVX512FWithFullOSState`,
    `TestResolveIntelTargetProfileWithholdsAVX512FWithoutFullContract`,
    `TestIntelCodegenPolicyCapsAVX512FHostAtExplicitTier`,
    `TestTargetFeatureModelUsesPortableBaselineAndRejectsUnsafeDrift`,
    `TestIntelCPUIDSnapshotFormatV1RoundTripsAVX512FEvidence`,
    `TestResolveIntelNativeArtifactForCapturedHostRequiresExactAVX512FTier`,
    `ResolvedIntelNativeArtifact`,
    `ResolveIntelNativeArtifactForCapturedHost`,
    `LoadAndResolveIntelNativeArtifactForCapturedHost`,
    `ResolveIntelNativeArtifactForCurrentHost`,
    `LoadAndResolveIntelNativeArtifactForCurrentHost`,
    `TestResolveIntelNativeArtifactForCapturedHostIsSelfDescribing`,
    `TestResolveIntelNativeArtifactForCapturedHostRejectsUnsafeRequirements`,
    `TestResolveIntelNativeArtifactUsesExactRequirementAndOpaqueFallback`,
    `TestLoadAndResolveIntelNativeArtifactForCapturedHostUsesExactSibling`,
    `TestCurrentHostSelfDescribingIntelArtifactResolutionCapturesOneReceipt`,
    `IntelArtifactCompatibilityReceipt`,
    `MarshalIntelArtifactCompatibilityReceipt`,
    `ParseIntelArtifactCompatibilityReceipt`,
    `WriteIntelArtifactCompatibilityReceiptForResolvedArtifact`,
    `ReadIntelArtifactCompatibilityReceiptFile`,
    `IntelArtifactCompatibilityReceipt.CanonicalSHA256`,
    `TestIntelArtifactCompatibilityReceiptRoundTripBindsResolvedEvidence`,
    `TestIntelArtifactCompatibilityReceiptPreservesLowerExactRequirement`,
    `TestIntelArtifactCompatibilityReceiptParserRejectsUnsafeDrift`,
    `TestWriteIntelArtifactCompatibilityReceiptUsesExactResolvedFiles`,
    `ValidatedIntelArtifactCompatibility`,
    `validatedIntelArtifactCompatibility.ValidateBuildStats`,
    `LoadAndValidateIntelArtifactCompatibilityForCapturedHost`,
    `LoadAndValidateIntelArtifactCompatibilityForCurrentHost`,
    `TestLoadAndValidateIntelArtifactCompatibilitySealsExactThreeFiles`,
    `TestValidatedIntelArtifactCompatibilityRejectsBuildStatsDrift`,
    `TestLoadAndValidateIntelArtifactCompatibilityRejectsReceiptDrift`,
    `TestCurrentHostIntelArtifactCompatibilityUsesOneFreshReceipt`,
    `ValidateIntelArtifactCompatibilityForHostSnapshot`,
    `LoadAndValidateIntelArtifactCompatibilityForHostSnapshot`,
    `LoadAndValidateIntelArtifactCompatibilityForHostSnapshotFile`,
    `TestIntelArtifactCompatibilityRehydratesDurableHostSnapshot`,
    `CodegenSelection.SupportsCapturedIntelHost`,
    `TestIntelCodegenSelectionForCapturedHostKeepsReceiptAndExplicitTier`,
    `TestIntelCodegenSelectionForCurrentHostRequiresExplicitTierAndReturnsReceipt`,
    `TestBoundIntelCodegenSelectionRejectsReceiptOrSelectionMixing`,
    `IntelTargetProfile.SupportsIntelCodegenOptions`,
    `CodegenSelection.SupportsIntelHost`,
    `TestCodegenCacheVariantSeparatesTargetFeatureObjects`,
    `TestTargetFeatureModelUsesPortableBaselineAndRejectsUnsafeDrift`,
    `TestCodegenOptionsTargetFeatureGuardIsEvidenceOnly`,
    `TestNativeCodegenOptionsUsePortableTargetFeatureBaseline`,
    `TestCodegenObjectLinuxX64IntelAVX2CopyMatchesPortablePathWithTail`,
    `TestCodegenObjectLinuxX64IntelAVX2MemsetMatchesPortablePathWithTail`,
    `TestCodegenObjectLinuxX64IntelAVX2MapI32MatchesPortablePathWithTail`,
    `TestCodegenObjectLinuxX64IntelAVX2SliceSumMatchesPortablePathWithTail`,
    `TestCodegenObjectMacOSX64UsesValidatedIntelAVX2Policy`,
    `TestCodegenObjectWindowsX64UsesValidatedIntelAVX2Policy`,
    `TestIntelAVX512FEmitterEncodings`,
    `TestCodegenObjectLinuxX64UsesIntelAVX512FCopyPathOnlyWithValidatedPolicy`,
    `TestCodegenObjectLinuxX64IntelAVX512FCopyMatchesPortablePathWithTail`,
    `TestCodegenObjectLinuxX64UsesIntelAVX512FMemsetZeroPathOnlyWithValidatedPolicy`,
    `TestCodegenObjectLinuxX64IntelAVX512FMemsetMatchesPortablePathWithTail`,
    `TestCodegenObjectLinuxX64UsesIntelAVX512FMapI32PathOnlyWithValidatedPolicy`,
    `TestCodegenObjectLinuxX64IntelAVX512FMapI32MatchesPortablePathWithTail`,
    `TestCodegenObjectLinuxX64UsesIntelAVX512FSliceSumPathOnlyWithValidatedPolicy`,
    `TestCodegenObjectLinuxX64IntelAVX512FSliceSumMatchesPortablePathWithTail`,
    `Emitter.EmittedISARequirement`,
    `Emitter.ValidateEmittedISARequirement`,
    `TestEmitterISARequirementLedgerIsMonotonic`,
    `TestEmitterISARequirementRequiresSealedIntelAuthority`,
    `TestBuildObjectRejectsEmittedISARequirementAboveOptions`,
    `TestCodegenObjectMacOSX64UsesValidatedIntelAVX512FPolicy`,
    `TestCodegenObjectWindowsX64UsesValidatedIntelAVX512FPolicy`
  - **Boundary:** Internal target-feature evidence resolves a portable baseline fallback, records
    `sse2` for 64-bit x64/x32 register targets, rejects unknown features and explicit feature sets
    below baseline, and exposes guarded feature queries. Intel-only CPUID detection can select an
    explicit internal tier. A sealed proof binds CPUID provenance to its exact feature set, and
    a second sealed full-profile proof binds Intel identity, AVX hardware and OS-state evidence,
    resolved tier, and that feature proof. Policy and artifact-host guards reject copied profiles
    with mutated fields. Validated profile copies, codegen policies, captured receipts, and
    artifact handoffs deep-copy feature slices. Later caller mutation cannot change their stored
    profile. Explicit feature evidence cannot enable Intel AVX2 or AVX-512F
    codegen. The `intel_avx2` tier widens the
    proof-backed `copy []u8`,
    `memset_zero []u8`, `map_add_const []i32`, and `slice_sum []i32` paths. The internal
    module planning, codegen, cache load, and cache store share one sealed selection identity. The
    module plan stores the canonical target triple and exact cache variant; compilation rejects
    drift in either value before codegen.
    TOBJ v9 embeds the identity and emitted ISA requirement. A shared Intel target-binding guard
    accepts only a canonical Intel tier on a target with 64-bit x64 registers. Cache load rejects
    a cross-target Intel binding, a misplaced object, or a requirement above its variant. The TOBJ
    reader requires exact EOF after relocations; an appended payload invalidates the attested
    envelope and the cache removes it as corrupt. Module
    plan extraction requires every produced object to match the plan target and variant and rejects
    a non-canonical or cross-target Intel binding or an emitted ISA requirement above it. The shared
    x64 linker rejects
    different non-empty identities in one object set, rejects a cross-target Intel binding, and
    rechecks each durable requirement. The native build target carries one
    sealed selection through module, compiler-owned runtime, glue, entry, and embedded
    memory-provider generation. Derived build options refresh through that sealed selection without
    losing Intel identity. The compiler attests its generated objects but does not falsely attest
    external link inputs. An empty identity remains an opaque legacy or externally supplied
    runtime-object boundary and does not count as compatibility proof. An internal full executable
    entry accepts the sealed selection, reports its exact variant and final artifact ISA
    requirement in `BuildStats`, and proves that
    Intel and portable full builds do not alias cache entries. Before local execution, an explicit
    artifact-host guard binds that attestation to the same selection and a fresh validated Intel
    profile. It rejects variant mismatch, an under-tier host, and mutated profile evidence. It does
    not probe or dispatch automatically. The strict canonical
    `tetra.native_artifact_codegen.v2` manifest persists the target, variant, final artifact ISA
    requirement, compiler version, and executable SHA-256. Strict parsing and validation reject
    schema drift, duplicate or unknown fields, non-canonical JSON, artifact tampering, and compiler
    version drift. The manifest itself rejects malformed Intel variant claims and binds canonical
    Intel variants to targets with 64-bit x64 registers before host validation. A sealed file
    handoff accepts only regular non-symlink inputs within a 256 MiB
    artifact bound and 4 KiB sidecar bound. It reads only the derived sibling manifest and returns
    copies of the exact digest-covered bytes and Intel host evidence. Its path is diagnostic, not
    an execution authorization. Internal explicit builds write the sidecar atomically and report its
    path in `BuildStats`. Public
    portable builds do not write this sidecar. Linux, macOS, and Windows object backends use the
    same guarded x64 core. The snapshot parser has a 4 KiB bound, requires canonical JSON, and
    rejects inconsistent leaf, XCR0, XSAVE, AVX, AVX2, and AVX-512F evidence. OSXSAVE evidence
    requires the mandatory x87 XCR0 state bit. AVX-512F requires complete
    x87/XMM/YMM/opmask/ZMM-hi256/hi16-ZMM state plus the SSE4.1 and AVX2 tier chain. It has a sealed
    capability and cache tier. Its guarded query rejects portable and explicit features.
    Bounded `copy []u8`, `memset_zero []u8`, `map_add_const []i32`, and
    `slice_sum []i32` lowerings use AVX-512F-only `VMOVDQU32`, `VPXORD`,
    `VPBROADCASTD`, and `VPADDD` body instructions in 64-byte or 16-lane
    chunks. Slice sum uses `VEXTRACTI64X4` and then the required AVX2 and SSE2
    tier chain for exact reduction. They preserve scalar tails and emit
    `VZEROUPPER` at vector transitions. No other AVX-512 lowering or performance
    claim exists. Typed AVX2 and AVX-512F emitter methods monotonically record
    the highest emitted ISA requirement. Object finalization rejects a ledger
    above its sealed codegen authority. AVX-512F authority covers its inherited
    AVX2 reduction, but portable, explicit, and AVX2-only authority cannot cover
    AVX-512F emission. Direct raw byte emission remains an internal untracked
    boundary; the ledger is not a disassembler.
    An explicit current-host
    capture receipt binds one raw snapshot to its resolved profile, revalidates its stored exact
    raw-snapshot SHA-256, and returns copied profile, snapshot, and canonical durable bytes.
    Evidence-returning current-host manifest and file-loader
    forms return that exact receipt after validation without executing or dispatching the artifact.
    Receipt-aware selection, artifact-variant, manifest, and file-loader guards keep the
    compatibility decision attached to the raw snapshot. The current-host selection helper
    requires an explicit tier. It does not select the host maximum or dispatch automatically.
    An opaque bound selection proof covers the target, cache discriminator, and canonical
    snapshot SHA-256. It rejects replacement with a different selection or valid host receipt.
    The bound full-build entry reloads its output through that exact pair before success.
    `BuildStats` correlates the artifact ISA requirement, host-receipt SHA-256, canonical
    compatibility-receipt SHA-256, and validated manifest artifact digest; portable builds leave
    the Intel-only receipt fields empty.
    A strict resolver derives the required tier only from one of the four canonical persisted
    Intel variants. A concrete manifest requirement admits the corresponding validated Intel host;
    `opaque` falls back to the variant tier. The resulting self-describing handoff binds the host
    receipt without reconstructing codegen authority and rejects portable, explicit,
    non-canonical, tampered, or under-tier inputs. It requires a 64-bit x64 register target and
    rejects cross-target Intel variant claims. It does not inspect
    the host maximum or dispatch code.
    The reverse mapping derives wire identities through the same sealed tier-to-feature codegen
    path. The resolver and compatibility receipts share the same target guard.
    Current-host forms capture one fresh receipt and return it inside that handoff without
    execution.
    The canonical `tetra.intel_artifact_compatibility.v2` audit receipt binds the target, Intel
    variant, artifact ISA requirement, compiler, artifact digest, artifact-manifest digest, and
    host-snapshot digest. Its
    path writer rechecks exact files before atomic replacement. The receipt stores no raw CPUID
    data and does not authorize execution. Bound builds report its path; portable builds do not
    write one.
    A sealed three-file handoff validates the exact artifact, codegen manifest, receipt, and host
    evidence as one value. Captured-host and single-capture current-host loaders reject drift.
    Later path changes cannot alter returned bytes, and the bound full build reloads the persisted
    handoff before success.
    Canonical durable snapshot bytes can rehydrate the sealed host receipt without a host probe.
    In-memory and regular non-symlink snapshot-file compatibility forms reject format,
    fingerprint, and file-indirection drift.
    Raw snapshot persistence is explicit and never automatic. The writer uses atomic replacement,
    mode `0600`, symlink-parent/output rejection, and read-back fingerprint verification. The
    shared reader enforces the same 4 KiB regular-file boundary.
    The public
    build entry remains portable. No AMD path, optimizer target-specific rewrite, or public
    target-cpu flag is implemented.

- **Target:** LTO/incremental module summary
  - **Status:** `implemented_narrow`
  - **Evidence:** `IncrementalModuleSummary`,
    `TestIncrementalModuleSummaryV1RecordsDependencyHashContractAndRejectsConsumers`,
    `TestPGOLTOTargetCPUCoverageAuditsP17PlanList`
  - **Boundary:** `tetra.incremental.module_summary.v1` records module source hash, dependency hash,
    public API hash, external callee/type dependency inputs, cross-module validation rows, and
    explicit `codegen_consumer=false` plus `linker_consumer=false`. No LTO optimizer, cross-module
    inlining, linker consumer, codegen consumer, cache mode, or incremental speedup claim is
    implemented.

- **Target:** safe semantics for flags
  - **Status:** `implemented_narrow`
  - **Evidence:** `compiler/compiler_facade.go::BuildOptions`,
    `TestBuildOptionsExposeNoBackendSemanticMode`, `PGOLTOTargetCPUCoverage`,
    `ValidatePGOLTOTargetCPUSafeSemanticsClosure`,
    `TestPGOLTOTargetCPUSafeSemanticsClosureRejectsFakeClaims`
  - **Boundary:** No public `BuildOptions` field enables PGO, profile, LTO, or target-cpu behavior;
    profile parsing is evidence-only, all registered optimizer passes declare
    `profile_input_policy=unused`, no optimizer pass consumes profile counts, Intel target behavior
    remains behind validated internal policy, LTO/incremental summaries are non-consumer evidence,
    and the
    closure validator rejects fake semantic-changing coverage rows, incomplete rows, fake
    profile-format optimizer input, fake target-cpu/LTO optimizer input, and missing safe-program
    truth facts.

## Profile Format

The v1 profile collection is a JSON object with:

- `schema_version`: exactly `tetra.optimizer.profile.v1`.
- `program_hash`: required `sha256:` program identity.
- `target_triple`: required target triple string.
- `functions`: non-empty function rows with stable `id`, `name`, `entry_count`, and optional named
  counters.

`MarshalProfileCollection` validates before encoding and sorts functions by `id` then `name`;
counters sort by `kind` then `name`. `ParseProfileCollection` uses strict JSON decoding, rejects
unknown schema drift, rejects duplicate function IDs/names and duplicate per-function counters, and
lets JSON numeric decoding reject negative unsigned counts.

## Optimizer Input

`Options.ProfileInput` is internal to `compiler/internal/opt`. `RunWithOptions` validates the
profile with the same v1 schema, records a stable profile digest, and attaches the evidence to each
pass report. Passes must declare `profile_input_policy`; the registered optimizer passes currently
use `unused`. `validation.OptimizationValidationMetadata` records the policy and digest so the
report is machine-checkable.

This is an input/reporting foundation only. A pass that asks for `guided_rewrite` is rejected
because profile-guided decisions need a dedicated validation hook and negative tests before
promotion.

## Target Feature Model

`compiler/internal/backend/x64.CodegenOptions` now has an internal `TargetFeatures` field and
evidence helpers. The zero value resolves to a portable baseline. For 64-bit register x64/x32
targets, that baseline includes `sse2`; for 32-bit register targets it records no SIMD feature.
Explicit feature sets are canonicalized, reject unknown feature names, and must include the portable
baseline.

`ResolveIntelTargetProfile` captures and validates `GenuineIntel` identity, family, model, stepping,
SSE2, SSE4.1, AVX2, and the operating-system XMM/YMM state. `IntelCodegenPolicy` selects one
explicit
tier and can cap output below the host maximum. The `intel_avx2` tier widens the proof-backed
`copy []u8`, `memset_zero []u8`, `map_add_const []i32`, and `slice_sum []i32` machine paths. It
emits `vzeroupper` before each scalar tail. An unexported proof binds validated CPUID provenance to
the exact canonical feature set and rejects mutation. A second unexported proof binds the complete
derived profile: Intel vendor, decoded signature, maximum CPUID leaf, AVX hardware and OS-state
evidence, resolved tier, and the sealed feature proof. Tier, policy, and artifact-host consumers
reject copied profiles after any bound field changes. Explicit feature evidence cannot enable the
Intel AVX2 paths. `IntelTargetProfile.ValidatedCopy` rechecks the full proof and deep-copies the
feature slice. Codegen policies, captured receipts, and artifact handoffs use this boundary instead
of retaining caller-owned slices. Serialization drops both proofs, so a durable consumer must
persist the strict
`tetra.intel_cpuid_snapshot.v1` document and resolve it again. Its parser rejects schema drift,
duplicate or unknown fields, trailing data, non-canonical JSON, documents above 4 KiB, and invalid
evidence. Resolution rejects unavailable leaf 7 evidence, XCR0 without OSXSAVE, OSXSAVE or AVX
without XSAVE, OSXSAVE without mandatory x87 XCR0 state, AVX2 without AVX, and invalid XMM/YMM
dependencies.
`CapturedIntelHostEvidence` seals one current-host snapshot with the exact profile resolved from
that capture. It revalidates a stored SHA-256 over every raw snapshot field, rejects ignored
CPUID-bit drift plus profile drift, and returns independent copies.
`CaptureHostIntelCPUIDSnapshot` makes the validated raw input available for canonical durable
storage. Current-host artifact validation is receipt-based.
Evidence-returning manifest and file-loader forms return the receipt with the successful result.
`IntelCodegenSelectionForCapturedHost` and the receipt-aware compatibility guards consume the
sealed receipt directly. `IntelCodegenSelectionForCurrentHost` captures once and requires an
explicit tier. It does not select the maximum tier automatically.
Both constructors return an opaque `BoundIntelCodegenSelection`. Its unexported proof covers the
target, cache discriminator, and canonical host-snapshot SHA-256. Validated accessors return an
independent selection and the sealed receipt. Bound artifact guards reject either member when it
does not match that proof.
The persisted-variant resolver recognizes only canonical baseline, SSE4.1,
AVX2, and AVX-512F Intel variants. AVX-512F requires complete OS vector state
and the AVX2 tier chain. Its query accepts only sealed Intel CPUID provenance.
Only the four bounded copy, memset, map, and sum lowerings consume it. The
resolver derives an exact requirement or conservative variant fallback rather
than selecting the host
maximum. The reverse
mapping derives each wire identity through the sealed tier-to-feature codegen path instead of
duplicating strings. The
self-describing artifact handoff binds that requirement to a captured receipt without exposing
codegen authority, then returns copied exact bytes. It requires a 64-bit x64 register target.
Cross-target Intel variant claims, portable or explicit variants, tampering, and under-tier
receipts fail closed without dispatch. Manifest construction and parsing reject malformed or
cross-target Intel variant claims before a receipt or host guard exists.
Current-host memory and file forms capture one fresh receipt and return it through that same
self-describing handoff. They do not execute the bytes.
`tetra.intel_artifact_compatibility.v2` records a deterministic successful compatibility
decision. It binds the target, Intel variant, artifact ISA requirement, compiler version,
artifact SHA-256, canonical
artifact-manifest SHA-256, and host-snapshot SHA-256 without storing raw CPUID data. Its bounded
strict parser rejects format drift. Its writer rechecks the exact regular artifact and sibling
manifest before atomic replacement. The receipt remains audit evidence, not execution authority.
The resolver and receipt parser require a 64-bit x64 register target, so an Intel variant cannot
be paired with x86 or an unrelated target.
`ValidatedIntelArtifactCompatibility` binds the exact artifact bytes, manifest, host evidence, and
receipt into one sealed handoff. It returns copied canonical receipt bytes and their stable
SHA-256. Captured-host and single-capture current-host loaders validate all three regular exact
sibling files without execution. The bound full-build entry reloads this persisted handoff before
reporting its stats, including the canonical compatibility-receipt SHA-256. Public portable builds
leave that field empty. Its diagnostic paths can change later without changing the returned bytes
or digest. The final stats guard requires the reported variant, artifact ISA requirement,
compiler, sidecar paths, artifact digest, host digest, and receipt digest to match the same sealed
handoff. It rejects empty portable
stats and drift in each identity field.
`ParseIntelHostEvidenceSnapshot` rehydrates the sealed receipt from strict canonical snapshot
bytes. Compatibility validators accept those bytes directly or through a bounded regular
non-symlink file. They reject non-canonical evidence and a different valid snapshot fingerprint
without probing current hardware.
Raw CPUID snapshot persistence remains explicit. Its private-mode atomic writer rejects symlink
parents and final paths and verifies the rehydrated fingerprint after writing. The shared bounded
regular-file reader feeds durable compatibility validation; builds do not call the writer.
`TargetFeatureCacheDiscriminator`
binds the validated feature source and canonical feature set to a stable value.
`cache.CodegenCacheVariant` validates that value, and variant-aware object-cache APIs hash it into
separate paths. The shared `codegenvariant.ValidateIntelTargetBinding` boundary rejects malformed
or cross-target Intel variants during manifest validation, cache load/store, module-plan extraction,
and linking.
`buildnative.IntelCodegenSelectionForProfile` returns a sealed selection. It copies feature input
on access and validates that its private target, options, and typed variant have the same identity.
The selection-aware module pipeline uses that variant for cache load and store, separates Intel and
portable objects, and rejects a mismatched plan before codegen. The public entry still constructs
the portable selection; Intel selection remains an explicit internal path.
The bound Intel full-build entry carries its sealed selection/receipt pair through the same
pipeline. It reloads the output through the bound manifest and file guard before returning.
`BuildStats` records the host-snapshot SHA-256, compatibility-receipt SHA-256, and digest from that
validated manifest. Public portable builds record none of these values.
TOBJ v9 stores the selection discriminator and emitted ISA requirement with
the object. Its reader requires exact EOF after the relocation table.
Variant-aware cache load removes an object with an appended payload, a valid
object copied into a different variant path, or an object carrying a
requirement above that variant.
Compiler-owned attestation and the x64 linker enforce the same ceiling. A
higher variant can cover a lower requirement. Empty pre-v9 and external
requirements stay opaque and do not supply proof. The compiler cache ABI
records this boundary. One canonical parser maps exact emitted-ISA wire values
to typed requirements and minimum Intel tiers. Profile and artifact guards
share one tier order. A drift test keeps the TOBJ names equal to the typed x64
contract. A production-source audit rejects a direct VEX or EVEX prefix literal
outside the private `emitISA` helper or with the wrong Intel emitter file or
tier. The helper updates the ledger and emits instruction bytes in one call.
`CodegenSelection.SupportsIntelHost` can reject local execution when a fresh host profile is below
the selected tier. This slice does not invoke automatic host dispatch.
The sealed artifact-file loader accepts only regular files without symbolic-link path components.
It enforces a 256 MiB artifact bound and 4 KiB sidecar bound, reads only the exact
`.tcodegen.json` sibling, rejects compiler version or digest drift, and returns copied artifact
bytes plus copied host evidence. Its returned path is diagnostic; validation does not authorize
later execution through that mutable path.
Final native aggregation includes module, linked, runtime, glue, entry, and memory-provider
objects. It also includes a sealed native-link requirement. The entry-stub part comes from the
typed emitter ledger. An explicit executable-format boundary covers loader, PLT, import,
relocation, and header code added outside TOBJ. A registry test requires every executable backend
to provide this contract. The linker requirement must fit the sealed codegen variant before
linking. Aggregation reports the exact maximum durable ISA requirement only when
every input attests. One empty object produces `opaque` instead of a
manufactured ceiling, even when the linker requirement is exact. The v2 manifest rejects a
concrete requirement above its codegen variant.
Host compatibility uses that exact value when present. A lower complete requirement can admit a
lower validated Intel host without changing the build variant identity. `opaque` falls back to the
variant tier.
There is no AMD path, public target-cpu flag, optimizer target-specific rewrite, throughput claim,
or safe-semantics change.

## Incremental Module Summary

`compiler/internal/cache.IncrementalModuleSummary` records `tetra.incremental.module_summary.v1`
JSON evidence for a module's source hash, dependency hash, public API hash, external callee/type
dependency names, and validation rows. The dependency hash contract uses the same
`DepSigHashFromDepsWithInterfaceHashes` path that already protects object-cache keys from
cross-module signature and interface-hash drift.

This summary is not an optimizer input. Validation rejects missing hashes, missing validation rows,
and any `codegen_consumer` or `linker_consumer` value set to `true`.

## Safe-Semantics Closure

`compiler/internal/opt.PGOLTOTargetCPUSafeSemanticsClosure()` records the final P17.4 safe-semantics
evidence. It accepts the P17.4 coverage matrix only when all rows are `implemented_narrow`, all rows
report `changes_safe_semantics=false`, no row has missing facts, and each row preserves its
evidence-only or guarded boundary.

`ValidatePGOLTOTargetCPUSafeSemanticsClosure()` rejects fake completion and fake semantic-changing
claims. The negative guard covers semantic-changing coverage rows, incomplete rows, missing required
facts, fake profile-format optimizer input, fake LTO optimizer input, missing safe-program truth
facts, profile-guided rewrite policy, target-specific optimization evidence, and LTO codegen/linker
consumers.

## Non-Claims

- No profile-guided optimizer rewrite is implemented.
- No AMD detector, automatic host-tier selection, or public target-cpu flag is implemented.
- Intel-specific codegen is limited to the four documented proof-backed AVX2 machine paths.
- The public build entry still selects the portable baseline. The explicit internal module pipeline
  can consume a sealed Intel selection and keeps its cache entries separate.
- TOBJ v7 remains readable as an object format, but it lacks variant attestation and cannot satisfy
  the current variant-aware module cache.
- No LTO optimizer, cross-module inlining, linker/codegen consumer, cache speedup, or incremental
  performance claim is made.
- No throughput, C/Rust parity, or performance claim is made.
- No PGO, LTO, target-cpu, or profile flag changes safe-program semantics.
