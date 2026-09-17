package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

type canonicalPendingFieldReplacementV1 struct {
	root, leaf, incoming, dropID string
}

func (f *canonicalReleaseFunction) preparePendingFieldReplacementsV1(fn plir.Function) error {
	if err := plir.VerifyPendingAggregateFieldReplacementsV1(fn); err != nil {
		return err
	}
	for _, op := range fn.Ops {
		change := op.AggregateFieldReplacement
		if change == nil {
			continue
		}
		if f.pendingFieldReplacementsV1 == nil {
			f.pendingFieldReplacementsV1 = map[string]canonicalPendingFieldReplacementV1{}
		}
		if _, duplicate := f.pendingFieldReplacementsV1[op.Source]; duplicate {
			return fmt.Errorf("lower: duplicate field replacement source")
		}
		incoming := ""
		for _, row := range op.AggregateConstructor {
			if row.TargetLeafPath == change.LeafPath {
				incoming = f.bindings[row.SourceBindingID].localName
			}
		}
		f.pendingFieldReplacementsV1[op.Source] = canonicalPendingFieldReplacementV1{
			root: op.Outputs[0], leaf: change.LeafPath, incoming: incoming,
			dropID: change.DropOperation,
		}
	}
	return nil
}

func (l *lowerer) lowerPendingAggregateFieldReplacementV1(
	stmt *frontend.AssignStmt,
) (bool, error) {
	f := l.canonicalRelease
	if f == nil {
		return false, nil
	}
	source := releaseSource(stmt.At)
	change, planned := f.pendingFieldReplacementsV1[source]
	if !planned {
		return false, nil
	}
	var fields []string
	var base frontend.Expr = stmt.Target
	for {
		field, ok := base.(*frontend.FieldAccessExpr)
		if !ok {
			break
		}
		fields = append(fields, field.Field)
		base = field.Base
	}
	root, named := base.(*frontend.IdentExpr)
	incoming, direct := stmt.Value.(*frontend.IdentExpr)
	leaf := ""
	for index := len(fields) - 1; index >= 0; index-- {
		leaf = releasecontract.AppendReleasePathSegmentV1(leaf, fields[index])
	}
	if !named || !direct || root.Name != change.root ||
		incoming.Name != change.incoming || leaf != change.leaf {
		return true, fmt.Errorf("lower: field replacement differs from its checked source")
	}
	drops := f.dropBySource[source]
	if len(drops) != 1 || drops[0].ActionID != change.dropID ||
		len(f.transferBySource[source]) != 0 || len(f.produceBySource[source]) != 0 {
		return true, fmt.Errorf("lower: field replacement lacks its exact old leaf drop plan")
	}
	binding, token, ok := f.bindingForRef(releasePlanIRRef(drops[0]))
	if !ok || binding.composite || binding.storage != canonicalReleaseStorageAllocation {
		return true, fmt.Errorf("lower: field replacement old leaf lacks native allocation authority")
	}
	target, err := l.resolveLValue(stmt.Target)
	if err != nil {
		return true, err
	}
	if target.Global || target.SlotCount != 2 {
		return true, fmt.Errorf("lower: field replacement requires a local allocation slice")
	}
	start := len(l.instrs)
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != 2 {
		return true, fmt.Errorf("lower: field replacement changes physical slice width")
	}
	temporary := l.allocScratchSlots(slots)
	for index := slots - 1; index >= 0; index-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: temporary + index, Pos: stmt.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: stmt.At})
	ref := releasePlanIRRef(drops[0])
	l.emit(canonicalAllocationReleaseInstr(ir.IRDropOwned, ref, token, stmt.At))
	l.emit(canonicalAllocationReleaseInstr(ir.IRReleaseAllocation, ref, token, stmt.At))
	for index := 0; index < slots; index++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: temporary + index, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base + index, Pos: stmt.At})
	}
	// Preserve the complete source-bound header/drop/install sequence in both
	// optimization and cached IR. Original live tokens move at the later claim.
	for index := start; index < len(l.instrs); index++ {
		l.instrs[index].ReleaseInstallSource = source
	}
	if f.aggregateOverwriteGroupsV1 == nil {
		f.aggregateOverwriteGroupsV1 = map[string][]ir.IRInstr{}
	}
	if len(f.aggregateOverwriteGroupsV1[source]) != 0 {
		return true, fmt.Errorf("lower: repeated field installation source")
	}
	f.aggregateOverwriteGroupsV1[source] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	delete(f.dropBySource, source)
	l.clearMovedOwnedLocalRange(target.Base, target.SlotCount)
	return true, nil
}
