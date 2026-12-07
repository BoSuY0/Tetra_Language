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
	index, element, carrier := managedBackingParameters(sig, types)
	if !carrier || element < 0 || index >= len(fn.Params) || element >= len(fn.Params) ||
		fn.Params[index].Ownership != "inout" || fn.Params[element].Ownership != "consume" {
		return 0, "", false
	}
	carrierType := sig.ParamTypes[index]
	field, found := ManagedBackingField(carrierType, types)
	if !found {
		return 0, "", false
	}
	root := fn.Params[index].Name
	owner := joinResourcePath(root, field.Name)
	canPut := func(stmt frontend.Stmt, head *frontend.AssignStmt, length string) bool {
		return managedBackingPutStatement(
			stmt, head, owner, root, length, fn.Params[element].Name, field.TypeName,
			types[carrierType], funcs, types, module, imports,
		)
	}
	call, direct := managedBackingPutCall(fn.Body, root, types[carrierType], canPut)
	if !direct || !managedBackingForwardTarget(
		call, carrierType, field, root, funcs, types, module, imports,
	) {
		return 0, "", false
	}
	return index, owner, true
}

// A failed check leaves the incoming element to normal cleanup. The success
// path stores it in the same backing and increments the length.
func managedBackingPutCall(
	body []frontend.Stmt, root string, carrier *TypeInfo,
	canPut func(frontend.Stmt, *frontend.AssignStmt, string) bool,
) (*frontend.CallExpr, bool) {
	if len(body) < 4 {
		return nil, false
	}
	guardAt := len(body) - 4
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
	guard, guarded := body[guardAt].(*frontend.IfStmt)
	storeAt := len(body) - 3
	advance, advanced := body[storeAt+1].(*frontend.AssignStmt)
	complete, returned := body[storeAt+2].(*frontend.ReturnStmt)
	if !guarded || !advanced || !returned || !managedBackingFalseExit(guard) ||
		!returnBoolean(complete, true) {
		return nil, false
	}
	condition, negated := guard.Cond.(*frontend.UnaryExpr)
	if !negated || condition.Op != frontend.TokenBang {
		return nil, false
	}
	call, called := condition.X.(*frontend.CallExpr)
	delta, literal := advance.CompoundValue.(*frontend.NumberExpr)
	if !called || advance.Op != frontend.TokenPlus || !literal || !delta.IsUnsuffixedMagnitude(1) {
		return nil, false
	}
	length, _ := aggregateCollectionBirthPathV1(advance.Target)
	member, field := strings.CutPrefix(length, root+".")
	if !field || carrier.FieldMap[member].TypeName != "i32" || !canPut(body[storeAt], head, length) {
		return nil, false
	}
	return call, true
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
		call, direct := put.Expr.(*frontend.CallExpr)
		if head != nil || !direct || !OwnedSliceBranchArmArgsPlainV2(call) {
			return false
		}
		name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
		sig := funcs[name]
		if err != nil || !managedBackingScalarFrame(sig) || len(call.Args) != len(sig.ParamTypes) ||
			len(sig.Effects) != 1 || sig.Effects[0] != "mem" {
			return false
		}
		inout, element, single := managedBackingParameters(sig, types)
		if !single || element < 0 || sig.ParamTypes[inout] != backingType ||
			!collectionFieldIdentV1(call.Args[element], source) {
			return false
		}
		// The helper may consume the element, but must return the same slice.
		leaves := sig.InoutSliceOwnerSummary[inout]
		if len(leaves) != 1 || len(leaves[""]) != 1 ||
			leaves[""][0] != (ResourceProvenance{ParamIndex: inout}) {
			return false
		}
		path, _ := aggregateCollectionBirthPathV1(call.Args[inout])
		return path == backing
	default:
		return false
	}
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
