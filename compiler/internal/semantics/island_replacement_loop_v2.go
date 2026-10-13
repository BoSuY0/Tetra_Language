package semantics

import (
	"tetra_language/compiler/internal/frontend"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
)

// This is an analysis-only alpha-renaming of a proven fresh loop backedge.
// It preserves an unknown header identity and grants no release authority.
// PLIR still needs a predecessor-indexed current-owner proof before lowering.
func islandReplacementLoopOptionsV2(
	loop *frontend.WhileStmt, entry semanticsflow.FlowState,
	join semanticsflow.JoinOptions, locals map[string]LocalInfo,
	types map[string]*TypeInfo, state *regionState,
) semanticsflow.LoopOptions {
	options := semanticsflow.LoopOptions{MaxIterations: 32, JoinOptions: join}
	if state == nil || !state.canonicalAggregateReleaseV1 || !state.explicitMemoryRuntimeV2 ||
		loop == nil || len(loop.Body) != 2 ||
		len(entry.ResourceIdentities) != 1 || len(entry.ResourceAvailability) != 0 ||
		len(entry.ResourceFinalization) != 0 || len(entry.BorrowedPointerOwners) != 0 ||
		len(entry.OwnedRegionSliceOwners) != 0 {
		return options
	}
	assignment, assigned := loop.Body[0].(*frontend.AssignStmt)
	increment, incremented := loop.Body[1].(*frontend.AssignStmt)
	condition, compared := loop.Cond.(*frontend.BinaryExpr)
	if !assigned || !incremented || !compared || condition.Op != frontend.TokenLess ||
		assignment.Op != 0 || assignment.CompoundValue != nil ||
		increment.Op != 0 || increment.CompoundValue != nil {
		return options
	}
	root, named := assignment.Target.(*frontend.IdentExpr)
	index, indexed := increment.Target.(*frontend.IdentExpr)
	limit, bounded := condition.Right.(*frontend.NumberExpr)
	next, advanced := increment.Value.(*frontend.BinaryExpr)
	if !named || !indexed || !bounded || !advanced || root.Name == index.Name ||
		!loopCurrentIdentV1(condition.Left, index.Name) || next.Op != frontend.TokenPlus ||
		!loopCurrentIdentV1(next.Left, index.Name) || !loopCurrentLiteralV1(next.Right, 1) {
		return options
	}
	count, valid := limit.Int32Value()
	local, found := locals[root.Name]
	if !valid || count <= 0 || !found || !local.Mutable || local.ActorField ||
		!islandReplacementLoopLiteralV2(local.TypeName, assignment.Value, types) {
		return options
	}
	leaves := resourceLeafPaths(local.TypeName, types, "")
	if len(leaves) != 1 {
		return options
	}
	path := joinResourcePath(root.Name, leaves[0])
	initial, found := entry.ResourceIdentities[path]
	if !found || initial.Unknown || initial.HasParam || initial.ID == 0 {
		return options
	}
	backedgeID, currentID := state.allocateResourceID(), state.allocateResourceID()
	options.NormalizeBackedge = func(body semanticsflow.FlowState) (semanticsflow.FlowState, error) {
		if !body.Reachable {
			return body, nil
		}
		fresh, found := body.ResourceIdentities[path]
		if !found || len(body.ResourceIdentities) != 1 || fresh.Unknown || fresh.HasParam ||
			fresh.ID == initial.ID || fresh.ID == currentID ||
			len(body.ResourceAvailability) != 0 || len(body.ResourceFinalization) != 0 ||
			len(body.BorrowedPointerOwners) != 0 || len(body.OwnedRegionSliceOwners) != 0 {
			return semanticsflow.FlowState{}, ownershipDiagnosticf(loop.At,
				"Island replacement backedge lacks one fresh unaliased owner")
		}
		out := body.Clone()
		fresh.ID = backedgeID
		out.ResourceIdentities[path] = fresh
		return out, nil
	}
	options.JoinOptions.AllocateResourceID = func(merge semanticsflow.ResourceMerge) int {
		if merge.LeftID == initial.ID && merge.RightID == backedgeID &&
			!merge.Left.Unknown && !merge.Right.Unknown {
			return currentID
		}
		return state.allocateResourceID()
	}
	return options
}

func islandReplacementLoopLiteralV2(
	name string, expr frontend.Expr, types map[string]*TypeInfo,
) bool {
	if name == "island" || IslandOptionalOwnerTypeV2(name, types) {
		return IslandLiteralBirthV2(expr)
	}
	outer := types[name]
	if outer == nil || outer.Kind != TypeOptional || outer.SlotCount != 3 {
		return false
	}
	inner := types[outer.ElemType]
	if inner == nil || inner.Kind != TypeEnum || inner.SlotCount != 2 || len(inner.EnumCases) != 2 {
		return false
	}
	held, heldOK := inner.CaseMap["held"]
	empty, emptyOK := inner.CaseMap["empty"]
	call, called := expr.(*frontend.CallExpr)
	return heldOK && emptyOK && held.Ordinal != empty.Ordinal &&
		len(held.PayloadTypes) == 1 && held.PayloadTypes[0] == "island" && len(empty.PayloadTypes) == 0 &&
		called && call.Name == outer.ElemType+".held" && len(call.Args) == 1 &&
		IslandLiteralBirthV2(call.Args[0])
}
