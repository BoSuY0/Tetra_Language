package semantics

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	semanticsmodel "tetra_language/compiler/sema/semantics/model"
)

func typeUsesSecret(typeName string, types map[string]*TypeInfo) bool {
	return typeUsesSecretVisited(
		strings.TrimSpace(typeName),
		types,
		map[string]struct{}{},
	)
}

func functionDeclSignatureUsesSecret(
	fn *frontend.FuncDecl,
	types map[string]*TypeInfo,
) bool {
	if fn == nil {
		return false
	}
	if typeRefUsesSecret(fn.ReturnType, types) {
		return true
	}
	if fn.HasThrows && typeRefUsesSecret(fn.Throws, types) {
		return true
	}
	for _, param := range fn.Params {
		if typeRefUsesSecret(param.Type, types) {
			return true
		}
	}
	return false
}

func typeRefUsesSecret(ref frontend.TypeRef, types map[string]*TypeInfo) bool {
	return typeRefUsesSecretVisited(ref, types, map[string]struct{}{})
}

func typeRefUsesSecretVisited(
	ref frontend.TypeRef,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	switch ref.Kind {
	case frontend.TypeRefFunction:
		for _, param := range ref.Params {
			if typeRefUsesSecretVisited(param, types, visiting) {
				return true
			}
		}
		if ref.Return != nil && typeRefUsesSecretVisited(*ref.Return, types, visiting) {
			return true
		}
		return ref.Throws != nil &&
			typeRefUsesSecretVisited(*ref.Throws, types, visiting)
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional:
		if ref.Elem != nil {
			return typeRefUsesSecretVisited(*ref.Elem, types, visiting)
		}
	}
	return typeUsesSecretVisited(strings.TrimSpace(ref.Name), types, visiting)
}

func functionSignatureUsesSecretVisited(
	paramTypes []string,
	returnType string,
	throwsType string,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	for _, paramType := range paramTypes {
		if typeUsesSecretVisited(paramType, types, visiting) {
			return true
		}
	}
	return typeUsesSecretVisited(returnType, types, visiting) ||
		typeUsesSecretVisited(throwsType, types, visiting)
}

func functionTypedFieldUsesSecret(
	field FieldInfo,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	return field.FunctionTypeValue &&
		functionSignatureUsesSecretVisited(
			field.FunctionParamTypes,
			field.FunctionReturnType,
			field.FunctionThrowsType,
			types,
			visiting,
		)
}

func enumPayloadFunctionUsesSecret(
	enumCase EnumCaseInfo,
	index int,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	if index < 0 || index >= len(enumCase.PayloadFunctionTypes) ||
		!enumCase.PayloadFunctionTypes[index] {
		return false
	}
	return functionSignatureUsesSecretVisited(
		functionPayloadParamsAt(enumCase, index),
		functionPayloadReturnAt(enumCase, index),
		functionPayloadThrowsAt(enumCase, index),
		types,
		visiting,
	)
}

func functionPayloadParamsAt(enumCase EnumCaseInfo, index int) []string {
	if index >= 0 && index < len(enumCase.PayloadFunctionParams) {
		return enumCase.PayloadFunctionParams[index]
	}
	return nil
}

func functionPayloadReturnAt(enumCase EnumCaseInfo, index int) string {
	if index >= 0 && index < len(enumCase.PayloadFunctionReturns) {
		return enumCase.PayloadFunctionReturns[index]
	}
	return ""
}

func functionPayloadThrowsAt(enumCase EnumCaseInfo, index int) string {
	if index >= 0 && index < len(enumCase.PayloadFunctionThrows) {
		return enumCase.PayloadFunctionThrows[index]
	}
	return ""
}

func exprSecretTainted(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) (bool, error) {
	if expr == nil {
		return false, nil
	}
	if typeUsesSecret(exprType, types) {
		return true, nil
	}
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		if analysis.localSecretTainted(e.Name) {
			return true, nil
		}
		if g, ok := globals[e.Name]; ok {
			return typeUsesSecret(g.TypeName, types), nil
		}
		return false, nil
	case *frontend.ClosureExpr:
		for _, capture := range e.Captures {
			if analysis.localSecretTainted(capture.Name) {
				return true, nil
			}
			if local, ok := locals[capture.Name]; ok && typeUsesSecret(local.TypeName, types) {
				return true, nil
			}
		}
		if len(e.Captures) == 0 && e.Decl != nil {
			for name := range collectClosureCaptures(e.Decl, locals) {
				if analysis.localSecretTainted(name) {
					return true, nil
				}
				if local, ok := locals[name]; ok && typeUsesSecret(local.TypeName, types) {
					return true, nil
				}
			}
		}
		return false, nil
	case *frontend.FieldAccessExpr:
		baseType := ""
		if targetInfo, _, err := ResolveFieldAccessType(e, locals, globals, types); err == nil {
			baseType = targetInfo.TypeName
		}
		return exprSecretTainted(
			e.Base,
			baseType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
	case *frontend.IndexExpr:
		baseTainted, err := exprSecretTainted(
			e.Base,
			"",
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || baseTainted {
			return baseTainted, err
		}
		return exprSecretTainted(e.Index, "", locals, globals, funcs, types, module, imports, analysis)
	case *frontend.CallExpr:
		if e.Name == "declassify" {
			return false, nil
		}
		if e.Name == "secret.seal" {
			return true, nil
		}
		if e.Name == "core.secret_seal_i32" || e.Name == "secret_seal_i32" ||
			e.Name == "core.secret_unseal_i32" || e.Name == "secret_unseal_i32" {
			return true, nil
		}
		if local, ok := locals[e.Name]; ok && local.FunctionTypeValue && analysis.localSecretTainted(
			e.Name,
		) {
			return true, nil
		}
		if enumType, _, ok, err := resolveEnumCaseConstructorCall(
			e,
			types,
			module,
			imports,
		); ok || err != nil {
			if err != nil {
				return false, err
			}
			if typeUsesSecret(enumType, types) {
				return true, nil
			}
			for _, arg := range e.Args {
				tainted, err := exprSecretTainted(
					arg,
					"",
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					analysis,
				)
				if err != nil || tainted {
					return tainted, err
				}
			}
			return false, nil
		}
		if info, ok := types[exprType]; ok && info.Kind == TypeStruct && e.Name == exprType {
			for _, arg := range e.Args {
				tainted, err := exprSecretTainted(
					arg,
					"",
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					analysis,
				)
				if err != nil || tainted {
					return tainted, err
				}
			}
			return false, nil
		}
		resolved := e.Name
		if builtin, ok := ResolveBuiltinAlias(resolved); ok {
			resolved = builtin
		} else if local, ok := locals[e.Name]; ok && local.FunctionTypeValue &&
			local.FunctionValue != "" {
			resolved = local.FunctionValue
		} else if global, ok := globals[e.Name]; ok && global.FunctionTypeValue &&
			!global.Mutable && global.FunctionValue != "" {
			resolved = global.FunctionValue
		} else if field, ok, fieldErr := resolveFunctionFieldCall(e.Name, locals); fieldErr != nil {
			return false, fieldErr
		} else if ok && field.FunctionValue != "" {
			resolved = field.FunctionValue
		} else if direct, resolveErr := resolveCheckedCallName(
			e.Name,
			funcs,
			module,
			imports,
			e.At,
		); resolveErr == nil {
			resolved = direct
		}
		crossModuleCall := privacyCallCrossesModuleV1(resolved, imports)
		taintedArgIndexes := make([]int, 0, len(e.Args))
		argTainted := make([]bool, len(e.Args))
		argPrivacySources := make([]map[int]struct{}, len(e.Args))
		argPrivacyValues := make([]privacyStaticValueV1, len(e.Args))
		for idx, arg := range e.Args {
			tainted, err := exprSecretTainted(
				arg,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return false, err
			}
			if tainted {
				taintedArgIndexes = append(taintedArgIndexes, idx)
				argTainted[idx] = true
			}
			sources, err := exprPrivacyParameterSourcesV1(
				arg,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return false, err
			}
			argPrivacySources[idx] = sources
			value, err := exprPrivacyStaticValueV1(
				arg,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil {
				return false, err
			}
			argPrivacyValues[idx] = value
		}
		observableArgIndexes := observablePrivacyArgumentIndexesV1(resolved)
		for _, idx := range observableArgIndexes {
			if idx < 0 || idx >= len(argPrivacyValues) {
				continue
			}
			if err := analysis.recordObservablePrivacyEffectV1(
				argPrivacySources[idx],
				argPrivacyValues[idx],
			); err != nil {
				return false, err
			}
		}
		if len(taintedArgIndexes) > 0 {
			if actorMailboxSendHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(
					e.At,
					"secret-tainted value cannot be sent through actor mailbox",
				)
			}
			if rawMemoryStoreHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(
					e.At,
					"secret-tainted value cannot be stored through raw memory",
				)
			}
			if runtimeTimeControlHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(e.At, "secret-tainted value cannot control runtime time")
			}
			if mmioWriteHasSecretPayload(resolved, taintedArgIndexes) {
				return false, privacyDiagnosticf(e.At, "secret-tainted value cannot be written through MMIO")
			}
			if strings.HasPrefix(resolved, "core.") {
				return true, nil
			}
			sig, ok := funcs[resolved]
			if analysis != nil {
				for _, idx := range taintedArgIndexes {
					if ok && idx >= 0 && idx < len(sig.ParamNames) {
						analysis.markFunctionParamSecretTaint(resolved, sig.ParamNames[idx])
					}
				}
			}
		}
		if len(observableArgIndexes) > 0 && analysis.underSecretControl() {
			return false, privacyDiagnosticf(
				e.At,
				"secret-controlled value cannot select observable core effect '%s'",
				resolved,
			)
		}
		summary, unknown, err := resolvePrivacyCallSummaryV1(
			e,
			locals,
			globals,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if unknown {
			var sources map[int]struct{}
			for _, argSources := range argPrivacySources {
				sources = mergePrivacyParameterSourceSetsV1(sources, argSources)
			}
			if err := analysis.recordObservablePrivacyEffectV1(
				sources,
				unknownDispatchPrivacyStaticValueV1(),
			); err != nil {
				return false, err
			}
			if len(taintedArgIndexes) > 0 && (summary == nil || crossModuleCall) {
				return false, privacyDiagnosticf(
					e.At,
					"secret-tainted value cannot be passed through unknown callback target '%s'",
					e.Name,
				)
			}
			return false, nil
		}
		if summary != nil {
			if summary.HasObservableEffects {
				effectSources := map[int]struct{}(nil)
				effectValue := privacyStaticValueFromContractV1(summary.ObservableEffects)
				effectTainted := false
				for _, source := range summary.ObservableEffects.ParameterSources {
					if source < 0 || source >= len(argPrivacyValues) {
						continue
					}
					effectSources = mergePrivacyParameterSourceSetsV1(
						effectSources,
						argPrivacySources[source],
					)
					effectValue, err = joinPrivacyStaticValuesV1(
						effectValue,
						argPrivacyValues[source],
					)
					if err != nil {
						return false, err
					}
					effectTainted = effectTainted || argTainted[source]
				}
				if crossModuleCall && (effectTainted || analysis.underSecretControl()) {
					return false, privacyDiagnosticf(
						e.At,
						"secret-tainted value cannot reach observable effect through call '%s'",
						e.Name,
					)
				}
				if err := analysis.recordObservablePrivacyEffectV1(
					effectSources,
					effectValue,
				); err != nil {
					return false, err
				}
			}
			if summary.Result.Class == semanticsmodel.PrivacyClassSecretV1 ||
				(summary.Result.Class == semanticsmodel.PrivacyClassCredentialV1 &&
					summary.Result.Provenance != semanticsmodel.PrivacyUnknownDispatchProvenanceV1) {
				return true, nil
			}
			for _, source := range summary.Result.ParameterSources {
				if source >= 0 && source < len(argTainted) && argTainted[source] {
					return true, nil
				}
			}
		}
		if analysis !=
			nil &&
			analysis.funcReturnSecretTaint !=
				nil &&
			analysis.funcReturnSecretTaint[resolved] {
			return true, nil
		}
		return false, nil
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			tainted, err := exprSecretTainted(
				field.Value,
				"",
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil || tainted {
				return tainted, err
			}
		}
		return false, nil
	case *frontend.UnaryExpr:
		return exprSecretTainted(e.X, "", locals, globals, funcs, types, module, imports, analysis)
	case *frontend.BinaryExpr:
		left, err := exprSecretTainted(
			e.Left,
			"",
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || left {
			return left, err
		}
		return exprSecretTainted(e.Right, "", locals, globals, funcs, types, module, imports, analysis)
	case *frontend.TryExpr:
		return exprSecretTainted(e.X, exprType, locals, globals, funcs, types, module, imports, analysis)
	case *frontend.AwaitExpr:
		return exprSecretTainted(e.X, exprType, locals, globals, funcs, types, module, imports, analysis)
	case *frontend.MatchExpr:
		scrutTainted, err := exprSecretTainted(
			e.Value,
			"",
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || scrutTainted {
			return scrutTainted, err
		}
		for _, c := range e.Cases {
			if c.Guard != nil {
				guardTainted, err := exprSecretTainted(
					c.Guard,
					"",
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					analysis,
				)
				if err != nil || guardTainted {
					return guardTainted, err
				}
			}
			tainted, err := exprSecretTainted(
				c.Value,
				exprType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil || tainted {
				return tainted, err
			}
		}
	case *frontend.CatchExpr:
		callTainted, err := exprSecretTainted(
			e.Call,
			exprType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
		if err != nil || callTainted {
			return callTainted, err
		}
		for _, c := range e.Cases {
			tainted, err := exprSecretTainted(
				c.Value,
				exprType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			)
			if err != nil || tainted {
				return tainted, err
			}
		}
	}
	return false, nil
}

func bindInitialFunctionPrivacySummariesV1(funcs map[string]FuncSig) error {
	// The summaries of the builtins come from the earlier checks of this process.
	_, builtinSummaries := builtinFuncSigShares()
	names := make([]string, 0, len(funcs))
	for name := range funcs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		sig := funcs[name]
		if sig.Privacy != nil {
			if err := semanticsmodel.ValidateFunctionPrivacySummaryV1(
				*sig.Privacy,
				len(sig.ParamTypes),
			); err != nil {
				return fmt.Errorf("%s privacy summary: %w", name, err)
			}
			continue
		}
		summary, err := builtinSummaries.Canonical(name, sig)
		if err != nil {
			return fmt.Errorf("%s privacy summary: %w", name, err)
		}
		sig.Privacy = &summary
		funcs[name] = sig
	}
	return nil
}

func deriveAnalyzedFunctionPrivacySummaryV1(
	name string,
	sig FuncSig,
	analysis *functionAnalysisState,
) (semanticsmodel.FunctionPrivacySummaryV1, error) {
	if analysis == nil {
		return semanticsmodel.CanonicalFunctionPrivacySummaryV1(name, sig)
	}
	var summary semanticsmodel.FunctionPrivacySummaryV1
	if sig.Privacy != nil {
		summary = *sig.Privacy
		summary.Parameters = append(
			[]semanticsmodel.PrivacyValueContractV1(nil),
			sig.Privacy.Parameters...,
		)
		summary.Result.Flags = append([]string(nil), sig.Privacy.Result.Flags...)
		summary.Result.ParameterSources = append(
			[]int(nil),
			sig.Privacy.Result.ParameterSources...,
		)
		summary.Throws.Flags = append([]string(nil), sig.Privacy.Throws.Flags...)
		summary.Throws.ParameterSources = append(
			[]int(nil),
			sig.Privacy.Throws.ParameterSources...,
		)
		summary.ObservableEffects.Flags = append(
			[]string(nil),
			sig.Privacy.ObservableEffects.Flags...,
		)
		summary.ObservableEffects.ParameterSources = append(
			[]int(nil),
			sig.Privacy.ObservableEffects.ParameterSources...,
		)
	}
	resultSources := mergePrivacyParameterSourceSlicesV1(
		summary.Result.ParameterSources,
		privacyParameterSourceSliceV1(analysis.returnPrivacyParameterSources),
	)
	throwSources := mergePrivacyParameterSourceSlicesV1(
		summary.Throws.ParameterSources,
		privacyParameterSourceSliceV1(analysis.throwPrivacyParameterSources),
	)
	observableSources := mergePrivacyParameterSourceSlicesV1(
		summary.ObservableEffects.ParameterSources,
		privacyParameterSourceSliceV1(analysis.observablePrivacyParameterSources),
	)
	summary.Result.ParameterSources = resultSources
	summary.Throws.ParameterSources = throwSources
	summary.ObservableEffects.ParameterSources = observableSources
	if analysis.returnPrivacyValueSet {
		summary.Result.Class = maxPrivacyClassNameV1(
			summary.Result.Class,
			analysis.returnPrivacyValue.Class,
		)
		if analysis.returnPrivacyValue.PurposeMask != "" {
			mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
				summary.Result.PurposeMask,
				analysis.returnPrivacyValue.PurposeMask,
			)
			if err != nil {
				return semanticsmodel.FunctionPrivacySummaryV1{}, err
			}
			summary.Result.PurposeMask = mask
		}
		summary.Result.Flags = append(
			summary.Result.Flags,
			analysis.returnPrivacyValue.Flags...,
		)
		if analysis.returnPrivacyValue.UnknownDispatch {
			summary.Result.Class = semanticsmodel.PrivacyClassCredentialV1
			summary.Result.PurposeMask = semanticsmodel.PrivacyNoPurposesV1
			summary.Result.Provenance = semanticsmodel.PrivacyUnknownDispatchProvenanceV1
			summary.Result.ParameterSources = []int{}
			summary.Result.Flags = append(summary.Result.Flags, "DYNAMIC")
		}
	}
	if analysis.throwPrivacyValueSet {
		summary.Throws.Class = maxPrivacyClassNameV1(
			summary.Throws.Class,
			analysis.throwPrivacyValue.Class,
		)
		if analysis.throwPrivacyValue.PurposeMask != "" {
			mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
				summary.Throws.PurposeMask,
				analysis.throwPrivacyValue.PurposeMask,
			)
			if err != nil {
				return semanticsmodel.FunctionPrivacySummaryV1{}, err
			}
			summary.Throws.PurposeMask = mask
		}
		summary.Throws.Flags = append(
			summary.Throws.Flags,
			analysis.throwPrivacyValue.Flags...,
		)
		if analysis.throwPrivacyValue.UnknownDispatch {
			summary.Throws.Class = semanticsmodel.PrivacyClassCredentialV1
			summary.Throws.PurposeMask = semanticsmodel.PrivacyNoPurposesV1
			summary.Throws.Provenance = semanticsmodel.PrivacyUnknownDispatchProvenanceV1
			summary.Throws.ParameterSources = []int{}
			summary.Throws.Flags = append(summary.Throws.Flags, "DYNAMIC")
		}
	}
	if analysis.observablePrivacyValueSet {
		summary.HasObservableEffects = true
		summary.ObservableEffects.Class = maxPrivacyClassNameV1(
			summary.ObservableEffects.Class,
			analysis.observablePrivacyValue.Class,
		)
		if analysis.observablePrivacyValue.PurposeMask != "" {
			mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
				summary.ObservableEffects.PurposeMask,
				analysis.observablePrivacyValue.PurposeMask,
			)
			if err != nil {
				return semanticsmodel.FunctionPrivacySummaryV1{}, err
			}
			summary.ObservableEffects.PurposeMask = mask
		}
		summary.ObservableEffects.Flags = append(
			summary.ObservableEffects.Flags,
			analysis.observablePrivacyValue.Flags...,
		)
	}
	if analysis.returnSecretTaint && len(resultSources) == 0 {
		summary.Result.Class = maxPrivacyClassNameV1(
			summary.Result.Class,
			semanticsmodel.PrivacyClassSecretV1,
		)
	}
	if analysis.throwSecretTaint && len(throwSources) == 0 {
		summary.Throws.Class = maxPrivacyClassNameV1(
			summary.Throws.Class,
			semanticsmodel.PrivacyClassSecretV1,
		)
	}
	if analysis.returnPrivacyImplicit {
		summary.Result.Flags = append(summary.Result.Flags, "IMPLICIT_FLOW")
	}
	if analysis.throwPrivacyImplicit {
		summary.Throws.Flags = append(summary.Throws.Flags, "IMPLICIT_FLOW")
	}
	if analysis.privacyUnknownDispatch {
		summary.UnknownDispatch = true
	}
	sig.Privacy = &summary
	return semanticsmodel.CanonicalFunctionPrivacySummaryV1(name, sig)
}

func mergePrivacyParameterSourceSlicesV1(sets ...[]int) []int {
	merged := make(map[int]struct{})
	for _, sources := range sets {
		for _, source := range sources {
			merged[source] = struct{}{}
		}
	}
	return privacyParameterSourceSliceV1(merged)
}

func maxPrivacyClassNameV1(left, right string) string {
	rank := func(class string) int {
		switch class {
		case semanticsmodel.PrivacyClassPublicV1:
			return 0
		case semanticsmodel.PrivacyClassInternalV1:
			return 1
		case semanticsmodel.PrivacyClassSensitiveV1:
			return 2
		case semanticsmodel.PrivacyClassSecretV1:
			return 3
		case semanticsmodel.PrivacyClassCredentialV1:
			return 4
		default:
			return -1
		}
	}
	if rank(right) > rank(left) {
		return right
	}
	return left
}

type privacyStaticValueV1 struct {
	Class           string
	PurposeMask     string
	Flags           []string
	UnknownDispatch bool
}

func privacyStaticValueForTypeV1(typeName string) privacyStaticValueV1 {
	class := semanticsmodel.PrivacyClassPublicV1
	if strings.Contains(strings.ToLower(strings.TrimSpace(typeName)), "secret.") {
		class = semanticsmodel.PrivacyClassSecretV1
	}
	return privacyStaticValueV1{
		Class:       class,
		PurposeMask: semanticsmodel.PrivacyAllProductionPurposesV1,
	}
}

func privacyStaticValueFromContractV1(
	value semanticsmodel.PrivacyValueContractV1,
) privacyStaticValueV1 {
	return privacyStaticValueV1{
		Class:           value.Class,
		PurposeMask:     value.PurposeMask,
		Flags:           append([]string(nil), value.Flags...),
		UnknownDispatch: value.Provenance == semanticsmodel.PrivacyUnknownDispatchProvenanceV1,
	}
}

func unknownDispatchPrivacyStaticValueV1() privacyStaticValueV1 {
	return privacyStaticValueV1{
		Class:           semanticsmodel.PrivacyClassCredentialV1,
		PurposeMask:     semanticsmodel.PrivacyNoPurposesV1,
		Flags:           []string{"DYNAMIC"},
		UnknownDispatch: true,
	}
}

func joinPrivacyStaticValuesV1(
	values ...privacyStaticValueV1,
) (privacyStaticValueV1, error) {
	out := privacyStaticValueForTypeV1("")
	flags := make(map[string]struct{})
	for _, value := range values {
		if value.Class == "" {
			value.Class = semanticsmodel.PrivacyClassPublicV1
		}
		if value.PurposeMask == "" {
			value.PurposeMask = semanticsmodel.PrivacyAllProductionPurposesV1
		}
		out.Class = maxPrivacyClassNameV1(out.Class, value.Class)
		mask, err := semanticsmodel.IntersectPrivacyPurposeMasksV1(
			out.PurposeMask,
			value.PurposeMask,
		)
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		out.PurposeMask = mask
		out.UnknownDispatch = out.UnknownDispatch || value.UnknownDispatch
		for _, flag := range value.Flags {
			flags[flag] = struct{}{}
		}
	}
	out.Flags = make([]string, 0, len(flags))
	for flag := range flags {
		out.Flags = append(out.Flags, flag)
	}
	sort.Strings(out.Flags)
	return out, nil
}

func withPrivacyStaticFlagV1(value privacyStaticValueV1, flag string) privacyStaticValueV1 {
	for _, existing := range value.Flags {
		if existing == flag {
			return value
		}
	}
	value.Flags = append(value.Flags, flag)
	sort.Strings(value.Flags)
	return value
}

func resolvePrivacyCallSummaryV1(
	call *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) (*semanticsmodel.FunctionPrivacySummaryV1, bool, error) {
	if call == nil {
		return nil, false, nil
	}
	resolveSig := func(symbol string) (*semanticsmodel.FunctionPrivacySummaryV1, bool) {
		sig, ok := funcs[symbol]
		if !ok || sig.Privacy == nil {
			return nil, true
		}
		summary := *sig.Privacy
		return &summary, summary.UnknownDispatch
	}
	if local, ok := locals[call.Name]; ok && local.FunctionTypeValue {
		if local.FunctionValue == "" {
			return nil, true, nil
		}
		summary, unknown := resolveSig(local.FunctionValue)
		return summary, unknown, nil
	}
	if global, ok := globals[call.Name]; ok && global.FunctionTypeValue {
		if global.Mutable || global.FunctionValue == "" {
			return nil, true, nil
		}
		summary, unknown := resolveSig(global.FunctionValue)
		return summary, unknown, nil
	}
	if field, ok, err := resolveFunctionFieldCall(call.Name, locals); err != nil {
		return nil, false, err
	} else if ok {
		if field.FunctionValue == "" {
			return nil, true, nil
		}
		summary, unknown := resolveSig(field.FunctionValue)
		return summary, unknown, nil
	}
	resolved, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	if err != nil {
		return nil, false, nil
	}
	if strings.HasPrefix(resolved, "core.") {
		return nil, false, nil
	}
	summary, unknown := resolveSig(resolved)
	return summary, unknown, nil
}

func exprPrivacyStaticValueV1(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) (privacyStaticValueV1, error) {
	if expr == nil {
		return privacyStaticValueForTypeV1(exprType), nil
	}
	recurse := func(value frontend.Expr, valueType string) (privacyStaticValueV1, error) {
		return exprPrivacyStaticValueV1(
			value,
			valueType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
	}
	joinExprs := func(values []frontend.Expr) (privacyStaticValueV1, error) {
		out := privacyStaticValueForTypeV1(exprType)
		for _, value := range values {
			item, err := recurse(value, "")
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			out, err = joinPrivacyStaticValuesV1(out, item)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
		}
		return out, nil
	}

	switch value := expr.(type) {
	case *frontend.IdentExpr:
		if analysis != nil {
			if stored, ok := analysis.privacyValues[value.Name]; ok {
				return stored, nil
			}
		}
		if local, ok := locals[value.Name]; ok {
			return privacyStaticValueForTypeV1(local.TypeName), nil
		}
		if global, ok := globals[value.Name]; ok {
			return privacyStaticValueForTypeV1(global.TypeName), nil
		}
		return privacyStaticValueForTypeV1(exprType), nil
	case *frontend.ClosureExpr:
		var out privacyStaticValueV1
		set := false
		captures := value.Captures
		if len(captures) == 0 && value.Decl != nil {
			for name := range collectClosureCaptures(value.Decl, locals) {
				capture, err := recurse(&frontend.IdentExpr{Name: name}, "")
				if err != nil {
					return privacyStaticValueV1{}, err
				}
				if !set {
					out, set = capture, true
				} else {
					out, err = joinPrivacyStaticValuesV1(out, capture)
					if err != nil {
						return privacyStaticValueV1{}, err
					}
				}
			}
		} else {
			for _, capture := range captures {
				item, err := recurse(&frontend.IdentExpr{Name: capture.Name}, "")
				if err != nil {
					return privacyStaticValueV1{}, err
				}
				if !set {
					out, set = item, true
				} else {
					out, err = joinPrivacyStaticValuesV1(out, item)
					if err != nil {
						return privacyStaticValueV1{}, err
					}
				}
			}
		}
		if set {
			return out, nil
		}
		return privacyStaticValueForTypeV1(exprType), nil
	case *frontend.FieldAccessExpr:
		return recurse(value.Base, "")
	case *frontend.IndexExpr:
		base, err := recurse(value.Base, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		index, err := recurse(value.Index, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		out, err := joinPrivacyStaticValuesV1(base, index)
		return withPrivacyStaticFlagV1(out, "IMPLICIT_FLOW"), err
	case *frontend.CallExpr:
		args := make([]privacyStaticValueV1, len(value.Args))
		for index, arg := range value.Args {
			item, err := recurse(arg, "")
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			args[index] = item
		}
		if value.Name == "declassify" {
			return privacyStaticValueForTypeV1(exprType), nil
		}
		if value.Name == "core.consent_token" || value.Name == "consent_token" {
			return privacyStaticValueForTypeV1(exprType), nil
		}
		if value.Name == "secret.seal" || value.Name == "core.secret_seal_i32" ||
			value.Name == "secret_seal_i32" ||
			value.Name == "core.secret_unseal_i32" || value.Name == "secret_unseal_i32" {
			out := privacyStaticValueForTypeV1("")
			out.Class = semanticsmodel.PrivacyClassSecretV1
			if len(args) > 0 {
				var err error
				out, err = joinPrivacyStaticValuesV1(out, args[0])
				if err != nil {
					return privacyStaticValueV1{}, err
				}
			}
			return out, nil
		}
		if _, _, ok, err := resolveEnumCaseConstructorCall(
			value,
			types,
			module,
			imports,
		); ok || err != nil {
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			return joinPrivacyStaticValuesV1(args...)
		}
		if info, ok := types[exprType]; ok && info.Kind == TypeStruct && value.Name == exprType {
			return joinPrivacyStaticValuesV1(args...)
		}
		summary, unknown, err := resolvePrivacyCallSummaryV1(
			value,
			locals,
			globals,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		if unknown {
			return unknownDispatchPrivacyStaticValueV1(), nil
		}
		if summary == nil {
			return joinPrivacyStaticValuesV1(args...)
		}
		out := privacyStaticValueFromContractV1(summary.Result)
		for _, source := range summary.Result.ParameterSources {
			if source >= 0 && source < len(args) {
				out, err = joinPrivacyStaticValuesV1(out, args[source])
				if err != nil {
					return privacyStaticValueV1{}, err
				}
			}
		}
		return out, nil
	case *frontend.StructLitExpr:
		values := make([]frontend.Expr, 0, len(value.Fields))
		for _, field := range value.Fields {
			values = append(values, field.Value)
		}
		return joinExprs(values)
	case *frontend.UnaryExpr:
		return recurse(value.X, exprType)
	case *frontend.BinaryExpr:
		left, err := recurse(value.Left, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		right, err := recurse(value.Right, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		return joinPrivacyStaticValuesV1(left, right)
	case *frontend.TryExpr:
		return recurse(value.X, exprType)
	case *frontend.AwaitExpr:
		return recurse(value.X, exprType)
	case *frontend.MatchExpr:
		out, err := recurse(value.Value, "")
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		for _, matchCase := range value.Cases {
			if matchCase.Guard != nil {
				guard, err := recurse(matchCase.Guard, "")
				if err != nil {
					return privacyStaticValueV1{}, err
				}
				out, err = joinPrivacyStaticValuesV1(out, guard)
				if err != nil {
					return privacyStaticValueV1{}, err
				}
			}
			item, err := recurse(matchCase.Value, exprType)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			out, err = joinPrivacyStaticValuesV1(out, item)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
		}
		return withPrivacyStaticFlagV1(out, "IMPLICIT_FLOW"), nil
	case *frontend.CatchExpr:
		out, err := recurse(value.Call, exprType)
		if err != nil {
			return privacyStaticValueV1{}, err
		}
		for _, catchCase := range value.Cases {
			item, err := recurse(catchCase.Value, exprType)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
			out, err = joinPrivacyStaticValuesV1(out, item)
			if err != nil {
				return privacyStaticValueV1{}, err
			}
		}
		return out, nil
	default:
		return privacyStaticValueForTypeV1(exprType), nil
	}
}

func exprPrivacyParameterSourcesV1(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) (map[int]struct{}, error) {
	if expr == nil || analysis == nil {
		return nil, nil
	}
	recurse := func(value frontend.Expr, valueType string) (map[int]struct{}, error) {
		return exprPrivacyParameterSourcesV1(
			value,
			valueType,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			analysis,
		)
	}
	mergeExprs := func(values []frontend.Expr) (map[int]struct{}, error) {
		var out map[int]struct{}
		for _, value := range values {
			sources, err := recurse(value, "")
			if err != nil {
				return nil, err
			}
			out = mergePrivacyParameterSourceSetsV1(out, sources)
		}
		return out, nil
	}

	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return analysis.localPrivacyParameterSourcesV1(value.Name), nil
	case *frontend.ClosureExpr:
		var out map[int]struct{}
		captures := value.Captures
		if len(captures) == 0 && value.Decl != nil {
			for name := range collectClosureCaptures(value.Decl, locals) {
				out = mergePrivacyParameterSourceSetsV1(
					out,
					analysis.localPrivacyParameterSourcesV1(name),
				)
			}
			return out, nil
		}
		for _, capture := range captures {
			out = mergePrivacyParameterSourceSetsV1(
				out,
				analysis.localPrivacyParameterSourcesV1(capture.Name),
			)
		}
		return out, nil
	case *frontend.FieldAccessExpr:
		return recurse(value.Base, "")
	case *frontend.IndexExpr:
		base, err := recurse(value.Base, "")
		if err != nil {
			return nil, err
		}
		index, err := recurse(value.Index, "")
		return mergePrivacyParameterSourceSetsV1(base, index), err
	case *frontend.CallExpr:
		argSources := make([]map[int]struct{}, len(value.Args))
		var all map[int]struct{}
		for index, arg := range value.Args {
			sources, err := recurse(arg, "")
			if err != nil {
				return nil, err
			}
			argSources[index] = sources
			all = mergePrivacyParameterSourceSetsV1(all, sources)
		}
		if value.Name == "declassify" {
			return nil, nil
		}
		if value.Name == "core.consent_token" || value.Name == "consent_token" {
			return nil, nil
		}
		if value.Name == "secret.seal" || value.Name == "core.secret_seal_i32" ||
			value.Name == "secret_seal_i32" ||
			value.Name == "core.secret_unseal_i32" || value.Name == "secret_unseal_i32" {
			if len(argSources) == 0 {
				return nil, nil
			}
			return clonePrivacyParameterSourceSetV1(argSources[0]), nil
		}
		if _, _, ok, err := resolveEnumCaseConstructorCall(
			value,
			types,
			module,
			imports,
		); ok || err != nil {
			return all, err
		}
		if info, ok := types[exprType]; ok && info.Kind == TypeStruct && value.Name == exprType {
			return all, nil
		}
		summary, unknown, err := resolvePrivacyCallSummaryV1(
			value,
			locals,
			globals,
			funcs,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		if unknown {
			return nil, nil
		}
		if summary == nil {
			return all, nil
		}
		var out map[int]struct{}
		for _, source := range summary.Result.ParameterSources {
			if source >= 0 && source < len(argSources) {
				out = mergePrivacyParameterSourceSetsV1(out, argSources[source])
			}
		}
		return out, nil
	case *frontend.StructLitExpr:
		values := make([]frontend.Expr, 0, len(value.Fields))
		for _, field := range value.Fields {
			values = append(values, field.Value)
		}
		return mergeExprs(values)
	case *frontend.UnaryExpr:
		return recurse(value.X, "")
	case *frontend.BinaryExpr:
		left, err := recurse(value.Left, "")
		if err != nil {
			return nil, err
		}
		right, err := recurse(value.Right, "")
		return mergePrivacyParameterSourceSetsV1(left, right), err
	case *frontend.TryExpr:
		return recurse(value.X, exprType)
	case *frontend.AwaitExpr:
		return recurse(value.X, exprType)
	case *frontend.MatchExpr:
		out, err := recurse(value.Value, "")
		if err != nil {
			return nil, err
		}
		for _, matchCase := range value.Cases {
			if matchCase.Guard != nil {
				guard, err := recurse(matchCase.Guard, "")
				if err != nil {
					return nil, err
				}
				out = mergePrivacyParameterSourceSetsV1(out, guard)
			}
			caseSources, err := recurse(matchCase.Value, exprType)
			if err != nil {
				return nil, err
			}
			out = mergePrivacyParameterSourceSetsV1(out, caseSources)
		}
		return out, nil
	case *frontend.CatchExpr:
		out, err := recurse(value.Call, exprType)
		if err != nil {
			return nil, err
		}
		for _, catchCase := range value.Cases {
			caseSources, err := recurse(catchCase.Value, exprType)
			if err != nil {
				return nil, err
			}
			out = mergePrivacyParameterSourceSetsV1(out, caseSources)
		}
		return out, nil
	default:
		return nil, nil
	}
}

func recordObservablePrivacyExprV1(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	analysis *functionAnalysisState,
) error {
	if analysis == nil {
		return nil
	}
	sources, err := exprPrivacyParameterSourcesV1(
		expr,
		exprType,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		analysis,
	)
	if err != nil {
		return err
	}
	value, err := exprPrivacyStaticValueV1(
		expr,
		exprType,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		analysis,
	)
	if err != nil {
		return err
	}
	return analysis.recordObservablePrivacyEffectV1(sources, value)
}

func actorMailboxSendHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	for _, idx := range taintedArgIndexes {
		switch resolved {
		case "core.send", "core.send_typed":
			if idx == 1 {
				return true
			}
		case "core.send_msg":
			if idx == 1 || idx == 2 {
				return true
			}
		}
	}
	return false
}

func rawMemoryStoreHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	switch resolved {
	case "core.store_i32", "core.store_u8", "core.store_ptr":
	default:
		return false
	}
	for _, idx := range taintedArgIndexes {
		if idx == 1 {
			return true
		}
	}
	return false
}

func runtimeTimeControlHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	switch resolved {
	case "core.sleep_ms", "core.sleep_until":
	default:
		return false
	}
	for _, idx := range taintedArgIndexes {
		if idx == 0 {
			return true
		}
	}
	return false
}

func mmioWriteHasSecretPayload(resolved string, taintedArgIndexes []int) bool {
	if resolved != "core.mmio_write_i32" {
		return false
	}
	for _, idx := range taintedArgIndexes {
		if idx == 1 {
			return true
		}
	}
	return false
}

func observablePrivacyArgumentIndexesV1(resolved string) []int {
	switch resolved {
	case "core.send", "core.send_typed":
		return []int{1}
	case "core.send_msg":
		return []int{1, 2}
	case "core.store_i32", "core.store_u8", "core.store_ptr":
		return []int{1}
	case "core.sleep_ms", "core.sleep_until":
		return []int{0}
	case "core.mmio_write_i32":
		return []int{1}
	default:
		return nil
	}
}

func privacyCallCrossesModuleV1(resolved string, imports map[string]string) bool {
	for _, importedModule := range imports {
		if resolved == importedModule || strings.HasPrefix(resolved, importedModule+".") {
			return true
		}
	}
	return false
}

func bindPatternSecretTaintLocals(
	pattern frontend.Expr,
	fallbackName string,
	tainted bool,
	privacySources map[int]struct{},
	privacyValue privacyStaticValueV1,
	analysis *functionAnalysisState,
) {
	if analysis == nil {
		return
	}
	if fallbackName != "" {
		analysis.setLocalSecretTaint(fallbackName, tainted)
		analysis.setLocalPrivacyParameterSourcesV1(fallbackName, privacySources)
		analysis.setLocalPrivacyValueV1(fallbackName, privacyValue)
	}
	switch p := pattern.(type) {
	case *frontend.CallExpr:
		if frontend.RichPattern(p) {
			for _, item := range p.Args {
				bindPatternSecretTaintLocals(item, "", tainted, privacySources, privacyValue, analysis)
			}
		}
	case *frontend.IdentExpr:
		analysis.setLocalSecretTaint(p.Name, tainted)
		analysis.setLocalPrivacyParameterSourcesV1(p.Name, privacySources)
		analysis.setLocalPrivacyValueV1(p.Name, privacyValue)
	case *frontend.SomePatternExpr:
		analysis.setLocalSecretTaint(p.Name, tainted)
		analysis.setLocalPrivacyParameterSourcesV1(p.Name, privacySources)
		analysis.setLocalPrivacyValueV1(p.Name, privacyValue)
	case *frontend.EnumCasePatternExpr:
		for _, binding := range p.Bindings {
			analysis.setLocalSecretTaint(binding, tainted)
			analysis.setLocalPrivacyParameterSourcesV1(binding, privacySources)
			analysis.setLocalPrivacyValueV1(binding, privacyValue)
		}
	}
}

func typeUsesSecretVisited(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]struct{},
) bool {
	if typeName == "" {
		return false
	}
	if strings.HasPrefix(typeName, "secret.") {
		return true
	}
	if _, seen := visiting[typeName]; seen {
		return false
	}
	visiting[typeName] = struct{}{}
	defer delete(visiting, typeName)

	if info, ok := types[typeName]; ok {
		switch info.Kind {
		case TypeStruct:
			for _, field := range info.Fields {
				if functionTypedFieldUsesSecret(field, types, visiting) ||
					typeUsesSecretVisited(field.TypeName, types, visiting) {
					return true
				}
			}
		case TypeEnum:
			for _, enumCase := range info.EnumCases {
				for index, payloadType := range enumCase.PayloadTypes {
					if enumPayloadFunctionUsesSecret(
						enumCase,
						index,
						types,
						visiting,
					) ||
						typeUsesSecretVisited(payloadType, types, visiting) {
						return true
					}
				}
			}
		case TypeArray, TypeOptional, TypeSlice:
			return typeUsesSecretVisited(info.ElemType, types, visiting)
		}
	}
	if elem, ok := optionalElemName(typeName); ok {
		return typeUsesSecretVisited(elem, types, visiting)
	}
	if strings.HasPrefix(typeName, "[]") {
		return typeUsesSecretVisited(
			ungroupCollectionElementNameV4(strings.TrimPrefix(typeName, "[]")),
			types,
			visiting,
		)
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return typeUsesSecretVisited(elem, types, visiting)
	}
	return false
}
