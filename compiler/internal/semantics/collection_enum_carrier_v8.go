package semantics

import (
	"maps"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func (p *collectionEnumSourceV8) carrierType(name string) bool {
	info := p.flow.types[name]
	if info == nil || info.CollectionElement == nil || info.CollectionElement.NestedV7 == nil {
		return false
	}
	elem := p.flow.types[info.ElemType]
	return elem != nil && elem.CollectionElement != nil && elem.CollectionElement.EnumV7 != nil
}

func (p *collectionEnumSourceV8) carrierIndex(
	index *frontend.IndexExpr,
) (string, string, bool) {
	base, direct := index.Base.(*frontend.IdentExpr)
	if !direct || !p.carrierType(p.flow.locals[base.Name].TypeName) {
		return "", "", false
	}
	key, stable := p.flow.collectionSlotKeyV1(base.Name, index.Index)
	if !stable {
		return base.Name, "", true
	}
	return base.Name, strings.TrimPrefix(key, base.Name), true
}

func (p *collectionEnumSourceV8) carrierPut(stmt *frontend.AssignStmt) (bool, error) {
	index, indexed := stmt.Target.(*frontend.IndexExpr)
	if !indexed {
		return false, nil
	}
	root, key, selected := p.carrierIndex(index)
	if !selected {
		return false, nil
	}
	source, named := stmt.Value.(*frontend.IdentExpr)
	if !named || p.roots[source.Name] == nil || key == "" || p.held[root] == nil {
		return true, ownershipDiagnosticf(stmt.At,
			"nested enum collection put requires a named local owner and stable slot")
	}
	if err := p.read(stmt.Value, true); err != nil {
		return true, err
	}
	p.held[root][key] = maps.Clone(p.roots[source.Name])
	p.consumed[source.Name] = true
	return true, nil
}

func (p *collectionEnumSourceV8) carrierBirth(stmt *frontend.LetStmt) error {
	name := p.flow.locals[stmt.Name].TypeName
	if p.carrierType(name) {
		call, direct := stmt.Value.(*frontend.CallExpr)
		if !direct || !collectionNewBuiltinV1(call.Name) {
			return ownershipDiagnosticf(stmt.At,
				"nested enum collection carrier requires a local collection_new birth")
		}
		p.held[stmt.Name] = map[string]map[string]bool{}
	}
	info := p.flow.types[name]
	if info == nil || info.CollectionElement == nil || info.CollectionElement.EnumV7 == nil {
		return nil
	}
	if index, take := stmt.Value.(*frontend.IndexExpr); take {
		root, key, selected := p.carrierIndex(index)
		if !selected || key == "" || p.held[root][key] == nil || p.consumed[root] {
			return ownershipDiagnosticf(stmt.At,
				"nested enum collection take requires a locally initialized stable slot")
		}
		p.roots[stmt.Name] = maps.Clone(p.held[root][key])
		delete(p.held[root], key)
		return nil
	}
	if call, direct := stmt.Value.(*frontend.CallExpr); direct {
		if candidate, _, exact := p.instantiatedEnumCollectionSingletonCallV12(
			call,
		); exact && candidate.returnType == name {
			p.roots[stmt.Name] = map[string]bool{"[0]": true}
			return nil
		}
	}
	if p.resultRootBirthV18(stmt) {
		p.roots[stmt.Name] = map[string]bool{}
		p.boundaryV18[stmt.Name] = collectionEnumBoundaryResultV18
		delete(p.emptiedV18, stmt.Name)
		return nil
	}
	call, direct := stmt.Value.(*frontend.CallExpr)
	if !direct || !collectionNewBuiltinV1(call.Name) {
		return ownershipDiagnosticf(stmt.At,
			"enum collection owner requires a local collection_new birth")
	}
	p.roots[stmt.Name] = map[string]bool{}
	return nil
}

func (p *collectionEnumSourceV8) cloneCarriers() map[string]map[string]map[string]bool {
	copy := map[string]map[string]map[string]bool{}
	for name, slots := range p.held {
		copy[name] = map[string]map[string]bool{}
		for key, element := range slots {
			copy[name][key] = maps.Clone(element)
		}
	}
	return copy
}

func (p *collectionEnumSourceV8) joinCarriers(other collectionEnumSourceV8) {
	for name, slots := range p.held {
		for key, element := range slots {
			if !reflect.DeepEqual(element, other.held[name][key]) {
				delete(slots, key)
			}
		}
	}
}
