package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func (l *lowerer) emitCanonicalPartialDropV1(
	ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	f := l.canonicalRelease
	binding, ok := f.bindings[ref.BindingID]
	if !ok || !binding.composite || ref.LeafPath == "" {
		return fmt.Errorf("lower: missing composite partial drop binding")
	}
	if err := l.emitCanonicalLocalAggregateDropClaimV1(ref.BindingID, pos); err != nil {
		return err
	}
	leaf, ok := canonicalReleaseLeafForPath(binding.leaves, ref.LeafPath)
	if !ok {
		return fmt.Errorf("lower: partial drop has no exact allocation leaf")
	}
	var flags []canonicalReleaseLeafGuard
	for _, flag := range binding.binding.DropFlags {
		if flag.ValuePath != ref.LeafPath {
			continue
		}
		local, exists := f.dropStateLocals[flag.StateValueID]
		if flag.Mode != releasecontract.ReleaseDropFlagBitset || !exists || flag.BitIndex >= 64 {
			return fmt.Errorf("lower: partial drop requires a materialized leaf state")
		}
		flags = append(flags, canonicalReleaseLeafGuard{stateLocal: local, bitIndex: flag.BitIndex})
	}
	if len(flags) == 0 || len(f.cleanupGroupsV1[ref.PlanID]) != 0 {
		return fmt.Errorf("lower: partial drop has missing flags or duplicate emission")
	}
	start := len(l.instrs)
	skip := l.newLabel()
	if err := l.emitCanonicalReleaseLeafGuards(leaf, skip, pos); err != nil {
		return err
	}
	// Retire only this leaf's dedicated flag. Ancestor and sibling bits survive.
	for _, flag := range flags {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: flag.stateLocal, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRClearBitI64, Imm: int32(flag.bitIndex), Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: flag.stateLocal, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leaf.local, Pos: pos})
	for _, kind := range []ir.IRInstrKind{ir.IRDropOwned, ir.IRReleaseAllocation} {
		instr := canonicalAllocationReleaseInstr(kind, ref, leaf.tokenLocal, pos)
		instr.ReleaseLeafPath, instr.ReleaseLeafDescriptor = leaf.path, leaf.descriptorID
		l.emit(instr)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	if f.cleanupGroupsV1 == nil {
		f.cleanupGroupsV1 = map[string][]ir.IRInstr{}
	}
	f.cleanupGroupsV1[ref.PlanID] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return nil
}
