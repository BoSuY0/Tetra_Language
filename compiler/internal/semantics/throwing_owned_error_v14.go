package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// throwingOwnedErrorScalarThrowV13 admits a direct constructor throw of a
// non-owning case of a multi-variant owned error enum. Its payloads are plain
// one-slot scalars, so the error value carries no allocation owner and lowers
// a zero error token. The catch cleanup checks the exact owned tag before it
// uses that token. A payload-free case written without a call stays refused:
// the throw lowering resolves its token by call identity only.
func throwingOwnedErrorScalarThrowV13(
	expr frontend.Expr,
	errorType string,
	shape throwingOwnedErrorShapeV12,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	info := types[errorType]
	if info == nil || info.Kind != TypeEnum || len(info.EnumCases) < 2 {
		return false
	}
	if field, named := expr.(*frontend.FieldAccessExpr); named {
		return throwingOwnedErrorPayloadFreeThrowV14(field, errorType, types, module, imports)
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil {
		return false
	}
	name, variant, found, err := resolveEnumCaseConstructorCall(
		call, types, module, imports,
	)
	if err != nil || !found || name != errorType ||
		len(call.Args) != len(variant.PayloadTypes) ||
		variant.Ordinal == shape.variant.Ordinal || variant.Name == shape.variant.Name {
		return false
	}
	for index, arg := range call.Args {
		if !OwnedSliceBranchPlainReadV2(arg) ||
			!throwingOwnedErrorScalarPayloadV14(variant.PayloadTypes[index], types) {
			return false
		}
	}
	return true
}

// throwingOwnedErrorScalarPayloadV14 matches the lowering's scalar slot kinds.
func throwingOwnedErrorScalarPayloadV14(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.SlotCount != 1 {
		return false
	}
	switch info.Kind {
	case TypeI32, TypeI64, TypeU8, TypeU16, TypeBool, TypeU32:
		return true
	default:
		return false
	}
}

// ThrowingOwnedErrorScalarCaseV14 reports whether caseName is a non-owning
// case of the multi-variant owned error enum errorType: not the owned case,
// and every payload a plain one-slot scalar. Such a case carries no
// allocation owner, so its throw path births and releases nothing.
func ThrowingOwnedErrorScalarCaseV14(
	errorType, caseName string, types map[string]*TypeInfo,
) bool {
	shape, supported := throwingOwnedErrorShapeForV12(errorType, types)
	info := types[errorType]
	if !supported || info == nil || info.Kind != TypeEnum || len(info.EnumCases) < 2 {
		return false
	}
	variant, found := info.CaseMap[caseName]
	if !found || variant.Name == shape.variant.Name ||
		variant.Ordinal == shape.variant.Ordinal {
		return false
	}
	for _, payload := range variant.PayloadTypes {
		if !throwingOwnedErrorScalarPayloadV14(payload, types) {
			return false
		}
	}
	return true
}

// throwingOwnedErrorPayloadFreeThrowV14 admits `throw E.case` for a
// payload-free non-owning case of the owned error enum. It reads the case
// without resolving it in place, so the staged world stays unannotated.
func throwingOwnedErrorPayloadFreeThrowV14(
	field *frontend.FieldAccessExpr,
	errorType string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if field == nil || field.Field == "" {
		return false
	}
	base, named := field.Base.(*frontend.IdentExpr)
	if !named || base == nil || base.Name == "" {
		return false
	}
	ref := frontend.TypeRef{At: base.At, Kind: frontend.TypeRefNamed, Name: base.Name}
	typeName, err := resolveTypeName(&ref, module, imports)
	info := types[errorType]
	if err != nil || typeName != errorType || info == nil {
		return false
	}
	variant, found := info.CaseMap[field.Field]
	return found && len(variant.PayloadTypes) == 0 &&
		(field.EnumType == "" || field.EnumType == errorType &&
			field.EnumOrdinal == variant.Ordinal) &&
		ThrowingOwnedErrorScalarCaseV14(errorType, field.Field, types)
}
