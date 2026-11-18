package semantics

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
)

// InstantiatedEnumCollectionSingletonProofV12 authenticates the exact
// concrete consume-to-singleton collection transfer.
type InstantiatedEnumCollectionSingletonProofV12 struct {
	FunctionName          string
	ParameterName         string
	ParameterType         string
	ParameterIndex        int
	CollectionName        string
	CollectionType        string
	ParameterDescriptorID string
	ElementDescriptorID   string
	ReturnDescriptorID    string
	PutPosition           frontend.Position
	ReturnPosition        frontend.Position
}

// instantiatedEnumCollectionSingletonV12 is a source candidate only. The
// final checked proof below replays the shape against release descriptors.
type instantiatedEnumCollectionSingletonV12 struct {
	name          string
	parameterName string
	parameterType string
	returnType    string
	localName     string
	decl          *frontend.FuncDecl
	birth         *frontend.LetStmt
	put           *frontend.AssignStmt
	ret           *frontend.ReturnStmt
}

// CheckedInstantiatedEnumCollectionSingletonV12 replays the syntax against
// checked local layouts and the final concrete descriptor pool.
func CheckedInstantiatedEnumCollectionSingletonV12(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (InstantiatedEnumCollectionSingletonProofV12, bool) {
	proof := InstantiatedEnumCollectionSingletonProofV12{}
	sig, found := funcs[fn.Name]
	if !found || !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 ||
		fn.Name == "" || fn.Decl == nil || fn.Name != monomorphizeFuncDeclFullName(fn.Module, fn.Decl) ||
		fn.ReturnType != sig.ReturnType || fn.ReturnOwnership != sig.ReturnOwnership ||
		fn.ThrowsType != sig.ThrowsType || fn.Async != sig.Async {
		return proof, false
	}
	candidate, exact, err := instantiatedEnumCollectionSingletonSyntaxV12(
		fn.Name, fn.Decl, sig, types, fn.Module, fn.Imports,
	)
	if err != nil || !exact || candidate == nil {
		return proof, false
	}
	parameterInfo, collectionInfo := types[candidate.parameterType], types[candidate.returnType]
	parameterLocal, parameterLocalFound := fn.Locals[candidate.parameterName]
	collectionLocal, collectionLocalFound := fn.Locals[candidate.localName]
	if parameterInfo == nil || collectionInfo == nil || !parameterLocalFound ||
		!collectionLocalFound || parameterLocal.TypeName != candidate.parameterType ||
		parameterLocal.SlotCount != parameterInfo.SlotCount || parameterLocal.Mutable ||
		collectionLocal.TypeName != candidate.returnType ||
		collectionLocal.SlotCount != collectionInfo.SlotCount || !collectionLocal.Mutable ||
		collectionLocal.Const || collectionLocal.Base < fn.ParamSlots ||
		len(sig.ParamReleaseDescriptors) != 1 || sig.ParamReleaseDescriptors[0] == nil ||
		sig.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete ||
		sig.ParamReleaseDescriptors[0].DescriptorID == "" ||
		sig.ReturnReleaseDescriptor == nil ||
		sig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete ||
		sig.ReturnReleaseDescriptor.DescriptorID == "" {
		return proof, false
	}
	byID := semanticReleaseDescriptorsByIDV12(descriptors)
	elementDescriptorID, err := CollectionEnumReleaseDescriptorV7(
		parameterInfo.CollectionValue, types, byID,
	)
	if err != nil || elementDescriptorID == "" ||
		elementDescriptorID != sig.ParamReleaseDescriptors[0].DescriptorID {
		return proof, false
	}
	returnDescriptor, err := deriveSemanticOwnedAllocationSliceDescriptor(candidate.returnType)
	if err != nil || returnDescriptor.Root == nil ||
		returnDescriptor.Root.Kind != releasecontract.DescriptorRefConcrete ||
		returnDescriptor.Root.DescriptorID != sig.ReturnReleaseDescriptor.DescriptorID {
		return proof, false
	}
	for _, descriptor := range returnDescriptor.Pool.Descriptors {
		if !reflect.DeepEqual(byID[descriptor.ID], descriptor) {
			return proof, false
		}
	}
	proof = InstantiatedEnumCollectionSingletonProofV12{
		FunctionName:          fn.Name,
		ParameterName:         candidate.parameterName,
		ParameterType:         candidate.parameterType,
		ParameterIndex:        0,
		CollectionName:        candidate.localName,
		CollectionType:        candidate.returnType,
		ParameterDescriptorID: sig.ParamReleaseDescriptors[0].DescriptorID,
		ElementDescriptorID:   elementDescriptorID,
		ReturnDescriptorID:    sig.ReturnReleaseDescriptor.DescriptorID,
		PutPosition:           candidate.put.At,
		ReturnPosition:        candidate.ret.At,
	}
	return proof, true
}

func collectInstantiatedEnumCollectionSingletonsV12(
	world *module.World,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
) (map[string]*instantiatedEnumCollectionSingletonV12, error) {
	result := map[string]*instantiatedEnumCollectionSingletonV12{}
	if world == nil {
		return result, nil
	}
	for _, file := range world.Files {
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		for _, fn := range file.Funcs {
			name := monomorphizeFuncDeclFullName(file.Module, fn)
			sig, found := funcs[name]
			if !found {
				continue
			}
			candidate, exact, err := instantiatedEnumCollectionSingletonSyntaxV12(
				name, fn, sig, types, file.Module, imports,
			)
			if err != nil {
				return nil, err
			}
			if exact {
				result[name] = candidate
			}
		}
	}
	return result, nil
}

func instantiatedEnumCollectionSingletonSyntaxV12(
	name string,
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
	moduleName string,
	imports map[string]string,
) (*instantiatedEnumCollectionSingletonV12, bool, error) {
	if fn == nil || name == "" || fn.Async || fn.Closure || fn.HasThrows ||
		sig.Async || sig.Generic || sig.ThrowsType != "" || !sig.ReleaseContractLocal ||
		sig.ReturnOwnership == "borrow" || len(fn.TypeParams) != 0 ||
		len(fn.Params) != 1 || len(sig.ParamNames) != 1 ||
		len(sig.ParamTypes) != 1 || len(sig.ParamOwnership) != 1 ||
		len(fn.Body) != 3 || fn.Params[0].Name == "" ||
		fn.Params[0].Name != sig.ParamNames[0] || fn.Params[0].Ownership != "consume" ||
		semanticNormalizeOwnership(sig.ParamOwnership[0]) != "consume" ||
		(sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return nil, false, nil
	}
	paramRef := fn.Params[0].Type
	parameterType, err := resolveTypeName(&paramRef, moduleName, imports)
	if err != nil {
		return nil, false, err
	}
	returnRef := fn.ReturnType
	returnType, err := resolveTypeName(&returnRef, moduleName, imports)
	if err != nil {
		return nil, false, err
	}
	if parameterType != sig.ParamTypes[0] || returnType != sig.ReturnType {
		return nil, false, nil
	}
	parameterInfo, returnInfo := types[parameterType], types[returnType]
	leaves, supported := OwnedReleaseGuardedLeavesV2(parameterType, types)
	if parameterInfo == nil || parameterInfo.Kind != TypeEnum || parameterInfo.RuntimeOwned ||
		parameterInfo.CollectionValue == nil || parameterInfo.CollectionValue.EnumV7 == nil ||
		returnInfo == nil || returnInfo.Kind != TypeSlice ||
		returnInfo.ElemType != parameterType || returnInfo.CollectionElement == nil ||
		returnInfo.CollectionElement.EnumV7 == nil ||
		!reflect.DeepEqual(returnInfo.CollectionElement, parameterInfo.CollectionValue) ||
		!supported || len(leaves) == 0 {
		return nil, false, nil
	}
	birth, birthOK := fn.Body[0].(*frontend.LetStmt)
	put, putOK := fn.Body[1].(*frontend.AssignStmt)
	ret, retOK := fn.Body[2].(*frontend.ReturnStmt)
	if !birthOK || birth == nil || !birth.Mutable || birth.Const || birth.Name == "" ||
		!putOK || put == nil || put.Op != frontend.TokenEOF || put.CompoundValue != nil ||
		!retOK || ret == nil {
		return nil, false, nil
	}
	localRef := birth.Type
	localType, err := resolveTypeName(&localRef, moduleName, imports)
	if err != nil {
		return nil, false, err
	}
	call, directBirth := birth.Value.(*frontend.CallExpr)
	if localType != returnType || !directBirth || call == nil ||
		!collectionNewBuiltinV1(call.Name) || len(call.TypeArgs) != 1 ||
		len(call.Args) != 1 || len(call.ArgLabels) != 0 {
		return nil, false, nil
	}
	typeArg := call.TypeArgs[0]
	callElement, err := resolveTypeName(&typeArg, moduleName, imports)
	if err != nil {
		return nil, false, err
	}
	length, exactLength := call.Args[0].(*frontend.NumberExpr)
	index, indexed := put.Target.(*frontend.IndexExpr)
	base, directBase := (*frontend.IdentExpr)(nil), false
	if indexed && index != nil {
		base, directBase = index.Base.(*frontend.IdentExpr)
	}
	zero, exactIndex := (*frontend.NumberExpr)(nil), false
	if indexed && index != nil {
		zero, exactIndex = index.Index.(*frontend.NumberExpr)
	}
	value, directValue := put.Value.(*frontend.IdentExpr)
	returned, directReturn := ret.Value.(*frontend.IdentExpr)
	if callElement != parameterType || !exactLength || !length.IsUnsuffixedMagnitude(1) ||
		!indexed || !directBase || base == nil || base.Name != birth.Name ||
		!exactIndex || !zero.IsUnsuffixedMagnitude(0) || !directValue || value == nil ||
		value.Name != fn.Params[0].Name || !directReturn || returned == nil ||
		returned.Name != birth.Name {
		return nil, false, nil
	}
	return &instantiatedEnumCollectionSingletonV12{
		name:          name,
		parameterName: fn.Params[0].Name,
		parameterType: parameterType,
		returnType:    returnType,
		localName:     birth.Name,
		decl:          fn,
		birth:         birth,
		put:           put,
		ret:           ret,
	}, true, nil
}

func currentInstantiatedEnumCollectionSingletonV12(
	f *collectionOwnershipFlowV1,
	fn *frontend.FuncDecl,
) *instantiatedEnumCollectionSingletonV12 {
	if f == nil || f.state == nil || fn == nil {
		return nil
	}
	name := monomorphizeFuncDeclFullName(f.module, fn)
	candidate := f.state.instantiatedEnumCollectionSingletonsV12[name]
	if candidate == nil || candidate.decl != fn {
		return nil
	}
	return candidate
}

func (p *collectionEnumSourceV8) instantiatedEnumCollectionSingletonCallV12(
	call *frontend.CallExpr,
) (*instantiatedEnumCollectionSingletonV12, *frontend.IdentExpr, bool) {
	if p == nil || p.flow == nil || p.flow.state == nil || call == nil ||
		len(call.Args) != 1 {
		return nil, nil, false
	}
	name, err := resolveCheckedCallName(
		call.Name, p.flow.funcs, p.flow.module, p.flow.imports, call.At,
	)
	if err != nil {
		return nil, nil, false
	}
	candidate := p.flow.state.instantiatedEnumCollectionSingletonsV12[name]
	arg, direct := call.Args[0].(*frontend.IdentExpr)
	sig, found := p.flow.funcs[name]
	local, localFound := LocalInfo{}, false
	if direct && arg != nil {
		local, localFound = p.flow.locals[arg.Name]
	}
	if candidate == nil || candidate.name != name || candidate.decl == nil ||
		!direct || arg == nil || !found || !localFound ||
		len(sig.ParamTypes) != 1 || len(sig.ParamOwnership) != 1 ||
		sig.ParamTypes[0] != candidate.parameterType ||
		semanticNormalizeOwnership(sig.ParamOwnership[0]) != "consume" ||
		sig.ReturnType != candidate.returnType || local.TypeName != candidate.parameterType ||
		(call.ResolvedType != "" && call.ResolvedType != candidate.returnType) {
		return nil, nil, false
	}
	return candidate, arg, true
}

func (p *collectionEnumSourceV8) instantiatedEnumCollectionSingletonReturnV12(
	stmt *frontend.ReturnStmt,
) (bool, error) {
	candidate := p.singletonV12
	if candidate == nil || stmt != candidate.ret {
		return false, nil
	}
	value, direct := stmt.Value.(*frontend.IdentExpr)
	slots := p.roots[candidate.localName]
	if !direct || value == nil || value.Name != candidate.localName ||
		len(slots) != 1 || !slots["[0]"] || !p.values[candidate.parameterName] ||
		!p.consumed[candidate.parameterName] {
		return true, ownershipDiagnosticf(
			stmt.At, "instantiated enum collection return lacks one initialized transfer slot",
		)
	}
	if err := p.read(stmt.Value, true); err != nil {
		return true, err
	}
	p.consumed[candidate.localName] = true
	return true, nil
}
