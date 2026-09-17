package lower

import (
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type canonicalInactiveInoutV1 struct {
	plir.InactiveInoutArgumentV1
	owned map[string]plir.ReleaseBindingV1
	flags []releasecontract.ReleaseDropFlagBindingV1
}

func (f *canonicalReleaseFunction) prepareInactiveInoutV1(
	fn plir.Function, pool plir.ReleaseDescriptorPoolV1, signatures map[string]semantics.FuncSig,
) error {
	if err := plir.VerifyInactiveInoutInputsV1(fn, pool); err != nil {
		return err
	}
	for _, op := range fn.Ops {
		if len(op.InactiveInout) == 0 {
			continue
		}
		sig, known := signatures[op.CallTarget]
		for _, input := range op.InactiveInout {
			index := input.ParamIndex
			if !known || index < 0 || index >= len(sig.ParamOwnership) ||
				sig.ParamOwnership[index] != "inout" || index >= len(sig.ParamReleaseDescriptors) ||
				sig.ParamReleaseDescriptors[index] == nil ||
				sig.ParamReleaseDescriptors[index].DescriptorID != input.DescriptorID {
				return fmt.Errorf("lower: inactive inout input differs from checked callee contract")
			}
		}
		if f.inactiveInoutV1 == nil {
			f.inactiveInoutV1 = map[string][]canonicalInactiveInoutV1{}
		}
		key := op.Source + "\x00" + op.CallTarget
		if _, duplicate := f.inactiveInoutV1[key]; duplicate {
			return fmt.Errorf("lower: duplicate inactive inout call source")
		}
		for _, input := range op.InactiveInout {
			proof := canonicalInactiveInoutV1{InactiveInoutArgumentV1: input,
				owned: map[string]plir.ReleaseBindingV1{}}
			for _, origin := range fn.Ops {
				if origin.ID != input.ConstructorID {
					continue
				}
				for _, row := range origin.AggregateConstructor {
					for _, binding := range fn.ReleaseBindings {
						if binding.ID == row.SourceBindingID {
							proof.owned[row.TargetLeafPath] = binding
						}
					}
				}
			}
			for _, use := range op.ReleaseUses {
				for _, binding := range fn.ReleaseBindings {
					if use.Role == plir.ReleaseUseProduce && use.BindingID == binding.ID &&
						binding.ValueID == input.ValueID {
						proof.flags = append([]releasecontract.ReleaseDropFlagBindingV1(nil),
							binding.DropFlags...)
					}
				}
			}
			if _, err := canonicalDropStateWordsV1(proof.flags); err != nil {
				return fmt.Errorf("lower: inactive inout result flags: %w", err)
			}
			f.inactiveInoutV1[key] = append(f.inactiveInoutV1[key], proof)
		}
	}
	return nil
}

func (f *canonicalReleaseFunction) addInactiveInoutMetadataV1(
	call *frontend.CallExpr, abi *linuxX64OwnerTokenLoweringABI,
	params map[int]bool, expected map[callabi.OwnerTokenLaneV1]canonicalMetadataInputV1,
) error {
	for _, input := range f.inactiveInoutV1[releaseSource(call.At)+"\x00"+call.Name] {
		if input.ParamIndex < 0 || input.ParamIndex >= len(call.Args) || params[input.ParamIndex] {
			return fmt.Errorf("lower: inactive inout input overlaps allocation authority")
		}
		arg, named := call.Args[input.ParamIndex].(*frontend.IdentExpr)
		if !named || input.ValueID != "local:"+arg.Name {
			return fmt.Errorf("lower: inactive inout proof names a different argument")
		}
		count := 0
		for _, slot := range abi.paramTokenSlots() {
			if slot.Lane.Site != callabi.OwnerTokenLaneSiteInoutV1 ||
				slot.Lane.ParamIndex != input.ParamIndex {
				continue
			}
			if _, duplicate := expected[slot.Lane]; duplicate {
				return fmt.Errorf("lower: duplicate inactive inout metadata lane")
			}
			value := canonicalMetadataInputV1{constant: true, value: 0}
			switch slot.Lane.Kind {
			case callabi.OwnerTokenLaneAuthorityV1:
				if source, owned := input.owned[slot.Lane.LeafPath]; owned {
					local, exists := f.tokenLocals[source.Tokens[0].TokenValueID]
					if !exists || local < 0 {
						return fmt.Errorf("lower: mixed inout leaf has no authority local")
					}
					value = canonicalMetadataInputV1{local: local}
				}
			case callabi.OwnerTokenLaneDropStateV1:
				for _, flag := range input.flags {
					if _, owned := input.owned[flag.ValuePath]; !owned {
						continue
					}
					if flag.Mode != releasecontract.ReleaseDropFlagBitset || flag.BitIndex >= 64 {
						return fmt.Errorf("lower: mixed inout leaf has no exact live-state bit")
					}
					if flag.WordIndex == slot.Lane.StateWord {
						value.value |= uint64(1) << flag.BitIndex
					}
				}
			default:
				return fmt.Errorf("lower: unexpected inactive inout metadata lane")
			}
			// Borrowed leaves have zero tokens and clear live bits. Existing
			// owned leaves retain their exact token until callee cleanup.
			expected[slot.Lane] = value
			count++
		}
		if count == 0 {
			return fmt.Errorf("lower: inactive inout argument has no physical metadata lanes")
		}
		params[input.ParamIndex] = true
	}
	return nil
}

func (f *canonicalReleaseFunction) mixedInoutConsumesBindingV1(
	call *frontend.CallExpr, bindingID string,
) bool {
	for _, input := range f.inactiveInoutV1[releaseSource(call.At)+"\x00"+call.Name] {
		for _, source := range input.owned {
			if source.ID == bindingID {
				return true
			}
		}
	}
	return false
}
