package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// The old alias stays live while the call produces a distinct success-only
// value. Retire the predecessor only in try_success. Rebinding its lexical
// name shares the successor's original call claim and creates no new birth.
func (b *builder) walkIslandTryReplacementV2(stmt *frontend.AssignStmt) bool {
	if b == nil || stmt == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.frameIsReleaseQuarantinedV1() || stmt.Op != 0 || stmt.CompoundValue != nil {
		return false
	}
	owner, named := stmt.Target.(*frontend.IdentExpr)
	tried, throwing := stmt.Value.(*frontend.TryExpr)
	if !named || !throwing {
		return false
	}
	local, found := b.fn.Locals[owner.Name]
	call, direct := tried.X.(*frontend.CallExpr)
	if !found || !local.Mutable || local.ActorField || b.isGlobalName(owner.Name) ||
		local.TypeName != "island" || !direct {
		return false
	}
	sig, known := b.funcSigForReleaseCall(call, call.Name)
	if !known || sig.ReturnType != "island" || sig.ThrowsType == "" || sig.Async ||
		!sig.ReleaseContractLocal || sig.ReleaseLifecycleUnsupported != "" ||
		sig.ReturnOwnership == "borrow" || sig.ReturnReleaseDescriptor == nil {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "consume" || ownership == "inout" {
			return false
		}
	}
	old, live := b.releaseBindingForValue(owner.Name)
	if !live || old.TypeName != "island" || !b.nestedIslandOverwriteOldUniqueV2(owner.Name, old) {
		return false
	}
	temporary := fmt.Sprintf("%s$overwrite%d", owner.Name, b.opSeq)
	b.walkThrowingAggregateTryV1(tried, temporary)
	if b.releaseErr != nil {
		return true
	}
	next, born := b.releaseBindingForValue(temporary)
	retained, stillLive := b.releaseBindingForValue(owner.Name)
	blockIndex, hasBlock := b.blockIndex[b.current]
	if !born || !stillLive || retained.ID != old.ID || next.ID == old.ID ||
		next.ValueID != "local:"+temporary ||
		next.TypeName != "island" || next.DescriptorID != old.DescriptorID ||
		!hasBlock || blockIndex < 0 || blockIndex >= len(b.blocks) ||
		b.blocks[blockIndex].Kind != "try_success" {
		b.setReleaseError("plir: Island try replacement lacks one exact success-only birth")
		return true
	}
	drop, exact := b.terminalReleaseUseForValue(owner.Name, ReleaseUseDrop, old.DescriptorID)
	if !exact {
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{drop},
	})
	b.bindAggregateReleaseAliasV1(owner.Name, temporary)
	if len(b.ops) != 0 && b.ops[len(b.ops)-1].Kind == OpAssign {
		b.ops[len(b.ops)-1].Note = "Island try checked successor alias"
	}
	b.rememberLocalProofMetadata(owner.Name, stmt.Value)
	b.rememberAliasMetadata(owner.Name, stmt.Value)
	b.invalidateActiveProofForLocal(owner.Name)
	return true
}

// The closed frame retains the predecessor on its exceptional edge and the
// successor at its normal return. Both terminals remain subject to the CFG
// ownership verifier and the physical result verifier.
func (b *builder) appendIslandTryReplacementCleanupV2(actions []CleanupAction) []CleanupAction {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.fn.Decl == nil || b.fn.ReturnType != "i32" || b.fn.ThrowsType == "" ||
		len(b.releaseBindings) != 2 || len(actions) != 1 {
		return actions
	}
	for _, param := range b.fn.Decl.Params {
		local, found := b.fn.Locals[param.Name]
		if !found || local.TypeName != "bool" || param.Ownership != "" {
			return actions
		}
	}
	body := b.fn.Decl.Body
	if len(body) == 1 {
		if unsafe, ok := body[0].(*frontend.UnsafeStmt); ok {
			body = unsafe.Body
		}
	}
	if len(body) != 3 {
		return actions
	}
	initial, declared := body[0].(*frontend.LetStmt)
	assignment, replaced := body[1].(*frontend.AssignStmt)
	exit, returned := body[2].(*frontend.ReturnStmt)
	if !declared || !replaced || !returned || !initial.Mutable {
		return actions
	}
	owner, named := assignment.Target.(*frontend.IdentExpr)
	initialTry, initialThrowing := initial.Value.(*frontend.TryExpr)
	nextTry, nextThrowing := assignment.Value.(*frontend.TryExpr)
	if !named || owner.Name != initial.Name || !initialThrowing || !nextThrowing {
		return actions
	}
	initialCall, initialDirect := initialTry.X.(*frontend.CallExpr)
	nextCall, nextDirect := nextTry.X.(*frontend.CallExpr)
	if !initialDirect || !nextDirect {
		return actions
	}
	if _, literal := exit.Value.(*frontend.NumberExpr); !literal {
		return actions
	}
	local, found := b.fn.Locals[initial.Name]
	births := b.releaseBirthByOwner[initial.Name]
	if !found || local.TypeName != "island" || local.ActorField || len(births) != 1 {
		return actions
	}
	old := b.releaseBindingByID[births[0]]
	next, nextFound := b.releaseBindingForValue(initial.Name)
	_, nextPath, nextNamed := strings.Cut(next.ValueID, ":")
	if old.TypeName != "island" || next.TypeName != old.TypeName || old.ID == next.ID ||
		old.DescriptorID == "" || next.DescriptorID != old.DescriptorID ||
		!nextFound || !nextNamed || !strings.HasPrefix(nextPath, initial.Name+"$overwrite") ||
		len(b.releaseBirthByOwner[nextPath]) != 1 || b.releaseBirthByOwner[nextPath][0] != next.ID ||
		actions[0].ReleaseBindingID != old.ID || actions[0].ReleaseDescriptorID != old.DescriptorID ||
		actions[0].Source != "try_error@"+sourceString(nextTry.At) {
		return actions
	}
	oldBirth, nextBirth, oldDrop, returnIndex := -1, -1, -1, -1
	for index, op := range b.ops {
		for _, use := range op.ReleaseUses {
			switch {
			case use.BindingID == old.ID && use.Role == ReleaseUseProduce &&
				op.Kind == OpCall && op.Source == sourceString(initialCall.At) && oldBirth < 0:
				oldBirth = index
			case use.BindingID == next.ID && use.Role == ReleaseUseProduce &&
				op.Kind == OpCall && op.Source == sourceString(nextCall.At) && nextBirth < 0:
				nextBirth = index
			case use.BindingID == old.ID && use.Role == ReleaseUseDrop &&
				op.Kind == OpRelease && op.Source == sourceString(assignment.At) && oldDrop < 0:
				oldDrop = index
			default:
				return actions
			}
		}
		if op.Kind == OpReturn && op.Source == sourceString(exit.At) && returnIndex < 0 {
			returnIndex = index
		}
	}
	if oldBirth < 0 || nextBirth <= oldBirth || oldDrop <= nextBirth || returnIndex <= oldDrop ||
		b.ops[oldDrop].Block != b.ops[returnIndex].Block {
		return actions
	}
	successIndex, successFound := b.blockIndex[b.ops[oldDrop].Block]
	if !successFound || successIndex < 0 || successIndex >= len(b.blocks) ||
		b.blocks[successIndex].Kind != "try_success" {
		return actions
	}
	return append(actions, CleanupAction{
		Kind: cleanupKindOwnedValue, OwnerPath: nextPath,
		Source: "return@" + sourceString(exit.At), Order: len(actions),
		ReleaseBindingID: next.ID, ReleaseDescriptorID: next.DescriptorID,
		Block: b.ops[returnIndex].Block, AfterOp: b.ops[returnIndex].ID,
	})
}
