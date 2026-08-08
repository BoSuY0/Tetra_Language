package ramvalidate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"strings"
)

const ReportSchemaV1 = "tetra.ram-contract-report.v1"
const GradeReportSchemaV1 = "tetra.memory-grade-report.v1"
const ProofStoreSummarySchemaV1 = "tetra.proof-store-summary.v1"
const PipelineCoverageSchemaV1 = "tetra.validation-pipeline-coverage.v1"
const BlockerReportSchemaV1 = "tetra.ram-blockers.v1"

type Report struct {
	SchemaVersion string         `json:"schema_version"`
	GitHead       string         `json:"git_head,omitempty"`
	Target        string         `json:"target"`
	GeneratedBy   string         `json:"generated_by"`
	GeneratedAt   string         `json:"generated_at,omitempty"`
	Functions     []FunctionRow  `json:"functions,omitempty"`
	Rows          []Row          `json:"rows"`
	Proofs        []ProofSummary `json:"proofs,omitempty"`
	Summary       Summary        `json:"summary"`
	NonClaims     []string       `json:"non_claims"`
}

type Row struct {
	SiteID           string   `json:"site_id"`
	ValueID          string   `json:"value_id"`
	Function         string   `json:"function"`
	SourceSpan       string   `json:"source_span,omitempty"`
	Intent           string   `json:"intent"`
	RequestedBytes   int64    `json:"requested_bytes"`
	Bounded          bool     `json:"bounded"`
	Owner            string   `json:"owner"`
	Lifetime         string   `json:"lifetime"`
	EscapeStatus     string   `json:"escape_status"`
	Placement        string   `json:"placement"`
	ProofIDs         []string `json:"proof_ids"`
	Blockers         []string `json:"blockers"`
	CopyReason       string   `json:"copy_reason,omitempty"`
	FreePoint        string   `json:"free_point,omitempty"`
	ContractGrade    string   `json:"contract_grade"`
	ValidationStatus string   `json:"validation_status"`
	SourceFactID     string   `json:"source_fact_id,omitempty"`
}

type ProofSummary struct {
	ProofID    string `json:"proof_id"`
	Kind       string `json:"kind"`
	Subject    string `json:"subject"`
	StableHash string `json:"stable_hash"`
	Status     string `json:"status"`
}

type FunctionRow struct {
	Function    string `json:"function"`
	Grade       string `json:"grade"`
	RowCount    int    `json:"row_count"`
	HeapRows    int    `json:"heap_rows"`
	CopyRows    int    `json:"copy_rows"`
	BudgetBytes int64  `json:"budget_bytes"`
}

type Summary struct {
	RowCount      int    `json:"row_count"`
	ArtifactGrade string `json:"artifact_grade"`
	HeapRows      int    `json:"heap_rows"`
	CopyRows      int    `json:"copy_rows"`
	UnboundedRows int    `json:"unbounded_rows"`
	BudgetBytes   int64  `json:"budget_bytes"`
}

type GradeReport struct {
	SchemaVersion string        `json:"schema_version"`
	GitHead       string        `json:"git_head,omitempty"`
	Target        string        `json:"target"`
	GeneratedBy   string        `json:"generated_by"`
	ArtifactGrade string        `json:"artifact_grade"`
	Functions     []FunctionRow `json:"functions"`
	Summary       Summary       `json:"summary"`
	NonClaims     []string      `json:"non_claims"`
}

type ProofStoreSummary struct {
	SchemaVersion string         `json:"schema_version"`
	GitHead       string         `json:"git_head,omitempty"`
	Target        string         `json:"target"`
	GeneratedBy   string         `json:"generated_by"`
	Proofs        []ProofSummary `json:"proofs"`
	Summary       struct {
		ProofCount   int `json:"proof_count"`
		Proven       int `json:"proven"`
		Conservative int `json:"conservative"`
		Rejected     int `json:"rejected"`
		Unknown      int `json:"unknown"`
	} `json:"summary"`
	NonClaims []string `json:"non_claims"`
}

type PipelineCoverageReport struct {
	SchemaVersion string          `json:"schema_version"`
	GitHead       string          `json:"git_head,omitempty"`
	Target        string          `json:"target"`
	GeneratedBy   string          `json:"generated_by"`
	Entries       []PipelineEntry `json:"entries"`
	NonClaims     []string        `json:"non_claims"`
}

type PipelineEntry struct {
	Entrypoint   string   `json:"entrypoint"`
	ArtifactPath string   `json:"artifact_path,omitempty"`
	Status       string   `json:"status"`
	Validators   []string `json:"validators,omitempty"`
	Exemption    string   `json:"exemption,omitempty"`
}

type BlockerReport struct {
	SchemaVersion string       `json:"schema_version"`
	Kind          string       `json:"kind"`
	GitHead       string       `json:"git_head,omitempty"`
	Target        string       `json:"target"`
	GeneratedBy   string       `json:"generated_by"`
	Rows          []BlockerRow `json:"rows"`
	NonClaims     []string     `json:"non_claims"`
}

type BlockerRow struct {
	SiteID        string   `json:"site_id"`
	Function      string   `json:"function"`
	Intent        string   `json:"intent"`
	Placement     string   `json:"placement"`
	Blockers      []string `json:"blockers,omitempty"`
	CopyReason    string   `json:"copy_reason,omitempty"`
	ContractGrade string   `json:"contract_grade"`
}

var fullGitHeadRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

func ReadStrictJSONFile(path string, out any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("trailing data after JSON")
		}
		return fmt.Errorf("trailing data after JSON: %w", err)
	}
	return nil
}

func ValidateReportFile(path string) error {
	var report Report
	if err := ReadStrictJSONFile(path, &report); err != nil {
		return err
	}
	return ValidateReport(report)
}

func ValidateReport(report Report) error {
	var issues []string
	if report.SchemaVersion != ReportSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, ReportSchemaV1))
	}
	if report.GitHead != "" && report.GitHead != "unknown" && !fullGitHeadRE.MatchString(report.GitHead) {
		issues = append(issues, "git_head must be a 40-character lowercase hex commit or unknown")
	}
	if strings.TrimSpace(report.Target) == "" || strings.TrimSpace(report.GeneratedBy) == "" {
		issues = append(issues, "target and generated_by are required")
	}
	if len(report.Rows) == 0 {
		issues = append(issues, "rows are required")
	}
	proofs := map[string]ProofSummary{}
	for i, proof := range report.Proofs {
		if strings.TrimSpace(proof.ProofID) == "" {
			issues = append(issues, fmt.Sprintf("proof %d: proof_id is required", i))
			continue
		}
		if _, ok := proofs[proof.ProofID]; ok {
			issues = append(issues, fmt.Sprintf("proof %d: duplicate proof_id %q", i, proof.ProofID))
		}
		proofs[proof.ProofID] = proof
		if strings.TrimSpace(proof.Kind) == "" || strings.TrimSpace(proof.Subject) == "" || strings.TrimSpace(proof.StableHash) == "" {
			issues = append(issues, fmt.Sprintf("proof %s: kind, subject, and stable_hash are required", proof.ProofID))
		}
		switch proof.Status {
		case "proven", "conservative", "rejected", "unknown":
		default:
			issues = append(issues, fmt.Sprintf("proof %s: unknown status %q", proof.ProofID, proof.Status))
		}
		if proofPromotesReportOnlyTruth(proof) {
			issues = append(issues, fmt.Sprintf("proof %s: report-only or unsafe_unknown proof cannot be promoted as proven RAM evidence", proof.ProofID))
		}
	}
	for i, row := range report.Rows {
		issues = append(issues, validateRow(i, row, proofs)...)
	}
	expected := SummarizeRows(report.Rows)
	if !reflect.DeepEqual(report.Summary, expected) {
		issues = append(issues, fmt.Sprintf("summary mismatch: got %+v want %+v", report.Summary, expected))
		if report.Summary.ArtifactGrade != expected.ArtifactGrade {
			issues = append(issues, fmt.Sprintf("artifact_grade is %q, want %q", report.Summary.ArtifactGrade, expected.ArtifactGrade))
		}
	}
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func ValidateGradeReportFile(path string) error {
	var report GradeReport
	if err := ReadStrictJSONFile(path, &report); err != nil {
		return err
	}
	var issues []string
	if report.SchemaVersion != GradeReportSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, GradeReportSchemaV1))
	}
	if !knownGrade(report.ArtifactGrade) {
		issues = append(issues, fmt.Sprintf("unknown artifact_grade %q", report.ArtifactGrade))
	}
	if report.Summary.ArtifactGrade != report.ArtifactGrade {
		issues = append(issues, "summary artifact_grade must match artifact_grade")
	}
	if report.Summary.UnboundedRows > report.Summary.RowCount {
		issues = append(issues, "summary unbounded_rows cannot exceed row_count")
	}
	if rank(report.Summary.ArtifactGrade) >= rank("M5") && report.Summary.UnboundedRows == 0 {
		issues = append(issues, fmt.Sprintf("summary unbounded_rows is 0 but artifact_grade is %s", report.Summary.ArtifactGrade))
	}
	for i, fn := range report.Functions {
		if strings.TrimSpace(fn.Function) == "" || !knownGrade(fn.Grade) {
			issues = append(issues, fmt.Sprintf("function %d has invalid name or grade", i))
		}
		if fn.RowCount < 0 || fn.HeapRows < 0 || fn.CopyRows < 0 || fn.BudgetBytes < 0 {
			issues = append(issues, fmt.Sprintf("function %d has negative summary counts", i))
		}
	}
	issues = append(issues, validateGradeFunctionSummary(report)...)
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateGradeFunctionSummary(report GradeReport) []string {
	expected := summarizeFunctionRows(report.Functions)
	if expected.RowCount != report.Summary.RowCount ||
		expected.ArtifactGrade != report.Summary.ArtifactGrade ||
		expected.HeapRows != report.Summary.HeapRows ||
		expected.CopyRows != report.Summary.CopyRows ||
		expected.BudgetBytes != report.Summary.BudgetBytes {
		return []string{fmt.Sprintf("functions summary mismatch: got %+v want aggregate %+v", report.Summary, expected)}
	}
	return nil
}

func summarizeFunctionRows(functions []FunctionRow) Summary {
	summary := Summary{ArtifactGrade: "M0"}
	for _, fn := range functions {
		summary.RowCount += fn.RowCount
		summary.ArtifactGrade = MaxGrade(summary.ArtifactGrade, fn.Grade)
		summary.HeapRows += fn.HeapRows
		summary.CopyRows += fn.CopyRows
		if fn.Grade == "M5" || fn.Grade == "M6" {
			summary.UnboundedRows++
		}
		summary.BudgetBytes += fn.BudgetBytes
	}
	return summary
}

func ValidateProofStoreSummaryFile(path string) error {
	var report ProofStoreSummary
	if err := ReadStrictJSONFile(path, &report); err != nil {
		return err
	}
	var issues []string
	if report.SchemaVersion != ProofStoreSummarySchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, ProofStoreSummarySchemaV1))
	}
	if report.Summary.ProofCount != len(report.Proofs) {
		issues = append(issues, "proof_count must match proofs length")
	}
	seen := map[string]bool{}
	counts := struct {
		proven       int
		conservative int
		rejected     int
		unknown      int
	}{}
	for i, proof := range report.Proofs {
		prefix := fmt.Sprintf("proof %d", i)
		if strings.TrimSpace(proof.ProofID) == "" {
			issues = append(issues, prefix+": proof_id is required")
		} else if seen[proof.ProofID] {
			issues = append(issues, prefix+": duplicate proof_id "+proof.ProofID)
		}
		seen[proof.ProofID] = true
		if strings.TrimSpace(proof.Kind) == "" || strings.TrimSpace(proof.Subject) == "" || strings.TrimSpace(proof.StableHash) == "" {
			issues = append(issues, prefix+": kind, subject, and stable_hash are required")
		}
		switch proof.Status {
		case "proven":
			counts.proven++
		case "conservative":
			counts.conservative++
		case "rejected":
			counts.rejected++
		case "unknown":
			counts.unknown++
		default:
			issues = append(issues, fmt.Sprintf("%s: unknown status %q", prefix, proof.Status))
		}
	}
	if report.Summary.Proven != counts.proven {
		issues = append(issues, fmt.Sprintf("proven count is %d, want %d", report.Summary.Proven, counts.proven))
	}
	if report.Summary.Conservative != counts.conservative {
		issues = append(issues, fmt.Sprintf("conservative count is %d, want %d", report.Summary.Conservative, counts.conservative))
	}
	if report.Summary.Rejected != counts.rejected {
		issues = append(issues, fmt.Sprintf("rejected count is %d, want %d", report.Summary.Rejected, counts.rejected))
	}
	if report.Summary.Unknown != counts.unknown {
		issues = append(issues, fmt.Sprintf("unknown count is %d, want %d", report.Summary.Unknown, counts.unknown))
	}
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func ValidatePipelineCoverageFile(path string) error {
	var report PipelineCoverageReport
	if err := ReadStrictJSONFile(path, &report); err != nil {
		return err
	}
	var issues []string
	if report.SchemaVersion != PipelineCoverageSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, PipelineCoverageSchemaV1))
	}
	if len(report.Entries) == 0 {
		issues = append(issues, "entries are required")
	}
	for i, entry := range report.Entries {
		if strings.TrimSpace(entry.Entrypoint) == "" {
			issues = append(issues, fmt.Sprintf("entry %d missing entrypoint", i))
		}
		artifactPath := strings.TrimSpace(entry.ArtifactPath)
		switch entry.Status {
		case "validated_by_pipeline":
			if artifactPath == "" {
				issues = append(issues, fmt.Sprintf("entry %d missing artifact_path for validated_by_pipeline", i))
			}
			if len(entry.Validators) == 0 {
				issues = append(issues, fmt.Sprintf("entry %d validated_by_pipeline requires validators", i))
			}
		case "formal_exemption_with_reason":
			if artifactPath != "" {
				issues = append(issues, fmt.Sprintf("entry %d artifact_path is not allowed for formal exemption", i))
			}
			if strings.TrimSpace(entry.Exemption) == "" {
				issues = append(issues, fmt.Sprintf("entry %d missing exemption reason", i))
			}
		case "not_artifact_producing":
			if artifactPath != "" {
				issues = append(issues, fmt.Sprintf("entry %d artifact_path is not allowed for not_artifact_producing", i))
			}
		case "legacy_untrusted_path_blocked":
		default:
			issues = append(issues, fmt.Sprintf("entry %d unknown status %q", i, entry.Status))
		}
	}
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func ValidateBlockerReportFile(path string, kind string) error {
	var report BlockerReport
	if err := ReadStrictJSONFile(path, &report); err != nil {
		return err
	}
	var issues []string
	if report.SchemaVersion != BlockerReportSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, BlockerReportSchemaV1))
	}
	if report.Kind != kind {
		issues = append(issues, fmt.Sprintf("kind is %q, want %q", report.Kind, kind))
	}
	for i, row := range report.Rows {
		if strings.TrimSpace(row.SiteID) == "" || strings.TrimSpace(row.Function) == "" {
			issues = append(issues, fmt.Sprintf("row %d missing site_id/function", i))
		}
		if kind == "heap" && len(row.Blockers) == 0 {
			issues = append(issues, fmt.Sprintf("row %d heap blocker row requires blockers", i))
		}
		if kind == "copy" && strings.TrimSpace(row.CopyReason) == "" {
			issues = append(issues, fmt.Sprintf("row %d copy row requires copy_reason", i))
		}
	}
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateRow(i int, row Row, proofs map[string]ProofSummary) []string {
	var issues []string
	prefix := fmt.Sprintf("row %d", i)
	if strings.TrimSpace(row.SiteID) == "" {
		issues = append(issues, prefix+": site_id is required")
	}
	if strings.TrimSpace(row.ValueID) == "" || strings.TrimSpace(row.Function) == "" {
		issues = append(issues, prefix+": value_id and function are required")
	}
	if !knownIntent(row.Intent) {
		issues = append(issues, fmt.Sprintf("%s: unknown intent %q", prefix, row.Intent))
	}
	if !knownPlacement(row.Placement) {
		issues = append(issues, fmt.Sprintf("%s: unknown placement %q", prefix, row.Placement))
	}
	if !knownGrade(row.ContractGrade) {
		issues = append(issues, fmt.Sprintf("%s: unknown contract_grade %q", prefix, row.ContractGrade))
	} else if want := GradeForPlacement(row.Placement); row.ContractGrade != want {
		issues = append(issues, fmt.Sprintf("%s: contract_grade %q contradicts placement %q", prefix, row.ContractGrade, row.Placement))
	}
	if isHeap(row.Placement) && len(row.Blockers) == 0 {
		issues = append(issues, prefix+": heap placement requires blocker")
	}
	if isCopy(row.Intent) && row.CopyReason == "" {
		issues = append(issues, prefix+": copy row requires copy_reason")
	}
	if strings.TrimSpace(row.SourceFactID) == "" {
		issues = append(issues, prefix+": source_fact_id is required")
	}
	if isCopyIntoSourceFact(row.SourceFactID) && row.Intent != "copy_into_no_allocation" {
		issues = append(issues, prefix+": copy_into source fact must be projected as copy_into_no_allocation")
	}
	if row.Intent == "copy_into_no_allocation" && row.Placement != "eliminated" {
		issues = append(issues, prefix+": copy_into_no_allocation must use eliminated placement")
	}
	issues = append(issues, validateCurrentRuntimeUnsupportedPlacements(prefix, row)...)
	if trusted(row.Placement) && row.ValidationStatus == "validated" && len(row.ProofIDs) == 0 {
		issues = append(issues, prefix+": proof_ids are required for validated trusted placement")
	}
	hasPlacementProof := false
	for _, proofID := range row.ProofIDs {
		proof, ok := proofs[proofID]
		if !ok {
			issues = append(issues, fmt.Sprintf("%s: proof_id %q missing from proof summary", prefix, proofID))
			continue
		}
		if proof.Status == "rejected" || proof.Status == "unknown" {
			issues = append(issues, fmt.Sprintf("%s: proof_id %q has unusable status %s", prefix, proofID, proof.Status))
		}
		if proof.Kind == "allocation_placement" {
			hasPlacementProof = true
			issues = append(issues, validateAllocationPlacementProof(prefix, row, proof)...)
		}
	}
	if trusted(row.Placement) && row.ValidationStatus == "validated" && !hasPlacementProof {
		issues = append(issues, prefix+": validated trusted placement requires allocation_placement proof")
	}
	return issues
}

func validateCurrentRuntimeUnsupportedPlacements(prefix string, row Row) []string {
	var issues []string
	if row.Placement == "static" {
		if row.ValidationStatus == "validated" {
			issues = append(issues, prefix+": static placement requires blocker static_rodata_requires_immutable_literal until immutable literal rodata support is implemented")
		}
		if !hasBlocker(row.Blockers, "static_rodata_requires_immutable_literal") {
			issues = append(issues, prefix+": static placement requires blocker static_rodata_requires_immutable_literal")
		}
	}
	if row.Intent == "intern" || row.Placement == "interned" {
		if row.ValidationStatus == "validated" {
			issues = append(issues, prefix+": interning requires blocker interning_not_supported_current_runtime until runtime support is implemented")
		}
		if !hasBlocker(row.Blockers, "interning_not_supported_current_runtime") {
			issues = append(issues, prefix+": interning requires blocker interning_not_supported_current_runtime")
		}
	}
	return issues
}

func hasBlocker(blockers []string, want string) bool {
	for _, blocker := range blockers {
		if blocker == want {
			return true
		}
	}
	return false
}

func validateAllocationPlacementProof(prefix string, row Row, proof ProofSummary) []string {
	var issues []string
	if proof.Status != "proven" {
		issues = append(issues, fmt.Sprintf("%s: allocation_placement proof %s must be proven, got %s", prefix, proof.ProofID, proof.Status))
	}
	if want := allocationPlacementSubject(row); proof.Subject != want {
		issues = append(issues, fmt.Sprintf("%s: allocation_placement proof %s subject mismatch: got %q want %q", prefix, proof.ProofID, proof.Subject, want))
	}
	if want := stableProofHash(proof.Kind, proof.Subject, "allocplan.VerifyPlan"); proof.StableHash != want {
		issues = append(issues, fmt.Sprintf("%s: allocation_placement proof %s stable_hash mismatch: got %q want %q", prefix, proof.ProofID, proof.StableHash, want))
	}
	return issues
}

func allocationPlacementSubject(row Row) string {
	return strings.Join([]string{
		"allocplan.placement",
		defaultString(row.Function, "<unknown>"),
		defaultString(row.ValueID, "<unknown>"),
		row.Placement,
		defaultString(row.SourceFactID, "unknown_source_fact"),
		allocationPlacementEvidence(row),
	}, ":")
}

func allocationPlacementEvidence(row Row) string {
	switch row.Placement {
	case "eliminated":
		if row.RequestedBytes == 0 {
			return "allocation_length_guard"
		}
		return "scalar_replacement"
	case "register", "stack":
		return "no_escape"
	case "region":
		return "region_scope"
	case "island":
		return "explicit_island_scope"
	default:
		return "conservative"
	}
}

func stableProofHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func isCopyIntoSourceFact(sourceFactID string) bool {
	return strings.Contains(strings.ToLower(sourceFactID), "copy_into")
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func SummarizeRows(rows []Row) Summary {
	summary := Summary{ArtifactGrade: "M0"}
	for _, row := range rows {
		summary.RowCount++
		summary.ArtifactGrade = MaxGrade(summary.ArtifactGrade, row.ContractGrade)
		if isHeap(row.Placement) {
			summary.HeapRows++
		}
		if isCopy(row.Intent) {
			summary.CopyRows++
		}
		if row.Placement == "heap_unbounded" || row.ContractGrade == "M5" || row.ContractGrade == "M6" {
			summary.UnboundedRows++
		}
		if row.RequestedBytes > 0 {
			summary.BudgetBytes += row.RequestedBytes
		}
	}
	return summary
}

func GradeForPlacement(placement string) string {
	switch placement {
	case "eliminated":
		return "M0"
	case "register", "stack":
		return "M1"
	case "static", "interned":
		return "M2"
	case "island", "region":
		return "M3"
	case "heap_bounded":
		return "M4"
	case "heap_unbounded":
		return "M5"
	default:
		return "M6"
	}
}

func MaxGrade(a string, b string) string {
	if rank(b) > rank(a) {
		return b
	}
	return a
}

func rank(grade string) int {
	switch grade {
	case "M0":
		return 0
	case "M1":
		return 1
	case "M2":
		return 2
	case "M3":
		return 3
	case "M4":
		return 4
	case "M5":
		return 5
	case "M6":
		return 6
	default:
		return 7
	}
}

func knownGrade(grade string) bool { return rank(grade) <= 6 }

func knownIntent(intent string) bool {
	switch intent {
	case "allocation", "copy", "intern", "region_alloc", "heap_fallback", "copy_eliminated", "copy_stack_backed",
		"copy_heap_bounded", "copy_heap_unbounded", "copy_required_boundary", "copy_required_mutable_alias", "copy_into_no_allocation":
		return true
	default:
		return false
	}
}

func knownPlacement(placement string) bool {
	switch placement {
	case "eliminated", "register", "stack", "static", "interned", "island", "region", "heap_bounded", "heap_unbounded", "external", "rejected":
		return true
	default:
		return false
	}
}

func trusted(placement string) bool {
	switch placement {
	case "eliminated", "register", "stack", "static", "interned", "island", "region":
		return true
	default:
		return false
	}
}

func isHeap(placement string) bool {
	return placement == "heap_bounded" || placement == "heap_unbounded"
}

func isCopy(intent string) bool {
	return strings.HasPrefix(intent, "copy")
}

func validateNonClaims(nonClaims []string) []string {
	if len(nonClaims) == 0 {
		return []string{"non_claims are required"}
	}
	var issues []string
	for i, claim := range nonClaims {
		trimmed := strings.TrimSpace(claim)
		if trimmed == "" {
			issues = append(issues, fmt.Sprintf("non_claim %d is empty", i))
			continue
		}
		if forbiddenClaimWithoutNegation(trimmed) {
			issues = append(issues, fmt.Sprintf("non_claim %d contains forbidden public claim %q", i, trimmed))
		}
	}
	return issues
}

func forbiddenClaimWithoutNegation(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"memory 100%",
		"prod_ready_proven",
		"full formal proof",
		"full target parity",
		"production actor runtime",
		"official benchmark",
		"fastest-language",
		"fastest language",
		"faster than c",
		"faster than rust",
		"faster-than-c",
		"faster-than-rust",
		"c/rust parity",
		"broad zero-cost performance",
		"production object memory",
		"production persistent memory",
		"arbitrary unsafe external pointer safety",
		"all-target surface support",
		"performance benchmark",
	} {
		searchFrom := 0
		for {
			index := strings.Index(lower[searchFrom:], phrase)
			if index < 0 {
				break
			}
			absolute := searchFrom + index
			if !claimHasNegationContext(lower, absolute) {
				return true
			}
			searchFrom = absolute + len(phrase)
		}
	}
	return false
}

func claimHasNegationContext(lower string, phraseIndex int) bool {
	start := 0
	for _, boundary := range []string{"\n", ".", ";"} {
		if idx := strings.LastIndex(lower[:phraseIndex], boundary); idx >= start {
			start = idx + len(boundary)
		}
	}
	prefix := strings.TrimSpace(lower[start:phraseIndex])
	if prefix == "" {
		return false
	}
	if prefix == "no" || prefix == "not" || prefix == "without" {
		return true
	}
	if strings.HasPrefix(prefix, "no ") || strings.HasPrefix(prefix, "not ") || strings.HasPrefix(prefix, "without ") {
		return true
	}
	for _, marker := range []string{" no ", " not ", " without ", "makes no", "nonclaim", "non-claim"} {
		if strings.Contains(prefix, marker) {
			return true
		}
	}
	return false
}

func proofPromotesReportOnlyTruth(proof ProofSummary) bool {
	if proof.Status != "proven" {
		return false
	}
	text := strings.ToLower(proof.Kind + " " + proof.Subject)
	return strings.Contains(text, "report_only") || strings.Contains(text, "report-only") || strings.Contains(text, "unsafe_unknown")
}
