package semantics

import (
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
)

// This is a materialization boundary, not an ownership proof. Bare slice
// lifecycles are decided once, by the PLIR dataflow verifier.
func functionCanUseReleaseDataflowV1(
	fn *frontend.FuncDecl, sig FuncSig, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string,
	canonical bool, explicitV2 ...bool,
) bool {
	if fn == nil || sig.Async {
		return false
	}
	if canonical && IslandExactAggregateTransferV13(
		fn, sig, types, module, imports,
	) {
		return true
	}
	if canonical && len(explicitV2) != 0 && explicitV2[0] {
		if _, _, put := managedBackingPutProof(fn, sig, funcs, types, module, imports); put {
			return true
		}
		if _, take := ProveManagedBackingTake(fn, sig, funcs, types, module, imports); take {
			return true
		}
		if managedBackingReplacementProof(fn, sig, funcs, types, module, imports) {
			return true
		}
		if _, proved := structOptionalFieldSourceV3(fn, sig, funcs, types, module, imports); proved {
			return true
		}
	}
	if !ownedAllocationSliceType(sig.ThrowsType) &&
		typeContainsOwnedAllocationSlice(sig.ThrowsType, types, nil) {
		return false
	}
	for index, name := range append(append([]string{}, sig.ParamTypes...), sig.ReturnType) {
		if canonical && name == "island" {
			continue
		}
		if canonical && len(explicitV2) != 0 && explicitV2[0] &&
			index < len(sig.ParamTypes) && semanticStringAt(sig.ParamOwnership, index) == "borrow" {
			if _, _, paired := managedBackingDirectoryFields(name, types); paired {
				continue // Neither backing supplies a claim to the borrowed parameter.
			}
		}
		if !ownedAllocationSliceType(name) && semanticTypeNeedsReleaseLifecycleV1(name, types) {
			_, aggregateSupported := OwnedAllocationLeavesV1(name, types)
			if canonical {
				_, aggregateSupported = OwnedReleaseLeavesV2(name, types)
				aggregateSupported = aggregateSupported ||
					closureAggregateDataflowV10(name, types, explicitV2)
			}
			_, sumSupported := OwnedAllocationSumLeavesV1(name, types)
			if canonical && index < len(sig.ParamTypes) &&
				index < len(sig.ParamOwnership) && sig.ParamOwnership[index] == "consume" {
				if len(explicitV2) != 0 && explicitV2[0] {
					sumSupported = sumSupported ||
						guardedHeapConsumedSumV12(name, types) ||
						islandConsumedSumReleaseSupportedV2(name, types)
				} else if matched, supported := islandConsumedLegacySumReleaseSupportV2(name, types); matched {
					sumSupported = supported
				}
			}
			if canonical && index == len(sig.ParamTypes) {
				allowSum := sig.ThrowsType == ""
				allowSum = allowSum || len(explicitV2) != 0 && explicitV2[0] &&
					(throwingHeapSumFrameSignatureV12(sig, types) ||
						throwingSingleHeapSumSignatureV3(sig, types))
				if !allowSum && canonicalNestedThrowingResultDescriptorV2(
					name, sig.ReturnReleaseDescriptor, types) {
					if guarded, ok := OwnedReleaseGuardedLeavesV2(name, types); ok {
						for _, leaf := range guarded {
							allowSum = allowSum || leaf.TypeName == "island" && len(leaf.Guards) > 1
						}
					}
				}
				if allowSum {
					_, sumSupported = OwnedReleaseSumLeavesV2(name, types)
				}
			}
			if !aggregateSupported && (!canonical || !sumSupported) {
				return false
			}
		}
	}
	if canonical {
		// The checker has resolved both direct constructors by this point.
		// This only retains the lifecycle for the predecessor-indexed PLIR
		// proof; it does not admit lowering or a runtime owner.
		if _, exact := CheckedLoopCurrentOwnerCandidateV1(CheckedFunc{
			CanonicalAggregateReleaseV1: true,
			// literal loop still needs PLIR predecessor proof
			ExplicitMemoryRuntimeV2: len(explicitV2) != 0 && explicitV2[0],
			Decl:                    fn, Module: module, Imports: imports,
			ReturnType: sig.ReturnType, ThrowsType: sig.ThrowsType,
			Async: sig.Async,
		}, types); exact {
			return true
		}
	}
	scan := releaseDataflowBoundaryV1{
		explicitDeferredReleaseV2: canonical && len(explicitV2) != 0 && explicitV2[0],
		canonicalAggregates:       canonical,
		closedConditionalDeferV1:  canonical && conditionalDeferredOwnedSliceSyntaxV1(fn.Body),
		decl:                      fn,
		currentSig:                sig,
		funcs:                     funcs, types: types, module: module, imports: imports,
		locals:                             map[string]bool{},
		localTypes:                         map[string]string{},
		nestedIslandNoneOrigins:            map[string]bool{},
		nestedIslandActiveOrigins:          map[string]bool{},
		nestedIslandActiveOverwrites:       map[string]bool{},
		nestedIslandActiveChainSites:       map[string][]*frontend.AssignStmt{},
		nestedIslandActiveChainInterrupted: map[string]bool{},
		owners:                             map[string]bool{},
		inout:                              map[string]bool{},
		inoutTypes:                         map[string]string{},
	}
	if canonical {
		scan.directScalarThrowConsumeTryV3 = directScalarThrowConsumeTryV3(
			fn, sig, funcs, types, module, imports,
		)
	}
	for _, param := range fn.Params {
		scan.locals[param.Name] = true
		scan.localTypes[param.Name], _ = resolveTypeName(&param.Type, module, imports)
		scan.inout[param.Name] = param.Ownership == "inout"
		if scan.inout[param.Name] {
			scan.inoutTypes[param.Name], _ = resolveTypeName(&param.Type, module, imports)
		}
		scan.owners[param.Name] = param.Ownership == "consume" &&
			typeContainsOwnedAllocationSlice(scan.localTypes[param.Name], types, nil)
	}
	scan.ownedSliceFlowV2 = newOwnedSliceFlowBoundaryV2(fn, sig, scan.explicitDeferredReleaseV2)
	scan.setGlobalOwnedInoutBoundaryV10(fn, sig)
	return scan.statements(fn.Body)
}

func CheckedFunctionCanUseReleaseDataflowV1(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) bool {
	sig := funcs[fn.Name]
	if fn.ExplicitMemoryRuntimeV2 && fn.CanonicalAggregateReleaseV1 &&
		sig.ManagedBackingDirectory != "" {
		for index, proved := range fn.InoutOwnedSlicesV2 {
			if _, paired := ManagedBackingInoutField(sig, index, types); proved && paired {
				return true
			}
		}
	}
	return functionCanUseReleaseDataflowV1(
		fn.Decl, sig, funcs, types, fn.Module, fn.Imports, fn.CanonicalAggregateReleaseV1,
		fn.ExplicitMemoryRuntimeV2,
	)
}

type releaseDataflowBoundaryV1 struct {
	globalOwnedInoutV10                map[string]bool
	ownedSliceFlowV2                   *ownedSliceFlowBoundaryV2
	explicitDeferredReleaseV2          bool
	canonicalAggregates                bool
	closedConditionalDeferV1           bool
	funcs                              map[string]FuncSig
	types                              map[string]*TypeInfo
	module                             string
	imports                            map[string]string
	decl                               *frontend.FuncDecl
	currentSig                         FuncSig
	locals                             map[string]bool
	localTypes                         map[string]string
	nestedIslandNoneOrigins            map[string]bool
	nestedIslandActiveOrigins          map[string]bool
	nestedIslandActiveOverwrites       map[string]bool
	nestedIslandActiveChainSites       map[string][]*frontend.AssignStmt
	nestedIslandActiveChainInterrupted map[string]bool
	owners                             map[string]bool
	inout                              map[string]bool
	inoutTypes                         map[string]string
	ambiguousAggregateCall             bool
	branchDepth                        int
	directScalarThrowConsumeTryV3      *frontend.TryExpr

	consumeArgEvaluationDepthV2 int
}

// An unresolved result alias is a v2 boundary, not a checker error. Keep it
// in the authenticated quarantine so other lowering lanes retain behavior.
func functionNeedsAggregateDataflowQuarantineV1(
	fn *frontend.FuncDecl, funcs map[string]FuncSig, types map[string]*TypeInfo,
	module string, imports map[string]string,
	canonical bool, explicitV2 ...bool,
) bool {
	if fn == nil {
		return false
	}
	if canonical && aggregateResidueProducerNeedsQuarantineV17(
		fn, funcs[qualifyName(module, fn.Name)], types,
	) {
		return true
	}
	if canonical && IslandExactAggregateTransferV13(
		fn, funcs[qualifyName(module, fn.Name)], types, module, imports,
	) {
		return false
	}
	if canonical && len(explicitV2) != 0 && explicitV2[0] {
		sig := funcs[qualifyName(module, fn.Name)]
		if _, _, put := managedBackingPutProof(fn, sig, funcs, types, module, imports); put {
			return false
		}
		if _, take := ProveManagedBackingTake(fn, sig, funcs, types, module, imports); take {
			return false
		}
		if managedBackingReplacementProof(fn, sig, funcs, types, module, imports) {
			return false
		}
	}
	if canonical {
		if _, exact := CheckedLoopCurrentOwnerCandidateV1(CheckedFunc{
			CanonicalAggregateReleaseV1: true,
			// literal loop retains its exact aggregate materialization
			ExplicitMemoryRuntimeV2: len(explicitV2) != 0 && explicitV2[0],
			Decl:                    fn, Module: module, Imports: imports,
			ReturnType: funcs[qualifyName(module, fn.Name)].ReturnType,
			ThrowsType: funcs[qualifyName(module, fn.Name)].ThrowsType,
			Async:      funcs[qualifyName(module, fn.Name)].Async,
		}, types); exact {
			// This exact checked shape is handled by the separate PLIR phi
			// quarantine. An aggregate-transfer marker would erase its proof.
			return false
		}
	}
	scan := releaseDataflowBoundaryV1{
		explicitDeferredReleaseV2: canonical && len(explicitV2) != 0 && explicitV2[0],
		canonicalAggregates:       canonical,
		closedConditionalDeferV1:  canonical && conditionalDeferredOwnedSliceSyntaxV1(fn.Body),
		decl:                      fn,
		currentSig:                funcs[qualifyName(module, fn.Name)],
		funcs:                     funcs, types: types, module: module, imports: imports,
		locals: map[string]bool{}, owners: map[string]bool{}, inout: map[string]bool{},
		localTypes:                         map[string]string{},
		nestedIslandNoneOrigins:            map[string]bool{},
		nestedIslandActiveOrigins:          map[string]bool{},
		nestedIslandActiveOverwrites:       map[string]bool{},
		nestedIslandActiveChainSites:       map[string][]*frontend.AssignStmt{},
		nestedIslandActiveChainInterrupted: map[string]bool{},
		inoutTypes:                         map[string]string{},
	}
	for _, param := range fn.Params {
		name, _ := resolveTypeName(&param.Type, module, imports)
		scan.locals[param.Name] = true
		scan.localTypes[param.Name] = name
		scan.owners[param.Name] = param.Ownership == "consume" &&
			typeContainsOwnedAllocationSlice(name, types, nil)
		if param.Ownership == "inout" {
			scan.inoutTypes[param.Name] = name
		}
	}
	scan.ownedSliceFlowV2 = newOwnedSliceFlowBoundaryV2(fn, funcs[qualifyName(module, fn.Name)],
		scan.explicitDeferredReleaseV2)
	scan.setGlobalOwnedInoutBoundaryV10(fn, funcs[qualifyName(module, fn.Name)])
	scan.statements(fn.Body)
	return scan.ambiguousAggregateCall
}

func (s *releaseDataflowBoundaryV1) statements(stmts []frontend.Stmt) bool {
	var previous frontend.Stmt
	for _, stmt := range stmts {
		for root, sites := range s.nestedIslandActiveChainSites {
			if len(sites) != 0 && previous != sites[len(sites)-1] {
				s.nestedIslandActiveChainInterrupted[root] = true
			}
		}
		if handled, supported := s.islandScopedViewsStatementV10(stmt); handled {
			if !supported {
				return false
			}
			previous = stmt
			continue
		}
		if handled, supported := s.consumeArgTemporaryStatementV2(stmt); handled {
			if !supported {
				return false
			}
			previous = stmt
			continue
		}
		if s.borrowedStringTryStatementV10(stmt) {
			previous = stmt
			continue
		}
		if handled, supported := s.recvTypedOwnedStatementV2(stmt); handled {
			if !supported {
				return false
			}
			previous = stmt
			continue
		}
		if handled, supported := s.ownedSliceStatementV2(stmt); handled {
			if !supported {
				return false
			}
			previous = stmt
			continue
		}
		switch v := stmt.(type) {
		case *frontend.LetStmt:
			s.locals[v.Name] = true
			name, err := resolveTypeName(&v.Type, s.module, s.imports)
			if err != nil {
				return false
			}
			s.localTypes[v.Name] = name
			s.nestedIslandNoneOrigins[v.Name] = s.nestedIslandNoneOriginV2(name, v.Value)
			s.nestedIslandActiveOrigins[v.Name] = s.nestedIslandDirectHeldRHSV2(name, v.Value)
			if name == "island" && !s.canonicalAggregates || isMemoryRawReleaseType(name) {
				return false
			}
			if !ownedAllocationSliceType(name) && (typeContainsOwnedAllocationSlice(name, s.types, nil) ||
				s.canonicalAggregates && name != "island" && typeContainsIslandReleaseV2(name, s.types, nil)) {
				s.owners[v.Name] = s.expressionHasOwnedAggregateBirthV1(v.Value)
				if source, ok := v.Value.(*frontend.IdentExpr); ok {
					s.owners[v.Name] = s.owners[source.Name]
				}
				info := s.types[name]
				carrier := info != nil && info.Kind == TypeOptional &&
					!ownedAllocationSliceType(info.ElemType)
				_, supported := OwnedAllocationLeavesV1(name, s.types)
				if s.canonicalAggregates {
					_, supported = OwnedReleaseLeavesV2(name, s.types)
					supported = supported || s.managedBackingConstructorBirth(name, v.Value) ||
						closureAggregateDataflowV10(name, s.types, []bool{s.explicitDeferredReleaseV2}) ||
						closureCollectionMapDataflowV12(name, s.types, []bool{s.explicitDeferredReleaseV2}) ||
						s.explicitDeferredReleaseV2 && CollectionEnumStructCarrierV14(name, s.types) ||
						s.ownedStringGuardedLocalFrameV10(name, v.Value) ||
						s.explicitDeferredReleaseV2 && guardedHeapOptionalStructLocalV12(
							s.decl, name, v.Value, s.types, s.module, s.imports,
						) ||
						s.explicitDeferredReleaseV2 &&
							guardedSumStructLocalV16(
								s.decl, v.Name, name, v.Value, s.types, s.consumesArgumentV16,
							) ||
						s.explicitDeferredReleaseV2 &&
							guardedSumStructLocalV15(
								s.decl, v.Name, name, v.Value, s.types, s.consumesArgumentV16,
								s.aggregateOverwriteCallReplacementV15,
							) ||
						s.explicitDeferredReleaseV2 && optionalFieldStructLocalV15(
							s.decl, v.Mutable, name, v.Value, s.types, s.module, s.imports,
						)
				}
				if s.sumTypeV1(name) {
					if !s.sumValueStaticallyKnownV1(name, v.Value) &&
						!s.collectionOptionalTakeMaterializationV4(name, v.Value) &&
						!s.collectionEnumTakeMaterializationV8(name, v.Value) &&
						!s.closureCollectionMapTakeMaterializationV12(name, v.Value) {
						return false
					}
				} else if !supported && !carrier {
					return false
				}
			}
			if ownedAllocationSliceType(name) {
				if !blockLocalBirthIsAllocationV1(v.Value) &&
					releaseQuarantineExprContainsControlFlow(v.Value) {
					return false
				}
				s.owners[v.Name] = blockLocalBirthIsAllocationV1(v.Value)
			} else if s.canonicalAggregates && name == "str" {
				s.owners[v.Name] = blockLocalBirthIsStringV1(v.Value)
			}
			if !s.expression(v.Value) && !s.directThrowingAggregateTryV1(v.Value) &&
				!s.directScalarThrowConsumeValueV3(v.Value) {
				return false
			}
		case *frontend.AssignStmt:
			if target, ok := v.Target.(*frontend.IdentExpr); ok &&
				s.sumTypeV1(s.localTypes[target.Name]) &&
				typeContainsIslandReleaseV2(s.localTypes[target.Name], s.types, nil) &&
				!(s.nestedIslandNoneOrigins[target.Name] &&
					s.nestedIslandNoneTypeV2(s.localTypes[target.Name]) &&
					(!s.nestedIslandActiveOverwrites[target.Name] &&
						(isNoneReleaseRHSV2(v.Value) ||
							s.nestedIslandInactiveRHSV2(s.localTypes[target.Name], v.Value)) ||
						s.nestedIslandDirectActiveGenerationRHSV4(target.Name, v))) {
				// Replacement needs an authenticated capability move from RHS
				// scratch storage after releasing the previous payload.
				s.ambiguousAggregateCall = true
				return false
			}
			if target, ok := v.Target.(*frontend.IdentExpr); ok &&
				s.nestedIslandActiveOrigins[target.Name] {
				if s.nestedIslandDirectActiveGenerationRHSV4(target.Name, v) {
					s.nestedIslandActiveOverwrites[target.Name] = true
					s.nestedIslandActiveChainSites[target.Name] = append(
						s.nestedIslandActiveChainSites[target.Name], v)
				} else {
					s.nestedIslandActiveOrigins[target.Name] = false
				}
			}
			if s.assignmentNeedsAggregateWritebackV1(v) {
				// Whole-value external writeback needs outgoing leaf-token lanes.
				s.ambiguousAggregateCall = true
				return false
			}
			if target, ok := canonicalOwnershipAccessPath(v.Target); ok &&
				s.expressionHasOwnedAggregateBirthV1(v.Value) {
				root, _, _ := strings.Cut(target, ".")
				name := s.localTypes[root]
				if !ownedAllocationSliceType(name) &&
					typeContainsOwnedAllocationSlice(name, s.types, nil) {
					s.owners[root] = true
				}
			}
			if target, ok := v.Target.(*frontend.IdentExpr); ok &&
				s.sumTypeV1(s.localTypes[target.Name]) &&
				!s.sumValueStaticallyKnownV1(s.localTypes[target.Name], v.Value) &&
				!s.nestedIslandInactiveRHSV2(s.localTypes[target.Name], v.Value) {
				return false
			}
			if target, ok := v.Target.(*frontend.IdentExpr); ok && s.owners[target.Name] &&
				ownedAllocationSliceType(s.localTypes[target.Name]) {
				if !blockLocalBirthIsAllocationV1(v.Value) &&
					!s.reinitAfterMoveSourceV16(target.Name, v.Value) {
					return false
				}
			}
			if target, ok := v.Target.(*frontend.IdentExpr); ok && s.owners[target.Name] &&
				s.localTypes[target.Name] == "str" && !blockLocalBirthIsStringV1(v.Value) &&
				!s.globalOwnedWritebackAssignmentV10(v) &&
				!s.ownedStringConcatReplacementV15(v.Value) &&
				!s.reinitAfterMoveSourceV16(target.Name, v.Value) {
				return false
			}
			if !s.expression(v.Target) ||
				(!s.expression(v.Value) && !s.islandTryReplacementRHSV2(v) &&
					!s.throwingHeapFieldReplacementRHSV4(v)) ||
				!s.expression(v.CompoundValue) {
				return false
			}
		case *frontend.ExprStmt:
			if !s.expression(v.Expr) {
				return false
			}
		case *frontend.PrintStmt:
			if !s.expression(v.Value) {
				return false
			}
		case *frontend.DropStmt:
			if !s.expression(v.Value) {
				return false
			}
		case *frontend.ReturnStmt:
			if !s.expression(v.Value) && !s.directThrowingAggregateTryV1(v.Value) {
				return false
			}
		case *frontend.ThrowStmt:
			if !s.expression(v.Value) {
				return false
			}
		case *frontend.IfStmt:
			if !s.expression(v.Cond) || !s.nestedStatements(v.Then) ||
				!s.nestedStatements(v.Else) {
				return false
			}
		case *frontend.IfLetStmt:
			if !s.expression(v.Value) || !s.nestedStatements(v.Then) ||
				!s.nestedStatements(v.Else) {
				return false
			}
		case *frontend.MatchStmt:
			if !s.expression(v.Value) {
				return false
			}
			for _, arm := range v.Cases {
				if !s.expression(arm.Guard) || !s.nestedStatements(arm.Body) {
					return false
				}
			}
		case *frontend.WhileStmt:
			if !s.expression(v.Cond) || !s.nestedStatements(v.Body) {
				return false
			}
		case *frontend.ForRangeStmt:
			if !s.expression(v.Start) || !s.expression(v.End) ||
				!s.expression(v.Iterable) || !s.nestedStatements(v.Body) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
		case *frontend.DeferStmt:
			if !s.deferredReleaseBodyV2(v.Body) && !s.deferredOwnedSliceBodyV1(v.Body) {
				return false
			}
		case *frontend.UnsafeStmt:
			if !s.statements(v.Body) {
				return false
			}
		default:
			return false
		}
		previous = stmt
	}
	return true
}

func (s *releaseDataflowBoundaryV1) directScalarThrowConsumeValueV3(
	expr frontend.Expr,
) bool {
	tried, ok := expr.(*frontend.TryExpr)
	return ok && tried != nil && tried == s.directScalarThrowConsumeTryV3
}

// sumTypeV1 reports whether the canonical lane tracks the owned leaves of an
// enum or optional local of this type case by case.
func (s *releaseDataflowBoundaryV1) sumTypeV1(typeName string) bool {
	info := s.types[typeName]
	if !s.canonicalAggregates || info == nil ||
		info.Kind != TypeEnum && info.Kind != TypeOptional {
		return false
	}
	_, supported := OwnedReleaseSumLeavesV2(typeName, s.types)
	return supported
}

// This narrow overwrite has no new capability. The old capability still
// requires a separate PLIR and physical-store proof before it can be freed.
func (s *releaseDataflowBoundaryV1) nestedIslandNoneTypeV2(typeName string) bool {
	if IslandOptionalOwnerTypeV2(typeName, s.types) {
		return s.explicitDeferredReleaseV2
	}
	outer := s.types[typeName]
	if outer == nil || outer.Kind != TypeOptional {
		return false
	}
	inner := s.types[outer.ElemType]
	if inner == nil || inner.Kind != TypeEnum {
		return false
	}
	leaves, ok := OwnedReleaseGuardedLeavesV2(typeName, s.types)
	return ok && len(leaves) == 1 && leaves[0].TypeName == "island" &&
		len(leaves[0].Guards) == 2 &&
		leaves[0].Guards[0].Kind == releasecontract.ReleaseGuardOptionalPresent &&
		leaves[0].Guards[1].Kind == releasecontract.ReleaseGuardEnumTagEq
}

func isNoneReleaseRHSV2(expr frontend.Expr) bool {
	_, ok := expr.(*frontend.NoneLitExpr)
	return ok
}

// Only the checked, payload-free empty case can replace this nested Island
// without creating a new capability. Other enum injections remain refused.
func (s *releaseDataflowBoundaryV1) nestedIslandInactiveRHSV2(
	typeName string, expr frontend.Expr,
) bool {
	if !s.nestedIslandNoneTypeV2(typeName) {
		return false
	}
	outer := s.types[typeName]
	inner := s.types[outer.ElemType]
	if outer.SlotCount != 3 || inner.SlotCount != 2 ||
		len(inner.EnumCases) != 2 {
		return false
	}
	caseInfo, found := inner.CaseMap["empty"]
	if !found || len(caseInfo.PayloadTypes) != 0 {
		return false
	}
	value, ok := expr.(*frontend.FieldAccessExpr)
	return ok && value.EnumType == outer.ElemType &&
		value.Field == "empty" && value.EnumOrdinal == caseInfo.Ordinal
}

// The first active replacement admits only a direct, non-throwing producer
// with a literal size. Its new capability can be staged before the old leaf
// is released. A caller, alias, or control-flow expression needs a different
// transport proof.
func (s *releaseDataflowBoundaryV1) nestedIslandDirectHeldRHSV2(
	typeName string, expr frontend.Expr,
) bool {
	if IslandOptionalOwnerTypeV2(typeName, s.types) {
		return s.explicitDeferredReleaseV2 && IslandLiteralBirthV2(expr)
	}
	if !s.nestedIslandNoneTypeV2(typeName) {
		return false
	}
	outer := s.types[typeName]
	inner := s.types[outer.ElemType]
	if outer.SlotCount != 3 || inner.SlotCount != 2 || len(inner.EnumCases) != 2 {
		return false
	}
	held, heldOK := inner.CaseMap["held"]
	empty, emptyOK := inner.CaseMap["empty"]
	if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal ||
		len(held.PayloadTypes) != 1 || held.PayloadTypes[0] != "island" ||
		len(empty.PayloadTypes) != 0 {
		return false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	variant, found := enumCaseForConstructorV1(call, inner)
	if !found || variant.Name != "held" || variant.Ordinal != held.Ordinal {
		return false
	}
	producer, ok := call.Args[0].(*frontend.CallExpr)
	if !ok || producer.Name != "core.island_new" || len(producer.Args) != 1 {
		return false
	}
	size, ok := producer.Args[0].(*frontend.NumberExpr)
	value, valid := size.Int32Value()
	return ok && valid && value > 0
}

// The second direct overwrite consumes the generation produced by the first
// one. This source gate names both distinct assignment sites in one straight-
// line scope; PLIR and lowering must separately prove their binding chain.
func (s *releaseDataflowBoundaryV1) nestedIslandDirectActiveChainRHSV3(
	root string, stmt *frontend.AssignStmt,
) bool {
	if s == nil || stmt == nil || !s.nestedIslandActiveOrigins[root] ||
		s.branchDepth != 0 ||
		!s.nestedIslandDirectHeldRHSV2(s.localTypes[root], stmt.Value) {
		return false
	}
	sites := s.nestedIslandActiveChainSites[root]
	if len(sites) == 1 && s.nestedIslandActiveChainInterrupted[root] {
		return false
	}
	if len(sites) > 1 {
		return false
	}
	if len(sites) == 0 {
		return true
	}
	previous := sites[0]
	name, direct := previous.Target.(*frontend.IdentExpr)
	return previous != stmt && direct && name.Name == root &&
		s.nestedIslandDirectHeldRHSV2(s.localTypes[root], previous.Value)
}

// The V3 predicate keeps the original one/two-site source contract. Later
// direct sites use the same checked root and an ordered, uninterrupted list;
// the PLIR and physical passes must prove the corresponding binding chain.
func (s *releaseDataflowBoundaryV1) nestedIslandDirectActiveGenerationRHSV4(
	root string, stmt *frontend.AssignStmt,
) bool {
	if s == nil || stmt == nil {
		return false
	}
	sites := s.nestedIslandActiveChainSites[root]
	if len(sites) < 2 {
		return s.nestedIslandDirectActiveChainRHSV3(root, stmt)
	}
	if !s.nestedIslandActiveOrigins[root] ||
		s.branchDepth != 0 || s.nestedIslandActiveChainInterrupted[root] ||
		!s.nestedIslandDirectHeldRHSV2(s.localTypes[root], stmt.Value) {
		return false
	}
	seen := map[*frontend.AssignStmt]bool{}
	for _, prior := range sites {
		if prior == nil {
			return false
		}
		name, direct := prior.Target.(*frontend.IdentExpr)
		if prior == stmt || seen[prior] || !direct || name.Name != root ||
			!s.nestedIslandDirectHeldRHSV2(s.localTypes[root], prior.Value) {
			return false
		}
		seen[prior] = true
	}
	return true
}

// Admit only a directly constructed local or an empty source. A called or
// aliased sum has a different transport proof and stays in quarantine.
func (s *releaseDataflowBoundaryV1) nestedIslandNoneOriginV2(
	typeName string, expr frontend.Expr,
) bool {
	if !s.nestedIslandNoneTypeV2(typeName) {
		return false
	}
	if isNoneReleaseRHSV2(expr) {
		return true
	}
	if IslandOptionalOwnerTypeV2(typeName, s.types) {
		return IslandLiteralBirthV2(expr)
	}
	inner := s.types[s.types[typeName].ElemType]
	if empty, ok := expr.(*frontend.FieldAccessExpr); ok &&
		empty.EnumType == s.types[typeName].ElemType {
		variant, found := inner.CaseMap[empty.Field]
		return found && variant.Ordinal == empty.EnumOrdinal &&
			len(variant.PayloadTypes) == 0
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	variant, found := enumCaseForConstructorV1(call, inner)
	if !found || len(variant.PayloadTypes) != 1 ||
		variant.PayloadTypes[0] != "island" || len(call.Args) != 1 {
		return false
	}
	producer, ok := call.Args[0].(*frontend.CallExpr)
	return ok && producer.Name == "core.island_new"
}

// sumValueStaticallyKnownV1 reports whether the case a sum value holds is
// known where it is bound: an enum constructor, none, a value of the
// optional's element type, or another local of the same sum type. A call
// that returns the sum hides its case, so its leaves have no static birth.
func (s *releaseDataflowBoundaryV1) sumValueStaticallyKnownV1(
	typeName string, expr frontend.Expr,
) bool {
	info := s.types[typeName]
	switch value := expr.(type) {
	case *frontend.NoneLitExpr:
		return info.Kind == TypeOptional
	case *frontend.FieldAccessExpr:
		// A case without a payload, such as Packet.empty.
		if info.Kind == TypeEnum && value.EnumType == typeName {
			return true
		}
		if info.Kind != TypeOptional || value.EnumType != info.ElemType {
			return false
		}
		inner := s.types[info.ElemType]
		if inner == nil || inner.Kind != TypeEnum {
			return false
		}
		variant, found := inner.CaseMap[value.Field]
		return found && variant.Ordinal == value.EnumOrdinal &&
			len(variant.PayloadTypes) == 0
	case *frontend.IdentExpr:
		name := s.localTypes[value.Name]
		return name == typeName || info.Kind == TypeOptional && name == info.ElemType
	case *frontend.StructLitExpr:
		return info.Kind == TypeOptional
	case *frontend.TryExpr:
		call, ok := value.X.(*frontend.CallExpr)
		if !ok || !s.directThrowingAggregateTryV1(value) {
			return false
		}
		name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
		return err == nil && s.funcs[name].ReturnType == typeName
	case *frontend.CallExpr:
		if info.Kind == TypeEnum {
			_, found := enumCaseForConstructorV1(value, info)
			if found {
				return true
			}
		}
		if info.Kind == TypeOptional {
			if element := s.types[info.ElemType]; element != nil && element.Kind == TypeEnum {
				if _, found := enumCaseForConstructorV1(value, element); found {
					return true
				}
			}
		}
		if name, ok := canonicalOwnedAllocationSliceBuiltinReturnType(value.Name); ok {
			return name == info.ElemType
		}
		if info.Kind == TypeOptional && collectionOptionalStringCopyBirthV4(value, info.ElemType) {
			return true
		}
		name, err := resolveCheckedCallName(value.Name, s.funcs, s.module, s.imports, value.At)
		sig, found := s.funcs[name]
		if err != nil || !found || sig.ReleaseLifecycleUnsupported != "" {
			return false
		}
		if sig.ReturnType == info.ElemType {
			return true
		}
		if s.explicitDeferredReleaseV2 && sig.ReturnType == typeName &&
			ManagedBackingBorrowedElement(sig, s.types) {
			return true
		}
		return sig.ReturnType == typeName && sig.ReturnReleaseDescriptor != nil &&
			semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow"
	}
	return false
}

func (s *releaseDataflowBoundaryV1) nestedStatements(stmts []frontend.Stmt) bool {
	s.branchDepth++
	defer func() { s.branchDepth-- }()
	return s.statements(stmts)
}

func (s *releaseDataflowBoundaryV1) expressionHasOwnedAggregateBirthV1(expr frontend.Expr) bool {
	if blockLocalBirthIsAllocationV1(expr) {
		return true
	}
	switch value := expr.(type) {
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if s.expressionHasOwnedAggregateBirthV1(field.Value) {
				return true
			}
		}
	case *frontend.CallExpr:
		name, _ := resolveCheckedCallName(value.Name, s.funcs, s.module, s.imports, value.At)
		sig := s.funcs[name]
		if s.hasManagedBackingConstructor(sig) {
			return true
		}
		leaves, _ := OwnedAllocationLeavesV1(sig.ReturnType, s.types)
		for _, leaf := range leaves {
			if _, aliases := OwnedAllocationReturnSourceV1(sig, leaf, s.types); !aliases &&
				(!OwnedAllocationReturnMayAliasV1(sig, leaf, s.types) ||
					s.canonicalAggregates &&
						AggregateReturnLeafProvenFreshV17(sig, leaf, s.types)) {
				return true
			}
		}
	}
	return false
}

func (s *releaseDataflowBoundaryV1) managedBackingConstructorBirth(
	typeName string, expr frontend.Expr,
) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || !s.explicitDeferredReleaseV2 {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	sig := s.funcs[name]
	return err == nil && sig.ReturnType == typeName && s.hasManagedBackingConstructor(sig)
}

func (s *releaseDataflowBoundaryV1) hasManagedBackingConstructor(sig FuncSig) bool {
	return s.explicitDeferredReleaseV2 && len(ManagedBackingConstructorFields(sig, s.types)) != 0
}

func (s *releaseDataflowBoundaryV1) assignmentNeedsAggregateWritebackV1(
	stmt *frontend.AssignStmt,
) bool {
	if s.globalOwnedWritebackAssignmentV10(stmt) {
		return false
	}
	switch stmt.Target.(type) {
	case *frontend.IdentExpr, *frontend.FieldAccessExpr:
	default:
		return false
	}
	path, found := canonicalOwnershipAccessPath(stmt.Target)
	if !found {
		return false
	}
	root, _, _ := strings.Cut(path, ".")
	if !s.locals[root] {
		if source, ok := canonicalOwnershipAccessPath(stmt.Value); ok {
			name := s.pathTypeV1(source, s.localTypes)
			if typeContainsOwnedAllocationSlice(name, s.types, nil) {
				return true
			}
		}
	}
	name := s.pathTypeV1(path, s.inoutTypes)
	if s.canonicalAggregates && name != "" && s.expressionHasOwnedAggregateBirthV1(stmt.Value) {
		return false
	}
	return !ownedAllocationSliceType(name) &&
		typeContainsOwnedAllocationSlice(name, s.types, nil)
}

func (s *releaseDataflowBoundaryV1) pathTypeV1(path string, roots map[string]string) string {
	root, rest, _ := strings.Cut(path, ".")
	name := roots[root]
	for name != "" && rest != "" {
		info := s.types[name]
		if info == nil || info.Kind != TypeStruct {
			return ""
		}
		field, tail, _ := strings.Cut(rest, ".")
		name = info.FieldMap[field].TypeName
		rest = tail
	}
	return name
}

func (s *releaseDataflowBoundaryV1) expression(expr frontend.Expr) bool {
	if handled, supported := s.borrowArgCallExpressionV2(expr); handled {
		return supported
	}
	if handled, supported := s.consumeArgTryExpressionV2(expr); handled {
		return supported
	}
	switch v := expr.(type) {
	case nil, *frontend.IdentExpr, *frontend.NumberExpr, *frontend.FloatExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		return s.expression(v.Left) && s.expression(v.Right)
	case *frontend.UnaryExpr:
		return s.expression(v.X)
	case *frontend.IndexExpr:
		return s.expression(v.Base) && s.expression(v.Index)
	case *frontend.FieldAccessExpr:
		return s.expression(v.Base)
	case *frontend.ClosureExpr:
		// Creating a noncapturing callback materializes a function symbol.
		// The call boundary still checks the callback's effects and ownership.
		return contextualClosure(v) != nil && len(v.Captures) == 0
	case *frontend.StructLitExpr:
		for _, field := range v.Fields {
			if !s.expression(field.Value) {
				return false
			}
		}
		return true
	case *frontend.CallExpr:
		if handled, supported := s.sendTypedOwnedDataflowV2(v); handled {
			return supported
		}
		if s.closureCollectionObservationCallV12(v) {
			return true
		}
		if s.runtimeCallbackConsumeTransferV12(v) {
			return s.consumeArgCallArgumentsV2(v)
		}
		if s.locals[v.Name] || v.Name == "core.send_typed" {
			return false
		}
		name, _ := resolveCheckedCallName(v.Name, s.funcs, s.module, s.imports, v.At)
		sig := s.funcs[name]
		if !ownedAllocationSliceType(sig.ReturnType) && !s.hasManagedBackingConstructor(sig) {
			leaves, _ := OwnedAllocationLeavesV1(sig.ReturnType, s.types)
			for _, leaf := range leaves {
				if _, exact := OwnedAllocationReturnSourceV1(sig, leaf, s.types); !exact &&
					OwnedAllocationReturnMayAliasV1(sig, leaf, s.types) &&
					!(s.canonicalAggregates &&
						AggregateReturnLeafProvenFreshV17(sig, leaf, s.types)) {
					s.ambiguousAggregateCall = true
					return false
				}
			}
		}
		for destination, summary := range sig.InoutSliceOwnerSummary {
			if destination < 0 || destination >= len(v.Args) {
				continue
			}
			identityTransfer := s.explicitDeferredReleaseV2 &&
				loopCarriedInoutIdentityTransferV12(sig, destination, s.types)
			path, _ := canonicalOwnershipAccessPath(v.Args[destination])
			root, _, _ := strings.Cut(path, ".")
			name := s.pathTypeV1(path, s.localTypes)
			if s.branchDepth != 0 && s.owners[root] && !ownedAllocationSliceType(name) &&
				(!s.canonicalAggregates || !InoutOwnedReleaseWritebackV1(sig, destination)) &&
				!identityTransfer &&
				typeContainsOwnedAllocationSlice(name, s.types, nil) {
				// A conditional writeback can retire only one arm's old claim.
				// The cleanup plan cannot yet preserve that authority at a join.
				s.ambiguousAggregateCall = true
				return false
			}
			for _, sources := range summary {
				for _, source := range sources {
					if source.ParamIndex < 0 || source.ParamIndex >= len(v.Args) {
						continue
					}
					path, _ := canonicalOwnershipAccessPath(v.Args[source.ParamIndex])
					owner, _, _ := strings.Cut(path, ".")
					if (s.inout[root] && s.owners[owner] ||
						semanticStringAt(sig.ParamOwnership, source.ParamIndex) == "consume") &&
						(!s.canonicalAggregates || !InoutOwnedReleaseWritebackV1(sig, destination)) &&
						!identityTransfer {
						return false
					}
				}
			}
		}
		return s.consumeArgCallArgumentsV2(v)
	case *frontend.MatchExpr:
		if !s.expression(v.Value) {
			return false
		}
		for _, arm := range v.Cases {
			if !s.expression(arm.Guard) || !s.expression(arm.Value) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		if !s.expression(v.Call) {
			return false
		}
		for _, arm := range v.Cases {
			if !s.expression(arm.Guard) || !s.expression(arm.Value) {
				return false
			}
		}
		return true
	default:
		// Nested and non-direct tries remain outside this proof's unwind CFG.
		// Managed closures, await and unknown expression forms are unsupported.
		return false
	}
}

// A direct try has one success result and one propagating error edge. PLIR
// materializes both edges. Keep nested tries outside this lane: a partial
// aggregate literal can own fields before its later throwing field is read.
func (s *releaseDataflowBoundaryV1) directThrowingAggregateTryV1(
	expr frontend.Expr,
) bool {
	if !s.canonicalAggregates {
		return false
	}
	try, ok := expr.(*frontend.TryExpr)
	if !ok || try == nil {
		return false
	}
	call, ok := try.X.(*frontend.CallExpr)
	if !ok || call == nil || s.locals[call.Name] {
		return false
	}
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	if !found || sig.ThrowsType == "" || sig.Async ||
		!sig.ReleaseContractLocal ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		ownedAllocationSliceType(sig.ReturnType) {
		return false
	}
	if s.throwingHeapSumFrameTryV12(sig, call) ||
		s.throwingSingleHeapSumTryV3(sig, call) {
		return true
	}
	leaves, supported := OwnedReleaseLeavesV2(sig.ReturnType, s.types)
	if !supported || len(leaves) == 0 {
		if !canonicalNestedThrowingResultDescriptorV2(
			sig.ReturnType, sig.ReturnReleaseDescriptor, s.types) {
			return false
		}
		if _, supported = OwnedReleaseSumLeavesV2(sig.ReturnType, s.types); !supported {
			return false
		}
		guarded, supported := OwnedReleaseGuardedLeavesV2(sig.ReturnType, s.types)
		if !supported {
			return false
		}
		for _, leaf := range guarded {
			if leaf.TypeName == "island" && len(leaf.Guards) > 1 {
				leaves = []OwnedAllocationLeafV1{leaf.OwnedAllocationLeafV1}
				break
			}
		}
		if len(leaves) == 0 {
			return false
		}
	}
	if sig.ReleaseLifecycleUnsupported != "" {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		if semanticNormalizeOwnership(ownership) == "consume" ||
			semanticNormalizeOwnership(ownership) == "inout" {
			return false
		}
	}
	return s.expression(call)
}

func loopLocalExprMentionsNameV1(expr frontend.Expr, name string) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr:
		return value.Name == name
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr:
		return false
	case *frontend.BinaryExpr:
		return loopLocalExprMentionsNameV1(value.Left, name) ||
			loopLocalExprMentionsNameV1(value.Right, name)
	case *frontend.UnaryExpr:
		return loopLocalExprMentionsNameV1(value.X, name)
	case *frontend.IndexExpr:
		return loopLocalExprMentionsNameV1(value.Base, name) ||
			loopLocalExprMentionsNameV1(value.Index, name)
	case *frontend.FieldAccessExpr:
		return loopLocalExprMentionsNameV1(value.Base, name)
	case *frontend.CallExpr:
		if value.Name == name {
			return true
		}
		for _, arg := range value.Args {
			if loopLocalExprMentionsNameV1(arg, name) {
				return true
			}
		}
		return false
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if loopLocalExprMentionsNameV1(field.Value, name) {
				return true
			}
		}
		return false
	case *frontend.CatchExpr:
		// The same decomposition as the match arm below, over a catch's call
		// and arms. A payload pattern can shadow the name inside one arm's
		// value; counting a read there as a mention anyway only ever refuses
		// more, which is the safe direction.
		if value.ErrorLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameV1(value.Call, name) {
			return true
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if loopLocalExprMentionsNameV1(catchCase.Guard, name) ||
				loopLocalExprMentionsNameV1(catchCase.Value, name) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		// A match expression reads its scrutinee, then the guard and the value
		// of whichever arm accepts. Those are all of it, so decomposing them is
		// complete. A pattern that binds a payload name equal to the one asked
		// about shadows it inside that arm's value, and a read there names a
		// different value; counting it as a mention anyway only ever refuses
		// more, which is the safe direction.
		if value.ScrutineeLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameV1(value.Value, name) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if loopLocalExprMentionsNameV1(matchCase.Guard, name) ||
				loopLocalExprMentionsNameV1(matchCase.Value, name) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func loopLocalStmtMentionsNameOutsideElementPathV1(
	stmt frontend.Stmt,
	name string,
) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		// Redeclaring the name inside the window would give the drop a second
		// birth to close, which this proof does not cover.
		return value.Name == name ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name)
	case *frontend.AssignStmt:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Target, name) ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name)
	case *frontend.ExprStmt:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Expr, name)
	case *frontend.PrintStmt:
		// `print(a)` hands the buffer itself to the runtime, and `print(a[0])`
		// hands it an element. The expression walker separates the two.
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name)
	case *frontend.DropStmt:
		// A second drop inside the window is a double free, and dropping any
		// path rooted at the owner closes part of a lifecycle this proof
		// already resolved.
		return loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.ReturnStmt:
		// Returning anything rooted at the owner moves it across the function
		// signature, which the loop proof cannot speak for.
		return loopLocalExprMentionsNameV1(value.Value, name)
	default:
		return true
	}
}

func releaseLifecycleCrossesFunctionSignatureV1(
	sig FuncSig,
	types map[string]*TypeInfo,
) bool {
	for index, typeName := range sig.ParamTypes {
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if ownership != "consume" && ownership != "inout" {
			continue
		}
		if semanticTypeNeedsReleaseLifecycleV1(typeName, types) {
			return true
		}
	}
	if semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) {
		return true
	}
	return semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, types)
}

func releaseQuarantineStmtIsStraightLineV1(stmt frontend.Stmt) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	case *frontend.AssignStmt:
		// The target is an expression too, and a compound assignment keeps its
		// original right-hand side in a second field. Both can hide control
		// flow, so neither may go unjudged.
		return !releaseQuarantineExprContainsControlFlow(value.Target) &&
			!releaseQuarantineExprContainsControlFlow(value.Value) &&
			!releaseQuarantineExprContainsControlFlow(value.CompoundValue)
	case *frontend.ExprStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Expr)
	case *frontend.PrintStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	case *frontend.DropStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	case *frontend.ReturnStmt:
		return !releaseQuarantineExprContainsControlFlow(value.Value)
	default:
		return false
	}
}

func loopLocalExprMentionsNameOutsideElementPathV1(
	expr frontend.Expr,
	name string,
) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr:
		return value.Name == name
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr:
		return false
	case *frontend.BinaryExpr:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Left, name) ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Right, name)
	case *frontend.UnaryExpr:
		return loopLocalExprMentionsNameOutsideElementPathV1(value.X, name)
	case *frontend.IndexExpr:
		// The index operand is a separate value; only the base reads through
		// the owner, and only when it names the owner directly. A base that is
		// some larger expression, such as a call that takes the owner, is still
		// walked.
		if !loopLocalExprIsNameV1(value.Base, name) &&
			loopLocalExprMentionsNameOutsideElementPathV1(value.Base, name) {
			return true
		}
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Index, name)
	case *frontend.FieldAccessExpr:
		if loopLocalExprIsNameV1(value.Base, name) {
			return false
		}
		return loopLocalExprMentionsNameOutsideElementPathV1(value.Base, name)
	case *frontend.CallExpr:
		if value.Name == name {
			return true
		}
		for _, arg := range value.Args {
			if loopLocalExprMentionsNameOutsideElementPathV1(arg, name) {
				return true
			}
		}
		return false
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if loopLocalExprMentionsNameOutsideElementPathV1(field.Value, name) {
				return true
			}
		}
		return false
	case *frontend.CatchExpr:
		// A catch reads its call, then the guard and the value of whichever
		// arm accepts the error. The two locals it names -- the success result
		// and the bound error -- are read the same way the match walker reads
		// its scrutinee and result.
		if value.ErrorLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Call, name) {
			return true
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if loopLocalExprMentionsNameOutsideElementPathV1(
				catchCase.Guard,
				name,
			) ||
				loopLocalExprMentionsNameOutsideElementPathV1(
					catchCase.Value,
					name,
				) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		// The scrutinee, then one arm's guard and value: that is everything a
		// match expression reads. Each is put to the same element-path
		// question, so `a[i]` inside an arm stays a read through the owner and
		// a bare `a` there stays a mention of the owner itself.
		if value.ScrutineeLocal == name || value.ResultLocal == name ||
			loopLocalExprMentionsNameOutsideElementPathV1(value.Value, name) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if loopLocalExprMentionsNameOutsideElementPathV1(
				matchCase.Guard,
				name,
			) ||
				loopLocalExprMentionsNameOutsideElementPathV1(
					matchCase.Value,
					name,
				) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func loopLocalExprIsNameV1(expr frontend.Expr, name string) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && ident.Name == name
}

func loopLocalStmtMentionsNameV1(stmt frontend.Stmt, name string) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		return value.Name == name || loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.AssignStmt:
		return loopLocalExprMentionsNameV1(value.Target, name) ||
			loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.ExprStmt:
		return loopLocalExprMentionsNameV1(value.Expr, name)
	case *frontend.PrintStmt:
		return loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.DropStmt:
		return loopLocalExprMentionsNameV1(value.Value, name)
	case *frontend.ReturnStmt:
		return loopLocalExprMentionsNameV1(value.Value, name)
	default:
		return true
	}
}

func blockLocalBirthIsAllocationV1(expr frontend.Expr) bool {
	call, isCall := expr.(*frontend.CallExpr)
	return isCall && ownedAllocationSliceBuiltin(call.Name)
}

func blockLocalBirthIsStringV1(expr frontend.Expr) bool {
	call, isCall := expr.(*frontend.CallExpr)
	return isCall && canonicalOwnedStringBirthV1(call.Name)
}

func coreBuiltinStaysACallV1(name string) bool {
	return strings.HasPrefix(name, "core.surface_") ||
		strings.HasPrefix(name, "core.net_")
}
