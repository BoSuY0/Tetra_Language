package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// RuntimeCallbackConsumeFactV12 identifies the only runtime-selected callback
// transfer admitted by this lane. The callback consumes one flat aggregate
// parameter and returns a scalar. The caller passes its own exact consumed
// parameter, whose concrete release root authenticates the transfer.
type RuntimeCallbackConsumeFactV12 struct {
	CallableParamIndex int
	SourceParamIndex   int
	SourceType         string
	LeafPath           string
	LeafType           string
	RootDescriptorID   string
}

// RuntimeCallbackConsumeTransferV12 checks the semantic function contract.
// It does not prove a target set. PLIR and lowering must authenticate the
// runtime target before they can use this fact.
func RuntimeCallbackConsumeTransferV12(
	sig FuncSig,
	callableName string,
	sourceName string,
	types map[string]*TypeInfo,
) (RuntimeCallbackConsumeFactV12, bool) {
	if callableName == "" || sourceName == "" || callableName == sourceName ||
		len(sig.ParamTypes) != 2 || len(sig.ParamNames) != len(sig.ParamTypes) ||
		!sig.ReleaseContractLocal || sig.Async || sig.Generic || sig.ThrowsType != "" ||
		sig.TouchesMutableGlobals || len(sig.Effects) != 0 || sig.ReturnType != "i32" ||
		semanticNormalizeOwnership(sig.ReturnOwnership) != "" ||
		(sig.ReleaseLifecycleUnsupported != "" &&
			sig.ReleaseLifecycleUnsupported != ReleaseLifecycleUnsupportedAggregateTransferV1) {
		return RuntimeCallbackConsumeFactV12{}, false
	}
	callableIndex, sourceIndex := -1, -1
	for index, name := range sig.ParamNames {
		switch name {
		case callableName:
			callableIndex = index
		case sourceName:
			sourceIndex = index
		}
	}
	if callableIndex < 0 || sourceIndex < 0 ||
		callableIndex >= len(sig.ParamFunctionTypes) ||
		!sig.ParamFunctionTypes[callableIndex] ||
		semanticStringAt(sig.ParamOwnership, sourceIndex) != "consume" {
		return RuntimeCallbackConsumeFactV12{}, false
	}
	callableOwnership := semanticStringAt(sig.ParamOwnership, callableIndex)
	if callableOwnership == "consume" || callableOwnership == "inout" ||
		callableIndex >= len(sig.ParamFunctionParams) ||
		callableIndex >= len(sig.ParamFunctionOwnership) ||
		callableIndex >= len(sig.ParamFunctionReturns) ||
		callableIndex >= len(sig.ParamFunctionReturnOwnership) ||
		callableIndex >= len(sig.ParamFunctionThrows) ||
		callableIndex >= len(sig.ParamFunctionEffects) {
		return RuntimeCallbackConsumeFactV12{}, false
	}
	callbackParams := sig.ParamFunctionParams[callableIndex]
	callbackOwnership := sig.ParamFunctionOwnership[callableIndex]
	sourceType := sig.ParamTypes[sourceIndex]
	if len(callbackParams) != 1 || len(callbackOwnership) != 1 ||
		callbackParams[0] != sourceType || callbackOwnership[0] != "consume" ||
		sig.ParamFunctionReturns[callableIndex] != "i32" ||
		semanticNormalizeOwnership(sig.ParamFunctionReturnOwnership[callableIndex]) != "" ||
		sig.ParamFunctionThrows[callableIndex] != "" ||
		len(sig.ParamFunctionEffects[callableIndex]) != 0 {
		return RuntimeCallbackConsumeFactV12{}, false
	}
	roots, _, err := deriveSemanticAggregateDescriptorsV1(types, true)
	if err != nil {
		return RuntimeCallbackConsumeFactV12{}, false
	}
	root := roots[sourceType]
	if root == nil || root.Kind != releasecontract.DescriptorRefConcrete ||
		root.DescriptorID == "" {
		return RuntimeCallbackConsumeFactV12{}, false
	}
	if len(sig.ParamReleaseDescriptors) != 0 {
		if len(sig.ParamReleaseDescriptors) != len(sig.ParamTypes) ||
			sig.ParamReleaseDescriptors[callableIndex] != nil {
			return RuntimeCallbackConsumeFactV12{}, false
		}
		actual := sig.ParamReleaseDescriptors[sourceIndex]
		if actual == nil || actual.Kind != root.Kind ||
			actual.DescriptorID != root.DescriptorID {
			return RuntimeCallbackConsumeFactV12{}, false
		}
	}
	info := types[sourceType]
	leaves, supported := OwnedReleaseLeavesV2(sourceType, types)
	if info == nil || info.Kind != TypeStruct || !supported || len(leaves) != 1 ||
		leaves[0].Path == "" || strings.Contains(leaves[0].Path, ".") ||
		!ownedAllocationSliceType(leaves[0].TypeName) {
		return RuntimeCallbackConsumeFactV12{}, false
	}
	return RuntimeCallbackConsumeFactV12{
		CallableParamIndex: callableIndex,
		SourceParamIndex:   sourceIndex,
		SourceType:         sourceType,
		LeafPath:           leaves[0].Path,
		LeafType:           leaves[0].TypeName,
		RootDescriptorID:   root.DescriptorID,
	}, true
}

func (s *releaseDataflowBoundaryV1) runtimeCallbackConsumeTransferV12(
	call *frontend.CallExpr,
) bool {
	if s == nil || call == nil || !s.explicitDeferredReleaseV2 ||
		!s.canonicalAggregates || s.decl == nil || len(call.TypeArgs) != 0 ||
		len(call.Args) != 1 {
		return false
	}
	source, direct := call.Args[0].(*frontend.IdentExpr)
	if !direct {
		return false
	}
	if _, exact := RuntimeCallbackConsumeTransferV12(
		s.currentSig, call.Name, source.Name, s.types,
	); exact {
		return true
	}
	for _, name := range []string{qualifyName(s.module, s.decl.Name), s.decl.Name} {
		sig, found := s.funcs[name]
		if !found {
			continue
		}
		_, exact := RuntimeCallbackConsumeTransferV12(sig, call.Name, source.Name, s.types)
		return exact
	}
	return false
}
