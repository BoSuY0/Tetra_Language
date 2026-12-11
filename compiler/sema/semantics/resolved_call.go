package semantics

import (
	"fmt"
	"strings"
	frontend "tetra_language/compiler/frontend/syntax"
)

func checkResolvedCall(
	analysis *functionAnalysisState,
	callerSig FuncSig,
	e *frontend.CallExpr,
	effects *effectContext,
	funcs map[string]FuncSig,
	functionTypedGlobalCallName string,
	globals map[string]GlobalInfo,
	hasCallerSig bool,
	imports map[string]string,
	isBuiltin bool,
	locals map[string]LocalInfo,
	module string,
	preserveDynamicCallName bool,
	resolved string,
	scalarCheck func(arg frontend.Expr) (string, error),
	sig FuncSig,
	state *regionState,
	types map[string]*TypeInfo,
) (string, int, error) {
	if sig.Extern != "" {
		if err := effects.requireForeign(e.At, "foreign call"); err != nil {
			return "", regionNone, err
		}
		if err := validateCForeignCallContext(e.At, effects, funcs); err != nil {
			return "", regionNone, err
		}
		call := COperation{Symbol: sig.Extern, Result: sig.ReturnType, Variadic: sig.Variadic}
		return checkCCall(e, call, sig.ParamTypes, sig.Effects, types, state, effects,
			analysis, scalarCheck)
	}
	if preserveDynamicCallName {
		if err := rejectFunctionTypedOwnedAllocationSliceThrow(
			sig.ThrowsType,
			e.At,
			"function-typed global call",
		); err != nil {
			return "", regionNone, err
		}
		if err := rejectFunctionTypedOwnedAllocationSliceReturn(
			sig.ReturnType,
			sig.ReturnOwnership,
			e.At,
			"function-typed global call",
		); err != nil {
			return "", regionNone, err
		}
	}
	if sig.Generic {
		return "", regionNone, fmt.Errorf(
			"%s: generic function '%s' could not be monomorphized; use inferable value arguments",
			frontend.FormatPos(e.At),
			e.Name,
		)
	}
	if len(e.TypeArgs) > 0 && resolved != managedSlicePrefixBuiltin {
		if functionTypedGlobalCallName != "" {
			return "", regionNone, unsupportedFunctionTypedExplicitTypeArgsError(
				e.At,
				fmt.Sprintf(
					"function-typed global call '%s'",
					functionTypedGlobalCallName,
				),
			)
		}
		return "", regionNone, fmt.Errorf(
			"%s: explicit type arguments are only supported for recv_typed",
			frontend.FormatPos(e.At),
		)
	}
	if hasCallerSig {
		semanticCallPhrase := fmt.Sprintf("call to '%s'", resolved)
		if functionTypedGlobalCallName != "" {
			semanticCallPhrase = fmt.Sprintf(
				"function-typed global call '%s'",
				functionTypedGlobalCallName,
			)
		}
		if err := validateCallAgainstSemanticClauseTarget(
			callerSig,
			sig,
			semanticCallPhrase,
			e.At,
		); err != nil {
			return "", regionNone, err
		}
	}
	if analysis != nil && !isBuiltin && sig.TouchesMutableGlobals {
		analysis.touchesMutableGlobals = true
	}
	if analysis != nil && !isBuiltin &&
		sig.ReleaseLifecycleUnsupported != "" &&
		!scopedIslandCallBoundary(sig, e) {
		mergeReleaseLifecycleUnsupported(
			analysis,
			sig.ReleaseLifecycleUnsupported,
		)
	}
	isTryCall := state != nil && state.allowThrowDepth > 0 && state.allowThrowCall == e
	isCatchCall := state != nil && state.allowCatchDepth > 0 &&
		state.allowCatchCall == e
	if sig.ThrowsType != "" {
		if !isTryCall && !isCatchCall {
			return "", regionNone, fmt.Errorf(
				"%s: call to throwing function '%s' requires try",
				frontend.FormatPos(e.At),
				resolved,
			)
		}
		if isTryCall && state.throwType == "" {
			return "", regionNone, fmt.Errorf(
				"%s: try is only allowed in throwing functions",
				frontend.FormatPos(e.At),
			)
		}
		if isTryCall &&
			!typesCompatibleWithNullPtr(state.throwType, sig.ThrowsType, e) {
			return "", regionNone, fmt.Errorf(
				"%s: thrown error type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(e.At),
				state.throwType,
				sig.ThrowsType,
			)
		}
	} else if isTryCall {
		return "", regionNone, fmt.Errorf(
			"%s: try expects a throwing function call",
			frontend.FormatPos(e.At),
		)
	} else if isCatchCall {
		return "", regionNone, fmt.Errorf(
			"%s: catch expects a throwing function call",
			frontend.FormatPos(e.At),
		)
	}
	isAwaitCall := state != nil && state.allowAwaitDepth > 0 &&
		state.allowAwaitCall == e
	isFutureStart := state != nil && state.allowFutureStartCall == e
	if sig.Async {
		if !isAwaitCall && !isFutureStart {
			return "", regionNone, fmt.Errorf(
				"%s: call to async function '%s' requires await",
				frontend.FormatPos(e.At),
				resolved,
			)
		}
		if isAwaitCall && !state.async {
			return "", regionNone, fmt.Errorf(
				"%s: await is only allowed in async functions",
				frontend.FormatPos(e.At),
			)
		}
	} else if isFutureStart || isAwaitCall && (isTryCall || FutureResultName(sig.ReturnType) == "") {
		return "", regionNone, fmt.Errorf(
			"%s: await expects an async function call",
			frontend.FormatPos(e.At),
		)
	}
	if (resolved == "core.actor_dispatch" || resolved == "core.actor_main_entry_id") &&
		!strings.HasPrefix(module, "__") {
		return "", regionNone, fmt.Errorf(
			"%s: '%s' is reserved for internal runtime modules",
			frontend.FormatPos(e.At),
			resolved,
		)
	}
	callTargetPhrase := fmt.Sprintf("'%s'", resolved)
	callActionPhrase := fmt.Sprintf("call to '%s'", resolved)
	if functionTypedGlobalCallName != "" {
		callTargetPhrase = fmt.Sprintf(
			"function-typed global call '%s'",
			functionTypedGlobalCallName,
		)
		callActionPhrase = callTargetPhrase
	}
	if len(e.Args) != len(sig.ParamTypes) {
		return "", regionNone, fmt.Errorf(
			"%s: wrong argument count for %s",
			frontend.FormatPos(e.At),
			callTargetPhrase,
		)
	}
	if len(e.ArgLabels) > 0 && functionTypedGlobalCallName != "" {
		if err := validateFunctionTypedValueCallLabels(
			e,
			"function-typed global call",
			functionTypedGlobalCallName,
		); err != nil {
			return "", regionNone, err
		}
	} else if len(e.ArgLabels) > 0 {
		if len(e.ArgLabels) != len(e.Args) {
			return "", regionNone, fmt.Errorf(
				"%s: internal error: call argument labels are inconsistent",
				frontend.FormatPos(e.At),
			)
		}
		if len(sig.ParamNames) != len(e.Args) {
			return "", regionNone, fmt.Errorf(
				"%s: argument labels are not supported for '%s'",
				frontend.FormatPos(e.At),
				resolved,
			)
		}
		seenLabel := false
		for i, label := range e.ArgLabels {
			if label == "" {
				if seenLabel {
					return "", regionNone, fmt.Errorf(
						"%s: positional argument cannot follow a named argument in call to '%s'",
						frontend.FormatPos(e.Args[i].Pos()), resolved,
					)
				}
				continue
			}
			seenLabel = true
			if sig.ParamNames[i] == "" || label != sig.ParamNames[i] {
				return "", regionNone, fmt.Errorf(("%s: argument label mismatch for '%s': expected '%s', got " +
					"'%s'"), frontend.FormatPos(e.Args[i].Pos()), resolved, sig.ParamNames[i], label)
			}
		}
	}
	ownershipTargetPhrase := callTargetPhrase
	ownershipCallPhrase := callActionPhrase
	consumeTargetPhrase := ""
	if functionTypedGlobalCallName != "" {
		consumeTargetPhrase = ownershipTargetPhrase
	}
	argRegions := make([]int, len(e.Args))
	consumeArgs := make([]string, len(e.Args))
	consumeArgTypes := make([]string, len(e.Args))
	consumeArgRefs := make([]ownershipArgRef, 0, len(e.Args))
	borrowArgs := make([]ownershipArgRef, 0, len(e.Args))
	inoutArgs := make([]ownershipArgRef, 0, len(e.Args))
	for i, arg := range e.Args {
		argType := ""
		argRegion := regionNone
		callbackParam := i < len(sig.ParamFunctionTypes) && sig.ParamFunctionTypes[i]
		localCallbackArg := false
		globalCallbackArg := false
		fieldCallbackArg := false
		if callbackParam {
			if id, ok := arg.(*frontend.IdentExpr); ok {
				if _, exists := locals[id.Name]; exists {
					localCallbackArg = true
				}
				if global, exists := globals[id.Name]; exists &&
					global.FunctionTypeValue {
					globalCallbackArg = true
				}
			} else if _, ok, err := resolveFunctionFieldArgument(arg, locals); err != nil {
				return "", regionNone, err
			} else if ok {
				fieldCallbackArg = true
			} else if fieldAccess, ok := arg.(*frontend.FieldAccessExpr); ok {
				if _, _, globalOK, err := resolveFunctionTypedGlobalFieldAccess(
					fieldAccess,
					globals,
					funcs,
				); err != nil {
					return "", regionNone, err
				} else if globalOK {
					globalCallbackArg = true
				}
			}
			callbackType, callbackSymbol, err := resolveCallbackArgumentType(
				arg,
				resolved,
				sig,
				i,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
				hasCallerSig && hasStrictSemanticCallClauses(callerSig),
			)
			if err != nil {
				return "", regionNone, err
			}
			if hasCallerSig {
				if callbackSymbol == "" {
					if hasStrictSemanticCallClauses(callerSig) {
						return "", regionNone, unsupportedCallbackUnknownSemanticTargetError(
							arg.Pos(),
							resolved,
							firstStrictSemanticCallClause(callerSig),
						)
					}
				} else if callbackSig, ok := funcs[callbackSymbol]; ok {
					callbackPhrase := fmt.Sprintf("call to '%s'", callbackSymbol)
					if localCallbackArg || globalCallbackArg || fieldCallbackArg {
						if name := callbackArgumentName(arg); name != "" {
							callbackPhrase = fmt.Sprintf("callback argument '%s'", name)
						}
					}
					if err := validateCallAgainstSemanticClauseTarget(
						callerSig,
						callbackSig,
						callbackPhrase,
						arg.Pos(),
					); err != nil {
						return "", regionNone, err
					}
				}
			}
			if callbackSymbol != "" {
				if callbackSig, ok := funcs[callbackSymbol]; ok {
					markFunctionTargetMutableGlobalUse(callbackSig, analysis)
					if err := effects.requireAll(arg.Pos(), callbackSig.Effects); err != nil {
						return "", regionNone, err
					}
				}
				if id, ok := arg.(*frontend.IdentExpr); ok && !localCallbackArg &&
					!globalCallbackArg &&
					!fieldCallbackArg {
					// Keep lowered target collection deterministic across
					// modules/import aliases.
					id.Name = callbackSymbol
				}
			}
			argType = callbackType
		} else {
			applyCallTypeExpectation(arg, resolved, i, sig.ParamTypes[i])
			var err error
			argType, argRegion, err = checkExprWithEffects(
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
		}
		offset := resolved == "core.ptr_add" && i == 1 &&
			(pointerOffsetType(argType) || isInt32Like(argType))
		if !offset &&
			!typesCompatibleWithNullPtr(sig.ParamTypes[i], argType, arg) {
			if reason := scalarTypeMismatchReasonV1(sig.ParamTypes[i], argType); reason != "" {
				return "", regionNone, fmt.Errorf(
					"%s: %s",
					frontend.FormatPos(arg.Pos()),
					reason,
				)
			}
			return "", regionNone, fmt.Errorf(
				"%s: type mismatch for %s arg %d",
				frontend.FormatPos(arg.Pos()),
				callTargetPhrase,
				i+1,
			)
		}
		if i < len(sig.ParamWhere) && len(sig.ParamWhere[i]) != 0 {
			err := ProveWhere(arg, sig.ParamNames[i], sig.ParamTypes[i], sig.ParamWhere[i],
				locals, funcs, types)
			if err != nil {
				return "", regionNone, err
			}
		}
		markOwnedAllocationAggregateCoercion(
			sig.ParamTypes[i],
			argType,
			arg,
			argRegion,
			funcs,
			types,
			module,
			imports,
			state,
			analysis,
		)
		if err := checkResourceCallArg(
			resolved,
			sig.ParamTypes[i],
			arg,
			funcs,
			module,
			imports,
			state,
		); err != nil {
			return "", regionNone, err
		}
		paramOwnership := ""
		if i < len(sig.ParamOwnership) {
			paramOwnership = sig.ParamOwnership[i]
		}
		if paramOwnership == "" &&
			islandMakeBorrowOperandV2(resolved, i, argType, argRegion, locals, state) {
			paramOwnership = "borrow"
		}
		if region, proved := islandMakeAggregateBorrowRegionV10(resolved, i, arg, argType,
			argRegion, locals, types, state); paramOwnership == "" && proved {
			argRegion, paramOwnership = region, "borrow"
		}
		if err := recordBorrowArgTemporaryV2(e, i, arg, argType, paramOwnership,
			sig, funcs, types, module, imports, state); err != nil {
			return "", regionNone, err
		}
		if err := checkProcessRootInoutArgumentV10(arg, i, sig,
			locals, funcs, types, module, imports, state); err != nil {
			return "", regionNone, err
		}
		if err := checkManagedElementLoanArgument(
			arg, paramOwnership, argType, types, state,
		); err != nil {
			return "", regionNone, err
		}
		if paramOwnership == "consume" {
			if err := rejectAggregateCollectionConsumerV1(
				arg, argType, "consume call argument", types, module, state,
			); err != nil {
				return "", regionNone, err
			}
		}
		if resolved != "core.free_raw" && paramOwnership != "borrow" {
			if err := rejectMemoryRawRejectedOwnerTransferV1(arg, locals, state); err != nil {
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
				if !memoryRawBorrowedPointerOperandAllowedV1(
					resolved,
					i,
					borrowedName,
					locals,
				) && !memoryRawBorrowedViewOperandAllowedV1(
					resolved,
					i,
					borrowedName,
					locals,
					state,
				) {
					return "", regionNone, ownershipDiagnosticf(
						arg.Pos(),
						"borrowed value derived from '%s' cannot be passed to non-borrow parameter %d of %s",
						borrowedName,
						i+1,
						ownershipTargetPhrase,
					)
				}
			}
			if argType == "ptr" {
				if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
					regionOwner, regionBorrowed := state.borrowedParamOwner(argRegion)
					if !memoryRawBorrowedPointerOperandAllowedV1(
						resolved,
						i,
						borrowedName,
						locals,
					) && (!regionBorrowed || regionOwner != borrowedName ||
						!memoryRawBorrowedViewOperandAllowedV1(
							resolved,
							i,
							borrowedName,
							locals,
							state,
						)) {
						return "", regionNone, ownershipDiagnosticf(
							arg.Pos(),
							"borrowed value derived from '%s' cannot be passed to non-borrow parameter %d of %s",
							borrowedName,
							i+1,
							ownershipTargetPhrase,
						)
					}
				}
			}
			if argType != "ptr" &&
				(typeMayContainRegion(argType, types) || typeMayContainPtr(argType, types)) {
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
						return ownershipDiagnosticf(arg.Pos(), (("borrowed value derived from '%s' cannot be " +
							"passed to ") +
							"non-borrow parameter %d of %s"), borrowedName, i+1, ownershipTargetPhrase)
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
			if preserveDynamicCallName {
				if err := rejectFunctionTypedOwnedAllocationSliceConsume(
					arg,
					argType,
				); err != nil {
					return "", regionNone, err
				}
			}
			name, err := consumeArgumentNameV2(
				arg,
				argType,
				resolved,
				consumeTargetPhrase,
				preserveDynamicCallName,
				funcs, types, module, imports, state, e, i,
			)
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
					ownershipTargetPhrase,
				)
			}
			if argType == "ptr" {
				if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
					return "", regionNone, ownershipDiagnosticf(
						arg.Pos(),
						"borrowed value derived from '%s' cannot be consumed by %s",
						borrowedName,
						ownershipTargetPhrase,
					)
				}
			}
			if argType != "ptr" &&
				(typeMayContainRegion(argType, types) || typeMayContainPtr(argType, types)) {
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
							ownershipTargetPhrase,
						)
					},
				); err != nil {
					return "", regionNone, err
				}
			}
			if err := requireOwnedAllocationSliceConsumeAuthority(
				arg,
				argType,
				ownershipTargetPhrase,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return "", regionNone, err
			}
			path := name
			if first, exists := findOwnershipAlias(inoutArgs, path); exists {
				return "", regionNone, ownershipDiagnosticf(
					arg.Pos(),
					"consumed argument '%s' aliases inout argument in %s (inout at %s)",
					path,
					ownershipCallPhrase,
					frontend.FormatPos(first.pos),
				)
			}
			consumeArgs[i] = name
			consumeArgTypes[i] = argType
			consumeArgRefs = append(
				consumeArgRefs,
				ownershipArgRef{path: path, pos: arg.Pos()},
			)
		}
		if paramOwnership == "borrow" {
			path, ok := canonicalOwnershipAccessPath(arg)
			if ok {
				if err := state.checkNoConsumedDescendants(path, arg.Pos()); err != nil {
					return "", regionNone, err
				}
				if first, exists := findOwnershipAlias(inoutArgs, path); exists {
					return "", regionNone, ownershipDiagnosticf(
						arg.Pos(),
						"borrowed argument '%s' aliases inout argument in %s (inout at %s)",
						path,
						ownershipCallPhrase,
						frontend.FormatPos(first.pos),
					)
				}
				borrowArgs = append(
					borrowArgs,
					ownershipArgRef{path: path, pos: arg.Pos()},
				)
			}
		}
		if paramOwnership == "inout" {
			path, ok := canonicalOwnershipAccessPath(arg)
			if !ok {
				return "", regionNone, ownershipDiagnosticf(
					arg.Pos(),
					"inout argument for %s must be a mutable local value",
					ownershipTargetPhrase,
				)
			}
			if borrowedName, borrowed := state.borrowedParamOwner(argRegion); borrowed {
				return "", regionNone, ownershipDiagnosticf(
					arg.Pos(),
					"borrowed value derived from '%s' cannot be passed as inout to %s",
					borrowedName,
					ownershipTargetPhrase,
				)
			}
			if argType == "ptr" {
				if borrowedName, borrowed := borrowedPtrOwnerFromExpr(arg, state, nil); borrowed {
					return "", regionNone, ownershipDiagnosticf(
						arg.Pos(),
						"borrowed value derived from '%s' cannot be passed as inout to %s",
						borrowedName,
						ownershipTargetPhrase,
					)
				}
			}
			if argType != "ptr" &&
				(typeMayContainRegion(argType, types) || typeMayContainPtr(argType, types)) {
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
						return ownershipDiagnosticf(arg.Pos(), (("borrowed value derived from '%s' cannot be " +
							"passed as inout ") +
							"to %s"), borrowedName, ownershipTargetPhrase)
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
					ownershipTargetPhrase,
				)
			}
			if first, exists := findOwnershipAlias(inoutArgs, path); exists {
				return "", regionNone, ownershipDiagnosticf(
					arg.Pos(),
					"inout argument '%s' used more than once in %s (first at %s)",
					path,
					ownershipCallPhrase,
					frontend.FormatPos(first.pos),
				)
			}
			if first, exists := findOwnershipAlias(borrowArgs, path); exists {
				return "", regionNone, ownershipDiagnosticf(
					arg.Pos(),
					"inout argument '%s' aliases borrowed argument in %s (borrow at %s)",
					path,
					ownershipCallPhrase,
					frontend.FormatPos(first.pos),
				)
			}
			if first, exists := findOwnershipAlias(consumeArgRefs, path); exists {
				return "", regionNone, ownershipDiagnosticf(
					arg.Pos(),
					"inout argument '%s' aliases consumed argument in %s (consume at %s)",
					path,
					ownershipCallPhrase,
					frontend.FormatPos(first.pos),
				)
			}
			inoutArgs = append(inoutArgs, ownershipArgRef{path: path, pos: arg.Pos()})
		}
		argRegions[i] = argRegion
		if paramOwnership == "" {
			if err := consumeScopeDropLocal(arg, locals, types, state); err != nil {
				return "", regionNone, err
			}
		}
	}
	if resolved == "core.allocate_raw" && len(e.Args) == 3 {
		if err := validateRawLayoutArgumentV1(e.Args[0]); err != nil {
			return "", regionNone, err
		}
	}
	if err := validateConsumeArgTemporaryOwnersV2(e,
		consumeArgs, consumeArgTypes, types, state); err != nil {
		return "", regionNone, err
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
					ownershipCallPhrase,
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
					ownershipCallPhrase,
				)
			}
		}
		if resolved == "core.island_reset" {
			if slicePath, live := state.liveOwnedRegionSliceForOwner(name); live {
				return "", regionNone, ownershipDiagnosticf(
					e.Args[i].Pos(),
					"cannot reset island '%s' while borrowed slice '%s' is alive",
					name,
					slicePath,
				)
			}
		}
		markConsumedResourceValue(
			name,
			consumeArgTypes[i],
			types,
			state,
			e.Args[i].Pos(),
		)
		if resolved == "core.island_reset" {
			state.markOwnedRegionSlicesConsumedByOwner(name, e.Args[i].Pos())
		}
	}
	markDependentSlicesConsumedForArgs(consumeArgs, consumeArgTypes, e.Args, types, state)
	if err := applyInoutSliceOwnerSummary(
		e,
		sig,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
	); err != nil {
		return "", regionNone, err
	}
	if handleArg, ok := surfaceHostABIHandleArgIndex(resolved); ok &&
		handleArg < len(e.Args) {
		if owner, ok := surfaceHandleOwnerPathExprWithAnalysis(
			e.Args[handleArg],
			locals,
			globals,
			types,
			analysis,
		); ok {
			if err := state.checkNotConsumed(owner, e.Args[handleArg].Pos()); err != nil {
				return "", regionNone, err
			}
		}
	}
	if resolved == "core.surface_close" && len(e.Args) > 0 {
		if owner, ok := surfaceHandleOwnerPathExprWithAnalysis(
			e.Args[0],
			locals,
			globals,
			types,
			analysis,
		); ok {
			markConsumedResourceValue(
				owner,
				surfaceSurfaceTypeName,
				types,
				state,
				e.Args[0].Pos(),
			)
		}
	}
	if resolved == "core.surface_present_rgba" && len(e.Args) > 1 {
		if frameName, ok := surfaceFramePixelsSourceExpr(
			e.Args[1],
			locals,
			globals,
			types,
			analysis,
		); ok &&
			frameName != "" {
			if err := checkSurfacePresentFrameOwnerPath(
				frameName,
				analysis,
				state,
				e.Args[1].Pos(),
			); err != nil {
				return "", regionNone, err
			}
			analysis.markSurfaceFramePresented(frameName, e.Args[1].Pos())
			markConsumedResourceValue(
				frameName,
				surfaceFrameTypeName,
				types,
				state,
				e.Args[1].Pos(),
			)
		}
	}
	if isSurfacePresentCallName(resolved) && len(e.Args) > 0 {
		if err := checkSurfacePresentFrameOwner(e.Args[0], analysis, state, e.Args[0].Pos()); err != nil {
			return "", regionNone, err
		}
		if frameName, ok := surfacePresentedFrameArg(e.Args[0]); ok {
			analysis.markSurfaceFramePresented(frameName, e.Args[0].Pos())
		}
	}
	markCallFinalizedResources(resolved, e, funcs, module, imports, state)
	if isTryCall {
		if err := recordTryCallThrowResourceSummary(
			e,
			sig,
			funcs,
			types,
			module,
			imports,
			state,
		); err != nil {
			return "", regionNone, err
		}
	}
	if resolved == "core.spawn" || resolved == "core.actor_export" {
		if len(e.Args) != 1 {
			return "", regionNone, fmt.Errorf(
				"%s: spawn expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[0].(*frontend.StringLitExpr)
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: spawn expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		raw := string(lit.Value)
		if raw == "" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		target, err := resolveKnownCallName(raw, funcs, module, imports, e.At)
		if err != nil {
			return "", regionNone, err
		}
		if strings.HasPrefix(target, "core.") {
			return "", regionNone, fmt.Errorf(
				"%s: spawn target must be a user function, got '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		targetSig, ok := funcs[target]
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: unknown function '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if len(targetSig.ParamTypes) != 0 || targetSig.ReturnType != "i32" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn target must have shape fun %s(): i32",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if targetSig.Async {
			return "", regionNone, fmt.Errorf(
				"%s: spawn target must be synchronous",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.ThrowsType != "" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn target must not throw",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.TouchesMutableGlobals {
			return "", regionNone, fmt.Errorf(
				"%s: spawn target '%s' touches mutable global state and cannot cross actor boundary",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if blocked := actorTaskWorkerBoundaryEffect(targetSig); blocked != "" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn target '%s' uses effect '%s' and cannot cross actor boundary",
				frontend.FormatPos(e.At),
				target,
				blocked,
			)
		}
		if !funcSigActorTaskTransferSafe(targetSig, types) {
			return "", regionNone, fmt.Errorf(
				"%s: spawn target '%s' is not sendable across actor boundary",
				frontend.FormatPos(e.At),
				target,
			)
		}
		lit.Value = []byte(target)
	}
	if resolved == "core.spawn_remote" {
		if len(e.Args) != 2 {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[1].(*frontend.StringLitExpr)
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		raw := string(lit.Value)
		if raw == "" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		target, err := resolveKnownCallName(raw, funcs, module, imports, e.At)
		if err != nil {
			return "", regionNone, err
		}
		if strings.HasPrefix(target, "core.") {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote target must be a user function, got '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		targetSig, ok := funcs[target]
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: unknown function '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if len(targetSig.ParamTypes) != 0 || targetSig.ReturnType != "i32" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote target must have shape fun %s(): i32",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if targetSig.Async {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote target must be synchronous",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.ThrowsType != "" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote target must not throw",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.TouchesMutableGlobals {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote target '%s' touches mutable global state and cannot cross actor boundary",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if blocked := actorTaskWorkerBoundaryEffect(targetSig); blocked != "" {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote target '%s' uses effect '%s' and cannot cross actor boundary",
				frontend.FormatPos(e.At),
				target,
				blocked,
			)
		}
		if !funcSigActorTaskTransferSafe(targetSig, types) {
			return "", regionNone, fmt.Errorf(
				"%s: spawn_remote target '%s' is not sendable across actor boundary",
				frontend.FormatPos(e.At),
				target,
			)
		}
		lit.Value = []byte(target)
	}
	if resolved == "core.task_spawn_i32" {
		if len(e.Args) != 1 {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[0].(*frontend.StringLitExpr)
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		raw := string(lit.Value)
		if raw == "" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		target, err := resolveKnownCallName(raw, funcs, module, imports, e.At)
		if err != nil {
			return "", regionNone, err
		}
		if strings.HasPrefix(target, "core.") {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 target must be a user function, got '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		targetSig, ok := funcs[target]
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: unknown function '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if len(targetSig.ParamTypes) != 0 || targetSig.ReturnType != "i32" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 target must have shape func %s() -> i32",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if targetSig.Async {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 target must be synchronous",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.ThrowsType != "" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 target must not throw",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.TouchesMutableGlobals {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 target '%s' touches mutable global state and cannot cross task boundary",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if blocked := actorTaskWorkerBoundaryEffect(targetSig); blocked != "" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 target '%s' uses effect '%s' and cannot cross task boundary",
				frontend.FormatPos(e.At),
				target,
				blocked,
			)
		}
		if !funcSigActorTaskTransferSafe(targetSig, types) {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32 target '%s' is not sendable across task boundary",
				frontend.FormatPos(e.At),
				target,
			)
		}
		lit.Value = []byte(target)
	}
	if resolved == "core.task_spawn_group_i32" {
		if len(e.Args) != 2 {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[1].(*frontend.StringLitExpr)
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 expects a string literal worker name",
				frontend.FormatPos(e.At),
			)
		}
		raw := string(lit.Value)
		if raw == "" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		target, err := resolveKnownCallName(raw, funcs, module, imports, e.At)
		if err != nil {
			return "", regionNone, err
		}
		if strings.HasPrefix(target, "core.") {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 target must be a user function, got '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		targetSig, ok := funcs[target]
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: unknown function '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if len(targetSig.ParamTypes) != 0 || targetSig.ReturnType != "i32" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 target must have shape func %s() -> i32",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if targetSig.Async {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 target must be synchronous",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.ThrowsType != "" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 target must not throw",
				frontend.FormatPos(e.At),
			)
		}
		if targetSig.TouchesMutableGlobals {
			return "", regionNone, fmt.Errorf(
				("%s: task_spawn_group_i32 target '%s' touches mutable global " +
					"state and cannot cross task boundary"),
				frontend.FormatPos(e.At),
				target,
			)
		}
		if blocked := actorTaskWorkerBoundaryEffect(targetSig); blocked != "" {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 target '%s' uses effect '%s' and cannot cross task boundary",
				frontend.FormatPos(e.At),
				target,
				blocked,
			)
		}
		if !funcSigActorTaskTransferSafe(targetSig, types) {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32 target '%s' is not sendable across task boundary",
				frontend.FormatPos(e.At),
				target,
			)
		}
		lit.Value = []byte(target)
	}
	if resolved == "core.sym_addr" {
		if len(e.Args) != 1 {
			return "", regionNone, fmt.Errorf(
				"%s: sym_addr expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[0].(*frontend.StringLitExpr)
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: sym_addr expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		if len(lit.Value) == 0 {
			return "", regionNone, fmt.Errorf(
				"%s: sym_addr expects a non-empty symbol name",
				frontend.FormatPos(e.At),
			)
		}
	}
	if (resolved == "core.island_make_u8" ||
		resolved == "core.island_make_u16" ||
		resolved == "core.island_make_i32" ||
		resolved == "core.island_make_bool") &&
		len(argRegions) > 0 &&
		argRegions[0] == regionUnknown {
		return "", regionNone, fmt.Errorf(
			"%s: ambiguous region for '%s' argument",
			frontend.FormatPos(e.At),
			resolved,
		)
	}
	if err := effects.requireAll(e.At, sig.Effects); err != nil {
		return "", regionNone, err
	}
	if builtinNeedsUnsafe(resolved, argRegions) && !state.inUnsafe() {
		return "", regionNone, effectDiagnosticf(
			e.At,
			"'%s' is only allowed in unsafe blocks",
			resolved,
		)
	}
	if err := effects.requireScope(e, resolved); err != nil {
		return "", regionNone, err
	}
	if permission, attenuatedEffect := builtinCapsulePermission(resolved); permission != "" {
		if err := effects.requireCapsulePermission(e.At, permission, attenuatedEffect); err != nil {
			return "", regionNone, err
		}
	}
	if !preserveDynamicCallName {
		e.Name = resolved
	}
	regionID := regionNone
	if isExplicitBorrowBuiltin(resolved) && len(e.Args) == 1 {
		owner := borrowOwnerNameFromExpr(e.Args[0])
		if len(argRegions) > 0 {
			if _, borrowed := state.borrowedParamOwner(argRegions[0]); borrowed {
				return sig.ReturnType, argRegions[0], nil
			}
		}
		if paramRegion, borrowed := state.borrowedParamRegionForPath(owner); borrowed {
			return sig.ReturnType, paramRegion, nil
		}
		regionID = state.bindExplicitBorrow(owner)
		return sig.ReturnType, regionID, nil
	}
	if resolved == "core.ptr_add" && len(argRegions) == 3 {
		return sig.ReturnType, argRegions[0], nil
	}
	if region, handled, err := managedElementLoanRegion(e, sig, argRegions, types, state); handled {
		if err != nil {
			return "", regionNone, err
		}
		tree := make(map[string]int, len(sig.ReturnRegionSummary))
		for leaf := range sig.ReturnRegionSummary {
			tree[leaf] = region
		}
		state.setExprRegionTree(e, tree)
		return sig.ReturnType, region, nil
	}
	if len(sig.ReturnRegionSummary) > 0 {
		tree := make(map[string]int, len(sig.ReturnRegionSummary))
		for leaf, paramIndex := range sig.ReturnRegionSummary {
			if paramIndex < 0 || paramIndex >= len(argRegions) {
				return "", regionNone, fmt.Errorf(
					"%s: invalid region signature for '%s'",
					frontend.FormatPos(e.At),
					resolved,
				)
			}
			leafRegion := argRegions[paramIndex]
			if leafRegion == regionUnknown {
				return "", regionNone, fmt.Errorf(
					"%s: ambiguous region for '%s' return",
					frontend.FormatPos(e.At),
					resolved,
				)
			}
			if leafRegion == regionNone && paramIndex < len(e.Args) {
				leafRegion = canonicalOwnedViewRegionV1(sig, e.Args[paramIndex], state)
			}
			if leafRegion != regionNone {
				tree[leaf] = leafRegion
			}
		}
		state.setExprRegionTree(e, tree)
		regionID = constructorRegionFromTree(tree)
	} else if sig.ReturnRegionParam >= 0 {
		if sig.ReturnRegionParam >= len(argRegions) {
			return "", regionNone, fmt.Errorf(
				"%s: invalid region signature for '%s'",
				frontend.FormatPos(e.At),
				resolved,
			)
		}
		regionID = argRegions[sig.ReturnRegionParam]
		if regionID == regionUnknown {
			return "", regionNone, fmt.Errorf(
				"%s: ambiguous region for '%s' return",
				frontend.FormatPos(e.At),
				resolved,
			)
		}
		if regionID == regionNone && sig.ReturnRegionParam < len(e.Args) {
			source := e.Args[sig.ReturnRegionParam]
			if resolved == managedSlicePrefixBuiltin {
				regionID = managedPrefixFieldRegion(source, state)
			}
			if regionID == regionNone {
				regionID = canonicalOwnedViewRegionV1(sig, source, state)
			}
		}
	}
	return sig.ReturnType, regionID, nil
}
