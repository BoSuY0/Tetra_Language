package ramcontract

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/proof"
)

func BuildProofStoreSummaryFromProofStore(store proof.Store, target string, gitHead string, generatedBy string, nonClaims []string) ProofStoreSummary {
	if len(nonClaims) == 0 {
		nonClaims = DefaultNonClaims()
	}
	out := ProofStoreSummary{
		SchemaVersion: ProofStoreSummarySchemaV1,
		GitHead:       defaultString(gitHead, "unknown"),
		Target:        target,
		GeneratedBy:   defaultString(generatedBy, "tetra-compiler"),
		NonClaims:     append([]string(nil), nonClaims...),
	}
	for _, term := range store.Terms {
		out.Proofs = append(out.Proofs, ProofSummary{
			ProofID:    term.ID,
			Kind:       string(term.Kind),
			Subject:    proofSubjectString(term.Subject),
			StableHash: term.StableHash,
			Status:     string(term.Status),
		})
	}
	sort.Slice(out.Proofs, func(i, j int) bool {
		if out.Proofs[i].ProofID == out.Proofs[j].ProofID {
			return out.Proofs[i].Subject < out.Proofs[j].Subject
		}
		return out.Proofs[i].ProofID < out.Proofs[j].ProofID
	})
	out.Summary.ProofCount = len(out.Proofs)
	for _, proof := range out.Proofs {
		switch proof.Status {
		case "proven":
			out.Summary.Proven++
		case "conservative":
			out.Summary.Conservative++
		case "rejected":
			out.Summary.Rejected++
		default:
			out.Summary.Unknown++
		}
	}
	return out
}

func proofSubjectString(subject proof.Subject) string {
	kind := strings.TrimSpace(subject.Kind)
	id := strings.TrimSpace(subject.ID)
	if kind == "" {
		return id
	}
	if id == "" {
		return kind
	}
	return kind + ":" + id
}
