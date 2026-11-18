package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// throwingOwnedErrorScalarThrowV14 reports whether a throw value is a
// non-owning case of the function's multi-variant owned error enum: a
// scalar-payload constructor call or a payload-free case. Such a throw
// carries no allocation, so it must not transfer the `$throw.<leaf>` owner
// that an owned-case throw on another path of the same function bound.
func (b *builder) throwingOwnedErrorScalarThrowV14(expr frontend.Expr) bool {
	if b == nil || b.fn.ThrowsType == "" {
		return false
	}
	errorType := b.fn.ThrowsType
	switch value := expr.(type) {
	case *frontend.CallExpr:
		if value == nil {
			return false
		}
		parts := strings.Split(value.Name, ".")
		if len(parts) < 2 {
			return false
		}
		typeName := value.ResolvedType
		if typeName == "" {
			typeName = strings.Join(parts[:len(parts)-1], ".")
		}
		info := b.types[errorType]
		caseName := parts[len(parts)-1]
		if typeName != errorType || info == nil ||
			len(value.Args) != len(info.CaseMap[caseName].PayloadTypes) {
			return false
		}
		return semantics.ThrowingOwnedErrorScalarCaseV14(errorType, caseName, b.types)
	case *frontend.FieldAccessExpr:
		if value == nil || value.EnumType != errorType || value.Field == "" {
			return false
		}
		base, named := value.Base.(*frontend.IdentExpr)
		info := b.types[errorType]
		if !named || base.Name != errorType || info == nil ||
			len(info.CaseMap[value.Field].PayloadTypes) != 0 ||
			info.CaseMap[value.Field].Ordinal != value.EnumOrdinal {
			return false
		}
		return semantics.ThrowingOwnedErrorScalarCaseV14(errorType, value.Field, b.types)
	}
	return false
}

// throwingOwnedErrorScalarThrowInputV14 names a scalar throw's input without
// the `$throw` root, which the release dataflow reads as an ancestor of every
// `$throw.<leaf>` owner. The value carries no owner, so it reads none.
func throwingOwnedErrorScalarThrowInputV14(path string) string {
	if path == "" || path == "$throw" || strings.HasPrefix(path, "$throw.") {
		return valueID(ValueLocal, "$throw_scalar_v14")
	}
	return path
}
