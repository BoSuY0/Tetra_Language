package lower

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

// The two-slot RHS stays on the operand stack across the old owner's guard.
// Both branches must reach the same presence/capability stores. No target
// write, payload read, or additional release is permitted inside this slice.
func (f *canonicalReleaseFunction) islandOptionalReplacementStoredV2(
	fn ir.IRFunc, birthIndex int, next canonicalReleaseBinding,
) bool {
	if f == nil || birthIndex < 0 || birthIndex+9 >= len(fn.Instrs) ||
		next.storage != canonicalReleaseStorageIsland || next.slots != 1 {
		return false
	}
	birth := fn.Instrs[birthIndex]
	present := fn.Instrs[birthIndex+1]
	guard := fn.Instrs[birthIndex+2]
	branch := fn.Instrs[birthIndex+3]
	load := fn.Instrs[birthIndex+4]
	drop := fn.Instrs[birthIndex+5]
	free := fn.Instrs[birthIndex+6]
	label := fn.Instrs[birthIndex+7]
	storePresent := fn.Instrs[birthIndex+8]
	storeOwner := fn.Instrs[birthIndex+9]
	produce, produced := f.expected[birth.ReleasePlan.PlanID]
	terminal, released := f.expected[drop.ReleasePlan.PlanID]
	old := f.bindings[terminal.BindingID]
	if birth.Kind != ir.IRIslandNew || !produced || produce.Role != plir.ReleaseUseProduce ||
		produce.BindingID != next.binding.ID || birth.ReleasePlan != releasePlanIRRef(produce) ||
		!f.islandCallMatchesV2(fn, birthIndex, birth, produce) ||
		!released || terminal.Role != plir.ReleaseUseDrop ||
		old.storage != canonicalReleaseStorageIsland || old.local != next.local ||
		old.binding.ID == next.binding.ID || old.binding.ValueID != next.binding.ValueID ||
		old.binding.DescriptorID != next.binding.DescriptorID || len(old.islandGuards) != 1 ||
		old.islandGuards[0].kind != releasecontract.ReleaseGuardOptionalPresent ||
		old.islandGuards[0].valueLocal != old.local+1 ||
		present.Kind != ir.IRConstI32 || present.Imm != 1 ||
		guard.Kind != ir.IRLoadLocal || guard.Local != old.local+1 ||
		branch.Kind != ir.IRJmpIfZero || label.Kind != ir.IRLabel || branch.Label != label.Label ||
		load.Kind != ir.IRLoadLocal || load.Local != old.local ||
		drop.Kind != ir.IRDropOwned || free.Kind != ir.IRIslandFree ||
		free.ReleasePlan != drop.ReleasePlan || drop.ReleasePlan != releasePlanIRRef(terminal) ||
		storePresent.Kind != ir.IRStoreLocal || storePresent.Local != next.local+1 ||
		storeOwner.Kind != ir.IRStoreLocal || storeOwner.Local != next.local ||
		!canonicalReleaseLeafGuardedAtV1(fn, birthIndex+5,
			canonicalReleaseLeaf{guards: old.islandGuards}) {
		return false
	}
	op, found := f.operations[terminal.ActionID]
	if !found || op.Kind != plir.OpRelease ||
		op.Note != "owned overwrite drops previous value after RHS evaluation" ||
		len(op.Inputs) != 1 || op.Inputs[0] != old.binding.ValueID ||
		len(op.ReleaseUses) != 1 || op.ReleaseUses[0].BindingID != old.binding.ID {
		return false
	}
	oldBirth := -1
	for index := 0; index < birthIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind != ir.IRIslandNew || instr.ReleasePlan.BindingID != old.binding.ID {
			continue
		}
		if oldBirth >= 0 || !f.islandProduceMatchesV2(fn, index, old, instr.ReleasePlan) {
			return false
		}
		oldBirth = index
	}
	return oldBirth >= 0 && canonicalIslandOverwriteDominatesV2(fn, oldBirth, birthIndex+5) &&
		canonicalIslandInputLocalV2(fn, birthIndex+5, old.local)
}

func (f *canonicalReleaseFunction) islandOptionalReplacementDroppedV2(
	fn ir.IRFunc, dropIndex int, old canonicalReleaseBinding,
) bool {
	if dropIndex < 5 {
		return false
	}
	birth := fn.Instrs[dropIndex-5]
	next := f.bindings[birth.ReleasePlan.BindingID]
	return fn.Instrs[dropIndex].ReleasePlan.BindingID == old.binding.ID &&
		f.islandOptionalReplacementStoredV2(fn, dropIndex-5, next)
}
