package physicalabi

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func inheritedPlainRecordTypesV3() map[string]*semantics.TypeInfo {
	field := semantics.FieldInfo{Name: "number", TypeName: "Int", SlotCount: 1}
	inner := semantics.FieldInfo{Name: "inner", TypeName: "Value", SlotCount: 1}
	return map[string]*semantics.TypeInfo{
		"Int": {Kind: semantics.TypeI32, SlotCount: 1},
		"Value": {Kind: semantics.TypeStruct, SlotCount: 1,
			Fields: []semantics.FieldInfo{field}, FieldMap: map[string]semantics.FieldInfo{"number": field}},
		"Nested": {Kind: semantics.TypeStruct, SlotCount: 1,
			Fields: []semantics.FieldInfo{inner}, FieldMap: map[string]semantics.FieldInfo{"inner": inner}},
	}
}

func TestInheritedMemoryCompositeV3RejectsUnsupportedOrCorruptRecords(t *testing.T) {
	sig := semantics.FuncSig{Effects: []string{"mem"}, ParamTypes: []string{"Nested"},
		ParamSlots: 1, ReturnType: "Nested", ReturnSlots: 1}
	if err := ValidateInheritedMemoryValueSignatureV3(
		"copy", sig, inheritedPlainRecordTypesV3(),
	); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*semantics.TypeInfo){
		"raw-kind":       func(v *semantics.TypeInfo) { v.MemoryRawKind = "allocation" },
		"raw-slots":      func(v *semantics.TypeInfo) { v.MemoryRawPhysicalSlots = 5 },
		"owned":          func(v *semantics.TypeInfo) { v.RuntimeOwned = true },
		"slice":          func(v *semantics.TypeInfo) { v.Kind = semantics.TypeSlice },
		"empty":          func(v *semantics.TypeInfo) { v.Fields = nil; v.FieldMap = nil },
		"missing-map":    func(v *semantics.TypeInfo) { v.FieldMap = nil },
		"wrong-size":     func(v *semantics.TypeInfo) { v.SlotCount++ },
		"wrong-offset":   func(v *semantics.TypeInfo) { v.Fields[0].Offset++ },
		"wrong-leafsize": func(v *semantics.TypeInfo) { v.Fields[0].SlotCount++ },
		"missing-type":   func(v *semantics.TypeInfo) { v.Fields[0].TypeName = "Missing" },
		"cycle":          func(v *semantics.TypeInfo) { v.Fields[0].TypeName = "Nested" },
		"callable-flag":  func(v *semantics.TypeInfo) { v.Fields[0].FunctionTypeValue = true },
		"callable-result": func(v *semantics.TypeInfo) {
			v.Fields[0].FunctionReturnType = "raw.Allocation"
		},
		"callable-ref": func(v *semantics.TypeInfo) {
			v.Fields[0].FunctionTypeRef = frontend.TypeRef{Name: "raw.Allocation"}
		},
		"map-only-callable": func(v *semantics.TypeInfo) {
			f := v.FieldMap["number"]
			f.FunctionTypeValue = true
			v.FieldMap["number"] = f
		},
	} {
		t.Run(name, func(t *testing.T) {
			types := inheritedPlainRecordTypesV3()
			change(types["Value"])
			if name != "missing-map" && name != "map-only-callable" && len(types["Value"].Fields) != 0 {
				types["Value"].FieldMap["number"] = types["Value"].Fields[0]
			}
			if err := ValidateInheritedMemoryValueSignatureV3("copy", sig, types); err == nil {
				t.Fatal("accepted unsupported or corrupt nested record")
			}
		})
	}
}
