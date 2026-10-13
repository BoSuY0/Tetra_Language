package semantics

import "tetra_language/compiler/internal/frontend"

func (s *releaseDataflowBoundaryV1) islandTryReplacementRHSV2(stmt *frontend.AssignStmt) bool {
	if s == nil || !s.explicitDeferredReleaseV2 || !s.canonicalAggregates || stmt == nil ||
		stmt.Op != 0 || stmt.CompoundValue != nil {
		return false
	}
	owner, named := stmt.Target.(*frontend.IdentExpr)
	tried, throwing := stmt.Value.(*frontend.TryExpr)
	if !named || !throwing || !s.locals[owner.Name] || s.inout[owner.Name] ||
		s.localTypes[owner.Name] != "island" || !s.directThrowingAggregateTryV1(tried) {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	if !direct {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	return err == nil && s.funcs[name].ReturnType == "island"
}
