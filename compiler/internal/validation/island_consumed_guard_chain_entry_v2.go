package validation

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

type guardedConsumedChainV2 struct {
	proof     plir.IslandConsumedParamProofV2
	rootLocal int
	owners    []ir.IROwnedParam
	states    []map[int]int32
	arities   map[string]uint32
}

func (c islandCallLifetimesV2) hasExplicitConsumedChainV2(function string) bool {
	for _, source := range c.guardedConsumeSourcesV2 {
		if source.CallTarget == function && (source.ExplicitMemoryRuntimeV2 || source.ParamProof != nil) {
			return true
		}
	}
	return false
}

// VerifyIslandConsumedParamEntryV2 verifies the final entry against checked
// caller-source rows. It grants no call or cleanup authority.
func VerifyIslandConsumedParamEntryV2(plan *allocplan.Plan, fn ir.IRFunc) error {
	if plan == nil {
		return fmt.Errorf("allocation lowering validation: missing consumed Island plan")
	}
	c := newIslandCallLifetimesV2(plan, &ir.IRProgram{Funcs: []ir.IRFunc{fn}})
	_, err := c.guardedConsumedChainEntryV2(fn)
	return err
}

func (c islandCallLifetimesV2) guardedConsumedChainEntryV2(
	fn ir.IRFunc) (*guardedConsumedChainV2, error) {
	refuse := func(reason string) (*guardedConsumedChainV2, error) {
		return nil, fmt.Errorf("allocation lowering validation: %s guarded entry %s", fn.Name, reason)
	}
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(c.descriptorPool); err != nil {
		return refuse("descriptor pool mismatch")
	}
	if err := allocplan.VerifyGuardedConsumeSourceRowsV2(c.guardedConsumeSourcesV2); err != nil {
		return refuse("checked caller source digest mismatch")
	}
	var proof *plir.IslandConsumedParamProofV2
	for _, source := range c.guardedConsumeSourcesV2 {
		if source.CallTarget != fn.Name {
			continue
		}
		if !source.ExplicitMemoryRuntimeV2 && source.NamedNestedIslandV12 == nil ||
			source.ParamProof == nil ||
			source.ParamIndex != source.ParamProof.ParamIndex ||
			source.SourceRootType != source.ParamProof.RootType ||
			source.RootDescriptor != source.ParamProof.RootDescriptor ||
			source.CalleeContractDigest != fn.ContractDigest || fn.ContractDigest == "" ||
			!fn.RequiresContractDigest || !fn.NativeIslandCapabilityV2 {
			return refuse("has no checked caller chain")
		}
		if proof != nil && !reflect.DeepEqual(*proof, *source.ParamProof) {
			return refuse("has different checked caller chains")
		}
		copy := plir.CloneIslandConsumedParamProofV2(*source.ParamProof)
		proof = &copy
	}
	if proof == nil {
		return refuse("has no checked caller chain")
	}
	descriptors :=
		make(map[string]releasecontract.ReleaseDescriptorV1, len(c.descriptorPool.Descriptors))
	for _, descriptor := range c.descriptorPool.Descriptors {
		if descriptor.ID == "" || descriptors[descriptor.ID].ID != "" {
			return refuse("descriptor identity is not unique")
		}
		descriptors[descriptor.ID] = descriptor
	}
	if err := plir.VerifyIslandConsumedParamProofV2(*proof, descriptors); err != nil {
		return refuse("checked descriptor ancestry mismatch")
	}
	rootLocal := fn.SourceValueBaseLocal + proof.RootOffset
	if fn.SourceValueBaseLocal < 0 || rootLocal < fn.SourceValueBaseLocal ||
		rootLocal+proof.RootSlots > fn.ParamSlots || fn.ParamSlots > fn.LocalSlots {
		return refuse("checked physical root range mismatch")
	}
	bindings := map[string]releasecontract.ReleaseBindingV1{}
	for _, binding := range c.plans[fn.Name].ReleaseBindings {
		if binding.ID == "" || bindings[binding.ID].ID != "" {
			return refuse("binding identity is not unique")
		}
		if err := releasecontract.ValidateReleaseBindingV1(binding, c.descriptorPool); err != nil {
			return refuse("binding digest mismatch")
		}
		bindings[binding.ID] = binding
	}
	chain := &guardedConsumedChainV2{proof: *proof, rootLocal: rootLocal}
	seen := map[string]bool{}
	for _, leaf := range proof.Leaves {
		binding, found := bindings[leaf.BindingID]
		if !found || binding.Digest != leaf.BindingDigest || binding.ValueID != leaf.ValueID ||
			binding.BirthID != leaf.BirthID || binding.TypeName != leaf.TypeName ||
			binding.DescriptorID != leaf.DescriptorID || binding.FunctionID != fn.Name ||
			binding.ValueID != "param:"+proof.RootName+"."+leaf.Path ||
			binding.BirthID != "entry:"+binding.ValueID {
			return refuse("checked leaf binding mismatch")
		}
		matches := 0
		var owner ir.IROwnedParam
		for _, param := range fn.OwnedParams {
			if param.ReleaseBinding.BindingID == binding.ID {
				owner, matches = param, matches+1
			}
		}
		if matches != 1 || seen[binding.ID] || owner.ReleaseBinding != (ir.IRReleaseBindingRefV1{
			BindingID: binding.ID, BindingDigest: binding.Digest, DescriptorID: binding.DescriptorID,
		}) || owner.GuardedRootDescriptor != proof.RootDescriptor ||
			owner.GuardedRootLocal != rootLocal || owner.GuardedParamIndex != proof.ParamIndex ||
			owner.Local != rootLocal+leaf.Offset || len(owner.Guards) != len(leaf.Guards) ||
			owner.Local < rootLocal || owner.Local+leaf.Slots > rootLocal+proof.RootSlots {
			return refuse("checked physical leaf mismatch")
		}
		for i, guard := range leaf.Guards {
			want := ir.IRIslandResultGuardV2{Kind: ir.IRIslandResultGuardKindV2(guard.Kind),
				Slot: guard.Offset, ExpectedOrdinal: guard.ExpectedOrdinal}
			if owner.Guards[i] != want {
				return refuse("checked ordered guard mismatch")
			}
		}
		leafDescriptor := descriptors[leaf.DescriptorID]
		switch owner.OwnershipDomain {
		case ir.IROwnershipDomainIsland:
			if leaf.TypeName != "island" || leaf.Slots != 1 ||
				leafDescriptor.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
				leafDescriptor.Action.Kind != releasecontract.ReleaseActionIsland ||
				owner.LayoutID != "layout:island:v1" ||
				owner.ReleaseKind != ir.IRReleaseKindIslandMappingV1 || owner.HasOwnerToken ||
				!c.islandBinding(fn.Name, owner.ReleaseBinding) {
				return refuse("Island entry mismatch")
			}
		case ir.IROwnershipDomainHeap:
			if !strings.HasPrefix(leaf.TypeName, "[]") || leaf.Slots != 2 ||
				leafDescriptor.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
				leafDescriptor.Action.Kind != releasecontract.ReleaseActionAllocation ||
				owner.LayoutID != "layout:owned-allocation:v2" ||
				owner.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 || !owner.HasOwnerToken ||
				owner.OwnerTokenLocal < rootLocal+proof.RootSlots || owner.OwnerTokenLocal >= fn.ParamSlots {
				return refuse("heap entry mismatch")
			}
		default:
			return refuse("domain mismatch")
		}
		seen[binding.ID] = true
		chain.owners = append(chain.owners, owner)
	}
	for _, binding := range bindings {
		if strings.HasPrefix(binding.ValueID, "param:"+proof.RootName+".") &&
			strings.HasPrefix(binding.BirthID, "entry:param:") && !seen[binding.ID] &&
			(binding.TypeName == "island" || strings.HasPrefix(binding.TypeName, "[]")) {
			return refuse("unguarded nested owned entry")
		}
	}
	for _, param := range fn.OwnedParams {
		if (len(param.
			Guards) != 0 || param.GuardedRootDescriptor != "") && !seen[param.ReleaseBinding.BindingID] {
			return refuse("has an unmatched guarded entry")
		}
	}
	for i, left := range chain.owners {
		endLeft := left.Local + 1
		if left.OwnershipDomain == ir.IROwnershipDomainHeap {
			endLeft++
		}
		for j := i + 1; j < len(chain.owners); j++ {
			right := chain.owners[j]
			endRight := right.Local + 1
			if right.OwnershipDomain == ir.IROwnershipDomainHeap {
				endRight++
			}
			if left.Local < endRight && right.Local < endLeft &&
				!guardedConsumedChainsExclusiveV2(proof.Leaves[i], proof.Leaves[j]) {
				return refuse("overlapping active entry leaves")
			}
			if left.HasOwnerToken && right.HasOwnerToken && left.OwnerTokenLocal == right.OwnerTokenLocal {
				return refuse("overlapping heap token lanes")
			}
		}
	}
	for _, instr := range fn.Instrs {
		if (instr.Kind == ir.IRStoreLocal || instr.Kind == ir.IRLocalAddr) &&
			instr.Local >= rootLocal && instr.Local < rootLocal+proof.RootSlots {
			return refuse("storage is mutable or addressable")
		}
		if instr.Kind == ir.IRStoreLocal || instr.Kind == ir.IRLocalAddr {
			for _, owner := range chain.owners {
				if owner.HasOwnerToken && instr.Local == owner.OwnerTokenLocal {
					return refuse("heap token lane is mutable or addressable")
				}
			}
		}
	}
	if err := chain.buildStatesV2(descriptors); err != nil {
		return refuse(err.Error())
	}
	return chain, nil
}

func guardedConsumedChainsExclusiveV2(left, right plir.IslandConsumedParamLeafProofV2) bool {
	for _, a := range left.Guards {
		for _, b := range right.Guards {
			if a.Kind == releasecontract.ReleaseGuardEnumTagEq && b.Kind == a.Kind &&
				a.Path == b.Path && a.Offset == b.Offset &&
				a.ExpectedOrdinal != b.ExpectedOrdinal {
				return true
			}
		}
	}
	return false
}
