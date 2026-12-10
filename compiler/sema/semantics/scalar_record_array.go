package semantics

import (
	"fmt"
	"math"
)

// ScalarRecordArrayLayout is the addressable layout of a fixed array's
// element. Narrow fields keep their byte widths. The element owns no release
// authority and has no pointer or callable fields.
func ScalarRecordArrayLayout(name string, types map[string]*TypeInfo) (StorageLayout, bool) {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || info.Opaque || info.DropMethod != "" ||
		info.SlotCount < 2 || len(info.Fields) != info.SlotCount {
		return StorageLayout{}, false
	}
	for _, field := range info.Fields {
		child := types[field.TypeName]
		if child == nil || field.SlotCount != 1 || field.FunctionTypeValue ||
			child.Kind == TypePtr || child.ScalarAlign == 0 ||
			(field.TypeName != "bool" && ScalarKind(field.TypeName, types) == 0) {
			return StorageLayout{}, false
		}
	}
	layout, err := LayoutOf(name, types)
	return layout, err == nil && layout.Size != 0
}

func installScalarRecordArray(
	name, elem string, count int, types map[string]*TypeInfo,
) (*TypeInfo, bool, error) {
	layout, ok := ScalarRecordArrayLayout(elem, types)
	if !ok {
		return nil, false, nil
	}
	if count > math.MaxInt32/layout.Size {
		return nil, true, fmt.Errorf("layout of '%s' is too large", name)
	}
	info := makeArrayTypeInfo(name, elem, count)
	types[name] = info
	return info, true, nil
}
