package semantics

import (
	"fmt"
	"strings"
	frontend "tetra_language/compiler/frontend/syntax"
)

func checkMatchStmt(
	analysis *functionAnalysisState,
	borrowedParams map[string]struct{},
	effects *effectContext,
	funcs map[string]FuncSig,
	globals map[string]GlobalInfo,
	imports map[string]string,
	inoutParams map[string]struct{},
	locals map[string]LocalInfo,
	module string,
	returnType string,
	s *frontend.MatchStmt,
	state *regionState,
	types map[string]*TypeInfo,
) error {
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
	return nil
}
