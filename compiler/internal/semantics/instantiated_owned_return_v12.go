package semantics

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

// OptionalPayloadReturnProofV12 authenticates a concrete payload-to-optional
// return. The payload descriptor is the optional root's exact value child.
// PayloadReturnPositions contains every exit that transfers the payload.
type OptionalPayloadReturnProofV12 struct {
	ParameterName          string
	ParameterType          string
	ReturnType             string
	ParameterIndex         int
	ParameterDescriptorID  string
	ReturnDescriptorID     string
	PayloadReturnPositions []frontend.Position
}

// InstantiatedOwnedConstructorLeafV12 binds one concrete result leaf to the
// consumed parameter that supplies its existing allocation authority.
type InstantiatedOwnedConstructorLeafV12 struct {
	ReturnPath            string
	TypeName              string
	ParameterName         string
	ParameterType         string
	ParameterPath         string
	ParameterIndex        int
	ParameterDescriptorID string
	LeafDescriptorID      string
}

// InstantiatedOwnedConstructorReturnProofV12 authenticates one direct,
// concrete aggregate constructor return after generic specialization.
type InstantiatedOwnedConstructorReturnProofV12 struct {
	ReturnType         string
	ReturnDescriptorID string
	ReturnPosition     frontend.Position
	Leaves             []InstantiatedOwnedConstructorLeafV12
}

// InstantiatedOwnedConstructorCallProofV12 binds one exact specialized call
// to the caller local that receives its aggregate result.
type InstantiatedOwnedConstructorCallProofV12 struct {
	CalleeName   string
	TargetName   string
	CallPosition frontend.Position
	Return       InstantiatedOwnedConstructorReturnProofV12
}

type instantiatedOwnedConstructorSourceV12 struct {
	returnPath     string
	typeName       string
	parameterName  string
	parameterType  string
	parameterPath  string
	parameterIndex int
}

type instantiatedOwnedConstructorLeafExprV12 struct {
	path                  string
	typeName              string
	parameterName         string
	parameterType         string
	parameterPath         string
	parameterResourcePath string
	parameterIndex        int
}

type instantiatedOwnedConstructorParamV12 struct {
	name      string
	typeName  string
	ownership string
	index     int
}

// CheckedOptionalPayloadReturnV12 proves either one direct payload return or
// one closed keep/drop choice. It reads the specialized declaration and exact
// concrete descriptors. It does not use the function name or generic origin.
func CheckedOptionalPayloadReturnV12(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (OptionalPayloadReturnProofV12, bool) {
	proof := OptionalPayloadReturnProofV12{}
	sig, found := funcs[fn.Name]
	if !found || !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 ||
		fn.Decl == nil || fn.Async || sig.Async || sig.Generic ||
		len(fn.Decl.TypeParams) != 0 || fn.ThrowsType != "" || sig.ThrowsType != "" ||
		!sig.ReleaseContractLocal || sig.ReturnOwnership == "borrow" ||
		(sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return proof, false
	}
	result := types[sig.ReturnType]
	if result == nil || result.Kind != TypeOptional || result.ElemType == "" ||
		result.SlotCount < 2 || len(sig.ParamTypes) != len(fn.Decl.Params) ||
		len(sig.ParamOwnership) != len(fn.Decl.Params) ||
		len(sig.ParamReleaseDescriptors) != len(fn.Decl.Params) {
		return proof, false
	}
	paramIndex := -1
	for index, param := range fn.Decl.Params {
		if sig.ParamTypes[index] != result.ElemType ||
			semanticNormalizeOwnership(sig.ParamOwnership[index]) != "consume" ||
			param.Ownership != "consume" {
			continue
		}
		if paramIndex >= 0 {
			return proof, false
		}
		paramIndex = index
	}
	if paramIndex < 0 {
		return proof, false
	}
	for index, ref := range sig.ParamReleaseDescriptors {
		if index != paramIndex && ref != nil {
			return proof, false
		}
	}
	paramRef := sig.ParamReleaseDescriptors[paramIndex]
	resultRef := sig.ReturnReleaseDescriptor
	if paramRef == nil || resultRef == nil ||
		paramRef.Kind != releasecontract.DescriptorRefConcrete ||
		resultRef.Kind != releasecontract.DescriptorRefConcrete ||
		paramRef.DescriptorID == "" || resultRef.DescriptorID == "" {
		return proof, false
	}
	byID := semanticReleaseDescriptorsByIDV12(descriptors)
	root, rootFound := byID[resultRef.DescriptorID]
	if !rootFound || root.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
		root.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(root.Children) != 1 || root.Children[0].Path != "value" ||
		root.Children[0].DescriptorID != paramRef.DescriptorID ||
		len(root.Children[0].Guards) != 1 ||
		root.Children[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent {
		return proof, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(result.ElemType, types)
	if !supported || len(leaves) == 0 {
		return proof, false
	}
	for _, leaf := range leaves {
		if leaf.TypeName != "str" && !ownedAllocationSliceType(leaf.TypeName) {
			return proof, false
		}
	}
	param := fn.Decl.Params[paramIndex]
	local, localFound := fn.Locals[param.Name]
	positions, exact := optionalPayloadReturnSyntaxV12(fn.Decl, param.Name)
	if !localFound || local.TypeName != result.ElemType || local.SlotCount <= 0 ||
		!exact || len(positions) == 0 {
		return proof, false
	}
	proof = OptionalPayloadReturnProofV12{
		ParameterName:          param.Name,
		ParameterType:          result.ElemType,
		ReturnType:             sig.ReturnType,
		ParameterIndex:         paramIndex,
		ParameterDescriptorID:  paramRef.DescriptorID,
		ReturnDescriptorID:     resultRef.DescriptorID,
		PayloadReturnPositions: positions,
	}
	return proof, true
}

// OptionalPayloadReturnSiteV12 checks one source-backed payload exit.
func OptionalPayloadReturnSiteV12(
	proof OptionalPayloadReturnProofV12,
	position frontend.Position,
) bool {
	for _, candidate := range proof.PayloadReturnPositions {
		if candidate == position {
			return true
		}
	}
	return false
}

// CheckedInstantiatedOwnedConstructorReturnV12 proves the exact concrete
// constructor, parameter sources, descriptors, and result leaves of one
// specialized aggregate return.
func CheckedInstantiatedOwnedConstructorReturnV12(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (InstantiatedOwnedConstructorReturnProofV12, bool) {
	proof := InstantiatedOwnedConstructorReturnProofV12{}
	sig, found := funcs[fn.Name]
	if !found {
		return proof, false
	}
	sources, position, exact := instantiatedOwnedConstructorSourcesV12(fn, sig, types)
	if !exact || sig.ReturnReleaseDescriptor == nil ||
		sig.ReturnReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete ||
		sig.ReturnReleaseDescriptor.DescriptorID == "" ||
		len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		return proof, false
	}
	byID := semanticReleaseDescriptorsByIDV12(descriptors)
	covered := make(map[int]map[string]bool)
	for _, source := range sources {
		paths := covered[source.parameterIndex]
		if paths == nil {
			paths = map[string]bool{}
			covered[source.parameterIndex] = paths
		}
		if paths[source.parameterPath] {
			return proof, false
		}
		paths[source.parameterPath] = true
	}
	for index, ref := range sig.ParamReleaseDescriptors {
		paths := covered[index]
		if ref == nil {
			if len(paths) != 0 {
				return proof, false
			}
			continue
		}
		if index >= len(sig.ParamOwnership) ||
			semanticNormalizeOwnership(sig.ParamOwnership[index]) != "consume" {
			return proof, false
		}
		leaves, supported := OwnedReleaseGuardedLeavesV2(sig.ParamTypes[index], types)
		if !supported || len(leaves) == 0 || len(paths) != len(leaves) {
			return proof, false
		}
		for _, leaf := range leaves {
			if !paths[leaf.Path] {
				return proof, false
			}
		}
	}
	proof = InstantiatedOwnedConstructorReturnProofV12{
		ReturnType:         sig.ReturnType,
		ReturnDescriptorID: sig.ReturnReleaseDescriptor.DescriptorID,
		ReturnPosition:     position,
	}
	for _, source := range sources {
		ref := sig.ParamReleaseDescriptors[source.parameterIndex]
		if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
			ref.DescriptorID == "" {
			return InstantiatedOwnedConstructorReturnProofV12{}, false
		}
		resultLeaf, resultExact := semanticDescriptorLeafAtPathV12(
			proof.ReturnDescriptorID, source.returnPath, byID, map[string]bool{},
		)
		parameterLeaf, parameterExact := semanticDescriptorLeafAtPathV12(
			ref.DescriptorID, source.parameterPath, byID, map[string]bool{},
		)
		if !resultExact || !parameterExact || resultLeaf != parameterLeaf {
			return InstantiatedOwnedConstructorReturnProofV12{}, false
		}
		proof.Leaves = append(proof.Leaves, InstantiatedOwnedConstructorLeafV12{
			ReturnPath:            source.returnPath,
			TypeName:              source.typeName,
			ParameterName:         source.parameterName,
			ParameterType:         source.parameterType,
			ParameterPath:         source.parameterPath,
			ParameterIndex:        source.parameterIndex,
			ParameterDescriptorID: ref.DescriptorID,
			LeafDescriptorID:      resultLeaf,
		})
	}
	return proof, len(proof.Leaves) != 0
}

// CheckedInstantiatedOwnedConstructorCallV12 proves the closed caller shape
// that transfers a directly constructed guarded aggregate through one exact
// specialized constructor result and consumes its active payload in a match.
func CheckedInstantiatedOwnedConstructorCallV12(
	caller CheckedFunc,
	checked *CheckedProgram,
) (InstantiatedOwnedConstructorCallProofV12, bool) {
	proof := InstantiatedOwnedConstructorCallProofV12{}
	if checked == nil || caller.Decl == nil || len(caller.Decl.Body) != 3 {
		return proof, false
	}
	result, resultOK := caller.Decl.Body[1].(*frontend.LetStmt)
	if !resultOK || result == nil {
		return proof, false
	}
	call, callOK := result.Value.(*frontend.CallExpr)
	if !callOK || call == nil {
		return proof, false
	}
	calleeName, err := resolveCheckedCallName(
		call.Name, checked.FuncSigs, caller.Module, caller.Imports, call.At,
	)
	if err != nil || !instantiatedOwnedConstructorMatchCallerV12(
		caller, checked, map[string]bool{calleeName: true},
	) {
		return proof, false
	}
	callee, matches := CheckedFunc{}, 0
	for _, candidate := range checked.Funcs {
		if candidate.Name == calleeName {
			callee, matches = candidate, matches+1
		}
	}
	returnProof, proved := CheckedInstantiatedOwnedConstructorReturnV12(
		callee, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	)
	if matches != 1 || !proved {
		return proof, false
	}
	proof = InstantiatedOwnedConstructorCallProofV12{
		CalleeName: calleeName, TargetName: result.Name,
		CallPosition: call.At, Return: returnProof,
	}
	return proof, true
}

func instantiatedOwnedConstructorSourcesV12(
	fn CheckedFunc,
	sig FuncSig,
	types map[string]*TypeInfo,
) ([]instantiatedOwnedConstructorSourceV12, frontend.Position, bool) {
	if !instantiatedDirectOwnedReturnV12(fn, sig) {
		return nil, frontend.Position{}, false
	}
	result := types[sig.ReturnType]
	if result == nil || result.Kind != TypeStruct && result.Kind != TypeEnum {
		return nil, frontend.Position{}, false
	}
	params := make(map[string]instantiatedOwnedConstructorParamV12, len(fn.Decl.Params))
	for index, param := range fn.Decl.Params {
		if param.Name == "" || index >= len(sig.ParamTypes) ||
			index >= len(sig.ParamOwnership) {
			return nil, frontend.Position{}, false
		}
		if _, duplicate := params[param.Name]; duplicate {
			return nil, frontend.Position{}, false
		}
		params[param.Name] = instantiatedOwnedConstructorParamV12{
			name: param.Name, typeName: sig.ParamTypes[index],
			ownership: semanticNormalizeOwnership(sig.ParamOwnership[index]),
			index:     index,
		}
	}
	ret := fn.Decl.Body[0].(*frontend.ReturnStmt)
	constructorLeaves, exact := instantiatedOwnedConstructorLeafExprsV12(
		sig.ReturnType, ret.Value, types, fn.Module, fn.Imports, params,
	)
	resultLeaves, supported := OwnedReleaseGuardedLeavesV2(sig.ReturnType, types)
	if !exact || !supported || len(resultLeaves) == 0 ||
		len(constructorLeaves) != len(resultLeaves) {
		return nil, frontend.Position{}, false
	}
	want := make(map[string]OwnedGuardedReleaseLeafV2, len(resultLeaves))
	for _, leaf := range resultLeaves {
		if leaf.Path == "" || want[leaf.Path].Path != "" ||
			(leaf.TypeName != "str" && !ownedAllocationSliceType(leaf.TypeName)) {
			return nil, frontend.Position{}, false
		}
		want[leaf.Path] = leaf
	}
	seen := map[string]bool{}
	seenSources := map[string]bool{}
	sources := make([]instantiatedOwnedConstructorSourceV12, 0, len(constructorLeaves))
	for _, leaf := range constructorLeaves {
		expected, present := want[leaf.path]
		index := leaf.parameterIndex
		param := instantiatedOwnedConstructorParamV12{}
		if index >= 0 && index < len(fn.Decl.Params) {
			param = params[fn.Decl.Params[index].Name]
		}
		parameterLeaf, parameterExact := instantiatedOwnedConstructorParamLeafV12(
			leaf.parameterType, leaf.parameterPath, leaf.parameterResourcePath,
			leaf.typeName, types,
		)
		sourceKey := fmt.Sprintf("%d\x00%s", index, leaf.parameterPath)
		if !present || seen[leaf.path] || expected.TypeName != leaf.typeName ||
			index < 0 || index >= len(fn.Decl.Params) ||
			param.name == "" || param.name != leaf.parameterName ||
			param.typeName != leaf.parameterType || param.ownership != "consume" ||
			fn.Decl.Params[index].Ownership != "consume" || !parameterExact ||
			parameterLeaf.TypeName != leaf.typeName || seenSources[sourceKey] {
			return nil, frontend.Position{}, false
		}
		provenance, proved := OwnedAllocationReturnSourceV1(
			sig,
			OwnedAllocationLeafV1{
				Path: leaf.path, TypeName: leaf.typeName, Offset: expected.Offset,
			},
			types,
		)
		provenanceExact := proved && provenance.ParamIndex == index &&
			(provenance.ParamPath == leaf.parameterResourcePath ||
				provenance.ParamPath == leaf.parameterPath)
		if !provenanceExact {
			regionParam, found := sig.ReturnRegionSummary[expected.ResourcePath]
			provenanceExact = found && regionParam == index
		}
		if !provenanceExact && leaf.parameterPath == "" && len(resultLeaves) == 1 {
			provenanceExact = aggregateParamCarriesReturnAuthorityV1(sig, index)
		}
		if !provenanceExact {
			return nil, frontend.Position{}, false
		}
		local, localFound := fn.Locals[leaf.parameterName]
		if !localFound || local.TypeName != leaf.parameterType || local.SlotCount <= 0 ||
			leaf.parameterPath == "" && local.SlotCount != 2 {
			return nil, frontend.Position{}, false
		}
		seen[leaf.path] = true
		seenSources[sourceKey] = true
		sources = append(sources, instantiatedOwnedConstructorSourceV12{
			returnPath: leaf.path, typeName: leaf.typeName,
			parameterName: leaf.parameterName, parameterType: leaf.parameterType,
			parameterPath: leaf.parameterPath, parameterIndex: index,
		})
	}
	return sources, ret.At, len(seen) == len(want)
}

func instantiatedOwnedConstructorParamLeafV12(
	typeName string,
	path string,
	resourcePath string,
	leafType string,
	types map[string]*TypeInfo,
) (OwnedGuardedReleaseLeafV2, bool) {
	leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	matched := OwnedGuardedReleaseLeafV2{}
	matches := 0
	for _, leaf := range leaves {
		if leaf.Path == path && leaf.ResourcePath == resourcePath && leaf.TypeName == leafType {
			matched, matches = leaf, matches+1
		}
	}
	return matched, supported && matches == 1
}

func instantiatedOwnedConstructorLeafExprsV12(
	typeName string,
	value frontend.Expr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	params map[string]instantiatedOwnedConstructorParamV12,
) ([]instantiatedOwnedConstructorLeafExprV12, bool) {
	var leaves []instantiatedOwnedConstructorLeafExprV12
	active := map[string]bool{}
	var walk func(string, frontend.Expr, string) bool
	walk = func(name string, expr frontend.Expr, path string) bool {
		if expr == nil || name == "island" || active[name] {
			return false
		}
		if value, direct := expr.(*frontend.IdentExpr); direct && value != nil {
			param, found := params[value.Name]
			if found && param.typeName == name && param.ownership == "consume" {
				owned, supported := OwnedReleaseGuardedLeavesV2(name, types)
				if !semanticTypeNeedsReleaseLifecycleV1(name, types) {
					return true
				}
				if !supported || len(owned) == 0 {
					return false
				}
				for _, leaf := range owned {
					if leaf.TypeName != "str" && !ownedAllocationSliceType(leaf.TypeName) {
						return false
					}
					leaves = append(leaves, instantiatedOwnedConstructorLeafExprV12{
						path: joinResourcePath(path, leaf.Path), typeName: leaf.TypeName,
						parameterName: param.name, parameterType: param.typeName,
						parameterPath: leaf.Path, parameterResourcePath: leaf.ResourcePath,
						parameterIndex: param.index,
					})
				}
				return true
			}
		}
		if name == "str" || ownedAllocationSliceType(name) {
			return false
		}
		info := types[name]
		if info == nil {
			return !typeContainsOwnedAllocationSlice(name, types, nil) &&
				!typeContainsIslandReleaseV2(name, types, nil)
		}
		active[name] = true
		defer delete(active, name)
		switch info.Kind {
		case TypeStruct:
			literal, direct := expr.(*frontend.StructLitExpr)
			if !direct || literal == nil {
				return false
			}
			resolved, err := resolveTypeName(&literal.Type, module, imports)
			if err != nil || resolved != name ||
				len(literal.Fields) != len(info.Fields) {
				return false
			}
			values := make(map[string]frontend.Expr, len(literal.Fields))
			for _, field := range literal.Fields {
				if field.Name == "" || values[field.Name] != nil {
					return false
				}
				if _, declared := info.FieldMap[field.Name]; !declared {
					return false
				}
				values[field.Name] = field.Value
			}
			for _, field := range info.Fields {
				child := values[field.Name]
				if child == nil || !walk(
					field.TypeName, child, joinResourcePath(path, field.Name),
				) {
					return false
				}
			}
			return true
		case TypeEnum:
			call, direct := expr.(*frontend.CallExpr)
			variant, found := enumCaseForConstructorV1(call, info)
			if !direct || !found || len(call.TypeArgs) != 0 ||
				len(call.Args) != len(variant.PayloadTypes) {
				return false
			}
			for index, payload := range variant.PayloadTypes {
				part := fmt.Sprintf("%s.%d", variant.Name, index)
				if !walk(payload, call.Args[index], joinResourcePath(path, part)) {
					return false
				}
			}
			return true
		default:
			return !semanticTypeNeedsReleaseLifecycleV1(name, types)
		}
	}
	if !walk(typeName, value, "") {
		return nil, false
	}
	return leaves, true
}

func semanticDescriptorLeafAtPathV12(
	id string,
	path string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	active map[string]bool,
) (string, bool) {
	descriptor, found := descriptors[id]
	if !found || descriptor.ID != id || active[id] {
		return "", false
	}
	if path == "" {
		return id, descriptor.Layout.Kind == releasecontract.ReleaseLayoutAllocation &&
			descriptor.Action.Kind == releasecontract.ReleaseActionAllocation &&
			len(descriptor.Children) == 0
	}
	active[id] = true
	defer delete(active, id)
	matched, leafID := 0, ""
	for _, child := range descriptor.Children {
		if child.Path == "" || child.TypeParamIndex != nil || child.Repeat != nil {
			continue
		}
		rest := ""
		if path != child.Path {
			var childPath bool
			rest, childPath = strings.CutPrefix(path, child.Path+".")
			if !childPath {
				continue
			}
		}
		candidate, exact := semanticDescriptorLeafAtPathV12(
			child.DescriptorID, rest, descriptors, active,
		)
		if exact {
			matched, leafID = matched+1, candidate
		}
	}
	return leafID, matched == 1
}

func refineInstantiatedOwnedReturnContractsV12(checked *CheckedProgram) error {
	if checked == nil || !checkedProgramUsesCanonicalReleaseV1(checked) {
		return nil
	}
	aggregateRoots, aggregateDescriptors, err := deriveSemanticAggregateDescriptorsV1(
		checked.Types,
		true,
	)
	if err != nil {
		return fmt.Errorf("semantics: derive instantiated return descriptors: %w", err)
	}
	descriptors := append([]releasecontract.ReleaseDescriptorV1(nil), aggregateDescriptors...)
	allocationRoots := make(map[string]*releasecontract.ReleaseDescriptorRefV1)
	for _, typeName := range []string{"str", "[]u8", "[]u16", "[]i32", "[]bool"} {
		if !checkedProgramTypeOccursV12(checked, typeName) {
			continue
		}
		derived, deriveErr := deriveSemanticOwnedAllocationSliceDescriptor(typeName)
		if deriveErr != nil {
			return fmt.Errorf(
				"semantics: derive instantiated %s descriptor: %w", typeName, deriveErr,
			)
		}
		allocationRoots[typeName] = cloneSemanticReleaseRef(derived.Root)
		descriptors = append(descriptors, derived.Pool.Descriptors...)
	}
	if err := mergeSemanticReleaseDescriptors(checked, descriptors); err != nil {
		return err
	}
	if err := rebindActorSendableReleasePoolV12(checked); err != nil {
		return err
	}
	descriptorsByID := semanticReleaseDescriptorsByIDV12(checked.ReleaseDescriptors)

	// Specialization can leave a direct consumed String write recorded as a
	// fresh source. Replay the closed assignment before replacing that
	// conservative source with its exact parameter provenance and descriptors.
	for index := range checked.Funcs {
		fn := checked.Funcs[index]
		sig, found := checked.FuncSigs[fn.Name]
		if !found {
			continue
		}
		candidate, exactSyntax := instantiatedInoutOwnedFieldReplaceSyntaxV12(
			fn,
			sig,
			checked.Types,
		)
		if !exactSyntax ||
			!instantiatedInoutOwnedFieldReplaceSummaryCandidateV12(sig, candidate) {
			continue
		}
		destinationRoot := aggregateRoots[candidate.destinationType]
		sourceRoot := allocationRoots[candidate.sourceType]
		if destinationRoot == nil || sourceRoot == nil ||
			destinationRoot.Kind != releasecontract.DescriptorRefConcrete ||
			sourceRoot.Kind != releasecontract.DescriptorRefConcrete {
			continue
		}
		leafID, leafExact := semanticDescriptorLeafAtPathV12(
			destinationRoot.DescriptorID,
			candidate.fieldPath,
			descriptorsByID,
			map[string]bool{},
		)
		if !leafExact || leafID != sourceRoot.DescriptorID {
			continue
		}
		refs := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		if refs[0] != nil && (refs[0].Kind != destinationRoot.Kind ||
			refs[0].DescriptorID != destinationRoot.DescriptorID) ||
			refs[1] != nil && (refs[1].Kind != sourceRoot.Kind ||
				refs[1].DescriptorID != sourceRoot.DescriptorID) {
			continue
		}
		refs[0] = cloneSemanticReleaseRef(destinationRoot)
		refs[1] = cloneSemanticReleaseRef(sourceRoot)
		sig.ParamReleaseDescriptors = refs
		sig.InoutSliceOwnerSummary = map[int]ReturnResourceSummary{
			0: {
				candidate.fieldPath: {{ParamIndex: 1}},
			},
		}
		checked.FuncSigs[fn.Name] = sig
	}

	// Bind exact payload and optional roots before validating the complete
	// proof. This repairs specialization-time descriptor omissions only.
	for index := range checked.Funcs {
		fn := checked.Funcs[index]
		sig, found := checked.FuncSigs[fn.Name]
		if !found || !instantiatedOptionalPayloadSyntaxV12(fn, sig, checked.Types) {
			continue
		}
		result := checked.Types[sig.ReturnType]
		paramIndex := optionalPayloadConsumeParamIndexV12(fn.Decl, sig, result.ElemType)
		if paramIndex < 0 {
			continue
		}
		paramRoot := semanticConcreteRootForTypeV12(
			sig.ParamTypes[paramIndex], allocationRoots, aggregateRoots,
		)
		resultRoot := aggregateRoots[sig.ReturnType]
		if paramRoot == nil || resultRoot == nil {
			continue
		}
		refs := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		refs[paramIndex] = cloneSemanticReleaseRef(paramRoot)
		sig.ParamReleaseDescriptors = refs
		sig.ReturnReleaseDescriptor = cloneSemanticReleaseRef(resultRoot)
		sig.ReturnOwnership = "owned"
		if ownedStringCarrierV7(sig.ReturnType, checked.Types) {
			sig.OwnedStringAggregateResultV7 = true
		}
		checked.FuncSigs[fn.Name] = sig
	}

	// A concrete guarded enum consume parameter can be dropped through its
	// exact aggregate descriptor. The generic template keeps no descriptor.
	for index := range checked.Funcs {
		fn := checked.Funcs[index]
		sig, found := checked.FuncSigs[fn.Name]
		if !found {
			continue
		}
		_, paramIndex, _, exactSyntax := instantiatedOwnedAggregateDropSyntaxV12(
			fn, sig, checked.Types,
		)
		if !exactSyntax {
			continue
		}
		root := aggregateRoots[sig.ParamTypes[paramIndex]]
		if root == nil {
			continue
		}
		refs := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		if refs[paramIndex] != nil &&
			(refs[paramIndex].Kind != root.Kind ||
				refs[paramIndex].DescriptorID != root.DescriptorID) {
			continue
		}
		refs[paramIndex] = cloneSemanticReleaseRef(root)
		sig.ParamReleaseDescriptors = refs
		checked.FuncSigs[fn.Name] = sig
	}

	// A direct concrete aggregate constructor can carry consumed allocation
	// leaves into its result. Bind only the parameters identified by its exact
	// specialized constructor syntax and checked return provenance.
	for index := range checked.Funcs {
		fn := checked.Funcs[index]
		sig, found := checked.FuncSigs[fn.Name]
		if !found {
			continue
		}
		sources, _, exactSyntax := instantiatedOwnedConstructorSourcesV12(
			fn, sig, checked.Types,
		)
		if !exactSyntax || sig.ReturnReleaseDescriptor == nil {
			continue
		}
		refs := cloneSemanticReleaseRefs(sig.ParamReleaseDescriptors, len(sig.ParamTypes))
		changed := false
		valid := true
		for _, source := range sources {
			root := semanticConcreteRootForTypeV12(
				sig.ParamTypes[source.parameterIndex], allocationRoots, aggregateRoots,
			)
			if root == nil || !aggregateParamCarriesReturnAuthorityV1(
				sig, source.parameterIndex,
			) {
				valid = false
				break
			}
			if refs[source.parameterIndex] != nil &&
				(refs[source.parameterIndex].Kind != root.Kind ||
					refs[source.parameterIndex].DescriptorID != root.DescriptorID) {
				valid = false
				break
			}
			if refs[source.parameterIndex] != nil {
				continue
			}
			refs[source.parameterIndex] = cloneSemanticReleaseRef(root)
			changed = true
		}
		if valid && changed {
			sig.ParamReleaseDescriptors = refs
			checked.FuncSigs[fn.Name] = sig
		}
	}

	exact := make(map[string]bool)
	for _, fn := range checked.Funcs {
		proof, proved := CheckedInstantiatedOwnedConstructorReturnV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved || proof.ReturnDescriptorID == "" || len(proof.Leaves) == 0 {
			continue
		}
		sig := checked.FuncSigs[fn.Name]
		if sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1 {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[fn.Name] = sig
		exact[fn.Name] = true
	}
	for _, fn := range checked.Funcs {
		proof, proved := CheckedOptionalPayloadReturnV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved {
			continue
		}
		sig := checked.FuncSigs[fn.Name]
		if !functionCanUseReleaseDataflowV1(
			fn.Decl, sig, checked.FuncSigs, checked.Types,
			fn.Module, fn.Imports, true, true,
		) {
			continue
		}
		if proof.ParameterDescriptorID == "" || proof.ReturnDescriptorID == "" {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[fn.Name] = sig
		exact[fn.Name] = true
	}
	for _, fn := range checked.Funcs {
		proof, proved := CheckedInstantiatedOwnedAggregateDropV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved || proof.ParameterDescriptorID == "" {
			continue
		}
		sig := checked.FuncSigs[fn.Name]
		if !functionCanUseReleaseDataflowV1(
			fn.Decl, sig, checked.FuncSigs, checked.Types,
			fn.Module, fn.Imports, true, true,
		) {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[fn.Name] = sig
		exact[fn.Name] = true
	}
	for _, fn := range checked.Funcs {
		proof, proved := CheckedInstantiatedEnumCollectionSingletonV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved || proof.ParameterDescriptorID == "" ||
			proof.ElementDescriptorID == "" || proof.ReturnDescriptorID == "" {
			continue
		}
		sig := checked.FuncSigs[fn.Name]
		if !functionCanUseReleaseDataflowV1(
			fn.Decl, sig, checked.FuncSigs, checked.Types,
			fn.Module, fn.Imports, true, true,
		) {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[fn.Name] = sig
		exact[fn.Name] = true
	}
	for _, fn := range checked.Funcs {
		proof, proved := CheckedInstantiatedInoutOwnedFieldReplaceV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved || proof.DestinationDescriptorID == "" ||
			proof.SourceDescriptorID == "" {
			continue
		}
		sig := checked.FuncSigs[fn.Name]
		if sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedAggregateTransferV1 {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[fn.Name] = sig
		exact[fn.Name] = true
	}
	refineInstantiatedOwnedCallersV12(checked, exact)
	return nil
}

func instantiatedOptionalPayloadSyntaxV12(
	fn CheckedFunc,
	sig FuncSig,
	types map[string]*TypeInfo,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil ||
		fn.Async || sig.Async || sig.Generic || len(fn.Decl.TypeParams) != 0 ||
		fn.ThrowsType != "" || sig.ThrowsType != "" || !sig.ReleaseContractLocal ||
		sig.ReturnOwnership == "borrow" ||
		(sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return false
	}
	result := types[sig.ReturnType]
	if result == nil || result.Kind != TypeOptional || result.ElemType == "" {
		return false
	}
	paramIndex := optionalPayloadConsumeParamIndexV12(fn.Decl, sig, result.ElemType)
	if paramIndex < 0 {
		return false
	}
	_, exact := optionalPayloadReturnSyntaxV12(fn.Decl, fn.Decl.Params[paramIndex].Name)
	return exact
}

func optionalPayloadConsumeParamIndexV12(
	fn *frontend.FuncDecl,
	sig FuncSig,
	payloadType string,
) int {
	if fn == nil || len(fn.Params) != len(sig.ParamTypes) ||
		len(fn.Params) != len(sig.ParamOwnership) {
		return -1
	}
	selected := -1
	for index, param := range fn.Params {
		if sig.ParamTypes[index] != payloadType || param.Ownership != "consume" ||
			semanticNormalizeOwnership(sig.ParamOwnership[index]) != "consume" {
			continue
		}
		if selected >= 0 {
			return -1
		}
		selected = index
	}
	return selected
}

func optionalPayloadReturnSyntaxV12(
	fn *frontend.FuncDecl,
	param string,
) ([]frontend.Position, bool) {
	if fn == nil || param == "" {
		return nil, false
	}
	if len(fn.Body) == 1 {
		ret, ok := fn.Body[0].(*frontend.ReturnStmt)
		value, direct := retValueIdentV12(ret)
		if ok && direct && value == param {
			return []frontend.Position{ret.At}, true
		}
		return nil, false
	}
	if len(fn.Body) != 3 {
		return nil, false
	}
	branch, branchOK := fn.Body[0].(*frontend.IfStmt)
	drop, dropOK := fn.Body[1].(*frontend.DropStmt)
	absent, absentOK := fn.Body[2].(*frontend.ReturnStmt)
	if !branchOK || !dropOK || !absentOK || len(branch.Then) != 1 || len(branch.Else) != 0 {
		return nil, false
	}
	kept, keptOK := branch.Then[0].(*frontend.ReturnStmt)
	keptName, keptDirect := retValueIdentV12(kept)
	dropped, droppedDirect := drop.Value.(*frontend.IdentExpr)
	_, none := absent.Value.(*frontend.NoneLitExpr)
	condition, conditionDirect := branch.Cond.(*frontend.IdentExpr)
	if !keptOK || !keptDirect || keptName != param || !droppedDirect ||
		dropped.Name != param || !none || !conditionDirect || condition.Name == param {
		return nil, false
	}
	return []frontend.Position{kept.At}, true
}

func retValueIdentV12(ret *frontend.ReturnStmt) (string, bool) {
	if ret == nil {
		return "", false
	}
	value, ok := ret.Value.(*frontend.IdentExpr)
	return value.Name, ok && value.Name != ""
}

func instantiatedDirectOwnedReturnV12(fn CheckedFunc, sig FuncSig) bool {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil ||
		fn.Async || sig.Async || sig.Generic || len(fn.Decl.TypeParams) != 0 ||
		fn.ThrowsType != "" || sig.ThrowsType != "" || !sig.ReleaseContractLocal ||
		sig.ReturnOwnership == "borrow" || len(fn.Decl.Body) != 1 ||
		(sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1) ||
		len(fn.Decl.Params) != len(sig.ParamTypes) ||
		len(sig.ParamTypes) != len(sig.ParamOwnership) {
		return false
	}
	_, returned := fn.Decl.Body[0].(*frontend.ReturnStmt)
	return returned
}

func semanticConcreteRootForTypeV12(
	typeName string,
	allocations map[string]*releasecontract.ReleaseDescriptorRefV1,
	aggregates map[string]*releasecontract.ReleaseDescriptorRefV1,
) *releasecontract.ReleaseDescriptorRefV1 {
	if root := allocations[typeName]; root != nil {
		return root
	}
	return aggregates[typeName]
}

func semanticReleaseDescriptorsByIDV12(
	descriptors []releasecontract.ReleaseDescriptorV1,
) map[string]releasecontract.ReleaseDescriptorV1 {
	result := make(map[string]releasecontract.ReleaseDescriptorV1, len(descriptors))
	for _, descriptor := range descriptors {
		if descriptor.ID != "" {
			result[descriptor.ID] = descriptor
		}
	}
	return result
}

func semanticDescriptorContainsV12(
	root string,
	want string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	active map[string]bool,
) bool {
	if root == want {
		return true
	}
	if root == "" || active[root] {
		return false
	}
	descriptor, found := descriptors[root]
	if !found {
		return false
	}
	active[root] = true
	defer delete(active, root)
	for _, child := range descriptor.Children {
		if child.TypeParamIndex == nil && semanticDescriptorContainsV12(
			child.DescriptorID, want, descriptors, active,
		) {
			return true
		}
	}
	return false
}

func checkedProgramTypeOccursV12(checked *CheckedProgram, typeName string) bool {
	for _, sig := range checked.FuncSigs {
		if sig.ReturnType == typeName || sig.ThrowsType == typeName {
			return true
		}
		for _, param := range sig.ParamTypes {
			if param == typeName {
				return true
			}
		}
	}
	for _, fn := range checked.Funcs {
		for _, local := range fn.Locals {
			if local.TypeName == typeName {
				return true
			}
		}
	}
	return false
}

func refineInstantiatedOwnedCallersV12(
	checked *CheckedProgram,
	exact map[string]bool,
) {
	if checked == nil || len(exact) == 0 {
		return
	}
	for _, caller := range checked.Funcs {
		sig, found := checked.FuncSigs[caller.Name]
		if !found || !caller.ExplicitMemoryRuntimeV2 || caller.Decl == nil ||
			caller.Async || caller.ThrowsType != "" || caller.Decl.Closure ||
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1 {
			continue
		}
		hasExactCall := false
		_, _ = rewriteGlobalNodesV7(caller.Decl.Body, func(raw any) (any, error) {
			call, ok := raw.(*frontend.CallExpr)
			if !ok {
				return raw, nil
			}
			name, err := resolveCheckedCallName(
				call.Name, checked.FuncSigs, caller.Module, caller.Imports, call.At,
			)
			if err == nil && exact[name] {
				hasExactCall = true
			}
			return raw, nil
		})
		if !hasExactCall {
			continue
		}
		dataflow := functionCanUseReleaseDataflowV1(
			caller.Decl, sig, checked.FuncSigs, checked.Types,
			caller.Module, caller.Imports, true, true,
		)
		if !dataflow && !instantiatedOwnedConstructorMatchCallerV12(caller, checked, exact) {
			continue
		}
		sig.ReleaseLifecycleUnsupported = ""
		checked.FuncSigs[caller.Name] = sig
	}
}

func instantiatedOwnedConstructorMatchCallerV12(
	caller CheckedFunc,
	checked *CheckedProgram,
	exact map[string]bool,
) bool {
	if checked == nil || caller.Decl == nil || !caller.ExplicitMemoryRuntimeV2 ||
		!caller.CanonicalAggregateReleaseV1 || caller.Async || caller.ThrowsType != "" ||
		caller.Decl.Closure || len(caller.Decl.Body) != 3 {
		return false
	}
	callerSig, found := checked.FuncSigs[caller.Name]
	if !found || semanticTypeNeedsReleaseLifecycleV1(callerSig.ReturnType, checked.Types) {
		return false
	}
	for _, typeName := range callerSig.ParamTypes {
		if semanticTypeNeedsReleaseLifecycleV1(typeName, checked.Types) {
			return false
		}
	}
	source, sourceOK := caller.Decl.Body[0].(*frontend.LetStmt)
	result, resultOK := caller.Decl.Body[1].(*frontend.LetStmt)
	match, matchOK := caller.Decl.Body[2].(*frontend.MatchStmt)
	call, callOK := result.Value.(*frontend.CallExpr)
	if !sourceOK || source == nil || source.Mutable || source.Const ||
		!resultOK || result == nil || result.Mutable || result.Const ||
		!matchOK || match == nil || !callOK || call == nil {
		return false
	}
	calleeName, err := resolveCheckedCallName(
		call.Name, checked.FuncSigs, caller.Module, caller.Imports, call.At,
	)
	if err != nil || !exact[calleeName] {
		return false
	}
	callee, matches := CheckedFunc{}, 0
	for _, candidate := range checked.Funcs {
		if candidate.Name == calleeName {
			callee, matches = candidate, matches+1
		}
	}
	proof, proved := CheckedInstantiatedOwnedConstructorReturnV12(
		callee, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	)
	if matches != 1 || !proved || len(proof.Leaves) != 1 || len(call.Args) != 1 {
		return false
	}
	leaf := proof.Leaves[0]
	arg, directArg := call.Args[0].(*frontend.IdentExpr)
	sourceType, sourceTypeErr := resolveTypeName(&source.Type, caller.Module, caller.Imports)
	resultType, resultTypeErr := resolveTypeName(&result.Type, caller.Module, caller.Imports)
	if !directArg || arg == nil || arg.Name != source.Name || leaf.ParameterIndex != 0 ||
		leaf.ParameterPath == "" || sourceTypeErr != nil || resultTypeErr != nil ||
		sourceType != leaf.ParameterType || resultType != proof.ReturnType {
		return false
	}
	prefix, nested := strings.CutSuffix(proof.Leaves[0].ReturnPath, "."+leaf.ParameterPath)
	matchPath, pathOK := canonicalOwnershipAccessPath(match.Value)
	if !nested || prefix == "" || !pathOK || matchPath != result.Name+"."+prefix {
		return false
	}
	caseName, payloadText, payloadPath := strings.Cut(leaf.ParameterPath, ".")
	payloadIndex, payloadErr := strconv.Atoi(payloadText)
	enumInfo := checked.Types[leaf.ParameterType]
	sourceCall, directSource := source.Value.(*frontend.CallExpr)
	activeCase, activeCaseOK := enumCaseForConstructorV1(sourceCall, enumInfo)
	if !payloadPath || payloadErr != nil || payloadIndex < 0 || enumInfo == nil ||
		enumInfo.Kind != TypeEnum || !directSource || !activeCaseOK ||
		activeCase.Name != caseName || payloadIndex >= len(activeCase.PayloadTypes) ||
		activeCase.PayloadTypes[payloadIndex] != leaf.TypeName {
		return false
	}
	seenCases := map[string]bool{}
	for index := range match.Cases {
		arm := &match.Cases[index]
		if arm.Default || arm.Guard != nil || len(arm.Body) != 1 {
			return false
		}
		if _, returned := arm.Body[0].(*frontend.ReturnStmt); !returned {
			return false
		}
		patternType, patternCase, patterned := matchCasePatternEnumCaseV1(
			arm.Pattern, checked.Types, caller.Module, caller.Imports,
		)
		variant, exists := enumInfo.CaseMap[patternCase]
		if !patterned || !exists || seenCases[variant.Name] ||
			patternType != leaf.ParameterType {
			return false
		}
		seenCases[variant.Name] = true
		fact := caller.SumPayloadMatchMovesV3[arm]
		if variant.Name != caseName {
			if fact != nil || len(variant.PayloadTypes) != 0 {
				return false
			}
			continue
		}
		pattern, patterned := arm.Pattern.(*frontend.EnumCasePatternExpr)
		if fact == nil || fact.Scrutinee != matchPath || fact.PartiallyConsumed ||
			fact.WholeRootClaim || fact.ActiveLeafCount != 1 ||
			!patterned || pattern == nil ||
			pattern.EnumOrdinal != variant.Ordinal ||
			len(fact.BinderLeaves) != 1 || payloadIndex >= len(pattern.Bindings) ||
			fact.BinderLeaves[pattern.Bindings[payloadIndex]] !=
				matchPath+"."+leaf.ParameterPath {
			return false
		}
	}
	return len(seenCases) == len(enumInfo.EnumCases)
}

// rebindActorSendableReleasePoolV12 re-finalizes the Actor Sendable registry
// and every bound Actor state descriptor after the instantiated descriptor
// merge grew the release pool. Descriptor ids are content addressed, so the
// registry rows stay valid; only the pool and registry digests move. The
// registry is validated against the complete new pool before it is bound.
func rebindActorSendableReleasePoolV12(checked *CheckedProgram) error {
	registry := checked.ActorSendableRegistry
	if registry.Schema == "" {
		return nil
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(checked.ReleaseDescriptors)
	if err != nil {
		return fmt.Errorf("semantics: finalize instantiated Actor Sendable release pool: %w", err)
	}
	if registry.ReleasePoolDigest == pool.Digest {
		return nil
	}
	if err := semanticsmodel.ValidateActorSendableRegistryV1(registry); err != nil {
		return fmt.Errorf("semantics: revalidate Actor Sendable registry: %w", err)
	}
	rebound, err := semanticsmodel.FinalizeActorSendableRegistryV1(
		registry.Types, pool.Digest,
	)
	if err != nil {
		return fmt.Errorf("semantics: re-finalize Actor Sendable registry: %w", err)
	}
	if err := semanticsmodel.ValidateActorSendableRegistryWithPoolV1(
		rebound, pool,
	); err != nil {
		return fmt.Errorf("semantics: validate Actor Sendable release binding: %w", err)
	}
	boundByDigest := make(map[string]*ActorStateDescriptorV1)
	for index := range checked.Funcs {
		state := checked.Funcs[index].ActorStateDescriptor
		if state == nil {
			continue
		}
		if state.ReleasePoolDigest != registry.ReleasePoolDigest ||
			state.SendableRegistryDigest != registry.Digest {
			return fmt.Errorf(
				"semantics: Actor state descriptor for %s is not bound to the registry",
				state.Actor,
			)
		}
		bound := boundByDigest[state.Digest]
		if bound == nil {
			value, err := semanticsmodel.BindActorStateDescriptorV1(
				*state, state.ReleaseDescriptorID, pool.Digest, rebound.Digest,
			)
			if err != nil {
				return fmt.Errorf(
					"semantics: rebind Actor state descriptor for %s: %w", state.Actor, err,
				)
			}
			bound = &value
			boundByDigest[state.Digest] = bound
		}
		checked.Funcs[index].ActorStateDescriptor =
			semanticsmodel.CloneActorStateDescriptorV1(bound)
		name := checked.Funcs[index].Name
		sig, found := checked.FuncSigs[name]
		if !found {
			return fmt.Errorf("semantics: Actor state method %s has no signature", name)
		}
		sig.ActorStateDescriptor = semanticsmodel.CloneActorStateDescriptorV1(bound)
		checked.FuncSigs[name] = sig
	}
	checked.ActorSendableRegistry = rebound
	return nil
}
