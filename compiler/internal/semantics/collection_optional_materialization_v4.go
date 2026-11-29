package semantics

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
)

// This predicate authorizes sum materialization only. The checker separately
// proves the local source, slot hole and consume; PLIR proves the guarded claim.
func (s *releaseDataflowBoundaryV1) collectionOptionalTakeMaterializationV4(
	name string, raw frontend.Expr,
) bool {
	index, indexed := raw.(*frontend.IndexExpr)
	if !indexed || !s.canonicalAggregates || !s.explicitDeferredReleaseV2 {
		return false
	}
	base, direct := index.Base.(*frontend.IdentExpr)
	if !direct || !s.locals[base.Name] {
		return false
	}
	root := s.types[s.localTypes[base.Name]]
	optional := s.types[name]
	if root == nil || root.Kind != TypeSlice || root.ElemType != name ||
		root.CollectionElement == nil || root.CollectionElement.OptionalV4 == nil ||
		optional == nil || optional.Kind != TypeOptional {
		return false
	}
	if IsNominalOptionalCollectionV4(root) {
		shape, ok := NominalOptionalCollectionSourceV4(s.decl, s.types, s.module, s.imports)
		if !ok || shape.Take == nil || shape.Take.Value != index ||
			shape.Root.Name != base.Name || shape.CollectionType != root.Name {
			return false
		}
	} else if !reflect.DeepEqual(root.CollectionElement, optional.CollectionValue) {
		return false
	}
	derived, err := collectionOptionalElementLayoutV4(name, s.types)
	return err == nil && reflect.DeepEqual(root.CollectionElement.OptionalV4, derived)
}
