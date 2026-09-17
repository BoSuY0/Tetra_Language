package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

// The guard/load/drop/finish sequence is one checked cleanup group. Counting
// leaf drops alone cannot prove that each drop tests its own live-state bit.
func (f *canonicalReleaseFunction) validCompositeCleanupGroupV1(
	fn ir.IRFunc, index int, planID string,
) bool {
	expected := f.cleanupGroupsV1[planID]
	if len(expected) == 0 || index < 0 || index >= len(fn.Instrs) {
		return false
	}
	actual := fn.Instrs[index]
	for offset, instr := range expected {
		if instr.Kind != actual.Kind || instr.ReleasePlan != actual.ReleasePlan ||
			instr.ReleaseLeafPath != actual.ReleaseLeafPath {
			continue
		}
		start := index - offset
		if start >= 0 && start+len(expected) <= len(fn.Instrs) &&
			reflect.DeepEqual(fn.Instrs[start:start+len(expected)], expected) {
			return true
		}
	}
	return false
}

func (l *lowerer) emitCanonicalCompositeDropV1(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	if !binding.composite || len(binding.leaves) == 0 || ref.LeafPath != "" ||
		len(l.canonicalRelease.cleanupGroupsV1[ref.PlanID]) != 0 {
		return fmt.Errorf("lower: invalid or repeated composite root cleanup")
	}
	start := len(l.instrs)
	for leafIndex, leaf := range binding.leaves {
		skipLabel := l.newLabel()
		if err := l.emitCanonicalReleaseLeafGuards(leaf, skipLabel, pos); err != nil {
			return err
		}
		if err := l.emitCanonicalLeafStateConsumedV1(binding.leaves, leafIndex, pos); err != nil {
			return err
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leaf.local, Pos: pos})
		for _, kind := range []ir.IRInstrKind{ir.IRDropOwned, ir.IRReleaseAllocation} {
			instr := canonicalAllocationReleaseInstr(kind, ref, leaf.tokenLocal, pos)
			instr.ReleaseLeafPath, instr.ReleaseLeafDescriptor = leaf.path, leaf.descriptorID
			l.emit(instr)
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
	}
	l.emitCanonicalCleanupStateConsumedV1(binding.leaves, pos)
	if l.canonicalRelease.cleanupGroupsV1 == nil {
		l.canonicalRelease.cleanupGroupsV1 = map[string][]ir.IRInstr{}
	}
	l.canonicalRelease.cleanupGroupsV1[ref.PlanID] = append(
		[]ir.IRInstr(nil), l.instrs[start:]...)
	return nil
}
