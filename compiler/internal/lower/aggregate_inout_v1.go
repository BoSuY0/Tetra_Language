package lower

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func canonicalInoutParameterV1(fn semantics.CheckedFunc, name string) bool {
	if fn.Decl != nil {
		for _, param := range fn.Decl.Params {
			if param.Name == name && param.Ownership == "inout" {
				return true
			}
		}
	}
	return false
}

func canonicalCompositeOutputV1(op plir.Operation, binding releasecontract.ReleaseBindingV1) bool {
	if op.Kind != plir.OpAssign && op.Kind != plir.OpCall {
		return false
	}
	for index, output := range op.Outputs {
		if binding.BirthID != fmt.Sprintf("%s:output:%d", op.ID, index) {
			continue
		}
		return output == binding.ValueID || op.Kind == plir.OpAssign &&
			output == strings.TrimPrefix(strings.TrimPrefix(binding.ValueID, "local:"), "param:")
	}
	return false
}

func (l *lowerer) recordCompositeLifecycleGroupV1(source string, start int) error {
	f := l.canonicalRelease
	if f.aggregateOverwriteGroupsV1 == nil {
		f.aggregateOverwriteGroupsV1 = map[string][]ir.IRInstr{}
	}
	if len(f.aggregateOverwriteGroupsV1[source]) != 0 || start >= len(l.instrs) {
		return fmt.Errorf("lower: duplicate or empty composite lifecycle group %q", source)
	}
	for index := start; index < len(l.instrs); index++ {
		l.instrs[index].ReleaseInstallSource = source
		planID := l.instrs[index].ReleasePlan.PlanID
		for offset := range f.cleanupGroupsV1[planID] {
			f.cleanupGroupsV1[planID][offset].ReleaseInstallSource = source
		}
	}
	f.aggregateOverwriteGroupsV1[source] = canonicalReleaseEventsV1(
		ir.IRFunc{Instrs: l.instrs[start:]})
	return nil
}

func (f *canonicalReleaseFunction) validCompositeLifecycleEventV1(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) bool {
	if ref.PlanID == "" || !f.bindings[ref.BindingID].composite {
		return false
	}
	group := f.aggregateOverwriteGroupsV1[fn.Instrs[index].ReleaseInstallSource]
	for offset, instr := range group {
		if instr.ReleaseProducePlan != ref && instr.ReleaseTransferPlan != ref {
			continue
		}
		start := index - offset
		return start >= 0 && start+len(group) <= len(fn.Instrs) &&
			reflect.DeepEqual(fn.Instrs[start:start+len(group)], group)
	}
	return false
}

func (f *canonicalReleaseFunction) compositeLifecycleBirthV1(bindingID string) string {
	var found string
	for name, group := range f.aggregateOverwriteGroupsV1 {
		for _, instr := range group {
			if instr.ReleaseProducePlan.BindingID != bindingID {
				continue
			}
			if found != "" {
				return ""
			}
			found = name
		}
	}
	return found
}

func (l *lowerer) lowerCanonicalCompositeMoveV1(stmt *frontend.AssignStmt) (bool, error) {
	f := l.canonicalRelease
	target, named := stmt.Target.(*frontend.IdentExpr)
	source, moved := stmt.Value.(*frontend.IdentExpr)
	if f == nil || !named || !moved {
		return false, nil
	}
	pos := releaseSource(stmt.At)
	produces := f.produceBySource[pos]
	if len(produces) == 0 || !f.bindings[produces[0].BindingID].composite {
		return false, nil
	}
	drops, transfers := f.dropBySource[pos], f.transferBySource[pos]
	if len(produces) != 1 || len(drops) != 1 || len(transfers) != 1 {
		return true, fmt.Errorf("lower: composite move lacks exact release coverage")
	}
	to, from, old := f.bindings[produces[0].BindingID],
		f.bindings[transfers[0].BindingID], f.bindings[drops[0].BindingID]
	if !from.composite || !old.composite || target.Name != to.localName ||
		source.Name != from.localName || old.localName != to.localName ||
		old.local != to.local || from.local == to.local || to.slots != from.slots ||
		from.binding.DescriptorID != to.binding.DescriptorID ||
		old.binding.DescriptorID != to.binding.DescriptorID {
		return true, fmt.Errorf("lower: composite move changes type, storage or authority")
	}
	fromWords, err := canonicalDropStateWordsV1(from.binding.DropFlags)
	if err != nil {
		return true, err
	}
	toWords, err := canonicalDropStateWordsV1(to.binding.DropFlags)
	if err != nil || len(fromWords) != len(toWords) || len(fromWords) == 0 {
		return true, fmt.Errorf("lower: composite move changes live-state layout: %v", err)
	}
	start := len(l.instrs)
	temp := l.allocScratchSlots(to.slots)
	for index := 0; index < to.slots; index++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: from.local + index, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: temp + index, Pos: stmt.At})
	}
	if err := l.emitCanonicalCompositeDropV1(old, releasePlanIRRef(drops[0]), stmt.At); err != nil {
		return true, err
	}
	for index, token := range from.binding.Tokens {
		if index >= len(to.binding.Tokens) || token.LeafPath != to.binding.Tokens[index].LeafPath {
			return true, fmt.Errorf("lower: composite move token coverage differs")
		}
		fromLocal, fromOK := f.tokenLocals[token.TokenValueID]
		toLocal, toOK := f.tokenLocals[to.binding.Tokens[index].TokenValueID]
		if !fromOK || !toOK || fromLocal == toLocal {
			return true, fmt.Errorf("lower: composite move lacks fresh token locals")
		}
		instr := ir.IRInstr{Kind: ir.IRLoadLocal, Local: fromLocal, Pos: stmt.At,
			HasOwnerToken: true, OwnerTokenLocal: fromLocal}
		if index == 0 {
			instr.ReleaseTransferPlan = releasePlanIRRef(transfers[0])
		}
		l.emit(instr)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: toLocal, Pos: stmt.At,
			HasOwnerToken: true, OwnerTokenLocal: toLocal})
		l.islandSliceOwnerTokens[target.Name+"."+token.LeafPath] = toLocal
	}
	for index, word := range fromWords {
		fromLocal, fromOK := f.dropStateLocals[word.source]
		toLocal, toOK := f.dropStateLocals[toWords[index].source]
		if word.source == "" || !fromOK || !toOK || fromLocal == toLocal {
			return true, fmt.Errorf("lower: composite move lacks distinct live-state words")
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: fromLocal, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: toLocal, Pos: stmt.At})
	}
	for index := 0; index < to.slots; index++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: temp + index, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: to.local + index, Pos: stmt.At})
	}
	l.instrs[len(l.instrs)-1].ReleaseProducePlan = releasePlanIRRef(produces[0])
	delete(f.produceBySource, pos)
	delete(f.transferBySource, pos)
	delete(f.dropBySource, pos)
	l.markMovedOwnedLocal(from.local, -1)
	l.forgetOwnedAllocCleanupLocal(from.local)
	l.clearMovedOwnedLocalRange(to.local, to.slots)
	return true, l.recordCompositeLifecycleGroupV1("move:"+pos, start)
}
