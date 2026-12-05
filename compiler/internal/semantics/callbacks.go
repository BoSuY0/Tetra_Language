package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
	semanticsexpressions "tetra_language/compiler/internal/semantics/expressions"
)

func resolveCallbackArgumentType(
	arg frontend.Expr,
	calleeName string,
	calleeSig FuncSig,
	paramIndex int,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
	deferEffectValidation bool,
) (string, string, error) {
	if closure, ok := arg.(*frontend.ClosureExpr); ok {
		targetInfo := functionParamLocalInfo(calleeSig, paramIndex)
		if err := validateFunctionTypedClosureAssignment(
			"closure literal",
			targetInfo,
			closure,
			locals,
			funcs,
			types,
			module,
			imports,
			callableBoundaryCallback,
			closure.At,
			"callback argument",
		); err != nil {
			return "", "", err
		}
		if len(closure.Captures) > 0 {
			captureSlots, err := functionCaptureSlotCount(closure.Captures, types)
			if err != nil {
				return "", "", err
			}
			if captureSlots > FnPtrEnvSlotCount {
				contract, _ := closureCallableContract(closure, funcs, module)
				if _, _, err := requireCallableContractForOversizedCaptures(
					closure.At,
					"closure literal",
					closure.Captures,
					contract,
					types,
				); err != nil {
					return "", "", err
				}
			}
		}
		callbackSig, ok := funcs[closure.Name]
		if !ok {
			builtSig, err := buildInterfaceFuncSig(
				callbackArgumentName(arg),
				funcSigSpec{
					ParamTypes: append(
						[]string(nil),
						targetInfo.FunctionParamTypes...),
					ParamOwnership: append(
						[]string(nil),
						targetInfo.FunctionParamOwnership...),
					ReturnType:          targetInfo.FunctionReturnType,
					ReturnRegionParam:   regionNone,
					ReturnResourceParam: regionNone,
					Effects: append(
						[]string(nil),
						targetInfo.FunctionEffects...),
				},
				types,
			)
			if err != nil {
				return "", "", err
			}
			callbackSig = builtSig
		}
		if !deferEffectValidation {
			if err := validateCallbackClauseCompatibility(
				callbackSig,
				calleeSig,
				calleeName,
				closure.At,
				callbackArgumentName(arg),
			); err != nil {
				return "", "", err
			}
		}
		return targetInfo.TypeName, closure.Name, nil
	}
	if call, ok := arg.(*frontend.CallExpr); ok {
		argType, _, err := checkExprWithEffects(
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return "", "", err
		}
		callSig, ok := funcs[call.Name]
		if !ok || !callSig.ReturnFunctionType {
			return "", "", fmt.Errorf(
				"%s: callback argument call '%s' does not return a function type",
				frontend.FormatPos(call.At),
				call.Name,
			)
		}
		if err := markFunctionTypedReturnCallMutableGlobalUse(
			callSig,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		); err != nil {
			return "", "", err
		}
		returnedSig, err := buildInterfaceFuncSig(
			callbackArgumentName(call),
			funcSigSpec{
				ParamTypes: append([]string(nil), callSig.ReturnFunctionParams...),
				ParamOwnership: append(
					[]string(nil),
					callSig.ReturnFunctionParamOwnership...),
				ReturnType:          callSig.ReturnFunctionReturn,
				ThrowsType:          callSig.ReturnFunctionThrows,
				ReturnRegionParam:   regionNone,
				ReturnResourceParam: regionNone,
				Effects: append(
					[]string(nil),
					callSig.ReturnFunctionEffects...),
			},
			types,
		)
		if err != nil {
			return "", "", err
		}
		if err := validateCallbackSignature(
			returnedSig,
			calleeSig,
			paramIndex,
			call.At,
			callbackArgumentName(call),
			deferEffectValidation,
		); err != nil {
			return "", "", err
		}
		if err := validateCallbackClauseCompatibility(
			returnedSig,
			calleeSig,
			calleeName,
			call.At,
			callbackArgumentName(call),
		); err != nil {
			return "", "", err
		}
		return argType, "", nil
	}
	if fieldInfo, ok, err := resolveFunctionFieldArgument(arg, locals); err != nil {
		return "", "", err
	} else if ok {
		if analysis != nil && fieldInfo.FunctionTouchesMutableGlobals {
			analysis.touchesMutableGlobals = true
		}
		if fieldInfo.FunctionValue == "" {
			paramSlots, err := functionParamSlotCount(fieldInfo.FunctionParamTypes, types)
			if err != nil {
				return "", "", err
			}
			callbackSig, err := buildInterfaceFuncSig(callbackArgumentName(arg), funcSigSpec{
				ParamTypes:          append([]string(nil), fieldInfo.FunctionParamTypes...),
				ParamOwnership:      append([]string(nil), fieldInfo.FunctionParamOwnership...),
				ParamSlots:          paramSlots,
				ReturnType:          fieldInfo.FunctionReturnType,
				ThrowsType:          fieldInfo.FunctionThrowsType,
				ReturnRegionParam:   regionNone,
				ReturnResourceParam: regionNone,
				Effects:             append([]string(nil), fieldInfo.FunctionEffects...),
			}, types)
			if err != nil {
				return "", "", err
			}
			if err := validateCallbackSignatureForField(
				callbackSig,
				fieldInfo,
				calleeSig,
				paramIndex,
				arg.Pos(),
				callbackArgumentName(arg),
				types,
				deferEffectValidation,
			); err != nil {
				return "", "", err
			}
			if err := validateCallbackClauseCompatibility(
				callbackSig,
				calleeSig,
				calleeName,
				arg.Pos(),
				callbackArgumentName(arg),
			); err != nil {
				return "", "", err
			}
			return "fnptr", "", nil
		}
		localSig, ok := funcs[fieldInfo.FunctionValue]
		if !ok {
			return "", "", fmt.Errorf(
				"%s: unknown callback function symbol '%s'",
				frontend.FormatPos(arg.Pos()),
				fieldInfo.FunctionValue,
			)
		}
		if err := validateCallbackSignatureForField(
			localSig,
			fieldInfo,
			calleeSig,
			paramIndex,
			arg.Pos(),
			callbackArgumentName(arg),
			types,
			deferEffectValidation,
		); err != nil {
			return "", "", err
		}
		if err := validateCallbackClauseCompatibility(
			localSig,
			calleeSig,
			calleeName,
			arg.Pos(),
			callbackArgumentName(arg),
		); err != nil {
			return "", "", err
		}
		return "fnptr", fieldInfo.FunctionValue, nil
	}
	if fieldAccess, ok := arg.(*frontend.FieldAccessExpr); ok {
		globalInfo, globalSig, globalOK, err := resolveFunctionTypedGlobalFieldAccess(
			fieldAccess,
			globals,
			funcs,
		)
		if err != nil {
			return "", "", err
		}
		if globalOK {
			globalLocal := LocalInfo{
				TypeName:          globalInfo.TypeName,
				FunctionTypeValue: true,
				FunctionValue:     globalInfo.FunctionValue,
				FunctionParamTypes: append(
					[]string(nil),
					globalInfo.FunctionParamTypes...),
				FunctionParamOwnership: append(
					[]string(nil),
					globalInfo.FunctionParamOwnership...),
				FunctionReturnType: globalInfo.FunctionReturnType,
				FunctionThrowsType: globalInfo.FunctionThrowsType,
				FunctionEffects: append(
					[]string(nil),
					globalInfo.FunctionEffects...),
			}
			if err := validateCallbackSignatureForLocal(
				globalSig,
				globalLocal,
				calleeSig,
				paramIndex,
				arg.Pos(),
				callbackArgumentName(arg),
				types,
				deferEffectValidation,
			); err != nil {
				return "", "", err
			}
			if err := validateCallbackClauseCompatibility(
				globalSig,
				calleeSig,
				calleeName,
				arg.Pos(),
				callbackArgumentName(arg),
			); err != nil {
				return "", "", err
			}
			return globalInfo.TypeName, globalInfo.FunctionValue, nil
		}
	}
	id, ok := arg.(*frontend.IdentExpr)
	if !ok {
		return "", "", unsupportedCallbackArgumentSourceError(arg.Pos(), calleeName)
	}
	if localInfo, ok := locals[id.Name]; ok {
		if analysis != nil && localInfo.FunctionTouchesMutableGlobals {
			analysis.touchesMutableGlobals = true
		}
		if !localInfo.FunctionTypeValue {
			if localInfo.FunctionValue == "" {
				return "", "", unsupportedCallbackArgumentSourceError(
					arg.Pos(),
					calleeName,
				)
			}
			if localInfo.GenericFunctionValue {
				return "", "", unsupportedGenericCallbackSymbolError(arg.Pos(), id.Name)
			}
			localSig, ok := funcs[localInfo.FunctionValue]
			if !ok {
				return "", "", fmt.Errorf(
					"%s: unknown callback function symbol '%s'",
					frontend.FormatPos(arg.Pos()),
					localInfo.FunctionValue,
				)
			}
			if localSig.ThrowsType != "" &&
				callbackExpectedThrowsType(calleeSig, paramIndex) == "" {
				return "", "", unsupportedThrowingCallbackSymbolError(
					arg.Pos(),
					id.Name,
				)
			}
			targetInfo := functionParamLocalInfo(calleeSig, paramIndex)
			targetInfo.FunctionValue = localInfo.FunctionValue
			targetInfo.FunctionCaptures = append(
				[]frontend.ClosureCapture(nil),
				localInfo.FunctionCaptures...)
			targetInfo.CallableContract = cloneCallableContract(
				localInfo.CallableContract,
			)
			if len(targetInfo.FunctionCaptures) > 0 {
				captureSlots, err := functionCaptureSlotCount(
					targetInfo.FunctionCaptures,
					types,
				)
				if err != nil {
					return "", "", err
				}
				if captureSlots > FnPtrEnvSlotCount {
					escapeKind, handleValue, err := requireCallableContractForOversizedCaptures(
						id.At,
						id.Name,
						targetInfo.FunctionCaptures,
						targetInfo.CallableContract,
						types,
					)
					if err != nil {
						return "", "", err
					}
					targetInfo.FunctionEscapeKind = escapeKind
					targetInfo.FunctionHandleValue = handleValue
				}
			}
			if err := validateCallbackSignatureForLocal(
				localSig,
				targetInfo,
				calleeSig,
				paramIndex,
				arg.Pos(),
				id.Name,
				types,
				deferEffectValidation,
			); err != nil {
				return "", "", err
			}
			if err := validateCallbackClauseCompatibility(
				localSig,
				calleeSig,
				calleeName,
				arg.Pos(),
				id.Name,
			); err != nil {
				return "", "", err
			}
			return targetInfo.TypeName, localInfo.FunctionValue, nil
		}
		if localInfo.FunctionValue == "" {
			paramSlots, err := functionParamSlotCount(
				localInfo.FunctionParamTypes,
				types,
			)
			if err != nil {
				return "", "", err
			}
			callbackSig, err := buildInterfaceFuncSig(id.Name, funcSigSpec{
				ParamTypes: append(
					[]string(nil),
					localInfo.FunctionParamTypes...),
				ParamOwnership: append(
					[]string(nil),
					localInfo.FunctionParamOwnership...),
				ParamSlots:          paramSlots,
				ReturnType:          localInfo.FunctionReturnType,
				ThrowsType:          localInfo.FunctionThrowsType,
				ReturnRegionParam:   regionNone,
				ReturnResourceParam: regionNone,
				Effects: append(
					[]string(nil),
					localInfo.FunctionEffects...),
			}, types)
			if err != nil {
				return "", "", err
			}
			if err := validateCallbackSignatureForLocal(
				callbackSig,
				localInfo,
				calleeSig,
				paramIndex,
				arg.Pos(),
				id.Name,
				types,
				deferEffectValidation,
			); err != nil {
				return "", "", err
			}
			if err := validateCallbackClauseCompatibility(
				callbackSig,
				calleeSig,
				calleeName,
				arg.Pos(),
				id.Name,
			); err != nil {
				return "", "", err
			}
			return "fnptr", "", nil
		}
		if localInfo.GenericFunctionValue {
			return "", "", unsupportedGenericCallbackSymbolError(arg.Pos(), id.Name)
		}
		localSig, ok := funcs[localInfo.FunctionValue]
		if !ok {
			return "", "", fmt.Errorf(
				"%s: unknown callback function symbol '%s'",
				frontend.FormatPos(arg.Pos()),
				localInfo.FunctionValue,
			)
		}
		if err := validateCallbackSignatureForLocal(
			localSig,
			localInfo,
			calleeSig,
			paramIndex,
			arg.Pos(),
			id.Name,
			types,
			deferEffectValidation,
		); err != nil {
			return "", "", err
		}
		if err := validateCallbackClauseCompatibility(
			localSig,
			calleeSig,
			calleeName,
			arg.Pos(),
			id.Name,
		); err != nil {
			return "", "", err
		}
		return localInfo.TypeName, localInfo.FunctionValue, nil
	}
	if globalInfo, ok := globals[id.Name]; ok {
		if analysis != nil && globalInfo.Mutable {
			analysis.touchesMutableGlobals = true
		}
		if !globalInfo.FunctionTypeValue || globalInfo.FunctionValue == "" {
			return "", "", unsupportedCallbackArgumentSourceError(arg.Pos(), calleeName)
		}
		globalSig, ok := funcs[globalInfo.FunctionValue]
		if !ok {
			return "", "", fmt.Errorf(
				"%s: unknown callback function symbol '%s'",
				frontend.FormatPos(arg.Pos()),
				globalInfo.FunctionValue,
			)
		}
		globalLocal := LocalInfo{
			TypeName:          globalInfo.TypeName,
			FunctionTypeValue: true,
			FunctionValue:     globalInfo.FunctionValue,
			FunctionParamTypes: append(
				[]string(nil),
				globalInfo.FunctionParamTypes...),
			FunctionParamOwnership: append(
				[]string(nil),
				globalInfo.FunctionParamOwnership...),
			FunctionReturnType: globalInfo.FunctionReturnType,
			FunctionThrowsType: globalInfo.FunctionThrowsType,
			FunctionEffects: append(
				[]string(nil),
				globalInfo.FunctionEffects...),
		}
		if err := validateCallbackSignatureForLocal(
			globalSig,
			globalLocal,
			calleeSig,
			paramIndex,
			arg.Pos(),
			id.Name,
			types,
			deferEffectValidation,
		); err != nil {
			return "", "", err
		}
		if err := validateCallbackClauseCompatibility(
			globalSig,
			calleeSig,
			calleeName,
			arg.Pos(),
			id.Name,
		); err != nil {
			return "", "", err
		}
		return globalInfo.TypeName, globalInfo.FunctionValue, nil
	}

	resolved, err := resolveCheckedCallName(id.Name, funcs, module, imports, id.At)
	if err != nil {
		return "", "", unsupportedCallbackArgumentSourceError(arg.Pos(), calleeName)
	}
	sig, ok := funcs[resolved]
	if !ok {
		return "", "", unsupportedCallbackArgumentSourceError(arg.Pos(), calleeName)
	}
	if err := ensureFuncVisible(resolved, sig, module, id.At); err != nil {
		return "", "", err
	}
	if sig.Generic {
		return "", "", unsupportedGenericCallbackSymbolError(arg.Pos(), id.Name)
	}
	if sig.ThrowsType != "" && callbackExpectedThrowsType(calleeSig, paramIndex) == "" {
		return "", "", unsupportedThrowingCallbackSymbolError(arg.Pos(), id.Name)
	}
	if err := validateCallbackSignature(
		sig,
		calleeSig,
		paramIndex,
		arg.Pos(),
		id.Name,
		deferEffectValidation,
	); err != nil {
		return "", "", err
	}
	if err := validateCallbackClauseCompatibility(
		sig,
		calleeSig,
		calleeName,
		arg.Pos(),
		id.Name,
	); err != nil {
		return "", "", err
	}
	return "fnptr", resolved, nil
}

func unsupportedCallbackArgumentSourceError(
	pos frontend.Position,
	calleeName string,
) error {
	return fmt.Errorf(
		("%s: callback argument for '%s' must be a supported fnptr " +
			"source: closure literal, function-typed local/global/struct " +
			"field, direct named function/closure symbol, or " +
			"function-typed return call"),
		frontend.FormatPos(pos),
		calleeName,
	)
}

func unsupportedCallbackCaptureError(
	pos frontend.Position,
	rawName string,
	envSlots int,
) error {
	if envSlots > FnPtrEnvSlotCount {
		return fmt.Errorf(
			("%s: callback argument '%s' captures %d environment slots; " +
				"captured callback arguments support at most %d fnptr " +
				"environment slots within the supported fnptr ABI"),
			frontend.FormatPos(pos),
			rawName,
			envSlots,
			FnPtrEnvSlotCount,
		)
	}
	return fmt.Errorf(
		("%s: callback argument '%s' captures local values; captured " +
			"function values cannot be passed as callback arguments in " +
			"this MVP; closure lifetime/ABI evidence is only available " +
			"for local direct calls"),
		frontend.FormatPos(pos),
		rawName,
	)
}

func unsupportedClosureLiteralCallbackCaptureError(
	pos frontend.Position,
	envSlots int,
) error {
	if envSlots > FnPtrEnvSlotCount {
		return fmt.Errorf(
			("%s: callback argument 'closure literal' captures %d " +
				"environment slots; captured callback arguments support at " +
				"most %d fnptr environment slots within the supported fnptr " +
				"ABI"),
			frontend.FormatPos(pos),
			envSlots,
			FnPtrEnvSlotCount,
		)
	}
	return fmt.Errorf(
		("%s: callback argument 'closure literal' captures local " +
			"values; captured function values cannot be passed as " +
			"callback arguments in this MVP; closure lifetime/ABI " +
			"evidence is only available for local direct calls"),
		frontend.FormatPos(pos),
	)
}

func unsupportedFunctionTypedCallCaptureError(
	pos frontend.Position,
	rawName string,
	envSlots int,
) error {
	if envSlots > FnPtrEnvSlotCount {
		return fmt.Errorf(
			("%s: function-typed callback '%s' captures %d environment " +
				"slots; direct function-typed calls support at most %d fnptr " +
				"environment slots within the supported fnptr ABI"),
			frontend.FormatPos(pos),
			rawName,
			envSlots,
			FnPtrEnvSlotCount,
		)
	}
	return fmt.Errorf(
		"%s: function-typed callback '%s' has unsupported captured environment size",
		frontend.FormatPos(pos),
		rawName,
	)
}

func unsupportedFunctionFieldCallCaptureError(
	pos frontend.Position,
	rawName string,
	envSlots int,
) error {
	if envSlots > FnPtrEnvSlotCount {
		return fmt.Errorf(
			("%s: function-typed struct field call '%s' captures %d " +
				"environment slots; direct struct-field calls support at " +
				"most %d fnptr environment slots within the supported fnptr " +
				"ABI"),
			frontend.FormatPos(pos),
			rawName,
			envSlots,
			FnPtrEnvSlotCount,
		)
	}
	return fmt.Errorf(
		"%s: function-typed struct field call '%s' has unsupported captured environment size",
		frontend.FormatPos(pos),
		rawName,
	)
}

func unsupportedEnumPayloadCallCaptureError(
	pos frontend.Position,
	rawName string,
	envSlots int,
) error {
	if envSlots > FnPtrEnvSlotCount {
		return fmt.Errorf(
			("%s: function-typed enum payload binding '%s' captures %d " +
				"environment slots; direct enum-payload calls support at " +
				"most %d fnptr environment slots within the supported fnptr " +
				"ABI"),
			frontend.FormatPos(pos),
			rawName,
			envSlots,
			FnPtrEnvSlotCount,
		)
	}
	return fmt.Errorf(
		"%s: function-typed enum payload binding '%s' has unsupported captured environment size",
		frontend.FormatPos(pos),
		rawName,
	)
}

func validateCallbackSignatureForLocal(
	callbackSig FuncSig,
	localInfo LocalInfo,
	calleeSig FuncSig,
	paramIndex int,
	pos frontend.Position,
	rawName string,
	types map[string]*TypeInfo,
	deferEffectValidation bool,
) error {
	if localInfo.FunctionReturnType != "" {
		explicitSlots, err := functionParamSlotCount(
			localInfo.FunctionParamTypes,
			types,
		)
		if err != nil {
			return err
		}
		hiddenSlots := callbackSig.ParamSlots - explicitSlots
		if hiddenSlots < 0 ||
			(hiddenSlots > FnPtrEnvSlotCount && !localInfo.FunctionHandleValue) {
			return unsupportedCallbackCaptureError(pos, rawName, hiddenSlots)
		}
		visibleSig := callbackSig
		visibleSig.ParamTypes = append([]string(nil), localInfo.FunctionParamTypes...)
		visibleSig.ParamOwnership = append(
			[]string(nil),
			localInfo.FunctionParamOwnership...)
		visibleSig.ParamSlots = explicitSlots
		visibleSig.ReturnType = localInfo.FunctionReturnType
		return validateCallbackSignature(
			visibleSig,
			calleeSig,
			paramIndex,
			pos,
			rawName,
			deferEffectValidation,
		)
	}
	if len(localInfo.FunctionCaptures) == 0 {
		return validateCallbackSignature(
			callbackSig,
			calleeSig,
			paramIndex,
			pos,
			rawName,
			deferEffectValidation,
		)
	}
	captureSlots := 0
	for _, capture := range localInfo.FunctionCaptures {
		info, err := ensureTypeInfo(capture.Type.Name, types)
		if err != nil {
			return err
		}
		captureSlots += info.SlotCount
	}
	if captureSlots < 1 || captureSlots > FnPtrEnvSlotCount {
		return unsupportedCallbackCaptureError(pos, rawName, captureSlots)
	}
	trimmed := callbackSig
	trimmed.ParamTypes = append([]string(nil), localInfo.FunctionParamTypes...)
	trimmed.ParamOwnership = append([]string(nil), localInfo.FunctionParamOwnership...)
	trimmed.ParamSlots -= captureSlots
	return validateCallbackSignature(
		trimmed,
		calleeSig,
		paramIndex,
		pos,
		rawName,
		deferEffectValidation,
	)
}

func validateCallbackSignatureForField(
	callbackSig FuncSig,
	fieldInfo FunctionFieldInfo,
	calleeSig FuncSig,
	paramIndex int,
	pos frontend.Position,
	rawName string,
	types map[string]*TypeInfo,
	deferEffectValidation bool,
) error {
	if fieldInfo.FunctionReturnType == "" {
		return validateCallbackSignature(
			callbackSig,
			calleeSig,
			paramIndex,
			pos,
			rawName,
			deferEffectValidation,
		)
	}
	explicitSlots, err := functionParamSlotCount(fieldInfo.FunctionParamTypes, types)
	if err != nil {
		return err
	}
	hiddenSlots := callbackSig.ParamSlots - explicitSlots
	if hiddenSlots < 0 ||
		(hiddenSlots > FnPtrEnvSlotCount && !fieldInfo.FunctionHandleValue) {
		return unsupportedCallbackCaptureError(pos, rawName, hiddenSlots)
	}
	visibleSig := callbackSig
	visibleSig.ParamTypes = append([]string(nil), fieldInfo.FunctionParamTypes...)
	visibleSig.ParamOwnership = append(
		[]string(nil),
		fieldInfo.FunctionParamOwnership...)
	visibleSig.ParamSlots = explicitSlots
	visibleSig.ReturnType = fieldInfo.FunctionReturnType
	return validateCallbackSignature(
		visibleSig,
		calleeSig,
		paramIndex,
		pos,
		rawName,
		deferEffectValidation,
	)
}

func functionParamSlotCount(
	typeNames []string,
	types map[string]*TypeInfo,
) (int, error) {
	slots := 0
	for _, typeName := range typeNames {
		info, err := ensureTypeInfo(typeName, types)
		if err != nil {
			return 0, err
		}
		slots += info.SlotCount
	}
	return slots, nil
}

func resolveFunctionFieldCall(
	name string,
	locals map[string]LocalInfo,
) (FunctionFieldInfo, bool, error) {
	localName, fieldPath, dotted := strings.Cut(name, ".")
	if !dotted {
		return FunctionFieldInfo{}, false, nil
	}
	local, ok := locals[localName]
	if !ok || len(local.FunctionFields) == 0 {
		return FunctionFieldInfo{}, false, nil
	}
	field, ok := local.FunctionFields[fieldPath]
	return field, ok, nil
}

func resolveFunctionFieldArgument(
	expr frontend.Expr,
	locals map[string]LocalInfo,
) (FunctionFieldInfo, bool, error) {
	name := callbackArgumentName(expr)
	if name == "" {
		return FunctionFieldInfo{}, false, nil
	}
	return resolveFunctionFieldCall(name, locals)
}

func callbackArgumentName(expr frontend.Expr) string {
	return semanticsexpressions.CallbackArgumentName(expr)
}

func validateCallbackSignature(
	callbackSig FuncSig,
	calleeSig FuncSig,
	paramIndex int,
	pos frontend.Position,
	rawName string,
	deferEffectValidation bool,
) error {
	if paramIndex >= len(calleeSig.ParamFunctionParams) ||
		paramIndex >= len(calleeSig.ParamFunctionReturns) {
		return nil
	}
	wantParams := calleeSig.ParamFunctionParams[paramIndex]
	wantReturn := calleeSig.ParamFunctionReturns[paramIndex]
	wantReturnOwnership := ""
	if paramIndex < len(calleeSig.ParamFunctionReturnOwnership) {
		wantReturnOwnership = calleeSig.ParamFunctionReturnOwnership[paramIndex]
	}
	wantThrows := callbackExpectedThrowsType(calleeSig, paramIndex)
	wantEffects := []string(nil)
	if paramIndex < len(calleeSig.ParamFunctionEffects) {
		wantEffects = calleeSig.ParamFunctionEffects[paramIndex]
	}
	if len(wantParams) != len(callbackSig.ParamTypes) {
		return fmt.Errorf(
			"%s: callback function symbol '%s' has incompatible parameter count: expected %d, got %d",
			frontend.FormatPos(pos),
			rawName,
			len(wantParams),
			len(callbackSig.ParamTypes),
		)
	}
	wantOwnership := []string(nil)
	if paramIndex < len(calleeSig.ParamFunctionOwnership) {
		wantOwnership = calleeSig.ParamFunctionOwnership[paramIndex]
	}
	if err := validateFunctionTypeParamOwnership(
		wantOwnership,
		callbackSig.ParamOwnership,
		len(wantParams),
		pos,
		"callback function symbol",
		rawName,
	); err != nil {
		return err
	}
	for i := range wantParams {
		if wantParams[i] != callbackSig.ParamTypes[i] {
			return fmt.Errorf(
				"%s: callback function symbol '%s' parameter %d type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(pos),
				rawName,
				i+1,
				wantParams[i],
				callbackSig.ParamTypes[i],
			)
		}
	}
	if wantReturn != "" && wantReturn != callbackSig.ReturnType {
		return fmt.Errorf(
			"%s: callback function symbol '%s' return type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			rawName,
			wantReturn,
			callbackSig.ReturnType,
		)
	}
	if wantReturnOwnership != callbackSig.ReturnOwnership {
		return fmt.Errorf(
			"%s: callback function symbol '%s' return ownership mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			rawName,
			ownershipDisplay(wantReturnOwnership),
			ownershipDisplay(callbackSig.ReturnOwnership),
		)
	}
	if wantThrows != callbackSig.ThrowsType {
		return fmt.Errorf(
			"%s: callback function symbol '%s' throws type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(pos),
			rawName,
			wantThrows,
			callbackSig.ThrowsType,
		)
	}
	if !deferEffectValidation {
		if err := validateFunctionTypeCallableEffects(
			wantEffects,
			callbackSig.Effects,
			pos,
			"callback function symbol",
			rawName,
		); err != nil {
			return err
		}
	}
	return nil
}

func callbackExpectedThrowsType(calleeSig FuncSig, paramIndex int) string {
	if paramIndex >= 0 && paramIndex < len(calleeSig.ParamFunctionThrows) {
		return calleeSig.ParamFunctionThrows[paramIndex]
	}
	return ""
}

func validateFunctionTypedThrowCall(
	throwsType string,
	e *frontend.CallExpr,
	state *regionState,
) error {
	isTryCall := state != nil && state.allowThrowDepth > 0 && state.allowThrowCall == e
	isCatchCall := state != nil && state.allowCatchDepth > 0 &&
		state.allowCatchCall == e
	if throwsType == "" {
		if isTryCall {
			return fmt.Errorf(
				"%s: try expects a throwing function call",
				frontend.FormatPos(e.At),
			)
		}
		if isCatchCall {
			return fmt.Errorf(
				"%s: catch expects a throwing function call",
				frontend.FormatPos(e.At),
			)
		}
		return nil
	}
	if !isTryCall && !isCatchCall {
		return fmt.Errorf(
			"%s: call to throwing function '%s' requires try",
			frontend.FormatPos(e.At),
			e.Name,
		)
	}
	if isTryCall && state.throwType == "" {
		return fmt.Errorf(
			"%s: try is only allowed in throwing functions",
			frontend.FormatPos(e.At),
		)
	}
	if isTryCall && !typesCompatibleWithNullPtr(state.throwType, throwsType, e) {
		return fmt.Errorf(
			"%s: thrown error type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(e.At),
			state.throwType,
			throwsType,
		)
	}
	return nil
}
