package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

type canonicalRestoreClaimV1 struct {
	oldTransfer          ir.IRReleasePlanRefV1
	replacementTransfers map[int]ir.IRReleasePlanRefV1
}

type canonicalFieldRestoreV1 struct {
	root, leaf, incoming, targetBinding string
}

func (f *canonicalReleaseFunction) prepareAggregateFieldRestoresV1(fn plir.Function) error {
	for _, op := range fn.Ops {
		restore := op.AggregateFieldRestore
		if restore == nil {
			continue
		}
		claim := &canonicalAggregateClaimV1{restore: &canonicalRestoreClaimV1{
			replacementTransfers: map[int]ir.IRReleasePlanRefV1{},
		}}
		replacements := map[string]string{restore.LeafPath: restore.ReplacementBindingID}
		for _, stage := range restore.Stages {
			replacements[stage.LeafPath] = stage.BindingID
		}
		transfers := map[string]ir.IRReleasePlanRefV1{}
		for _, plan := range f.expected {
			if plan.ActionID != op.ID {
				continue
			}
			switch {
			case plan.Role == plir.ReleaseUseProduce:
				claim.produce = releasePlanIRRef(plan)
			case plan.Role == plir.ReleaseUseTransfer && plan.BindingID == restore.PreviousBindingID:
				claim.restore.oldTransfer = releasePlanIRRef(plan)
			case plan.Role == plir.ReleaseUseTransfer:
				transfers[plan.BindingID] = releasePlanIRRef(plan)
			default:
				return fmt.Errorf("lower: unexpected field restoration plan")
			}
		}
		old, oldOK := f.bindings[restore.PreviousBindingID]
		next, nextOK := f.bindings[restore.ReplacementBindingID]
		target, targetOK := f.bindings[claim.produce.BindingID]
		if !oldOK || !nextOK || !targetOK || !old.composite || !target.composite ||
			old.entry || target.entry || next.storage != canonicalReleaseStorageAllocation ||
			next.composite || len(old.binding.Tokens) != len(target.binding.Tokens) ||
			claim.restore.oldTransfer.PlanID == "" || len(transfers) != len(replacements) {
			return fmt.Errorf("lower: incomplete native field restoration authority")
		}
		for ordinal, token := range target.binding.Tokens {
			source := old.binding.Tokens[ordinal].TokenValueID
			if id, replaced := replacements[token.LeafPath]; replaced {
				incoming := f.bindings[id]
				if incoming.composite || incoming.storage != canonicalReleaseStorageAllocation ||
					incoming.tokenValueID == "" || transfers[id].PlanID == "" {
					return fmt.Errorf("lower: restored leaf lacks its exact allocation transfer")
				}
				source = incoming.tokenValueID
				claim.restore.replacementTransfers[ordinal] = transfers[id]
			}
			claim.sources = append(claim.sources, source)
			claim.targets = append(claim.targets, token.TokenValueID)
		}
		if len(claim.restore.replacementTransfers) != len(replacements) {
			return fmt.Errorf("lower: restored field has no physical token ordinal")
		}
		if f.aggregateClaimsV1 == nil {
			f.aggregateClaimsV1 = map[string]*canonicalAggregateClaimV1{}
		}
		if f.fieldRestoresV1 == nil {
			f.fieldRestoresV1 = map[string]canonicalFieldRestoreV1{}
		}
		if f.aggregateClaimsV1[target.binding.ID] != nil ||
			f.fieldRestoresV1[op.Source].targetBinding != "" {
			return fmt.Errorf("lower: duplicate field restoration generation or source")
		}
		f.aggregateClaimsV1[target.binding.ID] = claim
		f.aggregateClaimOrderV1 = append(f.aggregateClaimOrderV1, target.binding.ID)
		f.fieldRestoresV1[op.Source] = canonicalFieldRestoreV1{
			root: old.localName, leaf: restore.LeafPath, incoming: next.localName,
			targetBinding: target.binding.ID,
		}
	}
	return nil
}

func (l *lowerer) lowerAggregateFieldRestoreV1(stmt *frontend.AssignStmt) (bool, error) {
	f := l.canonicalRelease
	if f == nil {
		return false, nil
	}
	source := releaseSource(stmt.At)
	restore, planned := f.fieldRestoresV1[source]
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
	if !named || !direct || root.Name != restore.root || incoming.Name != restore.incoming ||
		strings.Join(fields, "/") != restore.leaf || len(f.dropBySource[source]) != 0 ||
		len(f.transferBySource[source]) != 0 || len(f.produceBySource[source]) != 0 {
		return true, fmt.Errorf("lower: field restoration differs from checked source and plans")
	}
	target, err := l.resolveLValue(stmt.Target)
	if err != nil {
		return true, err
	}
	if target.Global || target.SlotCount != 2 {
		return true, fmt.Errorf("lower: restoration needs a local slice field")
	}
	start := len(l.instrs)
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != target.SlotCount {
		return true, fmt.Errorf("lower: restoration changes the field physical width")
	}
	for ordinal := slots - 1; ordinal >= 0; ordinal-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base + ordinal, Pos: stmt.At})
	}
	inputs, err := f.aggregateClaimInputsV1(restore.targetBinding, stmt.At)
	if err != nil {
		return true, err
	}
	for ordinal := range inputs {
		inputs[ordinal].ReleaseInstallSource = source
		l.emit(inputs[ordinal])
	}
	f.aggregateClaimsV1[restore.targetBinding].inputs = inputs
	for ordinal := start; ordinal < len(l.instrs); ordinal++ {
		l.instrs[ordinal].ReleaseInstallSource = source
	}
	if f.aggregateOverwriteGroupsV1 == nil {
		f.aggregateOverwriteGroupsV1 = map[string][]ir.IRInstr{}
	}
	if len(f.aggregateOverwriteGroupsV1[source]) != 0 {
		return true, fmt.Errorf("lower: repeated restoration installation source")
	}
	f.aggregateOverwriteGroupsV1[source] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	l.clearMovedOwnedLocalRange(target.Base, target.SlotCount)
	return true, nil
}
