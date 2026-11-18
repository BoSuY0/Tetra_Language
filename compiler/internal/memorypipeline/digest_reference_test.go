package memorypipeline

import (
	"sort"

	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

// The functions in this file are the code that made the canonical form of a
// program before digestFunction, digestPLIR and factIDsByFunction did, kept
// as it was. Program IDs, function digests and module plan digests are
// compared outside the process, so the code that makes them now must give
// what this code gives, down to which empty list is nil. Do not improve it.

// normalizePLIR returns a canonical copy of prog that a test may write to.
func normalizePLIR(prog *plir.Program) plir.Program {
	return referenceNormalizePLIR(prog)
}

// cloneFunction returns a copy of fn that a test may write to.
func cloneFunction(fn plir.Function) plir.Function {
	return referenceCloneFunction(fn)
}

func referenceNormalizePLIR(prog *plir.Program) plir.Program {
	if prog == nil {
		return plir.Program{}
	}
	out := plir.Program{
		Schema:     prog.Schema,
		ReleaseABI: prog.ReleaseABI,
		ReleaseDescriptorPool: releasecontract.CanonicalReleaseDescriptorPoolV1(
			prog.ReleaseDescriptorPool,
		),
		Funcs: make([]plir.Function, len(prog.Funcs)),
	}
	for i, fn := range prog.Funcs {
		out.Funcs[i] = referenceCloneFunction(fn)
	}
	sort.Slice(out.Funcs, func(i, j int) bool {
		return functionKey(out.Funcs[i]) < functionKey(out.Funcs[j])
	})
	for i := range out.Funcs {
		referenceNormalizeFunction(&out.Funcs[i])
	}
	return out
}

func referenceCloneFunction(fn plir.Function) plir.Function {
	out := fn
	out.Summary = cloneSummary(fn.Summary)
	if fn.LoopCurrentOwnerPhisV1 != nil {
		out.LoopCurrentOwnerPhisV1 = make(
			[]plir.LoopCurrentOwnerPhiV1, len(fn.LoopCurrentOwnerPhisV1),
		)
		for index, row := range fn.LoopCurrentOwnerPhisV1 {
			out.LoopCurrentOwnerPhisV1[index] = plir.CloneLoopCurrentOwnerPhiV1(row)
		}
	}
	out.ReleaseBindings = make([]releasecontract.ReleaseBindingV1, len(fn.ReleaseBindings))
	out.GuardedViewPatternAliasesV3 = append(
		[]plir.GuardedViewPatternAliasV3(nil), fn.GuardedViewPatternAliasesV3...,
	)
	for i := range fn.ReleaseBindings {
		out.ReleaseBindings[i] = releasecontract.CanonicalReleaseBindingV1(
			fn.ReleaseBindings[i],
		)
	}
	out.CleanupPlan = make([]plir.CleanupAction, len(fn.CleanupPlan))
	for i, action := range fn.CleanupPlan {
		out.CleanupPlan[i] = action
		out.CleanupPlan[i].GuardIDs = append([]string(nil), action.GuardIDs...)
	}
	out.Values = append([]plir.Value(nil), fn.Values...)
	out.Ops = make([]plir.Operation, len(fn.Ops))
	for i, op := range fn.Ops {
		out.Ops[i] = op
		if op.GuardedThrowCaseV3 != nil {
			caseCopy := *op.GuardedThrowCaseV3
			out.Ops[i].GuardedThrowCaseV3 = &caseCopy
		}
		out.Ops[i].Inputs = append([]string(nil), op.Inputs...)
		out.Ops[i].CallArgDirectLocalsV2 = append(
			[]string(nil), op.CallArgDirectLocalsV2...,
		)
		out.Ops[i].Outputs = append([]string(nil), op.Outputs...)
		out.Ops[i].ReleaseUses = make([]plir.ReleaseUseV1, len(op.ReleaseUses))
		for j, use := range op.ReleaseUses {
			out.Ops[i].ReleaseUses[j] = use
			out.Ops[i].ReleaseUses[j].GuardIDs = append([]string(nil), use.GuardIDs...)
		}
	}
	out.Facts = make([]plir.Fact, len(fn.Facts))
	for i, fact := range fn.Facts {
		out.Facts[i] = fact
		out.Facts[i].Uses = append([]string(nil), fact.Uses...)
	}
	out.Blocks = make([]plir.BasicBlock, len(fn.Blocks))
	for i, block := range fn.Blocks {
		out.Blocks[i] = block
		out.Blocks[i].Preds = append([]string(nil), block.Preds...)
		out.Blocks[i].Succs = append([]string(nil), block.Succs...)
		out.Blocks[i].Ops = append([]string(nil), block.Ops...)
	}
	out.Dominators = make([]plir.DominatorRow, len(fn.Dominators))
	for i, row := range fn.Dominators {
		out.Dominators[i] = row
		out.Dominators[i].Dominators = append([]string(nil), row.Dominators...)
	}
	out.ProofGuards = make([]plir.ProofGuard, len(fn.ProofGuards))
	for i, guard := range fn.ProofGuards {
		out.ProofGuards[i] = guard
		out.ProofGuards[i].Dominates = append([]plir.ProofUse(nil), guard.Dominates...)
	}
	out.ProofUses = append([]plir.ProofUse(nil), fn.ProofUses...)
	out.ProofTerms = make([]plir.ProofTerm, len(fn.ProofTerms))
	for i, term := range fn.ProofTerms {
		out.ProofTerms[i] = term
		out.ProofTerms[i].FactsUsed = append([]string(nil), term.FactsUsed...)
	}
	out.RangeFacts = make([]plir.RangeFact, len(fn.RangeFacts))
	for i, fact := range fn.RangeFacts {
		out.RangeFacts[i] = fact
		out.RangeFacts[i].Derivation = append([]string(nil), fact.Derivation...)
	}
	return out
}

func referenceNormalizeFunction(fn *plir.Function) {
	if fn == nil {
		return
	}
	normalizeSummary(fn.Summary)
	for i := range fn.ReleaseBindings {
		fn.ReleaseBindings[i] = releasecontract.CanonicalReleaseBindingV1(
			fn.ReleaseBindings[i],
		)
	}
	sort.Slice(fn.ReleaseBindings, func(i, j int) bool {
		return fn.ReleaseBindings[i].ID < fn.ReleaseBindings[j].ID
	})
	for i := range fn.CleanupPlan {
		sort.Strings(fn.CleanupPlan[i].GuardIDs)
	}
	if digest, err := plir.CleanupPlanDigest(fn.CleanupPlan); err == nil {
		fn.CleanupDigest = digest
	}
	sort.Slice(fn.Values, func(i, j int) bool {
		return fn.Values[i].ID < fn.Values[j].ID
	})
	sort.Slice(fn.Ops, func(i, j int) bool {
		return operationLess(fn.Ops[i], fn.Ops[j])
	})
	for i := range fn.Ops {
		for j := range fn.Ops[i].ReleaseUses {
			sort.Strings(fn.Ops[i].ReleaseUses[j].GuardIDs)
		}
	}
	sort.Slice(fn.Facts, func(i, j int) bool {
		return factLess(fn.Facts[i], fn.Facts[j])
	})
	for i := range fn.Facts {
		sort.Strings(fn.Facts[i].Uses)
	}
	sort.Slice(fn.Blocks, func(i, j int) bool {
		return fn.Blocks[i].ID < fn.Blocks[j].ID
	})
	for i := range fn.Blocks {
		sort.Strings(fn.Blocks[i].Preds)
		sort.Strings(fn.Blocks[i].Succs)
		sort.Strings(fn.Blocks[i].Ops)
	}
	sort.Slice(fn.Dominators, func(i, j int) bool {
		return fn.Dominators[i].Block < fn.Dominators[j].Block
	})
	for i := range fn.Dominators {
		sort.Strings(fn.Dominators[i].Dominators)
	}
	sort.Slice(fn.ProofGuards, func(i, j int) bool {
		return proofGuardLess(fn.ProofGuards[i], fn.ProofGuards[j])
	})
	for i := range fn.ProofGuards {
		sort.Slice(fn.ProofGuards[i].Dominates, func(a, b int) bool {
			return proofUseLess(
				fn.ProofGuards[i].Dominates[a],
				fn.ProofGuards[i].Dominates[b],
			)
		})
	}
	sort.Slice(fn.ProofUses, func(i, j int) bool {
		return proofUseLess(fn.ProofUses[i], fn.ProofUses[j])
	})
	sort.Slice(fn.ProofTerms, func(i, j int) bool {
		return proofTermKey(fn.ProofTerms[i]) < proofTermKey(fn.ProofTerms[j])
	})
	for i := range fn.ProofTerms {
		sort.Strings(fn.ProofTerms[i].FactsUsed)
	}
	for i := range fn.RangeFacts {
		sort.Strings(fn.RangeFacts[i].Derivation)
	}
	sortRangeFacts(fn.RangeFacts)
}

func referenceSourceFactIDsByFunction(facts []memoryfacts.Fact) map[string][]string {
	sets := map[string]map[string]struct{}{}
	for _, fact := range facts {
		id := string(fact.ID)
		if id == "" {
			continue
		}
		if sets[fact.FunctionID] == nil {
			sets[fact.FunctionID] = map[string]struct{}{}
		}
		sets[fact.FunctionID][id] = struct{}{}
	}
	out := make(map[string][]string, len(sets))
	for function, ids := range sets {
		for id := range ids {
			out[function] = append(out[function], id)
		}
		sort.Strings(out[function])
	}
	return out
}
