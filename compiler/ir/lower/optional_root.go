package lower

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

// emitOptionalRootTokenPairsV17 moves every payload token into its slot
// token, in leaf order. Only the first pair names the transfer and the
// produce; optionalRootProduceAtV2 checks the later pairs as plain copies.
// The initial payload let and an arm replacement share this sequence, so a
// present-born enum root and its replacements carry the same proof.
func (l *lowerer) emitOptionalRootTokenPairsV17(
	pairs []optionalRootTokenPairV16, transfer, produce allocplan.ReleasePlanV1,
	pos frontend.Position,
) {
	for index, pair := range pairs {
		load := ir.IRInstr{Kind: ir.IRLoadLocal, Local: pair.fromToken, Pos: pos}
		store := ir.IRInstr{Kind: ir.IRStoreLocal, Local: pair.to.tokenLocal, Pos: pos}
		if index == 0 {
			load.ReleaseTransferPlan = releasePlanIRRef(transfer)
			load.ReleaseLeafPath, load.ReleaseLeafDescriptor = pair.fromPath, pair.fromDescriptor
			load.OwnerTokenLocal, load.HasOwnerToken = pair.fromToken, true
			store.ReleaseProducePlan = releasePlanIRRef(produce)
			store.ReleaseLeafPath, store.ReleaseLeafDescriptor = pair.to.path, pair.to.descriptorID
			store.OwnerTokenLocal, store.HasOwnerToken = pair.to.tokenLocal, true
		}
		l.emit(load)
		l.emit(store)
	}
}

// optionalRootBuiltinMakeV18 mirrors the PLIR gate: a builtin slice
// allocation that lowering births inline into the slot's staged value.
func optionalRootBuiltinMakeV18(name string) bool {
	if resolved, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		return true
	}
	return false
}

// optionalRootBuiltinBirthAtV18 proves where an inline builtin slice birth
// stored into an optional root slot goes. The payload binding names the
// root's own value storage, yet the slot lane never stores the birth there
// directly: the payload is wrapped as present and staged, the old payload is
// retired, and only then optionalRootProduceAtV2 checks the token move and the
// staged copy into the root. This accepts exactly that staging: the birth is
// followed by the presence flag 1 and the plain stores of the staged slots,
// last slot first, for a builtin site whose transfer is this binding.
func (f *canonicalReleaseFunction) optionalRootBuiltinBirthAtV18(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) bool {
	if f == nil || binding.composite || binding.storage != canonicalReleaseStorageAllocation ||
		binding.slots != 2 {
		return false
	}
	matched := false
	for _, site := range f.optionalRootSlotsV2 {
		if !site.builtin || site.empty || site.transfer != binding.binding.ID {
			continue
		}
		if matched {
			return false
		}
		matched = true
		to := f.bindings[site.produce]
		if !optionalRootSlotStorageV16(to) || to.slots != binding.slots+1 ||
			to.local != binding.local || site.payloadBase < 0 ||
			index+1+to.slots >= len(fn.Instrs) {
			return false
		}
		flag := fn.Instrs[index+1]
		if flag.Kind != ir.IRConstI32 || flag.Imm != 1 || canonicalInstrPlannedV18(flag) {
			return false
		}
		for offset := 0; offset < to.slots; offset++ {
			store := fn.Instrs[index+2+offset]
			if store.Kind != ir.IRStoreLocal || store.Local != site.payloadBase+to.slots-1-offset ||
				canonicalInstrPlannedV18(store) {
				return false
			}
		}
	}
	return matched
}

func canonicalInstrPlannedV18(instr ir.IRInstr) bool {
	return instr.ReleasePlan.PlanID != "" || instr.ReleaseProducePlan.PlanID != "" ||
		instr.ReleaseTransferPlan.PlanID != "" || instr.ReleaseConsumePlan.PlanID != ""
}
