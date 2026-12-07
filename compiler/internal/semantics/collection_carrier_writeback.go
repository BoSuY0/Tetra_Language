package semantics

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasederive"
)

// ManagedBackingField identifies carriers whose only claim is the record
// backing. Single-claim mutation proofs must not accept a second owner.
func ManagedBackingField(name string, types map[string]*TypeInfo) (FieldInfo, bool) {
	fields := ManagedBackingFields(name, types)
	if len(fields) != 1 {
		return FieldInfo{}, false
	}
	return fields[0], true
}

// ManagedBackingFields recognizes a flat record backing with scalar metadata
// and an optional packed directory. It lists the owned fields in declaration
// order. The layout alone does not grant authority for a field.
func ManagedBackingFields(name string, types map[string]*TypeInfo) []FieldInfo {
	info := types[name]
	if info == nil || info.Kind != TypeStruct || info.RuntimeOwned || info.DropMethod != "" ||
		info.Repr != frontend.StructReprDefault || len(info.Fields) < 2 {
		return nil
	}
	var fields []FieldInfo
	var records, directory bool
	for _, field := range info.Fields {
		if field.FunctionTypeValue {
			return nil
		}
		_, managed := CollectionRecordWidth(field.TypeName, types)
		if !managed && field.TypeName != "[]i32" {
			if !managedBackingScalar(field.TypeName) {
				return nil
			}
			continue
		}
		if field.Name == "" || field.SlotCount != 2 || !field.UserAssignable ||
			(managed && records) || (!managed && directory) {
			return nil
		}
		records = records || managed
		directory = directory || !managed
		fields = append(fields, field)
	}
	if !records {
		return nil
	}
	return fields
}

// ManagedBackingInoutField identifies the record claim written back by a
// checked carrier call. A paired carrier also returns its packed directory.
func ManagedBackingInoutField(
	sig FuncSig, index int, types map[string]*TypeInfo,
) (FieldInfo, bool) {
	if !InoutOwnedReleaseWritebackV1(sig, index) {
		return FieldInfo{}, false
	}
	name := semanticStringAt(sig.ParamTypes, index)
	field, found := ManagedBackingField(name, types)
	paired := sig.ManagedBackingDirectory != ""
	if paired {
		var directory FieldInfo
		field, directory, found = managedBackingDirectoryFields(name, types)
		if !found || directory.Name != sig.ManagedBackingDirectory ||
			index >= len(sig.ParamReleaseDescriptors) ||
			!managedDirectoryWritebackSources(sig, index, field.Name, directory.Name) {
			return FieldInfo{}, false
		}
		_, descriptor, err := ManagedBackingCarrierDescriptor(name, types)
		ref := sig.ParamReleaseDescriptors[index]
		if err != nil || descriptor.Root == nil || ref == nil || ref.TypeParamIndex != nil ||
			ref.Kind != descriptor.Root.Kind || ref.DescriptorID != descriptor.Root.DescriptorID {
			return FieldInfo{}, false
		}
	} else if !found {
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
	if paired {
		return field, true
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
	if index, record, directory, ok := managedDirectoryEditFrame(
		fn, sig, funcs, types, locals, module, imports,
	); ok {
		state.managedBackingInoutPath = record
		state.managedBackingDirectory = directory
		state.managedBackingScopedRead = slices.Equal(sig.Effects, []string{"mem"})
		return index, true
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
		if _, directory, paired := managedBackingDirectoryFields(sig.ParamTypes[index], types); paired {
			state.managedBackingDirectory = joinResourcePath(fn.Params[index].Name, directory.Name)
		}
		return index, true
	}
	if take, ok := ProveManagedBackingTake(fn, sig, funcs, types, module, imports); ok {
		state.managedBackingTake = take.Index
		state.managedBackingScopedRead = true
		root := fn.Params[take.Parameter].Name
		state.managedBackingInoutPath = joinResourcePath(root, take.Backing.Name)
		if take.Directory.Name != "" {
			state.managedBackingDirectory = joinResourcePath(root, take.Directory.Name)
		}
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
	directory := sig.ManagedBackingDirectory
	count := 1
	if directory != "" {
		count++
		if !managedBackingIdentityLeaf(leaves[directory], index, directory) {
			return ""
		}
	}
	if len(leaves) != count {
		return ""
	}
	for path, sources := range leaves {
		if path != directory && managedBackingIdentityLeaf(sources, index, path) {
			return path
		}
	}
	return ""
}

func managedBackingIdentityLeaf(sources []ResourceProvenance, index int, path string) bool {
	return path != "" && !strings.Contains(path, ".") && len(sources) == 1 &&
		sources[0] == (ResourceProvenance{ParamIndex: index, ParamPath: path})
}

func managedDirectoryWritebackSources(sig FuncSig, index int, record, directory string) bool {
	leaves := sig.InoutSliceOwnerSummary[index]
	if len(leaves) != 2 {
		return false
	}
	for _, path := range []string{record, directory} {
		if len(leaves[path]) == 0 {
			return false
		}
		for _, source := range leaves[path] {
			switch source {
			case ResourceProvenance{ParamIndex: index, ParamPath: path}:
			case ResourceProvenance{ParamIndex: SummaryParamNone}:
				if !slices.Contains(sig.Effects, "alloc") {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

// Publish the loan only after checking the body. The ordinary inout token
// writeback then returns the same backing while callers prove disjointness.
func bindManagedBackingIdentity(
	checked *CheckedProgram, sig *FuncSig, fn *frontend.FuncDecl, facts map[int]bool,
	directoryPath string,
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
		} else if directoryPath != "" {
			field, directory, found := managedBackingDirectoryFields(name, checked.Types)
			if !found || directoryPath != joinResourcePath(fn.Params[index].Name, directory.Name) {
				continue
			}
			if !managedDirectoryWritebackSources(*sig, index, field.Name, directory.Name) {
				continue
			}
			_, derived, err = ManagedBackingCarrierDescriptor(name, checked.Types)
			sig.ManagedBackingDirectory = directory.Name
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
	if field, found := managedBackingRecordField(backing, types); found {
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

// Each backing allocation of an admitted carrier retains its own claim.
func deriveBackingCarrierRelease(name string, fields ...FieldInfo) (releasederive.ResultV1, error) {
	children := make([]releasederive.OwnershipChild, 0, len(fields))
	for _, field := range fields {
		children = append(children, releasederive.OwnershipChild{
			Path: field.Name, Tree: semanticOwnedAllocationReleaseTreeV1(field.TypeName),
		})
	}
	return releasederive.DeriveReleaseDescriptorV1(releasederive.OwnershipTree{
		Kind:             releasederive.NodeStruct,
		ShapeKey:         semanticOwnedAggregateReleaseShapeV1(name),
		EarlyReleaseSafe: true,
		Children:         children,
	})
}

// ManagedBackingCarrierDescriptor derives the expected field and descriptor
// for use at the call boundary. A caller must also prove that its claim is live.
func ManagedBackingCarrierDescriptor(
	name string, types map[string]*TypeInfo,
) ([]FieldInfo, releasederive.ResultV1, error) {
	fields := ManagedBackingFields(name, types)
	if len(fields) == 0 {
		return nil, releasederive.ResultV1{}, nil
	}
	result, err := deriveBackingCarrierRelease(name, fields...)
	return fields, result, err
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
		owned := managedBackingPathOwned(owner, state)
		if _, directory, paired := managedBackingDirectoryFields(typeName, types); paired {
			owned = owned && managedBackingPathOwned(joinResourcePath(root, directory.Name), state)
		}
		return root, owner, owned
	}
	if projected {
		for _, member := range ManagedBackingFields(local.TypeName, types) {
			if selected == member.Name && typeName == member.TypeName {
				return root, path, managedBackingPathOwned(path, state)
			}
		}
		return "", "", false
	}
	return root, root, state.managedBackingInoutPath == root || state.ownedAllocationSlices[root]
}

func managedBackingPathOwned(path string, state *regionState) bool {
	return state.managedBackingInoutPath == path || state.managedBackingDirectory == path ||
		state.aggregateCollectionBirthPathsV1[path]
}
