package ramcontract

import (
	"strings"
	"testing"
)

func TestValidateRAMContractReportRejectsUnknownGrade(t *testing.T) {
	report := validReportForTest()
	report.Rows[0].ContractGrade = "MX"
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "unknown contract_grade") {
		t.Fatalf("ValidateReport error = %v, want unknown grade", err)
	}
}

func TestValidateRAMContractReportRejectsMissingSiteID(t *testing.T) {
	report := validReportForTest()
	report.Rows[0].SiteID = ""
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "site_id") {
		t.Fatalf("ValidateReport error = %v, want site_id rejection", err)
	}
}

func TestValidateRAMContractReportRejectsHeapFallbackWithoutBlocker(t *testing.T) {
	report := validReportForTest()
	report.Rows[0].Placement = PlacementHeapBounded
	report.Rows[0].Intent = IntentHeapFallback
	report.Rows[0].ContractGrade = GradeM4
	report.Rows[0].ProofIDs = nil
	report.Rows[0].Blockers = nil
	report.Summary = SummarizeRows(report.Rows)
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "heap") || !strings.Contains(err.Error(), "blocker") {
		t.Fatalf("ValidateReport error = %v, want heap blocker rejection", err)
	}
}

func TestRAMContractRejectsTrustedPlacementWithoutProof(t *testing.T) {
	report := validReportForTest()
	report.Rows[0].ProofIDs = nil
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "proof_ids") {
		t.Fatalf("ValidateReport error = %v, want proof_ids rejection", err)
	}
}

func TestRAMContractRejectsPlacementProofSubjectMismatch(t *testing.T) {
	report := validReportForTest()
	report.Proofs[0].Subject = "allocplan.placement:main:other:stack:allocplan:main:other:no_escape"
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "subject") {
		t.Fatalf("ValidateReport error = %v, want placement proof subject rejection", err)
	}
}

func TestRAMContractRejectsPlacementProofStableHashMismatch(t *testing.T) {
	report := validReportForTest()
	report.Proofs[0].StableHash = "sha256:stale"
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "stable_hash") {
		t.Fatalf("ValidateReport error = %v, want placement proof stable_hash rejection", err)
	}
}

func TestRAMContractPreservesSourceFactID(t *testing.T) {
	report := validReportForTest()
	report.Rows[0].SourceFactID = ""
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "source_fact_id") {
		t.Fatalf("ValidateReport error = %v, want source_fact_id rejection", err)
	}
}

func TestRAMContractRejectsCopyIntoAsAllocation(t *testing.T) {
	rows := []Row{{
		SiteID:           "test.tetra:6:31",
		ValueID:          "dst",
		Function:         "main",
		Intent:           IntentAllocation,
		Bounded:          true,
		Owner:            "function:main",
		Lifetime:         "function:main",
		EscapeStatus:     EscapeNoEscape,
		Placement:        PlacementEliminated,
		ContractGrade:    GradeM0,
		ValidationStatus: ValidationConservative,
		SourceFactID:     "plir:main:op_copy_into:copy_into_operation",
	}}
	report := Report{
		SchemaVersion: ReportSchemaV1,
		GitHead:       "e2c19b8ee276158f8eb2c54cf61e11bd84952893",
		Target:        "linux-x64",
		GeneratedBy:   "test",
		Rows:          rows,
		Summary:       SummarizeRows(rows),
		NonClaims:     DefaultNonClaims(),
	}
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "copy_into_no_allocation") {
		t.Fatalf("ValidateReport error = %v, want copy_into_no_allocation rejection", err)
	}
}

func TestValidateMemoryGradeRejectsContradictorySummary(t *testing.T) {
	report := validReportForTest()
	report.Summary.ArtifactGrade = GradeM0
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "artifact_grade") {
		t.Fatalf("ValidateReport error = %v, want contradictory grade rejection", err)
	}
}

func TestValidateRAMContractReportRejectsForbiddenPerformanceClaim(t *testing.T) {
	report := validReportForTest()
	report.NonClaims = []string{"official benchmark result"}
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "official benchmark") {
		t.Fatalf("ValidateReport error = %v, want forbidden performance claim rejection", err)
	}
}

func TestValidateRAMContractReportRejectsReportOnlyProofPromotion(t *testing.T) {
	report := validReportForTest()
	report.Proofs[0].Kind = "report_only"
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "report-only") {
		t.Fatalf("ValidateReport error = %v, want report-only proof rejection", err)
	}
}

func TestStaticRodataPlacementRequiresImmutableLiteral(t *testing.T) {
	report := validReportForTest()
	report.Rows[0].Placement = PlacementStatic
	report.Rows[0].ContractGrade = GradeForPlacement(PlacementStatic)
	report.Proofs[0].Subject = allocationPlacementSubject(report.Rows[0])
	report.Proofs[0].StableHash = stableProofHash(report.Proofs[0].Kind, report.Proofs[0].Subject, "allocplan.VerifyPlan")
	report.Summary = SummarizeRows(report.Rows)
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "static_rodata_requires_immutable_literal") {
		t.Fatalf("ValidateReport error = %v, want immutable literal blocker rejection", err)
	}

	report = validReportForTest()
	report.Rows[0].Placement = PlacementStatic
	report.Rows[0].ContractGrade = GradeForPlacement(PlacementStatic)
	report.Rows[0].ValidationStatus = ValidationConservative
	report.Rows[0].ProofIDs = nil
	report.Rows[0].Blockers = []string{"static_rodata_requires_immutable_literal"}
	report.Proofs = nil
	report.Summary = SummarizeRows(report.Rows)
	if err := ValidateReport(report); err != nil {
		t.Fatalf("ValidateReport conservative static blocker: %v", err)
	}
}

func TestInterningNotEnabledWithoutRuntimeSupport(t *testing.T) {
	report := validReportForTest()
	report.Rows[0].Intent = IntentIntern
	report.Rows[0].Placement = PlacementInterned
	report.Rows[0].ContractGrade = GradeForPlacement(PlacementInterned)
	report.Proofs[0].Subject = allocationPlacementSubject(report.Rows[0])
	report.Proofs[0].StableHash = stableProofHash(report.Proofs[0].Kind, report.Proofs[0].Subject, "allocplan.VerifyPlan")
	report.Summary = SummarizeRows(report.Rows)
	err := ValidateReport(report)
	if err == nil || !strings.Contains(err.Error(), "interning_not_supported_current_runtime") {
		t.Fatalf("ValidateReport error = %v, want runtime interning blocker rejection", err)
	}

	report = validReportForTest()
	report.Rows[0].Intent = IntentIntern
	report.Rows[0].Placement = PlacementInterned
	report.Rows[0].ContractGrade = GradeForPlacement(PlacementInterned)
	report.Rows[0].ValidationStatus = ValidationConservative
	report.Rows[0].ProofIDs = nil
	report.Rows[0].Blockers = []string{"interning_not_supported_current_runtime"}
	report.Proofs = nil
	report.Summary = SummarizeRows(report.Rows)
	if err := ValidateReport(report); err != nil {
		t.Fatalf("ValidateReport conservative interning blocker: %v", err)
	}
}

func TestValidationPipelineCoverageRejectsArtifactWithoutPipeline(t *testing.T) {
	report := validPipelineCoverageForTest()
	report.Entries[0].ArtifactPath = ""
	err := ValidatePipelineCoverage(report)
	if err == nil || !strings.Contains(err.Error(), "artifact_path") {
		t.Fatalf("ValidatePipelineCoverage error = %v, want artifact_path rejection", err)
	}
}

func TestValidationPipelineCoverageRejectsExemptionWithArtifactPath(t *testing.T) {
	report := validPipelineCoverageForTest()
	report.Entries[0].Status = "formal_exemption_with_reason"
	report.Entries[0].Exemption = "interface-only type checks but emits no code artifact"
	err := ValidatePipelineCoverage(report)
	if err == nil || !strings.Contains(err.Error(), "artifact_path") {
		t.Fatalf("ValidatePipelineCoverage error = %v, want artifact_path exemption rejection", err)
	}
}

func validReportForTest() Report {
	proof := ProofSummary{
		ProofID:    "proof:ram:main:alloc0",
		Kind:       "allocation_placement",
		Subject:    "allocplan.placement:main:alloc0:stack:allocplan:main:alloc0:no_escape",
		StableHash: stableProofHash("allocation_placement", "allocplan.placement:main:alloc0:stack:allocplan:main:alloc0:no_escape", "allocplan.VerifyPlan"),
		Status:     "proven",
	}
	rows := []Row{{
		SiteID:           "site:main:alloc0",
		ValueID:          "alloc0",
		Function:         "main",
		Intent:           IntentAllocation,
		RequestedBytes:   16,
		Bounded:          true,
		Owner:            "function:main",
		Lifetime:         "function:main",
		EscapeStatus:     EscapeNoEscape,
		Placement:        PlacementStack,
		ProofIDs:         []string{proof.ProofID},
		ContractGrade:    GradeM1,
		ValidationStatus: ValidationValidated,
		SourceFactID:     "allocplan:main:alloc0",
	}}
	return Report{
		SchemaVersion: ReportSchemaV1,
		GitHead:       "e2c19b8ee276158f8eb2c54cf61e11bd84952893",
		Target:        "linux-x64",
		GeneratedBy:   "test",
		Rows:          rows,
		Proofs:        []ProofSummary{proof},
		Summary:       SummarizeRows(rows),
		NonClaims:     DefaultNonClaims(),
	}
}

func validPipelineCoverageForTest() PipelineCoverageReport {
	return PipelineCoverageReport{
		SchemaVersion: PipelineCoverageSchemaV1,
		GitHead:       "e2c19b8ee276158f8eb2c54cf61e11bd84952893",
		Target:        "linux-x64",
		GeneratedBy:   "test",
		Entries: []PipelineEntry{{
			Entrypoint:   "BuildFileWithStatsOpt",
			ArtifactPath: "app",
			Status:       "validated_by_pipeline",
			Validators:   []string{"ramcontract.ValidateReport"},
		}},
		NonClaims: DefaultNonClaims(),
	}
}
