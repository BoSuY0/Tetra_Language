package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
)

func checkTypedActorBuiltin(
	e *frontend.CallExpr,
	resolved string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, int, error) {
	if err := effects.requireAll(e.At, []string{"actors"}); err != nil {
		return "", regionNone, err
	}
	switch resolved {
	case "core.send_typed":
		if len(e.TypeArgs) != 0 {
			return "", regionNone, fmt.Errorf(
				"%s: send_typed does not accept explicit type arguments",
				frontend.FormatPos(e.At),
			)
		}
		if len(e.Args) != 2 {
			return "", regionNone, fmt.Errorf(
				"%s: send_typed expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		targetType, _, err := checkExprWithEffects(
			e.Args[0],
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return "", regionNone, err
		}
		if targetType != "actor" {
			return "", regionNone, fmt.Errorf(
				"%s: type mismatch for 'core.send_typed' arg 1",
				frontend.FormatPos(e.Args[0].Pos()),
			)
		}
		msgType, _, err := checkExprWithEffects(
			e.Args[1],
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return "", regionNone, err
		}
		info, ok := types[msgType]
		if !ok || info.Kind != TypeEnum {
			return "", regionNone, fmt.Errorf(
				"%s: send_typed expects an enum message",
				frontend.FormatPos(e.Args[1].Pos()),
			)
		}
		if err := rejectAggregateCollectionConsumerV1(
			e.Args[1], msgType, "core.send_typed payload", types, module, state,
		); err != nil {
			return "", regionNone, err
		}
		if err := validateTypedActorMessageType(msgType, types, map[string]bool{}); err != nil {
			return "", regionNone, fmt.Errorf(
				"%s: %v",
				frontend.FormatPos(e.Args[1].Pos()),
				err,
			)
		}
		ownedClaimsV2, ownedPayloadV2, err := checkSendTypedOwnedPayloadV2(
			e, msgType, funcs, types, module, imports, state,
		)
		if err != nil {
			return "", regionNone, err
		}
		transferOwners := actorTransferOwnerPayloads(
			e.Args[1],
			msgType,
			types,
			module,
			imports,
		)
		if err := validateSendTypedPayloadBoundaryV2(
			e.Args[1],
			msgType,
			types,
			module,
			imports,
			state,
			transferOwners,
			ownedPayloadV2,
		); err != nil {
			return "", regionNone, err
		}
		if err := checkBorrowedEscape(
			e.Args[1],
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
			func(borrowedName string) error {
				return ownershipDiagnosticf(e.Args[1].Pos(), (("cannot send borrowed view across actor " +
					"boundary; use .copy()") +
					" (borrowed value derived from '%s' cannot cross actor " +
					"boundary without copy)"), borrowedName)
			},
		); err != nil {
			return "", regionNone, err
		}
		if err := consumeSendTypedPayloadBoundaryV2(
			e,
			msgType,
			locals,
			types,
			module,
			imports,
			state,
			ownedClaimsV2,
			ownedPayloadV2,
			analysis,
		); err != nil {
			return "", regionNone, err
		}
		e.Name = resolved
		return "i32", regionNone, nil
	case "core.recv_typed":
		if len(e.Args) != 0 {
			return "", regionNone, fmt.Errorf(
				"%s: recv_typed expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		if len(e.TypeArgs) != 1 {
			return "", regionNone, fmt.Errorf(
				"%s: recv_typed expects one explicit type argument",
				frontend.FormatPos(e.At),
			)
		}
		typeName, err := resolveTypeName(&e.TypeArgs[0], module, imports)
		if err != nil {
			return "", regionNone, err
		}
		e.TypeArgs[0].Name = typeName
		info, ok := types[typeName]
		if !ok || info.Kind != TypeEnum {
			return "", regionNone, fmt.Errorf(
				"%s: recv_typed expects an enum type argument",
				frontend.FormatPos(e.TypeArgs[0].At),
			)
		}
		if err := validateTypedActorMessageType(typeName, types, map[string]bool{}); err != nil {
			return "", regionNone, fmt.Errorf(
				"%s: %v",
				frontend.FormatPos(e.TypeArgs[0].At),
				err,
			)
		}
		if err := checkSendTypedOwnedReceiveV2(e, typeName, types, module, state, analysis); err != nil {
			return "", regionNone, err
		}
		e.Name = resolved
		return typeName, regionNone, nil
	default:
		return "", regionNone, fmt.Errorf(
			"%s: unknown typed actor builtin '%s'",
			frontend.FormatPos(e.At),
			resolved,
		)
	}
}

func checkTypedTaskBuiltin(
	e *frontend.CallExpr,
	resolved string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, int, error) {
	if err := effects.requireAll(e.At, []string{"runtime"}); err != nil {
		return "", regionNone, err
	}
	if len(e.TypeArgs) != 1 {
		return "", regionNone, fmt.Errorf(
			"%s: %s expects one explicit error type argument",
			frontend.FormatPos(e.At),
			resolved,
		)
	}
	errorType, err := resolveTypeName(&e.TypeArgs[0], module, imports)
	if err != nil {
		return "", regionNone, err
	}
	e.TypeArgs[0].Name = errorType
	if err := validateTypedTaskErrorType(errorType, types, e.TypeArgs[0].At); err != nil {
		return "", regionNone, err
	}
	handleType, handleInfo, err := EnsureTypedTaskHandleType(errorType, types)
	if err != nil {
		return "", regionNone, fmt.Errorf(
			"%s: %v",
			frontend.FormatPos(e.TypeArgs[0].At),
			err,
		)
	}

	switch resolved {
	case "core.task_spawn_i32_typed", "core.task_spawn_group_i32_typed":
		if resolved == "core.task_spawn_i32_typed" && len(e.Args) != 1 {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32_typed expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		if resolved == "core.task_spawn_group_i32_typed" && len(e.Args) != 2 {
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_group_i32_typed expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		workerArg := 0
		if resolved == "core.task_spawn_group_i32_typed" {
			groupType, _, err := checkExprWithEffects(
				e.Args[0],
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
			)
			if err != nil {
				return "", regionNone, err
			}
			if groupType != "task.group" {
				return "", regionNone, fmt.Errorf(
					"%s: type mismatch for 'core.task_spawn_group_i32_typed' arg 1",
					frontend.FormatPos(e.Args[0].Pos()),
				)
			}
			if err := checkResourceCallArg(
				resolved,
				"task.group",
				e.Args[0],
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return "", regionNone, err
			}
			workerArg = 1
		}
		lit, ok := e.Args[workerArg].(*frontend.StringLitExpr)
		if !ok {
			if resolved == "core.task_spawn_group_i32_typed" {
				return "", regionNone, fmt.Errorf(
					"%s: task_spawn_group_i32_typed expects a string literal worker name",
					frontend.FormatPos(e.At),
				)
			}
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32_typed expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		raw := string(lit.Value)
		if raw == "" {
			if resolved == "core.task_spawn_group_i32_typed" {
				return "", regionNone, fmt.Errorf(
					"%s: task_spawn_group_i32_typed expects a non-empty name",
					frontend.FormatPos(e.At),
				)
			}
			return "", regionNone, fmt.Errorf(
				"%s: task_spawn_i32_typed expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		target, err := resolveKnownCallName(raw, funcs, module, imports, e.At)
		if err != nil {
			return "", regionNone, err
		}
		if strings.HasPrefix(target, "core.") {
			return "", regionNone, fmt.Errorf(
				"%s: %s target must be a user function, got '%s'",
				frontend.FormatPos(e.At),
				taskTypedSpawnName(resolved),
				target,
			)
		}
		targetSig, ok := funcs[target]
		if !ok {
			return "", regionNone, fmt.Errorf(
				"%s: unknown function '%s'",
				frontend.FormatPos(e.At),
				target,
			)
		}
		if err := checkTaskOwnedResultSuccessorV2(e, targetSig, state); err != nil {
			return "", regionNone, err
		}
		if len(targetSig.ParamTypes) != 0 || targetSig.ReturnType != "i32" {
			if handleInfo.SlotCount > 4 {
				return "", regionNone, fmt.Errorf(
					"%s: %s target must have shape func %s() -> i32",
					frontend.FormatPos(e.At),
					taskTypedSpawnName(resolved),
					target,
				)
			}
			return "", regionNone, fmt.Errorf(
				"%s: %s target must have shape func %s() -> i32 throws %s",
				frontend.FormatPos(e.At),
				taskTypedSpawnName(resolved),
				target,
				displayTypeName(errorType, module),
			)
		}
		if targetSig.Async {
			return "", regionNone, fmt.Errorf(
				"%s: %s target must be synchronous",
				frontend.FormatPos(e.At),
				taskTypedSpawnName(resolved),
			)
		}
		if handleInfo.SlotCount > 4 {
			if targetSig.ThrowsType != "" && targetSig.ThrowsType != errorType {
				return "", regionNone, fmt.Errorf(
					"%s: %s target must throw '%s' (or be non-throwing in staged mode)",
					frontend.FormatPos(e.At),
					taskTypedSpawnName(resolved),
					displayTypeName(errorType, module),
				)
			}
		} else if targetSig.ThrowsType != errorType {
			return "", regionNone, fmt.Errorf(
				"%s: %s target must throw '%s'",
				frontend.FormatPos(e.At),
				taskTypedSpawnName(resolved),
				displayTypeName(errorType, module),
			)
		}
		if targetSig.TouchesMutableGlobals {
			return "", regionNone, fmt.Errorf(
				"%s: %s target '%s' touches mutable global state and cannot cross task boundary",
				frontend.FormatPos(e.At),
				taskTypedSpawnName(resolved),
				target,
			)
		}
		if blocked := actorTaskWorkerBoundaryEffect(targetSig); blocked != "" {
			return "", regionNone, fmt.Errorf(
				"%s: %s target '%s' uses effect '%s' and cannot cross task boundary",
				frontend.FormatPos(e.At),
				taskTypedSpawnName(resolved),
				target,
				blocked,
			)
		}
		if !funcSigActorTaskTransferSafe(targetSig, types) {
			return "", regionNone, fmt.Errorf(
				"%s: %s target '%s' is not sendable across task boundary",
				frontend.FormatPos(e.At),
				taskTypedSpawnName(resolved),
				target,
			)
		}
		lit.Value = []byte(target)
		e.Name = resolved
		return handleType, regionNone, nil
	case "core.task_join_i32_typed", "core.task_join_group_i32_typed":
		if len(e.Args) != 1 {
			return "", regionNone, fmt.Errorf(
				"%s: task_join_i32_typed expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		argType, _, err := checkExprWithEffects(
			e.Args[0],
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
		)
		if err != nil {
			return "", regionNone, err
		}
		if !typesCompatibleWithNullPtr(handleType, argType, e.Args[0]) {
			return "", regionNone, fmt.Errorf(
				"%s: type mismatch for '%s' arg 1: expected '%s', got '%s'",
				frontend.FormatPos(e.Args[0].Pos()),
				resolved,
				handleType,
				argType,
			)
		}
		isTryCall := state != nil && state.allowThrowDepth > 0 &&
			state.allowThrowCall == e
		isCatchCall := state != nil && state.allowCatchDepth > 0 &&
			state.allowCatchCall == e
		if !isTryCall && !isCatchCall {
			return "", regionNone, fmt.Errorf(
				"%s: call to throwing function '%s' requires try",
				frontend.FormatPos(e.At),
				resolved,
			)
		}
		if isTryCall && state.throwType == "" {
			return "", regionNone, fmt.Errorf(
				"%s: try is only allowed in throwing functions",
				frontend.FormatPos(e.At),
			)
		}
		if isTryCall && state.throwType != errorType {
			return "", regionNone, fmt.Errorf(
				"%s: thrown error type mismatch: expected '%s', got '%s'",
				frontend.FormatPos(e.At),
				state.throwType,
				errorType,
			)
		}
		markTaskHandleJoined(e.Args[0], funcs, module, imports, state)
		e.Name = resolved
		return "i32", regionNone, nil
	default:
		return "", regionNone, fmt.Errorf(
			"%s: unknown typed task builtin '%s'",
			frontend.FormatPos(e.At),
			resolved,
		)
	}
}

func validateTypedActorMessageType(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) error {
	info, ok := types[typeName]
	if !ok {
		return fmt.Errorf("unknown type '%s'", typeName)
	}
	if isRuntimeSystemMessageSurfaceType(typeName) ||
		(info.RuntimeOwned && !info.ActorSendable) {
		return fmt.Errorf(
			("runtime system messages cannot be sent through the ordinary ac" +
				"tor mailbox; use actor lifecycle, link, monitor, or cluster AP" +
				"Is"),
		)
	}
	if surfaceType, ok := surfaceActorTaskBoundaryValueType(typeName, types); ok {
		return fmt.Errorf(
			"surface value '%s' cannot cross actor/task boundary",
			surfaceType,
		)
	}
	switch info.Kind {
	case TypeI32, TypeU8, TypeU16, TypeBool, TypeIsland:
		return nil
	case TypeEnum:
		if len(info.EnumCases) > 255 {
			return fmt.Errorf(
				"typed actor message enum supports at most 255 cases, got %d for '%s'",
				len(info.EnumCases),
				typeName,
			)
		}
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for _, payload := range c.PayloadTypes {
				if err := validateTypedActorMessageType(payload, types, visiting); err != nil {
					return err
				}
			}
		}
		if info.SlotCount-1 > 8 {
			return fmt.Errorf(
				"typed actor message payload supports at most 8 value slots, got %d for '%s'",
				info.SlotCount-1,
				typeName,
			)
		}
		return nil
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if err := validateTypedActorMessageType(field.TypeName, types, visiting); err != nil {
				return err
			}
		}
		return nil
	case TypeActor:
		return typedActorUnsupportedTransferTypeError("actor handle", typeName)
	case TypeCap:
		return typedActorUnsupportedTransferTypeError("capability handle", typeName)
	case TypePtr:
		return typedActorUnsupportedTransferTypeError("pointer handle", typeName)
	case TypeStr, TypeSlice:
		return nil
	case TypeArray:
		return typedActorUnsupportedTransferTypeError("array view", typeName)
	case TypeOptional:
		return typedActorUnsupportedTransferTypeError("optional wrapper", typeName)
	default:
		return typedActorUnsupportedTransferTypeError("non-value type", typeName)
	}
}

func isRuntimeSystemMessageSurfaceType(typeName string) bool {
	switch typeName {
	case "lib.core.actors.SystemMessage", "lib.core.actors.SystemReceiveResult":
		return true
	default:
		return false
	}
}

func validateActorBoundaryPayloadExpr(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	transferOwners map[string]bool,
) error {
	info, ok := types[typeName]
	if !ok {
		return fmt.Errorf(
			"%s: unknown type '%s'",
			frontend.FormatPos(expr.Pos()),
			typeName,
		)
	}
	switch info.Kind {
	case TypeStr, TypeSlice:
		if isExplicitCopyExpr(expr) {
			return nil
		}
		if info.Kind == TypeSlice {
			if owner := ownedRegionSliceOwnerForExpr(expr, state); owner != "" &&
				actorTransferOwnersInclude(owner, transferOwners, state) {
				return nil
			}
		}
		return ownershipDiagnosticf(
			expr.Pos(),
			("cannot send borrowed view across actor boundary; use .copy()" +
				" (borrowed value derived from '%s' cannot cross actor " +
				"boundary without copy)"),
			borrowOwnerNameFromExpr(expr),
		)
	case TypeStruct:
		for _, field := range structFieldExprs(expr, info) {
			if kind, _, directView := borrowedReturnDirectViewLabels(field.typeName, types); directView &&
				!isExplicitCopyExpr(field.value) {
				return ownershipDiagnosticf(
					expr.Pos(),
					"aggregate '%s' contains borrowed %s field '%s' that cannot cross actor boundary",
					displayTypeName(typeName, module),
					kind,
					field.name,
				)
			}
			if err := validateActorBoundaryPayloadExpr(
				field.value,
				field.typeName,
				types,
				module,
				imports,
				state,
				transferOwners,
			); err != nil {
				return err
			}
		}
	case TypeEnum:
		if call, ok := expr.(*frontend.CallExpr); ok {
			_, caseInfo, found, err := resolveEnumCaseConstructorCall(
				call,
				types,
				module,
				imports,
			)
			if err != nil {
				return err
			}
			if found {
				for i, arg := range call.Args {
					if i >= len(caseInfo.PayloadTypes) {
						break
					}
					if err := validateActorBoundaryPayloadExpr(
						arg,
						caseInfo.PayloadTypes[i],
						types,
						module,
						imports,
						state,
						transferOwners,
					); err != nil {
						return err
					}
				}
			}
		}
	case TypeOptional:
		if call, ok := expr.(*frontend.CallExpr); ok {
			for _, arg := range call.Args {
				if err := validateActorBoundaryPayloadExpr(
					arg,
					info.ElemType,
					types,
					module,
					imports,
					state,
					transferOwners,
				); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func actorTransferOwnersInclude(
	owner string,
	transferOwners map[string]bool,
	state *regionState,
) bool {
	if transferOwners[owner] {
		return true
	}
	for candidate := range transferOwners {
		if state.resourcePathsAlias(owner, candidate) {
			return true
		}
	}
	return false
}

func actorTransferOwnerPayloads(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) map[string]bool {
	owners := make(map[string]bool)
	collectActorTransferOwnerPayloads(expr, typeName, types, module, imports, owners)
	return owners
}

func collectActorTransferOwnerPayloads(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	owners map[string]bool,
) {
	if expr == nil {
		return
	}
	info, ok := types[typeName]
	if !ok {
		return
	}
	switch info.Kind {
	case TypeIsland:
		if path, ok := resourcePathForExpr(expr); ok && path != "" {
			owners[path] = true
		}
	case TypeStruct:
		for _, field := range structFieldExprs(expr, info) {
			collectActorTransferOwnerPayloads(
				field.value,
				field.typeName,
				types,
				module,
				imports,
				owners,
			)
		}
	case TypeEnum:
		call, ok := expr.(*frontend.CallExpr)
		if !ok {
			return
		}
		_, caseInfo, found, err := resolveEnumCaseConstructorCall(
			call,
			types,
			module,
			imports,
		)
		if err != nil || !found {
			return
		}
		for i, arg := range call.Args {
			if i >= len(caseInfo.PayloadTypes) {
				break
			}
			collectActorTransferOwnerPayloads(
				arg,
				caseInfo.PayloadTypes[i],
				types,
				module,
				imports,
				owners,
			)
		}
	case TypeOptional:
		if call, ok := expr.(*frontend.CallExpr); ok {
			for _, arg := range call.Args {
				collectActorTransferOwnerPayloads(
					arg,
					info.ElemType,
					types,
					module,
					imports,
					owners,
				)
			}
		}
	}
}

func isExplicitCopyExpr(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	return isExplicitCopyBuiltin(call.Name)
}

func typedActorUnsupportedTransferTypeError(category string, typeName string) error {
	return fmt.Errorf(
		"typed actor message payload must be value-only, got %s '%s'",
		category,
		typeName,
	)
}

func typedActorTypeContainsIsland(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) bool {
	info, ok := types[typeName]
	if !ok {
		return false
	}
	switch info.Kind {
	case TypeIsland:
		return true
	case TypeEnum:
		if visiting[typeName] {
			return false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, c := range info.EnumCases {
			for _, payload := range c.PayloadTypes {
				if typedActorTypeContainsIsland(payload, types, visiting) {
					return true
				}
			}
		}
	case TypeStruct:
		if visiting[typeName] {
			return false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if typedActorTypeContainsIsland(field.TypeName, types, visiting) {
				return true
			}
		}
	}
	return false
}

func consumeIslandSourceLocals(
	expr frontend.Expr,
	typeName string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) {
	if !typedActorTypeContainsIsland(typeName, types, map[string]bool{}) {
		return
	}
	info, ok := types[typeName]
	if !ok {
		return
	}
	switch info.Kind {
	case TypeIsland:
		markConsumedResourceExpr(expr, typeName, locals, types, state)
	case TypeStruct:
		if lit, ok := expr.(*frontend.StructLitExpr); ok {
			for _, field := range lit.Fields {
				fieldInfo, ok := info.FieldMap[field.Name]
				if !ok {
					continue
				}
				consumeIslandSourceLocals(
					field.Value,
					fieldInfo.TypeName,
					locals,
					types,
					module,
					imports,
					state,
				)
			}
			return
		}
		if consumeIslandAggregateSourceV12(expr, typeName, locals, types, state) {
			return
		}
		markConsumedResourceExpr(expr, typeName, locals, types, state)
	case TypeEnum:
		if call, ok := expr.(*frontend.CallExpr); ok {
			_, caseInfo, found, err := resolveEnumCaseConstructorCall(
				call,
				types,
				module,
				imports,
			)
			if err == nil && found {
				for i, arg := range call.Args {
					if i >= len(caseInfo.PayloadTypes) {
						break
					}
					consumeIslandSourceLocals(
						arg,
						caseInfo.PayloadTypes[i],
						locals,
						types,
						module,
						imports,
						state,
					)
				}
				return
			}
		}
		markConsumedResourceExpr(expr, typeName, locals, types, state)
	}
}

func consumeTypedActorTransferPayloads(
	expr frontend.Expr,
	typeName string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	info, ok := types[typeName]
	if !ok {
		return fmt.Errorf(
			"%s: unknown type '%s'",
			frontend.FormatPos(expr.Pos()),
			typeName,
		)
	}
	if !typedActorTypeContainsIsland(typeName, types, map[string]bool{}) &&
		info.Kind != TypeSlice {
		return nil
	}
	switch info.Kind {
	case TypeIsland:
		if markConsumedResourceExpr(expr, typeName, locals, types, state) {
			return nil
		}
		id, ok := expr.(*frontend.IdentExpr)
		if !ok {
			return ownershipDiagnosticf(
				expr.Pos(),
				"island transfer payload must be a local value",
			)
		}
		if _, ok := locals[id.Name]; !ok {
			return ownershipDiagnosticf(
				id.At,
				"island transfer payload '%s' must be a local value",
				id.Name,
			)
		}
		markConsumedResourceValue(id.Name, typeName, types, state, id.At)
		return nil
	case TypeSlice:
		if ownedRegionSliceOwnerForExpr(expr, state) == "" || isExplicitCopyExpr(expr) {
			return nil
		}
		if path, ok := resourcePathForExpr(expr); ok && path != "" {
			state.markConsumed(path, expr.Pos())
			return nil
		}
		if id, ok := expr.(*frontend.IdentExpr); ok {
			if _, exists := locals[id.Name]; !exists {
				return nil
			}
			state.markConsumed(id.Name, id.At)
		}
		return nil
	case TypeStruct:
		if lit, ok := expr.(*frontend.StructLitExpr); ok {
			for _, field := range lit.Fields {
				fieldInfo, ok := info.FieldMap[field.Name]
				if !ok {
					continue
				}
				if err := consumeTypedActorTransferPayloads(
					field.Value,
					fieldInfo.TypeName,
					locals,
					types,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
			return nil
		}
		if markConsumedResourceExpr(expr, typeName, locals, types, state) {
			return nil
		}
		id, ok := expr.(*frontend.IdentExpr)
		if !ok {
			return ownershipDiagnosticf(
				expr.Pos(),
				"island-containing struct transfer payload must be a local value",
			)
		}
		if _, ok := locals[id.Name]; !ok {
			return ownershipDiagnosticf(
				id.At,
				"island-containing transfer payload '%s' must be a local value",
				id.Name,
			)
		}
		markConsumedResourceValue(id.Name, typeName, types, state, id.At)
		return nil
	case TypeEnum:
		if call, ok := expr.(*frontend.CallExpr); ok {
			_, caseInfo, found, err := resolveEnumCaseConstructorCall(
				call,
				types,
				module,
				imports,
			)
			if err != nil {
				return err
			}
			if found {
				for i, arg := range call.Args {
					if i >= len(caseInfo.PayloadTypes) {
						break
					}
					if err := consumeTypedActorTransferPayloads(
						arg,
						caseInfo.PayloadTypes[i],
						locals,
						types,
						module,
						imports,
						state,
					); err != nil {
						return err
					}
				}
				return nil
			}
		}
		if markConsumedResourceExpr(expr, typeName, locals, types, state) {
			return nil
		}
		id, ok := expr.(*frontend.IdentExpr)
		if !ok {
			return ownershipDiagnosticf(
				expr.Pos(),
				"island-containing enum transfer payload must be a local value",
			)
		}
		if _, ok := locals[id.Name]; !ok {
			return ownershipDiagnosticf(
				id.At,
				"island-containing transfer payload '%s' must be a local value",
				id.Name,
			)
		}
		markConsumedResourceValue(id.Name, typeName, types, state, id.At)
		return nil
	default:
		return nil
	}
}
