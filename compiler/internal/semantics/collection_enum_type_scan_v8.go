package semantics

import "tetra_language/compiler/internal/frontend"

func collectionEnumConstructorTypeV8(
	call *frontend.CallExpr, types map[string]*TypeInfo,
	module string, imports map[string]string,
) string {
	if call == nil || !collectionNewBuiltinV1(call.Name) || len(call.TypeArgs) != 1 {
		return ""
	}
	element, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil || types[element] == nil || types[element].Kind != TypeEnum {
		return ""
	}
	return groupedCollectionTypeNameV4("[]", element)
}

func containsCollectionEnumV8(name string, types map[string]*TypeInfo, seen map[string]bool) bool {
	info := types[name]
	if info == nil || seen[name] {
		return false
	}
	seen[name] = true
	if info.CollectionElement != nil && info.CollectionElement.EnumV7 != nil {
		return true
	}
	switch info.Kind {
	case TypeSlice, TypeArray, TypeOptional:
		return containsCollectionEnumV8(info.ElemType, types, seen)
	case TypeStruct:
		for _, field := range info.Fields {
			if containsCollectionEnumV8(field.TypeName, types, seen) {
				return true
			}
		}
	case TypeEnum:
		for _, variant := range info.EnumCases {
			for _, payload := range variant.PayloadTypes {
				if containsCollectionEnumV8(payload, types, seen) {
					return true
				}
			}
		}
	}
	return false
}
