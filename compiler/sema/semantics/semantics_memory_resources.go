package semantics

import (
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/runtime/islandkernel"
)

type callableEscapeBoundary string

const (
	callableBoundaryLocal       callableEscapeBoundary = "local"
	callableBoundaryReturn      callableEscapeBoundary = "return"
	callableBoundaryGlobal      callableEscapeBoundary = "global"
	callableBoundaryStructField callableEscapeBoundary = "struct-field"
	callableBoundaryEnumPayload callableEscapeBoundary = "enum-payload"
	callableBoundaryCallback    callableEscapeBoundary = "callback"
	callableBoundaryThread      callableEscapeBoundary = "thread"
)

const ownedRegionSliceResourceTokenPrefix = "\x00owned_region_resource:"

const ownedRegionSliceParamTokenPrefix = "\x00owned_region_param:"

func classifyCallableEscape(
	boundary callableEscapeBoundary,
	captures []frontend.ClosureCapture,
	types map[string]*TypeInfo,
) (CallableEscapeKind, bool, error) {
	slots, err := functionCaptureSlotCount(captures, types)
	if err != nil {
		return "", false, err
	}
	if capture, surfaceType, ok := surfaceEphemeralCallableCapture(captures, types); ok {
		return "", false, lifetimeDiagnosticf(
			capture.At,
			("surface value '%s' cannot escape via function capture; keep " +
				"Surface Frame/Event/DrawContext values local to the active Surface turn"),
			surfaceType,
		)
	}
	if slots <= FnPtrEnvSlotCount && boundary != callableBoundaryThread {
		return CallableEscapeLocalSnapshot, false, nil
	}

	escapeKind := CallableEscapeHeap
	if boundary == callableBoundaryGlobal {
		escapeKind = CallableEscapeGlobal
	}
	if boundary == callableBoundaryThread {
		escapeKind = CallableEscapeThread
	}
	for _, capture := range captures {
		captureDecision := islandkernel.CanCaptureClosure(
			islandKernelCallableCaptureRequest(capture),
		)
		if captureDecision.Decision != islandkernel.Accept {
			return "", false, lifetimeDiagnosticf(
				capture.At,
				"closure capture '%s' rejected by island kernel (%s)",
				capture.Name,
				captureDecision.Reason.Code,
			)
		}
		if capture.Mutable {
			return "", false, unsupportedCallableMutableCaptureEscapeError(
				capture.At,
				escapeKind,
				capture.Name,
			)
		}
		if _, err := ensureTypeInfo(capture.Type.Name, types); err != nil {
			return "", false, err
		}
		if !isClosureCaptureType(capture.Type.Name, types) {
			return "", false, unsupportedCallableResourceCaptureEscapeError(
				capture.At,
				capture.Name,
				capture.Type.Name,
			)
		}
	}
	return escapeKind, true, nil
}

func classifyCallableEscapeForClosureConstruction(
	boundary callableEscapeBoundary,
	captures []frontend.ClosureCapture,
	types map[string]*TypeInfo,
) (CallableEscapeKind, bool, error) {
	return classifyCallableEscape(boundary, captures, types)
}

func callableValueContractForClosureConstruction(
	symbol string,
	sig FuncSig,
	explicitParamCount int,
	captures []frontend.ClosureCapture,
	boundary callableEscapeBoundary,
	types map[string]*TypeInfo,
) (*CallableValueContractV1, error) {
	if len(captures) == 0 {
		return nil, nil
	}
	captureSlots, err := functionCaptureSlotCount(captures, types)
	if err != nil {
		return nil, err
	}
	escapeKind := CallableEscapeKind("")
	handleValue := false
	if captureSlots > FnPtrEnvSlotCount || boundary == callableBoundaryThread {
		escapeKind, handleValue, err = classifyCallableEscapeForClosureConstruction(
			boundary,
			captures,
			types,
		)
		if err != nil {
			return nil, err
		}
	}
	if explicitParamCount < 0 {
		explicitParamCount = 0
	}
	if explicitParamCount > len(sig.ParamTypes) {
		explicitParamCount = len(sig.ParamTypes)
	}
	return &CallableValueContractV1{
		CallableTypeContractV1: CallableTypeContractV1{
			ParamTypes:      cloneStringPrefix(sig.ParamTypes, explicitParamCount),
			ParamOwnership:  cloneStringPrefix(sig.ParamOwnership, explicitParamCount),
			ReturnType:      sig.ReturnType,
			ReturnOwnership: sig.ReturnOwnership,
			ThrowsType:      sig.ThrowsType,
			Effects:         cloneStringSlice(sig.Effects),
		},
		Symbol:      symbol,
		Captures:    closureCaptureContracts(captures),
		EscapeKind:  string(escapeKind),
		HandleValue: handleValue,
	}, nil
}

func closureCallableContract(
	closure *frontend.ClosureExpr,
	funcs map[string]FuncSig,
	module string,
) (*CallableValueContractV1, bool) {
	if closure == nil {
		return nil, false
	}
	symbol := closureFunctionValueName(closure, funcs, module)
	if sig, ok := funcs[symbol]; ok && sig.CallableContract != nil {
		return sig.CallableContract, true
	}
	if sig, ok := funcs[closure.Name]; ok && sig.CallableContract != nil {
		return sig.CallableContract, true
	}
	return nil, false
}

func requireCallableContractForOversizedCaptures(
	pos frontend.Position,
	name string,
	captures []frontend.ClosureCapture,
	contract *CallableValueContractV1,
	types map[string]*TypeInfo,
) (CallableEscapeKind, bool, error) {
	captureSlots, err := functionCaptureSlotCount(captures, types)
	if err != nil {
		return "", false, err
	}
	if captureSlots <= FnPtrEnvSlotCount {
		return "", false, nil
	}
	if contract == nil || !contract.HandleValue ||
		strings.TrimSpace(contract.EscapeKind) == "" {
		return "", false, lifetimeDiagnosticf(
			pos,
			"function value '%s' is missing callable capture contract",
			name,
		)
	}
	return CallableEscapeKind(contract.EscapeKind), contract.HandleValue, nil
}

func callableContractEscape(
	contract *CallableValueContractV1,
) (CallableEscapeKind, bool) {
	if contract == nil {
		return "", false
	}
	return CallableEscapeKind(contract.EscapeKind), contract.HandleValue
}

func cloneCallableContract(contract *CallableValueContractV1) *CallableValueContractV1 {
	if contract == nil {
		return nil
	}
	out := *contract
	out.ParamTypes = cloneStringSlice(contract.ParamTypes)
	out.ParamOwnership = cloneStringSlice(contract.ParamOwnership)
	out.Effects = cloneStringSlice(contract.Effects)
	out.Captures = cloneClosureCaptureContractSlice(contract.Captures)
	out.EscapeCaptures = cloneClosureCaptureContractSlice(contract.EscapeCaptures)
	out.Fields = cloneFunctionFieldContractMap(contract.Fields)
	out.EnumPayloadFunctions = cloneFunctionFieldContractMap(
		contract.EnumPayloadFunctions,
	)
	out.EnumPayloadFields = cloneFunctionFieldContractMap(contract.EnumPayloadFields)
	return &out
}

func closureCaptureContracts(
	captures []frontend.ClosureCapture,
) []ClosureCaptureContractV1 {
	if len(captures) == 0 {
		return nil
	}
	out := make([]ClosureCaptureContractV1, 0, len(captures))
	for _, capture := range captures {
		out = append(out, ClosureCaptureContractV1{
			Name:    capture.Name,
			Type:    typeRefContractName(capture.Type),
			Mutable: capture.Mutable,
		})
	}
	return out
}

func typeRefContractName(ref frontend.TypeRef) string {
	if ref.Name != "" {
		return ref.Name
	}
	if ref.Kind == frontend.TypeRefFunction {
		return "fn"
	}
	return ""
}

func cloneStringPrefix(in []string, n int) []string {
	if n <= 0 || len(in) == 0 {
		return nil
	}
	if n > len(in) {
		n = len(in)
	}
	return append([]string(nil), in[:n]...)
}

func cloneStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}

func cloneClosureCaptureContractSlice(
	in []ClosureCaptureContractV1,
) []ClosureCaptureContractV1 {
	if len(in) == 0 {
		return nil
	}
	return append([]ClosureCaptureContractV1(nil), in...)
}

func cloneFunctionFieldContractMap(
	in map[string]FunctionFieldContractV1,
) map[string]FunctionFieldContractV1 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldContractV1, len(in))
	for key, value := range in {
		clone := value
		clone.ParamTypes = cloneStringSlice(value.ParamTypes)
		clone.ParamOwnership = cloneStringSlice(value.ParamOwnership)
		clone.Effects = cloneStringSlice(value.Effects)
		clone.Captures = cloneClosureCaptureContractSlice(value.Captures)
		clone.EscapeCaptures = cloneClosureCaptureContractSlice(value.EscapeCaptures)
		out[key] = clone
	}
	return out
}

func islandKernelCallableCaptureRequest(
	capture frontend.ClosureCapture,
) islandkernel.EscapeRequest {
	name := strings.TrimSpace(capture.Name)
	if name == "" {
		name = "<anonymous-capture>"
	}
	return islandkernel.EscapeRequest{
		Ref: islandkernel.MemoryRef{
			BaseID:      name,
			IslandID:    "callable-capture:" + name,
			Epoch:       1,
			OwnerID:     "callable",
			Provenance:  islandkernel.ProvenanceOwned,
			UnsafeClass: islandkernel.UnsafeSafe,
		},
	}
}

func surfaceEphemeralCallableCapture(
	captures []frontend.ClosureCapture,
	types map[string]*TypeInfo,
) (frontend.ClosureCapture, string, bool) {
	for _, capture := range captures {
		if surfaceType, ok := surfaceEphemeralValueType(capture.Type.Name, types); ok {
			return capture, surfaceType, true
		}
	}
	return frontend.ClosureCapture{}, "", false
}
