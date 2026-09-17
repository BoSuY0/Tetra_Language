package plir

import (
	"fmt"

	"tetra_language/compiler/internal/releasecontract"
)

func VerifyReleaseAssignmentContinuityV1(fn Function) error {
	bindings := map[string]releasecontract.ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		if _, duplicate := bindings[binding.ID]; duplicate {
			return fmt.Errorf("plir: duplicate assignment binding %q", binding.ID)
		}
		bindings[binding.ID] = binding
	}
	for _, op := range fn.Ops {
		if op.Kind != OpAssign {
			continue
		}
		for _, use := range op.ReleaseUses {
			if _, exists := bindings[use.BindingID]; !exists {
				return fmt.Errorf("plir: missing assignment binding %q", use.BindingID)
			}
		}
	}
	if err := verifyReleaseAssignContinuity(fn, bindings); err != nil {
		return err
	}
	return verifyReleaseMoveTokenContinuity(fn, bindings)
}

func releaseMovedDropFlagsV1(
	source []releasecontract.ReleaseDropFlagBindingV1, prefix string,
) []releasecontract.ReleaseDropFlagBindingV1 {
	flags := append([]releasecontract.ReleaseDropFlagBindingV1(nil), source...)
	states := map[string]string{}
	for index := range flags {
		flag := &flags[index]
		if flag.Mode != releasecontract.ReleaseDropFlagBitset {
			continue
		}
		state, exists := states[flag.StateValueID]
		if !exists {
			state = fmt.Sprintf("%s:%d", prefix, len(states))
			states[flag.StateValueID] = state
		}
		flag.StateValueID = state
	}
	return flags
}

func sameReleaseDropFlagTransferV1(
	source, target []releasecontract.ReleaseDropFlagBindingV1,
) bool {
	if len(source) != len(target) {
		return false
	}
	states, origins := map[string]string{}, map[string]string{}
	for index, from := range source {
		to := target[index]
		if from.Mode == releasecontract.ReleaseDropFlagBitset {
			if from.StateValueID == to.StateValueID || to.StateValueID == "" {
				return false
			}
			if mapped, exists := states[from.StateValueID]; exists && mapped != to.StateValueID {
				return false
			}
			if origin, exists := origins[to.StateValueID]; exists && origin != from.StateValueID {
				return false
			}
			states[from.StateValueID], origins[to.StateValueID] = to.StateValueID, from.StateValueID
			from.StateValueID = to.StateValueID
		}
		if from != to {
			return false
		}
	}
	return true
}

// Inout allocation authority leaves through the parameter writeback. Its final
// generation must not be included in ordinary function-exit cleanup.
func (b *builder) attachInoutAllocationReturnV1(op *Operation) {
	sig := b.funcs[b.fn.Name]
	for index, param := range b.fn.Decl.Params {
		if param.Ownership != "inout" || index >= len(sig.ParamReleaseDescriptors) ||
			len(sig.InoutSliceOwnerSummary[index]) == 0 {
			continue
		}
		ref := sig.ParamReleaseDescriptors[index]
		if ref == nil {
			continue
		}
		binding, live := b.releaseBindingForValue(param.Name)
		if !live {
			b.setReleaseError("plir: inout allocation parameter %q has no outgoing authority", param.Name)
			return
		}
		use, transferred := b.terminalReleaseUseForValue(
			param.Name, ReleaseUseTransfer, ref.DescriptorID,
		)
		if !transferred {
			return
		}
		op.Inputs = append(op.Inputs, binding.ValueID)
		op.ReleaseUses = append(op.ReleaseUses, use)
	}
}

func (p *cleanupPlanBuilder) markInoutAllocationReturnsV1(state *cleanupPlanState) {
	if p.builder == nil || p.builder.fn.Decl == nil {
		return
	}
	sig := p.builder.funcs[p.builder.fn.Name]
	for index, param := range p.builder.fn.Decl.Params {
		if param.Ownership == "inout" && index < len(sig.ParamReleaseDescriptors) &&
			sig.ParamReleaseDescriptors[index] != nil && len(sig.InoutSliceOwnerSummary[index]) != 0 {
			p.markTransferred(param.Name, state)
		}
	}
}
