package semantics

import "tetra_language/compiler/internal/frontend"

// Unsafe does not add control flow. Preserve the checked statement order and
// still apply every expression, ownership and release admission rule inside it.
func canonicalAggregateStraightLineBodyV1(stmts []frontend.Stmt) []frontend.Stmt {
	var body []frontend.Stmt
	for _, stmt := range stmts {
		if block, ok := stmt.(*frontend.UnsafeStmt); ok {
			body = append(body, canonicalAggregateStraightLineBodyV1(block.Body)...)
		} else {
			body = append(body, stmt)
		}
	}
	return body
}

func (a *canonicalAggregateAdmissionV1) localIslandConstructorV1(stmt *frontend.LetStmt) bool {
	call, direct := stmt.Value.(*frontend.CallExpr)
	if !direct || len(call.Args) != 1 || !a.expr(call.Args[0]) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, a.checked.FuncSigs,
		a.fn.Module, a.fn.Imports, call.At)
	if err != nil || name != "core.island_new" || a.checked.FuncSigs[name].ReturnType != "island" {
		return false
	}
	if a.islandLocals == nil {
		a.islandLocals = map[string]bool{}
	}
	a.islandLocals[stmt.Name] = true
	return true
}

func (a *canonicalAggregateAdmissionV1) localRegionSliceConstructorV1(
	call *frontend.CallExpr, typeName string,
) bool {
	if len(call.Args) != 2 || !ownedAllocationSliceType(typeName) {
		return false
	}
	owner, named := call.Args[0].(*frontend.IdentExpr)
	if !named || !a.islandLocals[owner.Name] || !a.expr(call.Args[1]) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, a.checked.FuncSigs,
		a.fn.Module, a.fn.Imports, call.At)
	return err == nil && name == "core.island_make_"+typeName[2:] &&
		a.checked.FuncSigs[name].ReturnType == typeName
}

func (a *canonicalAggregateAdmissionV1) regionIndexAssignmentV1(stmt *frontend.AssignStmt) bool {
	index, indexed := stmt.Target.(*frontend.IndexExpr)
	if !indexed {
		return false
	}
	base, named := index.Base.(*frontend.IdentExpr)
	return named && a.regionViews[base.Name] && a.expr(index.Index) && a.expr(stmt.Value)
}
