package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// walkThrowingClosureFrameTryV12 gives the checked closure aggregate the same
// success-only result edge as other throwing aggregate calls. The call output
// is never read or released from the propagated error block.
func (b *builder) walkThrowingClosureFrameTryV12(
	e *frontend.TryExpr,
	target string,
) bool {
	if b == nil || e == nil || target == "" || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.CanonicalAggregateReleaseV1 || b.frameIsReleaseQuarantinedV1() {
		return false
	}
	call, direct := e.X.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || b.fn.ThrowsType != sig.ThrowsType ||
		!semantics.ThrowingClosureFrameProducerV12(sig, b.types) {
		return false
	}
	start := len(b.ops)
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	if len(b.ops) != start+1 {
		b.setReleaseError("plir: throwing closure frame try has no unique call operation")
		return true
	}
	op := b.ops[start]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallNoUnwind || op.CallTarget == "" || op.Block != b.current ||
		len(op.Outputs) != 2 || op.Outputs[0] != valueID(ValueLocal, target) ||
		!strings.HasPrefix(op.Outputs[1], valueID(ValueLocal, target)+".") {
		b.setReleaseError("plir: throwing closure frame try lacks direct throwing call")
		return true
	}
	produced := false
	for _, use := range op.ReleaseUses {
		produced = produced || use.Role == ReleaseUseProduce
	}
	if !produced {
		b.setReleaseError("plir: throwing closure frame try lacks result ownership")
		return true
	}
	b.markThrowingClosureFrameOwnerInputV12(start, call, sig)
	if b.releaseErr != nil {
		return true
	}
	callBlock := b.current
	errorBlock := b.newBlock("try_error", e.At, false)
	successBlock := b.newBlock("try_success", e.At, false)
	b.addEdge(callBlock, errorBlock)
	b.addEdge(callBlock, successBlock)
	b.current = errorBlock
	b.addOperation(Operation{
		Kind: OpThrow, Source: sourceString(e.At), Inputs: []string{"$try_error"},
	})
	b.current = successBlock
	return true
}

// adoptThrowingClosureFrameResultV12 anchors the direct erased closure field,
// whose enum descriptor is already accepted by the canonical CFG verifier.
// The enclosing struct is still the call's first result, but it does not become
// a second release root.
func (b *builder) adoptThrowingClosureFrameResultV12(
	opIndex int,
	target string,
	sig semantics.FuncSig,
	root releasecontract.ReleaseDescriptorV1,
) bool {
	if b == nil || sig.ThrowsType == "" ||
		!semantics.ThrowingClosureFrameProducerV12(sig, b.types) ||
		opIndex < 0 || opIndex >= len(b.ops) || len(root.Children) != 1 {
		return false
	}
	op := b.ops[opIndex]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallNoUnwind || len(op.Outputs) != 1 ||
		op.Outputs[0] != valueID(ValueLocal, target) {
		return false
	}
	child := root.Children[0]
	if child.Path == "" || child.Repeat != nil || child.TypeParamIndex != nil ||
		len(child.Guards) != 0 {
		b.setReleaseError("plir: throwing closure frame result is not one direct carrier field")
		return true
	}
	field, found := semantics.ThrowingClosureFrameCarrierV12(sig.ReturnType, b.types)
	if !found || child.Path != field.Name {
		b.setReleaseError("plir: throwing closure frame result is not one direct carrier field")
		return true
	}
	carrier := b.types[field.TypeName]
	short := field.TypeName[strings.LastIndex(field.TypeName, ".")+1:]
	if field.FunctionTypeValue || carrier == nil ||
		carrier.Kind != semantics.TypeEnum ||
		!strings.HasPrefix(short, "__v7_closure_erased_") {
		b.setReleaseError("plir: throwing closure frame result lacks generated carrier field")
		return true
	}
	descriptor := releaseDescriptorsInPool(b.releasePool)[child.DescriptorID]
	digest, err := releasecontract.ReleaseDescriptorDigestV1(descriptor)
	if err != nil || digest != child.DescriptorID ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
		b.setReleaseError("plir: throwing closure frame carrier lacks exact enum descriptor")
		return true
	}
	owner := target + "." + child.Path
	output := b.addAdoptedAggregateFieldValue(owner, field.TypeName, op)
	ordinal := len(b.ops[opIndex].Outputs)
	b.ops[opIndex].Outputs = append(b.ops[opIndex].Outputs, output)
	birth := b.ops[opIndex].ID + ":output:1"
	if ordinal != 1 {
		b.setReleaseError("plir: throwing closure frame carrier has unstable result ordinal")
		return true
	}
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: output, BirthID: birth, TypeName: field.TypeName,
		DescriptorID: descriptor.ID,
		Tokens: releaseInheritedTokenBindings(
			b.releasePool,
			descriptor.ID,
			"owner-token:"+birth,
		),
	}
	final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(final, owner, b.ops[opIndex])
	}
	if err == nil {
		err = b.registerReleaseBinding(final, owner)
	}
	if err != nil {
		b.setReleaseError("plir: throwing closure frame result: %v", err)
		return true
	}
	b.appendReleaseBirth(owner, final.ID)
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: final.DescriptorID,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, final.DescriptorID),
	})
	return true
}
