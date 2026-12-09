package semantics

func collectionWideScalarElementV12(info *TypeInfo, explicitMemoryV2 bool) bool {
	if !explicitMemoryV2 || info == nil {
		return false
	}
	return info.Name == "u32" && info.Kind == TypeU32 ||
		info.Name == "i64" && info.Kind == TypeI64
}

func collectionWideScalarElementLayoutV12() *CollectionElementLayoutV1 {
	return &CollectionElementLayoutV1{
		ValueBytes:       collectionSlotBytesV1,
		Alignment:        collectionSlotBytesV1,
		Stride:           collectionSlotBytesV1,
		ValueSlotOffsets: []uint32{0},
	}
}

func buildCollectionWideScalarTypeV12(
	name string,
	types map[string]*TypeInfo,
	opt CheckOptions,
) (*TypeInfo, bool, error) {
	elementType, slice := sliceElemName(name)
	if !slice || !opt.CanonicalAggregateReleaseV1 ||
		!collectionWideScalarElementV12(types[elementType], opt.ExplicitMemoryRuntimeV2) {
		return nil, false, nil
	}
	info := makeSliceTypeInfo(name, elementType)
	info.CollectionElement = collectionWideScalarElementLayoutV12()
	types[name] = info
	valueLayout, err := collectionElementLayoutV1(name, types)
	if err != nil {
		delete(types, name)
		return nil, true, err
	}
	info.CollectionValue = valueLayout
	return info, true, nil
}

// prepareCollectionWideScalarV12 installs the explicit-memory-v2 physical
// layout for collection_new<u32> and collection_new<i64>. Both values use one
// eight-byte record. The record has no nested owner table; only the collection
// backing allocation is owned.
func prepareCollectionWideScalarV12(
	collectionType string,
	elementType string,
	types map[string]*TypeInfo,
	state *regionState,
) (*TypeInfo, bool, error) {
	if state == nil || !state.explicitMemoryRuntimeV2 ||
		(elementType != "u32" && elementType != "i64") {
		return nil, false, nil
	}
	element := types[elementType]
	if !collectionWideScalarElementV12(element, true) || element.Name != elementType {
		return nil, false, nil
	}
	layout := collectionWideScalarElementLayoutV12()
	info := types[collectionType]
	if info == nil {
		info = makeSliceTypeInfo(collectionType, elementType)
		types[collectionType] = info
	}
	if info.Kind != TypeSlice || info.ElemType != elementType {
		return nil, false, nil
	}
	info.CollectionElement = layout
	if info.CollectionValue == nil {
		valueLayout, err := collectionElementLayoutV1(collectionType, types)
		if err != nil {
			return nil, true, err
		}
		info.CollectionValue = valueLayout
	}
	return info, true, nil
}
