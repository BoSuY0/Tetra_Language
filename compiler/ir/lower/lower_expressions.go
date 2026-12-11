package lower

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	lowercallables "tetra_language/compiler/ir/lower/callables"
	lowerconstructors "tetra_language/compiler/ir/lower/constructors"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func lowerIndexStoreKind(
	elemType string,
	types map[string]*semantics.TypeInfo,
) (ir.IRInstrKind, bool) {
	return lowerconstructors.IndexStoreKind(elemType, types)
}

func (l *lowerer) inferExprType(expr frontend.Expr) (string, error) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		return semantics.IntegerLiteralType(e, l.types)
	case *frontend.FloatExpr:
		return semantics.FloatLiteralType(e), nil
	case *frontend.CharExpr:
		return "char", nil
	case *frontend.UnitExpr:
		return "void", nil
	case *frontend.BoolLitExpr:
		return "bool", nil
	case *frontend.NoneLitExpr:
		return "none", nil
	case *frontend.StringLitExpr:
		return "str", nil
	case *frontend.IdentExpr:
		info, ok := l.locals[e.Name]
		if !ok {
			if g, ok := l.globals[e.Name]; ok {
				return g.TypeName, nil
			}
			if field, ok := l.actorState[e.Name]; ok {
				return field.TypeName, nil
			}
			return "", fmt.Errorf("%s: unknown local '%s'", frontend.FormatPos(e.At), e.Name)
		}
		if info.ActorField {
			return info.TypeName, nil
		}
		return info.TypeName, nil
	case *frontend.FieldAccessExpr:
		if _, ok := semantics.ImportedI32Constant(e, l.locals, l.globals); ok {
			return "i32", nil
		}
		if e.EnumType != "" {
			return e.EnumType, nil
		}
		_, targetType, err := semantics.ResolveFieldAccessType(e, l.locals, l.globals, l.types)
		if err == nil {
			return targetType, nil
		}
		baseType, baseErr := l.inferExprType(e.Base)
		if baseErr != nil {
			return "", err
		}
		baseInfo := l.types[baseType]
		if baseInfo == nil {
			return "", err
		}
		field, ok := baseInfo.FieldMap[e.Field]
		if !ok {
			return "", err
		}
		return field.TypeName, nil
	case *frontend.IndexExpr:
		elem, err := l.indexElemType(e.Base)
		if err != nil {
			return "", err
		}
		return elem, nil
	case *frontend.StructLitExpr:
		return e.Type.Name, nil
	case *frontend.CallExpr:
		if semantics.IsSecretOperation(e.Name) {
			return e.ResolvedType, nil
		}
		if e.Name == "core.start_async" || e.Name == semantics.ScopedThreadStart ||
			semantics.IsFutureCombinator(e.Name) {
			return e.ResolvedType, nil
		}
		if operation, ok := l.cOperations[e]; ok {
			return operation.Result, nil
		}
		if _, ok := semantics.DeviceIntrinsic(e.Name); ok {
			return e.ResolvedType, nil
		}
		if e.Name == frontend.ArrayLiteralCall || e.Name == frontend.TupleLiteralCall ||
			e.Name == frontend.VectorLiteralCall {
			return e.ResolvedType, nil
		}
		if _, raw := semantics.RawPointerOperation(e.Name); raw ||
			e.Name == frontend.CastCall || frontend.IsLayoutQuery(e.Name) ||
			e.Name == semantics.CollectionCapacityLimitBuiltin {
			return e.ResolvedType, nil
		}
		if _, ok := scalarIntrinsicOp(e.Name); ok && len(e.Args) > 0 {
			return l.inferExprType(e.Args[0])
		}
		if e.Name == "core.pack_bits" {
			return l.inferExprType(e.Args[0])
		}
		if typeName, _, ok := l.resolveEnumCaseConstructor(e); ok {
			return typeName, nil
		}
		if tname, ok, err := l.inferStructConstructorCallType(e); ok {
			return tname, err
		}
		if fieldInfo, _, ok, err := l.functionFieldCallSource(e.Name, e.At); err != nil {
			return "", err
		} else if ok {
			return fieldInfo.FunctionReturnType, nil
		}
		if local, ok := l.locals[e.Name]; ok && local.FunctionTypeValue {
			return local.FunctionReturnType, nil
		}
		if global, ok := l.globals[e.Name]; ok && global.FunctionTypeValue {
			return global.FunctionReturnType, nil
		}
		e = lowerCallExprWithBuiltinAlias(e)
		if e.Name == "core.slice_prefix" && e.ResolvedType != "" {
			return e.ResolvedType, nil
		}
		if e.Name == "core.collection_new" {
			if e.ResolvedType != "" {
				return e.ResolvedType, nil
			}
			if len(e.TypeArgs) == 1 && e.TypeArgs[0].Name != "" {
				return "[]" + e.TypeArgs[0].Name, nil
			}
			return "", fmt.Errorf(
				"%s: collection_new expects one explicit element type",
				frontend.FormatPos(e.At),
			)
		}
		if e.Name == "core.recv_typed" {
			if len(e.TypeArgs) != 1 {
				return "", fmt.Errorf(
					"%s: recv_typed expects one explicit type argument",
					frontend.FormatPos(e.At),
				)
			}
			return e.TypeArgs[0].Name, nil
		}
		if e.Name == "core.send_typed" {
			return "i32", nil
		}
		if e.Name == "core.task_spawn_i32_typed" || e.Name == "core.task_spawn_group_i32_typed" {
			if len(e.TypeArgs) != 1 || e.TypeArgs[0].Name == "" {
				return "", fmt.Errorf(
					"%s: task_spawn_i32_typed missing resolved error type",
					frontend.FormatPos(e.At),
				)
			}
			return semantics.TypedTaskHandleTypeName(e.TypeArgs[0].Name, l.types), nil
		}
		if isTypedTaskJoinCall(e.Name) {
			return "i32", nil
		}
		sig, ok := l.funcs[e.Name]
		if !ok {
			return "", fmt.Errorf("%s: unknown function '%s'", frontend.FormatPos(e.At), e.Name)
		}
		return sig.ReturnType, nil
	case *frontend.ClosureExpr:
		return "ptr", nil
	case *frontend.TryExpr:
		call, ok := e.X.(*frontend.CallExpr)
		if !ok {
			if await, awaitOK := e.X.(*frontend.AwaitExpr); awaitOK {
				call, ok = await.X.(*frontend.CallExpr)
			}
		}
		if !ok {
			return "", fmt.Errorf("%s: try expects a throwing function call", frontend.FormatPos(e.At))
		}
		call = lowerCallExprWithBuiltinAlias(call)
		sig, ok := l.funcs[call.Name]
		if !ok {
			return "", fmt.Errorf("%s: unknown function '%s'", frontend.FormatPos(call.At), call.Name)
		}
		return sig.ReturnType, nil
	case *frontend.MatchExpr:
		return e.ResultType, nil
	case *frontend.CatchExpr:
		return e.ResultType, nil
	case *frontend.AwaitExpr:
		if result := l.futureWaitTypes[e]; result != "" {
			return result, nil
		}
		call, ok := e.X.(*frontend.CallExpr)
		if !ok {
			return "", fmt.Errorf("%s: await expects an async function call", frontend.FormatPos(e.At))
		}
		call = lowerCallExprWithBuiltinAlias(call)
		sig, ok := l.funcs[call.Name]
		if !ok {
			return "", fmt.Errorf("%s: unknown function '%s'", frontend.FormatPos(call.At), call.Name)
		}
		return sig.ReturnType, nil
	case *frontend.UnaryExpr:
		if e.Op == frontend.TokenBang {
			return "bool", nil
		}
		if literal, ok := e.X.(*frontend.NumberExpr); ok && e.Op == frontend.TokenMinus {
			if name, minimum := semantics.MinimumIntegerLiteral(literal, l.types); minimum {
				return name, nil
			}
		}
		return l.inferExprType(e.X)
	case *frontend.BinaryExpr:
		switch e.Op {
		case frontend.TokenEqEq, frontend.TokenBangEq,
			frontend.TokenLess, frontend.TokenLessEq,
			frontend.TokenGreater, frontend.TokenGreaterEq,
			frontend.TokenAmpAmp, frontend.TokenPipePipe:
			return "bool", nil
		default:
			return l.inferExprType(e.Left)
		}
	default:
		return "", lowerUnsupportedError(expr.Pos(), "unsupported expression kind %T", expr)
	}
}

func (l *lowerer) actorRefSlots() int {
	if info, ok := l.types["actor"]; ok && info != nil && info.SlotCount > 0 {
		return info.SlotCount
	}
	return runtimeabi.ActorHandleABI().RefSlots
}

func (l *lowerer) actorSystemReceiveRawSlots() int {
	if info, ok := l.types["actor.system_recv_raw"]; ok && info != nil &&
		info.SlotCount > 0 {
		return info.SlotCount
	}
	return l.actorRefSlots() + 7
}

func (l *lowerer) lowerActorSystemReceiveCall(
	e *frontend.CallExpr,
	mode int32,
	hasDeadline bool,
) (int, error) {
	wantArgs := 0
	if hasDeadline {
		wantArgs = 1
	}
	if len(e.Args) != wantArgs {
		return 0, fmt.Errorf(
			"%s: %s expects %d arguments",
			frontend.FormatPos(e.At),
			strings.TrimPrefix(e.Name, "core."),
			wantArgs,
		)
	}
	rawSlots := l.actorSystemReceiveRawSlots()
	base := l.allocScratchSlots(rawSlots)
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: mode, Pos: e.At})
	if hasDeadline {
		slots, err := l.lowerExprAs(e.Args[0], "i32")
		if err != nil {
			return 0, err
		}
		if slots != 1 {
			return 0, fmt.Errorf(
				"%s: actor_recv_system_until expects one deadline slot",
				frontend.FormatPos(e.Args[0].Pos()),
			)
		}
	} else {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
	}
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_actor_recv_system_begin",
			ArgSlots: 2,
			RetSlots: 1,
			Pos:      e.At,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: e.At})
	for slot := 0; slot < rawSlots-1; slot++ {
		physical := slot
		if l.actorRefSlots() == 2 && slot > 1 {
			physical--
			if slot == 2 {
				physical = runtimeabi.ActorSystemSubjectHighSlot
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(physical), Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_recv_system_slot",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 1 + slot, Pos: e.At})
	}
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     "__tetra_actor_recv_system_count",
			ArgSlots: 0,
			RetSlots: 1,
			Pos:      e.At,
		},
	)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: e.At})
	for slot := 0; slot < rawSlots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: e.At})
	}
	return rawSlots, nil
}

func (l *lowerer) lowerStructConstructorCall(
	e *frontend.CallExpr,
	functionFields map[string]semantics.FunctionFieldInfo,
) (int, bool, error) {
	if len(e.Args) == 0 || len(e.ArgLabels) != len(e.Args) {
		return 0, false, nil
	}
	for _, label := range e.ArgLabels {
		if label == "" {
			return 0, false, nil
		}
	}

	info, ok := l.types[e.Name]
	if !ok || info.Kind != semantics.TypeStruct {
		return 0, false, nil
	}
	if len(e.Args) != len(info.Fields) {
		return 0, true, fmt.Errorf(
			"%s: wrong field count for '%s'",
			frontend.FormatPos(e.At),
			e.Name,
		)
	}

	argByLabel := make(map[string]frontend.Expr, len(e.Args))
	for i, label := range e.ArgLabels {
		if _, exists := argByLabel[label]; exists {
			return 0, true, fmt.Errorf(
				"%s: duplicate field '%s'",
				frontend.FormatPos(e.Args[i].Pos()),
				label,
			)
		}
		argByLabel[label] = e.Args[i]
	}
	for label, expr := range argByLabel {
		if _, ok := info.FieldMap[label]; !ok {
			return 0, true, fmt.Errorf(
				"%s: unknown field '%s'",
				frontend.FormatPos(expr.Pos()),
				label,
			)
		}
	}

	total := 0
	for _, field := range info.Fields {
		expr, ok := argByLabel[field.Name]
		if !ok {
			return 0, true, fmt.Errorf(
				"%s: missing field '%s'",
				frontend.FormatPos(e.At),
				field.Name,
			)
		}
		slots := 0
		if field.FunctionTypeValue {
			if closure, ok := expr.(*frontend.ClosureExpr); ok {
				if fieldInfo, ok := functionFields[field.Name]; ok &&
					fieldInfo.FunctionHandleValue {
					slots = l.emitCallableHandleValue(
						fieldInfo.FunctionValue,
						fieldInfo.FunctionCaptures,
						closure.At,
					)
					l.emitZeroSlots(field.SlotCount-slots, closure.At)
					slots = field.SlotCount
				} else if envLocals := l.closureEnvLocalsUnbounded(
					closure.Captures,
				); len(
					envLocals,
				) > semantics.FnPtrEnvSlotCount {
					slots = l.emitCallableHandleValue(l.closureSymbolName(closure), closure.Captures, closure.At)
					l.emitZeroSlots(field.SlotCount-slots, closure.At)
					slots = field.SlotCount
				} else {
					slots = l.emitFunctionSymbolValue(
						l.closureSymbolName(closure),
						l.closureEnvLocals(closure.Captures),
						closure.At,
					)
				}
			} else if id, ok := expr.(*frontend.IdentExpr); ok {
				if source, ok := l.locals[id.Name]; ok &&
					!source.FunctionTypeValue &&
					source.FunctionValue !=
						"" {
					slots = l.emitFunctionSymbolValue(
						source.FunctionValue,
						l.capturedClosureEnvLocals(source),
						expr.Pos(),
					)
				}
			} else if call, ok := expr.(*frontend.CallExpr); ok {
				if fieldInfo, ok := functionFields[field.Name]; ok && fieldInfo.FunctionHandleValue {
					var err error
					slots, err = l.lowerExpr(call)
					if err != nil {
						return 0, true, err
					}
					if slots < field.SlotCount {
						l.emitZeroSlots(field.SlotCount-slots, call.Pos())
						slots = field.SlotCount
					}
				}
			} else if copied, ok, err := l.emitFunctionFieldValueFromExpr(expr); err != nil {
				return 0, true, err
			} else if ok {
				slots = copied
			} else if target, ok := functionFieldTargetFromExpr(expr, l.locals); ok {
				slots = l.emitFunctionSymbolValue(target, nil, expr.Pos())
			} else if target, ok := functionTypedGlobalFieldTargetFromExpr(expr, l.globals); ok {
				slots = l.emitFunctionSymbolValue(target, nil, expr.Pos())
			} else if target, ok := importedFunctionTargetFromExpr(expr, l.imports, l.funcs); ok {
				slots = l.emitFunctionSymbolValue(target, nil, expr.Pos())
			}
		}
		if slots == 0 {
			var err error
			if field.FunctionTypeValue {
				slots, err = l.lowerExprAs(expr, field.TypeName)
			} else {
				slots, err = l.lowerExprAs(expr, field.TypeName)
			}
			if err != nil {
				return 0, true, err
			}
		}
		if slots != field.SlotCount {
			return 0, true, fmt.Errorf(
				"%s: slot mismatch for field '%s'",
				frontend.FormatPos(expr.Pos()),
				field.Name,
			)
		}
		total += slots
	}
	return total, true, nil
}

func (l *lowerer) emitFunctionFieldValueFromExpr(
	expr frontend.Expr,
) (int, bool, error) {
	name := functionTypedFieldNameFromExpr(expr)
	if name == "" {
		return 0, false, nil
	}
	_, base, ok, err := l.functionFieldCallSource(name, expr.Pos())
	if err != nil || !ok {
		return 0, ok, err
	}
	for slot := 0; slot < semantics.FnPtrSlotCount; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: expr.Pos()})
	}
	return semantics.FnPtrSlotCount, true, nil
}

func (l *lowerer) lowerStructLiteralExpr(
	e *frontend.StructLitExpr,
	functionFields map[string]semantics.FunctionFieldInfo,
) (int, error) {
	info, ok := l.types[e.Type.Name]
	if !ok {
		return 0, fmt.Errorf(
			"%s: unknown type '%s'",
			frontend.FormatPos(e.At),
			e.Type.Name,
		)
	}
	if info.Kind == semantics.TypeUnion {
		return l.lowerUnionLiteral(e, info)
	}
	fieldMap := make(map[string]frontend.Expr, len(e.Fields))
	for _, field := range e.Fields {
		fieldMap[field.Name] = field.Value
	}
	total := 0
	for _, field := range info.Fields {
		expr, ok := fieldMap[field.Name]
		if !ok {
			return 0, fmt.Errorf(
				"%s: missing field '%s'",
				frontend.FormatPos(e.At),
				field.Name,
			)
		}
		slots := 0
		if field.FunctionTypeValue {
			if closure, ok := expr.(*frontend.ClosureExpr); ok {
				if fieldInfo, ok := functionFields[field.Name]; ok &&
					fieldInfo.FunctionHandleValue {
					slots = l.emitCallableHandleValue(
						fieldInfo.FunctionValue,
						fieldInfo.FunctionCaptures,
						closure.At,
					)
					l.emitZeroSlots(field.SlotCount-slots, closure.At)
					slots = field.SlotCount
				} else if envLocals := l.closureEnvLocalsUnbounded(
					closure.Captures,
				); len(
					envLocals,
				) > semantics.FnPtrEnvSlotCount {
					slots = l.emitCallableHandleValue(l.closureSymbolName(closure), closure.Captures, closure.At)
					l.emitZeroSlots(field.SlotCount-slots, closure.At)
					slots = field.SlotCount
				} else {
					slots = l.emitFunctionSymbolValue(
						l.closureSymbolName(closure),
						l.closureEnvLocals(closure.Captures),
						closure.At,
					)
				}
			} else if id, ok := expr.(*frontend.IdentExpr); ok {
				if source, ok := l.locals[id.Name]; ok && source.FunctionTypeValue {
					for slot := 0; slot < source.SlotCount; slot++ {
						l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: source.Base + slot, Pos: expr.Pos()})
					}
					slots = source.SlotCount
				} else if source, ok := l.locals[id.Name]; ok &&
					!source.FunctionTypeValue &&
					source.FunctionValue !=
						"" {
					slots = l.emitFunctionSymbolValue(
						source.FunctionValue,
						l.capturedClosureEnvLocals(source),
						expr.Pos(),
					)
				} else if _, ok := l.funcs[id.Name]; ok {
					slots = l.emitFunctionSymbolValue(id.Name, nil, expr.Pos())
				}
			} else if call, ok := expr.(*frontend.CallExpr); ok {
				if fieldInfo, ok := functionFields[field.Name]; ok && fieldInfo.FunctionHandleValue {
					var err error
					slots, err = l.lowerExpr(call)
					if err != nil {
						return 0, err
					}
					if slots < field.SlotCount {
						l.emitZeroSlots(field.SlotCount-slots, call.Pos())
						slots = field.SlotCount
					}
				}
			} else if copied, ok, err := l.emitFunctionFieldValueFromExpr(expr); err != nil {
				return 0, err
			} else if ok {
				slots = copied
			} else if target, ok := functionFieldTargetFromExpr(expr, l.locals); ok {
				slots = l.emitFunctionSymbolValue(target, nil, expr.Pos())
			} else if target, ok := functionTypedGlobalFieldTargetFromExpr(expr, l.globals); ok {
				slots = l.emitFunctionSymbolValue(target, nil, expr.Pos())
			} else if target, ok := importedFunctionTargetFromExpr(expr, l.imports, l.funcs); ok {
				slots = l.emitFunctionSymbolValue(target, nil, expr.Pos())
			}
		}
		if slots == 0 {
			var err error
			if field.FunctionTypeValue {
				slots, err = l.lowerExprAs(expr, field.TypeName)
			} else {
				slots, err = l.lowerExprAs(expr, field.TypeName)
			}
			if err != nil {
				return 0, err
			}
		}
		if slots != field.SlotCount {
			return 0, fmt.Errorf(
				"%s: slot mismatch for field '%s'",
				frontend.FormatPos(e.At),
				field.Name,
			)
		}
		total += slots
	}
	return total, nil
}

func (l *lowerer) lowerPartialOwnedStructExitExpr(
	expr frontend.Expr,
	expectedType string,
) (int, int, bool, error) {
	if !l.ownedAllocDropLowering || !exprContainsTryExpr(expr) {
		return 0, -1, false, nil
	}
	lit, ok := expr.(*frontend.StructLitExpr)
	if !ok || lit == nil {
		return 0, -1, false, nil
	}
	cleanup, ownedSlot, hasOwnedField := l.ownedAllocCleanupForStructLiteralField(
		lit,
		expectedType,
	)
	if !hasOwnedField || ownedSlot < 0 {
		return 0, -1, false, nil
	}
	info, ok := l.types[expectedType]
	if !ok || info == nil || info.Kind != semantics.TypeStruct || info.SlotCount <= 0 {
		return 0, -1, false, nil
	}
	for _, field := range info.Fields {
		if field.FunctionTypeValue {
			return 0, -1, false, nil
		}
	}

	fieldMap := make(map[string]frontend.Expr, len(lit.Fields))
	for _, field := range lit.Fields {
		fieldMap[field.Name] = field.Value
	}

	base := l.allocScratchSlots(info.SlotCount)
	returnedOwnedLocal := -1
	registeredScratchCleanup := false
	for _, field := range info.Fields {
		value, ok := fieldMap[field.Name]
		if !ok {
			return 0, -1, true, fmt.Errorf(
				"%s: missing field '%s'",
				frontend.FormatPos(lit.At),
				field.Name,
			)
		}
		slots := 0
		fieldOwnedLocal := -1
		if exprContainsTryExpr(value) {
			nestedSlots, nestedOwnedLocal, handled, err := l.lowerPartialOwnedExitExpr(
				value,
				field.TypeName,
			)
			if err != nil {
				return 0, -1, true, err
			}
			if handled {
				slots = nestedSlots
				fieldOwnedLocal = nestedOwnedLocal
			}
		}
		if slots == 0 {
			var err error
			slots, err = l.lowerExprAs(value, field.TypeName)
			if err != nil {
				return 0, -1, true, err
			}
		}
		if slots != field.SlotCount {
			return 0, -1, true, fmt.Errorf(
				"%s: slot mismatch for field '%s'",
				frontend.FormatPos(lit.At),
				field.Name,
			)
		}
		for slot := field.SlotCount - 1; slot >= 0; slot-- {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: base + field.Offset + slot,
					Pos:   value.Pos(),
				},
			)
		}
		if ownedSlot < field.Offset || ownedSlot >= field.Offset+field.SlotCount {
			continue
		}
		if fieldOwnedLocal >= 0 {
			returnedOwnedLocal = fieldOwnedLocal
			continue
		}
		if cleanup.local >= 0 {
			returnedOwnedLocal = cleanup.local
			continue
		}
		if registeredScratchCleanup {
			continue
		}
		returnedOwnedLocal = base + ownedSlot
		cleanup.local = returnedOwnedLocal
		cleanup.scopeDepth = l.ownedLocalScopeDepthForLocal(returnedOwnedLocal)
		l.ownedAllocCleanups = append(l.ownedAllocCleanups, cleanup)
		registeredScratchCleanup = true
	}

	for slot := 0; slot < info.SlotCount; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: lit.At})
	}
	return info.SlotCount, returnedOwnedLocal, true, nil
}

func (l *lowerer) lowerPartialOwnedEnumExitExpr(
	expr frontend.Expr,
	expectedType string,
) (int, int, bool, error) {
	if !l.ownedAllocDropLowering || !exprContainsTryExpr(expr) {
		return 0, -1, false, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return 0, -1, false, nil
	}
	typeName, caseInfo, ok := enumCaseConstructorInfo(call, expectedType, l.types)
	if !ok || typeName != expectedType {
		return 0, -1, false, nil
	}
	cleanup, ownedSlot, hasOwnedPayload := l.ownedAllocCleanupForEnumConstructorPayload(
		call,
		expectedType,
	)
	if !hasOwnedPayload || ownedSlot < 0 {
		return 0, -1, false, nil
	}
	info, ok := l.types[expectedType]
	if !ok || info == nil || info.Kind != semantics.TypeEnum || info.SlotCount <= 0 {
		return 0, -1, false, nil
	}
	for _, isFunctionPayload := range caseInfo.PayloadFunctionTypes {
		if isFunctionPayload {
			return 0, -1, false, nil
		}
	}
	if len(call.Args) != len(caseInfo.PayloadTypes) {
		return 0, -1, true, fmt.Errorf(
			"%s: enum case '%s.%s' expects %d payload argument(s), got %d",
			frontend.FormatPos(call.At),
			expectedType,
			caseInfo.Name,
			len(caseInfo.PayloadTypes),
			len(call.Args),
		)
	}

	base := l.allocScratchSlots(info.SlotCount)
	returnedOwnedLocal := -1
	registeredScratchCleanup := false

	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: caseInfo.Ordinal, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: call.At})

	payloadOffset := 1
	for i, arg := range call.Args {
		if i >= len(caseInfo.PayloadSlots) {
			return 0, -1, true, fmt.Errorf(
				"%s: enum case '%s.%s' payload %d layout missing",
				frontend.FormatPos(arg.Pos()),
				expectedType,
				caseInfo.Name,
				i+1,
			)
		}
		payloadType := caseInfo.PayloadTypes[i]
		payloadSlots := caseInfo.PayloadSlots[i]
		slots := 0
		payloadOwnedLocal := -1
		if exprContainsTryExpr(arg) {
			nestedSlots, nestedOwnedLocal, handled, err := l.lowerPartialOwnedExitExpr(
				arg,
				payloadType,
			)
			if err != nil {
				return 0, -1, true, err
			}
			if handled {
				slots = nestedSlots
				payloadOwnedLocal = nestedOwnedLocal
			}
		}
		if slots == 0 {
			var err error
			slots, err = l.lowerExprAs(arg, payloadType)
			if err != nil {
				return 0, -1, true, err
			}
		}
		if slots != payloadSlots {
			return 0, -1, true, fmt.Errorf(
				"%s: enum case '%s.%s' payload %d slot mismatch",
				frontend.FormatPos(arg.Pos()),
				expectedType,
				caseInfo.Name,
				i+1,
			)
		}
		for slot := payloadSlots - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{
				Kind:  ir.IRStoreLocal,
				Local: base + payloadOffset + slot,
				Pos:   arg.Pos(),
			})
		}
		if ownedSlot >= payloadOffset && ownedSlot < payloadOffset+payloadSlots {
			if payloadOwnedLocal >= 0 {
				returnedOwnedLocal = payloadOwnedLocal
			} else if cleanup.local >= 0 {
				returnedOwnedLocal = cleanup.local
			} else if !registeredScratchCleanup {
				returnedOwnedLocal = base + ownedSlot
				cleanup.local = returnedOwnedLocal
				cleanup.scopeDepth = l.ownedLocalScopeDepthForLocal(returnedOwnedLocal)
				l.ownedAllocCleanups = append(l.ownedAllocCleanups, cleanup)
				registeredScratchCleanup = true
			}
		}
		payloadOffset += payloadSlots
	}
	padding := info.SlotCount - payloadOffset
	if padding < 0 {
		return 0, -1, true, fmt.Errorf(
			"%s: enum case '%s.%s' payload layout exceeds enum layout",
			frontend.FormatPos(call.At),
			expectedType,
			caseInfo.Name,
		)
	}
	for slot := 0; slot < padding; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
		l.emit(
			ir.IRInstr{
				Kind:  ir.IRStoreLocal,
				Local: base + payloadOffset + slot,
				Pos:   call.At,
			},
		)
	}

	for slot := 0; slot < info.SlotCount; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: call.At})
	}
	return info.SlotCount, returnedOwnedLocal, true, nil
}

func (l *lowerer) lowerPartialOwnedExitExpr(
	expr frontend.Expr,
	expectedType string,
) (int, int, bool, error) {
	l.lowerThrowingOwnedErrorScalarThrowV14(expr, expectedType)
	slots, ownedLocal, handled, err := l.lowerPartialOwnedStructExitExpr(
		expr,
		expectedType,
	)
	if err != nil || handled {
		return slots, ownedLocal, handled, err
	}
	return l.lowerPartialOwnedEnumExitExpr(expr, expectedType)
}

func (l *lowerer) lowerEnumCaseConstructorCall(
	e *frontend.CallExpr,
	enumPayloadFunctions map[string]semantics.FunctionFieldInfo,
) (int, bool, error) {
	typeName, caseInfo, ok := l.resolveEnumCaseConstructor(e)
	if !ok {
		return 0, false, nil
	}
	info, ok := l.types[typeName]
	if !ok || info.Kind != semantics.TypeEnum {
		return 0, true, fmt.Errorf(
			"%s: unknown enum type '%s'",
			frontend.FormatPos(e.At),
			typeName,
		)
	}
	if len(e.Args) != len(caseInfo.PayloadTypes) {
		return 0, true, fmt.Errorf(
			"%s: enum case '%s.%s' expects %d payload argument(s), got %d",
			frontend.FormatPos(e.At),
			typeName,
			caseInfo.Name,
			len(caseInfo.PayloadTypes),
			len(e.Args),
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: caseInfo.Ordinal, Pos: e.At})
	payloadSlots := 0
	for i, arg := range e.Args {
		slots := 0
		if i < len(caseInfo.PayloadFunctionTypes) && caseInfo.PayloadFunctionTypes[i] {
			if closure, ok := arg.(*frontend.ClosureExpr); ok {
				if payloadInfo, ok := enumPayloadFunctions[enumPayloadTargetKey(caseInfo.Ordinal, i)]; ok &&
					payloadInfo.FunctionHandleValue {
					slots = l.emitCallableHandleValue(
						payloadInfo.FunctionValue,
						payloadInfo.FunctionCaptures,
						closure.At,
					)
					l.emitZeroSlots(caseInfo.PayloadSlots[i]-slots, closure.At)
					slots = caseInfo.PayloadSlots[i]
				} else if envLocals := l.closureEnvLocalsUnbounded(
					closure.Captures,
				); len(
					envLocals,
				) > semantics.FnPtrEnvSlotCount {
					slots = l.emitCallableHandleValue(l.closureSymbolName(closure), closure.Captures, closure.At)
					l.emitZeroSlots(caseInfo.PayloadSlots[i]-slots, closure.At)
					slots = caseInfo.PayloadSlots[i]
				} else {
					slots = l.emitFunctionSymbolValue(
						l.closureSymbolName(closure),
						l.closureEnvLocals(closure.Captures),
						closure.At,
					)
				}
			} else if id, ok := arg.(*frontend.IdentExpr); ok {
				if source, ok := l.locals[id.Name]; ok &&
					!source.FunctionTypeValue &&
					source.FunctionValue !=
						"" {
					slots = l.emitFunctionSymbolValue(
						source.FunctionValue,
						l.capturedClosureEnvLocals(source),
						arg.Pos(),
					)
				}
			} else if call, ok := arg.(*frontend.CallExpr); ok {
				if payloadInfo, ok := enumPayloadFunctions[enumPayloadTargetKey(
					caseInfo.Ordinal,
					i,
				)]; ok && payloadInfo.FunctionHandleValue {
					var err error
					slots, err = l.lowerExpr(call)
					if err != nil {
						return 0, true, err
					}
					if slots < caseInfo.PayloadSlots[i] {
						l.emitZeroSlots(caseInfo.PayloadSlots[i]-slots, call.Pos())
						slots = caseInfo.PayloadSlots[i]
					}
				}
			} else if copied, ok, err := l.emitFunctionFieldValueFromExpr(arg); err != nil {
				return 0, true, err
			} else if ok {
				slots = copied
			} else if target, ok := functionFieldTargetFromExpr(arg, l.locals); ok {
				slots = l.emitFunctionSymbolValue(target, nil, arg.Pos())
			} else if target, ok := functionTypedGlobalFieldTargetFromExpr(arg, l.globals); ok {
				slots = l.emitFunctionSymbolValue(target, nil, arg.Pos())
			} else if target, ok := importedFunctionTargetFromExpr(arg, l.imports, l.funcs); ok {
				slots = l.emitFunctionSymbolValue(target, nil, arg.Pos())
			}
		}
		if slots == 0 {
			var err error
			if i < len(caseInfo.PayloadFunctionTypes) &&
				caseInfo.PayloadFunctionTypes[i] {
				slots, err = l.lowerExprAs(arg, caseInfo.PayloadTypes[i])
			} else {
				slots, err = l.lowerExprAs(arg, caseInfo.PayloadTypes[i])
			}
			if err != nil {
				return 0, true, err
			}
		}
		want := caseInfo.PayloadSlots[i]
		if slots != want {
			return 0, true, fmt.Errorf(
				"%s: enum case '%s.%s' payload %d slot mismatch",
				frontend.FormatPos(arg.Pos()),
				typeName,
				caseInfo.Name,
				i+1,
			)
		}
		l.fitSumPayload(typeName, caseInfo.PayloadTypes[i], 1+payloadSlots, slots, arg.Pos())
		payloadSlots += slots
	}
	padding := info.SlotCount - 1 - payloadSlots
	if padding < 0 {
		return 0, true, fmt.Errorf(
			"%s: enum case '%s.%s' payload layout exceeds enum layout",
			frontend.FormatPos(e.At),
			typeName,
			caseInfo.Name,
		)
	}
	l.emitStorageZeroTail(typeName, padding, e.At)
	return info.SlotCount, true, nil
}

func (l *lowerer) resolveEnumCaseConstructor(
	e *frontend.CallExpr,
) (string, semantics.EnumCaseInfo, bool) {
	if e.ResolvedType != "" {
		parts := strings.Split(e.Name, ".")
		if len(parts) >= 2 {
			caseName := parts[len(parts)-1]
			if info, ok := l.types[e.ResolvedType]; ok &&
				info.Kind == semantics.TypeEnum {
				if caseInfo, ok := info.CaseMap[caseName]; ok {
					return e.ResolvedType, caseInfo, true
				}
			}
		}
	}
	parts := strings.Split(e.Name, ".")
	if len(parts) < 2 {
		return "", semantics.EnumCaseInfo{}, false
	}
	typeName := strings.Join(parts[:len(parts)-1], ".")
	caseName := parts[len(parts)-1]
	info, ok := l.types[typeName]
	if !ok || info.Kind != semantics.TypeEnum {
		if altName, altInfo, found := findUniqueEnumByShortNameInLower(typeName, l.types); found {
			typeName = altName
			info = altInfo
		} else {
			return "", semantics.EnumCaseInfo{}, false
		}
	}
	caseInfo, ok := info.CaseMap[caseName]
	if !ok {
		return "", semantics.EnumCaseInfo{}, false
	}
	return typeName, caseInfo, true
}

func findUniqueEnumByShortNameInLower(
	shortName string,
	types map[string]*semantics.TypeInfo,
) (string, *semantics.TypeInfo, bool) {
	return lowercallables.FindUniqueEnumByShortName(shortName, types)
}

func (l *lowerer) inferStructConstructorCallType(
	e *frontend.CallExpr,
) (string, bool, error) {
	if len(e.Args) == 0 || len(e.ArgLabels) != len(e.Args) {
		return "", false, nil
	}
	for _, label := range e.ArgLabels {
		if label == "" {
			return "", false, nil
		}
	}
	info, ok := l.types[e.Name]
	if !ok || info.Kind != semantics.TypeStruct {
		return "", false, nil
	}
	return e.Name, true, nil
}
