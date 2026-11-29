package lower

import (
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// The none RHS carries no new owner. Bind the old owner's physical guards to
// its checked local layout before lowering can read the displaced capability.
func (l *lowerer) bindNestedIslandNoneOverwriteV2(
	drop allocplan.ReleasePlanV1, binding canonicalReleaseBinding,
) (canonicalReleaseBinding, error) {
	f := l.canonicalRelease
	op, found := f.operations[drop.ActionID]
	if !found || op.Kind != plir.OpRelease ||
		op.Note != "owned overwrite drops previous value after RHS evaluation" ||
		binding.storage != canonicalReleaseStorageIsland || binding.slots != 1 {
		return binding, canonicalReleaseUnsupported(f.name, "nested Island none overwrite action")
	}
	if field, handled, err := l.bindIslandFieldReplacementDropV2(drop, binding); handled {
		return field, err
	}
	if owner, handled, err := l.bindIslandTryReplacementDropV2(drop, binding); handled {
		return owner, err
	}
	root, suffix, found := strings.Cut(binding.localName, ".")
	local, localFound := l.locals[root]
	if !found || !localFound || suffix == "" || local.Base < 0 ||
		local.TypeName == "" {
		return binding, canonicalReleaseUnsupported(f.name, "nested Island overwrite root")
	}
	if direct, handled, err := l.bindDirectIslandEnumOverwriteV13(
		drop, binding,
	); handled {
		return direct, err
	}
	outer := l.types[local.TypeName]
	if outer == nil || outer.Kind != semantics.TypeOptional ||
		outer.SlotCount != local.SlotCount {
		return binding, canonicalReleaseUnsupported(f.name, "nested Island overwrite layout")
	}
	if semantics.IslandOptionalOwnerTypeV2(local.TypeName, l.types) {
		if suffix != "value" || binding.local != local.Base {
			return binding, canonicalReleaseUnsupported(f.name, "optional Island overwrite leaf layout")
		}
		binding.islandRootTypeName = local.TypeName
		binding.islandGuards = []canonicalReleaseLeafGuard{{
			kind: releasecontract.ReleaseGuardOptionalPresent, valueLocal: local.Base + 1,
		}}
		f.bindings[drop.BindingID] = binding
		return binding, nil
	}
	inner := l.types[outer.ElemType]
	if inner == nil || inner.Kind != semantics.TypeEnum {
		return binding, canonicalReleaseUnsupported(f.name, "nested Island overwrite inner layout")
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(local.TypeName, l.types)
	if !supported || len(leaves) != 1 || leaves[0].Path != suffix ||
		leaves[0].TypeName != "island" || len(leaves[0].Guards) != 2 ||
		binding.local != local.Base+leaves[0].Offset ||
		leaves[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
		leaves[0].Guards[1].Kind != releasecontract.ReleaseGuardEnumTagEq {
		return binding, canonicalReleaseUnsupported(f.name, "nested Island overwrite leaf layout")
	}
	binding.islandRootTypeName = local.TypeName
	binding.islandGuards = nil
	for _, guard := range leaves[0].Guards {
		if guard.Offset < 0 || guard.Offset >= local.SlotCount {
			return binding, canonicalReleaseUnsupported(f.name, "nested Island overwrite guard offset")
		}
		binding.islandGuards = append(binding.islandGuards, canonicalReleaseLeafGuard{
			kind: guard.Kind, valueLocal: local.Base + guard.Offset,
			expectedOrdinal: guard.ExpectedOrdinal,
		})
	}
	if outer.SlotCount == 3 && inner.SlotCount == 2 &&
		len(inner.EnumCases) == 2 {
		if inactive, found := inner.CaseMap["empty"]; found &&
			len(inactive.PayloadTypes) == 0 &&
			inactive.Ordinal != leaves[0].Guards[1].ExpectedOrdinal {
			binding.islandInactiveOrdinal = inactive.Ordinal
			binding.hasIslandInactiveCase = true
		}
	}
	f.bindings[drop.BindingID] = binding
	return binding, nil
}

// A checked birth must fill the exact old leaf and both discriminator slots.
// Each store must dominate the release. Any second write or escaping local
// address fails closed rather than trusting the emitted guard prefix alone.
func (f *canonicalReleaseFunction) nestedIslandNoneOverwriteStoredV2(
	fn ir.IRFunc, dropIndex int, binding canonicalReleaseBinding,
) bool {
	if len(binding.islandGuards) != 2 || dropIndex <= 0 {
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
	if produceIndex < 0 || !canonicalIslandOverwriteDominatesV2(fn, produceIndex, dropIndex) {
		return false
	}
	// An address taken before the birth can still write the same frame slot
	// after the checked stores. A capability copied after birth can outlive the
	// drop. This narrow overwrite has no physical alias transport proof, so
	// require the only capability read to be the exact drop input.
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
	// The guard jumps to the same skip label that follows the drop/free pair.
	// Both the held and inactive paths must then store the direct None RHS
	// into all three original slots before any next instruction can execute.
	// Otherwise a freed leaf could remain physically tagged as active.
	if binding.islandGuards[1].valueLocal+1 != binding.local ||
		binding.local+1 != binding.islandGuards[0].valueLocal ||
		dropIndex < 10 || dropIndex+5 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+2].Kind != ir.IRLabel ||
		!canonicalReleaseLeafGuardedAtV1(
			fn, dropIndex, canonicalReleaseLeaf{guards: binding.islandGuards},
		) {
		return false
	}
	zero := int32(0)
	for index := dropIndex - 10; index < dropIndex-7; index++ {
		if fn.Instrs[index].Kind != ir.IRConstI32 || fn.Instrs[index].Imm != zero {
			return false
		}
	}
	for offset, local := range []int{
		binding.islandGuards[0].valueLocal,
		binding.local,
		binding.islandGuards[1].valueLocal,
	} {
		storeIndex := dropIndex + 3 + offset
		if fn.Instrs[storeIndex].Kind != ir.IRStoreLocal ||
			fn.Instrs[storeIndex].Local != local ||
			!canonicalIslandInputOriginV2(fn, storeIndex, -1, 0, &zero) {
			return false
		}
	}
	return true
}

func canonicalIslandOverwriteDominatesV2(fn ir.IRFunc, before, use int) bool {
	if before < 0 || use <= before || use >= len(fn.Instrs) {
		return false
	}
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			if _, duplicate := labels[instr.Label]; duplicate {
				return false
			}
			labels[instr.Label] = index
		}
	}
	reachable := func(skip int) bool {
		visited := make([]bool, len(fn.Instrs))
		queue := []int{0}
		for len(queue) != 0 {
			index := queue[0]
			queue = queue[1:]
			if index == skip || index < 0 || index >= len(fn.Instrs) || visited[index] {
				continue
			}
			if index == use {
				return true
			}
			visited[index] = true
			instr := fn.Instrs[index]
			if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
				target, found := labels[instr.Label]
				if !found {
					return true
				}
				queue = append(queue, target)
			}
			if instr.Kind != ir.IRJmp && instr.Kind != ir.IRReturn {
				queue = append(queue, index+1)
			}
		}
		return false
	}
	return reachable(-1) && !reachable(before)
}
