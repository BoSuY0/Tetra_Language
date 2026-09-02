package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/proof"
)

func TestProofStoreFromProgramAdaptsTypedProofTerms(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "main",
		ProofGuards: []ProofGuard{{
			ID:     "proof:while:i:xs:1:1",
			Kind:   "range",
			Block:  "while.body",
			OpID:   "op.guard",
			Reason: "while loop range proof",
		}},
		ProofUses: []ProofUse{{
			ProofID: "proof:while:i:xs:1:1",
			Block:   "while.body",
			OpID:    "op.load",
			UseKind: "bounds_check",
			Source:  "examples/core_slices_smoke.tetra:12:5",
		}},
		ProofTerms: []ProofTerm{{
			ID:            "proof:while:i:xs:1:1",
			Kind:          "bounds_check",
			SubjectBaseID: "xs",
			IndexValueID:  "i",
			Operation:     "index_load",
			Range:         "0..xs.len",
			Source:        "examples/core_slices_smoke.tetra:12:5",
			FactsUsed:     []string{"index_in_range", "len_stable"},
		}},
	}}}

	store := ProofStoreFromProgram(prog)
	if len(store.Terms) != 1 {
		t.Fatalf("ProofStoreFromProgram terms = %d, want 1", len(store.Terms))
	}
	if err := store.Validate(); err != nil {
		t.Fatalf("proof store should validate: %v", err)
	}
	term := store.Terms[0]
	if term.Kind != proof.KindBounds {
		t.Fatalf("term kind = %q, want %q", term.Kind, proof.KindBounds)
	}
	if term.Subject.Kind != "plir.bounds" || !strings.Contains(term.Subject.ID, "main:xs:i:index_load") {
		t.Fatalf("term subject = %+v, want plir bounds subject for main xs/i load", term.Subject)
	}
	if term.PLIROpID != "op.load" || term.DominanceScope != "while.body" {
		t.Fatalf("term op/scope = %q/%q, want op.load/while.body", term.PLIROpID, term.DominanceScope)
	}

	ref := ProofReferenceForTerm("main", prog.Funcs[0].ProofTerms[0])
	if err := store.ValidateReferences([]proof.Reference{ref}); err != nil {
		t.Fatalf("proof reference should validate: %v", err)
	}
}
