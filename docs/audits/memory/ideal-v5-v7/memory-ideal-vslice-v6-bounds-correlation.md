# Memory Ideal Vertical Slice v6 Bounds Correlation

Status: validated_narrow

This matrix intentionally has exactly four rows. It extends the Memory Ideal Vertical Slice
v0/v1/v2/v3/v4/v5 correlation pattern to bounds-check proof IDs without claiming broad optimizer
correctness, target parity, performance, or arbitrary unsafe pointer arithmetic safety.
`MemoryFactGraph` remains the source of truth; this document is only a projection/audit correlation.

- **requirement_id:** MEM-BOUNDS-001
  - **claim:** retained dynamic bounds checks remain normal-build checks when no proof exists
  - **source_fact_id:** validation:bounds:retained_dynamic
  - **validator:** normal_build_bounds_check_validator
  - **report_row:** bounds_check_retained_dynamic
  - **negative_test:**
    TestMiniMemoryModelV6BoundsProofCases,<!--
-->TestValidateMemoryReportRejectsDynamicOptimizationClaimWithoutNormalBuil<!--
-->dCheck
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-BOUNDS-002
  - **claim:** removed bounds check requires compiler-owned proof id
  - **source_fact_id:**
    validation:sum:3:proof:while:i:xs:1:1:proof_guard:bounds_check_removed_with_proof_id
  - **validator:** bounds_proof_id_validator
  - **report_row:** bounds_check_removed_with_proof_id
  - **negative_test:**
    TestCheckBoundsProofsRejectsRemovedCheckWithoutProofID,<!--
-->TestCheckBoundsProofsWithPLIRRejectsUnknownLiveProof
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-BOUNDS-003
  - **claim:** unsafe_unknown cannot authorize eliminated bounds checks
  - **source_fact_id:** validation:sum:bounds:sum:4:missing_proof
  - **validator:** bounds_proof_id_validator
  - **report_row:** bounds_check_removal_rejected_missing_proof_id
  - **negative_test:**
    TestMiniMemoryModelV6BoundsProofCases,<!--
-->TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaims
  - **target_level:** linux-x64:narrow
  - **status:** rejected

- **requirement_id:** MEM-BOUNDS-004
  - **claim:** raw bounds target-width or overflow uncertainty keeps normal-build check or trap
  - **source_fact_id:** plir:main:op_raw_load:unsafe:raw_bounds_runtime_check_normal_build
  - **validator:** raw_bounds_width_validator
  - **report_row:** raw_bounds_runtime_check_normal_build
  - **negative_test:**
    TestMiniMemoryModelV6BoundsProofCases,TestMemoryIdealV6ProjectsRawPointerBoundsMetadata
  - **target_level:** linux-x64:narrow
  - **status:** conservative

## Validator

Run:

```bash
go run ./tools/cmd/validate-memory-correlation --file \
  docs/audits/memory/ideal-v5-v7/memory-ideal-vslice-v6-bounds-correlation.md
```

The validator checks this v6 table shape:

- every row has a `requirement_id`;
- every row has a `source_fact_id`;
- every row names a `validator`;
- every row names at least one `negative_test`;
- `status` is one of `validated`, `validated_narrow`, `conservative`, `rejected`, `future`, or
  `explicit_non_goal`;
- the row set is exactly `MEM-BOUNDS-001`, `MEM-BOUNDS-002`, `MEM-BOUNDS-003`, and `MEM-BOUNDS-004`.

## Update Policy

Removed bounds checks require compiler-owned proof ids linked to PLIR proof guards or equivalent
compiler-owned proof metadata. Missing or mismatched proof ids reject. Unknown unsafe/raw provenance
cannot authorize eliminated bounds checks. Raw target-width and overflow uncertainty remains a
normal-build check, trap, conservative row, or rejected row.

This document does not claim broad optimizer correctness, target parity, performance, arbitrary
unsafe pointer arithmetic proof, arbitrary external pointer safety, an FFI lifetime system, or a
full theorem prover.
