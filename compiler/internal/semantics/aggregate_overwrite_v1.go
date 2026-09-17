package semantics

import "tetra_language/compiler/internal/frontend"

// Replacing an owned aggregate retires the old allocations, including their
// original source aliases. Binding the replacement must not resurrect them.
func prepareAggregateAllocationOverwriteV1(
	stmt *frontend.AssignStmt, typeName string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
	state *regionState, effects *effectContext,
) error {
	root, named := stmt.Target.(*frontend.IdentExpr)
	_, constructed := stmt.Value.(*frontend.StructLitExpr)
	if !named || !constructed || state == nil {
		return nil
	}
	_, supported, err := aggregateAllocationReleaseV1(typeName, types)
	if err != nil || !supported {
		return err
	}
	previous := ownedAllocationTreeFromExpr(root, typeName, funcs, types, module, imports, state)
	if len(previous) == 0 || !actorResultAllocationReturnProvenV1(
		stmt.Value, typeName, funcs, types, module, imports, state,
	) {
		return nil // Other lifecycle shapes remain outside canonical source admission.
	}
	replacement := ownedAllocationTreeFromExpr(
		stmt.Value, typeName, funcs, types, module, imports, state)
	for _, old := range previous {
		for _, next := range replacement {
			if ownershipAccessPathsAlias(state.canonicalResourcePath(old),
				state.canonicalResourcePath(next)) {
				return ownershipDiagnosticf(stmt.At,
					"aggregate overwrite replacement aliases previous allocation")
			}
		}
	}
	if err := effects.require(stmt.At, "mem"); err != nil {
		return err
	}
	for _, source := range previous {
		owner := state.canonicalResourcePath(source)
		state.markBorrowedSliceViewsConsumedByOwner(owner, stmt.At)
		// A consumed marker on the destination field would be propagated to
		// its new alias during binding. Retire the previous owner instead.
		state.markConsumed(owner, stmt.At)
	}
	clearConsumedAllocationDestinationV1(state, root.Name)
	return nil
}

// Clear destination markers before its aliases are rebound. Keep consumed
// facts on the original owners; resolving aliases here would erase them.
func clearConsumedAllocationDestinationV1(state *regionState, target string) {
	for path := range state.consumedVars {
		if path == target || ownershipPathPrefix(target, path) {
			delete(state.consumedVars, path)
		}
	}
	for path := range state.maybeConsumedVars {
		if path == target || ownershipPathPrefix(target, path) {
			delete(state.maybeConsumedVars, path)
		}
	}
}
