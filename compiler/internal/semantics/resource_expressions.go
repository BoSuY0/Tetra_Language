package semantics

import (
	"fmt"
	"sort"
	"tetra_language/compiler/internal/frontend"
)

// checkCallExprWithEffects intentionally keeps call validation in one ordered
// path: resolve local/builtin/imported targets, enforce semantic clauses and
// effects, validate async/throw context, then check arguments, ownership, and
// resource provenance before returning type and region metadata.

func checkResourceCallArg(
	resolved string,
	paramType string,
	arg frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if !isResourceHandleType(paramType) {
		return nil
	}
	source, err := resourceSourceForExpr(arg, funcs, module, imports, state)
	if err != nil {
		return err
	}
	if source.ambiguous {
		return ownershipDiagnosticf(
			arg.Pos(),
			"resource expression mixes resource provenance",
		)
	}
	if source.unknown {
		name, _ := resourcePathForExpr(arg)
		if name == "" {
			name = "<resource>"
		}
		return ownershipDiagnosticf(
			arg.Pos(),
			"ambiguous resource provenance for '%s' after control-flow merge",
			name,
		)
	}
	if !source.known {
		return nil
	}
	if paramType == "task.group" && resolved == "core.task_group_status" {
		return state.checkResourceFinalizationAllowed(source.name, arg.Pos(), "closed")
	}
	return state.checkResourceFinalizationAllowed(source.name, arg.Pos())
}

func markCallFinalizedResources(
	resolved string,
	call *frontend.CallExpr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) {
	if state == nil || call == nil || len(call.Args) == 0 {
		return
	}
	switch resolved {
	case "core.task_join_i32", "core.task_join_result_i32":
		markTaskHandleJoined(call.Args[0], funcs, module, imports, state)
	case "core.task_group_close":
		if source, err := resourceSourceForExpr(
			call.Args[0],
			funcs,
			module,
			imports,
			state,
		); err == nil &&
			source.known {
			state.markResourceFinalizedAliases(
				source.name,
				"closed",
				call.Args[0].Pos(),
			)
		}
	}
}

func markTaskHandleJoined(
	arg frontend.Expr,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	state *regionState,
) {
	if state == nil {
		return
	}
	if source, err := resourceSourceForExpr(arg, funcs, module, imports, state); err == nil &&
		source.known {
		state.markResourceFinalizedAliases(source.name, "joined", arg.Pos())
	}
}

func borrowedOwnerForRegion(regionID int, state *regionState) (string, bool) {
	if state == nil || regionID == regionNone || regionID == regionUnknown {
		return "", false
	}
	if borrowedName, borrowed := state.borrowedParamOwner(regionID); borrowed {
		return borrowedName, true
	}
	return "", false
}

func borrowedOwnerFromExpr(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, bool, error) {
	if explicitCopyResultExpr(expr) {
		return "", false, nil
	}
	tname, regionID, err := checkExprWithEffects(
		expr,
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
		return "", false, err
	}
	if explicitCopyResultExpr(expr) {
		return "", false, nil
	}
	borrowedName, borrowed := borrowedOwnerForRegion(regionID, state)
	if borrowed {
		return borrowedName, true, nil
	}
	if typeMayContainRegion(tname, types) {
		owners := map[string]struct{}{}
		for _, leafRegion := range regionTreeForExpr(tname, expr, regionID, types, state) {
			if borrowedName, borrowed := borrowedOwnerForRegion(leafRegion, state); borrowed {
				owners[borrowedName] = struct{}{}
			}
		}
		if len(owners) > 0 {
			names := make([]string, 0, len(owners))
			for name := range owners {
				names = append(names, name)
			}
			sort.Strings(names)
			return names[0], true, nil
		}
	}
	if tname == "ptr" {
		borrowedName, borrowed := borrowedPtrOwnerFromExpr(expr, state, nil)
		return borrowedName, borrowed, nil
	}
	if typeMayContainPtr(tname, types) {
		if borrowedName, borrowed := borrowedPtrOwnerFromExpr(expr, state, nil); borrowed {
			return borrowedName, true, nil
		}
	}
	return borrowedName, borrowed, nil
}

func explicitCopyResultExpr(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	if method, ok := syntheticViewMethodName(call.Name); ok {
		return method == "copy"
	}
	if _, method, ok := sliceViewMethodParts(call.Name); ok {
		return method == "copy"
	}
	name := call.Name
	if target, ok := ResolveBuiltinAlias(name); ok {
		name = target
	}
	return isExplicitCopyBuiltin(name)
}

func checkBorrowedEscape(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
	format func(string) error,
) error {
	if expr == nil {
		return nil
	}
	if handled, err := checkBorrowedEscapeAggregateConstructor(
		expr,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
		effects,
		analysis,
		format,
	); handled ||
		err != nil {
		return err
	}
	if borrowedName, borrowed, err := borrowedOwnerFromExpr(
		expr,
		locals,
		globals,
		funcs,
		types,
		module,
		imports,
		state,
		effects,
		analysis,
	); err != nil {
		return err
	} else if borrowed {
		return format(borrowedName)
	}
	if lit, ok := expr.(*frontend.StructLitExpr); ok {
		for _, field := range lit.Fields {
			if err := checkBorrowedEscape(
				field.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
				format,
			); err != nil {
				return err
			}
		}
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		if _, caseInfo, found, err := resolveEnumCaseConstructorCall(
			call,
			types,
			module,
			imports,
		); err != nil {
			return err
		} else if found {
			for i, arg := range call.Args {
				if i >= len(caseInfo.PayloadTypes) {
					break
				}
				if err := checkBorrowedEscape(
					arg,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					format,
				); err != nil {
					return err
				}
			}
		} else if len(call.Args) > 0 && len(call.ArgLabels) == len(call.Args) {
			allLabels := true
			for _, label := range call.ArgLabels {
				if label == "" {
					allLabels = false
					break
				}
			}
			typeRef := frontend.TypeRef{At: call.At, Kind: frontend.TypeRefNamed, Name: call.Name}
			resolvedType, err := resolveTypeName(&typeRef, module, imports)
			if err == nil && allLabels {
				if info, ok := types[resolvedType]; ok && info.Kind == TypeStruct {
					for _, arg := range call.Args {
						if err := checkBorrowedEscape(
							arg,
							locals,
							globals,
							funcs,
							types,
							module,
							imports,
							state,
							effects,
							analysis,
							format,
						); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	if fieldAccess, ok := expr.(*frontend.FieldAccessExpr); ok {
		if _, _, enumCase, err := resolveEnumCaseExpr(
			fieldAccess,
			locals,
			globals,
			types,
			module,
			imports,
		); err != nil {
			return err
		} else if enumCase {
			return nil
		}
		if err := checkBorrowedEscape(
			fieldAccess.Base,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
			format,
		); err != nil {
			return err
		}
	}
	if idx, ok := expr.(*frontend.IndexExpr); ok {
		if err := checkBorrowedEscape(
			idx.Base,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
			format,
		); err != nil {
			return err
		}
	}
	if match, ok := expr.(*frontend.MatchExpr); ok {
		for _, c := range match.Cases {
			if err := checkBorrowedEscape(
				c.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
				format,
			); err != nil {
				return err
			}
		}
	}
	if catch, ok := expr.(*frontend.CatchExpr); ok {
		caseScopes := state.catchExprScopes[catch]
		for i, c := range catch.Cases {
			caseScopeID := regionNone
			if i < len(caseScopes) {
				caseScopeID = caseScopes[i]
			}
			if caseScopeID == regionNone {
				caseScopeID = patternBindingScopeID(c.Pattern, state)
			}
			if err := withActiveScope(state, caseScopeID, func() error {
				return checkBorrowedEscape(
					c.Value,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					format,
				)
			}); err != nil {
				return err
			}
		}
	}
	if _, ok := expr.(*frontend.TryExpr); ok {
		return nil
	}
	if _, ok := expr.(*frontend.AwaitExpr); ok {
		return nil
	}
	if unary, ok := expr.(*frontend.UnaryExpr); ok {
		return checkBorrowedEscape(
			unary.X,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
			format,
		)
	}
	if binary, ok := expr.(*frontend.BinaryExpr); ok {
		if err := checkBorrowedEscape(
			binary.Left,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
			format,
		); err != nil {
			return err
		}
		return checkBorrowedEscape(
			binary.Right,
			locals,
			globals,
			funcs,
			types,
			module,
			imports,
			state,
			effects,
			analysis,
			format,
		)
	}
	return nil
}

func checkBorrowedEscapeAggregateConstructor(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
	format func(string) error,
) (bool, error) {
	switch e := expr.(type) {
	case *frontend.StructLitExpr:
		typeName, err := resolveTypeName(&e.Type, module, imports)
		if err != nil {
			return true, err
		}
		info, ok := types[typeName]
		if !ok || info.Kind != TypeStruct {
			return false, nil
		}
		for _, field := range e.Fields {
			fieldInfo, ok := info.FieldMap[field.Name]
			if !ok || !borrowedEscapeShouldInspect(fieldInfo.TypeName, types) {
				continue
			}
			if err := checkBorrowedEscape(
				field.Value,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
				state,
				effects,
				analysis,
				format,
			); err != nil {
				return true, err
			}
		}
		return true, nil
	case *frontend.CallExpr:
		if e.ResolvedType == "" {
			return false, nil
		}
		info, ok := types[e.ResolvedType]
		if !ok {
			return false, nil
		}
		switch info.Kind {
		case TypeStruct:
			for i, field := range info.Fields {
				if i >= len(e.Args) || !borrowedEscapeShouldInspect(field.TypeName, types) {
					continue
				}
				if err := checkBorrowedEscape(
					e.Args[i],
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					format,
				); err != nil {
					return true, err
				}
			}
			return true, nil
		case TypeEnum:
			_, caseInfo, found, err := resolveEnumCaseConstructorCall(e, types, module, imports)
			if err != nil {
				return true, err
			}
			if !found {
				return true, nil
			}
			for i, arg := range e.Args {
				if i >= len(
					caseInfo.PayloadTypes,
				) || !borrowedEscapeShouldInspect(
					caseInfo.PayloadTypes[i],
					types,
				) {
					continue
				}
				if err := checkBorrowedEscape(
					arg,
					locals,
					globals,
					funcs,
					types,
					module,
					imports,
					state,
					effects,
					analysis,
					format,
				); err != nil {
					return true, err
				}
			}
			return true, nil
		}
	}
	return false, nil
}

func borrowedEscapeShouldInspect(typeName string, types map[string]*TypeInfo) bool {
	if typeMayContainPtr(typeName, types) {
		return true
	}
	return typeMayContainRegion(typeName, types) &&
		!typeContainsResourceHandle(typeName, types)
}

func checkBorrowedInoutEscape(
	expr frontend.Expr,
	targetName string,
	pos frontend.Position,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) error {
	return checkBorrowedEscape(
		expr,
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
			return lifetimeDiagnosticf(
				pos,
				"borrowed local '%s' cannot escape via inout assignment to '%s'",
				borrowedName,
				targetName,
			)
		},
	)
}

func markConsumedResourceValue(
	name string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
	pos frontend.Position,
) {
	if state == nil || name == "" {
		return
	}
	// On the canonical lane an owned String and a raw.Allocation lend views
	// too: a borrowed pointer, a raw slice view or a String view dies with
	// its owner.
	if ownedAllocationValueTypeV1(typeName, state.canonicalAggregateReleaseV1) ||
		state.canonicalAggregateReleaseV1 && typeName == rawAllocationTypeName {
		state.markBorrowedSliceViewsConsumedByOwner(name, pos)
	}
	markConsumedOwnershipPath(name, typeName, types, state, pos)
}

func markDependentSlicesConsumedForArgs(
	names []string,
	typeNames []string,
	args []frontend.Expr,
	types map[string]*TypeInfo,
	state *regionState,
) {
	if state == nil {
		return
	}
	for index, name := range names {
		if name == "" || index >= len(typeNames) || index >= len(args) {
			continue
		}
		for _, leaf := range resourceLeafPaths(typeNames[index], types, "") {
			state.markOwnedRegionSlicesConsumedByOwner(
				joinResourcePath(name, leaf),
				args[index].Pos(),
			)
		}
	}
}

func markConsumedOwnershipPath(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
	pos frontend.Position,
) {
	if state == nil || prefix == "" {
		return
	}
	leaves := ownershipLeafPaths(typeName, types, "")
	if len(leaves) == 0 {
		state.markConsumed(prefix, pos)
		return
	}
	for _, leaf := range leaves {
		state.markConsumed(joinResourcePath(prefix, leaf), pos)
	}
}

func ownershipLeafPaths(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
) []string {
	return ownershipLeafPathsVisiting(typeName, types, prefix, map[string]bool{})
}

func ownershipLeafPathsVisiting(
	typeName string,
	types map[string]*TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	if typeName == "" || isResourceHandleType(typeName) {
		return []string{prefix}
	}
	info, ok := types[typeName]
	if !ok {
		return []string{prefix}
	}
	if visiting[typeName] {
		return []string{prefix}
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	var out []string
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			out = append(
				out,
				ownershipLeafPathsVisiting(
					field.TypeName,
					types,
					resourceFieldPath(prefix, field.Name),
					visiting,
				)...,
			)
		}
	case TypeEnum:
		for _, c := range info.EnumCases {
			for i, payload := range c.PayloadTypes {
				out = append(
					out,
					ownershipLeafPathsVisiting(
						payload,
						types,
						resourceEnumPayloadPath(prefix, c.Ordinal, i),
						visiting,
					)...,
				)
			}
		}
	case TypeArray, TypeOptional:
		out = append(
			out,
			ownershipLeafPathsVisiting(
				info.ElemType,
				types,
				resourceElementPath(prefix),
				visiting,
			)...,
		)
	default:
		return []string{prefix}
	}
	if len(out) == 0 {
		return []string{prefix}
	}
	return out
}

func markConsumedResourcePath(
	prefix string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
	pos frontend.Position,
) {
	if state == nil || prefix == "" {
		return
	}
	marked := false
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		path := joinResourcePath(prefix, leaf)
		if _, ok := state.resourceID(path); ok {
			state.markConsumed(path, pos)
			marked = true
		}
	}
	if !marked {
		state.markConsumed(prefix, pos)
	}
}

func markConsumedResourceExpr(
	expr frontend.Expr,
	typeName string,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil || expr == nil {
		return false
	}
	if id, ok := expr.(*frontend.IdentExpr); ok {
		if _, exists := locals[id.Name]; !exists {
			return false
		}
		markConsumedResourceValue(id.Name, typeName, types, state, id.At)
		return true
	}
	if path, ok := resourcePathForExpr(expr); ok {
		markConsumedResourcePath(path, typeName, types, state, expr.Pos())
		return true
	}
	return false
}

func resourceValuesAlias(
	leftName string,
	leftType string,
	rightName string,
	rightType string,
	types map[string]*TypeInfo,
	state *regionState,
) bool {
	if state == nil {
		return false
	}
	leftIDs := resourceIDsForValue(leftName, leftType, types, state)
	if len(leftIDs) == 0 {
		return false
	}
	for id := range resourceIDsForValue(rightName, rightType, types, state) {
		if leftIDs[id] {
			return true
		}
	}
	return false
}

func resourceIDsForValue(
	name string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
) map[int]bool {
	ids := make(map[int]bool)
	if state == nil || name == "" {
		return ids
	}
	if typeContainsResourceHandle(typeName, types) {
		for _, leaf := range resourceLeafPaths(typeName, types, "") {
			if id, ok := state.resourceID(joinResourcePath(name, leaf)); ok {
				ids[id] = true
			}
		}
	}
	if id, ok := state.resourceID(name); ok {
		ids[id] = true
	}
	return ids
}

func checkResourceTreeUsable(
	name string,
	typeName string,
	types map[string]*TypeInfo,
	state *regionState,
	pos frontend.Position,
) error {
	if state == nil || name == "" || !typeContainsResourceHandle(typeName, types) {
		return nil
	}
	for _, leaf := range resourceLeafPaths(typeName, types, "") {
		path := joinResourcePath(name, leaf)
		source := resourceSourceForPath(path, state)
		if source.unknown {
			return ownershipDiagnosticf(
				pos,
				"ambiguous resource provenance for '%s' after control-flow merge",
				path,
			)
		}
		if !source.known {
			continue
		}
		if err := state.checkNotConsumed(source.name, pos); err != nil {
			return err
		}
		if err := state.checkResourceNotFinalized(source.name, pos); err != nil {
			return err
		}
	}
	return nil
}

func validateTypedTaskErrorType(
	typeName string,
	types map[string]*TypeInfo,
	pos frontend.Position,
) error {
	info, ok := types[typeName]
	if !ok {
		return fmt.Errorf("%s: unknown type '%s'", frontend.FormatPos(pos), typeName)
	}
	if info.Kind != TypeEnum {
		return fmt.Errorf(
			"%s: typed task error argument must be an enum",
			frontend.FormatPos(pos),
		)
	}
	if reason := typeActorTaskSendabilityUnsafeReason(
		typeName,
		types,
		map[string]bool{},
	); reason != "" {
		return fmt.Errorf(
			"%s: typed task error payload must be sendable across task boundary: %s",
			frontend.FormatPos(pos),
			reason,
		)
	}
	return nil
}

func taskTypedSpawnName(resolved string) string {
	if resolved == "core.task_spawn_group_i32_typed" {
		return "task_spawn_group_i32_typed"
	}
	return "task_spawn_i32_typed"
}
