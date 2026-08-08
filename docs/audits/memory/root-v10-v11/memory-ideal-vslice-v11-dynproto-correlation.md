# Memory Ideal Vertical Slice v11 Dynamic Protocol Correlation

Status: accepted narrow correlation target for `MEM-DYNPROTO-011`.

This table is the exact v11 row set. `MemoryFactGraph` remains the truth source;
`tetra.memory-report.v1` rows are projections.

- **requirement_id:** MEM-DYNPROTO-001
  - **claim:** dynamic existential or protocol borrow carriers remain conservative unless statically
    resolved
  - **source_fact_id:** memorymodel:dynprotoV11:dynamic:existential_borrow_conservative
  - **validator:** dynamic_existential_borrow_conservative_validator
  - **report_row:** dynamic_existential_borrow_conservative
  - **negative_test:**
    TestMiniMemoryModelV11DynamicProtocolWitnessCases,<!--
-->TestMemoryIdealV11ProjectsDynamicProtocolWitnessFacts
  - **target_level:** linux-x64:narrow
  - **status:** conservative

- **requirement_id:** MEM-DYNPROTO-002
  - **claim:** static witness or conformance proof may carry borrow facts only with compiler-owned
    parent fact
  - **source_fact_id:** memorymodel:dynprotoV11:witness:static_witness_parent_fact
  - **validator:** static_witness_parent_fact_validator
  - **report_row:** static_witness_borrow_parent_validated
  - **negative_test:**
    TestMiniMemoryModelV11DynamicProtocolWitnessCases,<!--
-->TestMemoryIdealV11ProjectsDynamicProtocolWitnessFacts,<!--
-->TestValidateMemoryReportRejectsV11DerivedRowsWithoutParent
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

- **requirement_id:** MEM-DYNPROTO-003
  - **claim:** dynamic protocol dispatch cannot validate broad noalias
  - **source_fact_id:** memorymodel:dynprotoV11:dispatch:dynamic_protocol_noalias_rejected
  - **validator:** dynamic_protocol_noalias_rejection_validator
  - **report_row:** dynamic_protocol_noalias_rejected
  - **negative_test:**
    TestMiniMemoryModelV11DynamicProtocolWitnessCases,<!--
-->TestValidateMemoryReportRejectsBroadNoAliasClaim
  - **target_level:** linux-x64:narrow
  - **status:** rejected

- **requirement_id:** MEM-DYNPROTO-004
  - **claim:** witness or conformance table lookup cannot promote unsafe dynamic unknown provenance
    to safe_known
  - **source_fact_id:** memorymodel:dynprotoV11:witness:witness_provenance_promotion_rejected
  - **validator:** witness_provenance_promotion_validator
  - **report_row:** witness_provenance_promotion_rejected
  - **negative_test:**
    TestMiniMemoryModelV11DynamicProtocolWitnessCases,<!--
-->TestValidateMemoryReportRejectsSafeKnownFromUnsafeUnknown
  - **target_level:** linux-x64:narrow
  - **status:** rejected

- **requirement_id:** MEM-DYNPROTO-005
  - **claim:** protocol or existential dispatch report rows preserve source_fact_id cost_class and
    normal_build_check
  - **source_fact_id:** report:v11:dynproto:protocol_dispatch_report_integrity
  - **validator:** protocol_dispatch_report_integrity_validator
  - **report_row:** protocol_dispatch_report_integrity
  - **negative_test:**
    TestMemoryIdealV11ProjectsDynamicProtocolWitnessFacts,<!--
-->TestValidateMemoryReportRejectsV11ProtocolDispatchIntegrityWithoutReport<!--
-->Fields,TestValidateReportProjectionRejectsAlteredCostClass,<!--
-->TestValidateReportProjectionRejectsDroppedNormalBuildCheck
  - **target_level:** linux-x64:narrow
  - **status:** validated_narrow

## Validator Discipline

- `validate-memory-correlation` recognizes exactly the five
  `MEM-DYNPROTO-*` rows and rejects missing, extra, or widened v11 rows.
- Dynamic existential/protocol carriers stay conservative unless statically
  resolved by compiler-owned evidence.
- Static witness/conformance rows require a parent fact and do not carry broad
  runtime or ABI claims.
- Dynamic protocol noalias and unsafe/unknown witness provenance promotion are
  rejected.
- Report integrity rows preserve `source_fact_id`, `cost_class`, and
  `normal_build_check`.

## Nonclaims

No full trait-object/existential runtime proof, complete witness-table ABI
safety proof, production dynamic dispatch runtime safety claim, target parity,
performance claim, broad noalias, arbitrary unsafe/external pointer promotion,
"Memory 100%", or clean-release claim while the worktree is dirty.
