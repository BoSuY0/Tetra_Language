package semantics

import "tetra_language/compiler/internal/frontend"

// readEnumNestedConsumedLengthV12 mirrors the nested-collection proof for the
// enum payload source pass. It accepts only a scalar header length whose move
// chain still ends at a live local nested-collection owner.
func (p *collectionEnumSourceV8) readEnumNestedConsumedLengthV12(
	expr *frontend.FieldAccessExpr,
) bool {
	if p == nil || p.flow == nil || p.flow.state == nil ||
		!p.flow.state.explicitMemoryRuntimeV2 || expr == nil || expr.Field != "len" {
		return false
	}
	source, direct := expr.Base.(*frontend.IdentExpr)
	if !direct || source == nil || !p.consumed[source.Name] {
		return false
	}
	local, declared := p.flow.locals[source.Name]
	if !declared || !p.flow.collectionNestedValueOwnsV7(local.TypeName) ||
		(p.roots[source.Name] == nil && p.held[source.Name] == nil &&
			!p.values[source.Name]) {
		return false
	}

	current := source.Name
	seen := make(map[string]bool, len(p.scalarObservationSinksV12)+1)
	for p.consumed[current] {
		if seen[current] {
			return false
		}
		seen[current] = true
		sink, proved := p.scalarObservationSinksV12[current]
		if !proved || sink == "" {
			return false
		}
		current = sink
	}
	owner, localOwner := p.flow.locals[current]
	if !localOwner || !p.flow.collectionNestedValueOwnsV7(owner.TypeName) {
		return false
	}
	p.flow.state.nestedConsumedLengthExprsV12[expr] = true
	return true
}

func (p *collectionEnumSourceV8) invalidateEnumNestedConsumedTargetV12(
	expr frontend.Expr,
) {
	if p == nil {
		return
	}
	root := collectionNestedRootV12(expr)
	if root == "" {
		return
	}
	for source, sink := range p.scalarObservationSinksV12 {
		if source == root || sink == root {
			delete(p.scalarObservationSinksV12, source)
		}
	}
}

func (p *collectionEnumSourceV8) recordEnumNestedConsumedMoveV12(
	stmt *frontend.AssignStmt,
) {
	if p == nil || stmt == nil {
		return
	}
	index, indexed := stmt.Target.(*frontend.IndexExpr)
	source, direct := stmt.Value.(*frontend.IdentExpr)
	if !indexed || !direct || source == nil {
		return
	}
	sink := collectionNestedRootV12(index.Base)
	local, declared := p.flow.locals[source.Name]
	baseType, err := inferExprTypeForDecl(
		index.Base,
		p.flow.locals,
		p.flow.globals,
		p.flow.funcs,
		p.flow.types,
		p.flow.module,
		p.flow.imports,
	)
	base := p.flow.types[baseType]
	if err != nil || !declared || sink == "" || sink == source.Name || base == nil ||
		base.Kind != TypeSlice || base.ElemType != local.TypeName ||
		!p.flow.collectionNestedValueOwnsV7(local.TypeName) {
		return
	}
	if p.scalarObservationSinksV12 == nil {
		p.scalarObservationSinksV12 = map[string]string{}
	}
	p.consumed[source.Name] = true
	p.scalarObservationSinksV12[source.Name] = sink
}

func (p *collectionEnumSourceV8) clearEnumNestedConsumedMovesV12() {
	if p != nil {
		clear(p.scalarObservationSinksV12)
	}
}

func (p *collectionEnumSourceV8) mergeEnumNestedConsumedMovesV12(
	other collectionEnumSourceV8,
) {
	if p == nil {
		return
	}
	for source, sink := range p.scalarObservationSinksV12 {
		if other.scalarObservationSinksV12[source] != sink {
			delete(p.scalarObservationSinksV12, source)
		}
	}
}
