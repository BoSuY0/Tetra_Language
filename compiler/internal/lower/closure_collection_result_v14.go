package lower

import (
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// closureResultCarrierTokenV14 resolves one returned leaf of a user enum
// constructor whose selected payload is a generated erased closure carrier.
// The leaf path names the user case, the payload index and then the carrier
// leaf. Only that exact payload is followed, so the carrier's own resolver
// supplies the existing physical claim. Any other shape reaches the
// predecessor refusal.
func (l *lowerer) closureResultCarrierTokenV14(expr frontend.Expr, path string) (int, bool) {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || l == nil || l.canonicalRelease == nil || path == "" {
		return 0, false
	}
	root, variant, found := l.resolveEnumCaseConstructor(call)
	if !found || strings.HasPrefix(root[strings.LastIndex(root, ".")+1:],
		"__v7_closure_erased_") || len(call.Args) != len(variant.PayloadTypes) {
		return 0, false
	}
	parts := strings.SplitN(path, ".", 3)
	if len(parts) != 3 || parts[0] != variant.Name {
		return 0, false
	}
	index, err := strconv.Atoi(parts[1])
	if err != nil || index < 0 || index >= len(call.Args) {
		return 0, false
	}
	payload := variant.PayloadTypes[index]
	if !strings.HasPrefix(payload[strings.LastIndex(payload, ".")+1:], "__v7_closure_erased_") {
		return 0, false
	}
	if typ, err := l.inferExprType(call.Args[index]); err != nil || typ != payload {
		return 0, false
	}
	return l.aggregateLeafOwnerTokenV1(call.Args[index], parts[2])
}
