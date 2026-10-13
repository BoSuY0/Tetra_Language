package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// directScalarThrowConsumeTryV3 identifies one checked source shape for a
// throwing consume call. It only makes the frame eligible for PLIR dataflow.
// PLIR must still prove the call consumes the root on both try outcomes.
func directScalarThrowConsumeTryV3(
	fn *frontend.FuncDecl, caller FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) *frontend.TryExpr {
	if fn == nil || caller.Async || caller.ThrowsType == "" ||
		caller.ReturnType == "" || caller.ReturnType != "i32" {
		return nil
	}
	resultType := types[caller.ReturnType]
	if resultType == nil || resultType.Kind != TypeI32 || resultType.SlotCount != 1 ||
		caller.ReturnReleaseDescriptor != nil || caller.ThrowReleaseDescriptor != nil {
		return nil
	}
	throwType := types[caller.ThrowsType]
	if throwType == nil || throwType.Kind != TypeEnum {
		return nil
	}
	if leaves, ok := OwnedReleaseGuardedLeavesV2(caller.ThrowsType, types); !ok || len(leaves) != 0 {
		return nil
	}
	stmts := fn.Body
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return nil
		}
		stmts = unsafe.Body
	}
	if len(stmts) != 3 {
		return nil
	}
	root, rootOK := stmts[0].(*frontend.LetStmt)
	result, resultOK := stmts[1].(*frontend.LetStmt)
	ret, returnOK := stmts[2].(*frontend.ReturnStmt)
	if !rootOK || !resultOK || !returnOK || root.Mutable || root.Const ||
		result.Mutable || result.Const || root.Name == "" || result.Name == "" ||
		root.Name == result.Name {
		return nil
	}
	rootType, err := resolveTypeName(&root.Type, module, imports)
	if err != nil || !scalarThrowConsumeRootTypeV3(rootType, types) ||
		!scalarThrowConsumeRootBirthV3(root.Value, rootType, types) {
		return nil
	}
	declaredResult, err := resolveTypeName(&result.Type, module, imports)
	if err != nil || declaredResult != caller.ReturnType {
		return nil
	}
	returned, ok := ret.Value.(*frontend.IdentExpr)
	if !ok || returned.Name != result.Name {
		return nil
	}
	tried, ok := result.Value.(*frontend.TryExpr)
	if !ok || tried == nil {
		return nil
	}
	call, ok := tried.X.(*frontend.CallExpr)
	if !ok || call == nil || call.Name == "" || call.Name == root.Name ||
		call.Name == result.Name || len(call.Args) != 2 {
		return nil
	}
	for _, param := range fn.Params {
		if param.Name == root.Name || param.Name == result.Name ||
			param.Name == call.Name {
			return nil
		}
	}
	calleeName, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return nil
	}
	callee, found := funcs[calleeName]
	if !found || !callee.ReleaseContractLocal ||
		(callee.ReleaseLifecycleUnsupported != "" &&
			callee.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1) ||
		callee.Async || callee.ThrowsType != caller.ThrowsType ||
		callee.ReturnType != caller.ReturnType || callee.ReturnReleaseDescriptor != nil ||
		callee.ThrowReleaseDescriptor != nil || len(callee.ParamTypes) != 2 ||
		len(callee.ParamOwnership) != 2 ||
		callee.ParamTypes[0] != rootType || callee.ParamTypes[1] != "bool" ||
		callee.ParamOwnership[0] != "consume" ||
		callee.ParamOwnership[1] == "consume" || callee.ParamOwnership[1] == "inout" {
		return nil
	}
	// The checker calls this boundary before populateSemanticReleaseContracts.
	// Derive the same canonical root now; if the later signature already carries
	// a reference, require exact equality instead of trusting that reference.
	roots, _, err := deriveSemanticAggregateDescriptorsV1(types, true)
	if err != nil {
		return nil
	}
	rootRef := roots[rootType]
	if rootRef == nil || rootRef.Kind != releasecontract.DescriptorRefConcrete ||
		rootRef.DescriptorID == "" {
		return nil
	}
	if len(callee.ParamReleaseDescriptors) != 0 {
		if len(callee.ParamReleaseDescriptors) != 2 ||
			callee.ParamReleaseDescriptors[1] != nil {
			return nil
		}
		ref := callee.ParamReleaseDescriptors[0]
		if ref == nil || ref.Kind != rootRef.Kind ||
			ref.DescriptorID != rootRef.DescriptorID {
			return nil
		}
	}
	arg, ok := call.Args[0].(*frontend.IdentExpr)
	if !ok || arg.Name != root.Name {
		return nil
	}
	switch condition := call.Args[1].(type) {
	case *frontend.BoolLitExpr:
		if len(fn.Params) != 0 {
			return nil
		}
	case *frontend.IdentExpr:
		if len(fn.Params) != 1 || condition.Name != fn.Params[0].Name {
			return nil
		}
		name, err := resolveTypeName(&fn.Params[0].Type, module, imports)
		if err != nil || name != "bool" || fn.Params[0].Ownership == "consume" ||
			fn.Params[0].Ownership == "inout" {
			return nil
		}
	default:
		return nil
	}
	return tried
}

func scalarThrowConsumeRootTypeV3(name string, types map[string]*TypeInfo) bool {
	outer := types[name]
	if outer == nil || outer.Kind != TypeOptional {
		return false
	}
	inner := types[outer.ElemType]
	if inner == nil || inner.Kind != TypeEnum || len(inner.EnumCases) != 2 {
		return false
	}
	held, heldOK := inner.CaseMap["held"]
	empty, emptyOK := inner.CaseMap["empty"]
	if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal ||
		len(held.PayloadTypes) != 2 || held.PayloadTypes[0] != "island" ||
		held.PayloadTypes[1] != "[]u8" || len(empty.PayloadTypes) != 0 {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) != 2 {
		return false
	}
	for index, leaf := range leaves {
		if len(leaf.Guards) != 2 ||
			leaf.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
			leaf.Guards[1].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			leaf.Guards[1].ExpectedOrdinal != held.Ordinal {
			return false
		}
		if index == 0 && (leaf.TypeName != "island" || leaf.Path != "value.held.0") ||
			index == 1 && (leaf.TypeName != "[]u8" || leaf.Path != "value.held.1") {
			return false
		}
	}
	return true
}

func scalarThrowConsumeRootBirthV3(
	expr frontend.Expr, rootType string, types map[string]*TypeInfo,
) bool {
	outer := types[rootType]
	if outer == nil || outer.Kind != TypeOptional {
		return false
	}
	inner := types[outer.ElemType]
	if inner == nil || inner.Kind != TypeEnum {
		return false
	}
	if _, none := expr.(*frontend.NoneLitExpr); none {
		return true
	}
	if empty, ok := expr.(*frontend.FieldAccessExpr); ok {
		variant, found := inner.CaseMap[empty.Field]
		return found && empty.EnumType == outer.ElemType &&
			empty.Field == "empty" && empty.EnumOrdinal == variant.Ordinal &&
			len(variant.PayloadTypes) == 0
	}
	constructor, ok := expr.(*frontend.CallExpr)
	if !ok || constructor == nil || constructor.Name != outer.ElemType+".held" ||
		len(constructor.Args) != 2 {
		return false
	}
	variant, found := enumCaseForConstructorV1(constructor, inner)
	if !found || variant.Name != "held" {
		return false
	}
	for index, builtin := range []string{"core.island_new", "core.make_u8"} {
		producer, ok := constructor.Args[index].(*frontend.CallExpr)
		if !ok || producer == nil || producer.Name != builtin || len(producer.Args) != 1 {
			return false
		}
		size, ok := producer.Args[0].(*frontend.NumberExpr)
		if !ok {
			return false
		}
		value, valid := size.Int32Value()
		if !valid || value <= 0 {
			return false
		}
	}
	return true
}
