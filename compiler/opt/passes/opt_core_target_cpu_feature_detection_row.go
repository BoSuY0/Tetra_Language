package opt

import (
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/driver/cache"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func targetCPUFeatureDetectionRow() PGOLTOTargetCPUCoverageRow {
	baselineOpt := x64.CodegenOptions{RegisterWidthBits: 64}
	evidence, err := baselineOpt.TargetFeatureEvidence()
	if err != nil {
		return targetCPUFeatureDetectionFailureRow(err)
	}
	if evidence.Source != string(x64.TargetFeatureSourcePortableBaseline) ||
		!evidence.PortableBaselineFallback ||
		evidence.ChangesSafeSemantics ||
		evidence.EnablesTargetSpecificOptimization ||
		!hasFeatureName(evidence.Features, string(x64.TargetFeatureSSE2)) {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf(
				"target-cpu evidence: incomplete portable baseline evidence: %#v",
				evidence,
			),
		)
	}
	if allowed, err := baselineOpt.AllowsTargetFeature(x64.TargetFeatureAVX2); err != nil ||
		allowed {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf(
				"target-cpu evidence: default avx2 allowed=%v err=%v",
				allowed,
				err,
			),
		)
	}
	explicitAVX2 := x64.CodegenOptions{
		RegisterWidthBits: 64,
		TargetFeatures: x64.TargetFeatures{
			Source: x64.TargetFeatureSourceExplicit,
			Features: []x64.TargetFeature{
				x64.TargetFeatureSSE2,
				x64.TargetFeatureSSE41,
				x64.TargetFeatureAVX2,
			},
		},
	}
	if allowed, err := explicitAVX2.AllowsIntelAVX2Codegen(); err != nil || allowed {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf(
				"target-cpu evidence: explicit features enabled Intel AVX2 codegen=%v err=%v",
				allowed,
				err,
			),
		)
	}
	intelSnapshot := x64.IntelCPUIDSnapshot{
		VendorID:     x64.IntelCPUIDVendorID,
		MaxBasicLeaf: 7,
		Leaf1EAX:     0x000906ea,
		Leaf1ECX:     1<<19 | 1<<26 | 1<<27 | 1<<28,
		Leaf1EDX:     1 << 26,
		Leaf7EBX:     1 << 5,
		XCR0:         1<<0 | 1<<1 | 1<<2,
	}
	intelProfile, err := x64.ResolveIntelTargetProfile(intelSnapshot)
	if err != nil {
		return targetCPUFeatureDetectionFailureRow(err)
	}
	snapshotRaw, err := x64.MarshalIntelCPUIDSnapshot(intelSnapshot)
	if err != nil {
		return targetCPUFeatureDetectionFailureRow(err)
	}
	if _, err := x64.ParseIntelCPUIDSnapshot(
		append([]byte{' '}, snapshotRaw...),
	); err == nil {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf("target-cpu evidence: non-canonical Intel snapshot was accepted"),
		)
	}
	inconsistentSnapshot := intelSnapshot
	inconsistentSnapshot.MaxBasicLeaf = 1
	if _, err := x64.ResolveIntelTargetProfile(inconsistentSnapshot); err == nil {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf("target-cpu evidence: inconsistent Intel CPUID leaves were accepted"),
		)
	}
	missingX87Snapshot := intelSnapshot
	missingX87Snapshot.XCR0 &^= 1 << 0
	if _, err := x64.ResolveIntelTargetProfile(missingX87Snapshot); err == nil {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf(
				"target-cpu evidence: OSXSAVE snapshot without mandatory x87 XCR0 state was accepted",
			),
		)
	}
	mutatedProfile := intelProfile
	mutatedProfile.Model++
	if supported, err := mutatedProfile.SupportsISATier(
		x64.IntelISATierAVX2,
	); err == nil || supported {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf(
				"target-cpu evidence: mutated full Intel profile supported=%v err=%v",
				supported,
				err,
			),
		)
	}
	discriminator, err := baselineOpt.TargetFeatureCacheDiscriminator()
	if err != nil {
		return targetCPUFeatureDetectionFailureRow(err)
	}
	variant, err := cache.NewCodegenCacheVariant(discriminator)
	if err != nil || variant.Discriminator() != discriminator {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf(
				"target-cpu evidence: cache variant=%q err=%v",
				variant.Discriminator(),
				err,
			),
		)
	}
	_, err = (x64.CodegenOptions{
		RegisterWidthBits: 64,
		TargetFeatures: x64.TargetFeatures{
			Source:   x64.TargetFeatureSourceExplicit,
			Features: []x64.TargetFeature{x64.TargetFeatureAVX2},
		},
	}).EffectiveTargetFeatures()
	if err == nil {
		return targetCPUFeatureDetectionFailureRow(
			fmt.Errorf(
				"target-cpu evidence: explicit target feature set below portable baseline accepted",
			),
		)
	}
	return PGOLTOTargetCPUCoverageRow{
		ID:                   PGOLTOTargetCPUTargetCPUFeatureDetection,
		Name:                 "target-cpu feature detection",
		Status:               PGOLTOTargetCPUImplementedNarrow,
		OptimizerInput:       false,
		ChangesSafeSemantics: false,
		RequiredFacts: []string{
			"target_feature_model",
			"portable_baseline_fallback",
			"guarded_codegen_contract",
			"target_feature_cache_discriminator",
			"typed_codegen_cache_variant",
			"sealed_codegen_selection",
			"target_bound_codegen_selection",
			"module_cache_consumes_codegen_variant",
			"module_plan_binds_canonical_target_triple",
			"compile_rejects_module_plan_target_drift",
			"intel_portable_cache_separation_pipeline",
			"tobj_v9_codegen_variant_and_emitted_isa_attestation",
			"tobj_strict_eof_after_relocations",
			"cache_removes_intel_object_with_trailing_payload",
			"cache_rejects_misplaced_variant_object",
			"module_plan_requires_exact_codegen_variant",
			"x64_link_rejects_mixed_attested_codegen_variants",
			"legacy_unattested_link_objects_remain_opaque",
			"native_build_target_owns_codegen_selection",
			"sealed_selection_refresh_preserves_intel_identity",
			"compiler_owned_runtime_objects_attested",
			"opaque_linked_objects_not_falsely_attested",
			"internal_full_executable_selection_entry",
			"bound_intel_full_executable_selection_entry",
			"build_stats_codegen_variant_attestation",
			"build_stats_intel_host_receipt_attestation",
			"build_stats_native_artifact_digest_attestation",
			"bound_full_build_postvalidates_artifact",
			"public_portable_build_omits_intel_host_receipt",
			"full_intel_portable_cache_separation",
			"intel_cpuid_host_profile",
			"sealed_intel_cpuid_feature_proof",
			"sealed_intel_full_profile_proof",
			"full_profile_proof_binds_identity_and_avx_evidence",
			"validated_intel_profile_deep_copy",
			"intel_codegen_policy_no_profile_alias",
			"serialized_profile_requires_snapshot_revalidation",
			"canonical_intel_cpuid_snapshot_format",
			"bounded_canonical_intel_cpuid_snapshot_parser",
			"intel_cpuid_snapshot_consistency_guard",
			"snapshot_rejects_leaf_xcr0_avx_contradictions",
			"intel_xcr0_x87_state_guard",
			"snapshot_rejects_osxsave_without_x87_state",
			"captured_intel_host_evidence_receipt",
			"single_capture_snapshot_profile_binding",
			"captured_host_receipt_exact_snapshot_fingerprint_seal",
			"captured_host_receipt_rejects_ignored_cpuid_bit_drift",
			"exported_durable_host_snapshot_capture",
			"captured_host_receipt_sha256_identity",
			"captured_host_codegen_selection",
			"current_host_codegen_selection_explicit_tier_only",
			"bound_intel_codegen_selection_proof",
			"bound_selection_rejects_receipt_or_selection_mixing",
			"strict_persisted_intel_variant_tier_resolver",
			"persisted_variant_resolver_no_host_max_dispatch",
			"self_describing_intel_artifact_handoff",
			"self_describing_handoff_rejects_portable_tamper_under_tier",
			"current_host_self_describing_artifact_resolution",
			"single_capture_current_host_resolved_handoff",
			"canonical_intel_artifact_compatibility_receipt_v2",
			"compatibility_receipt_binds_artifact_manifest_host",
			"compatibility_receipt_binds_artifact_isa_requirement",
			"compatibility_receipt_preserves_lower_exact_requirement",
			"compatibility_receipt_strict_4kib_parser",
			"compatibility_receipt_exact_file_atomic_write",
			"compatibility_receipt_no_raw_cpuid",
			"compatibility_receipt_not_execution_authority",
			"bound_build_writes_compatibility_receipt",
			"public_portable_build_writes_no_compatibility_receipt",
			"sealed_three_file_intel_compatibility_handoff",
			"exact_artifact_manifest_receipt_siblings",
			"current_host_compatibility_handoff_single_capture",
			"compatibility_handoff_path_mutation_no_byte_alias",
			"compatibility_handoff_returns_copied_receipt_bytes",
			"compatibility_receipt_canonical_sha256",
			"sealed_compatibility_digest_survives_path_mutation",
			"compatibility_handoff_rejects_receipt_drift",
			"bound_full_build_postvalidates_persisted_receipt",
			"build_stats_reports_compatibility_receipt_sha256",
			"public_portable_build_reports_no_compatibility_receipt_sha256",
			"compatibility_handoff_validates_build_stats_identity",
			"build_stats_guard_rejects_identity_field_drift",
			"build_stats_guard_rejects_portable_empty_stats",
			"bound_full_build_final_stats_guard",
			"canonical_snapshot_rehydrates_sealed_host_evidence",
			"durable_snapshot_compatibility_no_host_probe",
			"durable_snapshot_file_regular_bounded_non_symlink",
			"durable_snapshot_fingerprint_drift_rejected",
			"explicit_private_intel_snapshot_file_writer",
			"build_never_persists_raw_cpuid_implicitly",
			"snapshot_writer_mode_0600_atomic_readback",
			"snapshot_writer_rejects_symlink_parent_final",
			"shared_snapshot_file_reader",
			"canonical_intel_tier_variant_roundtrip",
			"persisted_variant_mapping_uses_codegen_feature_path",
			"compatibility_receipt_requires_x64_register_target",
			"compatibility_receipt_rejects_cross_target_variant",
			"intel_avx512f_cpuid_capability_tier",
			"intel_avx512f_full_xcr0_state_guard",
			"intel_avx512f_requires_avx2_tier_chain",
			"intel_avx512f_variant_roundtrip",
			"intel_avx512f_under_tier_artifact_rejected",
			"intel_avx512f_profile_proof_fields",
			"intel_avx512f_not_portable_baseline",
			"explicit_features_cannot_enable_intel_avx512f",
			"guarded_avx512f_query_consumed_by_four_bounded_paths",
			"intel_avx512f_copy_codegen",
			"intel_avx512f_memset_codegen",
			"intel_avx512f_map_codegen",
			"intel_avx512f_slice_sum_codegen",
			"intel_avx512f_bodies_use_foundation_only_integer_instructions",
			"intel_avx512f_slice_sum_exact_tier_chain_reduction",
			"intel_avx512f_64byte_or_16lane_chunks_with_scalar_tails",
			"intel_avx512f_vzeroupper_transitions",
			"intel_avx512f_explicit_features_rejected",
			"intel_avx512f_platform_abi_parity",
			"intel_avx512f_runtime_equivalence_host_guarded",
			"typed_emitter_isa_requirement_ledger",
			"emitted_isa_requirement_monotonic",
			"canonical_emitted_isa_requirement_parser",
			"emitted_isa_requirement_minimum_intel_tier_mapping",
			"tobj_emitted_isa_wire_matches_typed_contract",
			"shared_intel_tier_order_for_profile_and_artifact_guards",
			"direct_vex_evex_prefix_requires_typed_isa_ledger",
			"atomic_typed_isa_emit_updates_ledger_and_bytes",
			"emitted_isa_requirement_final_object_guard",
			"emitted_isa_requirement_explicit_features_rejected",
			"emitted_isa_requirement_higher_tier_covers_lower",
			"raw_emit_remains_internal_untracked_boundary",
			"tobj_v9_persists_emitted_isa_requirement",
			"tobj_v8_reads_emitted_isa_requirement_absent",
			"compiler_attestation_rejects_emitted_isa_above_selection",
			"cache_rejects_emitted_isa_above_variant",
			"module_plan_rejects_emitted_isa_above_variant",
			"linker_rejects_emitted_isa_above_variant",
			"higher_variant_covers_lower_emitted_isa",
			"empty_emitted_isa_requirement_remains_opaque",
			"native_artifact_object_requirement_aggregate",
			"sealed_native_link_isa_requirement_contract",
			"native_entry_stub_requirement_uses_typed_emitter_ledger",
			"native_executable_format_isa_boundary",
			"every_executable_backend_has_native_link_isa_contract",
			"final_artifact_requirement_includes_linker_injected_code",
			"native_link_requirement_rejected_above_selected_variant",
			"opaque_object_dominates_native_link_requirement",
			"opaque_object_forces_opaque_artifact_requirement",
			"build_stats_native_artifact_isa_requirement",
			"intel_host_compatibility_guard",
			"receipt_aware_intel_host_compatibility_guard",
			"artifact_variant_bound_host_compatibility_guard",
			"artifact_host_guard_rejects_variant_and_tier_drift",
			"artifact_host_guard_rejects_mutated_host_profile",
			"canonical_native_artifact_manifest_v2",
			"artifact_manifest_binds_target_variant_isa_compiler_digest",
			"artifact_manifest_strict_intel_variant_claim_parser",
			"artifact_manifest_rejects_cross_target_intel_variant",
			"shared_intel_variant_target_binding_guard",
			"intel_target_binding_requires_canonical_target",
			"cache_rejects_cross_target_intel_variant",
			"module_plan_rejects_cross_target_intel_variant",
			"linker_rejects_cross_target_intel_variant",
			"artifact_manifest_rejects_isa_above_variant",
			"exact_artifact_isa_drives_host_compatibility",
			"opaque_artifact_isa_falls_back_to_variant_tier",
			"lower_exact_requirement_accepts_lower_intel_host",
			"resolved_artifact_exposes_no_codegen_authority",
			"self_describing_artifact_rejects_cross_target_intel_variant",
			"artifact_manifest_rejects_schema_and_tamper_drift",
			"artifact_manifest_rejects_compiler_version_drift",
			"bounded_native_artifact_sidecar_parser",
			"artifact_file_handoff_regular_file_only",
			"artifact_file_handoff_rejects_symlinks",
			"artifact_file_handoff_256mib_bound",
			"explicit_build_writes_atomic_artifact_manifest",
			"build_stats_reports_artifact_manifest_path",
			"public_portable_build_writes_no_artifact_manifest",
			"current_host_manifest_validation_uses_fresh_intel_cpuid",
			"current_host_validation_returns_evidence_without_execution",
			"current_host_artifact_validation_uses_captured_receipt",
			"exact_sibling_manifest_file_handoff",
			"validated_artifact_handoff_returns_copied_bytes",
			"artifact_handoff_no_host_profile_alias",
			"receipt_aware_artifact_manifest_file_guard",
			"bound_artifact_guards_consume_sealed_pair",
			"explicit_features_cannot_enable_intel_avx2",
			"intel_avx2_copy_codegen",
			"intel_avx2_memset_codegen",
			"intel_avx2_map_codegen",
			"intel_avx2_slice_sum_codegen",
			"intel_avx2_macos_object_codegen",
			"intel_avx2_windows_object_codegen",
			"negative_safe_semantics_tests",
		},
		Reason: ("implemented_narrow:internal target feature model records " +
			"portable baseline fallback and guarded codegen contract " +
			"evidence plus a target-bound sealed codegen selection with a stable " +
			"cache " +
			"discriminator in a typed cache variant consumed by the module cache; " +
			"the module plan seals the canonical target triple plus variant, and " +
			"compilation rejects drift in either value before codegen; " +
			"TOBJ v9 embeds that attestation plus the emitted ISA requirement and " +
			"requires exact EOF after relocations, so cache load removes an Intel-" +
			"attested object with an appended payload; it also prevents a valid " +
			"object from reuse under a mismatched ceiling; module " +
			"extraction requires an " +
			"exact match, and the x64 linker rejects mixed attested variants; " +
			"one native build target carries that selection through compiler-owned " +
			"runtime and glue generation, and derived build options refresh without " +
			"losing Intel identity or stamping opaque link inputs; an internal full " +
			"executable entry reports the exact variant and final artifact ISA " +
			"requirement in BuildStats and proves " +
			"Intel/portable cache separation without exposing a public flag; a bound " +
			"Intel full-build entry postvalidates the output through its sealed pair " +
			"and reports host-receipt and artifact SHA-256 values in BuildStats while " +
			"portable builds leave them empty; " +
			"default x64/x32 " +
			"evidence includes sse2 baseline " +
			"only and no target-specific rewrite is enabled; an explicit " +
			"validated Intel-only CPUID policy can select four bounded paths: " +
			"AVX2 copy []u8, memset_zero []u8, map_add_const []i32, and " +
			"slice_sum []i32; macOS and Windows object backends share the " +
			"validated core; a strict canonical v1 snapshot format supports " +
			"snapshot revalidation into a profile and rejects oversized, " +
			"non-canonical, or internally contradictory CPUID evidence; OSXSAVE " +
			"snapshots without mandatory x87 XCR0 state fail closed; sealed " +
			"captured-host receipt binds one raw snapshot to its resolved profile " +
			"and exposes copied canonical durable evidence plus its SHA-256 identity; " +
			"it revalidates its stored exact raw-snapshot SHA-256; " +
			"receipt-aware selection and host guards preserve that evidence while " +
			"requiring an explicit tier; an opaque bound selection proof covers target, " +
			"cache discriminator, and receipt identity and rejects pair mixing; a strict " +
			"artifact resolver uses an exact manifest requirement or conservatively " +
			"falls back to the canonical Intel variant without host-maximum selection " +
			"or dispatch; a self-describing handoff binds the host receipt without " +
			"reconstructing codegen authority, requires a 64-bit x64 register target, " +
			"rejects cross-target Intel variant claims, and rejects portable, " +
			"explicit, tampered, non-canonical, or under-tier inputs; current-host " +
			"forms capture one fresh receipt and return it without execution; sealed " +
			"canonical Intel compatibility receipt binds target, variant, artifact ISA " +
			"requirement, compiler, " +
			"artifact, manifest, and host-snapshot digests without raw CPUID data; its " +
			"strict 4 KiB parser and exact-file atomic writer fail closed, and the " +
			"receipt remains audit evidence rather than execution authority; bound " +
			"builds write it while portable builds do not; sealed " +
			"three-file compatibility handoff binds exact artifact bytes, manifest, " +
			"receipt, and host evidence; it returns copied canonical receipt bytes and " +
			"their stable SHA-256 identity; captured-host and single-capture current-host " +
			"loaders reject drift without execution, later path mutation cannot change " +
			"sealed bytes or digest, and bound builds postvalidate the persisted receipt " +
			"then report its digest while portable builds leave it empty; a final " +
			"stats guard correlates variant, compiler, sidecar paths, artifact digest, " +
			"host digest, and receipt digest with the same sealed handoff; sealed " +
			"canonical durable snapshot bytes rehydrate the sealed host receipt without " +
			"a host probe; bounded regular non-symlink snapshot-file validation rejects " +
			"format, indirection, or fingerprint drift; raw snapshot persistence remains " +
			"explicit and never automatic, with a mode-0600 atomic writer that rejects " +
			"symlink parents or outputs and verifies a shared-reader fingerprint; sealed " +
			"canonical Intel tier/variant round trips use the same sealed codegen feature " +
			"path instead of duplicated wire strings; compatibility receipts require a " +
			"64-bit x64 register target and reject cross-target Intel variant claims; sealed " +
			"Intel AVX-512F capability evidence requires its CPUID bit, the complete x87, " +
			"XMM, YMM, opmask, ZMM-hi256, and hi16-ZMM XCR0 state, plus the existing SSE4.1 " +
			"and AVX2 tier chain; it adds a fourth explicit sealed variant and profile " +
			"proof fields; its guarded query accepts only sealed Intel CPUID provenance, " +
			"not explicit features; bounded copy []u8, memset_zero []u8, " +
			"map_add_const []i32, and slice_sum []i32 lowerings consume it through " +
			"AVX512F-only " +
			"VMOVDQU32, VPXORD, VPBROADCASTD, and VPADDD instructions in 64-byte " +
			"or 16-lane chunks; slice_sum reduces with AVX512F VEXTRACTI64X4 then " +
			"the sealed AVX2 and SSE2 tier chain; all use scalar tails and " +
			"VZEROUPPER transitions, while no " +
			"other lowering or performance claim exists; typed AVX2 and AVX-512F " +
			"emitter methods monotonically record the highest emitted ISA requirement, " +
			"a canonical parser maps each exact wire value to its typed requirement and " +
			"minimum Intel tier, a drift test binds TOBJ names to that typed contract, " +
			"and profile plus artifact guards share one Intel tier order; one atomic " +
			"emitISA helper updates the ledger and emits bytes together, while a source " +
			"audit rejects direct VEX or EVEX prefix emission outside that typed helper " +
			"or with the wrong file or tier; " +
			"finalization rejects a requirement above the sealed codegen " +
			"authority; raw Emit remains an internal untracked byte boundary rather " +
			"than an independent disassembler; TOBJ v9 persists the requirement, and " +
			"compiler attestation, cache load/store, module-plan extraction, and the " +
			"x64 linker reject it above " +
			"the variant while accepting a lower requirement under a higher tier; empty " +
			"pre-v9 or external requirements remain opaque; final native aggregation " +
			"combines every object with a sealed native-link requirement derived from " +
			"the typed entry-stub ledger and an explicit executable-format boundary; " +
			"a registry test requires every executable backend to provide the contract; " +
			"the linker requirement must fit the sealed codegen variant before linking; " +
			"it reports the exact maximum only when every input attests and otherwise " +
			"preserves an explicit opaque result through BuildStats, manifest, and " +
			"compatibility receipt; sealed " +
			"full-profile proof " +
			"binds Intel identity, AVX evidence, tier, and feature proof and " +
			"rejects field mutation; validated profile copies, codegen policy, " +
			"and artifact handoff own independent feature slices; explicit feature evidence " +
			"cannot select them; an explicit artifact-bound host compatibility " +
			"guard binds BuildStats " +
			"attestation to the selection and a fresh Intel host profile before " +
			"local execution; a strict canonical manifest persists target, variant, " +
			"compiler version, and executable SHA-256 for later revalidation; it " +
			"rejects malformed Intel variant claims; one shared guard binds canonical " +
			"Intel variants to 64-bit x64-register targets across manifest, " +
			"cache, module-plan, and linker boundaries; " +
			"validation rejects compiler-version drift; a sealed file handoff " +
			"accepts only regular non-symlink files, bounds the artifact at 256 MiB " +
			"and sidecar at 4 KiB, reads only the derived sibling manifest, and " +
			"returns copies of the " +
			"exact digest-covered bytes and host evidence; " +
			"internal explicit builds write it atomically and report its path while " +
			"the public portable build writes no sidecar; an explicit current-host " +
			"validator uses one captured-host receipt and fresh Intel CPUID evidence " +
			"without execution or dispatch"),
		Evidence: ("compiler/codegen/backend/x64/target_features.go::" +
			"CodegenOptions.TargetFeatureEvidence; compiler/internal/" +
			"backend/x64/target_features.go::CodegenOptions." +
			"TargetFeatureCacheDiscriminator; " +
			"compiler/driver/cache/cache.go::CodegenCacheVariant; " +
			"compiler/driver/cache/codegen_variant_test.go::" +
			"TestCodegenCacheVariantSeparatesTargetFeatureObjects; " +
			"compiler/driver/buildnative/native_backend.go::" +
			"CodegenSelection.Validate; compiler/driver/buildnative/" +
			"native_backend.go::CodegenSelection.ValidateForTarget; " +
			"compiler/driver/compiler_facade.go::" +
			"planNativeModuleBuildWithCodegenSelection; compiler/" +
			"compiler_facade.go::compileNativeModulePlanWithCodegenSelection; " +
			"compiler/driver/intel_codegen_cache_variant_test.go::" +
			"TestPipelineIntelCodegenCacheVariantSeparatesFromPortable; " +
			"compiler/ir/format/tobj/object.go::Object.CodegenCacheVariant; " +
			"compiler/ir/format/tobj/object.go::Object.EmittedISARequirement; " +
			"compiler/ir/format/tobj/object_test.go::" +
			"TestObjectRoundTripPreservesV9MetadataSymbolsDigestsAndRelocs; " +
			"compiler/ir/format/tobj/object_test.go::" +
			"TestObjectV8ReadLeavesEmittedISARequirementAttestationAbsent; " +
			"compiler/ir/format/tobj/object_test.go::" +
			"TestReadObjectRejectsTrailingPayloadAfterRelocationTable; " +
			"compiler/driver/cache/codegen_variant_test.go::" +
			"TestCodegenCacheVariantSeparatesTargetFeatureObjects; " +
			"compiler/driver/cache/codegen_variant_test.go::" +
			"TestCodegenCacheRemovesIntelObjectWithTrailingPayload; " +
			"compiler/driver/cache/codegen_variant_test.go::" +
			"TestCodegenCacheRejectsEmittedISARequirementAboveVariant; " +
			"compiler/codegen/codegenvariant/target_binding.go::" +
			"ValidateIntelTargetBinding; compiler/codegen/codegenvariant/" +
			"target_binding_test.go::TestValidateIntelTargetBindingIsStrictAndX32Aware; " +
			"compiler/driver/cache/codegen_variant_test.go::" +
			"TestCodegenCacheRejectsCrossTargetIntelVariant; " +
			"compiler/driver/buildplan/module_plan.go::" +
			"ObjectsFromModulePlan; compiler/driver/buildplan/" +
			"module_plan_test.go::" +
			"TestObjectsFromModulePlanRejectsMixedCodegenVariant; " +
			"compiler/driver/buildplan/module_plan_test.go::" +
			"TestObjectsFromModulePlanRejectsEmittedISARequirementAboveVariant; " +
			"compiler/driver/buildplan/module_plan_test.go::" +
			"TestObjectsFromModulePlanRejectsCrossTargetIntelVariant; " +
			"compiler/driver/buildplan/module_plan_test.go::" +
			"TestObjectsFromModulePlanRejectsExactTargetDrift; " +
			"compiler/driver/buildplan/module_plan_test.go::" +
			"TestObjectsFromModulePlanRejectsNonCanonicalTarget; " +
			"compiler/driver/buildplan/module_plan_test.go::" +
			"TestObjectsFromModulePlanAllowsLowerEmittedISARequirementUnderHigherVariant; " +
			"compiler/driver/buildnative/native_link.go::" +
			"NativeArtifactISARequirementForObjects; compiler/driver/buildnative/" +
			"native_link_isa_test.go::" +
			"TestNativeArtifactISARequirementForObjectsReturnsExactMaximum; compiler/" +
			"internal/buildnative/native_link_isa_test.go::" +
			"TestNativeArtifactISARequirementForObjectsKeepsOpaqueInputsOpaque; " +
			"compiler/link/linker/isa_requirement.go::NativeLinkISARequirement; " +
			"compiler/link/linker/isa_requirement.go::" +
			"NativeLinkISARequirementForTarget; compiler/link/linker/" +
			"isa_requirement_test.go::" +
			"TestNativeLinkISARequirementForTargetCoversGeneratedMachineCode; " +
			"compiler/link/linker/isa_requirement_test.go::" +
			"TestNativeLinkISARequirementRejectsRequirementMutation; compiler/internal/" +
			"buildnative/native_backend_test.go::" +
			"TestEveryExecutableBackendHasNativeLinkISARequirement; compiler/internal/" +
			"buildnative/native_link.go::NativeArtifactISARequirementForExecutable; " +
			"compiler/driver/buildnative/native_link_isa_test.go::" +
			"TestNativeArtifactISARequirementIncludesNativeLinkRequirement; " +
			"compiler/driver/buildnative/native_link_isa_test.go::" +
			"TestNativeArtifactISARequirementForExecutableUsesSealedLinkContract; " +
			"compiler/driver/buildnative/native_link_isa_test.go::" +
			"TestNativeLinkISARequirementMustFitSelectedVariant; " +
			"compiler/driver/buildapi/stats.go::" +
			"BuildStats.NativeArtifactISARequirement; " +
			"compiler/link/linker/linkcore/linkcore.go::" +
			"LinkX64Objects; compiler/link/linker/linkcore/" +
			"linkcore_test.go::" +
			"TestLinkX64ObjectsRejectsMixedCodegenCacheVariants; " +
			"compiler/link/linker/linkcore/linkcore_test.go::" +
			"TestLinkX64ObjectsAllowsLegacyObjectBesideAttestedSet; " +
			"compiler/link/linker/linkcore/linkcore_test.go::" +
			"TestLinkX64ObjectsRejectsEmittedISARequirementAboveVariant; " +
			"compiler/link/linker/linkcore/linkcore_test.go::" +
			"TestLinkX64ObjectsRejectsCrossTargetIntelVariant; " +
			"compiler/link/linker/linkcore/linkcore_test.go::" +
			"TestLinkX64ObjectsAllowsLowerEmittedISARequirementUnderHigherVariant; " +
			"compiler/driver/compiler_facade.go::nativeBuildTarget.selection; " +
			"compiler/driver/compiler_facade.go::resolveExecutableBuildTarget; " +
			"compiler/driver/buildnative/native_backend.go::" +
			"CodegenSelection.WithBuildOptions; compiler/" +
			"intel_codegen_cache_variant_test.go::" +
			"TestConfigureNativeBuildTargetCodegenPreservesIntelSelection; " +
			"compiler/driver/compiler_build_runtime.go::" +
			"attestCompilerGeneratedNativeObject; compiler/" +
			"intel_codegen_cache_variant_test.go::" +
			"TestIntelSelectionAttestsCompilerOwnedRuntimeButNotLinkedObject; " +
			"compiler/driver/intel_codegen_cache_variant_test.go::" +
			"TestCompilerGeneratedNativeObjectAttestationRejectsSelectionDrift; " +
			"compiler/driver/compiler_facade.go::" +
			"buildFileWithStatsOptAndCodegenSelection; compiler/internal/" +
			"buildapi/stats.go::BuildStats.CodegenCacheVariant; compiler/" +
			"compiler_facade.go::buildFileWithStatsOptAndBoundIntelSelection; " +
			"compiler/driver/buildapi/stats.go::" +
			"BuildStats.IntelHostCPUIDSnapshotSHA256; compiler/driver/buildapi/" +
			"stats.go::BuildStats.NativeArtifactSHA256; compiler/driver/buildapi/" +
			"stats.go::BuildStats.IntelArtifactCompatibilityReceiptPath; compiler/" +
			"internal/buildapi/stats.go::" +
			"BuildStats.IntelArtifactCompatibilityReceiptSHA256; compiler/" +
			"intel_codegen_cache_variant_test.go::" +
			"TestBuildFileWithExplicitIntelSelectionEndToEnd; " +
			"compiler/driver/intel_codegen_cache_variant_test.go::" +
			"TestBoundIntelSelectionBuildBoundaryRejectsMissingOrTargetDrift; " +
			"compiler/codegen/backend/x64/intel_target.go::" +
			"ResolveIntelTargetProfile; " +
			"compiler/codegen/backend/x64/intel_target.go::" +
			"intelTargetProfileProof; compiler/codegen/backend/x64/" +
			"intel_feature_proof_external_test.go::" +
			"TestIntelFullProfileProofRejectsIdentityAndEvidenceMutation; " +
			"compiler/codegen/backend/x64/intel_target.go::" +
			"IntelTargetProfile.ValidatedCopy; compiler/codegen/backend/x64/" +
			"intel_target_test.go::" +
			"TestIntelTargetProfileValidatedCopyIsDeepAndRejectsMutation; " +
			"compiler/codegen/backend/x64/intel_codegen_policy_test.go::" +
			"TestIntelCodegenPolicyDoesNotAliasCallerProfileFeatures; " +
			"compiler/codegen/backend/x64/intel_codegen_policy.go::" +
			"NewIntelCodegenPolicy; compiler/codegen/backend/x64/" +
			"intel_feature_proof_external_test.go::" +
			"TestIntelFeatureProofRejectsMutationOutsideBackendPackage; " +
			"compiler/codegen/backend/x64/" +
			"intel_feature_proof_external_test.go::" +
			"TestSerializedIntelProfileRequiresSnapshotRevalidation; " +
			"compiler/codegen/backend/x64/intel_snapshot_format.go::" +
			"MarshalIntelCPUIDSnapshot; compiler/codegen/backend/x64/" +
			"intel_snapshot_format.go::ParseIntelCPUIDSnapshot; " +
			"compiler/codegen/backend/x64/intel_snapshot_format_test.go::" +
			"TestIntelCPUIDSnapshotFormatV1RejectsUnsafeDrift; " +
			"compiler/codegen/backend/x64/intel_target_test.go::" +
			"TestResolveIntelTargetProfileRejectsInconsistentCPUIDEvidence; " +
			"compiler/codegen/backend/x64/intel_host_evidence.go::" +
			"CapturedIntelHostEvidence; compiler/codegen/backend/x64/" +
			"intel_host_evidence_test.go::" +
			"TestCapturedIntelHostEvidenceSealsRawBitsOutsideDerivedProfile; " +
			"compiler/codegen/backend/x64/" +
			"intel_host_evidence.go::CaptureHostIntelTargetEvidence; " +
			"compiler/codegen/backend/x64/intel_host_evidence.go::" +
			"CaptureHostIntelCPUIDSnapshot; compiler/codegen/backend/x64/" +
			"intel_host_evidence.go::CapturedIntelHostEvidence.CanonicalSnapshotSHA256; " +
			"compiler/codegen/backend/x64/intel_host_evidence.go::" +
			"ParseIntelHostEvidenceSnapshot; " +
			"compiler/codegen/backend/x64/" +
			"intel_host_evidence_test.go::" +
			"TestCaptureHostIntelTargetEvidenceReturnsCanonicalIndependentCopies; " +
			"compiler/codegen/backend/x64/intel_host_evidence_test.go::" +
			"TestCapturedIntelHostEvidenceRejectsInternalSnapshotOrProfileDrift; " +
			"compiler/codegen/backend/x64/intel_host_evidence_test.go::" +
			"TestParseIntelHostEvidenceSnapshotRehydratesExactSealedReceipt; " +
			"compiler/driver/buildnative/intel_host_snapshot_file.go::" +
			"WriteIntelHostEvidenceSnapshotFile; compiler/driver/buildnative/" +
			"intel_host_snapshot_file.go::ReadIntelHostEvidenceSnapshotFile; " +
			"compiler/driver/buildnative/intel_host_snapshot_file_test.go::" +
			"TestIntelHostEvidenceSnapshotFileRoundTripIsPrivateAndSealed; " +
			"compiler/driver/buildnative/intel_host_snapshot_file_test.go::" +
			"TestIntelHostEvidenceSnapshotFileRejectsIndirectionAndUnsafeInputs; " +
			"compiler/codegen/backend/x64/intel_target.go::" +
			"IntelISATierForTargetFeatureCacheDiscriminator; compiler/codegen/backend/" +
			"x64/intel_target.go::" +
			"IntelTargetFeatureCacheDiscriminatorForISATier; compiler/codegen/backend/" +
			"x64/intel_target_test.go::" +
			"TestIntelISATierForTargetFeatureCacheDiscriminatorIsStrict; " +
			"compiler/codegen/backend/x64/intel_target_test.go::" +
			"TestResolveIntelTargetProfileDerivesAVX512FWithFullOSState; " +
			"compiler/codegen/backend/x64/intel_target_test.go::" +
			"TestResolveIntelTargetProfileWithholdsAVX512FWithoutFullContract; " +
			"compiler/codegen/backend/x64/intel_codegen_policy_test.go::" +
			"TestIntelCodegenPolicyCapsAVX512FHostAtExplicitTier; compiler/internal/" +
			"backend/x64/intel_snapshot_format_test.go::" +
			"TestIntelCPUIDSnapshotFormatV1RoundTripsAVX512FEvidence; compiler/internal/" +
			"backend/x64/target_features.go::CodegenOptions." +
			"AllowsIntelAVX512FCodegen; compiler/codegen/backend/x64/" +
			"target_features_test.go::" +
			"TestTargetFeatureModelUsesPortableBaselineAndRejectsUnsafeDrift; compiler/internal/" +
			"backend/x64/intel_avx512f.go::Emitter.VpxordZmm0Zmm0Zmm0; compiler/internal/" +
			"backend/x64/intel_avx512f.go::Emitter.VpxordZmm1Zmm1Zmm1; compiler/internal/" +
			"backend/x64/intel_avx512f.go::Emitter.VpbroadcastdZmm1FromXmm1; compiler/" +
			"internal/backend/x64/intel_avx512f.go::Emitter.VpadddZmm0Zmm0Zmm1; compiler/" +
			"internal/backend/x64/intel_avx512f.go::Emitter.VpadddZmm1Zmm1Zmm0; compiler/" +
			"internal/backend/x64/intel_avx512f.go::Emitter." +
			"Vextracti64x4Ymm0Zmm1High; compiler/" +
			"backend/x64/intel_avx512f.go::Emitter.Vmovdqu32Zmm0FromR9Rcx; compiler/" +
			"internal/backend/x64/intel_avx512f.go::Emitter." +
			"Vmovdqu32RdiRcxFromZmm0; compiler/codegen/backend/x64/" +
			"intel_avx512f_test.go::TestIntelAVX512FEmitterEncodings; compiler/internal/" +
			"backend/x64/emitted_isa.go::EmittedISARequirement; compiler/internal/" +
			"backend/x64/emitted_isa.go::Emitter.ValidateEmittedISARequirement; compiler/" +
			"internal/backend/x64/emitted_isa_test.go::" +
			"TestEmitterISARequirementLedgerIsMonotonic; compiler/codegen/backend/x64/" +
			"emitted_isa_test.go::" +
			"TestEmittedISARequirementCanonicalParsingAndTierMapping; compiler/internal/" +
			"backend/x64/emitted_isa_wire_external_test.go::" +
			"TestTOBJEmittedISAWireNamesMatchTypedX64Requirements; compiler/internal/" +
			"backend/x64/emitted_isa_source_test.go::" +
			"TestProductionVEXAndEVEXPrefixesUseTypedISALedger; compiler/internal/" +
			"backend/x64/emitted_isa.go::Emitter.emitISA; compiler/internal/" +
			"backend/x64/intel_target.go::intelISATierCovers; compiler/codegen/backend/x64/" +
			"emitted_isa_test.go::TestEmitterISARequirementRequiresSealedIntelAuthority; " +
			"compiler/codegen/backend/x64obj/builder.go::BuildObjectWithDataPrefix; compiler/" +
			"internal/backend/x64obj/builder_test.go::" +
			"TestBuildObjectRejectsEmittedISARequirementAboveOptions; compiler/internal/" +
			"backend/x64core/x64core_core.go::emitVectorCopyU8RegisterFunction; compiler/" +
			"internal/backend/x64core/x64core_core.go::" +
			"emitVectorMemsetZeroU8RegisterFunction; compiler/" +
			"internal/backend/x64core/x64core_core.go::" +
			"emitVectorMapI32AddConstRegisterFunction; compiler/" +
			"internal/backend/x64core/x64core_core.go::" +
			"emitVectorSliceSumRegisterFunction; compiler/" +
			"internal/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64UsesIntelAVX512FCopyPathOnlyWithValidatedPolicy; " +
			"compiler/codegen/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64IntelAVX512FCopyMatchesPortablePathWithTail; " +
			"compiler/codegen/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64UsesIntelAVX512FMemsetZeroPathOnlyWithValidatedPolicy; " +
			"compiler/codegen/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64IntelAVX512FMemsetMatchesPortablePathWithTail; " +
			"compiler/codegen/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64UsesIntelAVX512FMapI32PathOnlyWithValidatedPolicy; " +
			"compiler/codegen/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64IntelAVX512FMapI32MatchesPortablePathWithTail; " +
			"compiler/codegen/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64UsesIntelAVX512FSliceSumPathOnlyWithValidatedPolicy; " +
			"compiler/codegen/backend/linux_x64/codegen_test.go::" +
			"TestCodegenObjectLinuxX64IntelAVX512FSliceSumMatchesPortablePathWithTail; " +
			"compiler/codegen/backend/macos_x64/codegen_test.go::" +
			"TestCodegenObjectMacOSX64UsesValidatedIntelAVX512FPolicy; compiler/internal/" +
			"backend/windows_x64/codegen_test.go::" +
			"TestCodegenObjectWindowsX64UsesValidatedIntelAVX512FPolicy; compiler/internal/" +
			"buildnative/intel_artifact_resolution_test.go::" +
			"TestResolveIntelNativeArtifactForCapturedHostRequiresExactAVX512FTier; " +
			"compiler/driver/buildnative/intel_artifact_resolution_test.go::" +
			"TestResolveIntelNativeArtifactUsesExactRequirementAndOpaqueFallback; " +
			"compiler/driver/buildnative/intel_host_selection.go::" +
			"IntelCodegenSelectionForCapturedHost; compiler/driver/buildnative/" +
			"intel_host_selection.go::IntelCodegenSelectionForCurrentHost; " +
			"compiler/internal/" +
			"buildnative/intel_host_selection.go::BoundIntelCodegenSelection; " +
			"compiler/driver/buildnative/intel_host_selection.go::" +
			"boundIntelCodegenSelection.Validate; compiler/driver/buildnative/" +
			"intel_host_selection.go::boundIntelCodegenSelection.ValidateArtifactVariant; " +
			"compiler/driver/buildnative/intel_host_selection.go::" +
			"boundIntelCodegenSelection.ValidateNativeArtifactManifest; " +
			"compiler/driver/buildnative/intel_host_selection.go::" +
			"boundIntelCodegenSelection.LoadAndValidateNativeArtifact; compiler/internal/" +
			"buildnative/intel_artifact_resolution.go::ResolvedIntelNativeArtifact; " +
			"compiler/driver/buildnative/intel_artifact_resolution.go::" +
			"ResolveIntelNativeArtifactForCapturedHost; compiler/driver/buildnative/" +
			"intel_artifact_resolution.go::" +
			"LoadAndResolveIntelNativeArtifactForCapturedHost; compiler/internal/" +
			"buildnative/intel_artifact_resolution.go::" +
			"ResolveIntelNativeArtifactForCurrentHost; compiler/driver/buildnative/" +
			"intel_artifact_resolution.go::" +
			"LoadAndResolveIntelNativeArtifactForCurrentHost; compiler/internal/" +
			"buildnative/intel_artifact_resolution_test.go::" +
			"TestResolveIntelNativeArtifactForCapturedHostIsSelfDescribing; " +
			"compiler/driver/buildnative/intel_artifact_resolution_test.go::" +
			"TestResolveIntelNativeArtifactForCapturedHostRejectsUnsafeRequirements; " +
			"compiler/driver/buildnative/intel_artifact_resolution_test.go::" +
			"TestResolveIntelNativeArtifactRejectsCrossTargetIntelVariantClaims; " +
			"compiler/driver/buildnative/intel_artifact_resolution_test.go::" +
			"TestLoadAndResolveIntelNativeArtifactForCapturedHostUsesExactSibling; " +
			"compiler/driver/buildnative/intel_artifact_resolution_test.go::" +
			"TestCurrentHostSelfDescribingIntelArtifactResolutionCapturesOneReceipt; " +
			"compiler/driver/buildnative/intel_compatibility_receipt.go::" +
			"IntelArtifactCompatibilityReceipt; compiler/driver/buildnative/" +
			"intel_compatibility_receipt.go::" +
			"MarshalIntelArtifactCompatibilityReceipt; compiler/driver/buildnative/" +
			"intel_compatibility_receipt.go::" +
			"ParseIntelArtifactCompatibilityReceipt; compiler/driver/buildnative/" +
			"intel_compatibility_receipt.go::" +
			"WriteIntelArtifactCompatibilityReceiptForResolvedArtifact; " +
			"compiler/driver/buildnative/intel_compatibility_receipt.go::" +
			"ReadIntelArtifactCompatibilityReceiptFile; compiler/driver/buildnative/" +
			"intel_compatibility_receipt.go::" +
			"IntelArtifactCompatibilityReceipt.CanonicalSHA256; compiler/internal/" +
			"buildnative/intel_compatibility_receipt_test.go::" +
			"TestIntelArtifactCompatibilityReceiptRoundTripBindsResolvedEvidence; " +
			"compiler/driver/buildnative/intel_compatibility_receipt_test.go::" +
			"TestIntelArtifactCompatibilityReceiptPreservesLowerExactRequirement; " +
			"compiler/driver/buildnative/intel_compatibility_receipt_test.go::" +
			"TestIntelArtifactCompatibilityReceiptParserRejectsUnsafeDrift; " +
			"compiler/driver/buildnative/intel_compatibility_receipt_test.go::" +
			"TestWriteIntelArtifactCompatibilityReceiptUsesExactResolvedFiles; " +
			"compiler/driver/buildnative/intel_compatibility_handoff.go::" +
			"ValidatedIntelArtifactCompatibility; compiler/driver/buildnative/" +
			"intel_compatibility_handoff.go::validatedIntelArtifactCompatibility." +
			"ValidateBuildStats; compiler/driver/buildnative/" +
			"intel_compatibility_handoff.go::" +
			"LoadAndValidateIntelArtifactCompatibilityForCapturedHost; " +
			"compiler/driver/buildnative/intel_compatibility_handoff.go::" +
			"LoadAndValidateIntelArtifactCompatibilityForCurrentHost; " +
			"compiler/driver/buildnative/intel_compatibility_handoff.go::" +
			"ValidateIntelArtifactCompatibilityForHostSnapshot; compiler/internal/" +
			"buildnative/intel_compatibility_handoff.go::" +
			"LoadAndValidateIntelArtifactCompatibilityForHostSnapshot; " +
			"compiler/driver/buildnative/intel_compatibility_handoff.go::" +
			"LoadAndValidateIntelArtifactCompatibilityForHostSnapshotFile; " +
			"compiler/driver/buildnative/intel_compatibility_handoff_test.go::" +
			"TestLoadAndValidateIntelArtifactCompatibilitySealsExactThreeFiles; " +
			"compiler/driver/buildnative/intel_compatibility_handoff_test.go::" +
			"TestValidatedIntelArtifactCompatibilityRejectsBuildStatsDrift; " +
			"compiler/driver/buildnative/intel_compatibility_handoff_test.go::" +
			"TestLoadAndValidateIntelArtifactCompatibilityRejectsReceiptDrift; " +
			"compiler/driver/buildnative/intel_compatibility_handoff_test.go::" +
			"TestCurrentHostIntelArtifactCompatibilityUsesOneFreshReceipt; " +
			"compiler/driver/buildnative/intel_compatibility_handoff_test.go::" +
			"TestIntelArtifactCompatibilityRehydratesDurableHostSnapshot; " +
			"compiler/internal/" +
			"buildnative/native_backend.go::CodegenSelection.SupportsCapturedIntelHost; " +
			"compiler/driver/buildnative/native_backend.go::" +
			"CodegenSelection.ValidateArtifactForCapturedIntelHost; compiler/internal/" +
			"buildnative/native_backend_test.go::" +
			"TestIntelCodegenSelectionForCapturedHostKeepsReceiptAndExplicitTier; " +
			"compiler/driver/buildnative/native_backend_test.go::" +
			"TestIntelCodegenSelectionForCurrentHostRequiresExplicitTierAndReturnsReceipt; " +
			"compiler/driver/buildnative/native_backend_test.go::" +
			"TestBoundIntelCodegenSelectionRejectsReceiptOrSelectionMixing; " +
			"compiler/codegen/backend/x64/intel_target.go::" +
			"IntelTargetProfile.SupportsIntelCodegenOptions; " +
			"compiler/driver/buildnative/native_backend.go::" +
			"CodegenSelection.SupportsIntelHost; " +
			"compiler/driver/buildnative/native_backend.go::" +
			"CodegenSelection.ValidateArtifactForIntelHost; compiler/internal/" +
			"buildnative/native_backend_test.go::" +
			"TestIntelCodegenSelectionForProfileIsExplicitTargetAndCacheBound; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"NativeArtifactCodegenManifest; compiler/driver/buildnative/" +
			"artifact_manifest.go::ParseNativeArtifactCodegenManifest; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.ValidateNativeArtifactManifestForIntelHost; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.ValidateNativeArtifactManifestForCapturedIntelHost; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestNativeArtifactCodegenManifestRejectsUnsafeDrift; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestNativeArtifactManifestRejectsMalformedOrCrossTargetIntelVariant; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestNativeArtifactCodegenManifestRoundTripAndIntelHostValidation; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestNativeArtifactCodegenManifestBindsExactISARequirement; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestNativeArtifactManifestHostGuardUsesExactRequirementAndOpaqueFallback; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"WriteNativeArtifactCodegenManifestForFile; compiler/internal/" +
			"buildnative/artifact_manifest_test.go::" +
			"TestWriteNativeArtifactCodegenManifestForFileIsAtomicAndReadable; " +
			"compiler/driver/buildapi/stats.go::" +
			"BuildStats.NativeArtifactCodegenManifestPath; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.ValidateNativeArtifactManifestForCurrentIntelHost; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.ValidateNativeArtifactManifestForCurrentIntelHostEvidence; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestNativeArtifactManifestCurrentIntelHostValidationReturnsFreshEvidence; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.LoadAndValidateNativeArtifactForIntelHost; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.LoadAndValidateNativeArtifactForCapturedIntelHost; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.LoadAndValidateNativeArtifactForCurrentIntelHost; " +
			"compiler/driver/buildnative/artifact_manifest.go::" +
			"CodegenSelection.LoadAndValidateNativeArtifactForCurrentIntelHostEvidence; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestLoadAndValidateNativeArtifactForIntelHostReturnsSealedByteHandoff; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestLoadAndValidateNativeArtifactForIntelHostRequiresExactSiblingAndDigest; " +
			"compiler/driver/buildnative/artifact_manifest_test.go::" +
			"TestNativeArtifactFileHandoffRejectsIndirectionAndOversizedInputs; " +
			"compiler/codegen/backend/linux_x64/" +
			"codegen_test.go::TestCodegenObjectLinuxX64IntelAVX2Copy" +
			"MatchesPortablePathWithTail; compiler/codegen/backend/" +
			"linux_x64/codegen_test.go::TestCodegenObjectLinuxX64Intel" +
			"AVX2MemsetMatchesPortablePathWithTail; compiler/internal/" +
			"backend/linux_x64/codegen_test.go::TestCodegenObjectLinux" +
			"X64IntelAVX2MapI32MatchesPortablePathWithTail; compiler/" +
			"internal/backend/linux_x64/codegen_test.go::TestCodegen" +
			"ObjectLinuxX64IntelAVX2SliceSumMatchesPortablePathWithTail; " +
			"compiler/codegen/backend/macos_x64/codegen_test.go::" +
			"TestCodegenObjectMacOSX64UsesValidatedIntelAVX2Policy; " +
			"compiler/codegen/backend/windows_x64/codegen_test.go::" +
			"TestCodegenObjectWindowsX64UsesValidatedIntelAVX2Policy; " +
			"compiler/codegen/backend/x64/target_features_test.go::" +
			"TestTargetFeatureModelUsesPortableBaselineAndRejectsUnsafeDr" +
			"ift; compiler/driver/compiler_suite_test.go::" +
			"TestNativeCodegenOptionsUsePortableTargetFeatureBaseline; " +
			"compiler/driver/compiler_suite_test.go::" +
			"TestBuildOptionsExposeNoBackendSemanticMode"),
		Boundary: ("target-cpu feature detection foundation is evidence-only: " +
			"it provides an explicit internal target feature model, " +
			"portable baseline fallback, guarded codegen contract " +
			"queries, and negative safe-semantics rejection for explicit " +
			"features below baseline; Intel-only host CPUID detection and " +
			"the AVX2 copy and memset_zero []u8 plus map_add_const []i32 " +
			"and slice_sum []i32 machine paths require " +
			"explicit validated policy with a target-bound sealed codegen " +
			"selection, typed " +
			"target-feature cache variant consumed by module load/store, and " +
			"sealed feature proof; Intel and portable objects use separate " +
			"cache paths; the public entry keeps portable selection; explicit " +
			"TOBJ v9 variant and emitted-ISA attestations prevent a valid object " +
			"from being reused " +
			"through another variant path; module plan extraction requires " +
			"an exact variant attestation and rejects a durable ISA requirement " +
			"above it; the x64 linker rejects different " +
			"non-empty attestations in one object set; empty legacy and " +
			"external-object attestations stay opaque and are not proof; one " +
			"native build target owns the sealed selection used by modules, " +
			"compiler-owned runtime, glue, entry, and embedded memory-provider " +
			"objects; derived options refresh through the sealed selection without " +
			"losing Intel identity, while opaque linked objects are not falsely stamped; " +
			"an internal executable entry accepts the sealed selection end to end, " +
			"reports its exact BuildStats variant, and keeps the public entry portable; " +
			"a bound Intel full-build entry reloads the output through its sealed " +
			"selection/receipt pair before success, records the host-receipt and " +
			"validated artifact SHA-256 values in BuildStats, and leaves both empty " +
			"for public portable builds; " +
			"the full-profile proof binds Intel identity, signature, AVX evidence, " +
			"tier, and sealed features, so host guards reject mutated profiles; " +
			"validated profile, policy, receipt, and artifact-handoff boundaries " +
			"deep-copy feature slices; " +
			"serialized profiles must be rebuilt from the strict canonical " +
			"tetra.intel_cpuid_snapshot.v1 evidence; its bounded parser rejects " +
			"non-canonical JSON and impossible leaf, XCR0, XSAVE, AVX, or AVX2 " +
			"combinations, including OSXSAVE without mandatory x87 XCR0 state; " +
			"a sealed single-capture receipt exposes copied raw snapshot, resolved " +
			"profile, canonical durable bytes, and a stable SHA-256 identity; it " +
			"revalidates its stored exact raw-snapshot SHA-256 so ignored CPUID-bit " +
			"drift cannot silently change the receipt; " +
			"current-host artifact validators " +
			"consume that receipt; selection construction and compatibility guards " +
			"accept the receipt but never choose an ISA tier implicitly; an opaque " +
			"bound selection proof covers the target, cache discriminator, and receipt " +
			"identity, rejects selection or receipt replacement, and routes artifact " +
			"guards through that sealed pair; " +
			"a strict artifact resolver recognizes only canonical Intel variants, uses " +
			"the exact manifest requirement when present, falls back to the variant for " +
			"opaque inputs, and exposes no codegen authority or host-maximum dispatch; " +
			"it returns a self-describing sealed handoff that requires a 64-bit x64 " +
			"register target and rejects cross-target Intel variant claims, portable, " +
			"explicit, non-canonical, tampered, and under-tier inputs; current-host forms capture " +
			"one fresh receipt and return it through that handoff without execution; " +
			"the canonical tetra.intel_artifact_compatibility.v2 receipt binds target, " +
			"variant, artifact ISA requirement, compiler, artifact, manifest, and " +
			"host-snapshot digests without " +
			"raw CPUID data; its strict 4 KiB parser and exact-file atomic writer reject " +
			"drift; bound builds write it, portable builds do not, and it is audit " +
			"evidence rather than execution authority; " +
			"a sealed three-file compatibility handoff validates the exact artifact, " +
			"manifest, receipt, and host evidence; captured-host and single-capture " +
			"current-host loaders reject drift without execution, copied canonical receipt " +
			"bytes expose a stable SHA-256 identity, diagnostic path changes cannot alter " +
			"sealed bytes or that digest, and bound builds reload the persisted receipt " +
			"before success and report its digest while portable builds leave it empty; " +
			"the final stats guard binds the reported variant, artifact ISA requirement, " +
			"compiler, sidecar paths, " +
			"artifact digest, host digest, and receipt digest to that sealed handoff and " +
			"rejects missing portable stats or any single-field drift; " +
			"canonical durable snapshot bytes rehydrate sealed host evidence without a " +
			"host probe; bounded regular non-symlink snapshot-file validators reject " +
			"format, indirection, and fingerprint drift; raw snapshot persistence is " +
			"explicit, never build-automatic, and uses a mode-0600 atomic writer with " +
			"symlink-parent/output rejection and shared-reader fingerprint verification; " +
			"canonical tier/variant round trips derive wire identities through the sealed " +
			"codegen feature path, and compatibility receipts require a 64-bit x64 " +
			"register target instead of accepting cross-target Intel variant claims; " +
			"the fourth explicit Intel AVX-512F capability tier requires its CPUID bit, " +
			"complete x87/XMM/YMM/opmask/ZMM-hi256/hi16-ZMM XCR0 state, and the SSE4.1/AVX2 " +
			"tier chain; it is sealed into cache and artifact identity; four bounded " +
			"copy, memset, map, and sum lowerings use 64-byte or 16-lane AVX512F " +
			"bodies, scalar tails, and VZEROUPPER; sum reduces through VEXTRACTI64X4 " +
			"and the sealed AVX2/SSE2 chain; its guarded query rejects portable and " +
			"explicit feature evidence, platform object tests share the same core, and " +
			"host-gated runtime equivalence covers every body and tail; typed emitter " +
			"methods record a monotonic ISA requirement; a canonical parser maps exact " +
			"wire values to typed requirements and minimum Intel tiers, a drift test " +
			"binds TOBJ wire names to that contract, and profile plus artifact guards " +
			"share one tier order; one atomic emitISA helper updates the ledger and emits " +
			"bytes together, while a source audit rejects direct VEX or EVEX prefix " +
			"emission outside that helper or with the wrong file or tier; " +
			"TOBJ v9 persists the requirement, and " +
			"compiler attestation, cache load/store, module-plan extraction, and the " +
			"linker reject a requirement " +
			"above its variant while leaving empty legacy requirements opaque; raw Emit " +
			"is not independently decoded; final artifact aggregation includes a sealed " +
			"native-link contract derived from typed entry-stub emission plus an explicit " +
			"executable-format ISA boundary; every executable backend must provide that " +
			"contract; aggregation rejects its requirement above the sealed " +
			"codegen variant before linking, returns the exact maximum only for a fully " +
			"attested input set, and otherwise returns opaque; " +
			"no other AVX-512 lowering or performance " +
			"claim exists; " +
			"an explicit artifact-host guard requires exact BuildStats/selection " +
			"identity, uses a complete exact artifact requirement, conservatively falls " +
			"back to the selected variant for opaque input, and rejects an under-tier " +
			"fresh Intel profile before execution; " +
			"the canonical tetra.native_artifact_codegen.v2 manifest binds target, " +
			"variant, final artifact ISA requirement, compiler version, and executable " +
			"digest, rejects JSON/schema " +
			"or artifact tampering, rejects compiler-version drift, and rejects malformed " +
			"or cross-target Intel variant claims before a host guard; a sealed loader reads " +
			"only regular non-symlink files within explicit 256 MiB artifact and " +
			"4 KiB sidecar bounds, reads the exact sibling manifest, and returns " +
			"copied digest-covered bytes and " +
			"host evidence, not a path-based execution claim; internal explicit " +
			"builds atomically persist the " +
			"sidecar and report its path, while public portable builds do not write it; " +
			"an explicit current-host validator captures and returns fresh Intel CPUID " +
			"evidence through that receipt but does not execute or dispatch the artifact; " +
			"explicit feature " +
			"evidence cannot enable those Intel AVX2 paths; Linux, macOS, " +
			"and Windows object backends use the shared guarded x64 core; " +
			"no AMD path, " +
			"no public target-cpu BuildOptions " +
			"field, no target-specific rewrite in the optimizer, no optimizer " +
			"input, no LTO behavior change, no performance claim, and " +
			"safe-program semantics unchanged"),
	}
}

func targetCPUFeatureDetectionFailureRow(err error) PGOLTOTargetCPUCoverageRow {
	row := pgoNotYetCoveredRow(
		PGOLTOTargetCPUTargetCPUFeatureDetection,
		"target-cpu feature detection",
		"target-cpu feature detection foundation failed self-validation",
		[]string{
			"target_feature_model",
			"portable_baseline_fallback",
			"guarded_codegen_contract",
			"negative_safe_semantics_tests",
		},
	)
	row.Evidence = err.Error()
	return row
}

func ltoIncrementalModuleSummaryRow() PGOLTOTargetCPUCoverageRow {
	depHash, err := cache.DepSigHashFromDepsWithInterfaceHashes(
		[]string{"math.core.add"},
		[]string{"math.core.Vec"},
		map[string]semantics.FuncSig{
			"math.core.add": {
				ParamTypes: []string{"i32", "i32"},
				ReturnType: "i32",
				Public:     true,
			},
		},
		map[string]string{"math.core.Vec": "struct{x:i32,y:i32}"},
		map[string]string{"math.core": "sha256:p17ltoapi"},
	)
	if err != nil {
		return ltoIncrementalModuleSummaryFailureRow(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		return ltoIncrementalModuleSummaryFailureRow(err)
	}
	summary, err := cache.BuildIncrementalModuleSummary(
		cache.IncrementalModuleSummaryInput{
			Module:             "app.main",
			Target:             "linux-x64",
			BuildTag:           "alloc-stack-v1",
			Source:             []byte("module app.main\n"),
			DependencyHash:     depHash,
			PublicAPIHash:      "sha256:p17ltoapp",
			ExternalCallees:    []string{"math.core.add"},
			ExternalTypeDeps:   []string{"math.core.Vec"},
			RequirementProfile: profile,
		},
	)
	if err != nil {
		return ltoIncrementalModuleSummaryFailureRow(err)
	}
	encoded, err := cache.MarshalIncrementalModuleSummary(summary)
	if err != nil {
		return ltoIncrementalModuleSummaryFailureRow(err)
	}
	decoded, err := cache.ParseIncrementalModuleSummary(encoded)
	if err != nil {
		return ltoIncrementalModuleSummaryFailureRow(err)
	}
	if decoded.SchemaVersion != cache.IncrementalModuleSummarySchemaVersion ||
		!hasReportRow(decoded.ValidationRows, "dependency_hash_contract") ||
		!hasReportRow(decoded.ValidationRows, "cross_module_signature_inputs") ||
		!hasReportRow(decoded.ValidationRows, "non_consumer_boundary") ||
		decoded.CodegenConsumer ||
		decoded.LinkerConsumer {
		return ltoIncrementalModuleSummaryFailureRow(
			fmt.Errorf(
				"lto incremental module summary: missing self-validation evidence",
			),
		)
	}
	consumer := decoded
	consumer.CodegenConsumer = true
	if err := cache.ValidateIncrementalModuleSummary(consumer); err == nil {
		return ltoIncrementalModuleSummaryFailureRow(
			fmt.Errorf("lto incremental module summary: codegen consumer accepted"),
		)
	}
	return PGOLTOTargetCPUCoverageRow{
		ID:                   PGOLTOTargetCPULTOIncrementalModuleSummary,
		Name:                 "LTO/incremental module summary",
		Status:               PGOLTOTargetCPUImplementedNarrow,
		OptimizerInput:       false,
		ChangesSafeSemantics: false,
		RequiredFacts: []string{
			"module_summary_schema",
			"dependency_hash_contract",
			"cross_module_validation_row",
			"incremental_cache_negative_tests",
			"non_consumer_boundary",
		},
		Reason: ("implemented_narrow:tetra.incremental.module_summary.v1 " +
			"records source/public API/dependency hash contract evidence," +
			" cross-module validation rows, and non-consumer boundary; " +
			"no LTO optimizer is implemented"),
		Evidence: ("compiler/driver/cache/lto_summary.go::" +
			"IncrementalModuleSummary; " +
			"compiler/driver/cache/lto_summary_test.go::" +
			"TestIncrementalModuleSummaryV1RecordsDependencyHashContractA" +
			"ndRejectsConsumers; compiler/opt/passes/opt_suite_test.go:" +
			":TestPGOLTOTargetCPUCoverageAuditsP17PlanList"),
		Boundary: ("LTO/incremental module summary foundation is evidence-only: " +
			"it records module source hash, dependency hash contract, " +
			"public API hash, external callee/type dependency inputs, " +
			"cross-module validation rows, incremental negative tests, " +
			"and non-consumer boundary; no LTO optimizer, cross-module " +
			"inlining, linker consumer, codegen consumer, cache mode, " +
			"incremental speedup, public flag, performance claim, or " +
			"safe-program semantics change is made"),
	}
}

func ltoIncrementalModuleSummaryFailureRow(err error) PGOLTOTargetCPUCoverageRow {
	row := pgoNotYetCoveredRow(
		PGOLTOTargetCPULTOIncrementalModuleSummary,
		"LTO/incremental module summary",
		"LTO/incremental module summary foundation failed self-validation",
		[]string{
			"module_summary_schema",
			"dependency_hash_contract",
			"cross_module_validation_row",
			"incremental_cache_negative_tests",
			"non_consumer_boundary",
		},
	)
	row.Evidence = err.Error()
	return row
}

func pgoInputEvidenceProgram() *ir.IRProgram {
	return &ir.IRProgram{
		MainIndex: 0,
		MainName:  "main",
		Funcs: []ir.IRFunc{{
			Name:        "main",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRReturn},
			},
		}},
	}
}

func pgoInputEvidencePass() Pass {
	return Pass{
		Name:                      "pgo-input-evidence-noop",
		InputKind:                 IRKindStack,
		OutputKind:                IRKindStack,
		InputVerifier:             VerifierLowerVerifyProgram,
		OutputVerifier:            VerifierLowerVerifyProgram,
		RequiredFacts:             []Fact{FactIRVerified},
		PreservedFacts:            []Fact{FactBoundsProofs},
		InvalidatedFacts:          []Fact{FactLiveness},
		PreservedProofKinds:       []memoryfacts.ProofKind{memoryfacts.ProofBounds},
		ProofRule:                 ProofRulePreserveBoundsInvalidateLiveness,
		ValidationStrategy:        ValidationTranslation,
		TranslationValidationHook: TranslationHookValidateTranslation,
		ReportOutput:              "pgo-input-evidence.opt.json",
		ReportRows:                RequiredP17ReportRows(),
		NegativeTestMarker:        NegativeTestPassContractV1,
		ProfileInputPolicy:        ProfileInputUnused,
		Run:                       func(ctx *PassContext) error { return nil },
	}
}

func pgoNotYetCoveredRow(
	id PGOLTOTargetCPUID,
	name string,
	reason string,
	missing []string,
) PGOLTOTargetCPUCoverageRow {
	return PGOLTOTargetCPUCoverageRow{
		ID:                   id,
		Name:                 name,
		Status:               PGOLTOTargetCPUNotYetCovered,
		OptimizerInput:       false,
		ChangesSafeSemantics: false,
		MissingFacts:         append([]string(nil), missing...),
		Reason:               "not_yet_covered:" + reason,
		Evidence: ("P17.4 master-plan row; no implementation evidence has been " +
			"promoted for this row"),
		Boundary: reason + ("; no optimizer input, no codegen/LTO behavior, no " +
			"performance claim, and no safe-program semantic change"),
	}
}

func hasFeatureName(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
