package semantics

import "tetra_language/compiler/internal/frontend"

// Compute the replacement while the record is still live. Once the record
// leaves the slot, allow only one local field assignment and put it back.
func managedBackingValueEdit(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (int, bool) {
	if len(fn.Body) != 5 || !managedBackingScalarFrame(sig) || sig.ReturnType != "bool" {
		return 0, false
	}
	index, single := managedBackingBorrowingInout(sig)
	if !single || index >= len(fn.Params) || fn.Params[index].Ownership != "inout" {
		return 0, false
	}
	name := sig.ParamTypes[index]
	if _, managed := CollectionRecordWidth(name, types); !managed {
		return 0, false
	}
	formed, creation := fn.Body[0].(*frontend.LetStmt)
	record, taken := fn.Body[1].(*frontend.LetStmt)
	replace, replaces := fn.Body[2].(*frontend.AssignStmt)
	store, stored := fn.Body[3].(*frontend.AssignStmt)
	ret, returned := fn.Body[4].(*frontend.ReturnStmt)
	if !creation || !taken || !replaces || !stored || !returned || formed.Mutable ||
		!record.Mutable || replace.CompoundValue != nil || store.CompoundValue != nil ||
		!collectionFieldIdentV1(replace.Value, formed.Name) ||
		!collectionFieldIdentV1(store.Value, record.Name) || !returnBoolean(ret, true) {
		return 0, false
	}
	field, selected := replace.Target.(*frontend.FieldAccessExpr)
	read, loads := record.Value.(*frontend.IndexExpr)
	write, writes := store.Target.(*frontend.IndexExpr)
	call, called := formed.Value.(*frontend.CallExpr)
	if !selected || !loads || !writes || !called || !collectionFieldIdentV1(field.Base, record.Name) {
		return 0, false
	}
	slot, named := read.Index.(*frontend.IdentExpr)
	backing := fn.Params[index].Name
	if !named || !managedEditIndex(write, backing, slot.Name) ||
		!managedRingPathIs(read.Base, backing) {
		return 0, false
	}
	item := types[types[name].ElemType]
	if item == nil || item.Kind != TypeStruct {
		return 0, false
	}
	fieldType := item.FieldMap[field.Field].TypeName
	if fieldType == "" {
		return 0, false
	}
	return index, managedBackingValueFactory(
		call, backing, slot.Name, field.Field, fieldType, funcs, module, imports,
	)
}

func managedEditIndex(expr frontend.Expr, backing, index string) bool {
	access, indexed := expr.(*frontend.IndexExpr)
	return indexed && managedRingPathIs(access.Base, backing) &&
		collectionFieldIdentV1(access.Index, index)
}

func managedBackingValueFactory(
	call *frontend.CallExpr, backing, index, field, fieldType string,
	funcs map[string]FuncSig, module string, imports map[string]string,
) bool {
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, known := funcs[name]
	if err != nil || !known || !managedBackingLocalFrame(sig) || sig.ReturnType != fieldType ||
		len(call.Args) != len(sig.ParamTypes) || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	for _, effect := range sig.Effects {
		if effect != "alloc" && effect != "mem" {
			return false
		}
	}
	readsValue := false
	for i, typ := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, i)
		if arg, selected := call.Args[i].(*frontend.FieldAccessExpr); selected &&
			arg.Field == field && managedEditIndex(arg.Base, backing, index) {
			if readsValue || ownership != "borrow" || typ != fieldType {
				return false
			}
			readsValue = true
			continue
		}
		if id, named := call.Args[i].(*frontend.IdentExpr); !named || id.Name == backing ||
			!(ownership == "borrow" || ownership == "" && managedBackingScalar(typ)) {
			return false
		}
	}
	return readsValue
}

func managedBackingForwardValueEdit(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (int, string, bool) {
	last := len(fn.Body) - 1
	if last < 1 || !managedBackingScalarFrame(sig) || sig.ReturnType != "bool" {
		return 0, "", false
	}
	index, single := managedBackingBorrowingInout(sig)
	if !single || index >= len(fn.Params) || fn.Params[index].Ownership != "inout" {
		return 0, "", false
	}
	field, found := ManagedBackingField(sig.ParamTypes[index], types)
	ret, returned := fn.Body[last].(*frontend.ReturnStmt)
	if !found || !returned || !managedSparseLookupPrefix(fn.Body[:last], funcs, module, imports) {
		return 0, "", false
	}
	call, direct := ret.Value.(*frontend.CallExpr)
	if !direct || !OwnedSliceBranchArmArgsPlainV2(call) {
		return 0, "", false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	target := funcs[name]
	inout, single := managedBackingBorrowingInout(target)
	owner := joinResourcePath(fn.Params[index].Name, field.Name)
	proved := err == nil && single && len(call.Args) == len(target.ParamTypes) &&
		target.ParamTypes[inout] == field.TypeName && managedBackingScalarFrame(target) &&
		InoutOwnedReleaseWritebackV1(target, inout) && bareManagedBackingIdentity(target, inout) &&
		managedRingPathIs(call.Args[inout], owner)
	return index, owner, proved
}
