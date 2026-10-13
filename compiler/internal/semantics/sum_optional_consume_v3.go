package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// This closed source has no join after an owner move. Its present arm consumes
// the one slice leaf; its absent arm borrows the unchanged optional root.
type SingleOptionalPayloadConsumeV3 struct {
	Branch         *frontend.IfLetStmt
	Root           string
	RootType       string
	Binder         string
	LeafType       string
	RootDescriptor string
	LeafDescriptor string
}

func CheckedSingleOptionalPayloadConsumeV3(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) (SingleOptionalPayloadConsumeV3, bool) {
	refuse := func() (SingleOptionalPayloadConsumeV3, bool) {
		return SingleOptionalPayloadConsumeV3{}, false
	}
	sig, found := funcs[fn.Name]
	if !found || !fn.ExplicitMemoryRuntimeV2 || fn.Decl == nil || fn.Async || sig.Generic ||
		fn.ThrowsType != "" || fn.ReturnType != "i32" || sig.Async || sig.ThrowsType != "" ||
		sig.ReturnType != "i32" || sig.ReturnReleaseDescriptor != nil ||
		sig.ReleaseLifecycleUnsupported != "" || len(fn.Decl.Params) != 1 ||
		len(fn.Decl.Body) != 1 || len(sig.ParamTypes) != 1 || len(sig.ParamOwnership) != 1 ||
		len(sig.ParamReleaseDescriptors) != 1 || sig.ParamOwnership[0] != "consume" {
		return refuse()
	}
	param := fn.Decl.Params[0]
	rootRef := sig.ParamReleaseDescriptors[0]
	info := types[sig.ParamTypes[0]]
	if param.Ownership != "consume" || param.Name == "" || rootRef == nil ||
		rootRef.Kind != releasecontract.DescriptorRefConcrete || rootRef.DescriptorID == "" ||
		info == nil || info.Kind != TypeOptional || !ownedAllocationSliceType(info.ElemType) {
		return refuse()
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(sig.ParamTypes[0], types)
	if !supported || len(leaves) != 1 || leaves[0].Path != "value" ||
		leaves[0].TypeName != info.ElemType || len(leaves[0].Guards) != 1 ||
		leaves[0].Guards[0].Path != "" ||
		leaves[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent {
		return refuse()
	}
	branch, branchOK := fn.Decl.Body[0].(*frontend.IfLetStmt)
	if !branchOK || branch.Name == "" || len(branch.Then) != 1 || len(branch.Else) != 1 {
		return refuse()
	}
	root, named := branch.Value.(*frontend.IdentExpr)
	if !named || root.Name != param.Name {
		return refuse()
	}
	if branch.Pattern != nil {
		pattern, some := branch.Pattern.(*frontend.SomePatternExpr)
		if !some || pattern.Name != branch.Name {
			return refuse()
		}
	}
	fact := fn.SumPayloadIfLetMovesV3[branch]
	if fact == nil || fact.Scrutinee != param.Name || !fact.WholeRootClaim ||
		!fact.PartiallyConsumed || fact.ActiveLeafCount != 1 || len(fact.BinderLeaves) != 1 ||
		fact.BinderLeaves[branch.Name] != param.Name+".value" ||
		fn.Locals[branch.Name].TypeName != info.ElemType {
		return refuse()
	}
	callSig := func(stmt frontend.Stmt, argument, typeName, ownership string) (FuncSig, bool) {
		var unmatched FuncSig
		ret, returned := stmt.(*frontend.ReturnStmt)
		if !returned {
			return unmatched, false
		}
		call, direct := ret.Value.(*frontend.CallExpr)
		if !direct || call == nil || len(call.Args) != 1 {
			return unmatched, false
		}
		arg, named := call.Args[0].(*frontend.IdentExpr)
		if !named || arg.Name != argument {
			return unmatched, false
		}
		name, err := resolveCheckedCallName(call.Name, funcs, fn.Module, fn.Imports, call.At)
		if err != nil {
			return unmatched, false
		}
		target, exists := funcs[name]
		if !exists {
			return unmatched, false
		}
		target, err = buildDeclaredFuncSig(name, funcSigSpec(target), types)
		return target, err == nil && target.ReleaseContractLocal && !target.Async && !target.Generic &&
			target.ThrowsType == "" &&
			target.ReleaseLifecycleUnsupported == "" && target.ReturnType == "i32" &&
			target.ReturnReleaseDescriptor == nil && len(target.ParamTypes) == 1 &&
			len(target.ParamOwnership) == 1 && target.ParamTypes[0] == typeName &&
			target.ParamOwnership[0] == ownership && len(target.ParamReleaseDescriptors) == 1
	}
	consume, consumeOK := callSig(branch.Then[0], branch.Name, info.ElemType, "consume")
	borrow, borrowOK := callSig(branch.Else[0], param.Name, sig.ParamTypes[0], "borrow")
	if !consumeOK || !borrowOK || consume.ParamReleaseDescriptors[0] == nil ||
		consume.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete ||
		consume.ParamReleaseDescriptors[0].DescriptorID == "" ||
		borrow.ParamReleaseDescriptors[0] != nil {
		return refuse()
	}
	return SingleOptionalPayloadConsumeV3{
		Branch: branch, Root: param.Name, RootType: sig.ParamTypes[0], Binder: branch.Name,
		LeafType: info.ElemType, RootDescriptor: rootRef.DescriptorID,
		LeafDescriptor: consume.ParamReleaseDescriptors[0].DescriptorID,
	}, true
}
