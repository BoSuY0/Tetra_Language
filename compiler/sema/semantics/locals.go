package semantics

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
)

func collectExprLocals(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	slotIndex *int,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	scopes *scopeInfo,
	globals map[string]GlobalInfo,
) error {
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if err := collectExprLocals(
			e.Value,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		scrutType, err := inferExprTypeForDecl(e.Value, locals, globals, funcs, types, module, imports)
		if err != nil {
			return fmt.Errorf("%s: cannot infer match value type: %v", frontend.FormatPos(e.At), err)
		}
		scrutInfo, err := ensureTypeInfo(scrutType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		if !matchValueTypeAllowed(scrutType, types) {
			return fmt.Errorf("%s: match value must be single-slot", frontend.FormatPos(e.At))
		}
		resultType, err := inferMatchExprType(e, locals, globals, funcs, types, module, imports)
		if err != nil {
			return fmt.Errorf("%s: cannot infer match expression type: %v", frontend.FormatPos(e.At), err)
		}
		resultInfo, err := ensureTypeInfo(resultType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		e.ScrutineeLocal = uniqueHiddenLocal("__match_expr_value", e.At, locals)
		locals[e.ScrutineeLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: scrutInfo.SlotCount,
			TypeName:  scrutType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ScrutineeLocal] = scopes.currentScopeID()
		}
		*slotIndex += scrutInfo.SlotCount
		e.ResultLocal = uniqueHiddenLocal("__match_expr_result", e.At, locals)
		e.ResultType = resultType
		locals[e.ResultLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: resultInfo.SlotCount,
			TypeName:  resultType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ResultLocal] = scopes.currentScopeID()
		}
		*slotIndex += resultInfo.SlotCount
		caseScopeIDs := make([]int, len(e.Cases))
		for i, c := range e.Cases {
			if scopes != nil {
				caseScopeIDs[i] = scopes.enterScope()
			} else {
				caseScopeIDs[i] = regionNone
			}
			if !c.Default {
				if err := collectPatternLocals(
					c.Pattern,
					scrutType,
					locals,
					slotIndex,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if c.Guard != nil {
				if err := collectExprLocals(
					c.Guard,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if err := collectExprLocals(
				c.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
			}
		}
		if scopes != nil {
			scopes.matchExprScopes[e] = caseScopeIDs
		}
	case *frontend.CatchExpr:
		if err := collectExprLocals(
			e.Call,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		resultType, err := inferCatchExprType(e, locals, globals, funcs, types, module, imports)
		if err != nil {
			return fmt.Errorf("%s: cannot infer catch expression type: %v", frontend.FormatPos(e.At), err)
		}
		resultInfo, err := ensureTypeInfo(resultType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		errorInfo, err := ensureTypeInfo(e.ErrorType, types)
		if err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(e.At), err)
		}
		e.ErrorLocal = uniqueHiddenLocal("__catch_error", e.At, locals)
		locals[e.ErrorLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: errorInfo.SlotCount,
			TypeName:  e.ErrorType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ErrorLocal] = scopes.currentScopeID()
		}
		*slotIndex += errorInfo.SlotCount
		if !throwingOwnedStringCatchMarkerV12(e.ResultLocal) {
			e.ResultLocal = uniqueHiddenLocal("__catch_result", e.At, locals)
		} else if _, duplicate := locals[e.ResultLocal]; duplicate {
			return fmt.Errorf(
				"%s: duplicate compiler-owned catch result anchor",
				frontend.FormatPos(e.At),
			)
		}
		e.ResultType = resultType
		locals[e.ResultLocal] = LocalInfo{
			Base:      *slotIndex,
			SlotCount: resultInfo.SlotCount,
			TypeName:  resultType,
			Mutable:   false,
		}
		if scopes != nil {
			scopes.localScopes[e.ResultLocal] = scopes.currentScopeID()
		}
		*slotIndex += resultInfo.SlotCount
		caseScopeIDs := make([]int, len(e.Cases))
		for i, c := range e.Cases {
			if scopes != nil {
				caseScopeIDs[i] = scopes.enterScope()
			} else {
				caseScopeIDs[i] = regionNone
			}
			if !c.Default {
				if err := collectPatternLocals(
					c.Pattern,
					e.ErrorType,
					locals,
					slotIndex,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if c.Guard != nil {
				if err := collectExprLocals(
					c.Guard,
					locals,
					slotIndex,
					funcs,
					types,
					module,
					imports,
					scopes,
					globals,
				); err != nil {
					return err
				}
			}
			if err := collectExprLocals(
				c.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
			if scopes != nil {
				scopes.exitScope()
			}
		}
		if scopes != nil {
			scopes.catchExprScopes[e] = caseScopeIDs
		}
	case *frontend.UnaryExpr:
		return collectExprLocals(e.X, locals, slotIndex, funcs, types, module, imports, scopes, globals)
	case *frontend.BinaryExpr:
		if err := collectExprLocals(
			e.Left,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		return collectExprLocals(
			e.Right,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		)
	case *frontend.CallExpr:
		if sig, err := resolveCallSigForInference(e, funcs, module, imports); err == nil {
			for index, arg := range e.Args {
				if index < len(sig.ParamTypes) {
					applyCallTypeExpectation(arg, e.Name, index, sig.ParamTypes[index])
				}
			}
		}
		if enumType, caseInfo, ok, err := resolveEnumCaseConstructorCall(
			e,
			types,
			module,
			imports,
		); err != nil {
			return err
		} else if ok {
			for i, arg := range e.Args {
				if i < len(caseInfo.PayloadTypes) {
					applyTypeExpectation(arg, caseInfo.PayloadTypes[i])
				}
				if i >= len(caseInfo.PayloadFunctionTypes) || !caseInfo.PayloadFunctionTypes[i] {
					continue
				}
				if closure, ok := arg.(*frontend.ClosureExpr); ok {
					label := fmt.Sprintf("%s.%s[%d]", displayTypeName(enumType, module), caseInfo.Name, i+1)
					if err := configureClosureCaptures(
						closure,
						locals,
						funcs,
						types,
						module,
						callableBoundaryEnumPayload,
						true,
						functionTypedClosureCaptureBoundaryPhrase("function-typed assignment", label),
					); err != nil {
						return err
					}
				}
			}
		}
		if len(e.ArgLabels) == len(e.Args) {
			allLabeled := len(e.Args) > 0
			byLabel := make(map[string]frontend.Expr, len(e.Args))
			for i, label := range e.ArgLabels {
				if label == "" {
					allLabeled = false
					break
				}
				byLabel[label] = e.Args[i]
			}
			if allLabeled {
				typeRef := frontend.TypeRef{At: e.At, Kind: frontend.TypeRefNamed, Name: e.Name}
				if typeName, err := resolveTypeName(&typeRef, module, imports); err == nil {
					if info, ok := types[typeName]; ok && info.Kind == TypeStruct {
						for _, field := range info.Fields {
							if !field.FunctionTypeValue {
								continue
							}
							arg, ok := byLabel[field.Name]
							if !ok {
								continue
							}
							if closure, ok := arg.(*frontend.ClosureExpr); ok {
								label := fmt.Sprintf("%s.%s", displayTypeName(typeName, module), field.Name)
								if err := configureClosureCaptures(
									closure,
									locals,
									funcs,
									types,
									module,
									callableBoundaryStructField,
									true,
									functionTypedClosureCaptureBoundaryPhrase("function-typed assignment", label),
								); err != nil {
									return err
								}
							}
						}
					}
				}
			}
		}
		for _, arg := range e.Args {
			if err := collectExprLocals(
				arg,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		}
	case *frontend.StructLitExpr:
		typeName, err := resolveTypeName(&e.Type, module, imports)
		if err != nil {
			return err
		}
		if info, ok := types[typeName]; ok && info.Kind == TypeStruct {
			fieldsByName := map[string]FieldInfo{}
			for _, field := range info.Fields {
				fieldsByName[field.Name] = field
			}
			for _, field := range e.Fields {
				fieldInfo, ok := fieldsByName[field.Name]
				if !ok || !fieldInfo.FunctionTypeValue {
					continue
				}
				if closure, ok := field.Value.(*frontend.ClosureExpr); ok {
					label := fmt.Sprintf("%s.%s", displayTypeName(typeName, module), fieldInfo.Name)
					if err := configureClosureCaptures(
						closure,
						locals,
						funcs,
						types,
						module,
						callableBoundaryStructField,
						true,
						functionTypedClosureCaptureBoundaryPhrase("function-typed assignment", label),
					); err != nil {
						return err
					}
				}
			}
		}
		for _, field := range e.Fields {
			if err := collectExprLocals(
				field.Value,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			); err != nil {
				return err
			}
		}
	case *frontend.FieldAccessExpr:
		if e.Base != nil {
			return collectExprLocals(
				e.Base,
				locals,
				slotIndex,
				funcs,
				types,
				module,
				imports,
				scopes,
				globals,
			)
		}
	case *frontend.IndexExpr:
		if err := collectExprLocals(
			e.Base,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		); err != nil {
			return err
		}
		return collectExprLocals(
			e.Index,
			locals,
			slotIndex,
			funcs,
			types,
			module,
			imports,
			scopes,
			globals,
		)
	case *frontend.TryExpr:
		return collectExprLocals(e.X, locals, slotIndex, funcs, types, module, imports, scopes, globals)
	case *frontend.AwaitExpr:
		return collectExprLocals(e.X, locals, slotIndex, funcs, types, module, imports, scopes, globals)
	}
	return nil
}

func collectPatternLocals(
	pattern frontend.Expr,
	scrutType string,
	locals map[string]LocalInfo,
	slotIndex *int,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	scopes *scopeInfo,
	globals map[string]GlobalInfo,
) error {
	if frontend.RichPattern(pattern) {
		return collectRichPatternLocals(pattern, scrutType, locals, slotIndex, types, module, imports,
			scopes, globals)
	}
	info, err := ensureTypeInfo(scrutType, types)
	if err != nil {
		return err
	}
	switch pat := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind != TypeOptional {
			return fmt.Errorf("%s: some pattern requires optional match value", frontend.FormatPos(pat.At))
		}
		if _, exists := globals[pat.Name]; exists {
			return fmt.Errorf(
				"%s: local '%s' conflicts with global '%s'",
				frontend.FormatPos(pat.At),
				pat.Name,
				pat.Name,
			)
		}
		elemInfo, err := ensureTypeInfo(info.ElemType, types)
		if err != nil {
			return err
		}
		if err := collectScopedLocal(
			pat.Name,
			LocalInfo{
				Base:      *slotIndex,
				SlotCount: elemInfo.SlotCount,
				TypeName:  info.ElemType,
				Mutable:   false,
			},
			pat.At,
			locals,
			slotIndex,
			scopes,
		); err != nil {
			return err
		}
	case *frontend.EnumCasePatternExpr:
		caseType, caseInfo, found, err := resolveEnumCasePattern(pat, types, module, imports)
		if err != nil {
			return err
		}
		if !found || caseType != scrutType {
			return fmt.Errorf("%s: enum pattern type mismatch", frontend.FormatPos(pat.At))
		}
		if err := validateEnumCasePatternPayload(pat, caseType, caseInfo, module); err != nil {
			return err
		}
		for i, binding := range pat.Bindings {
			if _, exists := globals[binding]; exists {
				return fmt.Errorf(
					"%s: local '%s' conflicts with global '%s'",
					frontend.FormatPos(pat.At),
					binding,
					binding,
				)
			}
			localInfo := LocalInfo{
				Base:      *slotIndex,
				SlotCount: caseInfo.PayloadSlots[i],
				TypeName:  caseInfo.PayloadTypes[i],
				Mutable:   false,
			}
			if i < len(caseInfo.PayloadFunctionTypes) && caseInfo.PayloadFunctionTypes[i] {
				localInfo = functionLocalInfoForEnumPayload(caseInfo, i, FunctionFieldInfo{})
				localInfo.Base = *slotIndex
				localInfo.SlotCount = caseInfo.PayloadSlots[i]
				localInfo.TypeName = caseInfo.PayloadTypes[i]
			}
			if err := collectScopedLocal(binding, localInfo, pat.At, locals, slotIndex, scopes); err != nil {
				return err
			}
		}
	}
	return nil
}
