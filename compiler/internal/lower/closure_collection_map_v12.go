package lower

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func semanticsCheckedFuncV12(f *canonicalReleaseFunction) semantics.CheckedFunc {
	if f != nil && f.sourceCheckedProgramV1 != nil {
		for _, checked := range f.sourceCheckedProgramV1.Funcs {
			if checked.Name == f.name {
				return checked
			}
		}
	}
	return semantics.CheckedFunc{}
}

// A closure map field is a stable local resource path whose two value slots
// alias the collection local used in the map literal. Admit only one direct
// struct field and one checked guarded-closure collection layout.
func (f *canonicalReleaseFunction) closureCollectionFieldBaseV12(
	checked semantics.CheckedFunc,
	expr frontend.Expr,
	wantType string,
	operationInput string,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return false
	}
	path := collectionNestedSourcePathV7(expr)
	root, field, nested := strings.Cut(path, ".")
	if !nested || root == "" || field == "" || strings.Contains(field, ".") ||
		path != operationInput || f.collectionNestedPathTypeV7(path) != wantType {
		return false
	}
	rootLocal, found := checked.Locals[root]
	record := f.types[rootLocal.TypeName]
	collection := f.types[wantType]
	if !found || record == nil || record.Kind != semantics.TypeStruct ||
		collection == nil || collection.Kind != semantics.TypeSlice ||
		collection.CollectionElement == nil || collection.CollectionElement.EnumV7 == nil {
		return false
	}
	member, fieldFound := record.FieldMap[field]
	if !fieldFound || member.TypeName != wantType {
		return false
	}
	element := f.types[collection.ElemType]
	if element == nil || element.Kind != semantics.TypeEnum {
		return false
	}
	base := element.Name[strings.LastIndex(element.Name, ".")+1:]
	return strings.HasPrefix(base, "__v7_closure_erased_")
}
