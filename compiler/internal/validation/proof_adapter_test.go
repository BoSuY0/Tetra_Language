package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/proof"
)

func TestProofStoreFromReportAdaptsRemovedChecks(t *testing.T) {
	report := ProofReport{RemovedChecks: []RemovedCheck{{
		Function: "main",
		Site:     7,
		Kind:     "i32.load",
		ProofID:  "proof:while:i:xs:1:1",
		ProofTerm: &ProofTerm{
			ID:            "proof:while:i:xs:1:1",
			Kind:          "bounds_check",
			SubjectBaseID: "xs",
			IndexValueID:  "i",
			Operation:     "index_load",
			Range:         "0..xs.len",
			Source:        "examples/core_slices_smoke.tetra:12:5",
			FactsUsed:     []string{"index_in_range", "len_stable"},
		},
		FactsUsed: []string{"index_in_range", "len_stable"},
	}}}

	store := ProofStoreFromReport(report)
	if len(store.Terms) != 1 {
		t.Fatalf("ProofStoreFromReport terms = %d, want 1", len(store.Terms))
	}
	if err := store.Validate(); err != nil {
		t.Fatalf("proof store should validate: %v", err)
	}
	term := store.Terms[0]
	if term.Kind != proof.KindBounds {
		t.Fatalf("term kind = %q, want %q", term.Kind, proof.KindBounds)
	}
	if term.ProducerPass != "validation.CheckBoundsProofsWithPLIR" {
		t.Fatalf("producer pass = %q", term.ProducerPass)
	}
	if term.IROpID != "main:7" {
		t.Fatalf("IR op id = %q, want main:7", term.IROpID)
	}
	if term.Subject.Kind != "plir.bounds" || !strings.Contains(term.Subject.ID, "main:xs:i:index_load") {
		t.Fatalf("term subject = %+v, want validation/plir bounds subject", term.Subject)
	}

	ref := ProofReferenceForRemovedCheck(report.RemovedChecks[0])
	if err := store.ValidateReferences([]proof.Reference{ref}); err != nil {
		t.Fatalf("proof reference should validate: %v", err)
	}
}
