package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// InstantiatedOwnedAggregateDropLeafV12 identifies one guarded allocation
// leaf that a concrete consume parameter drops.
type InstantiatedOwnedAggregateDropLeafV12 struct {
	Path         string
	TypeName     string
	OwnerPath    string
	DescriptorID string
}

// InstantiatedOwnedAggregateDropProofV12 authenticates one concrete consume
// parameter, its exact guarded descriptor, and its whole-root drop.
type InstantiatedOwnedAggregateDropProofV12 struct {
	ParameterName         string
	ParameterType         string
	ParameterIndex        int
	ParameterDescriptorID string
	DropPosition          frontend.Position
	Leaves                []InstantiatedOwnedAggregateDropLeafV12
}

func checkInstantiatedOwnedAggregateParamDropV12(
	stmt *frontend.DropStmt,
	typeName string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	state *regionState,
	analysis *functionAnalysisState,
) (bool, error) {
	if stmt == nil || state == nil || analysis == nil ||
		!state.explicitMemoryRuntimeV2 || !state.canonicalAggregateReleaseV1 {
		return false, nil
	}
	value, named := stmt.Value.(*frontend.IdentExpr)
	sig, found := funcs[analysis.currentFuncName]
	info := types[typeName]
	if !named || value.Name == "" || !found || sig.Generic || sig.Async ||
		len(sig.ParamNames) != 1 || len(sig.ParamTypes) != 1 ||
		len(sig.ParamOwnership) != 1 || sig.ParamNames[0] != value.Name ||
		sig.ParamTypes[0] != typeName ||
		semanticNormalizeOwnership(sig.ParamOwnership[0]) != "consume" ||
		info == nil || info.Kind != TypeEnum || info.RuntimeOwned {
		return false, nil
	}
	if len(state.paramNames) != 1 || len(state.paramOwnership) != 1 ||
		state.paramNames[0] != value.Name ||
		semanticNormalizeOwnership(state.paramOwnership[0]) != "consume" {
		return false, nil
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported || len(leaves) == 0 {
		return false, nil
	}
	seen := map[string]bool{}
	for _, leaf := range leaves {
		if leaf.Path == "" || seen[leaf.Path] || len(leaf.Guards) == 0 ||
			(leaf.TypeName != "str" && !ownedAllocationSliceType(leaf.TypeName)) {
			return false, nil
		}
		seen[leaf.Path] = true
		owner := joinResourcePath(value.Name, leaf.Path)
		if err := state.checkNotConsumed(owner, stmt.At); err != nil {
			return true, err
		}
	}
	if err := state.checkNotConsumed(value.Name, stmt.At); err != nil {
		return true, err
	}
	if err := state.checkNoConsumedDescendants(value.Name, stmt.At); err != nil {
		return true, err
	}
	for _, leaf := range leaves {
		owner := joinResourcePath(value.Name, leaf.Path)
		markConsumedResourceValue(
			owner, leaf.TypeName, types, state, stmt.At,
		)
		delete(state.ownedAllocationSlices, owner)
	}
	markConsumedResourceValue(value.Name, typeName, types, state, stmt.At)
	stmt.OwnerPath = value.Name
	state.recordAggregateDropOwners(stmt, []string{})
	return true, state.checkPendingDeferCaptures(stmt.At)
}

// CheckedInstantiatedOwnedAggregateDropV12 validates the final checked
// function. The earlier body hook records candidates but grants no release
// contract by itself.
func CheckedInstantiatedOwnedAggregateDropV12(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (InstantiatedOwnedAggregateDropProofV12, bool) {
	proof := InstantiatedOwnedAggregateDropProofV12{}
	sig, found := funcs[fn.Name]
	if !found {
		return proof, false
	}
	drop, parameterIndex, leaves, exact := instantiatedOwnedAggregateDropSyntaxV12(
		fn, sig, types,
	)
	if !exact || len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
		return proof, false
	}
	ref := sig.ParamReleaseDescriptors[parameterIndex]
	if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
		ref.DescriptorID == "" {
		return proof, false
	}
	byID := semanticReleaseDescriptorsByIDV12(descriptors)
	proof = InstantiatedOwnedAggregateDropProofV12{
		ParameterName:         fn.Decl.Params[parameterIndex].Name,
		ParameterType:         sig.ParamTypes[parameterIndex],
		ParameterIndex:        parameterIndex,
		ParameterDescriptorID: ref.DescriptorID,
		DropPosition:          drop.At,
	}
	for _, leaf := range leaves {
		descriptorID, descriptorExact := semanticDescriptorLeafAtPathV12(
			ref.DescriptorID, leaf.Path, byID, map[string]bool{},
		)
		derived, err := deriveSemanticOwnedAllocationSliceDescriptor(leaf.TypeName)
		if !descriptorExact || err != nil || derived.Root == nil ||
			derived.Root.Kind != releasecontract.DescriptorRefConcrete ||
			derived.Root.DescriptorID != descriptorID {
			return InstantiatedOwnedAggregateDropProofV12{}, false
		}
		proof.Leaves = append(proof.Leaves, InstantiatedOwnedAggregateDropLeafV12{
			Path:         leaf.Path,
			TypeName:     leaf.TypeName,
			OwnerPath:    joinResourcePath(proof.ParameterName, leaf.Path),
			DescriptorID: descriptorID,
		})
	}
	return proof, len(proof.Leaves) != 0
}

func instantiatedOwnedAggregateDropSyntaxV12(
	fn CheckedFunc,
	sig FuncSig,
	types map[string]*TypeInfo,
) (*frontend.DropStmt, int, []OwnedGuardedReleaseLeafV2, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 ||
		fn.Decl == nil || fn.Async || sig.Async || sig.Generic ||
		len(fn.Decl.TypeParams) != 0 || fn.ThrowsType != "" || sig.ThrowsType != "" ||
		!sig.ReleaseContractLocal || sig.ReturnOwnership == "borrow" ||
		len(fn.Decl.Params) != 1 || len(sig.ParamTypes) != 1 ||
		len(sig.ParamOwnership) != 1 || len(fn.Decl.Body) != 2 ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) {
		return nil, -1, nil, false
	}
	drop, dropped := fn.Decl.Body[0].(*frontend.DropStmt)
	ret, returned := fn.Decl.Body[1].(*frontend.ReturnStmt)
	if !dropped || drop == nil || !returned || ret == nil {
		return nil, -1, nil, false
	}
	value, named := drop.Value.(*frontend.IdentExpr)
	number, constant := ret.Value.(*frontend.NumberExpr)
	if !named || value == nil || !constant || number == nil {
		return nil, -1, nil, false
	}
	zero, integer := number.Int32Value()
	param := fn.Decl.Params[0]
	info := types[sig.ParamTypes[0]]
	if value.Name == "" || !integer || zero != 0 || param.Name != value.Name ||
		param.Ownership != "consume" ||
		semanticNormalizeOwnership(sig.ParamOwnership[0]) != "consume" ||
		info == nil || info.Kind != TypeEnum || info.RuntimeOwned {
		return nil, -1, nil, false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(sig.ParamTypes[0], types)
	owners, recorded := fn.AggregateDropOwners[drop]
	if !supported || len(leaves) == 0 || !recorded || owners == nil || len(owners) != 0 {
		return nil, -1, nil, false
	}
	seen := map[string]bool{}
	for _, leaf := range leaves {
		if leaf.Path == "" || seen[leaf.Path] || len(leaf.Guards) == 0 ||
			(leaf.TypeName != "str" && !ownedAllocationSliceType(leaf.TypeName)) {
			return nil, -1, nil, false
		}
		seen[leaf.Path] = true
	}
	return drop, 0, leaves, true
}
