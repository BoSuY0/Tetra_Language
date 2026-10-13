package validation

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// Expand only reachable descriptor arms. An absent outer optional never
// invents values for its inner discriminators, and an empty enum arm never
// acquires a payload capability.
func (chain *guardedConsumedChainV2) buildStatesV2(
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	chain.arities = map[string]uint32{}
	copyValues := func(values map[int]int32) map[int]int32 {
		out := make(map[int]int32, len(values)+1)
		for slot, value := range values {
			out[slot] = value
		}
		return out
	}
	var expand func(string, string, map[int]int32) ([]map[int]int32, error)
	expand = func(id, path string, values map[int]int32) ([]map[int]int32, error) {
		descriptor := descriptors[id]
		if descriptor.Action.Kind == releasecontract.ReleaseActionIsland ||
			descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
			return []map[int]int32{values}, nil
		}
		slot := -1
		for _, leaf := range chain.proof.Leaves {
			for _, guard := range leaf.Guards {
				if guard.Path == path {
					if slot >= 0 && slot != guard.Offset {
						return nil, fmt.Errorf("consumed Island states: changed checked discriminator")
					}
					slot = guard.Offset
				}
			}
		}
		if slot < 0 {
			return nil, fmt.Errorf("consumed Island states: missing checked discriminator")
		}
		var states []map[int]int32
		if descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional {
			absent := copyValues(values)
			absent[slot] = 0
			present := copyValues(values)
			present[slot] = 1
			childPath := "value"
			if path != "" {
				childPath = path + ".value"
			}
			children, err := expand(descriptor.Children[0].DescriptorID, childPath, present)
			if err != nil {
				return nil, err
			}
			return append([]map[int]int32{absent}, children...), nil
		}
		if descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum || descriptor.Layout.Arity > 1024 {
			return nil, fmt.Errorf("consumed Island states: unproved enum state expansion")
		}
		chain.arities[path] = descriptor.Layout.Arity
		for ordinal := uint32(0); ordinal < descriptor.Layout.Arity; ordinal++ {
			arm := copyValues(values)
			arm[slot] = int32(ordinal)
			arms := []map[int]int32{arm}
			for _, child := range descriptor.Children {
				if *child.Guards[0].ExpectedOrdinal != int32(ordinal) {
					continue
				}
				childPath := child.Path
				if path != "" {
					childPath = path + "." + child.Path
				}
				var next []map[int]int32
				for _, values := range arms {
					expanded, err := expand(child.DescriptorID, childPath, values)
					if err != nil {
						return nil, err
					}
					next = append(next, expanded...)
					if len(next) > 1024 {
						return nil, fmt.Errorf("consumed Island states: state expansion exceeds proof bound")
					}
				}
				arms = next
			}
			states = append(states, arms...)
			if len(states) > 1024 {
				return nil, fmt.Errorf("consumed Island states: state expansion exceeds proof bound")
			}
		}
		return states, nil
	}
	states, err := expand(chain.proof.RootDescriptor, "", map[int]int32{})
	if err != nil || len(states) == 0 {
		return fmt.Errorf("consumed Island states: no complete checked entry states: %v", err)
	}
	for _, values := range states {
		for _, owner := range chain.owners {
			if _, err := chain.activeV2(owner, func(slot int) (int32, bool) {
				value, found := values[slot-chain.rootLocal]
				return value, found
			}); err != nil {
				return fmt.Errorf("consumed Island states: incomplete checked arm: %w", err)
			}
		}
	}
	chain.states = states
	return nil
}

func (chain *guardedConsumedChainV2) activeV2(
	owner ir.IROwnedParam, valueAt func(int) (int32, bool),
) (bool, error) {
	var paths []string
	for _, leaf := range chain.proof.Leaves {
		if leaf.BindingID == owner.ReleaseBinding.BindingID {
			for _, guard := range leaf.Guards {
				paths = append(paths, guard.Path)
			}
		}
	}
	if len(paths) != len(owner.Guards) {
		return false, fmt.Errorf("guarded entry binding lost")
	}
	for i, guard := range owner.Guards {
		value, known := valueAt(chain.rootLocal + guard.Slot)
		if !known {
			return false, fmt.Errorf("guarded entry discriminator lost")
		}
		switch guard.Kind {
		case ir.IRIslandResultOptionalPresentV2:
			if value != 0 && value != 1 {
				return false, fmt.Errorf("guarded entry presence lost")
			}
			if value == 0 {
				return false, nil
			}
		case ir.IRIslandResultEnumTagEqV2:
			arity := chain.arities[paths[i]]
			if value < 0 || uint32(value) >= arity || arity == 0 {
				return false, fmt.Errorf("guarded entry arm lost")
			}
			if value != guard.ExpectedOrdinal {
				return false, nil
			}
		default:
			return false, fmt.Errorf("guarded entry guard kind lost")
		}
	}
	return true, nil
}

func (chain *guardedConsumedChainV2) initialStatesV2(base []string) []islandLifetimeState {
	states := make([]islandLifetimeState, 0, len(chain.states))
	for _, values := range chain.states {
		locals := append([]string(nil), base...)
		for _, owner := range chain.owners {
			if owner.OwnershipDomain == ir.IROwnershipDomainIsland {
				locals[owner.Local] = ""
			}
		}
		for slot, value := range values {
			locals[chain.rootLocal+slot] = islandI32ConstTag(value)
		}
		for _, owner := range chain.owners {
			active, err := chain.activeV2(owner, func(slot int) (int32, bool) {
				return islandI32ConstValue(locals[slot])
			})
			if active && err == nil && owner.OwnershipDomain == ir.IROwnershipDomainIsland {
				locals[owner.Local] = guardedIslandParamTagV2(owner.Local, owner.ReleaseBinding.BindingID)
			}
		}
		states = append(states, islandLifetimeState{locals: locals, freed: map[string]bool{}})
	}
	return states
}

func (chain *guardedConsumedChainV2) terminalV2(fn ir.IRFunc, cur islandLifetimeState) error {
	for _, owner := range chain.owners {
		active, err := chain.activeV2(owner, func(slot int) (int32, bool) {
			return islandI32ConstValue(cur.locals[slot])
		})
		if err != nil {
			return fmt.Errorf("allocation lowering validation: %s %s", fn.Name, err)
		}
		if active && owner.OwnershipDomain == ir.IROwnershipDomainIsland &&
			!cur.freed[guardedIslandParamTagV2(owner.Local, owner.ReleaseBinding.BindingID)] {
			return fmt.
				Errorf("allocation lowering validation: %s active guarded entry was not released", fn.Name)
		}
	}
	return nil
}
