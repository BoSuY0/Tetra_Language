package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasederive"
)

// ManagedBackingField recognizes a direct flat collection field and scalar
// metadata. The layout alone does not grant authority for the field.
func ManagedBackingField(name string, types map[string]*TypeInfo) (FieldInfo, bool) {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || info.RuntimeOwned || info.DropMethod != "" ||
		info.Repr != frontend.StructReprDefault || len(info.Fields) < 2 {
		return FieldInfo{}, false
	}
	var backing FieldInfo
	for _, field := range info.Fields {
		if _, managed := CollectionRecordWidth(field.TypeName, types); managed {
			if backing.Name != "" || field.Name == "" || field.SlotCount != 2 ||
				!field.UserAssignable || field.FunctionTypeValue {
				return FieldInfo{}, false
			}
			backing = field
		} else if !managedBackingScalar(field.TypeName) || field.FunctionTypeValue {
			return FieldInfo{}, false
		}
	}
	return backing, backing.Name != ""
}

// ManagedBackingInoutField identifies the single authority written back by a
// checked carrier call. The caller still needs an exact owner for that field.
func ManagedBackingInoutField(
	sig FuncSig, index int, types map[string]*TypeInfo,
) (FieldInfo, bool) {
	parameter, _, single := managedBackingParameters(sig, types)
	if !managedBackingScalarFrame(sig) || !single || parameter != index ||
		!InoutOwnedReleaseWritebackV1(sig, index) {
		return FieldInfo{}, false
	}
	name := semanticStringAt(sig.ParamTypes, index)
	field, found := ManagedBackingField(name, types)
	if !found {
		return FieldInfo{}, false
	}
	leaves := sig.InoutSliceOwnerSummary[index]
	if len(leaves) != 1 {
		return FieldInfo{}, false
	}
	for _, source := range leaves[field.Name] {
		switch source {
		case ResourceProvenance{ParamIndex: SummaryParamNone},
			ResourceProvenance{ParamIndex: index, ParamPath: field.Name}:
		default:
			return FieldInfo{}, false
		}
	}
	return field, len(leaves[field.Name]) != 0
}

// The whole carrier frame forwards one backing to the checked slice writeback.
// It cannot inspect a borrowed alias or publish the field while its claim is lent.
func forwardManagedBackingInout(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState,
	locals map[string]LocalInfo,
) (int, bool) {
	if !state.explicitMemoryRuntimeV2 || fn.Closure {
		return 0, false
	}
	if index, owner, ok := managedBackingPutProof(fn, sig, funcs, types, module, imports); ok {
		state.managedBackingInoutPath = owner
		return index, true
	}
	if !managedBackingScalarFrame(sig) {
		return 0, false
	}
	index, element, carrier := managedBackingParameters(sig, types)
	if !carrier || element >= 0 || index >= len(fn.Params) ||
		fn.Params[index].Ownership != "inout" {
		return 0, false
	}
	carrierType := sig.ParamTypes[index]
	field, found := ManagedBackingField(carrierType, types)
	if !found {
		return 0, false
	}
	scalarRead := func(expr frontend.Expr) bool {
		return managedBackingScalarInitializer(expr, funcs, module, imports)
	}
	root := fn.Params[index].Name
	call, direct := managedBackingForwardCall(fn.Body, locals, scalarRead)
	if !direct || !managedBackingForwardTarget(
		call, carrierType, field, root, funcs, types, module, imports,
	) {
		return 0, false
	}
	state.managedBackingInoutPath = joinResourcePath(root, field.Name)
	return index, true
}

func managedBackingForwardTarget(
	call *frontend.CallExpr, carrierType string, field FieldInfo, root string,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	if !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	callee, known := funcs[name]
	if err != nil || !known || !managedBackingScalarFrame(callee) ||
		len(call.Args) != len(callee.ParamTypes) {
		return false
	}
	target, moved, single := managedBackingParameters(callee, types)
	if !single || moved >= 0 || !InoutOwnedReleaseWritebackV1(callee, target) {
		return false
	}
	expected := joinResourcePath(root, field.Name)
	if callee.ParamTypes[target] == carrierType {
		if _, same := ManagedBackingInoutField(callee, target, types); !same {
			return false
		}
		expected = root
	} else if callee.ParamTypes[target] != field.TypeName {
		return false
	}
	path, simple := aggregateCollectionBirthPathV1(call.Args[target])
	return simple && path == expected
}

// Early returns leave the entry claim alone. The remaining path performs
// exactly one writeback and may read its scalar result without another call.
func managedBackingForwardCall(
	body []frontend.Stmt, locals map[string]LocalInfo,
	scalarRead func(frontend.Expr) bool,
) (*frontend.CallExpr, bool) {
	last := len(body) - 1
	if last < 0 {
		return nil, false
	}
	ret, returned := body[last].(*frontend.ReturnStmt)
	if !returned {
		return nil, false
	}
	call, direct := ret.Value.(*frontend.CallExpr)
	if !direct {
		if last == 0 || !OwnedSliceBranchPlainReadV2(ret.Value) {
			return nil, false
		}
		last--
		switch val := body[last].(type) {
		case *frontend.LetStmt:
			if managedBackingScalar(locals[val.Name].TypeName) {
				call, direct = val.Value.(*frontend.CallExpr)
			}
		case *frontend.ExprStmt:
			call, direct = val.Expr.(*frontend.CallExpr)
		}
	}
	if !direct {
		return nil, false
	}
	for _, stmt := range body[:last] {
		switch val := stmt.(type) {
		case *frontend.LetStmt:
			if !managedBackingScalar(locals[val.Name].TypeName) || !scalarRead(val.Value) {
				return nil, false
			}
		case *frontend.IfStmt:
			if len(val.Then) != 1 || len(val.Else) != 0 ||
				!OwnedSliceBranchPlainReadV2(val.Cond) {
				return nil, false
			}
			early, returned := val.Then[0].(*frontend.ReturnStmt)
			if !returned || !OwnedSliceBranchPlainReadV2(early.Value) {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return call, true
}

// A pure scalar helper cannot keep an alias of the backing across writeback.
func managedBackingScalarInitializer(
	expr frontend.Expr, funcs map[string]FuncSig, module string, imports map[string]string,
) bool {
	if OwnedSliceBranchPlainReadV2(expr) {
		return true
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return false
	}
	sig := funcs[name]
	return managedBackingScalarFrame(sig) && managedBackingConstructorSignature(sig) &&
		len(sig.Effects) == 0
}

func managedBackingScalarFrame(sig FuncSig) bool {
	return sig.ReleaseContractLocal && sig.Extern == "" && sig.ExportSymbol == "" &&
		!sig.Async && !sig.Generic && sig.ThrowsType == "" && sig.ReturnOwnership != "borrow" &&
		!sig.TouchesMutableGlobals && sig.ReleaseLifecycleUnsupported == "" &&
		managedBackingScalar(sig.ReturnType)
}

func managedBackingScalar(name string) bool {
	return name == "bool" || sourceScalarTypeV1(name)
}

func managedBackingParameters(sig FuncSig, types map[string]*TypeInfo) (int, int, bool) {
	target, element := -1, -1
	for index, typ := range sig.ParamTypes {
		switch semanticStringAt(sig.ParamOwnership, index) {
		case "inout":
			if target >= 0 {
				return 0, 0, false
			}
			target = index
		case "consume":
			if element >= 0 {
				return 0, 0, false
			}
			element = index
		default:
			if !managedBackingScalar(typ) {
				return 0, 0, false
			}
		}
	}
	if target < 0 {
		return 0, 0, false
	}
	if element >= 0 {
		backing := sig.ParamTypes[target]
		if field, found := ManagedBackingField(backing, types); found {
			backing = field.TypeName
		}
		if _, managed := CollectionRecordWidth(backing, types); !managed ||
			backing != "[]"+sig.ParamTypes[element] {
			return 0, 0, false
		}
	}
	return target, element, true
}

// deriveBackingCarrierRelease gives an admitted carrier one ordinary
// aggregate token lane. The backing allocation retains its own descriptor.
func deriveBackingCarrierRelease(name string, field FieldInfo) (releasederive.ResultV1, error) {
	return releasederive.DeriveReleaseDescriptorV1(releasederive.OwnershipTree{
		Kind:             releasederive.NodeStruct,
		ShapeKey:         semanticOwnedAggregateReleaseShapeV1(name),
		EarlyReleaseSafe: true,
		Children: []releasederive.OwnershipChild{{
			Path: field.Name, Tree: semanticOwnedAllocationReleaseTreeV1(field.TypeName),
		}},
	})
}

// ManagedBackingCarrierDescriptor derives the expected field and descriptor
// for use at the call boundary. A caller must also prove that its claim is live.
func ManagedBackingCarrierDescriptor(
	name string, types map[string]*TypeInfo,
) (FieldInfo, releasederive.ResultV1, bool, error) {
	field, found := ManagedBackingField(name, types)
	if !found {
		return FieldInfo{}, releasederive.ResultV1{}, false, nil
	}
	result, err := deriveBackingCarrierRelease(name, field)
	return field, result, true, err
}

func managedBackingArgumentPath(
	arg frontend.Expr, typeName string, field FieldInfo, carrier bool,
	locals map[string]LocalInfo, types map[string]*TypeInfo, state *regionState,
) (root, owner string, proved bool) {
	path, named := aggregateCollectionBirthPathV1(arg)
	root, selected, projected := strings.Cut(path, ".")
	local, found := locals[root]
	if !named || !found || local.ActorField {
		return "", "", false
	}
	if carrier {
		if projected || local.TypeName != typeName {
			return "", "", false
		}
		owner := joinResourcePath(root, field.Name)
		return root, owner, state.managedBackingInoutPath == owner ||
			state.aggregateCollectionBirthPathsV1[owner]
	}
	if projected {
		if member, layout := ManagedBackingField(local.TypeName, types); layout &&
			selected == member.Name && typeName == member.TypeName {
			return root, path, state.managedBackingInoutPath == path ||
				state.aggregateCollectionBirthPathsV1[path]
		}
		return "", "", false
	}
	return root, root, state.ownedAllocationSlices[root]
}
