package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

// PLIR's zero-owner marker changes only the old alias state. Match its
// checked RHS to the physical slots the lower verifier found at this drop;
// changing a None marker into empty (or the reverse) cannot grant a read.
func (f *canonicalReleaseFunction) nestedIslandZeroRebindMatchesIRV2(
	drop plir.Operation, binding canonicalReleaseBinding, none bool,
) bool {
	root, _, found := strings.Cut(binding.localName, ".")
	if !found || root == "" || drop.Source == "" {
		return false
	}
	markerCount := 0
	rhsCount := 0
	markerInput := ""
	for _, op := range f.operations {
		if op.Note == "nested Island checked zero-owner root rebind" &&
			op.Source == drop.Source && len(op.Outputs) == 1 &&
			op.Outputs[0] == root {
			if op.Kind != plir.OpAssign || len(op.Inputs) != 1 ||
				len(op.ReleaseUses) != 0 {
				return false
			}
			markerCount++
			markerInput = op.Inputs[0]
		}
	}
	if markerCount != 1 {
		return false
	}
	expected := "zero_sum:none"
	if !none {
		outer := f.types[binding.islandRootTypeName]
		if !binding.hasIslandInactiveCase {
			return false
		}
		if outer == nil || outer.ElemType == "" {
			return false
		}
		expected = fmt.Sprintf("zero_sum:enum:%s.empty:%d",
			outer.ElemType, binding.islandInactiveOrdinal)
	}
	for _, op := range f.operations {
		if op.Note != "nested Island checked zero-owner RHS" ||
			op.Source != drop.Source || len(op.Outputs) != 1 ||
			op.Outputs[0] != markerInput {
			continue
		}
		if op.Kind != plir.OpAggregate || len(op.Inputs) != 1 ||
			op.Inputs[0] != expected || len(op.ReleaseUses) != 0 {
			return false
		}
		rhsCount++
	}
	return rhsCount == 1
}

// This separate proof keeps the independently checked direct-None path
// unchanged. The old held leaf must be unique and physically guarded. The
// checked empty enum RHS then installs an inactive optional value in all slots.
func (f *canonicalReleaseFunction) nestedIslandInactiveOverwriteStoredV2(
	fn ir.IRFunc, dropIndex int, binding canonicalReleaseBinding,
) bool {
	if len(binding.islandGuards) != 2 || !binding.hasIslandInactiveCase ||
		dropIndex <= 0 {
		return false
	}
	produceIndex := -1
	for index := 0; index < dropIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind != ir.IRIslandNew ||
			instr.ReleasePlan.BindingID != binding.binding.ID ||
			instr.ReleasePlan.Role != string(plir.ReleaseUseProduce) {
			continue
		}
		if produceIndex >= 0 || !f.islandProduceMatchesV2(
			fn, index, binding, instr.ReleasePlan,
		) {
			return false
		}
		produceIndex = index
	}
	if produceIndex < 0 || !canonicalIslandOverwriteDominatesV2(
		fn, produceIndex, dropIndex,
	) {
		return false
	}
	for index := 0; index < dropIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == binding.local ||
				instr.Local == binding.islandGuards[0].valueLocal ||
				instr.Local == binding.islandGuards[1].valueLocal) {
			return false
		}
		if index > produceIndex && index != dropIndex-1 &&
			instr.Kind == ir.IRLoadLocal && instr.Local == binding.local {
			return false
		}
	}
	for _, storage := range []struct {
		local    int
		value    int32
		constant bool
	}{
		{binding.local, 0, false},
		{binding.islandGuards[0].valueLocal, 1, true},
		{binding.islandGuards[1].valueLocal,
			binding.islandGuards[1].expectedOrdinal, true},
	} {
		if storage.local < 0 || storage.local >= fn.LocalSlots {
			return false
		}
		storeIndex := -1
		for index := produceIndex + 1; index < dropIndex; index++ {
			instr := fn.Instrs[index]
			if instr.Kind != ir.IRStoreLocal || instr.Local != storage.local {
				continue
			}
			if storeIndex >= 0 {
				return false
			}
			storeIndex = index
		}
		if storeIndex < 0 || !canonicalIslandOverwriteDominatesV2(
			fn, storeIndex, dropIndex,
		) {
			return false
		}
		if storage.constant && !canonicalIslandInputOriginV2(
			fn, storeIndex, -1, 0, &storage.value,
		) {
			return false
		}
	}
	inner := binding.islandGuards[1].valueLocal
	if inner+1 != binding.local ||
		binding.local+1 != binding.islandGuards[0].valueLocal ||
		binding.islandInactiveOrdinal == binding.islandGuards[1].expectedOrdinal ||
		dropIndex < 10 || dropIndex+5 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+2].Kind != ir.IRLabel ||
		!canonicalReleaseLeafGuardedAtV1(
			fn, dropIndex, canonicalReleaseLeaf{guards: binding.islandGuards},
		) {
		return false
	}
	// Enum.empty lowers as [checked ordinal, zero payload, present=1].
	// These constants must be the direct RHS immediately before the guard.
	values := []int32{binding.islandInactiveOrdinal, 0, 1}
	for offset, value := range values {
		instr := fn.Instrs[dropIndex-10+offset]
		if instr.Kind != ir.IRConstI32 || instr.Imm != value {
			return false
		}
	}
	// The held and skipped paths meet at one label. The following stores
	// write every target slot before any other instruction can run.
	locals := []int{binding.islandGuards[0].valueLocal, binding.local, inner}
	for offset, local := range locals {
		storeIndex := dropIndex + 3 + offset
		instr := fn.Instrs[storeIndex]
		value := values[len(values)-1-offset]
		if instr.Kind != ir.IRStoreLocal || instr.Local != local ||
			!canonicalIslandInputOriginV2(fn, storeIndex, -1, 0, &value) {
			return false
		}
	}
	return true
}
