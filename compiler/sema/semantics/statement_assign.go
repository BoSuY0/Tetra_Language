package semantics

import (
	"fmt"
	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/runtime/islandkernel"
)

func checkAssignStmt(
	analysis *functionAnalysisState,
	borrowedParams map[string]struct{},
	effects *effectContext,
	funcs map[string]FuncSig,
	globals map[string]GlobalInfo,
	imports map[string]string,
	inoutParams map[string]struct{},
	locals map[string]LocalInfo,
	module string,
	s *frontend.AssignStmt,
	state *regionState,
	types map[string]*TypeInfo,
) (bool, error) {
	if err := checkManagedElementLoanMutation(s.Target, state); err != nil {
		return false, err
	}
	if _, foreign := cStaticAccess(s.Target, locals, globals); foreign {
		if err := requireCOperation(s.At, state, effects); err != nil {
			return false, err
		}
	}
	inferTarget := func(expr frontend.Expr) (string, error) {
		return inferExprTypeForDecl(expr, locals, globals, funcs, types, module, imports)
	}
	if err := checkFieldPathVisibility(s.Target, types, module, inferTarget); err != nil {
		return false, err
	}
	if err := state.captureIslandCollectionStoreV12(
		s, funcs, module, imports,
	); err != nil {
		return false, err
	}
	if s.CompoundValue != nil && compoundIndexTargetHasSideEffects(s.Target) {
		return false, fmt.Errorf(("%s: compound index assignment target with side effects is " +
			"not supported; use an explicit temporary index"), frontend.FormatPos(s.At))
	}
	if idx, ok := s.Target.(*frontend.IndexExpr); ok {
		if err := rejectRepresentationMetadataExprAssignment(
			idx.Base,
			locals,
			globals,
			types,
		); err != nil {
			return false, err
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
			return false, err
		}
		if !isInt32Like(indexType) {
			return false, fmt.Errorf("%s: index must be i32/u8", frontend.FormatPos(idx.At))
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
			return false, err
		}
	}
	if id, ok := s.Target.(*frontend.IdentExpr); ok {
		if err := state.checkAssignTargetNotConsumedV16(
			id.Name, s.Value, s.At, locals,
		); err != nil {
			return false, err
		}
		if g, ok := globals[id.Name]; ok {
			if !g.Mutable {
				if g.Const {
					return false, fmt.Errorf("%s: cannot assign to const '%s'", frontend.FormatPos(s.At), id.Name)
				}
				return false, fmt.Errorf("%s: cannot assign to val '%s'", frontend.FormatPos(s.At), id.Name)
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
					return false, err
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
					return false, err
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
					return false, err
				}
				return true, nil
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
				return false, err
			}
			if !typesCompatibleWithNullPtr(g.TypeName, valType, s.Value) {
				return false, fmt.Errorf(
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
				return false, ownershipDiagnosticf(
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
				return false, err
			}
			if surfaceType, ok := surfaceEphemeralValueType(g.TypeName, types); ok {
				return false, lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
					"assignment to ") +
					"'%s'; keep Surface Frame/Event/DrawContext values local to " +
					"the active Surface turn"), surfaceType, id.Name)
			}
			if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
				return false, lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
					"assignment to ") +
					"'%s'; keep Surface Frame/Event/DrawContext values local to " +
					"the active Surface turn"), surfaceType, id.Name)
			}
			if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
				return false, lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via global " +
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
					return false, err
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
					return false, err
				}
			}
			if valType == "ptr" {
				if borrowedName, borrowed := borrowedPtrOwnerFromExpr(
					s.Value,
					state,
					borrowedParams,
				); borrowed {
					return false, lifetimeDiagnosticf(s.At, (("borrowed local '%s' cannot escape via global " +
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
				return false, err
			}
			if analysis.underSecretControl() {
				secretTainted = true
			}
			if secretTainted {
				return false, privacyDiagnosticf(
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
				return false, err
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
			return true, nil
		}
	}
	targetInfo, targetType, err := resolveAssignTarget(s.Target, locals, globals, types)
	if err != nil {
		return false, err
	}
	if targetInfo.Global && analysis != nil {
		analysis.touchesMutableGlobals = true
	}
	if !targetInfo.Global {
		if err := checkLocalScope(targetInfo.Name, state, s.At); err != nil {
			return false, err
		}
	}
	if !targetInfo.Mutable && !collectionEnumBorrowRestorePutV18(s, borrowedParams) {
		if targetInfo.Const {
			return false, fmt.Errorf(
				"%s: cannot assign to const '%s'",
				frontend.FormatPos(s.At),
				targetInfo.Name,
			)
		}
		return false, fmt.Errorf(
			"%s: cannot assign to val '%s'",
			frontend.FormatPos(s.At),
			targetInfo.Name,
		)
	}
	targetOwnershipPath := ""
	if path, ok := canonicalOwnershipAccessPath(s.Target); ok {
		if err := state.checkAssignableOwnershipPath(path, s.At); err != nil {
			return false, err
		}
		targetOwnershipPath = path
		if scheduledPath, deferredAt, pending := state.pendingDeferredDropForPath(
			path,
		); pending {
			return false, ownershipDiagnosticf(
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
				return false, err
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
				return false, err
			}
			handledFunctionAssignment = true
		}
	} else if targetName, fieldInfo, ok, err := functionFieldLocalInfoFromExpr(
		s.Target,
		locals,
		types,
	); err != nil {
		return false, err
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
			return false, err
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
			return false, err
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
			return false, err
		}
	}
	if !typesCompatibleWithNullPtr(targetType, valType, s.Value) {
		if reason := scalarTypeMismatchReasonV1(targetType, valType); reason != "" {
			return false, fmt.Errorf("%s: %s", frontend.FormatPos(s.At), reason)
		}
		return false, fmt.Errorf(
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
		return false, err
	}
	if err := rejectAggregateCollectionScopeEscapeV1(
		targetInfo, targetType, s.Value, locals, funcs, types,
		module, imports, state, s.At,
	); err != nil {
		return false, err
	}
	if err := rejectAggregateCollectionBirthOverwriteV1(s.Target, state, s.At); err != nil {
		return false, err
	}
	if err := rejectAggregateCollectionBirthMoveV1(s.Value, state); err != nil {
		return false, err
	}
	if err := rejectCanonicalNestedOwnedStringV1(
		s.Value, funcs, module, imports, state,
	); err != nil {
		return false, err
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
			return false, err
		}
	}
	if targetType == "str" && state.canonicalAggregateReleaseV1 &&
		state.ownedAllocationSlices[targetOwnershipPath] &&
		!ownedAllocationSliceExprHasAuthority(s.Value, funcs, module, imports, state) {
		return false, ownershipDiagnosticf(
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
		return false, err
	}
	if err := consumeOptionalCollectionLocalSourceV1(
		s.Value, targetType, locals, types, state,
	); err != nil {
		return false, err
	}
	if err := checkManagedElementLoanMove(s.Value, targetType, types, state); err != nil {
		return false, err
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
			return false, ownershipDiagnosticf(
				s.At,
				("owned %s global store to '%s' is unsupported until " +
					"global token sidecars and overwrite cleanup are available"),
				ownedAllocationKindV1(targetType),
				targetPath,
			)
		}
		if _, outParam := inoutParams[targetInfo.Name]; outParam &&
			!state.canonicalAggregateReleaseV1 {
			return false, ownershipDiagnosticf(
				s.At,
				("owned slice inout assignment to '%s' is unsupported until " +
					"inout token sidecars and overwrite cleanup are available"),
				targetPath,
			)
		}
		if _, field := s.Target.(*frontend.FieldAccessExpr); field {
			if targetInfo.ActorField {
				return false, ownershipDiagnosticf(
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
			return false, err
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
		return false, err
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
		return false, err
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
			return false, err
		}
		privacyValue = withPrivacyStaticFlagV1(privacyValue, "IMPLICIT_FLOW")
	}
	if secretTainted && targetInfo.ActorField {
		return false, privacyDiagnosticf(s.At, ("secret-tainted value cannot be stored in actor state field " +
			"'%s'"), targetInfo.Name)
	}
	if targetInfo.ActorField {
		if err := analysis.recordObservablePrivacyEffectV1(
			privacySources,
			privacyValue,
		); err != nil {
			return false, err
		}
	}
	if targetInfo.Global {
		if surfaceType, ok := surfaceEphemeralValueType(targetType, types); ok {
			return false, lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
				"assignment to ") +
				"'%s'; keep Surface Frame/Event/DrawContext values local to " +
				"the active Surface turn"), surfaceType, targetInfo.Name)
		}
		if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
			return false, lifetimeDiagnosticf(s.At, (("surface value '%s' cannot escape via global " +
				"assignment to ") +
				"'%s'; keep Surface Frame/Event/DrawContext values local to " +
				"the active Surface turn"), surfaceType, targetInfo.Name)
		}
		if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
			return false, lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via global " +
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
				return false, err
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
				return false, err
			}
		}
		if secretTainted {
			return false, privacyDiagnosticf(
				s.At,
				"secret-tainted value cannot be stored in global '%s'",
				targetInfo.Name,
			)
		}
		if err := analysis.recordObservablePrivacyEffectV1(
			privacySources,
			privacyValue,
		); err != nil {
			return false, err
		}
		return true, nil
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
				return false, err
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
				return false, err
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
			return false, err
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
			return false, err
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
			return false, err
		}
	} else if secretTainted {
		analysis.setLocalSecretTaint(targetInfo.Name, true)
		analysis.setLocalPrivacyValueV1(targetInfo.Name, privacyValue)
	}
	if _, outParam := inoutParams[targetInfo.Name]; outParam {
		if surfaceType, ok := surfaceEphemeralValueType(targetType, types); ok {
			return false, lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via inout assignment to " +
				"'%s'; keep Surface Frame/Event/DrawContext values local to " +
				"the active Surface turn"), surfaceType, targetInfo.Name)
		}
		if surfaceType, ok := surfaceEphemeralValueType(valType, types); ok {
			return false, lifetimeDiagnosticf(s.At, ("surface value '%s' cannot escape via inout assignment to " +
				"'%s'; keep Surface Frame/Event/DrawContext values local to " +
				"the active Surface turn"), surfaceType, targetInfo.Name)
		}
		if surfaceFramePixelsEscapeExpr(s.Value, locals, globals, types, analysis) {
			return false, lifetimeDiagnosticf(s.At, (("surface frame pixels cannot escape via inout " +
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
				return false, err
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
				return false, err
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
			return false, err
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
			return false, err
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
			return false, err
		}
		if !quarantinedOwnedSliceLocalField {
			if err := checkOwnedStringOptionalFieldRHSV10(
				targetResourceName, targetType, valType, s.Value, funcs, module, imports, state,
			); err != nil {
				return false, err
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
		return false, err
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
		return false, err
	}
	return false, nil
}
