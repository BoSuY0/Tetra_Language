package semantics

import (
	"errors"
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/islandkernel"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
)

func checkStmts(
	stmts []frontend.Stmt,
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
	if err := rejectOwnedStringLoopSuccessorV7(stmts, locals, types, state); err != nil {
		return err
	}
	if state != nil {
		state.pushDeferCaptureFrame()
		defer state.popDeferCaptureFrame()
		if state.explicitMemoryRuntimeV2 {
			outerBinding := state.managedElementBinding
			defer func() { state.managedElementBinding = outerBinding }()
			if pending := collectFutureBackingLocals(stmts, locals, types); len(pending) != 0 {
				outer := state.futureBackingLocals
				for name, bind := range outer {
					if pending[name] == nil {
						pending[name] = bind
					}
				}
				state.futureBackingLocals = pending
				defer func() { state.futureBackingLocals = outer }()
			}
		}
	}
	for _, stmt := range stmts {
		if state != nil && state.explicitMemoryRuntimeV2 {
			state.managedElementBinding = managedElementBindingExpr(stmt)
		}
		switch s := stmt.(type) {
		case *frontend.PrintStmt:
			if err := effects.require(s.At, "io"); err != nil {
				return err
			}
			if err := rejectUnboundOwnedAllocationSliceRvalue(
				s.Value,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			tname, _, err := checkExprWithEffects(
				s.Value,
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
				return err
			}
			if !isPrintableType(tname, types) {
				return fmt.Errorf("%s: print expects str or []u8", frontend.FormatPos(s.At))
			}
			secretTainted, err := exprSecretTainted(
				s.Value,
				tname,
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
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if secretTainted {
				return privacyDiagnosticf(s.At, "secret-tainted value cannot be printed")
			}
			if err := recordObservablePrivacyExprV1(
				s.Value,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			); err != nil {
				return err
			}
		case *frontend.BreakStmt:
			if state.loopDepth == 0 {
				return fmt.Errorf("%s: break outside loop", frontend.FormatPos(s.At))
			}
			recordLoopFlowExit(state, "break", analysis)
			if err := state.checkPendingDeferCaptures(s.At); err != nil {
				return err
			}
			state.reachable = false
			return nil
		case *frontend.ContinueStmt:
			if state.loopDepth == 0 {
				return fmt.Errorf("%s: continue outside loop", frontend.FormatPos(s.At))
			}
			recordLoopFlowExit(state, "continue", analysis)
			if err := state.checkPendingDeferCaptures(s.At); err != nil {
				return err
			}
			state.reachable = false
			return nil
		case *frontend.FreeStmt:
			return ownershipDiagnosticf(
				s.At,
				"free(island) is no longer accepted; use drop(island)",
			)
		case *frontend.DropStmt:
			if err := checkManagedElementLoanMutation(s.Value, state); err != nil {
				return err
			}
			tname, _, err := checkExprWithEffects(
				s.Value,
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
				if path, ok := resourcePathForExpr(s.Value); ok &&
					state.canonicalAggregateReleaseV1 &&
					state.ownedAllocationSlices[path] {
					if _, at, _, _, consumed := state.consumedPath(path); consumed {
						return ownershipDiagnosticf(
							s.At, "owned allocation '%s' is released twice "+
								"(cannot use consumed value '%s'; consumed at %s)",
							path, path, frontend.FormatPos(at),
						)
					}
				}
				return err
			}
			if info := types[tname]; info != nil && info.DropMethod != "" {
				id, ok := s.Value.(*frontend.IdentExpr)
				if !ok || locals[id.Name].TypeName != tname {
					return ownershipDiagnosticf(s.At, "Drop requires a local value")
				}
				if err := consumeScopeDropLocal(id, locals, types, state); err != nil {
					return err
				}
				break
			}
			if tname != "island" && !isMemoryRawReleaseType(tname) {
				if !ownedAllocationValueTypeV1(tname, state.canonicalAggregateReleaseV1) {
					if handled, err := checkClosureAggregateDropV10(s, tname, types, state); handled {
						if err != nil {
							return err
						}
						break
					}
					if handled, err := checkOwnedStringGuardedDropV10(s, tname, types, state); handled {
						if err != nil {
							return err
						}
						break
					}
					if handled, err := checkInstantiatedOwnedAggregateParamDropV12(
						s, tname, funcs, types, state, analysis,
					); handled {
						if err != nil {
							return err
						}
						break
					}
					handled, err := checkWholeAggregateOwnedSliceDropV1(
						s,
						tname,
						types,
						state,
					)
					if err != nil {
						return err
					}
					if handled {
						break
					}
					return ownershipDiagnosticf(
						s.At,
						"drop expects an owned value, got '%s'",
						tname,
					)
				}
				if !ownedAllocationSliceExprHasAuthority(
					s.Value,
					funcs,
					module,
					imports,
					state,
				) {
					return ownershipDiagnosticf(
						s.At,
						"drop requires owned allocation authority, got '%s'",
						tname,
					)
				}
				if path, ok := resourcePathForExpr(s.Value); ok {
					// Lowering keys a release by the local that owns the
					// allocation. An aggregate field names the same allocation
					// through an alias, so report the canonical owner while
					// consuming the path the program actually wrote.
					s.OwnerPath = canonicalOwnedAllocationSliceOwnerV1(path, state)
					if sumPayloadBinderOwnsV1(path, state) {
						// A match or if-let binder that moved its payload out
						// is the name lowering knows the payload by.
						s.OwnerPath = path
					}
					markConsumedResourceValue(
						path,
						tname,
						types,
						state,
						s.Value.Pos(),
					)
				}
				break
			}
			source, err := resourceSourceForExpr(s.Value, funcs, module, imports, state)
			if err != nil {
				return err
			}
			if source.ambiguous {
				return ownershipDiagnosticf(
					s.Value.Pos(),
					"resource expression mixes resource provenance",
				)
			}
			if source.unknown {
				return ownershipDiagnosticf(
					s.Value.Pos(),
					"drop requires a value with known ownership provenance",
				)
			}
			if source.known {
				reportPath := source.name
				if path, ok := resourcePathForExpr(s.Value); ok {
					reportPath = path
				}
				if ownership, origin, fromParam := state.resourceParamOwnershipForPath(
					source.name,
				); fromParam && ownership != "consume" {
					if _, ok := resourcePathForExpr(s.Value); !ok {
						reportPath = origin
					}
					switch ownership {
					case "borrow":
						return ownershipDiagnosticf(
							s.Value.Pos(),
							"drop requires an owned value, but '%s' is borrowed",
							reportPath,
						)
					case "inout":
						return ownershipDiagnosticf(
							s.Value.Pos(),
							"drop requires an owned value, but '%s' is inout",
							reportPath,
						)
					default:
						return ownershipDiagnosticf(
							s.Value.Pos(),
							("drop requires explicit consume ownership for " +
								"parameter-derived value '%s'"),
							reportPath,
						)
					}
				}
				if deferredAt, pending := state.pendingDeferredDrop(source.name); pending {
					return ownershipDiagnosticf(
						s.Value.Pos(),
						("resource '%s' is already scheduled for drop by defer at %s"),
						reportPath,
						frontend.FormatPos(deferredAt),
					)
				}
				s.OwnerPath = state.preferredResourceOwnerPath(source.name)
				markConsumedResourceValue(
					source.name,
					tname,
					types,
					state,
					s.Value.Pos(),
				)
				state.markOwnedRegionSlicesConsumedByOwner(source.name, s.Value.Pos())
				state.markResourceFinalized(source.name, "dropped", s.Value.Pos())
				if err := state.checkPendingDeferCaptures(s.At); err != nil {
					return err
				}
			}
		case *frontend.ReturnStmt:
			if path, ok := resourcePathForExpr(s.Value); ok {
				if scheduledPath, deferredAt, pending := state.pendingDeferredDropForPath(
					path,
				); pending {
					return ownershipDiagnosticf(
						s.At,
						("cannot return '%s' because '%s' is scheduled for drop by " +
							"defer at %s"),
						path,
						scheduledPath,
						frontend.FormatPos(deferredAt),
					)
				}
			}
			if err := checkReturnStmt(
				s,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				returnType,
				borrowedParams,
				state,
				effects,
				analysis,
			); err != nil {
				return err
			}
			if err := consumeScopeDropLocal(s.Value, locals, types, state); err != nil {
				return err
			}
			if state.canonicalAggregateReleaseV1 {
				state.inoutReleaseExits = mergeInoutReleaseExitsV1(
					state.inoutReleaseExits,
					inoutSliceOwnerSummaryForState(state.inoutReleaseParams, types, state),
				)
			}
		case *frontend.ThrowStmt:
			if state.throwType == "" {
				return fmt.Errorf("%s: throw is only allowed in throwing functions", frontend.FormatPos(s.At))
			}
			tname, throwRegion, err := checkExprWithEffects(
				s.Value,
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
				return err
			}
			if err := rejectMemoryRawRejectedOwnerTransferV1(s.Value, locals, state); err != nil {
				return err
			}
			if !typesCompatibleWithNullPtr(state.throwType, tname, s.Value) {
				return fmt.Errorf(
					"%s: throw type mismatch: expected '%s', got '%s'",
					frontend.FormatPos(s.At),
					state.throwType,
					tname,
				)
			}
			markOwnedAllocationAggregateCoercion(
				state.throwType,
				tname,
				s.Value,
				throwRegion,
				funcs,
				types,
				module,
				imports,
				state,
				analysis,
			)
			if surfaceType, ok := surfaceEphemeralValueType(state.throwType, types); ok {
				return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via throw; keep Surface " +
					"Frame/Event/DrawContext values local to the active Surface " +
					"turn"), surfaceType)
			}
			if surfaceType, ok := surfaceEphemeralValueType(tname, types); ok {
				return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via throw; keep Surface " +
					"Frame/Event/DrawContext values local to the active Surface " +
					"turn"), surfaceType)
			}
			if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
				return lifetimeDiagnosticf(s.At, ("surface frame pixels cannot escape via throw; keep " +
					"Frame.pixels local to the active Surface frame"))
			}
			if typeMayContainRegion(
				tname,
				types,
			) || typeMayContainPtr(
				tname,
				types,
			) || typeMayContainRegion(
				state.throwType,
				types,
			) || typeMayContainPtr(
				state.throwType,
				types,
			) {
				if err := checkBorrowedEscape(
					s.Value,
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
						return lifetimeDiagnosticf(s.At, "borrowed local '%s' cannot escape via throw", borrowedName)
					},
				); err != nil {
					return err
				}
			}
			if typeMayContainRegion(tname, types) || typeMayContainRegion(state.throwType, types) {
				if err := checkRegionTreeWithinScope(
					regionTreeForExpr(tname, s.Value, regionNone, types, state),
					regionNone,
					s.At,
					state,
				); err != nil {
					return err
				}
			}
			if typeContainsResourceHandle(state.throwType, types) {
				summary, unknown, err := returnResourceSummaryForExpr(
					s.Value,
					state.throwType,
					funcs,
					types,
					module,
					imports,
					state,
				)
				if err != nil {
					return err
				}
				if !unknown {
					if err := state.recordThrowResourceSummary(summary, s.At); err != nil {
						return err
					}
				}
			}
			secretTainted, err := exprSecretTainted(
				s.Value,
				tname,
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
			privacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				tname,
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
			privacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				tname,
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
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if analysis.underPrivacyControlV1() {
				privacySources = mergePrivacyParameterSourceSetsV1(
					privacySources,
					analysis.privacyControlSources,
				)
				privacyValue, err = joinPrivacyStaticValuesV1(
					privacyValue,
					analysis.privacyControlValue,
				)
				if err != nil {
					return err
				}
				privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
			}
			analysis.recordThrowPrivacySourcesV1(
				privacySources,
				analysis.underPrivacyControlV1(),
			)
			if err := analysis.recordThrowPrivacyValueV1(privacyValue); err != nil {
				return err
			}
			if secretTainted {
				analysis.throwSecretTaint = true
				if analysis.rejectSecretReturn {
					return privacyDiagnosticf(s.At, (("secret-tainted value cannot be thrown from " +
						"@export function ") +
						"'%s'"), analysis.exportedFuncName)
				}
				if !analysis.allowSecretReturn {
					return privacyDiagnosticf(s.At, ("secret-tainted value requires semantic clause 'privacy' " +
						"before throw"))
				}
			}
			state.reachable = false
		case *frontend.DeferStmt:
			if err := validateDeferBodyControl(s.Body, 0); err != nil {
				return err
			}
			if err := rejectDeferredOwnedAllocationDrops(
				s.Body,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			scopeID := regionNone
			if state.deferScopes != nil {
				if scoped, ok := state.deferScopes[s]; ok {
					scopeID = scoped
				}
			}
			captures := collectDeferCaptures(s.Body, locals)
			finalizers := deferredResourceFinalizers(s.Body)
			if finalizer, closed := conditionalDeferredOwnedSliceFinalizerV1(
				s.Body, funcs, module, imports, state,
			); closed {
				finalizers = []deferredResourceFinalizer{finalizer}
			}
			finalizers = deferredReleaseFinalizersV2(s.Body, finalizers, funcs, module, imports, state)
			for _, finalizer := range finalizers {
				if deferredAt, pending := state.pendingDeferredDrop(
					finalizer.ownerPath,
				); pending {
					return ownershipDiagnosticf(
						finalizer.pos,
						("resource '%s' is already scheduled for drop by defer at %s"),
						finalizer.ownerPath,
						frontend.FormatPos(deferredAt),
					)
				}
			}
			if err := withActiveScope(state, scopeID, func() error {
				return checkDeferBody(
					s.Body,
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
			}); err != nil {
				return err
			}
			for _, finalizer := range finalizers {
				if err := state.registerPendingDeferredDrop(
					finalizer.ownerPath,
					finalizer.pos,
				); err != nil {
					return err
				}
			}
			state.registerDeferCaptures(captures)
		case *frontend.IslandStmt:
			if err := effects.requireAll(s.At, []string{"alloc", "islands", "mem"}); err != nil {
				return err
			}
			sizeType, _, err := checkExprWithEffects(
				s.Size,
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
				return err
			}
			if !isInt32Like(sizeType) {
				return fmt.Errorf("%s: island size must be i32/u8", frontend.FormatPos(s.At))
			}
			if err := state.enterIsland(s.Name); err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			if err := checkStmts(
				s.Body,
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
			); err != nil {
				state.exitIsland()
				return err
			}
			state.exitIsland()
		case *frontend.LetStmt:
			state.clearConsumed(s.Name)
			resolved, err := resolveTypeName(&s.Type, module, imports)
			if err != nil {
				return err
			}
			s.Type.Name = resolved
			if _, err := ensureTypeInfo(resolved, types); err != nil {
				return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
			}
			if err := checkManagedElementLoanMove(s.Value, resolved, types, state); err != nil {
				return err
			}
			valType := ""
			valRegion := regionNone
			handledFunctionSymbol := false
			if s.Type.Kind == frontend.TypeRefFunction {
				if _, ok := s.Value.(*frontend.ClosureExpr); ok {
					if info, exists := locals[s.Name]; exists && info.FunctionTypeValue {
						valType = resolved
						valRegion = regionNone
						handledFunctionSymbol = true
					}
				} else if id, ok := s.Value.(*frontend.IdentExpr); ok {
					if info, exists := locals[s.Name]; exists && info.FunctionTypeValue {
						if info.FunctionValue == "" {
							if sourceInfo, sourceExists := locals[id.Name]; !sourceExists ||
								!sourceInfo.FunctionTypeValue {
								return unsupportedFunctionTypedLocalInitializerSourceError(s.At, s.Name)
							}
						}
						valType = resolved
						valRegion = regionNone
						handledFunctionSymbol = true
					}
				} else if _, ok := s.Value.(*frontend.FieldAccessExpr); ok {
					if info, exists := locals[s.Name]; exists &&
						info.FunctionTypeValue &&
						info.FunctionValue !=
							"" {
						valType = resolved
						valRegion = regionNone
						handledFunctionSymbol = true
					}
				}
			}
			if err := rejectAggregateCollectionBirthMoveV1(s.Value, state); err != nil {
				return err
			}
			markAggregateCollectionBirthsV1(s.Name, resolved, s.Value, types, state)
			if !handledFunctionSymbol {
				var constructorCall *frontend.CallExpr
				if state.explicitMemoryRuntimeV2 {
					if _, managed := ManagedBackingField(resolved, types); managed {
						constructorCall, _ = s.Value.(*frontend.CallExpr)
					}
				}
				previousCall := state.managedBackingResultCall
				state.managedBackingResultCall = constructorCall
				applyTypeExpectation(s.Value, resolved)
				var checkErr error
				valType, valRegion, checkErr = checkExprWithEffects(
					s.Value,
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
				state.managedBackingResultCall = previousCall
				if checkErr != nil {
					return checkErr
				}
				markManagedBackingResultLocal(
					s.Name, constructorCall, funcs, types, module, imports, state,
				)
			}
			if state.futureBackingLocals[s.Name] == s {
				delete(state.futureBackingLocals, s.Name)
			}
			if !typesCompatibleWithNullPtr(resolved, valType, s.Value) {
				if reason := scalarTypeMismatchReasonV1(resolved, valType); reason != "" {
					return fmt.Errorf("%s: %s", frontend.FormatPos(s.At), reason)
				}
				return fmt.Errorf(
					"%s: type mismatch: expected '%s', got '%s'",
					frontend.FormatPos(s.At),
					resolved,
					valType,
				)
			}
			markOwnedAllocationAggregateCoercion(
				resolved,
				valType,
				s.Value,
				valRegion,
				funcs,
				types,
				module,
				imports,
				state,
				analysis,
			)
			if err := checkWholeOwnershipValueAvailable(s.Value, types, module, imports, state); err != nil {
				return err
			}
			if err := consumeOptionalCollectionLocalSourceV1(
				s.Value, resolved, locals, types, state,
			); err != nil {
				return err
			}
			secretTainted, err := exprSecretTainted(
				s.Value,
				valType,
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
			if typeUsesSecret(resolved, types) {
				secretTainted = true
			}
			privacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				valType,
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
			privacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				valType,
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
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if analysis.underPrivacyControlV1() {
				privacySources = mergePrivacyParameterSourceSetsV1(
					privacySources,
					analysis.privacyControlSources,
				)
				privacyValue, err = joinPrivacyStaticValuesV1(
					privacyValue,
					analysis.privacyControlValue,
				)
				if err != nil {
					return err
				}
				privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
			}
			analysis.setLocalSecretTaint(s.Name, secretTainted)
			analysis.setLocalPrivacyParameterSourcesV1(s.Name, privacySources)
			analysis.setLocalPrivacyValueV1(s.Name, privacyValue)
			if source, ok := surfaceFramePixelsSourceExpr(s.Value, locals, globals, types, analysis); ok {
				bindLocalSurfaceFramePixelsSource(locals, analysis, s.Name, source)
			} else {
				bindLocalSurfaceFramePixelsSource(locals, analysis, s.Name, "")
			}
			if owner, ok := surfaceHandleOwnerPathExprWithAnalysis(
				s.Value,
				locals,
				globals,
				types,
				analysis,
			); ok {
				analysis.setLocalSurfaceHandleOwner(s.Name, owner)
			} else {
				analysis.setLocalSurfaceHandleOwner(s.Name, "")
			}
			bindSurfaceFrameOwnerForLocal(s.Name, resolved, s.Value, analysis)
			if typeMayContainRegion(resolved, types) {
				scopeID := localScopeID(s.Name, state)
				if err := checkRegionTreeWithinScope(
					regionTreeForExpr(resolved, s.Value, valRegion, types, state),
					scopeID,
					s.At,
					state,
				); err != nil {
					return err
				}
				bindRegionTreeFromExpr(s.Name, resolved, s.Value, valRegion, types, state)
			}
			state.bindRegion(s.Name, valRegion)
			bindBorrowedPtrAliasFromExpr(
				s.Name,
				resolved,
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				borrowedParams,
			)
			if err := transferMemoryRawOwnerLocalV1(
				s.Name,
				resolved,
				s.Value,
				types,
				locals,
				state,
			); err != nil {
				return err
			}
			if err := bindResourceTreeFromExpr(
				s.Name,
				resolved,
				s.Value,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := bindOwnedRegionSliceOwnerFromExpr(
				s.Name,
				resolved,
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := rejectCanonicalNestedOwnedStringV1(
				s.Value, funcs, module, imports, state,
			); err != nil {
				return err
			}
			if resolved != "str" {
				if err := rejectCanonicalOwnedStringLeafV1(
					s.Value,
					valType,
					fmt.Sprintf("'%s' of type '%s'", s.Name, resolved),
					funcs,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			bindOwnedAllocationSliceFromExpr(
				s.Name,
				resolved,
				valType,
				s.Value,
				funcs,
				types,
				module,
				imports,
				state,
			)
			if err := consumeConsentTokenMoveSourcesV1(
				s.Value,
				resolved,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := consumeScopeDropLocal(s.Value, locals, types, state); err != nil {
				return err
			}
			if info := types[resolved]; info != nil && info.DropMethod != "" {
				analysis.touchesMutableGlobals = true
			}
		case *frontend.AssignStmt:
			if err := checkManagedElementLoanMutation(s.Target, state); err != nil {
				return err
			}
			if _, foreign := cStaticAccess(s.Target, locals, globals); foreign {
				if err := requireCOperation(s.At, state, effects); err != nil {
					return err
				}
			}
			inferTarget := func(expr frontend.Expr) (string, error) {
				return inferExprTypeForDecl(expr, locals, globals, funcs, types, module, imports)
			}
			if err := checkFieldPathVisibility(s.Target, types, module, inferTarget); err != nil {
				return err
			}
			if err := state.captureIslandCollectionStoreV12(
				s, funcs, module, imports,
			); err != nil {
				return err
			}
			if s.CompoundValue != nil && compoundIndexTargetHasSideEffects(s.Target) {
				return fmt.Errorf(("%s: compound index assignment target with side effects is " +
					"not supported; use an explicit temporary index"), frontend.FormatPos(s.At))
			}
			if idx, ok := s.Target.(*frontend.IndexExpr); ok {
				if err := rejectRepresentationMetadataExprAssignment(
					idx.Base,
					locals,
					globals,
					types,
				); err != nil {
					return err
				}
				indexType, _, err := checkExprWithEffects(
					idx.Index,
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
					return err
				}
				if !isInt32Like(indexType) {
					return fmt.Errorf("%s: index must be i32/u8", frontend.FormatPos(idx.At))
				}
				if _, _, err := checkExprWithEffects(
					idx.Base,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
				); err != nil {
					return err
				}
			}
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				if err := state.checkAssignTargetNotConsumedV16(
					id.Name, s.Value, s.At, locals,
				); err != nil {
					return err
				}
				if g, ok := globals[id.Name]; ok {
					if !g.Mutable {
						if g.Const {
							return fmt.Errorf("%s: cannot assign to const '%s'", frontend.FormatPos(s.At), id.Name)
						}
						return fmt.Errorf("%s: cannot assign to val '%s'", frontend.FormatPos(s.At), id.Name)
					}
					if analysis != nil {
						analysis.touchesMutableGlobals = true
					}
					if g.FunctionTypeValue {
						targetInfo := LocalInfo{
							TypeName:                g.TypeName,
							SlotCount:               FnPtrSlotCount,
							FunctionTypeValue:       true,
							FunctionParamTypes:      append([]string(nil), g.FunctionParamTypes...),
							FunctionParamOwnership:  append([]string(nil), g.FunctionParamOwnership...),
							FunctionReturnType:      g.FunctionReturnType,
							FunctionReturnOwnership: g.FunctionReturnOwnership,
							FunctionThrowsType:      g.FunctionThrowsType,
							FunctionEffects:         append([]string(nil), g.FunctionEffects...),
						}
						allowCapturedGlobalSnapshot, err := allowCapturedGlobalFunctionSnapshot(
							s.Value,
							locals,
							funcs,
							types,
							module,
							state,
						)
						if err != nil {
							return err
						}
						if err := validateFunctionTypedAssignmentValue(
							id.Name,
							targetInfo,
							s.Value,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							s.At,
							allowCapturedGlobalSnapshot,
							callableBoundaryGlobal,
						); err != nil {
							return err
						}
						if err := recordObservablePrivacyExprV1(
							s.Value,
							g.TypeName,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							analysis,
						); err != nil {
							return err
						}
						continue
					}
					valType, _, err := checkExprWithEffects(
						s.Value,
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
						return err
					}
					if !typesCompatibleWithNullPtr(g.TypeName, valType, s.Value) {
						return fmt.Errorf(
							"%s: type mismatch: expected '%s', got '%s'",
							frontend.FormatPos(s.At),
							g.TypeName,
							valType,
						)
					}
					markOwnedAllocationAggregateCoercion(
						g.TypeName,
						valType,
						s.Value,
						regionNone,
						funcs,
						types,
						module,
						imports,
						state,
						analysis,
					)
					if ownedAllocationValueTypeV1(g.TypeName, state.canonicalAggregateReleaseV1) &&
						ownedAllocationSliceExprHasAuthority(
							s.Value,
							funcs,
							module,
							imports,
							state,
						) {
						return ownershipDiagnosticf(
							s.At,
							("owned slice global store to '%s' is unsupported until " +
								"global token sidecars and overwrite cleanup are available"),
							id.Name,
						)
					}
					if err := checkWholeOwnershipValueAvailable(
						s.Value,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if surfaceType, ok := surfaceEphemeralValueType(g.TypeName, types); ok {
						return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
							"assignment to ") +
							"'%s'; keep Surface Frame/Event/DrawContext values local to " +
							"the active Surface turn"), surfaceType, id.Name)
					}
					if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
						return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
							"assignment to ") +
							"'%s'; keep Surface Frame/Event/DrawContext values local to " +
							"the active Surface turn"), surfaceType, id.Name)
					}
					if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
						return lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via global " +
							"assignment to ") +
							"'%s'; keep Frame.pixels local to the active Surface frame"), id.Name)
					}
					if typeMayContainRegion(valType, types) || typeMayContainRegion(g.TypeName, types) ||
						typeMayContainPtr(valType, types) || typeMayContainPtr(g.TypeName, types) {
						if err := checkBorrowedAggregateEscape(
							s.Value,
							g.TypeName,
							"be stored in global",
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
							s.At,
						); err != nil {
							return err
						}
						if err := checkBorrowedEscape(
							s.Value,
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
								decision := islandkernel.CanStoreGlobal(islandkernel.EscapeRequest{
									Ref: islandKernelSemanticBorrowRef(borrowedName),
								})
								if decision.Decision == islandkernel.Accept {
									return nil
								}
								return lifetimeDiagnosticf(s.At, (("borrowed local '%s' cannot escape via global " +
									"assignment to ") +
									"'%s' (%s)"), borrowedName, id.Name, decision.Reason.Code)
							},
						); err != nil {
							return err
						}
					}
					if valType == "ptr" {
						if borrowedName, borrowed := borrowedPtrOwnerFromExpr(
							s.Value,
							state,
							borrowedParams,
						); borrowed {
							return lifetimeDiagnosticf(s.At, (("borrowed local '%s' cannot escape via global " +
								"assignment to ") +
								"'%s'"), borrowedName, id.Name)
						}
					}
					secretTainted, err := exprSecretTainted(
						s.Value,
						valType,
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
					if analysis.underSecretControl() {
						secretTainted = true
					}
					if secretTainted {
						return privacyDiagnosticf(
							s.At,
							"secret-tainted value cannot be stored in global '%s'",
							id.Name,
						)
					}
					if err := recordObservablePrivacyExprV1(
						s.Value,
						valType,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						analysis,
					); err != nil {
						return err
					}
					if ownedAllocationValueTypeV1(valType, state.canonicalAggregateReleaseV1) &&
						ownedAllocationSliceExprHasAuthority(
							s.Value,
							funcs,
							module,
							imports,
							state,
						) {
						if source, ok := resourcePathForExpr(s.Value); ok {
							markConsumedResourceValue(
								source,
								valType,
								types,
								state,
								s.Value.Pos(),
							)
							delete(state.ownedAllocationSlices, source)
						}
					}
					continue
				}
			}
			targetInfo, targetType, err := resolveAssignTarget(s.Target, locals, globals, types)
			if err != nil {
				return err
			}
			if targetInfo.Global && analysis != nil {
				analysis.touchesMutableGlobals = true
			}
			if !targetInfo.Global {
				if err := checkLocalScope(targetInfo.Name, state, s.At); err != nil {
					return err
				}
			}
			if !targetInfo.Mutable && !collectionEnumBorrowRestorePutV18(s, borrowedParams) {
				if targetInfo.Const {
					return fmt.Errorf("%s: cannot assign to const '%s'", frontend.FormatPos(s.At), targetInfo.Name)
				}
				return fmt.Errorf("%s: cannot assign to val '%s'", frontend.FormatPos(s.At), targetInfo.Name)
			}
			targetOwnershipPath := ""
			if path, ok := canonicalOwnershipAccessPath(s.Target); ok {
				if err := state.checkAssignableOwnershipPath(path, s.At); err != nil {
					return err
				}
				targetOwnershipPath = path
				if scheduledPath, deferredAt, pending := state.pendingDeferredDropForPath(
					path,
				); pending {
					return ownershipDiagnosticf(
						s.At,
						("cannot overwrite '%s' because it is scheduled for drop by " +
							"defer at %s"),
						scheduledPath,
						frontend.FormatPos(deferredAt),
					)
				}
			}
			handledFunctionAssignment := false
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				if localInfo, exists := locals[id.Name]; exists && localInfo.FunctionTypeValue {
					markMutableFunctionTypedGlobalSource(s.Value, globals, analysis)
					if err := validateFunctionTypedAssignmentValue(
						id.Name,
						localInfo,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						s.At,
						true,
						callableBoundaryLocal,
					); err != nil {
						return err
					}
					if err := updateFunctionTypedLocalAssignmentMetadata(
						id.Name,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					); err != nil {
						return err
					}
					handledFunctionAssignment = true
				}
			} else if targetName, fieldInfo, ok, err := functionFieldLocalInfoFromExpr(
				s.Target,
				locals,
				types,
			); err != nil {
				return err
			} else if ok {
				markMutableFunctionTypedGlobalSource(s.Value, globals, analysis)
				if err := validateFunctionTypedAssignmentValue(
					targetName,
					fieldInfo,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					s.At,
					true,
					callableBoundaryStructField,
				); err != nil {
					return err
				}
				if err := updateFunctionTypedFieldAssignmentMetadata(
					targetName,
					fieldInfo,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
				handledFunctionAssignment = true
			}
			valType := targetType
			valRegion := regionNone
			if !handledFunctionAssignment {
				applyTypeExpectation(s.Value, targetType)
				var err error
				valType, valRegion, err = checkExprWithEffects(
					s.Value,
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
					return err
				}
			}
			if !typesCompatibleWithNullPtr(targetType, valType, s.Value) {
				if reason := scalarTypeMismatchReasonV1(targetType, valType); reason != "" {
					return fmt.Errorf("%s: %s", frontend.FormatPos(s.At), reason)
				}
				return fmt.Errorf(
					"%s: type mismatch: expected '%s', got '%s'",
					frontend.FormatPos(s.At),
					targetType,
					valType,
				)
			}
			if err := rejectOwnedAllocationSliceBorrowOverwrite(
				targetOwnershipPath,
				targetType,
				valRegion,
				state,
				s.At,
			); err != nil {
				return err
			}
			if err := rejectAggregateCollectionScopeEscapeV1(
				targetInfo, targetType, s.Value, locals, funcs, types,
				module, imports, state, s.At,
			); err != nil {
				return err
			}
			if err := rejectAggregateCollectionBirthOverwriteV1(s.Target, state, s.At); err != nil {
				return err
			}
			if err := rejectAggregateCollectionBirthMoveV1(s.Value, state); err != nil {
				return err
			}
			if err := rejectCanonicalNestedOwnedStringV1(
				s.Value, funcs, module, imports, state,
			); err != nil {
				return err
			}
			if _, field := s.Target.(*frontend.FieldAccessExpr); field || targetType != "str" {
				if err := rejectCanonicalOwnedStringLeafV1(
					s.Value,
					valType,
					fmt.Sprintf("'%s'", targetOwnershipPath),
					funcs,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			if targetType == "str" && state.canonicalAggregateReleaseV1 &&
				state.ownedAllocationSlices[targetOwnershipPath] &&
				!ownedAllocationSliceExprHasAuthority(s.Value, funcs, module, imports, state) {
				return ownershipDiagnosticf(
					s.At,
					("owned String '%s' can only be overwritten with another owned String; " +
						"use '.copy()'"),
					targetOwnershipPath,
				)
			}
			if ownedAllocationValueTypeV1(targetType, state.canonicalAggregateReleaseV1) &&
				state.ownedAllocationSlices[targetOwnershipPath] &&
				!ownedAllocationSliceAssignmentPreservesAllocation(
					targetOwnershipPath,
					s.Value,
					funcs,
					module,
					imports,
					state,
				) {
				state.markBorrowedSliceViewsConsumedByOwner(
					targetOwnershipPath,
					s.At,
				)
			}
			markOwnedAllocationAggregateCoercion(
				targetType,
				valType,
				s.Value,
				valRegion,
				funcs,
				types,
				module,
				imports,
				state,
				analysis,
			)
			if err := checkWholeOwnershipValueAvailable(s.Value, types, module, imports, state); err != nil {
				return err
			}
			if err := consumeOptionalCollectionLocalSourceV1(
				s.Value, targetType, locals, types, state,
			); err != nil {
				return err
			}
			if err := checkManagedElementLoanMove(s.Value, targetType, types, state); err != nil {
				return err
			}
			invalidateReassignedHeapRootViewsV2(
				targetOwnershipPath, targetType, s.Value, s.At, types, state,
			)
			quarantinedOwnedSliceLocalField := false
			if _, field := s.Target.(*frontend.FieldAccessExpr); field {
				markOwnedAllocationAggregateFieldTransfer(
					valType,
					s.Value,
					valRegion,
					funcs,
					types,
					module,
					imports,
					state,
					analysis,
				)
			}
			if ownedAllocationValueTypeV1(targetType, state.canonicalAggregateReleaseV1) &&
				ownedAllocationSliceExprHasAuthority(
					s.Value,
					funcs,
					module,
					imports,
					state,
				) {
				targetPath, _ := canonicalOwnershipAccessPath(s.Target)
				if targetInfo.Global {
					return ownershipDiagnosticf(
						s.At,
						("owned %s global store to '%s' is unsupported until " +
							"global token sidecars and overwrite cleanup are available"),
						ownedAllocationKindV1(targetType),
						targetPath,
					)
				}
				if _, outParam := inoutParams[targetInfo.Name]; outParam &&
					!state.canonicalAggregateReleaseV1 {
					return ownershipDiagnosticf(
						s.At,
						("owned slice inout assignment to '%s' is unsupported until " +
							"inout token sidecars and overwrite cleanup are available"),
						targetPath,
					)
				}
				if _, field := s.Target.(*frontend.FieldAccessExpr); field {
					if targetInfo.ActorField {
						return ownershipDiagnosticf(
							s.At,
							("owned slice assignment to actor field '%s' is unsupported " +
								"until transactional actor release glue is available"),
							targetPath,
						)
					}
					// The default lane keeps the old field binding quarantined;
					// only the canonical dataflow retires the overwritten claim.
					if !state.canonicalAggregateReleaseV1 {
						quarantinedOwnedSliceLocalField = true
					} else if state.ownedAllocationSlices[targetPath] {
						markConsumedResourceValue(targetPath, targetType, types, state, s.At)
						state.bindOwnershipAlias(targetPath, "")
					}
				}
			}
			secretTainted := false
			if !handledFunctionAssignment {
				var err error
				secretTainted, err = exprSecretTainted(
					s.Value,
					valType,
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
			}
			privacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				valType,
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
			privacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				valType,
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
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if analysis.underPrivacyControlV1() {
				privacySources = mergePrivacyParameterSourceSetsV1(
					privacySources,
					analysis.privacyControlSources,
				)
				privacyValue, err = joinPrivacyStaticValuesV1(
					privacyValue,
					analysis.privacyControlValue,
				)
				if err != nil {
					return err
				}
				privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
			}
			if secretTainted && targetInfo.ActorField {
				return privacyDiagnosticf(s.At, ("secret-tainted value cannot be stored in actor state field " +
					"'%s'"), targetInfo.Name)
			}
			if targetInfo.ActorField {
				if err := analysis.recordObservablePrivacyEffectV1(
					privacySources,
					privacyValue,
				); err != nil {
					return err
				}
			}
			if targetInfo.Global {
				if surfaceType, ok := surfaceEphemeralValueType(targetType, types); ok {
					return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
						"assignment to ") +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
					return lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
						"assignment to ") +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
					return lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via global " +
						"assignment to ") +
						"'%s'; keep Frame.pixels local to the active Surface frame"), targetInfo.Name)
				}
				if typeMayContainRegion(valType, types) || typeMayContainRegion(targetType, types) ||
					typeMayContainPtr(valType, types) || typeMayContainPtr(targetType, types) {
					if err := checkBorrowedAggregateEscape(
						s.Value,
						targetType,
						"be stored in global",
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
						s.At,
					); err != nil {
						return err
					}
					if err := checkBorrowedEscape(
						s.Value,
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
							decision := islandkernel.CanStoreGlobal(islandkernel.EscapeRequest{
								Ref: islandKernelSemanticBorrowRef(borrowedName),
							})
							if decision.Decision == islandkernel.Accept {
								return nil
							}
							return lifetimeDiagnosticf(s.At, (("borrowed local '%s' cannot escape via global " +
								"assignment to ") +
								"'%s' (%s)"), borrowedName, targetInfo.Name, decision.Reason.Code)
						},
					); err != nil {
						return err
					}
				}
				if secretTainted {
					return privacyDiagnosticf(
						s.At,
						"secret-tainted value cannot be stored in global '%s'",
						targetInfo.Name,
					)
				}
				if err := analysis.recordObservablePrivacyEffectV1(
					privacySources,
					privacyValue,
				); err != nil {
					return err
				}
				continue
			}
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				analysis.setLocalSecretTaint(id.Name, secretTainted || typeUsesSecret(targetType, types))
				analysis.setLocalPrivacyParameterSourcesV1(id.Name, privacySources)
				analysis.setLocalPrivacyValueV1(id.Name, privacyValue)
				if source, ok := surfaceFramePixelsSourceExpr(s.Value, locals, globals, types, analysis); ok {
					bindLocalSurfaceFramePixelsSource(locals, analysis, id.Name, source)
				} else {
					bindLocalSurfaceFramePixelsSource(locals, analysis, id.Name, "")
				}
				if owner, ok := surfaceHandleOwnerPathExprWithAnalysis(
					s.Value,
					locals,
					globals,
					types,
					analysis,
				); ok {
					analysis.setLocalSurfaceHandleOwner(id.Name, owner)
				} else {
					analysis.setLocalSurfaceHandleOwner(id.Name, "")
				}
				if targetType == surfaceFrameTypeName {
					analysis.clearSurfaceFramePresented(id.Name)
				}
				bindSurfaceFrameOwnerForLocal(id.Name, targetType, s.Value, analysis)
				if localInfo, exists := locals[id.Name]; exists && localInfo.Mutable {
					if fields, err := functionFieldsFromReturnedStructExpr(
						targetType,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					); err != nil {
						return err
					} else if len(fields) > 0 || len(localInfo.FunctionFields) > 0 {
						localInfo.FunctionFields = cloneFunctionFieldMap(fields)
						locals[id.Name] = localInfo
					}
					if payloadFields, err := enumPayloadFieldsFromReturnedStructExpr(
						targetType,
						s.Value,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
					); err != nil {
						return err
					} else if len(payloadFields) > 0 || len(localInfo.EnumPayloadFields) > 0 {
						localInfo.EnumPayloadFields = cloneFunctionFieldMap(payloadFields)
						locals[id.Name] = localInfo
					}
				}
			} else if info, ok := types[targetType]; ok && info.Kind == TypeStruct {
				if err := updateFunctionTypedStructFieldAssignmentMetadata(
					s.Target,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
				if err := updateEnumPayloadStructFieldAssignmentMetadata(
					s.Target,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
			} else if info, ok := types[targetType]; ok && info.Kind == TypeEnum {
				if err := updateEnumPayloadStructFieldAssignmentMetadata(
					s.Target,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
				); err != nil {
					return err
				}
			} else if secretTainted {
				analysis.setLocalSecretTaint(targetInfo.Name, true)
				analysis.setLocalPrivacyValueV1(targetInfo.Name, privacyValue)
			}
			if _, outParam := inoutParams[targetInfo.Name]; outParam {
				if surfaceType, ok := surfaceEphemeralValueType(targetType, types); ok {
					return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via inout assignment to " +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
					return lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via inout assignment to " +
						"'%s'; keep Surface Frame/Event/DrawContext values local to " +
						"the active Surface turn"), surfaceType, targetInfo.Name)
				}
				if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
					return lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via inout " +
						"assignment to ") +
						"'%s'; keep Frame.pixels local to the active Surface frame"), targetInfo.Name)
				}
				if valRegion < regionNone || typeMayContainPtr(
					targetType,
					types,
				) || typeMayContainPtr(
					valType,
					types,
				) {
					if err := checkBorrowedInoutEscape(
						s.Value,
						targetInfo.Name,
						s.At,
						locals,
						globals,
						funcs,
						types,
						module,
						imports,
						state,
						effects,
						analysis,
					); err != nil {
						return err
					}
				}
			}
			if _, ok := s.Target.(*frontend.IndexExpr); !ok {
				targetResourceName := targetInfo.Name
				if path, ok := resourcePathForExpr(s.Target); ok {
					targetResourceName = path
				}
				if targetType == surfaceFrameTypeName {
					analysis.clearSurfaceFramePresented(targetResourceName)
				}
				bindSurfaceFrameOwnerForLocal(targetResourceName, targetType, s.Value, analysis)
				if typeMayContainRegion(targetType, types) {
					scopeID := localScopeID(targetInfo.Name, state)
					if err := checkRegionTreeWithinScope(
						regionTreeForExpr(targetType, s.Value, valRegion, types, state),
						scopeID,
						s.At,
						state,
					); err != nil {
						return err
					}
					bindRegionTreeFromExpr(targetResourceName, targetType, s.Value, valRegion, types, state)
				}
				state.bindRegion(targetResourceName, valRegion)
				bindBorrowedPtrAliasFromExpr(
					targetResourceName,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					borrowedParams,
				)
				retireIslandReplacementViewsV2(s, targetResourceName, targetType, types, state)
				if err := transferMemoryRawOwnerLocalV1(
					targetResourceName,
					targetType,
					s.Value,
					types,
					locals,
					state,
				); err != nil {
					return err
				}
				if err := bindResourceTreeFromExpr(
					targetResourceName,
					targetType,
					s.Value,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindOwnedRegionSliceOwnerFromExpr(
					targetResourceName,
					targetType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if !quarantinedOwnedSliceLocalField {
					if err := checkOwnedStringOptionalFieldRHSV10(
						targetResourceName, targetType, valType, s.Value, funcs, module, imports, state,
					); err != nil {
						return err
					}
					bindOwnedAllocationSliceFromExpr(
						targetResourceName,
						targetType,
						valType,
						s.Value,
						funcs,
						types,
						module,
						imports,
						state,
					)
				}
			}
			if err := consumeScopeDropLocal(s.Value, locals, types, state); err != nil {
				return err
			}
			if targetOwnershipPath != "" {
				if !clearConsumedReassignedHeapRootV2(targetOwnershipPath, targetType, types, state) {
					state.clearConsumedTree(targetOwnershipPath)
				}
				state.recordInoutReleaseWriteV1(targetOwnershipPath, types)
			}
			if err := consumeConsentTokenMoveSourcesV1(
				s.Value,
				targetType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.IfStmt:
			condType, _, err := checkExprWithEffects(
				s.Cond,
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
				return err
			}
			if !isConditionType(condType) {
				return fmt.Errorf("%s: condition must be bool or i32/u8", frontend.FormatPos(s.At))
			}
			condSecretTainted, err := exprSecretTainted(
				s.Cond,
				condType,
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
			condPrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Cond,
				condType,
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
			condPrivacyValue, err := exprPrivacyStaticValueV1(
				s.Cond,
				condType,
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
			scopeIDs := branchScopeInfo{thenID: regionNone, elseID: regionNone}
			if scoped, ok := state.ifScopes[s]; ok {
				scopeIDs = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			thenReachable := true
			elseReachable := true
			if lit, ok := s.Cond.(*frontend.BoolLitExpr); ok {
				thenReachable = lit.Value
				elseReachable = !lit.Value
			}
			state.regionVars = copyRegionVars(before)
			restoreFlow(state, beforeFlow)
			analysis.restoreSecretTaint(beforeTaint)
			if err := withActiveScope(state, scopeIDs.thenID, func() error {
				return analysis.withSecretControlSourcesV1(
					condSecretTainted,
					condPrivacySources,
					condPrivacyValue,
					func() error {
						return checkStmts(
							s.Then,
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
					})
			}); err != nil {
				return err
			}
			thenVars := copyRegionVars(state.regionVars)
			thenFlow := snapshotFlow(state)
			if !thenReachable {
				thenFlow.reachable = false
			}
			thenTaint := analysis.copySecretTaint()
			var elseVars map[string]int
			var elseFlow flowSnapshot
			var elseTaint map[string]bool
			if len(s.Else) > 0 {
				state.regionVars = copyRegionVars(before)
				restoreFlow(state, beforeFlow)
				analysis.restoreSecretTaint(beforeTaint)
				if err := withActiveScope(state, scopeIDs.elseID, func() error {
					return analysis.withSecretControlSourcesV1(
						condSecretTainted,
						condPrivacySources,
						condPrivacyValue,
						func() error {
							return checkStmts(
								s.Else,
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
						})
				}); err != nil {
					return err
				}
				elseVars = copyRegionVars(state.regionVars)
				elseFlow = snapshotFlow(state)
				if !elseReachable {
					elseFlow.reachable = false
				}
				elseTaint = analysis.copySecretTaint()
			} else {
				elseVars = before
				elseFlow = beforeFlow
				if !elseReachable {
					elseFlow.reachable = false
				}
				elseTaint = beforeTaint
			}
			mergeControlFlowWithLabels(
				state,
				analysis,
				thenVars,
				thenFlow,
				thenTaint,
				elseVars,
				elseFlow,
				elseTaint,
				"then",
				"else",
			)
			markUnknownRegions(state)
		case *frontend.IfLetStmt:
			valueType, valueRegion, err := checkExprWithEffects(
				s.Value,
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
				return err
			}
			valueSecretTainted, err := exprSecretTainted(
				s.Value,
				valueType,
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
			valuePrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				valueType,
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
			valuePrivacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				valueType,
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
			valueInfo, valueInfoOK := types[valueType]
			if s.Pattern == nil {
				if _, ok := optionalElemName(valueType); !ok {
					return fmt.Errorf(
						"%s: if let requires optional value, got '%s'",
						frontend.FormatPos(s.At),
						valueType,
					)
				}
			} else if !valueInfoOK || (valueInfo.Kind != TypeOptional && valueInfo.Kind != TypeEnum) {
				return fmt.Errorf(
					"%s: if let pattern requires optional or enum value, got '%s'",
					frontend.FormatPos(s.At),
					valueType,
				)
			} else if err := validateIfLetPattern(
				s.Pattern,
				valueType,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			); err != nil {
				return err
			}
			valueResourcePath := s.ValueLocal
			valueOwnershipPath := valueResourcePath
			if path, ok := resourcePathForExpr(s.Value); ok {
				valueOwnershipPath = path
			}
			if valueResourcePath != "" {
				if err := bindResourceTreeFromExpr(
					valueResourcePath,
					valueType,
					s.Value,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				bindRegionTreeFromExpr(valueResourcePath, valueType, s.Value, valueRegion, types, state)
				if err := bindOwnedRegionSliceOwnerFromExpr(
					valueResourcePath,
					valueType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			} else if path, ok := resourcePathForExpr(s.Value); ok {
				valueResourcePath = path
			}
			scopeIDs := branchScopeInfo{thenID: regionNone, elseID: regionNone}
			if scoped, ok := state.ifLetScopes[s]; ok {
				scopeIDs = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			analysis.setLocalSecretTaint(s.ValueLocal, valueSecretTainted)
			analysis.setLocalPrivacyParameterSourcesV1(s.ValueLocal, valuePrivacySources)
			analysis.setLocalPrivacyValueV1(s.ValueLocal, valuePrivacyValue)
			beforeTaint = mergeSecretTaintMaps(beforeTaint, analysis.copySecretTaint())
			state.regionVars = copyRegionVars(before)
			restoreFlow(state, beforeFlow)
			analysis.restoreSecretTaint(beforeTaint)
			if err := withActiveScope(state, scopeIDs.thenID, func() error {
				if err := bindPatternOwnershipAliases(
					s.Pattern,
					s.Name,
					valueOwnershipPath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternBorrowedPtrAliases(
					s.Pattern,
					s.Name,
					valueOwnershipPath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternResourceLocals(
					s.Pattern,
					s.Name,
					valueResourcePath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternOwnedRegionSliceLocals(
					s.Pattern,
					s.Name,
					valueResourcePath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				if err := bindPatternRegionLocals(
					s.Pattern,
					s.Name,
					valueResourcePath,
					valueType,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				bindPatternSecretTaintLocals(
					s.Pattern,
					s.Name,
					valueSecretTainted,
					valuePrivacySources,
					valuePrivacyValue,
					analysis,
				)
				defer state.finishSumPayloadIfLetV3(s,
					state.beginSumPayloadArmV3(s.Pattern, s.Name, valueOwnershipPath, valueType, types))
				return analysis.withSecretControlSourcesV1(
					valueSecretTainted,
					valuePrivacySources,
					valuePrivacyValue,
					func() error {
						return checkStmts(
							s.Then,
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
					})
			}); err != nil {
				return err
			}
			thenVars := copyRegionVars(state.regionVars)
			thenFlow := snapshotFlow(state)
			thenTaint := analysis.copySecretTaint()
			var elseVars map[string]int
			var elseFlow flowSnapshot
			var elseTaint map[string]bool
			if len(s.Else) > 0 {
				state.regionVars = copyRegionVars(before)
				restoreFlow(state, beforeFlow)
				analysis.restoreSecretTaint(beforeTaint)
				if err := withActiveScope(state, scopeIDs.elseID, func() error {
					return analysis.withSecretControlSourcesV1(
						valueSecretTainted,
						valuePrivacySources,
						valuePrivacyValue,
						func() error {
							return checkStmts(
								s.Else,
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
						})
				}); err != nil {
					return err
				}
				elseVars = copyRegionVars(state.regionVars)
				elseFlow = snapshotFlow(state)
				elseTaint = analysis.copySecretTaint()
			} else {
				elseVars = before
				elseFlow = beforeFlow
				elseTaint = beforeTaint
			}
			mergeControlFlowWithLabels(
				state,
				analysis,
				thenVars,
				thenFlow,
				thenTaint,
				elseVars,
				elseFlow,
				elseTaint,
				"then",
				"else",
			)
			markUnknownRegions(state)
		case *frontend.WhileStmt:
			condType, _, err := checkExprWithEffects(
				s.Cond,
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
				return err
			}
			if !isConditionType(condType) {
				return fmt.Errorf("%s: condition must be bool or i32/u8", frontend.FormatPos(s.At))
			}
			condSecretTainted, err := exprSecretTainted(
				s.Cond,
				condType,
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
			condPrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Cond,
				condType,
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
			condPrivacyValue, err := exprPrivacyStaticValueV1(
				s.Cond,
				condType,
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
			bodyScopeID := regionNone
			if scoped, ok := state.whileScopes[s]; ok {
				bodyScopeID = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			var loopFrame loopFlowFrame
			var bodyVars map[string]int
			var bodyFlow flowSnapshot
			var bodyTaint map[string]bool
			entryFlow := canonicalFlowStateFromSnapshot(state, before, beforeFlow)
			entryFlow.SecretTaint = cloneBoolMap(beforeTaint)
			loopCurrent := analysis.loopCurrentOwnerCandidateV1
			if loopCurrent != nil && loopCurrent.While != s {
				loopCurrent = nil
			}
			joinOptions := flowJoinOptions(state)
			entryResourceID, currentPhiID, lastBodyResourceID := 0, 0, 0
			unexpectedLoopMerge := false
			if loopCurrent != nil {
				entryIdentity, exact := loopCurrentLeafIdentityV1(
					entryFlow, loopCurrent.ResourceLeaf,
				)
				if !exact || entryIdentity.Unknown ||
					!loopCurrentNoRetiredResourceStateV1(entryFlow) {
					return ownershipDiagnosticf(s.At,
						"loop-current Island entry has an unproved resource alias or state")
				}
				entryResourceID = entryIdentity.ID
				currentPhiID = state.allocateResourceID()
				joinOptions.AllocateResourceID = func(merge semanticsflow.ResourceMerge) int {
					if merge.LeftID != entryResourceID ||
						merge.RightID != lastBodyResourceID ||
						merge.Left.Unknown || merge.Right.Unknown ||
						currentPhiID == entryResourceID {
						unexpectedLoopMerge = true
						return state.allocateResourceID()
					}
					return currentPhiID
				}
			}
			converged, _, err := semanticsflow.FixedPointLoop(
				entryFlow,
				func(header semanticsflow.FlowState) (semanticsflow.FlowState, error) {
					if loopCurrent != nil {
						identity, exact := loopCurrentLeafIdentityV1(
							header, loopCurrent.ResourceLeaf,
						)
						if !exact || !loopCurrentNoRetiredResourceStateV1(header) ||
							identity.ID != entryResourceID && identity.ID != currentPhiID ||
							identity.ID == entryResourceID && identity.Unknown ||
							identity.ID == currentPhiID && !identity.Unknown {
							return semanticsflow.FlowState{}, ownershipDiagnosticf(s.At,
								"loop-current Island header has an unproved current generation")
						}
					}
					restoreCanonicalFlowState(state, header)
					analysis.restoreSecretTaint(header.SecretTaint)
					state.loopDepth++
					pushLoopFlowFrame(state)
					if err := withActiveScope(state, bodyScopeID, func() error {
						return analysis.withSecretControlSourcesV1(
							condSecretTainted,
							condPrivacySources,
							condPrivacyValue,
							func() error {
								return checkStmts(
									s.Body,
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
							})
					}); err != nil {
						popLoopFlowFrame(state)
						state.loopDepth--
						return semanticsflow.FlowState{}, err
					}
					if loopCurrent != nil {
						if !checkedLoopCurrentConstructorsV1(*loopCurrent, types) {
							popLoopFlowFrame(state)
							state.loopDepth--
							return semanticsflow.FlowState{}, ownershipDiagnosticf(s.At,
								"loop-current Island constructors lack checked type and leaf origins")
						}
					}
					loopFrame = popLoopFlowFrame(state)
					state.loopDepth--
					clearInactiveLocalFlowExits(state, loopFrame.continues)
					clearInactiveLocalFlowExits(state, loopFrame.breaks)
					bodyVars = copyRegionVars(state.regionVars)
					bodyFlow = snapshotFlow(state)
					bodyTaint = analysis.copySecretTaint()
					backEdges := []loopFlowExit{}
					if bodyFlow.reachable {
						backEdges = append(
							backEdges,
							loopFlowExit{
								label: "body",
								vars:  bodyVars,
								flow:  bodyFlow,
								taint: bodyTaint,
							},
						)
					}
					backEdges = append(backEdges, loopFrame.continues...)
					bodyExit := canonicalLoopFlowExits(state, backEdges)
					if loopCurrent != nil {
						identity, exact := loopCurrentLeafIdentityV1(
							bodyExit, loopCurrent.ResourceLeaf,
						)
						if !exact || identity.Unknown ||
							identity.ID == entryResourceID || identity.ID == currentPhiID ||
							!loopCurrentNoRetiredResourceStateV1(bodyExit) ||
							len(loopFrame.breaks) != 0 || len(loopFrame.continues) != 0 ||
							!bodyFlow.reachable {
							return semanticsflow.FlowState{}, ownershipDiagnosticf(s.At,
								"loop-current Island backedge lacks one fresh unaliased generation")
						}
						lastBodyResourceID = identity.ID
					}
					return bodyExit, nil
				},
				checkedIslandLoopOptionsV2(loopCurrent, s, entryFlow, joinOptions, locals, types, state),
			)
			if unexpectedLoopMerge {
				return ownershipDiagnosticf(s.At,
					"loop-current Island fixed point merged a foreign resource")
			}
			if err != nil {
				if errors.Is(err, semanticsflow.ErrFlowFixedPointNonConvergence) {
					return fmt.Errorf("%s: flow fixed point did not converge", frontend.FormatPos(s.At))
				}
				return err
			}
			restoreCanonicalFlowState(state, converged)
			analysis.restoreSecretTaint(converged.SecretTaint)
			exits := []loopFlowExit{{
				label: "loop",
				vars:  copyRegionVars(state.regionVars),
				flow:  snapshotFlow(state),
				taint: cloneBoolMap(converged.SecretTaint),
			}}
			exits = append(exits, loopFrame.breaks...)
			mergeLoopFlowExits(state, analysis, exits)
			markUnknownRegions(state)
		case *frontend.ForRangeStmt:
			if s.Iterable != nil {
				if !state.canonicalAggregateReleaseV1 ||
					!ownedAllocationSliceExprHasAuthority(s.Iterable, funcs, module, imports, state) {
					if err := rejectUnboundOwnedAllocationSliceRvalue(
						s.Iterable, funcs, module, imports, state,
					); err != nil {
						return err
					}
				}
				iterType, _, err := checkExprWithEffects(
					s.Iterable,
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
					return err
				}
				elemType, err := collectionElementType(iterType, types)
				if err != nil {
					return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
				}
				if loopInfo, ok := locals[s.Name]; ok && loopInfo.TypeName != elemType {
					return fmt.Errorf(("%s: for collection element type mismatch: local '%s' is %s, " +
						"iterable yields %s"), frontend.FormatPos(s.At), s.Name, loopInfo.TypeName, elemType)
				}
			} else {
				startType, _, err := checkExprWithEffects(
					s.Start,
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
					return err
				}
				endType, _, err := checkExprWithEffects(
					s.End,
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
					return err
				}
				if !isInt32Like(startType) || !isInt32Like(endType) {
					return fmt.Errorf("%s: for range bounds must be i32/u8", frontend.FormatPos(s.At))
				}
			}
			bodyScopeID := regionNone
			if scoped, ok := state.forScopes[s]; ok {
				bodyScopeID = scoped
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			var loopFrame loopFlowFrame
			var bodyVars map[string]int
			var bodyFlow flowSnapshot
			var bodyTaint map[string]bool
			entryFlow := canonicalFlowStateFromSnapshot(state, before, beforeFlow)
			entryFlow.SecretTaint = cloneBoolMap(beforeTaint)
			converged, _, err := semanticsflow.FixedPointLoop(
				entryFlow,
				func(header semanticsflow.FlowState) (semanticsflow.FlowState, error) {
					restoreCanonicalFlowState(state, header)
					analysis.restoreSecretTaint(header.SecretTaint)
					state.loopDepth++
					pushLoopFlowFrame(state)
					if err := withActiveScope(state, bodyScopeID, func() error {
						return checkStmts(
							s.Body,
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
					}); err != nil {
						popLoopFlowFrame(state)
						state.loopDepth--
						return semanticsflow.FlowState{}, err
					}
					loopFrame = popLoopFlowFrame(state)
					state.loopDepth--
					clearInactiveLocalFlowExits(state, loopFrame.continues)
					clearInactiveLocalFlowExits(state, loopFrame.breaks)
					bodyVars = copyRegionVars(state.regionVars)
					bodyFlow = snapshotFlow(state)
					bodyTaint = analysis.copySecretTaint()
					backEdges := []loopFlowExit{}
					if bodyFlow.reachable {
						backEdges = append(
							backEdges,
							loopFlowExit{
								label: "body",
								vars:  bodyVars,
								flow:  bodyFlow,
								taint: bodyTaint,
							},
						)
					}
					backEdges = append(backEdges, loopFrame.continues...)
					return canonicalLoopFlowExits(state, backEdges), nil
				},
				semanticsflow.LoopOptions{
					MaxIterations: 32,
					JoinOptions:   flowJoinOptions(state),
				},
			)
			if err != nil {
				if errors.Is(err, semanticsflow.ErrFlowFixedPointNonConvergence) {
					return fmt.Errorf("%s: flow fixed point did not converge", frontend.FormatPos(s.At))
				}
				return err
			}
			restoreCanonicalFlowState(state, converged)
			analysis.restoreSecretTaint(converged.SecretTaint)
			exits := []loopFlowExit{{
				label: "loop",
				vars:  copyRegionVars(state.regionVars),
				flow:  snapshotFlow(state),
				taint: cloneBoolMap(converged.SecretTaint),
			}}
			exits = append(exits, loopFrame.breaks...)
			mergeLoopFlowExits(state, analysis, exits)
			markUnknownRegions(state)
		case *frontend.MatchStmt:
			scrutType, scrutRegion, err := checkExprWithEffects(
				s.Value,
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
				return err
			}
			scrutSecretTainted, err := exprSecretTainted(
				s.Value,
				scrutType,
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
			scrutPrivacySources, err := exprPrivacyParameterSourcesV1(
				s.Value,
				scrutType,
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
			scrutPrivacyValue, err := exprPrivacyStaticValueV1(
				s.Value,
				scrutType,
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
			scrutInfo, scrutInfoOK := types[scrutType]
			if !matchValueTypeAllowed(scrutType, types) {
				return fmt.Errorf("%s: match value must be enum or i32/u8", frontend.FormatPos(s.At))
			}
			scrutineeResourcePath := s.ScrutineeLocal
			scrutineeOwnershipPath := scrutineeResourcePath
			if path, ok := resourcePathForExpr(s.Value); ok {
				scrutineeOwnershipPath = path
			}
			if scrutineeResourcePath != "" {
				if err := bindResourceTreeFromExpr(
					scrutineeResourcePath,
					scrutType,
					s.Value,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
				bindRegionTreeFromExpr(scrutineeResourcePath, scrutType, s.Value, scrutRegion, types, state)
				if err := bindOwnedRegionSliceOwnerFromExpr(
					scrutineeResourcePath,
					scrutType,
					s.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			} else if path, ok := resourcePathForExpr(s.Value); ok {
				scrutineeResourcePath = path
			}
			seenDefault := false
			seenPatterns := map[string]frontend.Position{}
			scrutineeFunctionPayloads, err := enumPayloadFunctionValuesForMatchExpr(
				s.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				scrutType,
			)
			if err != nil {
				return err
			}
			before := copyRegionVars(state.regionVars)
			beforeFlow := snapshotFlow(state)
			beforeTaint := analysis.copySecretTaint()
			analysis.setLocalSecretTaint(s.ScrutineeLocal, scrutSecretTainted)
			analysis.setLocalPrivacyParameterSourcesV1(
				s.ScrutineeLocal,
				scrutPrivacySources,
			)
			analysis.setLocalPrivacyValueV1(s.ScrutineeLocal, scrutPrivacyValue)
			beforeTaint = mergeSecretTaintMaps(beforeTaint, analysis.copySecretTaint())
			merged := copyRegionVars(before)
			mergedFlow := beforeFlow
			mergedTaint := beforeTaint
			labels := []string{"fallthrough"}
			caseScopes := state.matchCaseScopes[s]
			for i, c := range s.Cases {
				if seenDefault {
					return fmt.Errorf("%s: match default must be last", frontend.FormatPos(c.At))
				}
				if c.Default {
					seenDefault = true
				} else if frontend.RichPattern(c.Pattern) {
					if _, err := richPatternBindings(c.Pattern, scrutType, types, module, imports); err != nil {
						return err
					}
				} else {
					patType := ""
					if some, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
						if !scrutInfoOK || scrutInfo.Kind != TypeOptional {
							return fmt.Errorf(
								"%s: some pattern requires optional match value",
								frontend.FormatPos(some.At),
							)
						}
						patType = optionalSomePatternType
					} else if enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr); ok {
						caseType, caseInfo, found, err := resolveEnumCasePattern(enumPat, types, module, imports)
						if err != nil {
							return err
						}
						if !found {
							return fmt.Errorf(
								"%s: unknown enum pattern '%s.%s'",
								frontend.FormatPos(enumPat.At),
								enumPat.TypeName,
								enumPat.CaseName,
							)
						}
						if err := validateEnumCasePatternPayload(enumPat, caseType, caseInfo, module); err != nil {
							return err
						}
						patType = caseType
					} else {
						var err error
						patType, _, err = checkExprWithEffects(
							c.Pattern,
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
							return err
						}
					}
					if scrutInfoOK &&
						scrutInfo.Kind ==
							TypeOptional &&
						patType !=
							"none" &&
						patType !=
							optionalSomePatternType {
						return fmt.Errorf(("%s: optional match supports only 'none', 'some(name)', and " +
							"'_' patterns"), frontend.FormatPos(c.At))
					}
					if !matchPatternCompatible(scrutType, patType, types) {
						return fmt.Errorf(
							"%s: match pattern type mismatch: expected '%s', got '%s'",
							frontend.FormatPos(c.At),
							scrutType,
							patType,
						)
					}
					if c.Guard == nil {
						if key := matchPatternKey(c.Pattern, patType); key != "" {
							if first, exists := seenPatterns[key]; exists {
								return fmt.Errorf(
									"%s: duplicate match pattern (first at %s)",
									frontend.FormatPos(c.At),
									frontend.FormatPos(first),
								)
							}
							seenPatterns[key] = c.At
						}
					}
				}
				state.regionVars = copyRegionVars(before)
				restoreFlow(state, beforeFlow)
				analysis.restoreSecretTaint(beforeTaint)
				caseScopeID := regionNone
				if i < len(caseScopes) {
					caseScopeID = caseScopes[i]
				}
				if err := withActiveScope(state, caseScopeID, func() error {
					if err := bindEnumPatternFunctionPayloadLocals(
						c.Pattern,
						scrutineeFunctionPayloads,
						locals,
						types,
						module,
						imports,
					); err != nil {
						return err
					}
					if err := bindPatternOwnershipAliases(
						c.Pattern,
						"",
						scrutineeOwnershipPath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					defer state.finishSumPayloadMatchV3(&s.Cases[i],
						state.beginSumPayloadArmV3(c.Pattern, "", scrutineeOwnershipPath, scrutType, types))
					if err := bindPatternBorrowedPtrAliases(
						c.Pattern,
						"",
						scrutineeOwnershipPath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if err := bindPatternResourceLocals(
						c.Pattern,
						"",
						scrutineeResourcePath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if err := bindPatternOwnedRegionSliceLocals(
						c.Pattern,
						"",
						scrutineeResourcePath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					if err := bindPatternRegionLocals(
						c.Pattern,
						"",
						scrutineeResourcePath,
						scrutType,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
					bindPatternSecretTaintLocals(
						c.Pattern,
						"",
						scrutSecretTainted,
						scrutPrivacySources,
						scrutPrivacyValue,
						analysis,
					)
					caseControlSecretTainted := scrutSecretTainted
					caseControlPrivacySources := clonePrivacyParameterSourceSetV1(
						scrutPrivacySources,
					)
					caseControlPrivacyValue := scrutPrivacyValue
					if c.Guard != nil {
						guardType, _, err := checkExprWithEffects(
							c.Guard,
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
							return err
						}
						if guardType != "bool" {
							return fmt.Errorf("%s: match guard must be Bool", frontend.FormatPos(c.Guard.Pos()))
						}
						guardSecretTainted, err := exprSecretTainted(
							c.Guard,
							guardType,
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
						guardPrivacySources, err := exprPrivacyParameterSourcesV1(
							c.Guard,
							guardType,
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
						guardPrivacyValue, err := exprPrivacyStaticValueV1(
							c.Guard,
							guardType,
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
						caseControlSecretTainted = caseControlSecretTainted || guardSecretTainted
						caseControlPrivacySources = mergePrivacyParameterSourceSetsV1(
							caseControlPrivacySources,
							guardPrivacySources,
						)
						caseControlPrivacyValue, err = joinPrivacyStaticValuesV1(
							caseControlPrivacyValue,
							guardPrivacyValue,
						)
						if err != nil {
							return err
						}
					}
					return analysis.withSecretControlSourcesV1(
						caseControlSecretTainted,
						caseControlPrivacySources,
						caseControlPrivacyValue,
						func() error {
							return checkStmts(
								c.Body,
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
						})
				}); err != nil {
					return err
				}
				caseVars := copyRegionVars(state.regionVars)
				caseFlow := snapshotFlow(state)
				caseTaint := analysis.copySecretTaint()
				mergeControlFlowWithLabels(
					state,
					analysis,
					merged,
					mergedFlow,
					mergedTaint,
					caseVars,
					caseFlow,
					caseTaint,
					strings.Join(labels, "/"),
					fmt.Sprintf("case %d", i+1),
				)
				merged = copyRegionVars(state.regionVars)
				mergedFlow = snapshotFlow(state)
				mergedTaint = analysis.copySecretTaint()
				labels = append(labels, fmt.Sprintf("case %d", i+1))
			}
			if seenDefault {
				state.regionVars = merged
				restoreFlow(state, mergedFlow)
				analysis.restoreSecretTaint(mergedTaint)
			} else {
				mergeControlFlowWithLabels(
					state,
					analysis,
					before,
					beforeFlow,
					beforeTaint,
					merged,
					mergedFlow,
					mergedTaint,
					"before",
					"cases",
				)
			}
			markUnknownRegions(state)
		case *frontend.UnsafeStmt:
			scopeID := regionNone
			if scoped, ok := state.unsafeScopes[s]; ok {
				scopeID = scoped
			}
			state.enterUnsafe()
			if err := withActiveScope(state, scopeID, func() error {
				return checkStmts(
					s.Body,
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
			}); err != nil {
				state.exitUnsafe()
				return err
			}
			state.exitUnsafe()
		case *frontend.ExprStmt:
			if err := rejectUnboundMemoryRawRvalueV1(
				s.Expr,
				funcs,
				module,
				imports,
			); err != nil {
				return err
			}
			if err := rejectUnboundOwnedAllocationSliceRvalue(
				s.Expr,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := rejectDroppedOwnedStringAggregateResultV7(
				s.Expr,
				funcs,
				types,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			tname, _, err := checkExprWithEffects(
				s.Expr,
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
				return err
			}
			if _, err := exprSecretTainted(
				s.Expr,
				tname,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				analysis,
			); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%s: unsupported statement", frontend.FormatPos(s.Pos()))
		}
		if err := state.checkPendingDeferCaptures(stmt.Pos()); err != nil {
			return err
		}
		if !state.reachable {
			return nil
		}
	}
	return nil
}
