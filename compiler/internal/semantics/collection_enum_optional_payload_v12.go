package semantics

import "tetra_language/compiler/internal/frontend"

// collectionEnumOptionalOwnerBirthV12 proves one immutable optional wrapper
// around an exact, live guarded heap owner. The constructor proof fixes the
// active leaf and its source path before this pass retires the source local.
func (p *collectionEnumSourceV8) collectionEnumOptionalOwnerBirthV12(
	stmt *frontend.LetStmt,
) bool {
	if p == nil || p.flow == nil || p.flow.state == nil || stmt == nil ||
		stmt.Mutable || stmt.Const {
		return false
	}
	typeName := p.flow.locals[stmt.Name].TypeName
	info := p.flow.types[typeName]
	source, direct := stmt.Value.(*frontend.IdentExpr)
	sourceLocal, declared := LocalInfo{}, false
	if direct && source != nil {
		sourceLocal, declared = p.flow.locals[source.Name]
	}
	facts := p.flow.state.heapEnumFrameFactsV10c
	if info == nil || info.Kind != TypeOptional || !direct || source == nil ||
		!declared || sourceLocal.Mutable || sourceLocal.TypeName != info.ElemType ||
		p.consumed[source.Name] ||
		(!p.values[source.Name] && !p.owned[source.Name] && !p.structs[source.Name]) ||
		!guardedHeapConsumedSumV12(typeName, p.flow.types) || facts == nil ||
		facts.fn == nil {
		return false
	}
	proof, exact := HeapEnumConstructorProofForV12(
		facts.fn,
		typeName,
		stmt.Value,
		p.flow.types,
		p.flow.module,
		p.flow.imports,
	)
	if !exact || len(proof.Leaves) == 0 || len(proof.Sources) == 0 {
		return false
	}
	p.consumed[source.Name] = true
	p.invalidateViews(source.Name)
	return true
}

// collectionEnumOptionalPayloadV12 transports the whole proved optional into
// an outer enum case. It does not project a leaf or invent new authority.
func (p *collectionEnumSourceV8) collectionEnumOptionalPayloadV12(
	expr frontend.Expr,
	typeName string,
) (bool, error) {
	info := p.flow.types[typeName]
	if info == nil || info.Kind != TypeOptional ||
		!guardedHeapConsumedSumV12(typeName, p.flow.types) {
		return false, nil
	}
	source, direct := expr.(*frontend.IdentExpr)
	if !direct || source == nil || p.flow.locals[source.Name].TypeName != typeName ||
		!p.owned[source.Name] {
		return true, ownershipDiagnosticf(
			expr.Pos(),
			"enum collection optional payload requires an immutable proved local owner",
		)
	}
	if p.consumed[source.Name] {
		return true, ownershipDiagnosticf(
			expr.Pos(),
			"enum collection optional payload source '%s' is used after consume",
			source.Name,
		)
	}
	facts := p.flow.state.heapEnumFrameFactsV10c
	proof, exact := HeapEnumConstructorProofForV12(
		facts.fn,
		typeName,
		expr,
		p.flow.types,
		p.flow.module,
		p.flow.imports,
	)
	if !exact || len(proof.Leaves) == 0 || len(proof.Sources) == 0 {
		return true, ownershipDiagnosticf(
			expr.Pos(),
			"enum collection optional payload lacks an exact guarded source proof",
		)
	}
	p.consumed[source.Name] = true
	p.invalidateViews(source.Name)
	return true, nil
}
