package semantics

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/module"
	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/runtime/runtimeabi"
	semanticsflow "tetra_language/compiler/sema/semantics/flow"
	semanticsmodel "tetra_language/compiler/sema/semantics/model"
)

func checkWorldFunctionBodies(
	scopes map[string]*module.Capsule,
	actorStateDescriptorsByMethod map[string]*ActorStateDescriptorV1,
	actorStateFieldsByMethod map[string]map[string]ActorStateField,
	aggregateDropOwnersByFunc map[string]map[*frontend.DropStmt][]string,
	borrowArgTemporariesByFuncV2 map[string]map[frontend.Expr]BorrowArgTemporaryV2,
	buildType func(name string) (*TypeInfo, error),
	cOperationsByFunc map[string]map[*frontend.CallExpr]COperation,
	capsulePermissionsByModule map[string]map[string]struct{},
	checked *CheckedProgram,
	collectionFieldScope collectionFieldScopeV1,
	consumeArgTemporariesByFuncV2 map[string]map[frontend.Expr]ConsumeArgTemporaryV2,
	err error,
	exportPrivacyOrder exportPrivacyCallABIOrderV1,
	futureWaitTypesByFunc map[string]map[*frontend.AwaitExpr]string,
	inoutOwnedSlicesByFuncV2 map[string]map[int]bool,
	instantiatedEnumCollectionSingletonsV12 map[string]*instantiatedEnumCollectionSingletonV12,
	interfaceContracts map[string]semanticInterfaceContractSet,
	islandCollectionStoresByFuncV12 map[string]map[*frontend.AssignStmt]bool,
	islandCollectionTakesByFuncV12 map[string]map[*frontend.IndexExpr]bool,
	opt CheckOptions,
	sendTypedOwnedByFuncV2 map[string]semanticsmodel.SendTypedOwnedCallsV2,
	stringConcatExprsByFuncV12 map[string]map[*frontend.BinaryExpr]bool,
	sumPayloadFactsByFuncV3 map[string]*sumPayloadMoveFactsV3,
	types map[string]*TypeInfo,
	world *module.World,
) (*CheckedProgram, error) {
	if len(checked.FuncSigs) == 0 {
		return nil, fmt.Errorf("no functions found")
	}
	for name, cached := range opt.CachedFuncSigs {
		if _, ok := opt.CachedFunctions[name]; ok {
			checked.FuncSigs[name] = cached
		}
	}
	if err := bindInitialFunctionPrivacySummariesV1(checked.FuncSigs); err != nil {
		return nil, err
	}

	analysisFiles := worldFilesImportsFirst(world)
	checkRanges := false
	for _, f := range analysisFiles {
		for _, alias := range f.TypeAliases {
			checkRanges = checkRanges || len(alias.Type.Where) > 0
		}
	}
	for _, sig := range checked.FuncSigs {
		if len(sig.ParamWhere) > 0 || len(sig.ReturnWhere) > 0 {
			checkRanges = true
			break
		}
	}
	// Every convergence check below digests each function's contract again. One
	// memo for the whole check computes a digest only for a signature that
	// differs from the last one digested under that name, and the digests of
	// the builtins come from the earlier checks of this process.
	builtinContractDigests, _ := builtinFuncSigShares()
	contractDigests := semanticsmodel.NewFunctionContractDigestMemoSharing(
		builtinContractDigests,
	)
	interproceduralPlan, interproceduralFuncs, err := buildSemanticInterproceduralPlan(
		world,
		analysisFiles,
		checked.FuncSigs,
		types,
		checked.GlobalsByModule,
		opt.CachedFunctions,
		contractDigests,
	)
	if err != nil {
		return nil, err
	}
	collectionFieldCandidate := ""
	if len(collectionFieldScope.structs) != 0 {
		collectionFieldCandidate = collectionFieldReturnCandidateV1(
			world.EntryModule, interproceduralFuncs, checked.FuncSigs, types,
			collectionFieldScope,
		)
	}
	if err := seedOwnedAllocationSliceReturnGreatestFixedPoint(
		checked.FuncSigs,
		types,
		interproceduralFuncs,
		opt.CanonicalAggregateReleaseV1,
	); err != nil {
		return nil, err
	}
	seedGlobalOwnedWritebackFactsV10(world, opt, checked)
	if err := seedAggregateConsumeSinkParamFixedPointV1(
		checked.FuncSigs,
		types,
		interproceduralFuncs,
		opt.CanonicalAggregateReleaseV1,
	); err != nil {
		return nil, err
	}
	callSnapshots := make(map[string]map[*frontend.CallExpr]semanticCallSnapshotV1)
	for name, context := range interproceduralFuncs {
		if context.fn != nil && !context.interfaceModule {
			callSnapshots[name] = captureSemanticCallSnapshotsV1(context.fn.Body)
		}
	}
	functionReturnSecretTaint := make(map[string]bool)
	functionParamSecretTaint := make(map[string]map[string]bool)
	interproceduralNames := make([]string, 0, len(interproceduralFuncs))
	for _, scc := range interproceduralPlan.SCCs {
		interproceduralNames = append(interproceduralNames, scc...)
	}
	sort.Strings(interproceduralNames)
	maxGlobalTaintIterations := len(interproceduralPlan.SCCs) + 1
	if maxGlobalTaintIterations < 1 {
		maxGlobalTaintIterations = 1
	}
	globalTaintConverged := false
	for globalIter := 0; globalIter < maxGlobalTaintIterations; globalIter++ {
		beforeGlobalDigests, err := semanticInterproceduralDigestVector(
			interproceduralNames,
			checked.FuncSigs,
			contractDigests,
		)
		if err != nil {
			return nil, err
		}
		beforeGlobalSideDigest := semanticInterproceduralSideDigest(
			functionReturnSecretTaint,
			functionParamSecretTaint,
		)
		for _, scc := range interproceduralPlan.SCCs {
			if err := opt.cancellation(); err != nil {
				return nil, err
			}
			for iter := 0; iter < semanticsflow.MaxInterproceduralSCCIterations; iter++ {
				beforeDigests, err := semanticInterproceduralDigestVector(
					scc,
					checked.FuncSigs,
					contractDigests,
				)
				if err != nil {
					return nil, err
				}
				beforeSideDigest := semanticInterproceduralSideDigest(
					functionReturnSecretTaint,
					functionParamSecretTaint,
				)
				for _, fullName := range scc {
					ctx, ok := interproceduralFuncs[fullName]
					if !ok {
						continue
					}
					fn := ctx.fn
					restoreSemanticCallSnapshotsV1(callSnapshots[fullName])
					module := ctx.module
					interfaceModule := ctx.interfaceModule
					imports := ctx.imports
					globals := ctx.globals
					if interfaceModule {
						if interfaceContracts[module].hasBlock {
							continue
						}
						sig := checked.FuncSigs[fullName]
						updated, err := applyInterfaceFunctionReturnMetadata(
							&sig,
							fn,
							globals,
							checked.FuncSigs,
							types,
							module,
							imports,
						)
						if err != nil {
							return nil, err
						}
						if updated {
							checked.FuncSigs[fullName] = sig
						}
						continue
					}
					if len(fn.TypeParams) > 0 {
						continue
					}
					if fn.SurfaceTextIntrinsic != "" || fn.Extern != "" {
						continue
					}
					if len(fn.Body) == 0 {
						return nil, fmt.Errorf("function '%s' must have a body", fullName)
					}

					locals := make(map[string]LocalInfo)
					scopeInfo := newScopeInfo()
					scopeInfo.returnType = checked.FuncSigs[fullName].ReturnType
					scopeInfo.throwType = checked.FuncSigs[fullName].ThrowsType
					slotIndex := 0
					for _, param := range fn.Params {
						if _, exists := locals[param.Name]; exists {
							return nil, fmt.Errorf(
								"%s: duplicate local '%s'",
								frontend.FormatPos(param.At),
								param.Name,
							)
						}
						paramTypeName, err := resolveTypeName(&param.Type, module, imports)
						if err != nil {
							return nil, err
						}
						param.Type.Name = paramTypeName
						info, err := buildType(paramTypeName)
						if err != nil {
							return nil, err
						}
						functionTypeValue := param.Type.Kind == frontend.TypeRefFunction
						functionParamTypes := []string(nil)
						functionParamOwnership := []string(nil)
						functionReturnType := ""
						functionReturnOwnership := ""
						functionThrowsType := ""
						functionEffects := []string(nil)
						if functionTypeValue {
							functionParamTypes,
								functionReturnType,
								functionEffects,
								err = functionTypeRefSignatureAndEffects(

								param.Type,

								module,

								imports,
							)
							if err != nil {
								return nil, err
							}
							functionParamOwnership = functionTypeRefParamOwnership(
								param.Type,
							)
							functionReturnOwnership = functionTypeRefReturnOwnership(
								param.Type,
							)
							functionThrowsType, err = functionTypeRefThrowsType(
								param.Type,
								module,
								imports,
							)
							if err != nil {
								return nil, err
							}
						}
						locals[param.Name] = LocalInfo{
							Where:             param.Type.Where,
							Base:              slotIndex,
							SlotCount:         info.SlotCount,
							TypeName:          paramTypeName,
							Mutable:           param.Ownership == "inout",
							FunctionTypeValue: functionTypeValue,
							FunctionParamName: functionParamNameForParam(
								param.Name,
								functionTypeValue,
							),
							FunctionParamTypes:      functionParamTypes,
							FunctionParamOwnership:  functionParamOwnership,
							FunctionReturnType:      functionReturnType,
							FunctionReturnOwnership: functionReturnOwnership,
							FunctionThrowsType:      functionThrowsType,
							FunctionEffects:         functionEffects,
							FunctionFields: functionFieldsForStructParameter(
								param.Name,
								paramTypeName,
								types,
							),
							EnumPayloadFunctions: enumPayloadFunctionsForEnumParameter(
								param.Name,
								paramTypeName,
								types,
							),
							EnumPayloadFields: enumPayloadFieldsForStructParameter(
								param.Name,
								paramTypeName,
								types,
							),
						}
						scopeInfo.localScopes[param.Name] = regionNone
						slotIndex += info.SlotCount
					}
					if fields, ok := actorStateFieldsByMethod[fullName]; ok {
						if err := injectActorStateLocals(fields, locals, scopeInfo); err != nil {
							return nil, err
						}
					}
					if err := prepareCollectionOptionalLocalTypesV4(
						fn, types, module, imports, opt, scopeInfo,
					); err != nil {
						return nil, err
					}
					if err := collectLocals(
						fn.Body,
						locals,
						&slotIndex,
						checked.FuncSigs,
						types,
						module,
						imports,
						scopeInfo,
						globals,
					); err != nil {
						return nil, err
					}
					if err := validateMemoryRawAsyncLocalsV1(
						fn.Pos,
						fullName,
						checked.FuncSigs[fullName],
						locals,
						types,
					); err != nil {
						return nil, err
					}
					if err := validateConsentTokenAsyncLocalsV1(
						fn.Pos,
						fullName,
						checked.FuncSigs[fullName],
						locals,
						types,
					); err != nil {
						return nil, err
					}
					if !stmtListEndsWithReturnTyped(
						fn.Body,
						locals,
						globals,
						checked.FuncSigs,
						types,
						module,
						imports,
					) {
						if checked.FuncSigs[fullName].ReturnType == "void" {
							fn.Body = append(fn.Body, &frontend.ReturnStmt{
								At: fn.Pos, Value: &frontend.UnitExpr{At: fn.Pos},
							})
						} else {
							if err := reportStmtListMatchPayloadDiagnostics(fn.Body, module); err != nil {
								return nil, err
							}
							return nil, fmt.Errorf(
								"function '%s' must end with return",
								fullName,
							)
						}
					}
					if err := reportStmtListMatchPayloadDiagnostics(fn.Body, module); err != nil {
						return nil, err
					}
					state := newRegionState(scopeInfo)
					state.canonicalAggregateReleaseV1 = opt.CanonicalAggregateReleaseV1
					state.explicitMemoryRuntimeV2 = opt.CanonicalAggregateReleaseV1 &&
						opt.ExplicitMemoryRuntimeV2
					state.instantiatedEnumCollectionSingletonsV12 =
						instantiatedEnumCollectionSingletonsV12
					state.inoutReleaseParams = fn.Params
					state.borrowArgFactsV2 = newBorrowArgFactsV2(fn, state.explicitMemoryRuntimeV2)
					if fields, ok := actorStateFieldsByMethod[fullName]; ok {
						state.actorStateFields = fields
					}
					initParamRegions(fn.Params, state, types)
					sig := checked.FuncSigs[fullName]
					state.ownedSliceAlternativeReturnV12 = newOwnedSliceAlternativeReturnV12(
						fn,
						sig,
						state.explicitMemoryRuntimeV2,
					)
					initOwnedAllocationSliceParams(fn.Params, state, types)
					state.ownedStringRecursionV16 = newOwnedStringRecursionV16(
						fn, fullName, sig, state.explicitMemoryRuntimeV2,
					)
					state.ownedStringMatchLetV16 = state.explicitMemoryRuntimeV2 &&
						ownedStringMatchLetResultV17(sig, types)
					inoutOwnedSlicesByFuncV2[fullName], err = checkProcessRootInoutReassignV10(
						fn, sig, checked.FuncSigs, types, module, imports, state, opt, locals)
					if err != nil {
						return nil, err
					}
					state.throwType = sig.ThrowsType
					state.async = sig.Async
					effects := newEffectContext(
						fullName,
						sig.Effects,
						fn.Uses,
						strings.HasPrefix(module, "__"),
					)
					effects.capsulePerms = capsulePermissionsByModule[module]
					effects.capsule = scopes[module]
					effects.checkRanges = checkRanges
					borrowedParams := make(map[string]struct{})
					inoutParams := make(map[string]struct{})
					for _, param := range fn.Params {
						if param.Ownership == "borrow" {
							borrowedParams[param.Name] = struct{}{}
						} else if param.Ownership == "inout" {
							inoutParams[param.Name] = struct{}{}
						}
					}
					policy, err := parseFunctionClausePolicy(fn)
					if err != nil {
						return nil, err
					}
					analysis := newFunctionAnalysisState(
						fn,
						policy,
						fullName,
						functionReturnSecretTaint,
						functionParamSecretTaint,
						types,
					)
					// This is a source-shape candidate, not release admission. The
					// checked loop body and predecessor-indexed PLIR row still have
					// independent obligations after this semantic fixed point.
					if opt.CanonicalAggregateReleaseV1 {
						// The literal loop still needs the predecessor and physical proofs.
						candidate, found := precheckedLoopCurrentOwnerCandidateV1(
							CheckedFunc{
								CanonicalAggregateReleaseV1: true,
								ExplicitMemoryRuntimeV2:     opt.ExplicitMemoryRuntimeV2,
								Decl:                        fn, Module: module, Imports: imports,
								ReturnType: sig.ReturnType, ThrowsType: sig.ThrowsType,
								Async: sig.Async,
							}, types,
						)
						if found {
							analysis.loopCurrentOwnerCandidateV1 = &candidate
						}
					}
					if err := rejectOwnedSliceBranchAggregateEscapeV2(
						fn, sig, types, module, imports, state,
					); err != nil {
						return nil, err
					}
					if err := rejectOwnedSliceTryLiteralV2(
						fn, checked.FuncSigs, types, module, imports, state,
					); err != nil {
						return nil, err
					}
					managedResult, managedResultRoot := managedBackingConstructorCandidate(
						fn, sig, checked.FuncSigs, types, locals, module, imports,
						state.explicitMemoryRuntimeV2,
					)
					if err := validateAggregateCollectionBoundaryV1(
						fn,
						sig,
						types,
						module,
						state,
						fullName == collectionFieldCandidate || managedResultRoot != "",
					); err != nil {
						return nil, err
					}
					if err := prepareIslandCollectionTransportV12(
						fn, locals, types, state,
					); err != nil {
						return nil, err
					}
					if err := validateCollectionOwnershipV1(
						fn,
						locals,
						globals,
						checked.FuncSigs,
						types,
						module,
						imports,
						state,
					); err != nil {
						return nil, err
					}
					if err := rejectStalePayloadReplacementV4(
						fn.Body, locals, globals, checked.FuncSigs, types, module, imports, state,
					); err != nil {
						return nil, err
					}
					if err := checkStmts(
						fn.Body,
						locals,
						globals,
						checked.FuncSigs,
						types,
						module,
						imports,
						sig.ReturnType,
						borrowedParams,
						inoutParams,
						state,
						effects,
						analysis,
					); err != nil {
						return nil, err
					}
					if err := validateHeapEnumFrameMovesV10c(fn, locals, types, state); err != nil {
						return nil, err
					}
					if err := validateSendTypedOwnedAdmissionV2(fn, analysis); err != nil {
						return nil, err
					}
					if err := refuseOwnedOptionalStructReturnV3(fn, sig, types, state); err != nil {
						return nil, err
					}
					refinedSumReturnV3 := checkedOwnedSumReturnContractV3(fn, sig, state)
					refinedSumReturnV3 = checkedOwnedSliceReturnProjectionV2(
						refinedSumReturnV3, state)
					refinedSumReturnV3 = projectIslandViewAggregateReturnV10(
						fn, refinedSumReturnV3, types, state)
					if refinedSumReturnV3.ReturnOwnership != sig.ReturnOwnership {
						sig = refinedSumReturnV3
						checked.FuncSigs[fullName] = sig
					}
					if len(state.aggregateDropOwners) != 0 {
						aggregateDropOwnersByFunc[fullName] =
							state.aggregateDropOwners
					}
					if len(state.futureWaitTypes) != 0 {
						futureWaitTypesByFunc[fullName] = state.futureWaitTypes
					}
					stringConcatExprsByFuncV12[fullName] = state.stringConcatExprsV12
					islandCollectionStoresByFuncV12[fullName] = state.islandCollectionStoresV12
					islandCollectionTakesByFuncV12[fullName] = state.islandCollectionTakesV12
					sumPayloadFactsByFuncV3[fullName] = state.sumPayloadMovesV3
					consumeArgTemporariesByFuncV2[fullName] = state.consumeArgTemporariesV2
					sendTypedOwnedByFuncV2[fullName] = analysis.sendTypedOwnedCallsV2
					cOperationsByFunc[fullName] = analysis.cOperations
					if state.borrowArgFactsV2 != nil {
						borrowArgTemporariesByFuncV2[fullName] = state.borrowArgFactsV2.owners
					}
					if ownedAllocationSliceType(sig.ReturnType) &&
						sig.ReturnOwnership != "borrow" &&
						state.ownedSliceReturnSet && !state.ownedSliceReturn {
						return nil, ownershipDiagnosticf(
							fn.ReturnType.At,
							("borrowed slice return requires '-> borrow %s' or " +
								"'.copy()'"),
							sig.ReturnType,
						)
					}
					// Clearing the aggregate transfer marker comes before the
					// whole-function quarantines below, so a function that also
					// branches or needs a cleanup frame still picks up the
					// marker those checks raise.
					// Only the canonical lane asks the release dataflow; the
					// default lane keeps its legacy carve-outs and markers.
					if err := bindOwnedStringReturnContractV7(
						checked, fullName, &sig, analysis, types,
					); err != nil {
						return nil, err
					}
					directoryFrame := state.managedBackingDirectory != ""
					canonicalDataflow := managedResultRoot != "" || directoryFrame ||
						opt.CanonicalAggregateReleaseV1 && functionCanUseReleaseDataflowV1(
							fn, sig, checked.FuncSigs, types, module, imports, true,
							opt.ExplicitMemoryRuntimeV2,
						)
					// The v13 enum-field proof replaces the generic aggregate
					// dataflow scan for its three exact explicit-v2 shapes.
					enumFieldTransferV13 := opt.CanonicalAggregateReleaseV1 &&
						opt.ExplicitMemoryRuntimeV2 && enumFieldAggregateTransferV13(
						fn, sig, checked.FuncSigs, types, module, imports,
						interproceduralFuncs,
					)
					canonicalDataflow = canonicalDataflow || enumFieldTransferV13
					// The V14 optional `none` catch proof reads the binding
					// as the call's own result on explicit v2.
					canonicalDataflow = canonicalDataflow ||
						opt.CanonicalAggregateReleaseV1 && opt.ExplicitMemoryRuntimeV2 &&
							throwingOptionalCatchTransferV14(
								fn, sig, checked.FuncSigs, types, module, imports,
							)
					unsupported := sig.ReleaseLifecycleUnsupported
					if unsupported == ReleaseLifecycleUnsupportedAggregateTransferV1 &&
						canonicalDataflow || unsupported == ReleaseLifecycleUnsupportedControlFlowV1 &&
						directoryFrame {
						sig.ReleaseLifecycleUnsupported = ""
						checked.FuncSigs[fullName] = sig
					}
					if analysis.releaseLifecycleUnsupported ==
						ReleaseLifecycleUnsupportedAggregateTransferV1 &&
						(canonicalDataflow ||
							functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
								fn, sig, types, module, imports,
							) || !opt.CanonicalAggregateReleaseV1 &&
							legacyAggregateTransferProofV1(
								fn, sig, checked.FuncSigs, types, module, imports,
							)) {
						analysis.releaseLifecycleUnsupported = ""
					}
					if opt.CanonicalAggregateReleaseV1 && !enumFieldTransferV13 &&
						managedResultRoot == "" && !directoryFrame &&
						functionNeedsAggregateDataflowQuarantineV1(
							fn, checked.FuncSigs, types, module, imports, true,
							opt.ExplicitMemoryRuntimeV2,
						) {
						markReleaseLifecycleAggregateTransfer(analysis)
					}
					if functionNeedsCleanupFrameReleaseQuarantine(
						fn,
						sig,
						checked.FuncSigs,
						types,
						module,
						imports,
						opt.CanonicalAggregateReleaseV1,
					) {
						markReleaseLifecycleCleanupFrame(analysis)
					}
					if !directoryFrame && functionNeedsControlFlowReleaseQuarantine(
						fn,
						sig,
						checked.FuncSigs,
						types,
						module,
						imports,
						opt.CanonicalAggregateReleaseV1,
						opt.ExplicitMemoryRuntimeV2,
					) {
						markReleaseLifecycleControlFlow(analysis)
					}
					if analysis.releaseLifecycleUnsupported != "" &&
						sig.ReleaseLifecycleUnsupported == "" {
						sig.ReleaseLifecycleUnsupported =
							analysis.releaseLifecycleUnsupported
						checked.FuncSigs[fullName] = sig
					}
					if managedResultRoot != "" {
						for _, field := range managedResult {
							path := joinResourcePath(managedResultRoot, field.Name)
							if !state.aggregateCollectionBirthPathsV1[path] ||
								sig.ReleaseLifecycleUnsupported != "" {
								return nil, ownershipDiagnosticf(fn.ReturnType.At,
									"constructor has no checked backing result at '%s'", path)
							}
						}
						release, err := deriveBackingCarrierRelease(sig.ReturnType, managedResult...)
						if err != nil {
							return nil, err
						}
						sig.ReturnReleaseDescriptor = release.Root
						checked.FuncSigs[fullName] = sig
						if err := mergeSemanticReleaseDescriptors(
							checked, release.Pool.Descriptors,
						); err != nil {
							return nil, err
						}
					}
					if ownedAllocationValueTypeV1(
						sig.ReturnType, opt.CanonicalAggregateReleaseV1,
					) && sig.ReturnOwnership != "borrow" {
						var returnRelease *releasecontract.ReleaseDescriptorRefV1
						if state.ownedSliceReturnSet && state.ownedSliceReturn {
							derived, err := deriveSemanticOwnedAllocationSliceDescriptor(
								sig.ReturnType,
							)
							if err != nil {
								return nil, err
							}
							returnRelease = cloneSemanticReleaseRef(derived.Root)
						}
						if !reflect.DeepEqual(
							sig.ReturnReleaseDescriptor,
							returnRelease,
						) {
							sig.ReturnReleaseDescriptor = returnRelease
							checked.FuncSigs[fullName] = sig
						}
					}
					newInoutSliceOwnerSummary := inoutSliceOwnerSummaryForState(
						fn.Params,
						types,
						state,
					)
					if state.canonicalAggregateReleaseV1 {
						newInoutSliceOwnerSummary = mergeInoutReleaseExitsV1(
							newInoutSliceOwnerSummary, state.inoutReleaseExits,
						)
						state.refineInoutReleaseSummaryV1(newInoutSliceOwnerSummary)
					}
					if !reflect.DeepEqual(
						sig.InoutSliceOwnerSummary,
						newInoutSliceOwnerSummary,
					) {
						sig.InoutSliceOwnerSummary = cloneInoutSliceOwnerSummary(
							newInoutSliceOwnerSummary,
						)
						checked.FuncSigs[fullName] = sig
					}
					if state.managedBackingInoutPath != "" {
						err := bindManagedBackingIdentity(
							checked, &sig, fn, inoutOwnedSlicesByFuncV2[fullName],
							state.managedBackingDirectory,
						)
						if err != nil {
							return nil, err
						}
						checked.FuncSigs[fullName] = sig
					}
					newReturnParam := regionNone
					newReturnRegionSummary := ReturnRegionSummary(nil)
					if len(state.returnRegionSummary) > 0 {
						newReturnRegionSummary = cloneReturnRegionSummary(
							state.returnRegionSummary,
						)
						commonParam := regionNone
						for _, paramIndex := range newReturnRegionSummary {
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
							newReturnParam = commonParam
						}
					} else if state.returnRegionSet && state.returnRegion < regionNone {
						idx, ok := state.paramRegionIndex[state.returnRegion]
						if !ok {
							return nil, fmt.Errorf(
								"%s: return region does not match parameter",
								frontend.FormatPos(fn.Pos),
							)
						}
						newReturnParam = idx
					}
					if sig.ReturnRegionParam != newReturnParam ||
						!returnRegionSummariesEqual(
							sig.ReturnRegionSummary,
							newReturnRegionSummary,
						) {
						sig.ReturnRegionParam = newReturnParam
						sig.ReturnRegionSummary = newReturnRegionSummary
						checked.FuncSigs[fullName] = sig
					}
					newReturnOwnerSummary := cloneReturnResourceSummary(
						state.returnOwnerSummary,
					)
					newReturnOwnerSummary = refineAggregateBorrowReturnPathsV2(
						fn, sig, newReturnOwnerSummary, locals, checked.FuncSigs, types,
						module, imports, state.explicitMemoryRuntimeV2,
					)
					newReturnOwnerSummary = projectIslandViewAggregateOwnerSummaryV10(
						fn, sig, newReturnOwnerSummary, types, state)
					if !returnResourceSummariesEqual(
						sig.ReturnOwnerSummary,
						newReturnOwnerSummary,
					) {
						sig.ReturnOwnerSummary = newReturnOwnerSummary
						checked.FuncSigs[fullName] = sig
					}
					newReturnResourceParam := regionNone
					newReturnResourcePath := ""
					newReturnResourceSummary := ReturnResourceSummary(nil)
					if typeContainsResourceHandle(sig.ReturnType, types) &&
						state.returnResourceSet {
						newReturnResourceParam = state.returnResourceParam
						newReturnResourcePath = state.returnResourcePath
						newReturnResourceSummary = cloneReturnResourceSummary(
							state.returnResourceSummary,
						)
					} else if typeContainsResourceHandle(sig.ReturnType, types) && state.returnResourceUnknown {
						newReturnResourceParam = regionUnknown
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
						checked.FuncSigs[fullName] = sig
					}
					if err := validateIslandBorrowedAggregateBodyV10(fn, sig, locals, types, state); err != nil {
						return nil, err
					}
					newThrowResourceSummary := ReturnResourceSummary(nil)
					if typeContainsResourceHandle(sig.ThrowsType, types) &&
						len(state.throwResourceSummary) > 0 {
						newThrowResourceSummary = cloneReturnResourceSummary(
							state.throwResourceSummary,
						)
					}
					if !returnResourceSummariesEqual(
						sig.ThrowResourceSummary,
						newThrowResourceSummary,
					) {
						sig.ThrowResourceSummary = newThrowResourceSummary
						checked.FuncSigs[fullName] = sig
					}
					if sig.TouchesMutableGlobals != analysis.touchesMutableGlobals {
						sig.TouchesMutableGlobals = analysis.touchesMutableGlobals
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionSymbol != analysis.returnFunctionSymbol {
						sig.ReturnFunctionSymbol = analysis.returnFunctionSymbol
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionParamName != analysis.returnFunctionParamName {
						sig.ReturnFunctionParamName = analysis.returnFunctionParamName
						checked.FuncSigs[fullName] = sig
					}
					if !closureCapturesEqual(
						sig.ReturnFunctionCaptures,
						analysis.returnFunctionCaptures,
					) {
						sig.ReturnFunctionCaptures = append(
							[]frontend.ClosureCapture(nil),
							analysis.returnFunctionCaptures...)
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionEscapeKind != analysis.returnFunctionEscapeKind {
						sig.ReturnFunctionEscapeKind = analysis.returnFunctionEscapeKind
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionHandleValue != analysis.returnFunctionHandleValue {
						sig.ReturnFunctionHandleValue = analysis.returnFunctionHandleValue
						checked.FuncSigs[fullName] = sig
					}
					desiredReturnSlots := sig.ReturnSlots
					if sig.ReturnFunctionHandleValue {
						desiredReturnSlots = CallableHandleSlotCount
					}
					if sig.ReturnSlots != desiredReturnSlots {
						sig.ReturnSlots = desiredReturnSlots
						checked.FuncSigs[fullName] = sig
					}
					if sig.ReturnFunctionTouchesMutableGlobals != analysis.returnFunctionTouchesMutableGlobals {
						sig.ReturnFunctionTouchesMutableGlobals = analysis.returnFunctionTouchesMutableGlobals
						checked.FuncSigs[fullName] = sig
					}
					if !functionFieldMapsEqual(
						sig.ReturnFunctionFields,
						analysis.returnFunctionFields,
					) {
						sig.ReturnFunctionFields = cloneFunctionFieldMap(
							analysis.returnFunctionFields,
						)
						checked.FuncSigs[fullName] = sig
					}
					if !functionFieldMapsEqual(
						sig.ReturnEnumPayloadFunctions,
						analysis.returnEnumPayloadFunctions,
					) {
						sig.ReturnEnumPayloadFunctions = cloneFunctionFieldMap(
							analysis.returnEnumPayloadFunctions,
						)
						checked.FuncSigs[fullName] = sig
					}
					if !functionFieldMapsEqual(
						sig.ReturnEnumPayloadFields,
						analysis.returnEnumPayloadFields,
					) {
						sig.ReturnEnumPayloadFields = cloneFunctionFieldMap(
							analysis.returnEnumPayloadFields,
						)
						checked.FuncSigs[fullName] = sig
					}
					privacySummary, err := deriveAnalyzedFunctionPrivacySummaryV1(
						fullName,
						sig,
						analysis,
					)
					if err != nil {
						return nil, err
					}
					if sig.Privacy == nil || !reflect.DeepEqual(*sig.Privacy, privacySummary) {
						sig.Privacy = &privacySummary
						checked.FuncSigs[fullName] = sig
					}
					if functionReturnSecretTaint[fullName] != analysis.returnSecretTaint {
						functionReturnSecretTaint[fullName] = analysis.returnSecretTaint
					}
				}
				afterDigests, err := semanticInterproceduralDigestVector(
					scc,
					checked.FuncSigs,
					contractDigests,
				)
				if err != nil {
					return nil, err
				}
				afterSideDigest := semanticInterproceduralSideDigest(
					functionReturnSecretTaint,
					functionParamSecretTaint,
				)
				if reflect.DeepEqual(beforeDigests, afterDigests) &&
					beforeSideDigest == afterSideDigest {
					break
				}
				if iter == semanticsflow.MaxInterproceduralSCCIterations-1 {
					return nil, fmt.Errorf(
						"interprocedural semantic contract fixed point did not converge for SCC %s",
						strings.Join(scc, ","),
					)
				}
			}
		}
		afterGlobalDigests, err := semanticInterproceduralDigestVector(
			interproceduralNames,
			checked.FuncSigs,
			contractDigests,
		)
		if err != nil {
			return nil, err
		}
		afterGlobalSideDigest := semanticInterproceduralSideDigest(
			functionReturnSecretTaint,
			functionParamSecretTaint,
		)
		if reflect.DeepEqual(beforeGlobalDigests, afterGlobalDigests) &&
			beforeGlobalSideDigest == afterGlobalSideDigest {
			globalTaintConverged = true
			break
		}
		if globalIter == maxGlobalTaintIterations-1 {
			return nil, fmt.Errorf(
				"global privacy/effects fixed point did not converge after %d iterations",
				maxGlobalTaintIterations,
			)
		}
	}
	if !globalTaintConverged {
		return nil, fmt.Errorf("global privacy/effects fixed point did not converge")
	}
	for name, sig := range checked.FuncSigs {
		if typeContainsResourceHandle(sig.ReturnType, types) &&
			sig.ReturnResourceParam == regionUnknown &&
			len(sig.ReturnResourceSummary) == 0 {
			return nil, fmt.Errorf(
				"resource return provenance could not be inferred for function '%s'",
				name,
			)
		}
	}
	for _, file := range analysisFiles {
		module := file.Module
		if world.InterfaceModules[module] {
			continue
		}
		for _, fn := range file.Funcs {
			if len(fn.TypeParams) > 0 {
				continue
			}
			fullName := checkedFuncFullName(module, fn)
			paramTypeByName := make(map[string]string, len(fn.Params))
			if fn.Service != "" && functionDeclSignatureUsesSecret(fn, types) {
				return nil, fmt.Errorf("%s: secret values cannot cross a service boundary", fullName)
			}
			for _, param := range fn.Params {
				paramTypeByName[param.Name] = param.Type.Name
			}
			if err := validateExportedConsentTokenABISignature(
				module,
				fn,
				paramTypeByName,
				fn.ReturnType.Name,
				types,
			); err != nil {
				return nil, err
			}
			sig := checked.FuncSigs[fullName]
			if err := validateExportedThrowingABISignature(module, fn, sig.ThrowsType); err != nil {
				return nil, err
			}
		}
	}
	if err := exportPrivacyOrder.finish(); err != nil {
		return nil, err
	}
	if err := validateBudgetContexts(world, checked.FuncSigs); err != nil {
		return nil, err
	}

	for _, file := range analysisFiles {
		module := file.Module
		interfaceModule := world.InterfaceModules[module]
		imports, err := collectImportAliases(file)
		if err != nil {
			return nil, err
		}
		globals := checked.GlobalsByModule[module]
		for _, fn := range file.Funcs {
			fullName := checkedFuncFullName(module, fn)
			if interfaceModule || fn.Extern != "" {
				continue
			}
			if len(fn.TypeParams) > 0 {
				continue
			}
			if fn.Name == "main" {
				if module != world.EntryModule && (file.ServiceName() == "" || fn.Public) {
					return nil, fmt.Errorf(
						"%s: main must be in entry module",
						frontend.FormatPos(fn.Pos),
					)
				}
				if len(fn.Params) != 0 {
					return nil, fmt.Errorf(
						"%s: main must not have parameters",
						frontend.FormatPos(fn.Pos),
					)
				}
				if checked.FuncSigs[fullName].ReturnType != "i32" {
					return nil, fmt.Errorf(
						"%s: main must return i32",
						frontend.FormatPos(fn.Pos),
					)
				}
				if checked.FuncSigs[fullName].ThrowsType != "" {
					return nil, fmt.Errorf(
						"%s: main must not throw",
						frontend.FormatPos(fn.Pos),
					)
				}
				if checked.FuncSigs[fullName].Async && !runtimeabi.HasNativeActorAsync(opt.TargetTriple) {
					return nil, fmt.Errorf(
						"%s: main must not be async",
						frontend.FormatPos(fn.Pos),
					)
				}
				if module == world.EntryModule {
					checked.MainIndex = len(checked.Funcs)
					checked.MainName = fullName
				}
			}
			if cached, ok := opt.CachedFunctions[fullName]; ok {
				checked.Funcs = append(checked.Funcs, cached)
				continue
			}
			locals := make(map[string]LocalInfo)
			scopeInfo := newScopeInfo()
			scopeInfo.returnType = checked.FuncSigs[fullName].ReturnType
			scopeInfo.throwType = checked.FuncSigs[fullName].ThrowsType
			slotIndex := 0
			for _, param := range fn.Params {
				if _, exists := locals[param.Name]; exists {
					return nil, fmt.Errorf(
						"%s: duplicate local '%s'",
						frontend.FormatPos(param.At),
						param.Name,
					)
				}
				paramTypeName, err := resolveTypeName(&param.Type, module, imports)
				if err != nil {
					return nil, err
				}
				param.Type.Name = paramTypeName
				info, err := buildType(paramTypeName)
				if err != nil {
					return nil, err
				}
				functionTypeValue := param.Type.Kind == frontend.TypeRefFunction
				functionParamTypes := []string(nil)
				functionParamOwnership := []string(nil)
				functionReturnType := ""
				functionReturnOwnership := ""
				functionThrowsType := ""
				functionEffects := []string(nil)
				if functionTypeValue {
					functionParamTypes,
						functionReturnType,
						functionEffects,
						err = functionTypeRefSignatureAndEffects(

						param.Type,

						module,

						imports,
					)
					if err != nil {
						return nil, err
					}
					functionParamOwnership = functionTypeRefParamOwnership(param.Type)
					functionReturnOwnership = functionTypeRefReturnOwnership(param.Type)
					functionThrowsType, err = functionTypeRefThrowsType(
						param.Type,
						module,
						imports,
					)
					if err != nil {
						return nil, err
					}
				}
				locals[param.Name] = LocalInfo{
					Where:                   param.Type.Where,
					Base:                    slotIndex,
					SlotCount:               info.SlotCount,
					TypeName:                paramTypeName,
					Mutable:                 false,
					FunctionTypeValue:       functionTypeValue,
					FunctionParamTypes:      functionParamTypes,
					FunctionParamOwnership:  functionParamOwnership,
					FunctionReturnType:      functionReturnType,
					FunctionReturnOwnership: functionReturnOwnership,
					FunctionThrowsType:      functionThrowsType,
					FunctionEffects:         functionEffects,
					FunctionFields: functionFieldsForStructParameter(
						param.Name,
						paramTypeName,
						types,
					),
					EnumPayloadFunctions: enumPayloadFunctionsForEnumParameter(
						param.Name,
						paramTypeName,
						types,
					),
					EnumPayloadFields: enumPayloadFieldsForStructParameter(
						param.Name,
						paramTypeName,
						types,
					),
				}
				scopeInfo.localScopes[param.Name] = regionNone
				slotIndex += info.SlotCount
			}
			if fields, ok := actorStateFieldsByMethod[fullName]; ok {
				if err := injectActorStateLocals(fields, locals, scopeInfo); err != nil {
					return nil, err
				}
			}
			if err := prepareCollectionOptionalLocalTypesV4(
				fn, types, module, imports, opt, scopeInfo,
			); err != nil {
				return nil, err
			}
			if err := collectLocals(
				fn.Body,
				locals,
				&slotIndex,
				checked.FuncSigs,
				types,
				module,
				imports,
				scopeInfo,
				globals,
			); err != nil {
				return nil, err
			}
			sig := checked.FuncSigs[fullName]
			localSlots := slotIndex
			for _, effect := range sig.Effects {
				if effect == "privacy" {
					fn, err = prepareSecretStorage(fn, locals, &localSlots, types)
					if err != nil {
						return nil, err
					}
					break
				}
			}
			materializeConsumeArgTemporaryLocalsV2(consumeArgTemporariesByFuncV2[fullName],
				locals, &localSlots, types)
			materializeBorrowArgTemporaryLocalsV2(borrowArgTemporariesByFuncV2[fullName],
				locals, &localSlots, types)
			materializeSendTypedOwnedLocalsV2(sendTypedOwnedByFuncV2[fullName], locals, &localSlots, types)
			if sig.ThrowsType != "" {
				throwInfo, err := ensureTypeInfo(sig.ThrowsType, types)
				if err != nil {
					return nil, err
				}
				localSlots += throwingScratchSlots(throwInfo.SlotCount)
			}
			var actorState map[string]ActorStateField
			if fields, ok := actorStateFieldsByMethod[fullName]; ok {
				actorState = make(map[string]ActorStateField, len(fields))
				for name, value := range fields {
					actorState[name] = value
				}
			}
			checked.Funcs = append(checked.Funcs, CheckedFunc{
				CanonicalAggregateReleaseV1: opt.CanonicalAggregateReleaseV1,
				ExplicitMemoryRuntimeV2:     opt.ExplicitMemoryRuntimeV2,
				Name:                        fullName,
				Module:                      module,
				Decl:                        fn,
				Imports:                     cloneStringMap(imports),
				Locals:                      locals,
				ActorState:                  actorState,
				LocalSlots:                  localSlots,
				ParamSlots:                  sig.ParamSlots,
				ReturnType:                  sig.ReturnType,
				ReturnOwnership:             sig.ReturnOwnership,
				ThrowsType:                  sig.ThrowsType,
				Async:                       sig.Async,
				ReturnSlots:                 sig.ReturnSlots,
				Effects:                     append([]string(nil), sig.Effects...),
				TouchesMutableGlobals:       sig.TouchesMutableGlobals,
				COperations:                 cOperationsByFunc[fullName],
				ActorStateDescriptor: cloneActorStateDescriptorV1(
					actorStateDescriptorsByMethod[fullName],
				),
				AggregateDropOwners: aggregateDropOwnersByFunc[fullName],
				FutureWaitTypes:     futureWaitTypesByFunc[fullName],

				SumPayloadMatchMovesV3: sumMatchPayloadMovesV3(sumPayloadFactsByFuncV3[fullName]),
				SumPayloadIfLetMovesV3: sumIfLetPayloadMovesV3(sumPayloadFactsByFuncV3[fullName]),

				ConsumeArgTemporariesV2: consumeArgTemporariesByFuncV2[fullName],
				BorrowArgTemporariesV2:  borrowArgTemporariesByFuncV2[fullName],
				InoutOwnedSlicesV2:      inoutOwnedSlicesByFuncV2[fullName],
				SendTypedOwnedV2:        sendTypedOwnedByFuncV2[fullName],

				GlobalOwnedRootsV10:      globalOwnedRootsFactV10(opt, fn),
				GlobalOwnedWritebacksV10: globalOwnedWritebacksFactV10(opt, fn),

				StringConcatExprsV12:      stringConcatExprsByFuncV12[fullName],
				IslandCollectionStoresV12: islandCollectionStoresByFuncV12[fullName],
				IslandCollectionTakesV12:  islandCollectionTakesByFuncV12[fullName],
			})
		}
	}

	if err := validateStaticSurfaceAppConvention(checked, world.EntryModule); err != nil {
		return nil, err
	}

	if checked.MainIndex == -1 {
		if opt.RequireMain {
			return nil, fmt.Errorf("missing main")
		}
	}
	markPublicSyntheticCallableTargets(world, checked.FuncSigs)
	if err := validateNoActorTaskLegacyMixV1(checked.FuncSigs); err != nil {
		return nil, err
	}
	if collectionFieldCandidate != "" {
		sig := checked.FuncSigs[collectionFieldCandidate]
		contract, err := DeriveCollectionFieldResultContractV1(sig.ReturnType, checked.Types)
		if err != nil {
			return nil, err
		}
		sig.ReturnReleaseDescriptor = contract.ResultRelease.Root
		checked.FuncSigs[collectionFieldCandidate] = sig
		if err := mergeSemanticReleaseDescriptors(
			checked, contract.ResultRelease.Pool.Descriptors,
		); err != nil {
			return nil, err
		}
	}
	if err := populateSemanticReleaseContracts(checked); err != nil {
		return nil, err
	}
	if err := bindInoutGuardedEnumDescriptorsV13(checked); err != nil {
		return nil, err
	}
	if err := validateConsumeArgTemporaryContractsV2(checked); err != nil {
		return nil, err
	}
	if err := validateAsyncOwnedSuspensionBoundaryV2(checked, opt.StackfulAwait); err != nil {
		return nil, err
	}
	if err := validateGlobalOwnedProcessRootContractsV7(checked); err != nil {
		return nil, err
	}
	if err := validateGlobalOwnedWritebackSourcesV10(checked); err != nil {
		return nil, err
	}
	if err := validateFixedArrayContractsV8(checked, opt.fixedArrayFramesV8); err != nil {
		return nil, err
	}
	if err := validateOwnedStringArrayContractsV10(
		checked, opt.ownedStringArrayFramesV10,
	); err != nil {
		return nil, err
	}
	if err := validateOwnedStringExpressionContractsV10(
		checked, opt.ownedStringExpressionFramesV10,
	); err != nil {
		return nil, err
	}
	if err := validateThrowingHeapSumFrameContractsV12(
		checked, opt.throwingHeapSumFramesV12,
	); err != nil {
		return nil, err
	}
	if err := populateSurfaceTextPrivacyTemplatesV1(checked); err != nil {
		return nil, err
	}
	if opt.CanonicalAggregateReleaseV1 && opt.ExplicitMemoryRuntimeV2 {
		if err := validateNominalOptionalCollectionScopesV4(checked); err != nil {
			return nil, err
		}
	}

	for name := range types {
		elem, _, ok := RawPointerElement(name)
		for ok {
			if _, err := buildType(elem); err != nil {
				return nil, fmt.Errorf("invalid pointee of '%s': %w", name, err)
			}
			elem, _, ok = RawPointerElement(elem)
		}
	}
	return checked, nil
}
