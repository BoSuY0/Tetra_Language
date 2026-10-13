package validation

import (
	"fmt"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// The useful-view callee has a separate physical proof. Inactive arms cannot
// load an owner or view: both root tests branch past the entire active body.
func (c islandCallLifetimesV2) guardedViewPhysicalReadsV2(
	fn ir.IRFunc, group *guardedNestedParamGroupV2,
) (map[int]bool, error) {
	allowed := map[int]bool{}
	makeIndex := -1
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRIslandMakeSliceU8 {
			continue
		}
		if makeIndex >= 0 {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s has multiple guarded view makes",
				fn.Name,
			)
		}
		makeIndex = index
	}
	if makeIndex < 0 {
		return allowed, nil
	}
	refuse := func(reason string) (map[int]bool, error) {
		return nil, fmt.Errorf("allocation lowering validation: %s guarded view %s", fn.Name, reason)
	}
	if group == nil || makeIndex < 10 || makeIndex+5 >= len(fn.Instrs) {
		return refuse("has no checked guarded entry")
	}
	var island ir.IROwnedParam
	var heap ir.IROwnedParam
	islandCount, heapCount := 0, 0
	for _, owner := range group.owners {
		if owner.OwnershipDomain == ir.IROwnershipDomainIsland {
			island, islandCount = owner, islandCount+1
		} else if owner.OwnershipDomain == ir.IROwnershipDomainHeap {
			heap, heapCount = owner, heapCount+1
		}
	}
	if islandCount != 1 || heapCount > 1 {
		return refuse("has no unique Island/heap leaves")
	}
	ownerCopy := makeIndex - 4
	if ownerCopy < 6 {
		return refuse("owner copy has no guard")
	}
	copyGuard := fn.Instrs[ownerCopy-6 : ownerCopy]
	ordinal := island.Guards[1].ExpectedOrdinal
	if copyGuard[0].Kind != ir.IRLoadLocal || copyGuard[0].Local != group.optionalSlot ||
		copyGuard[1].Kind != ir.IRJmpIfZero ||
		copyGuard[2].Kind != ir.IRLoadLocal || copyGuard[2].Local != group.enumSlot ||
		copyGuard[3].Kind != ir.IRConstI32 || copyGuard[3].Imm != ordinal ||
		copyGuard[4].Kind != ir.IRCmpEqI32 || copyGuard[5].Kind != ir.IRJmpIfZero ||
		fn.Instrs[ownerCopy].Kind != ir.IRLoadLocal || fn.Instrs[ownerCopy].Local != island.Local ||
		fn.Instrs[ownerCopy+1].Kind != ir.IRStoreLocal {
		return refuse("reads owner before exact optional and arm guards")
	}
	ownerAlias := fn.Instrs[ownerCopy+1].Local
	viewLength := fn.Instrs[makeIndex+1].Local
	viewBase := fn.Instrs[makeIndex+2].Local
	token := fn.Instrs[makeIndex+4].Local
	if ownerAlias < fn.ParamSlots || ownerAlias >= fn.LocalSlots ||
		viewBase < fn.ParamSlots || viewBase+1 >= fn.LocalSlots ||
		viewLength != viewBase+1 || token < fn.ParamSlots || token >= fn.LocalSlots ||
		ownerAlias == viewBase || ownerAlias == viewLength || ownerAlias == token ||
		token == viewBase || token == viewLength ||
		fn.Instrs[makeIndex-2].Kind != ir.IRLoadLocal ||
		fn.Instrs[makeIndex-2].Local != ownerAlias ||
		fn.Instrs[makeIndex-1].Kind != ir.IRConstI32 ||
		fn.Instrs[makeIndex-1].Imm < 1 ||
		fn.Instrs[makeIndex+1].Kind != ir.IRStoreLocal ||
		fn.Instrs[makeIndex+2].Kind != ir.IRStoreLocal ||
		fn.Instrs[makeIndex+3].Kind != ir.IRLoadLocal ||
		fn.Instrs[makeIndex+3].Local != island.Local ||
		fn.Instrs[makeIndex+4].Kind != ir.IRStoreLocal {
		return refuse("owner, slice, or token origin changed")
	}
	allocations := 0
	for _, allocation := range c.plans[fn.Name].Allocations {
		if allocation.ID != fn.Instrs[makeIndex].Name {
			continue
		}
		if allocation.Builtin != "core.island_make_u8" ||
			allocation.Source != frontend.FormatPos(fn.Instrs[makeIndex].Pos) ||
			allocation.ActualLoweringStorage != allocplan.StorageExplicitIsland {
			return refuse("allocation site changed")
		}
		allocations++
	}
	if allocations != 1 {
		return refuse("has no unique checked allocation site")
	}
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRLabel {
			continue
		}
		if _, exists := labels[instr.Label]; exists {
			return refuse("repeats a branch label")
		}
		labels[instr.Label] = index
	}
	readStart := makeIndex + 5
	write := false
	if readStart+4 < len(fn.Instrs) && fn.Instrs[readStart+4].Kind == ir.IRIndexStoreU8 {
		part := fn.Instrs[readStart : readStart+5]
		if part[0].Kind != ir.IRLoadLocal || part[0].Local != viewBase ||
			part[1].Kind != ir.IRLoadLocal || part[1].Local != viewLength ||
			part[2].Kind != ir.IRConstI32 || part[2].Imm != 0 ||
			part[3].Kind != ir.IRConstI32 || part[3].Imm < 0 || part[3].Imm > 255 {
			return refuse("write has wrong view or index")
		}
		write, readStart = true, readStart+5
	}
	if readStart+4 > len(fn.Instrs) {
		return refuse("read is missing")
	}
	read := fn.Instrs[readStart : readStart+4]
	if read[0].Kind != ir.IRLoadLocal || read[0].Local != viewBase ||
		read[1].Kind != ir.IRLoadLocal || read[1].Local != viewLength ||
		read[2].Kind != ir.IRConstI32 || read[2].Imm != 0 ||
		read[3].Kind != ir.IRIndexLoadU8 && read[3].Kind != ir.IRIndexLoadU8Unchecked {
		return refuse("read has wrong view or index")
	}
	bodyEnd := readStart + 4
	guardStart := bodyEnd
	if heapCount == 1 {
		if bodyEnd+10 > len(fn.Instrs) ||
			!c.guardedNestedParamTerminalLoadV2(fn, bodyEnd+6, group, heap) {
			return refuse("heap sibling lacks its exact guarded terminal")
		}
		guardStart += 10
	}
	if guardStart+17 > len(fn.Instrs) {
		return refuse("cleanup is missing")
	}
	part := fn.Instrs[guardStart : guardStart+16]
	if part[0].Kind != ir.IRLoadLocal || part[0].Local != group.optionalSlot ||
		part[1].Kind != ir.IRJmpIfZero ||
		part[2].Kind != ir.IRLoadLocal || part[2].Local != group.enumSlot ||
		part[3].Kind != ir.IRConstI32 || part[3].Imm != ordinal ||
		part[4].Kind != ir.IRCmpEqI32 || part[5].Kind != ir.IRJmpIfZero ||
		part[6].Kind != ir.IRConstI32 || part[6].Imm != 0 ||
		part[7].Kind != ir.IRStoreLocal || part[7].Local != token ||
		part[8].Kind != ir.IRConstI32 || part[8].Imm != 0 ||
		part[9].Kind != ir.IRStoreLocal || part[9].Local != viewBase ||
		part[10].Kind != ir.IRConstI32 || part[10].Imm != 0 ||
		part[11].Kind != ir.IRStoreLocal || part[11].Local != viewLength ||
		part[12].Kind != ir.IRLoadLocal || part[12].Local != island.Local ||
		part[13].Kind != ir.IRDropOwned ||
		part[13].ReleasePlan.BindingID != island.ReleaseBinding.BindingID ||
		part[13].ReleasePlan.Role != "drop" ||
		part[13].ReleasePlan.DescriptorAction != string(releasecontract.ReleaseActionIsland) ||
		!c.exactReleaseRef(fn.Name, part[13].ReleasePlan) ||
		part[14].Kind != ir.IRIslandFree || part[14].ReleasePlan != part[13].ReleasePlan ||
		part[15].Kind != ir.IRLabel || part[1].Label != part[15].Label ||
		part[5].Label != part[15].Label ||
		fn.Instrs[guardStart+16].Kind != ir.IRReturn {
		return refuse("cleanup does not clear the matched view before one Drop/Free")
	}
	other, otherFound := labels[copyGuard[5].Label]
	none, noneFound := labels[copyGuard[1].Label]
	if !otherFound || !noneFound || other <= guardStart+16 || none <= other ||
		labels[part[15].Label] != guardStart+15 {
		return refuse("inactive arm can enter active view body")
	}
	allowed[ownerCopy] = true
	allowed[makeIndex+3] = true
	allowed[guardStart+12] = true
	initialZero := 0
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, found := labels[instr.Label]
			if !found || target > ownerCopy && target < guardStart+16 &&
				!(target == guardStart+15 && (index == guardStart+1 || index == guardStart+5)) &&
				!(heapCount == 1 && target == bodyEnd+9 &&
					(index == bodyEnd+1 || index == bodyEnd+5)) {
				return refuse("branch bypasses guarded view cleanup")
			}
		}
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == island.Local || instr.Local == ownerAlias ||
				instr.Local == viewBase || instr.Local == viewLength || instr.Local == token) {
			return refuse("guarded storage address escapes")
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == ownerAlias && index != ownerCopy+1 {
			return refuse("owner alias was replaced")
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == ownerAlias && index != makeIndex-2 {
			return refuse("owner alias was reused")
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == token {
			return refuse("view token was read")
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == token {
			if index == makeIndex+4 || index == guardStart+7 {
				continue
			}
			if index > 0 && index < ownerCopy-6 &&
				fn.Instrs[index-1].Kind == ir.IRConstI32 && fn.Instrs[index-1].Imm == 0 {
				initialZero++
				continue
			}
			return refuse("view token was replaced")
		}
		if instr.Kind == ir.IRStoreLocal &&
			(instr.Local == viewBase || instr.Local == viewLength) &&
			index != makeIndex+1 && index != makeIndex+2 &&
			index != guardStart+9 && index != guardStart+11 {
			return refuse("view fields were replaced")
		}
		if instr.Kind == ir.IRLoadLocal &&
			(instr.Local == viewBase || instr.Local == viewLength) &&
			index != readStart && index != readStart+1 &&
			!(write && (index == makeIndex+5 || index == makeIndex+6)) {
			return refuse("stale or inactive view was read")
		}
		if instr.Kind == ir.IRIndexStoreU8 && (!write || index != makeIndex+9) {
			return refuse("unexpected view write")
		}
		if (instr.Kind == ir.IRIndexLoadU8 || instr.Kind == ir.IRIndexLoadU8Unchecked) &&
			index != readStart+3 {
			return refuse("unexpected view read")
		}
	}
	if initialZero != 1 {
		return refuse("view token has no unique initial zero")
	}
	return allowed, nil
}
