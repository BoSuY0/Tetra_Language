package lower

import (
	"fmt"
	"sort"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/callabi"
	lowertasks "tetra_language/compiler/ir/lower/tasks"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) exprContainsTrackedOwnedValue(expr frontend.Expr) bool {
	if expr == nil {
		return false
	}
	if _, _, ok := l.ownedAllocCleanupForExprWithTarget(expr); ok {
		return true
	}
	if cleanup, _, ok := l.ownedAllocCleanupForCatchRelayResult(expr); ok &&
		cleanup.local >= 0 {
		return true
	}
	if catchExpr, ok := expr.(*frontend.CatchExpr); ok && catchExpr != nil &&
		ownedReturnStorageType(catchExpr.ResultType, l.types) {
		if call, ok := catchExpr.Call.(*frontend.CallExpr); ok {
			if _, ok := l.ownedThrowSummaryForCallExpr(call); ok {
				return true
			}
		}
	}
	if _, ok := l.ownedReturnSummaryForCallExpr(expr); ok {
		return true
	}
	if isDirectAllocBytesCall(expr) {
		return true
	}
	switch e := expr.(type) {
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if l.exprContainsTrackedOwnedValue(field.Value) {
				return true
			}
		}
	}
	return false
}

func exprContainsTryExpr(expr frontend.Expr) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *frontend.TryExpr:
		return true
	case *frontend.AwaitExpr:
		return exprContainsTryExpr(e.X)
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			if exprContainsTryExpr(arg) {
				return true
			}
		}
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if exprContainsTryExpr(field.Value) {
				return true
			}
		}
	case *frontend.BinaryExpr:
		return exprContainsTryExpr(e.Left) || exprContainsTryExpr(e.Right)
	case *frontend.UnaryExpr:
		return exprContainsTryExpr(e.X)
	case *frontend.FieldAccessExpr:
		return exprContainsTryExpr(e.Base)
	case *frontend.IndexExpr:
		return exprContainsTryExpr(e.Base) || exprContainsTryExpr(e.Index)
	case *frontend.MatchExpr:
		if exprContainsTryExpr(e.Value) {
			return true
		}
		for _, c := range e.Cases {
			if exprContainsTryExpr(c.Pattern) || exprContainsTryExpr(c.Guard) ||
				exprContainsTryExpr(c.Value) {
				return true
			}
		}
	case *frontend.CatchExpr:
		if exprContainsTryExpr(e.Call) {
			return true
		}
		for _, c := range e.Cases {
			if exprContainsTryExpr(c.Pattern) || exprContainsTryExpr(c.Guard) ||
				exprContainsTryExpr(c.Value) {
				return true
			}
		}
	}
	return false
}

func (l *lowerer) rememberOwnedAllocCleanupForLet(
	name string,
	info semantics.LocalInfo,
	value frontend.Expr,
) {
	if !l.ownedAllocDropLowering || !ownedReturnStorageType(info.TypeName, l.types) {
		return
	}
	if sourceCleanup, sourceTarget, ok := l.ownedAllocCleanupForExprWithTarget(value); ok {
		if destLocal, ok := ownedAllocCleanupTransferLocal(
			sourceCleanup,
			sourceTarget,
			info.Base,
			info.SlotCount,
		); ok {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, destLocal)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForStructLiteralField(
		value,
		info.TypeName,
	); ok {
		if destSlot >= 0 && destSlot < info.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, info.Base+destSlot)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForEnumConstructorPayload(
		value,
		info.TypeName,
	); ok {
		if destSlot >= 0 && destSlot < info.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, info.Base+destSlot)
			return
		}
	}
	if sourceCleanup,
		destSlot,
		conditionalTagSlot,
		conditional,
		ok := l.ownedAllocCleanupForMatchResult(

		value,

		info.TypeName,
	); ok {
		if destSlot >= 0 && destSlot < info.SlotCount {
			l.rememberOwnedAllocCleanupAtLocal(
				sourceCleanup,
				info.Base+destSlot,
				info.Base+conditionalTagSlot,
				conditional,
			)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForCatchRelayResult(value); ok {
		if destSlot >= 0 && destSlot < info.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, info.Base+destSlot)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForNonOwnedErrorCatchResult(value); ok {
		if destSlot >= 0 && destSlot < info.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, info.Base+destSlot)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForOwnedErrorMixedCatchResult(value); ok {
		if destSlot >= 0 && destSlot < info.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, info.Base+destSlot)
			return
		}
	}
	if summary, ok := l.ownedReturnSummaryForCallExpr(value); ok {
		cleanup, ok := l.ownedAllocCleanupForReturnSummary(
			summary,
			info.TypeName,
			info.Base,
			info.SlotCount,
		)
		if ok {
			l.ownedAllocCleanups = append(l.ownedAllocCleanups, cleanup)
		}
		return
	}
	if info.TypeName != "ptr" || !isDirectAllocBytesCall(value) {
		return
	}
	l.ownedAllocCleanups = append(l.ownedAllocCleanups, ownedAllocCleanup{
		local:       info.Base,
		scopeDepth:  l.ownedLocalScopeDepthForLocal(info.Base),
		layoutID:    "layout:core.__alloc_bytes_internal:" + name,
		domain:      ir.IROwnershipDomainHeap,
		releaseKind: ir.IRReleaseKindLinuxMmap,
	})
}

func (l *lowerer) rememberOwnedAllocCleanupForAssignedLocal(
	target lvalueInfo,
	value frontend.Expr,
) {
	if !l.ownedAllocDropLowering || !ownedReturnStorageType(target.TypeName, l.types) {
		return
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForStructLiteralField(
		value,
		target.TypeName,
	); ok {
		if destSlot >= 0 && destSlot < target.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, target.Base+destSlot)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForEnumConstructorPayload(
		value,
		target.TypeName,
	); ok {
		if destSlot >= 0 && destSlot < target.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, target.Base+destSlot)
			return
		}
	}
	if sourceCleanup,
		destSlot,
		conditionalTagSlot,
		conditional,
		ok := l.ownedAllocCleanupForMatchResult(

		value,

		target.TypeName,
	); ok {
		if destSlot >= 0 && destSlot < target.SlotCount {
			l.rememberOwnedAllocCleanupAtLocal(
				sourceCleanup,
				target.Base+destSlot,
				target.Base+conditionalTagSlot,
				conditional,
			)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForCatchRelayResult(value); ok {
		if destSlot >= 0 && destSlot < target.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, target.Base+destSlot)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForNonOwnedErrorCatchResult(value); ok {
		if destSlot >= 0 && destSlot < target.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, target.Base+destSlot)
			return
		}
	}
	if sourceCleanup, destSlot, ok := l.ownedAllocCleanupForOwnedErrorMixedCatchResult(value); ok {
		if destSlot >= 0 && destSlot < target.SlotCount {
			l.transferOwnedAllocCleanupToLocal(sourceCleanup, target.Base+destSlot)
			return
		}
	}
	if summary, ok := l.ownedReturnSummaryForCallExpr(value); ok {
		cleanup, ok := l.ownedAllocCleanupForReturnSummary(
			summary,
			target.TypeName,
			target.Base,
			target.SlotCount,
		)
		if ok {
			l.ownedAllocCleanups = append(l.ownedAllocCleanups, cleanup)
		}
		return
	}
	if target.TypeName != "ptr" || !isDirectAllocBytesCall(value) {
		return
	}
	name := target.Name
	if name == "" {
		name = fmt.Sprintf("local%d", target.Base)
	}
	l.ownedAllocCleanups = append(l.ownedAllocCleanups, ownedAllocCleanup{
		local:       target.Base,
		scopeDepth:  l.ownedLocalScopeDepthForLocal(target.Base),
		layoutID:    "layout:core.__alloc_bytes_internal:" + name,
		domain:      ir.IROwnershipDomainHeap,
		releaseKind: ir.IRReleaseKindLinuxMmap,
	})
}

func (l *lowerer) ownedAllocCleanupForReturnSummary(
	summary ownedReturnSummary,
	typeName string,
	base int,
	slotCount int,
) (ownedAllocCleanup, bool) {
	if summary.returnSlot < 0 || summary.returnSlot >= slotCount {
		return ownedAllocCleanup{}, false
	}
	local := base + summary.returnSlot
	cleanup := ownedAllocCleanup{
		local:       local,
		scopeDepth:  l.ownedLocalScopeDepthForLocal(local),
		layoutID:    summary.layoutID,
		domain:      summary.domain,
		releaseKind: summary.releaseKind,
	}
	if summary.conditional {
		tagSlot := summary.conditionalTagSlot
		if tagSlot < 0 || tagSlot >= slotCount || tagSlot == summary.returnSlot {
			return ownedAllocCleanup{}, false
		}
		cleanup.conditionalLocal = base + tagSlot
		cleanup.hasConditionalLocal = true
		cleanup.hasConditionalTagExactValue = summary.hasConditionalTagExactValue
		cleanup.conditionalTagExactValue = summary.conditionalTagExactValue
	}
	return cleanup, true
}

func (l *lowerer) ownedAllocCleanupForStructLiteralField(
	expr frontend.Expr,
	destType string,
) (ownedAllocCleanup, int, bool) {
	return l.ownedAllocCleanupForStructLiteralFieldInType(
		expr,
		destType,
		map[string]bool{},
	)
}

func (l *lowerer) ownedAllocCleanupForEnumConstructorPayload(
	expr frontend.Expr,
	destType string,
) (ownedAllocCleanup, int, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return ownedAllocCleanup{}, 0, false
	}
	typeName, caseInfo, ok := enumCaseConstructorInfo(call, destType, l.types)
	if !ok || typeName != destType {
		return ownedAllocCleanup{}, 0, false
	}
	destOwnedSlot, ok := ownedReturnStorageSlot(destType, l.types)
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	payloadOffset := 1
	for i, arg := range call.Args {
		if i >= len(caseInfo.PayloadTypes) || i >= len(caseInfo.PayloadSlots) {
			return ownedAllocCleanup{}, 0, false
		}
		payloadType := caseInfo.PayloadTypes[i]
		payloadSlots := caseInfo.PayloadSlots[i]
		payloadOwnedSlot, ok := ownedReturnStorageSlot(payloadType, l.types)
		if !ok || payloadOwnedSlot < 0 || payloadOwnedSlot >= payloadSlots {
			payloadOffset += payloadSlots
			continue
		}
		destSlot := payloadOffset + payloadOwnedSlot
		if destSlot != destOwnedSlot {
			return ownedAllocCleanup{}, 0, false
		}
		if payloadType == "ptr" && isDirectAllocBytesCall(arg) {
			return ownedAllocCleanup{
				local: -1,
				layoutID: fmt.Sprintf(
					"layout:core.__alloc_bytes_internal:%s.%s",
					destType,
					caseInfo.Name,
				),
				domain:      ir.IROwnershipDomainHeap,
				releaseKind: ir.IRReleaseKindLinuxMmap,
			}, destSlot, true
		}
		if summary, ok := l.ownedReturnSummaryForCallExpr(arg); ok {
			if summary.returnSlot != payloadOwnedSlot {
				return ownedAllocCleanup{}, 0, false
			}
			return ownedAllocCleanup{
				local:       -1,
				layoutID:    summary.layoutID,
				domain:      summary.domain,
				releaseKind: summary.releaseKind,
			}, destSlot, true
		}
		cleanup, sourceTarget, ok := l.ownedAllocCleanupForExprWithTarget(arg)
		if ok {
			sourceSlot := cleanup.local - sourceTarget.Base
			if sourceSlot != payloadOwnedSlot {
				return ownedAllocCleanup{}, 0, false
			}
			return cleanup, destSlot, true
		}
		nestedCleanup, nestedSlot, nestedOK := l.ownedAllocCleanupForStructLiteralField(
			arg,
			payloadType,
		)
		if !nestedOK || nestedSlot != payloadOwnedSlot {
			return ownedAllocCleanup{}, 0, false
		}
		return nestedCleanup, destSlot, true
	}
	return ownedAllocCleanup{}, 0, false
}

func (l *lowerer) ownedAllocCleanupForMatchResult(
	expr frontend.Expr,
	destType string,
) (ownedAllocCleanup, int, int, ownedReturnCondition, bool) {
	matchExpr, ok := expr.(*frontend.MatchExpr)
	if !ok || matchExpr == nil || len(matchExpr.Cases) == 0 {
		return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
	}
	destOwnedSlot, ok := ownedReturnStorageSlot(destType, l.types)
	if !ok {
		return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
	}
	if !matchExprOwnedResultGuardCoverageOK(matchExpr.Cases) {
		return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
	}
	var cleanup ownedAllocCleanup
	haveCleanup := false
	hasNonOwnedArm := false
	allNonOwnedTagsZero := true
	ownedTagValue := int32(-1)
	for _, c := range matchExpr.Cases {
		armCleanup, armSlot, ok := l.ownedAllocCleanupForEnumConstructorPayload(
			c.Value,
			destType,
		)
		if !ok {
			nonOwnedTag, tagOK := enumConstructorNonOwnedTag(c.Value, destType, l.types)
			if !tagOK {
				return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
			}
			if nonOwnedTag != 0 {
				allNonOwnedTagsZero = false
			}
			hasNonOwnedArm = true
			continue
		}
		if armSlot != destOwnedSlot || armCleanup.local >= 0 {
			return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
		}
		if _, caseInfo, caseOK := enumConstructorInfoForValue(c.Value, destType, l.types); !caseOK {
			return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
		} else if ownedTagValue < 0 {
			ownedTagValue = caseInfo.Ordinal
		} else if ownedTagValue != caseInfo.Ordinal {
			return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
		}
		if !haveCleanup {
			cleanup = armCleanup
			haveCleanup = true
			continue
		}
		if cleanup.layoutID != armCleanup.layoutID ||
			cleanup.domain != armCleanup.domain ||
			cleanup.releaseKind != armCleanup.releaseKind {
			return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
		}
	}
	if !haveCleanup {
		return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
	}
	condition, conditionOK := ownedReturnConditionForEnumMixedResult(
		hasNonOwnedArm,
		allNonOwnedTagsZero,
		ownedTagValue,
	)
	if !conditionOK {
		return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
	}
	conditionalTagSlot := -1
	if condition.conditional {
		var guardOK bool
		conditionalTagSlot, guardOK = conditionalOwnedReturnGuardSlot(
			destType,
			destOwnedSlot,
			l.types,
		)
		if !guardOK {
			return ownedAllocCleanup{}, 0, 0, ownedReturnCondition{}, false
		}
	}
	return cleanup, destOwnedSlot, conditionalTagSlot, condition, true
}

func (l *lowerer) ownedAllocCleanupForStructLiteralFieldInType(
	expr frontend.Expr,
	destType string,
	visiting map[string]bool,
) (ownedAllocCleanup, int, bool) {
	lit, ok := expr.(*frontend.StructLitExpr)
	if !ok || lit == nil {
		return ownedAllocCleanup{}, 0, false
	}
	destOwnedSlot, ok := ownedReturnStorageSlot(destType, l.types)
	if !ok {
		return ownedAllocCleanup{}, 0, false
	}
	info, ok := l.types[destType]
	if !ok || info == nil || info.Kind != semantics.TypeStruct {
		return ownedAllocCleanup{}, 0, false
	}
	if visiting[destType] {
		return ownedAllocCleanup{}, 0, false
	}
	visiting[destType] = true
	defer delete(visiting, destType)

	fieldValues := make(map[string]frontend.Expr, len(lit.Fields))
	for _, field := range lit.Fields {
		fieldValues[field.Name] = field.Value
	}
	for _, field := range info.Fields {
		fieldOwnedSlot, ok := ownedReturnStorageSlot(field.TypeName, l.types)
		if !ok || fieldOwnedSlot < 0 || fieldOwnedSlot >= field.SlotCount {
			continue
		}
		destSlot := field.Offset + fieldOwnedSlot
		if destSlot != destOwnedSlot {
			continue
		}
		value, ok := fieldValues[field.Name]
		if !ok {
			return ownedAllocCleanup{}, 0, false
		}
		if field.TypeName == "ptr" && isDirectAllocBytesCall(value) {
			return ownedAllocCleanup{
				local: -1,
				layoutID: fmt.Sprintf(
					"layout:core.__alloc_bytes_internal:%s.%s",
					destType,
					field.Name,
				),
				domain:      ir.IROwnershipDomainHeap,
				releaseKind: ir.IRReleaseKindLinuxMmap,
			}, destSlot, true
		}
		if summary, ok := l.ownedReturnSummaryForCallExpr(value); ok {
			if summary.returnSlot != fieldOwnedSlot {
				return ownedAllocCleanup{}, 0, false
			}
			return ownedAllocCleanup{
				local:       -1,
				layoutID:    summary.layoutID,
				domain:      summary.domain,
				releaseKind: summary.releaseKind,
			}, destSlot, true
		}
		cleanup, sourceTarget, ok := l.ownedAllocCleanupForExprWithTarget(value)
		if ok {
			sourceSlot := cleanup.local - sourceTarget.Base
			if sourceSlot != fieldOwnedSlot {
				return ownedAllocCleanup{}, 0, false
			}
			return cleanup, destSlot, true
		}
		nestedCleanup, nestedSlot, nestedOK := l.ownedAllocCleanupForStructLiteralFieldInType(
			value,
			field.TypeName,
			visiting,
		)
		if !nestedOK || nestedSlot != fieldOwnedSlot {
			return ownedAllocCleanup{}, 0, false
		}
		return nestedCleanup, destSlot, true
	}
	return ownedAllocCleanup{}, 0, false
}

func (l *lowerer) ownedAllocCleanupForExpr(
	expr frontend.Expr,
) (ownedAllocCleanup, bool) {
	cleanup, _, ok := l.ownedAllocCleanupForExprWithTarget(expr)
	return cleanup, ok
}

func (l *lowerer) ownedAllocCleanupForExprWithTarget(
	expr frontend.Expr,
) (ownedAllocCleanup, lvalueInfo, bool) {
	target, ok := l.ownedAllocCleanupTargetForExpr(expr)
	if !ok {
		return ownedAllocCleanup{}, lvalueInfo{}, false
	}
	local, ok := l.ownedAllocCleanupLocalForExpr(expr)
	if !ok {
		return ownedAllocCleanup{}, lvalueInfo{}, false
	}
	for _, cleanup := range l.ownedAllocCleanups {
		if cleanup.local == local {
			return cleanup, target, true
		}
	}
	return ownedAllocCleanup{}, lvalueInfo{}, false
}

func ownedAllocCleanupTransferLocal(
	cleanup ownedAllocCleanup,
	sourceTarget lvalueInfo,
	destBase int,
	destSlotCount int,
) (int, bool) {
	if sourceTarget.SlotCount <= 0 || destSlotCount <= 0 {
		return -1, false
	}
	offset := cleanup.local - sourceTarget.Base
	if offset < 0 || offset >= sourceTarget.SlotCount || offset >= destSlotCount {
		return -1, false
	}
	return destBase + offset, true
}

func (l *lowerer) ownedReturnSummaryForCallExpr(
	expr frontend.Expr,
) (ownedReturnSummary, bool) {
	if !l.ownedAllocDropLowering {
		return ownedReturnSummary{}, false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return ownedReturnSummary{}, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	sig, ok := l.funcs[call.Name]
	if !ok || sig.ThrowsType != "" {
		return ownedReturnSummary{}, false
	}
	summary, ok := l.ownedReturnSummaryForCallName(call.Name)
	if !ok || summary.returnSlot < 0 || summary.returnSlot >= sig.ReturnSlots {
		return ownedReturnSummary{}, false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return ownedReturnSummary{}, false
		}
	}
	return summary, true
}

func (l *lowerer) ownedReturnSummaryForCallName(
	name string,
) (ownedReturnSummary, bool) {
	if !l.ownedAllocDropLowering || len(l.ownedReturnSummaries) == 0 {
		return ownedReturnSummary{}, false
	}
	summary, ok := l.ownedReturnSummaries[name]
	return summary, ok
}

func (l *lowerer) ownedThrowSummaryForCallExpr(
	expr frontend.Expr,
) (ownedThrowSummary, bool) {
	if !l.ownedAllocDropLowering {
		return ownedThrowSummary{}, false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return ownedThrowSummary{}, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	sig, ok := l.funcs[call.Name]
	if !ok || sig.ThrowsType == "" {
		return ownedThrowSummary{}, false
	}
	summary, ok := l.ownedThrowSummaryForCallName(call.Name)
	if !ok || summary.errorSlot < 0 {
		return ownedThrowSummary{}, false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return ownedThrowSummary{}, false
		}
	}
	return summary, true
}

func (l *lowerer) ownedThrowSummaryForCallName(name string) (ownedThrowSummary, bool) {
	if !l.ownedAllocDropLowering || len(l.ownedThrowSummaries) == 0 {
		return ownedThrowSummary{}, false
	}
	summary, ok := l.ownedThrowSummaries[name]
	return summary, ok
}

func isDirectAllocBytesCall(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	return call.Name == "core.__alloc_bytes_internal"
}

func (l *lowerer) emitZeroSlots(count int, pos frontend.Position) {
	for i := 0; i < count; i++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	}
}

func (l *lowerer) emitZeroSlotsRaw(count int, pos frontend.Position) {
	for i := 0; i < count; i++ {
		l.emitRaw(
			ir.IRInstr{Kind: ir.IRConstI32, Imm: policyFailureDefaultSlot, Pos: pos},
		)
	}
}

// Returning a scalar local does not name the owner transferred by an inout lane.
func (l *lowerer) scalarReturnWithInoutTokens() bool {
	if l.physicalOwnerTokenABI == nil || l.throwsType != "" ||
		(l.returnType != "bool" && semantics.ScalarKind(l.returnType, l.types) == scalar.Invalid) {
		return false
	}
	inout := false
	for _, slot := range l.physicalOwnerTokenABI.contract.ResultSlots {
		switch slot.Kind {
		case callabi.LinuxX64SlotResultTokenV2:
			return false
		case callabi.LinuxX64SlotInoutTokenV2:
			inout = true
		}
	}
	return inout
}

func (l *lowerer) emitInoutReturnSlots(pos frontend.Position) {
	for _, local := range l.inoutReturnLocals {
		for slot := 0; slot < local.SlotCount; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local.Base + slot, Pos: pos})
		}
	}
	if l.physicalOwnerTokenABI != nil {
		for _, slot := range l.physicalOwnerTokenABI.contract.ResultSlots {
			if slot.Kind != callabi.LinuxX64SlotInoutTokenV2 || slot.Token == nil {
				continue
			}
			for _, input := range l.physicalOwnerTokenABI.contract.ParamTokenSlots {
				if input.Lane.ParamIndex == slot.Token.ParamIndex &&
					input.Lane.LeafPath == slot.Token.LeafPath {
					l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Pos: pos,
						Local: physicalMetadataLocalSlot(l.physicalOwnerTokenABI, input.Slot)})
				}
			}
		}
	}
}

func (l *lowerer) collectInoutWritebacks(
	args []frontend.Expr,
	ownership []string,
) ([]inoutWriteback, error) {
	if len(ownership) == 0 {
		return nil, nil
	}
	writebacks := make([]inoutWriteback, 0)
	for i, owner := range ownership {
		if owner != "inout" {
			continue
		}
		if i >= len(args) {
			break
		}
		target, err := l.resolveLValue(args[i])
		if err != nil {
			return nil, err
		}
		if !target.Global && target.Base < 0 {
			return nil, fmt.Errorf(
				"%s: inout writeback target cannot be lowered",
				frontend.FormatPos(args[i].Pos()),
			)
		}
		writebacks = append(writebacks, inoutWriteback{
			Base:      target.Base,
			SlotCount: target.SlotCount,
			Global:    target.Global,
		})
	}
	return writebacks, nil
}

func (l *lowerer) emitInoutWritebacks(
	writebacks []inoutWriteback,
	pos frontend.Position,
) {
	for i := len(writebacks) - 1; i >= 0; i-- {
		writeback := writebacks[i]
		storeKind := ir.IRStoreLocal
		if writeback.Global {
			storeKind = ir.IRStoreGlobal
		}
		for slot := writeback.SlotCount - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{Kind: storeKind, Local: writeback.Base + slot, Pos: pos})
		}
	}
}

func (l *lowerer) emitInoutSliceOwnerWritebacks(
	call *frontend.CallExpr,
	sig semantics.FuncSig,
	pos frontend.Position,
) error {
	if !l.trackIslandSliceOwners || call == nil {
		return nil
	}
	destinations := make([]int, 0, len(sig.InoutSliceOwnerSummary))
	for paramIndex := range sig.InoutSliceOwnerSummary {
		if l.physicalOwnerTokenEnabled && semantics.InoutOwnedReleaseWritebackV1(sig, paramIndex) {
			continue
		}
		destinations = append(destinations, paramIndex)
	}
	sort.Ints(destinations)
	type writebackPlan struct {
		destinationPath string
		owner           string
		tokenLocal      int
		snapshotLocal   int
	}
	plans := make([]writebackPlan, 0)
	destinationRoots := make([]string, 0, len(destinations))
	identityLeaves := make(map[string]bool)
	for _, paramIndex := range destinations {
		if paramIndex < 0 || paramIndex >= len(call.Args) {
			continue
		}
		dst, ok := islandLocalPath(call.Args[paramIndex])
		if !ok {
			return fmt.Errorf(
				"%s: inout slice owner writeback requires local storage",
				frontend.FormatPos(call.Args[paramIndex].Pos()),
			)
		}
		destinationRoots = append(destinationRoots, dst)
		summary := sig.InoutSliceOwnerSummary[paramIndex]
		leaves := make([]string, 0, len(summary))
		for leaf := range summary {
			leaves = append(leaves, leaf)
		}
		sort.Strings(leaves)
		for _, leaf := range leaves {
			dstPath := joinIslandSlicePath(dst, leaf)
			provenances := summary[leaf]
			if len(provenances) != 1 {
				return conditionalInoutSliceOwnerTokenABIError(pos, dstPath)
			}
			provenance := provenances[0]
			if provenance.ParamIndex == semantics.SummaryParamNone {
				l.ensureIslandSliceOwnerToken(dstPath, pos)
				continue
			}
			if provenance.ParamIndex < 0 || provenance.ParamIndex >= len(call.Args) {
				return conditionalInoutSliceOwnerTokenABIError(pos, dstPath)
			}
			source, ok := islandLocalPath(call.Args[provenance.ParamIndex])
			if !ok {
				return conditionalInoutSliceOwnerTokenABIError(pos, dstPath)
			}
			source = joinIslandSlicePath(source, provenance.ParamPath)
			if source == dstPath {
				// Identity writeback keeps the canonical token slot dominant across
				// branches. A replacement scratch slot may be unset on another path.
				identityLeaves[dstPath] = true
				continue
			}
			sourceToken, found := l.islandSliceOwnerTokens[source]
			if !found {
				return conditionalInoutSliceOwnerTokenABIError(pos, dstPath)
			}
			plan := writebackPlan{
				destinationPath: dstPath,
				owner:           l.islandSliceLocals[source],
				tokenLocal:      l.ensureIslandSliceOwnerToken(dstPath, pos),
				snapshotLocal:   l.allocScratchSlots(1),
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: sourceToken, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: plan.snapshotLocal, Pos: pos})
			plans = append(plans, plan)
		}
	}
	for _, root := range destinationRoots {
		l.clearIslandSliceLocalTreeExcept(root, identityLeaves, pos)
	}
	for _, plan := range plans {
		if plan.owner != "" {
			l.islandSliceLocals[plan.destinationPath] = plan.owner
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: plan.snapshotLocal, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: plan.tokenLocal, Pos: pos})
	}
	for paramIndex, ownership := range sig.ParamOwnership {
		if ownership != "consume" || paramIndex >= len(call.Args) {
			continue
		}
		if source, ok := islandLocalPath(call.Args[paramIndex]); ok {
			l.emitClearIslandScopedSliceLocals([]string{source}, pos)
			l.clearIslandSliceLocalTree(source, pos)
		}
	}
	return nil
}

func conditionalInoutSliceOwnerTokenABIError(
	pos frontend.Position,
	path string,
) error {
	return fmt.Errorf(
		"%s: conditional inout slice owner requires runtime owner-token ABI for '%s'",
		frontend.FormatPos(pos),
		path,
	)
}

// emitBudgetFailureHandler is the public lowering ABI for budget exhaustion.
// Non-throwing functions return their
// normal result shape filled with zero/default slots. Throwing functions return
// the normal throwing result shape with a zero/default error payload and status
// 1, so catch/try observe a deterministic trap-shaped error result.
func (l *lowerer) emitBudgetFailureHandler(pos frontend.Position) {
	l.emitRaw(ir.IRInstr{Kind: ir.IRLabel, Label: l.budgetFailLabel, Pos: pos})
	if l.canonicalRelease != nil && len(l.canonicalRelease.expected) > 0 {
		// A canonical release plan describes each release exactly once on its
		// modeled control-flow edge. Budget exhaustion is terminal when live
		// owned values exist, so it cannot invent a duplicate unplanned cleanup
		// or coerce denial into a normal return value.
		l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: policyFailureBudgetCodeV1, Pos: pos})
		l.emitRaw(ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     runtimeabi.ScalarTrapSymbolV1,
			ArgSlots: 1,
			RetSlots: 0,
			Pos:      pos,
		})
		l.emitRaw(ir.IRInstr{Kind: ir.IRJmp, Label: l.budgetFailLabel, Pos: pos})
		return
	}
	if l.stagedTaskTarget.SlotCount > 4 {
		if err := l.emitStageTypedTaskStatus(
			policyFailureDefaultSlot,
			policyFailureStatusTrap,
			l.stagedTaskTarget.SlotCount,
			pos,
		); err == nil {
			l.emitCleanupRaw(pos)
			l.emitOwnedAllocCleanupRaw(pos)
			l.emitRaw(
				ir.IRInstr{Kind: ir.IRConstI32, Imm: policyFailureStatusTrap, Pos: pos},
			)
			l.emitRaw(ir.IRInstr{Kind: ir.IRReturn, Pos: pos})
			return
		}
	}
	if l.throwsType != "" {
		if l.throwCompact {
			l.emitRaw(
				ir.IRInstr{
					Kind: ir.IRConstI32,
					Imm:  policyFailureDefaultSlot,
					Pos:  pos,
				},
			)
		} else {
			l.emitZeroSlotsRaw(l.throwSuccessSlots, pos)
			l.emitZeroSlotsRaw(l.throwErrorSlots, pos)
		}
		l.emitRaw(
			ir.IRInstr{Kind: ir.IRConstI32, Imm: policyFailureStatusTrap, Pos: pos},
		)
	} else {
		l.emitZeroSlotsRaw(l.abiReturnSlots, pos)
	}
	l.emitCleanupRaw(pos)
	l.emitOwnedAllocCleanupRaw(pos)
	l.emitRaw(ir.IRInstr{Kind: ir.IRReturn, Pos: pos})
}

// emitPrivacyFailureHandler never coerces a privacy denial into a normal
// language value. The broker's stable failure code is passed to the existing
// no-return scalar trap boundary. If a hostile provider returns, the loop keeps
// execution away from user code and observable sink effects.
func (l *lowerer) emitPrivacyFailureHandler(pos frontend.Position) {
	l.emitRaw(ir.IRInstr{Kind: ir.IRLabel, Label: l.privacyFailLabel, Pos: pos})
	l.emitRaw(ir.IRInstr{
		Kind:  ir.IRLoadLocal,
		Local: l.privacyStatusLocal,
		Pos:   pos,
	})
	l.emitRaw(ir.IRInstr{
		Kind:     ir.IRCall,
		Name:     runtimeabi.ScalarTrapSymbolV1,
		ArgSlots: 1,
		RetSlots: 0,
		Pos:      pos,
	})
	l.emitRaw(ir.IRInstr{Kind: ir.IRJmp, Label: l.privacyFailLabel, Pos: pos})
}

func (l *lowerer) emitConvertedThrowFromScratch(
	srcType, dstType string,
	pos frontend.Position,
) (int, error) {
	return l.emitConvertedValueFromScratch(srcType, dstType, l.throwScratchBase, pos)
}

func (l *lowerer) lowerTypedTaskJoin(
	call *frontend.CallExpr,
	pos frontend.Position,
) (int, error) {
	if l.throwsType == "" {
		return 0, fmt.Errorf(
			"%s: try is only allowed in throwing functions",
			frontend.FormatPos(pos),
		)
	}
	if len(call.TypeArgs) != 1 {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed expects one explicit error type argument",
			frontend.FormatPos(call.At),
		)
	}
	errorType := call.TypeArgs[0].Name
	if errorType == "" {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed missing resolved error type",
			frontend.FormatPos(call.At),
		)
	}
	if errorType != l.throwsType {
		return 0, fmt.Errorf(
			"%s: thrown error type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(call.At),
			l.throwsType,
			errorType,
		)
	}
	errorInfo, ok := l.types[errorType]
	if !ok || errorInfo.Kind != semantics.TypeEnum {
		return 0, fmt.Errorf(
			"%s: typed task error argument must be an enum",
			frontend.FormatPos(call.TypeArgs[0].At),
		)
	}
	handleType, handleInfo, err := semantics.EnsureTypedTaskHandleType(
		errorType,
		l.types,
	)
	if err != nil {
		return 0, fmt.Errorf("%s: %v", frontend.FormatPos(call.TypeArgs[0].At), err)
	}
	if len(call.Args) != 1 {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed expects 1 argument",
			frontend.FormatPos(call.At),
		)
	}
	slots, err := l.lowerTypedTaskJoinHandleArg(call.Args[0], handleType, handleInfo)
	if err != nil {
		return 0, err
	}
	if slots != handleInfo.SlotCount {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed handle slot mismatch",
			frontend.FormatPos(call.Args[0].Pos()),
		)
	}
	if handleInfo.SlotCount > 4 {
		statusLocal := l.allocScratchSlots(1)
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     typedTaskJoinRuntimeSymbol(handleInfo.SlotCount),
				ArgSlots: handleInfo.SlotCount,
				RetSlots: 1,
				Pos:      pos,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: statusLocal, Pos: pos})
		if err := l.emitLoadTypedTaskResultSlots(handleInfo.SlotCount-1, pos); err != nil {
			return 0, err
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: pos})

		okLabel := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: okLabel, Pos: pos})

		if errorInfo.SlotCount == 1 && l.throwCompact {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: pos})
		} else {
			for slot := errorInfo.SlotCount - 1; slot >= 0; slot-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.throwScratchBase + slot, Pos: pos})
			}
			if errorInfo.SlotCount > 1 {
				discard := l.ensureDiscardLocal()
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
			}
			l.emitZeroSlots(l.throwSuccessSlots, pos)
			propagated, err := l.emitConvertedThrowFromScratch(errorType, l.throwsType, pos)
			if err != nil {
				return 0, err
			}
			if propagated != l.throwErrorSlots {
				return 0, fmt.Errorf("%s: task_join_i32_typed error slot mismatch", frontend.FormatPos(pos))
			}
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: pos})
		}
		if err := l.emitDeferredFramesSince(0, pos); err != nil {
			return 0, err
		}
		l.emitCleanup(pos)
		l.emitOwnedAllocCleanup(pos)
		l.emitFunctionTempRegionReset(pos)
		l.emit(ir.IRInstr{Kind: ir.IRReturn, Pos: pos})
		l.emitZeroSlots(handleInfo.SlotCount-1, pos)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: okLabel, Pos: pos})
		if errorInfo.SlotCount > 1 {
			discard := l.ensureDiscardLocal()
			for slot := 0; slot < errorInfo.SlotCount; slot++ {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
			}
		}
		return 1, nil
	}
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     typedTaskJoinRuntimeSymbol(handleInfo.SlotCount),
			ArgSlots: handleInfo.SlotCount,
			RetSlots: handleInfo.SlotCount,
			Pos:      pos,
		},
	)

	okLabel := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: okLabel, Pos: pos})

	if errorInfo.SlotCount == 1 && l.throwCompact {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: pos})
	} else {
		for slot := errorInfo.SlotCount - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.throwScratchBase + slot, Pos: pos})
		}
		if errorInfo.SlotCount > 1 {
			discard := l.ensureDiscardLocal()
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
		}
		l.emitZeroSlots(l.throwSuccessSlots, pos)
		propagated, err := l.emitConvertedThrowFromScratch(errorType, l.throwsType, pos)
		if err != nil {
			return 0, err
		}
		if propagated != l.throwErrorSlots {
			return 0, fmt.Errorf("%s: task_join_i32_typed error slot mismatch", frontend.FormatPos(pos))
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: pos})
	}
	if err := l.emitDeferredFramesSince(0, pos); err != nil {
		return 0, err
	}
	l.emitCleanup(pos)
	l.emitOwnedAllocCleanup(pos)
	l.emitFunctionTempRegionReset(pos)
	l.emit(ir.IRInstr{Kind: ir.IRReturn, Pos: pos})
	l.emitZeroSlots(handleInfo.SlotCount-1, pos)
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: okLabel, Pos: pos})
	if errorInfo.SlotCount > 1 {
		discard := l.ensureDiscardLocal()
		for slot := 0; slot < errorInfo.SlotCount; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
		}
	}
	return 1, nil
}

func (l *lowerer) lowerTypedTaskJoinForCatch(
	call *frontend.CallExpr,
	pos frontend.Position,
) (int, error) {
	if len(call.TypeArgs) != 1 {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed expects one explicit error type argument",
			frontend.FormatPos(call.At),
		)
	}
	errorType := call.TypeArgs[0].Name
	if errorType == "" {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed missing resolved error type",
			frontend.FormatPos(call.At),
		)
	}
	if info, ok := l.types[errorType]; !ok || info.Kind != semantics.TypeEnum {
		return 0, fmt.Errorf(
			"%s: typed task error argument must be an enum",
			frontend.FormatPos(call.TypeArgs[0].At),
		)
	}
	handleType, handleInfo, err := semantics.EnsureTypedTaskHandleType(
		errorType,
		l.types,
	)
	if err != nil {
		return 0, fmt.Errorf("%s: %v", frontend.FormatPos(call.TypeArgs[0].At), err)
	}
	if len(call.Args) != 1 {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed expects 1 argument",
			frontend.FormatPos(call.At),
		)
	}
	slots, err := l.lowerTypedTaskJoinHandleArg(call.Args[0], handleType, handleInfo)
	if err != nil {
		return 0, err
	}
	if slots != handleInfo.SlotCount {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed handle slot mismatch",
			frontend.FormatPos(call.Args[0].Pos()),
		)
	}
	if handleInfo.SlotCount > 4 {
		statusLocal := l.allocScratchSlots(1)
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     typedTaskJoinRuntimeSymbol(handleInfo.SlotCount),
				ArgSlots: handleInfo.SlotCount,
				RetSlots: 1,
				Pos:      pos,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: statusLocal, Pos: pos})
		if err := l.emitLoadTypedTaskResultSlots(handleInfo.SlotCount-1, pos); err != nil {
			return 0, err
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: pos})
		return handleInfo.SlotCount, nil
	}
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     typedTaskJoinRuntimeSymbol(handleInfo.SlotCount),
			ArgSlots: handleInfo.SlotCount,
			RetSlots: handleInfo.SlotCount,
			Pos:      pos,
		},
	)
	return handleInfo.SlotCount, nil
}

func isTypedTaskJoinCall(name string) bool {
	return lowertasks.IsTypedTaskJoinCall(name)
}

func typedTaskJoinRuntimeSymbol(slotCount int) string {
	return lowertasks.TypedTaskJoinRuntimeSymbol(slotCount)
}

func (l *lowerer) lowerTypedTaskJoinHandleArg(
	expr frontend.Expr,
	handleType string,
	handleInfo *semantics.TypeInfo,
) (int, error) {
	argType, err := l.inferExprType(expr)
	if err != nil {
		return 0, err
	}
	if argType != handleType &&
		!semantics.TypedTaskHandleTypesCompatible(handleType, argType) {
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed expects a %s handle",
			frontend.FormatPos(expr.Pos()),
			handleType,
		)
	}
	slots, err := l.lowerExpr(expr)
	if err != nil {
		return 0, err
	}
	if slots == handleInfo.SlotCount {
		return slots, nil
	}
	if argType == "task.i32" && semantics.IsTypedTaskHandleTypeName(handleType) &&
		slots == 2 {
		return l.expandPublicTypedTaskHandleSlots(expr.Pos(), handleInfo.SlotCount), nil
	}
	return slots, nil
}

func (l *lowerer) expandPublicTypedTaskHandleSlots(
	pos frontend.Position,
	targetSlots int,
) int {
	if targetSlots <= 2 {
		return 2
	}
	statusLocal := l.allocScratchSlots(1)
	handleLocal := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: statusLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: handleLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: handleLocal, Pos: pos})
	l.emitZeroSlots(targetSlots-2, pos)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: pos})
	return targetSlots
}

func (l *lowerer) emitLoadTypedTaskResultSlots(count int, pos frontend.Position) error {
	if count < 0 || count > 8 {
		return fmt.Errorf(
			"%s: staged typed task slot count %d is out of range",
			frontend.FormatPos(pos),
			count,
		)
	}
	for slot := 0; slot < count; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot), Pos: pos})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_result_get",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      pos,
			},
		)
	}
	return nil
}

func (l *lowerer) emitStageTypedTaskStatus(
	value int32,
	status int32,
	slots int,
	pos frontend.Position,
) error {
	if slots < 5 || slots > 8 {
		return fmt.Errorf(
			"%s: staged typed task slots out of range: %d",
			frontend.FormatPos(pos),
			slots,
		)
	}
	discard := l.ensureDiscardLocal()
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slots), Pos: pos})
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_task_result_begin",
			ArgSlots: 1,
			RetSlots: 1,
			Pos:      pos,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})

	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value, Pos: pos})
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_task_result_slot",
			ArgSlots: 2,
			RetSlots: 1,
			Pos:      pos,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	for slot := 1; slot < slots-1; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot), Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_result_slot",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      pos,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slots - 1), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: status, Pos: pos})
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_task_result_slot",
			ArgSlots: 2,
			RetSlots: 1,
			Pos:      pos,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	return nil
}

func (l *lowerer) emitStageTypedTaskFromLocals(
	valueLocal int,
	errBase int,
	slots int,
	status int32,
	pos frontend.Position,
) error {
	if slots < 5 || slots > 8 {
		return fmt.Errorf(
			"%s: staged typed task slots out of range: %d",
			frontend.FormatPos(pos),
			slots,
		)
	}
	discard := l.ensureDiscardLocal()
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slots), Pos: pos})
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_task_result_begin",
			ArgSlots: 1,
			RetSlots: 1,
			Pos:      pos,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})

	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	if valueLocal >= 0 {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: valueLocal, Pos: pos})
	} else {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	}
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_task_result_slot",
			ArgSlots: 2,
			RetSlots: 1,
			Pos:      pos,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})

	errorSlots := slots - 2
	for slot := 0; slot < errorSlots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot + 1), Pos: pos})
		if errBase >= 0 {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: errBase + slot, Pos: pos})
		} else {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_result_slot",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      pos,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slots - 1), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: status, Pos: pos})
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_task_result_slot",
			ArgSlots: 2,
			RetSlots: 1,
			Pos:      pos,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	return nil
}

func (l *lowerer) emitConvertedValueFromScratch(
	srcType, dstType string,
	base int,
	pos frontend.Position,
) (int, error) {
	srcInfo, ok := l.types[srcType]
	if !ok {
		return 0, fmt.Errorf("%s: unknown type '%s'", frontend.FormatPos(pos), srcType)
	}
	if srcType == dstType || (isThrowIntLike(srcType) && isThrowIntLike(dstType)) {
		for slot := 0; slot < srcInfo.SlotCount; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: pos})
		}
		return srcInfo.SlotCount, nil
	}
	dstInfo, ok := l.types[dstType]
	if ok && dstInfo.Kind == semantics.TypeOptional {
		slots, err := l.emitConvertedValueFromScratch(
			srcType,
			dstInfo.ElemType,
			base,
			pos,
		)
		if err == nil {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: pos})
			return slots + 1, nil
		}
	}
	return 0, fmt.Errorf("%s: try error slot mismatch", frontend.FormatPos(pos))
}

func isThrowIntLike(typeName string) bool {
	return lowertasks.IsThrowIntLike(typeName)
}

func (l *lowerer) pushLoop(continueLabel, breakLabel int) {
	l.loopStack = append(l.loopStack, loopLabels{
		continueLabel:   continueLabel,
		breakLabel:      breakLabel,
		cleanupDepth:    len(l.cleanupIslands),
		ownedScopeDepth: l.currentOwnedCleanupScopeDepth() + 1,
		deferDepth:      len(l.deferFrames),
	})
}

func (l *lowerer) popLoop() {
	l.loopStack = l.loopStack[:len(l.loopStack)-1]
}

func (l *lowerer) currentLoop() (loopLabels, bool) {
	if len(l.loopStack) == 0 {
		return loopLabels{}, false
	}
	return l.loopStack[len(l.loopStack)-1], true
}
