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
	if !InoutOwnedReleaseWritebackV1(sig, index) {
		return FieldInfo{}, false
	}
	name := semanticStringAt(sig.ParamTypes, index)
	field, found := ManagedBackingField(name, types)
	if !found {
		return FieldInfo{}, false
	}
	if managedBackingScalarFrame(sig) {
		parameter, _, single := managedBackingParameterModes(sig)
		if !single {
			parameter, single = managedBackingBorrowingInout(sig)
		}
		if !single || parameter != index {
			return FieldInfo{}, false
		}
	} else {
		if parameter, _, optional := ManagedBackingTakeResult(sig, types); !optional ||
			parameter != index {
			return FieldInfo{}, false
		}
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

// The whole carrier frame forwards one backing to checked writebacks.
// It cannot inspect a borrowed alias or publish the field while its claim is lent.
func forwardManagedBackingInout(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState,
	locals map[string]LocalInfo,
) (int, bool) {
	if !state.explicitMemoryRuntimeV2 || fn.Closure {
		return 0, false
	}
	if index, ok := managedSparseEditFrame(fn, sig, types, locals); ok {
		state.managedBackingInoutPath = fn.Params[index].Name
		return index, true
	}
	if index, ok := managedBackingValueEdit(fn, sig, funcs, types, module, imports); ok {
		state.managedBackingInoutPath = fn.Params[index].Name
		return index, true
	}
	if index, owner, ok := managedBackingPutProof(fn, sig, funcs, types, module, imports); ok {
		state.managedBackingInoutPath = owner
		return index, true
	}
	if take, ok := ProveManagedBackingTake(fn, sig, funcs, types, module, imports); ok {
		state.managedBackingTake = take.Index
		state.managedBackingScopedRead = true
		state.managedBackingInoutPath = joinResourcePath(
			fn.Params[take.Parameter].Name, take.Backing.Name,
		)
		return take.Parameter, true
	}
	if index, owner, ok := managedSparseDrop(fn, sig, funcs, types, module, imports); ok {
		state.managedBackingScopedRead = true
		state.managedBackingInoutPath = owner
		return index, true
	}
	if index, owner, ok := managedBackingForwardValueEdit(
		fn, sig, funcs, types, module, imports,
	); ok {
		state.managedBackingScopedRead = true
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
	root := fn.Params[index].Name
	scalarRead := func(expr frontend.Expr) bool {
		return managedBackingScalarInitializer(expr, funcs, module, imports)
	}
	if managedBackingDropPrefixFrame(fn.Body, root, field, types[carrierType]) ||
		managedBackingDropRingFrame(fn.Body, root, field, types[carrierType], locals, scalarRead) {
		state.managedBackingInoutPath = joinResourcePath(root, field.Name)
		return index, true
	}
	checkedCall := func(call *frontend.CallExpr) bool {
		return managedBackingForwardTarget(
			call, carrierType, field, root, funcs, types, module, imports,
		)
	}
	if !managedBackingForwardFrame(fn.Body, locals, scalarRead, checkedCall) {
		return 0, false
	}
	state.managedBackingInoutPath = joinResourcePath(root, field.Name)
	return index, true
}

// The intrinsic can retire elements, but never the backing claim. This closed
// frame exposes no alias and resets the same length it uses for the prefix.
func managedBackingDropPrefixFrame(
	body []frontend.Stmt, root string, field FieldInfo, carrier *TypeInfo,
) bool {
	if len(body) != 3 {
		return false
	}
	drop, called := body[0].(*frontend.ExprStmt)
	reset, assigned := body[1].(*frontend.AssignStmt)
	ret, returned := body[2].(*frontend.ReturnStmt)
	if !called || !assigned || !returned || reset.CompoundValue != nil ||
		!OwnedSliceBranchPlainReadV2(ret.Value) {
		return false
	}
	call, direct := drop.Expr.(*frontend.CallExpr)
	zero, literal := reset.Value.(*frontend.NumberExpr)
	if !direct || call.Name != collectionDropPrefixBuiltin || len(call.Args) != 2 ||
		len(call.TypeArgs) != 0 || len(call.ArgLabels) != 0 ||
		!literal || !zero.IsUnsuffixedMagnitude(0) {
		return false
	}
	backing, _ := aggregateCollectionBirthPathV1(call.Args[0])
	length, _ := aggregateCollectionBirthPathV1(call.Args[1])
	target, _ := aggregateCollectionBirthPathV1(reset.Target)
	member, directMember := strings.CutPrefix(length, root+".")
	return backing == joinResourcePath(root, field.Name) && length == target &&
		directMember && carrier.FieldMap[member].TypeName == "i32"
}

func managedBackingIdentityPath(sig FuncSig, index int) string {
	leaves := sig.InoutSliceOwnerSummary[index]
	if len(leaves) == 1 {
		for path, sources := range leaves {
			if path != "" && !strings.Contains(path, ".") && len(sources) == 1 &&
				sources[0] == (ResourceProvenance{ParamIndex: index, ParamPath: path}) {
				return path
			}
		}
	}
	return ""
}

// Publish the loan only after checking the body. The ordinary inout token
// writeback then returns the same backing while callers prove disjointness.
func bindManagedBackingIdentity(
	checked *CheckedProgram, sig *FuncSig, facts map[int]bool,
) error {
	for index := range facts {
		if !managedBackingScalarFrame(*sig) {
			if parameter, _, optional := managedBackingOptionalFrame(*sig, checked.Types); !optional ||
				parameter != index {
				continue
			}
		}
		if index < len(sig.ParamReleaseDescriptors) && sig.ParamReleaseDescriptors[index] != nil {
			continue
		}
		name := semanticStringAt(sig.ParamTypes, index)
		var derived releasederive.ResultV1
		var err error
		if _, managed := CollectionRecordWidth(name, checked.Types); managed &&
			bareManagedBackingIdentity(*sig, index) {
			derived, err = deriveSemanticOwnedAllocationSliceDescriptor(name)
		} else {
			field, found := ManagedBackingField(name, checked.Types)
			if !found || managedBackingIdentityPath(*sig, index) != field.Name {
				continue
			}
			derived, err = deriveBackingCarrierRelease(name, field)
		}
		if err != nil {
			return err
		}
		if err := mergeSemanticReleaseDescriptors(checked, derived.Pool.Descriptors); err != nil {
			return err
		}
		refs := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		refs[index] = derived.Root
		sig.ParamReleaseDescriptors = refs
	}
	return nil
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

// Each call returns the claim before the next statement can lend it again.
// Early returns may observe only scalar results and keep the current claim.
func managedBackingForwardFrame(
	body []frontend.Stmt, locals map[string]LocalInfo,
	scalarRead func(frontend.Expr) bool, checkedCall func(*frontend.CallExpr) bool,
) bool {
	last := len(body) - 1
	if last < 0 {
		return false
	}
	ret, returned := body[last].(*frontend.ReturnStmt)
	if !returned {
		return false
	}
	forwarded := false
	loan := func(expr frontend.Expr) bool {
		call, direct := expr.(*frontend.CallExpr)
		if !direct || !checkedCall(call) {
			return false
		}
		forwarded = true
		return true
	}
	return managedBackingScalarPrelude(body[:last], locals, scalarRead, loan) &&
		(OwnedSliceBranchPlainReadV2(ret.Value) || loan(ret.Value)) && forwarded
}

func managedBackingScalarPrelude(
	stmts []frontend.Stmt, locals map[string]LocalInfo,
	scalarRead, loan func(frontend.Expr) bool,
) bool {
	forward := func(expr frontend.Expr) bool { return loan != nil && loan(expr) }
	for _, stmt := range stmts {
		switch val := stmt.(type) {
		case *frontend.LetStmt:
			if !managedBackingScalar(locals[val.Name].TypeName) ||
				(!scalarRead(val.Value) && !forward(val.Value)) {
				return false
			}
		case *frontend.ExprStmt:
			if !forward(val.Expr) {
				return false
			}
		case *frontend.IfStmt:
			if !managedBackingScalarExit(val) {
				return false
			}
			cond := val.Cond
			if negated, unary := cond.(*frontend.UnaryExpr); unary && negated.Op == frontend.TokenBang {
				cond = negated.X
			}
			if !OwnedSliceBranchPlainReadV2(cond) && !forward(cond) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func managedBackingScalarExit(guard *frontend.IfStmt) bool {
	if len(guard.Then) != 1 || len(guard.Else) != 0 {
		return false
	}
	ret, returned := guard.Then[0].(*frontend.ReturnStmt)
	return returned && OwnedSliceBranchPlainReadV2(ret.Value)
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
	return managedBackingLocalFrame(sig) && managedBackingScalar(sig.ReturnType)
}

func managedBackingLocalFrame(sig FuncSig) bool {
	return sig.ReleaseContractLocal && sig.Extern == "" && sig.ExportSymbol == "" &&
		!sig.Async && !sig.Generic && sig.ThrowsType == "" && sig.ReturnOwnership != "borrow" &&
		!sig.TouchesMutableGlobals && sig.ReleaseLifecycleUnsupported == ""
}

func managedBackingScalar(name string) bool {
	return name == "bool" || sourceScalarTypeV1(name)
}

func managedBackingParameters(sig FuncSig, types map[string]*TypeInfo) (int, int, bool) {
	target, element, single := managedBackingParameterModes(sig)
	if !single || element < 0 {
		return target, element, single
	}
	backing := sig.ParamTypes[target]
	if field, found := ManagedBackingField(backing, types); found {
		backing = field.TypeName
	}
	if _, managed := CollectionRecordWidth(backing, types); !managed ||
		backing != "[]"+sig.ParamTypes[element] {
		return 0, 0, false
	}
	return target, element, true
}

func managedBackingParameterModes(sig FuncSig) (int, int, bool) {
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
	return target, element, true
}

func managedBackingBorrowingInout(sig FuncSig) (int, bool) {
	index := -1
	for i, name := range sig.ParamTypes {
		switch semanticStringAt(sig.ParamOwnership, i) {
		case "inout":
			if index >= 0 {
				return 0, false
			}
			index = i
		case "borrow":
		case "", "owned":
			if !managedBackingScalar(name) {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	return index, index >= 0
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
	return root, root, state.managedBackingInoutPath == root || state.ownedAllocationSlices[root]
}
