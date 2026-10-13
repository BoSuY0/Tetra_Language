package generics

import "tetra_language/compiler/internal/frontend"

// groupedCollectionTypeNameV4 is the TypeName entry hook. It keeps the
// generic specialization name consistent with semantic type resolution.
func groupedCollectionTypeNameV4(
	ref frontend.TypeRef,
	canonical CanonicalTypeFunc,
) (string, bool) {
	return frontend.CanonicalGroupedCollectionTypeV4(ref, func(inner frontend.TypeRef) string {
		if name, grouped := groupedCollectionTypeNameV4(inner, canonical); grouped {
			return name
		}
		return TypeName(inner, canonical)
	})
}
