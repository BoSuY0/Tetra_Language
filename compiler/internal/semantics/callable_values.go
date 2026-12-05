package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
	semanticsresources "tetra_language/compiler/internal/semantics/resources"
)

func validateFunctionTypeLiteralBinding(
	name string,
	declared frontend.TypeRef,
	closure *frontend.ClosureExpr,
	locals map[string]LocalInfo,
	module string,
	imports map[string]string,
) error {
	if declared.Kind != frontend.TypeRefFunction {
		return nil
	}
	if closure == nil || closure.Decl == nil {
		return fmt.Errorf(
			("%s: function-typed local '%s' must be initialized with a " +
				"non-capturing closure literal in this MVP"),
			frontend.FormatPos(declared.At),
			name,
		)
	}
	if len(closure.Decl.TypeParams) > 0 {
		return fmt.Errorf(
			"%s: generic closure literals are not supported for function-typed local '%s' in this MVP",
			frontend.FormatPos(closure.At),
			name,
		)
	}
	declaredEffects, err := functionTypeRefEffects(declared, declared.At)
	if err != nil {
		return err
	}
	closureEffects, err := normalizeEffects(closure.Decl.Uses, closure.Decl.Pos)
	if err != nil {
		return err
	}
	if err := validateFunctionTypeCallableEffects(
		declaredEffects,
		closureEffects,
		closure.At,
		"function-typed local",
		name,
	); err != nil {
		return err
	}
	explicitParams := explicitClosureParams(closure)
	if len(explicitParams) != len(declared.Params) {
		return fmt.Errorf(
			"%s: function-typed local '%s' parameter count mismatch: expected %d, got %d",
			frontend.FormatPos(closure.At),
			name,
			len(declared.Params),
			len(explicitParams),
		)
	}
	if err := validateFunctionTypeParamOwnership(
		functionTypeRefParamOwnership(declared),
		paramDeclOwnership(explicitParams),
		len(declared.Params),
		closure.At,
		"function-typed local",
		name,
	); err != nil {
		return err
	}
	for i := range declared.Params {
		want, err := resolveTypeName(&declared.Params[i], module, imports)
		if err != nil {
			return err
		}
		got, err := resolveTypeName(&explicitParams[i].Type, module, imports)
		if err != nil {
			return err
		}
		if want != got {
			return fmt.Errorf(
				"%s: function-typed local '%s' parameter %d type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(closure.Decl.Params[i].At),
				name,
				i+1,
				want,
				got,
			)
		}
	}
	if declared.Return == nil {
		return fmt.Errorf(
			"%s: missing function return type",
			frontend.FormatPos(declared.At),
		)
	}
	wantRet, err := resolveTypeName(declared.Return, module, imports)
	if err != nil {
		return err
	}
	gotRet, err := resolveTypeName(&closure.Decl.ReturnType, module, imports)
	if err != nil {
		return err
	}
	if wantRet != gotRet {
		return fmt.Errorf(
			"%s: function-typed local '%s' return type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(closure.At),
			name,
			wantRet,
			gotRet,
		)
	}
	if declared.ReturnOwnership != closure.Decl.ReturnOwnership {
		return fmt.Errorf(
			"%s: function-typed local '%s' return ownership mismatch: expected '%s', got '%s'",
			frontend.FormatPos(closure.At),
			name,
			ownershipDisplay(declared.ReturnOwnership),
			ownershipDisplay(closure.Decl.ReturnOwnership),
		)
	}
	wantThrows, err := functionTypeRefThrowsType(declared, module, imports)
	if err != nil {
		return err
	}
	gotThrows := ""
	if closure.Decl.HasThrows {
		gotThrows, err = resolveTypeName(&closure.Decl.Throws, module, imports)
		if err != nil {
			return err
		}
	}
	if wantThrows != gotThrows {
		return fmt.Errorf(
			"%s: function-typed local '%s' throws type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(closure.At),
			name,
			wantThrows,
			gotThrows,
		)
	}
	return nil
}

func explicitClosureParams(closure *frontend.ClosureExpr) []frontend.ParamDecl {
	if closure == nil || closure.Decl == nil {
		return nil
	}
	params := closure.Decl.Params
	if captureCount := len(closure.Captures); captureCount > 0 &&
		captureCount <= len(params) {
		return params[:len(params)-captureCount]
	}
	return params
}

func validateFunctionTypeStructFieldBinding(
	localName string,
	field FieldInfo,
	init frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (FunctionFieldInfo, error) {
	if !field.FunctionTypeValue {
		return FunctionFieldInfo{}, nil
	}
	resolved := ""
	paramName := ""
	captures := []frontend.ClosureCapture(nil)
	escapeCaptures := []frontend.ClosureCapture(nil)
	directSnapshotAlias := false
	escapeKind := CallableEscapeKind("")
	handleValue := false
	var callableContract *CallableValueContractV1
	switch value := init.(type) {
	case *frontend.IdentExpr:
		source, localIdent := locals[value.Name]
		var err error
		resolved, err = validateFunctionTypeNamedSymbolBinding(
			localName+"."+field.Name,
			field.FunctionTypeRef,
			value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			true,
			unsupportedGenericFunctionTypedStructFieldInitializerError,
		)
		if err != nil {
			return FunctionFieldInfo{}, err
		}
		captures = append([]frontend.ClosureCapture(nil), source.FunctionCaptures...)
		escapeCaptures = append([]frontend.ClosureCapture(nil), source.FunctionEscapeCaptures...)
		directSnapshotAlias = source.FunctionDirectSnapshotAlias
		escapeKind = source.FunctionEscapeKind
		handleValue = source.FunctionHandleValue
		callableContract = cloneCallableContract(source.CallableContract)
		if source.FunctionTypeValue && source.FunctionValue == "" {
			paramName = source.FunctionParamName
			if paramName == "" {
				paramName = value.Name
			}
		}
		if resolved != "" && !localIdent {
			value.Name = resolved
		}
	case *frontend.FieldAccessExpr:
		fieldInfo, ok, err := resolveFunctionFieldArgument(value, locals)
		target := ""
		if err != nil {
			return FunctionFieldInfo{}, err
		}
		if ok && fieldInfo.FunctionValue != "" {
			target = fieldInfo.FunctionValue
			captures = append([]frontend.ClosureCapture(nil), fieldInfo.FunctionCaptures...)
			escapeCaptures = append([]frontend.ClosureCapture(nil), fieldInfo.FunctionEscapeCaptures...)
			directSnapshotAlias = fieldInfo.FunctionDirectSnapshotAlias
			escapeKind = fieldInfo.FunctionEscapeKind
			handleValue = fieldInfo.FunctionHandleValue
			callableContract = cloneCallableContract(fieldInfo.CallableContract)
		} else if ok && functionFieldInfoHasTargetSet(fieldInfo) {
			paramName = fieldInfo.FunctionParamName
			captures = append([]frontend.ClosureCapture(nil), fieldInfo.FunctionCaptures...)
			escapeCaptures = append([]frontend.ClosureCapture(nil), fieldInfo.FunctionEscapeCaptures...)
			directSnapshotAlias = fieldInfo.FunctionDirectSnapshotAlias
			escapeKind = fieldInfo.FunctionEscapeKind
			handleValue = fieldInfo.FunctionHandleValue
			callableContract = cloneCallableContract(fieldInfo.CallableContract)
			fieldSig, err := functionFieldInfoSig(fieldInfo)
			if err != nil {
				return FunctionFieldInfo{}, err
			}
			if err := validateFunctionInfoAssignable(
				localName+"."+field.Name,
				functionFieldLocalInfo(field),
				fieldSig,
				value.At,
			); err != nil {
				return FunctionFieldInfo{}, err
			}
		} else if globalInfo, _, globalOK, err := resolveFunctionTypedGlobalFieldAccess(
			value,
			globals,
			funcs,
		); err != nil {
			return FunctionFieldInfo{}, err
		} else if globalOK {
			target = globalInfo.FunctionValue
		} else if imported, importedOK := resolveImportedFunctionFieldAccess(
			value,
			funcs,
			module,
			imports,
		); importedOK {
			target = imported
		} else {
			return FunctionFieldInfo{}, unsupportedFunctionTypedStructFieldInitializerSourceError(
				value.At,
				localName,
				field.Name,
			)
		}
		if target != "" {
			targetSig, ok := funcs[target]
			if !ok {
				return FunctionFieldInfo{}, fmt.Errorf(
					"%s: unknown function symbol '%s'",
					frontend.FormatPos(value.At),
					target,
				)
			}
			if targetSig.Generic {
				return FunctionFieldInfo{}, unsupportedGenericFunctionTypedStructFieldInitializerError(
					value.At,
					callbackArgumentName(value),
					localName+"."+field.Name,
				)
			}
			if err := validateFunctionTypeSymbolSignature(
				localName+"."+field.Name,
				field.FunctionTypeRef,
				targetSig,
				module,
				imports,
				value.At,
			); err != nil {
				return FunctionFieldInfo{}, err
			}
			resolved = target
		}
	case *frontend.CallExpr:
		var err error
		resolved, err = validateFunctionTypeReturnCallBinding(
			localName+"."+field.Name,
			field.FunctionTypeRef,
			value,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return FunctionFieldInfo{}, err
		}
		metadataValue, metadataCaptures, metadataEscapeCaptures, metadataParamName, err :=
			functionAssignmentMetadataWithReturnParamRefs(
				value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
		if err != nil {
			return FunctionFieldInfo{}, err
		}
		if metadataValue != "" {
			resolved = metadataValue
		}
		paramName = metadataParamName
		captures = append([]frontend.ClosureCapture(nil), metadataCaptures...)
		escapeCaptures = append([]frontend.ClosureCapture(nil), metadataEscapeCaptures...)
		if callSig, ok := funcs[value.Name]; ok && callSig.ReturnFunctionHandleValue {
			escapeKind = callSig.ReturnFunctionEscapeKind
			handleValue = callSig.ReturnFunctionHandleValue
		}
		callableContract, err = functionAssignmentCallableContract(
			value,
			locals,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return FunctionFieldInfo{}, err
		}
	case *frontend.ClosureExpr:
		target := functionFieldLocalInfo(field)
		if err := validateFunctionTypedClosureAssignment(
			localName+"."+field.Name,
			target,
			value,
			locals,
			funcs,
			types,
			module,
			imports,
			callableBoundaryStructField,
			value.At,
		); err != nil {
			return FunctionFieldInfo{}, err
		}
		if len(value.Captures) > 0 {
			captureSlots, err := functionCaptureSlotCount(value.Captures, types)
			if err != nil {
				return FunctionFieldInfo{}, err
			}
			if captureSlots > FnPtrEnvSlotCount {
				callableContract, _ = closureCallableContract(value, funcs, module)
				var err error
				escapeKind, handleValue, err = requireCallableContractForOversizedCaptures(
					value.At,
					localName+"."+field.Name,
					value.Captures,
					callableContract,
					types,
				)
				if err != nil {
					return FunctionFieldInfo{}, err
				}
			}
			if callableContract == nil {
				callableContract, _ = closureCallableContract(value, funcs, module)
			}
		}
		resolved = closureFunctionValueName(value, funcs, module)
		captures = append([]frontend.ClosureCapture(nil), value.Captures...)
		directSnapshotAlias = len(value.Captures) > 0
	default:
		return FunctionFieldInfo{}, unsupportedFunctionTypedStructFieldInitializerSourceError(
			init.Pos(),
			localName,
			field.Name,
		)
	}
	touchesMutableGlobals, err := functionAssignmentValueTouchesMutableGlobals(
		init,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return FunctionFieldInfo{}, err
	}
	return FunctionFieldInfo{
		FunctionValue:                 resolved,
		FunctionParamName:             paramName,
		FunctionCaptures:              captures,
		FunctionEscapeCaptures:        escapeCaptures,
		FunctionTouchesMutableGlobals: touchesMutableGlobals,
		FunctionReturnSnapshotAlias: isFunctionReturnSnapshotAlias(
			init,
			funcs,
			captures,
			escapeCaptures,
			paramName,
		),
		FunctionDirectSnapshotAlias: directSnapshotAlias,
		FunctionEscapeKind:          escapeKind,
		FunctionHandleValue:         handleValue,
		FunctionParamTypes:          append([]string(nil), field.FunctionParamTypes...),
		FunctionParamOwnership: append(
			[]string(nil),
			field.FunctionParamOwnership...),
		FunctionReturnType:      field.FunctionReturnType,
		FunctionReturnOwnership: field.FunctionReturnOwnership,
		FunctionThrowsType:      field.FunctionThrowsType,
		FunctionEffects:         append([]string(nil), field.FunctionEffects...),
		CallableContract:        cloneCallableContract(callableContract),
	}, nil
}

func unsupportedFunctionTypedStructFieldInitializerSourceError(
	pos frontend.Position,
	localName, fieldName string,
) error {
	return fmt.Errorf(
		("%s: function-typed struct field '%s.%s' initializer must be " +
			"a supported fnptr source: closure literal, function-typed " +
			"local/global/struct field, direct named function/closure " +
			"symbol, or function-typed return call"),
		frontend.FormatPos(pos),
		localName,
		fieldName,
	)
}

func functionFieldLocalInfo(field FieldInfo) LocalInfo {
	return LocalInfo{
		SlotCount:               field.SlotCount,
		TypeName:                field.TypeName,
		FunctionTypeValue:       field.FunctionTypeValue,
		FunctionParamTypes:      append([]string(nil), field.FunctionParamTypes...),
		FunctionParamOwnership:  append([]string(nil), field.FunctionParamOwnership...),
		FunctionReturnType:      field.FunctionReturnType,
		FunctionReturnOwnership: field.FunctionReturnOwnership,
		FunctionThrowsType:      field.FunctionThrowsType,
		FunctionEffects:         append([]string(nil), field.FunctionEffects...),
	}
}

func functionFieldInfoFromField(field FieldInfo) FunctionFieldInfo {
	return FunctionFieldInfo{
		FunctionParamTypes:      append([]string(nil), field.FunctionParamTypes...),
		FunctionParamOwnership:  append([]string(nil), field.FunctionParamOwnership...),
		FunctionReturnType:      field.FunctionReturnType,
		FunctionReturnOwnership: field.FunctionReturnOwnership,
		FunctionThrowsType:      field.FunctionThrowsType,
		FunctionEffects:         append([]string(nil), field.FunctionEffects...),
	}
}

func declaredFunctionFieldsForStructType(
	typeName string,
	types map[string]*TypeInfo,
) map[string]FunctionFieldInfo {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeStruct {
		return nil
	}
	out := map[string]FunctionFieldInfo{}
	for _, field := range info.Fields {
		if field.FunctionTypeValue {
			out[field.Name] = functionFieldInfoFromField(field)
			continue
		}
		nested := declaredFunctionFieldsForStructType(field.TypeName, types)
		for nestedName, nestedInfo := range nested {
			out[field.Name+"."+nestedName] = nestedInfo
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func functionFieldsForStructParameter(
	paramName, typeName string,
	types map[string]*TypeInfo,
) map[string]FunctionFieldInfo {
	fields := declaredFunctionFieldsForStructType(typeName, types)
	for fieldName, field := range fields {
		field.FunctionParamName = paramName + "." + fieldName
		fields[fieldName] = field
	}
	return fields
}

func declaredEnumPayloadFunctionsForType(
	typeName string,
	types map[string]*TypeInfo,
) map[string]FunctionFieldInfo {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeEnum {
		return nil
	}
	out := map[string]FunctionFieldInfo{}
	for _, enumCase := range info.EnumCases {
		for i, isFunction := range enumCase.PayloadFunctionTypes {
			if !isFunction {
				continue
			}
			out[enumPayloadFunctionKey(enumCase.Ordinal, i)] = enumPayloadFunctionInfo(
				enumCase,
				i,
				"",
			)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func enumPayloadFunctionsForEnumParameter(
	paramName, typeName string,
	types map[string]*TypeInfo,
) map[string]FunctionFieldInfo {
	payloads := declaredEnumPayloadFunctionsForType(typeName, types)
	for payloadKey, payload := range payloads {
		payload.FunctionParamName = paramName + "#" + payloadKey
		payloads[payloadKey] = payload
	}
	return payloads
}

func enumPayloadFieldKey(fieldPath, payloadKey string) string {
	if fieldPath == "" {
		return payloadKey
	}
	return fieldPath + "#" + payloadKey
}

func enumPayloadFieldMatchesPrefix(fieldKey, prefix string) bool {
	if strings.HasPrefix(fieldKey, prefix+"#") {
		return true
	}
	relative, ok := semanticsresources.Path(fieldKey).
		RelativeTo(semanticsresources.Path(prefix))
	return ok && relative != ""
}

func declaredEnumPayloadFieldsForStructType(
	typeName string,
	types map[string]*TypeInfo,
) map[string]FunctionFieldInfo {
	info, ok := types[typeName]
	if !ok || info.Kind != TypeStruct {
		return nil
	}
	out := map[string]FunctionFieldInfo{}
	for _, field := range info.Fields {
		if fieldInfo, ok := types[field.TypeName]; ok && fieldInfo.Kind == TypeEnum {
			for payloadKey, payload := range declaredEnumPayloadFunctionsForType(field.TypeName, types) {
				out[enumPayloadFieldKey(field.Name, payloadKey)] = payload
			}
			continue
		}
		nested := declaredEnumPayloadFieldsForStructType(field.TypeName, types)
		for nestedName, nestedInfo := range nested {
			out[field.Name+"."+nestedName] = nestedInfo
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func enumPayloadFieldsForStructParameter(
	paramName, typeName string,
	types map[string]*TypeInfo,
) map[string]FunctionFieldInfo {
	fields := declaredEnumPayloadFieldsForStructType(typeName, types)
	for fieldName, field := range fields {
		field.FunctionParamName = paramName + "." + fieldName
		fields[fieldName] = field
	}
	return fields
}

func closureFunctionValueName(
	closure *frontend.ClosureExpr,
	funcs map[string]FuncSig,
	module string,
) string {
	if closure == nil || closure.Name == "" {
		return ""
	}
	if _, ok := funcs[closure.Name]; ok {
		return closure.Name
	}
	if module != "" {
		qualified := qualifyName(module, closure.Name)
		if _, ok := funcs[qualified]; ok {
			return qualified
		}
	}
	return closure.Name
}

func functionFieldLocalInfoFromExpr(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
) (string, LocalInfo, bool, error) {
	name := callbackArgumentName(expr)
	baseName, fields, pos, ok := splitFieldPath(expr)
	if !ok {
		return "", LocalInfo{}, false, nil
	}
	local, ok := locals[baseName]
	if !ok {
		return "", LocalInfo{}, false, nil
	}
	if len(fields) == 0 {
		return "", LocalInfo{}, false, nil
	}
	current := local.TypeName
	var field FieldInfo
	for _, fieldName := range fields {
		typeInfo, ok := types[current]
		if !ok || typeInfo.Kind != TypeStruct {
			return "", LocalInfo{}, false, nil
		}
		var fieldOK bool
		field, fieldOK = typeInfo.FieldMap[fieldName]
		if !fieldOK {
			return "", LocalInfo{}, false, nil
		}
		current = field.TypeName
	}
	if !field.FunctionTypeValue {
		return "", LocalInfo{}, false, nil
	}
	if _, _, _, err := resolveFieldChain(local.TypeName, local.Base, fields, types, pos); err != nil {
		return "", LocalInfo{}, false, err
	}
	return name, functionFieldLocalInfo(field), true, nil
}

func functionParamLocalInfo(sig FuncSig, index int) LocalInfo {
	info := LocalInfo{
		SlotCount: FnPtrSlotCount,
		TypeName:  "fnptr",
		FunctionTypeValue: index >= 0 && index < len(sig.ParamFunctionTypes) &&
			sig.ParamFunctionTypes[index],
	}
	if info.FunctionTypeValue && index >= 0 && index < len(sig.ParamNames) {
		info.FunctionParamName = sig.ParamNames[index]
	}
	if index >= 0 && index < len(sig.ParamFunctionParams) {
		info.FunctionParamTypes = append(
			[]string(nil),
			sig.ParamFunctionParams[index]...)
	}
	if index >= 0 && index < len(sig.ParamFunctionOwnership) {
		info.FunctionParamOwnership = append(
			[]string(nil),
			sig.ParamFunctionOwnership[index]...)
	}
	if index >= 0 && index < len(sig.ParamFunctionReturns) {
		info.FunctionReturnType = sig.ParamFunctionReturns[index]
	}
	if index >= 0 && index < len(sig.ParamFunctionReturnOwnership) {
		info.FunctionReturnOwnership = sig.ParamFunctionReturnOwnership[index]
	}
	if index >= 0 && index < len(sig.ParamFunctionThrows) {
		info.FunctionThrowsType = sig.ParamFunctionThrows[index]
	}
	if index >= 0 && index < len(sig.ParamFunctionEffects) {
		info.FunctionEffects = append([]string(nil), sig.ParamFunctionEffects[index]...)
	}
	return info
}

func functionReturnLocalInfo(sig FuncSig) LocalInfo {
	return LocalInfo{
		SlotCount:          FnPtrSlotCount,
		TypeName:           "fnptr",
		FunctionTypeValue:  sig.ReturnFunctionType,
		FunctionParamName:  sig.ReturnFunctionParamName,
		FunctionParamTypes: append([]string(nil), sig.ReturnFunctionParams...),
		FunctionParamOwnership: append(
			[]string(nil),
			sig.ReturnFunctionParamOwnership...),
		FunctionReturnType:      sig.ReturnFunctionReturn,
		FunctionReturnOwnership: sig.ReturnFunctionReturnOwnership,
		FunctionThrowsType:      sig.ReturnFunctionThrows,
		FunctionEffects:         append([]string(nil), sig.ReturnFunctionEffects...),
	}
}

func functionFieldsFromStructLiteral(
	localName string,
	info *TypeInfo,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]FunctionFieldInfo, error) {
	if info == nil || info.Kind != TypeStruct {
		return nil, nil
	}
	byName := map[string]frontend.Expr{}
	if lit, ok := value.(*frontend.StructLitExpr); ok {
		byName = make(map[string]frontend.Expr, len(lit.Fields))
		for _, field := range lit.Fields {
			byName[field.Name] = field.Value
		}
	} else if call, ok := value.(*frontend.CallExpr); ok && call.Name == info.Name && len(
		call.ArgLabels,
	) == len(
		call.Args,
	) {
		byName = make(map[string]frontend.Expr, len(call.Args))
		for i, label := range call.ArgLabels {
			if label == "" {
				return nil, nil
			}
			byName[label] = call.Args[i]
		}
	} else {
		return nil, nil
	}
	out := map[string]FunctionFieldInfo{}
	for _, field := range info.Fields {
		init, ok := byName[field.Name]
		if !ok {
			continue
		}
		if field.FunctionTypeValue {
			fieldInfo, err := validateFunctionTypeStructFieldBinding(
				localName,
				field,
				init,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return nil, err
			}
			out[field.Name] = fieldInfo
			continue
		}
		nestedType, ok := types[field.TypeName]
		if !ok || nestedType.Kind != TypeStruct {
			continue
		}
		nested, err := functionFieldsFromStructLiteral(
			localName+"."+field.Name,
			nestedType,
			init,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		if len(nested) == 0 {
			nested = functionFieldsFromStructAlias(init, locals)
		}
		if len(nested) == 0 {
			nested, err = functionFieldsFromReturnCall(
				init,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				field.TypeName,
			)
			if err != nil {
				return nil, err
			}
		}
		for nestedName, nestedInfo := range nested {
			out[field.Name+"."+nestedName] = nestedInfo
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func functionFieldsFromStructAlias(
	value frontend.Expr,
	locals map[string]LocalInfo,
) map[string]FunctionFieldInfo {
	name := callbackArgumentName(value)
	if name == "" {
		return nil
	}
	parts := strings.Split(name, ".")
	if len(parts) == 0 {
		return nil
	}
	local, ok := locals[parts[0]]
	if !ok || len(local.FunctionFields) == 0 {
		return nil
	}
	prefix := strings.Join(parts[1:], ".")
	out := map[string]FunctionFieldInfo{}
	for fieldName, fieldInfo := range local.FunctionFields {
		projected := fieldName
		if prefix != "" {
			if fieldName == prefix {
				continue
			}
			prefixWithDot := prefix + "."
			if !strings.HasPrefix(fieldName, prefixWithDot) {
				continue
			}
			projected = strings.TrimPrefix(fieldName, prefixWithDot)
		}
		if projected == "" {
			continue
		}
		out[projected] = cloneFunctionFieldInfo(fieldInfo)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func functionFieldsFromReturnedStructExpr(
	returnType string,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]FunctionFieldInfo, error) {
	info, ok := types[returnType]
	if !ok || info.Kind != TypeStruct {
		return nil, nil
	}
	fields, err := functionFieldsFromStructLiteral(
		"<return>",
		info,
		value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		fields = functionFieldsFromStructAlias(value, locals)
	}
	if len(fields) == 0 {
		fields, err = functionFieldsFromReturnCall(
			value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			returnType,
		)
		if err != nil {
			return nil, err
		}
	}
	return fields, nil
}

func enumPayloadFieldsFromStructLiteral(
	info *TypeInfo,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]FunctionFieldInfo, error) {
	if info == nil || info.Kind != TypeStruct {
		return nil, nil
	}
	byName := map[string]frontend.Expr{}
	if lit, ok := value.(*frontend.StructLitExpr); ok {
		byName = make(map[string]frontend.Expr, len(lit.Fields))
		for _, field := range lit.Fields {
			byName[field.Name] = field.Value
		}
	} else if call, ok := value.(*frontend.CallExpr); ok && call.Name == info.Name && len(
		call.ArgLabels,
	) == len(
		call.Args,
	) {
		byName = make(map[string]frontend.Expr, len(call.Args))
		for i, label := range call.ArgLabels {
			if label == "" {
				return nil, nil
			}
			byName[label] = call.Args[i]
		}
	} else {
		return nil, nil
	}
	out := map[string]FunctionFieldInfo{}
	for _, field := range info.Fields {
		init, ok := byName[field.Name]
		if !ok {
			continue
		}
		fieldInfo, ok := types[field.TypeName]
		if !ok {
			continue
		}
		if fieldInfo.Kind == TypeEnum {
			payloads, err := enumPayloadFunctionsFromConstructor(
				fieldInfo,
				init,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return nil, err
			}
			if len(payloads) == 0 {
				payloads = enumPayloadFunctionsFromAlias(init, locals)
			}
			if len(payloads) == 0 {
				payloads, err = enumPayloadFunctionsFromReturnCall(
					init,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					field.TypeName,
				)
				if err != nil {
					return nil, err
				}
			}
			for payloadKey, payload := range payloads {
				out[enumPayloadFieldKey(field.Name, payloadKey)] = payload
			}
			continue
		}
		if fieldInfo.Kind != TypeStruct {
			continue
		}
		nested, err := enumPayloadFieldsFromStructLiteral(
			fieldInfo,
			init,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		if len(nested) == 0 {
			nested = enumPayloadFieldsFromStructAlias(init, locals)
		}
		if len(nested) == 0 {
			nested, err = enumPayloadFieldsFromReturnCall(
				init,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				field.TypeName,
			)
			if err != nil {
				return nil, err
			}
		}
		for nestedName, nestedInfo := range nested {
			out[field.Name+"."+nestedName] = nestedInfo
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func enumPayloadFieldsFromStructAlias(
	value frontend.Expr,
	locals map[string]LocalInfo,
) map[string]FunctionFieldInfo {
	name := callbackArgumentName(value)
	if name == "" {
		return nil
	}
	parts := strings.Split(name, ".")
	if len(parts) == 0 {
		return nil
	}
	local, ok := locals[parts[0]]
	if !ok || len(local.EnumPayloadFields) == 0 {
		return nil
	}
	prefix := strings.Join(parts[1:], ".")
	out := map[string]FunctionFieldInfo{}
	for fieldName, fieldInfo := range local.EnumPayloadFields {
		projected := fieldName
		if prefix != "" {
			prefixWithDot := prefix + "."
			if !strings.HasPrefix(fieldName, prefixWithDot) {
				continue
			}
			projected = strings.TrimPrefix(fieldName, prefixWithDot)
		}
		if projected == "" {
			continue
		}
		out[projected] = cloneFunctionFieldInfo(fieldInfo)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func enumPayloadFieldsFromReturnedStructExpr(
	returnType string,
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]FunctionFieldInfo, error) {
	info, ok := types[returnType]
	if !ok || info.Kind != TypeStruct {
		return nil, nil
	}
	fields, err := enumPayloadFieldsFromStructLiteral(
		info,
		value,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
	)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		fields = enumPayloadFieldsFromStructAlias(value, locals)
	}
	if len(fields) == 0 {
		fields, err = enumPayloadFieldsFromReturnCall(
			value,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			returnType,
		)
		if err != nil {
			return nil, err
		}
	}
	return fields, nil
}

func enumPayloadFieldsFromReturnCall(
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	expectedType string,
) (map[string]FunctionFieldInfo, error) {
	call, ok := value.(*frontend.CallExpr)
	if !ok {
		return nil, nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return nil, nil
	}
	sig, ok := funcs[resolved]
	if !ok || sig.ReturnType != expectedType {
		return nil, nil
	}
	if len(sig.ReturnEnumPayloadFields) == 0 {
		argumentCaptures, err := capturedFunctionTypedCallArgumentMetadata(
			sig,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		structArgumentCaptures, err := capturedFunctionTypedStructCallArgumentMetadata(
			sig,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		enumArgumentCaptures, err := capturedFunctionTypedEnumCallArgumentMetadata(
			sig,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		argumentCaptures = append(argumentCaptures, structArgumentCaptures...)
		argumentCaptures = append(argumentCaptures, enumArgumentCaptures...)
		if len(argumentCaptures) == 0 {
			return nil, nil
		}
		fields := declaredEnumPayloadFieldsForStructType(expectedType, types)
		for fieldName, field := range fields {
			field.FunctionEscapeCaptures = append(
				[]frontend.ClosureCapture(nil),
				argumentCaptures...)
			fields[fieldName] = field
		}
		return fields, nil
	}
	fields := cloneFunctionFieldMap(sig.ReturnEnumPayloadFields)
	for fieldName, field := range fields {
		if field.FunctionParamName == "" {
			fields[fieldName] = functionFieldInfoAsReturnSnapshot(field)
			continue
		}
		resolvedField, found, err := functionTypedReturnParamRefMetadata(
			sig,
			field.FunctionParamName,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil || !found {
			return nil, err
		}
		if resolvedField.FunctionValue != "" {
			field.FunctionValue = resolvedField.FunctionValue
		}
		if resolvedField.FunctionParamName != "" {
			field.FunctionParamName = resolvedField.FunctionParamName
		}
		field.FunctionEscapeCaptures = append(
			[]frontend.ClosureCapture(nil),
			resolvedField.FunctionCaptures...)
		field.FunctionEscapeCaptures = append(
			field.FunctionEscapeCaptures,
			resolvedField.FunctionEscapeCaptures...)
		fields[fieldName] = functionFieldInfoAsReturnSnapshot(field)
	}
	return fields, nil
}

func functionFieldsFromReturnCall(
	value frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	expectedType string,
) (map[string]FunctionFieldInfo, error) {
	call, ok := value.(*frontend.CallExpr)
	if !ok {
		return nil, nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return nil, nil
	}
	sig, ok := funcs[resolved]
	if !ok || sig.ReturnType != expectedType {
		return nil, nil
	}
	if len(sig.ReturnFunctionFields) == 0 {
		argumentCaptures, err := capturedFunctionTypedCallArgumentMetadata(
			sig,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		structArgumentCaptures, err := capturedFunctionTypedStructCallArgumentMetadata(
			sig,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		argumentCaptures = append(argumentCaptures, structArgumentCaptures...)
		structArgumentFields, err := functionTypedStructCallArgumentFieldMetadata(
			sig,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		argumentParamName := ""
		for i, functionParam := range sig.ParamFunctionTypes {
			if !functionParam || i >= len(call.Args) {
				continue
			}
			_, _, _, paramName, err := functionAssignmentMetadataWithReturnParamRefs(
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return nil, err
			}
			if paramName != "" {
				argumentParamName = paramName
				break
			}
		}
		if len(argumentCaptures) == 0 && argumentParamName == "" &&
			len(structArgumentFields) == 0 {
			return nil, nil
		}
		fields := declaredFunctionFieldsForStructType(expectedType, types)
		for fieldName, field := range fields {
			field.FunctionParamName = argumentParamName
			field.FunctionEscapeCaptures = append(
				[]frontend.ClosureCapture(nil),
				argumentCaptures...)
			fields[fieldName] = field
		}
		if fields == nil && len(structArgumentFields) > 0 {
			fields = map[string]FunctionFieldInfo{}
		}
		for fieldName, field := range structArgumentFields {
			mergeFunctionFieldInfoIntoMap(fields, fieldName, field)
		}
		return fields, nil
	}
	fields := cloneFunctionFieldMap(sig.ReturnFunctionFields)
	for fieldName, field := range fields {
		if field.FunctionParamName == "" {
			fields[fieldName] = functionFieldInfoAsReturnSnapshot(field)
			continue
		}
		resolvedField, found, err := functionTypedReturnParamRefMetadata(
			sig,
			field.FunctionParamName,
			call,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil || !found {
			return nil, err
		}
		if resolvedField.FunctionValue != "" {
			field.FunctionValue = resolvedField.FunctionValue
		}
		if resolvedField.FunctionParamName != "" {
			field.FunctionParamName = resolvedField.FunctionParamName
		}
		field.FunctionEscapeCaptures = append(
			[]frontend.ClosureCapture(nil),
			resolvedField.FunctionCaptures...)
		field.FunctionEscapeCaptures = append(
			field.FunctionEscapeCaptures,
			resolvedField.FunctionEscapeCaptures...)
		fields[fieldName] = functionFieldInfoAsReturnSnapshot(field)
	}
	return fields, nil
}

func functionFieldInfoAsReturnSnapshot(info FunctionFieldInfo) FunctionFieldInfo {
	if info.FunctionParamName != "" || info.FunctionValue == "" {
		return info
	}
	if len(info.FunctionCaptures) == 0 && len(info.FunctionEscapeCaptures) == 0 {
		return info
	}
	out := cloneFunctionFieldInfo(info)
	if len(out.FunctionCaptures) > 0 {
		out.FunctionEscapeCaptures = append(
			out.FunctionEscapeCaptures,
			out.FunctionCaptures...)
		out.FunctionCaptures = nil
	}
	out.FunctionReturnSnapshotAlias = true
	return out
}

func functionFieldReturnSnapshotMap(
	in map[string]FunctionFieldInfo,
) map[string]FunctionFieldInfo {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldInfo, len(in))
	for name, info := range in {
		out[name] = functionFieldInfoAsReturnSnapshot(info)
	}
	return out
}

func functionTypedStructCallArgumentFieldMetadata(
	sig FuncSig,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]FunctionFieldInfo, error) {
	out := map[string]FunctionFieldInfo{}
	for i, typeName := range sig.ParamTypes {
		if i >= len(call.Args) {
			continue
		}
		info, ok := types[typeName]
		if !ok || info.Kind != TypeStruct {
			continue
		}
		fields := functionFieldsFromStructAlias(call.Args[i], locals)
		if len(fields) == 0 {
			var err error
			fields, err = functionFieldsFromStructLiteral(
				"<argument>",
				info,
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return nil, err
			}
		}
		if len(fields) == 0 {
			var err error
			fields, err = functionFieldsFromReturnCall(
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				typeName,
			)
			if err != nil {
				return nil, err
			}
		}
		for fieldName, field := range fields {
			if !functionFieldInfoHasTargetSet(field) {
				continue
			}
			mergeFunctionFieldInfoIntoMap(out, fieldName, field)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func capturedFunctionTypedStructCallArgumentMetadata(
	sig FuncSig,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]frontend.ClosureCapture, error) {
	var out []frontend.ClosureCapture
	for i, typeName := range sig.ParamTypes {
		if i >= len(call.Args) {
			continue
		}
		info, ok := types[typeName]
		if !ok || info.Kind != TypeStruct {
			continue
		}
		fields := functionFieldsFromStructAlias(call.Args[i], locals)
		if len(fields) == 0 {
			var err error
			fields, err = functionFieldsFromStructLiteral(
				"<argument>",
				info,
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return nil, err
			}
		}
		if len(fields) == 0 {
			var err error
			fields, err = functionFieldsFromReturnCall(
				call.Args[i],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				typeName,
			)
			if err != nil {
				return nil, err
			}
		}
		for _, field := range fields {
			out = append(out, field.FunctionCaptures...)
			out = append(out, field.FunctionEscapeCaptures...)
		}
	}
	return out, nil
}

func capturedFunctionTypedCallArgumentMetadata(
	sig FuncSig,
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) ([]frontend.ClosureCapture, error) {
	var out []frontend.ClosureCapture
	for i, functionParam := range sig.ParamFunctionTypes {
		if !functionParam || i >= len(call.Args) {
			continue
		}
		captures, escapeCaptures, err := functionTypedCallArgumentCaptureMetadata(
			sig,
			i,
			call.Args[i],
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		out = append(out, captures...)
		out = append(out, escapeCaptures...)
	}
	return out, nil
}

func cloneFunctionFieldMap(
	in map[string]FunctionFieldInfo,
) map[string]FunctionFieldInfo {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]FunctionFieldInfo, len(in))
	for name, info := range in {
		out[name] = cloneFunctionFieldInfo(info)
	}
	return out
}

func cloneFunctionFieldInfo(info FunctionFieldInfo) FunctionFieldInfo {
	return FunctionFieldInfo{
		FunctionValue:     info.FunctionValue,
		FunctionParamName: info.FunctionParamName,
		FunctionCaptures: append(
			[]frontend.ClosureCapture(nil),
			info.FunctionCaptures...),
		FunctionEscapeCaptures: append(
			[]frontend.ClosureCapture(nil),
			info.FunctionEscapeCaptures...),
		FunctionTouchesMutableGlobals: info.FunctionTouchesMutableGlobals,
		FunctionReturnSnapshotAlias:   info.FunctionReturnSnapshotAlias,
		FunctionDirectSnapshotAlias:   info.FunctionDirectSnapshotAlias,
		FunctionParamTypes: append(
			[]string(nil),
			info.FunctionParamTypes...),
		FunctionParamOwnership: append(
			[]string(nil),
			info.FunctionParamOwnership...),
		FunctionReturnType:      info.FunctionReturnType,
		FunctionReturnOwnership: info.FunctionReturnOwnership,
		FunctionThrowsType:      info.FunctionThrowsType,
		FunctionEffects:         append([]string(nil), info.FunctionEffects...),
		FunctionEscapeKind:      info.FunctionEscapeKind,
		FunctionHandleValue:     info.FunctionHandleValue,
		CallableContract:        cloneCallableContract(info.CallableContract),
	}
}

func mergeFunctionFieldInfo(left, right FunctionFieldInfo) FunctionFieldInfo {
	out := cloneFunctionFieldInfo(left)
	if out.FunctionValue == "" {
		out.FunctionValue = right.FunctionValue
	}
	if out.FunctionParamName == "" {
		out.FunctionParamName = right.FunctionParamName
	}
	if len(out.FunctionCaptures) == 0 {
		out.FunctionCaptures = append(
			[]frontend.ClosureCapture(nil),
			right.FunctionCaptures...)
	}
	if len(out.FunctionEscapeCaptures) == 0 {
		out.FunctionEscapeCaptures = append(
			[]frontend.ClosureCapture(nil),
			right.FunctionEscapeCaptures...)
	}
	out.FunctionTouchesMutableGlobals = out.FunctionTouchesMutableGlobals ||
		right.FunctionTouchesMutableGlobals
	out.FunctionDirectSnapshotAlias = out.FunctionDirectSnapshotAlias ||
		right.FunctionDirectSnapshotAlias
	if len(out.FunctionParamTypes) == 0 {
		out.FunctionParamTypes = append([]string(nil), right.FunctionParamTypes...)
	}
	if len(out.FunctionParamOwnership) == 0 {
		out.FunctionParamOwnership = append(
			[]string(nil),
			right.FunctionParamOwnership...)
	}
	if out.FunctionReturnType == "" {
		out.FunctionReturnType = right.FunctionReturnType
	}
	if out.FunctionReturnOwnership == "" {
		out.FunctionReturnOwnership = right.FunctionReturnOwnership
	}
	if out.FunctionThrowsType == "" {
		out.FunctionThrowsType = right.FunctionThrowsType
	}
	if len(out.FunctionEffects) == 0 {
		out.FunctionEffects = append([]string(nil), right.FunctionEffects...)
	}
	if out.FunctionEscapeKind == "" {
		out.FunctionEscapeKind = right.FunctionEscapeKind
	}
	if !out.FunctionHandleValue {
		out.FunctionHandleValue = right.FunctionHandleValue
	}
	if out.CallableContract == nil {
		out.CallableContract = cloneCallableContract(right.CallableContract)
	}
	return out
}

func mergeFunctionFieldInfoIntoMap(
	fields map[string]FunctionFieldInfo,
	name string,
	info FunctionFieldInfo,
) {
	if existing, exists := fields[name]; exists {
		fields[name] = mergeFunctionFieldInfo(existing, info)
		return
	}
	fields[name] = cloneFunctionFieldInfo(info)
}

func functionFieldInfoHasTargetSet(info FunctionFieldInfo) bool {
	return info.FunctionParamName != "" ||
		len(info.FunctionCaptures) > 0 ||
		len(info.FunctionEscapeCaptures) > 0 ||
		info.FunctionTouchesMutableGlobals ||
		info.CallableContract != nil
}

func functionFieldInfoSig(info FunctionFieldInfo) (FuncSig, error) {
	return buildInterfaceFuncSig("function-field", funcSigSpec{
		ParamTypes:          append([]string(nil), info.FunctionParamTypes...),
		ParamOwnership:      append([]string(nil), info.FunctionParamOwnership...),
		ReturnType:          info.FunctionReturnType,
		ReturnOwnership:     info.FunctionReturnOwnership,
		ThrowsType:          info.FunctionThrowsType,
		ReturnRegionParam:   regionNone,
		ReturnResourceParam: regionNone,
		Effects:             append([]string(nil), info.FunctionEffects...),
	}, nil)
}

func functionFieldMapsEqual(a, b map[string]FunctionFieldInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for name, left := range a {
		right, ok := b[name]
		if !ok || !functionFieldInfoEqual(left, right) {
			return false
		}
	}
	return true
}

func functionFieldInfoEqual(a, b FunctionFieldInfo) bool {
	return a.FunctionValue == b.FunctionValue &&
		a.FunctionParamName == b.FunctionParamName &&
		a.FunctionReturnType == b.FunctionReturnType &&
		a.FunctionReturnOwnership == b.FunctionReturnOwnership &&
		a.FunctionTouchesMutableGlobals == b.FunctionTouchesMutableGlobals &&
		a.FunctionEscapeKind == b.FunctionEscapeKind &&
		a.FunctionHandleValue == b.FunctionHandleValue &&
		closureCapturesEqual(a.FunctionCaptures, b.FunctionCaptures) &&
		closureCapturesEqual(a.FunctionEscapeCaptures, b.FunctionEscapeCaptures) &&
		stringSlicesEqual(a.FunctionParamTypes, b.FunctionParamTypes) &&
		stringSlicesEqual(a.FunctionParamOwnership, b.FunctionParamOwnership) &&
		stringSlicesEqual(a.FunctionEffects, b.FunctionEffects) &&
		callableValueContractsEqual(a.CallableContract, b.CallableContract)
}

func callableValueContractsEqual(a, b *CallableValueContractV1) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Symbol == b.Symbol &&
		a.ParamName == b.ParamName &&
		a.ReturnType == b.ReturnType &&
		a.ReturnOwnership == b.ReturnOwnership &&
		a.ThrowsType == b.ThrowsType &&
		a.EscapeKind == b.EscapeKind &&
		a.HandleValue == b.HandleValue &&
		a.TouchesMutableGlobals == b.TouchesMutableGlobals &&
		stringSlicesEqual(a.ParamTypes, b.ParamTypes) &&
		stringSlicesEqual(a.ParamOwnership, b.ParamOwnership) &&
		stringSlicesEqual(a.Effects, b.Effects) &&
		closureCaptureContractsEqual(a.Captures, b.Captures) &&
		closureCaptureContractsEqual(a.EscapeCaptures, b.EscapeCaptures)
}

func closureCaptureContractsEqual(a, b []ClosureCaptureContractV1) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func closureCapturesEqual(a, b []frontend.ClosureCapture) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Type.Name != b[i].Type.Name ||
			a[i].Type.Kind != b[i].Type.Kind {
			return false
		}
	}
	return true
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
