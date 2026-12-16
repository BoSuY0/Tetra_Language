package lower

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
	lowerexpressions "tetra_language/compiler/ir/lower/expressions"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerExpr(expr frontend.Expr) (int, error) {
	if symbol, name, offset, err := l.cStaticStorage(expr); err != nil {
		return 0, err
	} else if symbol != "" {
		l.emitCAddress(symbol, expr.Pos())
		address := l.saveStorageValue("ptr", 1, expr.Pos())
		err := l.loadFromRaw(name, address, offset, expr.Pos())
		return l.types[name].SlotCount, err
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		return l.lowerMatchExpr(e)
	case *frontend.CatchExpr:
		return l.lowerCatchExpr(e)
	case *frontend.NumberExpr:
		name, err := semantics.IntegerLiteralType(e, l.types)
		if err != nil {
			return 0, err
		}
		l.emitScalarLiteral(name, e.Literal.MagnitudeU64, e.At)
		return 1, nil
	case *frontend.FloatExpr:
		l.emitScalarLiteral(semantics.FloatLiteralType(e), e.Bits, e.At)
		return 1, nil
	case *frontend.CharExpr:
		l.emitScalarLiteral("char", uint64(e.Value), e.At)
		return 1, nil
	case *frontend.UnitExpr:
		return 0, nil
	case *frontend.BoolLitExpr:
		if e.Value {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: e.At})
		} else {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		}
		return 1, nil
	case *frontend.NoneLitExpr:
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		return 2, nil
	case *frontend.StringLitExpr:
		l.emit(ir.IRInstr{Kind: ir.IRStrLit, Str: e.Value, Pos: e.At})
		return 2, nil
	case *frontend.IdentExpr:
		info, ok := l.locals[e.Name]
		if !ok {
			if g, ok := l.globals[e.Name]; ok {
				if g.ImportedI32 != nil {
					l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: *g.ImportedI32, Pos: e.At})
					return 1, nil
				}
				if g.ConstantTable != nil {
					return l.lowerConstantTable(g, e.At), nil
				}
				if g.FunctionTypeValue && g.FunctionValue != "" {
					if g.Mutable {
						l.emitGlobalFunctionValueInitIfNeeded(g, e.At)
						slotCount := gSlotCount(g.TypeName, l.types)
						for i := 0; i < slotCount; i++ {
							l.emit(ir.IRInstr{Kind: ir.IRLoadGlobal, Local: g.DataIndex + i, Pos: e.At})
						}
						return slotCount, nil
					}
					return l.emitFunctionSymbolValue(g.FunctionValue, nil, e.At), nil
				}
				if g.TypeName == "str" && g.HasStringLiteralInit {
					l.emitGlobalStringLiteralInitIfNeeded(g, e.At)
				}
				l.emitGlobalArrayBackingsInitIfNeeded(g, e.At)
				slotCount := gSlotCount(g.TypeName, l.types)
				for i := 0; i < slotCount; i++ {
					l.emit(ir.IRInstr{Kind: ir.IRLoadGlobal, Local: g.DataIndex + i, Pos: e.At})
				}
				return slotCount, nil
			}
			if sig, ok := l.funcs[e.Name]; ok {
				if sig.Generic {
					return 0, fmt.Errorf(
						"%s: generic function symbol '%s' cannot be lowered as a callable value in this MVP",
						frontend.FormatPos(e.At),
						e.Name,
					)
				}
				return l.emitFunctionSymbolValue(e.Name, nil, e.At), nil
			}
			if field, ok := l.actorState[e.Name]; ok {
				return l.emitActorStateLoadV2(field.Slot, field.Slots, e.At), nil
			}
			return 0, fmt.Errorf("%s: unknown local '%s'", frontend.FormatPos(e.At), e.Name)
		}
		if info.ActorField {
			return l.emitActorStateLoadV2(info.ActorFieldSlot, info.SlotCount, e.At), nil
		}
		if err := l.rejectMovedOwnedLocalUse(lvalueInfo{
			Base:      info.Base,
			SlotCount: info.SlotCount,
			TypeName:  info.TypeName,
			Name:      e.Name,
		}, e.At); err != nil {
			return 0, err
		}
		for i := 0; i < info.SlotCount; i++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base + i, Pos: e.At})
		}
		return info.SlotCount, nil
	case *frontend.FieldAccessExpr:
		if index, ok := e.Base.(*frontend.IndexExpr); ok {
			if slots, handled, err := l.lowerColumnarLoad(index, e.Field); handled {
				return slots, err
			}
		}
		if value, ok := semantics.ImportedI32Constant(e, l.locals, l.globals); ok {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value, Pos: e.At})
			return 1, nil
		}
		if e.EnumType != "" {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: e.EnumOrdinal, Pos: e.At})
			info, ok := l.types[e.EnumType]
			if !ok {
				return 0, fmt.Errorf("%s: unknown enum type '%s'", frontend.FormatPos(e.At), e.EnumType)
			}
			l.emitStorageZeroTail(e.EnumType, info.SlotCount-1, e.At)
			return info.SlotCount, nil
		}
		if name, err := l.inferExprType(e.Base); err == nil {
			if info := l.types[name]; info != nil && info.Kind == semantics.TypeUnion {
				return l.lowerUnionField(e, info)
			}
		}
		if target, ok, err := l.resolveActorStateTargetV2(e); err != nil {
			return 0, err
		} else if ok {
			return l.emitActorStateLoadV2(target.Base, target.SlotCount, e.At), nil
		}
		target, fieldPathErr := l.resolveLValue(e)
		if fieldPathErr != nil {
			baseType, err := l.inferExprType(e.Base)
			if err != nil {
				return 0, err
			}
			baseInfo := l.types[baseType]
			if baseInfo == nil {
				return 0, fmt.Errorf(
					"%s: unknown field base type '%s'",
					frontend.FormatPos(e.At),
					baseType,
				)
			}
			field, ok := baseInfo.FieldMap[e.Field]
			if !ok {
				return 0, fmt.Errorf(
					"%s: unknown field '%s'",
					frontend.FormatPos(e.At),
					e.Field,
				)
			}
			slots, err := l.lowerExpr(e.Base)
			if err != nil {
				return 0, err
			}
			if slots != baseInfo.SlotCount {
				return 0, fmt.Errorf(
					"%s: field base slot mismatch",
					frontend.FormatPos(e.At),
				)
			}
			scratch := l.saveStorageValue(baseType, slots, e.At)
			for slot := 0; slot < field.SlotCount; slot++ {
				l.emit(ir.IRInstr{
					Kind:  ir.IRLoadLocal,
					Local: scratch + field.Offset + slot,
					Pos:   e.At,
				})
			}
			return field.SlotCount, nil
		}
		if target.Global {
			if g, ok := l.globals[target.Name]; ok {
				if g.ConstantTable != nil {
					if e.Field == "len" {
						l.emitScalarLiteral("i32", uint64(g.ConstantTable.Count), e.At)
						return 1, nil
					}
					l.lowerConstantTable(g, e.At)
					l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: e.At})
					return 1, nil
				}
				if g.TypeName == "str" && g.HasStringLiteralInit {
					if !l.preparedStringFields[target.Name] {
						l.emitGlobalStringLiteralInitIfNeeded(g, e.At)
					}
				}
				l.emitGlobalArrayBackingsInitIfNeeded(g, e.At)
			}
			for i := 0; i < target.SlotCount; i++ {
				l.emit(ir.IRInstr{Kind: ir.IRLoadGlobal, Local: target.Base + i, Pos: e.At})
			}
			return target.SlotCount, nil
		}
		if err := l.rejectMovedOwnedLocalUse(target, e.At); err != nil {
			return 0, err
		}
		for i := 0; i < target.SlotCount; i++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: target.Base + i, Pos: e.At})
		}
		return target.SlotCount, nil
	case *frontend.IndexExpr:
		if name, err := l.inferExprType(e.Base); err == nil {
			if info := l.types[name]; info != nil && info.Vector {
				return l.lowerVectorIndex(e, info)
			}
		}
		if slots, handled, err := l.lowerColumnarLoad(e, ""); handled {
			return slots, err
		}
		if lowered, slots, err := l.lowerScalarIndexLoad(e); lowered || err != nil {
			return slots, err
		}
		elemType, err := l.indexElemType(e.Base)
		if err != nil {
			return 0, err
		}
		baseSlots := 2
		if !l.lowerConstantTableIndexBase(e.Base) {
			baseSlots, err = l.lowerExpr(e.Base)
			if err != nil {
				return 0, err
			}
		}
		if baseSlots != 2 {
			return 0, fmt.Errorf("%s: index base slot mismatch", frontend.FormatPos(e.At))
		}
		idxSlots, err := l.lowerExpr(e.Index)
		if err != nil {
			return 0, err
		}
		if idxSlots != 1 {
			return 0, fmt.Errorf("%s: index must be i32", frontend.FormatPos(e.At))
		}
		if storage := l.typedIndexStorage(e.Base, elemType); storage != "" {
			address, err := l.typedIndexAddress(storage, e.At)
			if err != nil {
				return 0, err
			}
			return l.types[storage].SlotCount, l.loadFromRaw(storage, address, 0, e.At)
		}
		if handled, slots, err := l.lowerCollectionEnumIndexV8(e, elemType); handled || err != nil {
			return slots, err
		}
		if handled, slots, err := l.lowerCollectionOptionalIndexV4(
			e, elemType,
		); handled || err != nil {
			return slots, err
		}
		loadKind, ok := lowerIndexLoadKind(elemType, l.types)
		if layout, _, islandLayout := l.collectionIndexLayoutV1(e.Base, elemType); islandLayout &&
			len(layout.islandLeavesV12) != 0 {
			ok = false
		}
		if !ok {
			layout, slots, layoutOK := l.collectionIndexLayoutV1(e.Base, elemType)
			if !layoutOK {
				return 0, lowerUnsupportedError(
					e.At,
					"unsupported index element type '%s'",
					elemType,
				)
			}
			plans := l.takeCollectionProducePlansV1(e.At)
			if len(plans) != 0 {
				tokens, tokenErr := l.collectionPlanTokenLocalsV1(plans, layout.ownedLeaves)
				if tokenErr != nil {
					return 0, tokenErr
				}
				if len(tokens) == 1 && len(layout.ownedLeaves) == 1 &&
					layout.ownedLeaves[0].Path == "" {
					l.collectionTakeOwnerTokens[e] = tokens[0]
				}
				instr := ir.IRInstr{
					Kind:                      ir.IRCollectionTakeV1,
					ArgSlots:                  slots,
					CollectionStride:          layout.stride,
					CollectionSlotOffsets:     layout.slotOffsets,
					CollectionValueOffsets:    layout.valueOffsets,
					CollectionTokenOffsets:    layout.tokenOffsets,
					CollectionLiveOffsets:     layout.liveOffsets,
					CollectionIslandLeavesV12: layout.islandLeavesV12,
					CollectionTokenLocals:     tokens,
					Pos:                       e.At,
				}
				plansAtSite := plans
				if len(layout.islandLeavesV12) == 1 && layout.islandLeavesV12[0] &&
					len(plans) == 1 {
					instr.ReleaseProducePlan = releasePlanIRRef(plans[0])
					plansAtSite = nil
				}
				l.emitWithLeafPlansV1(instr, plansAtSite)
				return slots, nil
			}
			l.emit(ir.IRInstr{
				Kind:                  ir.IRCollectionLoadV1,
				ArgSlots:              slots,
				CollectionStride:      layout.stride,
				CollectionSlotOffsets: layout.slotOffsets,
				CollectionLiveOffsets: layout.liveOffsets,
				Pos:                   e.At,
			})
			return slots, nil
		}
		if proofID, ok := l.activeWhileProofForIndex(e, false); ok {
			l.emit(ir.IRInstr{Kind: uncheckedIndexLoadKind(loadKind), ProofID: proofID, Pos: e.At})
		} else {
			l.emit(ir.IRInstr{Kind: loadKind, Pos: e.At})
		}
		return 1, nil
	case *frontend.StructLitExpr:
		return l.lowerStructLiteralExpr(e, nil)
	case *frontend.TryExpr:
		call, ok := e.X.(*frontend.CallExpr)
		awaited := false
		if !ok {
			if await, awaitOK := e.X.(*frontend.AwaitExpr); awaitOK {
				call, ok = await.X.(*frontend.CallExpr)
				awaited = ok
			}
		}
		if !ok {
			return 0, fmt.Errorf("%s: try expects a throwing function call", frontend.FormatPos(e.At))
		}
		call = lowerCallExprWithBuiltinAlias(call)
		var dynamicFunctionValueSig *semantics.FuncSig
		if local, ok := l.locals[call.Name]; ok &&
			local.FunctionTypeValue &&
			local.FunctionThrowsType !=
				"" {
			dynamicFunctionValueSig = &semantics.FuncSig{
				ReturnType: local.FunctionReturnType,
				ThrowsType: local.FunctionThrowsType,
			}
		} else if local, ok := l.locals[call.Name]; ok &&
			local.FunctionTypeValue &&
			local.FunctionValue !=
				"" {
			call = lowerCallExprWithName(call, local.FunctionValue)
		} else if fieldInfo, _, ok, err := l.functionFieldCallSource(call.Name, call.At); err != nil {
			return 0, err
		} else if ok && fieldInfo.FunctionThrowsType != "" {
			dynamicFunctionValueSig = &semantics.FuncSig{
				ReturnType: fieldInfo.FunctionReturnType,
				ThrowsType: fieldInfo.FunctionThrowsType,
			}
		} else if global, ok := l.globals[call.Name]; ok &&
			global.FunctionTypeValue &&
			global.FunctionThrowsType !=
				"" {
			dynamicFunctionValueSig = &semantics.FuncSig{
				ReturnType: global.FunctionReturnType,
				ThrowsType: global.FunctionThrowsType,
			}
		}
		if isTypedTaskJoinCall(call.Name) {
			return l.lowerTypedTaskJoin(call, e.At)
		}
		var sig semantics.FuncSig
		if dynamicFunctionValueSig != nil {
			sig = *dynamicFunctionValueSig
		} else {
			var ok bool
			sig, ok = l.funcs[call.Name]
			if !ok {
				return 0, fmt.Errorf("%s: unknown function '%s'", frontend.FormatPos(call.At), call.Name)
			}
		}
		if sig.ThrowsType == "" {
			return 0, fmt.Errorf("%s: try expects a throwing function call", frontend.FormatPos(e.At))
		}
		callSuccessSlots, callErrorSlots, callCompact, err := throwingLayout(
			sig.ReturnType,
			sig.ThrowsType,
			l.types,
		)
		if err != nil {
			return 0, err
		}
		expectedReturnSlots := sig.ReturnSlots
		if expectedReturnSlots == 0 {
			expectedReturnSlots = throwingReturnSlotCount(callSuccessSlots, callErrorSlots)
		}
		var slots int
		if awaited {
			slots, err = l.lowerAwaitCallV1(call)
		} else {
			slots, err = l.lowerExpr(call)
		}
		if err != nil {
			return 0, err
		}
		if slots != expectedReturnSlots {
			return 0, fmt.Errorf("%s: try result slot mismatch", frontend.FormatPos(e.At))
		}
		errorOwnerTokenLocal, hasErrorOwnerToken := l.callErrorOwnerTokens[call]
		payload := l.saveThrowOperands(
			sig.ReturnType, sig.ThrowsType, callSuccessSlots, callErrorSlots, callCompact, e.At,
		)
		okLabel := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: okLabel, Pos: e.At})
		if payload.active {
			l.loadStoredSlots(payload.failure, callErrorSlots, e.At)
		}

		if callCompact {
			if l.throwErrorSlots < 1 {
				return 0, fmt.Errorf("%s: try error slot mismatch", frontend.FormatPos(e.At))
			}
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.throwScratchBase, Pos: e.At})
		} else {
			if callErrorSlots > l.throwErrorSlots {
				return 0, fmt.Errorf("%s: try error slot mismatch", frontend.FormatPos(e.At))
			}
			for slot := callErrorSlots - 1; slot >= 0; slot-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.throwScratchBase + slot, Pos: e.At})
			}
			// The success slots sit under the error slots. Discard them into
			// their own scratch slot: discarding into the error scratch would
			// overwrite the stored error tag with success slot 0.
			if !payload.active && callSuccessSlots > 0 {
				discard := l.allocScratchSlots(1)
				for slot := 0; slot < callSuccessSlots; slot++ {
					l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: e.At})
				}
			}
		}

		propagatedErrorSlots := 0
		if err := l.emitLinuxX64ThrowErrorPrefixV3(e.At); err != nil {
			return 0, err
		}
		if l.throwCompact {
			var convErr error
			propagatedErrorSlots, convErr = l.emitConvertedThrowFromScratch(
				sig.ThrowsType,
				l.throwsType,
				e.At,
			)
			if convErr != nil {
				return 0, convErr
			}
			if propagatedErrorSlots != 1 {
				return 0, fmt.Errorf("%s: try error slot mismatch", frontend.FormatPos(e.At))
			}
		} else {
			var convErr error
			propagatedErrorSlots, convErr = l.emitConvertedThrowFromScratch(
				sig.ThrowsType,
				l.throwsType,
				e.At,
			)
			if convErr != nil {
				return 0, convErr
			}
			if propagatedErrorSlots != l.throwErrorSlots {
				return 0, fmt.Errorf("%s: try error slot mismatch", frontend.FormatPos(e.At))
			}
		}
		propagatedTokenLocal, hasPropagatedToken, err :=
			l.emitLinuxX64ThrowErrorSuffixV3(
				nil,
				e.At,
				errorOwnerTokenLocal,
				hasErrorOwnerToken,
			)
		if err != nil {
			return 0, err
		}
		if err := l.emitResultDefers(e.At); err != nil {
			return 0, err
		}
		if err := l.emitCanonicalReleaseCleanup("try_error", e.At); err != nil {
			return 0, err
		}
		l.emitCleanup(e.At)
		l.emitOwnedAllocCleanup(e.At)
		l.emitFunctionTempRegionReset(e.At)
		l.emit(ir.IRInstr{
			Kind:            ir.IRReturn,
			OwnerTokenLocal: propagatedTokenLocal,
			HasOwnerToken:   hasPropagatedToken,
			Pos:             e.At,
		})

		// The x64 emitter tracks stack depth linearly. This unreachable padding
		// mirrors the success-entry stack depth at okLabel.
		successEntrySlots := callSuccessSlots
		if !callCompact {
			successEntrySlots += callErrorSlots
		}
		if !payload.active {
			l.emitZeroSlots(successEntrySlots, e.At)
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: okLabel, Pos: e.At})
		if payload.active {
			l.loadStoredSlots(payload.success, callSuccessSlots, e.At)
			return callSuccessSlots, nil
		}

		if !callCompact {
			for slot := 0; slot < callErrorSlots; slot++ {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.throwScratchBase, Pos: e.At})
			}
		}
		return callSuccessSlots, nil
	case *frontend.AwaitExpr:
		if result := l.futureWaitTypes[e]; result != "" {
			return l.lowerFutureWait(e, result)
		}
		call, ok := e.X.(*frontend.CallExpr)
		if !ok {
			return 0, fmt.Errorf("%s: await expects an async function call", frontend.FormatPos(e.At))
		}
		return l.lowerAwaitCallV1(call)
	case *frontend.CallExpr:
		if operation, ok := l.cOperations[e]; ok {
			if operation.Address {
				l.emitCAddress(operation.Symbol, e.At)
				return 1, nil
			}
			return l.lowerCCall(e, operation)
		}
		if e.Name == frontend.InlineAssemblyCall {
			return 0, l.lowerAssembly(e)
		}
		if spec, ok := semantics.DeviceIntrinsic(e.Name); ok {
			return l.lowerDeviceCall(e, spec)
		}
		if e.Name == frontend.ArrayLiteralCall || e.Name == frontend.TupleLiteralCall ||
			e.Name == frontend.VectorLiteralCall {
			return l.lowerAggregateLiteral(e)
		}
		if e.Name == frontend.CastCall {
			return l.lowerScalarCast(e)
		}
		if frontend.IsLayoutQuery(e.Name) {
			_, n, err := semantics.ResolveLayoutQuery(e, l.types, l.module, l.imports)
			if err != nil {
				return 0, err
			}
			l.emitScalarLiteral("usize", n, e.At)
			return 1, nil
		}
		if e.Name == semantics.CollectionCapacityLimitBuiltin {
			if len(e.TypeArgs) == 1 && e.ResolvedType == "i32" {
				limit, ok := semantics.CollectionCapacityLimit("[]"+e.TypeArgs[0].Name, l.types)
				if ok {
					l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: limit, Pos: e.At})
					return 1, nil
				}
			}
			return 0, lowerUnsupportedError(e.At, "collection capacity needs a checked layout")
		}
		if op, raw := semantics.RawPointerOperation(e.Name); raw {
			return l.lowerRawMethod(e, op)
		}
		if e.Name == "core.pack_bits" {
			return l.lowerBitPack(e)
		}
		if op, ok := scalarIntrinsicOp(e.Name); ok {
			return l.lowerScalarIntrinsic(e, op)
		}
		if dynamic, method, ok := semantics.DynamicCall(e.Name, l.types); ok {
			return l.lowerDynamicCall(e, dynamic, method)
		}
		return l.lowerCallExpr(e)
	case *frontend.ClosureExpr:
		l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: l.closureSymbolName(e), Pos: e.At})
		return 1, nil
	case *frontend.UnaryExpr:
		if e.Op == frontend.TokenMinus {
			if literal, ok := e.X.(*frontend.NumberExpr); ok {
				if name, ok := semantics.MinimumIntegerLiteral(literal, l.types); ok {
					l.emitScalarLiteral(name, -literal.Literal.MagnitudeU64, e.At)
					return 1, nil
				}
			}
		}
		operandType, err := l.inferExprType(e.X)
		if err != nil {
			return 0, err
		}
		slots, err := l.lowerExpr(e.X)
		if err != nil {
			return 0, err
		}
		if slots != 1 {
			return 0, fmt.Errorf("%s: unary operand must use one slot", frontend.FormatPos(e.At))
		}
		rep := semantics.ScalarKind(operandType, l.types)
		switch e.Op {
		case frontend.TokenMinus:
			if rep.Float() || rep.Signed() && operandType != "i32" && operandType != "i64" {
				l.emit(ir.ScalarInstruction(ir.ScalarNeg, rep, scalar.Invalid, e.At))
				return 1, nil
			}
			kind := ir.IRNegI32
			if operandType == "i64" {
				kind = ir.IRNegI64
			}
			l.emit(ir.IRInstr{Kind: kind, Pos: e.At})
			return 1, nil
		case frontend.TokenBang:
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
			return 1, nil
		case frontend.TokenTilde:
			l.emit(ir.ScalarInstruction(ir.ScalarNot, rep, scalar.Invalid, e.At))
			return 1, nil
		default:
			return 0, lowerUnsupportedError(
				e.At,
				"unsupported unary operator '%s'",
				frontend.TokenName(e.Op),
			)
		}
	case *frontend.BinaryExpr:
		if slots, handled, err := l.lowerOwnedStringConcatV12(e); handled {
			return slots, err
		}
		if (e.Op == frontend.TokenEqEq || e.Op == frontend.TokenBangEq) && (isNoneExpr(
			e.Left,
		) || isNoneExpr(
			e.Right,
		)) {
			var value frontend.Expr
			if isNoneExpr(e.Left) {
				value = e.Right
			} else {
				value = e.Left
			}
			if err := l.lowerOptionalTag(value); err != nil {
				return 0, err
			}
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
			if e.Op == frontend.TokenEqEq {
				l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
			} else {
				l.emit(ir.IRInstr{Kind: ir.IRCmpNeI32, Pos: e.At})
			}
			return 1, nil
		}
		// Short-circuit &&
		if e.Op == frontend.TokenAmpAmp {
			resultLocal := l.allocScratchSlots(1)
			leftSlots, err := l.lowerExpr(e.Left)
			if err != nil {
				return 0, err
			}
			if leftSlots != 1 {
				return 0, fmt.Errorf("%s: && operand must be i32", frontend.FormatPos(e.At))
			}
			falseLabel := l.newLabel()
			endLabel := l.newLabel()
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: falseLabel, Pos: e.At})
			rightSlots, err := l.lowerExpr(e.Right)
			if err != nil {
				return 0, err
			}
			if rightSlots != 1 {
				return 0, fmt.Errorf("%s: && operand must be i32", frontend.FormatPos(e.At))
			}
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: falseLabel, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultLocal, Pos: e.At})
			return 1, nil
		}

		// Short-circuit ||
		if e.Op == frontend.TokenPipePipe {
			resultLocal := l.allocScratchSlots(1)
			leftSlots, err := l.lowerExpr(e.Left)
			if err != nil {
				return 0, err
			}
			if leftSlots != 1 {
				return 0, fmt.Errorf("%s: || operand must be i32", frontend.FormatPos(e.At))
			}
			tryRightLabel := l.newLabel()
			endLabel := l.newLabel()
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: tryRightLabel, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: tryRightLabel, Pos: e.At})
			rightSlots, err := l.lowerExpr(e.Right)
			if err != nil {
				return 0, err
			}
			if rightSlots != 1 {
				return 0, fmt.Errorf("%s: || operand must be i32", frontend.FormatPos(e.At))
			}
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultLocal, Pos: e.At})
			return 1, nil
		}

		leftType, err := l.inferExprType(e.Left)
		if err != nil {
			return 0, err
		}
		if info := l.types[leftType]; info != nil && info.Vector {
			return l.lowerVectorBinary(e, info)
		}
		if slots, handled, err := l.lowerIslandConstantRemainderV2(e, leftType); handled {
			return slots, err
		}
		leftSlots, err := l.lowerExpr(e.Left)
		if err != nil {
			return 0, err
		}
		rightSlots, err := l.lowerExpr(e.Right)
		if err != nil {
			return 0, err
		}
		if info := l.types[leftType]; info != nil && info.Kind == semantics.TypeActor &&
			(e.Op == frontend.TokenEqEq || e.Op == frontend.TokenBangEq) {
			return l.lowerActorIdentityComparison(e, leftSlots, rightSlots)
		}
		if leftSlots != 1 || rightSlots != 1 {
			return 0, fmt.Errorf("%s: binary operands must each use one slot", frontend.FormatPos(e.At))
		}
		if handled, err := l.lowerScalarInstruction(e, leftType); handled {
			return 1, err
		}
		kind, err := scalarBinaryIRKindV1(leftType, e.Op)
		if err != nil {
			return 0, lowerUnsupportedError(e.At, "%v", err)
		}
		l.emit(ir.IRInstr{Kind: kind, Pos: e.At})
		return 1, nil
	default:
		return 0, lowerUnsupportedError(expr.Pos(), "unsupported expression kind %T", expr)
	}
}

// Compare the whole reference. Matching its slot alone would confuse an
// expired incarnation or an actor on another node with the current actor.
func (l *lowerer) lowerActorIdentityComparison(
	e *frontend.BinaryExpr, leftSlots, rightSlots int,
) (int, error) {
	if leftSlots != l.actorRefSlots() || rightSlots != leftSlots {
		return 0, fmt.Errorf("%s: invalid actor reference layout", frontend.FormatPos(e.At))
	}
	base := l.allocScratchSlots(2 * leftSlots)
	for index := 2*leftSlots - 1; index >= 0; index-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + index, Pos: e.At})
	}
	for index := 0; index < leftSlots; index++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + index, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + leftSlots + index, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
		if index > 0 {
			l.emit(ir.IRInstr{Kind: ir.IRMulI32, Pos: e.At})
		}
	}
	if e.Op == frontend.TokenBangEq {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
	}
	return 1, nil
}

func (l *lowerer) lowerAwaitCallV1(call *frontend.CallExpr) (int, error) {
	if call == nil {
		return 0, fmt.Errorf("lower: async await call is nil")
	}
	start := len(l.instrs)
	slots, err := l.lowerExpr(call)
	if err != nil {
		return 0, err
	}
	callIndexes := make([]int, 0, 1)
	for index := start; index < len(l.instrs); index++ {
		if l.instrs[index].Kind == ir.IRCall && l.instrs[index].Pos == call.At {
			callIndexes = append(callIndexes, index)
		}
	}
	if len(callIndexes) == 0 {
		return 0, fmt.Errorf(
			"%s: async await emitted no callable suspend point",
			frontend.FormatPos(call.At),
		)
	}
	point := ir.IRAsyncSuspendPointV1{
		Schema:            ir.IRAsyncSuspendPointSchemaV1,
		ResumeOwnerSource: ir.IRAsyncResumeOwnerSourceV1,
	}
	if l.physicalOwnerTokenABI != nil &&
		l.physicalOwnerTokenABI.contract.RequiresMemDomain {
		point.ResumeReacquiresMemoryBinding = true
		point.MemoryProviderDigest = runtimeabi.MemoryRuntimeV2FullProviderDigest()
		point.CallerLogicalCallABIDigest =
			l.physicalOwnerTokenABI.contract.LogicalDigest
		point.CallerPhysicalCallABIDigest =
			l.physicalOwnerTokenABI.contract.PhysicalDigest
	}
	if err := l.canonicalRelease.bindAsyncFrameV1(&point, releaseSource(call.At)); err != nil {
		return 0, err
	}
	for _, callIndex := range callIndexes {
		l.instrs[callIndex].HasAsyncSuspendPoint = true
		l.instrs[callIndex].AsyncSuspendPoint = point
		l.instrs[callIndex].RequirementUses |= ir.IRRequirementTaskResultV1
	}
	return slots, nil
}

func (l *lowerer) closureSymbolName(closure *frontend.ClosureExpr) string {
	if closure == nil || closure.Name == "" {
		return ""
	}
	if _, ok := l.funcs[closure.Name]; ok {
		return closure.Name
	}
	if l.module != "" {
		qualified := l.module + "." + closure.Name
		if _, ok := l.funcs[qualified]; ok {
			return qualified
		}
	}
	return closure.Name
}

func scalarBinaryIRKindV1(typeName string, op frontend.TokenType) (ir.IRInstrKind, error) {
	if typeName == "i64" {
		switch op {
		case frontend.TokenPlus:
			return ir.IRAddI64, nil
		case frontend.TokenMinus:
			return ir.IRSubI64, nil
		case frontend.TokenStar:
			return ir.IRMulI64, nil
		case frontend.TokenSlash:
			return ir.IRDivI64, nil
		case frontend.TokenPercent:
			return ir.IRModI64, nil
		case frontend.TokenEqEq:
			return ir.IRCmpEqI64, nil
		case frontend.TokenBangEq:
			return ir.IRCmpNeI64, nil
		case frontend.TokenLess:
			return ir.IRCmpLtI64, nil
		case frontend.TokenLessEq:
			return ir.IRCmpLeI64, nil
		case frontend.TokenGreater:
			return ir.IRCmpGtI64, nil
		case frontend.TokenGreaterEq:
			return ir.IRCmpGeI64, nil
		}
	}
	if typeName == "u32" {
		switch op {
		case frontend.TokenPlus:
			return ir.IRAddU32, nil
		case frontend.TokenMinus:
			return ir.IRSubU32, nil
		case frontend.TokenStar:
			return ir.IRMulU32, nil
		case frontend.TokenSlash:
			return ir.IRDivU32, nil
		case frontend.TokenPercent:
			return ir.IRModU32, nil
		case frontend.TokenEqEq:
			return ir.IRCmpEqU32, nil
		case frontend.TokenBangEq:
			return ir.IRCmpNeU32, nil
		case frontend.TokenLess:
			return ir.IRCmpLtU32, nil
		case frontend.TokenLessEq:
			return ir.IRCmpLeU32, nil
		case frontend.TokenGreater:
			return ir.IRCmpGtU32, nil
		case frontend.TokenGreaterEq:
			return ir.IRCmpGeU32, nil
		}
	}
	switch op {
	case frontend.TokenPlus:
		return ir.IRAddI32, nil
	case frontend.TokenMinus:
		return ir.IRSubI32, nil
	case frontend.TokenStar:
		return ir.IRMulI32, nil
	case frontend.TokenSlash:
		return ir.IRDivI32, nil
	case frontend.TokenPercent:
		return ir.IRModI32, nil
	case frontend.TokenEqEq:
		return ir.IRCmpEqI32, nil
	case frontend.TokenBangEq:
		return ir.IRCmpNeI32, nil
	case frontend.TokenLess:
		return ir.IRCmpLtI32, nil
	case frontend.TokenLessEq:
		return ir.IRCmpLeI32, nil
	case frontend.TokenGreater:
		return ir.IRCmpGtI32, nil
	case frontend.TokenGreaterEq:
		return ir.IRCmpGeI32, nil
	default:
		return 0, fmt.Errorf(
			"unsupported binary operator '%s' for scalar operands",
			frontend.TokenName(op),
		)
	}
}

func (l *lowerer) lowerExprAs(expr frontend.Expr, expectedType string) (int, error) {
	if expectedType == "ptr" {
		if closure, ok := expr.(*frontend.ClosureExpr); ok {
			l.emit(
				ir.IRInstr{
					Kind: ir.IRSymAddr,
					Name: l.closureSymbolName(closure),
					Pos:  closure.At,
				},
			)
			return 1, nil
		}
	}
	if expectedType == "task.i32" {
		if actualType, err := l.inferExprType(expr); err == nil &&
			semantics.IsTypedTaskHandleTypeName(actualType) {
			return l.lowerTypedTaskPublicHandle(expr)
		}
	}
	expectedInfo, ok := l.types[expectedType]
	if !ok || expectedInfo.Kind != semantics.TypeOptional {
		return l.lowerExpr(expr)
	}
	actualType, err := l.inferExprType(expr)
	if err != nil {
		return 0, err
	}
	if actualType == expectedType {
		return l.lowerExpr(expr)
	}
	if actualType == "none" {
		l.emitStorageZeroTail(expectedInfo.ElemType, expectedInfo.SlotCount-1, expr.Pos())
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: expr.Pos()})
		return expectedInfo.SlotCount, nil
	}
	if !l.optionalPayloadSlotCompatible(expectedInfo.ElemType, actualType) {
		return l.lowerExpr(expr)
	}
	slots, err := l.lowerExprAs(expr, expectedInfo.ElemType)
	if err != nil {
		return 0, err
	}
	if slots != expectedInfo.SlotCount-1 {
		return 0, fmt.Errorf(
			"%s: optional payload slot mismatch",
			frontend.FormatPos(expr.Pos()),
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: expr.Pos()})
	return expectedInfo.SlotCount, nil
}

func (l *lowerer) optionalPayloadSlotCompatible(expected, actual string) bool {
	if expected == actual {
		return true
	}
	if semantics.TypedTaskHandleTypesCompatible(expected, actual) {
		return true
	}
	if lowerInt32LikeType(expected) && lowerInt32LikeType(actual) {
		return true
	}
	if expectedInfo, ok := l.types[expected]; ok &&
		expectedInfo.Kind == semantics.TypeOptional {
		return l.optionalPayloadSlotCompatible(expectedInfo.ElemType, actual)
	}
	return false
}

func (l *lowerer) lowerTypedTaskPublicHandle(expr frontend.Expr) (int, error) {
	slots, err := l.lowerExpr(expr)
	if err != nil {
		return 0, err
	}
	if slots == 2 {
		return slots, nil
	}
	if slots < 2 {
		return 0, fmt.Errorf(
			"%s: typed task handle slot mismatch",
			frontend.FormatPos(expr.Pos()),
		)
	}
	base := l.allocScratchSlots(slots)
	for slot := slots - 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: expr.Pos()})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base, Pos: expr.Pos()})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slots - 1, Pos: expr.Pos()})
	return 2, nil
}

func lowerInt32LikeType(typeName string) bool {
	return lowerexpressions.Int32LikeType(typeName)
}

func gSlotCount(typeName string, types map[string]*semantics.TypeInfo) int {
	return lowerexpressions.SlotCount(typeName, types)
}
