package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

func (f *canonicalReleaseFunction) prepareAggregateFieldStagesV1(fn plir.Function) error {
	for _, op := range fn.Ops {
		stage := op.AggregateFieldStage
		if stage == nil {
			continue
		}
		old, oldOK := f.bindings[stage.PreviousBindingID]
		next, nextOK := f.bindings[stage.ReplacementBindingID]
		if !oldOK || !nextOK || !old.composite || next.composite ||
			next.storage != canonicalReleaseStorageAllocation {
			return fmt.Errorf("lower: field stage lacks concrete native allocation authority")
		}
		if f.fieldStagesV1 == nil {
			f.fieldStagesV1 = map[string]canonicalFieldRestoreV1{}
		}
		if f.fieldStagesV1[op.Source].root != "" {
			return fmt.Errorf("lower: duplicate field stage source")
		}
		f.fieldStagesV1[op.Source] = canonicalFieldRestoreV1{
			root: old.localName, leaf: stage.LeafPath, incoming: next.localName,
		}
	}
	return nil
}

func (l *lowerer) lowerAggregateFieldStageV1(stmt *frontend.AssignStmt) (bool, error) {
	f := l.canonicalRelease
	if f == nil {
		return false, nil
	}
	source := releaseSource(stmt.At)
	stage, planned := f.fieldStagesV1[source]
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
		fields = append(fields, releasecontract.EscapeReleasePathSegmentV1(field.Field))
		base = field.Base
	}
	for left, right := 0, len(fields)-1; left < right; left, right = left+1, right-1 {
		fields[left], fields[right] = fields[right], fields[left]
	}
	root, named := base.(*frontend.IdentExpr)
	incoming, direct := stmt.Value.(*frontend.IdentExpr)
	if !named || !direct || root.Name != stage.root || incoming.Name != stage.incoming ||
		strings.Join(fields, "/") != stage.leaf || len(f.dropBySource[source]) != 0 ||
		len(f.transferBySource[source]) != 0 || len(f.produceBySource[source]) != 0 {
		return true, fmt.Errorf("lower: field stage differs from its checked source")
	}
	target, err := l.resolveLValue(stmt.Target)
	if err != nil {
		return true, err
	}
	if target.Global || target.SlotCount != 2 {
		return true, fmt.Errorf("lower: field stage requires a local allocation slice")
	}
	start := len(l.instrs)
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != target.SlotCount {
		return true, fmt.Errorf("lower: staged field changes physical width")
	}
	for ordinal := slots - 1; ordinal >= 0; ordinal-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base + ordinal, Pos: stmt.At})
	}
	for ordinal := start; ordinal < len(l.instrs); ordinal++ {
		l.instrs[ordinal].ReleaseInstallSource = source
	}
	if f.aggregateOverwriteGroupsV1 == nil {
		f.aggregateOverwriteGroupsV1 = map[string][]ir.IRInstr{}
	}
	if len(f.aggregateOverwriteGroupsV1[source]) != 0 {
		return true, fmt.Errorf("lower: repeated stage installation source")
	}
	f.aggregateOverwriteGroupsV1[source] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	l.clearMovedOwnedLocalRange(target.Base, target.SlotCount)
	return true, nil
}
