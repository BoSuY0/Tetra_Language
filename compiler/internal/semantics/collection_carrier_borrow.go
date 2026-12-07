package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A direct read can lend a flat record from a borrowed parameter's original backing.
func borrowedManagedElement(index *frontend.IndexExpr, locals map[string]LocalInfo,
	types map[string]*TypeInfo, state *regionState,
) (owner string, regionID int, elem string, proved bool) {
	if state == nil || !state.explicitMemoryRuntimeV2 || state.collectionTakeExprs[index] {
		return "", regionNone, "", false
	}
	path, named := aggregateCollectionBirthPathV1(index.Base)
	root, field, projected := strings.Cut(path, ".")
	if !named {
		return "", regionNone, "", false
	}
	local, found := locals[root]
	regionID, scoped := state.regionVars[root]
	borrowedRoot, lender := state.borrowedParamOwner(regionID)
	if !found || local.ActorField || !scoped || !lender || borrowedRoot != root {
		return "", regionNone, "", false
	}
	backing := local.TypeName
	if projected {
		storage, known := managedBackingRecordField(backing, types)
		if !known || field != storage.Name {
			return "", regionNone, "", false
		}
		backing = storage.TypeName
	}
	element, supported := lendingCollectionElement(backing, types)
	if !supported {
		return "", regionNone, "", false
	}
	owner, matched := state.ownedRegionSliceOwner(path)
	param, sourcePath, parameter := state.ownedRegionSliceOwnerParamSource(owner)
	if !matched || !parameter || param < 0 || param >= len(state.paramNames) ||
		state.paramNames[param] != root || sourcePath != field {
		return "", regionNone, "", false
	}
	return owner, regionID, element, true
}

func lendingCollectionElement(backing string, types map[string]*TypeInfo) (string, bool) {
	if _, managed := CollectionRecordWidth(backing, types); !managed {
		return "", false
	}
	elem := types[backing].ElemType
	return elem, !typeMayContainPtr(elem, types) && !typeContainsResourceHandle(elem, types)
}

// ManagedBackingBorrowedElement identifies an optional result whose leaves
// all borrow the same checked backing. The result carries no release token.
func ManagedBackingBorrowedElement(sig FuncSig, types map[string]*TypeInfo) bool {
	_, ok := managedBackingBorrowSource(sig, types)
	return ok
}

func rejectIndirectManagedElementBorrow(call *frontend.CallExpr, result, ownership string,
	params, paramOwnership []string, types map[string]*TypeInfo, state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || ownership != "borrow" {
		return nil
	}
	optional := types[result]
	if optional == nil || optional.Kind != TypeOptional {
		return nil
	}
	for i, param := range params {
		if semanticStringAt(paramOwnership, i) != "borrow" {
			continue
		}
		if field, known := managedBackingRecordField(param, types); known {
			param = field.TypeName
		}
		if elem, known := lendingCollectionElement(param, types); known && elem == optional.ElemType {
			return lifetimeDiagnosticf(call.At,
				"call the collection element borrower directly so its backing can be checked")
		}
	}
	return nil
}

func managedBackingBorrowSource(
	sig FuncSig, types map[string]*TypeInfo,
) (ResourceProvenance, bool) {
	refused := ResourceProvenance{}
	result := types[sig.ReturnType]
	if result == nil || result.Kind != TypeOptional || sig.ReturnOwnership != "borrow" ||
		sig.ReturnReleaseDescriptor != nil || sig.ReleaseLifecycleUnsupported != "" ||
		!sig.ReleaseContractLocal || sig.Async || sig.Generic || sig.Extern != "" ||
		sig.ThrowsType != "" || sig.ExportSymbol != "" || sig.TouchesMutableGlobals {
		return refused, false
	}
	leaves := ownedRegionSliceLeafPaths(sig.ReturnType, types, "", map[string]bool{})
	if len(leaves) == 0 || len(sig.ReturnOwnerSummary) != len(leaves) {
		return refused, false
	}
	owners := sig.ReturnOwnerSummary[leaves[0]]
	if len(owners) != 1 {
		return refused, false
	}
	origin := owners[0]
	i := origin.ParamIndex
	if i < 0 || i >= len(sig.ParamTypes) || semanticStringAt(sig.ParamOwnership, i) != "borrow" {
		return refused, false
	}
	backing := sig.ParamTypes[i]
	if origin.ParamPath != "" {
		field, ok := managedBackingRecordField(backing, types)
		if !ok || field.Name != origin.ParamPath {
			return refused, false
		}
		backing = field.TypeName
	}
	if elem, supported := lendingCollectionElement(backing, types); !supported ||
		elem != result.ElemType {
		return refused, false
	}
	for _, leaf := range leaves {
		own := sig.ReturnOwnerSummary[leaf]
		if len(own) != 1 || own[0] != origin {
			return refused, false
		}
		if region, found := sig.ReturnRegionSummary[leaf]; !found || region != i {
			return refused, false
		}
	}
	return origin, true
}

// CheckedManagedBackingRead matches the physical read to the published loan.
func CheckedManagedBackingRead(
	fn CheckedFunc, sig FuncSig, index *frontend.IndexExpr, types map[string]*TypeInfo,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 || fn.Decl == nil || index == nil {
		return false
	}
	source, known := managedBackingBorrowSource(sig, types)
	if !known || source.ParamIndex >= len(fn.Decl.Params) {
		return false
	}
	path, named := aggregateCollectionBirthPathV1(index.Base)
	param := fn.Decl.Params[source.ParamIndex]
	return named && param.Ownership == "borrow" &&
		path == joinResourcePath(param.Name, source.ParamPath)
}

func (s *regionState) bindManagedElementLoan(owner string) int {
	for region := range s.managedElementLoanRegions {
		if s.borrowedParamRegion[region] == owner {
			return region
		}
	}
	region := s.bindExplicitBorrow(owner)
	if s.managedElementLoanRegions == nil {
		s.managedElementLoanRegions = map[int]bool{}
	}
	s.managedElementLoanRegions[region] = true
	return region
}

func managedElementLoanRegion(call *frontend.CallExpr, sig FuncSig, argRegions []int,
	types map[string]*TypeInfo, state *regionState,
) (int, bool, error) {
	if state == nil || !state.explicitMemoryRuntimeV2 {
		return regionNone, false, nil
	}
	source, known := managedBackingBorrowSource(sig, types)
	if !known || source.ParamIndex >= len(call.Args) || source.ParamIndex >= len(argRegions) {
		return regionNone, false, nil
	}
	arg := call.Args[source.ParamIndex]
	region := argRegions[source.ParamIndex]
	if _, proved := state.paramRegionIndex[region]; proved {
		if _, borrowed := state.borrowedParamOwner(region); borrowed {
			return region, true, nil
		}
	}
	if state.managedElementBinding != call {
		return regionNone, true, lifetimeDiagnosticf(call.At,
			"bind a collection element borrow to a let or if let before using it")
	}
	if path, named := resourcePathForExpr(arg); named {
		path = joinResourcePath(path, source.ParamPath)
		if state.ownedAllocationSlices[path] || state.aggregateCollectionBirthPathsV1[path] {
			return state.bindManagedElementLoan(path), true, nil
		}
	}
	return regionNone, true, lifetimeDiagnosticf(arg.Pos(),
		"collection element borrow requires a named backing owner or a borrow parameter")
}

func managedElementBindingExpr(stmt frontend.Stmt) frontend.Expr {
	// A local loan must have a lexical binding before code can use it.
	// In particular, it cannot outlive evaluation of another call argument.
	switch binding := stmt.(type) {
	case *frontend.LetStmt:
		if !binding.Mutable {
			return binding.Value
		}
	case *frontend.IfLetStmt:
		return binding.Value
	}
	return nil
}

func checkManagedElementLoanArgument(
	arg frontend.Expr, ownership, argType string, types map[string]*TypeInfo, state *regionState,
) error {
	if ownership == "consume" || ownership == "inout" {
		return checkManagedElementLoanMutation(arg, state)
	}
	if ownership != "borrow" {
		return checkManagedElementLoanMove(arg, argType, types, state)
	}
	return nil
}

func checkManagedElementLoanMove(
	expr frontend.Expr, typeName string, types map[string]*TypeInfo, state *regionState,
) error {
	if state == nil || len(state.managedElementLoanRegions) == 0 {
		return nil
	}
	if _, named := resourcePathForExpr(expr); !named {
		return nil
	}
	if _, managed := CollectionRecordWidth(typeName, types); !managed {
		if _, carrier := ManagedBackingField(typeName, types); !carrier {
			return nil
		}
	}
	return checkManagedElementLoanMutation(expr, state)
}

func checkManagedElementLoanMutation(expr frontend.Expr, state *regionState) error {
	if state == nil || len(state.managedElementLoanRegions) == 0 {
		return nil
	}
	path, named := managedElementMutationPath(expr)
	if !named {
		return nil
	}
	for probe := path; probe != ""; probe = ownershipPathParent(probe) {
		if state.managedElementLoanRegions[state.regionVars[probe]] {
			return lifetimeDiagnosticf(expr.Pos(), "cannot modify through collection borrow '%s'", path)
		}
	}
	if owner, alias := state.ownershipAliasSource(path); alias {
		path = owner
	}
	var conflict string
	for local, region := range state.regionVars {
		owner := state.borrowedParamRegion[region]
		if !state.managedElementLoanRegions[region] ||
			!ownershipAccessPathsAlias(owner, path) && !state.resourcePathsAlias(owner, path) {
			continue
		}
		root, _, _ := strings.Cut(local, ".")
		if !state.localNameActive(root) {
			continue
		}
		if _, _, _, _, consumed := state.consumedPath(local); !consumed &&
			(conflict == "" || root < conflict) {
			conflict = root
		}
	}
	if conflict != "" {
		return lifetimeDiagnosticf(expr.Pos(),
			"cannot modify '%s' while '%s' borrows a collection element from it", path, conflict)
	}
	return nil
}

func managedElementMutationPath(expr frontend.Expr) (string, bool) {
	if path, named := resourcePathForExpr(expr); named {
		return path, true
	}
	switch value := expr.(type) {
	case *frontend.IndexExpr:
		return managedElementMutationPath(value.Base)
	case *frontend.FieldAccessExpr:
		return managedElementMutationPath(value.Base)
	}
	return "", false
}
