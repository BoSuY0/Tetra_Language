package semantics

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
)

// ownedStringRecursionV16 is the provisional owned String return contract of
// one self-recursive function. While the function body is checked, its own
// recursive calls have no return descriptor yet. The contract lets those calls
// count as owned String births. The checker then proves every return owned
// under that assumption, and the post-check descriptor records the result.
//
// The assumption is sound only by induction over a terminating recursion, so
// the contract exists only when the body has a base return: a return that
// births a fresh String and makes no recursive call.
type ownedStringRecursionV16 struct {
	names map[string]bool
}

// newOwnedStringRecursionV16 returns the provisional contract for fn, or nil
// when fn is not a self-recursive local owned String producer with a base
// return. A recursion without a base return keeps no contract, so its
// recursive results stay unowned and the owned String return is refused.
func newOwnedStringRecursionV16(
	fn *frontend.FuncDecl, fullName string, sig FuncSig, explicit bool,
) *ownedStringRecursionV16 {
	if !explicit || fn == nil || len(fn.Body) == 0 || sig.ReturnType != "str" ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		!sig.ReleaseContractLocal || sig.Generic || sig.Async || sig.ThrowsType != "" ||
		sig.ReturnReleaseDescriptor != nil {
		return nil
	}
	names := map[string]bool{fn.Name: true}
	if fullName != "" {
		names[fullName] = true
	}
	if !ownedStringRecursionCallsSelfV16(fn.Body, names) ||
		!ownedStringRecursionHasBaseV16(fn.Body, names) {
		return nil
	}
	return &ownedStringRecursionV16{names: names}
}

// ownedStringRecursiveCallV16 reports whether call is a recursive call that
// the provisional contract treats as an owned String birth.
func ownedStringRecursiveCallV16(
	call *frontend.CallExpr, recursion *ownedStringRecursionV16,
) bool {
	return recursion != nil && call != nil && recursion.names[call.Name]
}

// ownedStringRecursionCallsSelfV16 reports whether root, a statement list or an
// expression, reaches a call to one of names.
func ownedStringRecursionCallsSelfV16(root any, names map[string]bool) bool {
	found := false
	asyncCollectionVisitV4(reflect.ValueOf(root), func(node reflect.Value) {
		if call, direct := node.Interface().(*frontend.CallExpr); direct && names[call.Name] {
			found = true
		}
	})
	return found
}

// ownedStringRecursionHasBaseV16 reports whether some return in body births a
// fresh String through an explicit copy and reaches no recursive call. The
// body is not rewritten yet, so the copy may still be the `.copy()` method.
func ownedStringRecursionHasBaseV16(body []frontend.Stmt, names map[string]bool) bool {
	found := false
	asyncCollectionVisitV4(reflect.ValueOf(body), func(node reflect.Value) {
		stmt, direct := node.Interface().(*frontend.ReturnStmt)
		if found || !direct || stmt.Value == nil ||
			!explicitCopyResultExpr(stmt.Value) {
			return
		}
		found = !ownedStringRecursionCallsSelfV16(stmt.Value, names)
	})
	return found
}
