package semantics

import (
	"maps"
	"reflect"
	"strings"
	"tetra_language/compiler/frontend/syntax"
)

// This successor admits local construction and whole-value put. Observations
// and takes stay refused until their sum claims have a source transport proof.
func validateCollectionEnumSourcesV7(f *collectionOwnershipFlowV1, fn *frontend.FuncDecl) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	roots := map[string]bool{}
	for name, local := range f.locals {
		info := f.types[local.TypeName]
		if info != nil && info.CollectionElement != nil && info.CollectionElement.EnumV7 != nil {
			roots[name] = true
		}
	}
	if len(roots) == 0 {
		return nil
	}
	sources := map[string]frontend.Expr{}
	consumed := map[string]bool{}
	var expr func(frontend.Expr, bool) error
	expr = func(raw frontend.Expr, length bool) error {
		if raw == nil {
			return nil
		}
		switch e := raw.(type) {
		case *frontend.IdentExpr:
			if consumed[e.Name] {
				return ownershipDiagnosticf(e.At, "enum collection source '%s' is used after consume", e.Name)
			}
			if roots[e.Name] && !length {
				return ownershipDiagnosticf(e.At, "enum collection owner supports only local put and len")
			}
		case *frontend.FieldAccessExpr:
			return expr(e.Base, e.Field == "len")
		case *frontend.IndexExpr:
			if base, direct := e.Base.(*frontend.IdentExpr); direct && roots[base.Name] {
				return ownershipDiagnosticf(e.At,
					"enum collection read or take requires a guarded source claim")
			}
			if err := expr(e.Base, false); err != nil {
				return err
			}
			return expr(e.Index, false)
		case *frontend.CallExpr:
			for _, arg := range e.Args {
				if err := expr(arg, false); err != nil {
					return err
				}
			}
		case *frontend.BinaryExpr:
			if err := expr(e.Left, false); err != nil {
				return err
			}
			return expr(e.Right, false)
		case *frontend.UnaryExpr:
			return expr(e.X, false)
		case *frontend.NumberExpr, *frontend.BoolLitExpr, *frontend.NoneLitExpr:
		default:
			return ownershipDiagnosticf(raw.Pos(),
				"enum collection release is not proved in this expression position")
		}
		return nil
	}
	var walk func([]frontend.Stmt) error
	walk = func(body []frontend.Stmt) error {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				call, direct := stmt.Value.(*frontend.CallExpr)
				if roots[stmt.Name] && (!direct || !collectionNewBuiltinV1(call.Name)) {
					return ownershipDiagnosticf(stmt.At,
						"enum collection owner requires a local collection_new birth")
				}
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
				if info := f.types[f.locals[stmt.Name].TypeName]; info != nil &&
					info.CollectionValue != nil && info.CollectionValue.EnumV7 != nil {
					if !collectionEnumConstructorV7(stmt.Value, info) {
						return ownershipDiagnosticf(stmt.At,
							"enum collection put source requires a direct case birth")
					}
					if err := f.collectionEnumPayloadBirthV7(stmt.Value); err != nil {
						return err
					}
					sources[stmt.Name] = stmt.Value
				}
				delete(consumed, stmt.Name)
			case *frontend.AssignStmt:
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				if indexed {
					base, local := index.Base.(*frontend.IdentExpr)
					if local && roots[base.Name] {
						source, named := stmt.Value.(*frontend.IdentExpr)
						if !named || sources[source.Name] == nil {
							return ownershipDiagnosticf(stmt.At, "enum collection put requires a named case local")
						}
						if _, stable := f.collectionSlotKeyV1(base.Name, index.Index); !stable {
							return ownershipDiagnosticf(stmt.At, "enum collection put requires a stable local index")
						}
						if err := expr(stmt.Value, false); err != nil {
							return err
						}
						if err := expr(index.Index, false); err != nil {
							return err
						}
						consumed[source.Name] = true
						continue
					}
				}
				if err := expr(stmt.Target, false); err != nil {
					return err
				}
				if target, local := stmt.Target.(*frontend.IdentExpr); local && sources[target.Name] != nil {
					return ownershipDiagnosticf(stmt.At,
						"enum collection put source replacement requires a generation proof")
				}
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
			case *frontend.ReturnStmt:
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
			case *frontend.ThrowStmt:
				if err := expr(stmt.Value, false); err != nil {
					return err
				}
			case *frontend.WhileStmt:
				return ownershipDiagnosticf(stmt.At,
					"enum collection loop requires a proved guarded claim lifetime join")
			case *frontend.IfStmt:
				return ownershipDiagnosticf(stmt.At,
					"enum collection branch requires a proved guarded claim lifetime join")
			default:
				return ownershipDiagnosticf(raw.Pos(),
					"enum collection release is not proved in this statement position")
			}
		}
		return nil
	}
	return walk(fn.Body)
}

func (f *collectionOwnershipFlowV1) collectionEnumPayloadBirthV7(expr frontend.Expr) error {
	constructor, filled := expr.(*frontend.CallExpr)
	if !filled {
		return nil
	}
	for _, arg := range constructor.Args {
		name, _ := inferExprTypeForDecl(arg, f.locals, f.globals,
			f.funcs, f.types, f.module, f.imports)
		if !typeContainsOwnedAllocationSlice(name, f.types, nil) {
			continue
		}
		call, direct := arg.(*frontend.CallExpr)
		if direct {
			sig := f.funcs[call.Name]
			if sig.ReleaseContractLocal && !sig.Async && sig.ThrowsType == "" &&
				sig.ReturnOwnership != "borrow" && len(sig.ParamTypes) == 0 && len(call.Args) == 0 &&
				ownedAllocationSliceType(sig.ReturnType) {
				continue
			}
		}
		return ownershipDiagnosticf(arg.Pos(), "enum collection payload birth requires a checked "+
			"zero-parameter owned producer; direct owner moves need a guarded allocation lifetime rebind")
	}
	return nil
}

func collectionEnumConstructorV7(expr frontend.Expr, info *TypeInfo) bool {
	switch value := expr.(type) {
	case *frontend.CallExpr:
		at := strings.LastIndex(value.Name, ".")
		if at < 0 || value.Name[:at] != info.Name {
			return false
		}
		variant, found := info.CaseMap[value.Name[at+1:]]
		return found && len(value.Args) == len(variant.PayloadTypes)
	case *frontend.FieldAccessExpr:
		base, direct := value.Base.(*frontend.IdentExpr)
		variant, found := info.CaseMap[value.Field]
		return direct && base.Name == info.Name && found && len(variant.PayloadTypes) == 0
	}
	return false
}

// Definite slot initialization is intersected at joins. A case local owns one
// guarded generation; a put retires that generation, including an empty case.
type collectionEnumSourceV8 struct {
	flow                      *collectionOwnershipFlowV1
	singletonV12              *instantiatedEnumCollectionSingletonV12
	roots                     map[string]map[string]bool
	held                      map[string]map[string]map[string]bool
	values                    map[string]bool
	owned                     map[string]bool
	structs                   map[string]bool
	consumed                  map[string]bool
	views                     map[string]string
	stale                     map[string]bool
	scalarObservationSinksV12 map[string]string
	heldStructsV14            structCarrierSlotsV14
	boundaryV18               map[string]string
	emptiedV18                map[string]map[string]bool
	// takenV18 is shared by every branch copy: a root taken on any path.
	takenV18 map[string]bool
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
	p.scalarObservationSinksV12 = map[string]string{}
	p.heldStructsV14 = structCarrierSlotsV14{}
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
	p.singletonV12 = currentInstantiatedEnumCollectionSingletonV12(f, fn)
	if p.singletonV12 != nil {
		p.values[p.singletonV12.parameterName] = true
	}
	p.seedBoundaryRootsV18(fn)
	if err := p.walk(fn.Body); err != nil {
		return err
	}
	if err := p.borrowRestoredV18(fn.Pos); err != nil {
		return err
	}
	p.handBorrowedHolesV18()
	return nil
}

func (p *collectionEnumSourceV8) enum(name string) bool {
	info := p.flow.types[name]
	return info != nil && info.CollectionValue != nil && info.CollectionValue.EnumV7 != nil
}

func (p *collectionEnumSourceV8) guardedRecordV12(name string) bool {
	info := p.flow.types[name]
	return info != nil && info.CollectionValue != nil && info.CollectionValue.EnumV7 != nil &&
		len(info.CollectionValue.EnumV7.Cases) == 0
}

func (p *collectionEnumSourceV8) index(index *frontend.IndexExpr) (string, string, bool) {
	root, rooted := resourcePathForExpr(index.Base)
	baseType, _ := inferExprTypeForDecl(index.Base, p.flow.locals, p.flow.globals,
		p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
	info := p.flow.types[baseType]
	if !rooted || p.roots[root] == nil || info == nil || info.CollectionElement == nil ||
		info.CollectionElement.EnumV7 == nil {
		return "", "", false
	}
	key, stable := p.flow.collectionSlotKeyV1(root, index.Index)
	if !stable {
		return root, "", true
	}
	return root, strings.TrimPrefix(key, root), true
}

func (p *collectionEnumSourceV8) read(raw frontend.Expr, observation bool) error {
	if raw == nil {
		return nil
	}
	switch e := raw.(type) {
	case *frontend.IdentExpr:
		delete(p.heldStructsV14, e.Name)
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
		if p.readEnumNestedConsumedLengthV12(e) {
			return nil
		}
		return p.read(e.Base, e.Field == "len")
	case *frontend.IndexExpr:
		baseType, _ := inferExprTypeForDecl(e.Base, p.flow.locals, p.flow.globals,
			p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
		if info := p.flow.types[baseType]; info != nil && info.CollectionElement != nil &&
			info.CollectionElement.EnumV7 != nil {
			if root, rooted := resourcePathForExpr(e.Base); !rooted || p.roots[root] == nil {
				return ownershipDiagnosticf(e.At,
					"enum collection element access requires a stable local backing owner")
			}
		}
		root, key, selected := p.index(e)
		if selected {
			if !observation {
				return ownershipDiagnosticf(e.At, "enum collection read requires a local take or match view")
			}
			if !p.slotReadableV18(root, key) {
				return ownershipDiagnosticf(e.At,
					"enum collection read or take requires a locally initialized stable slot")
			}
			if err := p.read(e.Base, true); err != nil {
				return err
			}
		} else if p.structCarrierBaseV14(e.Base) {
			// Indexing does not alias the carrier header; keep its slot proofs.
			held := p.heldStructsV14
			p.heldStructsV14 = nil
			err := p.read(e.Base, false)
			p.heldStructsV14 = held
			if err != nil {
				return err
			}
		} else if err := p.read(e.Base, false); err != nil {
			return err
		}
		return p.read(e.Index, false)
	case *frontend.CallExpr:
		p.clearEnumNestedConsumedMovesV12()
		if err := p.readView(e.Name, e.At); err != nil {
			return err
		}
		if _, arg, exact := p.instantiatedEnumCollectionSingletonCallV12(e); exact {
			if !p.values[arg.Name] {
				return ownershipDiagnosticf(
					e.At, "instantiated enum collection call requires a named enum owner",
				)
			}
			if err := p.read(arg, false); err != nil {
				return err
			}
			p.consumed[arg.Name] = true
			p.invalidateViews(arg.Name)
			return nil
		}
		name, _ := inferExprTypeForDecl(e, p.flow.locals, p.flow.globals,
			p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
		info := p.flow.types[name]
		constructor := p.caseBirthV10(e, info)
		for i, arg := range e.Args {
			if moved, whole := p.wholeRootCallMoveV18(e, i); whole {
				p.consumed[moved] = true
				p.invalidateViews(moved)
				continue
			}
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
	copy.scalarObservationSinksV12 = maps.Clone(p.scalarObservationSinksV12)
	copy.heldStructsV14 = p.cloneStructCarriersV14()
	p.cloneBoundaryV18(&copy)
	return copy
}

func (p *collectionEnumSourceV8) join(other collectionEnumSourceV8) {
	p.joinCarriers(other)
	p.joinStructCarriersV14(other)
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
	p.mergeEnumNestedConsumedMovesV12(other)
	p.joinBoundaryV18(other)
}

func (p *collectionEnumSourceV8) walk(body []frontend.Stmt) error {
	for _, raw := range body {
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			p.invalidateEnumNestedConsumedTargetV12(
				&frontend.IdentExpr{Name: stmt.Name},
			)
			if index, indexed := stmt.Value.(*frontend.IndexExpr); indexed {
				p.invalidateEnumNestedConsumedTargetV12(index.Base)
			}
			info := p.flow.types[p.flow.locals[stmt.Name].TypeName]
			p.structCarrierTakeV14(stmt)
			if err := p.carrierBirth(stmt); err != nil {
				return err
			}
			if p.enum(p.flow.locals[stmt.Name].TypeName) {
				if index, take := stmt.Value.(*frontend.IndexExpr); take {
					root, key, selected := p.index(index)
					if !selected || !p.slotReadableV18(root, key) {
						return ownershipDiagnosticf(stmt.At,
							"enum collection take requires a locally initialized stable slot")
					}
					if err := p.read(stmt.Value, true); err != nil {
						return err
					}
					delete(p.roots[root], key)
					p.markTakenV18(root, key)
					p.invalidateViews(root)
				} else if p.guardedRecordV12(p.flow.locals[stmt.Name].TypeName) &&
					p.structBirthV10(stmt.Value) {
					if err := p.read(stmt.Value, false); err != nil {
						return err
					}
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
			optionalOwnerV12 := p.collectionEnumOptionalOwnerBirthV12(stmt)
			p.owned[stmt.Name] = p.ownerBirth(stmt.Value) || p.structBirthV10(stmt.Value) ||
				optionalOwnerV12
			p.structs[stmt.Name] = p.structBirthV10(stmt.Value) ||
				p.guardedAggregateBirthV12(stmt.Value, p.flow.locals[stmt.Name].TypeName)
			if p.roots[stmt.Name] != nil {
				p.owned[stmt.Name] = true
			}
			p.bindClosureCollectionFieldsV12(stmt)
		case *frontend.AssignStmt:
			p.invalidateEnumNestedConsumedTargetV12(stmt.Target)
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
				p.recordEnumNestedConsumedMoveV12(stmt)
				continue
			}
			if handled, err := p.structCarrierPutV14(stmt); handled {
				if err != nil {
					return err
				}
				continue
			}
			if p.heapEnumFrameMoveV12(stmt) {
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
					if _, err := p.putBoundaryV18(stmt, root, key); err != nil {
						return err
					}
					p.consumed[source.Name] = true
					if key != "" {
						p.roots[root][key] = true
					}
					p.invalidateViews(root)
					p.invalidateViews(source.Name)
					p.recordEnumNestedConsumedMoveV12(stmt)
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
			p.recordEnumNestedConsumedMoveV12(stmt)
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
			if handled, err := p.instantiatedEnumCollectionSingletonReturnV12(stmt); handled {
				if err != nil {
					return err
				}
				continue
			}
			if root, whole := p.wholeRootReturnV18(stmt); whole {
				p.consumed[root] = true
				p.invalidateViews(root)
				continue
			}
			if err := p.read(stmt.Value, false); err != nil {
				return err
			}
			if err := p.borrowRestoredV18(stmt.At); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := p.read(stmt.Value, false); err != nil {
				return err
			}
			if err := p.borrowRestoredV18(stmt.At); err != nil {
				return err
			}
		case *frontend.DropStmt:
			if err := p.read(stmt.Value, true); err != nil {
				return err
			}
			if name, named := stmt.Value.(*frontend.IdentExpr); named {
				p.invalidateEnumNestedConsumedTargetV12(stmt.Value)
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
	if !direct {
		return s.collectionEnumStructFieldTakeV14(name, index)
	}
	if !s.locals[base.Name] {
		return false
	}
	root, value := s.types[s.localTypes[base.Name]], s.types[name]
	return root != nil && root.ElemType == name && root.CollectionElement != nil &&
		root.CollectionElement.EnumV7 != nil && value != nil &&
		reflect.DeepEqual(root.CollectionElement, value.CollectionValue)
}
