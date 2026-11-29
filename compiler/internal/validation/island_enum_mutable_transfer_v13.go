package validation

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func (c islandCallLifetimesV2) directIslandEnumActiveTransferSiteV13(
	fn ir.IRFunc,
	storeIndex int,
) (nestedIslandActiveTransferSiteV2, bool) {
	var site nestedIslandActiveTransferSiteV2
	if !fn.NativeIslandCapabilityV2 || storeIndex < 5 ||
		storeIndex+6 >= len(fn.Instrs) {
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
		store.Local < 1 || store.Local >= fn.LocalSlots ||
		load.Local < 1 || load.Local >= fn.LocalSlots ||
		load.Local == store.Local || oldLoad.Local != store.Local ||
		load.Pos != store.Pos || drop.Pos != store.Pos || free.Pos != store.Pos ||
		load.HasOwnerToken || store.HasOwnerToken ||
		drop.ReleasePlan != free.ReleasePlan ||
		!c.islandRef(fn.Name, load.ReleaseTransferPlan, "transfer", load.Pos) ||
		!c.islandRef(fn.Name, store.ReleaseProducePlan, "produce", store.Pos) ||
		!c.islandRef(fn.Name, free.ReleasePlan, "drop", free.Pos) {
		return site, false
	}
	from := load.ReleaseTransferPlan
	to := store.ReleaseProducePlan
	old := free.ReleasePlan
	if from.ActionID != to.ActionID || from.ActionSource != to.ActionSource ||
		from.ActionSource != old.ActionSource ||
		from.BindingID == to.BindingID || from.BindingID == old.BindingID ||
		to.BindingID == old.BindingID ||
		from.DescriptorID != to.DescriptorID || from.DescriptorID != old.DescriptorID ||
		from.PlanID == to.PlanID || from.PlanID == old.PlanID ||
		to.PlanID == old.PlanID {
		return site, false
	}
	functionPlan := c.plans[fn.Name]
	var sourceBinding, targetBinding, oldBinding *releasecontract.ReleaseBindingV1
	for index := range functionPlan.ReleaseBindings {
		binding := &functionPlan.ReleaseBindings[index]
		switch binding.ID {
		case from.BindingID:
			sourceBinding = binding
		case to.BindingID:
			targetBinding = binding
		case old.BindingID:
			oldBinding = binding
		}
	}
	if sourceBinding == nil || targetBinding == nil || oldBinding == nil ||
		targetBinding.ValueID != oldBinding.ValueID ||
		!nestedIslandActiveSourceValueIDV2(
			sourceBinding.ValueID,
			targetBinding.ValueID,
		) || targetBinding.BirthID != to.ActionID+":output:0" ||
		sourceBinding.TypeName != "island" ||
		targetBinding.TypeName != "island" || oldBinding.TypeName != "island" {
		return site, false
	}
	held, descriptorOK := c.directIslandEnumHeldOrdinalV13(old.DescriptorID)
	if !descriptorOK {
		return site, false
	}
	sourceTag := load.Local - 1
	targetTag := store.Local - 1
	if fn.Instrs[storeIndex+1].Kind != ir.IRLoadLocal ||
		fn.Instrs[storeIndex+1].Local != sourceTag ||
		fn.Instrs[storeIndex+2].Kind != ir.IRStoreLocal ||
		fn.Instrs[storeIndex+2].Local != targetTag ||
		fn.Instrs[storeIndex+3].Kind != ir.IRConstI32 ||
		fn.Instrs[storeIndex+3].Imm != 0 ||
		fn.Instrs[storeIndex+4].Kind != ir.IRStoreLocal ||
		fn.Instrs[storeIndex+4].Local != load.Local ||
		fn.Instrs[storeIndex+5].Kind != ir.IRConstI32 ||
		fn.Instrs[storeIndex+5].Imm != 0 ||
		fn.Instrs[storeIndex+6].Kind != ir.IRStoreLocal ||
		fn.Instrs[storeIndex+6].Local != sourceTag {
		return site, false
	}
	oldBirth, sourceBirth := -1, -1
	sourceStores, transfers, produces := 0, 0, 0
	for index, instr := range fn.Instrs {
		if instr.ReleaseTransferPlan.PlanID == from.PlanID {
			transfers++
		}
		if instr.ReleaseProducePlan.PlanID == to.PlanID {
			produces++
		}
		if instr.Kind == ir.IRIslandNew &&
			c.islandRef(fn.Name, instr.ReleasePlan, "produce", instr.Pos) {
			switch instr.ReleasePlan.BindingID {
			case old.BindingID:
				if oldBirth >= 0 {
					return site, false
				}
				oldBirth = index
			case from.BindingID:
				if sourceBirth >= 0 {
					return site, false
				}
				sourceBirth = index
			}
		}
		if index >= storeIndex-4 {
			continue
		}
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == sourceTag || instr.Local == load.Local ||
				instr.Local == targetTag || instr.Local == store.Local) {
			return site, false
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == load.Local &&
			sourceBirth >= 0 {
			return site, false
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == load.Local &&
			index > sourceBirth && sourceBirth >= 0 {
			sourceStores++
		}
	}
	if oldBirth < 0 || sourceBirth <= oldBirth || sourceBirth >= storeIndex-4 ||
		sourceStores != 1 || transfers != 1 || produces != 1 ||
		!directIslandEnumBirthStoredV13(
			fn, oldBirth, store.Local, targetTag, held,
		) || !directIslandEnumBirthStoredV13(
		fn, sourceBirth, load.Local, sourceTag, held,
	) ||
		sourceBinding.BirthID != fn.Instrs[sourceBirth].ReleasePlan.ActionID+":output:0" {
		return site, false
	}
	for index := storeIndex + 7; index < len(fn.Instrs); index++ {
		instr := fn.Instrs[index]
		if (instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal ||
			instr.Kind == ir.IRLocalAddr) &&
			(instr.Local == sourceTag || instr.Local == load.Local) {
			return site, false
		}
	}
	return nestedIslandActiveTransferSiteV2{
		sourceLocal: load.Local,
		sourceID:    from.BindingID,
		oldID:       old.BindingID,
		targetID:    to.BindingID,
	}, true
}

func directIslandEnumBirthStoredV13(
	fn ir.IRFunc,
	birth int,
	ownerLocal int,
	tagLocal int,
	held int32,
) bool {
	if birth < 4 || birth+2 >= len(fn.Instrs) {
		return false
	}
	tag := fn.Instrs[birth-4]
	size := fn.Instrs[birth-3]
	temporaryStore := fn.Instrs[birth-2]
	temporaryLoad := fn.Instrs[birth-1]
	ownerStore := fn.Instrs[birth+1]
	tagStore := fn.Instrs[birth+2]
	return tag.Kind == ir.IRConstI32 && tag.Imm == held &&
		size.Kind == ir.IRConstI32 && size.Imm > 0 &&
		temporaryStore.Kind == ir.IRStoreLocal &&
		temporaryLoad.Kind == ir.IRLoadLocal &&
		temporaryStore.Local == temporaryLoad.Local &&
		fn.Instrs[birth].Kind == ir.IRIslandNew &&
		ownerStore.Kind == ir.IRStoreLocal && ownerStore.Local == ownerLocal &&
		tagStore.Kind == ir.IRStoreLocal && tagStore.Local == tagLocal
}

func (c islandCallLifetimesV2) directIslandEnumHeldOrdinalV13(
	islandDescriptorID string,
) (int32, bool) {
	byID := make(map[string]releasecontract.ReleaseDescriptorV1,
		len(c.descriptorPool.Descriptors))
	for _, descriptor := range c.descriptorPool.Descriptors {
		if descriptor.ID == "" || byID[descriptor.ID].ID != "" {
			return 0, false
		}
		byID[descriptor.ID] = descriptor
	}
	island, found := byID[islandDescriptorID]
	if !found || island.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
		island.Action.Kind != releasecontract.ReleaseActionIsland {
		return 0, false
	}
	matches := 0
	var ordinal int32
	for _, enum := range c.descriptorPool.Descriptors {
		if enum.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			enum.Layout.Arity != 2 ||
			enum.Action.Kind != releasecontract.ReleaseActionChildren ||
			len(enum.Children) != 1 {
			continue
		}
		child := enum.Children[0]
		if child.Path != "held.0" || child.DescriptorID != islandDescriptorID ||
			child.TypeParamIndex != nil || child.Repeat != nil ||
			len(child.Guards) != 1 ||
			child.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			child.Guards[0].ValuePath != "tag" ||
			child.Guards[0].ExpectedOrdinal == nil {
			continue
		}
		value := *child.Guards[0].ExpectedOrdinal
		if value != 0 && value != 1 {
			continue
		}
		matches++
		ordinal = value
	}
	return ordinal, matches == 1
}
