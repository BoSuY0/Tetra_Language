package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
)

// LoopCurrentOwnerCandidateV1 is a checked, narrow source shape. The AST
// pointers preserve the exact definitions used by the PLIR builder; source
// names alone do not grant release authority.
type LoopCurrentOwnerCandidateV1 struct {
	LiteralV2    *LiteralIslandLoopCandidateV2
	RootName     string
	RootType     string
	EnumType     string
	HeldOrdinal  int32
	ResourceLeaf string
	IndexName    string
	LimitName    string
	Initial      *frontend.LetStmt
	IndexInitial *frontend.LetStmt
	While        *frontend.WhileStmt
	Replacement  *frontend.AssignStmt
	Increment    *frontend.AssignStmt
	Exit         *frontend.ReturnStmt
}

// CheckedLoopCurrentOwnerCandidateV1 recognizes only a direct held Island
// replacement in one while body. It does not admit the source for release
// lowering. That decision also needs a source-bound phi, plan replay, and
// independent physical validation.
func CheckedLoopCurrentOwnerCandidateV1(
	fn CheckedFunc, types map[string]*TypeInfo,
) (LoopCurrentOwnerCandidateV1, bool) {
	if candidate, exact := checkedLiteralIslandLoopCandidateV2(fn, types, false); exact {
		return candidate, true
	}
	if !fn.CanonicalAggregateReleaseV1 {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	return checkedLoopCurrentOwnerShapeV1(fn, types, false)
}

// This precheck runs before calls in the body have their resolved enum type.
// It only selects the narrow fixed-point analysis. The resolved constructor
// proof is repeated after the ordinary body checker and before a merge.
func precheckedLoopCurrentOwnerCandidateV1(
	fn CheckedFunc, types map[string]*TypeInfo,
) (LoopCurrentOwnerCandidateV1, bool) {
	if candidate, exact := checkedLiteralIslandLoopCandidateV2(fn, types, true); exact {
		return candidate, true
	}
	if !fn.CanonicalAggregateReleaseV1 {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	return checkedLoopCurrentOwnerShapeV1(fn, types, true)
}

// CheckedLoopCurrentOwnerRefusalShapeV1 is only an early quarantine signal.
// The checked source can still have this exact shape when canonical release
// lowering was disabled. The signal never grants a phi binding or admission.
func CheckedLoopCurrentOwnerRefusalShapeV1(
	fn CheckedFunc, types map[string]*TypeInfo,
) bool {
	if _, exact := checkedLiteralIslandLoopCandidateV2(fn, types, false); exact {
		return true
	}
	_, found := checkedLoopCurrentOwnerShapeV1(fn, types, false)
	return found
}

func checkedLoopCurrentOwnerShapeV1(
	fn CheckedFunc, types map[string]*TypeInfo, allowUnresolved bool,
) (LoopCurrentOwnerCandidateV1, bool) {
	if fn.Decl == nil || fn.Async ||
		fn.ThrowsType != "" || fn.ReturnType != "i32" || len(fn.Decl.Params) != 1 {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	statements := fn.Decl.Body
	if len(statements) == 1 {
		unsafe, ok := statements[0].(*frontend.UnsafeStmt)
		if !ok {
			return LoopCurrentOwnerCandidateV1{}, false
		}
		statements = unsafe.Body
	}
	if len(statements) != 4 {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	initial, ok := statements[0].(*frontend.LetStmt)
	if !ok || !initial.Mutable || initial.Name == "" {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	indexInitial, ok := statements[1].(*frontend.LetStmt)
	if !ok || !indexInitial.Mutable || indexInitial.Name == "" ||
		indexInitial.Name == initial.Name {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	loop, ok := statements[2].(*frontend.WhileStmt)
	if !ok || len(loop.Body) != 2 {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	exit, ok := statements[3].(*frontend.ReturnStmt)
	if !ok || !loopCurrentIdentV1(exit.Value, indexInitial.Name) {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	rootType, err := resolveTypeName(&initial.Type, fn.Module, fn.Imports)
	if err != nil {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	indexType, err := resolveTypeName(&indexInitial.Type, fn.Module, fn.Imports)
	if err != nil || indexType != "i32" ||
		!loopCurrentLiteralV1(indexInitial.Value, 0) {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	limit := fn.Decl.Params[0]
	limitType, err := resolveTypeName(&limit.Type, fn.Module, fn.Imports)
	if err != nil || limitType != "i32" || limit.Name == "" ||
		limit.Name == initial.Name || limit.Name == indexInitial.Name ||
		limit.Ownership != "" && limit.Ownership != "borrow" {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	condition, ok := loop.Cond.(*frontend.BinaryExpr)
	if !ok || condition.Op != frontend.TokenLess ||
		!loopCurrentIdentV1(condition.Left, indexInitial.Name) ||
		!loopCurrentIdentV1(condition.Right, limit.Name) {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	replacement, ok := loop.Body[0].(*frontend.AssignStmt)
	if !ok || replacement.Op != 0 || replacement.CompoundValue != nil ||
		!loopCurrentIdentV1(replacement.Target, initial.Name) {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	increment, ok := loop.Body[1].(*frontend.AssignStmt)
	if !ok || increment.Op != 0 || increment.CompoundValue != nil ||
		!loopCurrentIdentV1(increment.Target, indexInitial.Name) {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	next, ok := increment.Value.(*frontend.BinaryExpr)
	if !ok || next.Op != frontend.TokenPlus ||
		!loopCurrentIdentV1(next.Left, indexInitial.Name) ||
		!loopCurrentLiteralV1(next.Right, 1) {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	boundary := releaseDataflowBoundaryV1{types: types}
	if !boundary.nestedIslandNoneTypeV2(rootType) ||
		!loopCurrentHeldConstructorV1(boundary, rootType, initial.Value,
			fn.Module, fn.Imports, allowUnresolved) ||
		!loopCurrentHeldConstructorV1(boundary, rootType, replacement.Value,
			fn.Module, fn.Imports, allowUnresolved) {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	outer := types[rootType]
	if outer == nil {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	inner := types[outer.ElemType]
	if inner == nil {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	held, ok := inner.CaseMap["held"]
	if !ok {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	resourceLeaves := resourceLeafPaths(rootType, types, "")
	if len(resourceLeaves) != 1 || resourceLeaves[0] == "" {
		return LoopCurrentOwnerCandidateV1{}, false
	}
	return LoopCurrentOwnerCandidateV1{
		RootName: initial.Name, RootType: rootType, EnumType: outer.ElemType,
		HeldOrdinal: held.Ordinal, ResourceLeaf: joinResourcePath(initial.Name, resourceLeaves[0]),
		IndexName: indexInitial.Name, LimitName: limit.Name,
		Initial: initial, IndexInitial: indexInitial, While: loop,
		Replacement: replacement, Increment: increment, Exit: exit,
	}, true
}

func loopCurrentHeldConstructorV1(
	boundary releaseDataflowBoundaryV1, rootType string, expr frontend.Expr,
	module string, imports map[string]string, allowUnresolved bool,
) bool {
	if boundary.nestedIslandDirectHeldRHSV2(rootType, expr) {
		return true
	}
	if !allowUnresolved {
		return false
	}
	outer := boundary.types[rootType]
	if outer == nil {
		return false
	}
	inner := boundary.types[outer.ElemType]
	if inner == nil || inner.Kind != TypeEnum || inner.SlotCount != 2 ||
		len(inner.EnumCases) != 2 {
		return false
	}
	held, heldOK := inner.CaseMap["held"]
	empty, emptyOK := inner.CaseMap["empty"]
	if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal ||
		len(held.PayloadTypes) != 1 || held.PayloadTypes[0] != "island" ||
		len(empty.PayloadTypes) != 0 {
		return false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call.ResolvedType != "" || len(call.Args) != 1 {
		return false
	}
	dot := strings.LastIndexByte(call.Name, '.')
	if dot < 1 || call.Name[dot+1:] != "held" {
		return false
	}
	constructorType, err := resolveTypeName(&frontend.TypeRef{
		Kind: frontend.TypeRefNamed, Name: call.Name[:dot],
	}, module, imports)
	if err != nil || constructorType != inner.Name {
		return false
	}
	producer, ok := call.Args[0].(*frontend.CallExpr)
	if !ok || producer.Name != "core.island_new" || len(producer.Args) != 1 {
		return false
	}
	size, ok := producer.Args[0].(*frontend.NumberExpr)
	if !ok {
		return false
	}
	value, valid := size.Int32Value()
	return valid && value > 0
}

func loopCurrentIdentV1(expr frontend.Expr, name string) bool {
	id, ok := expr.(*frontend.IdentExpr)
	return ok && id.Name == name
}

func loopCurrentLiteralV1(expr frontend.Expr, want int32) bool {
	number, ok := expr.(*frontend.NumberExpr)
	if !ok {
		return false
	}
	value, valid := number.Int32Value()
	return valid && value == want
}

// loopCurrentLeafIdentityV1 admits one scoped resource identity and no other
// live alias, view, pointer owner, or defer capture. The source predicate has
// one Island leaf, so an extra identity here is not an implicit second phi.
func loopCurrentLeafIdentityV1(
	flow semanticsflow.FlowState, leaf string,
) (semanticsflow.ResourceIdentity, bool) {
	if !flow.Reachable || leaf == "" || len(flow.ResourceIdentities) != 1 ||
		len(flow.OwnershipAliases) != 0 || len(flow.BorrowedPointerOwners) != 0 ||
		len(flow.OwnedRegionSliceOwners) != 0 || len(flow.OwnedAllocationSlices) != 0 ||
		len(flow.AwaitInvalidatedBorrows) != 0 || len(flow.AwaitInvalidatedPaths) != 0 {
		return semanticsflow.ResourceIdentity{}, false
	}
	for _, captures := range flow.PendingDeferCaptures {
		if len(captures) != 0 {
			return semanticsflow.ResourceIdentity{}, false
		}
	}
	identity, found := flow.ResourceIdentities[leaf]
	return identity, found && identity.ID > 0 && !identity.HasParam
}

// The narrow loop has no second resource whose availability or finalization
// could be hidden behind the projection. Do not delete any such record here;
// a later dedicated proof must identify an exact retired, unreferenced ID.
func loopCurrentNoRetiredResourceStateV1(
	flow semanticsflow.FlowState,
) bool {
	return len(flow.ResourceAvailability) == 0 &&
		len(flow.ResourceFinalization) == 0
}
