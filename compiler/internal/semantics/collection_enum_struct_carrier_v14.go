package semantics

import (
	"maps"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A struct carrier is a local collection whose element is a struct with at
// least one direct enum-collection field. Each stable slot keeps the slot
// proofs of those fields from the put of a named struct owner until a local
// take restores them under the taken local's field paths. Any other use of the
// carrier forgets the proofs, so a later field access stays refused.

func (p *collectionEnumSourceV8) structCarrierFieldsV14(collection string) []string {
	info := p.flow.types[collection]
	if info == nil || info.Kind != TypeSlice || info.CollectionElement == nil ||
		info.CollectionElement.EnumV7 != nil {
		return nil
	}
	return p.structEnumCollectionFieldsV14(info.ElemType)
}

func (p *collectionEnumSourceV8) structEnumCollectionFieldsV14(name string) []string {
	record := p.flow.types[name]
	if record == nil || record.Kind != TypeStruct {
		return nil
	}
	var fields []string
	for _, field := range record.Fields {
		info := p.flow.types[field.TypeName]
		if info != nil && info.Kind == TypeSlice && info.CollectionElement != nil &&
			info.CollectionElement.EnumV7 != nil {
			fields = append(fields, field.Name)
		}
	}
	return fields
}

func (p *collectionEnumSourceV8) structCarrierIndexV14(
	index *frontend.IndexExpr,
) (string, string, []string, bool) {
	base, direct := index.Base.(*frontend.IdentExpr)
	if !direct {
		return "", "", nil, false
	}
	local, found := p.flow.locals[base.Name]
	fields := p.structCarrierFieldsV14(local.TypeName)
	if !found || len(fields) == 0 {
		return "", "", nil, false
	}
	key, stable := p.flow.collectionSlotKeyV1(base.Name, index.Index)
	if !stable {
		return base.Name, "", fields, true
	}
	return base.Name, strings.TrimPrefix(key, base.Name), fields, true
}

// forgetFieldRootsV14 drops every field proof rooted at path.
func (p *collectionEnumSourceV8) forgetFieldRootsV14(path string) {
	for name := range p.roots {
		if strings.HasPrefix(name, path+".") {
			delete(p.roots, name)
		}
	}
}

// structCarrierPutV14 records `carrier[k] = owner` when every enum-collection
// field of owner has a live slot proof. Other puts into a carrier forget the
// carrier's proofs and keep the general checks.
func (p *collectionEnumSourceV8) structCarrierPutV14(stmt *frontend.AssignStmt) (bool, error) {
	if path, named := resourcePathForExpr(stmt.Target); named {
		if _, element := stmt.Target.(*frontend.IndexExpr); !element {
			p.forgetFieldRootsV14(path)
			delete(p.heldStructsV14, path)
		}
	}
	index, indexed := stmt.Target.(*frontend.IndexExpr)
	if !indexed {
		return false, nil
	}
	root, key, fields, selected := p.structCarrierIndexV14(index)
	if !selected {
		return false, nil
	}
	source, named := stmt.Value.(*frontend.IdentExpr)
	slots := map[string]map[string]bool{}
	for _, field := range fields {
		if named && p.roots[source.Name+"."+field] != nil {
			slots[field] = maps.Clone(p.roots[source.Name+"."+field])
		}
	}
	if key == "" || !named || len(slots) != len(fields) || p.consumed[root] {
		delete(p.heldStructsV14, root)
		return false, nil
	}
	if err := p.read(stmt.Value, true); err != nil {
		return true, err
	}
	if err := p.read(index.Index, false); err != nil {
		return true, err
	}
	if p.heldStructsV14[root] == nil {
		p.heldStructsV14[root] = map[string]map[string]map[string]bool{}
	}
	p.heldStructsV14[root][key] = slots
	p.forgetFieldRootsV14(source.Name)
	p.consumed[source.Name] = true
	p.invalidateViews(source.Name)
	p.invalidateViews(root)
	p.recordEnumNestedConsumedMoveV12(stmt)
	return true, nil
}

// structCarrierTakeV14 restores the field proofs of a stable slot on
// `let owner: S = carrier[k]`. It must run before the general read, which
// treats the carrier as an unproved use.
func (p *collectionEnumSourceV8) structCarrierTakeV14(stmt *frontend.LetStmt) {
	p.forgetFieldRootsV14(stmt.Name)
	index, indexed := stmt.Value.(*frontend.IndexExpr)
	if !indexed {
		return
	}
	root, key, _, selected := p.structCarrierIndexV14(index)
	if !selected || key == "" || p.consumed[root] {
		return
	}
	held := p.heldStructsV14[root][key]
	carrier := p.flow.types[p.flow.locals[root].TypeName]
	if held == nil || p.flow.locals[stmt.Name].TypeName != carrier.ElemType {
		return
	}
	for field, slots := range held {
		p.roots[stmt.Name+"."+field] = maps.Clone(slots)
	}
	delete(p.heldStructsV14[root], key)
}

// structCarrierBaseV14 reports a carrier local used only as an index base.
// Every other read of the carrier header (call, alias, literal field, drop,
// return) may rearrange its slots, so it forgets the carrier's proofs.
func (p *collectionEnumSourceV8) structCarrierBaseV14(expr frontend.Expr) bool {
	base, direct := expr.(*frontend.IdentExpr)
	return direct && len(p.structCarrierFieldsV14(p.flow.locals[base.Name].TypeName)) != 0
}

type structCarrierSlotsV14 = map[string]map[string]map[string]map[string]bool

func (p *collectionEnumSourceV8) cloneStructCarriersV14() structCarrierSlotsV14 {
	copy := structCarrierSlotsV14{}
	for name, slots := range p.heldStructsV14 {
		copy[name] = map[string]map[string]map[string]bool{}
		for key, fields := range slots {
			copy[name][key] = map[string]map[string]bool{}
			for field, element := range fields {
				copy[name][key][field] = maps.Clone(element)
			}
		}
	}
	return copy
}

func (p *collectionEnumSourceV8) joinStructCarriersV14(other collectionEnumSourceV8) {
	for name, slots := range p.heldStructsV14 {
		for key, fields := range slots {
			if !reflect.DeepEqual(fields, other.heldStructsV14[name][key]) {
				delete(slots, key)
			}
		}
	}
}

// collectionEnumStructCarrierElementV14 reports a struct whose owned fields
// are all direct enum collections and whose other fields are plain scalars.
// Such a struct owns its fields' backings exactly like a nested collection
// element, so a local take of it from a local carrier is a local owner.
func (f *collectionOwnershipFlowV1) collectionEnumStructCarrierElementV14(name string) bool {
	return CollectionEnumStructCarrierV14(name, f.types)
}

// CollectionEnumStructCarrierV14 is the type rule shared by the checker and
// the canonical release proof.
func CollectionEnumStructCarrierV14(name string, types map[string]*TypeInfo) bool {
	record := types[name]
	if record == nil || record.Kind != TypeStruct || len(record.Fields) == 0 {
		return false
	}
	selected := false
	for _, field := range record.Fields {
		info := types[field.TypeName]
		switch {
		case field.FunctionTypeValue || info == nil:
			return false
		case info.Kind == TypeI32 || info.Kind == TypeI64 || info.Kind == TypeU8 ||
			info.Kind == TypeU16 || info.Kind == TypeU32 || info.Kind == TypeBool:
		case info.Kind == TypeSlice && info.CollectionElement != nil &&
			info.CollectionElement.EnumV7 != nil && ownedCollectionReleaseV7(field.TypeName, types):
			selected = true
		default:
			return false
		}
	}
	return selected
}

// collectionEnumStructFieldTakeV14 admits `let v: E = owner.field[k]` to the
// release dataflow when owner is a local struct carrier element and field is
// one of its direct enum collections. The source walker proves the slot.
func (s *releaseDataflowBoundaryV1) collectionEnumStructFieldTakeV14(
	name string, index *frontend.IndexExpr,
) bool {
	path, stable := canonicalOwnershipAccessPath(index.Base)
	root, field, nested := strings.Cut(path, ".")
	if !stable || !nested || strings.Contains(field, ".") || !s.locals[root] ||
		!CollectionEnumStructCarrierV14(s.localTypes[root], s.types) {
		return false
	}
	collection, value := s.types[s.pathTypeV1(path, s.localTypes)], s.types[name]
	return collection != nil && collection.Kind == TypeSlice && collection.ElemType == name &&
		collection.CollectionElement != nil && collection.CollectionElement.EnumV7 != nil &&
		value != nil && reflect.DeepEqual(collection.CollectionElement, value.CollectionValue)
}
