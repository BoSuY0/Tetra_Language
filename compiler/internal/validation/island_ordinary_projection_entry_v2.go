package validation

import (
	"reflect"
	"strings"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// A field named value does not make a struct entry optional. This exact branch
// proves a two-capability projection frame, its guard-free descriptor ancestry,
// sibling cleanup and returned capability. It cannot admit a discriminator slot.
func (c islandCallLifetimesV2) ordinaryIslandProjectionEntryV2(
	fn ir.IRFunc, candidate releasecontract.ReleaseBindingV1,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.NativeIslandCapabilityV2 ||
		!fn.RequiresContractDigest || fn.ContractDigest == "" || fn.RequiresMemDomain ||
		fn.SourceValueBaseLocal != 0 || fn.ParamSlots != 2 || fn.LocalSlots != 2 ||
		fn.ReturnSlots != 1 || len(fn.OwnedParams) != 2 || len(fn.Instrs) != 5 ||
		c.hasExplicitConsumedChainV2(fn.Name) {
		return false
	}
	plan := c.plans[fn.Name]
	if len(plan.ReleaseBindings) != 2 ||
		releasecontract.ValidateReleaseDescriptorPoolV1(c.descriptorPool) != nil {
		return false
	}
	bindings := make(map[string]releasecontract.ReleaseBindingV1, 2)
	for _, binding := range plan.ReleaseBindings {
		if binding.FunctionID != fn.Name || binding.TypeName != "island" ||
			binding.BirthID != "entry:"+binding.ValueID ||
			len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 ||
			bindings[binding.ID].ID != "" ||
			releasecontract.ValidateReleaseBindingV1(binding, c.descriptorPool) != nil {
			return false
		}
		bindings[binding.ID] = binding
	}
	if !reflect.DeepEqual(bindings[candidate.ID], candidate) {
		return false
	}
	var owners [2]ir.IROwnedParam
	var present [2]bool
	var paths [2]string
	rootName := ""
	for _, owner := range fn.OwnedParams {
		if owner.Local < 0 || owner.Local >= 2 || present[owner.Local] ||
			owner.LayoutID != "layout:island:v1" ||
			owner.OwnershipDomain != ir.IROwnershipDomainIsland ||
			owner.ReleaseKind != ir.IRReleaseKindIslandMappingV1 || owner.HasOwnerToken ||
			len(owner.Guards) != 0 || owner.GuardedRootDescriptor != "" ||
			owner.GuardedRootLocal != 0 || owner.GuardedParamIndex != 0 ||
			!c.islandBinding(fn.Name, owner.ReleaseBinding) {
			return false
		}
		binding, found := bindings[owner.ReleaseBinding.BindingID]
		if !found {
			return false
		}
		prefix := "binding:" + fn.Name + ":param:0:"
		if !strings.HasPrefix(binding.ID, prefix) {
			return false
		}
		path := strings.TrimPrefix(binding.ID, prefix)
		value, found := strings.CutPrefix(binding.ValueID, "param:")
		name, tail, split := strings.Cut(value, ".")
		if !found || !split || name == "" || tail != path ||
			rootName != "" && rootName != name {
			return false
		}
		rootName = name
		paths[owner.Local] = path
		owners[owner.Local] = owner
		present[owner.Local] = true
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1)
	for _, descriptor := range c.descriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	matches := 0
	for _, descriptor := range c.descriptorPool.Descriptors {
		if descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct {
			continue
		}
		leaves, valid := ordinaryIslandStructLeavesV2(descriptors, descriptor.ID, "", 0)
		if valid && len(leaves) == 2 &&
			leaves[0].path == paths[0] && leaves[1].path == paths[1] &&
			leaves[0].descriptor == owners[0].ReleaseBinding.DescriptorID &&
			leaves[1].descriptor == owners[1].ReleaseBinding.DescriptorID {
			matches++
		}
	}
	if matches != 1 {
		return false
	}
	code := fn.Instrs
	returned, dropped := code[0].Local, code[1].Local
	if code[0].Kind != ir.IRLoadLocal || code[1].Kind != ir.IRLoadLocal ||
		returned < 0 || returned >= 2 || dropped < 0 || dropped >= 2 || returned == dropped ||
		code[2].Kind != ir.IRDropOwned || code[3].Kind != ir.IRIslandFree ||
		code[2].ReleasePlan != code[3].ReleasePlan || code[2].HasOwnerToken ||
		code[3].HasOwnerToken || code[2].ReleasePlan.BindingID !=
		owners[dropped].ReleaseBinding.BindingID ||
		c.validateDrop(fn, code[2], islandParamTag(dropped)) != nil ||
		code[4].Kind != ir.IRReturn || len(code[4].IslandResultPlansV2) != 1 {
		return false
	}
	result := code[4].IslandResultPlansV2[0]
	return result.Slot == 0 && result.StatusSlot == 0 && len(result.Guards) == 0 &&
		result.Plan == code[4].ReleaseTransferPlan &&
		result.Plan.BindingID == owners[returned].ReleaseBinding.BindingID &&
		c.islandRef(fn.Name, result.Plan, "transfer", code[4].Pos)
}

type ordinaryIslandStructLeafV2 struct {
	path, descriptor string
}

func ordinaryIslandStructLeavesV2(
	descriptors map[string]releasecontract.ReleaseDescriptorV1, id, path string, depth int,
) ([]ordinaryIslandStructLeafV2, bool) {
	if depth > len(descriptors) {
		return nil, false
	}
	descriptor, found := descriptors[id]
	if !found || len(descriptor.Guards) != 0 || !descriptor.EarlyReleaseSafe ||
		descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned {
		return nil, false
	}
	if descriptor.Layout.Kind == releasecontract.ReleaseLayoutIsland {
		if descriptor.Action.Kind != releasecontract.ReleaseActionIsland ||
			len(descriptor.Children) != 0 {
			return nil, false
		}
		return []ordinaryIslandStructLeafV2{{path: path, descriptor: id}}, true
	}
	if descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		int(descriptor.Layout.Arity) != len(descriptor.Children) {
		return nil, false
	}
	var leaves []ordinaryIslandStructLeafV2
	// Descriptor children use reverse release order. Reconstruct physical field order.
	for index := len(descriptor.Children) - 1; index >= 0; index-- {
		child := descriptor.Children[index]
		if child.TypeParamIndex != nil || child.Repeat != nil || len(child.Guards) != 0 ||
			child.Path == "" || strings.ContainsAny(child.Path, ".$[]") {
			return nil, false
		}
		childPath := child.Path
		if path != "" {
			childPath = path + "." + childPath
		}
		part, valid := ordinaryIslandStructLeavesV2(descriptors, child.DescriptorID, childPath, depth+1)
		if !valid {
			return nil, false
		}
		leaves = append(leaves, part...)
	}
	return leaves, true
}
