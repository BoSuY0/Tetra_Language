#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/post_v0_4/memory-100-prod-stable-gate/manifest.sh

memory100_write_manifest() {
  cat > "$aggregate_manifest_path" << MANIFEST
{
  "schema": "tetra.memory-100.prod-stable.v1",
  "status": "pass",
  "verdict": "$memory100_verdict",
  "git_head": "$git_head",
  "git_dirty": $git_dirty,
  "git_status_short_branch": $git_status_json,
  "generated_at": "$generated_at",
  "target_matrix": ["linux-x64"],
  "hash_manifest": "artifact-hashes.json",
  "claims": [
    "Memory/RAM production-stable criteria passed locally for the scoped target matrix."
  ],
  "non_claims": [
    "no universal Memory 100% claim",
    "no full formal proof claim",
    "no all-target memory parity claim",
    "no arbitrary unsafe external pointer safety claim",
    "no C/Rust parity or performance superiority claim"
  ],
  "commands": [
    {
      "name": "memory-production-gate",
      "command": "$(json_escape "$memory_production_command")"
    },
    {
      "name": "ram-contract-gate",
      "command": "$(json_escape "$ram_contract_command")"
    },
    {
      "name": "integrated-gate",
      "command": "$(json_escape "$integrated_command")"
    },
    {
      "name": "memory-fuzz-short",
      "command": "$(json_escape "$memory_fuzz_command")"
    },
    {
      "name": "memory-fuzz-validator",
      "command": "$(json_escape "$memory_fuzz_validator_command")"
    },
    {
      "name": "docs-claim-policy",
      "command": "$(json_escape "$docs_claim_policy_command")"
    },
    {
      "name": "artifact-hashes-write",
      "command": "$(json_escape "$artifact_hashes_write_command")"
    },
    {
      "name": "memory-100-validator",
      "command": "$(json_escape "$memory_100_validator_command")"
    }
  ],
  "artifacts": [
    {
      "path": "memory-production/memory-production-linux-x64.json",
      "kind": "memory_production_report",
      "schema": "tetra.memory.production.v1"
    },
    {
      "path": "memory-production/memory-release-manifest.json",
      "kind": "memory_release_manifest",
      "schema": "tetra.memory.release-manifest.v1"
    },
    {
      "path": "memory-production/artifact-hashes.json",
      "kind": "memory_production_hash_manifest",
      "schema": "tetra.release-artifact-hashes.v1alpha1"
    },
    {
      "path": "ram-contract/ram-contract-release-manifest.json",
      "kind": "ram_contract_release_manifest",
      "schema": "tetra.ram-contract.release-manifest.v1"
    },
    {
      "path": "ram-contract/ram-contract-report.json",
      "kind": "ram_contract_report",
      "schema": "tetra.ram-contract-report.v1"
    },
    {
      "path": "ram-contract/memory-grade-report.json",
      "kind": "ram_memory_grade_report",
      "schema": "tetra.memory-grade-report.v1"
    },
    {
      "path": "ram-contract/proof-store-summary.json",
      "kind": "ram_proof_store_summary",
      "schema": "tetra.proof-store-summary.v1"
    },
    {
      "path": "ram-contract/validation-pipeline-coverage.json",
      "kind": "ram_validation_pipeline_coverage",
      "schema": "tetra.validation-pipeline-coverage.v1"
    },
    {
      "path": "ram-contract/heap-blockers.json",
      "kind": "ram_heap_blockers",
      "schema": "tetra.ram-blockers.v1"
    },
    {
      "path": "ram-contract/copy-blockers.json",
      "kind": "ram_copy_blockers",
      "schema": "tetra.ram-blockers.v1"
    },
    {
      "path": "ram-contract/fuzz/ram-contract-fuzz-oracle.json",
      "kind": "ram_contract_fuzz_oracle",
      "schema": "tetra.ram-contract-fuzz-oracle.v1"
    },
    {
      "path": "ram-contract/artifact-hashes.json",
      "kind": "ram_contract_hash_manifest",
      "schema": "tetra.release-artifact-hashes.v1alpha1"
    },
    {
      "path": "raw-memory-contract/raw-memory-contract.json",
      "kind": "raw_memory_contract_report",
      "schema": "tetra.raw-memory-contract.v1"
    },
    {
      "path": "allocation-lowering/allocation-lowering-report.json",
      "kind": "allocation_lowering_report",
      "schema": "tetra.allocation-lowering.v1"
    },
    {
      "path": "proof-store/proof-store-summary.json",
      "kind": "proof_store_summary",
      "schema": "tetra.proof-store-summary.v1"
    },
    {
      "path": "proof-transition/proof-transition-report.json",
      "kind": "proof_transition_report",
      "schema": "tetra.proof-transition-report.v1"
    },
    {
      "path": "runtime-memory/runtime-memory-contract.json",
      "kind": "runtime_memory_contract",
      "schema": "tetra.runtime-memory-contract.v1"
    },
    {
      "path": "memory-fuzz/memory-fuzz-oracle.json",
      "kind": "memory_fuzz_oracle_report",
      "schema": "tetra.memory-fuzz.oracle.v1"
    },
    {
      "path": "memory-fuzz/artifact-hashes.json",
      "kind": "memory_fuzz_hash_manifest",
      "schema": "tetra.release-artifact-hashes.v1alpha1"
    },
    {
      "path": "semantic-safety/memory-semantic-safety-matrix.json",
      "kind": "memory_semantic_safety_matrix",
      "schema": "tetra.memory-semantic-safety-matrix.v1"
    },
    {
      "path": "leak-resource/leak-resource-report.json",
      "kind": "leak_resource_report",
      "schema": "tetra.leak-resource.v1"
    },
    {
      "path": "integrated/memory-islands-surface-production-manifest.json",
      "kind": "integrated_memory_islands_surface_manifest",
      "schema": "tetra.memory-islands-surface.production-gate.v1"
    },
    {
      "path": "integrated/artifact-hashes.json",
      "kind": "integrated_hash_manifest",
      "schema": "tetra.release-artifact-hashes.v1alpha1"
    },
    {
      "path": "docs-manifest/claim-policy.json",
      "kind": "docs_claim_policy",
      "schema": "tetra.memory-100.claim-policy.v1"
    }
  ]
}
MANIFEST
}
