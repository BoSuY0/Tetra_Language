package semantics

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/opt/layoutopt"
	"tetra_language/compiler/target"
)

// StorageLayout describes addressable bytes. Logical slots used for Tetra
// calls and locals are a separate layout; see TypeInfo.SlotCount.
type StorageLayout struct {
	Size, Align       int
	Fields            []StorageField
	TagType           string
	EnumPayloadOffset int
	BoolSum           layoutopt.BoolSumStorage
	EncodingLocked    bool
}

type storageLayoutKey struct {
	name   string
	locked bool
}

type storageLayouts map[storageLayoutKey]StorageLayout

type StorageField struct {
	Name       string
	Type       string
	ByteOffset int
	SlotOffset int
}

func semanticTarget(opt CheckOptions) (target.Target, error) {
	triple := opt.TargetTriple
	if triple == "" {
		triple = "linux-x64"
		if opt.EnableILP32NativeScalars {
			triple = "linux-x86"
		}
	}
	return target.Parse(triple)
}

func setScalarLayouts(types map[string]*TypeInfo, opt CheckOptions) error {
	tgt, err := semanticTarget(opt)
	if err != nil {
		return err
	}
	for name, info := range types {
		if layout, ok := tgt.ScalarLayout(name); ok {
			info.ScalarBytes, info.ScalarAlign = layout.SizeBytes, layout.AlignBytes
		}
	}
	if types["usize"].ScalarBytes == 4 {
		types["usize"].Kind = TypeU32
		types["isize"].Kind = TypeI32
	}
	return nil
}

func RawPointerElement(name string) (elem string, mutable, ok bool) {
	if elem, ok := strings.CutPrefix(name, "*const "); ok && elem != "" {
		return rawPointeeName(elem), false, true
	}
	if elem, ok := strings.CutPrefix(name, "*mut "); ok && elem != "" {
		return rawPointeeName(elem), true, true
	}
	return "", false, false
}

func rawPointeeName(name string) string {
	elem := ungroupCollectionElementNameV4(name)
	if elem != name && strings.HasSuffix(elem, "?") && len(splitGenericTypeList(elem)) == 1 {
		return elem
	}
	return name
}

func installRawPointerType(name string, types map[string]*TypeInfo) (*TypeInfo, bool) {
	elem, _, ok := RawPointerElement(name)
	if !ok {
		return nil, false
	}
	ptr := types["ptr"]
	info := &TypeInfo{
		Name: name, Kind: TypePtr, Public: true, SlotCount: 1, ElemType: elem,
		ScalarBytes: ptr.ScalarBytes, ScalarAlign: ptr.ScalarAlign,
	}
	types[name] = info
	return info, true
}

func LayoutOf(name string, types map[string]*TypeInfo) (StorageLayout, error) {
	return LayoutOfWithLock(name, types, false)
}

// LayoutOfWithLock keeps a type's storage representation inside a locked
// aggregate. The standalone representation can still use a niche.
func LayoutOfWithLock(name string, types map[string]*TypeInfo, locked bool) (StorageLayout, error) {
	return valueStorageLayout(name, types, make(storageLayouts), locked)
}

func valueStorageLayout(
	name string, types map[string]*TypeInfo, memo storageLayouts, locked bool,
) (StorageLayout, error) {
	key := storageLayoutKey{name, locked}
	if previous, ok := memo[key]; ok {
		if previous.Align == 0 {
			return StorageLayout{}, fmt.Errorf("recursive layout for '%s' needs pointer indirection", name)
		}
		return previous, nil
	}
	info, err := ensureTypeInfo(name, types)
	if err != nil {
		return StorageLayout{}, err
	}
	if info.ScalarAlign > 0 {
		return StorageLayout{Size: info.ScalarBytes, Align: info.ScalarAlign}, nil
	}
	memo[key] = StorageLayout{}
	layout := StorageLayout{EncodingLocked: locked}
	switch info.Kind {
	case TypeUnit:
		layout.Align = 1
	case TypeStruct, TypeUnion, TypeStr, TypeSlice:
		spec, err := frontend.StructRepresentation(info.Repr)
		if err != nil {
			return StorageLayout{}, err
		}
		reorder := info.Kind == TypeStruct && !info.Vector &&
			(info.Repr == "" || info.Repr == frontend.StructReprDefault)
		locked = locked || info.Kind == TypeUnion ||
			info.Repr != "" && info.Repr != frontend.StructReprDefault
		layout, err = storageFieldLayout(
			info.Fields, spec, info.Kind == TypeUnion, reorder, types, memo, locked,
		)
		if err != nil {
			return StorageLayout{}, fmt.Errorf("%s: %w", name, err)
		}
	case TypeArray:
		elem, err := valueStorageLayout(info.ElemType, types, memo, locked)
		if err != nil {
			return StorageLayout{}, err
		}
		if elem.Size != 0 && info.ArrayLen > math.MaxInt32/elem.Size {
			return StorageLayout{}, fmt.Errorf("layout of '%s' is too large", name)
		}
		layout.Size, layout.Align = elem.Size*info.ArrayLen, elem.Align
	case TypeOptional:
		if info.ElemType == "bool" {
			if niche := layoutopt.StorageForBoolSum(locked, 0, 1); niche != layoutopt.BoolSumUnpacked {
				layout.Size, layout.Align, layout.BoolSum = 1, 1, niche
				break
			}
		}
		fields := []FieldInfo{
			{Name: "tag", TypeName: "bool", Offset: info.SlotCount - 1},
			{Name: "value", TypeName: info.ElemType},
		}
		var err error
		layout, err = storageFieldLayout(
			fields, frontend.StructLayoutSpec{}, false, false, types, memo, locked,
		)
		if err != nil {
			return StorageLayout{}, err
		}
	case TypeEnum:
		var err error
		layout, err = enumStorageLayout(info, types, memo, locked)
		if err != nil {
			return StorageLayout{}, err
		}
	default:
		return StorageLayout{}, fmt.Errorf("type '%s' does not have a raw memory layout", name)
	}
	memo[key] = layout
	return layout, nil
}

func storageFieldLayout(
	fields []FieldInfo, spec frontend.StructLayoutSpec, union, reorder bool,
	types map[string]*TypeInfo, memo storageLayouts, locked bool,
) (StorageLayout, error) {
	layout := StorageLayout{Align: max(1, spec.Align), EncodingLocked: locked}
	if union && (len(fields) == 0 || spec.Transparent) {
		return layout, fmt.Errorf("a union needs fields and cannot be transparent")
	}
	nonZero := 0
	var order []int
	if reorder && len(fields) > 1 {
		alignments := make([]int, len(fields))
		for i, field := range fields {
			child, err := valueStorageLayout(field.TypeName, types, memo, locked)
			if err != nil {
				return layout, err
			}
			alignments[i] = child.Align
		}
		order = layoutopt.FieldOrder(frontend.StructReprDefault, alignments)
	}
	layout.Fields = make([]StorageField, len(fields))
	for i := range fields {
		index := i
		if order != nil {
			index = order[i]
		}
		field := fields[index]
		child, err := valueStorageLayout(field.TypeName, types, memo, locked)
		if err != nil {
			return layout, err
		}
		if child.Size > 0 {
			nonZero++
		}
		align := child.Align
		if spec.Packed {
			align = 1
		}
		layout.Align = max(layout.Align, align)
		at := 0
		if !union {
			at = alignStorage(layout.Size, align)
		}
		if child.Size > math.MaxInt32-at {
			return layout, fmt.Errorf("layout is too large")
		}
		// Expose the offsets in logical slot order so a load still builds
		// a value in declaration order.
		layout.Fields[index] = StorageField{
			Name: field.Name, Type: field.TypeName, ByteOffset: at, SlotOffset: field.Offset,
		}
		layout.Size = max(layout.Size, at+child.Size)
	}
	if spec.Transparent && nonZero != 1 {
		return layout, fmt.Errorf("repr(transparent) needs exactly one field with nonzero size")
	}
	layout.Size = alignStorage(layout.Size, layout.Align)
	if layout.Size > math.MaxInt32 {
		return layout, fmt.Errorf("layout is too large")
	}
	return layout, nil
}

func enumStorageLayout(
	info *TypeInfo, types map[string]*TypeInfo, memo storageLayouts, locked bool,
) (StorageLayout, error) {
	locked = locked || info.Repr != ""
	if len(info.EnumCases) == 2 && info.SlotCount == 2 && !locked {
		empty, value := int32(-1), int32(-1)
		for _, arm := range info.EnumCases {
			if len(arm.PayloadTypes) == 0 {
				empty = arm.Ordinal
			} else if len(arm.PayloadTypes) == 1 && arm.PayloadTypes[0] == "bool" {
				value = arm.Ordinal
			}
		}
		niche := layoutopt.StorageForBoolSum(locked, empty, value)
		if niche != layoutopt.BoolSumUnpacked {
			return StorageLayout{Size: 1, Align: 1, BoolSum: niche}, nil
		}
	}
	tag := info.Repr
	if tag == "" {
		tag = "i32"
	}
	tagLayout, err := valueStorageLayout(tag, types, memo, locked)
	if err != nil {
		return StorageLayout{}, err
	}
	if uint64(len(info.EnumCases)) > ScalarKind(tag, types).MaxInteger()+1 && tag != "u64" {
		return StorageLayout{}, fmt.Errorf("enum '%s' has too many cases for repr(%s)", info.Name, tag)
	}
	payloadSize, payloadAlign := 0, 1
	for _, c := range info.EnumCases {
		fields := make([]FieldInfo, len(c.PayloadTypes))
		for i, name := range c.PayloadTypes {
			fields[i].TypeName = name
		}
		payload, err := storageFieldLayout(
			fields, frontend.StructLayoutSpec{}, false, false, types, memo, locked,
		)
		if err != nil {
			return StorageLayout{}, err
		}
		payloadSize = max(payloadSize, payload.Size)
		payloadAlign = max(payloadAlign, payload.Align)
	}
	payloadOffset := alignStorage(tagLayout.Size, payloadAlign)
	align := max(tagLayout.Align, payloadAlign)
	size := alignStorage(payloadOffset+payloadSize, align)
	if size > math.MaxInt32 {
		return StorageLayout{}, fmt.Errorf("layout of enum '%s' is too large", info.Name)
	}
	return StorageLayout{
		Size: size, Align: align, TagType: tag, EnumPayloadOffset: payloadOffset,
		EncodingLocked: locked,
	}, nil
}

func alignStorage(n, align int) int { return (n + align - 1) & -align }

func EnumPayloadStorage(
	c EnumCaseInfo, layout StorageLayout, types map[string]*TypeInfo,
) ([]StorageField, error) {
	fields := make([]FieldInfo, len(c.PayloadTypes))
	memo := make(storageLayouts)
	slot := 1
	for i, name := range c.PayloadTypes {
		fields[i] = FieldInfo{TypeName: name, Offset: slot}
		slot += types[name].SlotCount
	}
	payload, err := storageFieldLayout(
		fields, frontend.StructLayoutSpec{}, false, false, types, memo, layout.EncodingLocked,
	)
	if err != nil {
		return nil, err
	}
	for i := range payload.Fields {
		payload.Fields[i].ByteOffset += layout.EnumPayloadOffset
	}
	return payload.Fields, nil
}

type UnionLane struct {
	Type              string
	Byte, Slot, Width int
}

// UnionLanes maps one union member to bytes. Union members are plain values;
// array views, owned resources, and payload enums use other value layouts.
func UnionLanes(name string, types map[string]*TypeInfo) ([]UnionLane, error) {
	var lanes []UnionLane
	var walk func(string, int, int) error
	walk = func(name string, offset, slot int) error {
		layout, err := LayoutOfWithLock(name, types, true)
		if err != nil {
			return err
		}
		info := types[name]
		if info.ScalarAlign > 0 {
			lanes = append(lanes, UnionLane{Type: name, Byte: offset, Slot: slot, Width: layout.Size})
			return nil
		}
		switch info.Kind {
		case TypeUnit:
		case TypeStruct:
			for _, field := range layout.Fields {
				if err := walk(field.Type, offset+field.ByteOffset, slot+field.SlotOffset); err != nil {
					return err
				}
			}
		case TypeUnion:
			for i := range layout.Size {
				lanes = append(lanes, UnionLane{Type: "u8", Byte: offset + i, Slot: slot + i, Width: 1})
			}
		case TypeEnum:
			if info.SlotCount != 1 {
				return fmt.Errorf("union member '%s' has a payload", name)
			}
			lanes = append(lanes, UnionLane{Type: "i32", Byte: offset, Slot: slot, Width: layout.Size})
		default:
			return fmt.Errorf("union member '%s' does not have a plain value layout", name)
		}
		return nil
	}
	if err := walk(name, 0, 0); err != nil {
		return nil, err
	}
	sort.Slice(lanes, func(i, j int) bool { return lanes[i].Slot < lanes[j].Slot })
	return lanes, nil
}

func ResolveLayoutQuery(
	call *frontend.CallExpr, types map[string]*TypeInfo, module string, imports map[string]string,
) (string, uint64, error) {
	if len(call.TypeArgs) != 1 {
		return "", 0, fmt.Errorf("layout query requires one type")
	}
	name, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil {
		return "", 0, err
	}
	info, err := ensureTypeInfo(name, types)
	if err != nil {
		return "", 0, err
	}
	if err := ensureTypeVisible(name, info, module, call.At); err != nil {
		return "", 0, err
	}
	layout, err := LayoutOf(name, types)
	if err != nil {
		return "", 0, err
	}
	switch call.Name {
	case "sizeof":
		return name, uint64(layout.Size), nil
	case "alignof":
		return name, uint64(layout.Align), nil
	case "offsetof":
		if len(call.Args) == 1 {
			if field, ok := call.Args[0].(*frontend.IdentExpr); ok {
				if err := checkFieldVisible(info, field.Name, module, field.At); err != nil {
					return "", 0, err
				}
				for _, candidate := range layout.Fields {
					if candidate.Name == field.Name {
						return name, uint64(candidate.ByteOffset), nil
					}
				}
				return "", 0, fmt.Errorf("type '%s' has no field '%s'", name, field.Name)
			}
		}
	}
	return "", 0, fmt.Errorf("invalid layout query '%s'", call.Name)
}
