package plir

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

// optionalRootPayloadBirthV17 reports a present-born optional root: its
// declaration is a direct, non-throwing, owned call that returns exactly the
// payload type. walkOptionalPayloadRootLetV4 then births the guarded slot from
// that call, so an arm replacement drops the entry generation under the
// presence flag like any later generation.
func (b *builder) optionalRootPayloadBirthV17(root *frontend.LetStmt) bool {
	if b == nil || root == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	call, direct := root.Value.(*frontend.CallExpr)
	info := b.types[b.typeNameForValuePath(root.Name)]
	if !direct || info == nil {
		return false
	}
	payload := b.types[info.ElemType]
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	return found && payload != nil && sig.ReturnType == info.ElemType &&
		sig.ReturnOwnership != "borrow" && sig.ThrowsType == ""
}

// walkOptionalRootRebornV17 births a fresh absent slot for `root = none` when
// the root has no live binding, because its whole value moved out earlier on
// every path. No old release is due, so the empty-slot marker carries only
// the produce use, like the absent declaration. A root that is live on some
// path still has its binding, so this never skips an old payload release.
func (b *builder) walkOptionalRootRebornV17(stmt *frontend.AssignStmt, name string) bool {
	if _, none := stmt.Value.(*frontend.NoneLitExpr); !none {
		return false
	}
	descriptor, supported := b.optionalRootSlotDescriptorV2(name)
	if !supported || len(b.releaseBirthByOwner[name]) == 0 {
		return false
	}
	index := b.recordLocalAssignmentPath(name, "none", stmt.At)
	b.ops[index].Note = optionalRootEmptySlotV2
	b.produceOptionalRootSlotV2(index, name, descriptor)
	return true
}

// OptionalRootRebornV17 reports an empty-slot marker on an assignment: a
// reborn root with no old release.
func OptionalRootRebornV17(op Operation) bool {
	return op.Kind == OpAssign && op.Note == optionalRootEmptySlotV2
}

// optionalRootSlicePayloadV17 reports a three-slot optional of one plain
// owned slice, the payload optionalRootSlotDescriptorV2 guards directly.
func (b *builder) optionalRootSlicePayloadV17(name string) bool {
	info := b.types[b.typeNameForValuePath(name)]
	return info != nil && info.Kind == semantics.TypeOptional && info.SlotCount == 3 &&
		plirOwnedAllocationSliceType(info.ElemType) && b.fn.Decl != nil &&
		!optionalRootWholeMoveV17(b.fn.Decl.Body, name) &&
		b.optionalRootSliceCallBirthsV17(b.fn.Decl.Body, name)
}

// optionalRootSliceCallBirthsV17 reports that every declaration and plain
// assignment of a slice root is none, a direct call of a user function, or a
// builtin slice make (optionalRootBuiltinMakeV18), whose inline birth lowering
// proves against the staged slot copy. Any other builtin keeps the root on
// its sum generations and their diagnostics.
func (b *builder) optionalRootSliceCallBirthsV17(body []frontend.Stmt, name string) bool {
	birth := func(value frontend.Expr) bool {
		if _, none := value.(*frontend.NoneLitExpr); none {
			return true
		}
		call, direct := value.(*frontend.CallExpr)
		if direct && optionalRootBuiltinMakeV18(call.Name) {
			return true
		}
		if !direct || strings.HasPrefix(call.Name, "core.") ||
			ownedAllocationReleaseBuiltin(call.Name) {
			return false
		}
		if _, builtin := semantics.ResolveBuiltinAlias(call.Name); builtin {
			return false
		}
		_, found := b.funcSigForReleaseCall(call, call.Name)
		return found
	}
	for _, stmt := range body {
		admitted := true
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			admitted = s.Name != name || birth(s.Value)
		case *frontend.AssignStmt:
			if id, ok := s.Target.(*frontend.IdentExpr); ok && id.Name == name {
				admitted = birth(s.Value)
			}
		case *frontend.IfStmt:
			admitted = b.optionalRootSliceCallBirthsV17(s.Then, name) &&
				b.optionalRootSliceCallBirthsV17(s.Else, name)
		case *frontend.IfLetStmt:
			admitted = b.optionalRootSliceCallBirthsV17(s.Then, name) &&
				b.optionalRootSliceCallBirthsV17(s.Else, name)
		case *frontend.MatchStmt:
			for _, arm := range s.Cases {
				admitted = admitted && b.optionalRootSliceCallBirthsV17(arm.Body, name)
			}
		case *frontend.WhileStmt:
			admitted = b.optionalRootSliceCallBirthsV17(s.Body, name)
		case *frontend.ForRangeStmt:
			admitted = b.optionalRootSliceCallBirthsV17(s.Body, name)
		case *frontend.UnsafeStmt:
			admitted = b.optionalRootSliceCallBirthsV17(s.Body, name)
		}
		if !admitted {
			return false
		}
	}
	return true
}

// optionalRootWholeMoveV17 reports a statement that reads the whole root as
// a value: a let, assignment or return of the bare name, or the bare name as
// a direct call argument, explicit drop included. A slice root with such a
// move, or whose if let payload is moved whole, keeps its sum generations.
// Other reads through if let stay in the lane.
func optionalRootWholeMoveV17(body []frontend.Stmt, name string) bool {
	return optionalRootMovesV17(body, name, nil)
}

// optionalRootMovesV17 is optionalRootWholeMoveV17 with an optional filter:
// a direct call argument for which borrowed reports true is a read, not a move.
func optionalRootMovesV17(
	body []frontend.Stmt, name string, borrowed func(*frontend.CallExpr, int) bool,
) bool {
	bare := func(expr frontend.Expr) bool {
		if id, ok := expr.(*frontend.IdentExpr); ok {
			return id.Name == name
		}
		if call, ok := expr.(*frontend.CallExpr); ok {
			for index, arg := range call.Args {
				if id, ok := arg.(*frontend.IdentExpr); ok && id.Name == name &&
					(borrowed == nil || !borrowed(call, index)) {
					return true
				}
			}
		}
		return false
	}
	for _, stmt := range body {
		moved := false
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			moved = bare(s.Value)
		case *frontend.AssignStmt:
			moved = bare(s.Value)
		case *frontend.ReturnStmt:
			moved = s.Value != nil && bare(s.Value)
		case *frontend.ExprStmt:
			moved = bare(s.Expr)
		case *frontend.DropStmt:
			moved = bare(s.Value)
		case *frontend.IfStmt:
			moved = optionalRootMovesV17(s.Then, name, borrowed) ||
				optionalRootMovesV17(s.Else, name, borrowed)
		case *frontend.IfLetStmt:
			alias := false
			if id, ok := s.Value.(*frontend.IdentExpr); ok && id.Name == name && s.Name != "" {
				alias = optionalRootMovesV17(s.Then, s.Name, borrowed)
			}
			moved = alias || optionalRootMovesV17(s.Then, name, borrowed) ||
				optionalRootMovesV17(s.Else, name, borrowed)
		case *frontend.MatchStmt:
			for _, arm := range s.Cases {
				moved = moved || optionalRootMovesV17(arm.Body, name, borrowed)
			}
		case *frontend.WhileStmt:
			moved = optionalRootMovesV17(s.Body, name, borrowed)
		case *frontend.ForRangeStmt:
			moved = optionalRootMovesV17(s.Body, name, borrowed)
		case *frontend.UnsafeStmt:
			moved = optionalRootMovesV17(s.Body, name, borrowed)
		}
		if moved {
			return true
		}
	}
	return false
}

// walkOptionalSumRootNoneV17 resets an optional root whose payload is a heap
// enum on the sum-generation lane. The live claim covers the whole payload
// (`o.value`), below the optional's own leaves, so the generic sum overwrite
// found no leaf binding and dropped nothing while the store still cleared the
// presence flag: the payload leaked and the v2 runtime failed. With no whole
// move of the root, the reset drops the incoming generation under its
// descriptor and rebinds the root to the zero-owner none. A root moved whole
// keeps a stable refusal: that move records no transfer, so no proof shows
// which generation the reset still holds.
func (b *builder) walkOptionalSumRootNoneV17(stmt *frontend.AssignStmt, name string) bool {
	if _, none := stmt.Value.(*frontend.NoneLitExpr); !none || b == nil || b.fn.Decl == nil ||
		!b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.releaseLifecycleQuarantinedV1() || name == "" || b.isGlobalName(name) {
		return false
	}
	info := b.types[b.typeNameForValuePath(name)]
	if info == nil || info.Kind != semantics.TypeOptional {
		return false
	}
	payload := b.types[info.ElemType]
	if payload == nil || payload.Kind != semantics.TypeEnum {
		return false
	}
	value := name + ".value"
	old, live := b.releaseBindingForValue(value)
	if !live || old.TypeName != info.ElemType || !releaseOperationValueMatches(old.ValueID, value) {
		return false
	}
	if b.optionalSumRootAliasedV17(name) {
		b.setReleaseError(
			"plir: optional enum root reset to none after a whole move needs a generation proof",
		)
		return true
	}
	b.clearRawPointerMetadata(name)
	temporary := fmt.Sprintf("%s$overwrite%d", name, b.opSeq)
	b.walkExpr(stmt.Value, temporary)
	if b.releaseErr != nil {
		return true
	}
	drop, found := b.terminalReleaseUseForValue(value, ReleaseUseDrop, old.DescriptorID)
	if !found {
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{drop},
	})
	b.recordGuardedSumZeroOwnerRebindV14(stmt, name, temporary)
	b.rememberLocalProofMetadata(name, stmt.Value)
	b.rememberAliasMetadata(name, stmt.Value)
	b.invalidateActiveProofForLocal(name)
	return true
}

// optionalSumRootAliasedV17 reports a whole move of the root or of its if let
// payload, other than as a borrow argument, or an operation built so far that
// reads the whole root into another value without a release use.
func (b *builder) optionalSumRootAliasedV17(name string) bool {
	borrowed := func(call *frontend.CallExpr, index int) bool {
		sig, found := b.funcSigForReleaseCall(call, call.Name)
		return found && index < len(sig.ParamOwnership) && sig.ParamOwnership[index] == "borrow"
	}
	if optionalRootMovesV17(b.fn.Decl.Body, name, borrowed) {
		return true
	}
	root := valueID(ValueLocal, name)
	for _, op := range b.ops {
		if op.Kind == OpGuard || len(op.ReleaseUses) != 0 ||
			releaseOperationValuesContain(name, op.Outputs) ||
			releaseOperationValuesContain(root, op.Outputs) {
			continue
		}
		for _, input := range op.Inputs {
			if input == name || input == root {
				return true
			}
		}
	}
	return false
}

// optionalRootBuiltinMakeV18 reports a builtin slice allocation, under its
// core name or an alias, that lowering births inline: core.make_u8, make_u16,
// make_i32 and make_bool. A slice root born straight from one of these enters
// the guarded slot lane; lowering proves the inline birth against the staged
// slot copy (optionalRootBuiltinBirthV18 in lower).
func optionalRootBuiltinMakeV18(name string) bool {
	if resolved, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		return true
	}
	return false
}
