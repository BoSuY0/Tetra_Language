package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const ramReleaseTestHead = "e2c19b8ee276158f8eb2c54cf61e11bd84952893"

func TestValidateRAMContractReleaseRejectsMissingReport(t *testing.T) {
	dir := t.TempDir()
	err := validateRAMContractRelease(dir, "")
	if err == nil || !strings.Contains(err.Error(), "ram-contract-report.json") {
		t.Fatalf("validateRAMContractRelease error = %v, want missing report", err)
	}
}

func TestValidateReleaseHashManifestRejectsMissingRAMArtifact(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artifact-hashes.json")
	raw := `{"schema":"tetra.release-artifact-hashes.v1alpha1","root":".","artifacts":[]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateReleaseHashManifest(path)
	if err == nil || !strings.Contains(err.Error(), "ram-contract-report.json") {
		t.Fatalf("validateReleaseHashManifest error = %v, want RAM artifact rejection", err)
	}
}

func TestValidateRAMContractReleaseRejectsStaleRAMContractHead(t *testing.T) {
	dir := writeRAMContractReleaseFixture(t, ramReleaseTestHead)
	writeMemoryGradeReport(t, dir, "ffffffffffffffffffffffffffffffffffffffff")
	writeRAMReleaseHashManifest(t, dir)

	err := validateRAMContractRelease(dir, ramReleaseTestHead)
	if err == nil || !strings.Contains(err.Error(), "memory-grade-report git_head") {
		t.Fatalf("validateRAMContractRelease error = %v, want stale memory-grade git_head rejection", err)
	}
}

func TestValidateRAMContractReleaseRejectsRAMArtifactHashDrift(t *testing.T) {
	dir := writeRAMContractReleaseFixture(t, ramReleaseTestHead)
	writeRAMReleaseHashManifest(t, dir)
	drifted := strings.Replace(validHeapBlockersReport(ramReleaseTestHead), "unknown_size", "unknown_call", 1)
	if err := os.WriteFile(filepath.Join(dir, "heap-blockers.json"), []byte(drifted), 0o644); err != nil {
		t.Fatal(err)
	}

	err := validateRAMContractRelease(dir, ramReleaseTestHead)
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch for heap-blockers.json") {
		t.Fatalf("validateRAMContractRelease error = %v, want RAM artifact hash drift rejection", err)
	}
}

func writeRAMContractReleaseFixture(t *testing.T, gitHead string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ram-contract-report.json"), validRAMContractReleaseReport(gitHead))
	writeMemoryGradeReport(t, dir, gitHead)
	writeFile(t, filepath.Join(dir, "proof-store-summary.json"), validProofStoreSummary(gitHead))
	writeFile(t, filepath.Join(dir, "validation-pipeline-coverage.json"), validPipelineCoverage(gitHead))
	writeFile(t, filepath.Join(dir, "heap-blockers.json"), validHeapBlockersReport(gitHead))
	writeFile(t, filepath.Join(dir, "copy-blockers.json"), validCopyBlockersReport(gitHead))
	return dir
}

func writeMemoryGradeReport(t *testing.T, dir string, gitHead string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, "memory-grade-report.json"), validMemoryGradeReport(gitHead))
}

func writeRAMReleaseHashManifest(t *testing.T, dir string) {
	t.Helper()
	type artifact struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
		Schema string `json:"schema,omitempty"`
	}
	var artifacts []artifact
	if err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "artifact-hashes.json" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		artifacts = append(artifacts, artifact{
			Path:   rel,
			SHA256: "sha256:" + hex.EncodeToString(sum[:]),
			Size:   int64(len(raw)),
			Schema: detectRAMReleaseTestSchema(raw),
		})
		return nil
	}); err != nil {
		t.Fatalf("walk RAM release fixture: %v", err)
	}
	sort.Slice(artifacts, func(i, j int) bool { return artifacts[i].Path < artifacts[j].Path })
	raw, err := json.MarshalIndent(map[string]any{
		"schema":    "tetra.release-artifact-hashes.v1alpha1",
		"root":      ".",
		"artifacts": artifacts,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(filepath.Join(dir, "artifact-hashes.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path string, raw string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
}

func detectRAMReleaseTestSchema(raw []byte) string {
	var envelope struct {
		Schema        string `json:"schema"`
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return ""
	}
	if envelope.Schema != "" {
		return envelope.Schema
	}
	return envelope.SchemaVersion
}

func validRAMContractReleaseReport(gitHead string) string {
	return `{
  "schema_version":"tetra.ram-contract-report.v1",
  "git_head":"` + gitHead + `",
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
}
`
}

func validMemoryGradeReport(gitHead string) string {
	return `{
  "schema_version":"tetra.memory-grade-report.v1",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "artifact_grade":"M5",
  "functions":[{"function":"main","grade":"M5","row_count":1,"heap_rows":1,"copy_rows":0,"budget_bytes":8192}],
  "summary":{"row_count":1,"artifact_grade":"M5","heap_rows":1,"copy_rows":0,"unbounded_rows":1,"budget_bytes":8192},
  "non_claims":["not Memory 100%","not full formal proof"]
}
`
}

func validProofStoreSummary(gitHead string) string {
	return `{
  "schema_version":"tetra.proof-store-summary.v1",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "proofs":[],
  "summary":{"proof_count":0,"proven":0,"conservative":0,"rejected":0,"unknown":0},
  "non_claims":["not full formal proof"]
}
`
}

func validPipelineCoverage(gitHead string) string {
	return `{
  "schema_version":"tetra.validation-pipeline-coverage.v1",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "entries":[{"entrypoint":"BuildFileWithStatsOpt","artifact_path":"ram-contract-fixture","status":"validated_by_pipeline","validators":["ramcontract.ValidateReport"]}],
  "non_claims":["pipeline coverage is not proof completeness"]
}
`
}

func validHeapBlockersReport(gitHead string) string {
	return `{
  "schema_version":"tetra.ram-blockers.v1",
  "kind":"heap",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[{"site_id":"site:main:alloc0","function":"main","intent":"heap_fallback","placement":"heap_unbounded","blockers":["unknown_size"],"contract_grade":"M5"}],
  "non_claims":["not Memory 100%"]
}
`
}

func validCopyBlockersReport(gitHead string) string {
	return `{
  "schema_version":"tetra.ram-blockers.v1",
  "kind":"copy",
  "git_head":"` + gitHead + `",
  "target":"linux-x64",
  "generated_by":"test",
  "rows":[],
  "non_claims":["not Memory 100%"]
}
`
}
