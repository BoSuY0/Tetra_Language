package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Authenticate synthetic producer storage against the source expression and
// the independently verified PLIR output, rather than trusting its spelling.
func canonicalSyntheticSliceLocalV3(
	checked semantics.CheckedFunc, fn plir.Function, binding releasecontract.ReleaseBindingV1,
) (string, bool, bool) {
	if checked.Decl == nil || !canonicalOwnedSliceType(binding.TypeName) {
		return "", false, false
	}
	for _, stmt := range checked.Decl.Body {
		var value frontend.Expr
		name, inline := "", false
		switch stmt := stmt.(type) {
		case *frontend.ReturnStmt:
			if binding.ValueID != "alloc_intent:$return" || checked.ReturnType != binding.TypeName {
				continue
			}
			value, name, inline = stmt.Value, "$return", true
		case *frontend.AssignStmt:
			target, named := stmt.Target.(*frontend.IdentExpr)
			if !named {
				continue
			}
			local, exists := checked.Locals[target.Name]
			if !exists || local.TypeName != binding.TypeName || local.SlotCount != 2 {
				continue
			}
			base, synthetic := canonicalOverwriteAllocationLocal(
				trimReleaseValuePrefixV3(binding.ValueID))
			if !synthetic || base != target.Name || binding.ValueID != "local:"+
				trimReleaseValuePrefixV3(binding.ValueID) {
				continue
			}
			value, name = stmt.Value, target.Name
		default:
			continue
		}
		call, called := value.(*frontend.CallExpr)
		if !called {
			continue
		}
		for _, op := range fn.Ops {
			if binding.BirthID != op.ID+":output:0" || len(op.Outputs) != 1 ||
				op.Outputs[0] != binding.ValueID || op.Source != releaseSource(call.At) {
				continue
			}
			if inline && op.Kind == plir.OpAllocIntent && inheritedMemoryAllocationBuiltin(call.Name) ||
				!inline && op.Kind == plir.OpCall && op.CallTarget == call.Name {
				return name, inline, true
			}
		}
	}
	return "", false, false
}

func trimReleaseValuePrefixV3(value string) string {
	const prefix = "local:"
	if len(value) >= len(prefix) && value[:len(prefix)] == prefix {
		return value[len(prefix):]
	}
	return value
}

func (l *lowerer) transferInheritedSliceLetV3(stmt *frontend.LetStmt) error {
	f := l.canonicalRelease
	if f == nil || !l.inheritedMemoryCallABIV3 {
		return nil
	}
	source := releaseSource(stmt.At)
	transfers, produces := f.transferBySource[source], f.produceBySource[source]
	if len(transfers) == 0 {
		return nil
	}
	fromName, named := stmt.Value.(*frontend.IdentExpr)
	if !named || len(transfers) != 1 || len(produces) != 1 || len(f.dropBySource[source]) != 0 {
		return fmt.Errorf("lower: slice let transfer lacks exact source continuity")
	}
	from, oldToken, oldOK := f.bindingForRef(releasePlanIRRef(transfers[0]))
	to, newToken, newOK := f.bindingForRef(releasePlanIRRef(produces[0]))
	if !oldOK || !newOK || from.composite || to.composite || from.localName != fromName.Name ||
		to.localName != stmt.Name || from.storage != canonicalReleaseStorageAllocation ||
		to.storage != canonicalReleaseStorageAllocation || from.binding.TypeName != to.binding.TypeName ||
		from.binding.DescriptorID != to.binding.DescriptorID || from.local == to.local {
		return fmt.Errorf("lower: slice let transfer changes storage or allocation authority")
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: oldToken, OwnerTokenLocal: oldToken,
		HasOwnerToken: true, ReleaseTransferPlan: releasePlanIRRef(transfers[0]), Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: newToken, OwnerTokenLocal: newToken,
		HasOwnerToken: true, ReleaseProducePlan: releasePlanIRRef(produces[0]), Pos: stmt.At})
	l.islandSliceOwnerTokens[stmt.Name] = newToken
	l.markMovedOwnedLocal(from.local, -1)
	l.forgetOwnedAllocCleanupLocal(from.local)
	delete(f.transferBySource, source)
	delete(f.produceBySource, source)
	return nil
}
