package opt

import (
	"strings"
	"testing"
)

func TestPGOLTOTargetCPUCoverageAuditsP17PlanList(t *testing.T) {
	report, err := PGOLTOTargetCPUCoverage()
	if err != nil {
		t.Fatalf("PGOLTOTargetCPUCoverage: %v", err)
	}
	if report.SchemaVersion != "tetra.optimizer.pgo_lto_target_cpu.v1" {
		t.Fatalf("schema = %q", report.SchemaVersion)
	}
	if !containsString(
		report.NonClaims,
		"no PGO, LTO, target-cpu, or profile flag changes safe-program semantics",
	) {
		t.Fatalf(
			"non-claims = %#v, want explicit safe-semantics non-claim",
			report.NonClaims,
		)
	}

	want := []PGOLTOTargetCPUID{
		PGOLTOTargetCPUProfileCollectionFormat,
		PGOLTOTargetCPUPGOOptimizerInput,
		PGOLTOTargetCPUTargetCPUFeatureDetection,
		PGOLTOTargetCPULTOIncrementalModuleSummary,
		PGOLTOTargetCPUSafeSemanticsFlags,
	}
	if len(report.Rows) != len(want) {
		t.Fatalf(
			"coverage rows = %d, want %d: %#v",
			len(report.Rows),
			len(want),
			report.Rows,
		)
	}
	byID := map[PGOLTOTargetCPUID]PGOLTOTargetCPUCoverageRow{}
	for _, row := range report.Rows {
		byID[row.ID] = row
		if row.Name == "" || row.Status == "" || row.Reason == "" ||
			row.Evidence == "" ||
			row.Boundary == "" {
			t.Fatalf("row missing required P17.4 evidence: %#v", row)
		}
		if row.ChangesSafeSemantics {
			t.Fatalf("P17.4 row changes safe semantics: %#v", row)
		}
	}
	for _, id := range want {
		if _, ok := byID[id]; !ok {
			t.Fatalf("missing P17.4 row %s", id)
		}
	}

	profile := byID[PGOLTOTargetCPUProfileCollectionFormat]
	if profile.Status != PGOLTOTargetCPUImplementedNarrow {
		t.Fatalf("profile format row = %#v, want implemented_narrow", profile)
	}
	if profile.OptimizerInput {
		t.Fatalf(
			"profile format row must be inert evidence, not optimizer input: %#v",
			profile,
		)
	}
	for _, want := range []string{
		"tetra.optimizer.profile.v1",
		"canonical JSON",
		"duplicate",
		"negative counter",
		"inert",
	} {
		if !strings.Contains(
			profile.Reason+" "+profile.Evidence+" "+profile.Boundary,
			want,
		) {
			t.Fatalf("profile format row missing %q: %#v", want, profile)
		}
	}
	for _, want := range []string{
		"schema_validation",
		"canonical_json",
		"duplicate_rejection",
		"negative_counter_rejection",
	} {
		if !containsString(profile.RequiredFacts, want) {
			t.Fatalf("profile format row missing required fact %q: %#v", want, profile)
		}
	}

	pgo := byID[PGOLTOTargetCPUPGOOptimizerInput]
	if pgo.Status != PGOLTOTargetCPUImplementedNarrow {
		t.Fatalf("pgo_optimizer_input row = %#v, want implemented_narrow", pgo)
	}
	if !pgo.OptimizerInput {
		t.Fatalf(
			"pgo_optimizer_input row should record optimizer input evidence: %#v",
			pgo,
		)
	}
	if len(pgo.MissingFacts) != 0 {
		t.Fatalf(
			"pgo_optimizer_input row has missing facts after foundation evidence: %#v",
			pgo,
		)
	}
	for _, want := range []string{
		"Options.ProfileInput",
		"profile_input_policy",
		"validation metadata",
		"translation validation",
		"profile-guided rewrite policy rejected",
		"no profile-guided rewrite",
	} {
		if !strings.Contains(pgo.Reason+" "+pgo.Evidence+" "+pgo.Boundary, want) {
			t.Fatalf("pgo_optimizer_input row missing %q: %#v", want, pgo)
		}
	}
	for _, want := range []string{
		"optimizer_profile_input_api",
		"pass_contract_profile_metadata",
		"translation_validation_for_profile_guided_decisions",
		"negative_safe_semantics_tests",
	} {
		if !containsString(pgo.RequiredFacts, want) {
			t.Fatalf("pgo_optimizer_input row missing required fact %q: %#v", want, pgo)
		}
	}

	targetCPU := byID[PGOLTOTargetCPUTargetCPUFeatureDetection]
	if targetCPU.Status != PGOLTOTargetCPUImplementedNarrow {
		t.Fatalf(
			"target_cpu_feature_detection row = %#v, want implemented_narrow",
			targetCPU,
		)
	}
	if targetCPU.OptimizerInput || targetCPU.ChangesSafeSemantics {
		t.Fatalf(
			"target_cpu_feature_detection must not enable optimizer input or semantic change: %#v",
			targetCPU,
		)
	}
	if len(targetCPU.MissingFacts) != 0 {
		t.Fatalf(
			"target_cpu_feature_detection row has missing facts after foundation evidence: %#v",
			targetCPU,
		)
	}
	for _, want := range []string{
		"target feature model",
		"portable baseline fallback",
		"guarded codegen contract",
		"negative safe-semantics",
		"no target-specific rewrite",
		"Intel-only host CPUID",
		"AVX2 copy []u8",
		"AVX2 copy and memset_zero []u8",
		"map_add_const []i32",
		"slice_sum []i32",
		"cache discriminator",
		"typed cache variant",
		"sealed codegen selection",
		"target-bound sealed codegen selection",
		"consumed by the module cache",
		"module plan seals the canonical target triple plus variant",
		"compilation rejects drift in either value before codegen",
		"Intel and portable objects use separate cache paths",
		"TOBJ v9 embeds that attestation plus the emitted ISA requirement",
		"requires exact EOF after relocations",
		"Intel-attested object with an appended payload",
		"prevents a valid object",
		"module extraction requires an exact match",
		"x64 linker rejects mixed attested variants",
		"external-object attestations stay opaque",
		"native build target owns the sealed selection",
		"derived options refresh through the sealed selection",
		"without losing Intel identity",
		"compiler-owned runtime, glue, entry, and embedded memory-provider objects",
		"opaque linked objects are not falsely stamped",
		"internal executable entry accepts the sealed selection end to end",
		"reports its exact BuildStats variant",
		"keeps the public entry portable",
		"sealed feature proof",
		"sealed full-profile proof",
		"binds Intel identity, signature, AVX evidence",
		"host guards reject mutated profiles",
		"validated profile copies, codegen policy, and artifact handoff own independent feature slices",
		"validated profile, policy, receipt, and artifact-handoff boundaries deep-copy feature slices",
		"snapshot revalidation",
		"strict canonical v1 snapshot format",
		"rejects oversized, non-canonical, or internally contradictory CPUID evidence",
		("bounded parser rejects non-canonical JSON and impossible leaf, XCR0, " +
			"XSAVE, AVX, or AVX2 combinations"),
		"OSXSAVE snapshots without mandatory x87 XCR0 state fail closed",
		"OSXSAVE without mandatory x87 XCR0 state",
		"captured-host receipt binds one raw snapshot to its resolved profile",
		"revalidates its stored exact raw-snapshot SHA-256",
		"ignored CPUID-bit drift cannot silently change the receipt",
		"copied canonical durable evidence",
		"canonical durable evidence plus its SHA-256 identity",
		"single-capture receipt exposes copied raw snapshot, resolved profile",
		"current-host artifact validators consume that receipt",
		"bound Intel full-build entry postvalidates the output through its sealed pair",
		"reports host-receipt and artifact SHA-256 values in BuildStats",
		"portable builds leave them empty",
		"receipt-aware selection and host guards preserve that evidence",
		"selection construction and compatibility guards accept the receipt",
		"never choose an ISA tier implicitly",
		"opaque bound selection proof covers target, cache discriminator, and receipt identity",
		"rejects selection or receipt replacement",
		"routes artifact guards through that sealed pair",
		"strict artifact resolver uses an exact manifest requirement",
		"conservatively falls back to the canonical Intel variant",
		"without host-maximum selection or dispatch",
		"self-describing handoff binds the host receipt without reconstructing codegen authority",
		"self-describing sealed handoff that requires a 64-bit x64 register target",
		"rejects cross-target Intel variant claims",
		"rejects portable, explicit, tampered, non-canonical, or under-tier inputs",
		"current-host forms capture one fresh receipt and return it without execution",
		("canonical Intel compatibility receipt binds target, variant, " +
			"artifact ISA requirement, compiler, " +
			"artifact, manifest, and host-snapshot digests"),
		"without raw CPUID data",
		"strict 4 KiB parser and exact-file atomic writer",
		"audit evidence rather than execution authority",
		"bound builds write it while portable builds do not",
		("three-file compatibility handoff binds exact artifact bytes, manifest, " +
			"receipt, and host evidence"),
		("captured-host and single-capture current-host loaders reject drift " +
			"without execution"),
		"later path mutation cannot change sealed bytes",
		"bound builds postvalidate the persisted receipt",
		("canonical durable snapshot bytes rehydrate the sealed host receipt " +
			"without a host probe"),
		("bounded regular non-symlink snapshot-file validation rejects format, " +
			"indirection, or fingerprint drift"),
		"raw snapshot persistence remains explicit and never automatic",
		"mode-0600 atomic writer that rejects symlink parents or outputs",
		"verifies a shared-reader fingerprint",
		("canonical Intel tier/variant round trips use the same sealed codegen " +
			"feature path"),
		"instead of duplicated wire strings",
		"canonical parser maps each exact wire value to its typed requirement",
		"minimum Intel tier",
		"drift test binds TOBJ names to that typed contract",
		"profile plus artifact guards share one Intel tier order",
		"source audit rejects direct VEX or EVEX prefix emission",
		"atomic emitISA helper updates the ledger and emits bytes together",
		"outside that typed helper or with the wrong file or tier",
		"sealed native-link requirement derived from the typed entry-stub ledger",
		"explicit executable-format boundary",
		"combines every object",
		"linker requirement must fit the sealed codegen variant before linking",
		"registry test requires every executable backend to provide the contract",
		"compatibility receipts require a 64-bit x64 register target",
		"reject cross-target Intel variant claims",
		"host compatibility guard",
		"binds BuildStats attestation to the selection",
		"requires exact BuildStats/selection identity",
		"rejects an under-tier fresh Intel profile",
		"strict canonical manifest persists target, variant",
		"binds canonical Intel variants to 64-bit x64-register targets",
		"across manifest, cache, module-plan, and linker boundaries",
		"rejects malformed or cross-target Intel variant claims before a host guard",
		"executable SHA-256",
		"rejects JSON/schema or artifact tampering",
		"rejects compiler-version drift",
		"sealed file handoff",
		"regular non-symlink files",
		"bounds the artifact at 256 MiB and sidecar at 4 KiB",
		"explicit 256 MiB artifact and 4 KiB sidecar bounds",
		"derived sibling manifest",
		"copies of the exact digest-covered bytes and host evidence",
		"not a path-based execution claim",
		"internal explicit builds atomically persist the sidecar",
		"report its path",
		"public portable builds do not write it",
		"current-host validator captures and returns fresh Intel CPUID evidence",
		"does not execute or dispatch the artifact",
		"explicit feature evidence cannot",
		"macOS and Windows",
	} {
		if !strings.Contains(
			targetCPU.Reason+" "+targetCPU.Evidence+" "+targetCPU.Boundary,
			want,
		) {
			t.Fatalf(
				"target_cpu_feature_detection row missing %q: %#v",
				want,
				targetCPU,
			)
		}
	}
	for _, want := range []string{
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
	} {
		if !containsString(targetCPU.RequiredFacts, want) {
			t.Fatalf(
				"target_cpu_feature_detection row missing required fact %q: %#v",
				want,
				targetCPU,
			)
		}
	}

	lto := byID[PGOLTOTargetCPULTOIncrementalModuleSummary]
	if lto.Status != PGOLTOTargetCPUImplementedNarrow {
		t.Fatalf(
			"lto_incremental_module_summary row = %#v, want implemented_narrow",
			lto,
		)
	}
	if lto.OptimizerInput || lto.ChangesSafeSemantics {
		t.Fatalf(
			"lto_incremental_module_summary must not enable optimizer input or semantic change: %#v",
			lto,
		)
	}
	if len(lto.MissingFacts) != 0 {
		t.Fatalf(
			"lto_incremental_module_summary row has missing facts after foundation evidence: %#v",
			lto,
		)
	}
	for _, want := range []string{
		"tetra.incremental.module_summary.v1",
		"dependency hash contract",
		"cross-module validation",
		"non-consumer boundary",
		"no LTO optimizer",
	} {
		if !strings.Contains(lto.Reason+" "+lto.Evidence+" "+lto.Boundary, want) {
			t.Fatalf("lto_incremental_module_summary row missing %q: %#v", want, lto)
		}
	}
	for _, want := range []string{
		"module_summary_schema",
		"dependency_hash_contract",
		"cross_module_validation_row",
		"incremental_cache_negative_tests",
		"non_consumer_boundary",
	} {
		if !containsString(lto.RequiredFacts, want) {
			t.Fatalf(
				"lto_incremental_module_summary row missing required fact %q: %#v",
				want,
				lto,
			)
		}
	}

	safe := byID[PGOLTOTargetCPUSafeSemanticsFlags]
	if safe.Status != PGOLTOTargetCPUImplementedNarrow {
		t.Fatalf("safe semantics row = %#v, want implemented_narrow guard", safe)
	}
	if safe.OptimizerInput || safe.ChangesSafeSemantics {
		t.Fatalf(
			"safe semantics guard must not enable optimizer input or semantic change: %#v",
			safe,
		)
	}
	if !containsString(safe.RequiredFacts, "validators_reject_fake_claims") {
		t.Fatalf(
			"safe semantics row missing validators_reject_fake_claims fact: %#v",
			safe,
		)
	}
	for _, want := range []string{
		"no public BuildOptions flag",
		"profile parsing is evidence-only",
		"no optimizer pass consumes profile",
		"safe-program semantics unchanged",
	} {
		if !strings.Contains(safe.Reason+" "+safe.Evidence+" "+safe.Boundary, want) {
			t.Fatalf("safe semantics row missing %q: %#v", want, safe)
		}
	}
}

func TestPGOLTOTargetCPUSafeSemanticsClosureProvesFinalP17Row(t *testing.T) {
	closure, err := PGOLTOTargetCPUSafeSemanticsClosure()
	if err != nil {
		t.Fatalf("PGOLTOTargetCPUSafeSemanticsClosure: %v", err)
	}
	if closure.SchemaVersion != "tetra.optimizer.pgo_lto_target_cpu.safe_semantics_closure.v1" {
		t.Fatalf("closure schema = %q", closure.SchemaVersion)
	}
	if closure.Status != PGOLTOTargetCPUImplementedNarrow {
		t.Fatalf(
			"closure status = %q, want %q",
			closure.Status,
			PGOLTOTargetCPUImplementedNarrow,
		)
	}
	if closure.ChangesSafeSemantics {
		t.Fatalf("closure must not change safe semantics: %#v", closure)
	}
	if closure.PublicSemanticFlagCount != 0 {
		t.Fatalf(
			"public semantic flag count = %d, want 0",
			closure.PublicSemanticFlagCount,
		)
	}
	for _, want := range []PGOLTOTargetCPUID{
		PGOLTOTargetCPUProfileCollectionFormat,
		PGOLTOTargetCPUPGOOptimizerInput,
		PGOLTOTargetCPUTargetCPUFeatureDetection,
		PGOLTOTargetCPULTOIncrementalModuleSummary,
		PGOLTOTargetCPUSafeSemanticsFlags,
	} {
		if !containsP17RowID(closure.CompletedRows, want) {
			t.Fatalf(
				"closure missing completed row %s: %#v",
				want,
				closure.CompletedRows,
			)
		}
	}
	for _, want := range []string{
		"public_build_options_semantic_flag_rejected",
		"profile_guided_rewrite_policy_rejected",
		"target_specific_optimization_evidence_rejected",
		"lto_codegen_consumer_rejected",
		"lto_linker_consumer_rejected",
		"coverage_validator_rejects_fake_claims",
	} {
		if !containsString(closure.RejectedUnsafeClaims, want) {
			t.Fatalf(
				"closure missing rejected unsafe claim %q: %#v",
				want,
				closure.RejectedUnsafeClaims,
			)
		}
	}
	for _, want := range []string{
		"compiler/opt/passes/opt_core.go::ValidatePGOLTOTargetCPUSafeSemanticsClosure",
		"compiler/driver/compiler_suite_test.go::TestBuildOptionsExposeNoBackendSemanticMode",
		("compiler/opt/passes/opt_suite_test.go::" +
			"TestManagerRejectsProfileGuidedRewritePolicyUntilValidationE" +
			"xists"),
		("compiler/driver/cache/lto_summary_test.go::" +
			"TestIncrementalModuleSummaryV1RecordsDependencyHashContractA" +
			"ndRejectsConsumers"),
	} {
		if !containsString(closure.Evidence, want) {
			t.Fatalf("closure missing evidence %q: %#v", want, closure.Evidence)
		}
	}
	if !strings.Contains(
		closure.Boundary,
		"no PGO/profile/LTO/target-cpu public flag changes safe-program semantics",
	) {
		t.Fatalf(
			"closure boundary missing safe-semantics non-claim: %q",
			closure.Boundary,
		)
	}
}

func TestPGOLTOTargetCPUSafeSemanticsClosureRejectsFakeClaims(t *testing.T) {
	report, err := PGOLTOTargetCPUCoverage()
	if err != nil {
		t.Fatalf("PGOLTOTargetCPUCoverage: %v", err)
	}
	if err := ValidatePGOLTOTargetCPUSafeSemanticsClosure(report); err != nil {
		t.Fatalf("valid P17.4 coverage rejected: %v", err)
	}

	for name, tc := range map[string]struct {
		mutate func(PGOLTOTargetCPUCoverageReport) PGOLTOTargetCPUCoverageReport
		want   string
	}{
		"semantic change": {
			mutate: func(r PGOLTOTargetCPUCoverageReport) PGOLTOTargetCPUCoverageReport {
				return mutateP17Row(r, PGOLTOTargetCPUPGOOptimizerInput, func(row *PGOLTOTargetCPUCoverageRow) {
					row.ChangesSafeSemantics = true
				})
			},
			want: "changes safe semantics",
		},
		"incomplete row": {
			mutate: func(r PGOLTOTargetCPUCoverageReport) PGOLTOTargetCPUCoverageReport {
				return mutateP17Row(
					r,
					PGOLTOTargetCPUTargetCPUFeatureDetection,
					func(row *PGOLTOTargetCPUCoverageRow) {
						row.Status = PGOLTOTargetCPUNotYetCovered
					},
				)
			},
			want: "not complete",
		},
		"missing fact": {
			mutate: func(r PGOLTOTargetCPUCoverageReport) PGOLTOTargetCPUCoverageReport {
				return mutateP17Row(
					r,
					PGOLTOTargetCPULTOIncrementalModuleSummary,
					func(row *PGOLTOTargetCPUCoverageRow) {
						row.MissingFacts = []string{"non_consumer_boundary"}
					},
				)
			},
			want: "missing facts",
		},
		"profile format optimizer input": {
			mutate: func(r PGOLTOTargetCPUCoverageReport) PGOLTOTargetCPUCoverageReport {
				return mutateP17Row(
					r,
					PGOLTOTargetCPUProfileCollectionFormat,
					func(row *PGOLTOTargetCPUCoverageRow) {
						row.OptimizerInput = true
					},
				)
			},
			want: "profile collection format",
		},
		"lto optimizer input": {
			mutate: func(r PGOLTOTargetCPUCoverageReport) PGOLTOTargetCPUCoverageReport {
				return mutateP17Row(
					r,
					PGOLTOTargetCPULTOIncrementalModuleSummary,
					func(row *PGOLTOTargetCPUCoverageRow) {
						row.OptimizerInput = true
					},
				)
			},
			want: "LTO/incremental module summary",
		},
		"safe truth fact missing": {
			mutate: func(r PGOLTOTargetCPUCoverageReport) PGOLTOTargetCPUCoverageReport {
				return mutateP17Row(
					r,
					PGOLTOTargetCPUSafeSemanticsFlags,
					func(row *PGOLTOTargetCPUCoverageRow) {
						row.RequiredFacts = removeString(row.RequiredFacts, "safe_program_truth_preserved")
					},
				)
			},
			want: "safe_program_truth_preserved",
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := ValidatePGOLTOTargetCPUSafeSemanticsClosure(tc.mutate(report))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf(
					"ValidatePGOLTOTargetCPUSafeSemanticsClosure error = %v, want %q",
					err,
					tc.want,
				)
			}
		})
	}
}

func TestProfileCollectionFormatV1RoundTripsAndRejectsUnsafeDrift(t *testing.T) {
	profile := ProfileCollection{
		SchemaVersion: ProfileCollectionSchemaVersion,
		ProgramHash:   "sha256:abc123",
		TargetTriple:  "linux-x64",
		Functions: []ProfileFunction{
			{
				ID:         "fn:z",
				Name:       "main",
				EntryCount: 8,
				Counters: []ProfileCounter{
					{Kind: "edge", Name: "return", Count: 1},
					{Kind: "edge", Name: "loop", Count: 5},
				},
			},
			{
				ID:         "fn:a",
				Name:       "helper",
				EntryCount: 3,
				Counters: []ProfileCounter{
					{Kind: "block", Name: "entry", Count: 3},
				},
			},
		},
	}

	encoded, err := MarshalProfileCollection(profile)
	if err != nil {
		t.Fatalf("MarshalProfileCollection: %v", err)
	}
	const wantJSON = ("{\"schema_version\":\"tetra.optimizer.profile.v1\"," +
		"\"program_hash\":\"sha256:abc123\",\"target_triple\":\"linux-x64\"," +
		"\"functions\":[{\"id\":\"fn:a\",\"name\":\"helper\",\"entry_count\":3," +
		"\"counters\":[{\"kind\":\"block\",\"name\":\"entry\",\"count\":3}]}," +
		"{\"id\":\"fn:z\",\"name\":\"main\",\"entry_count\":8,\"counters\":" +
		"[{\"kind\":\"edge\",\"name\":\"loop\",\"count\":5},{\"kind\":\"edge\"," +
		"\"name\":\"return\",\"count\":1}]}]}")
	if string(encoded) != wantJSON {
		t.Fatalf("canonical profile JSON:\n got %s\nwant %s", string(encoded), wantJSON)
	}
	decoded, err := ParseProfileCollection(encoded)
	if err != nil {
		t.Fatalf("ParseProfileCollection: %v", err)
	}
	reencoded, err := MarshalProfileCollection(decoded)
	if err != nil {
		t.Fatalf("MarshalProfileCollection(decoded): %v", err)
	}
	if string(reencoded) != wantJSON {
		t.Fatalf(
			"round-trip profile JSON:\n got %s\nwant %s",
			string(reencoded),
			wantJSON,
		)
	}

	for name, raw := range map[string][]byte{
		"wrong schema": []byte(("{\"schema_version\":\"tetra.optimizer.profile.v2\"," +
			"\"program_hash\":\"sha256:abc123\",\"target_triple\":\"linux-x64\"," +
			"\"functions\":[{\"id\":\"fn:a\",\"name\":\"helper\",\"entry_count\":1}]}")),
		"duplicate id": []byte(("{\"schema_version\":\"tetra.optimizer.profile.v1\"," +
			"\"program_hash\":\"sha256:abc123\",\"target_triple\":\"linux-x64\"," +
			"\"functions\":[{\"id\":\"fn:a\",\"name\":\"helper\",\"entry_count\":1}," +
			"{\"id\":\"fn:a\",\"name\":\"other\",\"entry_count\":1}]}")),
		"duplicate name": []byte(("{\"schema_version\":\"tetra.optimizer.profile.v1\"," +
			"\"program_hash\":\"sha256:abc123\",\"target_triple\":\"linux-x64\"," +
			"\"functions\":[{\"id\":\"fn:a\",\"name\":\"helper\",\"entry_count\":1}," +
			"{\"id\":\"fn:b\",\"name\":\"helper\",\"entry_count\":1}]}")),
		"negative counter": []byte(("{\"schema_version\":\"tetra.optimizer.profile.v1\"," +
			"\"program_hash\":\"sha256:abc123\",\"target_triple\":\"linux-x64\"," +
			"\"functions\":[{\"id\":\"fn:a\",\"name\":\"helper\",\"entry_count\":1," +
			"\"counters\":[{\"kind\":\"edge\",\"name\":\"loop\",\"count\":-1}]}]}")),
	} {
		if _, err := ParseProfileCollection(raw); err == nil {
			t.Fatalf("%s: ParseProfileCollection succeeded, want rejection", name)
		}
	}
}

func containsP17RowID(values []PGOLTOTargetCPUID, want PGOLTOTargetCPUID) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func mutateP17Row(
	report PGOLTOTargetCPUCoverageReport,
	id PGOLTOTargetCPUID,
	mutate func(*PGOLTOTargetCPUCoverageRow),
) PGOLTOTargetCPUCoverageReport {
	out := PGOLTOTargetCPUCoverageReport{
		SchemaVersion: report.SchemaVersion,
		Rows:          append([]PGOLTOTargetCPUCoverageRow(nil), report.Rows...),
		NonClaims:     append([]string(nil), report.NonClaims...),
	}
	for i := range out.Rows {
		out.Rows[i].RequiredFacts = append([]string(nil), out.Rows[i].RequiredFacts...)
		out.Rows[i].MissingFacts = append([]string(nil), out.Rows[i].MissingFacts...)
		if out.Rows[i].ID == id {
			mutate(&out.Rows[i])
		}
	}
	return out
}

func removeString(values []string, remove string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != remove {
			out = append(out, value)
		}
	}
	return out
}
