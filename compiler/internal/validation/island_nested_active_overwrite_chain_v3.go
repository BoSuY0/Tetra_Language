package validation

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

// A second direct overwrite may use the first target as its old owner. This
// chain is reconstructed from the checked release plan and the actual IR. It
// is not a new source of release authority or a replacement for the V2 walk.
type nestedIslandActiveChainV3 struct {
	firstStore, secondStore                int
	firstSource, firstOld, firstTarget     string
	secondSource, secondOld, secondTarget  string
	firstScratch, secondScratch, rootLocal int
	firstBirth, secondBirth, oldBirth      int
	heldOrdinal                            int32
}

// Count checked staged Island moves from the plan, independently of the IR
// annotations. Removing a physical produce marker must not turn a two-step
// source plan into a one-step path through the older validator.
func (c islandCallLifetimesV2) nestedIslandActivePlanMoveCountV3(function string) int {
	return nestedIslandActivePlanMoveCountInFunctionV3(c.plans[function])
}

func nestedIslandActivePlanMoveCountInFunctionV3(plan allocplan.FunctionPlan) int {
	bindings := make(map[string]releasecontract.ReleaseBindingV1, len(plan.ReleaseBindings))
	for _, binding := range plan.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	count := 0
	for _, release := range plan.Releases {
		binding := bindings[release.BindingID]
		if release.Role == plir.ReleaseUseTransfer && binding.TypeName == "island" &&
			strings.Contains(binding.ValueID, "$overwrite") {
			count++
		}
	}
	return count
}

func hasNestedIslandActiveChainPlanV3(plan *allocplan.Plan) bool {
	if plan == nil {
		return false
	}
	for _, function := range plan.Functions {
		if nestedIslandActivePlanMoveCountInFunctionV3(function) >= 2 {
			return true
		}
	}
	return false
}

func (c islandCallLifetimesV2) nestedIslandActiveChainV3(
	fn ir.IRFunc,
) (nestedIslandActiveChainV3, bool, error) {
	var chain nestedIslandActiveChainV3
	var stores []int
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRStoreLocal ||
			instr.ReleaseProducePlan.DescriptorAction != nestedIslandActiveActionV2 {
			continue
		}
		if index == 0 || fn.Instrs[index-1].Kind != ir.IRLoadLocal ||
			fn.Instrs[index-1].ReleaseTransferPlan.DescriptorAction != nestedIslandActiveActionV2 {
			return chain, false, fmt.Errorf(
				"allocation lowering validation: %s unpaired nested Island active produce",
				fn.Name,
			)
		}
		stores = append(stores, index)
	}
	if len(stores) < 2 {
		return chain, false, nil
	}
	if len(stores) != 2 {
		return chain, false, fmt.Errorf(
			"allocation lowering validation: %s unsupported nested Island active generation count %d",
			fn.Name,
			len(stores)+1,
		)
	}
	first, valid := c.nestedIslandActiveTransferSiteV2(fn, stores[0])
	if !valid {
		return chain, false, fmt.Errorf(
			"allocation lowering validation: %s first nested Island generation lacks V2 proof",
			fn.Name,
		)
	}
	second, valid := c.nestedIslandActiveSecondSiteV3(fn, stores[1], stores[0], first)
	if !valid {
		return chain, false, fmt.Errorf(
			"allocation lowering validation: %s second nested Island generation lacks source and physical "+
				"proof",
			fn.Name,
		)
	}
	firstOld, oldOK := c.nestedIslandActiveBindingV3(fn.Name, first.oldID)
	firstTarget, targetOK := c.nestedIslandActiveBindingV3(fn.Name, first.targetID)
	secondTarget, nextOK := c.nestedIslandActiveBindingV3(fn.Name, second.targetID)
	if !oldOK || !targetOK || !nextOK || second.oldID != first.targetID ||
		firstOld.ValueID != firstTarget.ValueID || firstTarget.ValueID != secondTarget.ValueID ||
		firstOld.DescriptorID != firstTarget.DescriptorID ||
		firstTarget.DescriptorID != secondTarget.DescriptorID ||
		first.sourceID == second.sourceID || first.oldID == second.targetID ||
		first.targetID == second.targetID || stores[0]+10 >= stores[1]-5 ||
		fn.Instrs[stores[0]].Local != fn.Instrs[stores[1]].Local ||
		first.sourceLocal == second.sourceLocal ||
		first.sourceLocal == fn.Instrs[stores[0]].Local ||
		second.sourceLocal == fn.Instrs[stores[1]].Local {
		return chain, false, fmt.Errorf(
			"allocation lowering validation: %s nested Island generation chain is discontinuous",
			fn.Name,
		)
	}
	held, ok := c.nestedIslandActiveHeldOrdinalV2(firstOld.DescriptorID)
	if !ok {
		return chain, false, fmt.Errorf(
			"allocation lowering validation: %s nested Island generation descriptor is not unique",
			fn.Name,
		)
	}
	chain = nestedIslandActiveChainV3{
		firstStore: stores[0], secondStore: stores[1],
		firstSource: first.sourceID, firstOld: first.oldID, firstTarget: first.targetID,
		secondSource: second.sourceID, secondOld: second.oldID, secondTarget: second.targetID,
		firstScratch: first.sourceLocal, secondScratch: second.sourceLocal,
		rootLocal: fn.Instrs[stores[0]].Local, heldOrdinal: held,
	}
	if !c.nestedIslandActiveChainPhysicalV3(fn, &chain) ||
		!nestedIslandActiveChainCFGV3(fn, chain) {
		return nestedIslandActiveChainV3{}, false, fmt.Errorf(
			"allocation lowering validation: %s nested Island generation chain has an invalid physical path",
			fn.Name,
		)
	}
	return chain, true, nil
}

func (c islandCallLifetimesV2) nestedIslandActiveBindingV3(
	function, id string,
) (releasecontract.ReleaseBindingV1, bool) {
	for _, binding := range c.plans[function].ReleaseBindings {
		if binding.ID == id && binding.TypeName == "island" {
			return binding, true
		}
	}
	return releasecontract.ReleaseBindingV1{}, false
}

func (c islandCallLifetimesV2) nestedIslandActiveSecondSiteV3(
	fn ir.IRFunc, storeIndex, firstStore int, first nestedIslandActiveTransferSiteV2,
) (nestedIslandActiveTransferSiteV2, bool) {
	var site nestedIslandActiveTransferSiteV2
	if storeIndex < 5 || storeIndex+10 >= len(fn.Instrs) || firstStore+10 >= storeIndex-5 {
		return site, false
	}
	store := fn.Instrs[storeIndex]
	load := fn.Instrs[storeIndex-1]
	label := fn.Instrs[storeIndex-2]
	free := fn.Instrs[storeIndex-3]
	drop := fn.Instrs[storeIndex-4]
	oldLoad := fn.Instrs[storeIndex-5]
	if store.Kind != ir.IRStoreLocal || load.Kind != ir.IRLoadLocal ||
		label.Kind != ir.IRLabel || free.Kind != ir.IRIslandFree ||
		drop.Kind != ir.IRDropOwned || oldLoad.Kind != ir.IRLoadLocal ||
		oldLoad.Local != store.Local || store.Local != fn.Instrs[firstStore].Local ||
		load.Local == store.Local || load.Local == first.sourceLocal ||
		load.HasOwnerToken || store.HasOwnerToken ||
		load.Pos != store.Pos || drop.Pos != store.Pos || free.Pos != store.Pos ||
		drop.ReleasePlan != free.ReleasePlan ||
		!c.islandRef(fn.Name, load.ReleaseTransferPlan, string(plir.ReleaseUseTransfer), load.Pos) ||
		!c.islandRef(fn.Name, store.ReleaseProducePlan, string(plir.ReleaseUseProduce), store.Pos) ||
		!c.islandRef(fn.Name, free.ReleasePlan, string(plir.ReleaseUseDrop), free.Pos) {
		return site, false
	}
	from, to, old := load.ReleaseTransferPlan, store.ReleaseProducePlan, free.ReleasePlan
	if old.BindingID != first.targetID ||
		from.ActionID != to.ActionID || from.ActionSource != to.ActionSource ||
		from.ActionSource != old.ActionSource ||
		from.ActionID == fn.Instrs[firstStore].ReleaseProducePlan.ActionID ||
		from.BindingID == to.BindingID || from.BindingID == old.BindingID ||
		to.BindingID == old.BindingID ||
		from.DescriptorID != to.DescriptorID || from.DescriptorID != old.DescriptorID ||
		from.PlanID == to.PlanID || from.PlanID == old.PlanID || to.PlanID == old.PlanID {
		return site, false
	}
	source, sourceOK := c.nestedIslandActiveBindingV3(fn.Name, from.BindingID)
	target, targetOK := c.nestedIslandActiveBindingV3(fn.Name, to.BindingID)
	previous, previousOK := c.nestedIslandActiveBindingV3(fn.Name, old.BindingID)
	if !sourceOK || !targetOK || !previousOK ||
		target.ValueID != previous.ValueID ||
		!nestedIslandActiveSourceValueIDV2(source.ValueID, target.ValueID) ||
		target.BirthID != to.ActionID+":output:0" ||
		source.DescriptorID != previous.DescriptorID ||
		target.DescriptorID != previous.DescriptorID ||
		previous.BirthID != fn.Instrs[firstStore].ReleaseProducePlan.ActionID+":output:0" {
		return site, false
	}
	sourceBirth, sourceStores := -1, 0
	for index, instr := range fn.Instrs {
		if instr.ReleaseTransferPlan.PlanID == from.PlanID && index != storeIndex-1 ||
			instr.ReleaseProducePlan.PlanID == to.PlanID && index != storeIndex {
			return site, false
		}
		if index <= firstStore+10 || index >= storeIndex-4 {
			continue
		}
		if instr.Kind == ir.IRIslandNew && instr.ReleasePlan.BindingID == source.ID {
			if sourceBirth >= 0 ||
				!c.islandRef(fn.Name, instr.ReleasePlan, string(plir.ReleaseUseProduce), instr.Pos) {
				return site, false
			}
			sourceBirth = index
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == load.Local && sourceBirth >= 0 {
			sourceStores++
		}
		if instr.Kind == ir.IRLocalAddr && (instr.Local == load.Local || instr.Local == store.Local) {
			return site, false
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == load.Local && sourceBirth >= 0 {
			return site, false
		}
	}
	if sourceBirth < 0 || sourceStores != 1 ||
		source.BirthID != fn.Instrs[sourceBirth].ReleasePlan.ActionID+":output:0" {
		return site, false
	}
	for index := firstStore + 11; index < storeIndex-5; index++ {
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRLoadLocal && instr.Local == store.Local {
			return site, false
		}
	}
	return nestedIslandActiveTransferSiteV2{
		sourceLocal: load.Local, sourceID: from.BindingID,
		oldID: old.BindingID, targetID: to.BindingID,
	}, true
}

func (c islandCallLifetimesV2) nestedIslandActiveChainPhysicalV3(
	fn ir.IRFunc,
	chain *nestedIslandActiveChainV3,
) bool {
	if chain == nil || chain.rootLocal < 1 || chain.rootLocal+1 >= fn.LocalSlots ||
		chain.firstScratch < 1 || chain.firstScratch+1 >= fn.LocalSlots ||
		chain.secondScratch < 1 || chain.secondScratch+1 >= fn.LocalSlots {
		return false
	}
	for _, left := range []int{chain.rootLocal, chain.firstScratch, chain.secondScratch} {
		for _, right := range []int{chain.rootLocal, chain.firstScratch, chain.secondScratch} {
			if left != right && left-1 <= right+1 && right-1 <= left+1 {
				return false
			}
		}
	}
	for _, site := range []struct{ store, scratch int }{
		{chain.firstStore, chain.firstScratch}, {chain.secondStore, chain.secondScratch},
	} {
		if !nestedIslandActiveMoveStoresV3(fn, site.store, chain.rootLocal, site.scratch) ||
			!c.nestedIslandActiveGuardV3(fn, site.store, chain.rootLocal, chain.heldOrdinal) {
			return false
		}
	}
	for _, store := range []int{chain.firstStore, chain.secondStore} {
		ref := fn.Instrs[store-4].ReleasePlan
		if ref.PlanID == "" {
			return false
		}
		for index, instr := range fn.Instrs {
			if instr.ReleasePlan.PlanID == ref.PlanID &&
				index != store-4 && index != store-3 {
				return false
			}
		}
	}
	oldBirth, firstBirth, secondBirth := -1, -1, -1
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRIslandNew {
			continue
		}
		switch instr.ReleasePlan.BindingID {
		case chain.firstOld:
			if oldBirth >= 0 ||
				!c.islandRef(fn.Name, instr.ReleasePlan, string(plir.ReleaseUseProduce), instr.Pos) {
				return false
			}
			oldBirth = index
		case chain.firstSource:
			if firstBirth >= 0 ||
				!c.islandRef(fn.Name, instr.ReleasePlan, string(plir.ReleaseUseProduce), instr.Pos) {
				return false
			}
			firstBirth = index
		case chain.secondSource:
			if secondBirth >= 0 ||
				!c.islandRef(fn.Name, instr.ReleasePlan, string(plir.ReleaseUseProduce), instr.Pos) {
				return false
			}
			secondBirth = index
		default:
			return false
		}
	}
	if oldBirth < 4 || oldBirth+5 != firstBirth-4 ||
		firstBirth+5 != chain.firstStore-11 ||
		chain.firstStore+11 != secondBirth-4 ||
		secondBirth+5 != chain.secondStore-11 {
		return false
	}
	chain.oldBirth, chain.firstBirth, chain.secondBirth = oldBirth, firstBirth, secondBirth
	for _, generation := range []struct {
		birth, base int
		binding     string
	}{
		{oldBirth, chain.rootLocal, chain.firstOld},
		{firstBirth, chain.firstScratch, chain.firstSource},
		{secondBirth, chain.secondScratch, chain.secondSource},
	} {
		if !c.nestedIslandActiveConstructorV3(fn, generation.birth, generation.base,
			generation.binding, chain.heldOrdinal) {
			return false
		}
	}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLocalAddr {
			for _, base := range []int{chain.rootLocal, chain.firstScratch, chain.secondScratch} {
				if instr.Local >= base-1 && instr.Local <= base+1 {
					return false
				}
			}
		}
		if index > oldBirth+4 && index < chain.firstStore &&
			instr.Kind == ir.IRStoreLocal &&
			instr.Local >= chain.rootLocal-1 && instr.Local <= chain.rootLocal+1 {
			return false
		}
		if index > chain.firstStore+10 &&
			(instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal) &&
			instr.Local >= chain.firstScratch-1 && instr.Local <= chain.firstScratch+1 {
			return false
		}
		if index > chain.firstStore+10 && index < chain.secondStore &&
			instr.Kind == ir.IRStoreLocal &&
			instr.Local >= chain.rootLocal-1 && instr.Local <= chain.rootLocal+1 {
			return false
		}
		if index > chain.secondStore+10 && instr.Kind == ir.IRStoreLocal &&
			instr.Local >= chain.rootLocal-1 && instr.Local <= chain.rootLocal+1 {
			return false
		}
		if index > chain.secondStore+10 &&
			(instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal ||
				instr.Kind == ir.IRLocalAddr) &&
			instr.Local >= chain.secondScratch-1 && instr.Local <= chain.secondScratch+1 {
			return false
		}
	}
	return true
}

func (c islandCallLifetimesV2) nestedIslandActiveConstructorV3(
	fn ir.IRFunc, birth, base int, binding string, heldOrdinal int32,
) bool {
	if birth < 4 || birth+4 >= len(fn.Instrs) || base < 1 || base+1 >= fn.LocalSlots {
		return false
	}
	tag, size := fn.Instrs[birth-4], fn.Instrs[birth-3]
	storeSize, loadSize := fn.Instrs[birth-2], fn.Instrs[birth-1]
	newIsland, present := fn.Instrs[birth], fn.Instrs[birth+1]
	storePresent, storeCapability, storeTag := fn.Instrs[birth+2],
		fn.Instrs[birth+3],
		fn.Instrs[birth+4]
	return tag.Kind == ir.IRConstI32 && tag.Imm == heldOrdinal &&
		size.Kind == ir.IRConstI32 && size.Imm > 0 &&
		storeSize.Kind == ir.IRStoreLocal && storeSize.Local >= 0 &&
		storeSize.Local < fn.LocalSlots &&
		(storeSize.Local < base-1 || storeSize.Local > base+1) &&
		loadSize.Kind == ir.IRLoadLocal && loadSize.Local == storeSize.Local &&
		newIsland.Kind == ir.IRIslandNew && newIsland.ReleasePlan.BindingID == binding &&
		c.islandRef(fn.Name, newIsland.ReleasePlan, string(plir.ReleaseUseProduce), newIsland.Pos) &&
		present.Kind == ir.IRConstI32 && present.Imm == 1 &&
		storePresent.Kind == ir.IRStoreLocal && storePresent.Local == base+1 &&
		storeCapability.Kind == ir.IRStoreLocal && storeCapability.Local == base &&
		storeTag.Kind == ir.IRStoreLocal && storeTag.Local == base-1
}

func (c islandCallLifetimesV2) nestedIslandActiveGuardV3(
	fn ir.IRFunc, store, root int, heldOrdinal int32,
) bool {
	if store < 11 || store >= len(fn.Instrs) {
		return false
	}
	start := store - 11
	skip := fn.Instrs[store-2]
	old := fn.Instrs[store-4].ReleasePlan
	return fn.Instrs[start].Kind == ir.IRLoadLocal && fn.Instrs[start].Local == root+1 &&
		fn.Instrs[start+1].Kind == ir.IRJmpIfZero && fn.Instrs[start+1].Label == skip.Label &&
		fn.Instrs[start+2].Kind == ir.IRLoadLocal && fn.Instrs[start+2].Local == root-1 &&
		fn.Instrs[start+3].Kind == ir.IRConstI32 && fn.Instrs[start+3].Imm == heldOrdinal &&
		fn.Instrs[start+4].Kind == ir.IRCmpEqI32 &&
		fn.Instrs[start+5].Kind == ir.IRJmpIfZero && fn.Instrs[start+5].Label == skip.Label &&
		fn.Instrs[start+6].Kind == ir.IRLoadLocal && fn.Instrs[start+6].Local == root &&
		fn.Instrs[start+7].Kind == ir.IRDropOwned &&
		fn.Instrs[start+8].Kind == ir.IRIslandFree &&
		fn.Instrs[start+8].ReleasePlan == old &&
		c.islandRef(fn.Name, old, string(plir.ReleaseUseDrop), fn.Instrs[start+7].Pos) &&
		skip.Kind == ir.IRLabel
}

func nestedIslandActiveConstStoreV3(fn ir.IRFunc, store int, want int32) bool {
	return store > 0 && store < len(fn.Instrs) &&
		fn.Instrs[store].Kind == ir.IRStoreLocal &&
		fn.Instrs[store-1].Kind == ir.IRConstI32 && fn.Instrs[store-1].Imm == want
}

func nestedIslandActiveMoveStoresV3(fn ir.IRFunc, store, root, scratch int) bool {
	if store < 1 || store+10 >= len(fn.Instrs) ||
		fn.Instrs[store].Kind != ir.IRStoreLocal || fn.Instrs[store].Local != root {
		return false
	}
	for offset, pair := range []struct{ from, to int }{
		{scratch - 1, root - 1}, {scratch + 1, root + 1},
	} {
		load := fn.Instrs[store+1+offset*2]
		to := fn.Instrs[store+2+offset*2]
		if load.Kind != ir.IRLoadLocal || load.Local != pair.from ||
			to.Kind != ir.IRStoreLocal || to.Local != pair.to {
			return false
		}
	}
	for offset, local := range []int{scratch, scratch - 1, scratch + 1} {
		if !nestedIslandActiveConstStoreV3(fn, store+6+offset*2, 0) ||
			fn.Instrs[store+6+offset*2].Local != local {
			return false
		}
	}
	return true
}

func nestedIslandActiveChainCFGV3(fn ir.IRFunc, chain nestedIslandActiveChainV3) bool {
	labels, err := ownedLabelMap(fn)
	if err != nil || chain.oldBirth >= chain.firstBirth ||
		chain.firstBirth >= chain.firstStore || chain.firstStore >= chain.secondBirth ||
		chain.secondBirth >= chain.secondStore {
		return false
	}
	guardTargets := map[int]int{
		chain.firstStore - 10:  chain.firstStore - 2,
		chain.firstStore - 6:   chain.firstStore - 2,
		chain.secondStore - 10: chain.secondStore - 2,
		chain.secondStore - 6:  chain.secondStore - 2,
	}
	for index, instr := range fn.Instrs {
		if index >= chain.oldBirth-4 && index <= chain.secondStore+10 {
			if instr.Kind == ir.IRJmp {
				return false
			}
			if instr.Kind == ir.IRJmpIfZero {
				if _, known := guardTargets[index]; !known {
					return false
				}
			}
		}
		if instr.Kind != ir.IRJmp && instr.Kind != ir.IRJmpIfZero {
			continue
		}
		target, found := labels[instr.Label]
		if !found || target <= index {
			return false
		}
		if expected, known := guardTargets[index]; known && target != expected {
			return false
		}
		if target >= chain.oldBirth-4 && target <= chain.secondStore+10 &&
			guardTargets[index] != target {
			return false
		}
	}
	type pathState struct {
		index                                                     int
		oldBorn, firstBorn, firstStored, secondBorn, secondStored bool
	}
	seen := make(map[pathState]bool)
	reached := make([]bool, len(fn.Instrs))
	if len(fn.Instrs) == 0 {
		return false
	}
	work := []pathState{{index: 0}}
	push := func(from, to int, state pathState) bool {
		if to <= from || to >= len(fn.Instrs) {
			return false
		}
		state.index = to
		work = append(work, state)
		return true
	}
	for len(work) != 0 {
		state := work[len(work)-1]
		work = work[:len(work)-1]
		if seen[state] {
			continue
		}
		seen[state] = true
		index := state.index
		if index < 0 || index >= len(fn.Instrs) {
			return false
		}
		reached[index] = true
		switch index {
		case chain.oldBirth:
			if state.oldBorn {
				return false
			}
			state.oldBorn = true
		case chain.firstBirth:
			if !state.oldBorn || state.firstBorn {
				return false
			}
			state.firstBorn = true
		case chain.firstStore:
			if !state.firstBorn || state.firstStored {
				return false
			}
			state.firstStored = true
		case chain.secondBirth:
			if !state.firstStored || state.secondBorn {
				return false
			}
			state.secondBorn = true
		case chain.secondStore:
			if !state.secondBorn || state.secondStored {
				return false
			}
			state.secondStored = true
		}
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRReturn {
			if !state.secondStored {
				return false
			}
			continue
		}
		// Both old-owner cleanup guards are true on every admitted path.
		// The constructor and guard-store proof above establishes the exact
		// present and held-tag constants and no intervening root write.
		if instr.Kind == ir.IRJmpIfZero && guardTargets[index] != 0 {
			if !push(index, index+1, state) {
				return false
			}
			continue
		}
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, ok := labels[instr.Label]
			if !ok || !push(index, target, state) {
				return false
			}
		}
		if instr.Kind != ir.IRJmp && !push(index, index+1, state) {
			return false
		}
	}
	return reached[chain.oldBirth] && reached[chain.firstBirth] &&
		reached[chain.firstStore] && reached[chain.secondBirth] && reached[chain.secondStore]
}

func (chain nestedIslandActiveChainV3) terminalV3(fn ir.IRFunc, freed map[string]bool) error {
	for _, index := range []int{chain.oldBirth, chain.firstStore, chain.secondStore} {
		if !freed[explicitIslandHandleTag(fn.Name, index)] {
			return fmt.Errorf(
				"allocation lowering validation: %s nested Island generation %d reaches return without cleanup",
				fn.Name,
				index,
			)
		}
	}
	return nil
}

func (chain nestedIslandActiveChainV3) samePlanV3(other nestedIslandActiveChainV3) bool {
	return chain.firstTarget != "" && chain == other
}
