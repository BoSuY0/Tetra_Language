package semantics

import "tetra_language/compiler/internal/frontend"

// HasCanonicalAllocationEarlyReturnV1 admits one local allocation followed by
// an if-return and a final return. Only length arithmetic can observe the
// allocation. There are no aliases, ownership transfers or mutable branches.
// PLIR must independently prove cleanup at both terminal blocks.
func HasCanonicalAllocationEarlyReturnV1(
	fn *frontend.FuncDecl, sig FuncSig, types map[string]*TypeInfo,
) bool {
	if fn == nil || len(fn.Body) != 3 || sig.Async || sig.ThrowsType != "" ||
		sig.ReturnOwnership != "" {
		return false
	}
	result := types[sig.ReturnType]
	if result == nil || result.Kind != TypeI32 {
		return false
	}
	params := map[string]TypeKind{}
	for index, name := range sig.ParamNames {
		if index >= len(sig.ParamTypes) ||
			index < len(sig.ParamOwnership) && sig.ParamOwnership[index] != "" {
			return false
		}
		info := types[sig.ParamTypes[index]]
		if info == nil || info.Kind != TypeI32 && info.Kind != TypeBool {
			return false
		}
		params[name] = info.Kind
	}
	allocation, ok := fn.Body[0].(*frontend.LetStmt)
	if !ok || !canonicalOwnedAllocationCall(allocation.Value) {
		return false
	}
	call := allocation.Value.(*frontend.CallExpr)
	switch size := call.Args[0].(type) {
	case *frontend.NumberExpr:
	case *frontend.IdentExpr:
		if params[size.Name] != TypeI32 {
			return false
		}
	default:
		return false
	}
	branch, ok := fn.Body[1].(*frontend.IfStmt)
	if !ok || len(branch.Then) != 1 || len(branch.Else) != 0 {
		return false
	}
	condition, ok := branch.Cond.(*frontend.IdentExpr)
	if !ok || params[condition.Name] != TypeBool {
		return false
	}
	first, ok := branch.Then[0].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	last, ok := fn.Body[2].(*frontend.ReturnStmt)
	return ok && allocationLengthResultV1(first.Value, allocation.Name) &&
		allocationLengthResultV1(last.Value, allocation.Name)
}

func allocationLengthResultV1(expr frontend.Expr, owner string) bool {
	switch value := expr.(type) {
	case *frontend.NumberExpr:
		return true
	case *frontend.FieldAccessExpr:
		base, ok := value.Base.(*frontend.IdentExpr)
		return ok && base.Name == owner && value.Field == "len"
	case *frontend.BinaryExpr:
		return (value.Op == frontend.TokenPlus || value.Op == frontend.TokenMinus) &&
			allocationLengthResultV1(value.Left, owner) &&
			allocationLengthResultV1(value.Right, owner)
	default:
		return false
	}
}
