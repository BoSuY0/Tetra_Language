package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateRAMContractReportRejectsMissingBlocker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	raw := strings.Replace(validRAMContractReportForTest(), `"blockers":["unknown_size"]`, `"blockers":[]`, 1)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractReport(path)
	if err == nil || !strings.Contains(err.Error(), "blocker") {
		t.Fatalf("validateRAMContractReport error = %v, want blocker rejection", err)
	}
}

func TestValidateRAMContractReportAcceptsValidReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	if err := os.WriteFile(path, []byte(validRAMContractReportForTest()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateRAMContractReport(path); err != nil {
		t.Fatalf("validateRAMContractReport: %v", err)
	}
}

func TestValidateRAMContractReportRejectsForbiddenPerformanceClaim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	raw := strings.Replace(validRAMContractReportForTest(), `"not a performance benchmark"`, `"official benchmark result"`, 1)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractReport(path)
	if err == nil || !strings.Contains(err.Error(), "official benchmark") {
		t.Fatalf("validateRAMContractReport error = %v, want forbidden performance claim rejection", err)
	}
}

func TestValidateRAMContractReportRejectsReportOnlyProofPromotion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	raw := `{
  "schema_version":"tetra.ram-contract-report.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[{
    "site_id":"site:main:alloc0",
    "value_id":"alloc0",
    "function":"main",
    "intent":"allocation",
    "requested_bytes":16,
    "bounded":true,
    "owner":"function:main",
    "lifetime":"function:main",
    "escape_status":"no_escape",
    "placement":"stack",
    "proof_ids":["proof:ram:main:alloc0"],
    "blockers":[],
    "contract_grade":"M1",
    "validation_status":"validated",
    "source_fact_id":"allocplan:main:alloc0"
  }],
  "proofs":[{"proof_id":"proof:ram:main:alloc0","kind":"report_only","subject":"main/alloc0","stable_hash":"sha256:test","status":"proven"}],
  "summary":{"row_count":1,"artifact_grade":"M1","heap_rows":0,"copy_rows":0,"unbounded_rows":0,"budget_bytes":16},
  "non_claims":["not Memory 100%","not full formal proof","not a performance benchmark"]
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractReport(path)
	if err == nil || !strings.Contains(err.Error(), "report-only") {
		t.Fatalf("validateRAMContractReport error = %v, want report-only proof rejection", err)
	}
}

func TestValidateRAMContractReportRejectsPlacementProofSubjectMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ram-contract.json")
	raw := `{
  "schema_version":"tetra.ram-contract-report.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[{
    "site_id":"site:main:alloc0",
    "value_id":"alloc0",
    "function":"main",
    "intent":"allocation",
    "requested_bytes":16,
    "bounded":true,
    "owner":"function:main",
    "lifetime":"function:main",
    "escape_status":"no_escape",
    "placement":"stack",
    "proof_ids":["proof:ram:main:alloc0"],
    "blockers":[],
    "contract_grade":"M1",
    "validation_status":"validated",
    "source_fact_id":"allocplan:main:alloc0"
  }],
  "proofs":[{"proof_id":"proof:ram:main:alloc0","kind":"allocation_placement","subject":"allocplan.placement:main:other:stack:allocplan:main:other:no_escape","stable_hash":"sha256:test","status":"proven"}],
  "summary":{"row_count":1,"artifact_grade":"M1","heap_rows":0,"copy_rows":0,"unbounded_rows":0,"budget_bytes":16},
  "non_claims":["not Memory 100%","not full formal proof","not a performance benchmark"]
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractReport(path)
	if err == nil || !strings.Contains(err.Error(), "subject") {
		t.Fatalf("validateRAMContractReport error = %v, want placement proof subject rejection", err)
	}
}

func validRAMContractReportForTest() string {
	return `{
  "schema_version":"tetra.ram-contract-report.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[{
    "site_id":"site:main:alloc0",
    "value_id":"alloc0",
    "function":"main",
    "intent":"heap_fallback",
    "requested_bytes":8192,
    "bounded":false,
    "owner":"function:main",
    "lifetime":"function:main",
    "escape_status":"unknown",
    "placement":"heap_unbounded",
    "proof_ids":[],
    "blockers":["unknown_size"],
    "contract_grade":"M5",
    "validation_status":"conservative",
    "source_fact_id":"allocplan:main:alloc0"
  }],
  "proofs":[],
  "summary":{"row_count":1,"artifact_grade":"M5","heap_rows":1,"copy_rows":0,"unbounded_rows":1,"budget_bytes":8192},
  "non_claims":["not Memory 100%","not full formal proof","not a performance benchmark"]
}`
}
