# Memory Ideal Vertical Slice v10 Async Cancellation Correlation

Status: accepted narrow correlation target for `MEM-ASYNC-010`.

This table is intentionally exact. It adds only compiler-visible async cancellation and structured
boundary conservatism evidence. It does not add production actor runtime proof, a distributed actor
memory model, a full async lifetime system, complete structured concurrency proof, target parity,
performance evidence, broad noalias, arbitrary FFI/runtime lifetime proof, arbitrary external
pointer safety, a clean-release claim, or a "Memory 100%" claim.

- **requirement_id:** MEM-ASYNC-001
  - **claim:** borrowed value may be used only before suspension when proven local and non-escaping
  - **source_fact_id:** memorymodel:asyncV10:preawait:local_borrow_before_suspension
  - **validator:** pre_await_local_borrow_validator
  - **report_row:** pre_await_local_borrow_validated
  - **negative_test:**
    TestMiniMemoryModelV10AsyncCancellationStructuredBoundaryCases,<!--
-->TestMemoryIdealV10ProjectsAsyncCancellationBoundaryFacts
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-ASYNC-002
  - **claim:** borrowed value crossing await or suspend remains conservative or rejected
  - **source_fact_id:** memorymodel:asyncV10:postawait:borrow_after_suspension_conservative
  - **validator:** post_await_borrow_conservative_validator
  - **report_row:** post_await_borrow_conservative
  - **negative_test:**
    TestMiniMemoryModelV10AsyncCancellationStructuredBoundaryCases,<!--
-->TestMemoryIdealV10ProjectsAsyncCancellationBoundaryFacts
  - **target_level:** linux-x64:narrow
  - **status:** conservative

- **requirement_id:** MEM-ASYNC-003
  - **claim:** cancellation path invalidates borrowed task-owned lifetime assumptions
  - **source_fact_id:** memorymodel:asyncV10:cancel:borrow_lifetime_invalidated
  - **validator:** cancellation_lifetime_invalidation_validator
  - **report_row:** cancellation_borrow_lifetime_invalidated
  - **negative_test:**
    TestMiniMemoryModelV10AsyncCancellationStructuredBoundaryCases,<!--
-->TestMemoryIdealV10ProjectsAsyncCancellationBoundaryFacts
  - **target_level:** linux-x64:narrow
  - **status:** rejected

- **requirement_id:** MEM-ASYNC-004
  - **claim:** task group structured concurrency boundary cannot validate broad noalias
  - **source_fact_id:** memorymodel:asyncV10:taskgroup:task_group_noalias_conservative
  - **validator:** task_group_boundary_conservative_validator
  - **report_row:** task_group_noalias_conservative
  - **negative_test:**
    TestMiniMemoryModelV10AsyncCancellationStructuredBoundaryCases,<!--
-->TestMemoryIdealV10ProjectsAsyncCancellationBoundaryFacts,<!--
-->TestValidateMemoryReportRejectsBroadNoAliasClaim
  - **target_level:** linux-x64:narrow
  - **status:** conservative

- **requirement_id:** MEM-ASYNC-005
  - **claim:** actor reentrant callback boundary keeps borrow and storage conservative unless
    separately proven
  - **source_fact_id:** memorymodel:asyncV10:actor:actor_reentrant_callback_conservative
  - **validator:** actor_reentrant_callback_boundary_validator
  - **report_row:** actor_reentrant_callback_conservative
  - **negative_test:**
    TestMiniMemoryModelV10AsyncCancellationStructuredBoundaryCases,<!--
-->TestMemoryIdealV10ProjectsAsyncCancellationBoundaryFacts
  - **target_level:** linux-x64:narrow
  - **status:** conservative

## Notes

- `MemoryFactGraph` remains the truth source.
- `tetra.memory-report.v1` rows remain projections.
- `validate-memory-correlation` recognizes exactly the five `MEM-ASYNC-*` rows and rejects missing,
  extra, or widened v10 rows.
- `pre_await_local_borrow_validated` validates only a compiler-visible local non-escaping borrow
  before suspension.
- Post-await, cancellation, task-group, and actor reentrant callback rows stay conservative or
  rejected unless a later narrow proof exists.
