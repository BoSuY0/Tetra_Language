package semantics

import "tetra_language/compiler/internal/frontend"

func checkAggregateAllocationDropV1(
	stmt *frontend.DropStmt, typeName string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
	state *regionState, effects *effectContext, analysis *functionAnalysisState,
) (bool, error) {
	_, supported, err := aggregateAllocationReleaseV1(typeName, types)
	if err != nil || !supported {
		return false, err
	}
	root, named := stmt.Value.(*frontend.IdentExpr)
	if !named {
		return true, ownershipDiagnosticf(stmt.At, "aggregate drop requires an owned local value")
	}
	leaves := allocationLeafPaths(typeName, types, "", map[string]bool{})
	for _, leaf := range leaves {
		if err := state.checkNotConsumed(joinResourcePath(root.Name, leaf), stmt.At); err != nil {
			return true, err
		}
	}
	if !actorResultAllocationReturnProvenV1(
		stmt.Value, typeName, funcs, types, module, imports, state,
	) {
		return true, ownershipDiagnosticf(stmt.At, "aggregate drop requires owned allocation authority")
	}
	if err := state.checkNotConsumed(root.Name, stmt.At); err != nil {
		return true, err
	}
	if err := state.checkNoConsumedDescendants(root.Name, stmt.At); err != nil {
		return true, err
	}
	if err := effects.require(stmt.At, "mem"); err != nil {
		return true, err
	}
	stmt.OwnerPath = root.Name
	for _, leaf := range leaves {
		state.markBorrowedSliceViewsConsumedByOwner(joinResourcePath(root.Name, leaf), stmt.At)
	}
	markConsumedResourceValue(root.Name, typeName, types, state, stmt.At)
	markReleaseLifecycleAggregateTransfer(analysis)
	return true, state.checkPendingDeferCaptures(stmt.At)
}
