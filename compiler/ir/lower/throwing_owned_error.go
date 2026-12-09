package lower

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

// Direct throw summaries already carry the owned payload token. Add a summary
// only for the one semantic V12 frame that forwards that same error unchanged.
func refineThrowingOwnedErrorSummariesV12(
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
) map[string]ownedThrowSummary {
	if checked == nil {
		return summaries
	}
	producerNames := map[string]bool{}
	for _, fn := range checked.Funcs {
		if !semantics.CheckedThrowingOwnedErrorProducerV12(
			fn, checked.FuncSigs, checked.Types,
		) {
			continue
		}
		errorSlot, supported := semantics.ThrowingOwnedErrorStorageSlotV12(
			fn.ThrowsType, checked.Types,
		)
		if !supported || errorSlot < 0 {
			continue
		}
		if summaries == nil {
			summaries = map[string]ownedThrowSummary{}
		}
		if _, found := summaries[fn.Name]; !found {
			summaries[fn.Name] = ownedThrowSummary{
				errorSlot:    errorSlot,
				alwaysThrows: stmtListAlwaysThrows(fn.Decl.Body),
				layoutID: fmt.Sprintf(
					"layout:throw:%s:direct-slot%d", fn.Name, errorSlot,
				),
				domain:      ir.IROwnershipDomainHeap,
				releaseKind: ir.IRReleaseKindLinuxMmap,
			}
		}
		producerNames[fn.Name] = true
	}
	if len(producerNames) == 0 {
		return summaries
	}
	frameNames := map[string]bool{}
	for _, fn := range checked.Funcs {
		if _, exists := summaries[fn.Name]; exists ||
			!semantics.CheckedThrowingOwnedErrorFrameV12(
				fn, checked.FuncSigs, checked.Types, producerNames,
			) {
			continue
		}
		if addThrowingOwnedErrorPropagatedSummaryV13(checked, summaries, fn) {
			frameNames[fn.Name] = true
		}
	}
	return refineThrowingOwnedErrorRelaySummariesV13(checked, summaries, frameNames)
}

func throwingOwnedErrorScalarTypeV12(
	name string, types map[string]*semantics.TypeInfo,
) bool {
	info := types[name]
	if info == nil || info.SlotCount != 1 {
		return false
	}
	switch info.Kind {
	case semantics.TypeI32, semantics.TypeI64, semantics.TypeU8, semantics.TypeU16,
		semantics.TypeBool, semantics.TypeU32:
		return true
	default:
		return false
	}
}

// A legacy cleanup is enabled only for a scalar function whose sole owner
// locals are the compiler-created caught error and its borrowed payload view.
func throwingOwnedErrorCatchLoweringV12(
	fn semantics.CheckedFunc,
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
) (bool, bool) {
	if checked == nil || fn.Decl == nil || len(summaries) == 0 {
		return false, true
	}
	sig, found := checked.FuncSigs[fn.Name]
	supported := found && fn.ExplicitMemoryRuntimeV2 &&
		fn.CanonicalAggregateReleaseV1 && !fn.Async && !fn.Decl.Closure &&
		len(fn.Decl.TypeParams) == 0 && fn.Decl.ExtensionOf == "" &&
		!sig.HasBudget && !sig.HasRealtime &&
		sig.ThrowsType == "" && sig.ReturnReleaseDescriptor == nil &&
		sig.ReleaseLifecycleUnsupported == "" &&
		throwingOwnedErrorScalarTypeV12(sig.ReturnType, checked.Types)
	for _, paramType := range sig.ParamTypes {
		if !throwingOwnedErrorScalarTypeV12(paramType, checked.Types) {
			supported = false
		}
	}
	allowedOwnerLocals := map[string]bool{}
	totalCatches := 0
	ownedErrorCatches := 0
	hasTry := false
	_ = visitErasedCallExpressionsV10(
		reflect.ValueOf(fn.Decl.Body),
		func(expr frontend.Expr) (frontend.Expr, error) {
			switch value := expr.(type) {
			case *frontend.TryExpr:
				hasTry = true
			case *frontend.CatchExpr:
				totalCatches++
				call, direct := value.Call.(*frontend.CallExpr)
				if !direct || call == nil {
					return expr, nil
				}
				call = lowerCallExprWithBuiltinAlias(call)
				summary, hasSummary := summaries[call.Name]
				callSig, hasSig := checked.FuncSigs[call.Name]
				leafType, ordinal, errorSlot, layoutOK :=
					semantics.ThrowingOwnedErrorLayoutV12(
						value.ErrorType, checked.Types,
					)
				if !hasSummary || !hasSig || !layoutOK ||
					callSig.ThrowsType != value.ErrorType {
					return expr, nil
				}
				ownedErrorCatches++
				if summary.errorSlot != errorSlot ||
					!semantics.OwnedSliceBranchArmArgsPlainV2(call) ||
					!throwingOwnedErrorScalarTypeV12(value.ResultType, checked.Types) {
					supported = false
					return expr, nil
				}
				pattern, exact := throwingOwnedErrorCatchArmsV14(
					value, ordinal, checked.Types,
				)
				if !exact {
					supported = false
					return expr, nil
				}
				binding, hasBinding := fn.Locals[pattern.Bindings[0]]
				if !hasBinding || binding.TypeName != leafType {
					supported = false
					return expr, nil
				}
				allowedOwnerLocals[value.ErrorLocal] = true
				allowedOwnerLocals[pattern.Bindings[0]] = true
			}
			return expr, nil
		},
	)
	if ownedErrorCatches == 0 {
		return false, true
	}
	if hasTry || totalCatches != 1 || ownedErrorCatches != 1 {
		supported = false
	}
	for name, local := range fn.Locals {
		if allowedOwnerLocals[name] ||
			throwingOwnedErrorScalarTypeV12(local.TypeName, checked.Types) {
			continue
		}
		supported = false
	}
	return true, supported
}

func throwingOwnedErrorCatchLeafDescriptorV12(
	sig semantics.FuncSig,
	errorType string,
	leafType string,
	caseName string,
	ordinal int32,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (releasecontract.ReleaseDescriptorPoolV1, releasecontract.ReleaseDescriptorV1, error) {
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(descriptors)
	if err != nil {
		return releasecontract.ReleaseDescriptorPoolV1{},
			releasecontract.ReleaseDescriptorV1{}, err
	}
	if sig.ThrowsType != errorType || sig.ThrowReleaseDescriptor == nil ||
		sig.ThrowReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete {
		return releasecontract.ReleaseDescriptorPoolV1{},
			releasecontract.ReleaseDescriptorV1{},
			fmt.Errorf("throw signature has no concrete error descriptor")
	}
	byID := make(map[string]releasecontract.ReleaseDescriptorV1, len(pool.Descriptors))
	for _, descriptor := range pool.Descriptors {
		if _, duplicate := byID[descriptor.ID]; duplicate {
			return releasecontract.ReleaseDescriptorPoolV1{},
				releasecontract.ReleaseDescriptorV1{},
				fmt.Errorf("duplicate release descriptor %q", descriptor.ID)
		}
		byID[descriptor.ID] = descriptor
	}
	root, found := byID[sig.ThrowReleaseDescriptor.DescriptorID]
	if !found || root.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		root.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(root.Guards) != 0 || len(root.Children) != 1 {
		return releasecontract.ReleaseDescriptorPoolV1{},
			releasecontract.ReleaseDescriptorV1{},
			fmt.Errorf("error descriptor is not one direct guarded child")
	}
	leafID, err := semantics.OwnedAllocationDescriptorIDV1(leafType)
	if err != nil {
		return releasecontract.ReleaseDescriptorPoolV1{},
			releasecontract.ReleaseDescriptorV1{}, err
	}
	child := root.Children[0]
	if child.Path != caseName+".0" || child.DescriptorID != leafID ||
		child.TypeParamIndex != nil || child.Repeat != nil || len(child.Guards) != 1 {
		return releasecontract.ReleaseDescriptorPoolV1{},
			releasecontract.ReleaseDescriptorV1{},
			fmt.Errorf("error descriptor child does not match the checked payload")
	}
	guard := child.Guards[0]
	if guard.Kind != releasecontract.ReleaseGuardEnumTagEq ||
		guard.ValuePath != "tag" || guard.ExpectedOrdinal == nil ||
		*guard.ExpectedOrdinal != ordinal || guard.FlagID != "" {
		return releasecontract.ReleaseDescriptorPoolV1{},
			releasecontract.ReleaseDescriptorV1{},
			fmt.Errorf("error descriptor child has another guard")
	}
	leaf, found := byID[leafID]
	if !found || leaf.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
		leaf.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
		leaf.Action.Kind != releasecontract.ReleaseActionAllocation ||
		!leaf.EarlyReleaseSafe || len(leaf.Guards) != 0 || len(leaf.Children) != 0 {
		return releasecontract.ReleaseDescriptorPoolV1{},
			releasecontract.ReleaseDescriptorV1{},
			fmt.Errorf("caught payload has no direct early-safe allocation descriptor")
	}
	return pool, leaf, nil
}

func throwingOwnedErrorCatchReleasePlanV12(
	functionID string,
	callTarget string,
	errorLocal string,
	errorType string,
	leafType string,
	caseName string,
	ordinal int32,
	callPos frontend.Position,
	catchPos frontend.Position,
	sig semantics.FuncSig,
	descriptors []releasecontract.ReleaseDescriptorV1,
) (allocplan.ReleasePlanV1, error) {
	pool, descriptor, err := throwingOwnedErrorCatchLeafDescriptorV12(
		sig, errorType, leafType, caseName, ordinal, descriptors,
	)
	if err != nil {
		return allocplan.ReleasePlanV1{}, err
	}
	callSource := releaseSource(callPos)
	actionSource := releaseSource(catchPos)
	if functionID == "" || callTarget == "" || errorLocal == "" ||
		callSource == "" || actionSource == "" {
		return allocplan.ReleasePlanV1{},
			fmt.Errorf("caught payload release identity is incomplete")
	}
	identity := fmt.Sprintf(
		"%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%d\x00%s\x00%s\x00%s",
		functionID,
		callTarget,
		errorLocal,
		errorType,
		leafType,
		caseName,
		ordinal,
		callSource,
		actionSource,
		descriptor.ID,
	)
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
	birthID := "birth:throw-error-v12:" + key
	tokenID := "owner-token:throw-error-v12:" + key
	binding, err := releasecontract.FinalizeReleaseBindingV1(
		releasecontract.ReleaseBindingV1{
			ID:           "binding:" + functionID + ":throw-error-v12:" + key,
			FunctionID:   functionID,
			ValueID:      "value:catch-error-v12:" + key,
			BirthID:      birthID,
			TypeName:     leafType,
			DescriptorID: descriptor.ID,
			Tokens: []releasecontract.ReleaseTokenBindingV1{{
				LeafPath:     "",
				TokenOrdinal: 0,
				TokenValueID: tokenID,
				Allocation: releasecontract.ReleaseAllocationRefV1{
					Kind: releasecontract.ReleaseAllocationInherited,
				},
			}},
		},
		pool,
	)
	if err != nil {
		return allocplan.ReleasePlanV1{}, err
	}
	actionID := "catch-error-drop-v12:" + key
	plan, err := allocplan.FinalizeReleasePlanV1(allocplan.ReleasePlanV1{
		Schema:           allocplan.ReleasePlanSchemaV1,
		ID:               "release:" + functionID + ":" + actionID,
		FunctionID:       functionID,
		ActionID:         actionID,
		ActionSource:     actionSource,
		Role:             plir.ReleaseUseDrop,
		BindingID:        binding.ID,
		BindingDigest:    binding.Digest,
		DescriptorID:     descriptor.ID,
		DescriptorAction: descriptor.Action,
		EarlyReleaseSafe: descriptor.EarlyReleaseSafe,
		Tokens: []allocplan.ReleaseTokenPlanV1{{
			LeafPath:       "",
			TokenOrdinal:   0,
			TokenValueID:   tokenID,
			AllocationKind: releasecontract.ReleaseAllocationInherited,
		}},
		ActionFactIDs: []string{
			"checked:catch-error-drop-v12:" + key,
		},
		SourceReleaseFacts: []string{
			"checked:throwing-owned-error-v12:" + key,
			"checked:callabi-error-token-v3:" + key,
		},
	})
	if err != nil {
		return allocplan.ReleasePlanV1{}, err
	}
	if err := allocplan.ValidateReleasePlanV1(plan); err != nil {
		return allocplan.ReleasePlanV1{}, err
	}
	return plan, nil
}

func (l *lowerer) throwingOwnedErrorCatchReleaseRefV12(
	e *frontend.CatchExpr,
	call *frontend.CallExpr,
) (ir.IRReleasePlanRefV1, bool, error) {
	if l == nil || e == nil || call == nil {
		return ir.IRReleasePlanRefV1{}, false, nil
	}
	leafType, ordinal, _, supported := semantics.ThrowingOwnedErrorLayoutV12(
		e.ErrorType, l.types,
	)
	if !supported {
		return ir.IRReleasePlanRefV1{}, false, nil
	}
	sig, found := l.funcs[call.Name]
	if !found || sig.ThrowsType != e.ErrorType {
		return ir.IRReleasePlanRefV1{}, true,
			fmt.Errorf("lower: throwing owned error V12 catch lost its checked signature")
	}
	pattern, exact := throwingOwnedErrorCatchArmsV14(e, ordinal, l.types)
	if !exact || pattern.CaseName == "" || pattern.EnumType != e.ErrorType ||
		pattern.EnumOrdinal != ordinal || len(pattern.Bindings) != 1 ||
		!l.explicitMemoryRuntimeV2 || !l.physicalOwnerTokenEnabled ||
		l.target != "linux-x64" || l.memoryDomainLocal < 0 ||
		l.allocatorAuthorityLocal < 0 {
		return ir.IRReleasePlanRefV1{}, true,
			fmt.Errorf("lower: throwing owned error V12 catch lost its physical authority")
	}
	plan, err := throwingOwnedErrorCatchReleasePlanV12(
		l.functionName,
		call.Name,
		e.ErrorLocal,
		e.ErrorType,
		leafType,
		pattern.CaseName,
		ordinal,
		call.At,
		e.At,
		sig,
		l.releaseDescriptors,
	)
	if err != nil {
		return ir.IRReleasePlanRefV1{}, true,
			fmt.Errorf("lower: throwing owned error V12 release capability: %w", err)
	}
	return releasePlanIRRef(plan), true, nil
}

type throwingOwnedErrorCatchSourceV12 struct {
	expr      *frontend.CatchExpr
	call      *frontend.CallExpr
	pattern   *frontend.EnumCasePatternExpr
	leafType  string
	ordinal   int32
	errorSlot int
}

func throwingOwnedErrorCatchSourceForIRV12(
	fn semantics.CheckedFunc,
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
) (throwingOwnedErrorCatchSourceV12, error) {
	var out throwingOwnedErrorCatchSourceV12
	used, supported := throwingOwnedErrorCatchLoweringV12(fn, checked, summaries)
	if !used || !supported {
		return out, fmt.Errorf("source is not the isolated checked catch lane")
	}
	matches := 0
	err := visitErasedCallExpressionsV10(
		reflect.ValueOf(fn.Decl.Body),
		func(expr frontend.Expr) (frontend.Expr, error) {
			candidate, exact := expr.(*frontend.CatchExpr)
			if !exact || candidate == nil {
				return expr, nil
			}
			call, exact := candidate.Call.(*frontend.CallExpr)
			if !exact || call == nil {
				return expr, nil
			}
			call = lowerCallExprWithBuiltinAlias(call)
			leafType, ordinal, errorSlot, exact :=
				semantics.ThrowingOwnedErrorLayoutV12(candidate.ErrorType, checked.Types)
			if !exact {
				return expr, nil
			}
			pattern, exact := throwingOwnedErrorCatchArmsV14(
				candidate, ordinal, checked.Types,
			)
			if !exact {
				return expr, nil
			}
			matches++
			out = throwingOwnedErrorCatchSourceV12{
				expr: candidate, call: call, pattern: pattern,
				leafType: leafType, ordinal: ordinal, errorSlot: errorSlot,
			}
			return expr, nil
		},
	)
	if err != nil {
		return throwingOwnedErrorCatchSourceV12{}, err
	}
	if matches != 1 || out.expr == nil || out.call == nil || out.pattern == nil {
		return throwingOwnedErrorCatchSourceV12{},
			fmt.Errorf("source catch count is %d, want one", matches)
	}
	return out, nil
}

func throwingOwnedErrorCatchLabelsV12(
	fn ir.IRFunc,
) (map[int]int, error) {
	labels := make(map[int]int)
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRLabel {
			continue
		}
		if _, duplicate := labels[instr.Label]; duplicate {
			return nil, fmt.Errorf("duplicate label %d", instr.Label)
		}
		labels[instr.Label] = index
	}
	return labels, nil
}

func throwingOwnedErrorCatchReleaseInstrV12(
	instr ir.IRInstr,
	kind ir.IRInstrKind,
	ref ir.IRReleasePlanRefV1,
	tokenLocal int,
	fn ir.IRFunc,
) bool {
	return instr.Kind == kind && instr.ReleasePlan == ref &&
		instr.LayoutID == "layout:owned-allocation:v2" &&
		instr.OwnershipDomain == ir.IROwnershipDomainHeap &&
		instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
		instr.HasOwnerToken && instr.OwnerTokenLocal == tokenLocal &&
		instr.RequiresMemDomain &&
		instr.MemoryDomainLocal == fn.MemoryDomainLocal &&
		instr.AllocatorAuthorityLocal == fn.AllocatorAuthorityLocal &&
		instr.ReleaseLeafPath == "" && instr.ReleaseLeafDescriptor == ""
}

func validateThrowingOwnedErrorCatchIRV12(
	source semantics.CheckedFunc,
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
	fn ir.IRFunc,
) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf(
			"lower: throwing owned error V12 catch proof: "+format,
			args...,
		)
	}
	shape, err := throwingOwnedErrorCatchSourceForIRV12(source, checked, summaries)
	if err != nil {
		return fail("%v", err)
	}
	calleeSig, found := checked.FuncSigs[shape.call.Name]
	if !found {
		return fail("missing callee signature %q", shape.call.Name)
	}
	plan, err := throwingOwnedErrorCatchReleasePlanV12(
		source.Name,
		shape.call.Name,
		shape.expr.ErrorLocal,
		shape.expr.ErrorType,
		shape.leafType,
		shape.pattern.CaseName,
		shape.ordinal,
		shape.call.At,
		shape.expr.At,
		calleeSig,
		checked.ReleaseDescriptors,
	)
	if err != nil {
		return fail("release capability: %v", err)
	}
	ref := releasePlanIRRef(plan)
	callerSig, found := checked.FuncSigs[source.Name]
	if !found {
		return fail("missing caller signature")
	}
	callerABI, err := deriveLinuxX64OwnerTokenLoweringABI(
		source.Name,
		callerSig,
		checked.Types,
		checked.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	if err != nil || callerABI == nil || !callerABI.contract.RequiresMemDomain {
		return fail("caller has no authenticated Memory CallABI v3: %v", err)
	}
	shifted := shiftCheckedFuncLocalsForCallABIV3(source, callerABI, nil)
	errorInfo, found := shifted.Locals[shape.expr.ErrorLocal]
	if !found || shape.errorSlot < 0 || shape.errorSlot >= errorInfo.SlotCount {
		return fail("caught payload local is not in the shifted frame")
	}
	payloadLocal := errorInfo.Base + shape.errorSlot
	if fn.Name != source.Name || !fn.ExplicitMemoryRuntimeV2 ||
		!fn.RequiresMemDomain ||
		fn.MemoryDomainLocal != physicalMetadataLocalSlot(
			callerABI, callerABI.contract.MemoryDomainSlot,
		) ||
		fn.AllocatorAuthorityLocal != physicalMetadataLocalSlot(
			callerABI, callerABI.contract.AllocatorAuthoritySlot,
		) {
		return fail("caller physical Memory binding changed")
	}
	callSource := releaseSource(shape.call.At)
	callIndex := -1
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != shape.call.Name ||
			releaseSource(instr.Pos) != callSource {
			continue
		}
		if callIndex >= 0 {
			return fail("call anchor is not unique")
		}
		callIndex = index
	}
	if callIndex < 0 {
		return fail("call anchor is absent")
	}
	calleeABI, err := deriveLinuxX64OwnerTokenLoweringABI(
		shape.call.Name,
		calleeSig,
		checked.Types,
		checked.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	if err != nil || calleeABI == nil || !calleeABI.contract.Throws ||
		calleeABI.contract.ResultSlotCount != len(calleeABI.contract.ResultSlots) ||
		calleeABI.contract.StatusSlot != calleeABI.contract.ResultSlotCount-1 {
		return fail("callee has no canonical throwing CallABI v3: %v", err)
	}
	callInstr := fn.Instrs[callIndex]
	if callInstr.RetSlots != calleeABI.contract.ResultSlotCount ||
		callInstr.ArgSlots != physicalParamSlots(calleeSig.ParamSlots, calleeABI) ||
		callInstr.CallABIDigest != calleeABI.contract.Digest ||
		callInstr.LogicalCallABIDigest != calleeABI.contract.LogicalDigest {
		return fail("call instruction does not carry the exact physical ABI")
	}
	if err := callabi.ValidateIRCallMemoryBindingV3(fn, callInstr); err != nil {
		return fail("call Memory binding: %v", err)
	}
	tokenSlot := -1
	for index, slot := range calleeABI.contract.ResultSlots {
		if slot.Slot != index || slot.Kind != callabi.LinuxX64SlotErrorTokenV2 {
			continue
		}
		if tokenSlot >= 0 || slot.Token == nil ||
			slot.Token.Site != callabi.OwnerTokenLaneSiteErrorV1 ||
			slot.Token.ParamIndex != callabi.OwnerTokenNoParamV1 ||
			slot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			strings.ReplaceAll(slot.Token.LeafPath, "/", ".") !=
				shape.pattern.CaseName+".0" {
			return fail("error owner-token lane changed")
		}
		tokenSlot = index
	}
	if tokenSlot < 0 {
		return fail("error owner-token lane is absent")
	}
	resultSlots := calleeABI.contract.ResultSlotCount
	if callIndex+resultSlots >= len(fn.Instrs) {
		return fail("physical result capture is truncated")
	}
	physicalBase := -1
	for offset := 0; offset < resultSlots; offset++ {
		physicalSlot := resultSlots - 1 - offset
		store := fn.Instrs[callIndex+1+offset]
		if store.Kind != ir.IRStoreLocal {
			return fail("physical result slot %d is not captured immediately", physicalSlot)
		}
		candidate := store.Local - physicalSlot
		if physicalBase < 0 {
			physicalBase = candidate
		} else if physicalBase != candidate {
			return fail("physical result capture is not one contiguous block")
		}
	}
	tokenLocal := physicalBase + tokenSlot
	if tokenLocal < 0 || tokenLocal >= fn.LocalSlots {
		return fail("captured error token local %d is outside the frame", tokenLocal)
	}
	tokenStores := 0
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRStoreLocal && instr.Local == tokenLocal {
			tokenStores++
		}
	}
	if tokenStores != 1 {
		return fail("captured error token is written %d times", tokenStores)
	}
	drops, err := validateThrowingOwnedErrorCatchCleanupsV14(
		fn, shape, ref, tokenLocal, payloadLocal, errorInfo.Base,
		throwingOwnedErrorMultiVariantV14(shape.expr.ErrorType, checked.Types),
		callIndex+1+resultSlots,
	)
	if err != nil {
		return fail("%v", err)
	}
	tokenUses := make(map[int]bool, 2*len(drops))
	for _, index := range drops {
		tokenUses[index], tokenUses[index+1] = true, true
	}
	for index, instr := range fn.Instrs {
		if !instr.HasOwnerToken || instr.OwnerTokenLocal != tokenLocal {
			continue
		}
		if !tokenUses[index] {
			return fail("captured error token is reused at instruction %d", index)
		}
	}
	return nil
}

// addThrowingOwnedErrorPropagatedSummaryV13 records the propagated error slot
// for an authenticated scalar frame or relay. The summary carries no new
// authority: the callee's CallABI v3 error token moves with the error value.
func addThrowingOwnedErrorPropagatedSummaryV13(
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
	fn semantics.CheckedFunc,
) bool {
	if _, exists := summaries[fn.Name]; exists {
		return false
	}
	errorSlot, supported := semantics.ThrowingOwnedErrorStorageSlotV12(
		fn.ThrowsType, checked.Types,
	)
	if !supported || errorSlot < 0 {
		return false
	}
	summaries[fn.Name] = ownedThrowSummary{
		errorSlot: errorSlot,
		layoutID: fmt.Sprintf(
			"layout:throw:%s:propagated-slot%d", fn.Name, errorSlot,
		),
		domain:      ir.IROwnershipDomainHeap,
		releaseKind: ir.IRReleaseKindLinuxMmap,
	}
	return true
}

// refineThrowingOwnedErrorRelaySummariesV13 adds relay frames in dependency
// order: a relay gains a summary only after the frame or relay it tries has one.
func refineThrowingOwnedErrorRelaySummariesV13(
	checked *semantics.CheckedProgram,
	summaries map[string]ownedThrowSummary,
	frameNames map[string]bool,
) map[string]ownedThrowSummary {
	if len(frameNames) == 0 {
		return summaries
	}
	callees := make(map[string]bool, len(frameNames))
	for name := range frameNames {
		callees[name] = true
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range checked.Funcs {
			if callees[fn.Name] || !semantics.CheckedThrowingOwnedErrorRelayV13(
				fn, checked.FuncSigs, checked.Types, callees,
			) {
				continue
			}
			if addThrowingOwnedErrorPropagatedSummaryV13(checked, summaries, fn) {
				callees[fn.Name] = true
				changed = true
			}
		}
	}
	return summaries
}

// throwingOwnedErrorMultiVariantV14 reports whether a checked owned error
// enum has scalar cases beside its one owned case.
func throwingOwnedErrorMultiVariantV14(
	errorType string, types map[string]*semantics.TypeInfo,
) bool {
	info := types[errorType]
	_, _, _, supported := semantics.ThrowingOwnedErrorLayoutV12(errorType, types)
	return supported && info != nil && info.Kind == semantics.TypeEnum &&
		len(info.EnumCases) > 1
}

// throwingOwnedErrorOwnedCaseNameV14 names the owned case of the checked
// owned error layout.
func throwingOwnedErrorOwnedCaseNameV14(
	errorType string, ordinal int32, types map[string]*semantics.TypeInfo,
) (string, bool) {
	info := types[errorType]
	if info == nil || info.Kind != semantics.TypeEnum {
		return "", false
	}
	name := ""
	for _, variant := range info.EnumCases {
		if variant.Ordinal != ordinal {
			continue
		}
		if name != "" {
			return "", false
		}
		name = variant.Name
	}
	return name, name != ""
}

// throwingOwnedErrorCatchArmsV14 returns the one owned-case arm of a catch on
// an owned error enum. Other arms must be exact scalar cases of the same enum
// or one unguarded default, so no arm can move or borrow the owned payload.
func throwingOwnedErrorCatchArmsV14(
	e *frontend.CatchExpr,
	ordinal int32,
	types map[string]*semantics.TypeInfo,
) (*frontend.EnumCasePatternExpr, bool) {
	if e == nil || len(e.Cases) == 0 {
		return nil, false
	}
	if len(e.Cases) > 1 && !throwingOwnedErrorMultiVariantV14(e.ErrorType, types) {
		return nil, false
	}
	var owned *frontend.EnumCasePatternExpr
	defaults := 0
	seen := map[int32]bool{}
	for index, arm := range e.Cases {
		if arm.Guard != nil || !semantics.OwnedSliceBranchPlainReadV2(arm.Value) {
			return nil, false
		}
		if arm.Default {
			defaults++
			if defaults != 1 || index != len(e.Cases)-1 {
				return nil, false
			}
			continue
		}
		if scalar, named := arm.Pattern.(*frontend.FieldAccessExpr); named {
			if scalar == nil || scalar.EnumType != e.ErrorType ||
				scalar.EnumOrdinal == ordinal || seen[scalar.EnumOrdinal] {
				return nil, false
			}
			seen[scalar.EnumOrdinal] = true
			continue
		}
		pattern, exact := arm.Pattern.(*frontend.EnumCasePatternExpr)
		if !exact || pattern.EnumType != e.ErrorType || seen[pattern.EnumOrdinal] {
			return nil, false
		}
		seen[pattern.EnumOrdinal] = true
		if pattern.EnumOrdinal == ordinal {
			if len(pattern.Bindings) != 1 {
				return nil, false
			}
			owned = pattern
		}
	}
	return owned, owned != nil
}

// lowerThrowingOwnedErrorScalarThrowV14 gives a direct throw of a scalar case
// of a multi-variant owned error enum its physical error token: zero, because
// that case carries no allocation. The catch cleanup tests the owned tag
// before it uses the token, so a zero token is never dropped or released.
func (l *lowerer) lowerThrowingOwnedErrorScalarThrowV14(
	expr frontend.Expr, expectedType string,
) {
	if l == nil || l.throwsType == "" || expectedType != l.throwsType ||
		l.returnType == l.throwsType ||
		l.physicalThrowTokenCountV3(callabi.LinuxX64SlotErrorTokenV2) != 1 ||
		!throwingOwnedErrorMultiVariantV14(l.throwsType, l.types) {
		return
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil {
		return
	}
	if _, registered := l.callResultOwnerTokens[call]; registered {
		return
	}
	typeName, variant, found := l.resolveEnumCaseConstructor(call)
	_, ordinal, _, _ := semantics.ThrowingOwnedErrorLayoutV12(l.throwsType, l.types)
	if !found || typeName != l.throwsType || variant.Ordinal == ordinal {
		return
	}
	for _, payload := range variant.PayloadTypes {
		if !throwingOwnedErrorScalarTypeV12(payload, l.types) {
			return
		}
	}
	tokenLocal := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: call.At})
	l.callResultOwnerTokens[call] = tokenLocal
}

// lowerThrowingOwnedErrorPayloadFreeThrowV14 is the zero-token hook for
// `throw E.case` of a payload-free non-owning case. The value is not a call,
// so its token cannot be keyed by call identity: the throw statement takes
// the returned scratch local as its error token. It returns false, emitting
// nothing, for every other throw.
func (l *lowerer) lowerThrowingOwnedErrorPayloadFreeThrowV14(
	expr frontend.Expr, hasToken bool,
) (int, bool) {
	field, named := expr.(*frontend.FieldAccessExpr)
	if l == nil || !named || field == nil || hasToken || l.throwsType == "" ||
		l.returnType == l.throwsType || field.EnumType != l.throwsType ||
		l.physicalThrowTokenCountV3(callabi.LinuxX64SlotErrorTokenV2) != 1 ||
		!throwingOwnedErrorMultiVariantV14(l.throwsType, l.types) {
		return 0, false
	}
	info := l.types[l.throwsType]
	variant, found := info.CaseMap[field.Field]
	if !found || variant.Ordinal != field.EnumOrdinal || len(variant.PayloadTypes) != 0 ||
		!semantics.ThrowingOwnedErrorScalarCaseV14(l.throwsType, field.Field, l.types) {
		return 0, false
	}
	tokenLocal := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: field.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: field.At})
	return tokenLocal, true
}

// validateThrowingOwnedErrorCatchCleanupsV14 proves the catch cleanup shape:
// one exact payload drop and release on each arm and on the no-default edge,
// all joining at one label, and one status branch whose success edge bypasses
// every cleanup. On a multi-variant enum each pair is guarded by the exact
// owned tag, so a scalar case never drops or releases its error token.
func validateThrowingOwnedErrorCatchCleanupsV14(
	fn ir.IRFunc,
	shape throwingOwnedErrorCatchSourceV12,
	ref ir.IRReleasePlanRefV1,
	tokenLocal, payloadLocal, tagLocal int,
	guarded bool,
	dispatchStart int,
) ([]int, error) {
	want := len(shape.expr.Cases)
	hasDefault := false
	for _, arm := range shape.expr.Cases {
		hasDefault = hasDefault || arm.Default
	}
	if !hasDefault {
		want++
	}
	drops := make([]int, 0, want)
	releases := 0
	for index, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRDropOwned:
			drops = append(drops, index)
		case ir.IRReleaseAllocation:
			releases++
		}
	}
	if len(drops) != want || releases != want {
		return nil, fmt.Errorf(
			"cleanup sites are drops:%d releases:%d, want %d ordered pairs",
			len(drops), releases, want,
		)
	}
	labels, err := throwingOwnedErrorCatchLabelsV12(fn)
	if err != nil {
		return nil, err
	}
	at := func(index int) ir.IRInstr {
		if index < 0 || index >= len(fn.Instrs) {
			return ir.IRInstr{Kind: ir.IRLabel, Label: -1}
		}
		return fn.Instrs[index]
	}
	endLabel := -1
	for pair, index := range drops {
		jump := index + 2
		if guarded {
			skip := at(index - 2)
			skipIndex, found := labels[skip.Label]
			if at(index-5).Kind != ir.IRLoadLocal || at(index-5).Local != tagLocal ||
				at(index-4).Kind != ir.IRConstI32 || at(index-4).Imm != shape.ordinal ||
				at(index-3).Kind != ir.IRCmpEqI32 || skip.Kind != ir.IRJmpIfZero ||
				!found || skipIndex != index+2 {
				return nil, fmt.Errorf("cleanup pair %d is not guarded by the owned tag", pair)
			}
			jump = index + 3
		}
		if at(index-1).Kind != ir.IRLoadLocal || at(index-1).Local != payloadLocal ||
			!throwingOwnedErrorCatchReleaseInstrV12(
				at(index), ir.IRDropOwned, ref, tokenLocal, fn,
			) ||
			!throwingOwnedErrorCatchReleaseInstrV12(
				at(index+1), ir.IRReleaseAllocation, ref, tokenLocal, fn,
			) || at(jump).Kind != ir.IRJmp {
			return nil, fmt.Errorf("cleanup pair %d is not the exact payload drop", pair)
		}
		if pair == 0 {
			endLabel = at(jump).Label
		} else if at(jump).Label != endLabel {
			return nil, fmt.Errorf("cleanup pairs do not join at one label")
		}
	}
	first, last := drops[0], drops[len(drops)-1]
	endIndex, found := labels[endLabel]
	if !found {
		return nil, fmt.Errorf("cleanup join label is absent")
	}
	statusBranches := 0
	successIndex := -1
	for index := dispatchStart; index < first; index++ {
		instr := fn.Instrs[index]
		target, found := labels[instr.Label]
		if instr.Kind == ir.IRJmpIfZero && found && target > last {
			statusBranches++
			successIndex = target
		}
	}
	if statusBranches != 1 || successIndex <= last || endIndex <= successIndex {
		return nil, fmt.Errorf("success edge does not bypass every cleanup pair")
	}
	tagDispatches := 0
	for index := dispatchStart; index+4 < first; index++ {
		unmatched, matched := at(index+3), at(index+4)
		unmatchedIndex, unmatchedFound := labels[unmatched.Label]
		matchedIndex, matchedFound := labels[matched.Label]
		if at(index).Kind != ir.IRLoadLocal || at(index).Local != tagLocal ||
			at(index+1).Kind != ir.IRConstI32 || at(index+1).Imm != shape.ordinal ||
			at(index+2).Kind != ir.IRCmpEqI32 || unmatched.Kind != ir.IRJmpIfZero ||
			matched.Kind != ir.IRJmp || !unmatchedFound || !matchedFound ||
			unmatchedIndex <= index+4 || unmatchedIndex >= first ||
			matchedIndex <= index+4 || matchedIndex >= last {
			continue
		}
		tagDispatches++
	}
	if tagDispatches != 1 {
		return nil, fmt.Errorf("enum tag dispatch does not separate the cleanup edges")
	}
	return drops, nil
}
