package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const memoryRawLoweringUnavailableV1 = "Memory v1 raw lowering is not implemented"

func isMemoryRawIntrinsicV1(name string) bool {
	switch name {
	case "core.memrt_allocator", "core.allocate_raw", "core.borrow_raw", "core.free_raw":
		return true
	default:
		return false
	}
}

func memoryRawUnsupportedFunctionV1(name string) error {
	return fmt.Errorf("%s: function %q", memoryRawLoweringUnavailableV1, name)
}

func memoryRawTypeCheckerV1(
	types map[string]*semantics.TypeInfo,
) func(string) bool {
	visiting := map[string]bool{}
	memo := map[string]bool{}
	var rawType func(string) bool
	rawType = func(name string) bool {
		switch name {
		case "raw.Layout", "raw.Allocator", "raw.Allocation", "raw.AllocateError",
			"raw.FreeError", "raw.FreeResult":
			return true
		}
		if name == "" {
			return false
		}
		if result, ok := memo[name]; ok {
			return result
		}
		if visiting[name] {
			return false
		}
		info := types[name]
		if info == nil {
			return false
		}
		visiting[name] = true
		raw := info.MemoryRawKind != ""
		if !raw {
			raw = rawType(info.ElemType)
		}
		if !raw {
			for _, typeArgument := range info.TypeArguments {
				if rawType(typeArgument) {
					raw = true
					break
				}
			}
		}
		if !raw {
			for _, field := range info.Fields {
				if memoryRawFieldTypesV1(field, rawType) {
					raw = true
					break
				}
			}
		}
		if !raw {
			for _, field := range info.FieldMap {
				if memoryRawFieldTypesV1(field, rawType) {
					raw = true
					break
				}
			}
		}
		if !raw {
			for _, enumCase := range info.EnumCases {
				if memoryRawEnumCaseTypesV1(enumCase, rawType) {
					raw = true
					break
				}
			}
		}
		if !raw {
			for _, enumCase := range info.CaseMap {
				if memoryRawEnumCaseTypesV1(enumCase, rawType) {
					raw = true
					break
				}
			}
		}
		delete(visiting, name)
		memo[name] = raw
		return raw
	}
	return rawType
}

func memoryRawFieldTypesV1(field semantics.FieldInfo, rawType func(string) bool) bool {
	if rawType(field.TypeName) {
		return true
	}
	if memoryRawTypeRefV1(field.FunctionTypeRef, rawType) {
		return true
	}
	return memoryRawCallableTypesV1(
		rawType,
		field.FunctionParamTypes,
		field.FunctionReturnType,
		field.FunctionThrowsType,
	)
}

func memoryRawTypeRefV1(ref frontend.TypeRef, rawType func(string) bool) bool {
	if rawType(ref.Name) {
		return true
	}
	if ref.Elem != nil && memoryRawTypeRefV1(*ref.Elem, rawType) {
		return true
	}
	if ref.Return != nil && memoryRawTypeRefV1(*ref.Return, rawType) {
		return true
	}
	if ref.Throws != nil && memoryRawTypeRefV1(*ref.Throws, rawType) {
		return true
	}
	for _, param := range ref.Params {
		if memoryRawTypeRefV1(param, rawType) {
			return true
		}
	}
	for _, typeArgument := range ref.TypeArgs {
		if memoryRawTypeRefV1(typeArgument, rawType) {
			return true
		}
	}
	return false
}

func memoryRawEnumCaseTypesV1(
	enumCase semantics.EnumCaseInfo,
	rawType func(string) bool,
) bool {
	for _, payloadType := range enumCase.PayloadTypes {
		if rawType(payloadType) {
			return true
		}
	}
	for _, paramTypes := range enumCase.PayloadFunctionParams {
		if memoryRawCallableTypesV1(rawType, paramTypes, "", "") {
			return true
		}
	}
	for _, ref := range enumCase.PayloadFunctionRefs {
		if memoryRawTypeRefV1(ref, rawType) {
			return true
		}
	}
	for _, returnType := range enumCase.PayloadFunctionReturns {
		if rawType(returnType) {
			return true
		}
	}
	for _, throwsType := range enumCase.PayloadFunctionThrows {
		if rawType(throwsType) {
			return true
		}
	}
	return false
}

func memoryRawCallableTypesV1(
	rawType func(string) bool,
	paramTypes []string,
	returnType string,
	throwsType string,
) bool {
	for _, paramType := range paramTypes {
		if rawType(paramType) {
			return true
		}
	}
	return rawType(returnType) || rawType(throwsType)
}

func memoryRawClosureCapturesV1(
	captures []frontend.ClosureCapture,
	rawType func(string) bool,
) bool {
	for _, capture := range captures {
		if memoryRawTypeRefV1(capture.Type, rawType) {
			return true
		}
	}
	return false
}

func memoryRawCaptureContractsV1(
	captures []semantics.ClosureCaptureContractV1,
	rawType func(string) bool,
) bool {
	for _, capture := range captures {
		if rawType(capture.Type) {
			return true
		}
	}
	return false
}

func memoryRawFunctionSymbolV1(
	name string,
	rawType func(string) bool,
	funcs map[string]semantics.FuncSig,
	seenFuncs map[string]bool,
) bool {
	if name == "" {
		return false
	}
	if isMemoryRawIntrinsicV1(name) {
		return true
	}
	sig, ok := funcs[name]
	if !ok || seenFuncs[name] {
		return false
	}
	seenFuncs[name] = true
	raw := memoryRawFuncSigV1(name, sig, rawType, funcs, seenFuncs)
	delete(seenFuncs, name)
	return raw
}

func memoryRawFunctionFieldInfoV1(
	field semantics.FunctionFieldInfo,
	rawType func(string) bool,
	funcs map[string]semantics.FuncSig,
	seenFuncs map[string]bool,
) bool {
	if memoryRawFunctionSymbolV1(field.FunctionValue, rawType, funcs, seenFuncs) {
		return true
	}
	if memoryRawClosureCapturesV1(field.FunctionCaptures, rawType) ||
		memoryRawClosureCapturesV1(field.FunctionEscapeCaptures, rawType) {
		return true
	}
	if memoryRawCallableTypesV1(
		rawType,
		field.FunctionParamTypes,
		field.FunctionReturnType,
		field.FunctionThrowsType,
	) {
		return true
	}
	return memoryRawCallableContractV1(field.CallableContract, rawType, funcs, seenFuncs)
}

func memoryRawFunctionFieldContractV1(
	field semantics.FunctionFieldContractV1,
	rawType func(string) bool,
	funcs map[string]semantics.FuncSig,
	seenFuncs map[string]bool,
) bool {
	if memoryRawFunctionSymbolV1(field.Symbol, rawType, funcs, seenFuncs) {
		return true
	}
	if memoryRawCaptureContractsV1(field.Captures, rawType) ||
		memoryRawCaptureContractsV1(field.EscapeCaptures, rawType) {
		return true
	}
	return memoryRawCallableTypesV1(
		rawType,
		field.ParamTypes,
		field.ReturnType,
		field.ThrowsType,
	)
}

func memoryRawCallableContractV1(
	contract *semantics.CallableValueContractV1,
	rawType func(string) bool,
	funcs map[string]semantics.FuncSig,
	seenFuncs map[string]bool,
) bool {
	if contract == nil {
		return false
	}
	if memoryRawFunctionSymbolV1(contract.Symbol, rawType, funcs, seenFuncs) {
		return true
	}
	if memoryRawCaptureContractsV1(contract.Captures, rawType) ||
		memoryRawCaptureContractsV1(contract.EscapeCaptures, rawType) {
		return true
	}
	if memoryRawCallableTypesV1(
		rawType,
		contract.ParamTypes,
		contract.ReturnType,
		contract.ThrowsType,
	) {
		return true
	}
	for _, field := range contract.Fields {
		if memoryRawFunctionFieldContractV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	for _, field := range contract.EnumPayloadFunctions {
		if memoryRawFunctionFieldContractV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	for _, field := range contract.EnumPayloadFields {
		if memoryRawFunctionFieldContractV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	return false
}

func memoryRawFuncSigV1(
	name string,
	sig semantics.FuncSig,
	rawType func(string) bool,
	funcs map[string]semantics.FuncSig,
	seenFuncs map[string]bool,
) bool {
	if memoryRawCallableTypesV1(rawType, sig.ParamTypes, sig.ReturnType, sig.ThrowsType) {
		return true
	}
	for _, paramTypes := range sig.ParamFunctionParams {
		if memoryRawCallableTypesV1(rawType, paramTypes, "", "") {
			return true
		}
	}
	for _, returnType := range sig.ParamFunctionReturns {
		if rawType(returnType) {
			return true
		}
	}
	for _, throwsType := range sig.ParamFunctionThrows {
		if rawType(throwsType) {
			return true
		}
	}
	if memoryRawCallableTypesV1(
		rawType,
		sig.ReturnFunctionParams,
		sig.ReturnFunctionReturn,
		sig.ReturnFunctionThrows,
	) {
		return true
	}
	if memoryRawFunctionSymbolV1(sig.ReturnFunctionSymbol, rawType, funcs, seenFuncs) {
		return true
	}
	if memoryRawClosureCapturesV1(sig.ReturnFunctionCaptures, rawType) {
		return true
	}
	for _, field := range sig.ReturnFunctionFields {
		if memoryRawFunctionFieldInfoV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	for _, field := range sig.ReturnEnumPayloadFunctions {
		if memoryRawFunctionFieldInfoV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	for _, field := range sig.ReturnEnumPayloadFields {
		if memoryRawFunctionFieldInfoV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	if memoryRawCallableContractV1(sig.CallableContract, rawType, funcs, seenFuncs) {
		return true
	}
	_ = name
	return false
}

func memoryRawLocalInfoV1(
	local semantics.LocalInfo,
	rawType func(string) bool,
	funcs map[string]semantics.FuncSig,
	seenFuncs map[string]bool,
) bool {
	if rawType(local.TypeName) || memoryRawFunctionSymbolV1(
		local.FunctionValue,
		rawType,
		funcs,
		seenFuncs,
	) {
		return true
	}
	if memoryRawCallableTypesV1(
		rawType,
		local.FunctionParamTypes,
		local.FunctionReturnType,
		local.FunctionThrowsType,
	) {
		return true
	}
	if memoryRawClosureCapturesV1(local.FunctionCaptures, rawType) ||
		memoryRawClosureCapturesV1(local.FunctionEscapeCaptures, rawType) {
		return true
	}
	for _, field := range local.FunctionFields {
		if memoryRawFunctionFieldInfoV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	for _, field := range local.EnumPayloadFunctions {
		if memoryRawFunctionFieldInfoV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	for _, field := range local.EnumPayloadFields {
		if memoryRawFunctionFieldInfoV1(field, rawType, funcs, seenFuncs) {
			return true
		}
	}
	return memoryRawCallableContractV1(local.CallableContract, rawType, funcs, seenFuncs)
}

func memoryRawGlobalInfoV1(
	global semantics.GlobalInfo,
	rawType func(string) bool,
	funcs map[string]semantics.FuncSig,
	seenFuncs map[string]bool,
) bool {
	if rawType(global.TypeName) || memoryRawFunctionSymbolV1(
		global.FunctionValue,
		rawType,
		funcs,
		seenFuncs,
	) {
		return true
	}
	if memoryRawCallableTypesV1(
		rawType,
		global.FunctionParamTypes,
		global.FunctionReturnType,
		global.FunctionThrowsType,
	) {
		return true
	}
	return memoryRawCallableContractV1(global.CallableContract, rawType, funcs, seenFuncs)
}

func rejectMemoryRawFunctionLoweringV1(
	fn semantics.CheckedFunc, sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) error {
	return rejectMemoryRawFunctionLoweringWithFuncsV1(fn, sig, types, nil)
}

func rejectMemoryRawFunctionLoweringWithFuncsV1(
	fn semantics.CheckedFunc,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	funcs map[string]semantics.FuncSig,
) error {
	return rejectMemoryRawFunctionLoweringWithOptionsV1(fn, sig, types, funcs, false)
}

func rejectMemoryRawFunctionLoweringWithOptionsV1(
	fn semantics.CheckedFunc,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	funcs map[string]semantics.FuncSig,
	allowAllocatorLocals bool,
) error {
	rawType := memoryRawTypeCheckerV1(types)
	if allowAllocatorLocals {
		rawType = memoryRawTypeCheckerWithErrorV3(types)
	}
	seenFuncs := map[string]bool{}
	boundary := sig
	if allowAllocatorLocals {
		boundary = memoryRawBorrowedParamBoundaryV3(sig, types)
	}
	if memoryRawFuncSigV1(fn.Name, boundary, rawType, funcs, seenFuncs) {
		return memoryRawUnsupportedFunctionV1(fn.Name)
	}
	if rawType(fn.ReturnType) || rawType(fn.ThrowsType) {
		return memoryRawUnsupportedFunctionV1(fn.Name)
	}
	for _, local := range fn.Locals {
		if allowAllocatorLocals && local.TypeName == "raw.Allocator" && local.SlotCount == 2 {
			// Only the direct local type is admitted. Callable/capture metadata
			// and raw values in function boundaries remain independently guarded.
			local.TypeName = ""
		}
		if allowAllocatorLocals && semantics.HasCanonicalRawTryReleaseWithCallsV3(fn.Decl, sig, funcs) &&
			(local.TypeName == "raw.Layout" || local.TypeName == "raw.Allocation" ||
				local.TypeName == "raw.FreeResult" || local.TypeName == "raw.FreeError") &&
			semantics.MemoryRawTypeMatchesV1(local.TypeName, types[local.TypeName]) &&
			local.SlotCount == types[local.TypeName].SlotCount {
			local.TypeName = ""
		}
		if memoryRawLocalInfoV1(local, rawType, funcs, seenFuncs) {
			return memoryRawUnsupportedFunctionV1(fn.Name)
		}
	}
	for _, state := range fn.ActorState {
		if rawType(state.TypeName) {
			return memoryRawUnsupportedFunctionV1(fn.Name)
		}
	}
	return nil
}

func rejectMemoryRawCalleeLoweringV1(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	funcs map[string]semantics.FuncSig,
) error {
	return rejectMemoryRawCalleeLoweringWithErrorV3(name, sig, types, funcs, false)
}

func rejectMemoryRawCalleeLoweringWithErrorV3(
	name string, sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
	funcs map[string]semantics.FuncSig, allowError bool,
) error {
	if isMemoryRawIntrinsicV1(name) {
		return memoryRawUnsupportedFunctionV1(name)
	}
	rawType := memoryRawTypeCheckerV1(types)
	if allowError {
		rawType = memoryRawTypeCheckerWithErrorV3(types)
		sig = memoryRawBorrowedParamBoundaryV3(sig, types)
	}
	if memoryRawFuncSigV1(name, sig, rawType, funcs, map[string]bool{}) {
		return memoryRawUnsupportedFunctionV1(name)
	}
	return nil
}

func memoryRawBorrowedParamBoundaryV3(
	sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) semantics.FuncSig {
	params := append([]string(nil), sig.ParamTypes...)
	refs := append([]*releasecontract.ReleaseDescriptorRefV1(nil), sig.ParamReleaseDescriptors...)
	for i := range params {
		if physicalabi.IsInheritedBorrowedAllocatorParamV3(sig, i, types) ||
			physicalabi.IsInheritedOwnedRawParamV3(sig, i, types) {
			params[i] = ""
			if i < len(refs) {
				refs[i] = nil
			}
		}
	}
	sig.ParamTypes = params
	sig.ParamReleaseDescriptors = refs
	return sig
}

func memoryRawTypeCheckerWithErrorV3(types map[string]*semantics.TypeInfo) func(string) bool {
	rawType := memoryRawTypeCheckerV1(types)
	return func(name string) bool {
		if name == "raw.AllocateError" && semantics.MemoryRawTypeMatchesV1(name, types[name]) {
			return false
		}
		return rawType(name)
	}
}

func (l *lowerer) rejectMemoryRawDirectCalleeV3(name string, sig semantics.FuncSig) error {
	return rejectMemoryRawCalleeLoweringWithErrorV3(name, sig, l.types, l.funcs,
		l.inheritedMemoryCallABIV3Enabled)
}

func rejectMemoryRawFunctionSymbolLoweringV1(
	name string,
	types map[string]*semantics.TypeInfo,
	funcs map[string]semantics.FuncSig,
) error {
	if isMemoryRawIntrinsicV1(name) {
		return memoryRawUnsupportedFunctionV1(name)
	}
	sig, ok := funcs[name]
	if !ok {
		return nil
	}
	return rejectMemoryRawCalleeLoweringV1(name, sig, types, funcs)
}

func (l *lowerer) rejectMemoryRawCalleeTargetsV1(targets []string) error {
	for _, target := range targets {
		sig, ok := l.funcs[target]
		if !ok {
			return fmt.Errorf("unknown callback target '%s'", target)
		}
		if err := rejectMemoryRawCalleeLoweringV1(
			target,
			sig,
			l.types,
			l.funcs,
		); err != nil {
			return err
		}
	}
	return nil
}

func (l *lowerer) rememberMemoryRawLoweringError(name string) {
	if l.memoryRawLoweringErr == nil {
		l.memoryRawLoweringErr = memoryRawUnsupportedFunctionV1(name)
	}
}
