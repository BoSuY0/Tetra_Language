package semantics

import "tetra_language/compiler/internal/frontend"

// checkOwnedStringConcatV12 admits one closed allocation shape. Each input
// is a direct String owner, a String parameter or a String literal, and two
// named inputs are distinct. The expression only reads them and creates a new
// owner, so every release remains independent.
func checkOwnedStringConcatV12(
	expr *frontend.BinaryExpr,
	leftType string,
	rightType string,
	effects *effectContext,
	state *regionState,
) (bool, error) {
	if expr == nil || state == nil || !state.explicitMemoryRuntimeV2 ||
		expr.Op != frontend.TokenPlus || leftType != "str" || rightType != "str" {
		return false, nil
	}
	leftName, leftReadable := ownedStringConcatOperandV15(expr.Left, state)
	rightName, rightReadable := ownedStringConcatOperandV15(expr.Right, state)
	if !leftReadable || !rightReadable || leftName != "" && leftName == rightName {
		return false, nil
	}
	if err := effects.requireAll(expr.At, []string{"alloc", "mem"}); err != nil {
		return true, err
	}
	if state.stringConcatExprsV12 == nil {
		state.stringConcatExprsV12 = make(map[*frontend.BinaryExpr]bool)
	}
	state.stringConcatExprsV12[expr] = true
	return true, nil
}
