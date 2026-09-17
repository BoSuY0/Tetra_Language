package lower

import (
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
)

func (l *lowerer) emitCanonicalLocalAggregateClaimsV1(
	releases []allocplan.ReleasePlanV1, pos frontend.Position,
) error {
	f := l.canonicalRelease
	needed := map[string]bool{}
	for _, release := range releases {
		binding := f.bindings[release.BindingID]
		if binding.composite && !binding.entry {
			needed[release.BindingID] = true
		}
	}
	// Claims follow PLIR construction order; cleanup itself follows the reverse
	// lexical owner order. All original leaf births retire before root cleanup.
	for _, id := range f.aggregateClaimOrderV1 {
		if !needed[id] || len(f.aggregateClaimsV1[id].inputs) != 0 {
			continue
		}
		inputs, err := f.aggregateClaimInputsV1(id, pos)
		if err != nil {
			return err
		}
		f.aggregateClaimsV1[id].inputs = inputs
		for _, instr := range inputs {
			l.emit(instr)
		}
	}
	return nil
}

func (l *lowerer) emitCanonicalLocalAggregateDropClaimV1(
	bindingID string, pos frontend.Position,
) error {
	f := l.canonicalRelease
	binding := f.bindings[bindingID]
	if binding.entry || !binding.composite {
		return nil
	}
	if f.compositeLifecycleBirthV1(bindingID) != "" {
		return nil
	}
	claim := f.aggregateClaimsV1[bindingID]
	if claim != nil && len(claim.inputs) != 0 {
		return nil
	}
	inputs, err := f.aggregateClaimInputsV1(bindingID, pos)
	if err != nil {
		return err
	}
	claim.inputs = inputs
	for _, instr := range inputs {
		l.emit(instr)
	}
	return nil
}
