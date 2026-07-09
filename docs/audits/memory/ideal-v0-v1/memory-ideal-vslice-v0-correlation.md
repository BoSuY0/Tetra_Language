# Memory Ideal Vertical Slice v0 Correlation

Status: validated

This A1-lite matrix is intentionally minimal. It exists only to correlate the three Memory Ideal
Vertical Slice v0 rows. It is not a universal release correlation engine and does not replace
`MemoryFactGraph` as the source of truth.

- **requirement_id:** MEM-REP-001
  - **claim:** safe representation metadata cannot be assigned by user code
  - **source_fact_id:** semantics:representation-metadata:not-user-assignable
  - **validator:** representation_namespace_validator
  - **report_row:** safe_representation_metadata:not_user_assignable
  - **negative_test:** metadata_assignment_rejected
  - **target_level:** all:semantics
  - **status:** validated

- **requirement_id:** MEM-BORROW-001
  - **claim:** borrowed slice/String byte view through struct or optional cannot escape its source
    owner
  - **source_fact_id:** plir:borrowAggregate:f_struct_borrow:aggregate_contains_borrow
  - **validator:** borrow_aggregate_escape_validator
  - **report_row:** aggregate_contains_borrow, optional_contains_borrow
  - **negative_test:** TestBorrowedAggregateEscapeDiagnostics,
    TestOwnershipRejectsBorrowedSliceOptionalPayloadGlobalAssignment
  - **target_level:** linux-x64:narrow
  - **status:** validated

- **requirement_id:** MEM-ALIAS-001
  - **claim:** unique local and sequential inout are narrow-exclusive; alias use during active inout
    is rejected
  - **source_fact_id:** plir:mutate:f_no_alias:no_alias_validated_narrow_sequential_inout
  - **validator:** alias_interval_validator
  - **report_row:** no_alias_validated_narrow_unique_local,
    no_alias_validated_narrow_sequential_inout
  - **negative_test:** TestOwnershipRejectsBorrowInoutAlias,
    TestOwnershipRejectsOverlappingMutableInoutSliceBorrow
  - **target_level:** linux-x64:narrow
  - **status:** validated

## Validator

Run:

```bash
go run ./tools/cmd/validate-memory-correlation --file \
  docs/audits/memory/ideal-v0-v1/memory-ideal-vslice-v0-correlation.md
```

The validator only checks the v0 table shape:

- every row has a `requirement_id`;
- every row has a `source_fact_id`;
- every row names a `validator`;
- every row names at least one `negative_test`;
- `status` is one of `validated`, `conservative`, `rejected`, `future`, or `explicit_non_goal`;
- the row set is exactly `MEM-REP-001`, `MEM-BORROW-001`, and `MEM-ALIAS-001`.

## Update Policy

The final audit uses narrower prose such as `validated_narrow`, but this matrix intentionally uses
the limited v0 validator status vocabulary from the plan. The B2a and B3a rows are validated only
for the explicit v0 surface and remain bounded by the final audit nonclaims.
