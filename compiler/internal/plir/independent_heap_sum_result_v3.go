package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Each possible payload receives its own inherited token and binding. The
// physical tag guards decide which births exist; no leaf can retire a sibling
// binding. The root descriptor still authenticates each exact leaf ID.
func (b *builder) adoptIndependentHeapSumResultV3(
	opIndex int, call *frontend.CallExpr, target string, sig semantics.FuncSig,
) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() ||
		!semantics.IndependentHeapSumProducerV3(sig, b.types) {
		return false
	}
	if opIndex < 0 || opIndex >= len(b.ops) || b.ops[opIndex].Kind != OpCall ||
		b.ops[opIndex].CallDispatch != CallDispatchDirect ||
		len(b.ops[opIndex].Outputs) != 1 || b.ops[opIndex].Outputs[0] != valueID(ValueLocal, target) {
		return false
	}
	leaves, _ := semantics.IndependentHeapSumResultLeavesV3(sig.ReturnType, b.types)
	descriptors := releaseDescriptorsInPool(b.releasePool)
	root := descriptors[sig.ReturnReleaseDescriptor.DescriptorID]
	if root.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		root.Action.Kind != releasecontract.ReleaseActionChildren || len(root.Children) != len(leaves) {
		b.setReleaseError("plir: independent heap sum %s lacks exact root descriptor", sig.ReturnType)
		return true
	}
	for _, leaf := range leaves {
		path, matched := b.checkedSumReleasePathV3(root.ID, leaf.Path)
		id := b.releaseDescriptorLeafIDV1(root.ID, path)
		childMatches := 0
		for _, child := range root.Children {
			if child.Path == leaf.Path && child.DescriptorID == id && child.TypeParamIndex == nil &&
				child.Repeat == nil && len(child.Guards) == 1 &&
				child.Guards[0].Kind == releasecontract.ReleaseGuardEnumTagEq &&
				child.Guards[0].ValuePath == "tag" && child.Guards[0].ExpectedOrdinal != nil &&
				*child.Guards[0].ExpectedOrdinal == leaf.Guards[0].ExpectedOrdinal {
				childMatches++
			}
		}
		descriptor := descriptors[id]
		if !matched || id == "" || childMatches != 1 ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
			descriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
			len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 || !descriptor.EarlyReleaseSafe {
			b.setReleaseError(
				"plir: independent heap sum %s lacks exact guarded leaf %s", sig.ReturnType, leaf.Path,
			)
			return true
		}
		owner := target + "." + leaf.Path
		output := b.addAdoptedAggregateFieldValue(owner, leaf.TypeName, b.ops[opIndex])
		ordinal := len(b.ops[opIndex].Outputs)
		b.ops[opIndex].Outputs = append(b.ops[opIndex].Outputs, output)
		birth := fmt.Sprintf("%s:output:%d", b.ops[opIndex].ID, ordinal)
		binding := releasecontract.ReleaseBindingV1{
			ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
			ValueID: output, BirthID: birth, TypeName: leaf.TypeName, DescriptorID: id,
			Tokens: releaseInheritedTokenBindings(b.releasePool, id, birth),
		}
		final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
		if err == nil {
			err = b.addCallResultReleaseValues(final, owner, b.ops[opIndex])
		}
		if err == nil {
			err = b.registerReleaseBinding(final, owner)
		}
		if err != nil {
			b.setReleaseError("plir: independent heap sum result: %v", err)
			return true
		}
		b.appendReleaseBirth(owner, final.ID)
		b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
			Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: final.DescriptorID,
		})
	}
	return true
}

// A binder spelling can recur in another arm. Retain the exact claim read by
// this operation instead of asking cleanup to resolve the final global view
// with that spelling. This view carries no new token or release authority.
func (b *builder) carryIndependentHeapSumClaimV3(opIndex int, claim string, use ReleaseUseV1) {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || opIndex < 0 || opIndex >= len(b.ops) ||
		use.Role != ReleaseUseConsume {
		return
	}
	binding := b.releaseBindingByID[use.BindingID]
	_, owner, valid := strings.Cut(binding.ValueID, ":")
	root, _, nested := strings.Cut(owner, ".")
	if !valid || !nested || binding.TypeName != b.typeNameForValuePath(claim) ||
		!b.sumPayloadReleaseAliasV1(claim, binding) {
		return
	}
	if _, supported := semantics.IndependentHeapSumResultLeavesV3(
		b.typeNameForValuePath(root), b.types,
	); !supported {
		return
	}
	proof := "release_sum_claim@" + b.ops[opIndex].ID + "@" + binding.ID
	b.addValue(Value{
		ID: valueID(ValueView, proof), Kind: ValueView, Type: binding.TypeName,
		Region: "fn:" + b.fn.Name, Lifetime: Lifetime{Owner: binding.ValueID},
		Borrow: BorrowImm, Escape: EscapeNoEscape,
		Provenance: Provenance{Kind: ProvenanceStack, Root: binding.ValueID},
	})
	b.ops[opIndex].Inputs = append(b.ops[opIndex].Inputs, proof)
}
