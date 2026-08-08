package islandproof

import (
	"strings"
	"testing"
)

func TestValidateReportAcceptsGeneratedIslandProofFixture(t *testing.T) {
	if err := ValidateReport([]byte(validIslandProofReport())); err != nil {
		t.Fatalf("ValidateReport(validIslandProofReport) failed: %v", err)
	}
}

func TestValidateReportRejectsReportRowWithoutSourceIslandFact(t *testing.T) {
	raw := strings.Replace(validIslandProofReport(), `"source_fact_id": "fact:island:proof:main:0"`, `"source_fact_id": ""`, 1)
	err := ValidateReport([]byte(raw))
	if err == nil || !strings.Contains(err.Error(), "source_fact_id") {
		t.Fatalf("ValidateReport error = %v, want source_fact_id rejection", err)
	}
}

func TestValidateReportRejectsProofIDMismatch(t *testing.T) {
	raw := strings.Replace(validIslandProofReport(), `"proof_id": "proof:island:main:bounds:0"`, `"proof_id": "proof:island:tampered"`, 1)
	err := ValidateReport([]byte(raw))
	if err == nil || !strings.Contains(err.Error(), "proof_id") {
		t.Fatalf("ValidateReport error = %v, want proof_id mismatch rejection", err)
	}
}

func TestValidateReportRejectsIslandIDMismatch(t *testing.T) {
	raw := strings.Replace(validIslandProofReport(), `"island_id": "island:main:0"`, `"island_id": "island:other:0"`, 1)
	err := ValidateReport([]byte(raw))
	if err == nil || !strings.Contains(err.Error(), "island_id") {
		t.Fatalf("ValidateReport error = %v, want island_id mismatch rejection", err)
	}
}

func TestValidateReportRejectsEpochMismatch(t *testing.T) {
	raw := strings.Replace(validIslandProofReport(), `"epoch": 1`, `"epoch": 2`, 1)
	err := ValidateReport([]byte(raw))
	if err == nil || !strings.Contains(err.Error(), "epoch") {
		t.Fatalf("ValidateReport error = %v, want epoch mismatch rejection", err)
	}
}

func TestValidateReportRejectsFakeSanitizerPass(t *testing.T) {
	raw := strings.Replace(validIslandProofReport(), `"trap": "wrong_island_id"`, `"trap": "fake_pass"`, 1)
	err := ValidateReport([]byte(raw))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "sanitizer") {
		t.Fatalf("ValidateReport error = %v, want sanitizer rejection", err)
	}
}

func TestValidateReportRejectsUnknownFieldsAndTrailingJSON(t *testing.T) {
	raw := strings.Replace(validIslandProofReport(), `"schema": "tetra.island.proof.v1"`, `"schema": "tetra.island.proof.v1", "extra": true`, 1)
	if err := ValidateReport([]byte(raw)); err == nil {
		t.Fatalf("expected unknown field to fail")
	}
	if err := ValidateReport([]byte(validIslandProofReport() + `{"schema":"again"}`)); err == nil || !strings.Contains(strings.ToLower(err.Error()), "trailing") {
		t.Fatalf("ValidateReport trailing error = %v, want trailing JSON rejection", err)
	}
}

func validIslandProofReport() string {
	return `{
  "schema": "tetra.island.proof.v1",
  "target": "linux-x64",
  "memory_report": {
    "schema_version": "tetra.memory-report.v1",
    "rows": [
      {
        "program_id": "program",
        "function_id": "main",
        "site_id": "main.tetra:7:5",
        "source_fact_id": "fact:island:proof:main:0",
        "source_stage": "validation",
        "claim": "island_proof_verified",
        "claim_level": "validated",
        "provenance_class": "safe_owned",
        "unsafe_class": "safe",
        "island_id": "island:main:0",
        "epoch": 1,
        "base_id": "alloc:island:main:0",
        "proof_id": "proof:island:main:bounds:0",
        "proof_kind": "bounds_check",
        "proof_subject_base_id": "alloc:island:main:0",
        "proof_index_value_id": "i",
        "proof_operation": "load_u8",
        "proof_range": "i in [0, xs.len)",
        "proof_target": "linux-x64",
        "validator_name": "validate-island-proof",
        "validator_status": "pass",
        "cost_class": "zero_cost_proven",
        "normal_build_check": true,
        "reason": "generated island proof artifact validated after emission"
      }
    ]
  },
  "proof_artifact": {
    "artifact_id": "artifact:island-proof:main:0",
    "source_fact_id": "fact:island:proof:main:0",
    "proof_id": "proof:island:main:bounds:0",
    "proof_kind": "bounds_check",
    "island_id": "island:main:0",
    "epoch": 1,
    "base_id": "alloc:island:main:0",
    "subject_base_id": "alloc:island:main:0",
    "index_value_id": "i",
    "operation": "load_u8",
    "range": "i in [0, xs.len)",
    "target": "linux-x64",
    "sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
  },
  "sanitizer_report": {
    "schema": "tetra.island.sanitizer.v1",
    "target": "linux-x64",
    "passed": true,
    "cases": [
      {"name": "island_sanitize_wrong_id", "ran": true, "pass": true, "trap": "wrong_island_id", "island_id": "island:main:0", "epoch": 1},
      {"name": "island_sanitize_stale_epoch", "ran": true, "pass": true, "trap": "stale_epoch", "island_id": "island:main:0", "epoch": 1},
      {"name": "island_sanitize_use_after_reset", "ran": true, "pass": true, "trap": "use_after_reset", "island_id": "island:main:0", "epoch": 1},
      {"name": "island_sanitize_cross_island_pointer", "ran": true, "pass": true, "trap": "cross_island_pointer", "island_id": "island:main:0", "epoch": 1},
      {"name": "island_sanitize_proof_erasure_requires_proof", "ran": true, "pass": true, "trap": "validated proof is required", "island_id": "island:main:0", "epoch": 1},
      {"name": "island_sanitize_storage_mismatch", "ran": true, "pass": true, "trap": "storage_mismatch", "island_id": "island:main:0", "epoch": 1}
    ]
  },
  "artifact_hashes": [
    {"path": "island-proof-main.json", "sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
  ]
}`
}
