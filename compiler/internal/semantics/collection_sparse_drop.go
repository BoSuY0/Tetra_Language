package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A key lookup can precede a checked sparse edit that removes a record.
// The frame lends one backing and publishes the updated scalar length.
func managedSparseDrop(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (int, string, bool) {
	last := len(fn.Body) - 1
	if last < 3 || !managedBackingScalarFrame(sig) || sig.ReturnType != "bool" {
		return 0, "", false
	}
	index, single := managedBackingBorrowingInout(sig)
	if !single || index >= len(fn.Params) || fn.Params[index].Ownership != "inout" {
		return 0, "", false
	}
	carrier := sig.ParamTypes[index]
	field, found := ManagedBackingField(carrier, types)
	if !found {
		return 0, "", false
	}
	root := fn.Params[index].Name
	owner := joinResourcePath(root, field.Name)
	edit, edited := fn.Body[last-2].(*frontend.ExprStmt)
	subtract, assigned := fn.Body[last-1].(*frontend.AssignStmt)
	ret, returned := fn.Body[last].(*frontend.ReturnStmt)
	if !edited || !assigned || !returned || !returnBoolean(ret, true) ||
		subtract.Op != frontend.TokenMinus ||
		!managedBackingIdentityStep(edit, owner, field.TypeName, funcs, types, module, imports) {
		return 0, "", false
	}
	path, _ := aggregateCollectionBirthPathV1(subtract.Target)
	member, direct := strings.CutPrefix(path, root+".")
	one, literal := subtract.CompoundValue.(*frontend.NumberExpr)
	if !direct || types[carrier].FieldMap[member].TypeName != "i32" ||
		!literal || !one.IsUnsuffixedMagnitude(1) {
		return 0, "", false
	}
	if !managedSparseLookupPrefix(fn.Body[:last-2], funcs, module, imports) {
		return 0, "", false
	}
	return index, owner, true
}

func managedSparseLookupPrefix(
	body []frontend.Stmt, funcs map[string]FuncSig, module string, imports map[string]string,
) bool {
	for _, stmt := range body {
		if guard, ok := stmt.(*frontend.IfStmt); ok && managedBackingFalseExit(guard) &&
			OwnedSliceBranchPlainReadV2(guard.Cond) {
			continue
		}
		if !managedSparseLookupBinding(stmt, funcs, module, imports) {
			return false
		}
	}
	return true
}
