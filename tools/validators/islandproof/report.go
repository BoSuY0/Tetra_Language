package islandproof

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	SchemaV1             = "tetra.island.proof.v1"
	memoryReportSchemaV1 = "tetra.memory-report.v1"
	sanitizerSchemaV1    = "tetra.island.sanitizer.v1"
	supportedTarget      = "linux-x64"
)

type Report struct {
	Schema          string          `json:"schema"`
	Target          string          `json:"target"`
	MemoryReport    MemoryReport    `json:"memory_report"`
	ProofArtifact   ProofArtifact   `json:"proof_artifact"`
	SanitizerReport SanitizerReport `json:"sanitizer_report"`
	ArtifactHashes  []ArtifactHash  `json:"artifact_hashes"`
}

type MemoryReport struct {
	SchemaVersion string            `json:"schema_version"`
	Rows          []MemoryReportRow `json:"rows"`
}

type MemoryReportRow struct {
	ProgramID              string `json:"program_id,omitempty"`
	FunctionID             string `json:"function_id,omitempty"`
	ValueID                string `json:"value_id,omitempty"`
	IslandID               string `json:"island_id,omitempty"`
	Epoch                  int    `json:"epoch,omitempty"`
	BaseID                 string `json:"base_id,omitempty"`
	SiteID                 string `json:"site_id,omitempty"`
	SourceSpan             string `json:"source_span,omitempty"`
	SourceFactID           string `json:"source_fact_id,omitempty"`
	ParentFactID           string `json:"parent_fact_id,omitempty"`
	LoweredArtifactID      string `json:"lowered_artifact_id,omitempty"`
	SourceStage            string `json:"source_stage,omitempty"`
	Claim                  string `json:"claim,omitempty"`
	ClaimLevel             string `json:"claim_level,omitempty"`
	ProvenanceClass        string `json:"provenance_class,omitempty"`
	UnsafeClass            string `json:"unsafe_class,omitempty"`
	ProofID                string `json:"proof_id,omitempty"`
	ProofKind              string `json:"proof_kind,omitempty"`
	ProofSubjectBaseID     string `json:"proof_subject_base_id,omitempty"`
	ProofIndexValueID      string `json:"proof_index_value_id,omitempty"`
	ProofOperation         string `json:"proof_operation,omitempty"`
	ProofRange             string `json:"proof_range,omitempty"`
	ProofLoweredArtifactID string `json:"proof_lowered_artifact_id,omitempty"`
	ProofTarget            string `json:"proof_target,omitempty"`
	ValidatorName          string `json:"validator_name,omitempty"`
	ValidatorStatus        string `json:"validator_status,omitempty"`
	CostClass              string `json:"cost_class,omitempty"`
	NormalBuildCheck       bool   `json:"normal_build_check,omitempty"`
	Reason                 string `json:"reason,omitempty"`
}

type ProofArtifact struct {
	ArtifactID    string `json:"artifact_id"`
	SourceFactID  string `json:"source_fact_id"`
	ProofID       string `json:"proof_id"`
	ProofKind     string `json:"proof_kind"`
	IslandID      string `json:"island_id"`
	Epoch         int    `json:"epoch"`
	BaseID        string `json:"base_id"`
	SubjectBaseID string `json:"subject_base_id"`
	IndexValueID  string `json:"index_value_id"`
	Operation     string `json:"operation"`
	Range         string `json:"range"`
	Target        string `json:"target"`
	SHA256        string `json:"sha256"`
}

type SanitizerReport struct {
	Schema string          `json:"schema"`
	Target string          `json:"target"`
	Passed bool            `json:"passed"`
	Cases  []SanitizerCase `json:"cases"`
}

type SanitizerCase struct {
	Name     string `json:"name"`
	Ran      bool   `json:"ran"`
	Pass     bool   `json:"pass"`
	Trap     string `json:"trap"`
	IslandID string `json:"island_id"`
	Epoch    int    `json:"epoch"`
}

type ArtifactHash struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func ValidateReport(raw []byte) error {
	var report Report
	if err := decodeStrict(raw, &report); err != nil {
		return err
	}
	var issues []string
	issues = append(issues, validateEnvelope(report)...)
	issues = append(issues, validateProofArtifact(report.ProofArtifact, report.Target)...)
	matchedRow, ok := matchingMemoryRow(report.MemoryReport.Rows, report.ProofArtifact.SourceFactID)
	if !ok {
		issues = append(issues, fmt.Sprintf("memory report missing source island fact row for source_fact_id %q", report.ProofArtifact.SourceFactID))
	}
	issues = append(issues, validateMemoryReport(report.MemoryReport, report.ProofArtifact, matchedRow, ok, report.Target)...)
	issues = append(issues, validateSanitizerReport(report.SanitizerReport, report.ProofArtifact, report.Target)...)
	issues = append(issues, validateArtifactHashes(report.ArtifactHashes, report.ProofArtifact)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func ValidateStandaloneSanitizerReport(raw []byte, artifact ProofArtifact, target string) error {
	var report SanitizerReport
	if err := decodeStrict(raw, &report); err != nil {
		return err
	}
	if issues := validateSanitizerReport(report, artifact, target); len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateEnvelope(report Report) []string {
	var issues []string
	if report.Schema != SchemaV1 {
		issues = append(issues, fmt.Sprintf("schema is %q, want %q", report.Schema, SchemaV1))
	}
	if report.Target != supportedTarget {
		issues = append(issues, fmt.Sprintf("target is %q, want %q", report.Target, supportedTarget))
	}
	return issues
}

func validateProofArtifact(artifact ProofArtifact, target string) []string {
	var issues []string
	for _, field := range []struct {
		name  string
		value string
	}{
		{"artifact_id", artifact.ArtifactID},
		{"source_fact_id", artifact.SourceFactID},
		{"proof_id", artifact.ProofID},
		{"proof_kind", artifact.ProofKind},
		{"island_id", artifact.IslandID},
		{"base_id", artifact.BaseID},
		{"subject_base_id", artifact.SubjectBaseID},
		{"operation", artifact.Operation},
		{"target", artifact.Target},
		{"sha256", artifact.SHA256},
	} {
		if strings.TrimSpace(field.value) == "" {
			issues = append(issues, fmt.Sprintf("proof_artifact.%s is required", field.name))
		}
	}
	if artifact.Epoch <= 0 {
		issues = append(issues, fmt.Sprintf("proof_artifact.epoch = %d, want positive", artifact.Epoch))
	}
	if target != "" && artifact.Target != target {
		issues = append(issues, fmt.Sprintf("proof_artifact.target %q does not match report target %q", artifact.Target, target))
	}
	if artifact.BaseID != "" && artifact.SubjectBaseID != "" && artifact.SubjectBaseID != artifact.BaseID {
		issues = append(issues, fmt.Sprintf("proof_artifact.subject_base_id %q does not match base_id %q", artifact.SubjectBaseID, artifact.BaseID))
	}
	if artifact.SHA256 != "" && !validSHA256(artifact.SHA256) {
		issues = append(issues, fmt.Sprintf("proof_artifact.sha256 is not a lowercase hex sha256: %q", artifact.SHA256))
	}
	return issues
}

func validateMemoryReport(report MemoryReport, artifact ProofArtifact, matched MemoryReportRow, ok bool, target string) []string {
	var issues []string
	if report.SchemaVersion != memoryReportSchemaV1 {
		issues = append(issues, fmt.Sprintf("memory_report.schema_version is %q, want %q", report.SchemaVersion, memoryReportSchemaV1))
	}
	if len(report.Rows) == 0 {
		issues = append(issues, "memory_report.rows are required")
	}
	for i, row := range report.Rows {
		if strings.TrimSpace(row.SourceFactID) == "" {
			issues = append(issues, fmt.Sprintf("memory_report.rows[%d].source_fact_id is required", i))
		}
		if strings.TrimSpace(row.IslandID) != "" && row.Epoch <= 0 {
			issues = append(issues, fmt.Sprintf("memory_report.rows[%d].epoch = %d, want positive for island-backed row", i, row.Epoch))
		}
		if row.Epoch > 0 && strings.TrimSpace(row.IslandID) == "" {
			issues = append(issues, fmt.Sprintf("memory_report.rows[%d].epoch requires island_id", i))
		}
		if strings.TrimSpace(row.IslandID) != "" && strings.TrimSpace(row.BaseID) == "" {
			issues = append(issues, fmt.Sprintf("memory_report.rows[%d].island_id requires base_id", i))
		}
	}
	if !ok {
		return issues
	}
	if strings.TrimSpace(matched.IslandID) == "" {
		issues = append(issues, fmt.Sprintf("source_fact_id %q is not an island fact: island_id is required", artifact.SourceFactID))
	}
	if matched.Epoch <= 0 {
		issues = append(issues, fmt.Sprintf("source_fact_id %q is not an island fact: positive epoch is required", artifact.SourceFactID))
	}
	if strings.TrimSpace(matched.BaseID) == "" {
		issues = append(issues, fmt.Sprintf("source_fact_id %q is not an island fact: base_id is required", artifact.SourceFactID))
	}
	compareFields := []struct {
		name string
		row  string
		want string
	}{
		{"proof_id", matched.ProofID, artifact.ProofID},
		{"proof_kind", matched.ProofKind, artifact.ProofKind},
		{"island_id", matched.IslandID, artifact.IslandID},
		{"base_id", matched.BaseID, artifact.BaseID},
		{"proof_subject_base_id", matched.ProofSubjectBaseID, artifact.SubjectBaseID},
		{"proof_index_value_id", matched.ProofIndexValueID, artifact.IndexValueID},
		{"proof_operation", matched.ProofOperation, artifact.Operation},
		{"proof_range", matched.ProofRange, artifact.Range},
		{"proof_target", matched.ProofTarget, artifact.Target},
	}
	for _, field := range compareFields {
		if strings.TrimSpace(field.want) == "" {
			continue
		}
		if field.row != field.want {
			issues = append(issues, fmt.Sprintf("memory report source_fact_id %q %s %q does not match proof artifact %q", artifact.SourceFactID, field.name, field.row, field.want))
		}
	}
	if matched.Epoch != artifact.Epoch {
		issues = append(issues, fmt.Sprintf("memory report source_fact_id %q epoch %d does not match proof artifact %d", artifact.SourceFactID, matched.Epoch, artifact.Epoch))
	}
	if matched.Claim != "island_proof_verified" {
		issues = append(issues, fmt.Sprintf("memory report source_fact_id %q claim is %q, want island_proof_verified", artifact.SourceFactID, matched.Claim))
	}
	if matched.ClaimLevel != "validated" {
		issues = append(issues, fmt.Sprintf("memory report source_fact_id %q claim_level is %q, want validated", artifact.SourceFactID, matched.ClaimLevel))
	}
	if matched.ValidatorName != "validate-island-proof" {
		issues = append(issues, fmt.Sprintf("memory report source_fact_id %q validator_name is %q, want validate-island-proof", artifact.SourceFactID, matched.ValidatorName))
	}
	if matched.ValidatorStatus != "pass" {
		issues = append(issues, fmt.Sprintf("memory report source_fact_id %q validator_status is %q, want pass", artifact.SourceFactID, matched.ValidatorStatus))
	}
	if target != "" && matched.ProofTarget != "" && matched.ProofTarget != target {
		issues = append(issues, fmt.Sprintf("memory report source_fact_id %q proof_target %q does not match report target %q", artifact.SourceFactID, matched.ProofTarget, target))
	}
	return issues
}

func matchingMemoryRow(rows []MemoryReportRow, sourceFactID string) (MemoryReportRow, bool) {
	sourceFactID = strings.TrimSpace(sourceFactID)
	if sourceFactID == "" {
		return MemoryReportRow{}, false
	}
	for _, row := range rows {
		if strings.TrimSpace(row.SourceFactID) == sourceFactID {
			return row, true
		}
	}
	return MemoryReportRow{}, false
}

func validateSanitizerReport(report SanitizerReport, artifact ProofArtifact, target string) []string {
	var issues []string
	if report.Schema != sanitizerSchemaV1 {
		issues = append(issues, fmt.Sprintf("sanitizer_report.schema is %q, want %q", report.Schema, sanitizerSchemaV1))
	}
	if report.Target != target {
		issues = append(issues, fmt.Sprintf("sanitizer_report.target %q does not match report target %q", report.Target, target))
	}
	if !report.Passed {
		issues = append(issues, "sanitizer_report.passed is false")
	}
	if len(report.Cases) == 0 {
		issues = append(issues, "sanitizer_report.cases are required")
	}
	seen := map[string]SanitizerCase{}
	for _, c := range report.Cases {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			issues = append(issues, "sanitizer_report case name is required")
			continue
		}
		if _, ok := seen[name]; ok {
			issues = append(issues, fmt.Sprintf("sanitizer_report duplicate case %s", name))
			continue
		}
		seen[name] = c
	}
	for name, trap := range requiredSanitizerCases() {
		c, ok := seen[name]
		if !ok {
			issues = append(issues, fmt.Sprintf("sanitizer_report missing required case %s", name))
			continue
		}
		prefix := "sanitizer_report case " + name
		if !c.Ran {
			issues = append(issues, prefix+" did not run")
		}
		if !c.Pass {
			issues = append(issues, prefix+" did not pass")
		}
		if !strings.Contains(c.Trap, trap) {
			issues = append(issues, fmt.Sprintf("%s trap %q does not contain %q", prefix, c.Trap, trap))
		}
		if c.IslandID != artifact.IslandID {
			issues = append(issues, fmt.Sprintf("%s island_id %q does not match proof artifact %q", prefix, c.IslandID, artifact.IslandID))
		}
		if c.Epoch != artifact.Epoch {
			issues = append(issues, fmt.Sprintf("%s epoch %d does not match proof artifact %d", prefix, c.Epoch, artifact.Epoch))
		}
	}
	return issues
}

func requiredSanitizerCases() map[string]string {
	return map[string]string{
		"island_sanitize_wrong_id":                     "wrong_island_id",
		"island_sanitize_stale_epoch":                  "stale_epoch",
		"island_sanitize_use_after_reset":              "use_after_reset",
		"island_sanitize_cross_island_pointer":         "cross_island_pointer",
		"island_sanitize_proof_erasure_requires_proof": "validated proof is required",
		"island_sanitize_storage_mismatch":             "storage_mismatch",
	}
}

func validateArtifactHashes(hashes []ArtifactHash, artifact ProofArtifact) []string {
	var issues []string
	if len(hashes) == 0 {
		return []string{"artifact_hashes are required"}
	}
	foundProofHash := false
	seen := map[string]bool{}
	for i, h := range hashes {
		if strings.TrimSpace(h.Path) == "" {
			issues = append(issues, fmt.Sprintf("artifact_hashes[%d].path is required", i))
		}
		if strings.TrimSpace(h.SHA256) == "" {
			issues = append(issues, fmt.Sprintf("artifact_hashes[%d].sha256 is required", i))
		} else if !validSHA256(h.SHA256) {
			issues = append(issues, fmt.Sprintf("artifact_hashes[%d].sha256 is not a lowercase hex sha256", i))
		}
		if h.Path != "" {
			if seen[h.Path] {
				issues = append(issues, fmt.Sprintf("artifact_hashes duplicate path %s", h.Path))
			}
			seen[h.Path] = true
		}
		if h.SHA256 == artifact.SHA256 {
			foundProofHash = true
		}
	}
	if artifact.SHA256 != "" && !foundProofHash {
		issues = append(issues, fmt.Sprintf("artifact_hashes missing proof_artifact sha256 %q", artifact.SHA256))
	}
	return issues
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("trailing JSON content")
		}
		return fmt.Errorf("trailing JSON content: %w", err)
	}
	return nil
}
