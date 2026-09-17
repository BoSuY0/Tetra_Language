package semantics

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

func rejectFunctionTypedAggregateAllocationConsumeV1(
	expr frontend.Expr, typeName string, types map[string]*TypeInfo,
) error {
	if _, supported, err := aggregateAllocationReleaseV1(typeName, types); err != nil {
		return err
	} else if supported {
		return ownershipDiagnosticf(expr.Pos(),
			"aggregate consume requires authenticated function-type release ABI")
	}
	return nil
}

// Only a consume declaration establishes incoming cleanup responsibility.
// Imported declarations must already carry the exact authenticated contract.
func actorConsumeReleaseRootV1(
	sig FuncSig, index int, types map[string]*TypeInfo,
) (*releasecontract.ReleaseDescriptorRefV1, error) {
	if index < 0 || index >= len(sig.ParamTypes) ||
		releaseOwnershipAt(sig.ParamOwnership, index) != "consume" {
		return nil, nil
	}
	derived, supported, err := aggregateAllocationReleaseV1(sig.ParamTypes[index], types)
	if err != nil || !supported {
		return nil, err
	}
	var actual *releasecontract.ReleaseDescriptorRefV1
	if index < len(sig.ParamReleaseDescriptors) {
		actual = sig.ParamReleaseDescriptors[index]
	}
	if actual == nil && sig.ReleaseContractLocal {
		return cloneSemanticReleaseRef(derived.Root), nil
	}
	if actual == nil || !reflect.DeepEqual(actual, derived.Root) {
		return nil, fmt.Errorf(
			"ACTV1014: aggregate consume parameter %d lacks a canonical release contract",
			index+1,
		)
	}
	return cloneSemanticReleaseRef(actual), nil
}

func initActorConsumeAllocationParamsV1(
	params []frontend.ParamDecl, sig FuncSig, types map[string]*TypeInfo, state *regionState,
) error {
	for i, param := range params {
		root, err := actorConsumeReleaseRootV1(sig, i, types)
		if err != nil {
			return err
		}
		if root == nil {
			continue
		}
		for _, leaf := range allocationLeafPaths(sig.ParamTypes[i], types, "", map[string]bool{}) {
			state.ownedAllocationSlices[joinResourcePath(param.Name, leaf)] = true
		}
	}
	return nil
}

func requireActorConsumeAllocationV1(
	expr frontend.Expr, sig FuncSig, index int,
	funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string, state *regionState,
) error {
	root, err := actorConsumeReleaseRootV1(sig, index, types)
	if err != nil || root == nil {
		return err
	}
	if path, named := resourcePathForExpr(expr); named {
		// A rebind can give the aggregate a fresh root while one leaf still
		// names a consumed allocation. Authenticate every descriptor leaf.
		for _, leaf := range allocationLeafPaths(sig.ParamTypes[index], types, "", map[string]bool{}) {
			if err := state.checkNotConsumed(joinResourcePath(path, leaf), expr.Pos()); err != nil {
				return err
			}
		}
	}
	if !actorResultAllocationReturnProvenV1(
		expr, sig.ParamTypes[index], funcs, types, module, imports, state,
	) {
		return ownershipDiagnosticf(expr.Pos(),
			"aggregate consume parameter requires owned allocation authority")
	}
	return nil
}

func populateActorConsumeReleaseV1(
	sig *FuncSig, types map[string]*TypeInfo,
) ([]releasecontract.ReleaseDescriptorV1, error) {
	var pool []releasecontract.ReleaseDescriptorV1
	for i := range sig.ParamTypes {
		root, err := actorConsumeReleaseRootV1(*sig, i, types)
		if err != nil {
			return nil, err
		}
		if root == nil {
			continue
		}
		if len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) {
			sig.ParamReleaseDescriptors = cloneSemanticReleaseRefs(
				sig.ParamReleaseDescriptors, len(sig.ParamTypes),
			)
		}
		sig.ParamReleaseDescriptors[i] = root
		derived, _, err := aggregateAllocationReleaseV1(sig.ParamTypes[i], types)
		if err != nil {
			return nil, err
		}
		pool = append(pool, derived.Pool.Descriptors...)
	}
	return pool, nil
}
