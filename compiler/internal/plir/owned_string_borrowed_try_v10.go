package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// A checked borrowed String result has no release descriptor and creates no
// owner. Keep the try error edge without asking the owned-result constructor
// for a descriptor that this result must not carry.
func (b *builder) walkBorrowedStringTryV10(e *frontend.TryExpr, target string) bool {
	if b.walkThrowingClosureFrameTryV12(e, target) {
		return true
	}
	call, direct := e.X.(*frontend.CallExpr)
	if !direct || !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.Async || sig.ThrowsType == "" || sig.ReturnReleaseDescriptor != nil ||
		(sig.ReturnType != "str" && sig.ReturnType != "str?") ||
		sig.ReleaseLifecycleUnsupported != "" || !sig.ReleaseContractLocal {
		return false
	}
	leaves, proved := semantics.OwnedReleaseGuardedLeavesV2(sig.ThrowsType, b.types)
	if !proved || len(leaves) != 0 {
		return false
	}
	contract, err := semantics.ProjectFunctionContractV1(call.Name, sig)
	if err != nil || contract.Result.Ownership != "borrow" {
		return false
	}
	start := len(b.ops)
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	if len(b.ops) == start {
		b.setReleaseError("plir: borrowed String try has no checked call operation")
		return true
	}
	op := b.ops[len(b.ops)-1]
	if op.Kind != OpCall || op.Block != b.current || op.CallDispatch != CallDispatchDirect ||
		op.CallNoUnwind || op.CallTarget == "" {
		b.setReleaseError("plir: borrowed String try needs a direct throwing call")
		return true
	}
	callBlock := b.current
	errorBlock := b.newBlock("try_error", e.At, false)
	successBlock := b.newBlock("try_success", e.At, false)
	b.addEdge(callBlock, errorBlock)
	b.addEdge(callBlock, successBlock)
	b.current = errorBlock
	b.addOperation(Operation{Kind: OpThrow, Source: sourceString(e.At),
		Inputs: []string{"$try_error"}})
	b.current = successBlock
	return true
}
