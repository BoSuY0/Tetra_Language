package semantics

import "tetra_language/compiler/internal/frontend"

type ownedSliceAlternativeReturnV12 struct {
	params map[string]bool
}

// newOwnedSliceAlternativeReturnV12 recognizes one closed two-way choice
// between consumed allocation parameters. Each return transfers one parameter;
// normal exit cleanup releases the other parameter on that path.
func newOwnedSliceAlternativeReturnV12(
	fn *frontend.FuncDecl,
	sig FuncSig,
	explicit bool,
) *ownedSliceAlternativeReturnV12 {
	if !explicit || fn == nil || sig.Async || sig.ThrowsType != "" ||
		!ownedAllocationSliceType(sig.ReturnType) ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" || len(fn.Body) != 2 {
		return nil
	}
	branch, ok := fn.Body[0].(*frontend.IfStmt)
	if !ok || len(branch.Then) != 1 || len(branch.Else) != 0 ||
		!OwnedSliceBranchPlainReadV2(branch.Cond) {
		return nil
	}
	thenReturn, ok := branch.Then[0].(*frontend.ReturnStmt)
	if !ok {
		return nil
	}
	fallthroughReturn, ok := fn.Body[1].(*frontend.ReturnStmt)
	if !ok {
		return nil
	}
	left, leftOK := thenReturn.Value.(*frontend.IdentExpr)
	right, rightOK := fallthroughReturn.Value.(*frontend.IdentExpr)
	if !leftOK || !rightOK || left.Name == right.Name {
		return nil
	}
	params := map[string]bool{}
	ownedParams := 0
	for index, param := range fn.Params {
		if index >= len(sig.ParamTypes) || index >= len(sig.ParamOwnership) ||
			sig.ParamTypes[index] != sig.ReturnType ||
			semanticNormalizeOwnership(sig.ParamOwnership[index]) != "consume" {
			continue
		}
		ownedParams++
		params[param.Name] = true
	}
	if ownedParams != 2 || !params[left.Name] || !params[right.Name] {
		return nil
	}
	return &ownedSliceAlternativeReturnV12{params: params}
}

func (s *regionState) allowsOwnedSliceAlternativeReturnV12(
	expr frontend.Expr,
	typeName string,
) bool {
	if s == nil || s.ownedSliceAlternativeReturnV12 == nil ||
		!ownedAllocationSliceType(typeName) {
		return false
	}
	ident, ok := expr.(*frontend.IdentExpr)
	return ok && s.ownedSliceAlternativeReturnV12.params[ident.Name]
}
