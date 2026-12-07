package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func managedBackingPutProof(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (int, string, bool) {
	// The signature seeder quarantines all consumed aggregates. Only this
	// closed body and a checked reserve call can lift that marker.
	if sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedAggregateTransferV1 {
		sig.ReleaseLifecycleUnsupported = ""
	}
	if fn == nil || fn.Closure || !managedBackingScalarFrame(sig) {
		return 0, "", false
	}
	index, element, carrier := managedBackingParameterModes(sig)
	if !carrier || element < 0 || index >= len(fn.Params) || element >= len(fn.Params) ||
		fn.Params[index].Ownership != "inout" || fn.Params[element].Ownership != "consume" {
		return 0, "", false
	}
	carrierType := sig.ParamTypes[index]
	field, found := managedBackingRecordField(carrierType, types)
	if !found {
		return 0, "", false
	}
	root := fn.Params[index].Name
	owner := joinResourcePath(root, field.Name)
	source := fn.Params[element].Name
	if managedBackingForwardPut(fn.Body, root, source, sig.ParamTypes[element], carrierType, field,
		funcs, types, module, imports) {
		return index, owner, true
	}
	if field.TypeName != "[]"+sig.ParamTypes[element] {
		return 0, "", false
	}
	if reserve, staged := managedBackingStagePut(
		fn.Body, root, field, source, types[carrierType],
		funcs, types, module, imports,
	); staged && managedBackingForwardTarget(reserve, carrierType, field, root, funcs, types,
		module, imports) {
		return index, owner, true
	}
	canPut := func(stmt frontend.Stmt, head *frontend.AssignStmt, length string) bool {
		return managedBackingPutStatement(
			stmt, head, owner, root, length, source, field.TypeName,
			types[carrierType], funcs, types, module, imports,
		)
	}
	canReorder := func(stmt frontend.Stmt) bool {
		if managedBackingIdentityStep(stmt, owner, field.TypeName, funcs, types, module, imports) {
			return true
		}
		_, _, paired := managedBackingDirectoryFields(carrierType, types)
		expr, direct := stmt.(*frontend.ExprStmt)
		if !paired || !direct {
			return false
		}
		call, direct := expr.Expr.(*frontend.CallExpr)
		return direct && managedDirectoryIdentityStep(
			call, carrierType, root, funcs, types, module, imports,
		)
	}
	call, direct := managedBackingPutCall(fn.Body, root, types[carrierType], canPut, canReorder)
	if !direct || !managedBackingForwardTarget(
		call, carrierType, field, root, funcs, types, module, imports,
	) {
		return 0, "", false
	}
	return index, owner, true
}

// A failed check leaves the incoming element to normal cleanup. The success
// path stores it, increments the length, and may reorder the same backing.
func managedBackingPutCall(
	body []frontend.Stmt, root string, carrier *TypeInfo,
	canPut func(frontend.Stmt, *frontend.AssignStmt, string) bool,
	canReorder func(frontend.Stmt) bool,
) (*frontend.CallExpr, bool) {
	if len(body) < 4 {
		return nil, false
	}
	end := len(body) - 1
	complete, returned := body[end].(*frontend.ReturnStmt)
	if !returned || !returnBoolean(complete, true) {
		return nil, false
	}
	if end > 3 && canReorder(body[end-1]) {
		end--
	}
	guardAt := end - 3
	var head *frontend.AssignStmt
	if update, assigned := body[guardAt].(*frontend.AssignStmt); assigned && guardAt > 0 {
		// The front insertion form updates the head immediately after reserve.
		head, guardAt = update, guardAt-1
	}
	for _, stmt := range body[:guardAt] {
		guard, guarded := stmt.(*frontend.IfStmt)
		if !guarded || !managedBackingFalseExit(guard) || !OwnedSliceBranchPlainReadV2(guard.Cond) {
			return nil, false
		}
	}
	storeAt := end - 2
	advance, advanced := body[storeAt+1].(*frontend.AssignStmt)
	call, guarded := managedBackingReserveGuard(body[guardAt])
	if !guarded || !advanced {
		return nil, false
	}
	delta, literal := advance.CompoundValue.(*frontend.NumberExpr)
	if advance.Op != frontend.TokenPlus || !literal || !delta.IsUnsuffixedMagnitude(1) {
		return nil, false
	}
	length, _ := aggregateCollectionBirthPathV1(advance.Target)
	member, field := strings.CutPrefix(length, root+".")
	if !field || carrier.FieldMap[member].TypeName != "i32" || !canPut(body[storeAt], head, length) {
		return nil, false
	}
	return call, true
}

func managedBackingReserveGuard(stmt frontend.Stmt) (*frontend.CallExpr, bool) {
	guard, guarded := stmt.(*frontend.IfStmt)
	if !guarded || !managedBackingFalseExit(guard) {
		return nil, false
	}
	condition, negated := guard.Cond.(*frontend.UnaryExpr)
	if !negated || condition.Op != frontend.TokenBang {
		return nil, false
	}
	call, called := condition.X.(*frontend.CallExpr)
	return call, called
}

func managedBackingPutStatement(
	stmt frontend.Stmt, head *frontend.AssignStmt, backing, root, length, source, backingType string,
	carrier *TypeInfo,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	switch put := stmt.(type) {
	case *frontend.AssignStmt:
		target, indexed := put.Target.(*frontend.IndexExpr)
		if !indexed || put.CompoundValue != nil || !collectionFieldIdentV1(put.Value, source) {
			return false
		}
		if !managedRingPathIs(target.Base, backing) {
			return false
		}
		if head == nil {
			return managedRingPathIs(target.Index, length) ||
				managedRingPosition(target.Index, backing, root, length, length, carrier)
		}
		first, _ := aggregateCollectionBirthPathV1(target.Index)
		return first != length && managedRingScalarField(first, root, carrier) &&
			managedRingHeadStep(head, backing, first, first, true)
	case *frontend.ExprStmt:
		if head != nil {
			return false
		}
		return managedBackingSliceStep(put, backing, backingType, source, funcs, types, module,
			imports)
	default:
		return false
	}
}

// Reordering can change slots, but cannot transfer another owner into or out of the frame.
func managedBackingIdentityStep(
	stmt frontend.Stmt, backing, backingType string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	expr, direct := stmt.(*frontend.ExprStmt)
	return direct && managedBackingSliceStep(expr, backing, backingType, "", funcs, types, module,
		imports)
}

func managedBackingSliceStep(
	stmt *frontend.ExprStmt, backing, backingType, source string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	call, direct := stmt.Expr.(*frontend.CallExpr)
	return direct && managedBackingSliceCall(
		call, backing, backingType, source, funcs, types, module, imports,
	)
}

func managedBackingSliceCall(
	call *frontend.CallExpr, backing, backingType, source string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	if !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig := funcs[name]
	if err != nil || !managedBackingScalarFrame(sig) || len(call.Args) != len(sig.ParamTypes) ||
		len(sig.Effects) != 1 || sig.Effects[0] != "mem" {
		return false
	}
	inout, element, single := managedBackingParameters(sig, types)
	if !single || sig.ParamTypes[inout] != backingType ||
		!managedRingPathIs(call.Args[inout], backing) {
		return false
	}
	if source == "" {
		if element >= 0 {
			return false
		}
	} else if element < 0 || !collectionFieldIdentV1(call.Args[element], source) {
		return false
	}
	return bareManagedBackingIdentity(sig, inout)
}

func managedBackingFalseExit(guard *frontend.IfStmt) bool {
	if len(guard.Then) != 1 || len(guard.Else) != 0 {
		return false
	}
	off, early := guard.Then[0].(*frontend.ReturnStmt)
	return early && returnBoolean(off, false)
}

func returnBoolean(stmt *frontend.ReturnStmt, want bool) bool {
	value, literal := stmt.Value.(*frontend.BoolLitExpr)
	return literal && value.Value == want
}
