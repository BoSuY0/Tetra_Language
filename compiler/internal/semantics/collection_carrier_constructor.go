package semantics

import "tetra_language/compiler/internal/frontend"

// ManagedBackingConstructorFields identifies a local constructor contract with
// fresh backings. The layout alone cannot grant a return claim.
func ManagedBackingConstructorFields(sig FuncSig, types map[string]*TypeInfo) []FieldInfo {
	if !managedBackingConstructorSignature(sig) || sig.ReleaseLifecycleUnsupported != "" ||
		sig.ReturnReleaseDescriptor == nil {
		return nil
	}
	fields, contract, err := ManagedBackingCarrierDescriptor(sig.ReturnType, types)
	if err != nil || contract.Root == nil ||
		sig.ReturnReleaseDescriptor.DescriptorID != contract.Root.DescriptorID ||
		sig.ReturnReleaseDescriptor.Kind != contract.Root.Kind ||
		sig.ReturnReleaseDescriptor.TypeParamIndex != nil {
		return nil
	}
	return fields
}

func managedBackingConstructorSignature(sig FuncSig) bool {
	if !sig.ReleaseContractLocal || sig.Extern != "" || sig.ExportSymbol != "" ||
		sig.Async || sig.Generic || sig.ThrowsType != "" || sig.ReturnOwnership == "borrow" {
		return false
	}
	for index, name := range sig.ParamTypes {
		ownership := semanticStringAt(sig.ParamOwnership, index)
		if !managedBackingScalar(name) || ownership == "inout" || ownership == "consume" {
			return false
		}
	}
	return true
}

// The constructor returns the exact local it just initialized. Before the
// allocation, scalar statements can check the capacity, but cannot hold an
// alias of the result or make another allocation.
func managedBackingConstructorCandidate(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, locals map[string]LocalInfo, module string,
	imports map[string]string, explicit bool,
) ([]FieldInfo, string) {
	if !explicit || fn.Closure || len(fn.Body) < 2 || !managedBackingConstructorSignature(sig) {
		return nil, ""
	}
	fields := ManagedBackingFields(sig.ReturnType, types)
	if len(fields) == 0 {
		return nil, ""
	}
	last := len(fn.Body) - 1
	birth, bound := fn.Body[last-1].(*frontend.LetStmt)
	exit, returned := fn.Body[last].(*frontend.ReturnStmt)
	if !bound || !returned || locals[birth.Name].TypeName != sig.ReturnType ||
		!collectionFieldIdentV1(exit.Value, birth.Name) {
		return nil, ""
	}
	scalarRead := func(expr frontend.Expr) bool {
		return managedBackingScalarInitializer(expr, funcs, module, imports)
	}
	for _, stmt := range fn.Body[:last-1] {
		if !managedBackingConstructorScalarStmt(stmt, locals, scalarRead) {
			return nil, ""
		}
	}
	switch value := birth.Value.(type) {
	case *frontend.StructLitExpr:
		if len(value.Fields) != len(types[sig.ReturnType].Fields) {
			return nil, ""
		}
		wanted := make(map[string]string, len(fields))
		for _, field := range fields {
			wanted[field.Name] = field.TypeName
		}
		for _, init := range value.Fields {
			if want, found := wanted[init.Name]; found {
				call, direct := init.Value.(*frontend.CallExpr)
				if !direct || !managedBackingConstructorAllocation(call.Name, want) ||
					!OwnedSliceBranchArmArgsPlainV2(call) {
					return nil, ""
				}
				delete(wanted, init.Name)
			} else if !OwnedSliceBranchPlainReadV2(init.Value) {
				return nil, ""
			}
		}
		if len(wanted) != 0 {
			return nil, ""
		}
	case *frontend.CallExpr:
		callee, err := resolveCheckedCallName(value.Name, funcs, module, imports, value.At)
		target := funcs[callee]
		if err != nil || target.ReturnType != sig.ReturnType ||
			len(ManagedBackingConstructorFields(target, types)) == 0 ||
			!OwnedSliceBranchArmArgsPlainV2(value) {
			return nil, ""
		}
	default:
		return nil, ""
	}
	return fields, birth.Name
}

func managedBackingConstructorAllocation(name, typeName string) bool {
	if collectionNewBuiltinV1(name) {
		return true
	}
	if alias, ok := ResolveBuiltinAlias(name); ok {
		name = alias
	}
	return typeName == "[]i32" && name == "core.make_i32"
}

func managedBackingConstructorScalarStmt(
	stmt frontend.Stmt, locals map[string]LocalInfo, scalarRead func(frontend.Expr) bool,
) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return managedBackingScalar(locals[value.Name].TypeName) && scalarRead(value.Value)
	case *frontend.AssignStmt:
		id, direct := value.Target.(*frontend.IdentExpr)
		return direct && managedBackingScalar(locals[id.Name].TypeName) &&
			!locals[id.Name].ActorField && value.CompoundValue == nil &&
			OwnedSliceBranchPlainReadV2(value.Value)
	case *frontend.IfStmt:
		if !OwnedSliceBranchPlainReadV2(value.Cond) {
			return false
		}
		for _, arm := range [][]frontend.Stmt{value.Then, value.Else} {
			for _, child := range arm {
				if !managedBackingConstructorScalarStmt(child, locals, scalarRead) {
					return false
				}
			}
		}
		return true
	default:
		return false
	}
}

func markManagedBackingResultLocal(
	name string, call *frontend.CallExpr, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) {
	if call == nil || !state.explicitMemoryRuntimeV2 {
		return
	}
	target, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return
	}
	fields := ManagedBackingConstructorFields(funcs[target], types)
	if len(fields) == 0 {
		return
	}
	if state.aggregateCollectionBirthPathsV1 == nil {
		state.aggregateCollectionBirthPathsV1 = map[string]bool{}
	}
	for _, field := range fields {
		state.aggregateCollectionBirthPathsV1[joinResourcePath(name, field.Name)] = true
	}
}
