package semantics

import "tetra_language/compiler/frontend/syntax"

func installIntRange(types map[string]*TypeInfo) {
	fields := []FieldInfo{
		{Name: "start", TypeName: "i32", Offset: 0, SlotCount: 1},
		{Name: "end", TypeName: "i32", Offset: 1, SlotCount: 1},
		{Name: "inclusive", TypeName: "bool", Offset: 2, SlotCount: 1},
	}
	info := &TypeInfo{
		Name: frontend.IntRangeType, Kind: TypeStruct, Public: true, SlotCount: 3,
		Fields: fields, FieldMap: make(map[string]FieldInfo, len(fields)),
	}
	for i := range fields {
		fields[i].UserAssignable = true
		info.FieldMap[fields[i].Name] = fields[i]
	}
	types[info.Name] = info
}
