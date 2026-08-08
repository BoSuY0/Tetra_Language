package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testGitHead = "e2c19b8ee276158f8eb2c54cf61e11bd84952893"

func TestValidateRAMContractFuzzOracleAcceptsArtifactBundle(t *testing.T) {
	dir := t.TempDir()
	run := exec.Command("go", "run", "../ram-contract-fuzz-short", "--report-dir", dir, "--git-head", testGitHead)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("ram-contract-fuzz-short failed: %v\n%s", err, out)
	}
	cmd := exec.Command("go", "run", ".", "--report", filepath.Join(dir, "ram-contract-fuzz-oracle.json"), "--artifact-dir", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("validate-ram-contract-fuzz-oracle rejected generated bundle: %v\n%s", err, out)
	}
}

func TestValidateRAMContractFuzzOracleRejectsMissingReport(t *testing.T) {
	err := validateRAMContractFuzzOracle(filepath.Join(t.TempDir(), "missing.json"))
	if err == nil {
		t.Fatalf("validateRAMContractFuzzOracle accepted missing report")
	}
}

func TestValidateRAMContractFuzzOracleRejectsMissingMutation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ram-contract-fuzz-oracle.json")
	raw := `{
  "schema_version":"tetra.ram-contract-fuzz-oracle.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "generated_at":"2026-06-10T00:00:00Z",
  "observations":[
    {"mutation":"mutated_proof_id","rejected":true,"validator":"validate-ram-contract-report","artifact_path":"mutations/mutated_proof_id/ram-contract-report.json","reason":"rejected"},
    {"mutation":"mutated_proof_hash","rejected":true,"validator":"validate-ram-contract-report","artifact_path":"mutations/mutated_proof_hash/ram-contract-report.json","reason":"rejected"},
    {"mutation":"placement_drift","rejected":true,"validator":"validate-ram-contract-report","artifact_path":"mutations/placement_drift/ram-contract-report.json","reason":"rejected"},
    {"mutation":"widened_grade","rejected":true,"validator":"validate-memory-grade-report","artifact_path":"mutations/widened_grade/memory-grade-report.json","reason":"rejected"},
    {"mutation":"budget_drift","rejected":true,"validator":"validate-memory-grade-report","artifact_path":"mutations/budget_drift/memory-grade-report.json","reason":"rejected"},
    {"mutation":"git_head_drift","rejected":true,"validator":"validate-ram-contract-release","artifact_path":"mutations/git_head_drift","reason":"rejected"},
    {"mutation":"artifact_hash_drift","rejected":true,"validator":"validate-artifact-hashes","artifact_path":"mutations/artifact_hash_drift/artifact-hashes.json","reason":"rejected"},
    {"mutation":"forbidden_nonclaim_text","rejected":true,"validator":"validate-ram-contract-report","artifact_path":"mutations/forbidden_nonclaim_text/ram-contract-report.json","reason":"rejected"}
  ],
  "summary":{"mutations":8,"rejected":8},
  "non_claims":["not a full formal proof"]
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractFuzzOracle(path)
	if err == nil || !strings.Contains(err.Error(), "missing_blocker") {
		t.Fatalf("validateRAMContractFuzzOracle error = %v, want missing mutation", err)
	}
}

func TestValidateRAMContractFuzzOracleRejectsMutationWithoutArtifactEvidence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ram-contract-fuzz-oracle.json")
	raw := `{
  "schema_version":"tetra.ram-contract-fuzz-oracle.v1",
  "git_head":"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
  "generated_at":"2026-06-10T00:00:00Z",
  "observations":[
    {"mutation":"mutated_proof_id","rejected":true,"validator":"validate-ram-contract-report","reason":"rejected"},
    {"mutation":"mutated_proof_hash","rejected":true,"validator":"validate-ram-contract-report","reason":"rejected"},
    {"mutation":"placement_drift","rejected":true,"validator":"validate-ram-contract-report","reason":"rejected"},
    {"mutation":"widened_grade","rejected":true,"validator":"validate-memory-grade-report","reason":"rejected"},
    {"mutation":"missing_blocker","rejected":true,"validator":"validate-heap-blockers","reason":"rejected"},
    {"mutation":"budget_drift","rejected":true,"validator":"validate-memory-grade-report","reason":"rejected"},
    {"mutation":"git_head_drift","rejected":true,"validator":"validate-ram-contract-release","reason":"rejected"},
    {"mutation":"artifact_hash_drift","rejected":true,"validator":"validate-artifact-hashes","reason":"rejected"},
    {"mutation":"forbidden_nonclaim_text","rejected":true,"validator":"validate-ram-contract-report","reason":"rejected"}
  ],
  "summary":{"mutations":9,"rejected":9},
  "non_claims":["not a full formal proof"]
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateRAMContractFuzzOracle(path)
	if err == nil || !strings.Contains(err.Error(), "artifact_path") {
		t.Fatalf("validateRAMContractFuzzOracle error = %v, want artifact evidence rejection", err)
	}
}
