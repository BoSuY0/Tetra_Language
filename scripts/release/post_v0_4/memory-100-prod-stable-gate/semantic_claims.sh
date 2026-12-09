#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/post_v0_4/memory-100-prod-stable-gate/semantic_claims.sh

memory100_run_fuzz_reports() {
  go run ./tools/cmd/repo memory-fuzz-short \
    --tier 1 \
    --report-dir "$memory_fuzz_dir" \
    --git-head "$git_head"
  go run ./tools/cmd/repo validate-memory-fuzz-oracle \
    --report "$memory_fuzz_dir/memory-fuzz-oracle.json" \
    --artifact-dir "$memory_fuzz_dir" \
    --current-git-head "$git_head"
}

memory100_prepare_commands() {
  printf -v memory_production_command '%s --report-dir %s' \
    'bash scripts/release/post_v0_4/memory-production-linux-x64-smoke.sh' \
    "$memory_production_dir"
  printf -v ram_contract_command '%s --report-dir %s' \
    'bash scripts/release/post_v0_4/ram-contract-linux-x64-smoke.sh' \
    "$ram_contract_dir"
  printf -v integrated_command '%s --report-dir %s' \
    'bash scripts/release/post_v0_4/memory-islands-surface-production-gate.sh' \
    "$integrated_dir"
  printf -v memory_fuzz_command '%s --tier 1 --report-dir %s --git-head %s' \
    'go run ./tools/cmd/repo memory-fuzz-short' \
    "$memory_fuzz_dir" \
    "$git_head"
  printf -v memory_fuzz_validator_command '%s --report %s --artifact-dir %s %s %s' \
    'go run ./tools/cmd/repo validate-memory-fuzz-oracle' \
    "$memory_fuzz_dir/memory-fuzz-oracle.json" \
    "$memory_fuzz_dir" \
    '--current-git-head' \
    "$git_head"
  printf -v docs_claim_policy_command '%s --manifest docs/generated/manifest.json' \
    'go run ./tools/cmd/repo verify-docs'
  printf -v artifact_hashes_write_command '%s --write --root %s --out %s' \
    'go run ./tools/cmd/repo validate-artifact-hashes' \
    "$report_dir_arg" \
    "$report_dir_arg/artifact-hashes.json"
  printf -v memory_100_validator_command '%s --report-dir %s --current-git-head %s' \
    'go run ./tools/cmd/repo validate-memory-100-prod-stable' \
    "$report_dir_arg" \
    "$git_head"
}

memory100_write_semantic_safety_matrix() {
  semantic_borrow_return_test="go test ./compiler/tests/ownership ./compiler/tests/semantics"
  semantic_borrow_return_test+=" -run 'Borrow.*Return|BorrowEscape' -count=1"
  semantic_aggregate_evidence="borrowed slice/ptr fields cannot escape through owned"
  semantic_aggregate_evidence+=" aggregate returns, consume, or inout calls"
  semantic_aggregate_test="go test ./compiler/tests/ownership"
  semantic_aggregate_test+=" -run 'Borrowed.*Aggregate|BorrowedSlice.*ConsumeInout"
  semantic_aggregate_test+="|BorrowedPtr.*Struct' -count=1"
  semantic_text_evidence="borrowed text/view host and actor/task boundaries require"
  semantic_text_evidence+=" explicit copy or are rejected"
  semantic_text_test="go test ./compiler/tests/semantics ./compiler/runtime/actorsafety"
  semantic_text_test+=" -run 'Borrowed|StringView|copy|ActorBoundary' -count=1"
  semantic_inout_test="go test ./compiler/tests/ownership"
  semantic_inout_test+=" -run 'Inout|Alias|BorrowedProjection' -count=1"
  semantic_surface_frame_test="go test ./compiler/tests/semantics"
  semantic_surface_frame_test+=" -run 'Surface|Frame|Pixels|SafeView' -count=1"
  semantic_present_test="go test ./compiler/tests/runtime ./compiler/tests/ownership"
  semantic_present_test+=" -run 'Present|Close|UseAfter|Freed|Consume' -count=1"
  semantic_finalizer_evidence="resource finalization diagnostics reject missing finalizer"
  semantic_finalizer_evidence+=" and double-close/double-free cases"
  semantic_finalizer_test="go test ./compiler/tests/runtime ./compiler/tests/safety/..."
  semantic_finalizer_test+=" -run 'Resource|Finalization|Double|Close|Free' -count=1"
  semantic_actor_evidence="actor/task message transfer rejects borrowed or non-sendable"
  semantic_actor_evidence+=" memory/resources unless explicitly copied/moved"
  semantic_actor_test="go test ./compiler/tests/ownership"
  semantic_actor_test+=" ./compiler/tests/ownership/actor_task ./compiler/runtime/actorsafety"
  semantic_actor_test+=" -run 'Actor|Task|Send|Transfer|Borrowed|NonSendable' -count=1"

  cat > "$semantic_safety_dir/memory-semantic-safety-matrix.json" << SEMANTIC
{
  "schema": "tetra.memory-semantic-safety-matrix.v1",
  "status": "pass",
  "git_head": "$git_head",
  "rows": [
    {
      "name": "borrowed_view_return_escape",
      "kind": "negative",
      "evidence": "borrowed view escape via return is rejected",
      "source_artifacts": [
        "compiler/tests/ownership/ownership_test.go",
        "compiler/tests/semantics/semantics_async_ownership_test.go"
      ],
      "tests": ["$(json_escape "$semantic_borrow_return_test")"]
    },
    {
      "name": "borrowed_view_owned_aggregate_escape",
      "kind": "negative",
      "evidence": "$(json_escape "$semantic_aggregate_evidence")",
      "source_artifacts": ["compiler/tests/ownership/ownership_test.go"],
      "tests": ["$(json_escape "$semantic_aggregate_test")"]
    },
    {
      "name": "borrowed_text_host_boundary_copy",
      "kind": "negative",
      "evidence": "$(json_escape "$semantic_text_evidence")",
      "source_artifacts": [
        "compiler/tests/semantics/semantics_memory_surface_test.go",
        "compiler/runtime/actorsafety/sendability_test.go"
      ],
      "tests": ["$(json_escape "$semantic_text_test")"]
    },
    {
      "name": "inout_alias_escape",
      "kind": "negative",
      "evidence": "borrowed values cannot escape through inout assignment or aliasing",
      "source_artifacts": ["compiler/tests/ownership/ownership_test.go"],
      "tests": ["$(json_escape "$semantic_inout_test")"]
    },
    {
      "name": "surface_frame_escape",
      "kind": "negative",
      "evidence": "Surface frame/pixels borrowed views cannot escape lifecycle boundaries",
      "source_artifacts": [
        "compiler/tests/semantics/semantics_memory_surface_test.go",
        "integrated/safe-view-lifetime/safe-view-lifetime-summary.json"
      ],
      "tests": ["$(json_escape "$semantic_surface_frame_test")"]
    },
    {
      "name": "use_after_present_close",
      "kind": "negative",
      "evidence": "use after present/close/free is rejected",
      "source_artifacts": [
        "compiler/tests/runtime/resource_finalization_test.go",
        "compiler/tests/ownership/ownership_test.go"
      ],
      "tests": ["$(json_escape "$semantic_present_test")"]
    },
    {
      "name": "resource_finalizer_double_close",
      "kind": "negative",
      "evidence": "$(json_escape "$semantic_finalizer_evidence")",
      "source_artifacts": [
        "compiler/tests/runtime/resource_finalization_test.go",
        "compiler/tests/safety/diagnostics/core/safety_diagnostics_test.go"
      ],
      "tests": ["$(json_escape "$semantic_finalizer_test")"]
    },
    {
      "name": "actor_task_non_sendable_transfer",
      "kind": "negative",
      "evidence": "$(json_escape "$semantic_actor_evidence")",
      "source_artifacts": [
        "compiler/tests/ownership/actor_task/actor_task_ownership_test.go",
        "compiler/runtime/actorsafety/sendability_test.go",
        "compiler/runtime/actorsafety/ownership_transfer_test.go"
      ],
      "tests": ["$(json_escape "$semantic_actor_test")"]
    }
  ],
  "non_claims": [
    "no production actor runtime claim",
    "no universal leak-free program claim",
    "no full formal memory safety proof claim"
  ]
}
SEMANTIC
}

memory100_write_leak_resource_report() {
  cat > "$leak_resource_dir/leak-resource-report.json" << LEAK
{
  "schema": "tetra.leak-resource.v1",
  "status": "pass",
  "git_head": "$git_head",
  "checks": [
    {
      "name": "actornet_close_without_cancel",
      "kind": "stress",
      "evidence": "actornet broker close-without-cancel leak smoke",
      "source_artifacts": ["memory-production/memory-production-linux-x64.json"]
    },
    {
      "name": "compiler_resource_finalization",
      "kind": "negative",
      "evidence": "compiler resource finalization diagnostics",
      "source_artifacts": ["memory-production/memory-production-linux-x64.json"]
    },
    {
      "name": "surface_frame_escape",
      "kind": "negative",
      "evidence": "safe-view lifetime and Surface frame escape evidence",
      "source_artifacts": ["integrated/memory-islands-surface-production-manifest.json"]
    },
    {
      "name": "actor_task_transfer",
      "kind": "negative",
      "evidence": "actor task transfer safety case",
      "source_artifacts": ["memory-production/memory-production-linux-x64.json"]
    }
  ],
  "non_claims": [
    "no universal leak-free host tooling claim",
    "no universal Memory 100% claim"
  ]
}
LEAK
}

memory100_write_claim_policy() {
  cat > "$docs_manifest_dir/claim-policy.json" << CLAIMS
{
  "schema": "tetra.memory-100.claim-policy.v1",
  "status": "pass",
  "git_head": "$git_head",
  "allowed_claims": [
    "Memory/RAM production-stable criteria passed locally for the scoped target matrix only."
  ],
  "forbidden_claims": [
    "Memory is 100% ready",
    "fully proven memory safety",
    "full formal proof of memory safety",
    "all targets memory-stable",
    "all-target memory parity",
    "unsafe/raw memory is safe",
    "no leaks",
    "C/Rust parity",
    "faster than C",
    "official benchmark result"
  ],
  "non_claims": [
    "no universal Memory 100% claim",
    "no full formal proof claim",
    "no all-target memory parity claim"
  ]
}
CLAIMS
}
