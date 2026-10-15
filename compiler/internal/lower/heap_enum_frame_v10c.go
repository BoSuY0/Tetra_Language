package lower

import (
	"bytes"
	"encoding/json"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

type heapEnumReplacementProofV10c struct {
	Encoded       []byte
	ProduceOffset int
	Count         int
}

func (l *lowerer) emitHeapEnumFrameReplacementV10c(stmt *frontend.AssignStmt) (bool, error) {
	f := l.canonicalRelease
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return false, nil
	}
	target, named := stmt.Target.(*frontend.IdentExpr)
	if !named {
		return false, nil
	}
	selected := false
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		selected = selected || checked.Name == f.name &&
			semantics.HeapEnumFrameRootV10c(checked, target.Name, f.types)
	}
	if !selected {
		return false, nil
	}
	source, named := stmt.Value.(*frontend.IdentExpr)
	site := releaseSource(stmt.At)
	drops, transfers, produces := f.dropBySource[site], f.transferBySource[site],
		f.produceBySource[site]
	if !named || source.Name == target.Name || len(drops) != 1 ||
		len(transfers) != 1 || len(produces) != 1 {
		return true, canonicalReleaseUnsupported(f.name, "guarded enum replacement exact actions")
	}
	old, from, to := f.bindings[drops[0].BindingID], f.bindings[transfers[0].BindingID],
		f.bindings[produces[0].BindingID]
	if !old.composite || !from.composite || !to.composite ||
		old.localName != target.Name || to.localName != target.Name ||
		from.localName != source.Name || from.local == old.local || old.local != to.local ||
		old.binding.DescriptorID != from.binding.DescriptorID ||
		old.binding.DescriptorID != to.binding.DescriptorID ||
		old.slots != from.slots || old.slots != to.slots {
		return true, canonicalReleaseUnsupported(f.name, "guarded enum replacement storage")
	}
	start := len(l.instrs)
	// This helper releases the old guarded value, then moves all new tokens.
	// The new discriminant and header are published only after that old release.
	if err := l.emitAggregateLeafMovesV1(stmt.At); err != nil {
		return true, err
	}
	slots, err := l.lowerExprAs(stmt.Value, to.binding.TypeName)
	if err != nil {
		return true, err
	}
	if slots != to.slots {
		return true, canonicalReleaseUnsupported(f.name, "guarded enum replacement value slots")
	}
	for i := slots - 1; i >= 0; i-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: to.local + i, Pos: stmt.At})
	}
	produceOffset := -1
	for i := start; i < len(l.instrs); i++ {
		if l.instrs[i].ReleaseProducePlan.PlanID == produces[0].ID {
			produceOffset = i - start
		}
	}
	if produceOffset < 0 {
		return true, canonicalReleaseUnsupported(f.name, "guarded enum replacement produce marker")
	}
	encoded, err := json.Marshal(l.instrs[start:])
	if err != nil {
		return true, err
	}
	if f.heapEnumReplacementsV10c == nil {
		f.heapEnumReplacementsV10c = map[string]heapEnumReplacementProofV10c{}
	}
	f.heapEnumReplacementsV10c[produces[0].ID] = heapEnumReplacementProofV10c{
		Encoded: encoded, ProduceOffset: produceOffset, Count: len(l.instrs) - start,
	}
	return true, nil
}

func (f *canonicalReleaseFunction) validateHeapEnumReplacementsV10c(fn ir.IRFunc) error {
	seen := map[string]bool{}
	for i, instr := range fn.Instrs {
		id := instr.ReleaseProducePlan.PlanID
		proof, found := f.heapEnumReplacementsV10c[id]
		if !found {
			continue
		}
		start := i - proof.ProduceOffset
		if seen[id] || start < 0 || proof.Count <= 0 || start+proof.Count > len(fn.Instrs) {
			return canonicalReleaseUnsupported(f.name, "guarded enum replacement sequence")
		}
		encoded, err := json.Marshal(fn.Instrs[start : start+proof.Count])
		if err != nil || !bytes.Equal(encoded, proof.Encoded) {
			return canonicalReleaseUnsupported(f.name, "guarded enum replacement sequence mismatch")
		}
		seen[id] = true
	}
	if len(seen) != len(f.heapEnumReplacementsV10c) {
		return canonicalReleaseUnsupported(f.name, "guarded enum replacement missing sequence")
	}
	return nil
}
