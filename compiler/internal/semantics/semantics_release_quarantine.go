package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

func seedAggregateReleaseQuarantine(
	files []*frontend.FileAST,
	interfaceModules map[string]bool,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	canonical bool,
) error {
	for _, file := range files {
		if file == nil || interfaceModules[file.Module] {
			continue
		}
		imports, err := collectImportAliases(file)
		if err != nil {
			return err
		}
		for _, fn := range file.Funcs {
			if fn == nil {
				continue
			}
			fullName := checkedFuncFullName(file.Module, fn)
			sig, ok := funcs[fullName]
			if !ok {
				continue
			}
			// The signature rule marks a by-value aggregate parameter
			// without reading the body. A frame that owns nothing of its
			// own holds no release at all, so there is nothing for the
			// canonical lowering to get wrong; see
			// functionHasCanonicalNonOwningAggregateFrameV1.
			needsSignatureQuarantine :=
				(functionSignatureNeedsAggregateReleaseQuarantine(
					sig,
					types,
				) && (canonical || !functionHasCanonicalNonOwningAggregateFrameV1(
					fn,
					sig,
					funcs,
					types,
					file.Module,
					imports,
				))) || genericFunctionSignatureMayCarryAggregateAuthority(fn)
			needsBodyQuarantine := len(fn.TypeParams) != 0 &&
				genericFunctionNeedsAggregateReleaseQuarantine(
					fn,
					types,
					file.Module,
					imports,
				)
			if !needsSignatureQuarantine && !needsBodyQuarantine {
				continue
			}
			for _, name := range []string{
				fullName,
				fn.Name,
			} {
				sig, ok := funcs[name]
				if !ok {
					continue
				}
				sig.ReleaseLifecycleUnsupported =
					ReleaseLifecycleUnsupportedAggregateTransferV1
				funcs[name] = sig
			}
		}
	}
	return nil
}

func functionSignatureNeedsAggregateReleaseQuarantine(
	sig FuncSig,
	types map[string]*TypeInfo,
) bool {
	for index, typeName := range sig.ParamTypes {
		ownership := semanticNormalizeOwnership(
			semanticStringAt(sig.ParamOwnership, index),
		)
		if ownership == "borrow" || ownership == "inout" {
			continue
		}
		if !ownedAllocationSliceType(typeName) &&
			typeContainsOwnedAllocationSlice(typeName, types, nil) {
			return true
		}
	}
	return false
}

func genericFunctionSignatureMayCarryAggregateAuthority(
	fn *frontend.FuncDecl,
) bool {
	if fn == nil || len(fn.TypeParams) == 0 {
		return false
	}
	typeParams := make(map[string]bool, len(fn.TypeParams))
	for _, name := range fn.TypeParams {
		typeParams[name] = true
	}
	for _, param := range fn.Params {
		ownership := semanticNormalizeOwnership(param.Ownership)
		if ownership == "borrow" || ownership == "inout" {
			continue
		}
		if genericAggregateTypeRefMayCarryAuthority(param.Type, typeParams, false) {
			return true
		}
	}
	if semanticNormalizeOwnership(fn.ReturnOwnership) != "borrow" &&
		genericAggregateTypeRefMayCarryAuthority(
			fn.ReturnType,
			typeParams,
			false,
		) {
		return true
	}
	if fn.HasThrows && genericAggregateTypeRefMayCarryAuthority(
		fn.Throws,
		typeParams,
		false,
	) {
		return true
	}
	return false
}

func genericAggregateTypeRefMayCarryAuthority(
	ref frontend.TypeRef,
	typeParams map[string]bool,
	wrapped bool,
) bool {
	switch ref.Kind {
	case frontend.TypeRefOptional, frontend.TypeRefArray:
		return ref.Elem != nil && genericAggregateTypeRefMayCarryAuthority(
			*ref.Elem,
			typeParams,
			true,
		)
	case frontend.TypeRefNamed:
		if typeParams[ref.Name] {
			return wrapped
		}
		for _, arg := range ref.TypeArgs {
			if genericAggregateTypeRefMayCarryAuthority(
				arg,
				typeParams,
				true,
			) {
				return true
			}
		}
	}
	return false
}

func markReleaseLifecycleAggregateTransfer(
	analysis *functionAnalysisState,
) {
	mergeReleaseLifecycleUnsupported(
		analysis,
		ReleaseLifecycleUnsupportedAggregateTransferV1,
	)
}

func markReleaseLifecycleControlFlow(
	analysis *functionAnalysisState,
) {
	mergeReleaseLifecycleUnsupported(
		analysis,
		ReleaseLifecycleUnsupportedControlFlowV1,
	)
}

func markReleaseLifecycleCleanupFrame(
	analysis *functionAnalysisState,
) {
	mergeReleaseLifecycleUnsupported(
		analysis,
		ReleaseLifecycleUnsupportedCleanupFrameV1,
	)
}

func mergeReleaseLifecycleUnsupported(
	analysis *functionAnalysisState,
	reason string,
) {
	if analysis == nil || reason == "" ||
		analysis.releaseLifecycleUnsupported ==
			ReleaseLifecycleUnsupportedAggregateTransferV1 {
		return
	}
	if reason == ReleaseLifecycleUnsupportedAggregateTransferV1 ||
		analysis.releaseLifecycleUnsupported == "" {
		analysis.releaseLifecycleUnsupported = reason
	}
}

func markOwnedAllocationAggregateConstruction(
	typeName string,
	expr frontend.Expr,
	regionID int,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	analysis *functionAnalysisState,
) {
	if ownedStringStaticLiteralV9(typeName, expr, types) {
		return
	}
	if ownedAllocationSliceType(typeName) {
		if ownedAllocationSliceAggregateLeafIsProvenNonCleanup(
			expr,
			regionID,
			funcs,
			module,
			imports,
			state,
		) {
			return
		}
	} else {
		if !typeContainsOwnedAllocationSlice(typeName, types, nil) ||
			aggregateConstructionLeavesWereChecked(expr, types) {
			return
		}
	}
	markReleaseLifecycleAggregateTransfer(analysis)
}

func ownedAllocationSliceAggregateLeafIsProvenNonCleanup(
	expr frontend.Expr,
	regionID int,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) bool {
	if ownedAllocationSliceExprHasAuthority(
		expr,
		funcs,
		module,
		imports,
		state,
	) {
		return false
	}
	if state != nil {
		if _, borrowed := state.borrowedParamOwner(regionID); borrowed {
			return true
		}
		if path, ok := resourcePathForExpr(expr); ok {
			if owner, found := state.ownedRegionSliceOwner(path); found {
				if index, _, param := ownedRegionSliceParamSource(owner); param {
					return index >= 0 && index < len(state.paramOwnership) &&
						state.paramOwnership[index] == "borrow"
				}
				if _, resource := ownedRegionSliceResourceID(owner); resource {
					return true
				}
			}
		}
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	name := call.Name
	if resolved, found := ResolveBuiltinAlias(name); found {
		name = resolved
	}
	if isExplicitBorrowBuiltin(name) ||
		strings.HasPrefix(name, "core.island_make_") ||
		strings.HasPrefix(name, "core.raw_slice_") {
		return true
	}
	resolved, err := resolveCheckedCallName(
		call.Name,
		funcs,
		module,
		imports,
		call.At,
	)
	if err != nil {
		return false
	}
	sig, found := funcs[resolved]
	return found && semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow"
}

func markOwnedAllocationAggregateFieldTransfer(
	typeName string,
	expr frontend.Expr,
	regionID int,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	analysis *functionAnalysisState,
) {
	markOwnedAllocationAggregateConstruction(
		typeName,
		expr,
		regionID,
		funcs,
		types,
		module,
		imports,
		state,
		analysis,
	)
}

func markOwnedAllocationAggregateCoercion(
	expectedType string,
	actualType string,
	expr frontend.Expr,
	regionID int,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	analysis *functionAnalysisState,
) {
	if ownedStructOptionalFieldCoercionV3(
		expectedType, actualType, expr, funcs, types, module, imports, state,
	) {
		return
	}
	if ownedAllocationSliceType(expectedType) ||
		!typeContainsOwnedAllocationSlice(expectedType, types, nil) {
		return
	}
	if expectedType == actualType &&
		aggregateConstructionLeavesWereChecked(expr, types) {
		return
	}
	markOwnedAllocationAggregateConstruction(
		actualType,
		expr,
		regionID,
		funcs,
		types,
		module,
		imports,
		state,
		analysis,
	)
}

func aggregateConstructionLeavesWereChecked(
	expr frontend.Expr,
	types map[string]*TypeInfo,
) bool {
	switch value := expr.(type) {
	case *frontend.NoneLitExpr, *frontend.StructLitExpr:
		return true
	case *frontend.CallExpr:
		info := types[value.ResolvedType]
		return info != nil && info.Kind == TypeEnum
	default:
		return false
	}
}

func typeContainsOwnedAllocationSlice(
	typeName string,
	types map[string]*TypeInfo,
	seen map[string]bool,
) bool {
	if ownedStringLeafV7(typeName, types) {
		return true
	}
	if ownedAllocationSliceType(typeName) || ownedCollectionReleaseV7(typeName, types) {
		return true
	}
	if seen == nil {
		seen = map[string]bool{}
	}
	if seen[typeName] {
		return false
	}
	seen[typeName] = true
	info := types[typeName]
	if info == nil {
		return false
	}
	switch info.Kind {
	case TypeArray, TypeOptional:
		return typeContainsOwnedAllocationSlice(info.ElemType, types, seen)
	case TypeStruct:
		for _, field := range info.Fields {
			if typeContainsOwnedAllocationSlice(field.TypeName, types, seen) {
				return true
			}
		}
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payloadType := range enumCase.PayloadTypes {
				if typeContainsOwnedAllocationSlice(payloadType, types, seen) {
					return true
				}
			}
		}
	}
	return false
}

func functionNeedsControlFlowReleaseQuarantine(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	canonical bool, explicitV2 ...bool,
) bool {
	if fn == nil || !releaseQuarantineStmtsContainControlFlow(fn.Body) {
		return false
	}
	if functionHasClosedMemoryRawReleaseLifecycleV1(
		fn,
		sig,
		funcs,
		types,
		module,
		imports,
	) {
		return false
	}
	if functionCanUseReleaseDataflowV1(
		fn, sig, funcs, types, module, imports, canonical, explicitV2...,
	) {
		return false
	}
	if canonical && len(explicitV2) != 0 && explicitV2[0] {
		if _, proved := guardedStructConsumeCalleeDeclV13(
			fn, sig, types, module, imports,
		); proved {
			return false
		}
	}
	// The aggregate proof reads the whole body, nested statements included,
	// and admits control flow only where it cannot change what the frame
	// owns: no birth, no drop and no rebinding inside a branch or a loop. A
	// frame it admits therefore holds the same single owner on every path,
	// which is the claim this quarantine exists to doubt.
	if functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
		fn,
		sig,
		types,
		module,
		imports,
	) {
		return false
	}
	// The escape proof reads the whole body the same way and answers the
	// same doubt from the other side: the frame keeps no owner at all. It
	// admits a branch or a loop only where neither a birth nor an exit
	// stands, so the single allocation is made on the path that always runs
	// and handed out at the single exit, whichever way the control flow
	// went. Asking through the wrapper keeps this and the aggregate
	// transfer carve-out reading the one decision the descriptor records.
	// The escape carve-out below belongs to the default lane; the canonical
	// lane answers the same doubt through the release dataflow above.
	if !canonical && functionClearsAggregateEscapeQuarantineV1(
		fn,
		sig,
		funcs,
		types,
		module,
		imports,
	) {
		return false
	}
	for index, ownership := range sig.ParamOwnership {
		if index >= len(sig.ParamTypes) {
			continue
		}
		if sig.ParamTypes[index] == "island" &&
			(ownership == "consume" || ownership == "inout") {
			return true
		}
		if ownership == "consume" &&
			(ownedAllocationSliceType(sig.ParamTypes[index]) ||
				typeContainsOwnedAllocationSlice(
					sig.ParamTypes[index],
					types,
					nil,
				)) {
			return true
		}
	}
	return releaseQuarantineStmtsMaterializeLifecycle(
		fn.Body,
		funcs,
		module,
		imports,
	)
}

func functionNeedsCleanupFrameReleaseQuarantine(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	canonicalRelease bool,
) bool {
	if fn == nil || !sig.Async || canonicalRelease {
		return false
	}
	if functionHasClosedMemoryRawReleaseLifecycleV1(
		fn,
		sig,
		funcs,
		types,
		module,
		imports,
	) {
		return false
	}
	for index, ownership := range sig.ParamOwnership {
		if ownership != "consume" || index >= len(sig.ParamTypes) {
			continue
		}
		typeName := sig.ParamTypes[index]
		if typeName == "island" || ownedAllocationSliceType(typeName) ||
			isMemoryRawReleaseType(typeName) ||
			typeContainsOwnedAllocationSlice(typeName, types, nil) {
			return true
		}
	}
	if semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		(sig.ReturnType == "island" || ownedAllocationSliceType(sig.ReturnType) ||
			isMemoryRawReleaseType(sig.ReturnType) ||
			typeContainsOwnedAllocationSlice(sig.ReturnType, types, nil)) {
		return true
	}
	if semanticReleaseRefsPresent(sig.ParamReleaseDescriptors) ||
		sig.ReturnReleaseDescriptor != nil || sig.ThrowReleaseDescriptor != nil {
		return true
	}
	return releaseQuarantineStmtsMaterializeLifecycle(
		fn.Body,
		funcs,
		module,
		imports,
	)
}

func releaseQuarantineStmtsContainControlFlow(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.IfStmt, *frontend.IfLetStmt, *frontend.WhileStmt,
			*frontend.ForRangeStmt, *frontend.MatchStmt:
			return true
		case *frontend.LetStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return true
			}
		case *frontend.AssignStmt:
			// The target is an expression too: an index path can hold
			// arbitrary control flow, and a compound assignment keeps its
			// original right-hand side in a second field.
			if releaseQuarantineExprContainsControlFlow(value.Target) ||
				releaseQuarantineExprContainsControlFlow(value.Value) ||
				releaseQuarantineExprContainsControlFlow(value.CompoundValue) {
				return true
			}
		case *frontend.ReturnStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return true
			}
		case *frontend.ThrowStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return true
			}
		case *frontend.ExprStmt:
			if releaseQuarantineExprContainsControlFlow(value.Expr) {
				return true
			}
		case *frontend.PrintStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return true
			}
		case *frontend.DropStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return true
			}
		case *frontend.FreeStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return true
			}
		case *frontend.IslandStmt:
			if releaseQuarantineStmtsContainControlFlow(value.Body) {
				return true
			}
		case *frontend.UnsafeStmt:
			if releaseQuarantineStmtsContainControlFlow(value.Body) {
				return true
			}
		case *frontend.DeferStmt:
			if releaseQuarantineStmtsContainControlFlow(value.Body) {
				return true
			}
		case *frontend.ExpectStmt:
			if releaseQuarantineExprContainsControlFlow(value.Cond) {
				return true
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			// Both leave the enclosing body. They are legal only inside a loop,
			// which already answers true at that level, but this walker also
			// descends into island, unsafe and defer bodies, so neither may
			// reach the default and be read as straight line.
			return true
		default:
			// This answer opens the whole quarantine: false here skips every
			// check below it. A statement shape this walker does not know is
			// therefore assumed to carry control flow, so a statement kind
			// added later is quarantined until someone classifies it.
			return true
		}
	}
	return false
}

// releaseQuarantineExprContainsControlFlow reports whether an expression
// carries control flow of its own. It is the trigger half of the release
// quarantine, and true is its fail-closed answer: every caller either keeps the
// quarantine on true (functionNeedsControlFlowReleaseQuarantine) or denies a
// quarantine-lifting exemption on true (releaseQuarantineStmtIsStraightLineV1
// and the canonical loop proof in memory_loop_local_release_lifecycle_v1.go).
//
// Only the expression shapes proven to carry no control flow answer false, and
// they are listed explicitly. Anything this walker cannot decompose — including
// an AST node added after it was written — reaches the default and rejects,
// the same construction loopLocalExprMentionsNameV1 uses.
func releaseQuarantineExprContainsControlFlow(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.FloatExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr, *frontend.UnitExpr,
		*frontend.SomePatternExpr, *frontend.EnumCasePatternExpr:
		// Leaves. A literal, a name and a pattern head hold no nested
		// expression, so none of them can hide control flow.
		return false
	case *frontend.MatchExpr, *frontend.CatchExpr:
		return true
	case *frontend.ClosureExpr:
		// A closure carries its own FuncDecl body, and nothing on this path
		// ever walks into it. That body may hold arbitrary control flow, so
		// the closure itself has to count as control flow.
		return true
	case *frontend.BinaryExpr:
		if value.Op == frontend.TokenAmpAmp ||
			value.Op == frontend.TokenPipePipe {
			return true
		}
		return releaseQuarantineExprContainsControlFlow(value.Left) ||
			releaseQuarantineExprContainsControlFlow(value.Right)
	case *frontend.UnaryExpr:
		return releaseQuarantineExprContainsControlFlow(value.X)
	case *frontend.TryExpr:
		return releaseQuarantineExprContainsControlFlow(value.X)
	case *frontend.AwaitExpr:
		return releaseQuarantineExprContainsControlFlow(value.X)
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			if releaseQuarantineExprContainsControlFlow(arg) {
				return true
			}
		}
		return false
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if releaseQuarantineExprContainsControlFlow(field.Value) {
				return true
			}
		}
		return false
	case *frontend.IndexExpr:
		return releaseQuarantineExprContainsControlFlow(value.Base) ||
			releaseQuarantineExprContainsControlFlow(value.Index)
	case *frontend.FieldAccessExpr:
		return releaseQuarantineExprContainsControlFlow(value.Base)
	default:
		return true
	}
}

// releaseQuarantineStmtsMaterializeLifecycle reports whether a statement list
// materialises a release lifecycle. True is its fail-closed answer: both
// callers return it directly as the verdict of a needs-quarantine predicate
// (functionNeedsControlFlowReleaseQuarantine and
// functionNeedsCleanupFrameReleaseQuarantine), so true keeps the quarantine.
//
// Only statements proven to carry nothing releasable answer false. A statement
// shape this walker cannot decompose reaches the default and rejects.
func releaseQuarantineStmtsMaterializeLifecycle(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			// Position only: no expression and no body to materialise from.
		case *frontend.DropStmt, *frontend.FreeStmt, *frontend.IslandStmt:
			return true
		case *frontend.LetStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.AssignStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.ReturnStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.ThrowStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.ExprStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Expr,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.PrintStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.ExpectStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Cond,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.IfStmt:
			if releaseQuarantineStmtsMaterializeLifecycle(
				value.Then,
				funcs,
				module,
				imports,
			) || releaseQuarantineStmtsMaterializeLifecycle(
				value.Else,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.IfLetStmt:
			if releaseQuarantineStmtsMaterializeLifecycle(
				value.Then,
				funcs,
				module,
				imports,
			) || releaseQuarantineStmtsMaterializeLifecycle(
				value.Else,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.WhileStmt:
			if releaseQuarantineStmtsMaterializeLifecycle(
				value.Body,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.ForRangeStmt:
			if releaseQuarantineExprMaterializesLifecycle(
				value.Start,
				funcs,
				module,
				imports,
			) || releaseQuarantineExprMaterializesLifecycle(
				value.End,
				funcs,
				module,
				imports,
			) || releaseQuarantineExprMaterializesLifecycle(
				value.Iterable,
				funcs,
				module,
				imports,
			) || releaseQuarantineStmtsMaterializeLifecycle(
				value.Body,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.MatchStmt:
			// The scrutinee is evaluated before any arm runs, and a guard is
			// evaluated before its arm body. Both can materialise a lifecycle,
			// so neither may be skipped in favour of the bodies alone.
			if releaseQuarantineExprMaterializesLifecycle(
				value.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
			for _, matchCase := range value.Cases {
				if releaseQuarantineExprMaterializesLifecycle(
					matchCase.Guard,
					funcs,
					module,
					imports,
				) || releaseQuarantineStmtsMaterializeLifecycle(
					matchCase.Body,
					funcs,
					module,
					imports,
				) {
					return true
				}
			}
		case *frontend.UnsafeStmt:
			if releaseQuarantineStmtsMaterializeLifecycle(
				value.Body,
				funcs,
				module,
				imports,
			) {
				return true
			}
		case *frontend.DeferStmt:
			if releaseQuarantineStmtsMaterializeLifecycle(
				value.Body,
				funcs,
				module,
				imports,
			) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// releaseQuarantineExprMaterializesLifecycle reports whether an expression
// materialises a release lifecycle. True is its fail-closed answer for the
// same reason as the statement walker above: it flows straight out of
// functionNeedsControlFlowReleaseQuarantine and
// functionNeedsCleanupFrameReleaseQuarantine as "keep the quarantine".
//
// Only leaves proven to materialise nothing answer false; an expression shape
// this walker cannot decompose reaches the default and rejects.
func releaseQuarantineExprMaterializesLifecycle(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.FloatExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr, *frontend.UnitExpr,
		*frontend.SomePatternExpr, *frontend.EnumCasePatternExpr:
		// Leaves. Naming or reading a value allocates nothing; only the call
		// that produced it can materialise a lifecycle, and that call is
		// walked where it appears.
		return false
	case *frontend.ClosureExpr:
		// The closure body is a separate FuncDecl, so walk it: what it
		// allocates is what this expression materialises. Assuming the worst
		// instead would quarantine every function that merely defines a
		// closure, including one that captures a single Int and allocates
		// nothing. A closure with no body to inspect keeps the fail-closed
		// answer, since nothing here can rule a lifecycle out.
		if value.Decl == nil {
			return true
		}
		return releaseQuarantineStmtsMaterializeLifecycle(
			value.Decl.Body,
			funcs,
			module,
			imports,
		)
	case *frontend.CallExpr:
		name := value.Name
		if resolved, ok := ResolveBuiltinAlias(name); ok {
			name = resolved
		}
		if ownedAllocationSliceBuiltin(name) || name == "core.island_new" {
			return true
		}
		resolved, err := resolveCheckedCallName(
			value.Name,
			funcs,
			module,
			imports,
			value.At,
		)
		if err == nil {
			if sig, ok := funcs[resolved]; ok &&
				(sig.ReleaseLifecycleUnsupported != "" &&
					!scopedIslandScalarCallBoundaryV12(sig, value) ||
					(sig.ReturnType == "island" &&
						semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow") ||
					(isMemoryRawReleaseType(sig.ReturnType) &&
						semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow") ||
					sig.ReturnReleaseDescriptor != nil ||
					sig.ThrowReleaseDescriptor != nil ||
					semanticReleaseRefsPresent(sig.ParamReleaseDescriptors)) {
				return true
			}
		}
		for _, arg := range value.Args {
			if releaseQuarantineExprMaterializesLifecycle(
				arg,
				funcs,
				module,
				imports,
			) {
				return true
			}
		}
		return false
	case *frontend.IndexExpr:
		return releaseQuarantineExprMaterializesLifecycle(
			value.Base,
			funcs,
			module,
			imports,
		) || releaseQuarantineExprMaterializesLifecycle(
			value.Index,
			funcs,
			module,
			imports,
		)
	case *frontend.FieldAccessExpr:
		return releaseQuarantineExprMaterializesLifecycle(
			value.Base,
			funcs,
			module,
			imports,
		)
	case *frontend.BinaryExpr:
		return releaseQuarantineExprMaterializesLifecycle(
			value.Left,
			funcs,
			module,
			imports,
		) || releaseQuarantineExprMaterializesLifecycle(
			value.Right,
			funcs,
			module,
			imports,
		)
	case *frontend.UnaryExpr:
		return releaseQuarantineExprMaterializesLifecycle(
			value.X,
			funcs,
			module,
			imports,
		)
	case *frontend.TryExpr:
		return releaseQuarantineExprMaterializesLifecycle(
			value.X,
			funcs,
			module,
			imports,
		)
	case *frontend.AwaitExpr:
		return releaseQuarantineExprMaterializesLifecycle(
			value.X,
			funcs,
			module,
			imports,
		)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if releaseQuarantineExprMaterializesLifecycle(
				field.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		for _, matchCase := range value.Cases {
			if releaseQuarantineExprMaterializesLifecycle(
				matchCase.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		}
		return false
	case *frontend.CatchExpr:
		for _, catchCase := range value.Cases {
			if releaseQuarantineExprMaterializesLifecycle(
				catchCase.Value,
				funcs,
				module,
				imports,
			) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func semanticReleaseRefsPresent(
	refs []*releasecontract.ReleaseDescriptorRefV1,
) bool {
	for _, ref := range refs {
		if ref != nil {
			return true
		}
	}
	return false
}

func genericFunctionNeedsAggregateReleaseQuarantine(
	fn *frontend.FuncDecl,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil {
		return false
	}
	return genericStmtsContainAggregateConstruction(
		fn.Body,
		types,
		module,
		imports,
	)
}

func genericStmtsContainAggregateConstruction(
	stmts []frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	for _, stmt := range stmts {
		if genericStmtContainsAggregateConstruction(
			stmt,
			types,
			module,
			imports,
		) {
			return true
		}
	}
	return false
}

func genericStmtContainsAggregateConstruction(
	stmt frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		if value.Type.Kind == frontend.TypeRefOptional ||
			value.Type.Kind == frontend.TypeRefArray {
			if _, none := value.Value.(*frontend.NoneLitExpr); !none {
				return true
			}
		}
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		)
	case *frontend.AssignStmt:
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		)
	case *frontend.ReturnStmt:
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		)
	case *frontend.ThrowStmt:
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		)
	case *frontend.PrintStmt:
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		)
	case *frontend.DropStmt:
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		)
	case *frontend.FreeStmt:
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		)
	case *frontend.ExprStmt:
		return genericExprContainsAggregateConstruction(
			value.Expr,
			types,
			module,
			imports,
		)
	case *frontend.IfStmt:
		return genericExprContainsAggregateConstruction(
			value.Cond,
			types,
			module,
			imports,
		) || genericStmtsContainAggregateConstruction(
			value.Then,
			types,
			module,
			imports,
		) || genericStmtsContainAggregateConstruction(
			value.Else,
			types,
			module,
			imports,
		)
	case *frontend.IfLetStmt:
		return genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		) || genericStmtsContainAggregateConstruction(
			value.Then,
			types,
			module,
			imports,
		) || genericStmtsContainAggregateConstruction(
			value.Else,
			types,
			module,
			imports,
		)
	case *frontend.WhileStmt:
		return genericExprContainsAggregateConstruction(
			value.Cond,
			types,
			module,
			imports,
		) || genericStmtsContainAggregateConstruction(
			value.Body,
			types,
			module,
			imports,
		)
	case *frontend.ForRangeStmt:
		return genericExprContainsAggregateConstruction(
			value.Iterable,
			types,
			module,
			imports,
		) || genericStmtsContainAggregateConstruction(
			value.Body,
			types,
			module,
			imports,
		)
	case *frontend.MatchStmt:
		if genericExprContainsAggregateConstruction(
			value.Value,
			types,
			module,
			imports,
		) {
			return true
		}
		for _, matchCase := range value.Cases {
			if genericStmtsContainAggregateConstruction(
				matchCase.Body,
				types,
				module,
				imports,
			) {
				return true
			}
		}
	case *frontend.IslandStmt:
		return genericStmtsContainAggregateConstruction(
			value.Body,
			types,
			module,
			imports,
		)
	case *frontend.UnsafeStmt:
		return genericStmtsContainAggregateConstruction(
			value.Body,
			types,
			module,
			imports,
		)
	case *frontend.DeferStmt:
		return genericStmtsContainAggregateConstruction(
			value.Body,
			types,
			module,
			imports,
		)
	}
	return false
}

func genericExprContainsAggregateConstruction(
	expr frontend.Expr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.StructLitExpr:
		return true
	case *frontend.CallExpr:
		_, caseInfo, enumConstructor, err := resolveEnumCaseConstructorCall(
			value,
			types,
			module,
			imports,
		)
		if err == nil && enumConstructor && len(caseInfo.PayloadTypes) != 0 {
			return true
		}
		for _, arg := range value.Args {
			if genericExprContainsAggregateConstruction(
				arg,
				types,
				module,
				imports,
			) {
				return true
			}
		}
	case *frontend.BinaryExpr:
		return genericExprContainsAggregateConstruction(
			value.Left,
			types,
			module,
			imports,
		) || genericExprContainsAggregateConstruction(
			value.Right,
			types,
			module,
			imports,
		)
	case *frontend.UnaryExpr:
		return genericExprContainsAggregateConstruction(
			value.X,
			types,
			module,
			imports,
		)
	case *frontend.TryExpr:
		return genericExprContainsAggregateConstruction(
			value.X,
			types,
			module,
			imports,
		)
	case *frontend.AwaitExpr:
		return genericExprContainsAggregateConstruction(
			value.X,
			types,
			module,
			imports,
		)
	case *frontend.IndexExpr:
		return genericExprContainsAggregateConstruction(
			value.Base,
			types,
			module,
			imports,
		) || genericExprContainsAggregateConstruction(
			value.Index,
			types,
			module,
			imports,
		)
	case *frontend.FieldAccessExpr:
		return genericExprContainsAggregateConstruction(
			value.Base,
			types,
			module,
			imports,
		)
	case *frontend.MatchExpr:
		for _, matchCase := range value.Cases {
			if genericExprContainsAggregateConstruction(
				matchCase.Value,
				types,
				module,
				imports,
			) {
				return true
			}
		}
	case *frontend.CatchExpr:
		for _, catchCase := range value.Cases {
			if genericExprContainsAggregateConstruction(
				catchCase.Value,
				types,
				module,
				imports,
			) {
				return true
			}
		}
	}
	return false
}

// legacyAggregateTransferProofV1 is the default lane's aggregate transfer
// carve-out: the escape, parameter-transfer, call-result-read, non-owning
// frame and consume-sink proofs. The canonical lane decides those lifecycles
// through the release dataflow alone and never asks it.
func legacyAggregateTransferProofV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	return functionHasCanonicalAggregateParameterTransferV1(
		fn, sig, funcs, types, module, imports,
	) || functionHasCanonicalAggregateCallResultReadV1(
		fn, sig, funcs, types, module, imports,
	) || functionHasCanonicalNonOwningAggregateFrameV1(
		fn, sig, funcs, types, module, imports,
	) || functionClearsAggregateEscapeQuarantineV1(
		fn, sig, funcs, types, module, imports,
	) || functionHasCanonicalAggregateConsumeSinkV1(
		fn, sig, funcs, types, module, imports,
	)
}
