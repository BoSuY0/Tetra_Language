package plir

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// markThrowingClosureFrameOwnerInputV12 records source argument names only for
// the checked owner-input frame. The verifier replays the local allocation,
// consume, and success-only carrier birth before this marker has authority.
func (b *builder) markThrowingClosureFrameOwnerInputV12(
	opIndex int,
	call *frontend.CallExpr,
	sig semantics.FuncSig,
) {
	if b == nil || call == nil ||
		!semantics.ThrowingClosureFrameOwnerInputV12(sig, b.types) {
		return
	}
	if opIndex < 0 || opIndex >= len(b.ops) || len(call.Args) != 2 {
		b.setReleaseError("plir: throwing closure owner input lacks one exact call")
		return
	}
	direct := make([]string, len(call.Args))
	for index, argument := range call.Args {
		ident, named := argument.(*frontend.IdentExpr)
		if !named || ident == nil || ident.Name == "" {
			b.setReleaseError("plir: throwing closure owner input is not direct")
			return
		}
		direct[index] = ident.Name
	}
	if local, found := b.fn.Locals[direct[0]]; !found ||
		local.TypeName != sig.ParamTypes[0] {
		b.setReleaseError("plir: throwing closure owner input lacks its local birth")
		return
	}
	b.ops[opIndex].CallArgDirectLocalsV2 = direct
	b.ops[opIndex].GuardedCallExplicitV2 = true
}

// verifiedThrowingClosureFrameOwnerInputV12 admits one locally born allocation
// consumed by a throwing closure-frame producer. The carrier must inherit the
// same allocation descriptor and exist only as the call's second output.
func verifiedThrowingClosureFrameOwnerInputV12(
	fn Function,
	call Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if fn.Summary == nil || fn.ReleaseUnsupported != nil ||
		!fn.ExplicitMemoryRuntimeV2 || fn.Summary.Generic || fn.Summary.Async ||
		fn.Summary.ReturnType != "i32" || fn.Summary.ThrowsType == "" ||
		fn.Summary.ReturnReleaseDescriptor != nil ||
		fn.Summary.ThrowReleaseDescriptor != nil ||
		len(fn.Summary.ParamTypes) != 1 || fn.Summary.ParamTypes[0] != "bool" ||
		len(fn.Summary.ParamOwnership) != 1 ||
		fn.Summary.ParamOwnership[0] == "consume" ||
		fn.Summary.ParamOwnership[0] == "inout" ||
		len(fn.Summary.ParamReleaseDescriptors) != 1 ||
		fn.Summary.ParamReleaseDescriptors[0] != nil ||
		call.Kind != OpCall || call.CallDispatch != CallDispatchDirect ||
		call.CallNoUnwind || call.CallTarget == "" || call.Source == "" ||
		!call.GuardedCallExplicitV2 || len(call.CallArgDirectLocalsV2) != 2 ||
		len(call.Inputs) != 2 || len(call.Outputs) != 2 ||
		len(call.ReleaseUses) != 2 || len(fn.ReleaseBindings) != 2 ||
		!slices.Equal(call.Inputs, call.CallArgDirectLocalsV2) {
		return false
	}
	ownerName := call.CallArgDirectLocalsV2[0]
	flagName := call.CallArgDirectLocalsV2[1]
	if ownerName == "" || flagName == "" || ownerName == flagName ||
		call.Outputs[0] != valueID(ValueLocal, strings.TrimPrefix(call.Outputs[0], "local:")) ||
		!strings.HasPrefix(call.Outputs[1], call.Outputs[0]+".") {
		return false
	}
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		if value.ID == "" || values[value.ID].ID != "" {
			return false
		}
		values[value.ID] = value
	}
	ownerLocal := values[valueID(ValueLocal, ownerName)]
	flagLocal := values[valueID(ValueLocal, flagName)]
	flagParam := values[valueID(ValueParam, flagName)]
	rootValue := values[call.Outputs[0]]
	carrierValue := values[call.Outputs[1]]
	carrierShort := carrierValue.Type[strings.LastIndex(carrierValue.Type, ".")+1:]
	if ownerLocal.Kind != ValueLocal || ownerLocal.Mutable || ownerLocal.Source == "" ||
		ownerLocal.Provenance.Kind != ProvenanceStack ||
		(flagLocal.Type != "bool" && flagParam.Type != "bool") ||
		rootValue.Kind != ValueLocal || rootValue.Type == "" || rootValue.Type == "i32" ||
		carrierValue.Kind != ValueLocal || carrierValue.Source == "" ||
		carrierValue.Borrow != BorrowMove ||
		!strings.HasPrefix(carrierShort, "__v7_closure_erased_") {
		return false
	}
	bindings := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == "" || bindings[binding.ID].ID != "" ||
			binding.FunctionID != fn.Name {
			return false
		}
		bindings[binding.ID] = binding
	}
	var consumed, produced ReleaseBindingV1
	for _, use := range call.ReleaseUses {
		binding, found := bindings[use.BindingID]
		if !found || use.DescriptorID == "" ||
			binding.DescriptorID != use.DescriptorID {
			return false
		}
		switch use.Role {
		case ReleaseUseConsume:
			if consumed.ID != "" {
				return false
			}
			consumed = binding
		case ReleaseUseProduce:
			if produced.ID != "" {
				return false
			}
			produced = binding
		default:
			return false
		}
	}
	if consumed.ID == "" || produced.ID == "" ||
		consumed.TypeName != ownerLocal.Type ||
		!throwingClosureFrameOwnerAllocationTypeV12(consumed.TypeName) ||
		consumed.BirthID == "" || strings.HasPrefix(consumed.BirthID, "entry:") ||
		len(consumed.Tokens) != 1 || consumed.Tokens[0].LeafPath != "" ||
		len(consumed.DropFlags) != 0 || produced.ValueID != call.Outputs[1] ||
		produced.BirthID != call.ID+":output:1" ||
		produced.TypeName != carrierValue.Type || len(produced.Tokens) != 1 ||
		produced.Tokens[0].LeafPath == "" || len(produced.DropFlags) != 0 ||
		produced.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		produced.Tokens[0].Allocation.AllocationValueID != "" {
		return false
	}
	consumedDescriptor, found := descriptors[consumed.DescriptorID]
	if !found || consumedDescriptor.ID != consumed.DescriptorID ||
		consumedDescriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
		consumedDescriptor.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
		consumedDescriptor.Layout.Arity != 0 ||
		consumedDescriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
		!consumedDescriptor.EarlyReleaseSafe ||
		len(consumedDescriptor.Children) != 0 || len(consumedDescriptor.Guards) != 0 {
		return false
	}
	carrierDescriptor, found := descriptors[produced.DescriptorID]
	if !found || carrierDescriptor.ID != produced.DescriptorID ||
		carrierDescriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
		carrierDescriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		carrierDescriptor.Action.Kind != releasecontract.ReleaseActionChildren {
		return false
	}
	leaves, exact := throwingClosureFrameAllocationLeavesV12(
		produced.DescriptorID,
		descriptors,
	)
	return exact && slices.Equal(leaves, []string{consumed.DescriptorID}) &&
		throwingClosureFrameOwnerBirthV12(fn, call, consumed, ownerName)
}

func throwingClosureFrameOwnerAllocationTypeV12(typeName string) bool {
	return typeName == "str" || plirOwnedAllocationSliceType(typeName)
}

func throwingClosureFrameOwnerBirthV12(
	fn Function,
	call Operation,
	binding ReleaseBindingV1,
	ownerName string,
) bool {
	births := 0
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID {
				continue
			}
			if op.ID == call.ID {
				if use.Role != ReleaseUseConsume ||
					use.DescriptorID != binding.DescriptorID {
					return false
				}
				continue
			}
			if use.Role != ReleaseUseProduce ||
				use.DescriptorID != binding.DescriptorID ||
				op.ID+":output:0" != binding.BirthID ||
				!slices.Equal(op.Outputs, []string{binding.ValueID}) {
				return false
			}
			if plirOwnedAllocationSliceType(binding.TypeName) {
				value := throwingClosureFrameValueV12(fn, binding.ValueID)
				if op.Kind != OpAllocIntent || value.Kind != ValueAllocIntent ||
					value.Alloc == nil || value.Alloc.Builtin == "" ||
					value.Provenance.Kind != ProvenanceAllocation ||
					value.Provenance.Root != ownerName {
					return false
				}
			} else if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
				op.CallTarget != "core.string_copy" || !op.CallNoUnwind {
				return false
			}
			births++
		}
	}
	return births == 1
}

func throwingClosureFrameValueV12(fn Function, id string) Value {
	for _, value := range fn.Values {
		if value.ID == id {
			return value
		}
	}
	return Value{}
}

func throwingClosureFrameAllocationLeavesV12(
	rootID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) ([]string, bool) {
	var leaves []string
	active := map[string]bool{}
	var walk func(string) bool
	walk = func(id string) bool {
		descriptor, found := descriptors[id]
		if !found || id == "" || descriptor.ID != id || active[id] ||
			descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned {
			return false
		}
		active[id] = true
		defer delete(active, id)
		switch descriptor.Action.Kind {
		case releasecontract.ReleaseActionAllocation:
			if descriptor.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
				descriptor.Layout.Arity != 0 || !descriptor.EarlyReleaseSafe ||
				len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 {
				return false
			}
			leaves = append(leaves, id)
			return true
		case releasecontract.ReleaseActionChildren:
			if len(descriptor.Children) == 0 {
				return false
			}
			for _, child := range descriptor.Children {
				if child.Path == "" || child.DescriptorID == "" ||
					child.TypeParamIndex != nil || child.Repeat != nil ||
					!walk(child.DescriptorID) {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
	return leaves, walk(rootID)
}
