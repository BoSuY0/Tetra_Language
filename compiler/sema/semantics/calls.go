package semantics

import (
	"fmt"
	"strings"
	frontend "tetra_language/compiler/frontend/syntax"
)

func checkCallExprWithEffects(
	e *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, int, error) {
	if err := rewriteGenericScalarSlice(e, module, imports); err != nil {
		return "", regionNone, err
	}
	if err := rewriteScopedClosureCall(e, locals, funcs, state); err != nil {
		return "", regionNone, err
	}
	for _, arg := range e.Args {
		if id, ok := arg.(*frontend.IdentExpr); ok && locals[id.Name].ScopedClosure {
			return "", regionNone, scopedClosureEscape(id.At, id.Name)
		}
	}
	if frontend.IsLayoutQuery(e.Name) {
		name, _, err := ResolveLayoutQuery(e, types, module, imports)
		if err == nil {
			e.TypeArgs[0].Name = name
			e.ResolvedType = "usize"
		}
		return "usize", regionNone, err
	}
	if e.Name == CollectionCapacityLimitBuiltin {
		return "i32", regionNone, checkCollectionCapacityLimit(e, types, module, imports, state)
	}
	if e.Name == frontend.AddressOfCall {
		if err := requireCOperation(e.At, state, effects); err != nil {
			return "", regionNone, err
		}
		name, symbol, err := cStaticAddress(e, locals, globals)
		if err != nil {
			return "", regionNone, err
		}
		analysis.recordCOperation(e, COperation{Address: true, Symbol: symbol, Result: name})
		e.ResolvedType = name
		_, err = ensureTypeInfo(name, types)
		return name, regionNone, err
	}
	scalarCheck := func(arg frontend.Expr) (string, error) {
		name, _, err := checkExprWithEffects(
			arg, locals, globals, funcs, types, module, imports, state, effects, analysis,
		)
		return name, err
	}
	if IsSecretOperation(e.Name) {
		result, err := checkSecretOperation(e, types, locals, effects, analysis, scalarCheck)
		return result, regionNone, err
	}
	if e.Name == "core.start_async" {
		return checkFutureStart(e, funcs, types, state, effects, scalarCheck)
	}
	if e.Name == ScopedThreadStart {
		return checkScopedThreadStart(e, funcs, types, state, effects, scalarCheck)
	}
	if e.Name == ScopedThreadJoin && (state == nil || state.async || !state.explicitMemoryRuntimeV2) {
		return "", regionNone, fmt.Errorf(
			"%s: join_thread requires a synchronous function and explicit Memory runtime v2",
			frontend.FormatPos(e.At),
		)
	}
	if e.Name == ScopedChannelOpen || e.Name == ScopedChannelControl ||
		e.Name == ScopedChannelSend || e.Name == ScopedChannelReceive {
		return checkScopedChannel(e, types, module, imports, state, effects, scalarCheck)
	}
	if IsFutureCombinator(e.Name) {
		result, err := checkFutureComposition(e, types, state, effects, scalarCheck)
		if err == nil {
			state.invalidateBorrowedRegionsAfterAwait(e.At, locals, types)
		}
		return result, regionNone, err
	}
	if e.Name == frontend.InlineAssemblyCall {
		if err := effects.requireForeign(e.At, "inline assembly"); err != nil {
			return "", regionNone, err
		}
		if state == nil || !state.inUnsafe() {
			return "", regionNone, effectDiagnosticf(e.At, "asm requires an unsafe block")
		}
		if caller, ok := currentCallerSignature(effects, funcs); ok && caller.HasRealtime {
			return "", regionNone, effectDiagnosticf(e.At, "realtime functions cannot use inline asm")
		}
		return "void", regionNone, checkAssembly(e, locals, types, scalarCheck)
	}
	if spec, ok := DeviceIntrinsic(e.Name); ok {
		if state == nil || !state.inUnsafe() {
			return "", regionNone, effectDiagnosticf(e.At, "%s requires an unsafe block", e.Name)
		}
		if spec.requiresMMIO() {
			if err := effects.require(e.At, "mmio"); err != nil {
				return "", regionNone, err
			}
		}
		result, err := checkDeviceCall(e, spec, types, module, imports, scalarCheck)
		return result, regionNone, err
	}
	if name, handled, err := checkedVectorLiteral(e, types, module, imports, scalarCheck); handled {
		return name, regionNone, err
	}
	if e.Name == frontend.ArrayLiteralCall || e.Name == frontend.TupleLiteralCall {
		if e.Name == frontend.ArrayLiteralCall && len(e.Args) != 0 {
			if caller, ok := currentCallerSignature(effects, funcs); ok {
				err := validateImplicitAllocation(caller, "array literal", e.At)
				if err != nil {
					return "", regionNone, err
				}
			}
		}
		name, err := inferAggregateLiteral(e, types, scalarCheck)
		return name, regionNone, err
	}
	if e.Name == frontend.CastCall {
		foreignType, symbol, err := resolveCFunctionAddress(e, locals, globals, funcs, module, imports)
		if err != nil {
			return "", regionNone, err
		}
		if symbol != "" {
			if err := requireCOperation(e.At, state, effects); err != nil {
				return "", regionNone, err
			}
			analysis.recordCOperation(e, COperation{Address: true, Symbol: symbol, Result: foreignType})
			e.ResolvedType = foreignType
			_, err := ensureTypeInfo(foreignType, types)
			return foreignType, regionNone, err
		}
		operandType, operandRegion := "", regionNone
		name, err := checkScalarCast(e, types, module, imports, func(arg frontend.Expr) (string, error) {
			checkedType, checkedRegion, err := checkExprWithEffects(
				arg, locals, globals, funcs, types, module, imports, state, effects, analysis,
			)
			operandType, operandRegion = checkedType, checkedRegion
			return checkedType, err
		})
		if err != nil {
			return "", regionNone, err
		}
		if (isRawAddress(operandType) || isRawAddress(name)) && !state.inUnsafe() {
			return "", regionNone, effectDiagnosticf(e.At, "raw pointer casts require an unsafe block")
		}
		e.ResolvedType = name
		e.TypeArgs[0].Name = name
		if isRawAddress(name) || types[name] != nil && types[name].Dynamic != nil {
			return name, operandRegion, nil
		}
		return name, regionNone, nil
	}
	infer := func(expr frontend.Expr) (string, error) {
		return inferExprTypeForDecl(expr, locals, globals, funcs, types, module, imports)
	}
	if receiver, name := cCallbackReceiver(e, locals, globals, infer); receiver != nil {
		if err := validateCForeignCallContext(e.At, effects, funcs); err != nil {
			return "", regionNone, err
		}
		params, result, variadic, _ := CFunctionType(name)
		if err := validateCValue(name, false, types); err != nil {
			return "", regionNone, err
		}
		return checkCCall(e, COperation{Receiver: receiver, Result: result, Variadic: variadic},
			params, nil, types, state, effects, analysis, scalarCheck)
	}
	if op, receiver, args := rawOperationSource(e, locals, globals); receiver != nil {
		pointer, err := inferExprTypeForDecl(receiver, locals, globals, funcs, types, module, imports)
		if _, _, typed := RawPointerElement(pointer); err == nil && typed {
			if !state.inUnsafe() {
				return "", regionNone, effectDiagnosticf(e.At, "raw pointer %s requires an unsafe block", op)
			}
			if len(e.TypeArgs) != 0 {
				return "", regionNone, fmt.Errorf("raw pointer %s takes no type arguments", op)
			}
			for _, label := range e.ArgLabels {
				if label != "" {
					return "", regionNone, fmt.Errorf("raw pointer %s takes no argument labels", op)
				}
			}
			_, region, err := checkExprWithEffects(
				receiver, locals, globals, funcs, types, module, imports, state, effects, analysis,
			)
			if err != nil {
				return "", regionNone, err
			}
			result, err := rawMethodType(op, pointer, args, e.At, types, scalarCheck)
			if err != nil {
				return "", regionNone, err
			}
			e.Name = rawMethodPrefix + op
			e.Args = append([]frontend.Expr{receiver}, args...)
			e.ResolvedType = result
			if op == "offset" || op == "slice" || op == "read" && typeMayContainRegion(result, types) {
				return result, region, nil
			}
			return result, regionNone, nil
		}
	}
	if isScalarIntrinsicSource(e.Name, locals, globals, funcs, module, imports, e.At) {
		name, err := checkScalarIntrinsic(e, types, scalarCheck)
		if err == nil && !strings.HasPrefix(e.Name, "core.") {
			e.Name = "core." + e.Name
		}
		return name, regionNone, err
	}
	inferReceiver := func(arg frontend.Expr) (string, error) {
		return inferExprTypeForDecl(arg, locals, globals, funcs, types, module, imports)
	}
	rewriteDynamicReceiverCall(e, locals, globals, types, inferReceiver)
	rewriteConcreteReceiverCall(e, locals, globals, funcs, inferReceiver)
	callerSig, hasCallerSig := currentCallerSignature(effects, funcs)
	if err := checkTaskOwnedBuiltinBoundaryV2(e, state); err != nil {
		return "", regionNone, err
	}
	if rewritten, err := rewriteSliceViewMethodCall(e, locals, globals, types); rewritten ||
		err != nil {
		if err != nil {
			return "", regionNone, err
		}
	}
	if collectionNewBuiltinV1(e.Name) {
		return checkCollectionNewCallV1(
			e, locals, globals, funcs, types, module, imports, state, effects, analysis,
		)
	}
	resolved := ""
	isBuiltin := false
	preserveDynamicCallName := false
	functionTypedGlobalCallName := ""
	if fieldInfo, ok, err := resolveFunctionFieldCall(e.Name, locals); err != nil {
		return "", regionNone, err
	} else if ok {
		if err := state.checkAwaitInvalidatedPath(e.Name, e.Name, e.At, true); err != nil {
			return "", regionNone, err
		}
		if err := rejectIndirectManagedElementBorrow(e, fieldInfo.FunctionReturnType,
			fieldInfo.FunctionReturnOwnership, fieldInfo.FunctionParamTypes,
			fieldInfo.FunctionParamOwnership, types, state); err != nil {
			return "", regionNone, err
		}
		if analysis != nil && fieldInfo.FunctionTouchesMutableGlobals {
			analysis.touchesMutableGlobals = true
		}
		if len(e.TypeArgs) > 0 {
			return "", regionNone, unsupportedFunctionTypedExplicitTypeArgsError(
				e.At,
				fmt.Sprintf("function-typed struct field call '%s'", e.Name),
			)
		}
		if len(e.Args) != len(fieldInfo.FunctionParamTypes) {
			return "", regionNone, fmt.Errorf(("%s: wrong argument count for function-typed struct field " +
				"call '%s'"), frontend.FormatPos(e.At), e.Name)
		}
		if err := validateFunctionTypedValueCallLabels(
			e,
			"function-typed struct field call",
			e.Name,
		); err != nil {
			return "", regionNone, err
		}
		if fieldInfo.FunctionValue != "" {
			targetSig, ok := funcs[fieldInfo.FunctionValue]
			if !ok {
				return "", regionNone, fmt.Errorf(
					"%s: unknown function symbol '%s'",
					frontend.FormatPos(e.At),
					fieldInfo.FunctionValue,
				)
			}
			markFunctionTargetMutableGlobalUse(targetSig, analysis)
			if targetSig.Generic {
				return "", regionNone, fmt.Errorf(("%s: generic function symbol '%s' is not supported for " +
					"function-typed struct field call in this MVP"), frontend.FormatPos(e.At), e.Name)
			}
			explicitSlots, err := functionParamSlotCount(fieldInfo.FunctionParamTypes, types)
			if err != nil {
				return "", regionNone, err
			}
			hiddenSlots := targetSig.ParamSlots - explicitSlots
			if hiddenSlots < 0 || (hiddenSlots > FnPtrEnvSlotCount && !fieldInfo.FunctionHandleValue) {
				return "", regionNone, unsupportedFunctionFieldCallCaptureError(e.At, e.Name, hiddenSlots)
			}
			if hasCallerSig {
				if err := validateCallAgainstSemanticClauseTarget(
					callerSig,
					targetSig,
					fmt.Sprintf("function-typed struct field call '%s'", e.Name),
					e.At,
				); err != nil {
					return "", regionNone, err
				}
			}
		} else if hasCallerSig {
			if err := validateFunctionTypeCallableEffects(
				callerSig.Effects,
				fieldInfo.FunctionEffects,
				e.At,
				"function-typed struct field call",
				e.Name,
			); err != nil {
				return "", regionNone, err
			}
		}
		consumeArgs := make([]string, len(e.Args))
		consumeArgTypes := make([]string, len(e.Args))
		consumeArgRefs := make([]ownershipArgRef, 0, len(e.Args))
		borrowArgs := make([]ownershipArgRef, 0, len(e.Args))
		inoutArgs := make([]ownershipArgRef, 0, len(e.Args))
		argRegions := make([]int, len(e.Args))
		for i, arg := range e.Args {
			argType, argRegion, err := checkExprWithEffects(
				arg,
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
				return "", regionNone, err
			}
			argRegions[i] = argRegion
			if !typesCompatibleWithNullPtr(fieldInfo.FunctionParamTypes[i], argType, arg) {
				return "", regionNone, fmt.Errorf((("%s: type mismatch for function-typed struct " +
					"field call '%s' ") +
					"arg %d"), frontend.FormatPos(arg.Pos()), e.Name, i+1)
			}
			paramOwnership := ownershipAt(fieldInfo.FunctionParamOwnership, i)
			if err := checkManagedElementLoanArgument(
				arg, paramOwnership, argType, types, state,
			); err != nil {
				return "", regionNone, err
			}
			if paramOwnership == "consume" {
				if err := rejectAggregateCollectionConsumerV1(
					arg, argType, "consume function field argument", types, module, state,
				); err != nil {
					return "", regionNone, err
				}
			}
			if paramOwnership != "consume" {
				if err := rejectUnboundOwnedAllocationSliceRvalue(
					arg,
					funcs,
					module,
					imports,
					state,
				); err != nil {
					return "", regionNone, err
				}
			}
			if paramOwnership == "" {
				if borrowedName, borrowed := state.borrowedParamOwner(argRegion); borrowed {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
						"from '%s' cannot be passed to ") +
						"non-borrow parameter %d of function-typed struct field call " +
						"'%s'"), borrowedName, i+1, e.Name)
				}
				if argType == "ptr" {
					if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
							"from '%s' cannot be passed to ") +
							"non-borrow parameter %d of function-typed struct field call " +
							"'%s'"), borrowedName, i+1, e.Name)
					}
				}
				if argType != "ptr" && (typeMayContainRegion(
					argType,
					types,
				) || typeMayContainPtr(
					argType,
					types,
				)) {
					if err := checkBorrowedEscape(
						arg,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
						func(borrowedName string) error {
							return ownershipDiagnosticf(arg.Pos(), (("borrowed value derived from '%s' cannot " +
								"be passed to ") +
								"non-borrow parameter %d of function-typed struct field call " +
								"'%s'"), borrowedName, i+1, e.Name)
						},
					); err != nil {
						return "", regionNone, err
					}
				}
				if path, ok := canonicalOwnershipAccessPath(arg); ok {
					if err := state.checkNoConsumedDescendants(path, arg.Pos()); err != nil {
						return "", regionNone, err
					}
				}
			}
			if paramOwnership == "consume" {
				if err := rejectFunctionTypedOwnedAllocationSliceConsume(
					arg,
					argType,
				); err != nil {
					return "", regionNone, err
				}
				name, err := consumeLocalArgumentName(arg, e.Name, true)
				if err != nil {
					return "", regionNone, err
				}
				if err := state.checkNoConsumedDescendants(name, arg.Pos()); err != nil {
					return "", regionNone, err
				}
				if borrowedName, borrowed := state.borrowedParamOwner(argRegion); borrowed {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
						"from '%s' cannot be consumed by ") +
						"function-typed struct field call '%s'"), borrowedName, e.Name)
				}
				if argType == "ptr" {
					if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
							"from '%s' cannot be consumed by ") +
							"function-typed struct field call '%s'"), borrowedName, e.Name)
					}
				}
				if argType != "ptr" && (typeMayContainRegion(
					argType,
					types,
				) || typeMayContainPtr(
					argType,
					types,
				)) {
					if err := checkBorrowedEscape(
						arg,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
						func(borrowedName string) error {
							return ownershipDiagnosticf(arg.Pos(), (("borrowed value derived from '%s' cannot " +
								"be consumed by ") +
								"function-typed struct field call '%s'"), borrowedName, e.Name)
						},
					); err != nil {
						return "", regionNone, err
					}
				}
				if err := requireOwnedAllocationSliceConsumeAuthority(
					arg,
					argType,
					fmt.Sprintf("function-typed struct field call '%s'", e.Name),
					funcs,
					module,
					imports,
					state,
				); err != nil {
					return "", regionNone, err
				}
				path := name
				if first, exists := findOwnershipAlias(inoutArgs, path); exists {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("consumed argument '%s' " +
						"aliases inout argument in ") +
						"function-typed struct field call '%s' (inout at %s)"), path, e.Name, frontend.FormatPos(
						first.pos,
					))
				}
				consumeArgs[i] = name
				consumeArgTypes[i] = argType
				consumeArgRefs = append(consumeArgRefs, ownershipArgRef{path: path, pos: arg.Pos()})
			}
			if paramOwnership == "borrow" {
				path, ok := canonicalOwnershipAccessPath(arg)
				if ok {
					if err := state.checkNoConsumedDescendants(path, arg.Pos()); err != nil {
						return "", regionNone, err
					}
					if first, exists := findOwnershipAlias(inoutArgs, path); exists {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed argument '%s' " +
							"aliases inout argument in ") +
							"function-typed struct field call '%s' (inout at %s)"), path, e.Name, frontend.FormatPos(
							first.pos,
						))
					}
					borrowArgs = append(borrowArgs, ownershipArgRef{path: path, pos: arg.Pos()})
				}
			}
			if paramOwnership == "inout" {
				path, ok := canonicalOwnershipAccessPath(arg)
				if !ok {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("inout argument for " +
						"function-typed struct field call '%s' ") +
						"must be a mutable local value"), e.Name)
				}
				if borrowedName, borrowed := state.borrowedParamOwner(argRegion); borrowed {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
						"from '%s' cannot be passed as inout ") +
						"to function-typed struct field call '%s'"), borrowedName, e.Name)
				}
				if argType == "ptr" {
					if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
							"from '%s' cannot be passed as inout ") +
							"to function-typed struct field call '%s'"), borrowedName, e.Name)
					}
				}
				if argType != "ptr" && (typeMayContainRegion(
					argType,
					types,
				) || typeMayContainPtr(
					argType,
					types,
				)) {
					if err := checkBorrowedEscape(
						arg,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
						func(borrowedName string) error {
							return ownershipDiagnosticf(arg.Pos(), (("borrowed value derived from '%s' cannot " +
								"be passed as inout ") +
								"to function-typed struct field call '%s'"), borrowedName, e.Name)
						},
					); err != nil {
						return "", regionNone, err
					}
				}
				if err := state.checkNoConsumedDescendants(path, arg.Pos()); err != nil {
					return "", regionNone, err
				}
				targetInfo, _, err := resolveAssignTarget(arg, locals, globals, types)
				if err != nil || !targetInfo.Mutable || targetInfo.Global {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("inout argument '%s' for " +
						"function-typed struct field call ") +
						"'%s' must be mutable"), path, e.Name)
				}
				if first, exists := findOwnershipAlias(inoutArgs, path); exists {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("inout argument '%s' used " +
						"more than once in function-typed ") +
						"struct field call '%s' (first at %s)"), path, e.Name, frontend.FormatPos(first.pos))
				}
				if first, exists := findOwnershipAlias(borrowArgs, path); exists {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("inout argument '%s' " +
						"aliases borrowed argument in ") +
						"function-typed struct field call '%s' (borrow at %s)"), path, e.Name, frontend.FormatPos(
						first.pos,
					))
				}
				if first, exists := findOwnershipAlias(consumeArgRefs, path); exists {
					return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("inout argument '%s' " +
						"aliases consumed argument in ") +
						"function-typed struct field call '%s' (consume at %s)"), path, e.Name, frontend.FormatPos(
						first.pos,
					))
				}
				inoutArgs = append(inoutArgs, ownershipArgRef{path: path, pos: arg.Pos()})
			}
		}
		for i, name := range consumeArgs {
			if name == "" {
				continue
			}
			for j := 0; j < i; j++ {
				if consumeArgs[j] == name {
					return "", regionNone, ownershipDiagnosticf(e.Args[i].Pos(), (("value '%s' consumed " +
						"more than once in function-typed struct ") +
						"field call '%s'"), name, e.Name)
				}
				if resourceValuesAlias(
					consumeArgs[j],
					consumeArgTypes[j],
					name,
					consumeArgTypes[i],
					types,
					state,
				) {
					return "", regionNone, ownershipDiagnosticf(e.Args[i].Pos(), (("value '%s' consumed " +
						"more than once in function-typed struct ") +
						"field call '%s'"), name, e.Name)
				}
			}
			markConsumedResourceValue(name, consumeArgTypes[i], types, state, e.Args[i].Pos())
		}
		markDependentSlicesConsumedForArgs(
			consumeArgs,
			consumeArgTypes,
			e.Args,
			types,
			state,
		)
		if err := effects.requireAll(e.At, fieldInfo.FunctionEffects); err != nil {
			return "", regionNone, err
		}
		if err := rejectFunctionTypedOwnedAllocationSliceThrow(
			fieldInfo.FunctionThrowsType,
			e.At,
			"function-typed struct field call",
		); err != nil {
			return "", regionNone, err
		}
		if err := validateFunctionTypedThrowCall(fieldInfo.FunctionThrowsType, e, state); err != nil {
			return "", regionNone, err
		}
		if err := rejectFunctionTypedOwnedAllocationSliceReturn(
			fieldInfo.FunctionReturnType,
			fieldInfo.FunctionReturnOwnership,
			e.At,
			"function-typed struct field call",
		); err != nil {
			return "", regionNone, err
		}
		return fieldInfo.FunctionReturnType, functionTypedBorrowReturnRegion(
			fieldInfo.FunctionReturnOwnership,
			fieldInfo.FunctionParamOwnership,
			argRegions,
			state,
		), nil
	} else if local, ok := locals[e.Name]; ok {
		if local.FunctionTypeValue {
			if err := state.checkAwaitInvalidatedPath(e.Name, e.Name, e.At, true); err != nil {
				return "", regionNone, err
			}
		}
		if analysis != nil && local.FunctionTouchesMutableGlobals {
			analysis.touchesMutableGlobals = true
		}
		if local.FunctionEnumPayload && local.FunctionValue != "" && local.FunctionTypeValue {
			targetSig, ok := funcs[local.FunctionValue]
			if !ok {
				return "", regionNone, fmt.Errorf(
					"%s: unknown function symbol '%s'",
					frontend.FormatPos(e.At),
					local.FunctionValue,
				)
			}
			markFunctionTargetMutableGlobalUse(targetSig, analysis)
			explicitSlots, err := functionParamSlotCount(local.FunctionParamTypes, types)
			if err != nil {
				return "", regionNone, err
			}
			hiddenSlots := targetSig.ParamSlots - explicitSlots
			if hiddenSlots < 0 || (hiddenSlots > FnPtrEnvSlotCount && !local.FunctionHandleValue) {
				return "", regionNone, unsupportedEnumPayloadCallCaptureError(e.At, e.Name, hiddenSlots)
			}
		}
		if !directNamedOwnedFunctionValueV12(local, types) &&
			(local.FunctionValue == "" || (local.FunctionTypeValue && len(
				local.FunctionCaptures,
			) == 0 && local.SlotCount == FnPtrSlotCount)) {
			if !local.FunctionTypeValue {
				return "", regionNone, unsupportedFunctionValueCallError(e.At, e.Name)
			}
			if len(local.FunctionCaptures) > 0 {
				return "", regionNone, fmt.Errorf(("%s: function-typed callback '%s' captures local values; " +
					"captured function values cannot be called through function " +
					"type in this MVP"), frontend.FormatPos(e.At), e.Name)
			}
			valueCallKind := "callback"
			valueCallPhrase := fmt.Sprintf("callback '%s'", e.Name)
			if local.FunctionEnumPayload {
				valueCallKind = "function-typed enum payload call"
				valueCallPhrase = fmt.Sprintf("function-typed enum payload call '%s'", e.Name)
			}
			if len(e.TypeArgs) > 0 {
				return "", regionNone, unsupportedFunctionTypedExplicitTypeArgsError(e.At, valueCallPhrase)
			}
			if len(e.Args) != len(local.FunctionParamTypes) {
				return "", regionNone, fmt.Errorf(
					"%s: wrong argument count for %s",
					frontend.FormatPos(e.At),
					valueCallPhrase,
				)
			}
			if err := validateFunctionTypedValueCallLabels(e, valueCallKind, e.Name); err != nil {
				return "", regionNone, err
			}
			if err := rejectIndirectManagedElementBorrow(e, local.FunctionReturnType,
				local.FunctionReturnOwnership, local.FunctionParamTypes,
				local.FunctionParamOwnership, types, state); err != nil {
				return "", regionNone, err
			}
			consumeArgs := make([]string, len(e.Args))
			consumeArgTypes := make([]string, len(e.Args))
			consumeArgRefs := make([]ownershipArgRef, 0, len(e.Args))
			borrowArgs := make([]ownershipArgRef, 0, len(e.Args))
			inoutArgs := make([]ownershipArgRef, 0, len(e.Args))
			argRegions := make([]int, len(e.Args))
			for i, arg := range e.Args {
				argType, argRegion, err := checkExprWithEffects(
					arg,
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
					return "", regionNone, err
				}
				argRegions[i] = argRegion
				if !typesCompatibleWithNullPtr(local.FunctionParamTypes[i], argType, arg) {
					return "", regionNone, fmt.Errorf(
						"%s: type mismatch for %s arg %d",
						frontend.FormatPos(arg.Pos()),
						valueCallPhrase,
						i+1,
					)
				}
				paramOwnership := ownershipAt(local.FunctionParamOwnership, i)
				if err := checkManagedElementLoanArgument(
					arg, paramOwnership, argType, types, state,
				); err != nil {
					return "", regionNone, err
				}
				if paramOwnership == "consume" {
					if err := rejectAggregateCollectionConsumerV1(
						arg, argType, "consume function value argument", types, module, state,
					); err != nil {
						return "", regionNone, err
					}
				}
				if paramOwnership != "consume" {
					if err := rejectUnboundOwnedAllocationSliceRvalue(
						arg,
						funcs,
						module,
						imports,
						state,
					); err != nil {
						return "", regionNone, err
					}
				}
				if paramOwnership == "" {
					if borrowedName, borrowed := state.borrowedParamOwner(argRegion); borrowed {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
							"from '%s' cannot be passed to ") +
							"non-borrow parameter %d of %s"), borrowedName, i+1, valueCallPhrase)
					}
					if argType == "ptr" {
						if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
							return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
								"from '%s' cannot be passed to ") +
								"non-borrow parameter %d of %s"), borrowedName, i+1, valueCallPhrase)
						}
					}
					if argType != "ptr" && (typeMayContainRegion(
						argType,
						types,
					) || typeMayContainPtr(
						argType,
						types,
					)) {
						if err := checkBorrowedEscape(
							arg,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
							func(borrowedName string) error {
								return ownershipDiagnosticf(arg.Pos(), (("borrowed value derived from '%s' cannot " +
									"be passed to ") +
									"non-borrow parameter %d of %s"), borrowedName, i+1, valueCallPhrase)
							},
						); err != nil {
							return "", regionNone, err
						}
					}
					if path, ok := canonicalOwnershipAccessPath(arg); ok {
						if err := state.checkNoConsumedDescendants(path, arg.Pos()); err != nil {
							return "", regionNone, err
						}
					}
				}
				if paramOwnership == "consume" {
					if err := rejectFunctionTypedOwnedAllocationSliceConsume(
						arg,
						argType,
					); err != nil {
						return "", regionNone, err
					}
					name, err := consumeLocalArgumentName(arg, e.Name, true)
					if err != nil {
						return "", regionNone, err
					}
					if err := state.checkNoConsumedDescendants(name, arg.Pos()); err != nil {
						return "", regionNone, err
					}
					if borrowedName, borrowed := state.borrowedParamOwner(argRegion); borrowed {
						return "", regionNone, ownershipDiagnosticf(
							arg.Pos(),
							"borrowed value derived from '%s' cannot be consumed by %s",
							borrowedName,
							valueCallPhrase,
						)
					}
					if argType == "ptr" {
						if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
							return "", regionNone, ownershipDiagnosticf(
								arg.Pos(),
								"borrowed value derived from '%s' cannot be consumed by %s",
								borrowedName,
								valueCallPhrase,
							)
						}
					}
					if argType != "ptr" && (typeMayContainRegion(
						argType,
						types,
					) || typeMayContainPtr(
						argType,
						types,
					)) {
						if err := checkBorrowedEscape(
							arg,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
							func(borrowedName string) error {
								return ownershipDiagnosticf(
									arg.Pos(),
									"borrowed value derived from '%s' cannot be consumed by %s",
									borrowedName,
									valueCallPhrase,
								)
							},
						); err != nil {
							return "", regionNone, err
						}
					}
					if err := requireOwnedAllocationSliceConsumeAuthority(
						arg,
						argType,
						valueCallPhrase,
						funcs,
						module,
						imports,
						state,
					); err != nil {
						return "", regionNone, err
					}
					path := name
					if first, exists := findOwnershipAlias(inoutArgs, path); exists {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("consumed argument '%s' " +
							"aliases inout argument in %s (inout ") +
							"at %s)"), path, valueCallPhrase, frontend.FormatPos(first.pos))
					}
					consumeArgs[i] = name
					consumeArgTypes[i] = argType
					consumeArgRefs = append(consumeArgRefs, ownershipArgRef{path: path, pos: arg.Pos()})
				}
				if paramOwnership == "borrow" {
					path, ok := canonicalOwnershipAccessPath(arg)
					if ok {
						if err := state.checkNoConsumedDescendants(path, arg.Pos()); err != nil {
							return "", regionNone, err
						}
						if first, exists := findOwnershipAlias(inoutArgs, path); exists {
							return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed argument '%s' " +
								"aliases inout argument in %s (inout ") +
								"at %s)"), path, valueCallPhrase, frontend.FormatPos(first.pos))
						}
						borrowArgs = append(borrowArgs, ownershipArgRef{path: path, pos: arg.Pos()})
					}
				}
				if paramOwnership == "inout" {
					path, ok := canonicalOwnershipAccessPath(arg)
					if !ok {
						return "", regionNone, ownershipDiagnosticf(
							arg.Pos(),
							"inout argument for %s must be a mutable local value",
							valueCallPhrase,
						)
					}
					if borrowedName, borrowed := state.borrowedParamOwner(argRegion); borrowed {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
							"from '%s' cannot be passed as inout ") +
							"to %s"), borrowedName, valueCallPhrase)
					}
					if argType == "ptr" {
						if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
							return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("borrowed value derived " +
								"from '%s' cannot be passed as inout ") +
								"to %s"), borrowedName, valueCallPhrase)
						}
					}
					if argType != "ptr" && (typeMayContainRegion(
						argType,
						types,
					) || typeMayContainPtr(
						argType,
						types,
					)) {
						if err := checkBorrowedEscape(
							arg,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
							func(borrowedName string) error {
								return ownershipDiagnosticf(arg.Pos(), (("borrowed value derived from '%s' cannot " +
									"be passed as inout ") +
									"to %s"), borrowedName, valueCallPhrase)
							},
						); err != nil {
							return "", regionNone, err
						}
					}
					if err := state.checkNoConsumedDescendants(path, arg.Pos()); err != nil {
						return "", regionNone, err
					}
					targetInfo, _, err := resolveAssignTarget(arg, locals, globals, types)
					if err != nil || !targetInfo.Mutable || targetInfo.Global {
						return "", regionNone, ownershipDiagnosticf(
							arg.Pos(),
							"inout argument '%s' for %s must be mutable",
							path,
							valueCallPhrase,
						)
					}
					if first, exists := findOwnershipAlias(inoutArgs, path); exists {
						return "", regionNone, ownershipDiagnosticf(
							arg.Pos(),
							"inout argument '%s' used more than once in %s (first at %s)",
							path,
							valueCallPhrase,
							frontend.FormatPos(first.pos),
						)
					}
					if first, exists := findOwnershipAlias(borrowArgs, path); exists {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("inout argument '%s' " +
							"aliases borrowed argument in %s (borrow ") +
							"at %s)"), path, valueCallPhrase, frontend.FormatPos(first.pos))
					}
					if first, exists := findOwnershipAlias(consumeArgRefs, path); exists {
						return "", regionNone, ownershipDiagnosticf(arg.Pos(), (("inout argument '%s' " +
							"aliases consumed argument in %s ") +
							"(consume at %s)"), path, valueCallPhrase, frontend.FormatPos(first.pos))
					}
					inoutArgs = append(inoutArgs, ownershipArgRef{path: path, pos: arg.Pos()})
				}
			}
			for i, name := range consumeArgs {
				if name == "" {
					continue
				}
				for j := 0; j < i; j++ {
					if consumeArgs[j] == name {
						return "", regionNone, ownershipDiagnosticf(
							e.Args[i].Pos(),
							"value '%s' consumed more than once in %s",
							name,
							valueCallPhrase,
						)
					}
					if resourceValuesAlias(
						consumeArgs[j],
						consumeArgTypes[j],
						name,
						consumeArgTypes[i],
						types,
						state,
					) {
						return "", regionNone, ownershipDiagnosticf(
							e.Args[i].Pos(),
							"value '%s' consumed more than once in %s",
							name,
							valueCallPhrase,
						)
					}
				}
				markConsumedResourceValue(name, consumeArgTypes[i], types, state, e.Args[i].Pos())
			}
			markDependentSlicesConsumedForArgs(
				consumeArgs,
				consumeArgTypes,
				e.Args,
				types,
				state,
			)
			if hasCallerSig && hasStrictSemanticCallClauses(callerSig) {
				if local.FunctionValue == "" {
					paramSlots, err := functionParamSlotCount(local.FunctionParamTypes, types)
					if err != nil {
						return "", regionNone, err
					}
					declaredSig, err := buildInterfaceFuncSig(e.Name, funcSigSpec{
						ParamTypes:          append([]string(nil), local.FunctionParamTypes...),
						ParamOwnership:      append([]string(nil), local.FunctionParamOwnership...),
						ParamSlots:          paramSlots,
						ReturnType:          local.FunctionReturnType,
						ReturnRegionParam:   regionNone,
						ReturnResourceParam: regionNone,
						Effects:             append([]string(nil), local.FunctionEffects...),
					}, types)
					if err != nil {
						return "", regionNone, err
					}
					semanticCallPhrase := fmt.Sprintf("call to '%s'", e.Name)
					if local.FunctionEnumPayload {
						semanticCallPhrase = valueCallPhrase
					}
					if err := validateCallAgainstSemanticClauseTarget(
						callerSig,
						declaredSig,
						semanticCallPhrase,
						e.At,
					); err != nil {
						return "", regionNone, err
					}
				} else {
					targetSig, ok := funcs[local.FunctionValue]
					if !ok {
						return "", regionNone, fmt.Errorf(
							"%s: unknown function symbol '%s'",
							frontend.FormatPos(e.At),
							local.FunctionValue,
						)
					}
					semanticCallPhrase := fmt.Sprintf("call to callback '%s'", e.Name)
					if local.FunctionEnumPayload {
						semanticCallPhrase = valueCallPhrase
					}
					if err := validateCallAgainstSemanticClauseTarget(
						callerSig,
						targetSig,
						semanticCallPhrase,
						e.At,
					); err != nil {
						return "", regionNone, err
					}
				}
			}
			if err := effects.requireAll(e.At, local.FunctionEffects); err != nil {
				return "", regionNone, err
			}
			if local.FunctionValue != "" {
				if targetSig, ok := funcs[local.FunctionValue]; ok {
					markFunctionTargetMutableGlobalUse(targetSig, analysis)
				}
			}
			if err := rejectFunctionTypedOwnedAllocationSliceThrow(
				local.FunctionThrowsType,
				e.At,
				valueCallPhrase,
			); err != nil {
				return "", regionNone, err
			}
			if err := validateFunctionTypedThrowCall(local.FunctionThrowsType, e, state); err != nil {
				return "", regionNone, err
			}
			if err := rejectFunctionTypedOwnedAllocationSliceReturn(
				local.FunctionReturnType,
				local.FunctionReturnOwnership,
				e.At,
				valueCallPhrase,
			); err != nil {
				return "", regionNone, err
			}
			return local.FunctionReturnType, functionTypedBorrowReturnRegion(
				local.FunctionReturnOwnership,
				local.FunctionParamOwnership,
				argRegions,
				state,
			), nil
		}
		if local.GenericFunctionValue {
			return "", regionNone, unsupportedGenericClosureDirectCallError(e.At, e.Name)
		}
		if local.FunctionTypeValue && local.FunctionReturnType != "" {
			targetSig, ok := funcs[local.FunctionValue]
			if !ok {
				return "", regionNone, fmt.Errorf(
					"%s: unknown function symbol '%s'",
					frontend.FormatPos(e.At),
					local.FunctionValue,
				)
			}
			markFunctionTargetMutableGlobalUse(targetSig, analysis)
			explicitSlots, err := functionParamSlotCount(local.FunctionParamTypes, types)
			if err != nil {
				return "", regionNone, err
			}
			hiddenSlots := targetSig.ParamSlots - explicitSlots
			if hiddenSlots < 0 || (hiddenSlots > FnPtrEnvSlotCount && !local.FunctionHandleValue) {
				if local.FunctionEnumPayload {
					return "", regionNone, unsupportedEnumPayloadCallCaptureError(e.At, e.Name, hiddenSlots)
				} else {
					return "", regionNone, unsupportedFunctionTypedCallCaptureError(e.At, e.Name, hiddenSlots)
				}
			}
			if hiddenSlots > 0 || local.Mutable {
				valueCallPhrase := fmt.Sprintf("function-typed callback '%s'", e.Name)
				if len(e.TypeArgs) > 0 {
					return "", regionNone, unsupportedFunctionTypedExplicitTypeArgsError(e.At, valueCallPhrase)
				}
				if len(e.Args) != len(local.FunctionParamTypes) {
					return "", regionNone, fmt.Errorf(
						"%s: wrong argument count for %s",
						frontend.FormatPos(e.At),
						valueCallPhrase,
					)
				}
				if err := validateFunctionTypedValueCallLabels(
					e,
					"function-typed callback",
					e.Name,
				); err != nil {
					return "", regionNone, err
				}
				if hasCallerSig {
					if err := validateCallAgainstSemanticClauseTarget(
						callerSig,
						targetSig,
						valueCallPhrase,
						e.At,
					); err != nil {
						return "", regionNone, err
					}
				}
				argRegions, err := checkFunctionTypedCallArguments(
					e,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					local.FunctionParamTypes,
					local.FunctionParamOwnership,
					valueCallPhrase,
				)
				if err != nil {
					return "", regionNone, err
				}
				if err := effects.requireAll(e.At, local.FunctionEffects); err != nil {
					return "", regionNone, err
				}
				if err := rejectFunctionTypedOwnedAllocationSliceThrow(
					local.FunctionThrowsType,
					e.At,
					valueCallPhrase,
				); err != nil {
					return "", regionNone, err
				}
				if err := validateFunctionTypedThrowCall(local.FunctionThrowsType, e, state); err != nil {
					return "", regionNone, err
				}
				if err := rejectFunctionTypedOwnedAllocationSliceReturn(
					local.FunctionReturnType,
					local.FunctionReturnOwnership,
					e.At,
					valueCallPhrase,
				); err != nil {
					return "", regionNone, err
				}
				return local.FunctionReturnType, functionTypedBorrowReturnRegion(
					local.FunctionReturnOwnership,
					local.FunctionParamOwnership,
					argRegions,
					state,
				), nil
			}
		}
		if err := appendClosureCaptureArgs(e, local); err != nil {
			return "", regionNone, err
		}
		resolved = local.FunctionValue
		e.Name = resolved
	} else if global, ok := globals[e.Name]; ok && global.FunctionTypeValue {
		if analysis != nil && global.Mutable {
			analysis.touchesMutableGlobals = true
		}
		if global.FunctionValue == "" {
			if global.Mutable {
				return "", regionNone, unsupportedImportedMutableFunctionTypedGlobalCallError(e.At, e.Name)
			}
			return "", regionNone, unsupportedFunctionTypedGlobalTargetError(e.At, e.Name)
		}
		targetSig, ok := funcs[global.FunctionValue]
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: unknown function symbol '%s'",
				frontend.FormatPos(e.At),
				global.FunctionValue,
			)
		}
		targetInfo := LocalInfo{
			TypeName:               global.TypeName,
			FunctionValue:          global.FunctionValue,
			FunctionTypeValue:      true,
			FunctionParamTypes:     append([]string(nil), global.FunctionParamTypes...),
			FunctionParamOwnership: append([]string(nil), global.FunctionParamOwnership...),
			FunctionReturnType:     global.FunctionReturnType,
			FunctionThrowsType:     global.FunctionThrowsType,
			FunctionEffects:        append([]string(nil), global.FunctionEffects...),
		}
		if err := validateFunctionInfoAssignable(e.Name, targetInfo, targetSig, e.At); err != nil {
			return "", regionNone, err
		}
		functionTypedGlobalCallName = e.Name
		resolved = global.FunctionValue
		if !global.Mutable {
			e.Name = resolved
		} else {
			preserveDynamicCallName = true
		}
	} else if builtin, ok := ResolveBuiltinAlias(e.Name); ok {
		resolved = builtin
		isBuiltin = true
	} else if _, ok := funcs[e.Name]; ok {
		resolved = e.Name
	} else {
		var err error
		resolved, err = resolveKnownCallName(e.Name, funcs, module, imports, e.At)
		if err != nil {
			if diagnostic, ok := atomicBuiltinDiagnostic(e.Name); ok {
				return "", regionNone, fmt.Errorf("%s: %s", frontend.FormatPos(e.At), diagnostic)
			}
			return "", regionNone, err
		}
	}
	if resolved == "core.surface_host_v2_frame_mapping" &&
		module != "lib.core.surface_presenter_v2" && module != "lib.core.surface_presenter_vulkan_v2" {
		return "", regionNone, fmt.Errorf(
			"%s: core.surface_host_v2_frame_mapping is restricted to the "+
				"compiler-owned scoped Surface presenter",
			frontend.FormatPos(e.At),
		)
	}
	if resolved == "core.send_typed" || resolved == "core.recv_typed" {
		return checkTypedActorBuiltin(
			e,
			resolved,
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
	}
	if resolved == "core.task_spawn_i32_typed" || resolved == "core.task_spawn_group_i32_typed" ||
		resolved == "core.task_join_i32_typed" ||
		resolved == "core.task_join_group_i32_typed" {
		return checkTypedTaskBuiltin(
			e,
			resolved,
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
	}
	sig, ok := funcs[resolved]
	if !ok {
		if ctorType, ctorRegion, handled, err := checkStructConstructorCallWithEffects(
			e,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		); handled {
			return ctorType, ctorRegion, err
		}
		if diagnostic, ok := atomicBuiltinDiagnostic(resolved); ok {
			return "", regionNone, fmt.Errorf(
				"%s: %s",
				frontend.FormatPos(e.At),
				diagnostic,
			)
		}
		return "", regionNone, fmt.Errorf(
			"%s: unknown function '%s'",
			frontend.FormatPos(e.At),
			resolved,
		)
	}
	switch resolved {
	case collectionSwapBuiltin, collectionTransferBuiltin,
		collectionDropPrefixBuiltin, collectionDropSpanBuiltin,
		collectionRelocateBuiltin, collectionSlotLiveBuiltin:
		if len(e.Args) == len(sig.ParamTypes) {
			var err error
			sig, err = collectionMoveSignature(
				e, resolved, sig, locals, globals, funcs, types, module, imports, state,
			)
			if err != nil {
				return "", regionNone, err
			}
		}
	}
	if resolved == managedSlicePrefixBuiltin {
		var err error
		sig, err = managedSlicePrefixSignature(e, sig, types, module, imports, state)
		if err != nil {
			return "", regionNone, err
		}
	}
	if err := ensureFuncVisible(resolved, sig, module, e.At); err != nil {
		return "", regionNone, err
	}
	if preserveDynamicCallName || !sig.ReleaseContractLocal {
		if err := rejectIndirectManagedElementBorrow(e, sig.ReturnType, sig.ReturnOwnership,
			sig.ParamTypes, sig.ParamOwnership, types, state); err != nil {
			return "", regionNone, err
		}
	}
	if state != nil && state.explicitMemoryRuntimeV2 && sig.ReturnOwnership != "borrow" {
		if len(ManagedBackingFields(sig.ReturnType, types)) != 0 {
			if len(ManagedBackingConstructorFields(sig, types)) == 0 ||
				state.managedBackingResultCall != e {
				return "", regionNone, ownershipDiagnosticf(e.At,
					"owned backing result requires a checked constructor that initializes a local")
			}
		}
	}
	return checkResolvedCall(
		analysis,
		callerSig,
		e,
		effects,
		funcs,
		functionTypedGlobalCallName,
		globals,
		hasCallerSig,
		imports,
		isBuiltin,
		locals,
		module,
		preserveDynamicCallName,
		resolved,
		scalarCheck,
		sig,
		state,
		types,
	)
}
