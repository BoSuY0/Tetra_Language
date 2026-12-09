package plir

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

// A direct try transports one authenticated whole-root birth. Every possible
// conditional heap leaf must be an exact child of that descriptor before the
// success edge can own the result.
func (b *builder) walkThrowingHeapSumFrameTryV12(
	expr *frontend.TryExpr, target string,
) bool {
	if b == nil || expr == nil || target == "" ||
		!b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.frameIsReleaseQuarantinedV1() {
		return false
	}
	call, direct := expr.X.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || !semantics.ThrowingHeapSumFrameProducerV12(sig, b.types) ||
		b.fn.ThrowsType != sig.ThrowsType {
		return false
	}
	leaves, supported := semantics.ThrowingHeapSumFrameResultLeavesV12(
		sig.ReturnType, b.types,
	)
	if !supported || len(leaves) < 1 {
		return false
	}
	resolved := make(map[string]bool, len(leaves))
	for _, leaf := range leaves {
		path, exact := b.checkedSumReleasePathV3(
			sig.ReturnReleaseDescriptor.DescriptorID, leaf.Path,
		)
		if !exact || resolved[path] ||
			b.releaseDescriptorLeafIDV1(
				sig.ReturnReleaseDescriptor.DescriptorID, path,
			) == "" {
			b.setReleaseError(
				"plir: throwing heap sum lacks exact result leaf descriptor",
			)
			return true
		}
		resolved[path] = true
	}
	start := len(b.ops)
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	if len(b.ops) <= start {
		b.setReleaseError("plir: throwing heap sum try has no call")
		return true
	}
	op := b.ops[len(b.ops)-1]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallNoUnwind || op.CallTarget == "" || op.Block != b.current ||
		len(op.Outputs) != 1 || len(op.ReleaseUses) != 1 ||
		op.ReleaseUses[0].Role != ReleaseUseProduce ||
		op.ReleaseUses[0].DescriptorID != sig.ReturnReleaseDescriptor.DescriptorID {
		b.setReleaseError("plir: throwing heap sum try lacks exact whole-root birth")
		return true
	}
	parent := b.current
	failure := b.newBlock("try_error", expr.At, false)
	success := b.newBlock("try_success", expr.At, false)
	b.addEdge(parent, failure)
	b.addEdge(parent, success)
	b.current = failure
	b.addOperation(Operation{
		Kind: OpThrow, Source: sourceString(expr.At), Inputs: []string{"$try_error"},
	})
	b.current = success
	return true
}

func (b *builder) walkThrowingSingleHeapSumTryV3(expr *frontend.TryExpr, target string) bool {
	if b == nil || expr == nil || target == "" || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.CanonicalAggregateReleaseV1 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	call, direct := expr.X.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || !semantics.ThrowingSingleHeapSumProducerV3(sig, b.types) ||
		b.fn.ThrowsType != sig.ThrowsType {
		return false
	}
	leaves, _ := semantics.ThrowingSingleHeapSumLeavesV3(sig.ReturnType, b.types)
	path, exact := b.checkedSumReleasePathV3(sig.ReturnReleaseDescriptor.DescriptorID, leaves[0].Path)
	if !exact || b.releaseDescriptorLeafIDV1(sig.ReturnReleaseDescriptor.DescriptorID, path) == "" {
		b.setReleaseError("plir: throwing heap sum lacks exact result leaf descriptor")
		return true
	}
	start := len(b.ops)
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	if len(b.ops) <= start {
		b.setReleaseError("plir: throwing heap sum try has no call")
		return true
	}
	op := b.ops[len(b.ops)-1]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect || op.CallNoUnwind ||
		op.CallTarget == "" || op.Block != b.current || len(op.Outputs) != 1 ||
		len(op.ReleaseUses) != 1 ||
		op.ReleaseUses[0].Role != ReleaseUseProduce ||
		op.ReleaseUses[0].DescriptorID != sig.ReturnReleaseDescriptor.DescriptorID {
		b.setReleaseError("plir: throwing heap sum try lacks exact whole-root birth")
		return true
	}
	parent := b.current
	failure := b.newBlock("try_error", expr.At, false)
	success := b.newBlock("try_success", expr.At, false)
	b.addEdge(parent, failure)
	b.addEdge(parent, success)
	b.current = failure
	b.addOperation(Operation{
		Kind: OpThrow, Source: sourceString(expr.At), Inputs: []string{"$try_error"},
	})
	b.current = success
	return true
}
