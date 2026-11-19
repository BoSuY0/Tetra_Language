package semantics

import (
	"fmt"
	"math"
	"reflect"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics/model"
)

type CollectionOptionalElementLayoutV4 = model.CollectionOptionalElementLayoutV4

type CollectionOptionalLeafV4 = model.CollectionOptionalLeafV4

func collectionOptionalElementLayoutV4(
	name string,
	types map[string]*TypeInfo,
) (*CollectionOptionalElementLayoutV4, error) {
	info := types[name]
	if info == nil || info.Kind != TypeOptional || info.SlotCount < 3 {
		return nil, fmt.Errorf("guarded collection element '%s' is not an owning optional", name)
	}
	payload := types[info.ElemType]
	if payload == nil || payload.SlotCount+1 != info.SlotCount {
		return nil, fmt.Errorf("guarded collection element '%s' has an invalid final-slot tag", name)
	}
	if uint64(info.SlotCount)*8 > math.MaxInt32-24 {
		return nil, fmt.Errorf("guarded collection element '%s' layout overflows", name)
	}
	if _, supported := OwnedReleaseSumLeavesV2(name, types); !supported {
		return nil, fmt.Errorf("guarded collection element '%s' has unsupported sum leaves", name)
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return nil, fmt.Errorf("guarded collection element '%s' has no owned leaves", name)
	}
	layout := &CollectionOptionalElementLayoutV4{
		ElementType:  name,
		ValueBytes:   uint32(info.SlotCount) * 8,
		TagOffset:    uint32(info.SlotCount-1) * 8,
		FilledOffset: uint32(info.SlotCount) * 8,
	}
	next := layout.FilledOffset + 8
	for _, leaf := range leaves {
		leafType := types[leaf.TypeName]
		if !collectionOptionalLeafTypeV4(leaf.TypeName) || leafType == nil || leafType.SlotCount != 2 ||
			len(leaf.Guards) != 1 ||
			leaf.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
			leaf.Guards[0].Path != "" || leaf.Guards[0].Offset != info.SlotCount-1 {
			return nil, fmt.Errorf("guarded collection element '%s' has unsupported leaf '%s'",
				name, leaf.Path)
		}
		if leaf.Offset < 0 || uint64(leaf.Offset+2)*8 > uint64(layout.TagOffset) ||
			next > math.MaxInt32-16 {
			return nil, fmt.Errorf(
				"guarded collection element '%s' ownership layout overflows", name,
			)
		}
		path := leaf.Path
		if field, nominal := nominalOptionalCollectionMemberV4(info.ElemType, types); nominal &&
			path == "value."+field {
			path = "value/" + field
		}
		layout.Leaves = append(layout.Leaves, CollectionOptionalLeafV4{
			Path: path, TypeName: leaf.TypeName, ValueOffset: uint32(leaf.Offset) * 8,
			TokenOffset: next, LiveOffset: next + 8,
			TagOffset: layout.TagOffset, PresentValue: 1,
		})
		next += 16
	}
	layout.Stride = next
	return layout, nil
}

// Admission remains narrower than the physical layout. This successor proves
// one ordinary heap slice behind one optional tag. Other payloads stay refused.
func admitCollectionOptionalElementV4(
	info *TypeInfo, types map[string]*TypeInfo, explicit bool,
) bool {
	if !explicit || info == nil || info.Kind != TypeOptional || info.SlotCount != 3 ||
		!collectionOptionalLeafTypeV4(info.ElemType) {
		return false
	}
	guarded, err := collectionOptionalElementLayoutV4(info.Name, types)
	if err != nil || len(guarded.Leaves) != 1 || guarded.Leaves[0].Path != "value" {
		return false
	}
	setCollectionOptionalLayoutV4(info, guarded)
	return true
}

func setCollectionOptionalLayoutV4(info *TypeInfo, guarded *CollectionOptionalElementLayoutV4) {
	layout := aggregateValueLayoutV1(info.SlotCount)
	layout.Stride = guarded.Stride
	layout.OptionalV4 = guarded
	for _, leaf := range guarded.Leaves {
		layout.OwnedLeaves = append(layout.OwnedLeaves, CollectionOwnedLeafLayoutV1{
			Path: leaf.Path, TypeName: leaf.TypeName, ValueOffset: leaf.ValueOffset,
			TokenOffset: leaf.TokenOffset, LiveOffset: leaf.LiveOffset,
		})
	}
	info.CollectionValue = layout
}

func isSupportedCollectionElemTypeV4(
	info *TypeInfo, types map[string]*TypeInfo, canonical, explicit bool,
) bool {
	return canonical && admitCollectionOptionalElementV4(info, types, explicit) ||
		isSupportedCollectionElemTypeV1(info, types, canonical)
}

// CollectionOptionalReleaseDescriptorV4 uses the existing construction to
// authenticate the sum descriptor and each leaf. Physical layout alone never
// grants release authority. Every leaf must use the optional's final-slot tag.
func CollectionOptionalReleaseDescriptorV4(
	layout *CollectionElementLayoutV1,
	types map[string]*TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (string, error) {
	if layout == nil || layout.OptionalV4 == nil {
		return "", fmt.Errorf("missing guarded optional collection layout")
	}
	guarded := layout.OptionalV4
	derived, err := collectionOptionalElementLayoutV4(guarded.ElementType, types)
	if err != nil || !reflect.DeepEqual(guarded, derived) {
		return "", fmt.Errorf("guarded collection tag differs from checked optional layout")
	}
	value := aggregateValueLayoutV1(int(guarded.ValueBytes / 8))
	value.Stride, value.OptionalV4 = guarded.Stride, derived
	for _, leaf := range derived.Leaves {
		value.OwnedLeaves = append(value.OwnedLeaves, CollectionOwnedLeafLayoutV1{
			Path: leaf.Path, TypeName: leaf.TypeName, ValueOffset: leaf.ValueOffset,
			TokenOffset: leaf.TokenOffset, LiveOffset: leaf.LiveOffset,
		})
	}
	if !reflect.DeepEqual(layout, value) {
		return "", fmt.Errorf("guarded collection operands differ from checked optional layout")
	}
	tree, err := semanticAggregateOwnershipTreeV1(
		guarded.ElementType, types, map[string]bool{}, true,
	)
	if err != nil {
		return "", err
	}
	proof, err := releasederive.DeriveReleaseDescriptorV1(tree)
	if err != nil || proof.Root == nil {
		return "", fmt.Errorf("guarded collection lacks optional release construction")
	}
	for _, descriptor := range proof.Pool.Descriptors {
		if !reflect.DeepEqual(descriptors[descriptor.ID], descriptor) {
			return "", fmt.Errorf("guarded collection release descriptor does not match its tag")
		}
	}
	return proof.Root.DescriptorID, nil
}

// collectionOptionalLeafTypeV4 names the payloads an optional collection slot
// may own: an owned allocation slice, or on this explicit V2 layout a String,
// whose `.copy()` birth owns its bytes exactly like a []u8 does.
func collectionOptionalLeafTypeV4(typeName string) bool {
	return ownedAllocationSliceType(typeName) || typeName == "str"
}
