package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A direct scalar throwing call consumes a local heap owner on both outcomes.
// Its result has no owner. Keep this separate from the guarded Island source
// proof, whose active owner count and physical parameter lanes are different.
func (b *builder) walkScalarThrowingHeapConsumeTryV3(e *frontend.TryExpr, target string) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.fn.Decl == nil || e == nil ||
		b.frameIsReleaseQuarantinedV1() || target == "" {
		return false
	}
	call, direct := e.X.(*frontend.CallExpr)
	if !direct || call == nil || len(call.Args) != 2 {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.Async || !sig.ReleaseContractLocal || sig.ReleaseLifecycleUnsupported != "" ||
		sig.ThrowsType == "" || sig.ThrowsType != b.fn.ThrowsType || sig.ReturnType != "i32" ||
		sig.ReturnReleaseDescriptor != nil || sig.ThrowReleaseDescriptor != nil ||
		len(sig.ParamTypes) != 2 || len(sig.ParamOwnership) != 2 ||
		len(sig.ParamReleaseDescriptors) != 2 || !plirOwnedAllocationSliceType(sig.ParamTypes[0]) ||
		sig.ParamOwnership[0] != "consume" || sig.ParamTypes[1] != "bool" ||
		sig.ParamOwnership[1] == "consume" || sig.ParamOwnership[1] == "inout" ||
		sig.ParamReleaseDescriptors[1] != nil {
		return false
	}
	ref := sig.ParamReleaseDescriptors[0]
	if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete || ref.DescriptorID == "" {
		return false
	}
	errorType := b.types[sig.ThrowsType]
	if errorType == nil || errorType.Kind != semantics.TypeEnum {
		return false
	}
	for _, variant := range errorType.EnumCases {
		if len(variant.PayloadTypes) != 0 {
			return false
		}
	}
	stmts := b.fn.Decl.Body
	if len(stmts) != 3 {
		return false
	}
	root, rootOK := stmts[0].(*frontend.LetStmt)
	result, resultOK := stmts[1].(*frontend.LetStmt)
	ret, retOK := stmts[2].(*frontend.ReturnStmt)
	arg, argOK := call.Args[0].(*frontend.IdentExpr)
	if !rootOK || !resultOK || !retOK || !argOK || root.Mutable || root.Const ||
		result.Mutable || result.Const || root.Name != arg.Name || root.Name == target ||
		b.fn.Locals[root.Name].TypeName != sig.ParamTypes[0] || result.Name != target ||
		result.Value != e || b.fn.Locals[target].TypeName != "i32" {
		return false
	}
	returned, named := ret.Value.(*frontend.IdentExpr)
	if !named || returned.Name != target {
		return false
	}
	switch flag := call.Args[1].(type) {
	case *frontend.BoolLitExpr:
	case *frontend.IdentExpr:
		if b.fn.Locals[flag.Name].TypeName != "bool" {
			return false
		}
	default:
		return false
	}
	if dispatch, name := b.callDispatch(call.Name, call.Name); dispatch != CallDispatchDirect ||
		name != call.Name {
		return false
	}
	binding, live := b.releaseBindingForValue(root.Name)
	if !live || binding.TypeName != sig.ParamTypes[0] || binding.DescriptorID != ref.DescriptorID ||
		binding.ValueID != valueID(ValueLocal, root.Name) {
		return false
	}
	start := len(b.ops)
	b.walkExpr(call, target)
	if b.releaseErr != nil {
		return true
	}
	if len(b.ops) != start+1 {
		b.setReleaseError("plir: throwing heap consume lacks one direct call")
		return true
	}
	op := b.ops[start]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect || op.CallNoUnwind ||
		op.CallTarget != call.Name || len(op.Outputs) != 1 ||
		op.Outputs[0] != valueID(ValueLocal, target) ||
		len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseConsume ||
		op.ReleaseUses[0].BindingID != binding.ID ||
		op.ReleaseUses[0].DescriptorID != binding.DescriptorID {
		b.setReleaseError("plir: throwing heap consume lost exact owner transfer")
		return true
	}
	b.ops[start].ThrowingHeapConsumeDirectV3 = true
	b.ops[start].CallArgDirectLocalsV2 = []string{arg.Name, ""}
	if flag, named := call.Args[1].(*frontend.IdentExpr); named {
		b.ops[start].CallArgDirectLocalsV2[1] = flag.Name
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

// The marker selects this successor proof; it grants no owner authority.
// Replay the local's exact produce/consume pair and its scalar slice layout.
// Ordinary try-edge verification still proves both continuations and checks
// that the error path cannot read or release a success result.
func verifiedScalarThrowingHeapConsumeV3(
	fn Function, call Operation, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if !call.ThrowingHeapConsumeDirectV3 || fn.Summary == nil || fn.ReleaseUnsupported != nil ||
		fn.Summary.Async || fn.Summary.ReturnType != "i32" || fn.Summary.ThrowsType == "" ||
		fn.Summary.ReturnReleaseDescriptor != nil || fn.Summary.ThrowReleaseDescriptor != nil ||
		call.Kind != OpCall || call.CallDispatch != CallDispatchDirect || call.CallNoUnwind ||
		call.CallTarget == "" || call.Source == "" || len(call.CallArgDirectLocalsV2) != 2 ||
		len(call.Outputs) != 1 || len(call.ReleaseUses) != 1 || len(fn.ReleaseBindings) != 1 {
		return false
	}
	root := call.CallArgDirectLocalsV2[0]
	if root == "" || !containsString(call.Inputs, root) {
		return false
	}
	values := map[string]Value{}
	for _, value := range fn.Values {
		if _, duplicate := values[value.ID]; duplicate {
			return false
		}
		values[value.ID] = value
	}
	rootValue := values[valueID(ValueLocal, root)]
	result := values[call.Outputs[0]]
	if rootValue.Kind != ValueLocal || rootValue.Source == "" || rootValue.Borrow != BorrowMove ||
		!plirOwnedAllocationSliceType(rootValue.Type) || result.Kind != ValueLocal ||
		result.Type != "i32" || result.ID == rootValue.ID {
		return false
	}
	if flag := call.CallArgDirectLocalsV2[1]; flag != "" &&
		values[valueID(ValueLocal, flag)].Type != "bool" &&
		values[valueID(ValueParam, flag)].Type != "bool" {
		return false
	}
	binding := fn.ReleaseBindings[0]
	use := call.ReleaseUses[0]
	descriptor, found := descriptors[binding.DescriptorID]
	if binding.FunctionID != fn.Name || binding.ValueID != rootValue.ID ||
		binding.TypeName != rootValue.Type || strings.HasPrefix(binding.BirthID, "entry:param:") ||
		len(binding.Tokens) != 1 || binding.Tokens[0].LeafPath != "" ||
		use.Role != ReleaseUseConsume || use.BindingID != binding.ID ||
		use.DescriptorID != binding.DescriptorID ||
		!found || descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
		descriptor.Layout.Arity != 0 ||
		descriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
		!descriptor.EarlyReleaseSafe ||
		len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 {
		return false
	}
	produced, calls := 0, 0
	for _, op := range fn.Ops {
		if op.Kind == OpCall {
			calls++
		}
		if op.ID == call.ID {
			continue
		}
		for _, birth := range op.ReleaseUses {
			if birth.BindingID != binding.ID {
				continue
			}
			if birth.Role != ReleaseUseProduce || birth.DescriptorID != binding.DescriptorID ||
				op.Kind != OpCall || op.CallDispatch != CallDispatchDirect || !op.CallNoUnwind ||
				len(op.Outputs) != 1 || op.Outputs[0] != binding.ValueID {
				return false
			}
			produced++
		}
	}
	return produced == 1 && calls == 2
}
