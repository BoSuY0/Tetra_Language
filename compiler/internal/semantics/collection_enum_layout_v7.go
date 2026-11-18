package semantics

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics/model"
)

func collectionEnumElementLayoutV7(
	name string, types map[string]*TypeInfo,
) (*CollectionElementLayoutV1, error) {
	return collectionEnumElementLayoutWalkV8(name, types, map[string]bool{}, 1)
}

func collectionEnumElementLayoutWalkV8(
	name string, types map[string]*TypeInfo, active map[string]bool, depth int,
) (*CollectionElementLayoutV1, error) {
	if depth > collectionOwnerDepthLimitV7 || active[name] {
		return nil, fmt.Errorf("enum collection owner nesting exceeds limit %d or is cyclic",
			collectionOwnerDepthLimitV7)
	}
	active[name] = true
	defer delete(active, name)
	info := types[name]
	singleClosure := info != nil && info.Kind == TypeEnum && len(info.EnumCases) == 1 &&
		closureCarrierTypeV12(name)
	leafless := closureCollectionLeaflessCarrierV14(name, types)
	if info == nil || info.Kind != TypeEnum || info.SlotCount < 3 && !leafless ||
		info.SlotCount < 2 || len(info.EnumCases) < 2 && !singleClosure {
		return nil, fmt.Errorf("enum collection element '%s' requires an owning case and a tag", name)
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 && !leafless || info.SlotCount > 1024 ||
		len(info.EnumCases) > 64 {
		return nil, fmt.Errorf("enum collection element '%s' has unsupported guarded leaves", name)
	}
	guard := &model.CollectionEnumElementV7{
		ElementType: name, ValueBytes: uint32(info.SlotCount) * 8,
		FilledOffset: uint32(info.SlotCount) * 8, SingleCaseV12: singleClosure,
	}
	for _, variant := range info.EnumCases {
		caseLayout := model.CollectionEnumCaseV7{Ordinal: variant.Ordinal}
		if variant.Ordinal != int32(len(guard.Cases)) {
			return nil, fmt.Errorf("enum collection element '%s' has an invalid case ordinal", name)
		}
		for slot := 1; slot <= variant.SlotCount; slot++ {
			caseLayout.ValueOffsets = append(caseLayout.ValueOffsets, uint32(slot)*8)
		}
		guard.Cases = append(guard.Cases, caseLayout)
	}
	layout := aggregateValueLayoutV1(info.SlotCount)
	children := make([]*CollectionElementLayoutV1, len(leaves))
	nested := false
	next := guard.FilledOffset + 8
	for index, leaf := range leaves {
		if !(ownedAllocationSliceType(leaf.TypeName) || ownedStringLeafV7(leaf.TypeName, types) ||
			ownedCollectionReleaseV7(leaf.TypeName, types)) ||
			leaf.Offset < 1 ||
			leaf.Offset+2 > info.SlotCount || len(leaf.Guards) == 0 ||
			leaf.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			leaf.Guards[0].Offset != 0 || leaf.Guards[0].Path != "" {
			return nil, fmt.Errorf("enum collection leaf '%s' requires a root tag and an exact owner",
				leaf.Path)
		}
		ordinal := leaf.Guards[0].ExpectedOrdinal
		if ordinal < 0 || int(ordinal) >= len(guard.Cases) ||
			leaf.Offset+1 > len(guard.Cases[ordinal].ValueOffsets) {
			return nil, fmt.Errorf("enum collection leaf '%s' lies outside its active case", leaf.Path)
		}
		guard.Leaves = append(guard.Leaves, model.CollectionEnumLeafV7{
			Path: leaf.Path, TypeName: leaf.TypeName, Ordinal: ordinal,
			ValueOffset: uint32(leaf.Offset) * 8, TokenOffset: next, LiveOffset: next + 8,
		})
		if len(leaf.Guards) > 1 {
			guard.Leaves[len(guard.Leaves)-1].GuardsV10 = collectionLeafGuardsV10(leaf)
		}
		layout.OwnedLeaves = append(layout.OwnedLeaves, CollectionOwnedLeafLayoutV1{
			Path: leaf.Path, TypeName: leaf.TypeName, ValueOffset: uint32(leaf.Offset) * 8,
			TokenOffset: next, LiveOffset: next + 8,
		})
		if ownedCollectionReleaseV7(leaf.TypeName, types) {
			child, err := collectionElementLayoutV7(types[leaf.TypeName].ElemType,
				types, active, depth+1)
			if err != nil {
				return nil, err
			}
			children[index], nested = child, true
		}
		next += 16
	}
	guard.Stride, layout.Stride, layout.EnumV7 = next, next, guard
	if err := collectionNestedSumValuesV10(name, types, guard); err != nil {
		return nil, err
	}
	if nested {
		layout.NestedV7 = &model.CollectionNestedElementV7{ElementType: name, Children: children}
	}
	return layout, nil
}

func cachedCollectionEnumValueV7(
	name string, types map[string]*TypeInfo,
) *CollectionElementLayoutV1 {
	info := types[name]
	if info != nil && info.CollectionValue != nil && info.CollectionValue.EnumV7 != nil {
		return info.CollectionValue
	}
	return nil
}

func CollectionEnumReleaseDescriptorV7(
	layout *CollectionElementLayoutV1, types map[string]*TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (string, error) {
	if layout == nil || layout.EnumV7 == nil {
		return "", fmt.Errorf("missing guarded enum collection layout")
	}
	derived, closureRecord, err := collectionClosureRecordLayoutV12(
		layout.EnumV7.ElementType, types)
	if !closureRecord {
		derived, err = collectionEnumElementLayoutV7(layout.EnumV7.ElementType, types)
	}
	if err != nil || !reflect.DeepEqual(layout, derived) {
		return "", fmt.Errorf("enum collection tag differs from its checked case layout")
	}
	tree, err := semanticAggregateOwnershipTreeV1(layout.EnumV7.ElementType, types,
		map[string]bool{}, true)
	if err != nil {
		return "", err
	}
	proof, err := releasederive.DeriveReleaseDescriptorV1(tree)
	if err == nil && proof.Root == nil && len(proof.Pool.Descriptors) == 0 &&
		collectionLeaflessClosureEnumV15(layout, types) {
		// A filled-word-only closure element owns no heap leaf: it has no
		// release construction, and its slot release is the filled-word reset.
		return "", nil
	}
	if err != nil || proof.Root == nil {
		return "", fmt.Errorf("enum collection lacks its guarded release construction")
	}
	for _, descriptor := range proof.Pool.Descriptors {
		if !reflect.DeepEqual(descriptors[descriptor.ID], descriptor) {
			return "", fmt.Errorf("enum collection descriptor does not match its physical tag")
		}
	}
	return proof.Root.DescriptorID, nil
}
