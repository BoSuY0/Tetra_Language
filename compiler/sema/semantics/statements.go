package semantics

import (
	"errors"
	"fmt"
	frontend "tetra_language/compiler/frontend/syntax"
	semanticsflow "tetra_language/compiler/sema/semantics/flow"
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
		if analysis != nil {
			analysis.secretBinding, analysis.secretPrint, analysis.secretRead = nil, nil, nil
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if !s.Mutable {
					analysis.secretBinding = s.Value
				}
			case *frontend.PrintStmt:
				analysis.secretPrint = s.Value
			case *frontend.DropStmt:
				analysis.secretRead = s.Value
			}
		}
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
			if typeUsesSecret(tname, types) {
				return privacyDiagnosticf(s.At, "cannot print a secret; use declassify(value, token)")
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
			if effects != nil && s.Value != nil {
				if bounds := funcs[effects.funcName].ReturnWhere; len(bounds) != 0 {
					err := ProveWhere(s.Value, "result", returnType, bounds, locals, funcs, types)
					if err != nil {
						return err
					}
				}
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
			if err := checkLetStmt(
				analysis,
				borrowedParams,
				effects,
				funcs,
				globals,
				imports,
				locals,
				module,
				s,
				state,
				types,
			); err != nil {
				return err
			}
			if len(s.Type.Where) != 0 {
				if s.Mutable {
					return fmt.Errorf("%s: use let for a refined binding", frontend.FormatPos(s.At))
				}
				local := locals[s.Name]
				err := ProveWhere(s.Value, s.Name, local.TypeName, s.Type.Where, locals, funcs, types)
				if err != nil {
					return err
				}
				local.Where = s.Type.Where
				locals[s.Name] = local
			} else if n, ok := s.Value.(*frontend.NumberExpr); ok && !s.Mutable &&
				effects != nil && effects.checkRanges {
				local := locals[s.Name]
				local.Where = []frontend.IntegerBound{{Op: "==", Magnitude: n.Literal.MagnitudeU64}}
				locals[s.Name] = local
			}
		case *frontend.AssignStmt:
			skipPending, err := checkAssignStmt(
				analysis,
				borrowedParams,
				effects,
				funcs,
				globals,
				imports,
				inoutParams,
				locals,
				module,
				s,
				state,
				types,
			)
			if err != nil {
				return err
			}
			if skipPending {
				continue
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
				if effects != nil && effects.checkRanges {
					defer RefineBranch(s.Cond, true, locals)()
				}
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
					if effects != nil && effects.checkRanges {
						defer RefineBranch(s.Cond, false, locals)()
					}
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
				elemType := "i32"
				if iterType != frontend.IntRangeType {
					elemType, err = collectionElementType(iterType, types)
					if err != nil {
						return fmt.Errorf("%s: %v", frontend.FormatPos(s.At), err)
					}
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
			if err := checkMatchStmt(
				analysis,
				borrowedParams,
				effects,
				funcs,
				globals,
				imports,
				inoutParams,
				locals,
				module,
				returnType,
				s,
				state,
				types,
			); err != nil {
				return err
			}
		case *frontend.UnsafeStmt:
			if err := effects.requireForeign(s.Pos(), "unsafe"); err != nil {
				return err
			}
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
