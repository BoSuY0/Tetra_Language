package plir

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// IslandConsumedParamProofV2 retains the checked slot layout alongside the
// descriptor ancestry. A descriptor alone has no physical payload offsets.
// Explicit v2 and the exact named nested Island route emit this source proof.
type IslandConsumedParamProofV2 struct {
	ParamIndex     int                              `json:"param_index"`
	RootName       string                           `json:"root_name"`
	RootType       string                           `json:"root_type"`
	RootDescriptor string                           `json:"root_descriptor"`
	RootOffset     int                              `json:"root_offset"`
	RootSlots      int                              `json:"root_slots"`
	Leaves         []IslandConsumedParamLeafProofV2 `json:"leaves"`
}

type IslandConsumedParamLeafProofV2 struct {
	Path          string                          `json:"path"`
	TypeName      string                          `json:"type_name"`
	Offset        int                             `json:"offset"`
	Slots         int                             `json:"slots"`
	ValueID       string                          `json:"value_id"`
	BirthID       string                          `json:"birth_id"`
	BindingID     string                          `json:"binding_id"`
	BindingDigest string                          `json:"binding_digest"`
	DescriptorID  string                          `json:"descriptor_id"`
	Guards        []semantics.OwnedReleaseGuardV2 `json:"guards"`
}

func CloneIslandConsumedParamProofV2(proof IslandConsumedParamProofV2) IslandConsumedParamProofV2 {
	proof.Leaves = append([]IslandConsumedParamLeafProofV2(nil), proof.Leaves...)
	for i := range proof.Leaves {
		proof.Leaves[i].Guards = append([]semantics.OwnedReleaseGuardV2(nil), proof.Leaves[i].Guards...)
	}
	return proof
}

func (b *builder) bindIslandConsumedParamProofsV2(fn *Function) error {
	if b == nil || fn == nil || fn.Summary == nil ||
		fn.ReleaseUnsupported != nil {
		return nil
	}
	for index, rootName := range fn.Summary.ParamNames {
		if index >= len(fn.Summary.ParamOwnership) || fn.Summary.ParamOwnership[index] != "consume" {
			continue
		}
		local, found := b.fn.Locals[rootName]
		if !found || !b.fn.ExplicitMemoryRuntimeV2 &&
			!semantics.IslandEnumNestedConsumedParamV12(
				b.fn, rootName, local.TypeName, b.types,
			) {
			continue
		}
		leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(local.TypeName, b.types)
		hasIsland := false
		for _, leaf := range leaves {
			hasIsland = hasIsland || leaf.TypeName == "island" && len(leaf.Guards) > 0
		}
		if !supported || !hasIsland {
			continue
		}
		if index >= len(fn.Summary.ParamReleaseDescriptors) ||
			fn.Summary.ParamReleaseDescriptors[index] == nil || local.Base < 0 || local.SlotCount < 2 {
			return fmt.Errorf("plir: %s consumed Island parameter lacks checked root layout", fn.Name)
		}
		proof := IslandConsumedParamProofV2{
			ParamIndex: index, RootName: rootName, RootType: local.TypeName,
			RootDescriptor: fn.Summary.ParamReleaseDescriptors[index].DescriptorID,
			RootOffset:     local.Base, RootSlots: local.SlotCount,
		}
		for _, leaf := range leaves {
			if !semantics.IslandConsumedGuardChainV2(local.TypeName, leaf, b.types) {
				return fmt.Errorf("plir: %s consumed Island leaf lacks checked ordered guards", fn.Name)
			}
			matches := 0
			var binding ReleaseBindingV1
			for _, candidate := range fn.ReleaseBindings {
				if candidate.ValueID == "param:"+rootName+"."+leaf.Path &&
					candidate.BirthID == "entry:param:"+rootName+"."+leaf.Path {
					binding, matches = candidate, matches+1
				}
			}
			info := b.types[leaf.TypeName]
			if matches != 1 || info == nil || info.SlotCount < 1 || binding.TypeName != leaf.TypeName {
				return fmt.Errorf("plir: %s consumed Island leaf lacks exact checked birth", fn.Name)
			}
			proof.Leaves = append(proof.Leaves, IslandConsumedParamLeafProofV2{
				Path: leaf.Path, TypeName: leaf.TypeName, Offset: leaf.Offset, Slots: info.SlotCount,
				ValueID: binding.ValueID, BirthID: binding.BirthID,
				BindingID: binding.ID, BindingDigest: binding.Digest, DescriptorID: binding.DescriptorID,
				Guards: append([]semantics.OwnedReleaseGuardV2(nil), leaf.Guards...),
			})
		}
		fn.IslandConsumedParamsV2 = append(fn.IslandConsumedParamsV2, proof)
	}
	return nil
}

// VerifyIslandConsumedParamProofV2 checks every descriptor leaf and every
// ordered child-edge guard. Physical validation compares all retained checked
// offsets with the IR entry and the caller's authenticated root transport.
func VerifyIslandConsumedParamProofV2(
	proof IslandConsumedParamProofV2,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	refuse :=
		func() error { return fmt.Errorf("consumed Island source: checked guard chain mismatch") }
	leaves, supported := nestedConsumedParamDescriptorLeavesV2(proof.RootDescriptor, descriptors)
	if !supported || proof.ParamIndex < 0 || proof.RootName == "" ||
		strings.ContainsAny(proof.RootName, ".:/\\ \t\n\r") || proof.RootType == "" ||
		proof.RootOffset < 0 || proof.RootSlots < 2 || len(leaves) != len(proof.Leaves) {
		return refuse()
	}
	seen := map[string]bool{}
	hasIsland := false
	for _, leaf := range proof.Leaves {
		want, found := leaves[leaf.Path]
		if !found || seen[leaf.Path] || leaf.DescriptorID != want.descriptorID ||
			leaf.TypeName !=
				want.typeName && !(want.typeName == "allocation" && strings.HasPrefix(leaf.TypeName, "[]")) ||
			leaf.Offset < 0 || leaf.Slots < 1 || leaf.Offset+leaf.Slots > proof.RootSlots ||
			leaf.ValueID != "param:"+proof.RootName+"."+leaf.Path || leaf.BirthID != "entry:"+leaf.ValueID ||
			leaf.BindingID == "" || leaf.BindingDigest == "" || len(leaf.Guards) == 0 {
			return refuse()
		}
		seen[leaf.Path] = true
		hasIsland = hasIsland || leaf.TypeName == "island"
		id, remaining, path := proof.RootDescriptor, leaf.Path, ""
		for _, guard := range leaf.Guards {
			descriptor, found := descriptors[id]
			if !found || guard.Path != path || guard.Offset < 0 || guard.Offset >= proof.RootSlots ||
				guard.Offset >= leaf.Offset && guard.Offset < leaf.Offset+leaf.Slots {
				return refuse()
			}
			matches := 0
			var edge releasecontract.ReleaseChildV1
			var rest string
			for _, child := range descriptor.Children {
				childRest, matched := strings.CutPrefix(remaining, child.Path+".")
				if remaining == child.Path {
					childRest, matched = "", true
				}
				if matched {
					edge, rest, matches = child, childRest, matches+1
				}
			}
			if matches != 1 || len(edge.Guards) != 1 || edge.Guards[0].Kind != guard.Kind {
				return refuse()
			}
			switch descriptor.Layout.Kind {
			case releasecontract.ReleaseLayoutOptional:
				if guard.Kind != releasecontract.ReleaseGuardOptionalPresent || guard.ExpectedOrdinal != 0 ||
					edge.Guards[0].ValuePath != "value" || edge.Guards[0].ExpectedOrdinal != nil ||
					path == "" && guard.Offset != proof.RootSlots-1 {
					return refuse()
				}
			case releasecontract.ReleaseLayoutEnum:
				if guard.Kind != releasecontract.ReleaseGuardEnumTagEq || edge.Guards[0].ValuePath != "tag" ||
					edge.Guards[0].
						ExpectedOrdinal == nil || *edge.Guards[0].ExpectedOrdinal != guard.ExpectedOrdinal ||
					path == "" && guard.Offset != 0 {
					return refuse()
				}
			default:
				return refuse()
			}
			if path != "" {
				path += "."
			}
			path += edge.Path
			id, remaining = edge.DescriptorID, rest
		}
		if id != leaf.DescriptorID || remaining != "" || path != leaf.Path {
			return refuse()
		}
	}
	if !hasIsland {
		return refuse()
	}
	return nil
}

func CheckedIslandConsumedParamProofV2(
	fn Function, paramIndex int,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (IslandConsumedParamProofV2, error) {
	var proof IslandConsumedParamProofV2
	matches := 0
	for _, candidate := range fn.IslandConsumedParamsV2 {
		if candidate.ParamIndex == paramIndex {
			proof, matches = candidate, matches+1
		}
	}
	if !fn.ExplicitMemoryRuntimeV2 || matches != 1 || fn.Summary == nil ||
		paramIndex < 0 || paramIndex >= len(fn.Summary.ParamNames) ||
		paramIndex >= len(fn.Summary.ParamTypes) || paramIndex >= len(fn.Summary.ParamOwnership) ||
		paramIndex >= len(fn.Summary.ParamReleaseDescriptors) ||
		proof.RootName !=
			fn.Summary.ParamNames[paramIndex] || proof.RootType != fn.Summary.ParamTypes[paramIndex] ||
		fn.Summary.ParamOwnership[paramIndex] != "consume" ||
		fn.Summary.ParamReleaseDescriptors[paramIndex] == nil ||
		fn.Summary.ParamReleaseDescriptors[paramIndex].Kind != releasecontract.DescriptorRefConcrete ||
		proof.RootDescriptor != fn.Summary.ParamReleaseDescriptors[paramIndex].DescriptorID {
		return proof, fmt.Errorf("consumed Island source: missing explicit checked parameter")
	}
	if err := VerifyIslandConsumedParamProofV2(proof, descriptors); err != nil {
		return proof, err
	}
	for _, leaf := range proof.Leaves {
		matches := 0
		for _, binding := range fn.ReleaseBindings {
			if binding.ID == leaf.BindingID && binding.Digest == leaf.BindingDigest &&
				binding.ValueID == leaf.ValueID && binding.BirthID == leaf.BirthID &&
				binding.TypeName == leaf.TypeName && binding.DescriptorID == leaf.DescriptorID {
				matches++
			}
		}
		if matches != 1 {
			return proof, fmt.Errorf("consumed Island source: checked leaf binding mismatch")
		}
	}
	return CloneIslandConsumedParamProofV2(proof), nil
}

func verifyIslandConsumedParamProofsV2(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	for _, proof := range fn.IslandConsumedParamsV2 {
		var want IslandConsumedParamProofV2
		var err error
		if fn.ExplicitMemoryRuntimeV2 {
			want, err = CheckedIslandConsumedParamProofV2(fn, proof.ParamIndex, descriptors)
		} else {
			want, err = CheckedNamedNestedIslandConsumedParamProofV12(
				fn, proof.ParamIndex, descriptors,
			)
		}
		if err != nil || !reflect.DeepEqual(proof, want) {
			return fmt.Errorf("plir verifier: %s consumed Island source proof mismatch", fn.Name)
		}
	}
	return nil
}
