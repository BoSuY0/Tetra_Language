package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) canonicalRawTrySourceV1() bool {
	if b == nil {
		return false
	}
	sig, ok := b.funcs[b.fn.Name]
	return ok && semantics.HasCanonicalRawTryReleaseWithCallsV3(b.fn.Decl, sig, b.funcs)
}

func (b *builder) materializeRawTryEdgesV1(attempt *frontend.TryExpr) {
	if len(b.ops) == 0 {
		b.setReleaseError("plir: raw try has no call")
		return
	}
	index := len(b.ops) - 1
	call := b.ops[index]
	if call.Kind != OpCall || call.CallTarget != "core.allocate_raw" || call.Block != b.current {
		b.setReleaseError("plir: raw try has no exact direct allocation call")
		return
	}
	head := b.current
	success := b.newBlock("try_success", attempt.At, false)
	failure := b.newBlock("try_failure", attempt.At, false)
	b.ops[index].CallOutcome = &CallOutcomeV1{
		TrySource: sourceString(attempt.At), SuccessBlock: success, FailureBlock: failure,
	}
	b.addEdge(head, success)
	b.addEdge(head, failure)
	b.current = failure
	b.addOperation(Operation{Kind: OpTryFailure, Source: sourceString(attempt.At)})
	b.markExit(failure)
	b.current = success
}

func (b *builder) hasCanonicalRawTryReleaseV1() bool {
	if !b.canonicalRawTrySourceV1() {
		return false
	}
	fn := Function{
		Name: b.fn.Name, Blocks: b.blocks, Ops: b.ops,
		ReleaseBindings: b.releaseBindings, CleanupPlan: b.cleanupPlan(),
	}
	for _, value := range b.values {
		fn.Values = append(fn.Values, value)
	}
	summary, err := b.functionSummary()
	if err != nil {
		return false
	}
	fn.Summary = summary
	err = verifyCanonicalRawTryReleaseV1(fn, b.releasePool)
	if err != nil {
		for _, op := range fn.Ops {
			if op.RawCall != nil || op.RawBorrow != nil || op.RawAccess != nil {
				b.setReleaseError("plir: raw lifecycle: %v", err)
			}
		}
	}
	return err == nil
}
