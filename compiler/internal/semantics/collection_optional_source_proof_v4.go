package semantics

import (
	"maps"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// The successor proves local collection owners, new-local takes and guarded
// local puts. Other source positions must not fall through to unguarded IR.
type collectionOptionalSourceProofV4 struct {
	flow         *collectionOwnershipFlowV1
	roots        map[string]bool
	declarations map[string]*frontend.LetStmt
	consumed     map[string]bool
	putSources   map[string]bool
	views        map[string]bool
	context      string
	materialized bool
	filled       map[string]bool
	parameters   map[string]bool
	nominal      NominalOptionalCollectionV4
	takePaths    [2]nominalOptionalTakenPathV4
}

type nominalOptionalTakenPathV4 struct {
	hole, survivor NominalOptionalInitializationV4
}

func validateCollectionOptionalSourcesV4(
	f *collectionOwnershipFlowV1, fn *frontend.FuncDecl,
) error {
	nominal, found := NominalOptionalCollectionSourceV4(fn, f.types, f.module, f.imports)
	for name, local := range f.locals {
		if IsNominalOptionalCollectionV4(f.types[local.TypeName]) &&
			(!found || nominal.Root != f.state.nominalOptionalRootV4 ||
				name != nominal.Root.Name || local.TypeName != nominal.CollectionType) {
			return ownershipDiagnosticf(fn.Pos, nominalOptionalScopeDiagnosticV4)
		}
	}
	if found {
		producers := []*frontend.CallExpr{nominal.Producer, nominal.SecondProducer}
		if nominal.Branch != nil && nominal.Refill != nil {
			producers = append(producers, nominal.Refill.Producer)
		}
		for _, step := range nominal.Initialization {
			producers = append(producers, step.Producer)
		}
		for _, call := range producers {
			if call == nil {
				continue
			}
			name, err := resolveCheckedCallName(call.Name, f.funcs, f.module, f.imports, call.At)
			sig, resolved := f.funcs[name]
			if err != nil || !resolved || sig.Async || sig.Generic || sig.ThrowsType != "" ||
				sig.ReturnType != "[]u8" || sig.ReturnOwnership == "borrow" {
				return ownershipDiagnosticf(call.At,
					"nominal optional member requires an owned slice producer")
			}
		}
	} else {
		nominal = NominalOptionalCollectionV4{}
	}
	if err := validateCollectionOptionalPutBirthsV4(f, fn, nominal); err != nil {
		return err
	}
	return checkCollectionOptionalSourceProofV4(f, fn, nominal)
}

func checkCollectionOptionalSourceProofV4(
	f *collectionOwnershipFlowV1, fn *frontend.FuncDecl,
	nominal NominalOptionalCollectionV4,
) error {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return nil
	}
	p := collectionOptionalSourceProofV4{
		nominal: nominal,
		flow:    f, roots: map[string]bool{}, declarations: map[string]*frontend.LetStmt{},
		consumed:   map[string]bool{},
		putSources: map[string]bool{}, views: map[string]bool{},
		filled: map[string]bool{}, parameters: map[string]bool{},
	}
	for _, parameter := range fn.Params {
		p.parameters[parameter.Name] = true
	}
	for name, local := range f.locals {
		if info := f.types[local.TypeName]; info != nil && info.CollectionElement != nil &&
			info.CollectionElement.OptionalV4 != nil {
			p.roots[name] = true
		}
	}
	if name, err := resolveCheckedCallName(fn.Name, f.funcs, f.module, f.imports, fn.Pos); err == nil {
		p.materialized = functionCanUseReleaseDataflowV1(
			fn, f.funcs[name], f.funcs, f.types, f.module, f.imports, true, true,
		)
	}
	p.collectPutSources(fn.Body)
	if err := p.walk(fn.Body, false); err != nil {
		return err
	}
	if nominal.Branch != nil && nominal.Take == nil {
		key, stable := p.indexKey(nominal.Puts[0].Target.(*frontend.IndexExpr))
		if !stable || !p.filled[key] {
			return ownershipDiagnosticf(nominal.Branch.At,
				"nominal slot must be initialized on both branch predecessors")
		}
	}
	return nil
}

func (p *collectionOptionalSourceProofV4) collectPutSources(body []frontend.Stmt) {
	for _, raw := range body {
		switch stmt := raw.(type) {
		case *frontend.AssignStmt:
			index, indexed := stmt.Target.(*frontend.IndexExpr)
			name, named := stmt.Value.(*frontend.IdentExpr)
			if indexed && named && p.index(index) {
				p.putSources[name.Name] = true
			}
		case *frontend.WhileStmt:
			p.collectPutSources(stmt.Body)
		case *frontend.IfStmt:
			p.collectPutSources(stmt.Then)
			p.collectPutSources(stmt.Else)
		case *frontend.IfLetStmt:
			p.collectPutSources(stmt.Then)
			p.collectPutSources(stmt.Else)
		case *frontend.ForRangeStmt:
			p.collectPutSources(stmt.Body)
		case *frontend.MatchStmt:
			for _, arm := range stmt.Cases {
				p.collectPutSources(arm.Body)
			}
		case *frontend.UnsafeStmt:
			p.collectPutSources(stmt.Body)
		case *frontend.IslandStmt:
			p.collectPutSources(stmt.Body)
		case *frontend.DeferStmt:
			p.collectPutSources(stmt.Body)
		}
	}
}

func (p *collectionOptionalSourceProofV4) index(index *frontend.IndexExpr) bool {
	if index == nil {
		return false
	}
	name, simple := index.Base.(*frontend.IdentExpr)
	return simple && p.roots[name.Name]
}

func (p *collectionOptionalSourceProofV4) indexKey(index *frontend.IndexExpr) (string, bool) {
	if literal, number := index.Index.(*frontend.NumberExpr); number {
		if value, valid := literal.Int32Value(); !valid || value < 0 {
			return "", false
		}
	}
	if name, symbolic := index.Index.(*frontend.IdentExpr); symbolic && p.parameters[name.Name] {
		return "", false
	}
	base := index.Base.(*frontend.IdentExpr)
	return p.flow.collectionSlotKeyV1(base.Name, index.Index)
}

func (p *collectionOptionalSourceProofV4) expr(raw frontend.Expr, indexAllowed bool) error {
	if raw == nil {
		return nil
	}
	switch e := raw.(type) {
	case *frontend.IdentExpr:
		if p.views[e.Name] {
			return ownershipDiagnosticf(e.At,
				"optional collection payload view supports only local scalar reads")
		}
		if p.consumed[e.Name] {
			return ownershipDiagnosticf(e.At,
				"optional collection source '%s' is used after consume", e.Name)
		}
		if p.roots[e.Name] {
			return ownershipDiagnosticf(e.At,
				"optional collection owner is supported only by local index and len operations")
		}
	case *frontend.FieldAccessExpr:
		for _, observation := range [2]*NominalOptionalObservationV4{
			p.nominal.Observation, p.nominal.TakenObservation,
		} {
			if observation != nil && e == observation.Projection && p.views[observation.Guard.Name] {
				return nil
			}
		}
		if base, direct := e.Base.(*frontend.IdentExpr); direct && p.views[base.Name] {
			if e.Field != "len" {
				return ownershipDiagnosticf(e.At,
					"optional collection payload view supports only its len field")
			}
			return nil
		}
		if base, direct := e.Base.(*frontend.IdentExpr); direct && p.roots[base.Name] {
			if e.Field != "len" {
				return ownershipDiagnosticf(e.At, "optional collection supports only its len field")
			}
			return nil
		}
		return p.expr(e.Base, false)
	case *frontend.IndexExpr:
		if base, direct := e.Base.(*frontend.IdentExpr); direct && p.views[base.Name] {
			return p.expr(e.Index, false)
		}
		if p.index(e) {
			if p.context != "" {
				return ownershipDiagnosticf(e.At,
					"optional collection index in %s is not supported", p.context)
			}
			if !indexAllowed {
				return ownershipDiagnosticf(e.At,
					"optional collection index requires a new local or a guarded observation")
			}
			var choice *NominalOptionalReadChoiceV4
			if obs := p.nominal.Observation; obs != nil && e == obs.Read {
				choice = obs.Choice
			}
			if p.nominal.TakeChoice != nil && e == p.nominal.Take.Value {
				choice = p.nominal.TakeChoice
			}
			if choice != nil {
				for _, alternative := range []frontend.Expr{choice.Assign.Value, choice.Local.Value} {
					key, stable := p.flow.collectionSlotKeyV1(p.nominal.Root.Name, alternative)
					if !stable || !p.filled[key] {
						return ownershipDiagnosticf(e.At,
							"optional collection choice requires both slots to be initialized")
					}
				}
				return p.expr(e.Index, false)
			}
			key, stable := p.indexKey(e)
			if !stable || !p.filled[key] {
				return ownershipDiagnosticf(e.At,
					"optional collection read requires an initialized stable slot")
			}
			return p.expr(e.Index, false)
		}
		if err := p.expr(e.Base, false); err != nil {
			return err
		}
		return p.expr(e.Index, false)
	case *frontend.CallExpr:
		if collectionNewBuiltinV1(e.Name) && e.ResolvedType != "" {
			info := p.flow.types[e.ResolvedType]
			if info != nil && info.CollectionElement != nil && info.CollectionElement.OptionalV4 != nil {
				return ownershipDiagnosticf(e.At,
					"optional collection requires a direct local collection_new birth")
			}
		}
		for _, arg := range e.Args {
			if err := p.expr(arg, false); err != nil {
				return err
			}
		}
	case *frontend.BinaryExpr:
		if err := p.expr(e.Left, false); err != nil {
			return err
		}
		return p.expr(e.Right, false)
	case *frontend.UnaryExpr:
		return p.expr(e.X, false)
	case *frontend.TryExpr:
		return p.expr(e.X, false)
	case *frontend.AwaitExpr:
		return p.expr(e.X, false)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if err := p.expr(field.Value, false); err != nil {
				return err
			}
		}
	case *frontend.MatchExpr:
		if err := p.expr(e.Value, false); err != nil {
			return err
		}
		for _, arm := range e.Cases {
			if err := p.expr(arm.Guard, false); err != nil {
				return err
			}
			if err := p.expr(arm.Value, false); err != nil {
				return err
			}
		}
	case *frontend.CatchExpr:
		if err := p.expr(e.Call, false); err != nil {
			return err
		}
		for _, arm := range e.Cases {
			if err := p.expr(arm.Guard, false); err != nil {
				return err
			}
			if err := p.expr(arm.Value, false); err != nil {
				return err
			}
		}
	case *frontend.ClosureExpr:
		if e.Decl != nil {
			return p.unsupportedBody(e.Decl.Body, "closure", false)
		}
	}
	return nil
}

func (p *collectionOptionalSourceProofV4) put(stmt *frontend.AssignStmt) error {
	if len(p.views) != 0 {
		return ownershipDiagnosticf(stmt.At,
			"optional collection put while a payload view is active is not supported")
	}
	source, named := stmt.Value.(*frontend.IdentExpr)
	if !named || p.declarations[source.Name] == nil {
		return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
	}
	info := p.flow.types[p.flow.locals[source.Name].TypeName]
	base := stmt.Target.(*frontend.IndexExpr).Base.(*frontend.IdentExpr)
	root := p.flow.types[p.flow.locals[base.Name].TypeName]
	if info == nil {
		return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
	}
	decl := p.declarations[source.Name]
	if IsNominalOptionalCollectionV4(root) {
		if p.nominal.Root == nil || base.Name != p.nominal.Root.Name ||
			info.Name != root.ElemType || !p.nominal.IsSlotBirth(decl) {
			return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
		}
	} else if info.CollectionValue == nil || info.CollectionValue.OptionalV4 == nil {
		return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
	}
	switch value := decl.Value.(type) {
	case *frontend.NoneLitExpr:
	case *frontend.StructLitExpr:
		if !p.nominal.IsPresentBirth(decl) {
			return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
		}
	case *frontend.IndexExpr:
		if !p.index(value) {
			return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
		}
	case *frontend.CallExpr:
		if collectionOptionalStringCopyBirthV4(value, info.ElemType) {
			break
		}
		sig, resolved := p.flow.funcs[value.Name]
		if !resolved || sig.ReturnType != info.ElemType || sig.ReturnOwnership == "borrow" ||
			sig.ThrowsType != "" {
			return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
		}
	default:
		return ownershipDiagnosticf(stmt.At, collectionOptionalPutSourceDiagnosticV4)
	}
	if err := p.expr(stmt.Value, false); err != nil {
		return err
	}
	p.consumed[source.Name] = true
	return nil
}

func (p *collectionOptionalSourceProofV4) branch(
	then, other []frontend.Stmt, deferred bool,
) error {
	entry := maps.Clone(p.consumed)
	filled := maps.Clone(p.filled)
	if err := p.walk(then, deferred); err != nil {
		return err
	}
	left := p.consumed
	leftFilled := p.filled
	p.consumed = maps.Clone(entry)
	p.filled = maps.Clone(filled)
	if err := p.walk(other, deferred); err != nil {
		return err
	}
	for name, consumed := range left {
		p.consumed[name] = p.consumed[name] || consumed
	}
	for key := range p.filled {
		p.filled[key] = p.filled[key] && leftFilled[key]
	}
	return nil
}

func (p *collectionOptionalSourceProofV4) unsupportedBody(
	body []frontend.Stmt, context string, deferred bool,
) error {
	previous := p.context
	p.context = context
	err := p.walk(body, deferred)
	p.context = previous
	return err
}

func (p *collectionOptionalSourceProofV4) bindBoundedTakePathsV4() bool {
	shape := p.nominal
	if p.declarations[shape.Root.Name] != shape.Root ||
		p.declarations[shape.TakeIndex.Name] != shape.TakeIndex {
		return false
	}
	sites := shape.Initialization[:2]
	for i, slot := range shape.TakeChoice.Slots {
		selected, survivor := sites[0], sites[1]
		if slot == survivor.Index {
			selected, survivor = survivor, selected
		}
		if selected.Index != slot || survivor.Index != shape.TakeChoice.Slots[1-i] {
			return false
		}
		for _, site := range [2]NominalOptionalInitializationV4{selected, survivor} {
			key, stable := p.indexKey(site.Put.Target.(*frontend.IndexExpr))
			if !stable || !p.filled[key] || site.Producer == nil ||
				p.declarations[site.Local.Name] != site.Local || !p.consumed[site.Local.Name] {
				return false
			}
		}
		p.takePaths[i] = nominalOptionalTakenPathV4{hole: selected, survivor: survivor}
	}
	return true
}

func (p *collectionOptionalSourceProofV4) walk(body []frontend.Stmt, deferred bool) error {
	for _, raw := range body {
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			if index, direct := stmt.Value.(*frontend.IndexExpr); direct && p.index(index) &&
				!p.materialized {
				return ownershipDiagnosticf(stmt.At,
					"optional collection take requires authenticated guarded sum materialization")
			}
			if p.roots[stmt.Name] {
				call, direct := stmt.Value.(*frontend.CallExpr)
				if !direct || !collectionNewBuiltinV1(call.Name) || deferred || p.context != "" {
					return ownershipDiagnosticf(stmt.At,
						"optional collection requires a direct local collection_new birth")
				}
				for _, arg := range call.Args {
					if err := p.expr(arg, false); err != nil {
						return err
					}
				}
				for key := range p.filled {
					if strings.HasPrefix(key, stmt.Name+"[") {
						delete(p.filled, key)
					}
				}
			} else if err := p.expr(stmt.Value, !deferred); err != nil {
				return err
			}
			if index, taken := stmt.Value.(*frontend.IndexExpr); taken && p.index(index) {
				if choice := p.nominal.TakeChoice; choice != nil && stmt == p.nominal.Take {
					if p.nominal.Refill != nil && !p.bindBoundedTakePathsV4() {
						return ownershipDiagnosticf(stmt.At, "nominal take requires two live residents")
					}
					for _, alternative := range []frontend.Expr{choice.Assign.Value, choice.Local.Value} {
						key, _ := p.flow.collectionSlotKeyV1(p.nominal.Root.Name, alternative)
						delete(p.filled, key)
					}
				} else {
					key, _ := p.indexKey(index)
					delete(p.filled, key)
				}
			}
			p.declarations[stmt.Name] = stmt
			delete(p.consumed, stmt.Name)
		case *frontend.AssignStmt:
			if target, direct := stmt.Target.(*frontend.IdentExpr); direct && p.roots[target.Name] {
				return ownershipDiagnosticf(stmt.At, "optional collection root replacement is not supported")
			}
			if target, direct := stmt.Target.(*frontend.IdentExpr); direct && p.putSources[target.Name] {
				return ownershipDiagnosticf(stmt.At,
					"optional collection put source replacement is not supported")
			}
			if index, indexed := stmt.Target.(*frontend.IndexExpr); indexed && p.index(index) {
				if deferred || p.context != "" {
					return ownershipDiagnosticf(stmt.At,
						"optional collection put in this source position is not supported")
				}
				if err := p.expr(index.Index, false); err != nil {
					return err
				}
				key, stable := p.indexKey(index)
				shape := p.nominal
				if shape.Refill != nil && stmt == shape.Refill.Put {
					if shape.TakeChoice == nil {
						if !stable || p.filled[key] ||
							shape.Branch != nil && (p.declarations[shape.Root.Name] != shape.Root ||
								p.declarations[shape.Take.Name] != shape.Take) {
							return ownershipDiagnosticf(stmt.At, "nominal refill requires its taken slot")
						}
					} else {
						if !stable || p.declarations[shape.Root.Name] != shape.Root ||
							p.declarations[shape.Take.Name] != shape.Take ||
							p.declarations[shape.TakeIndex.Name] != shape.TakeIndex ||
							!nominalOptionalNameV4(index.Index, shape.TakeIndex.Name) {
							return ownershipDiagnosticf(stmt.At, "nominal refill requires its taken index")
						}
						for i, path := range p.takePaths {
							if path.hole.Put == nil || path.hole.Index != shape.TakeChoice.Slots[i] ||
								path.survivor.Put == nil || path.survivor.Index != shape.TakeChoice.Slots[1-i] {
								return ownershipDiagnosticf(stmt.At, "nominal refill requires both taken paths")
							}
						}
						p.takePaths = [2]nominalOptionalTakenPathV4{}
						stable = false
					}
				}
				if p.nominal.Retires && stmt == p.nominal.Puts[1] && (!stable || !p.filled[key]) {
					return ownershipDiagnosticf(stmt.At,
						"nominal replacement requires an initialized slot")
				}
				if err := p.put(stmt); err != nil {
					return err
				}
				// The runtime put checks the bound and releases a present old
				// payload, so a moving index is sound. It names no stable slot,
				// so it initializes nothing a later read could rely on.
				if stable {
					p.filled[key] = true
				}
				continue
			}
			if err := p.expr(stmt.Target, false); err != nil {
				return err
			}
			if err := p.expr(stmt.Value, false); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := p.expr(stmt.Value, !deferred); err != nil {
				return err
			}
			previous := maps.Clone(p.views)
			filled := maps.Clone(p.filled)
			if observation := p.nominal.TakenObservation; observation != nil && stmt == observation.Guard {
				p.views[stmt.Name] = true
			} else if index, indexed := stmt.Value.(*frontend.IndexExpr); indexed && p.index(index) {
				p.views[stmt.Name] = true
			} else if name, named := stmt.Value.(*frontend.IdentExpr); named && p.putSources[name.Name] {
				p.views[stmt.Name] = true
			}
			if err := p.walk(stmt.Then, deferred); err != nil {
				return err
			}
			leftFilled := p.filled
			p.filled = maps.Clone(filled)
			p.views = previous
			// A source consumed on the present path is unavailable on either path.
			if err := p.walk(stmt.Else, deferred); err != nil {
				return err
			}
			for key := range p.filled {
				p.filled[key] = p.filled[key] && leftFilled[key]
			}
		case *frontend.IfStmt:
			if err := p.expr(stmt.Cond, false); err != nil {
				return err
			}
			if err := p.branch(stmt.Then, stmt.Else, deferred); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := p.expr(stmt.Cond, false); err != nil {
				return err
			}
			entry := maps.Clone(p.consumed)
			filled := maps.Clone(p.filled)
			// A second walk catches a loop-carried claim used after a put.
			for repeat := 0; repeat < 2; repeat++ {
				if err := p.walk(stmt.Body, deferred); err != nil {
					return err
				}
			}
			for name, consumed := range entry {
				p.consumed[name] = p.consumed[name] || consumed
			}
			p.filled = filled
		case *frontend.ForRangeStmt:
			if err := p.expr(stmt.Iterable, false); err != nil {
				return err
			}
			if err := p.expr(stmt.Start, false); err != nil {
				return err
			}
			if err := p.expr(stmt.End, false); err != nil {
				return err
			}
			if err := p.unsupportedBody(stmt.Body, "for", deferred); err != nil {
				return err
			}
		case *frontend.ReturnStmt:
			if err := p.expr(stmt.Value, false); err != nil {
				return err
			}
		case *frontend.ThrowStmt:
			if err := p.expr(stmt.Value, false); err != nil {
				return err
			}
		case *frontend.ExprStmt:
			if err := p.expr(stmt.Expr, false); err != nil {
				return err
			}
		case *frontend.DeferStmt:
			if err := p.walk(stmt.Body, true); err != nil {
				return err
			}
		case *frontend.UnsafeStmt:
			if err := p.unsupportedBody(stmt.Body, "unsafe", deferred); err != nil {
				return err
			}
		case *frontend.IslandStmt:
			if err := p.expr(stmt.Size, false); err != nil {
				return err
			}
			if err := p.unsupportedBody(stmt.Body, "island", deferred); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			if err := p.expr(stmt.Value, false); err != nil {
				return err
			}
			entry := maps.Clone(p.consumed)
			joined := maps.Clone(entry)
			for _, arm := range stmt.Cases {
				p.consumed = maps.Clone(entry)
				if err := p.expr(arm.Guard, false); err != nil {
					return err
				}
				if err := p.unsupportedBody(arm.Body, "match", deferred); err != nil {
					return err
				}
				for name, consumed := range p.consumed {
					joined[name] = joined[name] || consumed
				}
			}
			p.consumed = joined
		case *frontend.DropStmt:
			if err := p.expr(stmt.Value, false); err != nil {
				return err
			}
			if name, direct := stmt.Value.(*frontend.IdentExpr); direct && p.putSources[name.Name] {
				p.consumed[name.Name] = true
			}
		default:
			for _, expr := range collectionStmtReadsV1(raw) {
				if err := p.expr(expr, false); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
