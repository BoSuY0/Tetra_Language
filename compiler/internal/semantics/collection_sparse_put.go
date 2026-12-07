package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// An insertion can put the incoming record in the final slot before editing
// the sparse table. The editor lends the same backing and returns a count.
func managedBackingStagePut(
	body []frontend.Stmt, root string, field FieldInfo, element string, carrier *TypeInfo,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) (*frontend.CallExpr, bool) {
	if len(body) != 7 {
		return nil, false
	}
	reserve, checked := managedBackingReserveGuard(body[2])
	store, indexed := body[3].(*frontend.AssignStmt)
	edit, edited := body[4].(*frontend.LetStmt)
	advance, advanced := body[5].(*frontend.AssignStmt)
	ret, returned := body[6].(*frontend.ReturnStmt)
	if !checked || !indexed || !edited || !advanced || !returned ||
		edit.Mutable || advance.Op != frontend.TokenPlus ||
		!collectionFieldIdentV1(advance.CompoundValue, edit.Name) || !returnBoolean(ret, true) {
		return nil, false
	}
	for _, stmt := range body[:2] {
		if !managedSparseLookupBinding(stmt, funcs, module, imports) {
			return nil, false
		}
	}
	path, _ := aggregateCollectionBirthPathV1(advance.Target)
	count, direct := strings.CutPrefix(path, root+".")
	if !direct || carrier.FieldMap[count].TypeName != "i32" {
		return nil, false
	}
	backing := joinResourcePath(root, field.Name)
	stage, indexed := store.Target.(*frontend.IndexExpr)
	if !indexed || store.CompoundValue != nil || !managedRingPathIs(stage.Base, backing) ||
		!managedSparseStagingSlot(stage.Index, backing) ||
		!collectionFieldIdentV1(store.Value, element) {
		return nil, false
	}
	adjust, changes := edit.Value.(*frontend.CallExpr)
	if !changes ||
		!managedBackingSliceCall(adjust, backing, field.TypeName, "", funcs, types, module,
			imports) {
		return nil, false
	}
	return reserve, true
}

func managedSparseLookupBinding(
	stmt frontend.Stmt, funcs map[string]FuncSig, module string, imports map[string]string,
) bool {
	lookup, bound := stmt.(*frontend.LetStmt)
	if !bound || lookup.Mutable {
		return false
	}
	call, reads := lookup.Value.(*frontend.CallExpr)
	return reads && managedSparseScalarLookup(call, funcs, module, imports)
}

func managedSparseStagingSlot(expr frontend.Expr, backing string) bool {
	minus, binary := expr.(*frontend.BinaryExpr)
	if !binary || minus.Op != frontend.TokenMinus ||
		!managedRingPathIs(minus.Left, backing+".len") {
		return false
	}
	one, literal := minus.Right.(*frontend.NumberExpr)
	return literal && one.IsUnsuffixedMagnitude(1)
}

// Scalar lookup can read the owner and incoming record but cannot return a
// new reference, write back an argument, allocate or move either value.
func managedSparseScalarLookup(
	call *frontend.CallExpr, funcs map[string]FuncSig, module string, imports map[string]string,
) bool {
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || !managedBackingScalarFrame(sig) ||
		!OwnedSliceBranchArmArgsPlainV2(call) || len(call.Args) != len(sig.ParamTypes) ||
		len(sig.Effects) > 1 || len(sig.Effects) == 1 && sig.Effects[0] != "mem" {
		return false
	}
	for i, typ := range sig.ParamTypes {
		switch semanticStringAt(sig.ParamOwnership, i) {
		case "borrow":
		case "", "owned":
			if !managedBackingScalar(typ) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
