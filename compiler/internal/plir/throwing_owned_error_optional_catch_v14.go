package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// walkThrowingOptionalCatchLetV14 walks the one checked optional catch
// binding of an explicit-v2 frame:
//
//	let value: []u8? = catch make(flag):
//	case Failure.stopped:
//	    none
//
// The call is walked into the catch result, so its optional result gets the
// produce binding a plain `let value = make(flag)` gets. That birth stands in
// the call block, before the two outcomes split, so both edges reach the join
// with the same binding: the success edge with the callee's result, and the
// error edge with the empty case every arm stores. The guarded leaf is read
// only behind the optional's present tag, which the error edge leaves clear.
// The binding then moves to the declared local, as a match result does.
func (b *builder) walkThrowingOptionalCatchLetV14(stmt *frontend.LetStmt) bool {
	if b == nil || stmt == nil || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	expr, proved := semantics.ThrowingOptionalCatchTransferV14(b.fn, b.funcs, b.types)
	if !proved || expr == nil || stmt.Value != frontend.Expr(expr) || expr.ResultLocal == "" {
		return false
	}
	call, direct := expr.Call.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	for _, arm := range expr.Cases {
		if _, none := arm.Value.(*frontend.NoneLitExpr); !none || arm.Guard != nil {
			return false
		}
	}
	b.walkExpr(call, expr.ResultLocal)
	if b.releaseErr != nil {
		return true
	}
	index := len(b.ops) - 1
	if index < 0 || b.ops[index].Kind != OpCall || b.ops[index].CallNoUnwind ||
		b.ops[index].CallDispatch != CallDispatchDirect ||
		!throwingOptionalCatchProducesV14(b.ops[index], expr.ResultLocal) {
		b.setReleaseError("plir: optional catch lacks one direct produced call result")
		return true
	}
	callBlock := b.current
	join := b.newBlock("catch_join", expr.At, false)
	proof := b.snapshotLocalProofState()
	entry := b.snapshotReleaseBindingsV1()
	proofs := []localProofState{proof}
	reaching := []releaseBindingsAtBranchV1{entry}
	b.addEdge(callBlock, join)
	test := b.newBlock("catch_test", expr.At, false)
	b.addEdge(callBlock, test)
	for index := range expr.Cases {
		arm := &expr.Cases[index]
		b.current = test
		b.restoreLocalProofState(proof)
		b.restoreReleaseBindingsV1(entry)
		if index+1 < len(expr.Cases) {
			b.addOperation(Operation{
				Kind: OpGuard, Source: sourceString(arm.At),
				Inputs: []string{expr.ErrorLocal}, Note: expr.ErrorLocal,
			})
		}
		body := b.newBlock("catch_case", arm.At, false)
		b.addEdge(b.current, body)
		if index+1 < len(expr.Cases) {
			test = b.newBlock("catch_test", expr.Cases[index+1].At, false)
			b.addEdge(b.current, test)
		}
		b.current = body
		b.walkExpr(arm.Value, "")
		b.addEdge(b.current, join)
		proofs = append(proofs, b.snapshotLocalProofState())
		reaching = append(reaching, b.snapshotReleaseBindingsV1())
	}
	b.current = join
	b.mergeLocalProofStatesV1(proofs, proof)
	b.mergeReleaseBindingsV1(entry, reaching)
	if b.releaseErr != nil {
		return true
	}
	if _, live := b.releaseBindingForValue(expr.ResultLocal); !live {
		b.setReleaseError("plir: optional catch result binding does not reach the join")
		return true
	}
	opIndex := b.recordLocalAssignmentPath(stmt.Name, expr.ResultLocal, stmt.At)
	b.attachLocalMoveReleaseLifecycle(opIndex, expr.ResultLocal, stmt.Name)
	b.rememberLocalProofMetadata(stmt.Name, stmt.Value)
	b.rememberAliasMetadata(stmt.Name, stmt.Value)
	b.refreshOwnedStringStorageViewsV7(stmt.Name)
	b.defineGuardedViewLocalV3(stmt.Name, "let", sourceString(stmt.At), 0)
	return true
}

func throwingOptionalCatchProducesV14(op Operation, result string) bool {
	if len(op.Outputs) != 1 || op.Outputs[0] != valueID(ValueLocal, result) {
		return false
	}
	produced := 0
	for _, use := range op.ReleaseUses {
		if use.Role != ReleaseUseProduce {
			return false
		}
		produced++
	}
	return produced == 1
}
