package validation

import (
	"fmt"

	"tetra_language/compiler/internal/proof"
)

func ProofStoreFromReport(report ProofReport) proof.Store {
	terms := make([]proof.Term, 0, len(report.RemovedChecks))
	for _, removed := range report.RemovedChecks {
		terms = append(terms, ProofTermFromRemovedCheck(removed))
	}
	return proof.NewStore(terms...)
}

func ProofTermFromRemovedCheck(removed RemovedCheck) proof.Term {
	subject := proof.Subject{Kind: "validation.bounds", ID: fmt.Sprintf("%s:%d:%s", removed.Function, removed.Site, removed.Kind)}
	assumptions := append([]string(nil), removed.FactsUsed...)
	sourceSpan := ""
	status := proof.StatusConservative
	derivation := "validation.removed_bounds_check"
	if removed.ProofTerm != nil {
		term := removed.ProofTerm
		subject = proof.BoundsSubject(removed.Function, term.SubjectBaseID, term.IndexValueID, term.Operation, term.Range)
		if len(term.FactsUsed) > 0 {
			assumptions = append([]string(nil), term.FactsUsed...)
		}
		sourceSpan = term.Source
		status = proof.StatusProven
		derivation = "validation." + nonEmptyValidationProofField(term.Kind, "proof_term")
	}
	out := proof.Term{
		ID:                 removed.ProofID,
		Kind:               proof.KindBounds,
		Subject:            subject,
		Assumptions:        assumptions,
		DerivationRule:     derivation,
		SourceSpan:         sourceSpan,
		IROpID:             fmt.Sprintf("%s:%d", removed.Function, removed.Site),
		ProducerPass:       "validation.CheckBoundsProofsWithPLIR",
		ConsumerPasses:     []string{"memoryfacts.AddBoundsProofFacts", "ramcontract.FromAllocationPlan"},
		Status:             status,
		InvalidationPolicy: "invalidate_on_translation_or_bounds_fact_drift",
	}
	return proof.NewTerm(out)
}

func ProofReferenceForRemovedCheck(removed RemovedCheck) proof.Reference {
	term := ProofTermFromRemovedCheck(removed)
	return proof.Reference{ID: term.ID, Subject: term.Subject, StableHash: term.StableHash}
}

func nonEmptyValidationProofField(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
