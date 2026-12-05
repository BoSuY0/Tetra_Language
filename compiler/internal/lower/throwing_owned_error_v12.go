package lower

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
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
