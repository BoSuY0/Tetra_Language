package semantics

import (
	"tetra_language/compiler/internal/frontend"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
)

// LiteralIslandLoopCandidateV2 is an exact source extension, not release
// authority. The PLIR predecessor and physical proofs must also match.
type LiteralIslandLoopCandidateV2 struct {
	Limit        int32
	Replacements []*frontend.AssignStmt
}

func checkedLiteralIslandLoopCandidateV2(
	fn CheckedFunc, types map[string]*TypeInfo, allowUnresolved bool,
) (LoopCurrentOwnerCandidateV1, bool) {
	bad := func() (LoopCurrentOwnerCandidateV1, bool) { return LoopCurrentOwnerCandidateV1{}, false }
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil ||
		fn.Async || fn.ThrowsType != "" || fn.ReturnType != "i32" || len(fn.Decl.Params) != 0 ||
		fn.Decl.ExportName != "" || len(fn.Decl.Body) != 1 {
		return bad()
	}
	unsafe, ok := fn.Decl.Body[0].(*frontend.UnsafeStmt)
	if !ok || len(unsafe.Body) != 4 {
		return bad()
	}
	initial, ok := unsafe.Body[0].(*frontend.LetStmt)
	if !ok || !initial.Mutable || initial.Name == "" {
		return bad()
	}
	index, ok := unsafe.Body[1].(*frontend.LetStmt)
	if !ok || !index.Mutable || index.Name == "" || index.Name == initial.Name ||
		!loopCurrentLiteralV1(index.Value, 0) {
		return bad()
	}
	loop, ok := unsafe.Body[2].(*frontend.WhileStmt)
	if !ok || len(loop.Body) != 2 && len(loop.Body) != 3 {
		return bad()
	}
	exit, ok := unsafe.Body[3].(*frontend.ReturnStmt)
	if !ok || !loopCurrentLiteralV1(exit.Value, 0) {
		return bad()
	}
	rootType, err := resolveTypeName(&initial.Type, fn.Module, fn.Imports)
	if err != nil {
		return bad()
	}
	indexType, err := resolveTypeName(&index.Type, fn.Module, fn.Imports)
	if err != nil || indexType != "i32" {
		return bad()
	}
	condition, ok := loop.Cond.(*frontend.BinaryExpr)
	if !ok || condition.Op != frontend.TokenLess || !loopCurrentIdentV1(condition.Left, index.Name) {
		return bad()
	}
	bound, ok := condition.Right.(*frontend.NumberExpr)
	if !ok {
		return bad()
	}
	limit, valid := bound.Int32Value()
	if !valid || limit <= 0 {
		return bad()
	}
	boundary := releaseDataflowBoundaryV1{types: types}
	if rootType != "island" && !boundary.nestedIslandNoneTypeV2(rootType) {
		return bad()
	}
	if rootType != "island" {
		outer := types[rootType]
		if outer == nil || outer.Kind != TypeOptional || outer.SlotCount != 3 {
			return bad()
		}
		inner := types[outer.ElemType]
		if inner == nil || inner.Kind != TypeEnum || inner.SlotCount != 2 || len(inner.EnumCases) != 2 {
			return bad()
		}
		held, heldOK := inner.CaseMap["held"]
		empty, emptyOK := inner.CaseMap["empty"]
		if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal || len(held.PayloadTypes) != 1 ||
			held.PayloadTypes[0] != "island" || len(empty.PayloadTypes) != 0 {
			return bad()
		}
	}
	if !literalIslandLoopConstructorV2(
		boundary, rootType, initial.Value, fn.Module, fn.Imports, allowUnresolved) {
		return bad()
	}
	replacements := make([]*frontend.AssignStmt, len(loop.Body)-1)
	for i := range replacements {
		assignment, ok := loop.Body[i].(*frontend.AssignStmt)
		if !ok || assignment.Op != 0 || assignment.CompoundValue != nil ||
			!loopCurrentIdentV1(assignment.Target, initial.Name) ||
			!literalIslandLoopConstructorV2(
				boundary, rootType, assignment.Value, fn.Module, fn.Imports, allowUnresolved) {
			return bad()
		}
		replacements[i] = assignment
	}
	increment, ok := loop.Body[len(loop.Body)-1].(*frontend.AssignStmt)
	if !ok || increment.
		Op != 0 || increment.CompoundValue != nil || !loopCurrentIdentV1(increment.Target, index.Name) {
		return bad()
	}
	next, ok := increment.Value.(*frontend.BinaryExpr)
	if !ok || next.Op != frontend.TokenPlus || !loopCurrentIdentV1(next.Left, index.Name) ||
		!loopCurrentLiteralV1(next.Right, 1) {
		return bad()
	}
	leaf, enum, held := initial.Name, "", int32(0)
	if rootType != "island" {
		outer := types[rootType]
		inner := types[outer.ElemType]
		leaves := resourceLeafPaths(rootType, types, "")
		if inner == nil || len(leaves) != 1 || leaves[0] == "" {
			return bad()
		}
		leaf, enum,
			held = joinResourcePath(initial.Name, leaves[0]), outer.ElemType, inner.CaseMap["held"].Ordinal
	}
	return LoopCurrentOwnerCandidateV1{
		RootName: initial.Name, RootType: rootType, EnumType: enum, HeldOrdinal: held,
		ResourceLeaf: leaf, IndexName: index.Name, Initial: initial, IndexInitial: index,
		While: loop, Replacement: replacements[0], Increment: increment, Exit: exit,
		LiteralV2: &LiteralIslandLoopCandidateV2{Limit: limit, Replacements: replacements},
	}, true
}

func literalIslandLoopConstructorV2(
	boundary releaseDataflowBoundaryV1, rootType string, expr frontend.Expr,
	module string, imports map[string]string, allowUnresolved bool,
) bool {
	if rootType == "island" {
		return IslandLiteralBirthV2(expr)
	}
	return loopCurrentHeldConstructorV1(boundary, rootType, expr, module, imports, allowUnresolved)
}

// Keep the legacy constructor predicate unchanged for its existing candidate.
func checkedLoopCurrentConstructorsV1(
	candidate LoopCurrentOwnerCandidateV1, types map[string]*TypeInfo) bool {
	boundary := releaseDataflowBoundaryV1{types: types}
	if candidate.LiteralV2 == nil {
		return boundary.nestedIslandDirectHeldRHSV2(candidate.RootType, candidate.Initial.Value) &&
			boundary.nestedIslandDirectHeldRHSV2(candidate.RootType, candidate.Replacement.Value)
	}
	if !literalIslandLoopConstructorV2(
		boundary, candidate.RootType, candidate.Initial.Value, "", nil, false) {
		return false
	}
	for _, replacement := range candidate.LiteralV2.Replacements {
		if replacement == nil || !literalIslandLoopConstructorV2(
			boundary, candidate.RootType, replacement.Value, "", nil, false) {
			return false
		}
	}
	return true
}

func checkedIslandLoopOptionsV2(
	candidate *LoopCurrentOwnerCandidateV1, loop *frontend.WhileStmt,
	entry semanticsflow.FlowState, join semanticsflow.JoinOptions,
	locals map[string]LocalInfo, types map[string]*TypeInfo, state *regionState,
) semanticsflow.LoopOptions {
	if candidate != nil {
		return semanticsflow.LoopOptions{MaxIterations: 32, JoinOptions: join}
	}
	return islandReplacementLoopOptionsV2(loop, entry, join, locals, types, state)
}
