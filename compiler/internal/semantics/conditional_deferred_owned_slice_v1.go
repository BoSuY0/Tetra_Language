package semantics

import "tetra_language/compiler/internal/frontend"

// ConditionalDeferredOwnedSliceV1 describes the first closed deferred branch
// form. It does not supply ownership or a release plan by itself.
type ConditionalDeferredOwnedSliceV1 struct {
	Branch *frontend.IfStmt
	Then   *frontend.DropStmt
	Else   *frontend.DropStmt
	Owner  string
}

func ConditionalDeferredOwnedSliceBodyV1(
	body []frontend.Stmt,
) (ConditionalDeferredOwnedSliceV1, bool) {
	var zero ConditionalDeferredOwnedSliceV1
	if len(body) != 1 {
		return zero, false
	}
	branch, ok := body[0].(*frontend.IfStmt)
	if !ok || branch == nil || len(branch.Then) != 1 || len(branch.Else) != 1 {
		return zero, false
	}
	switch condition := branch.Cond.(type) {
	case *frontend.IdentExpr:
		if condition == nil || condition.Name == "" {
			return zero, false
		}
	case *frontend.BoolLitExpr:
		if condition == nil {
			return zero, false
		}
	default:
		return zero, false
	}
	thenDrop, thenOK := branch.Then[0].(*frontend.DropStmt)
	elseDrop, elseOK := branch.Else[0].(*frontend.DropStmt)
	if !thenOK || !elseOK || thenDrop == nil || elseDrop == nil {
		return zero, false
	}
	thenOwner, thenOK := thenDrop.Value.(*frontend.IdentExpr)
	elseOwner, elseOK := elseDrop.Value.(*frontend.IdentExpr)
	if !thenOK || !elseOK || thenOwner == nil || elseOwner == nil ||
		thenOwner.Name == "" || thenOwner.Name != elseOwner.Name ||
		thenDrop.OwnerPath != "" && thenDrop.OwnerPath != thenOwner.Name ||
		elseDrop.OwnerPath != "" && elseDrop.OwnerPath != thenOwner.Name {
		return zero, false
	}
	return ConditionalDeferredOwnedSliceV1{
		Branch: branch, Then: thenDrop, Else: elseDrop, Owner: thenOwner.Name,
	}, true
}

func CheckedConditionalDeferredOwnedSliceV1(
	fn CheckedFunc,
	stmt *frontend.DeferStmt,
) (ConditionalDeferredOwnedSliceV1, bool) {
	var zero ConditionalDeferredOwnedSliceV1
	if stmt == nil || !fn.CanonicalAggregateReleaseV1 || fn.Async {
		return zero, false
	}
	shape, ok := ConditionalDeferredOwnedSliceBodyV1(stmt.Body)
	owner, known := fn.Locals[shape.Owner]
	if !ok || !known || !ownedAllocationSliceType(owner.TypeName) {
		return zero, false
	}
	if condition, named := shape.Branch.Cond.(*frontend.IdentExpr); named {
		local, known := fn.Locals[condition.Name]
		if !known || local.TypeName != "bool" {
			return zero, false
		}
	}
	return shape, true
}

func conditionalDeferredOwnedSliceFinalizerV1(
	body []frontend.Stmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) (deferredResourceFinalizer, bool) {
	shape, ok := ConditionalDeferredOwnedSliceBodyV1(body)
	if !ok || !stateCanonicalReleaseV1(state) ||
		!state.ownedAllocationSlices[shape.Owner] ||
		!deferredDropHasOwnedAuthorityV1(shape.Then, funcs, module, imports, state) ||
		!deferredDropHasOwnedAuthorityV1(shape.Else, funcs, module, imports, state) {
		return deferredResourceFinalizer{}, false
	}
	// Both alternatives reserve one existing owner. Registering each arm
	// separately would turn alternatives into a duplicate reservation.
	return deferredResourceFinalizer{ownerPath: shape.Owner, pos: shape.Then.At}, true
}

func (s *releaseDataflowBoundaryV1) deferredOwnedSliceBodyV1(
	body []frontend.Stmt,
) bool {
	if s == nil || !s.canonicalAggregates || len(body) == 0 {
		return false
	}
	if shape, ok := ConditionalDeferredOwnedSliceBodyV1(body); ok {
		if !ownedAllocationSliceType(s.localTypes[shape.Owner]) {
			return false
		}
		if condition, named := shape.Branch.Cond.(*frontend.IdentExpr); named {
			return s.localTypes[condition.Name] == "bool"
		}
		return true
	}
	// Direct bodies join this new dataflow stage only when they compose with
	// a closed conditional body. Direct-only functions keep their prior lane.
	if !s.closedConditionalDeferV1 {
		return false
	}
	for _, stmt := range body {
		drop, ok := stmt.(*frontend.DropStmt)
		if !ok || drop == nil {
			return false
		}
		owner, named := drop.Value.(*frontend.IdentExpr)
		if !named || owner == nil || !ownedAllocationSliceType(s.localTypes[owner.Name]) ||
			drop.OwnerPath != "" && drop.OwnerPath != owner.Name {
			return false
		}
	}
	return true
}

func conditionalDeferredOwnedSliceSyntaxV1(body []frontend.Stmt) bool {
	for _, stmt := range body {
		switch value := stmt.(type) {
		case *frontend.DeferStmt:
			if _, closed := ConditionalDeferredOwnedSliceBodyV1(value.Body); closed {
				return true
			}
		case *frontend.IfStmt:
			if conditionalDeferredOwnedSliceSyntaxV1(value.Then) ||
				conditionalDeferredOwnedSliceSyntaxV1(value.Else) {
				return true
			}
		case *frontend.IfLetStmt:
			if conditionalDeferredOwnedSliceSyntaxV1(value.Then) ||
				conditionalDeferredOwnedSliceSyntaxV1(value.Else) {
				return true
			}
		case *frontend.WhileStmt:
			if conditionalDeferredOwnedSliceSyntaxV1(value.Body) {
				return true
			}
		case *frontend.ForRangeStmt:
			if conditionalDeferredOwnedSliceSyntaxV1(value.Body) {
				return true
			}
		case *frontend.MatchStmt:
			for _, arm := range value.Cases {
				if conditionalDeferredOwnedSliceSyntaxV1(arm.Body) {
					return true
				}
			}
		case *frontend.IslandStmt:
			if conditionalDeferredOwnedSliceSyntaxV1(value.Body) {
				return true
			}
		case *frontend.UnsafeStmt:
			if conditionalDeferredOwnedSliceSyntaxV1(value.Body) {
				return true
			}
		}
	}
	return false
}
