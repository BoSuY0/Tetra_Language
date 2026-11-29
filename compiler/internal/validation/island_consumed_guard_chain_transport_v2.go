package validation

import (
	"reflect"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// This branch is selected only by the authenticated explicit-v2 source row.
// Read the actual argument slots, not a synthetic optional/enum summary.
func (c islandCallLifetimesV2) consumeIslandGuardChainArgumentsV2(
	caller, callee ir.IRFunc, call ir.IRInstr, chain *guardedConsumedChainV2,
	popped, stack, locals []string, freed, consumes map[string]bool,
) string {
	if chain == nil || len(popped) != call.ArgSlots || call.ArgSlots != callee.ParamSlots {
		return "guarded consume has no complete explicit argument chain"
	}
	if reason :=
		c.guardedConsumedChainCallTransportV2(caller, callee, call, chain, popped); reason != "" {
		return reason
	}
	source, _ := c.guardedConsumedChainCallerSourceV2(caller.Name, callee.Name, call, chain)
	valueAt := func(slot int) (int32, bool) {
		return islandI32ConstValue(islandCallArgTag(slot, call.ArgSlots, popped))
	}
	for _, owner := range callee.OwnedParams {
		if owner.OwnershipDomain != ir.IROwnershipDomainIsland {
			continue
		}
		if len(owner.Guards) != 0 {
			active, err := chain.activeV2(owner, valueAt)
			if err != nil {
				return "guarded consume argument chain mismatch: " + err.Error()
			}
			if !active {
				continue
			}
		}
		tag := islandCallArgTag(owner.Local, call.ArgSlots, popped)
		binding := c.ownerBinding(caller, tag)
		if len(owner.
			Guards) != 0 && !c.guardedConsumedChainCallerLeafV2(caller.Name, source, chain, owner, binding) {
			return "guarded consume active Island lacks exact caller field claim"
		}
		if !c.islandBinding(callee.Name, owner.ReleaseBinding) ||
			owner.LayoutID != "layout:island:v1" || owner.HasOwnerToken ||
			owner.ReleaseKind != ir.IRReleaseKindIslandMappingV1 ||
			!consumes[binding] || freed[tag] ||
			strings.Contains(tag, "#") && strings.HasPrefix(tag, "island-param:") {
			return "consume operand is not a live capability"
		}
		if firstLiveIslandSliceForHandle(stack, locals, tag) != "" {
			return "consume operand has a live slice"
		}
		freed[tag] = true
		delete(consumes, binding)
	}
	if len(consumes) != 0 {
		return "consume release plan mismatch"
	}
	return ""
}

func (c islandCallLifetimesV2) guardedConsumedChainCallTransportV2(
	caller, callee ir.IRFunc, call ir.IRInstr, chain *guardedConsumedChainV2, popped []string,
) string {
	witness := call.GuardedConsumeTransportV2
	source, found := c.guardedConsumedChainCallerSourceV2(caller.Name, callee.Name, call, chain)
	if !found ||
		!call.HasGuardedConsumeTransportV2 ||
		source.
			SourceRootName != witness.SourceRootName || source.SourceRootType != witness.SourceRootType ||
		source.RootDescriptor !=
			witness.RootDescriptor || source.CalleeContractDigest != callee.ContractDigest ||
		witness.ParamIndex != chain.proof.ParamIndex || witness.ArgRootSlot != chain.rootLocal ||
		witness.
			RootSlots != chain.proof.RootSlots || witness.RootDescriptor != chain.proof.RootDescriptor ||
		witness.CallIndex < 0 || witness.CallIndex >= len(caller.Instrs) ||
		!reflect.DeepEqual(caller.Instrs[witness.CallIndex], call) ||
		!ir.VerifyGuardedConsumeTransportV2(caller, witness.CallIndex, witness) {
		return "guarded consume explicit physical root transport mismatch"
	}
	valueAt := func(slot int) (int32, bool) {
		return islandI32ConstValue(islandCallArgTag(slot, call.ArgSlots, popped))
	}
	heapCount := 0
	used := map[int]bool{}
	for _, owner := range chain.owners {
		active, err := chain.activeV2(owner, valueAt)
		if err != nil {
			return "guarded consume argument chain mismatch: " + err.Error()
		}
		if owner.OwnershipDomain != ir.IROwnershipDomainHeap {
			continue
		}
		heapCount++
		matches := 0
		for _, token := range witness.Tokens {
			if token.Slot != owner.OwnerTokenLocal {
				continue
			}
			matches++
			if used[token.Slot] || token.Zero == active {
				return "guarded consume heap token does not match checked guard chain"
			}
			used[token.Slot] = true
			if token.Zero {
				zero, known := valueAt(token.Slot)
				if !known || zero != 0 || token.BindingID != "" || token.SourceLocal != 0 {
					return "guarded consume inactive heap token is not physical zero"
				}
				continue
			}
			if !c.guardedConsumedChainCallerLeafV2(caller.Name, source, chain, owner, token.BindingID) {
				return "guarded consume active heap token lacks exact caller field claim"
			}
			releaseMatches := 0
			for _, release := range c.plans[caller.Name].Releases {
				if release.BindingID == token.BindingID && release.Role == "consume" &&
					release.ActionID == call.ReleaseConsumePlan.ActionID &&
					release.ActionSource == frontend.FormatPos(call.Pos) &&
					release.DescriptorID == owner.ReleaseBinding.DescriptorID &&
					release.DescriptorAction.Kind == releasecontract.ReleaseActionAllocation {
					releaseMatches++
				}
			}
			if releaseMatches != 1 {
				return "guarded consume heap token lacks exact caller claim"
			}
		}
		if matches != 1 {
			return "guarded consume heap token lane missing"
		}
	}
	if len(witness.Tokens) != heapCount {
		return "guarded consume heap token lane count changed"
	}
	return ""
}

func (c islandCallLifetimesV2) guardedConsumedChainCallerSourceV2(
	caller, callee string, call ir.IRInstr, chain *guardedConsumedChainV2,
) (allocplan.GuardedConsumeSourceV2, bool) {
	matches := 0
	var source allocplan.GuardedConsumeSourceV2
	for _, row := range c.guardedConsumeSourcesV2 {
		if row.Caller == caller && row.CallSource == frontend.FormatPos(call.Pos) &&
			row.CallTarget == callee && row.ParamIndex == chain.proof.ParamIndex {
			matches++
			source = row
		}
	}
	return source, matches == 1 &&
		(source.ExplicitMemoryRuntimeV2 || source.NamedNestedIslandV12 != nil) &&
		source.ParamProof != nil &&
		reflect.DeepEqual(*source.ParamProof, chain.proof)
}

// A matching leaf descriptor is insufficient when two enum arms use islands.
// Bind the active argument to its exact checked caller field and birth claim.
func (c islandCallLifetimesV2) guardedConsumedChainCallerLeafV2(
	caller string, source allocplan.GuardedConsumeSourceV2, chain *guardedConsumedChainV2,
	owner ir.IROwnedParam, bindingID string,
) bool {
	if owner.OwnershipDomain == ir.IROwnershipDomainIsland &&
		source.NamedNestedIslandV12 != nil {
		return c.namedNestedIslandCallerLeafV12(
			caller, source, chain, owner, bindingID,
		)
	}
	leafMatches, bindingMatches := 0, 0
	for _, leaf := range chain.proof.Leaves {
		if leaf.BindingID != owner.ReleaseBinding.BindingID {
			continue
		}
		leafMatches++
		valueID := source.SourceValueID + "." + leaf.Path
		if owner.OwnershipDomain == ir.IROwnershipDomainHeap {
			valueID = "alloc_intent:" + source.SourceRootName + "." + leaf.Path
		}
		for _, binding := range c.plans[caller].ReleaseBindings {
			if binding.ID == bindingID && binding.FunctionID == caller &&
				binding.TypeName == leaf.TypeName && binding.DescriptorID == leaf.DescriptorID &&
				binding.ValueID == valueID && binding.BirthID != "" &&
				releasecontract.ValidateReleaseBindingV1(binding, c.descriptorPool) == nil {
				if owner.OwnershipDomain == ir.IROwnershipDomainHeap &&
					(len(binding.Tokens) !=
						1 || binding.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
						binding.Tokens[0].Allocation.AllocationValueID != valueID) {
					continue
				}
				bindingMatches++
			}
		}
	}
	return leafMatches == 1 && bindingMatches == 1
}
