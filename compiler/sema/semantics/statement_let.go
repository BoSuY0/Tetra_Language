package semantics

import (
	"fmt"
	frontend "tetra_language/compiler/frontend/syntax"
)

func checkLetStmt(
	analysis *functionAnalysisState,
	borrowedParams map[string]struct{},
	effects *effectContext,
	funcs map[string]FuncSig,
	globals map[string]GlobalInfo,
	imports map[string]string,
	locals map[string]LocalInfo,
	module string,
	s *frontend.LetStmt,
	state *regionState,
	types map[string]*TypeInfo,
) error {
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
			if len(ManagedBackingFields(resolved, types)) != 0 {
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
		if call, ok := s.Value.(*frontend.CallExpr); ok && call.Name == "declassify" {
			// Byte leaves borrow the local copy, never the private allocation.
			valRegion = scopeID
			if scopeID == regionNone {
				valRegion = state.bindExplicitBorrow(s.Name)
			}
		}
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
	return nil
}
