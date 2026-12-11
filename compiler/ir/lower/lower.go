package lower

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	lowermodel "tetra_language/compiler/ir/lower/model"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

type Options = lowermodel.Options

type runtimePolicy struct {
	hasBudget    bool
	budget       int32
	consentParam string
}

func runtimePolicyFromClauses(clauses []frontend.SemanticClause) runtimePolicy {
	policy := runtimePolicy{}
	for _, clause := range clauses {
		switch clause.Name {
		case "budget":
			if v, ok := clauseConstI32(clause.Value); ok {
				policy.hasBudget = true
				policy.budget = v
			}
		case "consent":
			if ident, ok := clause.Value.(*frontend.IdentExpr); ok {
				policy.consentParam = ident.Name
			}
		}
	}
	return policy
}

func clauseConstI32(expr frontend.Expr) (int32, bool) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		return e.Int32Value()
	case *frontend.UnaryExpr:
		if e.Op != frontend.TokenMinus {
			return 0, false
		}
		v, ok := e.X.(*frontend.NumberExpr)
		if !ok {
			return 0, false
		}
		if v.Literal.Suffix != frontend.IntegerLiteralSuffixNone ||
			v.Literal.MagnitudeU64 > uint64(1<<31) {
			return 0, false
		}
		return int32(-int64(v.Literal.MagnitudeU64)), true
	default:
		return 0, false
	}
}

type budgetCharge struct {
	kind ir.IRInstrKind
	cost int32
}

const (
	policyFailureDefaultSlot  int32 = 0
	policyFailureStatusTrap   int32 = 1
	policyFailureBudgetCodeV1 int32 = 0x5001
)

var budgetChargeTable = []budgetCharge{
	{kind: ir.IRWrite, cost: 1},
	{kind: ir.IRCall, cost: 1},
	{kind: ir.IRAllocBytes, cost: 1},
	{kind: ir.IRScopedBufferAlloc, cost: 1},
	{kind: ir.IRMakeSliceU8, cost: 1},
	{kind: ir.IRMakeSliceU16, cost: 1},
	{kind: ir.IRMakeSliceI32, cost: 1},
	{kind: ir.IRCollectionMakeV1, cost: 1},
	{kind: ir.IRStackSliceU8, cost: 1},
	{kind: ir.IRStackSliceU16, cost: 1},
	{kind: ir.IRStackSliceI32, cost: 1},
	{kind: ir.IRRegionEnter, cost: 1},
	{kind: ir.IRRegionMakeSliceU8, cost: 1},
	{kind: ir.IRRegionMakeSliceU16, cost: 1},
	{kind: ir.IRRegionMakeSliceI32, cost: 1},
	{kind: ir.IRRegionReset, cost: 1},
	{kind: ir.IRRawSliceFromParts, cost: 1},
	{kind: ir.IRSliceWindow, cost: 1},
	{kind: ir.IRSlicePrefix, cost: 1},
	{kind: ir.IRSliceSuffix, cost: 1},
	{kind: ir.IRIndexLoadI32, cost: 1},
	{kind: ir.IRIndexLoadI32Unchecked, cost: 1},
	{kind: ir.IRIndexStoreI32, cost: 1},
	{kind: ir.IRIndexLoadU8, cost: 1},
	{kind: ir.IRIndexLoadU8Unchecked, cost: 1},
	{kind: ir.IRIndexStoreU8, cost: 1},
	{kind: ir.IRIndexLoadU16, cost: 1},
	{kind: ir.IRIndexLoadU16Unchecked, cost: 1},
	{kind: ir.IRIndexStoreU16, cost: 1},
	{kind: ir.IRCollectionLoadV1, cost: 1},
	{kind: ir.IRCollectionTakeV1, cost: 1},
	{kind: ir.IRCollectionPutV1, cost: 1},
	{kind: ir.IRCollectionSwap, cost: 1},
	{kind: ir.IRCollectionTransfer, cost: 1},
	{kind: ir.IRCollectionDropPrefix, cost: 1},
	{kind: ir.IRCollectionSlotLive, cost: 1},
	{kind: ir.IRIslandNew, cost: 1},
	{kind: ir.IRIslandMakeSliceU8, cost: 1},
	{kind: ir.IRIslandMakeSliceU16, cost: 1},
	{kind: ir.IRIslandMakeSliceI32, cost: 1},
	{kind: ir.IRIslandReset, cost: 1},
	{kind: ir.IRCapIO, cost: 1},
	{kind: ir.IRCapMem, cost: 1},
	{kind: ir.IRMemReadI32, cost: 1},
	{kind: ir.IRMemWriteI32, cost: 1},
	{kind: ir.IRMemReadU8, cost: 1},
	{kind: ir.IRMemWriteU8, cost: 1},
	{kind: ir.IRMemReadPtr, cost: 1},
	{kind: ir.IRMemWritePtr, cost: 1},
	{kind: ir.IRMemWriteArchPtr, cost: 1},
	{kind: ir.IRMemReadI32Offset, cost: 1},
	{kind: ir.IRMemWriteI32Offset, cost: 1},
	{kind: ir.IRMemReadU8Offset, cost: 1},
	{kind: ir.IRMemWriteU8Offset, cost: 1},
	{kind: ir.IRMemReadPtrOffset, cost: 1},
	{kind: ir.IRMemWritePtrOffset, cost: 1},
	{kind: ir.IRMemWriteArchPtrOffset, cost: 1},
	{kind: ir.IRPtrAdd, cost: 1},
	{kind: ir.IRRawLoad, cost: 1},
	{kind: ir.IRRawStore, cost: 1},
	{kind: ir.IRDeviceOperation, cost: 1},
	{kind: ir.IRRawCopy, cost: 1},
	{kind: ir.IRZeroize, cost: 1},
	{kind: ir.IRMmioReadI32, cost: 1},
	{kind: ir.IRMmioWriteI32, cost: 1},
	{kind: ir.IRSymAddr, cost: 1},
	{kind: ir.IRCtxSwitch, cost: 1},
	{kind: ir.IRShadowStackToken, cost: 1},
	{kind: ir.IRAtomicLoadPtr, cost: 1},
	{kind: ir.IRAtomicStorePtr, cost: 1},
	{kind: ir.IRAtomicExchangePtr, cost: 1},
	{kind: ir.IRAtomicFetchAddPtr, cost: 1},
	{kind: ir.IRAtomicFetchSubPtr, cost: 1},
	{kind: ir.IRAtomicFetchAndPtr, cost: 1},
	{kind: ir.IRAtomicFetchOrPtr, cost: 1},
	{kind: ir.IRAtomicFetchXorPtr, cost: 1},
	{kind: ir.IRAtomicCompareExchangePtr, cost: 1},
	{kind: ir.IRAtomicFenceSeqCst, cost: 1},
	{kind: ir.IRAtomicFenceRelaxed, cost: 1},
	{kind: ir.IRAtomicFenceAcquire, cost: 1},
	{kind: ir.IRAtomicFenceRelease, cost: 1},
	{kind: ir.IRAtomicFenceAcqRel, cost: 1},
	{kind: ir.IRMemoryV2Init, cost: 1},
	{kind: ir.IRMemoryV2ProcessBinding, cost: 1},
	{kind: ir.IRAtomicLoadI32, cost: 1},
	{kind: ir.IRAtomicStoreI32, cost: 1},
	{kind: ir.IRAtomicExchangeI32, cost: 1},
	{kind: ir.IRAtomicCompareExchangeI32, cost: 1},
	{kind: ir.IRAtomicFetchAddI32, cost: 1},
	{kind: ir.IRAtomicFetchSubI32, cost: 1},
	{kind: ir.IRAtomicFetchAndI32, cost: 1},
	{kind: ir.IRAtomicFetchOrI32, cost: 1},
	{kind: ir.IRAtomicFetchXorI32, cost: 1},
	{kind: ir.IRAtomicLoadI64, cost: 1},
	{kind: ir.IRAtomicStoreI64, cost: 1},
	{kind: ir.IRAtomicExchangeI64, cost: 1},
	{kind: ir.IRAtomicCompareExchangeI64, cost: 1},
	{kind: ir.IRAtomicFetchAddI64, cost: 1},
	{kind: ir.IRAtomicFetchSubI64, cost: 1},
	{kind: ir.IRAtomicFetchAndI64, cost: 1},
	{kind: ir.IRAtomicFetchOrI64, cost: 1},
	{kind: ir.IRAtomicFetchXorI64, cost: 1},
	{kind: ir.IRAtomicLoadI8, cost: 1},
	{kind: ir.IRAtomicStoreI8, cost: 1},
	{kind: ir.IRAtomicExchangeI8, cost: 1},
	{kind: ir.IRAtomicCompareExchangeI8, cost: 1},
	{kind: ir.IRAtomicFetchAddI8, cost: 1},
	{kind: ir.IRAtomicFetchSubI8, cost: 1},
	{kind: ir.IRAtomicFetchAndI8, cost: 1},
	{kind: ir.IRAtomicFetchOrI8, cost: 1},
	{kind: ir.IRAtomicFetchXorI8, cost: 1},
	{kind: ir.IRAtomicLoadI16, cost: 1},
	{kind: ir.IRAtomicStoreI16, cost: 1},
	{kind: ir.IRAtomicExchangeI16, cost: 1},
	{kind: ir.IRAtomicCompareExchangeI16, cost: 1},
	{kind: ir.IRAtomicFetchAddI16, cost: 1},
	{kind: ir.IRAtomicFetchSubI16, cost: 1},
	{kind: ir.IRAtomicFetchAndI16, cost: 1},
	{kind: ir.IRAtomicFetchOrI16, cost: 1},
	{kind: ir.IRAtomicFetchXorI16, cost: 1},
	{kind: ir.IRMemoryRawAllocateV1, cost: 1},
}

func budgetChargeForInstr(kind ir.IRInstrKind) (int32, bool) {
	for _, charge := range budgetChargeTable {
		if charge.kind == kind {
			return charge.cost, true
		}
	}
	return 0, false
}

func budgetChargedInstr(kind ir.IRInstrKind) bool {
	_, ok := budgetChargeForInstr(kind)
	return ok
}

func Lower(checked *semantics.CheckedProgram) (*ir.IRProgram, error) {
	return LowerWithOptions(checked, Options{})
}

func LowerWithOptions(
	checked *semantics.CheckedProgram,
	opt Options,
) (*ir.IRProgram, error) {
	return nil, fmt.Errorf(
		("lower: LowerWithOptions requires an explicit allocation plan; " +
			"use LowerPlannedProgram or LowerWithPlan"),
	)
}

func LowerWithPlan(
	checked *semantics.CheckedProgram,
	plan *allocplan.Plan,
	opt Options,
) (*ir.IRProgram, error) {
	result, err := LowerPlannedProgram(checked, plan, opt)
	if err != nil {
		return nil, err
	}
	return result.Program, nil
}

func LowerModule(
	checked *semantics.CheckedProgram,
	module string,
) ([]ir.IRFunc, error) {
	return LowerModuleWithOptions(checked, module, Options{})
}

func LowerModuleWithOptions(
	checked *semantics.CheckedProgram,
	module string,
	opt Options,
) ([]ir.IRFunc, error) {
	return nil, fmt.Errorf(
		"lower: LowerModuleWithOptions requires an explicit allocation plan; use LowerModuleWithPlan",
	)
}

func LowerModuleWithPlan(
	checked *semantics.CheckedProgram,
	module string,
	plan *allocplan.Plan,
	opt Options,
) ([]ir.IRFunc, error) {
	result, err := LowerPlannedProgram(checked, plan, opt)
	if err != nil {
		return nil, err
	}
	return result.ModuleFuncs(module)
}

func allocationPlanByFunction(
	plan *allocplan.Plan,
) map[string]map[string]allocplan.Allocation {
	out := map[string]map[string]allocplan.Allocation{}
	if plan == nil {
		return out
	}
	for _, fn := range plan.Functions {
		row := map[string]allocplan.Allocation{}
		for _, alloc := range fn.Allocations {
			row[alloc.ID] = alloc
		}
		out[fn.Name] = row
	}
	return out
}

func allocationPlannerOptions(opt Options) allocplan.Options {
	return allocplan.Options{
		EnableStackLowering:  opt.StackAllocationLowering,
		EnableRegionPlanning: opt.FunctionTempRegionLowering,
		EnableRegionLowering: opt.FunctionTempRegionLowering,
	}
}

func collectOwnedReturnSummaries(
	checked *semantics.CheckedProgram,
	opt Options,
) map[string]ownedReturnSummary {
	if checked == nil || !opt.OwnedAllocDropLowering {
		return nil
	}
	out := map[string]ownedReturnSummary{}
	changed := true
	for changed {
		changed = false
		knownThrows := collectOwnedThrowSummaries(checked, opt, out)
		for _, fn := range checked.Funcs {
			if _, exists := out[fn.Name]; exists {
				continue
			}
			summary, ok := ownedReturnSummaryForCheckedFunc(
				fn,
				checked.FuncSigs,
				checked.Types,
				out,
				knownThrows,
			)
			if !ok {
				continue
			}
			out[fn.Name] = summary
			changed = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// collectRawPointerIdentityReturnParams proves the narrow direct identity
// shape that can preserve exact raw-pointer leaf metadata without adding a
// physical result side channel. The body must return one unchanged parameter.
func collectRawPointerIdentityReturnParams(
	checked *semantics.CheckedProgram,
) map[string]int {
	if checked == nil {
		return nil
	}
	out := make(map[string]int)
	for _, fn := range checked.Funcs {
		if fn.Decl == nil || fn.Async || len(fn.Decl.Body) != 1 {
			continue
		}
		ret, ok := fn.Decl.Body[0].(*frontend.ReturnStmt)
		if !ok {
			continue
		}
		value, ok := ret.Value.(*frontend.IdentExpr)
		if !ok {
			continue
		}
		sig, ok := checked.FuncSigs[fn.Name]
		if !ok || sig.ThrowsType != "" {
			continue
		}
		for index, param := range fn.Decl.Params {
			if param.Name != value.Name || index >= len(sig.ParamTypes) ||
				sig.ParamTypes[index] != sig.ReturnType {
				continue
			}
			info := checked.Types[sig.ReturnType]
			if info == nil || info.SlotCount != sig.ReturnSlots {
				continue
			}
			out[fn.Name] = index
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (l *lowerer) rawPointerIdentityReturnParamForCall(
	call *frontend.CallExpr,
) (int, bool) {
	if l == nil || call == nil || len(l.rawPointerReturnParams) == 0 {
		return 0, false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	resolved, ok := resolvedCallableFunctionName(name, l.funcs)
	if !ok {
		return 0, false
	}
	index, ok := l.rawPointerReturnParams[resolved]
	return index, ok && index >= 0 && index < len(call.Args)
}

func ownedReturnSummaryForCheckedFunc(
	fn semantics.CheckedFunc,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	known map[string]ownedReturnSummary,
	knownThrows map[string]ownedThrowSummary,
) (ownedReturnSummary, bool) {
	returnSlot, ok := ownedReturnStorageSlot(fn.ReturnType, types)
	if fn.Decl == nil ||
		!ok ||
		fn.ReturnOwnership == "borrow" ||
		fn.ReturnSlots <= returnSlot ||
		fn.Async {
		return ownedReturnSummary{}, false
	}
	allocLocals := map[string]int{}
	conditionalAllocLocals := map[string]ownedReturnCondition{}
	nonOwnedEnumTagLocals := map[string]int32{}
	returnedSource := ""
	returnedSlot := -1
	returnCount := 0
	conditionalReturn := ownedReturnCondition{}
	valid := true
	collectDirectOwnedReturnInfo(
		fn.Decl.Body,
		fn,
		funcs,
		types,
		known,
		knownThrows,
		allocLocals,
		conditionalAllocLocals,
		nonOwnedEnumTagLocals,
		&returnedSource,
		&returnedSlot,
		&returnCount,
		&conditionalReturn,
		&valid,
	)
	if !valid || returnCount == 0 || returnedSource == "" ||
		returnedSlot != returnSlot {
		return ownedReturnSummary{}, false
	}
	conditionalTagSlot := -1
	if conditionalReturn.conditional {
		var guardOK bool
		conditionalTagSlot, guardOK = conditionalOwnedReturnGuardSlot(
			fn.ReturnType,
			returnedSlot,
			types,
		)
		if !guardOK {
			return ownedReturnSummary{}, false
		}
	}
	return ownedReturnSummary{
		returnSlot:                  returnedSlot,
		conditional:                 conditionalReturn.conditional,
		conditionalTagSlot:          conditionalTagSlot,
		hasConditionalTagExactValue: conditionalReturn.hasExactTagValue,
		conditionalTagExactValue:    conditionalReturn.exactTagValue,
		layoutID: fmt.Sprintf(
			"layout:return:%s:%s",
			fn.Name,
			returnedSource,
		),
		domain:      ir.IROwnershipDomainHeap,
		releaseKind: ir.IRReleaseKindLinuxMmap,
	}, true
}

func collectOwnedThrowSummaries(
	checked *semantics.CheckedProgram,
	opt Options,
	ownedReturnSummaries map[string]ownedReturnSummary,
) map[string]ownedThrowSummary {
	if checked == nil || !opt.OwnedAllocDropLowering {
		return nil
	}
	out := map[string]ownedThrowSummary{}
	for _, fn := range checked.Funcs {
		summary, ok := ownedThrowSummaryForCheckedFunc(
			fn,
			checked.FuncSigs,
			checked.Types,
			ownedReturnSummaries,
		)
		if !ok {
			continue
		}
		out[fn.Name] = summary
	}
	out = refineThrowingOwnedErrorSummariesV12(checked, out)
	if len(out) == 0 {
		return nil
	}
	return out
}

func ownedThrowSummaryForCheckedFunc(
	fn semantics.CheckedFunc,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
) (ownedThrowSummary, bool) {
	throwSlot, ok := ownedThrowStorageSlot(fn.ThrowsType, types)
	if fn.Decl == nil ||
		fn.ThrowsType == "" ||
		!ok ||
		fn.Async {
		return ownedThrowSummary{}, false
	}
	allocLocals := map[string]int{}
	thrownSource := ""
	thrownSlot := -1
	thrownMultiSource := false
	throwCount := 0
	valid := true
	collectDirectOwnedThrowInfo(
		fn.Decl.Body,
		fn,
		funcs,
		types,
		knownReturns,
		allocLocals,
		&thrownSource,
		&thrownSlot,
		&thrownMultiSource,
		&throwCount,
		&valid,
	)
	if !valid || throwCount == 0 || thrownSource == "" || thrownSlot != throwSlot {
		return ownedThrowSummary{}, false
	}
	layoutSource := thrownSource
	if thrownMultiSource {
		layoutSource = fmt.Sprintf("slot%d", thrownSlot)
	}
	return ownedThrowSummary{
		errorSlot:    thrownSlot,
		alwaysThrows: stmtListAlwaysThrows(fn.Decl.Body),
		layoutID:     fmt.Sprintf("layout:throw:%s:%s", fn.Name, layoutSource),
		domain:       ir.IROwnershipDomainHeap,
		releaseKind:  ir.IRReleaseKindLinuxMmap,
	}, true
}

func collectDirectOwnedReturnInfo(
	stmts []frontend.Stmt,
	fn semantics.CheckedFunc,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	known map[string]ownedReturnSummary,
	knownThrows map[string]ownedThrowSummary,
	allocLocals map[string]int,
	conditionalAllocLocals map[string]ownedReturnCondition,
	nonOwnedEnumTagLocals map[string]int32,
	returnedSource *string,
	returnedSlot *int,
	returnCount *int,
	conditionalReturn *ownedReturnCondition,
	valid *bool,
) {
	if !*valid {
		return
	}
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			info, ok := fn.Locals[s.Name]
			if _, storageOK := ownedReturnStorageSlot(info.TypeName, types); ok && storageOK {
				if nonOwnedTag, tagOK := enumConstructorNonOwnedTag(s.Value, info.TypeName, types); tagOK {
					deleteOwnedReturnSourcesForBase(allocLocals, s.Name)
					deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, s.Name)
					nonOwnedEnumTagLocals[s.Name] = nonOwnedTag
					continue
				}
				if info.TypeName == "ptr" && isDirectAllocBytesCall(s.Value) {
					allocLocals[s.Name] = 0
					deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, s.Name)
					delete(nonOwnedEnumTagLocals, s.Name)
					continue
				}
				if source, sourceSlot, sourceCondition, ok := conditionalOwnedReturnCallSource(
					s.Value,
					funcs,
					known,
				); ok {
					allocLocals[s.Name] = sourceSlot
					setOwnedReturnSourceCondition(conditionalAllocLocals, s.Name, sourceCondition)
					delete(nonOwnedEnumTagLocals, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
					continue
				}
				if source, sourceSlot, ok := directOwnedReturnSource(s.Value, funcs, known, allocLocals); ok {
					sourceCondition := ownedReturnSourceCondition(conditionalAllocLocals, source)
					allocLocals[s.Name] = sourceSlot
					setOwnedReturnSourceCondition(conditionalAllocLocals, s.Name, sourceCondition)
					delete(nonOwnedEnumTagLocals, s.Name)
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
					continue
				}
				if source, destSlot, ok := enumConstructorOwnedReturnSource(
					s.Value,
					info.TypeName,
					funcs,
					types,
					known,
					allocLocals,
				); ok {
					sourceCondition := ownedReturnSourceCondition(conditionalAllocLocals, source)
					allocLocals[s.Name] = destSlot
					setOwnedReturnSourceCondition(conditionalAllocLocals, s.Name, sourceCondition)
					delete(nonOwnedEnumTagLocals, s.Name)
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
					continue
				}
				if source, destSlot, sourceCondition, ok := matchExprOwnedReturnSourceInfo(
					s.Value,
					info.TypeName,
					funcs,
					types,
					known,
					allocLocals,
				); ok {
					sourceCondition = mergeOwnedReturnConditions(
						sourceCondition,
						ownedReturnSourceCondition(conditionalAllocLocals, source),
					)
					allocLocals[s.Name] = destSlot
					setOwnedReturnSourceCondition(conditionalAllocLocals, s.Name, sourceCondition)
					delete(nonOwnedEnumTagLocals, s.Name)
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
					continue
				}
				if source, destSlot, ok := catchExprOwnedReturnSource(
					s.Value,
					info.TypeName,
					funcs,
					types,
					known,
					knownThrows,
					allocLocals,
				); ok {
					allocLocals[s.Name] = destSlot
					deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, s.Name)
					delete(nonOwnedEnumTagLocals, s.Name)
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
					continue
				}
				if source, destSlot, sourceCondition, ok := catchExprNonOwnedErrorOwnedResultSourceInfo(
					s.Value,
					info.TypeName,
					funcs,
					types,
					known,
				); ok {
					allocLocals[s.Name] = destSlot
					setOwnedReturnSourceCondition(conditionalAllocLocals, s.Name, sourceCondition)
					delete(nonOwnedEnumTagLocals, s.Name)
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
					continue
				}
				if source, destSlot, sourceCondition, ok := catchExprOwnedErrorMixedResultSourceInfo(
					s.Value,
					info.TypeName,
					funcs,
					types,
					known,
					knownThrows,
				); ok {
					allocLocals[s.Name] = destSlot
					setOwnedReturnSourceCondition(conditionalAllocLocals, s.Name, sourceCondition)
					delete(nonOwnedEnumTagLocals, s.Name)
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
					continue
				}
				if source, destSlot, fieldName, fieldSlot, ok := structLiteralOwnedReturnSource(
					s.Value,
					info.TypeName,
					funcs,
					types,
					known,
					allocLocals,
				); ok {
					allocLocals[s.Name] = destSlot
					deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, s.Name)
					delete(nonOwnedEnumTagLocals, s.Name)
					if fieldName != "" {
						allocLocals[fieldOwnedReturnSourceName(s.Name, []string{fieldName})] = fieldSlot
					}
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, s.Name)
				}
			}
		case *frontend.AssignStmt:
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				info, ok := fn.Locals[id.Name]
				if !ok || !ownedReturnStorageType(info.TypeName, types) {
					continue
				}
				if s.Op == 0 {
					if nonOwnedTag, tagOK := enumConstructorNonOwnedTag(s.Value, info.TypeName, types); tagOK {
						deleteOwnedReturnSourcesForBase(allocLocals, id.Name)
						deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, id.Name)
						nonOwnedEnumTagLocals[id.Name] = nonOwnedTag
						continue
					}
					if info.TypeName == "ptr" && isDirectAllocBytesCall(s.Value) {
						allocLocals[id.Name] = 0
						deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, id.Name)
						delete(nonOwnedEnumTagLocals, id.Name)
						continue
					}
					if source, sourceSlot, sourceCondition, ok := conditionalOwnedReturnCallSource(
						s.Value,
						funcs,
						known,
					); ok {
						allocLocals[id.Name] = sourceSlot
						setOwnedReturnSourceCondition(conditionalAllocLocals, id.Name, sourceCondition)
						delete(nonOwnedEnumTagLocals, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
					if source, sourceSlot, ok := directOwnedReturnSource(s.Value, funcs, known, allocLocals); ok {
						sourceCondition := ownedReturnSourceCondition(conditionalAllocLocals, source)
						allocLocals[id.Name] = sourceSlot
						setOwnedReturnSourceCondition(conditionalAllocLocals, id.Name, sourceCondition)
						delete(nonOwnedEnumTagLocals, id.Name)
						forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
					if source, destSlot, ok := enumConstructorOwnedReturnSource(
						s.Value,
						info.TypeName,
						funcs,
						types,
						known,
						allocLocals,
					); ok {
						sourceCondition := ownedReturnSourceCondition(conditionalAllocLocals, source)
						allocLocals[id.Name] = destSlot
						setOwnedReturnSourceCondition(conditionalAllocLocals, id.Name, sourceCondition)
						delete(nonOwnedEnumTagLocals, id.Name)
						forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
					if source, destSlot, sourceCondition, ok := matchExprOwnedReturnSourceInfo(
						s.Value,
						info.TypeName,
						funcs,
						types,
						known,
						allocLocals,
					); ok {
						sourceCondition = mergeOwnedReturnConditions(
							sourceCondition,
							ownedReturnSourceCondition(conditionalAllocLocals, source),
						)
						allocLocals[id.Name] = destSlot
						setOwnedReturnSourceCondition(conditionalAllocLocals, id.Name, sourceCondition)
						delete(nonOwnedEnumTagLocals, id.Name)
						forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
					if source, destSlot, ok := catchExprOwnedReturnSource(
						s.Value,
						info.TypeName,
						funcs,
						types,
						known,
						knownThrows,
						allocLocals,
					); ok {
						allocLocals[id.Name] = destSlot
						deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, id.Name)
						delete(nonOwnedEnumTagLocals, id.Name)
						forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
					if source, destSlot, sourceCondition, ok := catchExprNonOwnedErrorOwnedResultSourceInfo(
						s.Value,
						info.TypeName,
						funcs,
						types,
						known,
					); ok {
						allocLocals[id.Name] = destSlot
						setOwnedReturnSourceCondition(conditionalAllocLocals, id.Name, sourceCondition)
						delete(nonOwnedEnumTagLocals, id.Name)
						forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
					if source, destSlot, sourceCondition, ok := catchExprOwnedErrorMixedResultSourceInfo(
						s.Value,
						info.TypeName,
						funcs,
						types,
						known,
						knownThrows,
					); ok {
						allocLocals[id.Name] = destSlot
						setOwnedReturnSourceCondition(conditionalAllocLocals, id.Name, sourceCondition)
						delete(nonOwnedEnumTagLocals, id.Name)
						forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
					if source, destSlot, fieldName, fieldSlot, ok := structLiteralOwnedReturnSource(
						s.Value,
						info.TypeName,
						funcs,
						types,
						known,
						allocLocals,
					); ok {
						allocLocals[id.Name] = destSlot
						deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, id.Name)
						delete(nonOwnedEnumTagLocals, id.Name)
						if fieldName != "" {
							allocLocals[fieldOwnedReturnSourceName(id.Name, []string{fieldName})] = fieldSlot
						}
						forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
						forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, id.Name)
						continue
					}
				}
				deleteOwnedReturnSourcesForBase(allocLocals, id.Name)
				deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, id.Name)
				delete(nonOwnedEnumTagLocals, id.Name)
				continue
			}

			baseName, fields, pos, ok := splitFieldPathLower(s.Target)
			if !ok || len(fields) == 0 {
				continue
			}
			info, ok := fn.Locals[baseName]
			ownedSlot, storageOK := ownedReturnStorageSlot(info.TypeName, types)
			if !ok || !storageOK {
				continue
			}
			fieldType, fieldSlots, fieldOffset, err := resolveFieldChainLower(
				info.TypeName,
				info.Base,
				fields,
				types,
				pos,
			)
			if err != nil {
				deleteOwnedReturnSourcesForBase(allocLocals, baseName)
				delete(nonOwnedEnumTagLocals, baseName)
				continue
			}
			fieldSlot := fieldOffset - info.Base
			fieldOwnedSlot, fieldStorageOK := ownedReturnStorageSlot(fieldType, types)
			if !fieldStorageOK ||
				fieldOwnedSlot < 0 ||
				fieldOwnedSlot >= fieldSlots ||
				fieldSlot+fieldOwnedSlot != ownedSlot {
				deleteOwnedReturnSourcesForBase(allocLocals, baseName)
				continue
			}
			fieldSource := fieldOwnedReturnSourceName(baseName, fields)
			if s.Op == 0 {
				if fieldType == "ptr" && isDirectAllocBytesCall(s.Value) {
					allocLocals[baseName] = ownedSlot
					allocLocals[fieldSource] = fieldOwnedSlot
					deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, baseName)
					delete(nonOwnedEnumTagLocals, baseName)
					continue
				}
				if source, sourceSlot, ok := directOwnedReturnSource(
					s.Value,
					funcs,
					known,
					allocLocals,
				); ok &&
					sourceSlot ==
						fieldOwnedSlot {
					sourceCondition := ownedReturnSourceCondition(conditionalAllocLocals, source)
					allocLocals[baseName] = ownedSlot
					allocLocals[fieldSource] = fieldOwnedSlot
					setOwnedReturnSourceCondition(conditionalAllocLocals, baseName, sourceCondition)
					setOwnedReturnSourceCondition(conditionalAllocLocals, fieldSource, sourceCondition)
					delete(nonOwnedEnumTagLocals, baseName)
					forgetMovedOwnedReturnSource(allocLocals, source, baseName)
					forgetMovedOwnedReturnConditionalSource(conditionalAllocLocals, source, baseName)
					continue
				}
			}
			deleteOwnedReturnSourcesForBase(allocLocals, baseName)
			deleteOwnedReturnConditionalSourcesForBase(conditionalAllocLocals, baseName)
			delete(nonOwnedEnumTagLocals, baseName)
		case *frontend.ReturnStmt:
			*returnCount++
			source, sourceSlot, ok := directOwnedReturnSource(s.Value, funcs, known, allocLocals)
			if ok {
				*conditionalReturn = mergeOwnedReturnConditions(
					*conditionalReturn,
					ownedReturnSourceCondition(conditionalAllocLocals, source),
				)
			}
			if !ok {
				if isNoneExpr(s.Value) && optionalOwnedReturnTagSlot(fn.ReturnType, types) >= 0 {
					*conditionalReturn = mergeOwnedReturnConditions(
						*conditionalReturn,
						ownedReturnCondition{conditional: true},
					)
					continue
				}
				if callSource, callSlot, callCondition, callOK := conditionalOwnedReturnCallSource(
					s.Value,
					funcs,
					known,
				); callOK {
					source = callSource
					sourceSlot = callSlot
					*conditionalReturn = mergeOwnedReturnConditions(*conditionalReturn, callCondition)
					ok = true
				}
			}
			if !ok {
				if enumSource, destSlot, enumOK := enumConstructorOwnedReturnSource(
					s.Value,
					fn.ReturnType,
					funcs,
					types,
					known,
					allocLocals,
				); enumOK {
					source = enumSource
					sourceSlot = destSlot
					ok = true
				}
			}
			if !ok {
				if matchSource, destSlot, matchCondition, matchOK := matchExprOwnedReturnSourceInfo(
					s.Value,
					fn.ReturnType,
					funcs,
					types,
					known,
					allocLocals,
				); matchOK {
					source = matchSource
					sourceSlot = destSlot
					*conditionalReturn = mergeOwnedReturnConditions(
						*conditionalReturn,
						mergeOwnedReturnConditions(
							matchCondition,
							ownedReturnSourceCondition(conditionalAllocLocals, matchSource),
						),
					)
					ok = true
				}
			}
			if !ok {
				if structSource, destSlot, fieldName, _, structOK := structLiteralOwnedReturnSource(
					s.Value,
					fn.ReturnType,
					funcs,
					types,
					known,
					allocLocals,
				); structOK {
					if structSource == "" && fieldName != "" {
						structSource = fmt.Sprintf(
							"inline:core.__alloc_bytes_internal:%s.%s", fn.ReturnType, fieldName,
						)
					}
					if structSource == "" {
						*valid = false
						return
					}
					source = structSource
					sourceSlot = destSlot
					ok = true
				}
			}
			if !ok {
				if catchSource, catchSlot, catchOK := catchExprOwnedReturnSource(
					s.Value,
					fn.ReturnType,
					funcs,
					types,
					known,
					knownThrows,
					allocLocals,
				); catchOK {
					source = catchSource
					sourceSlot = catchSlot
					ok = true
				}
			}
			if !ok {
				if catchSource,
					catchSlot,
					catchCondition,
					catchOK := catchExprNonOwnedErrorOwnedResultSourceInfo(

					s.Value,

					fn.ReturnType,

					funcs,

					types,

					known,
				); catchOK {
					source = catchSource
					sourceSlot = catchSlot
					*conditionalReturn = mergeOwnedReturnConditions(*conditionalReturn, catchCondition)
					ok = true
				}
			}
			if !ok {
				if catchSource, catchSlot, catchCondition, catchOK := catchExprOwnedErrorMixedResultSourceInfo(
					s.Value,
					fn.ReturnType,
					funcs,
					types,
					known,
					knownThrows,
				); catchOK {
					source = catchSource
					sourceSlot = catchSlot
					*conditionalReturn = mergeOwnedReturnConditions(*conditionalReturn, catchCondition)
					ok = true
				}
			}
			if !ok {
				*valid = false
				return
			}
			if *returnedSource == "" {
				*returnedSource = source
				*returnedSlot = sourceSlot
			} else if *returnedSource != source {
				*valid = false
				return
			} else if *returnedSlot != sourceSlot {
				*valid = false
				return
			}
		case *frontend.IfStmt:
			thenLocals := cloneOwnedReturnSourceLocals(allocLocals)
			thenConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
			thenNonOwnedTags := cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals)
			fallthroughLocals := cloneOwnedReturnSourceLocals(allocLocals)
			fallthroughConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
			fallthroughNonOwnedTags := cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals)
			collectDirectOwnedReturnInfo(
				s.Then,
				fn,
				funcs,
				types,
				known,
				knownThrows,
				thenLocals,
				thenConditionalLocals,
				thenNonOwnedTags,
				returnedSource,
				returnedSlot,
				returnCount,
				conditionalReturn,
				valid,
			)
			if !*valid {
				return
			}
			if len(s.Else) > 0 {
				elseLocals := cloneOwnedReturnSourceLocals(allocLocals)
				elseConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
				elseNonOwnedTags := cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals)
				collectDirectOwnedReturnInfo(
					s.Else,
					fn,
					funcs,
					types,
					known,
					knownThrows,
					elseLocals,
					elseConditionalLocals,
					elseNonOwnedTags,
					returnedSource,
					returnedSlot,
					returnCount,
					conditionalReturn,
					valid,
				)
				if !*valid {
					return
				}
				mergeOwnedReturnSourceIfBranchFacts(
					allocLocals,
					conditionalAllocLocals,
					nonOwnedEnumTagLocals,
					thenLocals,
					thenConditionalLocals,
					thenNonOwnedTags,
					elseLocals,
					elseConditionalLocals,
					elseNonOwnedTags,
					fn,
					types,
				)
			} else {
				mergeOwnedReturnSourceIfBranchFacts(
					allocLocals,
					conditionalAllocLocals,
					nonOwnedEnumTagLocals,
					thenLocals,
					thenConditionalLocals,
					thenNonOwnedTags,
					fallthroughLocals,
					fallthroughConditionalLocals,
					fallthroughNonOwnedTags,
					fn,
					types,
				)
			}
		case *frontend.IfLetStmt:
			thenLocals := cloneOwnedReturnSourceLocals(allocLocals)
			thenConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
			collectDirectOwnedReturnInfo(
				s.Then,
				fn,
				funcs,
				types,
				known,
				knownThrows,
				thenLocals,
				thenConditionalLocals,
				cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals),
				returnedSource,
				returnedSlot,
				returnCount,
				conditionalReturn,
				valid,
			)
			if !*valid {
				return
			}
			if len(s.Else) > 0 {
				elseLocals := cloneOwnedReturnSourceLocals(allocLocals)
				elseConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
				collectDirectOwnedReturnInfo(
					s.Else,
					fn,
					funcs,
					types,
					known,
					knownThrows,
					elseLocals,
					elseConditionalLocals,
					cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals),
					returnedSource,
					returnedSlot,
					returnCount,
					conditionalReturn,
					valid,
				)
			}
		case *frontend.WhileStmt:
			bodyLocals := cloneOwnedReturnSourceLocals(allocLocals)
			bodyConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
			collectDirectOwnedReturnInfo(
				s.Body,
				fn,
				funcs,
				types,
				known,
				knownThrows,
				bodyLocals,
				bodyConditionalLocals,
				cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals),
				returnedSource,
				returnedSlot,
				returnCount,
				conditionalReturn,
				valid,
			)
		case *frontend.ForRangeStmt:
			bodyLocals := cloneOwnedReturnSourceLocals(allocLocals)
			bodyConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
			collectDirectOwnedReturnInfo(
				s.Body,
				fn,
				funcs,
				types,
				known,
				knownThrows,
				bodyLocals,
				bodyConditionalLocals,
				cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals),
				returnedSource,
				returnedSlot,
				returnCount,
				conditionalReturn,
				valid,
			)
		case *frontend.MatchStmt:
			mergeCaseFacts := matchStmtOwnedReturnBranchMergeOK(s)
			mergedLocals := map[string]int(nil)
			mergedConditionals := map[string]ownedReturnCondition(nil)
			mergedNonOwnedTags := map[string]int32(nil)
			for _, c := range s.Cases {
				caseLocals := cloneOwnedReturnSourceLocals(allocLocals)
				caseConditionalLocals := cloneOwnedReturnSourceConditionals(conditionalAllocLocals)
				caseNonOwnedTags := cloneOwnedReturnSourceNonOwnedEnumTags(nonOwnedEnumTagLocals)
				collectDirectOwnedReturnInfo(
					c.Body,
					fn,
					funcs,
					types,
					known,
					knownThrows,
					caseLocals,
					caseConditionalLocals,
					caseNonOwnedTags,
					returnedSource,
					returnedSlot,
					returnCount,
					conditionalReturn,
					valid,
				)
				if !*valid {
					return
				}
				if mergeCaseFacts {
					if mergedLocals == nil {
						mergedLocals = caseLocals
						mergedConditionals = caseConditionalLocals
						mergedNonOwnedTags = caseNonOwnedTags
					} else {
						nextLocals := map[string]int{}
						nextConditionals := map[string]ownedReturnCondition{}
						nextNonOwnedTags := map[string]int32{}
						mergeOwnedReturnSourceIfBranchFacts(
							nextLocals,
							nextConditionals,
							nextNonOwnedTags,
							mergedLocals,
							mergedConditionals,
							mergedNonOwnedTags,
							caseLocals,
							caseConditionalLocals,
							caseNonOwnedTags,
							fn,
							types,
						)
						mergedLocals = nextLocals
						mergedConditionals = nextConditionals
						mergedNonOwnedTags = nextNonOwnedTags
					}
				}
			}
			if mergeCaseFacts && mergedLocals != nil {
				for name := range allocLocals {
					delete(allocLocals, name)
				}
				for name := range conditionalAllocLocals {
					delete(conditionalAllocLocals, name)
				}
				for name := range nonOwnedEnumTagLocals {
					delete(nonOwnedEnumTagLocals, name)
				}
				for name, slot := range mergedLocals {
					allocLocals[name] = slot
				}
				for name, condition := range mergedConditionals {
					setOwnedReturnSourceCondition(conditionalAllocLocals, name, condition)
				}
				for name, tag := range mergedNonOwnedTags {
					nonOwnedEnumTagLocals[name] = tag
				}
			}
		case *frontend.UnsafeStmt:
			collectDirectOwnedReturnInfo(
				s.Body,
				fn,
				funcs,
				types,
				known,
				knownThrows,
				allocLocals,
				conditionalAllocLocals,
				nonOwnedEnumTagLocals,
				returnedSource,
				returnedSlot,
				returnCount,
				conditionalReturn,
				valid,
			)
		}
	}
}

func collectDirectOwnedThrowInfo(
	stmts []frontend.Stmt,
	fn semantics.CheckedFunc,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
	allocLocals map[string]int,
	thrownSource *string,
	thrownSlot *int,
	thrownMultiSource *bool,
	throwCount *int,
	valid *bool,
) {
	if !*valid {
		return
	}
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			info, ok := fn.Locals[s.Name]
			if _, storageOK := ownedReturnStorageSlot(info.TypeName, types); ok && storageOK {
				if info.TypeName == "ptr" && isDirectAllocBytesCall(s.Value) {
					allocLocals[s.Name] = 0
					continue
				}
				if source, sourceSlot, ok := directOwnedReturnSource(
					s.Value,
					funcs,
					knownReturns,
					allocLocals,
				); ok {
					allocLocals[s.Name] = sourceSlot
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					continue
				}
				if source, destSlot, ok := enumConstructorOwnedReturnSource(
					s.Value,
					info.TypeName,
					funcs,
					types,
					knownReturns,
					allocLocals,
				); ok {
					allocLocals[s.Name] = destSlot
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
					continue
				}
				if source, destSlot, fieldName, fieldSlot, ok := structLiteralOwnedReturnSource(
					s.Value,
					info.TypeName,
					funcs,
					types,
					knownReturns,
					allocLocals,
				); ok {
					allocLocals[s.Name] = destSlot
					if fieldName != "" {
						allocLocals[fieldOwnedReturnSourceName(s.Name, []string{fieldName})] = fieldSlot
					}
					forgetMovedOwnedReturnSource(allocLocals, source, s.Name)
				}
			}
		case *frontend.AssignStmt:
			id, ok := s.Target.(*frontend.IdentExpr)
			if !ok {
				continue
			}
			info, ok := fn.Locals[id.Name]
			if !ok || !ownedReturnStorageType(info.TypeName, types) {
				continue
			}
			if s.Op == 0 {
				if info.TypeName == "ptr" && isDirectAllocBytesCall(s.Value) {
					allocLocals[id.Name] = 0
					continue
				}
				if source, sourceSlot, ok := directOwnedReturnSource(
					s.Value,
					funcs,
					knownReturns,
					allocLocals,
				); ok {
					allocLocals[id.Name] = sourceSlot
					forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
					continue
				}
				if source, destSlot, ok := enumConstructorOwnedReturnSource(
					s.Value,
					info.TypeName,
					funcs,
					types,
					knownReturns,
					allocLocals,
				); ok {
					allocLocals[id.Name] = destSlot
					forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
					continue
				}
				if source, destSlot, fieldName, fieldSlot, ok := structLiteralOwnedReturnSource(
					s.Value,
					info.TypeName,
					funcs,
					types,
					knownReturns,
					allocLocals,
				); ok {
					allocLocals[id.Name] = destSlot
					if fieldName != "" {
						allocLocals[fieldOwnedReturnSourceName(id.Name, []string{fieldName})] = fieldSlot
					}
					forgetMovedOwnedReturnSource(allocLocals, source, id.Name)
					continue
				}
			}
			deleteOwnedReturnSourcesForBase(allocLocals, id.Name)
		case *frontend.ThrowStmt:
			if _, ok := enumConstructorNonOwnedTag(s.Value, fn.ThrowsType, types); ok {
				continue
			}
			*throwCount++
			source, sourceSlot, ok := directOwnedReturnSource(s.Value, funcs, knownReturns, allocLocals)
			if !ok {
				if enumSource, destSlot, enumOK := enumConstructorOwnedReturnSource(
					s.Value,
					fn.ThrowsType,
					funcs,
					types,
					knownReturns,
					allocLocals,
				); enumOK {
					source = enumSource
					sourceSlot = destSlot
					ok = true
				}
			}
			if !ok {
				if structSource, destSlot, fieldName, _, structOK := structLiteralOwnedReturnSource(
					s.Value,
					fn.ThrowsType,
					funcs,
					types,
					knownReturns,
					allocLocals,
				); structOK {
					if structSource == "" && fieldName != "" {
						structSource = fmt.Sprintf(
							"inline:core.__alloc_bytes_internal:%s.%s", fn.ThrowsType, fieldName,
						)
					}
					if structSource == "" {
						*valid = false
						return
					}
					source = structSource
					sourceSlot = destSlot
					ok = true
				}
			}
			if !ok {
				*valid = false
				return
			}
			if *thrownSource == "" {
				*thrownSource = source
				*thrownSlot = sourceSlot
			} else if *thrownSlot != sourceSlot {
				*valid = false
				return
			} else if *thrownSource != source {
				*thrownMultiSource = true
			}
		case *frontend.IfStmt:
			thenLocals := cloneOwnedReturnSourceLocals(allocLocals)
			collectDirectOwnedThrowInfo(
				s.Then,
				fn,
				funcs,
				types,
				knownReturns,
				thenLocals,
				thrownSource,
				thrownSlot,
				thrownMultiSource,
				throwCount,
				valid,
			)
			if !*valid {
				return
			}
			if len(s.Else) > 0 {
				elseLocals := cloneOwnedReturnSourceLocals(allocLocals)
				collectDirectOwnedThrowInfo(
					s.Else,
					fn,
					funcs,
					types,
					knownReturns,
					elseLocals,
					thrownSource,
					thrownSlot,
					thrownMultiSource,
					throwCount,
					valid,
				)
			}
		case *frontend.UnsafeStmt:
			collectDirectOwnedThrowInfo(
				s.Body,
				fn,
				funcs,
				types,
				knownReturns,
				allocLocals,
				thrownSource,
				thrownSlot,
				thrownMultiSource,
				throwCount,
				valid,
			)
		}
	}
}

func stmtListAlwaysThrows(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		if stmtAlwaysThrows(stmt) {
			return true
		}
		if _, ok := stmt.(*frontend.ReturnStmt); ok {
			return false
		}
	}
	return false
}

func stmtAlwaysThrows(stmt frontend.Stmt) bool {
	switch s := stmt.(type) {
	case *frontend.ThrowStmt:
		return true
	case *frontend.UnsafeStmt:
		return stmtListAlwaysThrows(s.Body)
	case *frontend.IfStmt:
		return len(s.Else) > 0 && stmtListAlwaysThrows(s.Then) && stmtListAlwaysThrows(s.Else)
	case *frontend.MatchStmt:
		if len(s.Cases) == 0 {
			return false
		}
		for _, c := range s.Cases {
			if !stmtListAlwaysThrows(c.Body) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func cloneOwnedReturnSourceLocals(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for name, owned := range in {
		out[name] = owned
	}
	return out
}

type ownedReturnCondition struct {
	conditional      bool
	hasExactTagValue bool
	exactTagValue    int32
}

func cloneOwnedReturnSourceConditionals(
	in map[string]ownedReturnCondition,
) map[string]ownedReturnCondition {
	out := make(map[string]ownedReturnCondition, len(in))
	for name, condition := range in {
		out[name] = condition
	}
	return out
}

func cloneOwnedReturnSourceNonOwnedEnumTags(in map[string]int32) map[string]int32 {
	out := make(map[string]int32, len(in))
	for name, tag := range in {
		out[name] = tag
	}
	return out
}

func mergeOwnedReturnSourceBranchFacts(
	out map[string]int,
	conditionals map[string]ownedReturnCondition,
	thenLocals map[string]int,
	thenConditionals map[string]ownedReturnCondition,
	elseLocals map[string]int,
	elseConditionals map[string]ownedReturnCondition,
) {
	for name := range out {
		delete(out, name)
	}
	for name := range conditionals {
		delete(conditionals, name)
	}
	for name, thenSlot := range thenLocals {
		elseSlot, ok := elseLocals[name]
		if !ok || elseSlot != thenSlot {
			continue
		}
		thenCondition := thenConditionals[name]
		elseCondition := elseConditionals[name]
		if thenCondition != elseCondition {
			continue
		}
		out[name] = thenSlot
		setOwnedReturnSourceCondition(conditionals, name, thenCondition)
	}
}

func mergeOwnedReturnSourceIfBranchFacts(
	out map[string]int,
	conditionals map[string]ownedReturnCondition,
	nonOwnedTags map[string]int32,
	thenLocals map[string]int,
	thenConditionals map[string]ownedReturnCondition,
	thenNonOwnedTags map[string]int32,
	elseLocals map[string]int,
	elseConditionals map[string]ownedReturnCondition,
	elseNonOwnedTags map[string]int32,
	fn semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo,
) {
	for name := range out {
		delete(out, name)
	}
	for name := range conditionals {
		delete(conditionals, name)
	}
	for name := range nonOwnedTags {
		delete(nonOwnedTags, name)
	}
	mergedNames := map[string]bool{}
	for name, thenSlot := range thenLocals {
		thenCondition := thenConditionals[name]
		if elseSlot, ok := elseLocals[name]; ok && elseSlot == thenSlot {
			elseCondition := elseConditionals[name]
			if thenCondition == elseCondition {
				out[name] = thenSlot
				setOwnedReturnSourceCondition(conditionals, name, thenCondition)
				mergedNames[name] = true
			}
			continue
		}
		if elseTag, ok := elseNonOwnedTags[name]; ok {
			if condition, ok := conditionalOwnedReturnConditionForBranchLocal(
				name,
				thenSlot,
				thenCondition,
				elseTag,
				fn,
				types,
			); ok {
				out[name] = thenSlot
				setOwnedReturnSourceCondition(conditionals, name, condition)
				mergedNames[name] = true
			}
		}
	}
	for name, elseSlot := range elseLocals {
		if mergedNames[name] {
			continue
		}
		elseCondition := elseConditionals[name]
		if thenTag, ok := thenNonOwnedTags[name]; ok {
			if condition, ok := conditionalOwnedReturnConditionForBranchLocal(
				name,
				elseSlot,
				elseCondition,
				thenTag,
				fn,
				types,
			); ok {
				out[name] = elseSlot
				setOwnedReturnSourceCondition(conditionals, name, condition)
				mergedNames[name] = true
			}
		}
	}
	for name, thenTag := range thenNonOwnedTags {
		if elseTag, ok := elseNonOwnedTags[name]; ok && elseTag == thenTag &&
			!mergedNames[name] {
			nonOwnedTags[name] = thenTag
		}
	}
}

func conditionalOwnedReturnConditionForBranchLocal(
	name string,
	ownedSlot int,
	ownedCondition ownedReturnCondition,
	nonOwnedTag int32,
	fn semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo,
) (ownedReturnCondition, bool) {
	info, ok := fn.Locals[name]
	if !ok {
		return ownedReturnCondition{}, false
	}
	ownedTag, ok := uniqueOwnedEnumTagValue(info.TypeName, ownedSlot, types)
	if !ok || ownedTag == nonOwnedTag {
		return ownedReturnCondition{}, false
	}
	if _, ok := conditionalOwnedReturnGuardSlot(info.TypeName, ownedSlot, types); !ok {
		return ownedReturnCondition{}, false
	}
	if ownedCondition.conditional {
		if !ownedCondition.hasExactTagValue ||
			ownedCondition.exactTagValue != ownedTag {
			return ownedReturnCondition{}, false
		}
		return ownedCondition, true
	}
	return ownedReturnCondition{
		conditional:      true,
		hasExactTagValue: true,
		exactTagValue:    ownedTag,
	}, true
}
