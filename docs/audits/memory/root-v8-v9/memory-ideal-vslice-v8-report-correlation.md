# Memory Ideal Vertical Slice v8 Report Integrity Correlation

Status: accepted narrow correlation target for `MEM-REPORT-008`.

This table is intentionally exact. It adds only graph/report projection and
claim-drift integrity evidence. It does not add new memory semantics, optimizer
behavior, FFI/runtime proof, target parity, performance evidence, arbitrary
external pointer safety, or a "Memory 100%" claim.

- **requirement_id:** MEM-REPORT-001
  - **claim:** every report row maps to a MemoryFactGraph source fact
  - **source_fact_id:** report:v8:source-map
  - **validator:** report_graph_projection_validator
  - **report_row:** report_graph_projection
  - **negative_test:** TestValidateReportProjectionRejectsUnknownSourceFactID
  - **target_level:** all:report
  - **status:** validated_narrow

- **requirement_id:** MEM-REPORT-002
  - **claim:** every graph fact requiring projection appears in the report
  - **source_fact_id:** report:v8:projection-complete
  - **validator:** report_projection_completeness_validator
  - **report_row:** report_projection_completeness
  - **negative_test:** TestValidateReportProjectionRejectsMissingProjectedGraphFact
  - **target_level:** all:report
  - **status:** validated_narrow

- **requirement_id:** MEM-REPORT-003
  - **claim:** report projection preserves cost_class and normal_build_check
  - **source_fact_id:** report:v8:projection-fields
  - **validator:** cost_class_preservation_validator,normal_build_check_preservation_validator
  - **report_row:** report_projection_field_preservation
  - **negative_test:**
    TestValidateReportProjectionRejectsAlteredCostClass,<!--
-->TestValidateReportProjectionRejectsDroppedNormalBuildCheck
  - **target_level:** all:report
  - **status:** validated_narrow

- **requirement_id:** MEM-REPORT-004
  - **claim:** correlation docs reject extra missing or widened rows
  - **source_fact_id:** report:v8:correlation-exact
  - **validator:** correlation_exact_row_validator
  - **report_row:** correlation_exact_row_set
  - **negative_test:**
    TestValidateMemoryCorrelationRejectsV8MissingClaimDriftRow,<!--
-->TestValidateMemoryCorrelationRejectsV8ExtraRow
  - **target_level:** all:docs
  - **status:** validated_narrow

- **requirement_id:** MEM-REPORT-005
  - **claim:** memory release or audit docs cannot claim broad safety from conservative or rejected
    rows
  - **source_fact_id:** report:v8:claim-drift
  - **validator:** memory_claim_drift_validator
  - **report_row:** memory_claim_drift
  - **negative_test:** TestValidateMemoryCorrelationRejectsV8BroadSafetyClaimDrift
  - **target_level:** all:docs
  - **status:** rejected

## Notes

- `MemoryFactGraph` remains the truth source.
- `tetra.memory-report.v1` rows remain projections.
- `ValidateReportProjection` validates a report against graph facts and rejects
  unknown `source_fact_id`, missing projected facts, altered projection fields,
  and changed `cost_class` or `normal_build_check`.
- `validate-memory-correlation` recognizes the exact v8 row set and rejects
  missing, extra, widened, or broad-safety claim-drift rows for this slice.
