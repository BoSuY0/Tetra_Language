package semantics

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	semanticsmodel "tetra_language/compiler/sema/semantics/model"
)

type functionAnalysisState struct {
	secretBinding        frontend.Expr
	secretPrint          frontend.Expr
	secretRead           frontend.Expr
	consentParameter     string
	ownedStringReturnsV7 ownedStringReturnFactsV7

	touchesMutableGlobals               bool
	cOperations                         map[*frontend.CallExpr]COperation
	returnFunctionSymbol                string
	returnFunctionParamName             string
	returnFunctionCaptures              []frontend.ClosureCapture
	returnFunctionTouchesMutableGlobals bool
	returnFunctionEscapeKind            CallableEscapeKind
	returnFunctionHandleValue           bool
	returnFunctionFields                map[string]FunctionFieldInfo
	returnEnumPayloadFunctions          map[string]FunctionFieldInfo
	returnEnumPayloadFields             map[string]FunctionFieldInfo
	borrowedReturnOwner                 string
	secretTaint                         map[string]bool
	privacyParameterSources             map[string]map[int]struct{}
	privacyValues                       map[string]privacyStaticValueV1
	returnPrivacyParameterSources       map[int]struct{}
	throwPrivacyParameterSources        map[int]struct{}
	observablePrivacyParameterSources   map[int]struct{}
	privacyControlSources               map[int]struct{}
	privacyControlValue                 privacyStaticValueV1
	returnPrivacyValue                  privacyStaticValueV1
	throwPrivacyValue                   privacyStaticValueV1
	observablePrivacyValue              privacyStaticValueV1
	returnPrivacyValueSet               bool
	throwPrivacyValueSet                bool
	observablePrivacyValueSet           bool
	privacyUnknownDispatch              bool
	returnPrivacyImplicit               bool
	throwPrivacyImplicit                bool
	surfaceFramePixels                  map[string]string
	currentFuncName                     string
	funcReturnSecretTaint               map[string]bool
	funcParamSecretTaint                map[string]map[string]bool
	discoveredParamTaint                bool
	allowSecretReturn                   bool
	rejectSecretReturn                  bool
	exportedFuncName                    string
	returnSecretTaint                   bool
	throwSecretTaint                    bool
	secretControlDepth                  int
	privacyControlDepth                 int
	surfacePresentedFrames              map[string]frontend.Position
	surfaceFrameOwners                  map[string]string
	surfaceHandleOwners                 map[string]string
	releaseLifecycleUnsupported         string
	loopCurrentOwnerCandidateV1         *LoopCurrentOwnerCandidateV1
	sendTypedOwnedCallsV2               semanticsmodel.SendTypedOwnedCallsV2
}

func newFunctionAnalysisState(
	fn *frontend.FuncDecl,
	policy functionClausePolicy,
	fullName string,
	returnSecretTaint map[string]bool,
	paramSecretTaint map[string]map[string]bool,
	types map[string]*TypeInfo,
) *functionAnalysisState {
	analysis := &functionAnalysisState{
		consentParameter:                  policy.consentParam,
		secretTaint:                       make(map[string]bool),
		privacyParameterSources:           make(map[string]map[int]struct{}),
		privacyValues:                     make(map[string]privacyStaticValueV1),
		returnPrivacyParameterSources:     make(map[int]struct{}),
		throwPrivacyParameterSources:      make(map[int]struct{}),
		observablePrivacyParameterSources: make(map[int]struct{}),
		currentFuncName:                   fullName,
		funcReturnSecretTaint:             returnSecretTaint,
		funcParamSecretTaint:              paramSecretTaint,
		allowSecretReturn:                 policy.hasPrivacy,
		rejectSecretReturn:                fn.ExportName != "",
		exportedFuncName:                  fn.Name,
	}
	for index, param := range fn.Params {
		analysis.privacyParameterSources[param.Name] = map[int]struct{}{index: {}}
		analysis.privacyValues[param.Name] = privacyStaticValueForTypeV1(param.Type.Name)
		if typeUsesSecret(param.Type.Name, types) {
			analysis.secretTaint[param.Name] = true
		}
	}
	if inbound := paramSecretTaint[fullName]; len(inbound) > 0 {
		for name, tainted := range inbound {
			if tainted {
				analysis.secretTaint[name] = true
			}
		}
	}
	return analysis
}

func recordReturnFunctionCaptures(
	analysis *functionAnalysisState,
	captures []frontend.ClosureCapture,
) {
	if analysis == nil || len(captures) == 0 ||
		len(analysis.returnFunctionCaptures) > 0 {
		return
	}
	analysis.returnFunctionCaptures = append(
		[]frontend.ClosureCapture(nil),
		captures...)
}

func recordReturnFunctionTargetMutableGlobalUse(
	analysis *functionAnalysisState,
	sig FuncSig,
) {
	if analysis != nil && sig.TouchesMutableGlobals {
		analysis.returnFunctionTouchesMutableGlobals = true
	}
}

func applyInterfaceFunctionReturnMetadata(
	sig *FuncSig,
	fn *frontend.FuncDecl,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	if sig == nil || fn == nil {
		return false, nil
	}
	changed := false
	for _, stmt := range fn.Body {
		if throwStmt, ok := stmt.(*frontend.ThrowStmt); ok {
			if typeContainsResourceHandle(sig.ThrowsType, types) {
				state := newRegionState(nil)
				initParamRegions(fn.Params, state, types)
				summary, unknown, err := returnResourceSummaryForExpr(
					throwStmt.Value,
					sig.ThrowsType,
					funcs,
					types,
					module,
					imports,
					state,
				)
				if err != nil {
					return false, err
				}
				if !unknown &&
					!returnResourceSummariesEqual(sig.ThrowResourceSummary, summary) {
					sig.ThrowResourceSummary = cloneReturnResourceSummary(summary)
					changed = true
				}
			}
			continue
		}
		if sig.ReturnFunctionType {
			nestedChanged, err := applyInterfaceFunctionReturnParamMetadataFromNestedStmt(
				sig,
				stmt,
				types,
				module,
				imports,
			)
			if err != nil {
				return false, err
			}
			if nestedChanged {
				changed = true
			}
		}
		ret, ok := stmt.(*frontend.ReturnStmt)
		if !ok {
			continue
		}
		if typeContainsResourceHandle(sig.ThrowsType, types) {
			if tryExpr, ok := ret.Value.(*frontend.TryExpr); ok {
				if call, ok := tryExpr.X.(*frontend.CallExpr); ok {
					resolved := call.Name
					calleeSig, ok := funcs[resolved]
					if !ok {
						var err error
						resolved, err = resolveKnownCallName(
							call.Name,
							funcs,
							module,
							imports,
							call.At,
						)
						if err != nil {
							return false, err
						}
						calleeSig, ok = funcs[resolved]
					}
					if ok && calleeSig.ThrowsType != "" {
						state := newRegionState(nil)
						initParamRegions(fn.Params, state, types)
						if err := recordTryCallThrowResourceSummary(
							call,
							calleeSig,
							funcs,
							types,
							module,
							imports,
							state,
						); err != nil {
							return false, err
						}
						if len(state.throwResourceSummary) > 0 &&
							!returnResourceSummariesEqual(
								sig.ThrowResourceSummary,
								state.throwResourceSummary,
							) {
							sig.ThrowResourceSummary = cloneReturnResourceSummary(
								state.throwResourceSummary,
							)
							changed = true
						}
					}
				}
			}
		}
		if typeContainsResourceHandle(sig.ReturnType, types) {
			state := newRegionState(nil)
			initParamRegions(fn.Params, state, types)
			summary, unknown, err := returnResourceSummaryForExpr(
				ret.Value,
				sig.ReturnType,
				funcs,
				types,
				module,
				imports,
				state,
			)
			if err != nil {
				return false, err
			}
			newReturnResourceParam := regionNone
			newReturnResourcePath := ""
			newReturnResourceSummary := ReturnResourceSummary(nil)
			if unknown {
				newReturnResourceParam = regionUnknown
			} else if len(summary) > 0 {
				newReturnResourceSummary = cloneReturnResourceSummary(summary)
				if provenances := summary[""]; len(provenances) == 1 {
					newReturnResourceParam = provenances[0].ParamIndex
					newReturnResourcePath = provenances[0].ParamPath
				}
			}
			if sig.ReturnResourceParam != newReturnResourceParam ||
				sig.ReturnResourcePath != newReturnResourcePath ||
				!returnResourceSummariesEqual(
					sig.ReturnResourceSummary,
					newReturnResourceSummary,
				) {
				sig.ReturnResourceParam = newReturnResourceParam
				sig.ReturnResourcePath = newReturnResourcePath
				sig.ReturnResourceSummary = newReturnResourceSummary
				changed = true
			}
		}
		if typeMayContainRegion(sig.ReturnType, types) &&
			!typeContainsResourceHandle(sig.ReturnType, types) {
			summary, err := returnRegionSummaryForInterfaceExpr(
				ret.Value,
				sig.ReturnType,
				sig.Effects,
				fn,
				globals,
				funcs,
				types,
				module,
				imports,
			)
			if err != nil {
				return false, err
			}
			newReturnRegionParam := regionNone
			if len(summary) > 0 {
				commonParam := regionNone
				for _, paramIndex := range summary {
					if commonParam == regionNone {
						commonParam = paramIndex
						continue
					}
					if commonParam != paramIndex {
						commonParam = regionUnknown
						break
					}
				}
				if commonParam >= 0 {
					newReturnRegionParam = commonParam
				}
			}
			if sig.ReturnRegionParam != newReturnRegionParam ||
				!returnRegionSummariesEqual(sig.ReturnRegionSummary, summary) {
				sig.ReturnRegionParam = newReturnRegionParam
				sig.ReturnRegionSummary = cloneReturnRegionSummary(summary)
				changed = true
			}
		}
		if sig.ReturnFunctionType {
			if closure, ok := ret.Value.(*frontend.ClosureExpr); ok {
				locals, err := interfaceFunctionReturnStubLocals(
					fn.Body,
					ret,
					types,
					module,
					imports,
				)
				if err != nil {
					return false, err
				}
				if err := configureClosureCaptures(
					closure,
					locals,
					funcs,
					types,
					module,
					callableBoundaryReturn,
					true,
					"interface function-typed return",
				); err != nil {
					return false, err
				}
				if len(closure.Captures) > 0 {
					target := closureFunctionValueName(closure, funcs, module)
					if sig.ReturnFunctionSymbol != target {
						sig.ReturnFunctionSymbol = target
						changed = true
					}
					if !closureCapturesEqual(
						sig.ReturnFunctionCaptures,
						closure.Captures,
					) {
						sig.ReturnFunctionCaptures = append(
							[]frontend.ClosureCapture(nil),
							closure.Captures...)
						changed = true
					}
					captureSlots, err := functionCaptureSlotCount(
						closure.Captures,
						types,
					)
					if err != nil {
						return false, err
					}
					escapeKind := CallableEscapeKind("")
					handleValue := false
					if captureSlots > FnPtrEnvSlotCount {
						contract, _ := closureCallableContract(closure, funcs, module)
						escapeKind, handleValue, err = requireCallableContractForOversizedCaptures(
							closure.At,
							target,
							closure.Captures,
							contract,
							types,
						)
						if err != nil {
							return false, err
						}
					}
					if sig.ReturnFunctionEscapeKind != escapeKind {
						sig.ReturnFunctionEscapeKind = escapeKind
						changed = true
					}
					if sig.ReturnFunctionHandleValue != handleValue {
						sig.ReturnFunctionHandleValue = handleValue
						changed = true
					}
					desiredReturnSlots := sig.ReturnSlots
					if handleValue {
						desiredReturnSlots = CallableHandleSlotCount
					}
					if sig.ReturnSlots != desiredReturnSlots {
						sig.ReturnSlots = desiredReturnSlots
						changed = true
					}
				}
				continue
			}
			if id, ok := ret.Value.(*frontend.IdentExpr); ok {
				for i, name := range sig.ParamNames {
					if name != id.Name || i >= len(sig.ParamFunctionTypes) ||
						!sig.ParamFunctionTypes[i] {
						continue
					}
					if sig.ReturnFunctionParamName != name {
						sig.ReturnFunctionParamName = name
						changed = true
					}
				}
				continue
			}
			fieldPath := callbackArgumentName(ret.Value)
			if fieldPath != "" {
				for _, name := range sig.ParamNames {
					if fieldPath == name || !ownershipPathPrefix(name, fieldPath) {
						continue
					}
					if sig.ReturnFunctionParamName != fieldPath {
						sig.ReturnFunctionParamName = fieldPath
						changed = true
					}
				}
			}
		}
		returnFields, err := functionFieldsFromReturnedStructExpr(
			sig.ReturnType,
			ret.Value,
			nil,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if !functionFieldMapsEqual(sig.ReturnFunctionFields, returnFields) {
			sig.ReturnFunctionFields = cloneFunctionFieldMap(returnFields)
			changed = true
		}
		returnPayloadFields, err := enumPayloadFieldsFromReturnedStructExpr(
			sig.ReturnType,
			ret.Value,
			nil,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if !functionFieldMapsEqual(sig.ReturnEnumPayloadFields, returnPayloadFields) {
			sig.ReturnEnumPayloadFields = cloneFunctionFieldMap(returnPayloadFields)
			changed = true
		}
		returnPayloads, err := enumPayloadFunctionsFromReturnedEnumExpr(
			sig.ReturnType,
			ret.Value,
			nil,
			globals,
			funcs,
			types,
			module,
			imports,
		)
		if err != nil {
			return false, err
		}
		if !functionFieldMapsEqual(sig.ReturnEnumPayloadFunctions, returnPayloads) {
			sig.ReturnEnumPayloadFunctions = cloneFunctionFieldMap(returnPayloads)
			changed = true
		}
	}
	return changed, nil
}

func returnRegionSummaryForInterfaceExpr(
	expr frontend.Expr,
	returnType string,
	effectNames []string,
	fn *frontend.FuncDecl,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (ReturnRegionSummary, error) {
	if expr == nil || fn == nil || !typeMayContainRegion(returnType, types) {
		return nil, nil
	}
	state := newRegionState(nil)
	initParamRegions(fn.Params, state, types)
	locals, err := interfaceParamRegionLocals(fn.Params, types, module, imports)
	if err != nil {
		return nil, err
	}
	effects := newEffectContext(
		module+"."+fn.Name,
		effectNames,
		fn.Uses,
		strings.HasPrefix(module, "__"),
	)
	tname, regionID, err := checkExprWithEffects(
		expr,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
		effects,
		nil,
	)
	if err != nil {
		return nil, err
	}
	if !typesCompatibleWithNullPtr(returnType, tname, expr) {
		if reason := scalarTypeMismatchReasonV1(returnType, tname); reason != "" {
			return nil, fmt.Errorf("%s: %s", frontend.FormatPos(expr.Pos()), reason)
		}
		return nil, fmt.Errorf(
			"%s: type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(expr.Pos()),
			returnType,
			tname,
		)
	}
	tree := regionTreeForExpr(returnType, expr, regionID, types, state)
	if len(tree) == 0 {
		return nil, nil
	}
	if err := state.recordReturnRegionSummary(tree, expr.Pos()); err != nil {
		return nil, err
	}
	return cloneReturnRegionSummary(state.returnRegionSummary), nil
}

func interfaceParamRegionLocals(
	params []frontend.ParamDecl,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]LocalInfo, error) {
	locals := make(map[string]LocalInfo, len(params))
	slotIndex := 0
	for _, param := range params {
		paramTypeName, err := resolveTypeName(&param.Type, module, imports)
		if err != nil {
			return nil, err
		}
		info, err := ensureTypeInfo(paramTypeName, types)
		if err != nil {
			return nil, err
		}
		locals[param.Name] = LocalInfo{
			Base:      slotIndex,
			SlotCount: info.SlotCount,
			TypeName:  paramTypeName,
			Mutable:   param.Ownership == "inout",
		}
		slotIndex += info.SlotCount
	}
	return locals, nil
}

func applyInterfaceFunctionReturnParamMetadataFromNestedStmt(
	sig *FuncSig,
	stmt frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, error) {
	match, ok := stmt.(*frontend.MatchStmt)
	if !ok {
		return false, nil
	}
	payloadBindings, err := interfaceMatchFunctionPayloadBindings(
		*sig,
		match,
		types,
		module,
		imports,
	)
	if err != nil {
		return false, err
	}
	changed := false
	for _, c := range match.Cases {
		for _, caseStmt := range c.Body {
			ret, ok := caseStmt.(*frontend.ReturnStmt)
			if !ok {
				continue
			}
			paramRef := interfaceFunctionReturnParamRef(
				*sig,
				ret.Value,
				payloadBindings,
			)
			if paramRef == "" || sig.ReturnFunctionParamName == paramRef {
				continue
			}
			sig.ReturnFunctionParamName = paramRef
			changed = true
		}
	}
	return changed, nil
}

func interfaceFunctionReturnParamRef(
	sig FuncSig,
	expr frontend.Expr,
	payloadBindings map[string]string,
) string {
	if id, ok := expr.(*frontend.IdentExpr); ok {
		if payloadRef := payloadBindings[id.Name]; payloadRef != "" {
			return payloadRef
		}
		for i, name := range sig.ParamNames {
			if name == id.Name && i < len(sig.ParamFunctionTypes) &&
				sig.ParamFunctionTypes[i] {
				return name
			}
		}
	}
	fieldPath := callbackArgumentName(expr)
	if fieldPath == "" {
		return ""
	}
	for _, name := range sig.ParamNames {
		if fieldPath != name && ownershipPathPrefix(name, fieldPath) {
			return fieldPath
		}
	}
	return ""
}

func interfaceMatchFunctionPayloadBindings(
	sig FuncSig,
	match *frontend.MatchStmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]string, error) {
	id, ok := match.Value.(*frontend.IdentExpr)
	if !ok {
		return nil, nil
	}
	paramIndex := -1
	for i, name := range sig.ParamNames {
		if name == id.Name {
			paramIndex = i
			break
		}
	}
	if paramIndex < 0 || paramIndex >= len(sig.ParamTypes) {
		return nil, nil
	}
	scrutType := sig.ParamTypes[paramIndex]
	bindings := map[string]string{}
	for _, c := range match.Cases {
		enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr)
		if !ok {
			continue
		}
		caseType, caseInfo, found, err := resolveEnumCasePattern(
			enumPat,
			types,
			module,
			imports,
		)
		if err != nil {
			return nil, err
		}
		if !found || caseType != scrutType {
			continue
		}
		for i, binding := range enumPat.Bindings {
			if i >= len(caseInfo.PayloadFunctionTypes) ||
				!caseInfo.PayloadFunctionTypes[i] {
				continue
			}
			bindings[binding] = id.Name + "#" + enumPayloadFunctionKey(
				caseInfo.Ordinal,
				i,
			)
		}
	}
	return bindings, nil
}

func interfaceFunctionReturnStubLocals(
	body []frontend.Stmt,
	stop *frontend.ReturnStmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (map[string]LocalInfo, error) {
	locals := map[string]LocalInfo{}
	slot := 0
	for _, stmt := range body {
		if stmt == stop {
			break
		}
		let, ok := stmt.(*frontend.LetStmt)
		if !ok {
			continue
		}
		typeName, err := resolveTypeName(&let.Type, module, imports)
		if err != nil {
			return nil, err
		}
		info, ok := types[typeName]
		if !ok {
			return nil, fmt.Errorf(
				"%s: unknown type '%s'",
				frontend.FormatPos(let.At),
				typeName,
			)
		}
		locals[let.Name] = LocalInfo{
			Base:      slot,
			SlotCount: info.SlotCount,
			TypeName:  typeName,
			Mutable:   let.Mutable,
			Const:     let.Const,
		}
		slot += info.SlotCount
	}
	return locals, nil
}

func (analysis *functionAnalysisState) localSecretTainted(name string) bool {
	return analysis != nil && analysis.secretTaint != nil && analysis.secretTaint[name]
}

func (analysis *functionAnalysisState) setLocalSecretTaint(name string, tainted bool) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.secretTaint == nil {
		analysis.secretTaint = make(map[string]bool)
	}
	if tainted {
		analysis.secretTaint[name] = true
		return
	}
	delete(analysis.secretTaint, name)
}

func (analysis *functionAnalysisState) localPrivacyParameterSourcesV1(
	name string,
) map[int]struct{} {
	if analysis == nil || analysis.privacyParameterSources == nil {
		return nil
	}
	return clonePrivacyParameterSourceSetV1(analysis.privacyParameterSources[name])
}

func (analysis *functionAnalysisState) addLocalPrivacyParameterSourcesV1(
	name string,
	sources map[int]struct{},
) {
	if analysis == nil || name == "" || len(sources) == 0 {
		return
	}
	if analysis.privacyParameterSources == nil {
		analysis.privacyParameterSources = make(map[string]map[int]struct{})
	}
	merged := analysis.privacyParameterSources[name]
	if merged == nil {
		merged = make(map[int]struct{}, len(sources))
		analysis.privacyParameterSources[name] = merged
	}
	for source := range sources {
		merged[source] = struct{}{}
	}
}

func (analysis *functionAnalysisState) setLocalPrivacyParameterSourcesV1(
	name string,
	sources map[int]struct{},
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.privacyParameterSources == nil {
		analysis.privacyParameterSources = make(map[string]map[int]struct{})
	}
	analysis.privacyParameterSources[name] = mergePrivacyParameterSourceSetsV1(
		analysis.privacyParameterSources[name],
		sources,
	)
}

func (analysis *functionAnalysisState) setLocalPrivacyValueV1(
	name string,
	value privacyStaticValueV1,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.privacyValues == nil {
		analysis.privacyValues = make(map[string]privacyStaticValueV1)
	}
	if existing, ok := analysis.privacyValues[name]; ok {
		joined, err := joinPrivacyStaticValuesV1(existing, value)
		if err != nil {
			analysis.privacyValues[name] = unknownDispatchPrivacyStaticValueV1()
			return
		}
		value = joined
	}
	analysis.privacyValues[name] = value
}

func (analysis *functionAnalysisState) recordReturnPrivacyValueV1(
	value privacyStaticValueV1,
) error {
	if analysis == nil {
		return nil
	}
	if !analysis.returnPrivacyValueSet {
		analysis.returnPrivacyValue = value
		analysis.returnPrivacyValueSet = true
		return nil
	}
	joined, err := joinPrivacyStaticValuesV1(analysis.returnPrivacyValue, value)
	if err != nil {
		return err
	}
	analysis.returnPrivacyValue = joined
	return nil
}

func (analysis *functionAnalysisState) recordThrowPrivacyValueV1(
	value privacyStaticValueV1,
) error {
	if analysis == nil {
		return nil
	}
	if !analysis.throwPrivacyValueSet {
		analysis.throwPrivacyValue = value
		analysis.throwPrivacyValueSet = true
		return nil
	}
	joined, err := joinPrivacyStaticValuesV1(analysis.throwPrivacyValue, value)
	if err != nil {
		return err
	}
	analysis.throwPrivacyValue = joined
	return nil
}

func (analysis *functionAnalysisState) recordObservablePrivacyEffectV1(
	sources map[int]struct{},
	value privacyStaticValueV1,
) error {
	if analysis == nil {
		return nil
	}
	if analysis.observablePrivacyParameterSources == nil {
		analysis.observablePrivacyParameterSources = make(map[int]struct{})
	}
	if analysis.underPrivacyControlV1() {
		sources = mergePrivacyParameterSourceSetsV1(
			sources,
			analysis.privacyControlSources,
		)
		joined, err := joinPrivacyStaticValuesV1(value, analysis.privacyControlValue)
		if err != nil {
			return err
		}
		value = withPrivacyStaticFlagV1(joined, "IMPLICIT_FLOW")
	}
	for source := range sources {
		analysis.observablePrivacyParameterSources[source] = struct{}{}
	}
	if !analysis.observablePrivacyValueSet {
		analysis.observablePrivacyValue = value
		analysis.observablePrivacyValueSet = true
	} else {
		joined, err := joinPrivacyStaticValuesV1(analysis.observablePrivacyValue, value)
		if err != nil {
			return err
		}
		analysis.observablePrivacyValue = joined
	}
	if value.UnknownDispatch {
		analysis.privacyUnknownDispatch = true
	}
	return nil
}

func (analysis *functionAnalysisState) recordReturnPrivacySourcesV1(
	sources map[int]struct{},
	implicit bool,
) {
	if analysis == nil {
		return
	}
	for source := range sources {
		analysis.returnPrivacyParameterSources[source] = struct{}{}
	}
	if implicit {
		analysis.returnPrivacyImplicit = true
		for source := range analysis.privacyControlSources {
			analysis.returnPrivacyParameterSources[source] = struct{}{}
		}
	}
}

func (analysis *functionAnalysisState) recordThrowPrivacySourcesV1(
	sources map[int]struct{},
	implicit bool,
) {
	if analysis == nil {
		return
	}
	for source := range sources {
		analysis.throwPrivacyParameterSources[source] = struct{}{}
	}
	if implicit {
		analysis.throwPrivacyImplicit = true
		for source := range analysis.privacyControlSources {
			analysis.throwPrivacyParameterSources[source] = struct{}{}
		}
	}
}

func clonePrivacyParameterSourceSetV1(
	sources map[int]struct{},
) map[int]struct{} {
	if len(sources) == 0 {
		return nil
	}
	out := make(map[int]struct{}, len(sources))
	for source := range sources {
		out[source] = struct{}{}
	}
	return out
}

func mergePrivacyParameterSourceSetsV1(
	sets ...map[int]struct{},
) map[int]struct{} {
	var out map[int]struct{}
	for _, sources := range sets {
		for source := range sources {
			if out == nil {
				out = make(map[int]struct{})
			}
			out[source] = struct{}{}
		}
	}
	return out
}

func privacyParameterSourceSliceV1(sources map[int]struct{}) []int {
	out := make([]int, 0, len(sources))
	for source := range sources {
		out = append(out, source)
	}
	sort.Ints(out)
	return out
}

func (analysis *functionAnalysisState) localSurfaceFramePixels(name string) bool {
	_, ok := analysis.localSurfaceFramePixelsSource(name)
	return ok
}

func (analysis *functionAnalysisState) localSurfaceFramePixelsSource(
	name string,
) (string, bool) {
	if analysis == nil || analysis.surfaceFramePixels == nil {
		return "", false
	}
	source, ok := analysis.surfaceFramePixels[name]
	return source, ok
}

func (analysis *functionAnalysisState) setLocalSurfaceFramePixelsSource(
	name string,
	frameName string,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfaceFramePixels == nil {
		analysis.surfaceFramePixels = make(map[string]string)
	}
	if frameName != "" {
		analysis.surfaceFramePixels[name] = frameName
		return
	}
	delete(analysis.surfaceFramePixels, name)
}

func bindLocalSurfaceFramePixelsSource(
	locals map[string]LocalInfo,
	analysis *functionAnalysisState,
	name string,
	frameName string,
) {
	if analysis != nil {
		analysis.setLocalSurfaceFramePixelsSource(name, frameName)
	}
	if info, ok := locals[name]; ok {
		info.SurfaceFramePixelsSource = frameName
		locals[name] = info
	}
}

func (analysis *functionAnalysisState) markSurfaceFramePresented(
	name string,
	pos frontend.Position,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfacePresentedFrames == nil {
		analysis.surfacePresentedFrames = make(map[string]frontend.Position)
	}
	analysis.surfacePresentedFrames[name] = pos
}

func (analysis *functionAnalysisState) clearSurfaceFramePresented(name string) {
	if analysis == nil || name == "" {
		return
	}
	delete(analysis.surfacePresentedFrames, name)
}

func (analysis *functionAnalysisState) localSurfaceFrameOwner(
	name string,
) (string, bool) {
	if analysis == nil || analysis.surfaceFrameOwners == nil {
		return "", false
	}
	owner, ok := analysis.surfaceFrameOwners[name]
	return owner, ok
}

func (analysis *functionAnalysisState) setLocalSurfaceFrameOwner(
	name string,
	owner string,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfaceFrameOwners == nil {
		analysis.surfaceFrameOwners = make(map[string]string)
	}
	if owner != "" {
		analysis.surfaceFrameOwners[name] = owner
		return
	}
	delete(analysis.surfaceFrameOwners, name)
}

func (analysis *functionAnalysisState) localSurfaceHandleOwner(
	name string,
) (string, bool) {
	if analysis == nil || analysis.surfaceHandleOwners == nil {
		return "", false
	}
	owner, ok := analysis.surfaceHandleOwners[name]
	return owner, ok
}

func (analysis *functionAnalysisState) setLocalSurfaceHandleOwner(
	name string,
	owner string,
) {
	if analysis == nil || name == "" {
		return
	}
	if analysis.surfaceHandleOwners == nil {
		analysis.surfaceHandleOwners = make(map[string]string)
	}
	if owner != "" {
		analysis.surfaceHandleOwners[name] = owner
		return
	}
	delete(analysis.surfaceHandleOwners, name)
}

func (analysis *functionAnalysisState) checkSurfaceFramePixelsUsable(
	name string,
	pos frontend.Position,
) error {
	frameName, ok := analysis.localSurfaceFramePixelsSource(name)
	if !ok || frameName == "" || analysis.surfacePresentedFrames == nil {
		return nil
	}
	if _, presented := analysis.surfacePresentedFrames[frameName]; !presented {
		return nil
	}
	return lifetimeDiagnosticf(
		pos,
		("surface frame pixels alias '%s' cannot be used after frame " +
			"'%s' was presented; keep Frame.pixels local to the active " +
			"Surface frame"),
		name,
		frameName,
	)
}

func (analysis *functionAnalysisState) underSecretControl() bool {
	return analysis != nil && analysis.secretControlDepth > 0
}

func (analysis *functionAnalysisState) underPrivacyControlV1() bool {
	return analysis != nil && analysis.privacyControlDepth > 0
}

func (analysis *functionAnalysisState) withSecretControl(
	tainted bool,
	fn func() error,
) error {
	return analysis.withSecretControlSourcesV1(
		tainted,
		nil,
		privacyStaticValueForTypeV1(""),
		fn,
	)
}

func (analysis *functionAnalysisState) withSecretControlSourcesV1(
	tainted bool,
	sources map[int]struct{},
	value privacyStaticValueV1,
	fn func() error,
) error {
	privacyControlled := value.Class != "" &&
		value.Class != semanticsmodel.PrivacyClassPublicV1
	privacyControlled = privacyControlled || len(sources) > 0 || value.UnknownDispatch
	if analysis == nil || (!tainted && !privacyControlled) {
		return fn()
	}
	savedSources := clonePrivacyParameterSourceSetV1(analysis.privacyControlSources)
	savedValue := analysis.privacyControlValue
	analysis.privacyControlSources = mergePrivacyParameterSourceSetsV1(
		analysis.privacyControlSources,
		sources,
	)
	joined, err := joinPrivacyStaticValuesV1(analysis.privacyControlValue, value)
	if err != nil {
		return err
	}
	analysis.privacyControlValue = withPrivacyStaticFlagV1(joined, "IMPLICIT_FLOW")
	analysis.privacyControlDepth++
	if tainted {
		analysis.secretControlDepth++
	}
	defer func() {
		analysis.privacyControlDepth--
		if tainted {
			analysis.secretControlDepth--
		}
		analysis.privacyControlSources = savedSources
		analysis.privacyControlValue = savedValue
	}()
	return fn()
}

func (analysis *functionAnalysisState) markFunctionParamSecretTaint(
	funcName, paramName string,
) {
	if analysis == nil || funcName == "" || paramName == "" ||
		analysis.funcParamSecretTaint == nil {
		return
	}
	params := analysis.funcParamSecretTaint[funcName]
	if params == nil {
		params = make(map[string]bool)
		analysis.funcParamSecretTaint[funcName] = params
	}
	if !params[paramName] {
		params[paramName] = true
		analysis.discoveredParamTaint = true
	}
}

func (analysis *functionAnalysisState) copySecretTaint() map[string]bool {
	if analysis == nil || len(analysis.secretTaint) == 0 {
		return make(map[string]bool)
	}
	out := make(map[string]bool, len(analysis.secretTaint))
	for name, tainted := range analysis.secretTaint {
		if tainted {
			out[name] = true
		}
	}
	return out
}

func (analysis *functionAnalysisState) restoreSecretTaint(snapshot map[string]bool) {
	if analysis == nil {
		return
	}
	analysis.secretTaint = copySecretTaintMap(snapshot)
}

func copySecretTaintMap(src map[string]bool) map[string]bool {
	if len(src) == 0 {
		return make(map[string]bool)
	}
	dst := make(map[string]bool, len(src))
	for name, tainted := range src {
		if tainted {
			dst[name] = true
		}
	}
	return dst
}

func mergeSecretTaintMaps(a, b map[string]bool) map[string]bool {
	merged := copySecretTaintMap(a)
	for name, tainted := range b {
		if tainted {
			merged[name] = true
		}
	}
	return merged
}

func validateDeferBodyControl(stmts []frontend.Stmt, loopDepth int) error {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.ReturnStmt:
			return fmt.Errorf("%s: return is not allowed in defer", frontend.FormatPos(s.At))
		case *frontend.ThrowStmt:
			return fmt.Errorf("%s: throw is not allowed in defer", frontend.FormatPos(s.At))
		case *frontend.DeferStmt:
			return fmt.Errorf("%s: nested defer is not allowed in defer", frontend.FormatPos(s.At))
		case *frontend.BreakStmt:
			if loopDepth == 0 {
				return fmt.Errorf(("%s: break is not allowed in defer outside a cleanup-local " +
					"loop"), frontend.FormatPos(s.At))
			}
		case *frontend.ContinueStmt:
			if loopDepth == 0 {
				return fmt.Errorf(("%s: continue is not allowed in defer outside a " +
					"cleanup-local loop"), frontend.FormatPos(s.At))
			}
		case *frontend.IfStmt:
			if err := validateDeferBodyControl(s.Then, loopDepth); err != nil {
				return err
			}
			if err := validateDeferBodyControl(s.Else, loopDepth); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := validateDeferBodyControl(s.Then, loopDepth); err != nil {
				return err
			}
			if err := validateDeferBodyControl(s.Else, loopDepth); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth+1); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth+1); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			for _, c := range s.Cases {
				if err := validateDeferBodyControl(c.Body, loopDepth); err != nil {
					return err
				}
			}
		case *frontend.IslandStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth); err != nil {
				return err
			}
		case *frontend.UnsafeStmt:
			if err := validateDeferBodyControl(s.Body, loopDepth); err != nil {
				return err
			}
		}
	}
	return nil
}

type deferredResourceFinalizer struct {
	ownerPath string
	pos       frontend.Position
}

func deferredResourceFinalizers(stmts []frontend.Stmt) []deferredResourceFinalizer {
	var finalizers []deferredResourceFinalizer
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.DropStmt:
			ownerPath := s.OwnerPath
			if ownerPath == "" {
				ownerPath, _ = resourcePathForExpr(s.Value)
			}
			finalizers = append(finalizers, deferredResourceFinalizer{
				ownerPath: ownerPath,
				pos:       s.At,
			})
		case *frontend.FreeStmt:
			finalizers = append(finalizers, deferredResourceFinalizer{
				ownerPath: s.OwnerPath,
				pos:       s.At,
			})
		}
	}
	return finalizers
}

func checkDeferBody(
	body []frontend.Stmt,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	returnType string,
	borrowedParams map[string]struct{},
	inoutParams map[string]struct{},
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) error {
	savedRegionVars := copyRegionVars(state.regionVars)
	savedFutureBackingLocals := state.futureBackingLocals
	// The deferred body may run after a later binding has become live.
	state.futureBackingLocals = nil
	savedUnknownVars := copyBoolMap(state.unknownVars)
	savedUnknownConflicts := copyRegionConflictMap(state.unknownConflicts)
	savedReachable := state.reachable
	savedConsumedVars := copyConsumedVars(state.consumedVars)
	savedMaybeConsumedVars := copyOwnershipJoinConflicts(state.maybeConsumedVars)
	savedOwnershipAliases := copyStringMap(state.ownershipAliases)
	savedBorrowedPtrAliases := copyStringMap(state.borrowedPtrAliases)
	savedOwnedRegionSliceOwners := copyStringMap(state.ownedRegionSliceOwners)
	savedOwnedAllocationSlices := copyBoolMap(state.ownedAllocationSlices)
	savedAwaitInvalidatedBorrow := copyPositionByIntMap(state.awaitInvalidatedBorrow)
	savedConsumedResources := copyConsumedResources(state.consumedResources)
	savedResourceVars := copyResourceVars(state.resourceVars)
	savedUnknownResources := copyUnknownResources(state.unknownResources)
	savedFinalizedResources := copyFinalizedResources(state.finalizedResources)
	savedSecretTaint := analysis.copySecretTaint()
	savedNextResourceID := state.nextResourceID
	savedReturnRegion := state.returnRegion
	savedReturnRegionSet := state.returnRegionSet
	savedReturnRegionSummary := cloneReturnRegionSummary(state.returnRegionSummary)
	savedReturnOwnerSummary := cloneReturnResourceSummary(state.returnOwnerSummary)
	savedLoopDepth := state.loopDepth
	savedUnsafeDepth := state.unsafeDepth
	savedAllowThrowDepth := state.allowThrowDepth
	savedAllowThrowCall := state.allowThrowCall
	savedAllowCatchDepth := state.allowCatchDepth
	savedAllowCatchCall := state.allowCatchCall
	savedAllowAwaitDepth := state.allowAwaitDepth
	savedAllowAwaitCall := state.allowAwaitCall
	defer func() {
		state.regionVars = savedRegionVars
		state.futureBackingLocals = savedFutureBackingLocals
		state.unknownVars = savedUnknownVars
		state.unknownConflicts = savedUnknownConflicts
		state.reachable = savedReachable
		state.consumedVars = savedConsumedVars
		state.maybeConsumedVars = savedMaybeConsumedVars
		state.ownershipAliases = savedOwnershipAliases
		state.borrowedPtrAliases = savedBorrowedPtrAliases
		state.ownedRegionSliceOwners = savedOwnedRegionSliceOwners
		state.ownedAllocationSlices = savedOwnedAllocationSlices
		state.awaitInvalidatedBorrow = savedAwaitInvalidatedBorrow
		state.consumedResources = savedConsumedResources
		state.resourceVars = savedResourceVars
		state.unknownResources = savedUnknownResources
		state.finalizedResources = savedFinalizedResources
		analysis.restoreSecretTaint(savedSecretTaint)
		state.nextResourceID = savedNextResourceID
		state.returnRegion = savedReturnRegion
		state.returnRegionSet = savedReturnRegionSet
		state.returnRegionSummary = savedReturnRegionSummary
		state.returnOwnerSummary = savedReturnOwnerSummary
		state.loopDepth = savedLoopDepth
		state.unsafeDepth = savedUnsafeDepth
		state.allowThrowDepth = savedAllowThrowDepth
		state.allowThrowCall = savedAllowThrowCall
		state.allowCatchDepth = savedAllowCatchDepth
		state.allowCatchCall = savedAllowCatchCall
		state.allowAwaitDepth = savedAllowAwaitDepth
		state.allowAwaitCall = savedAllowAwaitCall
	}()
	state.loopDepth = 0
	return checkStmts(
		body,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		returnType,
		borrowedParams,
		inoutParams,
		state,
		effects,
		analysis,
	)
}

func copyBoolMap(src map[string]bool) map[string]bool {
	if len(src) == 0 {
		return make(map[string]bool)
	}
	dst := make(map[string]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyStringMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return make(map[string]string)
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyRegionConflictMap(src map[string]regionConflict) map[string]regionConflict {
	if len(src) == 0 {
		return make(map[string]regionConflict)
	}
	dst := make(map[string]regionConflict, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyConsumedVars(src map[string]frontend.Position) map[string]frontend.Position {
	if len(src) == 0 {
		return make(map[string]frontend.Position)
	}
	dst := make(map[string]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyOwnershipJoinConflicts(
	src map[string]ownershipJoinConflict,
) map[string]ownershipJoinConflict {
	if len(src) == 0 {
		return make(map[string]ownershipJoinConflict)
	}
	dst := make(map[string]ownershipJoinConflict, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyConsumedResources(src map[int]frontend.Position) map[int]frontend.Position {
	if len(src) == 0 {
		return make(map[int]frontend.Position)
	}
	dst := make(map[int]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyPositionByIntMap(src map[int]frontend.Position) map[int]frontend.Position {
	if len(src) == 0 {
		return make(map[int]frontend.Position)
	}
	dst := make(map[int]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyPositionByStringMap(
	src map[string]frontend.Position,
) map[string]frontend.Position {
	if len(src) == 0 {
		return make(map[string]frontend.Position)
	}
	dst := make(map[string]frontend.Position, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyResourceVars(src map[string]int) map[string]int {
	if len(src) == 0 {
		return make(map[string]int)
	}
	dst := make(map[string]int, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyUnknownResources(src map[int]bool) map[int]bool {
	if len(src) == 0 {
		return make(map[int]bool)
	}
	dst := make(map[int]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func copyFinalizedResources(
	src map[int]resourceFinalization,
) map[int]resourceFinalization {
	if len(src) == 0 {
		return make(map[int]resourceFinalization)
	}
	dst := make(map[int]resourceFinalization, len(src))
	for k, v := range src {
		dst[k] = copyResourceFinalization(v)
	}
	return dst
}

func copyResourceFinalization(src resourceFinalization) resourceFinalization {
	dst := src
	if len(src.states) > 0 {
		dst.states = make(map[string]frontend.Position, len(src.states))
		for state, pos := range src.states {
			dst.states[state] = pos
		}
	}
	return dst
}

func ownershipJoinConflictPosition(conflict ownershipJoinConflict) frontend.Position {
	switch {
	case conflict.leftConsumed && conflict.rightConsumed:
		return earliestPosition(conflict.leftPos, conflict.rightPos)
	case conflict.leftConsumed:
		return conflict.leftPos
	case conflict.rightConsumed:
		return conflict.rightPos
	default:
		return frontend.Position{}
	}
}

func earliestPosition(a, b frontend.Position) frontend.Position {
	if a.Line == 0 {
		return b
	}
	if b.Line == 0 {
		return a
	}
	if a.Line < b.Line || (a.Line == b.Line && a.Col <= b.Col) {
		return a
	}
	return b
}

func earliestFinalization(a, b resourceFinalization) resourceFinalization {
	if earliestPosition(a.pos, b.pos) == a.pos {
		return a
	}
	return b
}
