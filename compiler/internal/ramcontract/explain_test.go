package ramcontract

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
)

func TestExplainHeapShowsBlockerAndProofIDs(t *testing.T) {
	report := validReportForTest()
	report.Rows = []Row{heapFallbackRowForExplainTest()}
	report.Proofs = []ProofSummary{{
		ProofID:    "proof:ram:heap0",
		Kind:       "heap_fallback",
		Subject:    "allocplan.heap_fallback:main:heap0",
		StableHash: "sha256:heap0",
		Status:     "conservative",
	}}
	report.Summary = SummarizeRows(report.Rows)
	report.Functions = SummarizeFunctions(report.Rows)

	text, err := FormatExplanation(report)
	if err != nil {
		t.Fatalf("FormatExplanation: %v", err)
	}
	for _, want := range []string{
		"Heap blockers",
		"function=main",
		"site=site:main:heap0",
		"placement=heap_bounded",
		"grade=M4",
		"proof_ids=proof:ram:heap0",
		"blockers=escapes_return",
		"next_fix=",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("explain text missing %q:\n%s", want, text)
		}
	}
}

func TestExplainCopyShowsReason(t *testing.T) {
	report := validReportForTest()
	report.Rows = []Row{copyRowForExplainTest()}
	report.Proofs = []ProofSummary{{
		ProofID:    "proof:ram:copy0",
		Kind:       "copy_necessity",
		Subject:    "memory.copy:main:copy0",
		StableHash: "sha256:copy0",
		Status:     "conservative",
	}}
	report.Summary = SummarizeRows(report.Rows)
	report.Functions = SummarizeFunctions(report.Rows)

	text, err := FormatExplanation(report)
	if err != nil {
		t.Fatalf("FormatExplanation: %v", err)
	}
	for _, want := range []string{
		"Copy blockers",
		"function=main",
		"site=site:main:copy0",
		"placement=eliminated",
		"grade=M0",
		"proof_ids=proof:ram:copy0",
		"copy_reason=copy_into_no_allocation: copies into caller-owned destination without allocation",
		"next_fix=",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("explain text missing %q:\n%s", want, text)
		}
	}
}

func TestExplainMemoryDistinguishesUnknownFromUnsafe(t *testing.T) {
	report := validReportForTest()
	report.Rows = []Row{
		{
			SiteID:           "site:main:unknown0",
			ValueID:          "unknown0",
			Function:         "main",
			Intent:           IntentHeapFallback,
			Owner:            "function:main",
			Lifetime:         "unknown",
			EscapeStatus:     EscapeUnknown,
			Placement:        PlacementHeapUnbounded,
			Blockers:         []string{"unknown_escape", "unknown_size"},
			ReasonCodes:      []string{allocplan.HeapReasonDynamicLifetime},
			HeapReasonCodes:  []string{allocplan.HeapReasonDynamicLifetime},
			ContractGrade:    GradeM5,
			ValidationStatus: ValidationConservative,
			SourceFactID:     "allocplan:main:unknown0",
		},
		{
			SiteID:           "site:main:unsafe0",
			ValueID:          "unsafe0",
			Function:         "main",
			Intent:           IntentAllocation,
			Owner:            "external:unsafe",
			Lifetime:         "external",
			EscapeStatus:     EscapeUnsafe,
			Placement:        PlacementExternal,
			Blockers:         []string{"unsafe_exposure"},
			ContractGrade:    GradeM6,
			ValidationStatus: ValidationConservative,
			SourceFactID:     "allocplan:main:unsafe0",
		},
	}
	report.Proofs = nil
	report.Summary = SummarizeRows(report.Rows)
	report.Functions = SummarizeFunctions(report.Rows)

	text, err := FormatExplanation(report)
	if err != nil {
		t.Fatalf("FormatExplanation: %v", err)
	}
	for _, want := range []string{
		"memory_status=unknown_evidence",
		"site=site:main:unknown0",
		"blockers=unknown_escape,unknown_size",
		"memory_status=unsafe_exposure",
		"site=site:main:unsafe0",
		"blockers=unsafe_exposure",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("explain text missing %q:\n%s", want, text)
		}
	}
}

func TestExplainRAMContractShowsGradePerFunction(t *testing.T) {
	report := validReportForTest()
	report.Rows = []Row{
		validReportForTest().Rows[0],
		heapFallbackRowForExplainTest(),
	}
	report.Proofs = append(validReportForTest().Proofs, ProofSummary{
		ProofID:    "proof:ram:heap0",
		Kind:       "heap_fallback",
		Subject:    "allocplan.heap_fallback:main:heap0",
		StableHash: "sha256:heap0",
		Status:     "conservative",
	})
	report.Summary = SummarizeRows(report.Rows)
	report.Functions = SummarizeFunctions(report.Rows)

	text, err := FormatExplanation(report)
	if err != nil {
		t.Fatalf("FormatExplanation: %v", err)
	}
	for _, want := range []string{
		"Function grades",
		"function=main grade=M4 rows=2 heap_rows=1 copy_rows=0",
		"artifact_grade=M4",
		"JSON reports remain canonical",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("explain text missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(strings.ToLower(text), "optimized") {
		t.Fatalf("explain text must not claim optimized for conservative rows:\n%s", text)
	}
}

func heapFallbackRowForExplainTest() Row {
	return Row{
		SiteID:           "site:main:heap0",
		ValueID:          "heap0",
		Function:         "main",
		Intent:           IntentHeapFallback,
		RequestedBytes:   8192,
		Bounded:          true,
		Owner:            "function:main",
		Lifetime:         "unknown",
		EscapeStatus:     EscapeReturn,
		Placement:        PlacementHeapBounded,
		ProofIDs:         []string{"proof:ram:heap0"},
		Blockers:         []string{"escapes_return"},
		ReasonCodes:      []string{allocplan.HeapReasonEscapeReturn},
		HeapReasonCodes:  []string{allocplan.HeapReasonEscapeReturn},
		ContractGrade:    GradeM4,
		ValidationStatus: ValidationConservative,
		SourceFactID:     "allocplan:main:heap0",
	}
}

func copyRowForExplainTest() Row {
	return Row{
		SiteID:           "site:main:copy0",
		ValueID:          "copy0",
		Function:         "main",
		Intent:           IntentCopyIntoNoAllocation,
		Owner:            "function:main",
		Lifetime:         "function:main",
		EscapeStatus:     EscapeNoEscape,
		Placement:        PlacementEliminated,
		ProofIDs:         []string{"proof:ram:copy0"},
		CopyReason:       "copy_into_no_allocation: copies into caller-owned destination without allocation",
		FreePoint:        "not_applicable",
		ContractGrade:    GradeM0,
		ValidationStatus: ValidationConservative,
		SourceFactID:     "memoryfacts:copy_into:copy0",
	}
}
