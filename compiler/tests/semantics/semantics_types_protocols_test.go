package compiler_test

import (
	"strings"
	"testing"
	compiler "tetra_language/compiler"
)

func TestFeatureRegistryCoversReleaseStatusesAndKeyBoundaries(t *testing.T) {
	t.Parallel()
	features := compiler.FeatureRegistry()
	if len(features) == 0 {
		t.Fatal("FeatureRegistry returned no entries")
	}
	seenStatus := map[compiler.FeatureStatus]bool{}
	seenID := map[string]compiler.FeatureStatus{}
	seenFeature := map[string]compiler.FeatureInfo{}
	for _, feature := range features {
		if feature.ID == "" || feature.Name == "" || feature.Scope == "" ||
			feature.Stability == "" {
			t.Fatalf("feature has missing required metadata: %#v", feature)
		}
		if _, exists := seenID[feature.ID]; exists {
			t.Fatalf("duplicate feature ID %s", feature.ID)
		}
		seenID[feature.ID] = feature.Status
		seenFeature[feature.ID] = feature
		seenStatus[feature.Status] = true
		if feature.Status == compiler.FeatureStatusCurrent && feature.Since == "" {
			t.Fatalf("current feature %s missing since", feature.ID)
		}
		if len(feature.Docs) == 0 {
			t.Fatalf("feature %s missing docs", feature.ID)
		}
	}
	for _, status := range []compiler.FeatureStatus{
		compiler.FeatureStatusCurrent,
		compiler.FeatureStatusPlanned,
		compiler.FeatureStatusPostV1,
	} {
		if !seenStatus[status] {
			t.Fatalf("feature registry missing status %s", status)
		}
	}
	for id, wantStatus := range map[string]compiler.FeatureStatus{
		"cli.core":                                compiler.FeatureStatusCurrent,
		"targets.wasm-artifact-preflight":         compiler.FeatureStatusCurrent,
		"language.generics-mvp":                   compiler.FeatureStatusCurrent,
		"language.layout-abi-policy":              compiler.FeatureStatusCurrent,
		"compiler.abi-verification":               compiler.FeatureStatusCurrent,
		"compiler.feature-surface-audit":          compiler.FeatureStatusCurrent,
		"compiler.first-class-callables-v1":       compiler.FeatureStatusCurrent,
		"compiler.protocol-trait-object-decision": compiler.FeatureStatusCurrent,
		"compiler.verified-track":                 compiler.FeatureStatusCurrent,
		"language.protocol-conformance-mvp":       compiler.FeatureStatusCurrent,
		"language.callable-mvp":                   compiler.FeatureStatusCurrent,
		"language.callable-level1":                compiler.FeatureStatusCurrent,
		"stdlib.core-current":                     compiler.FeatureStatusCurrent,
		"stdlib.experimental-mirrors":             compiler.FeatureStatusCurrent,
		"language.enum-payload-match":             compiler.FeatureStatusCurrent,
		"language.protocol-bound-generics-static": compiler.FeatureStatusCurrent,
		"safety.effects-mvp":                      compiler.FeatureStatusCurrent,
		"safety.capabilities-mvp":                 compiler.FeatureStatusCurrent,
		"safety.privacy-consent-mvp":              compiler.FeatureStatusCurrent,
		"safety.budget-mvp":                       compiler.FeatureStatusCurrent,
		"safety.production-core":                  compiler.FeatureStatusCurrent,
		"language.ownership-markers-mvp":          compiler.FeatureStatusCurrent,
		"language.resource-lifetime-mvp":          compiler.FeatureStatusCurrent,
		"actors.task-transfer-safety":             compiler.FeatureStatusCurrent,
		"language.lifetime-ssa":                   compiler.FeatureStatusCurrent,
		"language.callable-level2":                compiler.FeatureStatusCurrent,
		"wasm.runtime-execution":                  compiler.FeatureStatusCurrent,
		"ui.toolkit-core":                         compiler.FeatureStatusCurrent,
		"actors.distributed-runtime":              compiler.FeatureStatusCurrent,
		"eco.distributed-network":                 compiler.FeatureStatusPostV1,
		"ui.native-runtime":                       compiler.FeatureStatusCurrent,
		"ui.platform-runtime":                     compiler.FeatureStatusExperimental,
		"language.full-first-class-callables":     compiler.FeatureStatusCurrent,
	} {
		if gotStatus := seenID[id]; gotStatus != wantStatus {
			t.Fatalf("feature %s status = %q, want %q", id, gotStatus, wantStatus)
		}
	}
	genericsMVP := seenFeature["language.generics-mvp"]
	for _, want := range []string{
		"statically monomorphized",
		"tiny generic identity/wrapper",
		"no runtime generic values or dynamic dispatch",
		"generic structs",
		"future/post-v1",
	} {
		if !strings.Contains(genericsMVP.Scope+" "+genericsMVP.Stability, want) {
			t.Fatalf("generics MVP feature missing %q boundary: %#v", want, genericsMVP)
		}
	}
	safetyProductionCore := seenFeature["safety.production-core"]
	if !strings.Contains(
		safetyProductionCore.Scope+" "+safetyProductionCore.Stability,
		"memory cost model",
	) {
		t.Fatalf(
			"safety production core missing memory cost model boundary: %#v",
			safetyProductionCore,
		)
	}
	if !strings.Contains(
		safetyProductionCore.Scope+" "+safetyProductionCore.Stability,
		"memory fuzz oracle",
	) {
		t.Fatalf(
			"safety production core missing memory fuzz oracle boundary: %#v",
			safetyProductionCore,
		)
	}
	if !strings.Contains(
		safetyProductionCore.Scope+" "+safetyProductionCore.Stability,
		"memory production final audit",
	) {
		t.Fatalf(
			"safety production core missing memory production final audit boundary: %#v",
			safetyProductionCore,
		)
	}
	hasMemoryCostModelDoc := false
	hasMemoryFuzzOracleDoc := false
	hasMemoryProductionFinalDoc := false
	hasMemoryProductionArtifactMapDoc := false
	hasMemoryProductionNonclaimsDoc := false
	for _, doc := range safetyProductionCore.Docs {
		hasMemoryCostModelDoc = hasMemoryCostModelDoc ||
			doc == "docs/design/memory/memory_cost_model.md"
		hasMemoryFuzzOracleDoc = hasMemoryFuzzOracleDoc ||
			doc == "docs/audits/memory/islands/memory-fuzz-oracle-v1.md"
		hasMemoryProductionFinalDoc = hasMemoryProductionFinalDoc ||
			doc == "docs/audits/memory/production/memory-production-core-v1-final.md"
		hasMemoryProductionArtifactMapDoc = hasMemoryProductionArtifactMapDoc ||
			doc == "docs/audits/memory/production/memory-production-core-v1-artifact-map.md"
		hasMemoryProductionNonclaimsDoc = hasMemoryProductionNonclaimsDoc ||
			doc == "docs/audits/memory/production/memory-production-core-v1-nonclaims.md"
	}
	if !hasMemoryCostModelDoc {
		t.Fatalf(
			"safety production core missing memory cost model doc: %#v",
			safetyProductionCore,
		)
	}
	if !hasMemoryFuzzOracleDoc {
		t.Fatalf(
			"safety production core missing memory fuzz oracle doc: %#v",
			safetyProductionCore,
		)
	}
	if !hasMemoryProductionFinalDoc || !hasMemoryProductionArtifactMapDoc ||
		!hasMemoryProductionNonclaimsDoc {
		t.Fatalf(
			"safety production core missing MPC-16 final audit docs: %#v",
			safetyProductionCore,
		)
	}
	layoutABI := seenFeature["language.layout-abi-policy"]
	for _, want := range []string{
		"default structs",
		"do not promise C layout",
		"repr(C)",
		"ABI-locked",
		"unavailable for repr(C)",
		"default layout freedom v1",
		"p21.0_default_layout_freedom_v1",
		".layout.json schema_version 2",
		"compiler_owned_default",
		"abi_locked_repr_c",
		"exported_ffi_explicit_repr_c",
		(("public ABI/exported FFI " +
			"aggregate boundaries require ") +
			"explicit repr(C)"),
		"field_reordering",
		"padding_removal",
		"hot_cold_splitting",
		"scalar_replacement",
		"aos_to_soa",
		"no field reordering",
		"performance change",
		"runtime behavior change",
	} {
		if !strings.Contains(layoutABI.Scope+" "+layoutABI.Stability, want) {
			t.Fatalf(
				"layout/ABI policy feature missing %q boundary: %#v",
				want,
				layoutABI,
			)
		}
	}
	hasLayoutAuditDoc := false
	for _, doc := range layoutABI.Docs {
		hasLayoutAuditDoc = hasLayoutAuditDoc ||
			doc == "docs/audits/compiler/language/default-layout-freedom-v1.md"
	}
	if !hasLayoutAuditDoc {
		t.Fatalf("layout/ABI policy feature missing P21.0 audit doc: %#v", layoutABI)
	}
	abiVerification := seenFeature["compiler.abi-verification"]
	for _, want := range []string{
		"ABI verification v1",
		"tetra.abi.verification.v1",
		"p21.1_abi_verification",
		"linux-x64 SysV",
		"linux-x86 i386 SysV",
		"linux-x32 x32 SysV",
		"macos-x64 SysV",
		"windows-x64 Win64",
		"wasm32-wasi",
		"wasm32-web",
		"abi_test_corpus",
		"struct_enum_slice_string_return_validation",
		"call_boundary_validation",
		"ffi_repr_c_tests",
		"compiler-owned i32 slot ABI metadata",
		"IRCall arg/return slot matching",
		"no runtime execution claim",
		"no C ABI claim for default structs",
		"no native C aggregate ABI claim for wasm targets",
		"no performance claim",
		"no safe-program semantics change",
	} {
		if !strings.Contains(
			abiVerification.Scope+" "+abiVerification.Stability,
			want,
		) {
			t.Fatalf(
				"ABI verification feature missing %q boundary: %#v",
				want,
				abiVerification,
			)
		}
	}
	hasABIAuditDoc := false
	for _, doc := range abiVerification.Docs {
		hasABIAuditDoc = hasABIAuditDoc ||
			doc == "docs/audits/compiler/backend/abi-verification-v1.md"
	}
	if !hasABIAuditDoc {
		t.Fatalf(
			"ABI verification feature missing P21.1 audit doc: %#v",
			abiVerification,
		)
	}
	featureSurfaceAudit := seenFeature["compiler.feature-surface-audit"]
	for _, want := range []string{
		"full feature surface audit",
		"tetra.language.feature_surface_audit.v1",
		"p22.0_full_feature_surface_audit",
		"first-class callables",
		"closures",
		"protocols/trait objects",
		"runtime generics",
		"advanced enums/pattern matching",
		"async typed errors",
		"structured concurrency",
		"modules/packages",
		"macros/metaprogramming",
		"UI/surface",
		"Eco/capsules",
		"FeatureRegistry statuses",
		"same-branch evidence",
		"no full v1 language guarantee",
		"runtime generic values",
		"trait objects",
		"runtime protocol values",
		"macro/metaprogramming system",
		"full structured concurrency",
		"cross-platform production UI runtime",
		"distributed EcoNet",
		"proof-carrying capsules",
		"performance claim",
		"runtime behavior change",
		"safe-program semantics change",
	} {
		if !strings.Contains(
			featureSurfaceAudit.Scope+" "+featureSurfaceAudit.Stability,
			want,
		) {
			t.Fatalf(
				"feature surface audit missing %q boundary: %#v",
				want,
				featureSurfaceAudit,
			)
		}
	}
	hasFeatureSurfaceAuditDoc := false
	for _, doc := range featureSurfaceAudit.Docs {
		hasFeatureSurfaceAuditDoc = hasFeatureSurfaceAuditDoc ||
			doc == "docs/audits/compiler/language/full-feature-surface-audit-v1.md"
	}
	if !hasFeatureSurfaceAuditDoc {
		t.Fatalf(
			"feature surface audit missing P22.0 audit doc: %#v",
			featureSurfaceAudit,
		)
	}
	firstClassCallableEvidence := seenFeature["compiler.first-class-callables-v1"]
	for _, want := range []string{
		"first-class callables v1",
		"tetra.language.first_class_callables.v1",
		"p22.1_first_class_callables_v1",
		"bounded fnptr fast path",
		"fat callable handle",
		"capture safety classifier",
		"mutable capture escape diagnostics",
		"resource/thread escape diagnostics",
		"fixed ABI width",
		"cross-module interface metadata",
		"storage/callback paths",
		"one-capture 9-slot fnptr",
		"without heap environment allocation",
		"nine-capture fixed 4-slot handle",
		"IRAllocBytes",
		"IRMemWritePtrOffset",
		"IRMemReadPtrOffset",
		"ArgSlots 10 RetSlots 1",
		"generated .t4i metadata",
		"ReturnFunctionHandleValue",
		"heap escape kind",
		"ReturnSlots = 4",
		"no variable-width callable ABI",
		"exploding return slots",
		"mutable by-reference capture support",
		"pointer/resource capture support",
		"thread-boundary callable transfer",
		"runtime generic callable polymorphism",
		"dynamic callable dispatch",
		"unsafe lifetime relaxation",
		"performance claim",
		"runtime behavior change",
		"safe-program semantics change",
	} {
		if !strings.Contains(
			firstClassCallableEvidence.Scope+" "+firstClassCallableEvidence.Stability,
			want,
		) {
			t.Fatalf(
				"first-class callable evidence feature missing %q boundary: %#v",
				want,
				firstClassCallableEvidence,
			)
		}
	}
	hasFirstClassCallableAuditDoc := false
	for _, doc := range firstClassCallableEvidence.Docs {
		hasFirstClassCallableAuditDoc = hasFirstClassCallableAuditDoc ||
			doc == "docs/audits/compiler/language/first-class-callables-v1.md"
	}
	if !hasFirstClassCallableAuditDoc {
		t.Fatalf(
			"first-class callable evidence missing P22.1 audit doc: %#v",
			firstClassCallableEvidence,
		)
	}
	protocolTraitDecision := seenFeature["compiler.protocol-trait-object-decision"]
	for _, want := range []string{
		"protocol / trait object decision",
		"tetra.language.protocol_trait_object_decision.v1",
		"p22.2_protocol_trait_object_decision",
		"keep_static_conformance_only",
		"static conformance fast path",
		"static protocol-bound generics",
		"runtime existential decision",
		"explicit dynamic-dispatch gate",
		"specialization static abstraction",
		"witness-table boundary",
		"trait-object boundary",
		"registry/docs alignment",
		"Vec2.draw IRCall",
		"id__T_Vec2 direct call",
		"unknown type 'Drawable'",
		"generic-bound requirement-call rejection",
		"P17/P21 known-direct specialization evidence",
		"runtime protocol values",
		"trait objects",
		"witness tables",
		"dynamic dispatch",
		"conformance-table lookup",
		"runtime existential ABI",
		"broad protocol specialization",
		"performance",
		"runtime behavior change",
		"safe-program semantics change",
	} {
		if !strings.Contains(
			protocolTraitDecision.Scope+" "+protocolTraitDecision.Stability,
			want,
		) {
			t.Fatalf(
				"protocol/trait decision feature missing %q boundary: %#v",
				want,
				protocolTraitDecision,
			)
		}
	}
	hasProtocolTraitDecisionDoc := false
	for _, doc := range protocolTraitDecision.Docs {
		hasProtocolTraitDecisionDoc = hasProtocolTraitDecisionDoc ||
			doc == "docs/audits/compiler/language/protocol-trait-object-decision-v1.md"
	}
	if !hasProtocolTraitDecisionDoc {
		t.Fatalf(
			"protocol/trait decision missing P22.2 audit doc: %#v",
			protocolTraitDecision,
		)
	}
	verifiedTrack := seenFeature["compiler.verified-track"]
	for _, want := range []string{
		"differential scalar-i32",
		"source interpreter",
		"stack backend",
		"register backend",
		"optimized backend",
		"optimizer pass contract v1",
		"input/output verifier evidence",
		("proof preservation or " +
			"invalidation rules"),
		"translation validation hooks",
		"stable report rows",
		"negative-test markers",
		"optimizer core coverage v1",
		"bounded evidence-backed P17.1 closure",
		(("narrow safe const-" +
			"denominator div_i32/mod_i32 constant ") +
			"folding plus same-local comparison algebraic simplification"),
		"narrow SCCP constant-condition",
		(("known-local and stored " +
			"safe unary neg_i32 plus safe ") +
			"constant-expression facts including safe const-denominator " +
			"div_i32/mod_i32"),
		("constant unary neg_i32 and binary-expression branch folding " +
			"including safe const-denominator div_i32/mod_i32 with unary " +
			"min-int and denominator 0 and -1 rejected"),
		(("immediate and forward-terminated " +
			"single-predecessor label ") +
			"propagation plus folded zero-branch target propagation for " +
			"labels with one incoming edge and no fallthrough predecessor"),
		(("folded nonzero-branch " +
			"fallthrough propagation through ") +
			"immediate labels with no explicit incoming branch/jump edges"),
		(("dynamic load-local zero-" +
			"target and nonzero-fallthrough path ") +
			"facts"),
		"fallthrough-predecessor rejection",
		("explicit-incoming fallthrough-label " +
			"rejection"),
		"fallthrough pruning",
		(("narrow Stack IR " +
			"adjacent and stack-neutral separated ") +
			"single-assignment mem2reg temp promotion"),
		(("bounded comparison-expression, safe " +
			"const unary neg_i32, ") +
			"safe known-local unary neg_i32, safe const " +
			"add_i32/sub_i32/mul_i32 arithmetic, safe known-local " +
			"add_i32/sub_i32/mul_i32 arithmetic, safe const-denominator " +
			"div_i32/mod_i32 producer temps, and safe known-local " +
			"div_i32/mod_i32 producer temps"),
		(("unary min-int, arithmetic overflow, source-local " +
			"mutation, ") +
			"and denominator 0 and -1 rejected"),
		("bounded DCE for simple dead local stores, non-trapping " +
			"comparison-expression stores, safe known-local unary " +
			"neg_i32 stores, safe known-local add_i32/sub_i32/mul_i32 " +
			"stores, safe const-denominator div_i32/mod_i32 stores, and " +
			"safe known-local div_i32/mod_i32 stores"),
		(("narrow exact/commutative/mirrored-" +
			"comparison local-load, ") +
			"local-load/constant, unary local neg_i32, safe known-local " +
			"unary neg_i32 value, safe known-local " +
			"add_i32/sub_i32/mul_i32 value, safe known-local cmp_*_i32 " +
			"value, safe known-local div_i32/mod_i32 value, and safe " +
			"const-denominator div_i32/mod_i32 CSE/GVN"),
		(("commutative add/mul/eq/ne and mirrored " +
			"lt/gt/le/ge operand ") +
			"canonicalization"),
		("narrow proof-tagged LICM pure invariant comparison, " +
			"add/sub/mul arithmetic, known-local add_i32/sub_i32/mul_i32 " +
			"left-or-right operand hoisting, known-local cmp_*_i32 " +
			"left-or-right operand hoisting, safe const-denominator " +
			"div_i32/mod_i32 hoisting, and safe known-local " +
			"div_i32/mod_i32 denominator hoisting"),
		"bounded hot-loop shape evidence",
		"scalar sum",
		"scalar constant-stride sum",
		"scalar sum-of-squares",
		("scalar product " +
			"reduction bounded to product *= index + 1"),
		"scalar branchy max reduction",
		("scalar affine sum with " +
			"compile-time scale and bias 1..127"),
		"scalar countdown",
		"proof-tagged slice sum",
		("proof-tagged slice " +
			"constant-stride sum"),
		"call-loop machine IR",
		"inlining specialization coverage v1",
		"P17.2 target rows",
		("monomorphized generic " +
			"identity/wrapper"),
		"small-pure inline-small-pure",
		"payload enum known-case match",
		"proven-some optional match",
		"sccp-constant-branch evidence",
		(("statically checked " +
			"protocol/conformance direct-call ") +
			"inline-small-pure evidence"),
		("statically resolved extension-call inline-small-pure " +
			"evidence"),
		"inlined/not_inlined report reasons",
		"8-instruction body cap",
		"constant_stack_store tag tracking",
		("known direct Stack IR " +
			"function symbol boundaries"),
		"protocol-bound requirement calls",
		"witness tables",
		"trait objects",
		"runtime protocol values",
		"conformance-table lookup",
		"vectorization coverage v1",
		"P17.3 initial target rows",
		("proof-tagged sum []i32 " +
			"candidate recognition"),
		"range-proof evidence",
		("noalias-not-required " +
			"read-only reduction evidence"),
		("safe unaligned i32x4 " +
			"vector backend lowering"),
		"vector-i32x4-slice-sum-plan",
		"linux-x64 native SIMD lowering",
		"scalar tail handling",
		"scalar-i32-slice-sum fallback",
		"translation/differential validation",
		("proof-tagged copy []u8 " +
			"vector backend lowering"),
		"vector-u8x16-copy-plan",
		"noalias required source/dest disjoint",
		"safe unaligned u8x16 load/store",
		"scalar-u8-copy fallback",
		("linux-x64 native SIMD " +
			"lowering for proof-tagged copy []u8"),
		(("copy []u8 translation/" +
			"differential validation against stack ") +
			"fallback"),
		("proof-tagged simple map over []i32 guarded vector backend " +
			"lowering"),
		"vector-i32x4-map-add-const-plan",
		("single mutable slice in-place noalias-" +
			"not-required evidence"),
		"safe unaligned i32x4 map load/store",
		"scalar-i32-map fallback",
		(("linux-x64 native SIMD " +
			"lowering for proof-tagged in-place ") +
			"add-constant-1 map []i32"),
		("map []i32 translation/differential validation against stack " +
			"fallback"),
		"proof-tagged in-place add-constant-1 linux-x64 native SIMD",
		("proof-tagged memset/" +
			"memcpy helper evidence"),
		"vector-u8x16-memset-zero-plan",
		("single mutable slice " +
			"zero-fill noalias-not-required evidence"),
		"safe unaligned u8x16 zero-store",
		"scalar-u8-memset-zero fallback",
		(("linux-x64 native SIMD " +
			"zero-fill lowering for proof-tagged ") +
			"memset_zero_u8"),
		("memset_zero_u8 translation/differential validation against " +
			"stack fallback"),
		"memcpy helper via copy []u8 evidence",
		"broader map-shape vectorization",
		"checked/no-proof copy",
		"overlapping copy",
		"checked/no-proof map",
		"arbitrary non-zero memset",
		"overlapping memcpy",
		"checked/no-proof helper",
		"libc/runtime helper lowering",
		"no broad SIMD auto-vectorization",
		"performance claim",
		"validation metadata",
		"sha256",
		("actor runtime " +
			"production-boundary audit v1"),
		("tetra.runtime.actor.prod" +
			"uction_boundary.v1"),
		"current actor runtime limits",
		"scheduler prototype features",
		"production runtime acceptance",
		"full claim blockers",
		("fake full production " +
			"actor runtime claim rejection"),
		("production multi-" +
			"threaded actor scheduling"),
		("non-Linux-x64 " +
			"distributed actor runtime targets"),
		"message-pool exhaustion/reclamation",
		("full cancellation and " +
			"structured concurrency"),
		"full race-safety proof",
		"production broker deployment evidence",
		"self-hosting gate",
		"formal core spec",
		"not a public backend selector",
		"full formal proof",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing %q boundary: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"PGO/LTO/target-cpu evidence v1",
		"tetra.optimizer.profile.v1",
		("canonical JSON profile " +
			"collection format"),
		("duplicate and negative " +
			"counter rejection"),
		("Options.ProfileInput " +
			"optimizer profile input API"),
		("profile_input_policy " +
			"pass-contract metadata"),
		"profile digest validation metadata",
		("translation validation " +
			"for profile-input foundation runs"),
		("profile-guided rewrite " +
			"policy rejection"),
		"profile parsing is evidence-only",
		("target-cpu feature " +
			"detection foundation"),
		("portable baseline " +
			"target-feature model"),
		"guarded codegen contract",
		"no target-specific rewrite",
		("LTO/incremental module " +
			"summary foundation"),
		"tetra.incremental.module_summary.v1",
		"dependency hash contract",
		"non-consumer boundary",
		("no LTO optimizer or " +
			"incremental speedup claim"),
		(("final safe-semantics " +
			"closure validator rejects fake ") +
			"semantic-changing coverage"),
		"target-specific optimization evidence",
		"LTO/codegen/linker consumers",
		(("no PGO, LTO, target-cpu," +
			" or profile flag changes ") +
			"safe-program semantics"),
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P17.4 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"typed actor ownership transfer v1",
		"tetra.actors.ownership_transfer.v1",
		"borrowed-view copy boundaries",
		"owned-region move",
		"sender use-after-move diagnostics",
		"receiver ownership evidence",
		"explicit copy fallback",
		"unsafe-send contract model evidence",
		"semantics transfer checker",
		"PLIR moved facts",
		"FactMoved",
		"OpActorSend",
		"direct core.send_typed ownership transfers",
		"runtime mailbox representation",
		"actor-transfer reports",
		"stress diagnostics",
		"fake distributed zero-copy rejection",
		"fake runtime-behavior-change rejection",
		"no distributed pointer or region zero-copy",
		"safe typed actor raw pointer payload",
		"actor scheduler promotion",
		"production actor runtime claim",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P18.1 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"per-core scheduler v1",
		"tetra.parallel.per_core_scheduler.v1",
		"per-core queues",
		"work stealing",
		"bounded typed mailboxes",
		"backpressure",
		"timers sleep/wake",
		"structured task groups",
		"cancellation checkpoints",
		"actor ping-pong",
		"fanout/fanin",
		"task group cancel",
		"backpressure overflow",
		"mailbox fairness",
		"FIFO receive",
		"stress evidence",
		"race detector where applicable",
		"fake full production actor-runtime rejection",
		"fake runtime-behavior-change rejection",
		"fake all-target race-detector rejection",
		"no non-Linux distributed actor runtime target",
		"full production actor runtime",
		"full race-safety proof",
		"scheduler performance claim",
		"public runtime mode",
		"safe-semantics flag change",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P18.2 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"async I/O reactor v1",
		"tetra.runtime.io_reactor.v1",
		"Linux epoll v1",
		"io_uring future boundary",
		"kqueue macOS boundary",
		"IOCP Windows boundary",
		"WASI/web adapter boundary",
		"nonblocking accept/read/write",
		"readiness polling",
		"task wakeups from I/O readiness",
		"timer integration",
		"cancellation",
		"backpressure",
		"reactor report rows",
		"HTTP smoke",
		"DB smoke",
		"stress evidence",
		"fake full production web-stack rejection",
		"fake cross-platform reactor parity rejection",
		"fake io_uring rejection",
		"fake runtime-behavior-change rejection",
		"clear production boundary per platform",
		"no full production web stack",
		"cross-platform reactor parity",
		"io_uring support",
		"runtime behavior change",
		"official TechEmpower result",
		"production HTTP/PostgreSQL stack promotion",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P18.3 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"stable generic collections v1",
		"tetra.stdlib.generic_collections.v1",
		"Vec<T>",
		"HashMap<K,V>",
		"caller-owned slice views",
		"genericTypeName",
		"mangleGenericName",
		"bindGenericNamedTypeArgs",
		"vec_from_slice<T>",
		"hash_map_from_slices<K,V>",
		"hash_map_get_i32_i32_or",
		"hash_map_get_u8_i32_or",
		"allocation-plan report linkage",
		"core.make_*",
		("checked truth-bench-" +
			"harness dry-run artifact"),
		"p19.1_generic_collections",
		"hash table Tetra/C++/Rust equivalents",
		(("reports/stable-generic-" +
			"collections-v1/benchmarks/generic-col") +
			"lections-hash-table-report.json"),
		"algorithm_id/input metadata",
		("Tetra proof/allocation/" +
			"bounds/performance report artifacts"),
		("no allocator-backed " +
			"production Vec<T>/HashMap<K,V> runtime"),
		"generic hashing/equality protocol",
		"C++/Rust parity",
		"broad production stdlib",
		"hidden runtime allocator",
		"measured speed comparison",
		"official benchmark result",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P19.1 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"production HTTP/JSON stack v1 foundation",
		("tetra.stdlib.http_" +
			"json.production_stack.v1"),
		"HTTP/1.1 request-head parsing",
		"pipelined request heads",
		"headers/body/keep-alive metadata",
		"zero-heap request-view evidence",
		"JSON parse/stringify",
		"response building",
		("internal per-server UTC-" +
			"second Date cache helper evidence"),
		"HTTPDateCache",
		"FormatWithReport",
		"Linux writev/sendfile helper evidence",
		"netrt.Writev",
		"netrt.Sendfile",
		"p19.2_http_json_source_first",
		("Tetra-only HTTP " +
			"plaintext and HTTP JSON rows"),
		(("reports/production-http-" +
			"json-v1/benchmarks/http-json-source-") +
			"first-report.json"),
		"algorithm_id/input metadata",
		("Tetra proof/allocation/bounds/" +
			"P19.2 coverage artifacts"),
		("webrt.flush scatter/" +
			"gather integration"),
		"HTTP static-file sendfile path",
		"non-Linux writev/sendfile parity",
		"no full production web stack",
		"official TechEmpower result",
		"production PostgreSQL stack",
		"P20 performance matrix",
		"C++/Rust parity",
		"measured speed comparison",
		"source-level cached-date API",
		"cross-worker Date cache",
		"zero-copy production file-serving",
		"runtime behavior change",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P19.2 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"production PostgreSQL driver/pool v1 closure",
		("tetra.stdlib.postgresql." +
			"production_driver.v1"),
		"startup/SCRAM",
		"prepared statements",
		"binary int4 helpers",
		"pooling/backpressure",
		"borrowed DataRow decode",
		"DB single query",
		"DB multiple queries",
		"DB updates",
		"DB fortunes",
		"p19.3_postgres_source_first",
		"Tetra-only DB rows",
		(("reports/production-" +
			"postgres-v1/benchmarks/postgres-source-fi") +
			"rst-report.json"),
		"algorithm_id/input metadata",
		("Tetra proof/allocation/bounds/" +
			"P19.3 coverage artifacts"),
		("live local SCRAM " +
			"benchmark honesty evidence"),
		"validate-techempower-report",
		("techempower_scram_" +
			"single_query_local_report.json"),
		("techempower_scram_" +
			"single_query_matrix_local_report.json"),
		("techempower_scram_" +
			"endpoint_matrix_local_report.json"),
		"production database benchmark",
		("external production " +
			"database deployment"),
		("full source-level " +
			"PostgreSQL driver API"),
		"official TechEmpower result",
		"P20 performance matrix",
		"C++/Rust parity",
		"measured speed comparison",
		"runtime behavior change",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P19.3 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"benchmark matrix hardening v1",
		"p20.0_benchmark_matrix",
		"68 checked dry-run rows",
		"17 master-plan categories",
		(("Tetra, C clang -O3, C++ " +
			"clang++ -O3, and Rust rustc -C ") +
			"opt-level=3"),
		"algorithm_id/input metadata",
		"raw output artifacts on every row",
		("Tetra proof/allocation/" +
			"bounds/performance artifacts"),
		(("reports/benchmark-" +
			"matrix-hardening-v1/benchmarks/p20-matrix-") +
			"hardening-report.json"),
		"row target CPU consistency",
		"host target CPU",
		"measured speed comparison",
		"C++/Rust parity",
		"official benchmark result",
		"official TechEmpower result",
		"production database benchmark",
		"P20.1 blocker completeness",
		"P20.2 claim-tier promotion",
		"throughput advantage",
		"latency advantage",
		"startup-time advantage",
		"binary-size advantage",
		"compile-time advantage",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P20.0 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"performance blocker reports v1",
		".perf.json schema_version 3",
		"P20.1",
		"p20.0_benchmark_matrix",
		(("reports/benchmark-" +
			"matrix-hardening-v1/benchmarks/artifacts/p") +
			"20-matrix-hardening.perf.json"),
		"ValidatePerformanceBlockerReport",
		"left bounds check: missing dominance",
		("heap allocation: " +
			"escapes through return"),
		"heap allocation: unknown call",
		("heap allocation: local " +
			"call boundary heap fallback"),
		"not vectorized: no noalias proof",
		"not inlined: code-size budget",
		"register spill: live range pressure",
		("stack fallback: " +
			"unsupported aggregate return"),
		("actor copy: borrowed " +
			"data crosses boundary"),
		("17 P20.0 Tetra " +
			"benchmark explanation rows"),
		"integer_loops_tetra",
		"compile_time_tetra",
		"measured speed comparison",
		"C++/Rust parity",
		"official benchmark result",
		"official TechEmpower result",
		"P20.2 claim-tier promotion",
		"optimizer behavior change",
		"runtime behavior change",
		"blocker removal",
		"throughput advantage",
		"latency advantage",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P20.1 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"claim tiers v1",
		"tetra.performance.claim_tiers.v1",
		"p20.2_claim_tiers",
		"Tier 0 local smoke only",
		"Tier 1 local benchmark evidence",
		"Tier 2 reproducible cross-machine benchmark",
		"Tier 3 independent reproduced benchmark",
		"Tier 4 official upstream benchmark submission",
		"reports/claim-tiers-v1/claim-tier-report.json",
		"p20_current_local_smoke_only",
		"tier0_local_smoke_only",
		"local_smoke",
		"local_benchmark",
		"cross_machine_reproduction",
		"independent_reproduction",
		"official_upstream_submission",
		"fake local benchmark evidence",
		"cross-machine benchmark",
		"independent reproduced benchmark",
		"official upstream benchmark submission",
		"official TechEmpower",
		"measured speed",
		"throughput advantage",
		"latency advantage",
		"C++/Rust parity",
		"explicit non-claims",
		"current P20.0/P20.1 evidence remains Tier 0 only",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P20.2 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"specialization machine-code evidence v1",
		"tetra.optimizer.specialization_machine_code.v1",
		"p21.2_specialization_v1_v2",
		"generics",
		"protocol/static conformance",
		"extension methods",
		"enum match known cases",
		"optionals",
		"collections",
		"BuildP21SpecializationMachineCodeWitness",
		"inline-small-pure",
		"machine.ScalarIntFunctionFromStackIR",
		"absent from optimized Stack IR",
		"absent as OpCall",
		"verified scalar Machine IR",
		"translation validation",
		"monomorphized generic identity/wrapper",
		"statically checked protocol impl direct calls",
		"statically resolved extension method direct calls",
		"SCCP known enum discriminator branch folding",
		"proven-some optional presence branch folding",
		"P19.1 caller-owned Vec<T>/HashMap<K,V>",
		"validator rejects placeholder evidence",
		"fake broad specialization",
		"fake dynamic dispatch",
		"fake runtime generic values",
		"fake allocator-backed generic collections",
		"fake layout/ABI freedom",
		"fake performance",
		"fake safe-semantics changes",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P21.2 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"translation validation v2",
		"tetra.translation.validation.v2",
		"p23.0_translation_validation_v2",
		"registered optimizer pass coverage",
		"symbolic scalar equivalence",
		"supported i32 slice memory equivalence",
		"bounds proof preservation",
		"allocation plan preservation",
		"machine-checkable sha256 before/after optimization metadata",
		"opt.NewManager",
		"opt.RegisteredPasses",
		"validation.ValidateTranslation",
		"differential backend matrix loop/call/slice samples",
		"validation.ValidateAllocationLowering",
		"BuildOptimizationValidationMetadata",
		"fake full formal proof",
		"fake exhaustive optimizer completeness",
		"fake broad memory or loop proof claims",
		"fake performance",
		"fake runtime behavior change",
		"fake safe-semantics changes",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P23.0 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"fuzz/property/differential expansion v1",
		"tetra.fuzz.property.differential.v1",
		"p23.1_fuzz_property_differential",
		"parser/checker generated programs",
		"PLIR/lowering verifier pipeline",
		"backend differential matrix expansion",
		"native backend boundary",
		"runtime allocator properties",
		"actor transfer stress boundary",
		"fuzz nightly summary gate",
		"reducer failure artifacts",
		"compiler.Parse",
		"compiler.Check",
		"BuildPLIR",
		"Lower",
		"VerifyIRProgram",
		"differential.CheckBackendMatrix",
		"deterministic randomized samples",
		"Linux x64 native backend lane",
		"explicit unavailable boundary",
		"runtimeabi.AlignRegionBytes",
		"actorsafety.TypedActorOwnershipTransferCoverage",
		"stress diagnostics",
		"PLIR moved facts",
		"validate-fuzz-summary",
		"reduced_to_single_sample",
		"fake full program correctness",
		"fake exhaustive fuzzing",
		"fake full native differential",
		"fake performance",
		"fake runtime behavior change",
		"fake safe-semantics changes",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P23.1 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"formal core v1",
		"tetra.formal_core.v1",
		"p23.2_formal_core_v1",
		"values",
		"borrows and owned/copy",
		"provenance and regions",
		"bounds proof id semantics",
		"allocation length contract",
		"allocation intent lowering",
		"raw pointer bounds metadata",
		"check-elimination validity",
		"formalcore.ValidateSpec",
		"differential.CheckBackendMatrix",
		"compiler.Parse",
		"compiler.Check",
		"BuildPLIR",
		"plir.VerifyProgram",
		"validation.CheckBoundsProofsWithPLIR",
		"memorypipeline.Build",
		"allocplan.Build",
		"validation.ValidateAllocationLowering",
		"runtimeabi.NewRawAllocationBounds",
		"runtimeabi.DeriveRawPointerBounds",
		"runtimeabi.RawSliceBoundsFromParts",
		"fake full formal proof",
		"fake broad language proof",
		"fake unsafe policy change",
		"fake runtime behavior change",
		"fake safe-semantics changes",
		"fake performance",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P23.2 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"self-hosting gate v1",
		"tetra.self_hosting.gate.v1",
		"p23.3_self_hosting_gate",
		"self-host subset definition",
		("small compiler " +
			"component compile boundary"),
		(("Go compiler output vs " +
			"Tetra-compiled output comparison ") +
			"boundary"),
		"register backend stability",
		"optimizer validation maturity",
		"allocator/runtime stability",
		"stdlib sufficiency",
		"deterministic bootstrap chain",
		"cross-platform bootstrap story",
		"SelfHostingClaimed=false",
		"GateDecision.Allowed=false",
		"selfhostgate.Evaluate",
		"differential.CheckBackendMatrix",
		"BuildP23TranslationValidationV2",
		"runtimeabi.RuntimeAllocationContracts",
		("runtimeabi.RuntimeRegion" +
			"AllocatorConfig"),
		"runtimeabi.RuntimePerCoreSmallHeapABI",
		"stdlibrt.RegionAwareStdlibCoverage",
		"missing small compiler component",
		"Go-vs-Tetra output comparison",
		"fake self-hosting claim",
		"fake small compiler component",
		"fake output comparison",
		"fake deterministic bootstrap",
		"fake cross-platform bootstrap",
		"fake runtime behavior change",
		"fake safe-semantics changes",
		"fake performance",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P23.3 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"security review gate v1",
		"tetra.security.review_gate.v1",
		"p24.0_security_review_gate",
		"unsafe API surface",
		"capability surface",
		"memory allocator",
		"network runtime",
		"actor runtime",
		"DB protocol",
		"package/Eco system",
		"build scripts",
		"supply chain",
		"required artifact set",
		"security-review.md",
		"threat-model.md",
		"unsafe-surface-map.md",
		"capability-surface-map.md",
		"runtimeabi.RuntimeAllocationContracts",
		"runtimeabi.RuntimeRawPointerBoundsABI",
		"netrt.IOReactorCoverage",
		"actorsrt.ActorRuntimeProductionBoundaryAudit",
		"pgrt.ProductionPostgresCoverage",
		"Eco validator path checks",
		"release security-review script checks",
		"artifact presence checks",
		"fake security certification",
		"fake external penetration test",
		"fake CVE-free status",
		"fake release security signoff",
		"fake runtime behavior change",
		"fake safe-semantics changes",
		"fake performance",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P24.0 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"runtime hardening v1",
		"tetra.runtime.hardening.v1",
		"p24.1_runtime_hardening",
		"deterministic traps",
		"OOM policy",
		"stack overflow guard boundary",
		"integer overflow semantics audit",
		"allocator corruption detection instrumentation",
		"region double-free/use-after-free instrumentation",
		"actor mailbox overflow policy",
		"network parser limits",
		"runtimeabi.RuntimeAllocationContracts",
		"runtimeabi.RuntimeRegionAllocatorConfig",
		"runtimeabi.RuntimePerCoreSmallHeapABI",
		"runtimeabi.NewPerCoreSmallHeapAllocator",
		"parallelrt.NewTypedMailbox",
		"actorsrt.ActorRuntimeProductionBoundaryAudit",
		"httprt.ParseRequest",
		"httprt.ParseRequestView",
		"pgrt.ReadFrame",
		"backend trap/stack-depth file checks",
		"optimizer overflow-semantics file checks",
		"missing runtime-hardening artifacts",
		"fake full runtime-hardening proof",
		"fake full stack-overflow protection",
		"fake OOM recovery",
		"fake full allocator-corruption detection",
		"fake production actor-mailbox promotion",
		"fake runtime behavior change",
		"fake safe-semantics changes",
		"fake performance",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P24.1 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	for _, want := range []string{
		"compatibility/stability v1",
		"tetra.compatibility.stability.v1",
		"p24.2_compatibility_stability",
		"stable diagnostic codes",
		"versioned report schemas",
		"manifest compatibility checks",
		"breaking-change migration guide",
		"deprecation policy",
		"DiagnosticCodeRegistry",
		"validate-diagnostic",
		"P21-P24 schema constants",
		"validate-manifest",
		"docs/generated/manifest.json",
		"docs/spec/policy/api_diff_policy.md",
		"docs/release/policy/breaking-change-migration-guide.md",
		"docs/release/policy/deprecation_policy.md",
		"docs/release/v1_0/v1_0_x_maintenance_policy.md",
		"docs/spec/standard_library/stdlib_naming_versioning.md",
		"fake full backward compatibility",
		"fake frozen diagnostic messages",
		"fake automatic migration",
		"fake manifest/runtime ABI stability",
		"fake breaking change without migration guide",
		"fake removal without deprecation",
		"fake runtime behavior change",
		"fake safe-semantics changes",
		"fake performance",
	} {
		if !strings.Contains(verifiedTrack.Scope+" "+verifiedTrack.Stability, want) {
			t.Fatalf(
				"verified track feature missing P24.2 boundary %q: %#v",
				want,
				verifiedTrack,
			)
		}
	}
	checkFeatureRegistryDocs(t, features, verifiedTrack, seenFeature)
}
