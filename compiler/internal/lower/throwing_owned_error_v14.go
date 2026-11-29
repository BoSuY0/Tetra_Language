package lower

import (
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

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
