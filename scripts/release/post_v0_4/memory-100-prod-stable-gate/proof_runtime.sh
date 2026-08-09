#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/post_v0_4/memory-100-prod-stable-gate/proof_runtime.sh

memory100_copy_proof_store_summary() {
  cp "$report_dir/ram-contract/proof-store-summary.json" \
    "$proof_store_dir/proof-store-summary.json"
}

memory100_write_proof_transition_report() {
  proof_stable_hash_evidence="StableHash includes semantic dominance/lifetime/epoch/"
  proof_stable_hash_evidence+="invalidation/consumer fields and stale semantic mutation is blocked."
  proof_stable_hash_test="go test ./compiler/internal/proof"
  proof_stable_hash_test+=" -run TestProofStoreRejectsStaleStableHashForSemanticFields -count=1"
  proof_translation_test="go test ./compiler"
  proof_translation_test+=" -run TestP23TranslationValidationV2CoversSupported"
  proof_translation_test+="OptimizerSubset -count=1"
  proof_translation_evidence="translation validation compares proof facts and preserves"
  proof_translation_evidence+=" supported bounds proof evidence."
  proof_missing_id_test="go test ./compiler/internal/validation"
  proof_missing_id_test+=" -run TestValidateTranslationRejectsMissingProofIDAfterTransform -count=1"
  proof_missing_id_evidence="missing proof id after transform is rejected"
  proof_missing_id_evidence+=" and requires recheck before unchecked use."
  proof_invalidates_evidence="optimizer proof rules require invalidated bounds facts to be declared,"
  proof_invalidates_evidence+=" and consumers must recheck before reuse."
  proof_lowering_test="go test ./compiler/internal/plir ./compiler/internal/lower"
  proof_lowering_test+=" -run 'Proof|Invalidates|Unchecked' -count=1"
  proof_lowering_evidence="lowering refines live bounds proof use into"
  proof_lowering_evidence+=" proof-tagged unchecked load metadata."
  proof_store_ref_test="go test ./compiler/internal/validation ./compiler/internal/proof"
  proof_store_ref_test+=" -run 'UnknownLiveProof|MissingProofID|ProofStoreRejectsMissingProofID'"
  proof_store_ref_test+=" -count=1"
  proof_store_ref_evidence="new proof use requires a proof store reference"
  proof_store_ref_evidence+=" and unknown proof ids are blocked."

  cat > "$proof_transition_dir/proof-transition-report.json" << PROOFTRANSITION
{
  "schema": "tetra.proof-transition-report.v1",
  "status": "pass",
  "git_head": "$git_head",
  "rows": [
    {
      "name": "stable_hash_semantic_fields",
      "transition": "invalidated",
      "evidence": "$(json_escape "$proof_stable_hash_evidence")",
      "consumer_action": "blocked_by_proof_store_validate_recheck_required",
      "source_artifacts": [
        "compiler/internal/proof/term.go",
        "compiler/internal/proof/validate_test.go"
      ],
      "tests": ["$(json_escape "$proof_stable_hash_test")"]
    },
    {
      "name": "bounds_proof_preserved_through_translation",
      "transition": "preserved",
      "evidence": "$(json_escape "$proof_translation_evidence")",
      "before_artifact": "compiler/compiler_evidence_gates.go",
      "after_artifact": "compiler/compiler_suite_test.go",
      "source_artifacts": [
        "compiler/compiler_evidence_gates.go",
        "compiler/compiler_suite_test.go"
      ],
      "tests": ["$(json_escape "$proof_translation_test")"]
    },
    {
      "name": "translation_missing_proof_requires_recheck",
      "transition": "requires_recheck",
      "evidence": "$(json_escape "$proof_missing_id_evidence")",
      "consumer_action": "recheck_or_block_unchecked_bounds_use",
      "source_artifacts": ["compiler/internal/validation/validation_test.go"],
      "tests": ["$(json_escape "$proof_missing_id_test")"]
    },
    {
      "name": "optimization_invalidates_bounds_proofs",
      "transition": "invalidated",
      "evidence": "$(json_escape "$proof_invalidates_evidence")",
      "consumer_action": "recheck_required_before_consuming_invalidated_bounds_proof",
      "source_artifacts": [
        "compiler/internal/opt/opt_core.go",
        "compiler/internal/opt/opt_suite_test.go"
      ],
      "tests": ["go test ./compiler/internal/opt -run 'Manager|Optimization' -count=1"]
    },
    {
      "name": "lowering_refines_bounds_proof_use",
      "transition": "refined",
      "evidence": "$(json_escape "$proof_lowering_evidence")",
      "before_artifact": "compiler/internal/plir/plir_test/plir_test.go",
      "after_artifact": "compiler/internal/lower/lower_suite_test.go",
      "source_artifacts": [
        "compiler/internal/plir/plir_test/plir_test.go",
        "compiler/internal/lower/lower_suite_test.go"
      ],
      "tests": ["$(json_escape "$proof_lowering_test")"]
    },
    {
      "name": "new_proof_requires_store_reference",
      "transition": "new",
      "evidence": "$(json_escape "$proof_store_ref_evidence")",
      "after_artifact": "compiler/internal/validation/validation_test.go",
      "source_artifacts": [
        "compiler/internal/validation/validation_test.go",
        "compiler/internal/proof/validate_test.go"
      ],
      "tests": ["$(json_escape "$proof_store_ref_test")"]
    }
  ],
  "non_claims": [
    "no full formal proof claim",
    "no exhaustive optimizer proof-transition completeness claim"
  ]
}
PROOFTRANSITION
}

memory100_write_runtime_memory_contract() {
  runtime_linux_evidence="linux-x64 runtime hardening and runtimeabi memory evidence"
  runtime_linux_evidence+=" is covered by Memory100 gate."
  runtime_linux_test="go test ./compiler"
  runtime_linux_test+=" -run 'RuntimeHardening|RuntimeAllocation|RawPointerBoundsABI"
  runtime_linux_test+="|ActorRuntimeProductionBoundary|OOM|Stack|Allocator|Region'"
  runtime_linux_test+=" -count=1"
  runtime_validator_test="go test ./tools/cmd/validate-memory-100-prod-stable"
  runtime_validator_test+=" -run RuntimeMemory -count=1"
  runtime_wasi_evidence="wasm32-wasi remains artifact/runtime tiered and is not"
  runtime_wasi_evidence+=" Memory100 production-host-runtime evidence."
  runtime_web_evidence="wasm32-web remains artifact/runtime tiered and is not"
  runtime_web_evidence+=" Memory100 production-host-runtime evidence."
  runtime_x86_evidence="linux-x86 remains build/lower scoped for Memory100"
  runtime_x86_evidence+=" and is not production runtime evidence."
  runtime_x32_evidence="linux-x32 remains build/lower scoped for Memory100"
  runtime_x32_evidence+=" and is not production runtime evidence."
  runtime_build_lower_excluded="build/lower-only memory evidence is not"
  runtime_build_lower_excluded+=" Memory100 production-host-runtime evidence"

  cat > "$runtime_memory_dir/runtime-memory-contract.json" << RUNTIMEMEMORY
{
  "schema": "tetra.runtime-memory-contract.v1",
  "status": "pass",
  "git_head": "$git_head",
  "rows": [
    {
      "target": "linux-x64",
      "included_in_memory100_target_matrix": true,
      "runtime_status": "production",
      "memory_run": "yes",
      "memory_claim_level": "production_host_runtime",
      "evidence": "$(json_escape "$runtime_linux_evidence")",
      "source_artifacts": [
        "memory-production/targets.json",
        "compiler/compiler_evidence_gates.go",
        "compiler/internal/runtimeabi/runtimeabi_test/runtimeabi_test.go"
      ],
      "tests": ["$(json_escape "$runtime_linux_test")"],
      "non_claims": [
        "no all-target memory parity claim",
        "no full runtime-hardening proof claim"
      ]
    },
    {
      "target": "windows-x64",
      "included_in_memory100_target_matrix": false,
      "runtime_status": "host_required",
      "memory_run": "host-required",
      "memory_claim_level": "host_required_nonclaim",
      "evidence": "windows-x64 requires target-host runtime evidence before Memory100 inclusion.",
      "excluded_reason": "no windows target-host runtime memory report in this aggregate",
      "source_artifacts": ["memory-production/targets.json"],
      "tests": ["$(json_escape "$runtime_validator_test")"],
      "non_claims": ["no windows-x64 runtime memory production claim"]
    },
    {
      "target": "macos-x64",
      "included_in_memory100_target_matrix": false,
      "runtime_status": "host_required",
      "memory_run": "host-required",
      "memory_claim_level": "host_required_nonclaim",
      "evidence": "macos-x64 requires target-host runtime evidence before Memory100 inclusion.",
      "excluded_reason": "no macos target-host runtime memory report in this aggregate",
      "source_artifacts": ["memory-production/targets.json"],
      "tests": ["$(json_escape "$runtime_validator_test")"],
      "non_claims": ["no macos-x64 runtime memory production claim"]
    },
    {
      "target": "wasm32-wasi",
      "included_in_memory100_target_matrix": false,
      "runtime_status": "tiered",
      "memory_run": "runner-smoke if available",
      "memory_claim_level": "artifact_runtime_tiered_nonclaim",
      "evidence": "$(json_escape "$runtime_wasi_evidence")",
      "excluded_reason": "not part of current Memory100 linux-x64 target matrix",
      "source_artifacts": ["memory-production/targets.json"],
      "tests": ["$(json_escape "$runtime_validator_test")],
      "non_claims": ["no wasm32-wasi production host-runtime memory claim"]
    },
    {
      "target": "wasm32-web",
      "included_in_memory100_target_matrix": false,
      "runtime_status": "tiered",
      "memory_run": "browser-smoke if available",
      "memory_claim_level": "artifact_runtime_tiered_nonclaim",
      "evidence": "$(json_escape "$runtime_web_evidence")",
      "excluded_reason": "not part of current Memory100 linux-x64 target matrix",
      "source_artifacts": ["memory-production/targets.json"],
      "tests": ["$(json_escape "$runtime_validator_test")"],
      "non_claims": ["no wasm32-web production host-runtime memory claim"]
    },
    {
      "target": "linux-x86",
      "included_in_memory100_target_matrix": false,
      "runtime_status": "partial_build_only",
      "memory_run": "no/host-dependent",
      "memory_claim_level": "build_lower_only_nonclaim",
      "evidence": "$(json_escape "$runtime_x86_evidence")",
      "excluded_reason": "$(json_escape "$runtime_build_lower_excluded")",
      "source_artifacts": ["memory-production/targets.json"],
      "tests": ["$(json_escape "$runtime_validator_test")"],
      "non_claims": ["no linux-x86 production runtime memory claim"]
    },
    {
      "target": "linux-x32",
      "included_in_memory100_target_matrix": false,
      "runtime_status": "partial_build_only",
      "memory_run": "no/host-dependent",
      "memory_claim_level": "build_lower_only_nonclaim",
      "evidence": "$(json_escape "$runtime_x32_evidence")",
      "excluded_reason": "$(json_escape "$runtime_build_lower_excluded")",
      "source_artifacts": ["memory-production/targets.json"],
      "tests": ["$(json_escape "$runtime_validator_test")"],
      "non_claims": ["no linux-x32 production runtime memory claim"]
    }
  ],
  "non_claims": [
    "no all-target memory parity claim",
    "OOM recovery guarantee is not claimed",
    "full stack-overflow protection is not claimed",
    "full allocator-corruption detection proof is not claimed",
    "production actor runtime is not claimed"
  ]
}
RUNTIMEMEMORY
}
