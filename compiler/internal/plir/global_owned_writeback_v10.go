package plir

import (
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A process-root fact selects the existing single-allocation sidecar ABI.
// Descriptor shape and the checked outgoing authority remain mandatory.
func (b *builder) globalOwnedBareInoutV10(index int) bool {
	if !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		!b.fn.GlobalOwnedWritebacksV10[index] {
		return false
	}
	sig := b.funcs[b.fn.Name]
	_, supported := b.globalOwnedBareInoutLeavesV10(sig, index)
	return supported
}

func (b *builder) globalOwnedBareInoutLeavesV10(sig semantics.FuncSig, index int,
) ([]aggregateReleaseLeafV1, bool) {
	if index < 0 || index >= len(sig.ParamTypes) ||
		index >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[index] == nil ||
		!b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		!sig.ReleaseContractLocal || sig.Async || sig.Generic || sig.ThrowsType != "" ||
		!semantics.InoutOwnedReleaseWritebackV1(sig, index) {
		return nil, false
	}
	name := sig.ParamTypes[index]
	if name != "str" && !plirOwnedAllocationSliceType(name) {
		return nil, false
	}
	ref := sig.ParamReleaseDescriptors[index]
	descriptor, found := releaseDescriptorsInPool(b.releasePool)[ref.DescriptorID]
	if !found || ref.Kind != releasecontract.DescriptorRefConcrete ||
		descriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
		!descriptor.EarlyReleaseSafe || len(descriptor.Children) != 0 ||
		len(descriptor.Guards) != 0 {
		return nil, false
	}
	return []aggregateReleaseLeafV1{{"", name, ref.DescriptorID}}, true
}

func (b *builder) globalOwnedCallerInoutLeavesV10(root string,
	sig semantics.FuncSig, index int,
) ([]aggregateReleaseLeafV1, bool) {
	if !b.fn.GlobalOwnedRootsV10[root] || index >= len(sig.ParamTypes) ||
		b.typeNameForValuePath(root) != sig.ParamTypes[index] {
		return nil, false
	}
	return b.globalOwnedBareInoutLeavesV10(sig, index)
}
