package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// readNestedScalarObservationV12 proves a read-only walk through initialized
// nested collection slots. The walk observes the final slice header only. It
// does not move an element or create release authority for an intermediate
// header.
func (p *collectionNestedSourceV7) readNestedScalarObservationV12(
	expr *frontend.FieldAccessExpr,
) (bool, error) {
	if p == nil || p.flow == nil || p.flow.state == nil ||
		!p.flow.state.explicitMemoryRuntimeV2 || expr == nil || expr.Field != "len" ||
		p.context != "" {
		return false, nil
	}

	indexes := make([]*frontend.IndexExpr, 0, 2)
	var rootExpr frontend.Expr = expr.Base
	for {
		index, ok := rootExpr.(*frontend.IndexExpr)
		if !ok {
			break
		}
		indexes = append(indexes, index)
		rootExpr = index.Base
	}
	if len(indexes) < 2 {
		return false, nil
	}
	root, direct := rootExpr.(*frontend.IdentExpr)
	if !direct || root == nil {
		return false, nil
	}
	for left, right := 0, len(indexes)-1; left < right; left, right = left+1, right-1 {
		indexes[left], indexes[right] = indexes[right], indexes[left]
	}

	local, declared := p.flow.locals[root.Name]
	if !declared || !ownedCollectionReleaseV7(local.TypeName, p.flow.types) {
		return false, nil
	}
	typeName := local.TypeName
	for _, index := range indexes {
		info := p.flow.types[typeName]
		if info == nil || info.Kind != TypeSlice || info.CollectionElement == nil {
			return false, nil
		}
		typeName = info.ElemType
		if _, stable := p.flow.collectionSlotKeyV1("", index.Index); !stable {
			return false, nil
		}
	}
	leaf := p.flow.types[typeName]
	if leaf == nil || leaf.Kind != TypeSlice || !ownedAllocationSliceType(typeName) {
		return false, nil
	}

	if err := p.read(root, true); err != nil {
		return true, err
	}
	value := p.values[root.Name]
	for _, index := range indexes {
		key, _ := p.flow.collectionSlotKeyV1("", index.Index)
		if value == nil || value.roots[""] == nil || value.roots[""][key] == nil {
			return true, ownershipDiagnosticf(index.At,
				"nested collection observation requires a locally initialized stable slot")
		}
		if err := p.read(index.Index, false); err != nil {
			return true, err
		}
		value = value.roots[""][key]
	}
	return true, nil
}
