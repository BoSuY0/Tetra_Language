# Memory Ideal Vertical Slice v9 Storage Correlation

Status: accepted narrow correlation target for `MEM-STORAGE-009`.

This table is intentionally exact. It adds only escape-aware storage/lowering
integrity evidence. It does not add full region inference, optimizer-wide
allocation correctness, production actor runtime proof, full async lifetime
proof, FFI lifetime safety, arbitrary external pointer safety, target parity,
performance evidence, or a "Memory 100%" claim.

- **requirement_id:** MEM-STORAGE-001
  - **claim:** escaped value cannot lower as trusted stack region task actor or island storage
  - **source_fact_id:** allocplan:storageV9:escape:storage_escape_rejected
  - **validator:** storage_escape_validator
  - **report_row:** storage_escape_rejected
  - **negative_test:** TestVerifyPlanRejectsEscapedActualTrustedLowering
  - **target_level:** linux-x64:narrow
  - **status:** rejected

- **requirement_id:** MEM-STORAGE-002
  - **claim:** trusted stack or region storage requires compiler-owned no-escape proof
  - **source_fact_id:** allocplan:storageV9:noescape:trusted_storage_requires_no_escape_proof
  - **validator:** storage_no_escape_proof_validator
  - **report_row:** trusted_storage_requires_no_escape_proof
  - **negative_test:** TestVerifyPlanRejectsTrustedStorageWithoutNoEscapeProof
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-STORAGE-003
  - **claim:** heap or conservative fallback preserves source_fact_id and reason
  - **source_fact_id:** allocplan:storageV9:fallback:heap_fallback_reason_preserved
  - **validator:** heap_fallback_reason_validator
  - **report_row:** heap_fallback_reason_preserved
  - **negative_test:**
    TestFromPLIRAndAllocPlanRejectsHeapFallbackWithoutReason,<!--
-->TestValidateMemoryReportRejectsHeapFallbackWithoutReason
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-STORAGE-004
  - **claim:** async task actor FFI or unknown-call escape keeps storage conservative
  - **source_fact_id:** allocplan:storageV9:boundary:boundary_storage_conservative
  - **validator:** boundary_storage_conservative_validator
  - **report_row:** boundary_storage_conservative
  - **negative_test:**
    TestVerifyPlanRejectsEscapedActualTrustedLowering,TestMiniMemoryModelV9StorageCases
  - **target_level:** linux-x64:narrow
  - **status:** conservative

## Notes

- `MemoryFactGraph` remains the truth source.
- `tetra.memory-report.v1` rows remain projections.
- `allocplan.VerifyPlan` rejects escaped allocations whose planned, reported,
  or actual lowering storage uses trusted stack, register, region,
  function-temp region, explicit island, task-region, actor-move-region, or
  non-empty eliminated storage without the required proof state.
- `compiler/internal/memoryfacts` and `ValidateReport` reject heap or
  conservative trusted-storage fallbacks without a reviewable `reason`; report
  schema validation already requires `source_fact_id`.
- `validate-memory-correlation` recognizes exactly the four
  `MEM-STORAGE-*` rows and rejects missing, extra, or widened v9 rows.
