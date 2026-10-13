package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func (p *collectionEnumSourceV8) ownerBirth(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return false
	}
	if ownedAllocationSliceBuiltin(call.Name) || collectionNewBuiltinV1(call.Name) ||
		canonicalOwnedStringBirthV1(call.Name) || strings.HasSuffix(call.Name, ".copy") {
		return true
	}
	sig, found := ownedAllocationSliceCallSig(call, p.flow.funcs)
	return found && !sig.Async && sig.ThrowsType == "" && sig.ReturnOwnership != "borrow" &&
		(sig.ReturnReleaseDescriptor != nil || sig.ReleaseContractLocal)
}

func (p *collectionEnumSourceV8) payload(expr frontend.Expr) error {
	name, _ := inferExprTypeForDecl(expr, p.flow.locals, p.flow.globals,
		p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, p.flow.types)
	if supported && len(leaves) == 0 {
		return nil
	}
	// Payload structs and nested sums need their own generation assembly;
	// this transport currently binds direct two-word leaf owners.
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
