package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func managedBackingAppendProof(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
) (int, string, bool) {
	// The signature seeder quarantines all consumed aggregates. Only this
	// closed body and a checked reserve call can lift that marker.
	if sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedAggregateTransferV1 {
		sig.ReleaseLifecycleUnsupported = ""
	}
	if fn.Closure || !managedBackingScalarFrame(sig) {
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
	call, direct := managedBackingAppendCall(
		fn.Body, root, owner, fn.Params[element].Name, types[carrierType],
	)
	if !direct || !managedBackingForwardTarget(
		call, carrierType, field, root, funcs, types, module, imports,
	) {
		return 0, "", false
	}
	return index, owner, true
}

// A failed reserve leaves the incoming element to normal cleanup. The
// success path moves it into the same backing and increments a scalar field.
func managedBackingAppendCall(
	body []frontend.Stmt, root, backing, source string, carrier *TypeInfo,
) (*frontend.CallExpr, bool) {
	if len(body) != 4 {
		return nil, false
	}
	guard, guarded := body[0].(*frontend.IfStmt)
	put, written := body[1].(*frontend.AssignStmt)
	advance, advanced := body[2].(*frontend.AssignStmt)
	complete, returned := body[3].(*frontend.ReturnStmt)
	if !guarded || !written || !advanced || !returned || len(guard.Then) != 1 ||
		len(guard.Else) != 0 || !returnBoolean(complete, true) ||
		put.CompoundValue != nil || !collectionFieldIdentV1(put.Value, source) {
		return nil, false
	}
	off, early := guard.Then[0].(*frontend.ReturnStmt)
	condition, negated := guard.Cond.(*frontend.UnaryExpr)
	if !early || !returnBoolean(off, false) || !negated || condition.Op != frontend.TokenBang {
		return nil, false
	}
	call, called := condition.X.(*frontend.CallExpr)
	target, indexed := put.Target.(*frontend.IndexExpr)
	delta, literal := advance.CompoundValue.(*frontend.NumberExpr)
	if !called || !indexed || advance.Op != frontend.TokenPlus ||
		!literal || !delta.IsUnsuffixedMagnitude(1) {
		return nil, false
	}
	base, _ := aggregateCollectionBirthPathV1(target.Base)
	index, _ := aggregateCollectionBirthPathV1(target.Index)
	next, _ := aggregateCollectionBirthPathV1(advance.Target)
	member, field := strings.CutPrefix(index, root+".")
	if base != backing || index != next || !field ||
		carrier.FieldMap[member].TypeName != "i32" {
		return nil, false
	}
	return call, true
}

func returnBoolean(stmt *frontend.ReturnStmt, want bool) bool {
	value, literal := stmt.Value.(*frontend.BoolLitExpr)
	return literal && value.Value == want
}
