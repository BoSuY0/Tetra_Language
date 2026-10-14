package lower

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/semantics"
)

func collectionLeafTypeV8(name, path string, types map[string]*semantics.TypeInfo) string {
	path = strings.ReplaceAll(path, "/", ".")
	parts := strings.Split(path, ".")
	for index := 0; index < len(parts); index++ {
		info := types[name]
		if info == nil {
			return ""
		}
		switch info.Kind {
		case semantics.TypeStruct:
			field, found := info.FieldMap[parts[index]]
			if !found {
				return ""
			}
			name = field.TypeName
		case semantics.TypeEnum:
			variant, found := info.CaseMap[parts[index]]
			if !found || index+1 >= len(parts) {
				return ""
			}
			index++
			payload, err := strconv.Atoi(parts[index])
			if err != nil || payload < 0 || payload >= len(variant.PayloadTypes) {
				return ""
			}
			name = variant.PayloadTypes[payload]
		case semantics.TypeOptional:
			if parts[index] != "value" {
				return ""
			}
			name = info.ElemType
		default:
			return ""
		}
	}
	return name
}
