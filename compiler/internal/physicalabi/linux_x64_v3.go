package physicalabi

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/model"
)

// Linkage is explicit because source visibility alone does not identify FFI.
// A public Tetra function still uses the Tetra calling convention.
type LinuxX64FunctionLinkageV3 string

const (
	LinuxX64TetraFunctionV3 LinuxX64FunctionLinkageV3 = "tetra"
	LinuxX64FFIImportV3     LinuxX64FunctionLinkageV3 = "ffi_import"
	LinuxX64FFIExportV3     LinuxX64FunctionLinkageV3 = "ffi_export"
)

// DeriveLinuxX64FunctionV3 consumes a signature with value-only ReturnSlots.
// Use DeriveLinuxX64CheckedFunctionV3 for checked source throwing signatures.
// This derives a contract even without owner-token lanes. It does not activate
// v3 lowering, supply an entry binding, or adapt an old runtime provider.
func DeriveLinuxX64FunctionV3(
	name string,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	linkage LinuxX64FunctionLinkageV3,
) (*callabi.LinuxX64CallABIV3, error) {
	if err := model.ValidateFuncSigContract(name, sig, types); err != nil {
		return nil, fmt.Errorf("physical ABI v3: invalid signature: %w", err)
	}
	switch linkage {
	case LinuxX64TetraFunctionV3, LinuxX64FFIImportV3, LinuxX64FFIExportV3:
	default:
		return nil, fmt.Errorf("physical ABI v3: function %q has invalid linkage %q", name, linkage)
	}
	usesMemory := slices.Contains(sig.Effects, "mem")
	if usesMemory && linkage != LinuxX64TetraFunctionV3 {
		return nil, fmt.Errorf("physical ABI v3: function %q FFI uses mem is forbidden", name)
	}
	if linkage != LinuxX64TetraFunctionV3 {
		for index, typeName := range sig.ParamTypes {
			if linuxX64HasRawOpaqueOwnerV3(typeName, types, map[string]bool{}) {
				return nil, fmt.Errorf(
					"physical ABI v3: function %q FFI parameter %d contains opaque raw memory owner",
					name,
					index,
				)
			}
		}
		for _, output := range []struct {
			name     string
			typeName string
		}{
			{name: "result", typeName: sig.ReturnType},
			{name: "error", typeName: sig.ThrowsType},
		} {
			if linuxX64HasRawOpaqueOwnerV3(output.typeName, types, map[string]bool{}) {
				return nil, fmt.Errorf(
					"physical ABI v3: function %q FFI %s contains opaque raw memory owner",
					name,
					output.name,
				)
			}
		}
		if linuxX64FuncSigHasRawOpaqueCallableV3(sig, types) {
			return nil, fmt.Errorf(
				"physical ABI v3: function %q FFI callable contains opaque raw memory owner",
				name,
			)
		}
		if linuxX64FuncSigHasMemoryCallableV3(sig, types) {
			return nil, fmt.Errorf(
				"physical ABI v3: function %q FFI callable uses mem is forbidden",
				name,
			)
		}
	}
	if len(sig.ParamTypes) > callabi.LinuxX64SourceParamLimitV2 {
		return nil, fmt.Errorf("physical ABI v3: function %q exceeds source parameter limit", name)
	}
	if len(descriptors) == 0 && linuxX64HasReleaseRootV3(sig) {
		return nil, fmt.Errorf("physical ABI v3: function %q requires its release descriptor pool", name)
	}
	lanes, err := deriveLinuxX64OwnerTokenLanes(name, sig, descriptors, true)
	if err != nil {
		return nil, err
	}
	ownerTokens, err := callabi.NewOwnerTokenABIContractV1(lanes)
	if err != nil {
		return nil, fmt.Errorf("physical ABI v3: function %q owner tokens: %w", name, err)
	}
	request := callabi.LinuxX64CallABIRequestV3{
		ParamLayouts:     make([]callabi.LinuxX64ParamLayoutV2, len(sig.ParamTypes)),
		ResultValueSlots: sig.ReturnSlots,
		Throws:           sig.ThrowsType != "",
		UsesMemory:       usesMemory,
		OwnerTokens:      ownerTokens,
	}
	if sig.ReturnType != "" && types[sig.ReturnType] == nil {
		return nil, fmt.Errorf("physical ABI v3: function %q has an unresolved result type", name)
	}
	if sig.ReturnType != "raw.FreeResult" &&
		linuxX64HasPackedRawChildV3(sig.ReturnType, types, map[string]bool{}) {
		return nil, fmt.Errorf("physical ABI v3: function %q needs a packed raw composite result", name)
	}
	if info := types[sig.ReturnType]; info != nil && linuxX64NeedsRawSlotsV3(sig.ReturnType, info) {
		if sig.ReturnSlots != info.SlotCount {
			return nil, fmt.Errorf("physical ABI v3: function %q has inconsistent result slots", name)
		}
		request.ResultValueSlots, err = linuxX64TypeSlotsV3(sig.ReturnType, types)
		if err != nil {
			return nil, fmt.Errorf("physical ABI v3: function %q result: %w", name, err)
		}
	}
	sourceParamSlots := 0
	for index, typeName := range sig.ParamTypes {
		slots, err := linuxX64TypeSlotsV3(typeName, types)
		if err != nil {
			return nil, fmt.Errorf("physical ABI v3: function %q parameter %d: %w", name, index, err)
		}
		sourceSlots := types[typeName].SlotCount
		if sourceSlots > callabi.LinuxX64ParamValueSlotLimitV2-sourceParamSlots {
			return nil, fmt.Errorf("physical ABI v3: function %q exceeds source slot limit", name)
		}
		sourceParamSlots += sourceSlots
		// Bound each add before arithmetic, including repeated large aggregates.
		if slots > callabi.LinuxX64ParamValueSlotLimitV2-request.ParamValueSlots {
			return nil, fmt.Errorf("physical ABI v3: function %q exceeds value slot limit", name)
		}
		request.ParamValueSlots += slots
		layout := callabi.LinuxX64ParamLayoutV2{
			Mode:            callabi.LinuxX64ParamInputV2,
			InputValueSlots: slots,
		}
		if index < len(sig.ParamOwnership) && sig.ParamOwnership[index] == "inout" {
			layout.Mode = callabi.LinuxX64ParamInoutV2
			layout.InoutValueSlots = slots
			request.InoutValueSlots += slots // At most the bounded parameter total.
		}
		request.ParamLayouts[index] = layout
	}
	if sig.ParamSlots != sourceParamSlots {
		return nil, fmt.Errorf("physical ABI v3: function %q has inconsistent parameter slots", name)
	}
	if sig.ThrowsType != "" {
		request.ErrorValueSlots, err = linuxX64TypeSlotsV3(sig.ThrowsType, types)
		if err != nil {
			return nil, fmt.Errorf("physical ABI v3: function %q error type: %w", name, err)
		}
	}
	abi, err := callabi.DeriveLinuxX64CallABIV3(request)
	if err != nil {
		return nil, fmt.Errorf("physical ABI v3: function %q layout: %w", name, err)
	}
	return &abi, nil
}

func linuxX64HasReleaseRootV3(sig semantics.FuncSig) bool {
	if sig.ReturnReleaseDescriptor != nil || sig.ThrowReleaseDescriptor != nil {
		return true
	}
	for _, ref := range sig.ParamReleaseDescriptors {
		if ref != nil {
			return true
		}
	}
	return false
}

func linuxX64TypeSlotsV3(typeName string, types map[string]*semantics.TypeInfo) (int, error) {
	info := types[typeName]
	if info == nil || info.SlotCount < 0 ||
		info.SlotCount > callabi.LinuxX64ParamValueSlotLimitV2 {
		return 0, fmt.Errorf("unresolved or out-of-range slot layout for type %q", typeName)
	}
	if linuxX64NeedsRawSlotsV3(typeName, info) {
		return linuxX64MemoryRawSlotsV3(typeName, info)
	}
	if linuxX64HasPackedRawChildV3(typeName, types, map[string]bool{}) {
		return 0, fmt.Errorf("packed raw.FreeResult composite ABI is not implemented for %q", typeName)
	}
	return info.SlotCount, nil
}

func linuxX64NeedsRawSlotsV3(typeName string, info *semantics.TypeInfo) bool {
	switch typeName {
	case "raw.Layout", "raw.Allocator", "raw.Allocation", "raw.FreeResult",
		"raw.AllocateError", "raw.FreeError":
		return true
	default:
		return info.MemoryRawKind != "" || info.MemoryRawPhysicalSlots != 0
	}
}

func linuxX64HasPackedRawChildV3(
	typeName string, types map[string]*semantics.TypeInfo, seen map[string]bool,
) bool {
	if typeName == "raw.FreeResult" {
		return true
	}
	info := types[typeName]
	if info == nil || seen[typeName] {
		return false
	}
	seen[typeName] = true
	switch info.Kind {
	case semantics.TypeArray, semantics.TypeOptional, semantics.TypeSlice:
		return linuxX64HasPackedRawChildV3(info.ElemType, types, seen)
	case semantics.TypeStruct:
		for _, field := range info.Fields {
			if linuxX64HasPackedRawChildV3(field.TypeName, types, seen) {
				return true
			}
		}
	case semantics.TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if linuxX64HasPackedRawChildV3(payload, types, seen) {
					return true
				}
			}
		}
	}
	return false
}

// linuxX64HasRawOpaqueOwnerV3 protects the FFI boundary independently of the
// source export checker. This derivation API also handles imports and generated
// callers, which do not all pass through that source-only boundary.
func linuxX64HasRawOpaqueOwnerV3(
	typeName string, types map[string]*semantics.TypeInfo, seen map[string]bool,
) bool {
	switch typeName {
	case "raw.Allocator", "raw.Allocation", "raw.FreeResult":
		return true
	}
	if typeName == "" || seen[typeName] {
		return false
	}
	info := types[typeName]
	if info == nil {
		return false
	}
	seen[typeName] = true
	defer delete(seen, typeName)
	for _, typeArgument := range info.TypeArguments {
		if linuxX64HasRawOpaqueOwnerV3(typeArgument, types, seen) {
			return true
		}
	}
	switch info.Kind {
	case semantics.TypeArray, semantics.TypeOptional, semantics.TypeSlice:
		return linuxX64HasRawOpaqueOwnerV3(info.ElemType, types, seen)
	case semantics.TypeStruct:
		for _, field := range info.Fields {
			if linuxX64FieldHasRawOpaqueCallableV3(field, types, seen) {
				return true
			}
		}
		for _, field := range info.FieldMap {
			if linuxX64FieldHasRawOpaqueCallableV3(field, types, seen) {
				return true
			}
		}
	case semantics.TypeEnum:
		for _, enumCase := range info.EnumCases {
			if linuxX64EnumCaseHasRawOpaqueCallableV3(enumCase, types, seen) {
				return true
			}
		}
		for _, enumCase := range info.CaseMap {
			if linuxX64EnumCaseHasRawOpaqueCallableV3(enumCase, types, seen) {
				return true
			}
		}
	}
	return false
}

func linuxX64FuncSigHasRawOpaqueCallableV3(
	sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) bool {
	seenTypes := map[string]bool{}
	seenContracts := map[*semantics.CallableValueContractV1]bool{}
	for index, params := range sig.ParamFunctionParams {
		if linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
			params,
			linuxX64StringAtV3(sig.ParamFunctionReturns, index),
			linuxX64StringAtV3(sig.ParamFunctionThrows, index),
			types,
			seenTypes,
		) {
			return true
		}
	}
	if linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
		sig.ReturnFunctionParams,
		sig.ReturnFunctionReturn,
		sig.ReturnFunctionThrows,
		types,
		seenTypes,
	) {
		return true
	}
	for _, field := range sig.ReturnFunctionFields {
		if linuxX64FunctionFieldHasRawOpaqueCallableWithSeenV3(
			field, types, seenTypes, seenContracts,
		) {
			return true
		}
	}
	for _, field := range sig.ReturnEnumPayloadFunctions {
		if linuxX64FunctionFieldHasRawOpaqueCallableWithSeenV3(
			field, types, seenTypes, seenContracts,
		) {
			return true
		}
	}
	for _, field := range sig.ReturnEnumPayloadFields {
		if linuxX64FunctionFieldHasRawOpaqueCallableWithSeenV3(
			field, types, seenTypes, seenContracts,
		) {
			return true
		}
	}
	return linuxX64CallableContractHasRawOpaqueOwnerV3(
		sig.CallableContract, types, seenTypes, seenContracts,
	)
}

func linuxX64FieldHasRawOpaqueCallableV3(
	field semantics.FieldInfo,
	types map[string]*semantics.TypeInfo,
	seen map[string]bool,
) bool {
	return linuxX64HasRawOpaqueOwnerV3(field.TypeName, types, seen) ||
		linuxX64TypeRefHasRawOpaqueOwnerV3(field.FunctionTypeRef, types, seen) ||
		linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
			field.FunctionParamTypes,
			field.FunctionReturnType,
			field.FunctionThrowsType,
			types,
			seen,
		)
}

func linuxX64FunctionFieldHasRawOpaqueCallableWithSeenV3(
	field semantics.FunctionFieldInfo,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenContracts map[*semantics.CallableValueContractV1]bool,
) bool {
	return linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
		field.FunctionParamTypes,
		field.FunctionReturnType,
		field.FunctionThrowsType,
		types,
		seenTypes,
	) || linuxX64CallableContractHasRawOpaqueOwnerV3(
		field.CallableContract, types, seenTypes, seenContracts,
	)
}

func linuxX64EnumCaseHasRawOpaqueCallableV3(
	enumCase semantics.EnumCaseInfo,
	types map[string]*semantics.TypeInfo,
	seen map[string]bool,
) bool {
	for _, payload := range enumCase.PayloadTypes {
		if linuxX64HasRawOpaqueOwnerV3(payload, types, seen) {
			return true
		}
	}
	for _, ref := range enumCase.PayloadFunctionRefs {
		if linuxX64TypeRefHasRawOpaqueOwnerV3(ref, types, seen) {
			return true
		}
	}
	for index, params := range enumCase.PayloadFunctionParams {
		if linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
			params,
			linuxX64StringAtV3(enumCase.PayloadFunctionReturns, index),
			linuxX64StringAtV3(enumCase.PayloadFunctionThrows, index),
			types,
			seen,
		) {
			return true
		}
	}
	return false
}

func linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
	params []string,
	result, throws string,
	types map[string]*semantics.TypeInfo,
	seen map[string]bool,
) bool {
	for _, param := range params {
		if linuxX64HasRawOpaqueOwnerV3(param, types, seen) {
			return true
		}
	}
	return linuxX64HasRawOpaqueOwnerV3(result, types, seen) ||
		linuxX64HasRawOpaqueOwnerV3(throws, types, seen)
}

func linuxX64CallableContractHasRawOpaqueOwnerV3(
	contract *semantics.CallableValueContractV1,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenContracts map[*semantics.CallableValueContractV1]bool,
) bool {
	if contract == nil || seenContracts[contract] {
		return false
	}
	seenContracts[contract] = true
	defer delete(seenContracts, contract)
	if linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
		contract.ParamTypes,
		contract.ReturnType,
		contract.ThrowsType,
		types,
		seenTypes,
	) || linuxX64CaptureContractsHaveRawOpaqueOwnerV3(
		contract.Captures, types, seenTypes,
	) || linuxX64CaptureContractsHaveRawOpaqueOwnerV3(
		contract.EscapeCaptures, types, seenTypes,
	) {
		return true
	}
	for _, field := range contract.Fields {
		if linuxX64FunctionFieldContractHasRawOpaqueOwnerV3(field, types, seenTypes) {
			return true
		}
	}
	for _, field := range contract.EnumPayloadFunctions {
		if linuxX64FunctionFieldContractHasRawOpaqueOwnerV3(field, types, seenTypes) {
			return true
		}
	}
	for _, field := range contract.EnumPayloadFields {
		if linuxX64FunctionFieldContractHasRawOpaqueOwnerV3(field, types, seenTypes) {
			return true
		}
	}
	return false
}

func linuxX64FunctionFieldContractHasRawOpaqueOwnerV3(
	field semantics.FunctionFieldContractV1,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	return linuxX64CallableSignatureHasRawOpaqueOwnerWithSeenV3(
		field.ParamTypes,
		field.ReturnType,
		field.ThrowsType,
		types,
		seenTypes,
	) || linuxX64CaptureContractsHaveRawOpaqueOwnerV3(
		field.Captures, types, seenTypes,
	) || linuxX64CaptureContractsHaveRawOpaqueOwnerV3(
		field.EscapeCaptures, types, seenTypes,
	)
}

func linuxX64CaptureContractsHaveRawOpaqueOwnerV3(
	captures []semantics.ClosureCaptureContractV1,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	for _, capture := range captures {
		if linuxX64HasRawOpaqueOwnerV3(capture.Type, types, seenTypes) {
			return true
		}
	}
	return false
}

func linuxX64FuncSigHasMemoryCallableV3(
	sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) bool {
	seenTypes := map[string]bool{}
	seenContracts := map[*semantics.CallableValueContractV1]bool{}
	for _, typeName := range sig.ParamTypes {
		if linuxX64TypeHasMemoryCallableV3(typeName, types, seenTypes) {
			return true
		}
	}
	if linuxX64TypeHasMemoryCallableV3(sig.ReturnType, types, seenTypes) ||
		linuxX64TypeHasMemoryCallableV3(sig.ThrowsType, types, seenTypes) {
		return true
	}
	for _, effects := range sig.ParamFunctionEffects {
		if slices.Contains(effects, "mem") {
			return true
		}
	}
	for index, params := range sig.ParamFunctionParams {
		if linuxX64CallableSignatureHasMemoryEffectV3(
			params,
			linuxX64StringAtV3(sig.ParamFunctionReturns, index),
			linuxX64StringAtV3(sig.ParamFunctionThrows, index),
			linuxX64StringSliceAtV3(sig.ParamFunctionEffects, index),
			types,
			seenTypes,
		) {
			return true
		}
	}
	if linuxX64CallableSignatureHasMemoryEffectV3(
		sig.ReturnFunctionParams,
		sig.ReturnFunctionReturn,
		sig.ReturnFunctionThrows,
		sig.ReturnFunctionEffects,
		types,
		seenTypes,
	) {
		return true
	}
	for _, field := range sig.ReturnFunctionFields {
		if linuxX64FunctionFieldHasMemoryEffectV3(field, types, seenTypes, seenContracts) {
			return true
		}
	}
	for _, field := range sig.ReturnEnumPayloadFunctions {
		if linuxX64FunctionFieldHasMemoryEffectV3(field, types, seenTypes, seenContracts) {
			return true
		}
	}
	for _, field := range sig.ReturnEnumPayloadFields {
		if linuxX64FunctionFieldHasMemoryEffectV3(field, types, seenTypes, seenContracts) {
			return true
		}
	}
	return linuxX64CallableContractHasMemoryEffectV3(
		sig.CallableContract, types, seenTypes, seenContracts,
	)
}

func linuxX64FunctionFieldHasMemoryEffectV3(
	field semantics.FunctionFieldInfo,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenContracts map[*semantics.CallableValueContractV1]bool,
) bool {
	return linuxX64CallableSignatureHasMemoryEffectV3(
		field.FunctionParamTypes,
		field.FunctionReturnType,
		field.FunctionThrowsType,
		field.FunctionEffects,
		types,
		seenTypes,
	) || linuxX64CallableContractHasMemoryEffectV3(
		field.CallableContract, types, seenTypes, seenContracts,
	)
}

func linuxX64CallableContractHasMemoryEffectV3(
	contract *semantics.CallableValueContractV1,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenContracts map[*semantics.CallableValueContractV1]bool,
) bool {
	if contract == nil || seenContracts[contract] {
		return false
	}
	seenContracts[contract] = true
	defer delete(seenContracts, contract)
	if linuxX64CallableSignatureHasMemoryEffectV3(
		contract.ParamTypes,
		contract.ReturnType,
		contract.ThrowsType,
		contract.Effects,
		types,
		seenTypes,
	) || linuxX64CaptureContractsHaveMemoryEffectV3(
		contract.Captures, types, seenTypes,
	) || linuxX64CaptureContractsHaveMemoryEffectV3(
		contract.EscapeCaptures, types, seenTypes,
	) {
		return true
	}
	for _, field := range contract.Fields {
		if linuxX64FunctionFieldContractHasMemoryEffectV3(field, types, seenTypes) {
			return true
		}
	}
	for _, field := range contract.EnumPayloadFunctions {
		if linuxX64FunctionFieldContractHasMemoryEffectV3(field, types, seenTypes) {
			return true
		}
	}
	for _, field := range contract.EnumPayloadFields {
		if linuxX64FunctionFieldContractHasMemoryEffectV3(field, types, seenTypes) {
			return true
		}
	}
	return false
}

func linuxX64FunctionFieldContractHasMemoryEffectV3(
	field semantics.FunctionFieldContractV1,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	return linuxX64CallableSignatureHasMemoryEffectV3(
		field.ParamTypes,
		field.ReturnType,
		field.ThrowsType,
		field.Effects,
		types,
		seenTypes,
	) || linuxX64CaptureContractsHaveMemoryEffectV3(
		field.Captures, types, seenTypes,
	) || linuxX64CaptureContractsHaveMemoryEffectV3(
		field.EscapeCaptures, types, seenTypes,
	)
}

func linuxX64CaptureContractsHaveMemoryEffectV3(
	captures []semantics.ClosureCaptureContractV1,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	for _, capture := range captures {
		if linuxX64TypeHasMemoryCallableV3(capture.Type, types, seenTypes) {
			return true
		}
	}
	return false
}

func linuxX64CallableSignatureHasMemoryEffectV3(
	params []string,
	result, throws string,
	effects []string,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	if slices.Contains(effects, "mem") {
		return true
	}
	for _, param := range params {
		if linuxX64TypeHasMemoryCallableV3(param, types, seenTypes) {
			return true
		}
	}
	return linuxX64TypeHasMemoryCallableV3(result, types, seenTypes) ||
		linuxX64TypeHasMemoryCallableV3(throws, types, seenTypes)
}

func linuxX64TypeHasMemoryCallableV3(
	typeName string, types map[string]*semantics.TypeInfo, seen map[string]bool,
) bool {
	if typeName == "" || seen[typeName] {
		return false
	}
	info := types[typeName]
	if info == nil {
		return false
	}
	seen[typeName] = true
	defer delete(seen, typeName)
	for _, typeArgument := range info.TypeArguments {
		if linuxX64TypeHasMemoryCallableV3(typeArgument, types, seen) {
			return true
		}
	}
	switch info.Kind {
	case semantics.TypeArray, semantics.TypeOptional, semantics.TypeSlice:
		return linuxX64TypeHasMemoryCallableV3(info.ElemType, types, seen)
	case semantics.TypeStruct:
		for _, field := range info.Fields {
			if linuxX64FieldHasMemoryEffectV3(field, types, seen) {
				return true
			}
		}
		for _, field := range info.FieldMap {
			if linuxX64FieldHasMemoryEffectV3(field, types, seen) {
				return true
			}
		}
	case semantics.TypeEnum:
		for _, enumCase := range info.EnumCases {
			if linuxX64EnumCaseHasMemoryEffectV3(enumCase, types, seen) {
				return true
			}
		}
		for _, enumCase := range info.CaseMap {
			if linuxX64EnumCaseHasMemoryEffectV3(enumCase, types, seen) {
				return true
			}
		}
	}
	return false
}

func linuxX64FieldHasMemoryEffectV3(
	field semantics.FieldInfo,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	return linuxX64TypeHasMemoryCallableV3(field.TypeName, types, seenTypes) ||
		linuxX64TypeRefHasMemoryEffectV3(field.FunctionTypeRef, types, seenTypes) ||
		linuxX64CallableSignatureHasMemoryEffectV3(
			field.FunctionParamTypes,
			field.FunctionReturnType,
			field.FunctionThrowsType,
			field.FunctionEffects,
			types,
			seenTypes,
		)
}

func linuxX64EnumCaseHasMemoryEffectV3(
	enumCase semantics.EnumCaseInfo,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	for _, payload := range enumCase.PayloadTypes {
		if linuxX64TypeHasMemoryCallableV3(payload, types, seenTypes) {
			return true
		}
	}
	for _, ref := range enumCase.PayloadFunctionRefs {
		if linuxX64TypeRefHasMemoryEffectV3(ref, types, seenTypes) {
			return true
		}
	}
	for _, effects := range enumCase.PayloadFunctionEffects {
		if slices.Contains(effects, "mem") {
			return true
		}
	}
	for index, params := range enumCase.PayloadFunctionParams {
		if linuxX64CallableSignatureHasMemoryEffectV3(
			params,
			linuxX64StringAtV3(enumCase.PayloadFunctionReturns, index),
			linuxX64StringAtV3(enumCase.PayloadFunctionThrows, index),
			linuxX64StringSliceAtV3(enumCase.PayloadFunctionEffects, index),
			types,
			seenTypes,
		) {
			return true
		}
	}
	return false
}

func linuxX64TypeRefHasMemoryEffectV3(
	ref frontend.TypeRef,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
) bool {
	return linuxX64TypeRefHasMemoryEffectWithSeenV3(
		ref, types, seenTypes, map[*frontend.TypeRef]bool{},
	)
}

func linuxX64TypeRefHasMemoryEffectWithSeenV3(
	ref frontend.TypeRef,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenRefs map[*frontend.TypeRef]bool,
) bool {
	if slices.Contains(ref.Uses, "mem") ||
		linuxX64TypeHasMemoryCallableV3(ref.Name, types, seenTypes) {
		return true
	}
	for _, typeArgument := range ref.TypeArgs {
		if linuxX64TypeRefHasMemoryEffectWithSeenV3(
			typeArgument, types, seenTypes, seenRefs,
		) {
			return true
		}
	}
	if ref.Elem != nil && linuxX64TypeRefPointerHasMemoryEffectV3(
		ref.Elem, types, seenTypes, seenRefs,
	) {
		return true
	}
	for _, param := range ref.Params {
		if linuxX64TypeRefHasMemoryEffectWithSeenV3(param, types, seenTypes, seenRefs) {
			return true
		}
	}
	if ref.Return != nil && linuxX64TypeRefPointerHasMemoryEffectV3(
		ref.Return, types, seenTypes, seenRefs,
	) {
		return true
	}
	return ref.Throws != nil && linuxX64TypeRefPointerHasMemoryEffectV3(
		ref.Throws, types, seenTypes, seenRefs,
	)
}

func linuxX64TypeRefPointerHasMemoryEffectV3(
	ref *frontend.TypeRef,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenRefs map[*frontend.TypeRef]bool,
) bool {
	if ref == nil || seenRefs[ref] {
		return false
	}
	seenRefs[ref] = true
	defer delete(seenRefs, ref)
	return linuxX64TypeRefHasMemoryEffectWithSeenV3(*ref, types, seenTypes, seenRefs)
}

func linuxX64TypeRefHasRawOpaqueOwnerV3(
	ref frontend.TypeRef,
	types map[string]*semantics.TypeInfo,
	seen map[string]bool,
) bool {
	return linuxX64TypeRefHasRawOpaqueOwnerWithSeenV3(
		ref, types, seen, map[*frontend.TypeRef]bool{},
	)
}

func linuxX64TypeRefHasRawOpaqueOwnerWithSeenV3(
	ref frontend.TypeRef,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenRefs map[*frontend.TypeRef]bool,
) bool {
	if linuxX64HasRawOpaqueOwnerV3(ref.Name, types, seenTypes) {
		return true
	}
	for _, typeArgument := range ref.TypeArgs {
		if linuxX64TypeRefHasRawOpaqueOwnerWithSeenV3(
			typeArgument, types, seenTypes, seenRefs,
		) {
			return true
		}
	}
	if ref.Elem != nil && linuxX64TypeRefPointerHasRawOpaqueOwnerV3(
		ref.Elem, types, seenTypes, seenRefs,
	) {
		return true
	}
	for _, param := range ref.Params {
		if linuxX64TypeRefHasRawOpaqueOwnerWithSeenV3(param, types, seenTypes, seenRefs) {
			return true
		}
	}
	if ref.Return != nil && linuxX64TypeRefPointerHasRawOpaqueOwnerV3(
		ref.Return, types, seenTypes, seenRefs,
	) {
		return true
	}
	return ref.Throws != nil && linuxX64TypeRefPointerHasRawOpaqueOwnerV3(
		ref.Throws, types, seenTypes, seenRefs,
	)
}

func linuxX64TypeRefPointerHasRawOpaqueOwnerV3(
	ref *frontend.TypeRef,
	types map[string]*semantics.TypeInfo,
	seenTypes map[string]bool,
	seenRefs map[*frontend.TypeRef]bool,
) bool {
	if ref == nil || seenRefs[ref] {
		return false
	}
	seenRefs[ref] = true
	defer delete(seenRefs, ref)
	return linuxX64TypeRefHasRawOpaqueOwnerWithSeenV3(*ref, types, seenTypes, seenRefs)
}

func linuxX64StringAtV3(values []string, index int) string {
	if index < 0 || index >= len(values) {
		return ""
	}
	return values[index]
}

func linuxX64StringSliceAtV3(values [][]string, index int) []string {
	if index < 0 || index >= len(values) {
		return nil
	}
	return values[index]
}

func linuxX64MemoryRawSlotsV3(typeName string, info *semantics.TypeInfo) (int, error) {
	kind, source, physical := "", 0, 0
	switch typeName {
	case "raw.Layout":
		kind, source, physical = "layout", 2, runtimeabi.MemoryRawLayoutBytesV1/8
	case "raw.Allocator":
		kind, source, physical = "allocator", 2, runtimeabi.MemoryRawAllocatorBytesV1/8
	case "raw.Allocation":
		kind, source, physical = "allocation", 5, runtimeabi.MemoryRawAllocationBytesV1/8
	case "raw.FreeResult":
		kind, source, physical = "free_result", 7, runtimeabi.MemoryRawFreeResultBytesV1/8
	case "raw.AllocateError":
		kind, source = "allocate_error", 2
	case "raw.FreeError":
		kind, source = "free_error", 1
	default:
		return 0, fmt.Errorf("unexpected raw physical metadata on type %q", typeName)
	}
	if info.MemoryRawKind != kind || info.SlotCount != source ||
		info.MemoryRawPhysicalSlots != physical {
		return 0, fmt.Errorf("inconsistent frozen raw physical metadata for type %q", typeName)
	}
	if physical == 0 {
		return source, nil // Ordinary error-enum transport is unchanged.
	}
	return physical, nil
}
