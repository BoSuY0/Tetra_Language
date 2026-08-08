package ramcontract

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/proof"
)

func TestBuildProofStoreSummaryFromProofStore(t *testing.T) {
	term := proof.NewTerm(proof.Term{
		ID:             "proof:while:i:xs:1:1",
		Kind:           proof.KindBounds,
		Subject:        proof.BoundsSubject("main", "xs", "i", "index_load", "0..xs.len"),
		Assumptions:    []string{"index_in_range", "len_stable"},
		DerivationRule: "plir.bounds_check",
		SourceSpan:     "examples/core_slices_smoke.tetra:12:5",
		PLIROpID:       "op.load",
		ProducerPass:   "plir",
		Status:         proof.StatusProven,
	})
	store := proof.NewStore(term)

	report := BuildProofStoreSummaryFromProofStore(store, "linux-x64", "git-head", "test", []string{"no full formal proof claim"})
	if err := ValidateProofStoreSummary(report); err != nil {
		t.Fatalf("ValidateProofStoreSummary: %v", err)
	}
	if report.SchemaVersion != ProofStoreSummarySchemaV1 || report.Target != "linux-x64" || report.GitHead != "git-head" {
		t.Fatalf("unexpected summary header: %+v", report)
	}
	if report.Summary.ProofCount != 1 || report.Summary.Proven != 1 {
		t.Fatalf("summary counts = %+v, want one proven proof", report.Summary)
	}
	if len(report.Proofs) != 1 || report.Proofs[0].ProofID != term.ID || report.Proofs[0].StableHash != term.StableHash {
		t.Fatalf("proof projection = %+v, want term identity/hash", report.Proofs)
	}
	if report.Proofs[0].Kind != string(proof.KindBounds) || report.Proofs[0].Subject != "plir.bounds:main:xs:i:index_load:0..xs.len" {
		t.Fatalf("proof projection kind/subject = %q/%q", report.Proofs[0].Kind, report.Proofs[0].Subject)
	}
}

func TestValidateProofStoreSummaryRejectsMissingProofFields(t *testing.T) {
	report := ProofStoreSummary{
		SchemaVersion: ProofStoreSummarySchemaV1,
		Target:        "linux-x64",
		GeneratedBy:   "test",
		Proofs: []ProofSummary{{
			ProofID: "proof:missing-fields",
			Status:  "proven",
		}},
		NonClaims: []string{"no full formal proof claim"},
	}
	report.Summary.ProofCount = 1
	report.Summary.Proven = 1

	err := ValidateProofStoreSummary(report)
	if err == nil {
		t.Fatalf("expected missing proof fields rejection")
	}
	for _, want := range []string{"kind", "subject", "stable_hash"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("ValidateProofStoreSummary error = %v, want %q", err, want)
		}
	}
}

func TestValidateProofStoreSummaryRejectsStatusCountDrift(t *testing.T) {
	report := ProofStoreSummary{
		SchemaVersion: ProofStoreSummarySchemaV1,
		Target:        "linux-x64",
		GeneratedBy:   "test",
		Proofs: []ProofSummary{{
			ProofID:    "proof:bounds",
			Kind:       "bounds",
			Subject:    "plir.bounds:main:xs:i:index_load",
			StableHash: "sha256:test",
			Status:     "proven",
		}},
		NonClaims: []string{"no full formal proof claim"},
	}
	report.Summary.ProofCount = 1
	report.Summary.Proven = 0
	report.Summary.Unknown = 1

	err := ValidateProofStoreSummary(report)
	if err == nil || !strings.Contains(err.Error(), "proven count") {
		t.Fatalf("ValidateProofStoreSummary error = %v, want proven count drift", err)
	}
}
