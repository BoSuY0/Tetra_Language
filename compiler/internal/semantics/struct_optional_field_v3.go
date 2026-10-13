package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// The first guarded struct field proof keeps its local unchanged. The only
// payload access is a scalar length read under if-let. Returned, consumed,
// copied, overwritten and borrowed-source structs remain outside this proof.
type StructOptionalFieldSourceV3 struct {
	Local string
	Field string
	Leaf  OwnedGuardedReleaseLeafV2
}

func CheckedStructOptionalFieldSourceV3(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) (StructOptionalFieldSourceV3, bool) {
	if !fn.ExplicitMemoryRuntimeV2 {
		return StructOptionalFieldSourceV3{}, false
	}
	return structOptionalFieldSourceV3(fn.Decl, funcs[fn.Name], funcs, types, fn.Module, fn.Imports)
}

func structOptionalFieldSourceV3(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
) (StructOptionalFieldSourceV3, bool) {
	if fn == nil || sig.Async || sig.ThrowsType != "" || sig.ReturnType != "i32" ||
		len(fn.Params) != 0 || len(fn.Body) != 3 {
		return StructOptionalFieldSourceV3{}, false
	}
	local, localOK := fn.Body[0].(*frontend.LetStmt)
	branch, branchOK := fn.Body[1].(*frontend.IfLetStmt)
	ret, retOK := fn.Body[2].(*frontend.ReturnStmt)
	if !localOK || !branchOK || !retOK || local.Mutable || local.Const || local.Name == "" ||
		len(branch.Then) != 1 || len(branch.Else) != 0 || branch.Name == "" {
		return StructOptionalFieldSourceV3{}, false
	}
	name, err := resolveTypeName(&local.Type, module, imports)
	if err != nil {
		return StructOptionalFieldSourceV3{}, false
	}
	info := types[name]
	literal, literalOK := local.Value.(*frontend.StructLitExpr)
	if info == nil || info.Kind != TypeStruct || len(info.Fields) != 1 ||
		!literalOK || len(literal.Fields) != 1 {
		return StructOptionalFieldSourceV3{}, false
	}
	field := info.Fields[0]
	optional := types[field.TypeName]
	if literal.Fields[0].Name != field.Name || optional == nil || optional.Kind != TypeOptional ||
		!ownedAllocationSliceType(optional.ElemType) {
		return StructOptionalFieldSourceV3{}, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) != 1 || leaves[0].Path != field.Name+".value" ||
		leaves[0].TypeName != optional.ElemType || len(leaves[0].Guards) != 1 ||
		leaves[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
		leaves[0].Guards[0].Path != field.Name {
		return StructOptionalFieldSourceV3{}, false
	}
	if !structOptionalFieldBirthV3(
		literal.Fields[0].Value, optional.ElemType, funcs, module, imports,
	) {
		return StructOptionalFieldSourceV3{}, false
	}
	value, fieldOK := branch.Value.(*frontend.FieldAccessExpr)
	var root *frontend.IdentExpr
	rootOK := false
	if fieldOK {
		root, rootOK = value.Base.(*frontend.IdentExpr)
	}
	if !fieldOK || !rootOK || root.Name != local.Name || value.Field != field.Name {
		return StructOptionalFieldSourceV3{}, false
	}
	if branch.Pattern != nil {
		pattern, some := branch.Pattern.(*frontend.SomePatternExpr)
		if !some || pattern.Name != branch.Name {
			return StructOptionalFieldSourceV3{}, false
		}
	}
	thenRet, thenOK := branch.Then[0].(*frontend.ReturnStmt)
	if !thenOK || !structOptionalFieldScalarReadV3(thenRet.Value, branch.Name) {
		return StructOptionalFieldSourceV3{}, false
	}
	if _, constant := ret.Value.(*frontend.NumberExpr); !constant {
		return StructOptionalFieldSourceV3{}, false
	}
	return StructOptionalFieldSourceV3{Local: local.Name, Field: field.Name, Leaf: leaves[0]}, true
}

func structOptionalFieldScalarReadV3(expr frontend.Expr, binder string) bool {
	switch value := expr.(type) {
	case *frontend.NumberExpr:
		return true
	case *frontend.BinaryExpr:
		return structOptionalFieldScalarReadV3(value.Left, binder) &&
			structOptionalFieldScalarReadV3(value.Right, binder)
	case *frontend.FieldAccessExpr:
		root, named := value.Base.(*frontend.IdentExpr)
		return named && root.Name == binder && value.Field == "len"
	default:
		return false
	}
}

func structOptionalFieldBirthV3(
	expr frontend.Expr, elem string, funcs map[string]FuncSig,
	module string, imports map[string]string,
) bool {
	if _, none := expr.(*frontend.NoneLitExpr); none {
		return true
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil || len(call.Args) != 0 {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return false
	}
	sig, found := funcs[name]
	return found && sig.ReleaseContractLocal && !sig.Async && sig.ThrowsType == "" &&
		sig.ReturnType == elem && sig.ReturnOwnership != "borrow" && len(sig.ParamTypes) == 0 &&
		sig.ReleaseLifecycleUnsupported == "" && sig.ReturnReleaseDescriptor != nil &&
		sig.ReturnReleaseDescriptor.Kind == releasecontract.DescriptorRefConcrete
}

func ownedStructOptionalFieldCoercionV3(
	expected, actual string, expr frontend.Expr, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState,
) bool {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return false
	}
	optional := types[expected]
	return optional != nil && optional.Kind == TypeOptional && optional.ElemType == actual &&
		ownedAllocationSliceType(actual) &&
		structOptionalFieldBirthV3(expr, actual, funcs, module, imports)
}

func refuseOwnedOptionalStructReturnV3(
	fn *frontend.FuncDecl, sig FuncSig, types map[string]*TypeInfo, state *regionState,
) error {
	if fn == nil || state == nil || !state.explicitMemoryRuntimeV2 ||
		sig.ReturnOwnership == "borrow" || fn.ReturnOwnership == "borrow" {
		return nil
	}
	info := types[sig.ReturnType]
	if info == nil || info.Kind != TypeStruct {
		return nil
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(sig.ReturnType, types)
	if !supported {
		return nil // Existing unsupported-layout guards retain this case.
	}
	for _, leaf := range leaves {
		if !ownedAllocationSliceType(leaf.TypeName) {
			continue
		}
		for _, guard := range leaf.Guards {
			if guard.Kind == releasecontract.ReleaseGuardOptionalPresent {
				return ownershipDiagnosticf(fn.ReturnType.At,
					"release lifecycle unsupported: aggregate transfer "+
						"(owned optional struct return is not supported for '%s')", sig.ReturnType)
			}
		}
	}
	return nil
}
