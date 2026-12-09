package lower

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

func matchStmtOwnedReturnBranchMergeOK(s *frontend.MatchStmt) bool {
	if s == nil || !matchStmtHasUnguardedDefault(s) {
		return false
	}
	for _, c := range s.Cases {
		if c.Guard != nil || stmtListContainsReturnOrThrow(c.Body) {
			return false
		}
	}
	return true
}

func stmtListContainsReturnOrThrow(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		if stmtContainsReturnOrThrow(stmt) {
			return true
		}
	}
	return false
}

func stmtContainsReturnOrThrow(stmt frontend.Stmt) bool {
	switch s := stmt.(type) {
	case *frontend.ReturnStmt, *frontend.ThrowStmt:
		return true
	case *frontend.UnsafeStmt:
		return stmtListContainsReturnOrThrow(s.Body)
	case *frontend.IfStmt:
		return stmtListContainsReturnOrThrow(s.Then) || stmtListContainsReturnOrThrow(s.Else)
	case *frontend.IfLetStmt:
		return stmtListContainsReturnOrThrow(s.Then) || stmtListContainsReturnOrThrow(s.Else)
	case *frontend.WhileStmt:
		return stmtListContainsReturnOrThrow(s.Body)
	case *frontend.ForRangeStmt:
		return stmtListContainsReturnOrThrow(s.Body)
	case *frontend.MatchStmt:
		for _, c := range s.Cases {
			if stmtListContainsReturnOrThrow(c.Body) {
				return true
			}
		}
	}
	return false
}

func ownedReturnSourceCondition(
	conditionals map[string]ownedReturnCondition,
	source string,
) ownedReturnCondition {
	return conditionals[source]
}

func setOwnedReturnSourceCondition(
	conditionals map[string]ownedReturnCondition,
	source string,
	condition ownedReturnCondition,
) {
	if condition.conditional {
		conditionals[source] = condition
		return
	}
	delete(conditionals, source)
}

func mergeOwnedReturnConditions(a, b ownedReturnCondition) ownedReturnCondition {
	if !a.conditional {
		return b
	}
	if !b.conditional {
		return a
	}
	merged := ownedReturnCondition{conditional: true}
	if a.hasExactTagValue && b.hasExactTagValue && a.exactTagValue == b.exactTagValue {
		merged.hasExactTagValue = true
		merged.exactTagValue = a.exactTagValue
	}
	return merged
}

func forgetMovedOwnedReturnSource(
	allocLocals map[string]int,
	source string,
	destinationBase string,
) {
	if source == "" || len(source) >= 5 && source[:5] == "call:" {
		return
	}
	sourceBase := source
	for i := 0; i < len(source); i++ {
		if source[i] == '.' {
			sourceBase = source[:i]
			break
		}
	}
	if sourceBase == "" || sourceBase == destinationBase {
		return
	}
	deleteOwnedReturnSourcesForBase(allocLocals, sourceBase)
}

func forgetMovedOwnedReturnConditionalSource(
	conditionals map[string]ownedReturnCondition,
	source string,
	destinationBase string,
) {
	if source == "" || len(source) >= 5 && source[:5] == "call:" {
		return
	}
	sourceBase := source
	for i := 0; i < len(source); i++ {
		if source[i] == '.' {
			sourceBase = source[:i]
			break
		}
	}
	if sourceBase == "" || sourceBase == destinationBase {
		return
	}
	deleteOwnedReturnConditionalSourcesForBase(conditionals, sourceBase)
}

func deleteOwnedReturnSourcesForBase(allocLocals map[string]int, base string) {
	delete(allocLocals, base)
	prefix := base + "."
	for name := range allocLocals {
		if strings.HasPrefix(name, prefix) {
			delete(allocLocals, name)
		}
	}
}

func deleteOwnedReturnConditionalSourcesForBase(
	conditionals map[string]ownedReturnCondition,
	base string,
) {
	delete(conditionals, base)
	prefix := base + "."
	for name := range conditionals {
		if strings.HasPrefix(name, prefix) {
			delete(conditionals, name)
		}
	}
}

func fieldOwnedReturnSourceName(base string, fields []string) string {
	source := base
	for _, field := range fields {
		source += "." + field
	}
	return source
}

func directOwnedReturnSource(
	expr frontend.Expr,
	funcs map[string]semantics.FuncSig,
	known map[string]ownedReturnSummary,
	allocLocals map[string]int,
) (string, int, bool) {
	if isDirectAllocBytesCall(expr) {
		return "inline:core.__alloc_bytes_internal", 0, true
	}
	if id, ok := expr.(*frontend.IdentExpr); ok {
		if slot, ok := allocLocals[id.Name]; ok {
			return id.Name, slot, true
		}
		return "", 0, false
	}
	if baseName, fields, _, ok := splitFieldPathLower(expr); ok && len(fields) > 0 {
		source := fieldOwnedReturnSourceName(baseName, fields)
		if slot, ok := allocLocals[source]; ok {
			return source, slot, true
		}
		return "", 0, false
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return "", 0, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	summary, ok := known[call.Name]
	if !ok {
		return "", 0, false
	}
	if summary.conditional {
		return "", 0, false
	}
	sig, ok := funcs[call.Name]
	if !ok || sig.ReturnSlots <= summary.returnSlot || sig.ThrowsType != "" {
		return "", 0, false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return "", 0, false
		}
	}
	return "call:" + call.Name, summary.returnSlot, true
}

func conditionalOwnedReturnCallSource(
	expr frontend.Expr,
	funcs map[string]semantics.FuncSig,
	known map[string]ownedReturnSummary,
) (string, int, ownedReturnCondition, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return "", 0, ownedReturnCondition{}, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	summary, ok := known[call.Name]
	if !ok || !summary.conditional {
		return "", 0, ownedReturnCondition{}, false
	}
	sig, ok := funcs[call.Name]
	if !ok || sig.ReturnSlots <= summary.returnSlot || sig.ThrowsType != "" {
		return "", 0, ownedReturnCondition{}, false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return "", 0, ownedReturnCondition{}, false
		}
	}
	condition := ownedReturnCondition{
		conditional:      true,
		hasExactTagValue: summary.hasConditionalTagExactValue,
		exactTagValue:    summary.conditionalTagExactValue,
	}
	return "call:" + call.Name, summary.returnSlot, condition, true
}

func structLiteralOwnedReturnSource(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	known map[string]ownedReturnSummary,
	allocLocals map[string]int,
) (string, int, string, int, bool) {
	source, destSlot, fieldPath, fieldSlot, ok := structLiteralOwnedReturnSourceInType(
		expr,
		destType,
		funcs,
		types,
		known,
		allocLocals,
		map[string]bool{},
	)
	if !ok {
		return "", 0, "", 0, false
	}
	return source, destSlot, strings.Join(fieldPath, "."), fieldSlot, true
}

func enumConstructorOwnedReturnSource(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	known map[string]ownedReturnSummary,
	allocLocals map[string]int,
) (string, int, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return "", 0, false
	}
	typeName, caseInfo, ok := enumCaseConstructorInfo(call, destType, types)
	if !ok || typeName != destType {
		return "", 0, false
	}
	destOwnedSlot, ok := ownedReturnStorageSlot(destType, types)
	if !ok {
		return "", 0, false
	}
	payloadOffset := 1
	for i, arg := range call.Args {
		if i >= len(caseInfo.PayloadTypes) || i >= len(caseInfo.PayloadSlots) {
			return "", 0, false
		}
		payloadType := caseInfo.PayloadTypes[i]
		payloadSlots := caseInfo.PayloadSlots[i]
		payloadOwnedSlot, ok := ownedReturnStorageSlot(payloadType, types)
		if !ok || payloadOwnedSlot < 0 || payloadOwnedSlot >= payloadSlots {
			payloadOffset += payloadSlots
			continue
		}
		destSlot := payloadOffset + payloadOwnedSlot
		if destSlot != destOwnedSlot {
			return "", 0, false
		}
		if payloadType == "ptr" && isDirectAllocBytesCall(arg) {
			return fmt.Sprintf(
				"inline:core.__alloc_bytes_internal:%s.%s",
				destType,
				caseInfo.Name,
			), destSlot, true
		}
		source, sourceSlot, ok := directOwnedReturnSource(
			arg,
			funcs,
			known,
			allocLocals,
		)
		if ok && sourceSlot == payloadOwnedSlot {
			return source, destSlot, true
		}
		if nestedSource, nestedSlot, _, _, nestedOK := structLiteralOwnedReturnSource(
			arg,
			payloadType,
			funcs,
			types,
			known,
			allocLocals,
		); nestedOK && nestedSlot == payloadOwnedSlot {
			if nestedSource == "" {
				nestedSource = fmt.Sprintf(
					"inline:core.__alloc_bytes_internal:%s.%s",
					destType,
					caseInfo.Name,
				)
			}
			return nestedSource, destSlot, true
		}
		return "", 0, false
	}
	return "", 0, false
}

func matchExprOwnedReturnSource(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	known map[string]ownedReturnSummary,
	allocLocals map[string]int,
) (string, int, bool) {
	source, slot, _, ok := matchExprOwnedReturnSourceInfo(
		expr,
		destType,
		funcs,
		types,
		known,
		allocLocals,
	)
	return source, slot, ok
}

func matchExprOwnedReturnSourceInfo(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	known map[string]ownedReturnSummary,
	allocLocals map[string]int,
) (string, int, ownedReturnCondition, bool) {
	matchExpr, ok := expr.(*frontend.MatchExpr)
	if !ok || matchExpr == nil || len(matchExpr.Cases) == 0 {
		return "", 0, ownedReturnCondition{}, false
	}
	destOwnedSlot, ok := ownedReturnStorageSlot(destType, types)
	if !ok {
		return "", 0, ownedReturnCondition{}, false
	}
	if !matchExprOwnedResultGuardCoverageOK(matchExpr.Cases) {
		return "", 0, ownedReturnCondition{}, false
	}
	source := ""
	hasOwnedArm := false
	hasNonOwnedArm := false
	allNonOwnedTagsZero := true
	ownedTagValue := int32(-1)
	for _, c := range matchExpr.Cases {
		armSource, armSlot, ok := enumConstructorOwnedReturnSource(
			c.Value,
			destType,
			funcs,
			types,
			known,
			allocLocals,
		)
		if !ok {
			nonOwnedTag, tagOK := enumConstructorNonOwnedTag(c.Value, destType, types)
			if !tagOK {
				return "", 0, ownedReturnCondition{}, false
			}
			if nonOwnedTag != 0 {
				allNonOwnedTagsZero = false
			}
			hasNonOwnedArm = true
			continue
		}
		if armSource == "" || armSlot != destOwnedSlot {
			return "", 0, ownedReturnCondition{}, false
		}
		if _, caseInfo, caseOK := enumConstructorInfoForValue(c.Value, destType, types); !caseOK {
			return "", 0, ownedReturnCondition{}, false
		} else if ownedTagValue < 0 {
			ownedTagValue = caseInfo.Ordinal
		} else if ownedTagValue != caseInfo.Ordinal {
			return "", 0, ownedReturnCondition{}, false
		}
		if source == "" {
			source = armSource
			hasOwnedArm = true
			continue
		}
		if source != armSource {
			return "", 0, ownedReturnCondition{}, false
		}
		hasOwnedArm = true
	}
	if !hasOwnedArm || source == "" {
		return "", 0, ownedReturnCondition{}, false
	}
	condition, ok := ownedReturnConditionForEnumMixedResult(
		hasNonOwnedArm,
		allNonOwnedTagsZero,
		ownedTagValue,
	)
	if !ok {
		return "", 0, ownedReturnCondition{}, false
	}
	return source, destOwnedSlot, condition, true
}

func matchExprOwnedResultGuardCoverageOK(cases []frontend.MatchExprCase) bool {
	hasGuard := false
	defaultCount := 0
	hasUnguardedDefault := false
	for _, c := range cases {
		if c.Guard != nil {
			hasGuard = true
		}
		if !c.Default {
			continue
		}
		defaultCount++
		if c.Guard == nil {
			hasUnguardedDefault = true
		}
	}
	if defaultCount > 1 {
		return false
	}
	return !hasGuard || hasUnguardedDefault
}

func enumConstructorInfoForValue(
	expr frontend.Expr,
	destType string,
	types map[string]*semantics.TypeInfo,
) (string, semantics.EnumCaseInfo, bool) {
	switch value := expr.(type) {
	case *frontend.CallExpr:
		if value == nil {
			return "", semantics.EnumCaseInfo{}, false
		}
		return enumCaseConstructorInfo(value, destType, types)
	case *frontend.FieldAccessExpr:
		if value == nil || value.Field == "" {
			return "", semantics.EnumCaseInfo{}, false
		}
		candidateTypes := []string(nil)
		if value.EnumType != "" {
			candidateTypes = append(candidateTypes, value.EnumType)
		}
		if destType != "" && destType != value.EnumType {
			candidateTypes = append(candidateTypes, destType)
		}
		for _, typeName := range candidateTypes {
			info, ok := types[typeName]
			if !ok || info == nil || info.Kind != semantics.TypeEnum {
				continue
			}
			caseInfo, ok := info.CaseMap[value.Field]
			if !ok {
				continue
			}
			return typeName, caseInfo, true
		}
		return "", semantics.EnumCaseInfo{}, false
	default:
		return "", semantics.EnumCaseInfo{}, false
	}
}

func enumConstructorNonOwnedZeroTag(
	expr frontend.Expr,
	destType string,
	types map[string]*semantics.TypeInfo,
) bool {
	tag, ok := enumConstructorNonOwnedTag(expr, destType, types)
	return ok && tag == 0
}

func enumConstructorNonOwnedTag(
	expr frontend.Expr,
	destType string,
	types map[string]*semantics.TypeInfo,
) (int32, bool) {
	typeName, caseInfo, ok := enumConstructorInfoForValue(expr, destType, types)
	if !ok || typeName != destType || enumCaseHasOwnedPayload(caseInfo, types) {
		return 0, false
	}
	return caseInfo.Ordinal, true
}

func uniqueOwnedEnumTagValue(
	typeName string,
	returnSlot int,
	types map[string]*semantics.TypeInfo,
) (int32, bool) {
	info, ok := types[typeName]
	if !ok || info == nil || info.Kind != semantics.TypeEnum {
		return 0, false
	}
	var tag int32
	found := false
	for _, caseInfo := range info.EnumCases {
		payloadOffset := 1
		caseHasSlot := false
		for i, payloadType := range caseInfo.PayloadTypes {
			payloadSlots := 1
			if i < len(caseInfo.PayloadSlots) {
				payloadSlots = caseInfo.PayloadSlots[i]
			}
			payloadOwnedSlot, ok := ownedReturnStorageSlot(payloadType, types)
			if ok && payloadOwnedSlot >= 0 && payloadOwnedSlot < payloadSlots &&
				payloadOffset+payloadOwnedSlot == returnSlot {
				caseHasSlot = true
				break
			}
			payloadOffset += payloadSlots
		}
		if !caseHasSlot {
			continue
		}
		if found {
			return 0, false
		}
		found = true
		tag = caseInfo.Ordinal
	}
	return tag, found
}

func ownedReturnConditionForEnumMixedResult(
	hasNonOwnedArm bool,
	allNonOwnedTagsZero bool,
	ownedTagValue int32,
) (ownedReturnCondition, bool) {
	if !hasNonOwnedArm {
		return ownedReturnCondition{}, true
	}
	if ownedTagValue < 0 {
		return ownedReturnCondition{}, false
	}
	condition := ownedReturnCondition{conditional: true}
	if !allNonOwnedTagsZero || ownedTagValue == 0 {
		condition.hasExactTagValue = true
		condition.exactTagValue = ownedTagValue
	}
	return condition, true
}

func catchExprOwnedReturnSource(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
	knownThrows map[string]ownedThrowSummary,
	allocLocals map[string]int,
) (string, int, bool) {
	catchExpr, ok := expr.(*frontend.CatchExpr)
	if !ok || catchExpr == nil {
		return "", 0, false
	}
	call, ok := catchExpr.Call.(*frontend.CallExpr)
	if !ok || call == nil {
		return "", 0, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	sig, ok := funcs[call.Name]
	if !ok || sig.ThrowsType == "" || sig.ReturnType != destType {
		return "", 0, false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return "", 0, false
		}
	}
	summary, ok := knownThrows[call.Name]
	if !ok {
		return "", 0, false
	}
	destSlot, ok := ownedReturnStorageSlot(destType, types)
	if !ok {
		return "", 0, false
	}
	successSummary, hasOwnedSuccess := knownReturns[call.Name]
	if hasOwnedSuccess &&
		(successSummary.returnSlot < 0 || successSummary.returnSlot != destSlot) {
		return "", 0, false
	}
	if !summary.alwaysThrows && !hasOwnedSuccess {
		return "", 0, false
	}
	if !catchExprRelaysOwnedError(
		catchExpr,
		sig.ThrowsType,
		destType,
		summary.errorSlot,
		types,
		func(value frontend.Expr, resultSlot int) bool {
			return catchCaseValueProducesOwnedResult(
				value,
				destType,
				resultSlot,
				funcs,
				types,
				knownReturns,
				allocLocals,
			)
		},
	) {
		return "", 0, false
	}
	return "catch:" + call.Name, destSlot, true
}

func catchExprNonOwnedErrorOwnedResultSource(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
) (string, int, bool) {
	source, slot, _, ok := catchExprNonOwnedErrorOwnedResultSourceInfo(
		expr,
		destType,
		funcs,
		types,
		knownReturns,
	)
	return source, slot, ok
}

func catchExprNonOwnedErrorOwnedResultSourceInfo(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
) (string, int, ownedReturnCondition, bool) {
	catchExpr, ok := expr.(*frontend.CatchExpr)
	if !ok || catchExpr == nil || len(catchExpr.Cases) == 0 {
		return "", 0, ownedReturnCondition{}, false
	}
	call, ok := catchExpr.Call.(*frontend.CallExpr)
	if !ok || call == nil {
		return "", 0, ownedReturnCondition{}, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	sig, ok := funcs[call.Name]
	if !ok || sig.ThrowsType == "" || sig.ReturnType != destType {
		return "", 0, ownedReturnCondition{}, false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return "", 0, ownedReturnCondition{}, false
		}
	}
	if ownedStorageSlotCount(sig.ThrowsType, types) != 0 {
		return "", 0, ownedReturnCondition{}, false
	}
	destSlot, ok := ownedReturnStorageSlot(destType, types)
	if !ok {
		return "", 0, ownedReturnCondition{}, false
	}
	successSummary, ok := knownReturns[call.Name]
	if !ok ||
		successSummary.conditional ||
		successSummary.returnSlot < 0 ||
		successSummary.returnSlot != destSlot {
		return "", 0, ownedReturnCondition{}, false
	}
	hasDefault := false
	hasNonOwnedResult := false
	allNonOwnedTagsZero := true
	ownedTagValue := int32(-1)
	ownedTagKnown := false
	ownedTagUnknown := false
	for _, c := range catchExpr.Cases {
		if c.Default {
			if c.Guard != nil {
				return "", 0, ownedReturnCondition{}, false
			}
			if hasDefault {
				return "", 0, ownedReturnCondition{}, false
			}
			hasDefault = true
		}
		if !catchCaseValueProducesOwnedResult(
			c.Value,
			destType,
			destSlot,
			funcs,
			types,
			knownReturns,
			nil,
		) {
			if condition, ok := catchCaseValueProducesConditionalOwnedResult(
				c.Value,
				destType,
				destSlot,
				funcs,
				types,
				knownReturns,
			); ok {
				if !condition.hasExactTagValue {
					return "", 0, ownedReturnCondition{}, false
				}
				if ownedTagKnown {
					if ownedTagValue != condition.exactTagValue {
						return "", 0, ownedReturnCondition{}, false
					}
				} else {
					ownedTagKnown = true
					ownedTagValue = condition.exactTagValue
				}
				hasNonOwnedResult = true
				allNonOwnedTagsZero = false
				continue
			}
			nonOwnedTag, tagOK := enumConstructorNonOwnedTag(c.Value, destType, types)
			if !tagOK {
				return "", 0, ownedReturnCondition{}, false
			}
			if nonOwnedTag != 0 {
				allNonOwnedTagsZero = false
			}
			hasNonOwnedResult = true
			continue
		}
		if _, caseInfo, caseOK := enumConstructorInfoForValue(c.Value, destType, types); !caseOK {
			ownedTagUnknown = true
		} else if !ownedTagKnown {
			ownedTagKnown = true
			ownedTagValue = caseInfo.Ordinal
		} else if ownedTagValue != caseInfo.Ordinal {
			return "", 0, ownedReturnCondition{}, false
		}
	}
	if !hasDefault {
		return "", 0, ownedReturnCondition{}, false
	}
	if hasNonOwnedResult && !ownedTagKnown && !ownedTagUnknown {
		if tagValue, tagOK := uniqueOwnedEnumTagValue(destType, destSlot, types); tagOK {
			ownedTagKnown = true
			ownedTagValue = tagValue
		}
	}
	if hasNonOwnedResult && (ownedTagUnknown || !ownedTagKnown) {
		return "", 0, ownedReturnCondition{}, false
	}
	condition, conditionOK := ownedReturnConditionForEnumMixedResult(
		hasNonOwnedResult,
		allNonOwnedTagsZero,
		ownedTagValue,
	)
	if !conditionOK {
		return "", 0, ownedReturnCondition{}, false
	}
	if condition.conditional {
		if _, guardOK := conditionalOwnedReturnGuardSlot(destType, destSlot, types); !guardOK {
			return "", 0, ownedReturnCondition{}, false
		}
	}
	return "catch-result:" + call.Name, destSlot, condition, true
}

func catchExprOwnedErrorMixedResultSourceInfo(
	expr frontend.Expr,
	destType string,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
	knownThrows map[string]ownedThrowSummary,
) (string, int, ownedReturnCondition, bool) {
	catchExpr, ok := expr.(*frontend.CatchExpr)
	if !ok || catchExpr == nil || len(catchExpr.Cases) == 0 {
		return "", 0, ownedReturnCondition{}, false
	}
	call, ok := catchExpr.Call.(*frontend.CallExpr)
	if !ok || call == nil {
		return "", 0, ownedReturnCondition{}, false
	}
	call = lowerCallExprWithBuiltinAlias(call)
	sig, ok := funcs[call.Name]
	if !ok || sig.ThrowsType == "" || sig.ReturnType != destType {
		return "", 0, ownedReturnCondition{}, false
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership == "inout" {
			return "", 0, ownedReturnCondition{}, false
		}
	}
	throwSummary, ok := knownThrows[call.Name]
	if !ok || throwSummary.errorSlot < 0 {
		return "", 0, ownedReturnCondition{}, false
	}
	if ownedStorageSlotCount(sig.ThrowsType, types) != 1 {
		return "", 0, ownedReturnCondition{}, false
	}
	errorInfo, ok := types[sig.ThrowsType]
	if !ok || errorInfo == nil || errorInfo.Kind != semantics.TypeEnum ||
		len(errorInfo.EnumCases) == 0 {
		return "", 0, ownedReturnCondition{}, false
	}
	ownedErrorCaseName := ""
	ownedErrorCaseCount := 0
	for _, errorCase := range errorInfo.EnumCases {
		errorSlot, hasOwnedPayload := enumCaseOwnedPayloadSlot(errorCase, types)
		if !hasOwnedPayload {
			continue
		}
		if errorSlot != throwSummary.errorSlot {
			return "", 0, ownedReturnCondition{}, false
		}
		ownedErrorCaseCount++
		if ownedErrorCaseCount > 1 {
			return "", 0, ownedReturnCondition{}, false
		}
		ownedErrorCaseName = errorCase.Name
	}
	if ownedErrorCaseCount != 1 || ownedErrorCaseName == "" {
		return "", 0, ownedReturnCondition{}, false
	}
	destSlot, ok := ownedReturnStorageSlot(destType, types)
	if !ok {
		return "", 0, ownedReturnCondition{}, false
	}
	successSummary, ok := knownReturns[call.Name]
	if !ok ||
		successSummary.conditional ||
		successSummary.returnSlot < 0 ||
		successSummary.returnSlot != destSlot {
		return "", 0, ownedReturnCondition{}, false
	}
	ownedTagValue, ok := uniqueOwnedEnumTagValue(destType, destSlot, types)
	if !ok {
		return "", 0, ownedReturnCondition{}, false
	}
	hasDefault := false
	coveredCases := map[string]bool{}
	hasNonOwnedResult := false
	allNonOwnedTagsZero := true
	for _, c := range catchExpr.Cases {
		caseName := ""
		caseInfo := semantics.EnumCaseInfo{}
		hasCaseInfo := false
		if c.Default {
			if c.Guard != nil || hasDefault {
				return "", 0, ownedReturnCondition{}, false
			}
			hasDefault = true
		} else {
			var ok bool
			caseName, ok = catchEnumCaseName(c.Pattern)
			if !ok {
				return "", 0, ownedReturnCondition{}, false
			}
			caseInfo, hasCaseInfo = errorInfo.CaseMap[caseName]
			if !hasCaseInfo {
				return "", 0, ownedReturnCondition{}, false
			}
			if hasDefault {
				return "", 0, ownedReturnCondition{}, false
			}
			if c.Guard == nil {
				if coveredCases[caseName] {
					return "", 0, ownedReturnCondition{}, false
				}
				coveredCases[caseName] = true
			} else if coveredCases[caseName] || caseName != ownedErrorCaseName {
				return "", 0, ownedReturnCondition{}, false
			}
		}
		producesOwnedResult := catchCaseValueProducesOwnedResult(
			c.Value,
			destType,
			destSlot,
			funcs,
			types,
			knownReturns,
			nil,
		)
		if !producesOwnedResult && hasCaseInfo && caseName == ownedErrorCaseName {
			producesOwnedResult = catchCaseWrapsOwnedEnumErrorInResultEnum(
				c,
				caseInfo,
				throwSummary.errorSlot,
				destType,
				destSlot,
				types,
			)
		}
		if producesOwnedResult {
			_, caseInfo, caseOK := enumConstructorInfoForValue(c.Value, destType, types)
			if caseOK &&
				(!enumCaseHasOwnedPayload(caseInfo, types) || caseInfo.Ordinal != ownedTagValue) {
				return "", 0, ownedReturnCondition{}, false
			}
			continue
		}
		if condition, ok := catchCaseValueProducesConditionalOwnedResult(
			c.Value,
			destType,
			destSlot,
			funcs,
			types,
			knownReturns,
		); ok {
			if !condition.hasExactTagValue || condition.exactTagValue != ownedTagValue {
				return "", 0, ownedReturnCondition{}, false
			}
			hasNonOwnedResult = true
			allNonOwnedTagsZero = false
			continue
		}
		nonOwnedTag, tagOK := enumConstructorNonOwnedTag(c.Value, destType, types)
		if !tagOK {
			return "", 0, ownedReturnCondition{}, false
		}
		if nonOwnedTag != 0 {
			allNonOwnedTagsZero = false
		}
		hasNonOwnedResult = true
	}
	if !hasNonOwnedResult {
		return "", 0, ownedReturnCondition{}, false
	}
	if hasDefault {
		if !coveredCases[ownedErrorCaseName] &&
			!defaultCoversOnlySingleOwnedEnumPayloadCase(
				catchExpr.Cases,
				sig.ThrowsType,
				throwSummary.errorSlot,
				ownedErrorCaseName,
				types,
			) {
			return "", 0, ownedReturnCondition{}, false
		}
	} else if len(coveredCases) != len(errorInfo.EnumCases) {
		return "", 0, ownedReturnCondition{}, false
	}
	condition, conditionOK := ownedReturnConditionForEnumMixedResult(
		hasNonOwnedResult,
		allNonOwnedTagsZero,
		ownedTagValue,
	)
	if !conditionOK {
		return "", 0, ownedReturnCondition{}, false
	}
	if condition.conditional {
		if _, guardOK := conditionalOwnedReturnGuardSlot(destType, destSlot, types); !guardOK {
			return "", 0, ownedReturnCondition{}, false
		}
	}
	return "catch-owned-error-result:" + call.Name, destSlot, condition, true
}

func catchCaseValueProducesOwnedResult(
	value frontend.Expr,
	resultType string,
	resultSlot int,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
	allocLocals map[string]int,
) bool {
	if source, sourceSlot, ok := directOwnedReturnSource(
		value,
		funcs,
		knownReturns,
		allocLocals,
	); ok && source != "" && sourceSlot == resultSlot {
		return true
	}
	if enumSource, enumSlot, ok := enumConstructorOwnedReturnSource(
		value,
		resultType,
		funcs,
		types,
		knownReturns,
		allocLocals,
	); ok && enumSource != "" && enumSlot == resultSlot {
		return true
	}
	if structSource, structSlot, fieldName, _, ok := structLiteralOwnedReturnSource(
		value,
		resultType,
		funcs,
		types,
		knownReturns,
		allocLocals,
	); ok && (structSource != "" || fieldName != "") && structSlot == resultSlot {
		return true
	}
	return false
}

func catchExprRelaysEnumOwnedError(
	catchExpr *frontend.CatchExpr,
	errorType string,
	resultType string,
	errorSlot int,
	types map[string]*semantics.TypeInfo,
	nonRelayValueOwned func(frontend.Expr, int) bool,
) bool {
	if catchExpr == nil || len(catchExpr.Cases) == 0 {
		return false
	}
	info, ok := types[errorType]
	if !ok || info.Kind != semantics.TypeEnum {
		return false
	}
	resultOwnedSlot, ok := ownedReturnStorageSlot(resultType, types)
	if !ok {
		return false
	}
	covered := map[string]bool{}
	guardedRelay := map[string]bool{}
	relayCount := 0
	defaultValue := frontend.Expr(nil)
	for _, c := range catchExpr.Cases {
		if c.Default {
			if c.Guard != nil {
				return false
			}
			if defaultValue != nil {
				return false
			}
			defaultValue = c.Value
			continue
		}
		caseName, ok := catchEnumCaseName(c.Pattern)
		if !ok {
			return false
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok {
			return false
		}
		caseHasOwnedPayload := enumCaseHasOwnedPayload(caseInfo, types)
		if c.Guard != nil {
			if covered[caseName] {
				return false
			}
			if caseHasOwnedPayload {
				if !catchCaseRelaysOwnedEnumError(
					c,
					caseInfo,
					errorSlot,
					resultOwnedSlot,
					types,
				) &&
					!catchCaseWrapsOwnedEnumErrorInResultEnum(
						c,
						caseInfo,
						errorSlot,
						resultType,
						resultOwnedSlot,
						types,
					) &&
					(nonRelayValueOwned == nil || !nonRelayValueOwned(c.Value, resultOwnedSlot)) {
					return false
				}
				guardedRelay[caseName] = true
				continue
			}
			if nonRelayValueOwned == nil ||
				!nonRelayValueOwned(c.Value, resultOwnedSlot) {
				return false
			}
			continue
		}
		if covered[caseName] {
			return false
		}
		covered[caseName] = true
		if caseHasOwnedPayload {
			if catchCaseRelaysOwnedEnumError(
				c,
				caseInfo,
				errorSlot,
				resultOwnedSlot,
				types,
			) ||
				catchCaseWrapsOwnedEnumErrorInResultEnum(
					c,
					caseInfo,
					errorSlot,
					resultType,
					resultOwnedSlot,
					types,
				) {
				relayCount++
				continue
			}
			if c.Guard != nil ||
				nonRelayValueOwned == nil ||
				!nonRelayValueOwned(c.Value, resultOwnedSlot) {
				return false
			}
			relayCount++
			continue
		}
		if nonRelayValueOwned == nil || !nonRelayValueOwned(c.Value, resultOwnedSlot) {
			return false
		}
	}
	for caseName := range guardedRelay {
		if !covered[caseName] {
			if _, ok := defaultCoversSingleOwnedEnumPayloadCaseAllowingNonOwned(
				catchExpr.Cases,
				errorType,
				errorSlot,
				caseName,
				types,
			); !ok {
				return false
			}
		}
	}
	if len(covered) == len(info.EnumCases) {
		return relayCount > 0
	}
	if defaultValue == nil ||
		nonRelayValueOwned == nil ||
		!nonRelayValueOwned(defaultValue, resultOwnedSlot) {
		return false
	}
	missingOwnedPayloadCases := 0
	for _, enumCase := range info.EnumCases {
		if covered[enumCase.Name] {
			continue
		}
		ownedSlot, hasOwnedPayload := enumCaseOwnedPayloadSlot(enumCase, types)
		if !hasOwnedPayload {
			continue
		}
		if ownedSlot != errorSlot {
			return false
		}
		missingOwnedPayloadCases++
	}
	if missingOwnedPayloadCases == 0 {
		return relayCount > 0
	}
	if missingOwnedPayloadCases != 1 {
		return false
	}
	_, ok = defaultCoversSingleOwnedEnumPayloadCaseAllowingNonOwned(
		catchExpr.Cases,
		errorType,
		errorSlot,
		"",
		types,
	)
	return ok
}

func catchExprRelaysOwnedError(
	catchExpr *frontend.CatchExpr,
	errorType string,
	resultType string,
	errorSlot int,
	types map[string]*semantics.TypeInfo,
	nonRelayValueOwned func(frontend.Expr, int) bool,
) bool {
	return catchExprRelaysEnumOwnedError(
		catchExpr,
		errorType,
		resultType,
		errorSlot,
		types,
		nonRelayValueOwned,
	) || catchExprRelaysOptionalOwnedError(
		catchExpr,
		errorType,
		resultType,
		errorSlot,
		types,
		nonRelayValueOwned,
	)
}

func catchExprRelaysOptionalOwnedError(
	catchExpr *frontend.CatchExpr,
	errorType string,
	resultType string,
	errorSlot int,
	types map[string]*semantics.TypeInfo,
	nonRelayValueOwned func(frontend.Expr, int) bool,
) bool {
	if catchExpr == nil || len(catchExpr.Cases) == 0 {
		return false
	}
	info, ok := types[errorType]
	if !ok || info.Kind != semantics.TypeOptional {
		return false
	}
	resultOwnedSlot, ok := ownedReturnStorageSlot(resultType, types)
	if !ok {
		return false
	}
	elemOwnedSlot, ok := ownedReturnStorageSlot(info.ElemType, types)
	if !ok || errorSlot != elemOwnedSlot || resultOwnedSlot != elemOwnedSlot {
		return false
	}
	seenSome := false
	seenNone := false
	defaultValue := frontend.Expr(nil)
	for _, c := range catchExpr.Cases {
		if c.Default {
			if c.Guard != nil || defaultValue != nil {
				return false
			}
			defaultValue = c.Value
			continue
		}
		switch c.Pattern.(type) {
		case *frontend.SomePatternExpr:
			if seenSome {
				return false
			}
			relaysPayload := catchCaseRelaysOwnedOptionalError(c, elemOwnedSlot, errorSlot, resultOwnedSlot)
			if c.Guard != nil {
				if !relaysPayload &&
					(nonRelayValueOwned == nil || !nonRelayValueOwned(c.Value, resultOwnedSlot)) {
					return false
				}
				continue
			}
			if !relaysPayload &&
				(nonRelayValueOwned == nil || !nonRelayValueOwned(c.Value, resultOwnedSlot)) {
				return false
			}
			seenSome = true
		case *frontend.NoneLitExpr:
			if seenNone {
				return false
			}
			if nonRelayValueOwned == nil || !nonRelayValueOwned(c.Value, resultOwnedSlot) {
				return false
			}
			if c.Guard != nil {
				continue
			}
			seenNone = true
		default:
			return false
		}
	}
	if seenSome {
		if seenNone {
			return true
		}
		return defaultValue != nil &&
			nonRelayValueOwned != nil &&
			nonRelayValueOwned(defaultValue, resultOwnedSlot)
	}
	return defaultValue != nil &&
		nonRelayValueOwned != nil &&
		nonRelayValueOwned(defaultValue, resultOwnedSlot) &&
		defaultCoversOnlyOptionalSomeOwnedPayload(
			catchExpr.Cases,
			errorType,
			errorSlot,
			types,
		)
}

func catchEnumCaseName(pattern frontend.Expr) (string, bool) {
	switch pat := pattern.(type) {
	case *frontend.EnumCasePatternExpr:
		if pat == nil || pat.CaseName == "" {
			return "", false
		}
		return pat.CaseName, true
	case *frontend.FieldAccessExpr:
		if pat == nil || pat.Field == "" {
			return "", false
		}
		return pat.Field, true
	default:
		return "", false
	}
}

func enumCaseHasOwnedPayload(
	caseInfo semantics.EnumCaseInfo,
	types map[string]*semantics.TypeInfo,
) bool {
	_, ok := enumCaseOwnedPayloadSlot(caseInfo, types)
	return ok
}

func enumCaseOwnedPayloadSlot(
	caseInfo semantics.EnumCaseInfo,
	types map[string]*semantics.TypeInfo,
) (int, bool) {
	payloadOffset := 1
	ownedSlot := -1
	for i, payloadType := range caseInfo.PayloadTypes {
		payloadSlots := 1
		if i < len(caseInfo.PayloadSlots) {
			payloadSlots = caseInfo.PayloadSlots[i]
		}
		payloadOwnedSlot, ok := ownedReturnStorageSlot(payloadType, types)
		if ok && payloadOwnedSlot >= 0 && payloadOwnedSlot < payloadSlots {
			if ownedSlot >= 0 {
				return -1, false
			}
			ownedSlot = payloadOffset + payloadOwnedSlot
		}
		payloadOffset += payloadSlots
	}
	if ownedSlot < 0 {
		return -1, false
	}
	return ownedSlot, true
}

func defaultCoversOnlySingleOwnedEnumPayload(
	cases []frontend.CatchExprCase,
	errorType string,
	errorSlot int,
	types map[string]*semantics.TypeInfo,
) bool {
	return defaultCoversOnlySingleOwnedEnumPayloadCase(
		cases,
		errorType,
		errorSlot,
		"",
		types,
	)
}

func defaultCoversOnlySingleOwnedEnumPayloadCase(
	cases []frontend.CatchExprCase,
	errorType string,
	errorSlot int,
	wantCaseName string,
	types map[string]*semantics.TypeInfo,
) bool {
	info, ok := types[errorType]
	if !ok || info == nil || info.Kind != semantics.TypeEnum {
		return false
	}
	hasDefault := false
	covered := map[string]bool{}
	for _, c := range cases {
		if c.Default {
			hasDefault = true
			continue
		}
		if c.Guard != nil {
			continue
		}
		caseName, ok := catchEnumCaseName(c.Pattern)
		if !ok {
			return false
		}
		covered[caseName] = true
	}
	if !hasDefault {
		return false
	}
	missingOwnedPayloadCases := 0
	for _, enumCase := range info.EnumCases {
		if covered[enumCase.Name] {
			continue
		}
		ownedSlot, hasOwnedPayload := enumCaseOwnedPayloadSlot(enumCase, types)
		if !hasOwnedPayload || ownedSlot != errorSlot {
			return false
		}
		if wantCaseName != "" && enumCase.Name != wantCaseName {
			return false
		}
		missingOwnedPayloadCases++
	}
	return missingOwnedPayloadCases == 1
}

func defaultCoversSingleOwnedEnumPayloadCaseAllowingNonOwned(
	cases []frontend.CatchExprCase,
	errorType string,
	errorSlot int,
	wantCaseName string,
	types map[string]*semantics.TypeInfo,
) (semantics.EnumCaseInfo, bool) {
	info, ok := types[errorType]
	if !ok || info == nil || info.Kind != semantics.TypeEnum {
		return semantics.EnumCaseInfo{}, false
	}
	hasDefault := false
	covered := map[string]bool{}
	for _, c := range cases {
		if c.Default {
			if c.Guard != nil {
				return semantics.EnumCaseInfo{}, false
			}
			hasDefault = true
			continue
		}
		if c.Guard != nil {
			continue
		}
		caseName, ok := catchEnumCaseName(c.Pattern)
		if !ok {
			return semantics.EnumCaseInfo{}, false
		}
		covered[caseName] = true
	}
	if !hasDefault {
		return semantics.EnumCaseInfo{}, false
	}
	missingOwnedPayloadCases := 0
	missingOwnedCase := semantics.EnumCaseInfo{}
	for _, enumCase := range info.EnumCases {
		if covered[enumCase.Name] {
			continue
		}
		ownedSlot, hasOwnedPayload := enumCaseOwnedPayloadSlot(enumCase, types)
		if !hasOwnedPayload {
			continue
		}
		if ownedSlot != errorSlot {
			return semantics.EnumCaseInfo{}, false
		}
		if wantCaseName != "" && enumCase.Name != wantCaseName {
			return semantics.EnumCaseInfo{}, false
		}
		missingOwnedPayloadCases++
		missingOwnedCase = enumCase
	}
	if missingOwnedPayloadCases != 1 {
		return semantics.EnumCaseInfo{}, false
	}
	return missingOwnedCase, true
}

func defaultCoversOnlyOptionalSomeOwnedPayload(
	cases []frontend.CatchExprCase,
	errorType string,
	errorSlot int,
	types map[string]*semantics.TypeInfo,
) bool {
	info, ok := types[errorType]
	if !ok || info == nil || info.Kind != semantics.TypeOptional {
		return false
	}
	elemOwnedSlot, ok := ownedReturnStorageSlot(info.ElemType, types)
	if !ok || elemOwnedSlot != errorSlot {
		return false
	}
	hasDefault := false
	seenUnguardedSome := false
	seenGuardedSome := false
	seenUnguardedNone := false
	for _, c := range cases {
		if c.Default {
			if c.Guard != nil {
				return false
			}
			hasDefault = true
			continue
		}
		switch c.Pattern.(type) {
		case *frontend.SomePatternExpr:
			if c.Guard == nil {
				seenUnguardedSome = true
			} else {
				seenGuardedSome = true
			}
		case *frontend.NoneLitExpr:
			if c.Guard != nil {
				return false
			}
			seenUnguardedNone = true
		default:
			return false
		}
	}
	return hasDefault && !seenUnguardedSome && (seenUnguardedNone || seenGuardedSome)
}

func catchCaseRelaysOwnedOptionalError(
	c frontend.CatchExprCase,
	elemOwnedSlot int,
	errorSlot int,
	resultOwnedSlot int,
) bool {
	some, ok := c.Pattern.(*frontend.SomePatternExpr)
	if !ok || some == nil {
		return false
	}
	id, ok := c.Value.(*frontend.IdentExpr)
	if !ok {
		return false
	}
	return some.Name == id.Name &&
		errorSlot == elemOwnedSlot &&
		resultOwnedSlot == elemOwnedSlot
}

func catchCaseNeedsOwnedErrorCleanup(
	c frontend.CatchExprCase,
	errorType string,
	resultType string,
	errorSlot int,
	types map[string]*semantics.TypeInfo,
) bool {
	if c.Default {
		return false
	}
	resultOwnedSlot, ok := ownedReturnStorageSlot(resultType, types)
	if !ok {
		return false
	}
	info, ok := types[errorType]
	if !ok || info == nil {
		return false
	}
	switch info.Kind {
	case semantics.TypeEnum:
		caseName, ok := catchEnumCaseName(c.Pattern)
		if !ok {
			return false
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok || !enumCaseHasOwnedPayload(caseInfo, types) {
			return false
		}
		return !catchCaseRelaysOwnedEnumError(
			c,
			caseInfo,
			errorSlot,
			resultOwnedSlot,
			types,
		) &&
			!catchCaseWrapsOwnedEnumErrorInResultEnum(
				c,
				caseInfo,
				errorSlot,
				resultType,
				resultOwnedSlot,
				types,
			)
	case semantics.TypeOptional:
		if _, ok := c.Pattern.(*frontend.SomePatternExpr); !ok {
			return false
		}
		elemOwnedSlot, ok := ownedReturnStorageSlot(info.ElemType, types)
		if !ok || errorSlot != elemOwnedSlot || resultOwnedSlot != elemOwnedSlot {
			return false
		}
		return !catchCaseRelaysOwnedOptionalError(
			c,
			elemOwnedSlot,
			errorSlot,
			resultOwnedSlot,
		)
	default:
		return false
	}
}

func catchCaseRelaysOwnedEnumError(
	c frontend.CatchExprCase,
	caseInfo semantics.EnumCaseInfo,
	errorSlot int,
	resultOwnedSlot int,
	types map[string]*semantics.TypeInfo,
) bool {
	enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr)
	if !ok || enumPat == nil {
		return false
	}
	id, ok := c.Value.(*frontend.IdentExpr)
	if !ok {
		return false
	}
	if len(enumPat.Bindings) != len(caseInfo.PayloadTypes) {
		return false
	}
	payloadOffset := 1
	for i, binding := range enumPat.Bindings {
		if i >= len(caseInfo.PayloadSlots) || i >= len(caseInfo.PayloadTypes) {
			return false
		}
		payloadSlots := caseInfo.PayloadSlots[i]
		payloadOwnedSlot, ok := ownedReturnStorageSlot(caseInfo.PayloadTypes[i], types)
		if ok &&
			binding == id.Name &&
			errorSlot == payloadOffset+payloadOwnedSlot &&
			resultOwnedSlot == payloadOwnedSlot {
			return true
		}
		payloadOffset += payloadSlots
	}
	return false
}

func catchCaseWrapsOwnedEnumErrorInResultEnum(
	c frontend.CatchExprCase,
	errorCaseInfo semantics.EnumCaseInfo,
	errorSlot int,
	resultType string,
	resultOwnedSlot int,
	types map[string]*semantics.TypeInfo,
) bool {
	enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr)
	if !ok || enumPat == nil {
		return false
	}
	wrapped, ok := c.Value.(*frontend.CallExpr)
	if !ok || wrapped == nil {
		return false
	}
	typeName, resultCaseInfo, ok := enumCaseConstructorInfo(wrapped, resultType, types)
	if !ok || typeName != resultType {
		return false
	}
	if len(enumPat.Bindings) != len(errorCaseInfo.PayloadTypes) {
		return false
	}
	bindingName := ""
	payloadOffset := 1
	for i, binding := range enumPat.Bindings {
		if i >= len(errorCaseInfo.PayloadSlots) ||
			i >= len(errorCaseInfo.PayloadTypes) {
			return false
		}
		payloadSlots := errorCaseInfo.PayloadSlots[i]
		payloadOwnedSlot, ok := ownedReturnStorageSlot(
			errorCaseInfo.PayloadTypes[i],
			types,
		)
		if ok && errorSlot == payloadOffset+payloadOwnedSlot {
			bindingName = binding
			break
		}
		payloadOffset += payloadSlots
	}
	if bindingName == "" {
		return false
	}
	payloadOffset = 1
	for i, arg := range wrapped.Args {
		if i >= len(resultCaseInfo.PayloadSlots) ||
			i >= len(resultCaseInfo.PayloadTypes) {
			return false
		}
		payloadSlots := resultCaseInfo.PayloadSlots[i]
		payloadOwnedSlot, ok := ownedReturnStorageSlot(
			resultCaseInfo.PayloadTypes[i],
			types,
		)
		if ok && resultOwnedSlot == payloadOffset+payloadOwnedSlot {
			id, ok := arg.(*frontend.IdentExpr)
			return ok && id.Name == bindingName
		}
		payloadOffset += payloadSlots
	}
	return false
}

func catchCaseValueProducesConditionalOwnedResult(
	value frontend.Expr,
	resultType string,
	resultSlot int,
	funcs map[string]semantics.FuncSig,
	types map[string]*semantics.TypeInfo,
	knownReturns map[string]ownedReturnSummary,
) (ownedReturnCondition, bool) {
	_, sourceSlot, condition, ok := conditionalOwnedReturnCallSource(
		value,
		funcs,
		knownReturns,
	)
	if !ok || sourceSlot != resultSlot {
		return ownedReturnCondition{}, false
	}
	if _, guardOK := conditionalOwnedReturnGuardSlot(resultType, resultSlot, types); !guardOK {
		return ownedReturnCondition{}, false
	}
	return condition, true
}
