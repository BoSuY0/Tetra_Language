package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"tetra_language/compiler/ir/memoryfacts"
)

func TestValidateMemoryReportRejectsBareBoundsCheckEliminatedWithoutProofID(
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
		`"validator_name": "bounds_proof_id_validator"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "proof id") {
		t.Fatalf("validateMemoryReport error = %v, want proof id rejection", err)
	}
}

func TestValidateMemoryReportRejectsUnsafeUnknownZeroCost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		conservativeUnknownRawPointerReport(),
		`"cost_class": "conservative_fallback"`,
		`"cost_class": "zero_cost_proven"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unsafe_unknown") ||
		!strings.Contains(err.Error(), "zero_cost_proven") {
		t.Fatalf(
			"validateMemoryReport error = %v, want unsafe zero-cost rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsUnsafeUnknownProvenanceKnownClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		conservativeUnknownRawPointerReport(),
		`"claim": "checked_external_unknown"`,
		`"claim": "provenance_known"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unsafe_unknown") {
		t.Fatalf(
			"validateMemoryReport error = %v, want unsafe_unknown provenance_known rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsUnsafeVerifiedRootGenericClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
		`"claim": "allocation_base_metadata"`,
		`"claim": "provenance_known"`,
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
		("\"planned_storage\": "+
			"\"Heap\",")+"\n      "+("\"actual_lowering_stor"+
			"age\": \"Heap\",")+"\n      "+("\"validator_name\": \""+
			"\""),
		`"validator_name": ""`,
		1,
	)
	raw = strings.Replace(
		raw,
		`"lowered_artifact_id": "ir:main:alloc_bytes:0",`+"\n      "+`"source_stage"`,
		`"source_stage"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unsafe_verified_root") {
		t.Fatalf(
			"validateMemoryReport error = %v, want unsafe_verified_root generic-claim rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsUnsafeUnknownTrustedStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	raw := strings.Replace(
		validSchemaV2MemoryReport(),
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
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateMemoryReport(path)
	if err == nil || !strings.Contains(err.Error(), "unsafe_unknown") {
		t.Fatalf(
			"validateMemoryReport error = %v, want unsafe_unknown trusted-storage rejection",
			err,
		)
	}
}

func TestValidateMemoryReportRejectsUnsafeVerifiedRootTrustedStorage(t *testing.T) {
	for _, storage := range []string{"Stack", "Region", "FunctionTempRegion"} {
		t.Run(storage, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "memory-report.json")
			raw := strings.Replace(
				validSchemaV2MemoryReport(),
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
				`"lowered_artifact_id": "ir:main:ffi:`+storage+`"`,
				1,
			)
			raw = strings.Replace(
				raw,
				`"reason": "verified core.__alloc_bytes_internal root"`,
				`"reason": "raw FFI root must not become trusted storage"`,
				1,
			)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateMemoryReport(path)
			if err == nil || !strings.Contains(err.Error(), "unsafe_verified_root") ||
				!strings.Contains(err.Error(), "trusted storage") {
				t.Fatalf(
					"validateMemoryReport error = %v, want unsafe_verified_root trusted-storage rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportAcceptsConservativeUnknownRawPointer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	if err := os.WriteFile(
		path,
		[]byte(canonicalMemoryReportString(t, conservativeUnknownRawPointerReport())),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := validateMemoryReport(path); err != nil {
		t.Fatalf("validateMemoryReport conservative unknown raw pointer: %v", err)
	}
}

func TestValidateMemoryReportAcceptsRawSliceRejectedEvidenceRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	if err := os.WriteFile(
		path,
		[]byte(canonicalMemoryReportString(t, rawSliceRejectedMemoryReport())),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := validateMemoryReport(path); err != nil {
		t.Fatalf("validateMemoryReport raw slice rejected evidence: %v", err)
	}
}

func TestValidateMemoryReportAcceptsMemoryIdealV5UnsafeContractRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory-report.json")
	if err := os.WriteFile(
		path,
		[]byte(canonicalMemoryReportString(t, memoryIdealV5UnsafeContractReport())),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := validateMemoryReport(path); err != nil {
		t.Fatalf("validateMemoryReport v5 unsafe contract rows: %v", err)
	}
}

func TestValidateMemoryReportAcceptsMemoryIdealV7FFIRows(t *testing.T) {
	if err := validateMemoryReportString(
		t,
		canonicalMemoryReportString(t, memoryIdealV7FFIReport()),
	); err != nil {
		t.Fatalf("validateMemoryReport v7 FFI rows: %v", err)
	}
}

func TestValidateMemoryReportRejectsV7DerivedFFIRowsWithoutParent(t *testing.T) {
	for _, claim := range []string{
		"ffi_call_may_retain_borrow",
		"ffi_noalias_invalidated_by_external_call",
		"safe_wrapper_promotion_rejected_without_contract",
		"external_pointer_provenance_rejected",
	} {
		t.Run(claim, func(t *testing.T) {
			err := validateMemoryReportString(
				t,
				memoryIdealV7ParentlessFFIReport(claim),
			)
			if err == nil || !strings.Contains(err.Error(), "parent_fact_id") {
				t.Fatalf(
					"validateMemoryReport error = %v, want parent_fact_id rejection",
					err,
				)
			}
		})
	}
}

func TestValidateMemoryReportRejectsValidatedCallbackInoutConservativeRow(
	t *testing.T,
) {
	raw := `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "callbackBoundary",
      "site_id": "test.tetra:5:5",
      "source_fact_id": "fact:callback:boundary",
      "parent_fact_id": "fact:callback:borrowed-mut",
      "source_stage": "plir",
      "claim": "callback_inout_conservative",
      "claim_level": "validated",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "alias_state": "invalidated_by_call",
      "cost_class": "conservative_fallback",
      "validator_name": "callback_alias_conservative_validator",
      "validator_status": "pass",
      "reason": "callback inout boundary cannot validate noalias"
    }
  ]
}`
	err := validateMemoryReportString(t, raw)
	if err == nil || !strings.Contains(err.Error(), "conservative") {
		t.Fatalf(
			"validateMemoryReport error = %v, want conservative noalias boundary validation rejection",
			err,
		)
	}
}

func validateMemoryReportString(t *testing.T, raw string) error {
	t.Helper()
	path := filepath.Join(t.TempDir(), "memory-report.json")
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	return validateMemoryReport(path)
}

func canonicalMemoryReportString(t *testing.T, raw string) string {
	t.Helper()
	var report memoryReport
	if err := json.Unmarshal([]byte(raw), &report); err != nil {
		t.Fatalf("parse memory report fixture: %v", err)
	}
	report.SchemaVersion = reportSchemaV2
	report.DomainSummaries = []memoryfacts.ReportDomainSummary{{
		BudgetMode:    memoryfacts.ReportBudgetUnlimited,
		DomainID:      "domain:process",
		DomainKind:    memoryfacts.DomainProcess,
		DomainOwnerID: "current",
	}}
	report.BudgetRollup = memoryfacts.ReportBudgetRollup{UnlimitedDomainCount: 1}
	sort.SliceStable(report.Rows, func(i, j int) bool {
		return compareMemoryReportRows(report.Rows[i], report.Rows[j]) < 0
	})
	out, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("marshal canonical memory report fixture: %v", err)
	}
	var generic any
	if err := json.Unmarshal(out, &generic); err != nil {
		t.Fatalf("parse intermediate memory report fixture: %v", err)
	}
	out, err = json.Marshal(generic)
	if err != nil {
		t.Fatalf("marshal sorted memory report fixture: %v", err)
	}
	return string(append(out, '\n'))
}

func validSchemaV2MemoryReport() string {
	return `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "alloc:main:1:1",
      "source_span": "main.tetra:1:1",
      "source_fact_id": "fact:raw:root",
      "parent_fact_id": "",
      "lowered_artifact_id": "ir:main:alloc_bytes:0",
      "source_stage": "validation",
      "claim": "allocation_base_metadata",
      "claim_level": "validated",
      "provenance_class": "unsafe_verified_root",
      "unsafe_class": "unsafe_verified_root",
      "planned_storage": "Heap",
      "actual_lowering_storage": "Heap",
      "cost_class": "zero_cost_proven",
      "validator_name": "raw_bounds_validator",
      "validator_status": "pass",
      "reason": "verified core.__alloc_bytes_internal root"
    }
  ]
}`
}

func validSchemaV2AllocationReport() string {
	return `{
  "schema_version": 2,
  "kind": "allocation_plan",
  "target": "linux-x64",
  "functions": [
    {
      "name": "main",
      "allocations": [
        {
          "id": "alloc_bytes:0",
          "site_id": "alloc:main:1:1",
          "builtin": "core.__alloc_bytes_internal",
          "length_status": "normal_allocation",
          "zero_guard_status": "invalid_precondition",
          "negative_guard_status": "reject_before_allocation",
          "overflow_guard_status": "reject_before_allocation",
          "planned_storage": "Heap",
          "actual_lowering_storage": "Heap",
          "validation_status": "validated_heap_runtime",
          "lowering_status": "heap_runtime",
          "reason_codes": ["heap.required_dynamic_lifetime"],
          "heap_reason_codes": ["heap.required_dynamic_lifetime"],
          "reason": "fixture allocation report row"
        }
      ]
    }
  ]
}`
}

func removeJSONLineContaining(raw string, needle string) string {
	lines := strings.Split(raw, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if strings.Contains(line, needle) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func memoryIdealV5UnsafeContractReport() string {
	return `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "raw:main:1:1",
      "source_fact_id": "fact:unsafe:unknown:rejected",
      "parent_fact_id": "fact:unsafe:unknown",
      "source_stage": "plir",
      "claim": "unsafe_unknown_rejected_safe_facts",
      "claim_level": "rejected",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "cost_class": "unsupported_rejected",
      "validator_name": "unsafe_unknown_fact_validator",
      "validator_status": "fail",
      "reason": "unsafe_unknown raw pointer cannot produce safe facts or noalias"
    },
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "alloc:main:p",
      "source_fact_id": "fact:unsafe:verified:allocation-base",
      "parent_fact_id": "fact:raw:root",
      "source_stage": "allocplan",
      "claim": "unsafe_verified_root_allocation_base",
      "claim_level": "validated",
      "provenance_class": "unsafe_verified_root",
      "unsafe_class": "unsafe_verified_root",
      "cost_class": "zero_cost_proven",
      "validator_name": "unsafe_verified_root_bounds_validator",
      "validator_status": "pass",
      "reason": "core.__alloc_bytes_internal verified root may project bounded allocation-base metadata"
    },
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "raw:main:2:1",
      "source_fact_id": "fact:unsafe:runtime-contract",
      "source_stage": "plir",
      "claim": "unsafe_contract_runtime_checkable",
      "claim_level": "validated",
      "provenance_class": "unsafe_checked",
      "unsafe_class": "unsafe_checked",
      "cost_class": "dynamic_check_required",
      "normal_build_check": true,
      "validator_name": "unsafe_runtime_contract_validator",
      "validator_status": "pass",
      "reason": "nonnull/alignment/length are runtime-checkable unsafe contracts"
    },
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "raw:main:3:1",
      "source_fact_id": "fact:unsafe:static-contract",
      "source_stage": "plir",
      "claim": "unsafe_contract_static_untrusted",
      "claim_level": "conservative",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "alias_state": "invalidated_by_call",
      "cost_class": "conservative_fallback",
      "validator_name": "unsafe_static_contract_validator",
      "validator_status": "not_applicable",
      "reason": "unsafe noalias/lifetime/region contracts remain static-untrusted"
    }
  ]
}`
}

func memoryIdealV6BoundsReport() string {
	return `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "sum",
      "site_id": "bounds:sum:3",
      "source_fact_id": "fact:bounds:sum:3:removed",
      "parent_fact_id": "fact:bounds:proof-guard",
      "source_stage": "validation",
      "claim": "bounds_check_removed_with_proof_id",
      "claim_level": "validated",
      "provenance_class": "safe_known",
      "unsafe_class": "safe",
      "cost_class": "zero_cost_proven",
      "proof_id": "proof:while:i:xs:1:1",
      "proof_kind": "bounds_check",
      "proof_subject_base_id": "xs",
      "proof_index_value_id": "local:i",
      "proof_operation": "index_load",
      "proof_range": "i in [0, xs.len)",
      "validator_name": "bounds_proof_id_validator",
      "validator_status": "pass",
      "reason": "removed bounds check has compiler-owned proof id"
    },
    {
      "program_id": "program",
      "function_id": "sum",
      "site_id": "bounds:sum:4",
      "source_fact_id": "fact:bounds:sum:4:retained",
      "parent_fact_id": "fact:bounds:retained-window",
      "source_stage": "validation",
      "claim": "bounds_check_retained_dynamic",
      "claim_level": "validated",
      "provenance_class": "safe_known",
      "unsafe_class": "safe",
      "cost_class": "dynamic_check_required",
      "normal_build_check": true,
      "validator_name": "normal_build_bounds_check_validator",
      "validator_status": "pass",
      "reason": "no proof id exists, so bounds check remains in normal build"
    },
    {
      "program_id": "program",
      "function_id": "sum",
      "site_id": "bounds:sum:5",
      "source_fact_id": "fact:bounds:sum:5:missing-proof",
      "source_stage": "validation",
      "claim": "bounds_check_removal_rejected_missing_proof_id",
      "claim_level": "rejected",
      "provenance_class": "safe_known",
      "unsafe_class": "safe",
      "cost_class": "unsupported_rejected",
      "validator_name": "bounds_proof_id_validator",
      "validator_status": "fail",
      "reason": "removed bounds check without proof id is rejected"
    },
    {
      "program_id": "program",
      "function_id": "raw",
      "site_id": "raw:load:1",
      "source_fact_id": "fact:raw:bounds:check",
      "parent_fact_id": "fact:raw:gateway",
      "source_stage": "plir",
      "claim": "raw_bounds_runtime_check_normal_build",
      "claim_level": "validated",
      "provenance_class": "unsafe_checked",
      "unsafe_class": "unsafe_checked",
      "cost_class": "dynamic_check_required",
      "normal_build_check": true,
      "validator_name": "raw_bounds_width_validator",
      "validator_status": "pass",
      "reason": "raw bounds uncertainty keeps a normal-build check or trap"
    }
  ]
}`
}

func memoryIdealV7FFIReport() string {
	return `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "ffiV7",
      "site_id": "ffi:external:1",
      "source_fact_id": "fact:ffi:external",
      "source_stage": "plir",
      "claim": "ffi_pointer_external_unknown",
      "claim_level": "conservative",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "cost_class": "conservative_fallback",
      "validator_name": "external_pointer_provenance_validator",
      "validator_status": "not_applicable",
      "reason": "external pointer remains unsafe_unknown"
    },
    {
      "program_id": "program",
      "function_id": "ffiV7",
      "site_id": "ffi:call:1",
      "source_fact_id": "fact:ffi:retain-borrow",
      "parent_fact_id": "fact:ffi:external",
      "source_stage": "plir",
      "claim": "ffi_call_may_retain_borrow",
      "claim_level": "conservative",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "cost_class": "conservative_fallback",
      "validator_name": "ffi_lifetime_conservative_validator",
      "validator_status": "not_applicable",
      "reason": "external call may retain borrowed pointer"
    },
    {
      "program_id": "program",
      "function_id": "ffiV7",
      "site_id": "ffi:wrap:1",
      "source_fact_id": "fact:ffi:safe-wrapper-rejected",
      "parent_fact_id": "fact:ffi:external",
      "source_stage": "plir",
      "claim": "safe_wrapper_promotion_rejected_without_contract",
      "claim_level": "rejected",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "cost_class": "unsupported_rejected",
      "validator_name": "safe_wrapper_promotion_validator",
      "validator_status": "fail",
      "reason": "safe wrapper promotion from external pointer requires compiler-owned contract"
    },
    {
      "program_id": "program",
      "function_id": "ffiV7",
      "site_id": "ffi:call:2",
      "source_fact_id": "fact:ffi:noalias-invalidated",
      "parent_fact_id": "fact:ffi:external",
      "source_stage": "plir",
      "claim": "ffi_noalias_invalidated_by_external_call",
      "claim_level": "conservative",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "alias_state": "invalidated_by_call",
      "cost_class": "conservative_fallback",
      "validator_name": "ffi_noalias_conservative_validator",
      "validator_status": "not_applicable",
      "reason": "external call invalidates broad noalias"
    },
    {
      "program_id": "program",
      "function_id": "ffiV7",
      "site_id": "ffi:external:2",
      "source_fact_id": "fact:ffi:external-provenance-rejected",
      "parent_fact_id": "fact:ffi:external",
      "source_stage": "plir",
      "claim": "external_pointer_provenance_rejected",
      "claim_level": "rejected",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "cost_class": "unsupported_rejected",
      "validator_name": "external_pointer_provenance_validator",
      "validator_status": "fail",
      "reason": "external pointer cannot become provenance_known without compiler-owned proof"
    }
  ]
}`
}

func memoryIdealV7ParentlessFFIReport(claim string) string {
	level := "conservative"
	status := "not_applicable"
	cost := "conservative_fallback"
	alias := ""
	if claim == "safe_wrapper_promotion_rejected_without_contract" ||
		claim == "external_pointer_provenance_rejected" {
		level = "rejected"
		status = "fail"
		cost = "unsupported_rejected"
	}
	if claim == "ffi_noalias_invalidated_by_external_call" {
		alias = "\n      \"alias_state\": \"invalidated_by_call\","
	}
	return `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "ffiV7",
      "site_id": "ffi:call:parentless",
      "source_fact_id": "fact:ffi:parentless",
      "source_stage": "plir",
      "claim": "` + claim + `",
      "claim_level": "` + level + `",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",` + alias + `
      "cost_class": "` + cost + `",
      "validator_name": "memory_report_schema_v1",
      "validator_status": "` + status + `",
      "reason": "v7 derived FFI row without parent should be rejected"
    }
  ]
}`
}

func rawSliceRejectedMemoryReport() string {
	return `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "raw-slice:main:2:1",
      "source_span": "main.tetra:2:1",
      "source_fact_id": "fact:raw-slice:negative",
      "source_stage": "plir",
      "claim": "rejected_negative_length",
      "claim_level": "evidence_only",
      "provenance_class": "unsafe_checked",
      "unsafe_class": "unsafe_checked",
      "cost_class": "unsupported_rejected",
      "validator_name": "memory_report_schema_v1",
      "validator_status": "not_applicable",
      "reason": "negative raw slice length rejected before view construction"
    },
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "raw-slice:main:3:1",
      "source_span": "main.tetra:3:1",
      "source_fact_id": "fact:raw-slice:overflow",
      "source_stage": "plir",
      "claim": "rejected_length_overflow",
      "claim_level": "evidence_only",
      "provenance_class": "unsafe_checked",
      "unsafe_class": "unsafe_checked",
      "cost_class": "unsupported_rejected",
      "validator_name": "memory_report_schema_v1",
      "validator_status": "not_applicable",
      "reason": "raw slice length byte computation overflow rejected before view construction"
    }
  ]
}`
}

func conservativeUnknownRawPointerReport() string {
	return `{
  "schema_version": "tetra.memory-report.v2",
  "rows": [
    {
      "program_id": "program",
      "function_id": "main",
      "site_id": "raw:main:2:1",
      "source_span": "main.tetra:2:1",
      "source_fact_id": "fact:raw:unknown",
      "source_stage": "plir",
      "claim": "checked_external_unknown",
      "claim_level": "conservative",
      "provenance_class": "unsafe_unknown",
      "unsafe_class": "unsafe_unknown",
      "cost_class": "conservative_fallback",
      "validator_name": "memory_report_schema_v1",
      "validator_status": "not_applicable",
      "reason": "unknown raw pointer remains conservative"
    }
  ]
}`
}
