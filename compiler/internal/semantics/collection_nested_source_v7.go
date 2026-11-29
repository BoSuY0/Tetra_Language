package semantics

import (
	"maps"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// Definite initialization travels with the unique value, not with its old
// spelling. A slot contains the proof for the value moved into that slot.
type collectionNestedValueV7 struct {
	roots map[string]map[string]*collectionNestedValueV7
}

func cloneCollectionNestedValueV7(value *collectionNestedValueV7) *collectionNestedValueV7 {
	if value == nil {
		return nil
	}
	copy := &collectionNestedValueV7{roots: map[string]map[string]*collectionNestedValueV7{}}
	for path, slots := range value.roots {
		copy.roots[path] = map[string]*collectionNestedValueV7{}
		for index, child := range slots {
			copy.roots[path][index] = cloneCollectionNestedValueV7(child)
		}
	}
	return copy
}

type collectionNestedSourceV7 struct {
	flow                      *collectionOwnershipFlowV1
	values                    map[string]*collectionNestedValueV7
	consumed                  map[string]bool
	scalarObservationSinksV12 map[string]string
	matchViewsV13             map[string]bool
	context                   string
}

func (f *collectionOwnershipFlowV1) collectionNestedTakeOwnerV7(expr frontend.Expr) string {
	index, direct := expr.(*frontend.IndexExpr)
	if !direct || f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return ""
	}
	base, err := inferExprTypeForDecl(index.Base, f.locals, f.globals,
		f.funcs, f.types, f.module, f.imports)
	_, owner, named := f.collectionIndexRootV1(index)
	if err == nil && ownedCollectionReleaseV7(base, f.types) && named &&
		(owner == "local" || owner == "consume" || owner == "inout") {
		return "local"
	}
	return ""
}

func (f *collectionOwnershipFlowV1) collectionNestedValueOwnsV7(name string) bool {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return false
	}
	leaves, supported := OwnedReleaseLeavesV2(name, f.types)
	for _, leaf := range leaves {
		if supported && ownedCollectionReleaseV7(leaf.TypeName, f.types) {
			return true
		}
	}
	return f.collectionEnumStructCarrierElementV14(name)
}

func validateCollectionNestedSourcesV7(f *collectionOwnershipFlowV1, fn *frontend.FuncDecl) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	selected := false
	for _, local := range f.locals {
		info := f.types[local.TypeName]
		selected = selected || info != nil && info.CollectionElement != nil &&
			info.CollectionElement.NestedV7 != nil
	}
	if !selected {
		return nil
	}
	if fn.Async || fn.Closure {
		return ownershipDiagnosticf(fn.Pos,
			"nested collection owners require a proved async or closure frame release walk")
	}
	p := collectionNestedSourceV7{
		flow: f, values: map[string]*collectionNestedValueV7{}, consumed: map[string]bool{},
		scalarObservationSinksV12: map[string]string{},
	}
	return p.walk(fn.Body)
}

func (p *collectionNestedSourceV7) index(
	expr *frontend.IndexExpr,
) (map[string]*collectionNestedValueV7, string, bool) {
	name, err := inferExprTypeForDecl(expr.Base, p.flow.locals, p.flow.globals,
		p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
	info := p.flow.types[name]
	if err != nil || info == nil || info.CollectionElement == nil ||
		len(info.CollectionElement.OwnedLeaves) == 0 {
		return nil, "", false
	}
	path, named := resourcePathForExpr(expr.Base)
	if !named {
		return nil, "", true
	}
	root, field, _ := strings.Cut(path, ".")
	value := p.values[root]
	key, stable := p.flow.collectionSlotKeyV1(path, expr.Index)
	if !stable || value == nil {
		return nil, "", true
	}
	return value.roots[field], strings.TrimPrefix(key, path), true
}

func (p *collectionNestedSourceV7) read(expr frontend.Expr, whole bool) error {
	if expr == nil {
		return nil
	}
	_, indexed := expr.(*frontend.IndexExpr)
	_, fieldAccess := expr.(*frontend.FieldAccessExpr)
	if path, named := resourcePathForExpr(expr); named && !indexed && !fieldAccess {
		root, _, _ := strings.Cut(path, ".")
		if p.consumed[root] {
			return ownershipDiagnosticf(expr.Pos(),
				"nested collection source '%s' is used after consume", root)
		}
		if _, plain := expr.(*frontend.IdentExpr); plain && p.values[root] != nil &&
			len(p.values[root].roots) != 0 && !whole {
			return ownershipDiagnosticf(expr.Pos(),
				"nested collection value requires a unique move or a local scalar observation")
		}
		return nil
	}
	switch e := expr.(type) {
	case *frontend.FieldAccessExpr:
		if p.readNestedConsumedLengthV12(e) {
			return nil
		}
		if handled, err := p.readNestedScalarObservationV12(e); handled {
			return err
		}
		return p.read(e.Base, true)
	case *frontend.IndexExpr:
		slots, key, owning := p.index(e)
		if owning && (p.context != "" || slots == nil || slots[key] == nil) {
			return ownershipDiagnosticf(e.At,
				"nested collection index requires a locally initialized stable slot")
		}
		if err := p.read(e.Base, true); err != nil {
			return err
		}
		return p.read(e.Index, false)
	case *frontend.BinaryExpr:
		if err := p.read(e.Left, false); err != nil {
			return err
		}
		return p.read(e.Right, false)
	case *frontend.UnaryExpr:
		return p.read(e.X, false)
	case *frontend.CallExpr:
		p.clearNestedConsumedMovesV12()
		_, enumBirth := p.enumConstructorV8(e)
		for _, arg := range e.Args {
			name, _ := inferExprTypeForDecl(arg, p.flow.locals, p.flow.globals,
				p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
			if !enumBirth && carriedCollectionV1(name, p.flow.types) != "" &&
				!p.flow.funcs[e.Name].ReleaseContractLocal {
				return ownershipDiagnosticf(e.At,
					"nested collection builtin transport requires a recursive payload release proof")
			}
			if err := p.read(arg, true); err != nil {
				return err
			}
		}
	case *frontend.TryExpr:
		return p.read(e.X, whole)
	case *frontend.AwaitExpr:
		return ownershipDiagnosticf(e.At, "nested collection owners require an async frame release proof")
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := p.read(field.Value, true); err != nil {
				return err
			}
		}
	case *frontend.MatchExpr:
		if err := p.read(e.Value, true); err != nil {
			return err
		}
		for _, arm := range e.Cases {
			if err := p.read(arm.Guard, false); err != nil {
				return err
			}
			if err := p.read(arm.Value, false); err != nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		return ownershipDiagnosticf(e.At, "nested collection capture requires a closure release proof")
	case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.NoneLitExpr,
		*frontend.StringLitExpr:
		return nil
	default:
		return ownershipDiagnosticf(expr.Pos(),
			"nested collection release is not proved in this expression position")
	}
	return nil
}

func (p *collectionNestedSourceV7) value(expr frontend.Expr) (*collectionNestedValueV7, error) {
	if err := p.read(expr, true); err != nil {
		return nil, err
	}
	value := &collectionNestedValueV7{roots: map[string]map[string]*collectionNestedValueV7{}}
	switch e := expr.(type) {
	case *frontend.CallExpr:
		if collectionNewBuiltinV1(e.Name) {
			value.roots[""] = map[string]*collectionNestedValueV7{}
		}
		if err := p.enumValueV8(e, value); err != nil {
			return nil, err
		}
	case *frontend.IndexExpr:
		slots, key, owning := p.index(e)
		if owning {
			p.invalidateNestedConsumedTargetV12(e.Base)
			value = slots[key]
			delete(slots, key)
		}
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			part, err := p.value(field.Value)
			if err != nil {
				return nil, err
			}
			for path, slots := range part.roots {
				value.roots[joinCollectionLeafPathV1(field.Name, path)] = slots
			}
		}
	case *frontend.IdentExpr:
		if source := p.values[e.Name]; source != nil {
			value = cloneCollectionNestedValueV7(source)
			if len(source.roots) != 0 || ownedAllocationValueTypeV1(p.flow.locals[e.Name].TypeName, true) {
				p.consumed[e.Name] = true
			}
		}
	case *frontend.FieldAccessExpr:
		name, _ := inferExprTypeForDecl(e, p.flow.locals, p.flow.globals,
			p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
		if info := p.flow.types[name]; info != nil && info.CollectionElement != nil &&
			len(info.CollectionElement.OwnedLeaves) != 0 {
			return nil, ownershipDiagnosticf(e.At,
				"nested collection field extraction requires a proved element take")
		}
	}
	return value, nil
}

func (p *collectionNestedSourceV7) clone() collectionNestedSourceV7 {
	copy := *p
	copy.values = map[string]*collectionNestedValueV7{}
	for name, value := range p.values {
		copy.values[name] = cloneCollectionNestedValueV7(value)
	}
	copy.consumed = maps.Clone(p.consumed)
	copy.scalarObservationSinksV12 = maps.Clone(p.scalarObservationSinksV12)
	return copy
}

func intersectCollectionNestedValueV7(left, right *collectionNestedValueV7) {
	for path, slots := range right.roots {
		for key, child := range slots {
			other := left.roots[path][key]
			if other == nil {
				delete(slots, key)
			} else {
				intersectCollectionNestedValueV7(other, child)
			}
		}
	}
}

func (p *collectionNestedSourceV7) branches(left, right []frontend.Stmt) error {
	first, second := p.clone(), p.clone()
	if err := first.walk(left); err != nil {
		return err
	}
	if err := second.walk(right); err != nil {
		return err
	}
	for name, value := range second.values {
		if other := first.values[name]; other != nil {
			intersectCollectionNestedValueV7(other, value)
		} else {
			delete(second.values, name)
		}
	}
	for name, consumed := range first.consumed {
		second.consumed[name] = second.consumed[name] || consumed
	}
	second.mergeNestedConsumedMovesV12(&first)
	*p = second
	return nil
}

func (p *collectionNestedSourceV7) walk(body []frontend.Stmt) error {
	for _, raw := range body {
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			p.invalidateNestedConsumedTargetV12(&frontend.IdentExpr{Name: stmt.Name})
			if source, copy := stmt.Value.(*frontend.IdentExpr); copy && p.values[source.Name] != nil &&
				(len(p.values[source.Name].roots) != 0 ||
					ownedAllocationValueTypeV1(p.flow.locals[source.Name].TypeName, true)) {
				return ownershipDiagnosticf(stmt.At,
					"nested collection copies require a proved unique owner; use an element take")
			}
			if err := p.matchViewMoveV13(stmt.Value); err != nil {
				return err
			}
			value, err := p.value(stmt.Value)
			if err != nil {
				return err
			}
			p.values[stmt.Name] = value
			delete(p.consumed, stmt.Name)
		case *frontend.AssignStmt:
			if p.heapEnumFrameMoveV12(stmt) {
				continue
			}
			_, indexedTarget := stmt.Target.(*frontend.IndexExpr)
			if path, named := resourcePathForExpr(stmt.Target); named && !indexedTarget {
				root, field, _ := strings.Cut(path, ".")
				if value := p.values[root]; value != nil && value.roots[field] != nil {
					return ownershipDiagnosticf(stmt.At,
						"nested collection header replacement requires a release-generation proof")
				}
			}
			if index, indexed := stmt.Target.(*frontend.IndexExpr); indexed {
				slots, key, owning := p.index(index)
				if owning {
					if _, named := stmt.Value.(*frontend.IdentExpr); !named {
						return ownershipDiagnosticf(stmt.At,
							"nested collection put requires a named local owner")
					}
					if err := p.read(index.Base, true); err != nil {
						return err
					}
					if err := p.read(index.Index, false); err != nil {
						return err
					}
					if p.context != "" || slots == nil || key == "" {
						return ownershipDiagnosticf(stmt.At,
							"nested collection put requires a local stable slot")
					}
					if err := p.matchViewMoveV13(stmt.Value); err != nil {
						return err
					}
					p.invalidateNestedConsumedTargetV12(index.Base)
					value, err := p.value(stmt.Value)
					if err != nil {
						return err
					}
					slots[key] = value
					p.recordNestedConsumedMoveV12(index.Base, stmt.Value)
					continue
				}
			}
			if err := p.read(stmt.Target, true); err != nil {
				return err
			}
			if err := p.read(stmt.Value, false); err != nil {
				return err
			}
		case *frontend.IfStmt:
			if err := p.read(stmt.Cond, false); err != nil {
				return err
			}
			if err := p.branches(stmt.Then, stmt.Else); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := p.read(stmt.Cond, false); err != nil {
				return err
			}
			entry := p.clone()
			for i := 0; i < 2; i++ {
				if err := p.walk(stmt.Body); err != nil {
					return err
				}
			}
			for name, value := range p.values {
				if previous := entry.values[name]; previous != nil {
					intersectCollectionNestedValueV7(previous, value)
				}
			}
		case *frontend.ReturnStmt:
			if err := p.matchViewMoveV13(stmt.Value); err != nil {
				return err
			}
			if index, indexed := stmt.Value.(*frontend.IndexExpr); indexed {
				if _, _, owning := p.index(index); owning {
					return ownershipDiagnosticf(stmt.At,
						"nested collection return requires a named owned local")
				}
			}
			if err := p.read(stmt.Value, true); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := p.read(stmt.Value, true); err != nil {
				return err
			}
		case *frontend.DropStmt:
			if err := p.matchViewMoveV13(stmt.Value); err != nil {
				return err
			}
			if err := p.read(stmt.Value, true); err != nil {
				return err
			}
			if name, named := stmt.Value.(*frontend.IdentExpr); named {
				p.invalidateNestedConsumedTargetV12(stmt.Value)
				delete(p.values, name.Name)
				p.consumed[name.Name] = true
			}
		case *frontend.ExprStmt:
			if err := p.read(stmt.Expr, true); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			if err := p.matchV13(stmt); err != nil {
				return err
			}
		default:
			return ownershipDiagnosticf(raw.Pos(),
				"nested collection release is not proved in this statement position")
		}
	}
	return nil
}
