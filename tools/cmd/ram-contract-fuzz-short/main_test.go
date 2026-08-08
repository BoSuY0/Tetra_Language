package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRAMContractFuzzShortWritesValidatedArtifacts(t *testing.T) {
	dir := t.TempDir()
	if err := runRAMContractFuzzShort(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893"); err != nil {
		t.Fatalf("runRAMContractFuzzShort: %v", err)
	}
	for _, name := range []string{
		"ram-contract-report.json",
		"memory-grade-report.json",
		"proof-store-summary.json",
		"validation-pipeline-coverage.json",
		"heap-blockers.json",
		"copy-blockers.json",
		"ram-contract-fuzz-oracle.json",
		"ram-contract-fuzz-summary.md",
		"summary.json",
		"artifact-hashes.json",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
}

func TestRunRAMContractFuzzShortRejectsStaleReportDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stale.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runRAMContractFuzzShort(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893")
	if err == nil || !strings.Contains(err.Error(), "refusing to reuse non-empty --report-dir") {
		t.Fatalf("runRAMContractFuzzShort error = %v, want stale report dir rejection", err)
	}
}

func TestRunRAMContractFuzzShortWritesMutationArtifactsAndOracleEvidence(t *testing.T) {
	dir := t.TempDir()
	if err := runRAMContractFuzzShort(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893"); err != nil {
		t.Fatalf("runRAMContractFuzzShort: %v", err)
	}
	report := readRAMContractFuzzOracle(t, dir)
	for mutation, validator := range map[string]string{
		"mutated_proof_id":        "validate-ram-contract-report",
		"mutated_proof_hash":      "validate-ram-contract-report",
		"placement_drift":         "validate-ram-contract-report",
		"widened_grade":           "validate-memory-grade-report",
		"missing_blocker":         "validate-heap-blockers",
		"budget_drift":            "validate-memory-grade-report",
		"git_head_drift":          "validate-ram-contract-release",
		"artifact_hash_drift":     "validate-artifact-hashes",
		"forbidden_nonclaim_text": "validate-ram-contract-report",
	} {
		requireRAMContractFuzzMutation(t, report, dir, mutation, validator)
	}
}

func TestRAMContractFuzzRejectsMutatedProofID(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "mutated_proof_id", "validate-ram-contract-report")
}

func TestRAMContractFuzzRejectsMutatedProofHash(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "mutated_proof_hash", "validate-ram-contract-report")
}

func TestRAMContractFuzzRejectsPlacementDrift(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "placement_drift", "validate-ram-contract-report")
}

func TestRAMContractFuzzRejectsWidenedGrade(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "widened_grade", "validate-memory-grade-report")
}

func TestRAMContractFuzzRejectsMissingBlocker(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "missing_blocker", "validate-heap-blockers")
}

func TestRAMContractFuzzRejectsBudgetDrift(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "budget_drift", "validate-memory-grade-report")
}

func TestRAMContractFuzzRejectsGitHeadDrift(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "git_head_drift", "validate-ram-contract-release")
}

func TestRAMContractFuzzRejectsArtifactHashDrift(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "artifact_hash_drift", "validate-artifact-hashes")
}

func TestRAMContractFuzzRejectsForbiddenNonclaimText(t *testing.T) {
	requireRAMContractFuzzMutationFromRun(t, "forbidden_nonclaim_text", "validate-ram-contract-report")
}

func requireRAMContractFuzzMutationFromRun(t *testing.T, mutation string, validator string) {
	t.Helper()
	dir := t.TempDir()
	if err := runRAMContractFuzzShort(dir, "e2c19b8ee276158f8eb2c54cf61e11bd84952893"); err != nil {
		t.Fatalf("runRAMContractFuzzShort: %v", err)
	}
	requireRAMContractFuzzMutation(t, readRAMContractFuzzOracle(t, dir), dir, mutation, validator)
}

func readRAMContractFuzzOracle(t *testing.T, dir string) struct {
	Observations []struct {
		Mutation     string `json:"mutation"`
		Rejected     bool   `json:"rejected"`
		Validator    string `json:"validator"`
		ArtifactPath string `json:"artifact_path"`
		Reason       string `json:"reason"`
	} `json:"observations"`
	Summary struct {
		Mutations int `json:"mutations"`
		Rejected  int `json:"rejected"`
	} `json:"summary"`
} {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "ram-contract-fuzz-oracle.json"))
	if err != nil {
		t.Fatalf("read oracle: %v", err)
	}
	var report struct {
		Observations []struct {
			Mutation     string `json:"mutation"`
			Rejected     bool   `json:"rejected"`
			Validator    string `json:"validator"`
			ArtifactPath string `json:"artifact_path"`
			Reason       string `json:"reason"`
		} `json:"observations"`
		Summary struct {
			Mutations int `json:"mutations"`
			Rejected  int `json:"rejected"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode oracle: %v", err)
	}
	return report
}

func requireRAMContractFuzzMutation(t *testing.T, report struct {
	Observations []struct {
		Mutation     string `json:"mutation"`
		Rejected     bool   `json:"rejected"`
		Validator    string `json:"validator"`
		ArtifactPath string `json:"artifact_path"`
		Reason       string `json:"reason"`
	} `json:"observations"`
	Summary struct {
		Mutations int `json:"mutations"`
		Rejected  int `json:"rejected"`
	} `json:"summary"`
}, dir string, mutation string, validator string) {
	t.Helper()
	for _, obs := range report.Observations {
		if obs.Mutation != mutation {
			continue
		}
		if !obs.Rejected {
			t.Fatalf("mutation %s rejected = false", mutation)
		}
		if obs.Validator != validator {
			t.Fatalf("mutation %s validator = %q, want %q", mutation, obs.Validator, validator)
		}
		if strings.TrimSpace(obs.Reason) == "" {
			t.Fatalf("mutation %s missing rejection reason", mutation)
		}
		if strings.TrimSpace(obs.ArtifactPath) == "" {
			t.Fatalf("mutation %s missing artifact_path", mutation)
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(obs.ArtifactPath))); err != nil {
			t.Fatalf("mutation %s artifact_path %s missing: %v", mutation, obs.ArtifactPath, err)
		}
		return
	}
	t.Fatalf("missing mutation %s in oracle", mutation)
}
