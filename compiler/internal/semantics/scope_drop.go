package semantics

import "tetra_language/compiler/internal/frontend"

func consumeScopeDropLocal(
	expr frontend.Expr, locals map[string]LocalInfo, types map[string]*TypeInfo, state *regionState,
) error {
	id, ok := expr.(*frontend.IdentExpr)
	if !ok || state == nil {
		return nil
	}
	info := types[locals[id.Name].TypeName]
	if info == nil || info.DropMethod == "" {
		return nil
	}
	for index, name := range state.paramNames {
		if name != id.Name || index >= len(state.paramOwnership) {
			continue
		}
		if owner := state.paramOwnership[index]; owner == "borrow" || owner == "inout" {
			return ownershipDiagnosticf(id.At, "cannot move %s parameter '%s'", owner, id.Name)
		}
	}
	state.markConsumed(id.Name, id.At)
	return nil
}
