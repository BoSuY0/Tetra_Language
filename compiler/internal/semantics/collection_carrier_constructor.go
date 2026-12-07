package semantics

import "tetra_language/compiler/internal/frontend"

// ManagedBackingConstructorField identifies a local constructor contract with
// one fresh backing. The layout alone cannot grant a return claim.
func ManagedBackingConstructorField(sig FuncSig, types map[string]*TypeInfo) (FieldInfo, bool) {
	if !managedBackingConstructorSignature(sig) || sig.ReleaseLifecycleUnsupported != "" ||
		sig.ReturnReleaseDescriptor == nil {
		return FieldInfo{}, false
	}
	field, contract, found, err := ManagedBackingCarrierDescriptor(sig.ReturnType, types)
	return field, found && err == nil && contract.Root != nil &&
		sig.ReturnReleaseDescriptor.DescriptorID == contract.Root.DescriptorID &&
		sig.ReturnReleaseDescriptor.Kind == contract.Root.Kind &&
		sig.ReturnReleaseDescriptor.TypeParamIndex == nil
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
) (FieldInfo, string) {
	if !explicit || fn.Closure || len(fn.Body) < 2 || !managedBackingConstructorSignature(sig) {
		return FieldInfo{}, ""
	}
	field, found := ManagedBackingField(sig.ReturnType, types)
	if !found {
		return FieldInfo{}, ""
	}
	last := len(fn.Body) - 1
	birth, bound := fn.Body[last-1].(*frontend.LetStmt)
	exit, returned := fn.Body[last].(*frontend.ReturnStmt)
	if !bound || !returned || locals[birth.Name].TypeName != sig.ReturnType ||
		!collectionFieldIdentV1(exit.Value, birth.Name) {
		return FieldInfo{}, ""
	}
	scalarRead := func(expr frontend.Expr) bool {
		return managedBackingScalarInitializer(expr, funcs, module, imports)
	}
	for _, stmt := range fn.Body[:last-1] {
		if !managedBackingConstructorScalarStmt(stmt, locals, scalarRead) {
			return FieldInfo{}, ""
		}
	}
	switch value := birth.Value.(type) {
	case *frontend.StructLitExpr:
		if len(value.Fields) != len(types[sig.ReturnType].Fields) {
			return FieldInfo{}, ""
		}
		allocated := false
		for _, init := range value.Fields {
			if init.Name == field.Name {
				call, direct := init.Value.(*frontend.CallExpr)
				if !direct || !collectionNewBuiltinV1(call.Name) ||
					!OwnedSliceBranchArmArgsPlainV2(call) {
					return FieldInfo{}, ""
				}
				allocated = true
			} else if !OwnedSliceBranchPlainReadV2(init.Value) {
				return FieldInfo{}, ""
			}
		}
		if !allocated {
			return FieldInfo{}, ""
		}
	case *frontend.CallExpr:
		callee, err := resolveCheckedCallName(value.Name, funcs, module, imports, value.At)
		target := funcs[callee]
		if _, checked := ManagedBackingConstructorField(target, types); err != nil || !checked ||
			target.ReturnType != sig.ReturnType || !OwnedSliceBranchArmArgsPlainV2(value) {
			return FieldInfo{}, ""
		}
	default:
		return FieldInfo{}, ""
	}
	return field, joinResourcePath(birth.Name, field.Name)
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
	field, found := ManagedBackingConstructorField(funcs[target], types)
	if !found {
		return
	}
	if state.aggregateCollectionBirthPathsV1 == nil {
		state.aggregateCollectionBirthPathsV1 = map[string]bool{}
	}
	state.aggregateCollectionBirthPathsV1[joinResourcePath(name, field.Name)] = true
}
