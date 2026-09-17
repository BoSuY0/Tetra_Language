package semantics

import "tetra_language/compiler/internal/frontend"

func prepareAggregateFieldAllocationOverwriteV1(
	stmt *frontend.AssignStmt, target, root, rootType string, types map[string]*TypeInfo,
	state *regionState, effects *effectContext,
) error {
	if !ownedAllocationPathHasAuthority(target, state) {
		return nil
	}
	previous := state.canonicalResourcePath(target)
	if source, named := resourcePathForExpr(stmt.Value); named {
		replacement := state.canonicalResourcePath(source)
		if replacement == previous {
			return nil // Exact self-assignment does not retire the allocation.
		}
		for _, leaf := range allocationLeafPaths(rootType, types, "", map[string]bool{}) {
			path := joinResourcePath(root, leaf)
			if path != target && ownedAllocationPathHasAuthority(path, state) &&
				ownershipAccessPathsAlias(state.canonicalResourcePath(path), replacement) {
				return ownershipDiagnosticf(stmt.At,
					"aggregate field replacement aliases a sibling allocation")
			}
		}
	}
	if err := effects.require(stmt.At, "mem"); err != nil {
		return err
	}
	state.markBorrowedSliceViewsConsumedByOwner(previous, stmt.At)
	state.markConsumed(previous, stmt.At)
	clearConsumedAllocationDestinationV1(state, target)
	return nil
}

func bindAggregateFieldAllocationV1(
	target, typeName string, expr frontend.Expr, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState,
) {
	if source, named := resourcePathForExpr(expr); named &&
		state.canonicalResourcePath(source) == state.canonicalResourcePath(target) {
		return
	}
	// A field assignment moves the new slice into its own destination slot.
	// The constructor's old alias must not survive or clear the retired owner.
	state.bindOwnershipAlias(target, "")
	bindOwnedAllocationSliceFromExpr(target, typeName, expr, funcs, types, module, imports, state)
}
