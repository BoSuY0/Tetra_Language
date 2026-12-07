package semantics

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func managedBackingRecordField(name string, types map[string]*TypeInfo) (FieldInfo, bool) {
	for _, field := range ManagedBackingFields(name, types) {
		if field.TypeName != "[]i32" {
			return field, true
		}
	}
	return FieldInfo{}, false
}

func managedBackingDirectoryFields(
	name string, types map[string]*TypeInfo,
) (FieldInfo, FieldInfo, bool) {
	fields := ManagedBackingFields(name, types)
	if len(fields) != 2 {
		return FieldInfo{}, FieldInfo{}, false
	}
	if fields[0].TypeName == "[]i32" {
		return fields[1], fields[0], true
	}
	return fields[0], fields[1], true
}

// The directory can change its words while records move. Both backings keep
// their original headers and claims. Only plain indexes and scoped record
// operations can appear in the edit frame.
func managedDirectoryEditFrame(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig, types map[string]*TypeInfo,
	locals map[string]LocalInfo, module string, imports map[string]string,
) (int, string, string, bool) {
	if sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedAggregateTransferV1 ||
		sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedControlFlowV1 {
		sig.ReleaseLifecycleUnsupported = ""
	}
	if !managedBackingScalarFrame(sig) {
		return 0, "", "", false
	}
	index, single := managedBackingBorrowingInout(sig)
	if !single || index >= len(fn.Params) ||
		fn.Params[index].Ownership != "inout" {
		return 0, "", "", false
	}
	record, directory, known := managedBackingDirectoryFields(sig.ParamTypes[index], types)
	if !known {
		return 0, "", "", false
	}
	root := fn.Params[index].Name
	backing := joinResourcePath(root, record.Name)
	words := joinResourcePath(root, directory.Name)
	if slices.Equal(sig.Effects, []string{"mem"}) {
		check := sparseEditCheck{
			backing: backing, directory: words, locals: locals,
			metadata: func(path string) bool {
				field, local := strings.CutPrefix(path, root+".")
				typ := types[sig.ParamTypes[index]].FieldMap[field].TypeName
				return local && managedBackingScalar(typ)
			},
			scoped: func(call *frontend.CallExpr) bool {
				return managedDirectoryScopedCall(call, words, funcs, module, imports)
			},
		}
		return index, backing, words, check.body(fn.Body, false)
	}
	if len(sig.Effects) != 2 || !slices.Contains(sig.Effects, "alloc") ||
		!slices.Contains(sig.Effects, "mem") {
		return 0, "", "", false
	}
	fresh := func(expr frontend.Expr, path string) bool {
		if path == words {
			return managedBackingProducer(expr, words, directory.TypeName, true,
				funcs, types, module, imports)
		}
		return path == backing && managedInoutProducer(expr, backing, record.TypeName,
			funcs, types, module, imports)
	}
	if managedDirectoryGrowth(fn.Body, fresh) {
		return index, backing, words, true
	}
	scalarRead := func(expr frontend.Expr) bool {
		return managedBackingScalarInitializer(expr, funcs, module, imports)
	}
	forward := func(call *frontend.CallExpr) bool {
		return managedBackingForwardTarget(
			call, sig.ParamTypes[index], record, root, funcs, types, module, imports,
		)
	}
	return index, backing, words, managedBackingForwardFrame(fn.Body, locals, scalarRead, forward)
}

// A helper can edit the plain directory words and borrow entries for order
// comparisons. It keeps the directory header and cannot keep either borrow.
func managedDirectoryScopedCall(
	call *frontend.CallExpr, directory string, funcs map[string]FuncSig,
	module string, imports map[string]string,
) bool {
	if managedSparseScalarLookup(call, funcs, module, imports) {
		return true
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, known := funcs[name]
	if err != nil || !known || !managedBackingScalarFrame(sig) ||
		!slices.Equal(sig.Effects, []string{"mem"}) ||
		len(call.Args) != len(sig.ParamTypes) || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	index, single := managedBackingBorrowingInout(sig)
	if !single || sig.ParamTypes[index] != "[]i32" ||
		!managedRingPathIs(call.Args[index], directory) || !bareManagedBackingIdentity(sig, index) {
		return false
	}
	for i, arg := range call.Args {
		if semanticStringAt(sig.ParamOwnership, i) == "borrow" {
			path, named := aggregateCollectionBirthPathV1(arg)
			if !named || path == directory || strings.HasPrefix(path, directory+".") {
				return false
			}
		}
	}
	return true
}

func managedDirectoryIdentityStep(
	call *frontend.CallExpr, carrierType, root string, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, known := funcs[name]
	if err != nil || !known || !slices.Equal(sig.Effects, []string{"mem"}) ||
		sig.ManagedBackingDirectory == "" || !OwnedSliceBranchArmArgsPlainV2(call) ||
		len(call.Args) != len(sig.ParamTypes) {
		return false
	}
	index, moved, single := managedBackingParameterModes(sig)
	if !single || moved >= 0 || sig.ParamTypes[index] != carrierType ||
		!managedRingPathIs(call.Args[index], root) {
		return false
	}
	field, valid := ManagedBackingInoutField(sig, index, types)
	return valid && managedBackingIdentityPath(sig, index) == field.Name
}

// Grow a carrier by replacing one or both headers with checked fresh backings.
// No statement can keep a view across either replacement.
func managedDirectoryGrowth(body []frontend.Stmt, fresh func(frontend.Expr, string) bool) bool {
	if len(body) < 2 || len(body) > 3 {
		return false
	}
	last := len(body) - 1
	ret, returned := body[last].(*frontend.ReturnStmt)
	if !returned || !OwnedSliceBranchPlainReadV2(ret.Value) {
		return false
	}
	seen := ""
	for _, stmt := range body[:last] {
		assign, assigned := stmt.(*frontend.AssignStmt)
		if !assigned || assign.CompoundValue != nil {
			return false
		}
		path, direct := aggregateCollectionBirthPathV1(assign.Target)
		if !direct || path == seen || !fresh(assign.Value, path) {
			return false
		}
		seen = path
	}
	return true
}
