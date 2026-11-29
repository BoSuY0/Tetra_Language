package semantics

import (
	"maps"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A map-like local record owns its key and value backing allocations as direct
// fields. A closure value collection already has its guarded element layout;
// the record adds no conditional owner of its own. Keep this admission narrow:
// every releasing field must be one direct owned slice and at least one field
// must be a checked closure collection.
func closureCollectionMapDataflowV12(
	name string,
	types map[string]*TypeInfo,
	explicit []bool,
) bool {
	if len(explicit) == 0 || !explicit[0] {
		return false
	}
	info := types[name]
	if info == nil || info.Kind != TypeStruct || len(info.Fields) == 0 {
		return false
	}
	selected := false
	for _, field := range info.Fields {
		if field.FunctionTypeValue {
			return false
		}
		fieldInfo := types[field.TypeName]
		if fieldInfo != nil && fieldInfo.Kind == TypeSlice &&
			fieldInfo.CollectionElement != nil && fieldInfo.CollectionElement.EnumV7 != nil &&
			closureCarrierContainedV12(fieldInfo.ElemType, types, map[string]bool{}) {
			selected = true
		}
		if semanticTypeNeedsReleaseLifecycleV1(field.TypeName, types) &&
			(fieldInfo == nil || fieldInfo.Kind != TypeSlice ||
				!ownedAllocationValueTypeV1(field.TypeName, true)) {
			return false
		}
	}
	return selected
}

// The closure checker has already resolved this local to one generated erased
// carrier. For this map lifecycle proof, admit only the zero-argument scalar
// observation used after a local take. Calls with arguments keep the general
// indirect-call quarantine.
func (s *releaseDataflowBoundaryV1) closureCollectionObservationCallV12(
	call *frontend.CallExpr,
) bool {
	return s != nil && call != nil && len(call.Args) == 0 && len(call.TypeArgs) == 0 &&
		s.locals[call.Name] && closureCarrierTypeV12(s.localTypes[call.Name])
}

func (s *releaseDataflowBoundaryV1) closureCollectionMapTakeMaterializationV12(
	name string,
	raw frontend.Expr,
) bool {
	index, indexed := raw.(*frontend.IndexExpr)
	if s == nil || !indexed || !s.canonicalAggregates || !s.explicitDeferredReleaseV2 {
		return false
	}
	path, stable := canonicalOwnershipAccessPath(index.Base)
	root, _, nested := strings.Cut(path, ".")
	if !stable || !nested || !s.locals[root] ||
		!closureCollectionMapDataflowV12(s.localTypes[root], s.types, []bool{true}) {
		return false
	}
	collection := s.types[s.pathTypeV1(path, s.localTypes)]
	value := s.types[name]
	return collection != nil && collection.Kind == TypeSlice && collection.ElemType == name &&
		collection.CollectionElement != nil && collection.CollectionElement.EnumV7 != nil &&
		value != nil && reflect.DeepEqual(collection.CollectionElement, value.CollectionValue)
}

// A local map-like record can own a closure collection field. Preserve the
// field's slot generations under its stable resource path. This does not grant
// header aliases, aggregate moves, parameters, returns, or method transport.
func (p *collectionEnumSourceV8) bindClosureCollectionFieldsV12(stmt *frontend.LetStmt) {
	if p == nil || stmt == nil {
		return
	}
	literal, direct := stmt.Value.(*frontend.StructLitExpr)
	info := p.flow.types[p.flow.locals[stmt.Name].TypeName]
	if !direct || info == nil || info.Kind != TypeStruct {
		return
	}
	for _, init := range literal.Fields {
		field, found := info.FieldMap[init.Name]
		typeInfo := p.flow.types[field.TypeName]
		source, named := init.Value.(*frontend.IdentExpr)
		if !found || typeInfo == nil || typeInfo.Kind != TypeSlice ||
			typeInfo.CollectionElement == nil || typeInfo.CollectionElement.EnumV7 == nil ||
			!named || p.roots[source.Name] == nil {
			continue
		}
		p.roots[stmt.Name+"."+init.Name] = maps.Clone(p.roots[source.Name])
	}
}
