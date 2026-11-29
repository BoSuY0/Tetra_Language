package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// AggregateReturnLeafProvenFreshV17 reports whether the owned slice leaf of a
// canonical struct result is a fresh birth that the caller alone owns.
//
// The checker found no parameter provenance for the leaf, yet a by-value
// parameter of the same slice type exists, so the summary alone cannot rule
// out an alias. The producer side closes that gap: when its returns do not
// all build the leaf from a fresh allocation builtin, the canonical checker
// quarantines the producer (see aggregateResidueProducerNeedsQuarantineV17),
// and a quarantined producer never satisfies this predicate. Callers use it
// only on the canonical lane, where that producer proof runs.
func AggregateReturnLeafProvenFreshV17(
	sig FuncSig, leaf OwnedAllocationLeafV1, types map[string]*TypeInfo,
) bool {
	return sig.ReleaseLifecycleUnsupported == "" &&
		aggregateResidueFreshContractV17(sig, leaf, types)
}

// aggregateResidueFreshContractV17 is the signature class whose leaf would
// otherwise be refused as ambiguous only because of a same-typed parameter.
// The checker binds the struct return descriptor after its fixpoint, so the
// class is stated by the facts that later derive it: a local, synchronous,
// non-borrowed struct result.
func aggregateResidueFreshContractV17(
	sig FuncSig, leaf OwnedAllocationLeafV1, types map[string]*TypeInfo,
) bool {
	if leaf.Path == "" || !ownedAllocationSliceType(leaf.TypeName) ||
		!sig.ReleaseContractLocal || sig.Generic || sig.Async || sig.ThrowsType != "" ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		sig.ReturnRegionParam >= 0 || sig.ReturnResourceParam >= 0 ||
		len(sig.ReturnRegionSummary) != 0 || len(sig.ReturnResourceSummary) != 0 ||
		len(sig.ReturnOwnerSummary) != 0 {
		return false
	}
	info := types[sig.ReturnType]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	leaves, ok := OwnedAllocationLeavesV1(sig.ReturnType, types)
	if !ok || !aggregateResidueHasLeafV17(leaves, leaf) {
		return false
	}
	for index, name := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if ownership == "consume" || ownership == "borrow" {
			continue
		}
		candidates, _ := OwnedAllocationLeavesV1(name, types)
		for _, candidate := range candidates {
			if candidate.TypeName == leaf.TypeName {
				return true
			}
		}
	}
	return false
}

func aggregateResidueHasLeafV17(leaves []OwnedAllocationLeafV1, leaf OwnedAllocationLeafV1) bool {
	for _, candidate := range leaves {
		if candidate.Path == leaf.Path && candidate.TypeName == leaf.TypeName {
			return true
		}
	}
	return false
}

// aggregateResidueProducerNeedsQuarantineV17 fails closed for a producer in
// the fresh contract class whose returns are not all proven fresh for a
// leaf. It also quarantines a producer that mixes a parameter-provenance
// leaf with a fresh birth of that leaf on another return: the caller would
// bind the leaf as an alias and the fresh birth would have no owner.
func aggregateResidueProducerNeedsQuarantineV17(
	fn *frontend.FuncDecl, sig FuncSig, types map[string]*TypeInfo,
) bool {
	if fn == nil || !sig.ReleaseContractLocal || sig.Async ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
		return false
	}
	info := types[sig.ReturnType]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	leaves, ok := OwnedAllocationLeavesV1(sig.ReturnType, types)
	if !ok {
		return false
	}
	var returns []*frontend.ReturnStmt
	aggregateResidueCollectReturnsV17(fn.Body, &returns)
	for _, leaf := range leaves {
		if aggregateResidueFreshContractV17(sig, leaf, types) {
			if !aggregateResidueReturnsFreshV17(returns, leaf.Path) {
				return true
			}
			continue
		}
		if region, found := sig.ReturnRegionSummary[leaf.Path]; found && region >= 0 &&
			aggregateResidueAnyReturnFreshV17(returns, leaf.Path) {
			return true
		}
	}
	return false
}

func aggregateResidueReturnsFreshV17(returns []*frontend.ReturnStmt, path string) bool {
	if len(returns) == 0 {
		return false
	}
	for _, stmt := range returns {
		if !aggregateResidueLeafFreshV17(stmt.Value, path) {
			return false
		}
	}
	return true
}

func aggregateResidueAnyReturnFreshV17(returns []*frontend.ReturnStmt, path string) bool {
	for _, stmt := range returns {
		if aggregateResidueLeafFreshV17(stmt.Value, path) {
			return true
		}
	}
	return false
}

// aggregateResidueLeafFreshV17 follows a leaf path through nested struct
// literals and accepts only an owned allocation builtin at its end. The
// checker has already rewritten a slice copy() into its builtin.
func aggregateResidueLeafFreshV17(expr frontend.Expr, path string) bool {
	head, rest, nested := strings.Cut(path, ".")
	lit, ok := expr.(*frontend.StructLitExpr)
	if !ok {
		return false
	}
	var value frontend.Expr
	matches := 0
	for _, field := range lit.Fields {
		if field.Name == head {
			value = field.Value
			matches++
		}
	}
	if matches != 1 || value == nil {
		return false
	}
	if nested {
		return aggregateResidueLeafFreshV17(value, rest)
	}
	return blockLocalBirthIsAllocationV1(value)
}

// aggregateResidueCollectReturnsV17 gathers every return of the function
// body. Closure bodies are expressions and keep their own returns.
func aggregateResidueCollectReturnsV17(stmts []frontend.Stmt, out *[]*frontend.ReturnStmt) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.ReturnStmt:
			*out = append(*out, s)
		case *frontend.IfStmt:
			aggregateResidueCollectReturnsV17(s.Then, out)
			aggregateResidueCollectReturnsV17(s.Else, out)
		case *frontend.IfLetStmt:
			aggregateResidueCollectReturnsV17(s.Then, out)
			aggregateResidueCollectReturnsV17(s.Else, out)
		case *frontend.WhileStmt:
			aggregateResidueCollectReturnsV17(s.Body, out)
		case *frontend.ForRangeStmt:
			aggregateResidueCollectReturnsV17(s.Body, out)
		case *frontend.MatchStmt:
			for _, arm := range s.Cases {
				aggregateResidueCollectReturnsV17(arm.Body, out)
			}
		case *frontend.DeferStmt:
			aggregateResidueCollectReturnsV17(s.Body, out)
		case *frontend.UnsafeStmt:
			aggregateResidueCollectReturnsV17(s.Body, out)
		case *frontend.IslandStmt:
			aggregateResidueCollectReturnsV17(s.Body, out)
		}
	}
}
