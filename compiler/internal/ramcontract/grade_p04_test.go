package ramcontract

import (
	"strings"
	"testing"
)

func TestInferMemoryGradeM0NoRows(t *testing.T) {
	if got := SummarizeRows(nil).ArtifactGrade; got != GradeM0 {
		t.Fatalf("empty artifact grade = %s, want M0", got)
	}
}

func TestInferMemoryGradeM1StackOnly(t *testing.T) {
	rows := []Row{gradeRow("main", PlacementStack, IntentAllocation, 16)}
	if got := SummarizeRows(rows).ArtifactGrade; got != GradeM1 {
		t.Fatalf("stack artifact grade = %s, want M1", got)
	}
}

func TestInferMemoryGradeM3ExplicitIsland(t *testing.T) {
	rows := []Row{gradeRow("main", PlacementIsland, IntentRegionAlloc, 32)}
	if got := SummarizeRows(rows).ArtifactGrade; got != GradeM3 {
		t.Fatalf("island artifact grade = %s, want M3", got)
	}
}

func TestInferMemoryGradeM4BoundedHeap(t *testing.T) {
	rows := []Row{gradeRow("main", PlacementHeapBounded, IntentHeapFallback, 64)}
	if got := SummarizeRows(rows).ArtifactGrade; got != GradeM4 {
		t.Fatalf("bounded heap artifact grade = %s, want M4", got)
	}
}

func TestInferMemoryGradeM5UnboundedHeap(t *testing.T) {
	rows := []Row{gradeRow("main", PlacementHeapUnbounded, IntentHeapFallback, 128)}
	if got := SummarizeRows(rows).ArtifactGrade; got != GradeM5 {
		t.Fatalf("unbounded heap artifact grade = %s, want M5", got)
	}
}

func TestInferMemoryGradeM6UnknownConservative(t *testing.T) {
	rows := []Row{gradeRow("main", PlacementRejected, IntentAllocation, 0)}
	if got := SummarizeRows(rows).ArtifactGrade; got != GradeM6 {
		t.Fatalf("unknown conservative artifact grade = %s, want M6", got)
	}
}

func TestValidateMemoryGradeRejectsFunctionSummaryDrift(t *testing.T) {
	rows := []Row{gradeRow("main", PlacementHeapBounded, IntentHeapFallback, 64)}
	report := BuildGradeReport(Report{
		SchemaVersion: ReportSchemaV1,
		GitHead:       "unknown",
		Target:        "linux-x64",
		GeneratedBy:   "test",
		Rows:          rows,
		Summary:       SummarizeRows(rows),
		NonClaims:     DefaultNonClaims(),
	})
	report.Functions[0].Grade = GradeM0
	err := ValidateGradeReport(report)
	if err == nil || !strings.Contains(err.Error(), "functions summary") {
		t.Fatalf("ValidateGradeReport error = %v, want function summary drift rejection", err)
	}
}

func TestValidateMemoryGradeRejectsUnboundedSummaryDrift(t *testing.T) {
	rows := []Row{gradeRow("main", PlacementHeapUnbounded, IntentHeapFallback, 0)}
	report := BuildGradeReport(Report{
		SchemaVersion: ReportSchemaV1,
		GitHead:       "unknown",
		Target:        "linux-x64",
		GeneratedBy:   "test",
		Rows:          rows,
		Summary:       SummarizeRows(rows),
		NonClaims:     DefaultNonClaims(),
	})
	report.Summary.UnboundedRows = 0
	err := ValidateGradeReport(report)
	if err == nil || !strings.Contains(err.Error(), "unbounded_rows") {
		t.Fatalf("ValidateGradeReport error = %v, want unbounded_rows drift rejection", err)
	}
}

func gradeRow(function string, placement Placement, intent Intent, bytes int64) Row {
	return Row{
		SiteID:           "site:" + function + ":" + string(placement),
		ValueID:          "value:" + string(placement),
		Function:         function,
		Intent:           intent,
		RequestedBytes:   bytes,
		Bounded:          placement != PlacementHeapUnbounded,
		Owner:            "function:" + function,
		Lifetime:         "function:" + function,
		EscapeStatus:     EscapeUnknown,
		Placement:        placement,
		Blockers:         []string{"grade_fixture"},
		ContractGrade:    GradeForPlacement(placement),
		ValidationStatus: ValidationConservative,
		SourceFactID:     "test:" + function + ":" + string(placement),
	}
}
