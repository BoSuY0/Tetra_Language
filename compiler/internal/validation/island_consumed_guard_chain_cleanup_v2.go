package validation

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func (c islandCallLifetimesV2) guardedConsumedChainGroupV2(
	fn ir.IRFunc) (*guardedNestedParamGroupV2, error) {
	if !fn.ExplicitMemoryRuntimeV2 {
		return nil, fmt.Errorf(("allocation lowering validation: %s general guarded entry" +
			" lost explicit MemoryRuntimeV2 policy"), fn.Name)
	}
	chain, err := c.guardedConsumedChainEntryV2(fn)
	if err != nil {
		return nil, err
	}
	group := &guardedNestedParamGroupV2{
		rootLocal: chain.rootLocal, rootName: chain.proof.RootName,
		rootDescriptor: chain.proof.RootDescriptor, paramIndex: chain.proof.ParamIndex,
		optionalSlot: -1, enumSlot: -1, owners: chain.owners, chain: chain,
	}
	// Existing useful-view proofs retain their exact two-guard layout.
	if len(chain.owners) > 0 && len(chain.owners[0].Guards) == 2 &&
		chain.owners[0].Guards[0].Kind == ir.IRIslandResultOptionalPresentV2 &&
		chain.owners[0].Guards[1].Kind == ir.IRIslandResultEnumTagEqV2 {
		group.optionalSlot = chain.rootLocal + chain.owners[0].Guards[0].Slot
		group.enumSlot = chain.rootLocal + chain.owners[0].Guards[1].Slot
	}
	return group, nil
}

// Match every checked predicate in order. Every failed predicate skips the
// same adjacent drop/free pair; no label can enter after an earlier guard.
func (c islandCallLifetimesV2) guardedConsumedChainTerminalLoadV2(
	fn ir.IRFunc, index int, chain *guardedConsumedChainV2, owner ir.IROwnedParam,
) bool {
	if chain == nil || index < 0 || index+3 >= len(fn.Instrs) ||
		fn.Instrs[index].Kind != ir.IRLoadLocal || fn.Instrs[index].Local != owner.Local {
		return false
	}
	drop, free, end := fn.Instrs[index+1], fn.Instrs[index+2], fn.Instrs[index+3]
	if drop.Kind != ir.IRDropOwned || end.Kind != ir.IRLabel ||
		drop.ReleasePlan.BindingID != owner.ReleaseBinding.BindingID ||
		drop.ReleasePlan != free.ReleasePlan || drop.ReleasePlan.Role != "drop" ||
		!c.exactReleaseRef(fn.Name, drop.ReleasePlan) {
		return false
	}
	for at, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel && instr.Label == end.Label && at != index+3 {
			return false
		}
	}
	at := index
	for i := len(owner.Guards) - 1; i >= 0; i-- {
		guard := owner.Guards[i]
		width := 2
		if guard.Kind == ir.IRIslandResultEnumTagEqV2 {
			width = 4
		} else if guard.Kind != ir.IRIslandResultOptionalPresentV2 {
			return false
		}
		if at < width {
			return false
		}
		part := fn.Instrs[at-width : at]
		if part[0].Kind != ir.IRLoadLocal || part[0].Local != chain.rootLocal+guard.Slot ||
			part[width-1].Kind != ir.IRJmpIfZero || part[width-1].Label != end.Label {
			return false
		}
		if width == 4 && (part[1].Kind != ir.IRConstI32 || part[1].Imm != guard.ExpectedOrdinal ||
			part[2].Kind != ir.IRCmpEqI32) {
			return false
		}
		at -= width
	}
	if owner.OwnershipDomain == ir.IROwnershipDomainIsland {
		return free.Kind == ir.IRIslandFree &&
			drop.ReleasePlan.DescriptorAction == string(releasecontract.ReleaseActionIsland) &&
			!drop.HasOwnerToken && !free.HasOwnerToken
	}
	return owner.OwnershipDomain == ir.IROwnershipDomainHeap &&
		free.Kind == ir.IRReleaseAllocation &&
		drop.ReleasePlan.DescriptorAction == string(releasecontract.ReleaseActionAllocation) &&
		drop.HasOwnerToken && free.HasOwnerToken &&
		drop.OwnerTokenLocal == owner.OwnerTokenLocal && free.OwnerTokenLocal == owner.OwnerTokenLocal
}

func (group *guardedNestedParamGroupV2) legacyViewGuardsV2() bool {
	for _, owner := range group.owners {
		if len(owner.Guards) != 2 || owner.Guards[0].Kind != ir.IRIslandResultOptionalPresentV2 ||
			owner.Guards[1].Kind != ir.IRIslandResultEnumTagEqV2 ||
			owner.GuardedRootLocal+owner.Guards[0].Slot != group.optionalSlot ||
			owner.GuardedRootLocal+owner.Guards[1].Slot != group.enumSlot ||
			owner.Guards[1].ExpectedOrdinal < 0 || owner.Guards[1].ExpectedOrdinal > 1 {
			return false
		}
	}
	return len(group.owners) != 0
}
