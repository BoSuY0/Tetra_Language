package ramcontract

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"strings"
)

var fullGitHeadRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

func ValidateReport(report Report) error {
	var issues []string
	if report.SchemaVersion != ReportSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, ReportSchemaV1))
	}
	if strings.TrimSpace(report.Target) == "" {
		issues = append(issues, "target is required")
	}
	if strings.TrimSpace(report.GeneratedBy) == "" {
		issues = append(issues, "generated_by is required")
	}
	if report.GitHead != "" && report.GitHead != "unknown" && !fullGitHeadRE.MatchString(report.GitHead) {
		issues = append(issues, "git_head must be a 40-character lowercase hex commit or unknown")
	}
	if len(report.Rows) == 0 {
		issues = append(issues, "rows are required; use an explicit M0 summary report for no-allocation artifacts")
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
	expectedSummary := SummarizeRows(report.Rows)
	if !reflect.DeepEqual(report.Summary, expectedSummary) {
		issues = append(issues, fmt.Sprintf("summary mismatch: got %+v want %+v", report.Summary, expectedSummary))
		if report.Summary.ArtifactGrade != expectedSummary.ArtifactGrade {
			issues = append(issues, fmt.Sprintf("artifact_grade is %q, want %q", report.Summary.ArtifactGrade, expectedSummary.ArtifactGrade))
		}
	}
	if len(report.Functions) > 0 && !reflect.DeepEqual(report.Functions, SummarizeFunctions(report.Rows)) {
		issues = append(issues, "functions summary does not match rows")
	}
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func ValidateReportFile(path string) error {
	var report Report
	if err := readStrictJSONFile(path, &report); err != nil {
		return err
	}
	return ValidateReport(report)
}

func validateRow(index int, row Row, proofs map[string]ProofSummary) []string {
	var issues []string
	prefix := fmt.Sprintf("row %d", index)
	if strings.TrimSpace(row.SiteID) == "" {
		issues = append(issues, prefix+": site_id is required")
	}
	if strings.TrimSpace(row.ValueID) == "" {
		issues = append(issues, prefix+": value_id is required")
	}
	if strings.TrimSpace(row.Function) == "" {
		issues = append(issues, prefix+": function is required")
	}
	if !knownIntent(row.Intent) {
		issues = append(issues, fmt.Sprintf("%s: unknown intent %q", prefix, row.Intent))
	}
	if !knownPlacement(row.Placement) {
		issues = append(issues, fmt.Sprintf("%s: unknown placement %q", prefix, row.Placement))
	}
	if !knownEscapeStatus(row.EscapeStatus) {
		issues = append(issues, fmt.Sprintf("%s: unknown escape_status %q", prefix, row.EscapeStatus))
	}
	if !knownValidationStatus(row.ValidationStatus) {
		issues = append(issues, fmt.Sprintf("%s: unknown validation_status %q", prefix, row.ValidationStatus))
	}
	if !knownGrade(row.ContractGrade) {
		issues = append(issues, fmt.Sprintf("%s: unknown contract_grade %q", prefix, row.ContractGrade))
	} else if want := GradeForPlacement(row.Placement); row.ContractGrade != want {
		issues = append(issues, fmt.Sprintf("%s: contract_grade %q contradicts placement %q, want %q", prefix, row.ContractGrade, row.Placement, want))
	}
	if row.RequestedBytes < 0 {
		issues = append(issues, prefix+": requested_bytes must not be negative")
	}
	if strings.TrimSpace(row.Owner) == "" {
		issues = append(issues, prefix+": owner is required")
	}
	if strings.TrimSpace(row.Lifetime) == "" {
		issues = append(issues, prefix+": lifetime is required")
	}
	if strings.TrimSpace(row.SourceFactID) == "" {
		issues = append(issues, prefix+": source_fact_id is required")
	}
	if isCopyIntoSourceFact(row.SourceFactID) && row.Intent != IntentCopyIntoNoAllocation {
		issues = append(issues, prefix+": copy_into source fact must be projected as copy_into_no_allocation")
	}
	if row.Intent == IntentCopyIntoNoAllocation && row.Placement != PlacementEliminated {
		issues = append(issues, prefix+": copy_into_no_allocation must use eliminated placement")
	}
	issues = append(issues, validateCurrentRuntimeUnsupportedPlacements(prefix, row)...)
	if trustedPlacement(row.Placement) && row.ValidationStatus == ValidationValidated && len(row.ProofIDs) == 0 {
		issues = append(issues, prefix+": proof_ids are required for validated trusted placement")
	}
	if isHeapPlacement(row.Placement) && len(row.Blockers) == 0 {
		issues = append(issues, prefix+": heap placement requires at least one blocker")
	}
	if row.Placement == PlacementHeapUnbounded && row.Bounded {
		issues = append(issues, prefix+": heap_unbounded row cannot be bounded")
	}
	if isCopyIntent(row.Intent) && strings.TrimSpace(row.CopyReason) == "" {
		issues = append(issues, prefix+": copy row requires copy_reason")
	}
	hasPlacementProof := false
	for _, proofID := range row.ProofIDs {
		proof, ok := proofs[proofID]
		if !ok {
			issues = append(issues, fmt.Sprintf("%s: proof_id %q is not present in proof summary", prefix, proofID))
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
	if trustedPlacement(row.Placement) && row.ValidationStatus == ValidationValidated && !hasPlacementProof {
		issues = append(issues, prefix+": validated trusted placement requires allocation_placement proof")
	}
	return issues
}

func validateCurrentRuntimeUnsupportedPlacements(prefix string, row Row) []string {
	var issues []string
	if row.Placement == PlacementStatic {
		if row.ValidationStatus == ValidationValidated {
			issues = append(issues, prefix+": static placement requires blocker static_rodata_requires_immutable_literal until immutable literal rodata support is implemented")
		}
		if !hasBlocker(row.Blockers, "static_rodata_requires_immutable_literal") {
			issues = append(issues, prefix+": static placement requires blocker static_rodata_requires_immutable_literal")
		}
	}
	if row.Intent == IntentIntern || row.Placement == PlacementInterned {
		if row.ValidationStatus == ValidationValidated {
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

func isCopyIntoSourceFact(sourceFactID string) bool {
	return strings.Contains(strings.ToLower(sourceFactID), "copy_into")
}

func ValidateGradeReport(report GradeReport) error {
	var issues []string
	if report.SchemaVersion != GradeReportSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, GradeReportSchemaV1))
	}
	if !knownGrade(report.ArtifactGrade) {
		issues = append(issues, fmt.Sprintf("unknown artifact_grade %q", report.ArtifactGrade))
	}
	if report.Summary.ArtifactGrade != report.ArtifactGrade {
		issues = append(issues, fmt.Sprintf("summary artifact_grade is %q, want %q", report.Summary.ArtifactGrade, report.ArtifactGrade))
	}
	if report.Summary.UnboundedRows > report.Summary.RowCount {
		issues = append(issues, "summary unbounded_rows cannot exceed row_count")
	}
	if gradeRank(report.Summary.ArtifactGrade) >= gradeRank(GradeM5) && report.Summary.UnboundedRows == 0 {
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
	summary := Summary{ArtifactGrade: GradeM0}
	for _, fn := range functions {
		summary.RowCount += fn.RowCount
		summary.ArtifactGrade = MaxGrade(summary.ArtifactGrade, fn.Grade)
		summary.HeapRows += fn.HeapRows
		summary.CopyRows += fn.CopyRows
		if fn.Grade == GradeM5 || fn.Grade == GradeM6 {
			summary.UnboundedRows++
		}
		summary.BudgetBytes += fn.BudgetBytes
	}
	return summary
}

func ValidateProofStoreSummary(report ProofStoreSummary) error {
	var issues []string
	if report.SchemaVersion != ProofStoreSummarySchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, ProofStoreSummarySchemaV1))
	}
	if report.Summary.ProofCount != len(report.Proofs) {
		issues = append(issues, fmt.Sprintf("proof_count is %d, want %d", report.Summary.ProofCount, len(report.Proofs)))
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

func ValidatePipelineCoverage(report PipelineCoverageReport) error {
	var issues []string
	if report.SchemaVersion != PipelineCoverageSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, PipelineCoverageSchemaV1))
	}
	if len(report.Entries) == 0 {
		issues = append(issues, "entries are required")
	}
	for i, entry := range report.Entries {
		if strings.TrimSpace(entry.Entrypoint) == "" {
			issues = append(issues, fmt.Sprintf("entry %d: entrypoint is required", i))
		}
		artifactPath := strings.TrimSpace(entry.ArtifactPath)
		switch entry.Status {
		case "validated_by_pipeline":
			if artifactPath == "" {
				issues = append(issues, fmt.Sprintf("entry %d: artifact_path is required for validated_by_pipeline", i))
			}
			if len(entry.Validators) == 0 {
				issues = append(issues, fmt.Sprintf("entry %d: validated_by_pipeline requires validators", i))
			}
		case "formal_exemption_with_reason":
			if artifactPath != "" {
				issues = append(issues, fmt.Sprintf("entry %d: artifact_path is not allowed for formal exemption", i))
			}
			if strings.TrimSpace(entry.Exemption) == "" {
				issues = append(issues, fmt.Sprintf("entry %d: exemption reason is required", i))
			}
		case "not_artifact_producing":
			if artifactPath != "" {
				issues = append(issues, fmt.Sprintf("entry %d: artifact_path is not allowed for not_artifact_producing", i))
			}
		case "legacy_untrusted_path_blocked":
		default:
			issues = append(issues, fmt.Sprintf("entry %d: unknown status %q", i, entry.Status))
		}
	}
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func ValidateBlockerReport(report BlockerReport, kind string) error {
	var issues []string
	if report.SchemaVersion != BlockerReportSchemaV1 {
		issues = append(issues, fmt.Sprintf("schema_version is %q, want %q", report.SchemaVersion, BlockerReportSchemaV1))
	}
	if report.Kind != kind {
		issues = append(issues, fmt.Sprintf("kind is %q, want %q", report.Kind, kind))
	}
	for i, row := range report.Rows {
		if strings.TrimSpace(row.SiteID) == "" || strings.TrimSpace(row.Function) == "" {
			issues = append(issues, fmt.Sprintf("row %d: site_id and function are required", i))
		}
		if kind == "heap" && len(row.Blockers) == 0 {
			issues = append(issues, fmt.Sprintf("row %d: heap blocker row requires blockers", i))
		}
		if kind == "copy" && strings.TrimSpace(row.CopyReason) == "" {
			issues = append(issues, fmt.Sprintf("row %d: copy blocker row requires copy_reason", i))
		}
	}
	issues = append(issues, validateNonClaims(report.NonClaims)...)
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func readStrictJSONFile(path string, out any) error {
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

func trustedPlacement(placement Placement) bool {
	switch placement {
	case PlacementEliminated, PlacementRegister, PlacementStack, PlacementStatic, PlacementInterned, PlacementIsland, PlacementRegion:
		return true
	default:
		return false
	}
}

func knownGrade(grade MemoryGrade) bool {
	switch grade {
	case GradeM0, GradeM1, GradeM2, GradeM3, GradeM4, GradeM5, GradeM6:
		return true
	default:
		return false
	}
}

func knownIntent(intent Intent) bool {
	switch intent {
	case IntentAllocation, IntentCopy, IntentIntern, IntentRegionAlloc, IntentHeapFallback, IntentCopyEliminated,
		IntentCopyStackBacked, IntentCopyHeapBounded, IntentCopyHeapUnbounded, IntentCopyRequiredBoundary,
		IntentCopyRequiredMutableAlias, IntentCopyIntoNoAllocation:
		return true
	default:
		return false
	}
}

func knownPlacement(placement Placement) bool {
	switch placement {
	case PlacementEliminated, PlacementRegister, PlacementStack, PlacementStatic, PlacementInterned, PlacementIsland,
		PlacementRegion, PlacementHeapBounded, PlacementHeapUnbounded, PlacementExternal, PlacementRejected:
		return true
	default:
		return false
	}
}

func knownEscapeStatus(status EscapeStatus) bool {
	switch status {
	case EscapeNoEscape, EscapeReturn, EscapeCall, EscapeActorCrossing, EscapeTaskCrossing, EscapeFFICrossing,
		EscapeBrowserCrossing, EscapeUnsafe, EscapeUnknown:
		return true
	default:
		return false
	}
}

func knownValidationStatus(status ValidationStatus) bool {
	switch status {
	case ValidationValidated, ValidationConservative, ValidationRejected, ValidationUnknown:
		return true
	default:
		return false
	}
}

func validateNonClaims(nonClaims []string) []string {
	var issues []string
	if len(nonClaims) == 0 {
		return []string{"non_claims are required"}
	}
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

func DefaultNonClaims() []string {
	return []string{
		"no Memory 100% claim",
		"no full formal proof claim",
		"no full target parity claim",
		"no production actor runtime claim",
		"no official benchmark or fastest-language claim",
		"no C/Rust parity or faster-than-C/Rust claim",
		"no broad zero-cost performance claim",
	}
}
