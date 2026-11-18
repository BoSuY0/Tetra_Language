package semantics

import "tetra_language/compiler/internal/frontend"

func (p *collectionEnumSourceV8) ownerBirth(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	// Method spelling grants no authority. Resolve a real receiver method to
	// its core intrinsic, then apply the same symbol resolution as call checking.
	resolvedCall := *call
	if _, err := rewriteSliceViewMethodCall(&resolvedCall,
		p.flow.locals, p.flow.globals, p.flow.types); err != nil {
		return false
	}
	name, builtin := ResolveBuiltinAlias(resolvedCall.Name)
	if !builtin {
		var err error
		name, err = resolveKnownCallName(resolvedCall.Name, p.flow.funcs,
			p.flow.module, p.flow.imports, call.At)
		if err != nil {
			return false
		}
	}
	if ownedAllocationSliceBuiltin(name) || collectionNewBuiltinV1(name) ||
		canonicalOwnedStringBirthV1(name) {
		return true
	}
	sig, found := p.flow.funcs[name]
	return found && !sig.Async && sig.ThrowsType == "" && sig.ReturnOwnership != "borrow" &&
		(sig.ReturnReleaseDescriptor != nil || sig.ReleaseContractLocal)
}

func (p *collectionEnumSourceV8) payload(expr frontend.Expr) error {
	name, _ := inferExprTypeForDecl(expr, p.flow.locals, p.flow.globals,
		p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
	if closureCarrierTypeV12(name) {
		// read() already checked and retired every constructor payload owner.
		return nil
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, p.flow.types)
	if supported && len(leaves) == 0 {
		return nil
	}
	if handled, err := p.guardedPayloadV12(expr, name); handled {
		return err
	}
	if handled, err := p.collectionEnumOptionalPayloadV12(expr, name); handled {
		return err
	}
	if info := p.flow.types[name]; info != nil && info.Kind == TypeStruct {
		return p.structPayloadV10(expr, name, supported)
	}
	// Inner sum payloads still need their own assembly. A checked producer
	// can instead supply the whole guarded value and its exact descriptor.
	if !supported || len(leaves) != 1 || leaves[0].Path != "" ||
		!(ownedAllocationSliceType(name) || ownedCollectionReleaseV7(name, p.flow.types) ||
			ownedStringLeafV7(name, p.flow.types)) {
		return ownershipDiagnosticf(expr.Pos(),
			"enum collection payload requires a direct owner leaf with an exact release claim")
	}
	if source, named := expr.(*frontend.IdentExpr); named && p.owned[source.Name] {
		if p.consumed[source.Name] {
			return ownershipDiagnosticf(expr.Pos(),
				"enum collection payload source '%s' is used after consume", source.Name)
		}
		p.consumed[source.Name] = true
		return nil
	}
	if p.ownerBirth(expr) {
		return nil
	}
	return ownershipDiagnosticf(expr.Pos(),
		"enum collection payload requires a nonthrowing owned birth or a named local owner")
}
