package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateMemoryReportAcceptsSchemaV2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	if err := os.WriteFile(
		path,
		[]byte(canonicalMemoryReportString(t, validSchemaV2MemoryReport())),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := validateMemoryReport(path); err != nil {
		t.Fatalf("validateMemoryReport failed: %v", err)
	}
}

func TestReadMemoryReportAcceptsCurrentProducerMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [{
    "contract_schema": "tetra.semantic.function-contract.v1",
    "contract_digest": "sha256:fixture",
    "domain_kind": "actor",
    "domain_id": "domain:actor:1",
    "domain_owner_id": "actor:1",
    "transfer_kind": "move",
    "transfer_proof_id": "proof:transfer:1",
    "source_consumed": true,
    "live_borrow_crossing": false,
    "destination_active": true
  }]
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readMemoryReport(path); err != nil {
		t.Fatalf("readMemoryReport rejected current memoryfacts.ReportRow metadata: %v", err)
	}
}

func TestValidateMemoryReportRejectsValidatedClaimWithoutFact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"source_fact_id": "fact:raw:root"`,
		`"source_fact_id": ""`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "source_fact_id") {
		t.Fatalf("validateMemoryReport error = %v, want source_fact_id rejection", err)
	}
}

func TestValidateMemoryReportRejectsStorageClaimWithoutArtifact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": ""`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "lowered_artifact_id") {
		t.Fatalf(
			"validateMemoryReport error = %v, want lowered_artifact_id rejection",
			err,
		)
	}
}

func TestValidateMemoryReportWithAllocReportRejectsFakeLoweredArtifactID(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "ir:main:missing:Heap"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(validSchemaV2AllocationReport()), 0o644); err != nil {
		t.Fatal(err)
	}

	err := validateMemoryReportWithAllocReport(reportPath, allocPath)
	if err == nil || !strings.Contains(err.Error(), "lowered_artifact_id") ||
		!strings.Contains(err.Error(), "allocation report") {
		t.Fatalf(
			"validateMemoryReportWithAllocReport error = %v, want fake lowered_artifact_id rejection",
			err,
		)
	}
}

func TestValidateMemoryReportWithAllocReportAcceptsMatchingLoweredArtifactID(
	t *testing.T,
) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0:Heap"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(validSchemaV2AllocationReport()), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := validateMemoryReportWithAllocReport(reportPath, allocPath); err != nil {
		t.Fatalf("validateMemoryReportWithAllocReport failed: %v", err)
	}
}

func TestValidateMemoryReportWithAllocReportAcceptsExplicitLoweredArtifactID(
	t *testing.T,
) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	const explicitID = "ir:main:40:40:alloc_bytes"
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "`+explicitID+`"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocReport := strings.Replace(
		validSchemaV2AllocationReport(),
		`"actual_lowering_storage": "Heap",`,
		`"actual_lowering_storage": "Heap",
          "lowered_artifact_id": "`+explicitID+`",`,
		1,
	)
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(allocReport), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := validateMemoryReportWithAllocReport(reportPath, allocPath); err != nil {
		t.Fatalf("validateMemoryReportWithAllocReport failed: %v", err)
	}
}

func TestValidateMemoryReportWithAllocReportAllowsLoweringStyleSiteIDs(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	const explicitID = "ir:main:40:40:alloc_bytes"
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"site_id": "alloc:main:1:1",`,
		`"site_id": "`+explicitID+`",
      "allocation_site_id": "core.__alloc_bytes_internal",`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "`+explicitID+`"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocReport := strings.Replace(
		validSchemaV2AllocationReport(),
		`"actual_lowering_storage": "Heap",`,
		`"actual_lowering_storage": "Heap",
          "lowered_artifact_id": "`+explicitID+`",`,
		1,
	)
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(allocReport), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := validateMemoryReportWithAllocReport(reportPath, allocPath); err != nil {
		t.Fatalf("validateMemoryReportWithAllocReport failed: %v", err)
	}
}

func TestValidateMemoryReportWithAllocReportAcceptsDomainMetadata(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0:Heap"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocReport := strings.Replace(
		validSchemaV2AllocationReport(),
		`"reason": "fixture allocation report row"`,
		`"reason": "fixture allocation report row",
          "domain": {
            "domain_id": "domain:process",
            "kind": "process",
            "owner_kind": "process",
            "owner_id": "current",
            "lifetime": "process",
            "requested_bytes": 17,
            "reserved_bytes": 32
          }`,
		1,
	)
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(allocReport), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := validateMemoryReportWithAllocReport(reportPath, allocPath); err != nil {
		t.Fatalf(
			"validateMemoryReportWithAllocReport rejected allocation domain metadata: %v",
			err,
		)
	}
}

func TestValidateMemoryReportWithAllocReportRejectsInvalidDomainMetadata(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0:Heap"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocReport := strings.Replace(
		validSchemaV2AllocationReport(),
		`"reason": "fixture allocation report row"`,
		`"reason": "fixture allocation report row",
          "domain": {
            "domain_id": "domain:process",
            "kind": "mystery",
            "owner_kind": "process",
            "owner_id": "current",
            "lifetime": "process"
          }`,
		1,
	)
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(allocReport), 0o644); err != nil {
		t.Fatal(err)
	}

	err := validateMemoryReportWithAllocReport(reportPath, allocPath)
	if err == nil || !strings.Contains(err.Error(), "unknown domain kind") {
		t.Fatalf(
			"validateMemoryReportWithAllocReport error = %v, want domain kind rejection",
			err,
		)
	}
}

func TestValidateMemoryReportWithAllocReportRejectsMissingAllocationLengthContract(
	t *testing.T,
) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0:Heap"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocReport := validSchemaV2AllocationReport()
	for _, field := range []string{
		"builtin",
		"length_status",
		"zero_guard_status",
		"negative_guard_status",
		"overflow_guard_status",
	} {
		allocReport = removeJSONLineContaining(allocReport, `"`+field+`":`)
	}
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(allocReport), 0o644); err != nil {
		t.Fatal(err)
	}

	err := validateMemoryReportWithAllocReport(reportPath, allocPath)
	if err == nil || !strings.Contains(err.Error(), "length_status") ||
		!strings.Contains(err.Error(), "zero_guard_status") {
		t.Fatalf(
			"validateMemoryReportWithAllocReport error = %v, want allocation length contract rejection",
			err,
		)
	}
}

func TestValidateMemoryReportWithAllocReportRejectsHeapAllocationWithoutReasonCodes(
	t *testing.T,
) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0:Heap"`,
		1,
	)
	if err := os.WriteFile(reportPath, []byte(canonicalMemoryReportString(t, raw)), 0o644); err != nil {
		t.Fatal(err)
	}
	allocReport := removeJSONLineContaining(
		validSchemaV2AllocationReport(),
		`"reason_codes":`,
	)
	allocReport = removeJSONLineContaining(allocReport, `"heap_reason_codes":`)
	allocPath := filepath.Join(dir, "alloc-report.json")
	if err := os.WriteFile(allocPath, []byte(allocReport), 0o644); err != nil {
		t.Fatal(err)
	}

	err := validateMemoryReportWithAllocReport(reportPath, allocPath)
	if err == nil || !strings.Contains(err.Error(), "heap_reason_codes") {
		t.Fatalf(
			"validateMemoryReportWithAllocReport error = %v, want heap_reason_codes rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsPartialStorageFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"actual_lowering_storage": "Heap"`,
		`"actual_lowering_storage": ""`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil ||
		!strings.Contains(err.Error(), "planned_storage and actual_lowering_storage") {
		t.Fatalf("validateMemoryReport error = %v, want paired storage rejection", err)
	}
}

func TestValidateMemoryReportRejectsUnknownStorageClass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"planned_storage": "Heap"`,
		`"planned_storage": "Mystery"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unknown planned_storage") {
		t.Fatalf("validateMemoryReport error = %v, want unknown storage rejection", err)
	}
}

func TestValidateMemoryReportRejectsIslandBackedRowMissingEpoch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"source_fact_id": "fact:raw:root"`,
		("\"island_id\": \"islan"+
			"d:main:0\",")+"\n      "+("\"base_id\": \"alloc:m"+
			"ain:0\",")+"\n      "+("\"source_fact_id\": \""+
			"fact:raw:root\""),
		1,
	)
	raw = strings.Replace(
		raw,
		`"planned_storage": "Heap"`,
		`"planned_storage": "ExplicitIsland"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"actual_lowering_storage": "Heap"`,
		`"actual_lowering_storage": "ExplicitIsland"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"cost_class": "zero_cost_proven"`,
		`"cost_class": "instrumentation_only"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "epoch") {
		t.Fatalf("validateMemoryReport error = %v, want missing epoch rejection", err)
	}
}

func TestValidateMemoryReportRejectsValidatedStackClaimLoweringAsHeap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"claim": "allocation_base_metadata"`,
		`"claim": "storage_lowering"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"source_stage": "validation"`,
		`"source_stage": "allocplan"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"provenance_class": "unsafe_verified_root"`,
		`"provenance_class": "safe_owned"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"unsafe_class": "unsafe_verified_root"`,
		`"unsafe_class": "safe"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"planned_storage": "Heap"`,
		`"planned_storage": "Stack"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil ||
		!strings.Contains(err.Error(), "validated Stack claim cannot lower as Heap") {
		t.Fatalf(
			"validateMemoryReport error = %v, want stack heap-fallback rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsValidatedTaskActorRegionStorageWithoutRuntimeProof(
	t *testing.T,
) {
	for _, storage := range []string{"TaskRegion", "ActorMoveRegion"} {
		t.Run(storage, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "storage_lowering"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "allocplan"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "safe_owned"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "safe"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"planned_storage": "Heap"`,
				`"planned_storage": "`+storage+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"actual_lowering_storage": "Heap"`,
				`"actual_lowering_storage": "`+storage+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"lowered_artifact_id": "ir:main:alloc_bytes:0"`,
				`"lowered_artifact_id": "ir:main:boundary:`+storage+`"`,
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "runtime") {
				t.Fatalf(
					"validateMemoryReport error = %v, want runtime proof rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsValidatedClaimWithoutValidatorName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"validator_name": "raw_bounds_validator"`,
		`"validator_name": ""`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "validator_name") {
		t.Fatalf("validateMemoryReport error = %v, want validator_name rejection", err)
	}
}

func TestValidateMemoryReportRejectsWhitespaceRequiredFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"source_fact_id": "fact:raw:root"`,
		`"source_fact_id": "   "`,
		1,
	)
	raw = strings.Replace(raw, `"site_id": "alloc:main:1:1"`, `"site_id": "   "`, 1)
	raw = strings.Replace(
		raw,
		`"claim": "allocation_base_metadata"`,
		`"claim": "   "`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "source_fact_id") ||
		!strings.Contains(err.Error(), "site_id") ||
		!strings.Contains(err.Error(), "claim") {
		t.Fatalf(
			"validateMemoryReport error = %v, want whitespace required-field rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsDuplicateSourceFactID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		"\n    }\n  ]",
		("\n    },\n    {\n      \"program_id\": \"program\",\n      \"f" +
			"unction_id\": \"main\",\n      \"site_id\": \"alloc:main:1:2\"" +
			",\n      \"source_fact_id\": \"fact:raw:root\",\n      \"sourc" +
			"e_stage\": \"validation\",\n      \"claim\": \"allocation_base" +
			"_metadata\",\n      \"claim_level\": \"validated\",\n      \"p" +
			"rovenance_class\": \"unsafe_verified_root\",\n      \"unsafe_c" +
			"lass\": \"unsafe_verified_root\",\n      \"planned_storage\": " +
			"\"Heap\",\n      \"actual_lowering_storage\": \"Heap\",\n     " +
			" \"lowered_artifact_id\": \"ir:main:alloc_bytes:1\",\n      \"" +
			"validator_name\": \"raw_bounds_validator\",\n      \"validator" +
			"_status\": \"pass\"\n    }\n  ]"),
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "duplicate source_fact_id") {
		t.Fatalf(
			"validateMemoryReport error = %v, want duplicate source_fact_id rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsNonDeterministicSourceFactIDOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		"\n    }\n  ]",
		("\n    },\n    {\n      \"program_id\": \"program\",\n      \"f" +
			"unction_id\": \"main\",\n      \"site_id\": \"alloc:main:1:2\"" +
			",\n      \"source_fact_id\": \"fact:aaa:root\",\n      \"sourc" +
			"e_stage\": \"validation\",\n      \"claim\": \"allocation_base" +
			"_metadata\",\n      \"claim_level\": \"validated\",\n      \"p" +
			"rovenance_class\": \"unsafe_verified_root\",\n      \"unsafe_c" +
			"lass\": \"unsafe_verified_root\",\n      \"planned_storage\": " +
			"\"Heap\",\n      \"actual_lowering_storage\": \"Heap\",\n     " +
			" \"lowered_artifact_id\": \"ir:main:alloc_bytes:1\",\n      \"" +
			"cost_class\": \"zero_cost_proven\",\n      \"validator_name\":" +
			" \"raw_bounds_validator\",\n      \"validator_status\": \"pass" +
			"\",\n      \"reason\": \"verified core.__alloc_bytes_internal root\"\n   " +
			" }\n  ]"),
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "deterministic") {
		t.Fatalf(
			"validateMemoryReport error = %v, want deterministic source_fact_id order rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsV1DerivedBorrowRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{"enum_payload_contains_borrow", "generic_wrapper_contains_borrow"} {
		t.Run(claim, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "`+claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "plir"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "safe_borrowed"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "safe"`,
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsV2DerivedRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{
		"function_value_contains_borrow",
		"callback_arg_contains_borrow",
		"callback_inout_conservative",
	} {
		t.Run(claim, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "`+claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "plir"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "safe_borrowed"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "safe"`,
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsV3DerivedRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{
		"interface_value_contains_borrow",
		"protocol_dispatch_borrow_conservative",
		"protocol_dispatch_noalias_conservative",
	} {
		t.Run(claim, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "`+claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "plir"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "safe_borrowed"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "safe"`,
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsV4DerivedRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{
		"async_boundary_borrow_conservative",
		"task_boundary_borrow_rejected",
		"actor_boundary_borrow_rejected",
		"boundary_noalias_conservative",
	} {
		t.Run(claim, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "`+claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "plir"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "safe_borrowed"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "safe"`,
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsV5DerivedRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{
		"unsafe_unknown_rejected_safe_facts",
		"unsafe_verified_root_allocation_base",
	} {
		t.Run(claim, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				memoryIdealV5UnsafeContractReport(),
				`"claim": "unsafe_unknown_rejected_safe_facts"`,
				`"claim": "`+claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"parent_fact_id": "fact:unsafe:unknown",`,
				`"parent_fact_id": "",`,
				1,
			)
			if claim == "unsafe_verified_root_allocation_base" {
				raw = strings.Replace(
					raw,
					`"provenance_class": "unsafe_unknown"`,
					`"provenance_class": "unsafe_verified_root"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"unsafe_class": "unsafe_unknown"`,
					`"unsafe_class": "unsafe_verified_root"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"claim_level": "rejected"`,
					`"claim_level": "validated"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"cost_class": "unsupported_rejected"`,
					`"cost_class": "zero_cost_proven"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"validator_name": "unsafe_unknown_fact_validator"`,
					`"validator_name": "unsafe_verified_root_bounds_validator"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"validator_status": "fail"`,
					`"validator_status": "pass"`,
					1,
				)
			}
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsV6BoundsRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{
		"bounds_check_removed_with_proof_id",
		"raw_bounds_runtime_check_normal_build",
	} {
		t.Run(claim, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				memoryIdealV6BoundsReport(),
				`"claim": "bounds_check_removed_with_proof_id"`,
				`"claim": "`+claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"parent_fact_id": "fact:bounds:proof-guard",`,
				`"parent_fact_id": "",`,
				1,
			)
			if claim == "raw_bounds_runtime_check_normal_build" {
				raw = strings.Replace(
					raw,
					`"validator_name": "bounds_proof_id_validator"`,
					`"validator_name": "raw_bounds_width_validator"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"cost_class": "zero_cost_proven"`,
					`"cost_class": "dynamic_check_required"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"provenance_class": "safe_known"`,
					`"provenance_class": "unsafe_checked"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"unsafe_class": "safe"`,
					`"unsafe_class": "unsafe_checked"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"source_stage": "validation"`,
					`"source_stage": "plir"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"reason": "removed bounds check has compiler-owned proof id"`,
					`"normal_build_check": true,
      "reason": "raw bounds uncertainty keeps normal-build check"`,
					1,
				)
			}
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsBoundsProofWithoutTypedProofFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		memoryIdealV6BoundsReport(),
		`"proof_kind": "bounds_check",`,
		`"proof_kind": "",`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "typed proof fields") ||
		!strings.Contains(err.Error(), "proof_kind") {
		t.Fatalf(
			"validateMemoryReport error = %v, want typed proof field rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsSafeViewRetainedBoundsWithoutParent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		memoryIdealV6BoundsReport(),
		`"parent_fact_id": "fact:bounds:retained-window",`,
		`"parent_fact_id": "",`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
		t.Fatalf("validateMemoryReport error = %v, want parent_fact_id rejection", err)
	}
}

func TestValidateMemoryReportRejectsB03CopyIntoRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{
		"copy_into_destination_length_check",
		"copy_into_overlap_rejected",
		"copy_into_overlap_conservative",
	} {
		t.Run(claim, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "`+claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "plir"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "safe_known"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "safe"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"validator_name": "raw_bounds_validator"`,
				`"validator_name": "copy_into_overlap_validator"`,
				1,
			)
			if claim == "copy_into_destination_length_check" {
				raw = strings.Replace(
					raw,
					`"cost_class": "zero_cost_proven"`,
					`"cost_class": "dynamic_check_required"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"reason": "verified core.__alloc_bytes_internal root"`,
					`"normal_build_check": true,
      "reason": "copy_into destination capacity check is retained in normal builds"`,
					1,
				)
			}
			if claim == "copy_into_overlap_rejected" {
				raw = strings.Replace(
					raw,
					`"claim_level": "validated"`,
					`"claim_level": "rejected"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"cost_class": "zero_cost_proven"`,
					`"cost_class": "unsupported_rejected"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"validator_status": "pass"`,
					`"validator_status": "fail"`,
					1,
				)
			}
			if claim == "copy_into_overlap_conservative" {
				raw = strings.Replace(
					raw,
					`"claim_level": "validated"`,
					`"claim_level": "conservative"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"provenance_class": "safe_known"`,
					`"provenance_class": "unsafe_unknown"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"unsafe_class": "safe"`,
					`"unsafe_class": "unsafe_unknown"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"cost_class": "zero_cost_proven"`,
					`"cost_class": "conservative_fallback"`,
					1,
				)
				raw = strings.Replace(
					raw,
					`"validator_status": "pass"`,
					`"validator_status": "not_applicable"`,
					1,
				)
			}
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsTrailingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := validSchemaV2MemoryReport() + "\n" + validSchemaV2MemoryReport()
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "trailing data") {
		t.Fatalf("validateMemoryReport error = %v, want trailing data rejection", err)
	}
}

func TestValidateMemoryReportRejectsUnknownAliasState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"reason": "verified core.__alloc_bytes_internal root"`,
		`"alias_state": "mystery_alias",`+"\n      "+"\"reason\": \"verified core.__alloc_byte"+
			"s_internal root\"",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unknown alias_state") {
		t.Fatalf(
			"validateMemoryReport error = %v, want unknown alias_state rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsValidatedNoAliasWithUnknownAliasState(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"claim": "allocation_base_metadata"`,
		`"claim": "no_alias"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"reason": "verified core.__alloc_bytes_internal root"`,
		`"alias_state": "unknown_alias",`+"\n      "+"\"reason\": \"verified core.__alloc_byte"+
			"s_internal root\"",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "validated no_alias") {
		t.Fatalf(
			"validateMemoryReport error = %v, want validated no_alias rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsSafeKnownFromUnsafeUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"provenance_class": "unsafe_verified_root"`,
		`"provenance_class": "safe_known"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"unsafe_class": "unsafe_verified_root"`,
		`"unsafe_class": "unsafe_unknown"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "safe_known") {
		t.Fatalf("validateMemoryReport error = %v, want safe_known rejection", err)
	}
}

func TestValidateMemoryReportRejectsSafeBorrowedFromUnsafeUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"provenance_class": "unsafe_verified_root"`,
		`"provenance_class": "safe_borrowed"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"unsafe_class": "unsafe_verified_root"`,
		`"unsafe_class": "unsafe_unknown"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"claim": "allocation_base_metadata"`,
		`"claim": "borrowed_imm"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "safe_borrowed") {
		t.Fatalf("validateMemoryReport error = %v, want safe_borrowed rejection", err)
	}
}

func TestValidateMemoryReportRejectsUnsafeUnknownOptimizationClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		conservativeUnknownRawPointerReport(),
		`"claim": "checked_external_unknown"`,
		`"claim": "no_alias"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"reason": "unknown raw pointer remains conservative"`,
		("\"alias_state\": \"mutable_exclusive\""+
			",")+"\n      "+("\"reason\": \"unknown raw pointer rema"+
			"ins conservative\""),
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unsafe_unknown") {
		t.Fatalf(
			"validateMemoryReport error = %v, want unsafe_unknown optimization rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsUnsafeCheckedGenericPromotion(t *testing.T) {
	for _, tc := range []struct {
		name       string
		claim      string
		provenance string
		alias      string
		want       string
	}{
		{name: "safe known", claim: "safe_known", provenance: "safe_known", want: "unsafe_checked"},
		{
			name:       "provenance known",
			claim:      "provenance_known",
			provenance: "unsafe_checked",
			want:       "unsafe_checked",
		},
		{name: "noalias", claim: "no_alias", provenance: "unsafe_checked", alias: `,
      "alias_state": "unique"`, want: "unsafe_checked"},
		{
			name:       "bounds check elimination",
			claim:      "bounds_check_eliminated",
			provenance: "unsafe_checked",
			want:       "proof id",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "`+tc.claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "plir"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "`+tc.provenance+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "unsafe_checked"`+tc.alias,
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf(
					"validateMemoryReport error = %v, want %q rejection",
					err,
					tc.want,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsDynamicRawOffsetZeroCostPromotion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"function_id": "main"`,
		`"function_id": "read_at"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"site_id": "alloc:main:1:1"`,
		`"site_id": "test.tetra:6:17"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"source_span": "main.tetra:1:1"`,
		`"source_span": "test.tetra:6:17"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"source_fact_id": "fact:raw:root"`,
		`"source_fact_id": "fact:dynamic:raw-offset"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0",`+"\n      "+`"source_stage": "validation"`,
		`"source_stage": "plir"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"claim": "allocation_base_metadata"`,
		`"claim": "derived_allocation_offset"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"claim_level": "validated"`,
		`"claim_level": "evidence_only"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"provenance_class": "unsafe_verified_root"`,
		`"provenance_class": "unsafe_checked"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"unsafe_class": "unsafe_verified_root"`,
		`"unsafe_class": "unsafe_checked"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"planned_storage": "Heap",`+"\n      "+`"actual_lowering_storage": "Heap",`+"\n      ",
		"",
		1,
	)
	raw = strings.Replace(
		raw,
		`"validator_name": "raw_bounds_validator"`,
		`"validator_name": ""`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"validator_status": "pass"`,
		`"validator_status": "not_run"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"reason": "verified core.__alloc_bytes_internal root"`,
		`"reason": "core.ptr_add raw_pointer_bounds: checked_external_unknown base:p offset:n"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "dynamic raw") ||
		!strings.Contains(err.Error(), "zero_cost_proven") {
		t.Fatalf(
			"validateMemoryReport error = %v, want dynamic raw zero-cost rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsValidatedCapMemAsProof(t *testing.T) {
	for _, tc := range []struct {
		name  string
		claim string
		alias string
		want  string
	}{
		{name: "safe provenance", claim: "provenance_known", want: "cap.mem"},
		{name: "noalias", claim: "no_alias", alias: `,
      "alias_state": "mutable_exclusive"`, want: "cap.mem"},
		{name: "bounds proof", claim: "index_in_range", want: "cap.mem"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
				`"claim": "allocation_base_metadata"`,
				`"claim": "`+tc.claim+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"source_stage": "validation"`,
				`"source_stage": "plir"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"provenance_class": "unsafe_verified_root"`,
				`"provenance_class": "safe_known"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"unsafe_class": "unsafe_verified_root"`,
				`"unsafe_class": "safe"`+tc.alias,
				1,
			)
			raw = strings.Replace(
				raw,
				`"validator_name": "raw_bounds_validator"`,
				`"validator_name": "cap_mem_authorization_validator"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"reason": "verified core.__alloc_bytes_internal root"`,
				`"reason": "cap.mem authorized raw helper call"`,
				1,
			)
			raw = strings.Replace(
				raw,
				("\"planned_storage\": "+
					"\"Heap\",")+"\n      "+("\"actual_lowering_stor"+
					"age\": \"Heap\",")+"\n      "+(("\"lowered_artifact_id"+
					"\": \"ir:main:all")+
					"oc_bytes:0\","),
				"",
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf(
					"validateMemoryReport error = %v, want %q rejection",
					err,
					tc.want,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsMissingCostClass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		"\n      \"cost_class\": \"zero_cost_proven\",",
		"",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "cost_class") {
		t.Fatalf("validateMemoryReport error = %v, want cost_class rejection", err)
	}
}

func TestValidateMemoryReportRejectsUnknownCostClass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"cost_class": "zero_cost_proven"`,
		`"cost_class": "mystery_cost"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unknown cost_class") {
		t.Fatalf(
			"validateMemoryReport error = %v, want unknown cost_class rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsConservativeZeroCost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"claim": "allocation_base_metadata"`,
		`"claim": "callback_inout_conservative"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"claim_level": "validated"`,
		`"claim_level": "conservative"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"source_stage": "validation"`,
		`"source_stage": "plir"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"provenance_class": "unsafe_verified_root"`,
		`"provenance_class": "unsafe_unknown"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"unsafe_class": "unsafe_verified_root"`,
		`"unsafe_class": "unsafe_unknown"`,
		1,
	)
	raw = strings.Replace(
		raw,
		("\"planned_storage\": "+
			"\"Heap\",")+"\n      "+("\"actual_lowering_stor"+
			"age\": \"Heap\",")+"\n      "+(("\"lowered_artifact_id"+
			"\": \"ir:main:all")+
			"oc_bytes:0\","),
		"",
		1,
	)
	raw = strings.Replace(
		raw,
		`"validator_name": "raw_bounds_validator"`,
		`"validator_name": "callback_alias_conservative_validator"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"validator_status": "pass"`,
		`"validator_status": "not_applicable"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"source_fact_id": "fact:raw:root",`+
			"\n      "+`"parent_fact_id": ""`,
		`"source_fact_id": "fact:callback:boundary",`+
			"\n      "+`"parent_fact_id": "fact:callback:borrow"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "zero_cost_proven") {
		t.Fatalf(
			"validateMemoryReport error = %v, want conservative zero-cost rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsUnvalidatedStorageLoweringZeroCost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"claim": "allocation_base_metadata"`,
		`"claim": "storage_lowering"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"claim_level": "validated"`,
		`"claim_level": "evidence_only"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"source_stage": "validation"`,
		`"source_stage": "allocplan"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"provenance_class": "unsafe_verified_root"`,
		`"provenance_class": "safe_owned"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"unsafe_class": "unsafe_verified_root"`,
		`"unsafe_class": "safe"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"planned_storage": "Heap"`,
		`"planned_storage": "Stack"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"actual_lowering_storage": "Heap"`,
		`"actual_lowering_storage": "Stack"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"validator_name": "raw_bounds_validator"`,
		`"validator_name": ""`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"validator_status": "pass"`,
		`"validator_status": "not_run"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "zero_cost_proven") {
		t.Fatalf(
			"validateMemoryReport error = %v, want storage zero-cost proof rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsDynamicOptimizationWithoutNormalBuildCheck(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"claim": "allocation_base_metadata"`,
		`"claim": "bounds_check_eliminated"`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"cost_class": "zero_cost_proven"`,
		`"cost_class": "dynamic_check_required"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "dynamic_check_required") ||
		!strings.Contains(err.Error(), "normal_build_check") {
		t.Fatalf("validateMemoryReport error = %v, want dynamic check rejection", err)
	}
}
