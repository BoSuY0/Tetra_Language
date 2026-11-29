package lower

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// collectionEnumStructFieldBaseV14 proves `owner.field` as the base of an enum
// collection take or put. The owner is a local struct carrier element whose
// field is one direct enum collection; the checker proved the slot.
func (f *canonicalReleaseFunction) collectionEnumStructFieldBaseV14(
	checked semantics.CheckedFunc,
	expr frontend.Expr,
	wantType string,
	operationInput string,
) bool {
	if f == nil {
		return false
	}
	path := collectionNestedSourcePathV7(expr)
	root, field, nested := strings.Cut(path, ".")
	if !nested || root == "" || field == "" || strings.Contains(field, ".") ||
		path != operationInput || f.collectionNestedPathTypeV7(path) != wantType {
		return false
	}
	rootLocal, found := checked.Locals[root]
	if !found || !semantics.CollectionEnumStructCarrierV14(rootLocal.TypeName, f.types) {
		return false
	}
	record := f.types[rootLocal.TypeName]
	member, fieldFound := record.FieldMap[field]
	collection := f.types[wantType]
	return fieldFound && member.TypeName == wantType && collection != nil &&
		collection.Kind == semantics.TypeSlice && collection.CollectionElement != nil &&
		collection.CollectionElement.EnumV7 != nil
}
