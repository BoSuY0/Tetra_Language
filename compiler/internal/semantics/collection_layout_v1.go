package semantics

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const collectionSlotBytesV1 = uint32(8)

// collectionElementLayoutV1 derives the private linux-x64 element record used
// only by the canonical memory lane. Scalar collections retain their packed
// widths. Aggregate values use one eight-byte backing word per language slot.
func collectionElementLayoutV1(
	typeName string,
	types map[string]*TypeInfo,
) (*CollectionElementLayoutV1, error) {
	return collectionElementLayoutWalkV1(typeName, types, map[string]bool{}, false)
}

// collectionNestedOwnedElementV1 reports whether info is a collection whose own
// elements carry owned leaves, such as []Box or [][]u8. A flat owned allocation
// such as []u8 is not one. The canonical lane releases a collection element
// through its flat layout, which frees only the inner backing allocation and
// strands every inner owned leaf. Recursive release is not implemented, so a
// nested collection of owned leaves is never admitted as a collection element.
func collectionNestedOwnedElementV1(info *TypeInfo) bool {
	if info == nil || info.Kind != TypeSlice && info.Kind != TypeArray {
		return false
	}
	if ownedAllocationSliceType(info.Name) {
		return false
	}
	return info.CollectionElement != nil && len(info.CollectionElement.OwnedLeaves) != 0
}

// collectionElementLayoutWalkV1 lays out typeName as one collection element.
// component is true below the element root, for a struct field. The root call
// also serves as the stored-value layout of every checked collection type, so
// a nested owned collection at the root is refused by the element admission
// sites instead; as a component it can only be refused here.
func collectionElementLayoutWalkV1(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
	component bool,
) (*CollectionElementLayoutV1, error) {
	if layout := cachedCollectionNestedValueV7(typeName, types); layout != nil {
		return layout, nil
	}
	if layout := cachedCollectionEnumValueV7(typeName, types); layout != nil && !component {
		return layout, nil
	}
	if layout, stringLeaf, err := ownedStringCollectionLayoutV7(typeName, types); stringLeaf {
		return layout, err
	}
	if size, ok := collectionPackedScalarBytesV1(typeName); ok {
		return &CollectionElementLayoutV1{
			ValueBytes:       size,
			Alignment:        size,
			Stride:           size,
			ValueSlotOffsets: []uint32{0},
		}, nil
	}
	info := types[typeName]
	if info == nil {
		return nil, fmt.Errorf("unknown collection element type '%s'", typeName)
	}
	if visiting[typeName] {
		return nil, fmt.Errorf("recursive collection element type '%s'", typeName)
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)

	switch info.Kind {
	case TypeOptional:
		if !component && info.CollectionValue != nil && info.CollectionValue.OptionalV4 != nil {
			return info.CollectionValue, nil
		}
		if component {
			if layout, ok, err := optionalFieldComponentLayoutV20(
				typeName, info, types, visiting,
			); ok || err != nil {
				return layout, err
			}
		}
		return nil, fmt.Errorf("collection element type '%s' is not supported", typeName)
	case TypeSlice:
		layout := aggregateValueLayoutV1(info.SlotCount)
		if !ownedAllocationSliceType(typeName) && info.CollectionElement == nil {
			return nil, fmt.Errorf(
				"collection element slice type '%s' has no owned allocation contract",
				typeName,
			)
		}
		if component && collectionNestedOwnedElementV1(info) &&
			!ownedCollectionReleaseV7(typeName, types) {
			return nil, fmt.Errorf("slice element type '%s' is not supported", typeName)
		}
		layout.OwnedLeaves = []CollectionOwnedLeafLayoutV1{{
			Path: "", TypeName: typeName, ValueOffset: 0,
		}}
		return finishCollectionElementLayoutV1(layout)
	case TypeStruct:
		layout := aggregateValueLayoutV1(info.SlotCount)
		for _, field := range info.Fields {
			fieldLayout, err := collectionElementLayoutWalkV1(
				field.TypeName,
				types,
				visiting,
				true,
			)
			if err != nil {
				return nil, err
			}
			valueBase := uint32(field.Offset) * collectionSlotBytesV1
			for _, leaf := range fieldLayout.OwnedLeaves {
				leaf.Path = joinCollectionLeafPathV1(field.Name, leaf.Path)
				leaf.ValueOffset += valueBase
				leaf.TokenOffset = 0
				leaf.LiveOffset = 0
				layout.OwnedLeaves = append(layout.OwnedLeaves, leaf)
			}
		}
		return finishCollectionElementLayoutV1(layout)
	default:
		return nil, fmt.Errorf("collection element type '%s' is not supported", typeName)
	}
}

func aggregateValueLayoutV1(slots int) *CollectionElementLayoutV1 {
	if slots < 1 {
		slots = 1
	}
	offsets := make([]uint32, slots)
	for slot := range offsets {
		offsets[slot] = uint32(slot) * collectionSlotBytesV1
	}
	return &CollectionElementLayoutV1{
		ValueBytes:       uint32(slots) * collectionSlotBytesV1,
		Alignment:        collectionSlotBytesV1,
		ValueSlotOffsets: offsets,
	}
}

func finishCollectionElementLayoutV1(
	layout *CollectionElementLayoutV1,
) (*CollectionElementLayoutV1, error) {
	if layout == nil || layout.ValueBytes == 0 || layout.Alignment == 0 {
		return nil, fmt.Errorf("invalid empty collection element layout")
	}
	offset := alignCollectionOffsetV1(layout.ValueBytes, collectionSlotBytesV1)
	for index := range layout.OwnedLeaves {
		if offset > math.MaxUint32-collectionSlotBytesV1 {
			return nil, fmt.Errorf("collection element metadata layout overflows")
		}
		layout.OwnedLeaves[index].TokenOffset = offset
		offset += collectionSlotBytesV1
		layout.OwnedLeaves[index].LiveOffset = offset
		offset += collectionSlotBytesV1
	}
	layout.Stride = alignCollectionOffsetV1(offset, layout.Alignment)
	if layout.Stride == 0 {
		return nil, fmt.Errorf("collection element stride overflows")
	}
	return layout, nil
}

func alignCollectionOffsetV1(value, alignment uint32) uint32 {
	if alignment == 0 {
		return 0
	}
	mask := alignment - 1
	if value > math.MaxUint32-mask {
		return 0
	}
	return (value + mask) &^ mask
}

func collectionPackedScalarBytesV1(typeName string) (uint32, bool) {
	switch typeName {
	case "u8":
		return 1, true
	case "u16":
		return 2, true
	case "i32", "c_int", "c_uint", "bool",
		"usize", "isize", "size_t", "ssize_t", "native_int", "native_uint",
		"c_long", "c_ulong":
		return 4, true
	default:
		return 0, false
	}
}

func joinCollectionLeafPathV1(prefix, suffix string) string {
	if suffix == "" {
		return prefix
	}
	return prefix + "." + strings.TrimPrefix(suffix, ".")
}

func canonicalOwnedCollectionTypeV1(typeName string, canonical bool) bool {
	if !canonical || !strings.HasPrefix(typeName, "[]") {
		return false
	}
	return !ownedAllocationSliceType(typeName)
}

func collectionNewBuiltinV1(name string) bool {
	if resolved, ok := ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	return name == "core.collection_new"
}

func checkCollectionNewCallV1(
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, int, error) {
	if call == nil || !collectionNewBuiltinV1(call.Name) {
		return "", regionNone, fmt.Errorf("internal error: invalid collection_new call")
	}
	if !stateCanonicalReleaseV1(state) {
		return "", regionNone, fmt.Errorf(
			"%s: collection_new requires the memory runtime v2 lane",
			frontend.FormatPos(call.At),
		)
	}
	if len(call.TypeArgs) != 1 {
		return "", regionNone, fmt.Errorf(
			"%s: collection_new expects one explicit element type",
			frontend.FormatPos(call.At),
		)
	}
	if len(call.Args) != 1 || len(call.ArgLabels) > 0 {
		return "", regionNone, fmt.Errorf(
			"%s: collection_new expects one unlabeled length argument",
			frontend.FormatPos(call.At),
		)
	}
	elemType, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil {
		return "", regionNone, err
	}
	collectionType := "[]" + elemType
	if state != nil && state.explicitMemoryRuntimeV2 {
		collectionType = groupedCollectionTypeNameV4("[]", elemType)
	}
	info := types[collectionType]
	wideScalar := false
	if IsNominalOptionalCollectionV4(info) {
		if info.Kind != TypeSlice || info.ElemType != elemType || !state.explicitMemoryRuntimeV2 ||
			state.nominalOptionalRootV4 == nil || state.nominalOptionalRootV4.Value != call {
			return "", regionNone, ownershipDiagnosticf(call.At, nominalOptionalScopeDiagnosticV4)
		}
	} else {
		if err := prepareCollectionConstructionV7(collectionType, types, state); err != nil {
			return "", regionNone, err
		}
		info, wideScalar, err = prepareCollectionWideScalarV12(collectionType, elemType, types, state)
		if err != nil {
			return "", regionNone, err
		}
		if !wideScalar {
			info, err = ensureCanonicalCollectionTypeInfoV1(collectionType, types)
			if err != nil {
				return "", regionNone, err
			}
		}
	}
	if info.CollectionElement == nil ||
		len(info.CollectionElement.OwnedLeaves) == 0 && !wideScalar &&
			!collectionLeaflessClosureLayoutV15(elemType, info.CollectionElement, types) {
		return "", regionNone, fmt.Errorf(
			"%s: collection_new requires an element type with owned leaves",
			frontend.FormatPos(call.TypeArgs[0].At),
		)
	}
	lengthType, _, err := checkExprWithEffects(
		call.Args[0], locals, globals, funcs, types, module, imports, state, effects, analysis,
	)
	if err != nil {
		return "", regionNone, err
	}
	if !isInt32Like(lengthType) {
		return "", regionNone, fmt.Errorf(
			"%s: collection_new length must be i32/u8",
			frontend.FormatPos(call.Args[0].Pos()),
		)
	}
	if err := effects.requireAll(call.At, []string{"alloc", "mem"}); err != nil {
		return "", regionNone, err
	}
	call.Name = "core.collection_new"
	call.TypeArgs[0].Name = elemType
	call.ResolvedType = collectionType
	return collectionType, regionNone, nil
}

func ensureCanonicalCollectionTypeInfoV1(
	typeName string,
	types map[string]*TypeInfo,
) (*TypeInfo, error) {
	elemType, ok := sliceElemName(typeName)
	if !ok || elemType == "" {
		return nil, fmt.Errorf("invalid owned collection type '%s'", typeName)
	}
	if IsNominalOptionalCollectionV4(types[typeName]) {
		return nil, errors.New(nominalOptionalScopeDiagnosticV4)
	}
	elemInfo := types[elemType]
	if elemInfo == nil {
		var err error
		if _, nested := sliceElemName(elemType); nested {
			elemInfo, err = ensureCanonicalCollectionTypeInfoV1(elemType, types)
		} else {
			elemInfo, err = ensureTypeInfo(elemType, types)
		}
		if err != nil {
			return nil, err
		}
	}
	if IsNominalOptionalCollectionV4(elemInfo) ||
		collectionNestedOwnedElementV1(elemInfo) && !ownedCollectionReleaseV7(elemType, types) {
		return nil, fmt.Errorf("slice element type '%s' is not supported", elemType)
	}
	elemLayout := elemInfo.CollectionValue
	if elemLayout == nil {
		var err error
		elemLayout, err = collectionElementLayoutV1(elemType, types)
		if err != nil {
			return nil, err
		}
		elemInfo.CollectionValue = elemLayout
	}
	info := types[typeName]
	if info == nil {
		info = makeSliceTypeInfo(typeName, elemType)
		types[typeName] = info
	}
	info.CollectionElement = elemLayout
	if info.CollectionValue == nil {
		layout, err := collectionElementLayoutV1(typeName, types)
		if err != nil {
			return nil, err
		}
		info.CollectionValue = layout
	}
	return info, nil
}

func collectionTypeLayoutV1(
	typeName string,
	types map[string]*TypeInfo,
) (*CollectionElementLayoutV1, bool) {
	info := types[typeName]
	if info == nil || (info.Kind != TypeSlice && info.Kind != TypeArray) ||
		info.CollectionElement == nil {
		return nil, false
	}
	return info.CollectionElement, true
}
