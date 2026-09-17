package semantics

import "tetra_language/compiler/internal/frontend"

func ownedAllocationSliceType(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

func ownedAllocationSliceBuiltin(name string) bool {
	if resolved, ok := ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool",
		"core.slice_copy_u8", "core.slice_copy_u16", "core.slice_copy_i32",
		"core.slice_copy_bool":
		return true
	default:
		return false
	}
}

func canonicalOwnedAllocationSliceBuiltinReturnType(name string) (string, bool) {
	switch name {
	case "core.make_u8", "core.slice_copy_u8":
		return "[]u8", true
	case "core.make_u16", "core.slice_copy_u16":
		return "[]u16", true
	case "core.make_i32", "core.slice_copy_i32":
		return "[]i32", true
	case "core.make_bool", "core.slice_copy_bool":
		return "[]bool", true
	default:
		return "", false
	}
}

func genericOwnedAllocationSliceReturnProven(
	fn *frontend.FuncDecl,
	typeName string,
) bool {
	if fn == nil || len(fn.TypeParams) == 0 ||
		!ownedAllocationSliceType(typeName) || len(fn.Body) != 1 {
		return false
	}
	ret, ok := fn.Body[0].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	return genericOwnedAllocationSliceReturnExprProven(ret.Value, typeName)
}

func genericOwnedAllocationSliceReturnExprProven(
	expr frontend.Expr,
	typeName string,
) bool {
	switch value := expr.(type) {
	case *frontend.TryExpr:
		return genericOwnedAllocationSliceReturnExprProven(value.X, typeName)
	case *frontend.AwaitExpr:
		return genericOwnedAllocationSliceReturnExprProven(value.X, typeName)
	case *frontend.CallExpr:
		returnType, ok := canonicalOwnedAllocationSliceBuiltinReturnType(value.Name)
		return ok && returnType == typeName
	default:
		return false
	}
}

func initOwnedAllocationSliceParams(
	params []frontend.ParamDecl,
	state *regionState,
) {
	if state == nil {
		return
	}
	for _, param := range params {
		if !ownedAllocationSliceType(param.Type.Name) || param.Ownership != "consume" {
			continue
		}
		state.ownedAllocationSlices[param.Name] = true
	}
}

func bindOwnedAllocationSliceFromExpr(
	target string,
	typeName string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) {
	if state == nil || target == "" {
		return
	}
	if !ownedAllocationSliceType(typeName) {
		moveOwnedAllocationTreeFromPath(target, typeName, expr, types, state)
		return
	}
	owned := ownedAllocationSliceType(typeName) &&
		ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state)
	delete(state.ownedAllocationSlices, target)
	if !owned {
		return
	}
	state.ownedAllocationSlices[target] = true
	if source, ok := resourcePathForExpr(expr); ok && source != target {
		markConsumedResourceValue(source, typeName, types, state, expr.Pos())
		delete(state.ownedAllocationSlices, source)
	}
}

func ownedAllocationSliceExprHasAuthority(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) bool {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return ownedAllocationPathHasAuthority(value.Name, state)
	case *frontend.FieldAccessExpr:
		path, ok := resourcePathForExpr(value)
		return ok && ownedAllocationPathHasAuthority(path, state)
	case *frontend.TryExpr:
		return ownedAllocationSliceExprHasAuthority(
			value.X,
			funcs,
			module,
			imports,
			state,
		)
	case *frontend.AwaitExpr:
		return ownedAllocationSliceExprHasAuthority(
			value.X,
			funcs,
			module,
			imports,
			state,
		)
	case *frontend.CallExpr:
		if _, ok := canonicalOwnedAllocationSliceBuiltinReturnType(value.Name); ok {
			return true
		}
		sig, ok := ownedAllocationSliceCallSig(value, funcs)
		if !ok || !ownedAllocationSliceType(sig.ReturnType) ||
			semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
			return false
		}
		return sig.ReturnReleaseDescriptor != nil
	default:
		return false
	}
}

func rejectUnboundOwnedAllocationSliceRvalue(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	culprit := firstOwnedAllocationSliceRvalue(
		expr,
		funcs,
		module,
		imports,
		state,
	)
	if culprit == nil {
		return nil
	}
	return ownershipDiagnosticf(
		culprit.Pos(),
		("owned allocation slice rvalue requires an ownership target; " +
			"bind, return, consume, or drop the value directly"),
	)
}

func firstOwnedAllocationSliceRvalue(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) frontend.Expr {
	if expr == nil {
		return nil
	}
	if call, ok := expr.(*frontend.CallExpr); ok &&
		ownedAllocationSliceExprHasAuthority(
			call,
			funcs,
			module,
			imports,
			state,
		) {
		return call
	}
	children := make([]frontend.Expr, 0, 4)
	switch value := expr.(type) {
	case *frontend.BinaryExpr:
		children = append(children, value.Left, value.Right)
	case *frontend.UnaryExpr:
		children = append(children, value.X)
	case *frontend.TryExpr:
		children = append(children, value.X)
	case *frontend.AwaitExpr:
		children = append(children, value.X)
	case *frontend.CallExpr:
		children = append(children, value.Args...)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			children = append(children, field.Value)
		}
	case *frontend.FieldAccessExpr:
		children = append(children, value.Base)
	case *frontend.IndexExpr:
		children = append(children, value.Base, value.Index)
	case *frontend.MatchExpr:
		children = append(children, value.Value)
		for _, matchCase := range value.Cases {
			children = append(
				children,
				matchCase.Guard,
				matchCase.Value,
			)
		}
	case *frontend.CatchExpr:
		children = append(children, value.Call)
		for _, catchCase := range value.Cases {
			children = append(
				children,
				catchCase.Guard,
				catchCase.Value,
			)
		}
	}
	for _, child := range children {
		if culprit := firstOwnedAllocationSliceRvalue(
			child,
			funcs,
			module,
			imports,
			state,
		); culprit != nil {
			return culprit
		}
	}
	return nil
}

func requireOwnedAllocationSliceConsumeAuthority(
	expr frontend.Expr,
	typeName string,
	targetPhrase string,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if !ownedAllocationSliceType(typeName) || ownedAllocationSliceExprHasAuthority(
		expr,
		funcs,
		module,
		imports,
		state,
	) {
		return nil
	}
	path, _ := resourcePathForExpr(expr)
	if path == "" {
		path = "<slice>"
	}
	return ownershipDiagnosticf(
		expr.Pos(),
		("consume parameter of %s requires owned allocation authority for '%s'; " +
			"pass island/raw/borrowed slices through borrow or a region-specific API"),
		targetPhrase,
		path,
	)
}

func rejectFunctionTypedOwnedAllocationSliceConsume(
	expr frontend.Expr,
	typeName string,
) error {
	if !ownedAllocationSliceType(typeName) {
		return nil
	}
	return ownershipDiagnosticf(
		expr.Pos(),
		("owned slice consume through function-typed call is unsupported until " +
			"authenticated function-type release ABI is available"),
	)
}

func rejectOwnedAllocationSliceBorrowOverwrite(
	targetPath string,
	typeName string,
	valueRegion int,
	state *regionState,
	pos frontend.Position,
) error {
	if state == nil || targetPath == "" ||
		!ownedAllocationSliceType(typeName) ||
		!state.ownedAllocationSlices[targetPath] {
		return nil
	}
	owner, borrowed := state.borrowedParamOwner(valueRegion)
	if !borrowed || owner == "" {
		return nil
	}
	if source, ok := state.ownershipAliasSource(owner); ok {
		owner = source
	}
	if !ownershipAccessPathsAlias(targetPath, owner) &&
		!state.resourcePathsAlias(targetPath, owner) {
		return nil
	}
	return ownershipDiagnosticf(
		pos,
		("owned slice overwrite would retain a borrow from the released allocation; " +
			"copy the view or store it under a different owner"),
	)
}

func ownedAllocationSliceAssignmentPreservesAllocation(
	targetPath string,
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) bool {
	if targetPath == "" || !ownedAllocationSliceExprHasAuthority(
		expr,
		funcs,
		module,
		imports,
		state,
	) {
		return false
	}
	source, ok := resourcePathForExpr(expr)
	return ok && source == targetPath
}

func rejectFunctionTypedOwnedAllocationSliceReturn(
	typeName string,
	ownership string,
	pos frontend.Position,
	callPhrase string,
) error {
	if !ownedAllocationSliceType(typeName) ||
		semanticNormalizeOwnership(ownership) == "borrow" {
		return nil
	}
	return ownershipDiagnosticf(
		pos,
		("owned slice return through %s is unsupported until authenticated " +
			"function-type return release ABI is available"),
		callPhrase,
	)
}

func rejectFunctionTypedOwnedAllocationSliceThrow(
	typeName string,
	pos frontend.Position,
	callPhrase string,
) error {
	if !ownedAllocationSliceType(typeName) {
		return nil
	}
	return ownershipDiagnosticf(
		pos,
		("owned slice throw through %s is unsupported until authenticated " +
			"function-type throw release ABI is available"),
		callPhrase,
	)
}

func rejectDeferredOwnedAllocationDrops(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.DropStmt:
			if ownedAllocationSliceExprHasAuthority(
				value.Value,
				funcs,
				module,
				imports,
				state,
			) {
				return ownershipDiagnosticf(
					value.At,
					("owned allocation drop in defer requires cleanup-frame " +
						"release lowering"),
				)
			}
		case *frontend.IfStmt:
			if err := rejectDeferredOwnedAllocationDrops(
				value.Then,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := rejectDeferredOwnedAllocationDrops(
				value.Else,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.IfLetStmt:
			if err := rejectDeferredOwnedAllocationDrops(
				value.Then,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
			if err := rejectDeferredOwnedAllocationDrops(
				value.Else,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.WhileStmt:
			if err := rejectDeferredOwnedAllocationDrops(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.ForRangeStmt:
			if err := rejectDeferredOwnedAllocationDrops(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.MatchStmt:
			for _, matchCase := range value.Cases {
				if err := rejectDeferredOwnedAllocationDrops(
					matchCase.Body,
					funcs,
					module,
					imports,
					state,
				); err != nil {
					return err
				}
			}
		case *frontend.IslandStmt:
			if err := rejectDeferredOwnedAllocationDrops(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		case *frontend.UnsafeStmt:
			if err := rejectDeferredOwnedAllocationDrops(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func ownedAllocationSliceCallSig(
	call *frontend.CallExpr,
	funcs map[string]FuncSig,
) (FuncSig, bool) {
	if call == nil {
		var zero FuncSig
		return zero, false
	}
	sig, ok := funcs[call.Name]
	return sig, ok
}
