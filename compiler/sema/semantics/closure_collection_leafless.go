package semantics

import (
	"strings"
)

// A closure carrier without an owned capture leaf (an Int capture, or no
// capture at all) has no guarded token/live pair. Since V15 such an element is
// admitted as a filled-word-only guarded record when it has at least one value
// word beside the tag (ValueBytes >= 16); a tag-only carrier stays refused by
// the enum layout rule.
func closureCollectionLeaflessCarrierV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeEnum || !closureCarrierTypeV12(name) {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	return supported && len(leaves) == 0
}

// closureCollectionLeaflessElementV15 reports a closure element that owns no
// leaf: an erased carrier enum, or a struct record holding one, whose cases
// capture only scalars or nothing. Its guarded record has the filled word and
// no token/live pair; the element owns no allocation.
func closureCollectionLeaflessElementV15(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || !closureCarrierContainedV12(name, types, map[string]bool{}) {
		return false
	}
	if info.Kind != TypeEnum && info.Kind != TypeStruct {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	return supported && len(leaves) == 0
}

// The backing of a leafless closure collection owns only its allocation: no
// element owns a leaf, so the backing has no nested child walk.
func collectionLeaflessClosureBackingV15(
	name string, types map[string]*TypeInfo,
) (*CollectionElementLayoutV1, bool) {
	if !strings.HasPrefix(name, "[]") {
		return nil, false
	}
	info := types[name]
	if info == nil || info.Kind != TypeSlice || info.SlotCount != 2 ||
		!closureCollectionLeaflessElementV15(info.ElemType, types) ||
		info.CollectionElement == nil || info.CollectionElement.EnumV7 == nil ||
		len(info.CollectionElement.OwnedLeaves) != 0 {
		return nil, false
	}
	layout := aggregateValueLayoutV1(info.SlotCount)
	layout.OwnedLeaves = []CollectionOwnedLeafLayoutV1{{Path: "", TypeName: name}}
	finished, err := finishCollectionElementLayoutV1(layout)
	return finished, err == nil
}

// collectionLeaflessClosureLayoutV15 accepts only the checked guarded record of
// a leafless closure element: the filled word follows the value words and no
// token/live pair exists.
func collectionLeaflessClosureLayoutV15(
	element string, layout *CollectionElementLayoutV1, types map[string]*TypeInfo,
) bool {
	if layout == nil || layout.EnumV7 == nil || len(layout.OwnedLeaves) != 0 ||
		layout.EnumV7.ElementType != element || len(layout.EnumV7.Leaves) != 0 ||
		layout.EnumV7.FilledOffset != layout.ValueBytes ||
		layout.Stride != layout.ValueBytes+8 || layout.EnumV7.Stride != layout.Stride ||
		layout.OptionalV4 != nil || layout.NestedV7 != nil {
		return false
	}
	return closureCollectionLeaflessElementV15(element, types)
}

// CollectionLeaflessClosureLayoutV15 is the exported form of the leafless
// closure record check for PLIR and lowering.
func CollectionLeaflessClosureLayoutV15(
	element string, layout *CollectionElementLayoutV1, types map[string]*TypeInfo,
) bool {
	return collectionLeaflessClosureLayoutV15(element, layout, types)
}

func collectionLeaflessClosureEnumV15(
	layout *CollectionElementLayoutV1, types map[string]*TypeInfo,
) bool {
	return layout != nil && layout.EnumV7 != nil &&
		collectionLeaflessClosureLayoutV15(layout.EnumV7.ElementType, layout, types)
}
