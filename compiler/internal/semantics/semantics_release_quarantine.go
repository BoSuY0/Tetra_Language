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
			needsSignatureQuarantine :=
				functionSignatureNeedsAggregateReleaseQuarantine(
					sig,
					types,
				) || genericFunctionSignatureMayCarryAggregateAuthority(fn)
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
	if ownedAllocationSliceType(typeName) {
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
) bool {
	if fn == nil || !releaseQuarantineStmtsContainControlFlow(fn.Body) {
		return false
	}
	if HasCanonicalAllocationEarlyReturnV1(fn, sig, types) {
		return false
	}
	if HasCanonicalRawTryReleaseWithCallsV3(fn, sig, funcs) {
		return false
	}
	if functionHasCanonicalLoopLocalAllocationDropLifecycle(
		fn,
		sig,
		funcs,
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

// functionHasCanonicalLoopLocalAllocationDropLifecycle is the bounded loop
// shape admitted by the v1 release proof. Each owned allocation is born and
// explicitly dropped in the same straight-line while body. Therefore the
// header, the zero-iteration exit, and the backedge all carry no live owner.
// Other shapes require their own release proof or stay quarantined.
func functionHasCanonicalLoopLocalAllocationDropLifecycle(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async || sig.ThrowsType != "" ||
		(ownedAllocationSliceType(sig.ReturnType) &&
			semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow") {
		return false
	}
	for index, ownership := range sig.ParamOwnership {
		if index >= len(sig.ParamTypes) {
			continue
		}
		normalized := semanticNormalizeOwnership(ownership)
		if sig.ParamTypes[index] == "island" &&
			(normalized == "consume" || normalized == "inout") {
			return false
		}
		if normalized == "consume" && ownedAllocationSliceType(sig.ParamTypes[index]) {
			return false
		}
	}
	var loop *frontend.WhileStmt
	outer := make([]frontend.Stmt, 0, len(fn.Body))
	for _, stmt := range fn.Body {
		if candidate, ok := stmt.(*frontend.WhileStmt); ok {
			if loop != nil {
				return false
			}
			loop = candidate
			continue
		}
		outer = append(outer, stmt)
	}
	if loop == nil || releaseQuarantineExprMaterializesLifecycle(
		loop.Cond, funcs, module, imports,
	) || releaseQuarantineStmtsMaterializeLifecycle(
		outer, funcs, module, imports,
	) {
		return false
	}
	return whileBodyHasCanonicalLoopLocalAllocationDropLifecycle(
		loop.Body,
		funcs,
		module,
		imports,
	)
}

func whileBodyHasCanonicalLoopLocalAllocationDropLifecycle(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) bool {
	found := false
	for index := 0; index < len(stmts); index++ {
		switch stmts[index].(type) {
		case *frontend.ReturnStmt, *frontend.ThrowStmt, *frontend.BreakStmt,
			*frontend.ContinueStmt, *frontend.DeferStmt, *frontend.UnsafeStmt,
			*frontend.IslandStmt:
			return false
		}
		let, ok := stmts[index].(*frontend.LetStmt)
		if !ok || !canonicalOwnedAllocationCall(let.Value) {
			if releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmts[index]}) ||
				releaseQuarantineStmtsMaterializeLifecycle(
					[]frontend.Stmt{stmts[index]}, funcs, module, imports,
				) {
				return false
			}
			continue
		}
		if index+1 >= len(stmts) || !canonicalDropOf(stmts[index+1], let.Name) {
			return false
		}
		found = true
		index++
	}
	return found
}

func canonicalOwnedAllocationCall(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	name := call.Name
	if resolved, ok := ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		return true
	default:
		return false
	}
}

func canonicalDropOf(stmt frontend.Stmt, name string) bool {
	drop, ok := stmt.(*frontend.DropStmt)
	if !ok {
		return false
	}
	ident, ok := drop.Value.(*frontend.IdentExpr)
	return ok && ident.Name == name
}

func functionNeedsCleanupFrameReleaseQuarantine(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || (!sig.Async && sig.ThrowsType == "") {
		return false
	}
	if HasCanonicalRawTryReleaseWithCallsV3(fn, sig, funcs) {
		return false
	}
	for index, ownership := range sig.ParamOwnership {
		if ownership != "consume" || index >= len(sig.ParamTypes) {
			continue
		}
		typeName := sig.ParamTypes[index]
		if typeName == "island" || ownedAllocationSliceType(typeName) ||
			typeContainsOwnedAllocationSlice(typeName, types, nil) {
			return true
		}
	}
	if semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" &&
		(sig.ReturnType == "island" || ownedAllocationSliceType(sig.ReturnType) ||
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
			if releaseQuarantineExprContainsControlFlow(value.Value) {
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
		}
	}
	return false
}

func releaseQuarantineExprContainsControlFlow(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.MatchExpr, *frontend.CatchExpr:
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
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if releaseQuarantineExprContainsControlFlow(field.Value) {
				return true
			}
		}
	case *frontend.IndexExpr:
		return releaseQuarantineExprContainsControlFlow(value.Base) ||
			releaseQuarantineExprContainsControlFlow(value.Index)
	case *frontend.FieldAccessExpr:
		return releaseQuarantineExprContainsControlFlow(value.Base)
	}
	return false
}

func releaseQuarantineStmtsMaterializeLifecycle(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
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
			for _, matchCase := range value.Cases {
				if releaseQuarantineStmtsMaterializeLifecycle(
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
		}
	}
	return false
}

func releaseQuarantineExprMaterializesLifecycle(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) bool {
	switch value := expr.(type) {
	case nil:
		return false
	case *frontend.CallExpr:
		name := value.Name
		if resolved, ok := ResolveBuiltinAlias(name); ok {
			name = resolved
		}
		if ownedAllocationSliceBuiltin(name) || name == "core.island_new" ||
			name == memoryRawAllocatorIntrinsic || name == memoryRawAllocateIntrinsic ||
			name == memoryRawFreeIntrinsic {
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
				(sig.ReleaseLifecycleUnsupported != "" ||
					(sig.ReturnType == "island" &&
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
	}
	return false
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
