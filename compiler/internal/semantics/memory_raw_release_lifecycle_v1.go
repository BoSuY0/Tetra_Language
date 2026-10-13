package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// functionHasClosedMemoryRawReleaseLifecycleV1 identifies the synchronous CFG
// surface opened by V1-023I. It does not make the old generic release
// quarantine permissive: every release-bearing signature, local, and call must
// use one of the three frozen raw Memory release types. Async suspension,
// Islands, and foreign release lifecycles remain outside this authority.
func functionHasClosedMemoryRawReleaseLifecycleV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async {
		return false
	}
	hasRaw := false
	for index, typeName := range sig.ParamTypes {
		ownership := semanticNormalizeOwnership(semanticStringAt(sig.ParamOwnership, index))
		if ownership != "consume" && ownership != "inout" {
			continue
		}
		if isMemoryRawReleaseType(typeName) {
			hasRaw = true
			continue
		}
		if semanticTypeNeedsReleaseLifecycleV1(typeName, types) {
			return false
		}
	}
	if semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) {
		if !isMemoryRawReleaseType(sig.ReturnType) {
			return false
		}
		hasRaw = true
	}
	if semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, types) {
		if !isMemoryRawReleaseType(sig.ThrowsType) {
			return false
		}
		hasRaw = true
	}

	localTypes := make(map[string]string, len(fn.Params))
	for index, param := range fn.Params {
		if index < len(sig.ParamTypes) {
			localTypes[param.Name] = sig.ParamTypes[index]
		}
	}
	closed, bodyHasRaw := memoryRawReleaseStmtsClosedV1(
		fn.Body,
		localTypes,
		funcs,
		types,
		module,
		imports,
	)
	return closed && (hasRaw || bodyHasRaw)
}

// CheckedFunctionHasClosedMemoryRawReleaseLifecycleV1 exposes the exact same
// semantic predicate to PLIR.  PLIR must not infer this authority from an
// operation name or from the absence of a quarantine marker.
func CheckedFunctionHasClosedMemoryRawReleaseLifecycleV1(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
) bool {
	if fn.Decl == nil {
		return false
	}
	sig, ok := funcs[fn.Name]
	if !ok {
		return false
	}
	return functionHasClosedMemoryRawReleaseLifecycleV1(
		fn.Decl,
		sig,
		funcs,
		types,
		fn.Module,
		fn.Imports,
	)
}

func semanticTypeNeedsReleaseLifecycleV1(
	typeName string,
	types map[string]*TypeInfo,
) bool {
	if typeName == "" {
		return false
	}
	return typeName == "island" || ownedAllocationSliceType(typeName) ||
		isMemoryRawReleaseType(typeName) ||
		typeContainsOwnedAllocationSlice(typeName, types, nil)
}

func memoryRawReleaseStmtsClosedV1(
	stmts []frontend.Stmt,
	localTypes map[string]string,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, bool) {
	hasRaw := false
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			typeName := value.Type.Name
			if typeName != "" {
				localTypes[value.Name] = typeName
				if isMemoryRawReleaseType(typeName) {
					hasRaw = true
				} else if semanticTypeNeedsReleaseLifecycleV1(typeName, types) &&
					!memoryRawViewCallV1(value.Value) &&
					!ownedStringStaticLiteralV9(typeName, value.Value, types) {
					return false, hasRaw
				}
			}
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.AssignStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.ReturnStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.ThrowStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.PrintStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.DropStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.ExprStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Expr, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.UnsafeStmt:
			closed, raw := memoryRawReleaseStmtsClosedV1(
				value.Body,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		case *frontend.MatchStmt:
			closed, _ := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			rootIsFreeResult := false
			if root, ok := value.Value.(*frontend.IdentExpr); ok {
				rootIsFreeResult = localTypes[root.Name] == rawFreeResultTypeName
			}
			if rootIsFreeResult &&
				!closedMemoryRawFreeResultMatchV1(value, localTypes) {
				return false, hasRaw
			}
			hasRaw = hasRaw || rootIsFreeResult
			for _, matchCase := range value.Cases {
				caseTypes := cloneMemoryRawLocalTypesV1(localTypes)
				if rootIsFreeResult {
					pattern, ok := matchCase.Pattern.(*frontend.EnumCasePatternExpr)
					if ok &&
						pattern.CaseName == "rejected" && len(pattern.Bindings) == 2 {
						caseTypes[pattern.Bindings[0]] = rawAllocationTypeName
						caseTypes[pattern.Bindings[1]] = rawFreeErrorTypeName
					}
				}
				guardClosed, guardRaw := memoryRawReleaseExprClosedV1(
					matchCase.Guard, funcs, types, module, imports,
				)
				if !guardClosed {
					return false, hasRaw
				}
				caseClosed, caseRaw := memoryRawReleaseStmtsClosedV1(
					matchCase.Body,
					caseTypes,
					funcs,
					types,
					module,
					imports,
				)
				if !caseClosed {
					return false, hasRaw
				}
				hasRaw = hasRaw || guardRaw || caseRaw
			}
		case *frontend.DeferStmt:
			deferClosed, deferRaw := memoryRawReleaseStmtsClosedV1(
				value.Body,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			// A deferred body executes in a separate cleanup frame. It may use a
			// live borrow, but it cannot create or consume a raw owner itself.
			if !deferClosed || deferRaw {
				return false, hasRaw
			}
		case *frontend.IfStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Cond, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			thenClosed, thenRaw := memoryRawReleaseStmtsClosedV1(
				value.Then,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			elseClosed, elseRaw := memoryRawReleaseStmtsClosedV1(
				value.Else,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			if !thenClosed || !elseClosed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw || thenRaw || elseRaw
		case *frontend.IfLetStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			thenClosed, thenRaw := memoryRawReleaseStmtsClosedV1(
				value.Then,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			elseClosed, elseRaw := memoryRawReleaseStmtsClosedV1(
				value.Else,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			if !thenClosed || !elseClosed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw || thenRaw || elseRaw
		case *frontend.WhileStmt:
			closed, raw := memoryRawReleaseExprClosedV1(
				value.Cond, funcs, types, module, imports,
			)
			bodyClosed, bodyRaw := memoryRawReleaseStmtsClosedV1(
				value.Body,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			if !closed || !bodyClosed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw || bodyRaw
		case *frontend.ForRangeStmt:
			for _, expr := range []frontend.Expr{
				value.Start,
				value.End,
				value.Iterable,
			} {
				closed, raw := memoryRawReleaseExprClosedV1(
					expr, funcs, types, module, imports,
				)
				if !closed {
					return false, hasRaw
				}
				hasRaw = hasRaw || raw
			}
			bodyClosed, bodyRaw := memoryRawReleaseStmtsClosedV1(
				value.Body,
				cloneMemoryRawLocalTypesV1(localTypes),
				funcs,
				types,
				module,
				imports,
			)
			if !bodyClosed {
				return false, hasRaw
			}
			hasRaw = hasRaw || bodyRaw
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			// The cleanup planner binds these exits to the active loop scope.
		case *frontend.IslandStmt, *frontend.FreeStmt:
			return false, hasRaw
		}
	}
	return true, hasRaw
}

func closedMemoryRawFreeResultMatchV1(
	match *frontend.MatchStmt,
	localTypes map[string]string,
) bool {
	if match == nil || len(match.Cases) != 2 {
		return false
	}
	root, ok := match.Value.(*frontend.IdentExpr)
	if !ok || localTypes[root.Name] != rawFreeResultTypeName {
		return false
	}
	seenFreed := false
	seenRejected := false
	for _, matchCase := range match.Cases {
		if matchCase.Default || matchCase.Guard != nil {
			return false
		}
		switch pattern := matchCase.Pattern.(type) {
		case *frontend.FieldAccessExpr:
			if pattern.Field != "freed" {
				return false
			}
			seenFreed = true
		case *frontend.EnumCasePatternExpr:
			if pattern.CaseName != "rejected" || len(pattern.Bindings) != 2 {
				return false
			}
			seenRejected = true
		default:
			return false
		}
		if !memoryRawReleaseBlockTerminatesV1(matchCase.Body) {
			return false
		}
	}
	return seenFreed && seenRejected
}

func memoryRawReleaseBlockTerminatesV1(stmts []frontend.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	switch value := stmts[len(stmts)-1].(type) {
	case *frontend.ReturnStmt, *frontend.ThrowStmt:
		return true
	case *frontend.UnsafeStmt:
		return memoryRawReleaseBlockTerminatesV1(value.Body)
	default:
		return false
	}
}

func memoryRawReleaseExprClosedV1(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (bool, bool) {
	switch value := expr.(type) {
	case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.StringLitExpr, *frontend.IdentExpr:
		return true, false
	case *frontend.CallExpr:
		name := value.Name
		if resolved, ok := ResolveBuiltinAlias(name); ok {
			name = resolved
		}
		resolved, err := resolveCheckedCallName(
			value.Name, funcs, module, imports, value.At,
		)
		if err == nil {
			name = resolved
		}
		sig, known := funcs[name]
		if known {
			for index, typeName := range sig.ParamTypes {
				ownership := semanticNormalizeOwnership(
					semanticStringAt(sig.ParamOwnership, index),
				)
				if (ownership == "consume" || ownership == "inout") &&
					semanticTypeNeedsReleaseLifecycleV1(typeName, types) &&
					!isMemoryRawReleaseType(typeName) {
					return false, false
				}
			}
			// A raw view borrows the allocation it was built over; it is
			// never an owner of its own.
			if semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
				!memoryRawViewConstructorV1(name) &&
				semanticTypeNeedsReleaseLifecycleV1(sig.ReturnType, types) &&
				!isMemoryRawReleaseType(sig.ReturnType) {
				return false, false
			}
		}
		hasRaw := rawMemoryReleaseBuiltinNameV1(name)
		for _, arg := range value.Args {
			closed, raw := memoryRawReleaseExprClosedV1(
				arg, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		}
		return true, hasRaw
	case *frontend.TryExpr:
		return memoryRawReleaseExprClosedV1(
			value.X, funcs, types, module, imports,
		)
	case *frontend.AwaitExpr:
		return false, false
	case *frontend.BinaryExpr:
		leftClosed, leftRaw := memoryRawReleaseExprClosedV1(
			value.Left, funcs, types, module, imports,
		)
		rightClosed, rightRaw := memoryRawReleaseExprClosedV1(
			value.Right, funcs, types, module, imports,
		)
		return leftClosed && rightClosed, leftRaw || rightRaw
	case *frontend.UnaryExpr:
		return memoryRawReleaseExprClosedV1(
			value.X, funcs, types, module, imports,
		)
	case *frontend.FieldAccessExpr:
		return memoryRawReleaseExprClosedV1(
			value.Base, funcs, types, module, imports,
		)
	case *frontend.IndexExpr:
		leftClosed, leftRaw := memoryRawReleaseExprClosedV1(
			value.Base, funcs, types, module, imports,
		)
		rightClosed, rightRaw := memoryRawReleaseExprClosedV1(
			value.Index, funcs, types, module, imports,
		)
		return leftClosed && rightClosed, leftRaw || rightRaw
	case *frontend.StructLitExpr:
		hasRaw := false
		for _, field := range value.Fields {
			closed, raw := memoryRawReleaseExprClosedV1(
				field.Value, funcs, types, module, imports,
			)
			if !closed {
				return false, hasRaw
			}
			hasRaw = hasRaw || raw
		}
		return true, hasRaw
	case *frontend.MatchExpr:
		closed, hasRaw := memoryRawReleaseExprClosedV1(
			value.Value, funcs, types, module, imports,
		)
		if !closed {
			return false, hasRaw
		}
		for _, matchCase := range value.Cases {
			guardClosed, guardRaw := memoryRawReleaseExprClosedV1(
				matchCase.Guard, funcs, types, module, imports,
			)
			valueClosed, valueRaw := memoryRawReleaseExprClosedV1(
				matchCase.Value, funcs, types, module, imports,
			)
			if !guardClosed || !valueClosed {
				return false, hasRaw
			}
			hasRaw = hasRaw || guardRaw || valueRaw
		}
		return true, hasRaw
	case *frontend.CatchExpr:
		closed, hasRaw := memoryRawReleaseExprClosedV1(
			value.Call, funcs, types, module, imports,
		)
		if !closed {
			return false, hasRaw
		}
		for _, catchCase := range value.Cases {
			guardClosed, guardRaw := memoryRawReleaseExprClosedV1(
				catchCase.Guard, funcs, types, module, imports,
			)
			valueClosed, valueRaw := memoryRawReleaseExprClosedV1(
				catchCase.Value, funcs, types, module, imports,
			)
			if !guardClosed || !valueClosed {
				return false, hasRaw
			}
			hasRaw = hasRaw || guardRaw || valueRaw
		}
		return true, hasRaw
	case *frontend.ClosureExpr:
		for _, capture := range value.Captures {
			if semanticTypeNeedsReleaseLifecycleV1(capture.Type.Name, types) {
				return false, false
			}
		}
		return true, false
	default:
		return false, false
	}
}

// memoryRawViewCallV1 reports a direct call of a raw view constructor. The
// local it initializes borrows raw memory and owns nothing to release.
func memoryRawViewCallV1(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	name := call.Name
	if resolved, found := ResolveBuiltinAlias(name); found {
		name = resolved
	}
	return memoryRawViewConstructorV1(name)
}

func rawMemoryReleaseBuiltinNameV1(name string) bool {
	name = strings.TrimSpace(name)
	switch name {
	case "core.memrt_allocator", "core.allocate_raw", "core.borrow_raw", "core.free_raw":
		return true
	default:
		return false
	}
}

func cloneMemoryRawLocalTypesV1(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for name, typeName := range in {
		out[name] = typeName
	}
	return out
}
