package plir

import "tetra_language/compiler/internal/semantics"

func collectionWideScalarLayoutV12(
	info *semantics.TypeInfo,
	elementType string,
) (*semantics.CollectionElementLayoutV1, bool) {
	if info == nil || info.Kind != semantics.TypeSlice ||
		info.ElemType != elementType ||
		(elementType != "u32" && elementType != "i64") {
		return nil, false
	}
	layout := info.CollectionElement
	if layout == nil || layout.ValueBytes != 8 || layout.Alignment != 8 ||
		layout.Stride != 8 || len(layout.ValueSlotOffsets) != 1 ||
		layout.ValueSlotOffsets[0] != 0 || len(layout.OwnedLeaves) != 0 ||
		layout.OptionalV4 != nil || layout.EnumV7 != nil || layout.NestedV7 != nil {
		return nil, false
	}
	return layout, true
}
