package validation

import (
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func (c islandCallLifetimesV2) namedNestedIslandCallerLeafV12(
	caller string,
	source allocplan.GuardedConsumeSourceV2,
	chain *guardedConsumedChainV2,
	owner ir.IROwnedParam,
	bindingID string,
) bool {
	fact := source.NamedNestedIslandV12
	if fact == nil || chain == nil || bindingID != fact.BindingID ||
		owner.OwnershipDomain != ir.IROwnershipDomainIsland {
		return false
	}
	leaves := 0
	for _, leaf := range chain.proof.Leaves {
		if leaf.BindingID != owner.ReleaseBinding.BindingID {
			continue
		}
		if leaf.Path != fact.LeafPath || leaf.TypeName != fact.TypeName ||
			leaf.DescriptorID != fact.DescriptorID {
			return false
		}
		leaves++
	}
	bindings := 0
	for _, binding := range c.plans[caller].ReleaseBindings {
		if binding.ID != bindingID {
			continue
		}
		if binding.FunctionID != caller || binding.Digest != fact.BindingDigest ||
			binding.ValueID != fact.ValueID || binding.BirthID != fact.BirthID ||
			binding.TypeName != fact.TypeName || binding.DescriptorID != fact.DescriptorID ||
			len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 ||
			releasecontract.ValidateReleaseBindingV1(binding, c.descriptorPool) != nil {
			return false
		}
		bindings++
	}
	releases := 0
	for _, release := range c.plans[caller].Releases {
		if release.BindingID == bindingID && release.Role == "consume" &&
			release.ActionSource == source.CallSource &&
			release.DescriptorID == fact.DescriptorID &&
			release.DescriptorAction.Kind == releasecontract.ReleaseActionIsland {
			releases++
		}
	}
	return leaves == 1 && bindings == 1 && releases == 1
}
