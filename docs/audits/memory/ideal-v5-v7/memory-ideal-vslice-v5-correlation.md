# Memory Ideal Vertical Slice v5 Correlation

Status: validated_narrow

This matrix intentionally has exactly four rows. It extends the Memory Ideal Vertical Slice
v0/v1/v2/v3/v4 correlation pattern to raw pointer unsafe contracts without making arbitrary unsafe
memory safe. `MemoryFactGraph` remains the source of truth; this document is only a projection/audit
correlation.

- **requirement_id:** MEM-UNSAFE-001
  - **claim:** unsafe_unknown raw pointer cannot produce safe_known/provenance_known/noalias facts
  - **source_fact_id:** plir:rawUnsafeV5:op_ptr_unknown:unsafe:unsafe_unknown_rejected_safe_facts
  - **validator:** unsafe_unknown_fact_validator
  - **report_row:** unsafe_unknown_rejected_safe_facts
  - **negative_test:**
    TestMiniMemoryModelV5RawPointerUnsafeContractCases,<!--
-->TestValidateMemoryReportRejectsSafeKnownFromUnsafeUnknown,<!--
-->TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaims
  - **target_level:** linux-x64:narrow
  - **status:** rejected

- **requirement_id:** MEM-UNSAFE-002
  - **claim:** unsafe_verified_root from core.alloc_bytes may produce bounded allocation-base facts
  - **source_fact_id:** allocplan:rawUnsafeV5:p:unsafe_verified_root_allocation_base
  - **validator:** unsafe_verified_root_bounds_validator
  - **report_row:** unsafe_verified_root_allocation_base
  - **negative_test:**
    TestMiniMemoryModelV5RawPointerUnsafeContractCases,<!--
-->TestMemoryIdealV5ProjectsRawPointerUnsafeContractFacts
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-UNSAFE-003
  - **claim:** runtime-checkable unsafe contracts may validate nonnull/alignment/length only
  - **source_fact_id:** plir:rawUnsafeV5:op_runtime_contract:unsafe_contract_runtime_checkable
  - **validator:** unsafe_runtime_contract_validator
  - **report_row:** unsafe_contract_runtime_checkable
  - **negative_test:**
    TestMiniMemoryModelV5RawPointerUnsafeContractCases,<!--
-->TestMemoryIdealV5ProjectsRawPointerUnsafeContractFacts
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-UNSAFE-004
  - **claim:** unsafe noalias/lifetime/region contracts remain static-untrusted unless separately
    proven
  - **source_fact_id:** plir:rawUnsafeV5:op_static_contract:unsafe_contract_static_untrusted
  - **validator:** unsafe_static_contract_validator
  - **report_row:** unsafe_contract_static_untrusted
  - **negative_test:**
    TestMiniMemoryModelV5RawPointerUnsafeContractCases,<!--
-->TestValidateMemoryReportRejectsValidatedNoAliasWithUnknownAliasState,<!--
-->TestValidateMemoryReportRejectsBroadNoAliasClaim
  - **target_level:** linux-x64:narrow
  - **status:** conservative

## Validator

Run:

```bash
go run ./tools/cmd/validate-memory-correlation --file \
  docs/audits/memory/ideal-v5-v7/memory-ideal-vslice-v5-correlation.md
```

The validator checks this v5 table shape:

- every row has a `requirement_id`;
- every row has a `source_fact_id`;
- every row names a `validator`;
- every row names at least one `negative_test`;
- `status` is one of `validated`, `validated_narrow`, `conservative`, `rejected`, `future`, or
  `explicit_non_goal`;
- the row set is exactly `MEM-UNSAFE-001`, `MEM-UNSAFE-002`, `MEM-UNSAFE-003`, and `MEM-UNSAFE-004`.

## Update Policy

Unknown external raw pointers remain `unsafe_unknown` and may not produce `safe_known`,
`provenance_known`, or `no_alias` facts. Verified `core.alloc_bytes` roots may produce bounded
allocation-base metadata, but the metadata remains unsafe-origin evidence. Runtime-checkable unsafe
contracts are limited to nonnull, alignment, and length/bounds. Unsafe noalias, lifetime, and region
contracts remain static-untrusted unless a separate later proof exists.

This document does not claim arbitrary external pointer safety, an FFI lifetime system, broad unsafe
noalias, safe wrapper promotion, actor/task/runtime expansion, target parity, or performance.
