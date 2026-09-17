package lower

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func (f *canonicalReleaseFunction) installLocalAggregateStateV1(l *lowerer) error {
	var values []string
	seen := map[string]string{}
	for _, binding := range f.bindings {
		if binding.entry || !binding.composite {
			continue
		}
		for _, flag := range binding.binding.DropFlags {
			if flag.Mode != releasecontract.ReleaseDropFlagBitset {
				continue
			}
			if owner, exists := seen[flag.StateValueID]; exists {
				if owner != binding.binding.ID {
					return fmt.Errorf("lower: local aggregate state aliases another root")
				}
				continue
			}
			if _, exists := f.dropStateLocals[flag.StateValueID]; exists {
				return fmt.Errorf("lower: local aggregate state aliases an entry word")
			}
			seen[flag.StateValueID] = binding.binding.ID
			values = append(values, flag.StateValueID)
		}
	}
	sort.Strings(values)
	for _, value := range values {
		f.dropStateLocals[value] = l.allocScratchSlots(1)
	}
	return nil
}

func (f *canonicalReleaseFunction) aggregateClaimStateInputsV1(
	bindingID string, pos frontend.Position,
) ([]ir.IRInstr, error) {
	flags := f.bindings[bindingID].binding.DropFlags
	words, err := canonicalDropStateWordsV1(flags)
	if err != nil {
		return nil, err
	}
	var inputs []ir.IRInstr
	for index, word := range words {
		if word.source == "" {
			continue // Constant flags require no mutable local.
		}
		local, exists := f.dropStateLocals[word.source]
		if !exists {
			return nil, fmt.Errorf("lower: aggregate claim has no destination state word")
		}
		var value uint64
		for _, flag := range flags {
			if int(flag.WordIndex) == index {
				value |= uint64(1) << flag.BitIndex
			}
		}
		inputs = append(inputs,
			ir.IRInstr{Kind: ir.IRConstU64, ImmU64: value, Pos: pos},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: local, Pos: pos})
	}
	return inputs, nil
}
