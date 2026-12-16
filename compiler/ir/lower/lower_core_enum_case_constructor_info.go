package lower

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
	corerangeproof "tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func enumCaseConstructorInfo(
	call *frontend.CallExpr,
	destType string,
	types map[string]*semantics.TypeInfo,
) (string, semantics.EnumCaseInfo, bool) {
	if call == nil {
		return "", semantics.EnumCaseInfo{}, false
	}
	candidateTypes := []string(nil)
	if call.ResolvedType != "" {
		candidateTypes = append(candidateTypes, call.ResolvedType)
	}
	if destType != "" && destType != call.ResolvedType {
		candidateTypes = append(candidateTypes, destType)
	}
	parts := strings.Split(call.Name, ".")
	caseName := ""
	if len(parts) >= 2 {
		caseName = parts[len(parts)-1]
		typeName := strings.Join(parts[:len(parts)-1], ".")
		if typeName != "" && typeName != call.ResolvedType && typeName != destType {
			candidateTypes = append(candidateTypes, typeName)
		}
	}
	for _, typeName := range candidateTypes {
		info, ok := types[typeName]
		if !ok || info == nil || info.Kind != semantics.TypeEnum {
			continue
		}
		if caseName == "" {
			continue
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok {
			continue
		}
		return typeName, caseInfo, true
	}
	return "", semantics.EnumCaseInfo{}, false
}

func structLiteralOwnedReturnSourceInType(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	known map[string]ownedReturnSummary,
	allocLocals map[string]int,
	visiting map[string]bool,
) (string, int, []string, int, bool) {
	lit, ok := expr.(*frontend.StructLitExpr)
	if !ok || lit == nil {
		return "", 0, nil, 0, false
	}
	destOwnedSlot, ok := ownedReturnStorageSlot(destType, types)
	if !ok {
		return "", 0, nil, 0, false
	}
	info, ok := types[destType]
	if !ok || info == nil || info.Kind != semantics.TypeStruct {
		return "", 0, nil, 0, false
	}
	if visiting[destType] {
		return "", 0, nil, 0, false
	}
	visiting[destType] = true
	defer delete(visiting, destType)

	fieldValues := make(map[string]frontend.Expr, len(lit.Fields))
	for _, field := range lit.Fields {
		fieldValues[field.Name] = field.Value
	}
	for _, field := range info.Fields {
		fieldOwnedSlot, ok := ownedReturnStorageSlot(field.TypeName, types)
		if !ok || fieldOwnedSlot < 0 || fieldOwnedSlot >= field.SlotCount {
			continue
		}
		destSlot := field.Offset + fieldOwnedSlot
		if destSlot != destOwnedSlot {
			continue
		}
		value, ok := fieldValues[field.Name]
		if !ok {
			return "", 0, nil, 0, false
		}
		if field.TypeName == "ptr" && isDirectAllocBytesCall(value) {
			return "", destSlot, []string{field.Name}, fieldOwnedSlot, true
		}
		source, sourceSlot, ok := directOwnedReturnSource(
			value,
			funcs,
			known,
			allocLocals,
		)
		if ok && sourceSlot == fieldOwnedSlot {
			return source, destSlot, []string{field.Name}, fieldOwnedSlot, true
		}
		nestedSource,
			nestedSlot,
			nestedPath,
			nestedFieldSlot,
			nestedOK := structLiteralOwnedReturnSourceInType(

			value,

			field.TypeName,

			funcs,

			types,

			known,

			allocLocals,

			visiting,
		)
		if !nestedOK || nestedSlot != fieldOwnedSlot {
			return "", 0, nil, 0, false
		}
		return nestedSource,
			destSlot,
			append([]string{field.Name}, nestedPath...),
			nestedFieldSlot,
			true
	}
	return "", 0, nil, 0, false
}

func ownedReturnStorageType(
	typeName string,
	types map[string]*semantics.TypeInfo,
) bool {
	_, ok := ownedReturnStorageSlot(typeName, types)
	return ok
}

func ownedReturnStorageSlot(
	typeName string,
	types map[string]*semantics.TypeInfo,
) (int, bool) {
	return ownedReturnStorageSlotInType(typeName, types, map[string]bool{})
}

func ownedStorageSlotCount(typeName string, types map[string]*semantics.TypeInfo) int {
	return ownedStorageSlotCountInType(typeName, types, map[string]bool{})
}

func ownedStorageSlotCountInType(
	typeName string,
	types map[string]*semantics.TypeInfo,
	visiting map[string]bool,
) int {
	if typeName == "ptr" {
		return 1
	}
	info, ok := types[typeName]
	if !ok || info == nil {
		return 0
	}
	if visiting[typeName] {
		return 0
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)

	switch info.Kind {
	case semantics.TypeStruct:
		count := 0
		for _, field := range info.Fields {
			count += ownedStorageSlotCountInType(field.TypeName, types, visiting)
			if count > 1 {
				return 2
			}
		}
		return count
	case semantics.TypeOptional:
		return ownedStorageSlotCountInType(info.ElemType, types, visiting)
	case semantics.TypeEnum:
		seenSlots := map[int]struct{}{}
		for _, enumCase := range info.EnumCases {
			payloadOffset := 1
			for i, payloadType := range enumCase.PayloadTypes {
				payloadSlots := 1
				if i < len(enumCase.PayloadSlots) {
					payloadSlots = enumCase.PayloadSlots[i]
				}
				payloadCount := ownedStorageSlotCountInType(
					payloadType,
					types,
					visiting,
				)
				if payloadCount > 1 {
					return 2
				}
				if payloadCount == 1 {
					payloadOwnedSlot, ok := ownedReturnStorageSlotInType(
						payloadType,
						types,
						visiting,
					)
					if ok && payloadOwnedSlot >= 0 && payloadOwnedSlot < payloadSlots {
						seenSlots[payloadOffset+payloadOwnedSlot] = struct{}{}
						if len(seenSlots) > 1 {
							return 2
						}
					}
				}
				payloadOffset += payloadSlots
			}
		}
		return len(seenSlots)
	default:
		return 0
	}
}

func optionalOwnedReturnTagSlot(
	typeName string,
	types map[string]*semantics.TypeInfo,
) int {
	info, ok := types[typeName]
	if !ok || info == nil || info.Kind != semantics.TypeOptional {
		return -1
	}
	elemSlot, ok := ownedReturnStorageSlot(info.ElemType, types)
	if !ok || elemSlot < 0 || elemSlot >= info.SlotCount-1 {
		return -1
	}
	return info.SlotCount - 1
}

func conditionalOwnedReturnGuardSlot(
	typeName string,
	returnSlot int,
	types map[string]*semantics.TypeInfo,
) (int, bool) {
	if tagSlot := optionalOwnedReturnTagSlot(typeName, types); tagSlot >= 0 {
		return tagSlot, true
	}
	info, ok := types[typeName]
	if !ok || info == nil || info.Kind != semantics.TypeEnum || returnSlot <= 0 ||
		returnSlot >= info.SlotCount {
		return -1, false
	}
	return 0, true
}

func ownedThrowStorageSlot(
	typeName string,
	types map[string]*semantics.TypeInfo,
) (int, bool) {
	if slot, ok := ownedReturnStorageSlot(typeName, types); ok {
		return slot, true
	}
	info, ok := types[typeName]
	if !ok || info == nil || info.Kind != semantics.TypeOptional {
		return 0, false
	}
	elemSlot, ok := ownedReturnStorageSlot(info.ElemType, types)
	if !ok || elemSlot < 0 || elemSlot >= info.SlotCount-1 {
		return 0, false
	}
	return elemSlot, true
}

func ownedReturnStorageSlotInType(
	typeName string,
	types map[string]*semantics.TypeInfo,
	visiting map[string]bool,
) (int, bool) {
	if typeName == "ptr" {
		return 0, true
	}
	info, ok := types[typeName]
	if !ok || info == nil {
		return 0, false
	}
	if visiting[typeName] {
		return 0, false
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)

	if info.Kind == semantics.TypeEnum {
		ownedSlot := -1
		for _, enumCase := range info.EnumCases {
			payloadOffset := 1
			for i, payloadType := range enumCase.PayloadTypes {
				payloadSlots := 1
				if i < len(enumCase.PayloadSlots) {
					payloadSlots = enumCase.PayloadSlots[i]
				}
				payloadOwnedSlot, ok := ownedReturnStorageSlotInType(
					payloadType,
					types,
					visiting,
				)
				if ok {
					if payloadOwnedSlot < 0 || payloadOwnedSlot >= payloadSlots {
						return 0, false
					}
					absoluteSlot := payloadOffset + payloadOwnedSlot
					if ownedSlot >= 0 && ownedSlot != absoluteSlot {
						return 0, false
					}
					ownedSlot = absoluteSlot
				}
				payloadOffset += payloadSlots
			}
		}
		if ownedSlot < 0 || ownedSlot >= info.SlotCount {
			return 0, false
		}
		return ownedSlot, true
	}
	if info.Kind == semantics.TypeOptional {
		elemSlot, ok := ownedReturnStorageSlotInType(info.ElemType, types, visiting)
		if !ok || elemSlot < 0 || elemSlot >= info.SlotCount-1 {
			return 0, false
		}
		return elemSlot, true
	}
	if info.Kind != semantics.TypeStruct {
		return 0, false
	}

	ownedSlot := -1
	for _, field := range info.Fields {
		fieldSlot, ok := ownedReturnStorageSlotInType(field.TypeName, types, visiting)
		if !ok {
			continue
		}
		if fieldSlot < 0 || fieldSlot >= field.SlotCount {
			continue
		}
		absoluteSlot := field.Offset + fieldSlot
		if ownedSlot >= 0 {
			return 0, false
		}
		ownedSlot = absoluteSlot
	}
	if ownedSlot < 0 || ownedSlot >= info.SlotCount {
		return 0, false
	}
	return ownedSlot, true
}

type functionCallTargets struct {
	callable map[string][]string
	dynamic  map[string]string
}

func lowerCheckedFunc(
	fn semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo,
	funcs map[string]semantics.FuncSig,
	globals map[string]semantics.GlobalInfo,
	stagedTarget typedTaskStagedTarget,
	callableParamTargets map[string][]string,
) (ir.IRFunc, error) {
	return lowerCheckedFuncWithOptions(
		fn,
		types,
		nil,
		funcs,
		globals,
		stagedTarget,
		&functionCallTargets{callable: callableParamTargets},
		nil,
		nil,
		nil,
		Options{},
		nil,
		nil,
		corerangeproof.CallBoundaryLenProof{},
		corerangeproof.HelperSummaryProof{},
		corerangeproof.HelperOffsetProof{},
	)
}

func lowerCheckedFuncWithOptions(
	fn semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo,
	descriptors []releasecontract.ReleaseDescriptorV1,
	funcs map[string]semantics.FuncSig,
	globals map[string]semantics.GlobalInfo,
	stagedTarget typedTaskStagedTarget,
	targets *functionCallTargets,
	ownedReturnSummaries map[string]ownedReturnSummary,
	ownedThrowSummaries map[string]ownedThrowSummary,
	rawPointerReturnParams map[string]int,
	opt Options,
	canonicalRelease *canonicalReleaseFunction,
	allocationPlan map[string]allocplan.Allocation,
	callBoundaryProof corerangeproof.CallBoundaryLenProof,
	helperSummaryProof corerangeproof.HelperSummaryProof,
	helperOffsetProof corerangeproof.HelperOffsetProof,
) (ir.IRFunc, error) {
	sig, ok := funcs[fn.Name]
	if !ok {
		return ir.IRFunc{}, fmt.Errorf(
			"function '%s' missing semantic contract signature",
			fn.Name,
		)
	}
	physicalOwnerTokenABI, err := deriveProgramCallABI(
		fn.Name,
		sig,
		types,
		descriptors,
		opt.Target,
		opt.PhysicalOwnerTokenABI,
		funcs,
	)
	if err != nil {
		return ir.IRFunc{}, err
	}
	logicalParamSlots := fn.ParamSlots
	if physicalOwnerTokenABI != nil {
		hidden := physicalParamSlots(logicalParamSlots, physicalOwnerTokenABI) -
			logicalParamSlots
		if hidden < 0 {
			return ir.IRFunc{}, fmt.Errorf(
				"function '%s' physical parameter layout underflow",
				fn.Name,
			)
		}
		fn = shiftCheckedFuncLocalsForCallABIV3(
			fn,
			physicalOwnerTokenABI,
			canonicalRelease,
		)
	}
	throwSuccessSlots := 0
	throwErrorSlots := 0
	throwCompact := false
	throwScratchBase := 0
	if fn.ThrowsType != "" {
		var err error
		throwSuccessSlots, throwErrorSlots, throwCompact, err = throwingLayout(
			fn.ReturnType,
			fn.ThrowsType,
			types,
		)
		if err != nil {
			return ir.IRFunc{}, err
		}
		if physicalOwnerTokenABI != nil && physicalOwnerTokenABI.contract.Throws {
			throwCompact = false
		}
		throwScratchBase = fn.LocalSlots - throwErrorSlots
		if throwScratchBase < 0 {
			return ir.IRFunc{}, fmt.Errorf(
				"internal error: invalid throwing scratch layout for '%s'",
				fn.Name,
			)
		}
	}
	policy := runtimePolicyFromClauses(fn.Decl.SemanticClauses)
	var callableParamTargets map[string][]string
	var dynamicDispatchTypes map[string]string
	if targets != nil {
		callableParamTargets = targets.callable
		if !policy.hasBudget && policy.consentParam == "" && canLowerDirectBranches(canonicalRelease) {
			dynamicDispatchTypes = targets.dynamic
		}
	}
	localSlots := fn.LocalSlots
	budgetLocal := -1
	if policy.hasBudget {
		budgetLocal = localSlots
		localSlots++
	}
	effectiveReturnSlots := fn.ReturnSlots
	if stagedTarget.SlotCount > 4 {
		effectiveReturnSlots = 1
	}
	inoutReturnLocals := []inoutReturnLocal(nil)
	if fn.ThrowsType == "" && stagedTarget.SlotCount <= 4 {
		var err error
		inoutReturnLocals, err = collectInoutReturnLocals(fn)
		if err != nil {
			return ir.IRFunc{}, err
		}
	}
	abiReturnSlots := effectiveReturnSlots + inoutReturnSlotCount(inoutReturnLocals)
	if physicalOwnerTokenABI != nil {
		abiReturnSlots = physicalOwnerTokenABI.contract.ResultSlotCount
	}
	var scalarRecordLets map[*frontend.LetStmt]*scalarRecordLet
	if opt.ScalarRecordLowering && !policy.hasBudget && policy.consentParam == "" &&
		!opt.OwnedAllocDropLowering && canLowerDirectBranches(canonicalRelease) {
		scalarRecordLets = collectScalarRecordLets(fn, types)
	}
	scratch := takeInstrScratch()
	l := &lowerer{
		instrs:           scratch.instrs,
		functionName:     fn.Name,
		locals:           fn.Locals,
		scopeDropParams:  fn.Decl.Params,
		actorState:       fn.ActorState,
		globals:          globals,
		arrayColumns:     opt.ArrayColumns,
		columnBytes:      columnarBytesBySlot(globals, opt.ArrayColumns),
		scalarRecordLets: scalarRecordLets,
		columnarLocalUses: collectRecordLocalUses(
			fn.Decl.Body, len(opt.ArrayColumns) != 0 && policy.consentParam == "",
		),
		directBranchLowering: opt.DirectBranchLowering && !policy.hasBudget &&
			policy.consentParam == "" && !opt.OwnedAllocDropLowering &&
			canLowerDirectBranches(canonicalRelease),
		loopPrefixSpecialization:   opt.LoopPrefixSpecialization,
		types:                      types,
		releaseDescriptors:         descriptors,
		funcs:                      funcs,
		imports:                    fn.Imports,
		module:                     fn.Module,
		stableIndexProofs:          corerangeproof.CollectStableIndexProofs(fn, types),
		localSlots:                 localSlots,
		returnType:                 fn.ReturnType,
		throwsType:                 fn.ThrowsType,
		returnSlots:                effectiveReturnSlots,
		abiReturnSlots:             abiReturnSlots,
		inoutReturnLocals:          inoutReturnLocals,
		throwSuccessSlots:          throwSuccessSlots,
		throwErrorSlots:            throwErrorSlots,
		throwCompact:               throwCompact,
		throwScratchBase:           throwScratchBase,
		budgetFailLabel:            -1,
		privacyFailLabel:           -1,
		privacyStatusLocal:         -1,
		budgetEnabled:              policy.hasBudget,
		budgetLocal:                budgetLocal,
		discardLocal:               -1,
		copyViewBase:               -1,
		budgetScratchBase:          -1,
		stagedTaskTarget:           stagedTarget,
		callableParamTargets:       callableParamTargets,
		dynamicDispatchTypes:       dynamicDispatchTypes,
		ownedReturnSummaries:       ownedReturnSummaries,
		ownedThrowSummaries:        ownedThrowSummaries,
		rawPointerReturnParams:     rawPointerReturnParams,
		allocationPlan:             allocationPlan,
		stackAllocationLowering:    opt.StackAllocationLowering,
		functionTempRegionLowering: opt.FunctionTempRegionLowering,
		ownedAllocDropLowering:     opt.OwnedAllocDropLowering,
		canonicalRelease:           canonicalRelease,
		aggregateDropOwners:        fn.AggregateDropOwners,
		futureWaitTypes:            fn.FutureWaitTypes,
		cOperations:                fn.COperations,

		surfaceTextTemplateOrdinalsV1: fn.SurfaceTextTemplateOrdinalsV1,

		consumeArgTemporariesV2: newConsumeArgTemporaryLoweringV2(
			semantics.BorrowArgTemporaryStorageV2(fn),
		),
		sendTypedOwnedV2: checkedSendTypedLoweringV2(fn),

		surfaceInspectorEnabled:    opt.SurfaceInspectorEnabled,
		ownedLocalScopeDepth:       map[int]int{},
		movedOwnedLocals:           map[int]int{},
		nonOwnedEnumLocalTags:      map[int]int32{},
		scalarSlices:               map[string]scalarSliceLocal{},
		islandSliceLocals:          map[string]string{},
		rawPtrOffsetLocals:         map[int]rawPtrOffsetLocal{},
		rawPtrAllocationBytes:      map[int]int64{},
		memoryRawBorrowLocals:      map[int]memoryRawBorrowBindingV1{},
		islandLocalAliases:         map[string]string{},
		zeroLocals:                 map[string]bool{},
		constIntLocals:             map[string]int64{},
		lenBoundLocals:             map[string]string{},
		callBoundaryLenProof:       callBoundaryProof,
		helperSummaryProof:         helperSummaryProof,
		helperOffsetProof:          helperOffsetProof,
		externalSliceLocals:        map[string]bool{},
		invalidSliceLocals:         map[string]bool{},
		islandSliceOwnerTokens:     map[string]int{},
		callResultOwnerTokens:      map[*frontend.CallExpr]int{},
		collectionTakeOwnerTokens:  map[*frontend.IndexExpr]int{},
		callErrorOwnerTokens:       map[*frontend.CallExpr]int{},
		callResultMemoryRawBorrows: map[*frontend.CallExpr]memoryRawBorrowBindingV1{},
		physicalOwnerTokenABI:      physicalOwnerTokenABI,
		portableTodex:              opt.PortableTodex,
		physicalOwnerTokenEnabled:  opt.PhysicalOwnerTokenABI,
		explicitMemoryRuntimeV2:    fn.ExplicitMemoryRuntimeV2,
		memoryDomainLocal:          -1,
		allocatorAuthorityLocal:    -1,
		privacyContextBaseLocal:    -1,
		target:                     opt.Target,
		trackIslandSliceOwners: stmtsContainExplicitIslandFinalizer(fn.Decl.Body) ||
			physicalOwnerTokenABI != nil &&
				len(physicalOwnerTokenABI.contract.OwnerTokens.Lanes) != 0 ||
			opt.PhysicalOwnerTokenABI,
	}
	// The function keeps a copy; the buffer goes back on every way out.
	defer func() {
		scratch.giveBack(l.instrs)
		l.instrs = nil
	}()
	if physicalOwnerTokenABI != nil &&
		physicalOwnerTokenABI.contract.RequiresMemDomain {
		l.memoryDomainLocal = physicalMetadataLocalSlot(
			physicalOwnerTokenABI,
			physicalOwnerTokenABI.contract.MemoryDomainSlot,
		)
		l.allocatorAuthorityLocal =
			physicalMetadataLocalSlot(
				physicalOwnerTokenABI,
				physicalOwnerTokenABI.contract.AllocatorAuthoritySlot,
			)
	}
	if physicalOwnerTokenABI != nil &&
		physicalOwnerTokenABI.contract.RequiresPrivacyContext {
		l.privacyContextBaseLocal = physicalMetadataLocalSlot(
			physicalOwnerTokenABI,
			physicalOwnerTokenABI.contract.PrivacyContextBaseSlot,
		)
	}
	if err := l.installLinuxX64ParamRawPointerBounds(
		fn,
		physicalOwnerTokenABI,
	); err != nil {
		return ir.IRFunc{}, err
	}
	if err := l.installLinuxX64ParamOwnerTokens(
		fn,
		physicalOwnerTokenABI,
		canonicalRelease,
	); err != nil {
		return ir.IRFunc{}, err
	}
	if err := canonicalRelease.installTokenLocals(l); err != nil {
		return ir.IRFunc{}, err
	}
	l.ownedParams = canonicalRelease.appendOwnedParams(l.ownedParams)
	if policy.hasBudget {
		l.budgetFailLabel = l.newLabel()
		l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: policy.budget, Pos: fn.Decl.Pos})
		l.emitRaw(
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: budgetLocal, Pos: fn.Decl.Pos},
		)
	}
	if policy.consentParam != "" {
		l.privacyFailLabel = l.newLabel()
		l.privacyStatusLocal = l.allocScratchSlots(1)
		info, ok := l.locals[policy.consentParam]
		if !ok {
			return ir.IRFunc{}, fmt.Errorf(
				"%s: semantic clause 'consent' references unknown local '%s' during lowering",
				frontend.FormatPos(fn.Decl.Pos),
				policy.consentParam,
			)
		}
		if info.SlotCount != runtimeabi.PrivacyConsentTokenSlotsV1 {
			return ir.IRFunc{}, fmt.Errorf(
				"%s: semantic clause 'consent' expects %d-slot ConsentTokenV1 parameter '%s'",
				frontend.FormatPos(fn.Decl.Pos),
				runtimeabi.PrivacyConsentTokenSlotsV1,
				policy.consentParam,
			)
		}
		for slot := 0; slot < runtimeabi.PrivacyConsentTokenSlotsV1; slot++ {
			l.emitRaw(ir.IRInstr{
				Kind:  ir.IRLoadLocal,
				Local: info.Base + slot,
				Pos:   fn.Decl.Pos,
			})
		}
		l.emitRaw(ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     runtimeabi.PrivacyTokenConsumeSymbolV1,
			ArgSlots: runtimeabi.PrivacyConsentTokenSlotsV1,
			RetSlots: 1,
			Pos:      fn.Decl.Pos,
		})
		l.emitRaw(ir.IRInstr{
			Kind:  ir.IRStoreLocal,
			Local: l.privacyStatusLocal,
			Pos:   fn.Decl.Pos,
		})
		l.emitRaw(ir.IRInstr{
			Kind:  ir.IRLoadLocal,
			Local: l.privacyStatusLocal,
			Pos:   fn.Decl.Pos,
		})
		l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: fn.Decl.Pos})
		l.emitRaw(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: fn.Decl.Pos})
		l.emitRaw(
			ir.IRInstr{
				Kind:  ir.IRJmpIfZero,
				Label: l.privacyFailLabel,
				Pos:   fn.Decl.Pos,
			},
		)
	}
	policyPrefixEnd := len(l.instrs)
	for _, param := range fn.Decl.Params {
		if info, ok := l.locals[param.Name]; ok {
			l.rememberOwnedLocalScopeDepth(info)
		}
	}
	if err := l.lowerBlock(fn.Decl.Body, fn.Decl.Pos); err != nil {
		return ir.IRFunc{}, err
	}
	if l.budgetFailLabel >= 0 {
		l.emitBudgetFailureHandler(fn.Decl.Pos)
	}
	if l.privacyFailLabel >= 0 {
		l.emitPrivacyFailureHandler(fn.Decl.Pos)
	}
	irPolicy := ir.IRPolicy{
		HasBudget:    policy.hasBudget,
		Budget:       policy.budget,
		BudgetLocal:  budgetLocal,
		HasConsent:   policy.consentParam != "",
		ConsentLocal: -1,
		FailLabel:    l.budgetFailLabel,
	}
	if policy.consentParam != "" {
		irPolicy.ConsentLocal = l.locals[policy.consentParam].Base
		if !policy.hasBudget {
			// Preserve the stable IRPolicy v1 shape: on consent-only functions
			// FailLabel names the privacy denial handler. When budget is also
			// present, its handler remains the public FailLabel and the consent
			// guard carries its distinct target in the instruction stream.
			irPolicy.FailLabel = l.privacyFailLabel
		}
	}
	contractDigest, err := semantics.FunctionContractDigest(fn.Name, sig)
	if err != nil {
		return ir.IRFunc{}, fmt.Errorf(
			"function '%s' semantic contract digest: %w",
			fn.Name,
			err,
		)
	}
	if len(l.islandSliceTokenInits) != 0 {
		l.canonicalRelease.shiftCollectionNestedSitesV7(policyPrefixEnd, len(l.islandSliceTokenInits))
		l.canonicalRelease.shiftLeafPlanSitesV1(policyPrefixEnd, len(l.islandSliceTokenInits))
	}
	instrs := loweredInstrs(l.instrs, policyPrefixEnd, l.islandSliceTokenInits)
	if checkedFunctionUsesMemoryLanguageV1(fn, sig, types) {
		if len(instrs) == 0 {
			return ir.IRFunc{}, fmt.Errorf(
				"function '%s' uses the raw Memory language ABI but emitted no requirement-bearing IR",
				fn.Name,
			)
		}
		instrs[0].RequirementUses |= ir.IRRequirementUsesMemoryV1
	}
	localScalarKinds := irLocalScalarKindsV1(fn.Locals, l.localSlots, types)
	for local, kind := range l.storageScratchKinds {
		localScalarKinds[local] = kind
	}
	if physicalOwnerTokenABI != nil {
		markLinuxX64CallABIMetadataScalarKindsV3(
			localScalarKinds,
			physicalOwnerTokenABI,
		)
	}
	paramSlots := physicalParamSlots(logicalParamSlots, physicalOwnerTokenABI)
	paramScalarKinds := append([]ir.IRScalarKindV1(nil), localScalarKinds[:paramSlots]...)
	returnScalarKinds := irPhysicalReturnScalarKindsV3(
		sig,
		physicalOwnerTokenABI,
		l.abiReturnSlots,
		types,
	)
	exportABI, err := cExportABI(fn, sig, types, opt.Target, paramSlots, l.abiReturnSlots)
	if err != nil {
		return ir.IRFunc{}, err
	}
	out := ir.IRFunc{
		Name:                   fn.Name,
		Driver:                 fn.Decl.Driver,
		ExportName:             fn.Decl.ExportName,
		ExportABI:              exportABI,
		ParamSlots:             paramSlots,
		LocalSlots:             l.localSlots,
		ReturnSlots:            l.abiReturnSlots,
		ContractDigest:         contractDigest,
		RequiresContractDigest: true,
		CallABIDigest:          physicalCallABIDigest(physicalOwnerTokenABI),
		RequiresCallABIDigest:  physicalOwnerTokenABI != nil,
		LogicalCallABIDigest:   logicalCallABIDigest(physicalOwnerTokenABI),
		RequiresMemDomain: physicalOwnerTokenABI != nil &&
			physicalOwnerTokenABI.contract.RequiresMemDomain,
		MemoryDomainLocal:       l.memoryDomainLocal,
		AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
		RequiresPrivacyContext: physicalOwnerTokenABI != nil &&
			physicalOwnerTokenABI.contract.RequiresPrivacyContext,
		PrivacyContextBaseLocal: func() int {
			if physicalOwnerTokenABI == nil ||
				!physicalOwnerTokenABI.contract.RequiresPrivacyContext {
				return 0
			}
			return l.privacyContextBaseLocal
		}(),
		PrivacyContextDigest: func() string {
			if physicalOwnerTokenABI == nil ||
				!physicalOwnerTokenABI.contract.RequiresPrivacyContext {
				return ""
			}
			return physicalOwnerTokenABI.contract.PrivacyCallABIContract
		}(),
		SourceValueBaseLocal:    physicalSourceValueBaseSlot(physicalOwnerTokenABI),
		ParamScalarKinds:        paramScalarKinds,
		LocalScalarKinds:        localScalarKinds,
		ReturnScalarKinds:       returnScalarKinds,
		OwnedParams:             append([]ir.IROwnedParam(nil), l.ownedParams...),
		Policy:                  irPolicy,
		Instrs:                  instrs,
		ExplicitMemoryRuntimeV2: islandExplicitMemoryRuntimeV2(fn),
	}
	if opt.DebugInfo {
		out.Debug = functionDebugSource(fn, types)
	}
	return out, nil
}

func checkedFunctionUsesMemoryLanguageV1(
	fn semantics.CheckedFunc,
	sig semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
) bool {
	for _, typeName := range sig.ParamTypes {
		if typeContainsMemoryLanguageV1(typeName, types, map[string]bool{}) {
			return true
		}
	}
	if typeContainsMemoryLanguageV1(sig.ReturnType, types, map[string]bool{}) ||
		typeContainsMemoryLanguageV1(sig.ThrowsType, types, map[string]bool{}) {
		return true
	}
	for _, local := range fn.Locals {
		if typeContainsMemoryLanguageV1(local.TypeName, types, map[string]bool{}) {
			return true
		}
	}
	return false
}

func typeContainsMemoryLanguageV1(
	typeName string,
	types map[string]*semantics.TypeInfo,
	seen map[string]bool,
) bool {
	switch typeName {
	case "raw.Layout",
		"raw.Allocator",
		"raw.Allocation",
		"raw.AllocateError",
		"raw.FreeError",
		"raw.FreeResult":
		return true
	}
	if typeName == "" || seen[typeName] {
		return false
	}
	info := types[typeName]
	if info == nil {
		return false
	}
	seen[typeName] = true
	defer delete(seen, typeName)
	switch info.Kind {
	case semantics.TypeStruct:
		for _, field := range info.Fields {
			if typeContainsMemoryLanguageV1(field.TypeName, types, seen) {
				return true
			}
		}
	case semantics.TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if typeContainsMemoryLanguageV1(payload, types, seen) {
					return true
				}
			}
		}
	case semantics.TypeArray, semantics.TypeOptional, semantics.TypeSlice:
		return typeContainsMemoryLanguageV1(info.ElemType, types, seen)
	}
	return false
}

func markLinuxX64CallABIMetadataScalarKindsV3(
	kinds []ir.IRScalarKindV1,
	abi *linuxX64OwnerTokenLoweringABI,
) {
	if abi == nil {
		return
	}
	mark := func(slot int) {
		if slot >= 0 && slot < len(kinds) {
			kinds[slot] = ir.IRScalarI64V1
		}
	}
	if abi.contract.RequiresMemDomain {
		mark(physicalMetadataLocalSlot(abi, abi.contract.MemoryDomainSlot))
		mark(physicalMetadataLocalSlot(abi, abi.contract.AllocatorAuthoritySlot))
	}
	if abi.contract.RequiresPrivacyContext {
		base := physicalMetadataLocalSlot(abi, abi.contract.PrivacyContextBaseSlot)
		for slot := 0; slot < callabi.LinuxX64PrivacyContextSlotCountV3; slot++ {
			mark(base + slot)
		}
	}
	for _, bounds := range abi.contract.RawPointerBounds {
		mark(physicalMetadataLocalSlot(abi, bounds.BaseSlot))
		mark(physicalMetadataLocalSlot(abi, bounds.UsableSlot))
	}
	for _, slot := range abi.contract.ParamTokenSlots {
		mark(physicalMetadataLocalSlot(abi, slot.Slot))
	}
}

func irLocalScalarKindsV1(
	locals map[string]semantics.LocalInfo,
	localSlots int,
	types map[string]*semantics.TypeInfo,
) []ir.IRScalarKindV1 {
	out := make([]ir.IRScalarKindV1, localSlots)
	for _, local := range locals {
		if local.Base < 0 || local.Base >= localSlots || local.SlotCount <= 0 {
			continue
		}
		kinds := irScalarKindsForTypeV1(local.TypeName, types, map[string]bool{})
		for slot := 0; slot < local.SlotCount && slot < len(kinds); slot++ {
			if local.Base+slot < len(out) {
				out[local.Base+slot] = kinds[slot]
			}
		}
	}
	return out
}

func irReturnScalarKindsV1(
	typeName string,
	returnSlots int,
	types map[string]*semantics.TypeInfo,
) []ir.IRScalarKindV1 {
	out := make([]ir.IRScalarKindV1, returnSlots)
	kinds := irScalarKindsForTypeV1(typeName, types, map[string]bool{})
	copy(out, kinds)
	return out
}

func irPhysicalReturnScalarKindsV3(
	sig semantics.FuncSig,
	abi *linuxX64OwnerTokenLoweringABI,
	returnSlots int,
	types map[string]*semantics.TypeInfo,
) []ir.IRScalarKindV1 {
	if abi == nil {
		out := irReturnScalarKindsV1(sig.ReturnType, returnSlots, types)
		if sig.ThrowsType == "" {
			offset := gSlotCount(sig.ReturnType, types)
			for index, name := range sig.ParamTypes {
				if index >= len(sig.ParamOwnership) || sig.ParamOwnership[index] != "inout" {
					continue
				}
				kinds := irScalarKindsForTypeV1(name, types, map[string]bool{})
				if offset < len(out) {
					copy(out[offset:], kinds)
				}
				offset += len(kinds)
			}
		}
		return out
	}
	out := make([]ir.IRScalarKindV1, returnSlots)
	resultKinds := irScalarKindsForTypeV1(sig.ReturnType, types, map[string]bool{})
	errorKinds := irScalarKindsForTypeV1(sig.ThrowsType, types, map[string]bool{})
	inoutKinds := make([]ir.IRScalarKindV1, 0, abi.contract.InoutValueSlots)
	for index, typeName := range sig.ParamTypes {
		if index < len(sig.ParamOwnership) && sig.ParamOwnership[index] == "inout" {
			inoutKinds = append(
				inoutKinds,
				irScalarKindsForTypeV1(typeName, types, map[string]bool{})...,
			)
		}
	}
	resultIndex, inoutIndex, errorIndex := 0, 0, 0
	for _, slot := range abi.contract.ResultSlots {
		if slot.Slot < 0 || slot.Slot >= len(out) {
			continue
		}
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			if resultIndex < len(resultKinds) {
				out[slot.Slot] = resultKinds[resultIndex]
			}
			resultIndex++
		case callabi.LinuxX64SlotInoutValueV2:
			if inoutIndex < len(inoutKinds) {
				out[slot.Slot] = inoutKinds[inoutIndex]
			}
			inoutIndex++
		case callabi.LinuxX64SlotErrorValueV2:
			if errorIndex < len(errorKinds) {
				out[slot.Slot] = errorKinds[errorIndex]
			}
			errorIndex++
		case callabi.LinuxX64SlotResultTokenV2,
			callabi.LinuxX64SlotInoutTokenV2,
			callabi.LinuxX64SlotErrorTokenV2:
			out[slot.Slot] = ir.IRScalarI64V1
		case callabi.LinuxX64SlotStatusV2:
			out[slot.Slot] = ir.IRScalarU32V1
		}
	}
	return out
}

func irScalarKindsForTypeV1(
	typeName string,
	types map[string]*semantics.TypeInfo,
	visiting map[string]bool,
) []ir.IRScalarKindV1 {
	if semantics.FutureResultName(typeName) != "" {
		return []ir.IRScalarKindV1{ir.IRScalarI64V1}
	}
	if slots := memoryLanguagePhysicalQwordSlotsV1(typeName); slots > 0 {
		out := make([]ir.IRScalarKindV1, slots)
		for index := range out {
			out[index] = ir.IRScalarI64V1
		}
		return out
	}
	info := types[typeName]
	if info == nil || info.SlotCount <= 0 {
		return nil
	}
	out := make([]ir.IRScalarKindV1, info.SlotCount)
	switch info.Kind {
	case semantics.TypeI64, semantics.TypeU64, semantics.TypeF64:
		out[0] = ir.IRScalarI64V1
		return out
	case semantics.TypeU32:
		out[0] = ir.IRScalarU32V1
		return out
	}
	if visiting[typeName] {
		return out
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	switch info.Kind {
	case semantics.TypeOptional:
		copy(out, irScalarKindsForTypeV1(info.ElemType, types, visiting))
	case semantics.TypeStruct:
		for _, field := range info.Fields {
			kinds := irScalarKindsForTypeV1(field.TypeName, types, visiting)
			if field.Offset >= 0 && field.Offset < len(out) {
				copy(out[field.Offset:], kinds)
			}
		}
	case semantics.TypeArray, semantics.TypeSlice, semantics.TypeStr:
		// The value is a pointer and length. Its elements have separate storage.
	case semantics.TypeEnum:
		for _, enumCase := range info.EnumCases {
			offset := 1
			for _, payloadType := range enumCase.PayloadTypes {
				kinds := irScalarKindsForTypeV1(payloadType, types, visiting)
				for i, kind := range kinds {
					if offset+i < len(out) && kind == ir.IRScalarI64V1 {
						out[offset+i] = kind
					}
				}
				offset += len(kinds)
			}
		}
	}
	return out
}

func memoryLanguagePhysicalQwordSlotsV1(typeName string) int {
	switch typeName {
	case "raw.Allocator":
		return 2
	case "raw.Allocation":
		return 5
	case "raw.FreeResult":
		return 6
	default:
		return 0
	}
}

// lowerer owns function-local IR emission state. stackHeight is emission-side
// bookkeeping used to preserve local invariants while lowering; VerifyFunc is
// still the final target-neutral check before codegen sees the function.

// ---- lower_stmts.go ----

func (l *lowerer) lowerBlock(stmts []frontend.Stmt, pos frontend.Position) error {
	frameIndex := len(l.deferFrames)
	previousOwnedCleanupScopeDepth := l.ownedCleanupScopeDepth
	currentOwnedCleanupScopeDepth := previousOwnedCleanupScopeDepth + 1
	l.ownedCleanupScopeDepth = currentOwnedCleanupScopeDepth
	l.deferFrames = append(l.deferFrames, deferFrame{})
	if frameIndex == 0 {
		for _, param := range l.scopeDropParams {
			if param.Ownership == "" || param.Ownership == "consume" {
				l.rememberScopeDrop(param.Name, param.At)
			}
		}
	}
	for index := 0; index < len(stmts); {
		advance, err := l.lowerColumnarUpdate(stmts[index:])
		if advance == 0 && err == nil {
			err = l.lowerStmt(stmts[index])
			advance = 1
		}
		if err != nil {
			l.deferFrames = l.deferFrames[:frameIndex]
			l.forgetOwnedAllocCleanupsFromScope(currentOwnedCleanupScopeDepth)
			l.ownedCleanupScopeDepth = previousOwnedCleanupScopeDepth
			return err
		}
		index += advance
	}
	if err := l.emitDeferredFallthroughV2(frameIndex, stmts, pos); err != nil {
		l.deferFrames = l.deferFrames[:frameIndex]
		l.forgetOwnedAllocCleanupsFromScope(currentOwnedCleanupScopeDepth)
		l.ownedCleanupScopeDepth = previousOwnedCleanupScopeDepth
		return err
	}
	if l.blockMayFallthrough(stmts) {
		edgePos := pos
		if len(stmts) != 0 {
			edgePos = stmts[0].Pos()
		}
		if err := l.emitCanonicalReleaseCleanup("block", edgePos); err != nil {
			l.deferFrames = l.deferFrames[:frameIndex]
			l.forgetOwnedAllocCleanupsFromScope(currentOwnedCleanupScopeDepth)
			l.ownedCleanupScopeDepth = previousOwnedCleanupScopeDepth
			return err
		}
		l.emitOwnedAllocCleanupFromScope(currentOwnedCleanupScopeDepth, pos)
	}
	l.forgetOwnedAllocCleanupsFromScope(currentOwnedCleanupScopeDepth)
	l.deferFrames = l.deferFrames[:frameIndex]
	l.ownedCleanupScopeDepth = previousOwnedCleanupScopeDepth
	return nil
}

func (l *lowerer) blockMayFallthrough(stmts []frontend.Stmt) bool {
	if len(stmts) == 0 {
		return true
	}
	return l.stmtMayFallthrough(stmts[len(stmts)-1])
}

func (l *lowerer) stmtMayFallthrough(stmt frontend.Stmt) bool {
	switch s := stmt.(type) {
	case *frontend.ReturnStmt, *frontend.ThrowStmt,
		*frontend.BreakStmt, *frontend.ContinueStmt:
		return false
	case *frontend.IfStmt:
		if len(s.Else) == 0 {
			return true
		}
		return l.blockMayFallthrough(s.Then) || l.blockMayFallthrough(s.Else)
	case *frontend.IfLetStmt:
		if len(s.Else) == 0 {
			return true
		}
		return l.blockMayFallthrough(s.Then) || l.blockMayFallthrough(s.Else)
	case *frontend.MatchStmt:
		return l.matchStmtMayFallthrough(s)
	case *frontend.UnsafeStmt:
		return l.blockMayFallthrough(s.Body)
	default:
		return true
	}
}

func (l *lowerer) matchStmtMayFallthrough(s *frontend.MatchStmt) bool {
	for i := range s.Cases {
		c := &s.Cases[i]
		if l.blockMayFallthrough(c.Body) {
			return true
		}
	}
	return !l.matchStmtHasCompleteCoverage(s)
}

func (l *lowerer) matchStmtHasCompleteCoverage(s *frontend.MatchStmt) bool {
	if matchStmtHasUnguardedDefault(s) || l.matchStmtHasCompleteOptionalPatterns(s) {
		return true
	}
	return l.matchStmtHasCompleteEnumPatterns(s)
}

func matchStmtHasUnguardedDefault(s *frontend.MatchStmt) bool {
	for i := range s.Cases {
		c := &s.Cases[i]
		if c.Default && c.Guard == nil {
			return true
		}
	}
	return false
}

func (l *lowerer) matchStmtHasCompleteOptionalPatterns(s *frontend.MatchStmt) bool {
	scrutinee, ok := l.locals[s.ScrutineeLocal]
	if !ok {
		return false
	}
	info, ok := l.types[scrutinee.TypeName]
	if !ok || info.Kind != semantics.TypeOptional {
		return false
	}
	hasNone := false
	hasSome := false
	for i := range s.Cases {
		c := &s.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		switch c.Pattern.(type) {
		case *frontend.NoneLitExpr:
			hasNone = true
		case *frontend.SomePatternExpr:
			hasSome = true
		default:
			return false
		}
	}
	return hasNone && hasSome
}

func (l *lowerer) matchStmtHasCompleteEnumPatterns(s *frontend.MatchStmt) bool {
	scrutinee, ok := l.locals[s.ScrutineeLocal]
	if !ok {
		return false
	}
	info, ok := l.types[scrutinee.TypeName]
	if !ok || info.Kind != semantics.TypeEnum || len(info.EnumCases) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(info.EnumCases))
	for i := range s.Cases {
		c := &s.Cases[i]
		if c.Guard != nil {
			continue
		}
		if c.Default {
			return true
		}
		caseName := ""
		switch pat := c.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			if pat.EnumType != scrutinee.TypeName {
				return false
			}
			caseName = pat.Field
		case *frontend.EnumCasePatternExpr:
			if pat.EnumType != scrutinee.TypeName {
				return false
			}
			caseName = pat.CaseName
		default:
			return false
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok {
			return false
		}
		if len(caseInfo.PayloadTypes) != 0 {
			payload, ok := c.Pattern.(*frontend.EnumCasePatternExpr)
			if !ok || !payload.HasPayload || len(payload.Bindings) != len(caseInfo.PayloadTypes) {
				return false
			}
		}
		seen[caseName] = struct{}{}
	}
	for _, enumCase := range info.EnumCases {
		if _, ok := seen[enumCase.Name]; !ok {
			return false
		}
	}
	return true
}

func (l *lowerer) emitDeferredFrame(frameIndex int, pos frontend.Position) error {
	if frameIndex < 0 || frameIndex >= len(l.deferFrames) {
		return nil
	}
	bodies := l.deferFrames[frameIndex].bodies
	for i := len(bodies) - 1; i >= 0; i-- {
		if err := l.lowerBlock(bodies[i], pos); err != nil {
			return err
		}
	}
	return l.deferFrames[frameIndex].releases.EmitReverse(func(entry allocplan.ScopeDrop) error {
		return l.emitScopeDrop(entry, pos)
	})
}

func (l *lowerer) emitDeferredFramesSince(start int, pos frontend.Position) error {
	restoreDeferredTokensV2 := l.preserveDeferredExitTokensV2()
	defer restoreDeferredTokensV2()
	end := len(l.deferFrames) - 1
	for i := end; i >= start; i-- {
		if err := l.emitDeferredFrame(i, pos); err != nil {
			return err
		}
	}
	return nil
}

func (l *lowerer) prepareGlobalStringFieldAccessesForStmt(
	stmt frontend.Stmt,
) map[string]frontend.Position {
	prepared := map[string]frontend.Position{}
	var collectExpr func(frontend.Expr)
	collectExpr = func(expr frontend.Expr) {
		switch e := expr.(type) {
		case *frontend.FieldAccessExpr:
			baseName, fields, _, ok := splitFieldPathLower(e)
			if ok && len(fields) > 0 {
				if g, exists := l.globals[baseName]; exists && g.TypeName == "str" && g.HasStringLiteralInit {
					prepared[baseName] = e.At
				}
			}
			collectExpr(e.Base)
		case *frontend.IndexExpr:
			collectExpr(e.Base)
			collectExpr(e.Index)
		case *frontend.BinaryExpr:
			collectExpr(e.Left)
			collectExpr(e.Right)
		case *frontend.UnaryExpr:
			collectExpr(e.X)
		case *frontend.CallExpr:
			for _, arg := range e.Args {
				collectExpr(arg)
			}
		case *frontend.StructLitExpr:
			for _, field := range e.Fields {
				collectExpr(field.Value)
			}
		case *frontend.MatchExpr:
			collectExpr(e.Value)
			for _, c := range e.Cases {
				if c.Pattern != nil {
					collectExpr(c.Pattern)
				}
				if c.Guard != nil {
					collectExpr(c.Guard)
				}
				collectExpr(c.Value)
			}
		case *frontend.CatchExpr:
			collectExpr(e.Call)
			for _, c := range e.Cases {
				if c.Pattern != nil {
					collectExpr(c.Pattern)
				}
				if c.Guard != nil {
					collectExpr(c.Guard)
				}
				collectExpr(c.Value)
			}
		case *frontend.TryExpr:
			collectExpr(e.X)
		case *frontend.AwaitExpr:
			collectExpr(e.X)
		}
	}

	switch s := stmt.(type) {
	case *frontend.PrintStmt:
		collectExpr(s.Value)
	case *frontend.FreeStmt:
		collectExpr(s.Value)
	case *frontend.DropStmt:
		collectExpr(s.Value)
	case *frontend.ReturnStmt:
		collectExpr(s.Value)
	case *frontend.ThrowStmt:
		collectExpr(s.Value)
	case *frontend.IslandStmt:
		collectExpr(s.Size)
	case *frontend.LetStmt:
		collectExpr(s.Value)
	case *frontend.AssignStmt:
		collectExpr(s.Target)
		collectExpr(s.Value)
	case *frontend.IfStmt:
		collectExpr(s.Cond)
	case *frontend.IfLetStmt:
		collectExpr(s.Value)
	case *frontend.WhileStmt:
		collectExpr(s.Cond)
	case *frontend.ForRangeStmt:
		if s.Iterable != nil {
			collectExpr(s.Iterable)
		} else {
			collectExpr(s.Start)
			collectExpr(s.End)
		}
	case *frontend.MatchStmt:
		collectExpr(s.Value)
		for _, c := range s.Cases {
			if c.Pattern != nil {
				collectExpr(c.Pattern)
			}
			if c.Guard != nil {
				collectExpr(c.Guard)
			}
		}
	case *frontend.ExprStmt:
		collectExpr(s.Expr)
	}

	if len(prepared) == 0 {
		return nil
	}
	names := make([]string, 0, len(prepared))
	for name := range prepared {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		l.emitGlobalStringLiteralInitIfNeeded(l.globals[name], prepared[name])
	}
	return prepared
}

func (l *lowerer) lowerStmt(stmt frontend.Stmt) (err error) {
	defer func() {
		if binding, ok := stmt.(*frontend.LetStmt); ok && err == nil {
			l.moveScopeDrop(binding.Value, binding.At)
			l.rememberScopeDrop(binding.Name, binding.At)
		}
		if err == nil && l.canonicalRelease != nil && semantics.BorrowArgStatementCleanupV2(
			l.canonicalRelease.sourceCheckedProgramV1, l.canonicalRelease.name, stmt) {
			err = l.emitCanonicalReleaseCleanup("borrow_arg_end", stmt.Pos())
		}
	}()
	prepared := l.prepareGlobalStringFieldAccessesForStmt(stmt)
	if len(prepared) == 0 {
		return l.lowerStmtPrepared(stmt)
	}
	old := l.preparedStringFields
	merged := make(map[string]bool, len(old)+len(prepared))
	for name := range old {
		merged[name] = true
	}
	for name := range prepared {
		merged[name] = true
	}
	l.preparedStringFields = merged
	err = l.lowerStmtPrepared(stmt)
	l.preparedStringFields = old
	return err
}

func (l *lowerer) surfaceInspectorCompileTimeCondition(expr frontend.Expr) (bool, bool) {
	if call, ok := expr.(*frontend.CallExpr); ok &&
		call.Name == "core.surface_inspector_enabled" && len(call.Args) == 0 {
		return l.surfaceInspectorEnabled, true
	}
	if unary, ok := expr.(*frontend.UnaryExpr); ok && unary.Op == frontend.TokenBang {
		if call, ok := unary.X.(*frontend.CallExpr); ok &&
			call.Name == "core.surface_inspector_enabled" && len(call.Args) == 0 {
			return !l.surfaceInspectorEnabled, true
		}
	}
	return false, false
}

// canonicalReleaseOwnerExprV1 rebuilds the expression that reads a release
// owner's storage from the owner path the checker recorded.
//
// An owner that came from a local is a plain name. An allocation born straight
// into an aggregate field has no local, so its owner is the field path, and
// reading it needs the field access the path spells rather than a local lookup
// that would fail on the dotted name.
func canonicalReleaseOwnerExprV1(
	owner string,
	pos frontend.Position,
) frontend.Expr {
	parts := strings.Split(owner, ".")
	var expr frontend.Expr = &frontend.IdentExpr{Name: parts[0], At: pos}
	for _, field := range parts[1:] {
		expr = &frontend.FieldAccessExpr{Base: expr, Field: field, At: pos}
	}
	return expr
}

// ownerPathCrossesSumV1 reports whether an owner path names a leaf inside an
// enum or optional local rather than a chain of struct fields.
func (l *lowerer) ownerPathCrossesSumV1(owner string) bool {
	parts := strings.Split(owner, ".")
	local, ok := l.locals[parts[0]]
	if !ok {
		return false
	}
	typeName := local.TypeName
	for _, field := range parts[1:] {
		info := l.types[typeName]
		if info == nil {
			return false
		}
		if info.Kind == semantics.TypeEnum || info.Kind == semantics.TypeOptional {
			return true
		}
		fieldInfo, found := info.FieldMap[field]
		if !found {
			return false
		}
		typeName = fieldInfo.TypeName
	}
	return false
}

// sumPayloadAliasOwnerV1 reports whether owner is a pattern binder lent the
// release binding of a payload leaf inside an enum or optional local.
func (l *lowerer) sumPayloadAliasOwnerV1(
	owner string,
	binding canonicalReleaseBinding,
) bool {
	return l.canonicalRelease != nil && owner != "" && owner != binding.localName &&
		binding.storage == canonicalReleaseStorageAllocation && binding.local >= 0 &&
		l.canonicalRelease.aliases[owner] == binding.localName &&
		l.ownerPathCrossesSumV1(binding.localName)
}

// emitLoadReleaseBindingSlotsV1 loads a release binding's own storage.
func (l *lowerer) emitLoadReleaseBindingSlotsV1(
	binding canonicalReleaseBinding,
	pos frontend.Position,
) int {
	for slot := 0; slot < binding.slots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + slot, Pos: pos})
	}
	return binding.slots
}

// lowerWholeAggregateDrop closes every allocation a whole aggregate still owns.
// The aggregate holds no allocation of its own: each owned field took one from
// a local, and the checker reported those locals on the checked function. Each
// is released here exactly as a drop written against that local would be, so
// the release plan and the allocator token see the shape they expect.
func (l *lowerer) lowerWholeAggregateDrop(
	stmt *frontend.DropStmt,
	owners []string,
) error {
	if len(owners) == 0 {
		if len(l.canonicalRelease.dropBySource[releaseSource(stmt.At)]) == 0 {
			return nil
		}
		owner := stmt.OwnerPath
		if owner == "" {
			owner = simpleExprPath(stmt.Value)
		}
		releaseRef, err := l.canonicalRelease.takeExplicitDrop(owner, stmt.At)
		if err != nil {
			return err
		}
		if releaseRef.PlanID == "" {
			return nil
		}
		binding, _, ok := l.canonicalRelease.bindingForRef(releaseRef)
		if !ok || !binding.composite {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"aggregate root drop binding",
			)
		}
		return l.emitCanonicalCompositeAllocationDrop(binding, releaseRef, stmt.At)
	}
	for _, owner := range owners {
		releaseRef, err := l.canonicalRelease.takeExplicitDrop(owner, stmt.At)
		if err != nil {
			return err
		}
		binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(releaseRef)
		if releaseRef.PlanID != "" && ok && binding.storage == canonicalReleaseStorageIsland {
			value := canonicalReleaseOwnerExprV1(owner, stmt.At)
			if err := l.emitClearIslandSliceLocalsForFreeExpr(value, stmt.At); err != nil {
				return err
			}
			if err := l.emitConditionalIslandDropV2(binding, releaseRef, stmt.At); err != nil {
				return err
			}
			continue
		}
		if releaseRef.PlanID == "" || !ok ||
			binding.storage != canonicalReleaseStorageAllocation {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"aggregate drop owner binding",
			)
		}
		if len(binding.heapResultGuards) != 0 {
			if err := l.emitConditionalHeapDropV2(binding, releaseRef, tokenLocal, stmt.At); err != nil {
				return err
			}
			continue
		}
		slots := 0
		if l.ownerPathCrossesSumV1(owner) {
			// A payload of an enum or optional has no field-access spelling;
			// its storage is the binding's own slots.
			for slot := 0; slot < binding.slots; slot++ {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + slot, Pos: stmt.At})
			}
			slots = binding.slots
		} else if slots, err = l.lowerExpr(canonicalReleaseOwnerExprV1(owner, stmt.At)); err != nil {
			return err
		}
		if slots != 2 {
			return fmt.Errorf(
				"%s: owned allocation drop expects slice (2 slots)",
				frontend.FormatPos(stmt.At),
			)
		}
		l.emit(ir.IRInstr{
			Kind:  ir.IRStoreLocal,
			Local: l.ensureDiscardLocal(),
			Pos:   stmt.At,
		})
		l.emit(l.canonicalAllocationReleaseInstr(
			ir.IRDropOwned,
			releaseRef,
			tokenLocal,
			stmt.At,
		))
		l.emit(l.canonicalAllocationReleaseInstr(
			ir.IRReleaseAllocation,
			releaseRef,
			tokenLocal,
			stmt.At,
		))
	}
	return nil
}
