package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

type canonicalAggregateClaimV1 struct {
	produce   ir.IRReleasePlanRefV1
	transfers []ir.IRReleasePlanRefV1
	sources   []string
	targets   []string
	inputs    []ir.IRInstr
	restore   *canonicalRestoreClaimV1
}

func (f *canonicalReleaseFunction) prepareAggregateClaimsV1(
	fn plir.Function, pool releasecontract.ReleaseDescriptorPoolV1,
) error {
	if err := plir.VerifyAggregateOverwriteContinuityV1(fn); err != nil {
		return err
	}
	hasClaims := false
	for _, op := range fn.Ops {
		hasClaims = hasClaims || len(op.AggregateTransfers) != 0
	}
	if !hasClaims {
		return nil
	}
	if err := plir.VerifyAggregateReleaseContinuityV1(fn, pool); err != nil {
		return err
	}
	for _, binding := range fn.ReleaseBindings {
		if native, ok := f.bindings[binding.ID]; !ok || !reflect.DeepEqual(native.binding, binding) {
			return fmt.Errorf("lower: aggregate claim binding differs from verified PLIR")
		}
	}
	f.aggregateClaimsV1 = map[string]*canonicalAggregateClaimV1{}
	for _, op := range fn.Ops {
		if len(op.AggregateTransfers) == 0 {
			continue
		}
		claim := &canonicalAggregateClaimV1{}
		transfers := map[string]ir.IRReleasePlanRefV1{}
		for _, plan := range f.expected {
			if plan.ActionID != op.ID {
				continue
			}
			switch plan.Role {
			case plir.ReleaseUseProduce:
				if claim.produce.PlanID != "" {
					return fmt.Errorf("lower: aggregate claim has multiple produce plans")
				}
				claim.produce = releasePlanIRRef(plan)
			case plir.ReleaseUseTransfer:
				if _, duplicate := transfers[plan.BindingID]; duplicate {
					return fmt.Errorf("lower: aggregate claim has duplicate transfer plans")
				}
				transfers[plan.BindingID] = releasePlanIRRef(plan)
			default:
				return fmt.Errorf("lower: aggregate claim has an invalid release role")
			}
		}
		target, ok := f.bindings[claim.produce.BindingID]
		if !ok || target.entry || !target.composite ||
			len(target.binding.Tokens) != len(op.AggregateTransfers) ||
			len(transfers) != len(op.AggregateTransfers) {
			return fmt.Errorf("lower: aggregate claim lacks exact produce/transfer coverage")
		}
		for _, plan := range f.expected {
			if plan.BindingID == target.binding.ID && plan.Role != plir.ReleaseUseProduce &&
				plan.Role != plir.ReleaseUseConsume {
				restored := false
				for _, operation := range fn.Ops {
					restored = restored || plan.Role == plir.ReleaseUseTransfer &&
						operation.ID == plan.ActionID && operation.AggregateFieldRestore != nil &&
						operation.AggregateFieldRestore.PreviousBindingID == plan.BindingID
				}
				if restored {
					continue
				}
				if plan.Role != plir.ReleaseUseDrop {
					return canonicalReleaseUnsupported(f.name, "unsupported aggregate claim terminal")
				}
			}
		}
		for index, row := range op.AggregateTransfers {
			source, ok := f.bindings[row.SourceBindingID]
			transfer, transferred := transfers[row.SourceBindingID]
			if !ok || !transferred || source.storage != canonicalReleaseStorageAllocation ||
				source.tokenValueID != row.SourceTokenValueID ||
				target.binding.Tokens[index].LeafPath != row.TargetLeafPath {
				return fmt.Errorf("lower: aggregate claim source token differs from its plan")
			}
			claim.transfers = append(claim.transfers, transfer)
			claim.sources = append(claim.sources, source.tokenValueID)
			claim.targets = append(claim.targets, target.binding.Tokens[index].TokenValueID)
		}
		if _, duplicate := f.aggregateClaimsV1[target.binding.ID]; duplicate {
			return fmt.Errorf("lower: aggregate binding has multiple claims")
		}
		f.aggregateClaimsV1[target.binding.ID] = claim
		f.aggregateClaimOrderV1 = append(f.aggregateClaimOrderV1, target.binding.ID)
	}
	return nil
}

func (f *canonicalReleaseFunction) aggregateClaimInputsV1(
	bindingID string, pos frontend.Position,
) ([]ir.IRInstr, error) {
	claim := f.aggregateClaimsV1[bindingID]
	if claim == nil {
		return nil, fmt.Errorf("lower: non-entry aggregate lacks a verified ownership claim")
	}
	if len(claim.inputs) != 0 {
		return nil, fmt.Errorf("lower: aggregate ownership claim already emitted")
	}
	if len(claim.sources) == 0 || len(claim.sources) != len(claim.targets) ||
		claim.restore == nil && len(claim.sources) != len(claim.transfers) {
		return nil, fmt.Errorf("lower: aggregate ownership claim has incomplete token moves")
	}
	occupied := map[int]bool{}
	for _, source := range claim.sources {
		local, ok := f.tokenLocals[source]
		if !ok || local < 0 || occupied[local] {
			return nil, fmt.Errorf("lower: aggregate source token locals overlap or are missing")
		}
		occupied[local] = true
	}
	for _, target := range claim.targets {
		local, ok := f.tokenLocals[target]
		if !ok || local < 0 || occupied[local] {
			return nil, fmt.Errorf("lower: aggregate target token locals overlap or are missing")
		}
		occupied[local] = true
	}
	inputs := make([]ir.IRInstr, 0, 2*len(claim.sources))
	for index, source := range claim.sources {
		sourceLocal, sourceOK := f.tokenLocals[source]
		targetLocal, targetOK := f.tokenLocals[claim.targets[index]]
		if !sourceOK || !targetOK || sourceLocal < 0 || targetLocal < 0 || sourceLocal == targetLocal {
			return nil, fmt.Errorf("lower: aggregate claim lacks distinct source/target token locals")
		}
		transfer := ir.IRReleasePlanRefV1{}
		if claim.restore == nil {
			transfer = claim.transfers[index]
		} else {
			transfer = claim.restore.replacementTransfers[index]
		}
		inputs = append(inputs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: sourceLocal, Pos: pos,
				ReleaseTransferPlan: transfer, HasOwnerToken: true,
				OwnerTokenLocal: sourceLocal},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: targetLocal, Pos: pos,
				HasOwnerToken: true, OwnerTokenLocal: targetLocal})
	}
	if claim.restore != nil {
		inputs[len(inputs)-1].ReleaseTransferPlan = claim.restore.oldTransfer
	}
	state, err := f.aggregateClaimStateInputsV1(bindingID, pos)
	if err != nil {
		return nil, err
	}
	inputs = append(inputs, state...)
	inputs[len(inputs)-1].ReleaseProducePlan = claim.produce
	return inputs, nil
}

func (f *canonicalReleaseFunction) aggregateClaimMatchesAtV1(
	fn ir.IRFunc, end int, bindingID string,
) bool {
	claim := f.aggregateClaimsV1[bindingID]
	if claim == nil || len(claim.inputs) == 0 || end < len(claim.inputs)-1 || end >= len(fn.Instrs) {
		return false
	}
	for offset, expected := range claim.inputs {
		if !reflect.DeepEqual(fn.Instrs[end-len(claim.inputs)+1+offset], expected) {
			return false
		}
	}
	return true
}

func (f *canonicalReleaseFunction) validAggregateClaimProduceV1(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) bool {
	claim := f.aggregateClaimsV1[ref.BindingID]
	return claim != nil && ref == claim.produce &&
		f.aggregateClaimMatchesAtV1(fn, index, ref.BindingID)
}

func (f *canonicalReleaseFunction) validAggregateClaimTransferV1(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) bool {
	for bindingID, claim := range f.aggregateClaimsV1 {
		if claim.restore != nil {
			offset := -1
			for ordinal, transfer := range claim.restore.replacementTransfers {
				if ref == transfer {
					offset = 2 * ordinal
				}
			}
			if ref == claim.restore.oldTransfer {
				offset = 2*len(claim.sources) - 1
			}
			if offset >= 0 && f.aggregateClaimMatchesAtV1(fn,
				index-offset+len(claim.inputs)-1, bindingID) {
				return true
			}
			continue
		}
		for ordinal, transfer := range claim.transfers {
			if ref == transfer && f.aggregateClaimMatchesAtV1(
				fn, index-ordinal*2+len(claim.inputs)-1, bindingID,
			) {
				return true
			}
		}
	}
	return false
}
