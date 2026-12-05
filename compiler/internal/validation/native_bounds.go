package validation

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/islandkernel"
	"tetra_language/compiler/internal/plir"
)

// BindNativeBounds uses the validated PLIR reference as the final machine
// proof ID. A candidate store retains its runtime check unless that same
// validation authorizes its exact source site and operation.
func BindNativeBounds(program *ir.IRProgram, proofs *plir.Program, report ProofReport) {
	loads := make(map[string][]RemovedCheck)
	for _, check := range report.RemovedChecks {
		loads[check.Function] = append(loads[check.Function], check)
	}
	wanted := make(map[string]bool)
	for _, fn := range program.Funcs {
		for i := range fn.Instrs {
			in := &fn.Instrs[i]
			if in.ProofID != "" && isIndexStore(in.Kind) {
				wanted[fn.Name] = true
				break
			}
		}
	}
	if len(loads) == 0 && len(wanted) == 0 {
		return
	}
	guards, terms, uses := collectPLIRProofEvidence(proofs, wanted)
	for _, fn := range program.Funcs {
		for _, check := range loads[fn.Name] {
			fn.Instrs[check.Site].ProofID = check.ProofID
		}
		if !wanted[fn.Name] {
			continue
		}
		for site := range fn.Instrs {
			in := &fn.Instrs[site]
			if in.ProofID == "" || !isIndexStore(in.Kind) {
				continue
			}
			check := removedCheckAt(fn.Name, site, in)
			if check.Source == "" {
				continue
			}
			const operation = "index_store"
			guard, term, use := guards[fn.Name], terms[fn.Name], uses[fn.Name]
			if !guard[check.ProofID] || !proofUsesContainSite(use[check.ProofID], operation, check.Source) {
				id, ok := resolveRemovedProofID(check, operation, guard, term, use)
				if !ok {
					continue
				}
				check.ProofID = id
			}
			proof := term[check.ProofID]
			if proof.Operation != operation {
				continue
			}
			req := islandKernelProofRequest(proof, operation)
			if islandkernel.CanEliminateBoundsCheck(req).Decision == islandkernel.Accept &&
				islandkernel.CanEraseRuntimeCheck(req).Decision == islandkernel.Accept {
				in.ProofID, in.BoundsProven = check.ProofID, true
			}
		}
	}
}

func isIndexStore(kind ir.IRInstrKind) bool {
	return kind == ir.IRIndexStoreI32 || kind == ir.IRIndexStoreU8 || kind == ir.IRIndexStoreU16
}
