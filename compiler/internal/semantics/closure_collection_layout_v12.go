package semantics

import (
	"fmt"
	"math"

	"tetra_language/compiler/internal/semantics/model"
)

func closureCarrierContainedV12(
	name string, types map[string]*TypeInfo, active map[string]bool,
) bool {
	if closureCarrierTypeV12(name) {
		return true
	}
	if active[name] {
		return false
	}
	info := types[name]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	active[name] = true
	defer delete(active, name)
	for _, field := range info.Fields {
		if closureCarrierContainedV12(field.TypeName, types, active) {
			return true
		}
	}
	return false
}

// A closure record has no outer sum. Its generated carrier fields provide the
// complete tag set. The private collection record retains those tags and gives
// every possible capture owner its own guarded token/live pair.
func collectionClosureRecordLayoutV12(
	name string, types map[string]*TypeInfo,
) (*CollectionElementLayoutV1, bool, error) {
	if backing, ok := collectionLeaflessClosureBackingV15(name, types); ok {
		return backing, true, nil
	}
	info := types[name]
	if info == nil || info.Kind != TypeStruct ||
		!closureCarrierContainedV12(name, types, map[string]bool{}) {
		return nil, false, nil
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	leafless := supported && len(leaves) == 0
	if info.SlotCount < 3 && !leafless || info.SlotCount < 2 || info.SlotCount > 1024 {
		return nil, true, fmt.Errorf(
			"closure collection record '%s' exceeds its checked slot bound", name)
	}
	if !supported {
		return nil, true, fmt.Errorf("closure collection record '%s' lacks guarded owner leaves", name)
	}
	layout := aggregateValueLayoutV1(info.SlotCount)
	guard := &model.CollectionEnumElementV7{
		ElementType:  name,
		ValueBytes:   uint32(info.SlotCount) * 8,
		FilledOffset: uint32(info.SlotCount) * 8,
	}
	next := guard.FilledOffset + 8
	for _, leaf := range leaves {
		if len(leaf.Guards) == 0 ||
			!(ownedAllocationSliceType(leaf.TypeName) || ownedStringLeafV7(leaf.TypeName, types)) ||
			leaf.Offset < 0 || leaf.Offset+2 > info.SlotCount {
			return nil, true, fmt.Errorf(
				"closure collection leaf '%s' requires a guarded direct allocation owner", leaf.Path)
		}
		physical := model.CollectionEnumLeafV7{
			Path: leaf.Path, TypeName: leaf.TypeName,
			Ordinal:     leaf.Guards[0].ExpectedOrdinal,
			ValueOffset: uint32(leaf.Offset) * 8,
			TokenOffset: next, LiveOffset: next + 8,
			GuardsV10: collectionLeafGuardsV10(leaf),
		}
		guard.Leaves = append(guard.Leaves, physical)
		layout.OwnedLeaves = append(layout.OwnedLeaves, CollectionOwnedLeafLayoutV1{
			Path: leaf.Path, TypeName: leaf.TypeName, ValueOffset: physical.ValueOffset,
			TokenOffset: physical.TokenOffset, LiveOffset: physical.LiveOffset,
		})
		next += 16
	}
	if next > math.MaxInt32 {
		return nil, true, fmt.Errorf("closure collection record exceeds the linux-x64 stride limit")
	}
	guard.Stride, layout.Stride, layout.EnumV7 = next, next, guard
	if err := collectionNestedSumValuesV10(name, types, guard); err != nil {
		return nil, true, err
	}
	if len(guard.ValuesV10) == 0 || len(guard.TagsV10) == 0 {
		return nil, true, fmt.Errorf("closure collection record '%s' lacks its exact tag map", name)
	}
	return layout, true, nil
}
