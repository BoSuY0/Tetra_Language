package lower

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) ensureCallableScratchBase(slots int) int {
	if slots <= 0 {
		return -1
	}
	base := l.localSlots
	l.localSlots += slots
	return base
}

type callableOwnerTokenMergeV3 struct {
	resultTokenCount int
	errorTokenCount  int
	resultLocal      int
	errorLocal       int
}

func (l *lowerer) prepareCallableOwnerTokenMergeV3(
	call *frontend.CallExpr,
	targets []string,
) (callableOwnerTokenMergeV3, error) {
	merge := callableOwnerTokenMergeV3{resultLocal: -1, errorLocal: -1}
	expectedResult := -1
	expectedError := -1
	for _, target := range targets {
		sig, ok := l.funcs[target]
		if !ok {
			return merge, fmt.Errorf(
				"%s: unknown callback target '%s'",
				frontend.FormatPos(call.At),
				target,
			)
		}
		abi, err := deriveLinuxX64OwnerTokenLoweringABI(
			target,
			sig,
			l.types,
			l.releaseDescriptors,
			l.target,
			l.physicalOwnerTokenEnabled,
		)
		if err != nil {
			return merge, err
		}
		resultCount := 0
		errorCount := 0
		if abi != nil {
			for _, slot := range abi.contract.ResultSlots {
				switch slot.Kind {
				case callabi.LinuxX64SlotResultTokenV2:
					resultCount++
				case callabi.LinuxX64SlotErrorTokenV2:
					errorCount++
				}
			}
		}
		if resultCount > 1 || errorCount > 1 {
			return merge, fmt.Errorf(
				"%s: callback target %q has unsupported owner-token result multiplicity",
				frontend.FormatPos(call.At),
				target,
			)
		}
		if expectedResult < 0 {
			expectedResult = resultCount
			expectedError = errorCount
		} else if resultCount != expectedResult || errorCount != expectedError {
			return merge, fmt.Errorf(
				"%s: callback target %q has incompatible owner-token result shape",
				frontend.FormatPos(call.At),
				target,
			)
		}
	}
	if expectedResult > 0 {
		merge.resultTokenCount = expectedResult
	}
	if expectedError > 0 {
		merge.errorTokenCount = expectedError
	}
	if merge.resultTokenCount != 0 {
		merge.resultLocal = l.allocScratchSlots(1)
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: merge.resultLocal, Pos: call.At})
	}
	if merge.errorTokenCount != 0 {
		merge.errorLocal = l.allocScratchSlots(1)
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: merge.errorLocal, Pos: call.At})
	}
	delete(l.callResultOwnerTokens, call)
	delete(l.callErrorOwnerTokens, call)
	return merge, nil
}

func (l *lowerer) mergeCallableBranchOwnerTokensV3(
	call *frontend.CallExpr,
	merge callableOwnerTokenMergeV3,
) error {
	mergeOne := func(
		kind string,
		expected int,
		destination int,
		tokens map[*frontend.CallExpr]int,
	) error {
		source, present := tokens[call]
		delete(tokens, call)
		if expected == 0 {
			if present {
				return fmt.Errorf(
					"%s: callable branch produced an unexpected %s owner token",
					frontend.FormatPos(call.At),
					kind,
				)
			}
			return nil
		}
		if !present || destination < 0 {
			return fmt.Errorf(
				"%s: callable branch omitted its %s owner token",
				frontend.FormatPos(call.At),
				kind,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: source, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: destination, Pos: call.At})
		return nil
	}
	if err := mergeOne(
		"result",
		merge.resultTokenCount,
		merge.resultLocal,
		l.callResultOwnerTokens,
	); err != nil {
		return err
	}
	return mergeOne(
		"error",
		merge.errorTokenCount,
		merge.errorLocal,
		l.callErrorOwnerTokens,
	)
}

func (l *lowerer) finishCallableOwnerTokenMergeV3(
	call *frontend.CallExpr,
	merge callableOwnerTokenMergeV3,
) {
	if merge.resultTokenCount != 0 {
		l.callResultOwnerTokens[call] = merge.resultLocal
	} else {
		delete(l.callResultOwnerTokens, call)
	}
	if merge.errorTokenCount != 0 {
		l.callErrorOwnerTokens[call] = merge.errorLocal
	} else {
		delete(l.callErrorOwnerTokens, call)
	}
}

func (l *lowerer) emitFunctionSymbolValue(
	name string,
	envLocals []int,
	pos frontend.Position,
) int {
	l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: name, Pos: pos})
	for i := 0; i < semantics.FnPtrEnvSlotCount; i++ {
		if i < len(envLocals) && envLocals[i] >= 0 {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: envLocals[i], Pos: pos})
		} else {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		}
	}
	return semantics.FnPtrSlotCount
}

func (l *lowerer) emitCallableHandleValue(
	name string,
	captures []frontend.ClosureCapture,
	pos frontend.Position,
) int {
	envLocals := l.closureEnvLocalsUnbounded(captures)
	envPtrLocal := l.allocScratchSlots(1)
	discardLocal := l.ensureDiscardLocal()
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(len(envLocals) * 8), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRAllocBytes, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: envPtrLocal, Pos: pos})
	for slot, local := range envLocals {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: envPtrLocal, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot * 8), Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRCapMem, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRMemWritePtrOffset, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discardLocal, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: name, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: envPtrLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(len(envLocals)), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	return semantics.CallableHandleSlotCount
}

func (l *lowerer) capturedClosureEnvLocals(info semantics.LocalInfo) []int {
	return l.closureEnvLocals(info.FunctionCaptures)
}

func (l *lowerer) closureEnvLocals(captures []frontend.ClosureCapture) []int {
	envLocals := make([]int, 0, semantics.FnPtrEnvSlotCount)
	for _, capture := range captures {
		captured, ok := l.locals[capture.Name]
		if !ok {
			return nil
		}
		for slot := 0; slot < captured.SlotCount; slot++ {
			if len(envLocals) >= semantics.FnPtrEnvSlotCount {
				return nil
			}
			envLocals = append(envLocals, captured.Base+slot)
		}
	}
	return envLocals
}

func (l *lowerer) closureEnvLocalsUnbounded(captures []frontend.ClosureCapture) []int {
	var envLocals []int
	for _, capture := range captures {
		captured, ok := l.locals[capture.Name]
		if !ok {
			return nil
		}
		for slot := 0; slot < captured.SlotCount; slot++ {
			envLocals = append(envLocals, captured.Base+slot)
		}
	}
	return envLocals
}

func (l *lowerer) lowerFunctionTypedLocalAssignmentValue(
	value frontend.Expr,
	target semantics.LocalInfo,
	pos frontend.Position,
) (int, error) {
	if closure, ok := value.(*frontend.ClosureExpr); ok {
		if envLocals := l.closureEnvLocalsUnbounded(closure.Captures); len(
			envLocals,
		) > semantics.FnPtrEnvSlotCount {
			slots := l.emitCallableHandleValue(
				l.closureSymbolName(closure),
				closure.Captures,
				closure.At,
			)
			if target.SlotCount < slots {
				return 0, fmt.Errorf(
					"%s: callable handle assignment requires %d slots, target has %d",
					frontend.FormatPos(pos),
					slots,
					target.SlotCount,
				)
			}
			l.emitZeroSlots(target.SlotCount-slots, pos)
			return target.SlotCount, nil
		}
		return l.emitFunctionSymbolValue(
			l.closureSymbolName(closure),
			l.closureEnvLocals(closure.Captures),
			closure.At,
		), nil
	}
	if target, ok := functionTypedGlobalFieldTargetFromExpr(value, l.globals); ok {
		return l.emitFunctionSymbolValue(target, nil, value.Pos()), nil
	}
	if call, ok := value.(*frontend.CallExpr); ok {
		if sig, ok := l.funcs[call.Name]; ok && sig.ReturnFunctionHandleValue {
			slots, err := l.lowerExpr(value)
			if err != nil {
				return 0, err
			}
			if slots < target.SlotCount {
				l.emitZeroSlots(target.SlotCount-slots, value.Pos())
				return target.SlotCount, nil
			}
			return slots, nil
		}
	}
	if id, ok := value.(*frontend.IdentExpr); ok {
		if local, ok := l.locals[id.Name]; ok && local.FunctionTypeValue {
			for slot := 0; slot < local.SlotCount; slot++ {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: local.Base + slot,
						Pos:   value.Pos(),
					},
				)
			}
			desiredSlots := semantics.FnPtrSlotCount
			if target.FunctionHandleValue {
				desiredSlots = target.SlotCount
			}
			if local.SlotCount < desiredSlots {
				l.emitZeroSlots(desiredSlots-local.SlotCount, value.Pos())
				return desiredSlots, nil
			}
			return local.SlotCount, nil
		}
		if local, ok := l.locals[id.Name]; ok && !local.FunctionTypeValue &&
			local.FunctionValue != "" {
			if target.FunctionHandleValue || local.FunctionHandleValue ||
				len(
					l.closureEnvLocalsUnbounded(local.FunctionCaptures),
				) > semantics.FnPtrEnvSlotCount {
				slots := l.emitCallableHandleValue(
					local.FunctionValue,
					local.FunctionCaptures,
					value.Pos(),
				)
				if slots < target.SlotCount {
					l.emitZeroSlots(target.SlotCount-slots, value.Pos())
					return target.SlotCount, nil
				}
				return slots, nil
			}
			return l.emitFunctionSymbolValue(
				local.FunctionValue,
				l.capturedClosureEnvLocals(local),
				value.Pos(),
			), nil
		}
	}
	return l.lowerExprAs(value, target.TypeName)
}

func (l *lowerer) lowerFunctionTypedArgument(value frontend.Expr) (int, error) {
	if closure, ok := value.(*frontend.ClosureExpr); ok {
		if envLocals := l.closureEnvLocalsUnbounded(closure.Captures); len(
			envLocals,
		) > semantics.FnPtrEnvSlotCount {
			slots := l.emitCallableHandleValue(
				l.closureSymbolName(closure),
				closure.Captures,
				closure.At,
			)
			l.emitZeroSlots(semantics.FnPtrSlotCount-slots, closure.At)
			return semantics.FnPtrSlotCount, nil
		}
		return l.emitFunctionSymbolValue(
			l.closureSymbolName(closure),
			l.closureEnvLocals(closure.Captures),
			closure.At,
		), nil
	}
	if target, ok := functionTypedGlobalFieldTargetFromExpr(value, l.globals); ok {
		return l.emitFunctionSymbolValue(target, nil, value.Pos()), nil
	}
	if call, ok := value.(*frontend.CallExpr); ok {
		if sig, ok := l.funcs[call.Name]; ok && sig.ReturnFunctionHandleValue {
			slots, err := l.lowerExpr(value)
			if err != nil {
				return 0, err
			}
			if slots < semantics.FnPtrSlotCount {
				l.emitZeroSlots(semantics.FnPtrSlotCount-slots, value.Pos())
				return semantics.FnPtrSlotCount, nil
			}
			return slots, nil
		}
	}
	if id, ok := value.(*frontend.IdentExpr); ok {
		if local, ok := l.locals[id.Name]; ok && local.FunctionTypeValue {
			for slot := 0; slot < local.SlotCount; slot++ {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: local.Base + slot,
						Pos:   value.Pos(),
					},
				)
			}
			if local.SlotCount < semantics.FnPtrSlotCount {
				l.emitZeroSlots(semantics.FnPtrSlotCount-local.SlotCount, value.Pos())
				return semantics.FnPtrSlotCount, nil
			}
			return local.SlotCount, nil
		}
		if local, ok := l.locals[id.Name]; ok && !local.FunctionTypeValue &&
			local.FunctionValue != "" {
			if local.FunctionHandleValue ||
				len(
					l.closureEnvLocalsUnbounded(local.FunctionCaptures),
				) > semantics.FnPtrEnvSlotCount {
				slots := l.emitCallableHandleValue(
					local.FunctionValue,
					local.FunctionCaptures,
					value.Pos(),
				)
				l.emitZeroSlots(semantics.FnPtrSlotCount-slots, value.Pos())
				return semantics.FnPtrSlotCount, nil
			}
			return l.emitFunctionSymbolValue(
				local.FunctionValue,
				l.capturedClosureEnvLocals(local),
				value.Pos(),
			), nil
		}
	}
	return l.lowerExpr(value)
}

func (l *lowerer) lowerFunctionTypedParamCall(
	e *frontend.CallExpr,
	local semantics.LocalInfo,
) (int, error) {
	targets := l.callableParamTargets[e.Name]
	if len(targets) == 0 {
		return 0, fmt.Errorf(
			("%s: function-typed parameter '%s' cannot be lowered as a direct " +
				"fnptr call without a known target set; pass a direct named function/" +
				"closure symbol at each call site or use supported function-typed " +
				"storage before dispatch"),
			frontend.FormatPos(e.At),
			e.Name,
		)
	}
	if err := l.validateRuntimeCallbackTargetSetV12(e, local, targets); err != nil {
		return 0, err
	}
	total := 0
	for i, arg := range e.Args {
		slots, err := l.lowerCallableExplicitArgument(arg, local.FunctionParamTypes, i)
		if err != nil {
			return 0, err
		}
		total += slots
	}
	argScratch := l.ensureCallableScratchBase(total)
	for slot := total - 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: argScratch + slot, Pos: e.At})
	}
	returnInfo, ok := l.types[local.FunctionReturnType]
	if !ok {
		return 0, fmt.Errorf(
			"%s: unknown callback return type '%s'",
			frontend.FormatPos(e.At),
			local.FunctionReturnType,
		)
	}
	expectedArgSlots := total
	expectedRetSlots := returnInfo.SlotCount
	if local.FunctionThrowsType != "" {
		_, errorSlots, _, err := throwingLayout(
			local.FunctionReturnType,
			local.FunctionThrowsType,
			l.types,
		)
		if err != nil {
			return 0, err
		}
		expectedRetSlots = throwingReturnSlotCount(returnInfo.SlotCount, errorSlots)
	}
	writebacks := []inoutWriteback(nil)
	if local.FunctionThrowsType == "" {
		var err error
		writebacks, err = l.collectInoutWritebacks(e.Args, local.FunctionParamOwnership)
		if err != nil {
			return 0, err
		}
	}
	l.invalidateWhileRangeProofsForInoutArgs(e.Args, local.FunctionParamOwnership)
	abiRetSlots := expectedRetSlots + inoutWritebackSlotCount(writebacks)
	if local.FunctionHandleValue {
		return l.lowerCallableHandleLocalCall(
			e,
			local,
			targets,
			total,
			argScratch,
			expectedRetSlots,
			abiRetSlots,
			writebacks,
		)
	}
	for _, target := range targets {
		sig, ok := l.funcs[target]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown callback target '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if sig.ThrowsType != local.FunctionThrowsType {
			return 0, fmt.Errorf(
				"%s: callback target '%s' throws type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(e.At),
				target,
				local.FunctionThrowsType,
				sig.ThrowsType,
			)
		}
		captureSlots := sig.ParamSlots - expectedArgSlots
		if captureSlots < 0 {
			return 0, fmt.Errorf(
				("%s: callback target '%s' slot mismatch: expected %d..%d arg " +
					"slots with captured env slots, got %d"),
				frontend.FormatPos(e.At),
				target,
				expectedArgSlots,
				expectedArgSlots+semantics.FnPtrEnvSlotCount,
				sig.ParamSlots,
			)
		}
		if sig.ReturnSlots != expectedRetSlots {
			return 0, fmt.Errorf(
				"%s: callback target '%s' return slot mismatch: expected %d, got %d",
				frontend.FormatPos(e.At),
				target,
				expectedRetSlots,
				sig.ReturnSlots,
			)
		}
	}
	if len(targets) == 1 {
		target := targets[0]
		sig := l.funcs[target]
		hiddenSlots := sig.ParamSlots - total
		_, err := l.emitCallableTargetCallV3(
			e,
			target,
			sig,
			argScratch,
			total,
			abiRetSlots,
			func(slot int) {
				if hiddenSlots > semantics.FnPtrEnvSlotCount {
					l.emitCallableHandleEnvLoad(local.Base+1, slot, e.At)
				} else {
					l.emit(ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: local.Base + 1 + slot,
						Pos:   e.At,
					})
				}
			},
		)
		if err != nil {
			return 0, err
		}
		l.emitInoutWritebacks(writebacks, e.At)
		l.emitClearCallableScratch(argScratch, total, e.At)
		return expectedRetSlots, nil
	}

	tokenMerge, err := l.prepareCallableOwnerTokenMergeV3(e, targets)
	if err != nil {
		return 0, err
	}
	resultScratch := l.ensureCallableScratchBase(expectedRetSlots)
	endLabel := l.newLabel()
	for _, target := range targets {
		nextLabel := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local.Base, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: target, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: e.At})
		sig := l.funcs[target]
		hiddenSlots := sig.ParamSlots - total
		_, err := l.emitCallableTargetCallV3(
			e,
			target,
			sig,
			argScratch,
			total,
			abiRetSlots,
			func(slot int) {
				if hiddenSlots > semantics.FnPtrEnvSlotCount {
					l.emitCallableHandleEnvLoad(local.Base+1, slot, e.At)
				} else {
					l.emit(ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: local.Base + 1 + slot,
						Pos:   e.At,
					})
				}
			},
		)
		if err != nil {
			return 0, err
		}
		if err := l.mergeCallableBranchOwnerTokensV3(e, tokenMerge); err != nil {
			return 0, err
		}
		l.emitInoutWritebacks(writebacks, e.At)
		for slot := expectedRetSlots - 1; slot >= 0; slot-- {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: resultScratch + slot,
					Pos:   e.At,
				},
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: e.At})
	}
	l.emitZeroSlots(expectedRetSlots, e.At)
	for slot := expectedRetSlots - 1; slot >= 0; slot-- {
		l.emit(
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultScratch + slot, Pos: e.At},
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
	l.finishCallableOwnerTokenMergeV3(e, tokenMerge)
	l.emitClearCallableScratch(argScratch, total, e.At)
	for slot := 0; slot < expectedRetSlots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultScratch + slot, Pos: e.At})
	}
	return expectedRetSlots, nil
}

func (l *lowerer) lowerCallableHandleLocalCall(
	e *frontend.CallExpr,
	local semantics.LocalInfo,
	targets []string,
	total int,
	argScratch int,
	expectedRetSlots int,
	abiRetSlots int,
	writebacks []inoutWriteback,
) (int, error) {
	if len(targets) != 1 {
		return 0, fmt.Errorf(
			"%s: callable handle '%s' requires a single stable target for current handle lowering",
			frontend.FormatPos(e.At),
			e.Name,
		)
	}
	target := targets[0]
	sig, ok := l.funcs[target]
	if !ok {
		return 0, fmt.Errorf(
			"%s: unknown callback target '%s'",
			frontend.FormatPos(e.At),
			target,
		)
	}
	if sig.ThrowsType != local.FunctionThrowsType {
		return 0, fmt.Errorf(
			"%s: callback target '%s' throws type mismatch: expected '%s', got '%s'",
			frontend.FormatPos(e.At),
			target,
			local.FunctionThrowsType,
			sig.ThrowsType,
		)
	}
	hiddenSlots := sig.ParamSlots - total
	if hiddenSlots < 0 {
		return 0, fmt.Errorf(
			"%s: callback target '%s' slot mismatch: expected at least %d arg slots, got %d",
			frontend.FormatPos(e.At),
			target,
			total,
			sig.ParamSlots,
		)
	}
	if sig.ReturnSlots != expectedRetSlots {
		return 0, fmt.Errorf(
			"%s: callback target '%s' return slot mismatch: expected %d, got %d",
			frontend.FormatPos(e.At),
			target,
			expectedRetSlots,
			sig.ReturnSlots,
		)
	}
	_, err := l.emitCallableTargetCallV3(
		e,
		target,
		sig,
		argScratch,
		total,
		abiRetSlots,
		func(slot int) {
			l.emitCallableHandleEnvLoad(local.Base+1, slot, e.At)
		},
	)
	if err != nil {
		return 0, err
	}
	l.emitInoutWritebacks(writebacks, e.At)
	l.emitClearCallableScratch(argScratch, total, e.At)
	return expectedRetSlots, nil
}

func (l *lowerer) emitClearCallableScratch(
	base int,
	slots int,
	pos frontend.Position,
) {
	if base < 0 || slots <= 0 {
		return
	}
	for slot := 0; slot < slots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
	}
}

func (l *lowerer) emitCallableHandleEnvLoad(
	envPtrLocal int,
	slot int,
	pos frontend.Position,
) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: envPtrLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot * 8), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRCapMem, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRMemReadPtrOffset, Pos: pos})
}

func (l *lowerer) emitCallableTargetCallV3(
	e *frontend.CallExpr,
	target string,
	sig semantics.FuncSig,
	argScratch int,
	explicitSlots int,
	fallbackReturnSlots int,
	emitEnvSlot func(int),
) (int, error) {
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		target,
		sig,
		l.types,
		l.releaseDescriptors,
		l.target,
		l.physicalOwnerTokenEnabled,
	)
	if err != nil {
		return 0, err
	}
	if err := l.emitMemoryCallABIV3Binding(e, abi); err != nil {
		return 0, err
	}
	if err := l.emitMemoryRawPointerBoundsCallABIV3(e, abi, e.Args); err != nil {
		return 0, err
	}
	for slot := 0; slot < explicitSlots; slot++ {
		l.emit(ir.IRInstr{
			Kind:  ir.IRLoadLocal,
			Local: argScratch + slot,
			Pos:   e.At,
		})
	}
	hiddenSourceSlots := sig.ParamSlots - explicitSlots
	if hiddenSourceSlots < 0 {
		return 0, fmt.Errorf(
			"%s: callback target %q has fewer source slots than explicit arguments",
			frontend.FormatPos(e.At),
			target,
		)
	}
	for slot := 0; slot < hiddenSourceSlots; slot++ {
		emitEnvSlot(slot)
	}
	if err := l.emitLinuxX64CallOwnerTokens(e, abi); err != nil {
		return 0, err
	}
	argSlots := sig.ParamSlots
	returnSlots := fallbackReturnSlots
	if abi != nil {
		argSlots = physicalParamSlots(sig.ParamSlots, abi)
		returnSlots = abi.contract.ResultSlotCount
	}
	callInstruction := ir.IRInstr{
		Kind:                    ir.IRCall,
		Name:                    target,
		ArgSlots:                argSlots,
		RetSlots:                returnSlots,
		CallABIDigest:           physicalCallABIDigest(abi),
		LogicalCallABIDigest:    logicalCallABIDigest(abi),
		RequiresMemDomain:       abi != nil && abi.contract.RequiresMemDomain,
		MemoryDomainLocal:       l.memoryDomainLocal,
		AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
		Pos:                     e.At,
	}
	handled, err := l.emitRuntimeCallbackTransferCallV12(
		e,
		target,
		sig,
		callInstruction,
	)
	if err != nil {
		return 0, err
	}
	if !handled {
		l.emit(callInstruction)
	}
	if err := l.normalizeLinuxX64ThrowCallResultV3(e, sig, abi); err != nil {
		return 0, err
	}
	if err := l.captureLinuxX64CallResultOwnerToken(e, abi); err != nil {
		return 0, err
	}
	return sig.ReturnSlots, nil
}

func (l *lowerer) lowerStoredFunctionCall(
	e *frontend.CallExpr,
	fieldInfo semantics.FunctionFieldInfo,
	fnptrBase int,
) (int, error) {
	targets := append([]string(nil), l.callableParamTargets[e.Name]...)
	if len(targets) == 0 && fieldInfo.FunctionValue != "" {
		targets = append(targets, fieldInfo.FunctionValue)
	}
	if len(targets) == 0 {
		return 0, fmt.Errorf(
			"%s: function-typed struct field '%s' has no stable target",
			frontend.FormatPos(e.At),
			e.Name,
		)
	}
	total := 0
	for i, arg := range e.Args {
		slots, err := l.lowerCallableExplicitArgument(
			arg,
			fieldInfo.FunctionParamTypes,
			i,
		)
		if err != nil {
			return 0, err
		}
		total += slots
	}
	argScratch := l.ensureCallableScratchBase(total)
	for slot := total - 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: argScratch + slot, Pos: e.At})
	}
	returnInfo, ok := l.types[fieldInfo.FunctionReturnType]
	if !ok {
		return 0, fmt.Errorf(
			"%s: unknown callback return type '%s'",
			frontend.FormatPos(e.At),
			fieldInfo.FunctionReturnType,
		)
	}
	expectedReturnSlots := returnInfo.SlotCount
	if fieldInfo.FunctionThrowsType != "" {
		_, errorSlots, _, err := throwingLayout(
			fieldInfo.FunctionReturnType,
			fieldInfo.FunctionThrowsType,
			l.types,
		)
		if err != nil {
			return 0, err
		}
		expectedReturnSlots = throwingReturnSlotCount(returnInfo.SlotCount, errorSlots)
	}
	writebacks := []inoutWriteback(nil)
	if fieldInfo.FunctionThrowsType == "" {
		var err error
		writebacks, err = l.collectInoutWritebacks(
			e.Args,
			fieldInfo.FunctionParamOwnership,
		)
		if err != nil {
			return 0, err
		}
	}
	l.invalidateWhileRangeProofsForInoutArgs(e.Args, fieldInfo.FunctionParamOwnership)
	abiReturnSlots := expectedReturnSlots + inoutWritebackSlotCount(writebacks)
	for _, target := range targets {
		sig, ok := l.funcs[target]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown callback target '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if sig.ThrowsType != fieldInfo.FunctionThrowsType {
			return 0, fmt.Errorf(
				"%s: callback target '%s' throws type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(e.At),
				target,
				fieldInfo.FunctionThrowsType,
				sig.ThrowsType,
			)
		}
		captureSlots := sig.ParamSlots - total
		if captureSlots < 0 {
			return 0, fmt.Errorf(
				("%s: callback target '%s' slot mismatch: expected %d..%d arg " +
					"slots with captured env slots, got %d"),
				frontend.FormatPos(e.At),
				target,
				total,
				total+semantics.FnPtrEnvSlotCount,
				sig.ParamSlots,
			)
		}
		if sig.ReturnSlots != expectedReturnSlots {
			return 0, fmt.Errorf(
				"%s: callback target '%s' return slot mismatch: expected %d, got %d",
				frontend.FormatPos(e.At),
				target,
				expectedReturnSlots,
				sig.ReturnSlots,
			)
		}
	}
	if len(targets) == 1 {
		target := targets[0]
		sig := l.funcs[target]
		hiddenSlots := sig.ParamSlots - total
		_, err := l.emitCallableTargetCallV3(
			e,
			target,
			sig,
			argScratch,
			total,
			abiReturnSlots,
			func(slot int) {
				if hiddenSlots > semantics.FnPtrEnvSlotCount {
					l.emitCallableHandleEnvLoad(fnptrBase+1, slot, e.At)
				} else {
					l.emit(ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: fnptrBase + 1 + slot,
						Pos:   e.At,
					})
				}
			},
		)
		if err != nil {
			return 0, err
		}
		l.emitInoutWritebacks(writebacks, e.At)
		l.emitClearCallableScratch(argScratch, total, e.At)
		return expectedReturnSlots, nil
	}
	tokenMerge, err := l.prepareCallableOwnerTokenMergeV3(e, targets)
	if err != nil {
		return 0, err
	}
	resultScratch := l.ensureCallableScratchBase(expectedReturnSlots)
	endLabel := l.newLabel()
	for _, target := range targets {
		sig := l.funcs[target]
		nextLabel := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: fnptrBase, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: target, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: e.At})
		hiddenSlots := sig.ParamSlots - total
		_, err := l.emitCallableTargetCallV3(
			e,
			target,
			sig,
			argScratch,
			total,
			abiReturnSlots,
			func(slot int) {
				if hiddenSlots > semantics.FnPtrEnvSlotCount {
					l.emitCallableHandleEnvLoad(fnptrBase+1, slot, e.At)
				} else {
					l.emit(ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: fnptrBase + 1 + slot,
						Pos:   e.At,
					})
				}
			},
		)
		if err != nil {
			return 0, err
		}
		if err := l.mergeCallableBranchOwnerTokensV3(e, tokenMerge); err != nil {
			return 0, err
		}
		l.emitInoutWritebacks(writebacks, e.At)
		for slot := expectedReturnSlots - 1; slot >= 0; slot-- {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: resultScratch + slot,
					Pos:   e.At,
				},
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: e.At})
	}
	l.emitZeroSlots(expectedReturnSlots, e.At)
	for slot := expectedReturnSlots - 1; slot >= 0; slot-- {
		l.emit(
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultScratch + slot, Pos: e.At},
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
	l.finishCallableOwnerTokenMergeV3(e, tokenMerge)
	l.emitClearCallableScratch(argScratch, total, e.At)
	for slot := 0; slot < expectedReturnSlots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultScratch + slot, Pos: e.At})
	}
	return expectedReturnSlots, nil
}

func (l *lowerer) lowerGlobalStoredFunctionCall(
	e *frontend.CallExpr,
	global semantics.GlobalInfo,
) (int, error) {
	slotCount := gSlotCount(global.TypeName, l.types)
	fnptrBase := l.ensureCallableScratchBase(slotCount)
	for slot := 0; slot < slotCount; slot++ {
		l.emit(
			ir.IRInstr{
				Kind:  ir.IRLoadGlobal,
				Local: global.DataIndex + slot,
				Pos:   e.At,
			},
		)
	}
	for slot := slotCount - 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: fnptrBase + slot, Pos: e.At})
	}
	return l.lowerStoredFunctionCall(e, semantics.FunctionFieldInfo{
		FunctionValue:          global.FunctionValue,
		FunctionParamTypes:     append([]string(nil), global.FunctionParamTypes...),
		FunctionParamOwnership: append([]string(nil), global.FunctionParamOwnership...),
		FunctionReturnType:     global.FunctionReturnType,
		FunctionThrowsType:     global.FunctionThrowsType,
	}, fnptrBase)
}

func (l *lowerer) lowerCallableExplicitArgument(
	arg frontend.Expr,
	paramTypes []string,
	index int,
) (int, error) {
	if index < len(paramTypes) {
		if err := l.rejectLocalStagedOwnedEnumPayloadValue(
			arg,
			paramTypes[index],
			arg.Pos(),
		); err !=
			nil {
			return 0, err
		}
		return l.lowerExprAs(arg, paramTypes[index])
	}
	return l.lowerExpr(arg)
}
