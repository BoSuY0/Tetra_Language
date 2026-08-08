package ramcontract

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/memoryfacts"
)

func TestBuildReportFromAllocPlanPreservesSourceFactIDAndPlacementProof(t *testing.T) {
	plan := &allocplan.Plan{Functions: []allocplan.FunctionPlan{{
		Name: "main",
		Allocations: []allocplan.Allocation{{
			ID:                    "xs",
			SiteID:                "alloc:main:xs",
			ValueID:               "alloc_intent:xs",
			Source:                "test.tetra:3:17",
			Builtin:               "core.make_u8",
			ElementType:           "u8",
			ByteSize:              16,
			LengthStatus:          allocplan.LengthStatusNormal,
			Escape:                allocplan.EscapeNoEscape,
			Storage:               allocplan.StorageStack,
			PlannedStorage:        allocplan.StorageStack,
			ActualLoweringStorage: allocplan.StorageStack,
			Reason:                "fixed small no-escape allocation is 16 bytes",
			ValidationStatus:      "validated_no_escape",
			LoweringStatus:        "stack_lowering",
			BytesRequested:        16,
			BytesReserved:         16,
		}},
	}}}

	report := BuildReportFromAllocPlan(plan, "linux-x64", "unknown", "test")
	if len(report.Rows) != 1 {
		t.Fatalf("RAM rows = %d, want 1: %+v", len(report.Rows), report.Rows)
	}
	row := report.Rows[0]
	if row.SourceFactID != "allocplan:main:xs" {
		t.Fatalf("source_fact_id = %q, want allocplan lineage", row.SourceFactID)
	}
	if len(row.ProofIDs) != 1 {
		t.Fatalf("proof_ids = %+v, want placement proof", row.ProofIDs)
	}
	proof, ok := proofSummaryByID(report, row.ProofIDs[0])
	if !ok {
		t.Fatalf("proof %q missing from summary: %+v", row.ProofIDs[0], report.Proofs)
	}
	wantSubject := "allocplan.placement:main:alloc_intent:xs:stack:allocplan:main:xs:no_escape"
	if proof.Kind != "allocation_placement" || proof.Subject != wantSubject {
		t.Fatalf("proof = %+v, want allocation placement subject %q", proof, wantSubject)
	}
	if wantHash := stableProofHash(proof.Kind, proof.Subject, "allocplan.VerifyPlan"); proof.StableHash != wantHash {
		t.Fatalf("proof stable_hash = %q, want %q", proof.StableHash, wantHash)
	}
	if err := ValidateReport(report); err != nil {
		t.Fatalf("ValidateReport(BuildReportFromAllocPlan): %v", err)
	}
}

func TestBuildReportFromAllocPlanAndMemoryReportProjectsCopyIntoNoAllocation(t *testing.T) {
	memory := memoryfacts.Report{
		SchemaVersion: memoryfacts.ReportSchemaV1,
		Rows: []memoryfacts.ReportRow{{
			FunctionID:   "main",
			ValueID:      "dst",
			SiteID:       "test.tetra:6:31",
			SourceSpan:   "test.tetra:6:31",
			SourceFactID: "plir:main:op_copy_into:copy_into_operation",
			SourceStage:  memoryfacts.StagePLIR,
			Claim:        "copy_into_operation",
			ClaimLevel:   memoryfacts.ClaimEvidenceOnly,
			OwnerID:      "dst",
			CostClass:    memoryfacts.CostInstrumentationOnly,
			Reason:       "copy_into operation from \"src\" into \"dst\" records destination capacity and overlap contract",
		}},
	}

	report := BuildReportFromAllocPlanAndMemoryReport(nil, memory, "linux-x64", "unknown", "test")
	var row Row
	found := false
	for _, candidate := range report.Rows {
		if candidate.Intent == IntentCopyIntoNoAllocation {
			row = candidate
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing copy_into_no_allocation row: %+v", report.Rows)
	}
	if row.SourceFactID != "plir:main:op_copy_into:copy_into_operation" ||
		row.Placement != PlacementEliminated ||
		row.RequestedBytes != 0 ||
		!strings.Contains(row.CopyReason, "copy_into_no_allocation") {
		t.Fatalf("copy_into RAM row = %+v", row)
	}
	if err := ValidateReport(report); err != nil {
		t.Fatalf("ValidateReport(copy_into RAM report): %v", err)
	}
}

func proofSummaryByID(report Report, id string) (ProofSummary, bool) {
	for _, proof := range report.Proofs {
		if proof.ProofID == id {
			return proof, true
		}
	}
	return ProofSummary{}, false
}
