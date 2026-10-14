package semantics

import (
	"maps"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// Definite slot initialization is intersected at joins. A case local owns one
// guarded generation; a put retires that generation, including an empty case.
type collectionEnumSourceV8 struct {
	flow     *collectionOwnershipFlowV1
	roots    map[string]map[string]bool
	held     map[string]map[string]map[string]bool
	values   map[string]bool
	owned    map[string]bool
	structs  map[string]bool
	consumed map[string]bool
	views    map[string]string
	stale    map[string]bool
}

func validateCollectionEnumSourcesV8(f *collectionOwnershipFlowV1, fn *frontend.FuncDecl) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	p := collectionEnumSourceV8{flow: f, roots: map[string]map[string]bool{},
		held:   map[string]map[string]map[string]bool{},
		values: map[string]bool{}, owned: map[string]bool{}, consumed: map[string]bool{}}
	p.views, p.stale = map[string]string{}, map[string]bool{}
	p.structs = map[string]bool{}
	selected := false
	for _, local := range f.locals {
		selected = selected || containsCollectionEnumV8(local.TypeName, f.types, map[string]bool{})
	}
	if !selected {
		return nil
	}
	if fn.Async || fn.Closure {
		return ownershipDiagnosticf(fn.Pos, "enum collection requires a proved frame release walk")
	}
	return p.walk(fn.Body)
}

func (p *collectionEnumSourceV8) enum(name string) bool {
	info := p.flow.types[name]
	return info != nil && info.CollectionValue != nil && info.CollectionValue.EnumV7 != nil
}

func (p *collectionEnumSourceV8) index(index *frontend.IndexExpr) (string, string, bool) {
	base, direct := index.Base.(*frontend.IdentExpr)
	if !direct {
		return "", "", false
	}
	info := p.flow.types[p.flow.locals[base.Name].TypeName]
	if info == nil || info.CollectionElement == nil || info.CollectionElement.EnumV7 == nil {
		return "", "", false
	}
	key, stable := p.flow.collectionSlotKeyV1(base.Name, index.Index)
	if !stable {
		return base.Name, "", true
	}
	return base.Name, strings.TrimPrefix(key, base.Name), true
}

func (p *collectionEnumSourceV8) read(raw frontend.Expr, observation bool) error {
	if raw == nil {
		return nil
	}
	switch e := raw.(type) {
	case *frontend.IdentExpr:
		if err := p.readView(e.Name, e.At); err != nil {
			return err
		}
		if p.consumed[e.Name] {
			return ownershipDiagnosticf(e.At, "enum collection source '%s' is used after consume", e.Name)
		}
		if p.roots[e.Name] != nil && !observation {
			return ownershipDiagnosticf(e.At, "enum collection owner supports only local put, take and len")
		}
	case *frontend.FieldAccessExpr:
		return p.read(e.Base, e.Field == "len")
	case *frontend.IndexExpr:
		baseType, _ := inferExprTypeForDecl(e.Base, p.flow.locals, p.flow.globals,
			p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
		if info := p.flow.types[baseType]; info != nil && info.CollectionElement != nil &&
			info.CollectionElement.EnumV7 != nil {
			if _, direct := e.Base.(*frontend.IdentExpr); !direct {
				return ownershipDiagnosticf(e.At,
					"enum collection element access requires a direct local backing owner")
			}
		}
		root, key, selected := p.index(e)
		if selected {
			if !observation {
				return ownershipDiagnosticf(e.At, "enum collection read requires a local take or match view")
			}
			if key == "" || !p.roots[root][key] {
				return ownershipDiagnosticf(e.At,
					"enum collection read or take requires a locally initialized stable slot")
			}
			if err := p.read(e.Base, true); err != nil {
				return err
			}
		} else if err := p.read(e.Base, false); err != nil {
			return err
		}
		return p.read(e.Index, false)
	case *frontend.CallExpr:
		if err := p.readView(e.Name, e.At); err != nil {
			return err
		}
		name, _ := inferExprTypeForDecl(e, p.flow.locals, p.flow.globals,
			p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
		info := p.flow.types[name]
		constructor := p.caseBirthV10(e, info)
		for i, arg := range e.Args {
			if err := p.read(arg, constructor || p.enumBorrowArgumentV10(e, i, info)); err != nil {
				return err
			}
			if constructor {
				if err := p.payload(arg); err != nil {
					return err
				}
			}
		}
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := p.read(field.Value, true); err != nil {
				return err
			}
			if err := p.payload(field.Value); err != nil {
				return err
			}
		}
	case *frontend.MatchExpr:
		name, _ := inferExprTypeForDecl(e, p.flow.locals, p.flow.globals,
			p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
		if !p.flow.scalarFieldTypeV1(name) {
			return ownershipDiagnosticf(e.At, "enum collection match observation must return a scalar value")
		}
		if err := p.read(e.Value, true); err != nil {
			return err
		}
		for _, arm := range e.Cases {
			branch := p.clone()
			branch.bindViews(arm.Pattern, e.Value)
			if err := branch.read(arm.Guard, false); err != nil {
				return err
			}
			if err := branch.read(arm.Value, false); err != nil {
				return err
			}
		}
	case *frontend.BinaryExpr:
		if err := p.read(e.Left, false); err != nil {
			return err
		}
		return p.read(e.Right, false)
	case *frontend.UnaryExpr:
		return p.read(e.X, false)
	case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.NoneLitExpr, *frontend.StringLitExpr:
	default:
		return ownershipDiagnosticf(raw.Pos(),
			"enum collection release is not proved in this expression position")
	}
	return nil
}

func (p *collectionEnumSourceV8) clone() collectionEnumSourceV8 {
	copy := *p
	copy.roots = map[string]map[string]bool{}
	for name, slots := range p.roots {
		copy.roots[name] = maps.Clone(slots)
	}
	copy.values, copy.consumed = maps.Clone(p.values), maps.Clone(p.consumed)
	copy.owned = maps.Clone(p.owned)
	copy.structs = maps.Clone(p.structs)
	copy.held = p.cloneCarriers()
	copy.views, copy.stale = maps.Clone(p.views), maps.Clone(p.stale)
	return copy
}

func (p *collectionEnumSourceV8) join(other collectionEnumSourceV8) {
	p.joinCarriers(other)
	for name, owners := range other.views {
		p.views[name] = joinCollectionEnumViewOwnersV8(p.views[name], owners)
	}
	for name, slots := range p.roots {
		for key := range slots {
			if !other.roots[name][key] {
				delete(slots, key)
			}
		}
	}
	for name := range p.values {
		if !other.values[name] {
			delete(p.values, name)
		}
	}
	for name := range p.owned {
		if !other.owned[name] {
			delete(p.owned, name)
		}
	}
	for name := range p.structs {
		if !other.structs[name] {
			delete(p.structs, name)
		}
	}
	for name, consumed := range other.consumed {
		p.consumed[name] = p.consumed[name] || consumed
	}
	for name, stale := range other.stale {
		p.stale[name] = p.stale[name] || stale
	}
}

func (p *collectionEnumSourceV8) walk(body []frontend.Stmt) error {
	for _, raw := range body {
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			info := p.flow.types[p.flow.locals[stmt.Name].TypeName]
			if err := p.carrierBirth(stmt); err != nil {
				return err
			}
			if p.enum(p.flow.locals[stmt.Name].TypeName) {
				if index, take := stmt.Value.(*frontend.IndexExpr); take {
					root, key, selected := p.index(index)
					if !selected || key == "" || !p.roots[root][key] {
						return ownershipDiagnosticf(stmt.At,
							"enum collection take requires a locally initialized stable slot")
					}
					if err := p.read(stmt.Value, true); err != nil {
						return err
					}
					delete(p.roots[root], key)
					p.invalidateViews(root)
				} else if !p.caseBirthV10(stmt.Value, info) && !p.enumProducerV10(stmt.Value, info) {
					if err := p.read(stmt.Value, false); err != nil {
						return err
					}
					return ownershipDiagnosticf(stmt.At,
						"enum collection put source requires a direct case birth, local take "+
							"or checked nonthrowing owned producer")
				} else if err := p.read(stmt.Value, false); err != nil {
					return err
				}
				p.values[stmt.Name] = true
			} else if err := p.read(stmt.Value, p.roots[stmt.Name] != nil); err != nil {
				return err
			}
			delete(p.consumed, stmt.Name)
			p.bindViewAlias(stmt.Name, stmt.Value)
			p.owned[stmt.Name] = p.ownerBirth(stmt.Value) || p.structBirthV10(stmt.Value)
			p.structs[stmt.Name] = p.structBirthV10(stmt.Value)
			if p.roots[stmt.Name] != nil {
				p.owned[stmt.Name] = true
			}
		case *frontend.AssignStmt:
			if _, element := stmt.Target.(*frontend.IndexExpr); !element {
				if path, named := resourcePathForExpr(stmt.Target); named {
					root, _, _ := strings.Cut(path, ".")
					delete(p.structs, root)
				}
			}
			if handled, err := p.carrierPut(stmt); handled {
				if err != nil {
					return err
				}
				continue
			}
			if index, indexed := stmt.Target.(*frontend.IndexExpr); indexed {
				root, key, selected := p.index(index)
				if selected {
					source, named := stmt.Value.(*frontend.IdentExpr)
					if !named || !p.values[source.Name] {
						return ownershipDiagnosticf(stmt.At, "enum collection put requires a named case local")
					}
					if p.roots[root] == nil {
						return ownershipDiagnosticf(stmt.At, "enum collection put requires a local backing owner")
					}
					if err := p.read(stmt.Value, false); err != nil {
						return err
					}
					if err := p.read(index.Index, false); err != nil {
						return err
					}
					p.consumed[source.Name] = true
					if key != "" {
						p.roots[root][key] = true
					}
					p.invalidateViews(root)
					p.invalidateViews(source.Name)
					continue
				}
			}
			if target, named := stmt.Target.(*frontend.IdentExpr); named && p.values[target.Name] {
				return ownershipDiagnosticf(stmt.At,
					"enum collection put source replacement requires a generation proof")
			}
			if target, named := stmt.Target.(*frontend.IdentExpr); named && p.held[target.Name] != nil {
				return ownershipDiagnosticf(stmt.At,
					"nested enum collection header replacement requires a generation proof")
			}
			if err := p.read(stmt.Target, false); err != nil {
				return err
			}
			if err := p.read(stmt.Value, false); err != nil {
				return err
			}
			if target, named := stmt.Target.(*frontend.IdentExpr); named {
				p.owned[target.Name] = p.ownerBirth(stmt.Value)
				p.bindViewAlias(target.Name, stmt.Value)
			}
		case *frontend.IfStmt:
			if err := p.read(stmt.Cond, false); err != nil {
				return err
			}
			left, right := p.clone(), p.clone()
			if err := left.walk(stmt.Then); err != nil {
				return err
			}
			if err := right.walk(stmt.Else); err != nil {
				return err
			}
			left.join(right)
			*p = left
		case *frontend.WhileStmt:
			if err := p.read(stmt.Cond, false); err != nil {
				return err
			}
			entry := p.clone()
			settled := false
			for i := 0; i < collectionLoopWalkLimitV1; i++ {
				next := p.clone()
				if err := next.walk(stmt.Body); err != nil {
					return err
				}
				next.join(entry)
				settled = reflect.DeepEqual(next, *p)
				*p = next
				if settled {
					break
				}
			}
			if !settled {
				return ownershipDiagnosticf(stmt.At, "enum collection loop cannot prove a stable owner join")
			}
		case *frontend.MatchStmt:
			if err := p.read(stmt.Value, true); err != nil {
				return err
			}
			var joined *collectionEnumSourceV8
			for _, arm := range stmt.Cases {
				branch := p.clone()
				branch.bindViews(arm.Pattern, stmt.Value)
				if err := branch.read(arm.Guard, false); err != nil {
					return err
				}
				if err := branch.walk(arm.Body); err != nil {
					return err
				}
				if joined == nil {
					joined = &branch
				} else {
					joined.join(branch)
				}
			}
			if joined != nil {
				*p = *joined
			}
		case *frontend.ReturnStmt:
			if err := p.read(stmt.Value, false); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := p.read(stmt.Value, false); err != nil {
				return err
			}
		case *frontend.DropStmt:
			if err := p.read(stmt.Value, true); err != nil {
				return err
			}
			if name, named := stmt.Value.(*frontend.IdentExpr); named {
				p.consumed[name.Name] = true
				p.invalidateViews(name.Name)
			}
		default:
			return ownershipDiagnosticf(raw.Pos(),
				"enum collection release is not proved in this statement position")
		}
	}
	return nil
}

func (s *releaseDataflowBoundaryV1) collectionEnumTakeMaterializationV8(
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
	root, value := s.types[s.localTypes[base.Name]], s.types[name]
	return root != nil && root.ElemType == name && root.CollectionElement != nil &&
		root.CollectionElement.EnumV7 != nil && value != nil &&
		reflect.DeepEqual(root.CollectionElement, value.CollectionValue)
}
