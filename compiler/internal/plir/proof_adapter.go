package plir

import (
	"sort"
	"strconv"

	"tetra_language/compiler/internal/proof"
)

func ProofStoreFromProgram(prog *Program) proof.Store {
	if prog == nil {
		return proof.NewStore()
	}
	var terms []proof.Term
	for _, fn := range prog.Funcs {
		terms = append(terms, ProofTermsFromFunction(fn)...)
	}
	sort.SliceStable(terms, func(i, j int) bool {
		if terms[i].ID == terms[j].ID {
			return terms[i].Subject.ID < terms[j].Subject.ID
		}
		return terms[i].ID < terms[j].ID
	})
	return proof.NewStore(terms...)
}

func ProofTermsFromFunction(fn Function) []proof.Term {
	if len(fn.ProofTerms) == 0 {
		return nil
	}
	uses := map[string]ProofUse{}
	for _, use := range fn.ProofUses {
		if _, ok := uses[use.ProofID]; !ok {
			uses[use.ProofID] = use
		}
	}
	guards := map[string]ProofGuard{}
	for _, guard := range fn.ProofGuards {
		guards[guard.ID] = guard
	}
	terms := make([]proof.Term, 0, len(fn.ProofTerms))
	for _, term := range fn.ProofTerms {
		terms = append(terms, ProofTermToProof(term, fn.Name, uses[term.ID], guards[term.ID]))
	}
	return terms
}

func ProofTermToProof(term ProofTerm, function string, use ProofUse, guard ProofGuard) proof.Term {
	out := proof.Term{
		ID:                 term.ID,
		Kind:               proofKindFromPLIR(term.Kind),
		Subject:            proof.BoundsSubject(function, term.SubjectBaseID, term.IndexValueID, term.Operation, term.Range),
		Assumptions:        append([]string(nil), term.FactsUsed...),
		DerivationRule:     "plir." + nonEmptyProofField(term.Kind, "proof_term"),
		SourceSpan:         term.Source,
		ProducerPass:       "plir",
		ConsumerPasses:     []string{"validation.CheckBoundsProofsWithPLIR"},
		Status:             proof.StatusProven,
		InvalidationPolicy: "invalidate_on_mutation_or_alias_epoch",
	}
	if use.OpID != "" {
		out.PLIROpID = use.OpID
	}
	if out.SourceSpan == "" && use.Source != "" {
		out.SourceSpan = use.Source
	}
	if guard.Block != "" {
		out.DominanceScope = guard.Block
	}
	if term.IslandID != "" {
		out.LifetimeScope = term.IslandID
	}
	if term.Epoch != 0 {
		out.MutationEpoch = strconv.Itoa(term.Epoch)
		out.AliasEpoch = strconv.Itoa(term.Epoch)
	}
	return proof.NewTerm(out)
}

func ProofReferenceForTerm(function string, term ProofTerm) proof.Reference {
	return proof.Reference{
		ID:      term.ID,
		Subject: proof.BoundsSubject(function, term.SubjectBaseID, term.IndexValueID, term.Operation, term.Range),
	}
}

func proofKindFromPLIR(kind string) proof.Kind {
	switch kind {
	case "bounds_check", "range":
		return proof.KindBounds
	default:
		return proof.Kind(kind)
	}
}

func nonEmptyProofField(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
