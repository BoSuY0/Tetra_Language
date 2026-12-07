package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func ownedAllocationSliceType(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

// ownedAllocationValueTypeV1 widens the owned allocation value types on the
// canonical lane: a String copied with `.copy()` owns its bytes there. A
// literal or borrowed String has the same type and never gains authority, so
// the widening only matters where a value's authority is already proven.
func ownedAllocationValueTypeV1(typeName string, canonical bool) bool {
	return ownedAllocationSliceType(typeName) || canonical &&
		(typeName == "str" || strings.HasPrefix(typeName, "[]") &&
			!strings.HasSuffix(typeName, "?"))
}

// ownedAllocationKindV1 names an owned allocation value type in diagnostics.
func ownedAllocationKindV1(typeName string) string {
	if typeName == "str" {
		return "String"
	}
	return "slice"
}

func stateCanonicalReleaseV1(state *regionState) bool {
	return state != nil && state.canonicalAggregateReleaseV1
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
	types map[string]*TypeInfo,
) {
	if state == nil {
		return
	}
	for _, param := range params {
		if param.Ownership != "consume" {
			continue
		}
		if param.Type.Name == "str" {
			if state.canonicalAggregateReleaseV1 {
				state.ownedAllocationSlices[param.Name] = true
			}
			continue
		}
		if canonicalOwnedCollectionTypeV1(
			param.Type.Name,
			state.canonicalAggregateReleaseV1,
		) {
			state.ownedAllocationSlices[param.Name] = true
			continue
		}
		if state.canonicalAggregateReleaseV1 {
			_, guardedSum := OwnedAllocationSumLeavesV1(param.Type.Name, types)
			if !guardedSum {
				if leaves, supported := OwnedReleaseGuardedLeavesV2(param.Type.Name, types); supported {
					for _, leaf := range leaves {
						if leaf.TypeName == "island" && len(leaf.Guards) > 1 {
							_, guardedSum = OwnedReleaseSumLeavesV2(param.Type.Name, types)
							break
						}
					}
				}
			}
			if guardedSum {
				// Contract materialization authenticates this consume parameter's
				// descriptor after checking. Exactly one runtime arm is this frame's
				// authority, and a match can lend that active leaf a scoped name.
				state.ownedAllocationSlices[param.Name] = true
				continue
			}
		}
		leaves, supported := ownedAllocationLeavesForStateV2(param.Type.Name, types, state)
		if !supported {
			continue
		}
		for _, leaf := range leaves {
			path := param.Name
			if leaf.Path != "" {
				path += "." + leaf.Path
			}
			state.ownedAllocationSlices[path] = true
		}
	}
}

func bindOwnedAllocationSliceFromExpr(
	target string,
	typeName string,
	valueType string,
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
	defer state.finishHeapEnumFrameBirthV12(
		target, typeName, expr, funcs, types, module, imports,
	)
	if index, taken := expr.(*frontend.IndexExpr); taken && index == state.managedBackingTake &&
		typeName == valueType {
		if info := types[typeName]; info != nil && info.Kind == TypeStruct {
			backing := "[]" + typeName
			if _, managed := CollectionRecordWidth(backing, types); managed {
				clearOwnedAllocationSliceFieldsV1(target, state)
				for _, leaf := range types[backing].CollectionElement.OwnedLeaves {
					state.ownedAllocationSlices[joinResourcePath(target, leaf.Path)] = true
				}
				return
			}
		}
	}
	if call, direct := expr.(*frontend.CallExpr); direct && state.explicitMemoryRuntimeV2 &&
		typeName == valueType {
		if sig, known := ownedAllocationSliceCallSig(call, funcs); known && sig.ReturnType == typeName {
			if _, _, taken := ManagedBackingTakeResult(sig, types); taken {
				clearOwnedAllocationSliceFieldsV1(target, state)
				state.ownedAllocationSlices[target] = true
				return
			}
		}
	}
	if bindClosureAggregateV10(
		target, typeName, valueType, expr, funcs, types, module, imports, state,
	) {
		return
	}
	if bindOwnedStringAggregateV7(
		target, typeName, valueType, expr, funcs, types, module, imports, state,
	) {
		return
	}
	if bindSendTypedOwnedReceiveV2(target, typeName, expr, types, state) {
		return
	}
	if bindIndependentHeapSumResultV3(target, typeName, valueType, expr, funcs, types, state) {
		return
	}
	if bindThrowingHeapSumFrameResultV12(
		target, typeName, valueType, expr, funcs, types, state,
	) {
		return
	}
	if bindThrowingSingleHeapSumResultV3(target, typeName, valueType, expr, funcs, types, state) {
		return
	}
	if bindThrowingHeapStructCatchV4(
		target, typeName, valueType, expr, funcs, types, module, imports, state,
	) {
		return
	}
	if bindOwnedAllocationSumLeavesV1(
		target, typeName, valueType, expr, funcs, types, module, imports, state,
	) {
		return
	}
	bindOwnedAllocationSliceAggregateFieldsV1(
		target,
		typeName,
		expr,
		funcs,
		types,
		module,
		imports,
		state,
	)
	owned := ownedAllocationValueTypeV1(typeName, state.canonicalAggregateReleaseV1) &&
		(ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state) ||
			ownedStringMatchLetAuthorityV17(typeName, expr, state))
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
		return state != nil && state.ownedAllocationSlices[value.Name]
	case *frontend.FieldAccessExpr:
		path, ok := resourcePathForExpr(value)
		return ok && state != nil && state.ownedAllocationSlices[path]
	case *frontend.IndexExpr:
		return state != nil && state.collectionTakeExprs[value]
	case *frontend.BinaryExpr:
		return state != nil && state.stringConcatExprsV12[value]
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
		if stateCanonicalReleaseV1(state) && collectionNewBuiltinV1(value.Name) {
			return true
		}
		if _, ok := canonicalOwnedAllocationSliceBuiltinReturnType(value.Name); ok {
			return true
		}
		if stateCanonicalReleaseV1(state) && canonicalOwnedStringBirthV1(value.Name) {
			return true
		}
		if state != nil && ownedStringRecursiveCallV16(value, state.ownedStringRecursionV16) {
			return true
		}
		sig, ok := ownedAllocationSliceCallSig(value, funcs)
		if !ok || !ownedAllocationValueTypeV1(sig.ReturnType, stateCanonicalReleaseV1(state)) ||
			semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" {
			return false
		}
		return sig.ReturnReleaseDescriptor != nil
	default:
		return false
	}
}

// canonicalOwnedStringBirthV1 names the String builtin that allocates a new
// owner. string_borrow and string_copy_into never create one.
func canonicalOwnedStringBirthV1(name string) bool {
	if resolved, ok := ResolveBuiltinAlias(name); ok {
		name = resolved
	}
	return name == "core.string_copy"
}

// canonicalOwnedStringRvalueV1 reports whether expr itself creates a new owned
// String: a core.string_copy call or a call whose result is an owned String.
func canonicalOwnedStringRvalueV1(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) bool {
	switch value := expr.(type) {
	case *frontend.BinaryExpr:
		return state != nil && state.stringConcatExprsV12[value]
	case *frontend.TryExpr:
		return canonicalOwnedStringRvalueV1(value.X, funcs, module, imports, state)
	case *frontend.AwaitExpr:
		return canonicalOwnedStringRvalueV1(value.X, funcs, module, imports, state)
	case *frontend.CallExpr:
		if !stateCanonicalReleaseV1(state) ||
			!ownedAllocationSliceExprHasAuthority(value, funcs, module, imports, state) {
			return false
		}
		if canonicalOwnedStringBirthV1(value.Name) {
			return true
		}
		sig, ok := ownedAllocationSliceCallSig(value, funcs)
		return ok && sig.ReturnType == "str"
	default:
		return false
	}
}

// rejectCanonicalOwnedStringLeafV1 refuses an owned String, new or held by a
// local, stored into a struct field, an enum payload or an optional. The v2
// lane has no release plan for a String leaf inside another value yet: a new
// allocation would have no owner, and a local owner would be released while
// the outer value still points at it.
func rejectCanonicalOwnedStringLeafV1(
	expr frontend.Expr,
	valueType string,
	targetPhrase string,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if handled, err := checkOwnedStringLeafV7(expr, valueType, state); handled {
		return err
	}
	if !stateCanonicalReleaseV1(state) || valueType != "str" ||
		!ownedAllocationSliceExprHasAuthority(expr, funcs, module, imports, state) {
		return nil
	}
	return ownershipDiagnosticf(
		expr.Pos(),
		("owned String cannot be stored in %s on the memory runtime v2 lane; " +
			"store a literal or a borrowed String instead"),
		targetPhrase,
	)
}

// rejectCanonicalNestedOwnedStringV1 refuses an owned String birth nested in
// a match or catch arm of a value. Only a birth that is the whole value gets
// an owner.
func rejectCanonicalNestedOwnedStringV1(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if ownedStringAggregateConstructionV7(expr, state) || ownedStringBorrowCallV8(expr, state) ||
		ownedStringMatchBirthSyntaxV16(expr, state) {
		return nil
	}
	if !stateCanonicalReleaseV1(state) ||
		canonicalOwnedStringRvalueV1(expr, funcs, module, imports, state) {
		return nil
	}
	culprit := firstOwnedAllocationSliceRvalue(expr, funcs, module, imports, state)
	if culprit == nil || !canonicalOwnedStringRvalueV1(culprit, funcs, module, imports, state) {
		return nil
	}
	return ownershipDiagnosticf(
		culprit.Pos(),
		"owned String rvalue requires an ownership target; bind it to a local String first",
	)
}

func rejectUnboundOwnedAllocationSliceRvalue(
	expr frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if registeredBorrowArgTemporaryV2(expr, state) {
		return nil
	}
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
	if canonicalOwnedStringRvalueV1(culprit, funcs, module, imports, state) {
		return ownershipDiagnosticf(
			culprit.Pos(),
			"owned String rvalue requires an ownership target; bind it to a local String first",
		)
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
	if expr == nil || ownedStringConsumeTemporaryV15(expr, state) {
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
	if err := rejectWholeSumPartialTransferV3(expr, state); err != nil {
		return err
	}
	if !ownedAllocationValueTypeV1(typeName, stateCanonicalReleaseV1(state)) ||
		ownedAllocationSliceExprHasAuthority(
			expr,
			funcs,
			module,
			imports,
			state,
		) {
		return nil
	}
	path, _ := resourcePathForExpr(expr)
	if typeName == "str" {
		if path == "" {
			path = "<String>"
		}
		return ownershipDiagnosticf(
			expr.Pos(),
			("consume parameter of %s requires an owned String for '%s'; " +
				"pass a literal or borrowed String as '.copy()'"),
			targetPhrase,
			path,
		)
	}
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
		!ownedAllocationValueTypeV1(typeName, state.canonicalAggregateReleaseV1) ||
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
	return nil
}

func rejectDeferredOwnedAllocationDrops(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	pos, found := deferredOwnedAllocationDropV1(
		stmts,
		funcs,
		module,
		imports,
		state,
	)
	if !found {
		return nil
	}
	if stateCanonicalReleaseV1(state) {
		if _, closed := conditionalDeferredOwnedSliceFinalizerV1(
			stmts, funcs, module, imports, state,
		); closed {
			return nil
		}
		for _, stmt := range stmts {
			drop, ok := stmt.(*frontend.DropStmt)
			if !ok || !deferredDropHasOwnedAuthorityV1(
				drop,
				funcs,
				module,
				imports,
				state,
			) {
				return ownershipDiagnosticf(
					pos,
					("owned allocation drop in defer must be an unconditional " +
						"top-level cleanup"),
				)
			}
		}
		return nil
	}
	return ownershipDiagnosticf(
		pos,
		("owned allocation drop in defer requires cleanup-frame " +
			"release lowering"),
	)
}

func deferredOwnedAllocationDropV1(
	stmts []frontend.Stmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) (frontend.Position, bool) {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.DropStmt:
			if deferredDropHasOwnedAuthorityV1(
				value,
				funcs,
				module,
				imports,
				state,
			) {
				return value.At, true
			}
		case *frontend.IfStmt:
			if pos, found := deferredOwnedAllocationDropV1(
				value.Then,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
			if pos, found := deferredOwnedAllocationDropV1(
				value.Else,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
		case *frontend.IfLetStmt:
			if pos, found := deferredOwnedAllocationDropV1(
				value.Then,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
			if pos, found := deferredOwnedAllocationDropV1(
				value.Else,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
		case *frontend.WhileStmt:
			if pos, found := deferredOwnedAllocationDropV1(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
		case *frontend.ForRangeStmt:
			if pos, found := deferredOwnedAllocationDropV1(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
		case *frontend.MatchStmt:
			for _, matchCase := range value.Cases {
				if pos, found := deferredOwnedAllocationDropV1(
					matchCase.Body,
					funcs,
					module,
					imports,
					state,
				); found {
					return pos, true
				}
			}
		case *frontend.IslandStmt:
			if pos, found := deferredOwnedAllocationDropV1(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
		case *frontend.UnsafeStmt:
			if pos, found := deferredOwnedAllocationDropV1(
				value.Body,
				funcs,
				module,
				imports,
				state,
			); found {
				return pos, true
			}
		}
	}
	return frontend.Position{}, false
}

func deferredDropHasOwnedAuthorityV1(
	stmt *frontend.DropStmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) bool {
	if stmt == nil {
		return false
	}
	if ownedAllocationSliceExprHasAuthority(
		stmt.Value,
		funcs,
		module,
		imports,
		state,
	) {
		return true
	}
	path, ok := resourcePathForExpr(stmt.Value)
	if !ok || state == nil {
		return false
	}
	for ownedPath, owned := range state.ownedAllocationSlices {
		if owned && ownershipPathPrefix(path, ownedPath) {
			return true
		}
	}
	return false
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
