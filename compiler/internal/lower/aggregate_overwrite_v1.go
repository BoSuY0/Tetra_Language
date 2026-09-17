package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func (f *canonicalReleaseFunction) isAggregateOverwriteDropV1(
	checked semantics.CheckedFunc, release allocplan.ReleasePlanV1,
	ops map[string]plir.Operation,
) bool {
	binding := f.bindings[release.BindingID]
	op, exists := ops[release.ActionID]
	if checked.Decl == nil || !binding.composite || release.Role != plir.ReleaseUseDrop ||
		release.LeafPath != "" || !exists || op.Kind != plir.OpRelease ||
		op.AggregateOverwriteOrigin == "" ||
		len(op.Inputs) != 1 || op.Inputs[0] != binding.binding.ValueID {
		return false
	}
	for _, stmt := range checked.Decl.Body {
		assignment, ok := stmt.(*frontend.AssignStmt)
		if !ok || releaseSource(assignment.At) != release.ActionSource {
			continue
		}
		root, named := assignment.Target.(*frontend.IdentExpr)
		_, constructed := assignment.Value.(*frontend.StructLitExpr)
		return named && constructed && root.Name == binding.localName &&
			checked.LocalReleaseDescriptors[root.Name] != nil
	}
	return false
}

func (l *lowerer) lowerCanonicalAggregateOverwriteV1(
	stmt *frontend.AssignStmt,
) (bool, error) {
	f := l.canonicalRelease
	root, named := stmt.Target.(*frontend.IdentExpr)
	_, constructed := stmt.Value.(*frontend.StructLitExpr)
	if f == nil || !named || !constructed {
		return false, nil
	}
	local, exists := l.locals[root.Name]
	if !exists {
		return false, nil
	}
	owned := false
	for _, binding := range f.bindings {
		owned = owned || binding.composite && !binding.entry && binding.localName == root.Name
	}
	if !owned {
		return false, nil
	}
	source := releaseSource(stmt.At)
	drops := f.dropBySource[source]
	if len(drops) > 1 || len(f.transferBySource[source]) != 0 || len(f.produceBySource[source]) != 0 {
		return true, fmt.Errorf("lower: aggregate overwrite has conflicting release plans")
	}
	if len(drops) == 1 && !f.aggregateOverwriteDropsV1[drops[0].ID] {
		return true, fmt.Errorf("lower: aggregate overwrite lacks source-bound destruction")
	}
	start := len(l.instrs)
	slots, err := l.lowerExprAs(stmt.Value, local.TypeName)
	if err != nil {
		return true, err
	}
	if slots != local.SlotCount {
		return true, fmt.Errorf("lower: aggregate overwrite changes physical width")
	}
	// Preserve evaluated replacement headers across old-root destruction. The
	// destination still contains the previous generation while cleanup executes.
	temporary := l.allocScratchSlots(slots)
	for index := slots - 1; index >= 0; index-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: temporary + index, Pos: stmt.At})
	}
	// Headers are lifecycle state too. Preserve these exact sources and staging
	// slots even when an unrelated dead local makes scalar copy propagation legal.
	for index := start; index < len(l.instrs); index++ {
		l.instrs[index].ReleaseInstallSource = source
	}
	if len(drops) == 1 {
		release := drops[0]
		if err := l.emitCanonicalLocalAggregateDropClaimV1(release.BindingID, stmt.At); err != nil {
			return true, err
		}
		if err := l.emitCanonicalCompositeDropV1(
			f.bindings[release.BindingID], releasePlanIRRef(release), stmt.At,
		); err != nil {
			return true, err
		}
		delete(f.dropBySource, source)
	}
	for index := 0; index < slots; index++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: temporary + index, Pos: stmt.At,
			ReleaseInstallSource: source})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local.Base + index, Pos: stmt.At,
			ReleaseInstallSource: source})
	}
	l.clearMovedOwnedLocalRange(local.Base, local.SlotCount)
	if f.aggregateOverwriteGroupsV1 == nil {
		f.aggregateOverwriteGroupsV1 = map[string][]ir.IRInstr{}
	}
	if len(f.aggregateOverwriteGroupsV1[source]) != 0 {
		return true, fmt.Errorf("lower: repeated aggregate overwrite source")
	}
	f.aggregateOverwriteGroupsV1[source] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return true, nil
}

// Keep replacement evaluation, staging, destruction, and installation together.
// Correct token events alone cannot prove that the destination has fresh headers.
func (f *canonicalReleaseFunction) verifyAggregateOverwriteGroupsV1(fn ir.IRFunc) error {
	covered := map[int]bool{}
	for _, groups := range []map[string][]ir.IRInstr{
		f.aggregateOverwriteGroupsV1, f.inheritedSliceGroupsV3,
	} {
		for source, expected := range groups {
			matches := 0
			for start := 0; start+len(expected) <= len(fn.Instrs); start++ {
				if len(expected) != 0 && reflect.DeepEqual(fn.Instrs[start:start+len(expected)], expected) {
					matches++
					for index := start; index < start+len(expected); index++ {
						covered[index] = true
					}
				}
			}
			if matches != 1 {
				return fmt.Errorf("lower: aggregate overwrite %s lost its source-bound installation", source)
			}
		}
	}
	for index, instr := range fn.Instrs {
		if instr.ReleaseInstallSource != "" && !covered[index] {
			return fmt.Errorf("lower: unbound aggregate installation instruction %d", index)
		}
	}
	return nil
}
