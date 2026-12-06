package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
)

func checkStructConstructorCallWithEffects(
	e *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, int, bool, error) {
	if len(e.Args) == 0 || len(e.ArgLabels) != len(e.Args) {
		return "", regionNone, false, nil
	}
	for _, label := range e.ArgLabels {
		if label == "" {
			return "", regionNone, false, nil
		}
	}

	typeRef := frontend.TypeRef{At: e.At, Kind: frontend.TypeRefNamed, Name: e.Name}
	resolvedType, err := resolveTypeName(&typeRef, module, imports)
	if err != nil {
		return "", regionNone, false, nil
	}
	info, ok := types[resolvedType]
	if !ok || info.Kind != TypeStruct {
		return "", regionNone, false, nil
	}
	if err := ensureTypeVisible(resolvedType, info, module, e.At); err != nil {
		return "", regionNone, true, err
	}
	if info.RuntimeOwned && !info.UserConstructible {
		return "", regionNone, true, runtimeOwnedConstructionError(e.At, resolvedType)
	}
	if len(e.Args) != len(info.Fields) {
		return "", regionNone, true, fmt.Errorf(
			"%s: wrong field count for '%s'",
			frontend.FormatPos(e.At),
			resolvedType,
		)
	}

	argByLabel := make(map[string]frontend.Expr, len(e.Args))
	for i, label := range e.ArgLabels {
		if _, exists := argByLabel[label]; exists {
			return "", regionNone, true, fmt.Errorf(
				"%s: duplicate field '%s'",
				frontend.FormatPos(e.Args[i].Pos()),
				label,
			)
		}
		argByLabel[label] = e.Args[i]
	}
	for label, expr := range argByLabel {
		if _, ok := info.FieldMap[label]; !ok {
			return "", regionNone, true, fmt.Errorf(
				"%s: unknown field '%s'",
				frontend.FormatPos(expr.Pos()),
				label,
			)
		}
	}

	orderedArgs := make([]frontend.Expr, 0, len(info.Fields))
	orderedLabels := make([]string, 0, len(info.Fields))
	fieldTree := make(map[string]int)
	for _, field := range info.Fields {
		arg, ok := argByLabel[field.Name]
		if !ok {
			return "", regionNone, true, fmt.Errorf(
				"%s: missing field '%s'",
				frontend.FormatPos(e.At),
				field.Name,
			)
		}
		if err := checkFieldVisible(info, field.Name, module, arg.Pos()); err != nil {
			return "", regionNone, true, err
		}
		if field.FunctionTypeValue {
			markMutableFunctionTypedGlobalSource(arg, globals, analysis)
			if _, err := validateFunctionTypeStructFieldBinding(
				resolvedType,
				field,
				arg,
				locals,
				globals,
				funcs,
				types,
				module,
				imports,
			); err != nil {
				return "", regionNone, true, err
			}
			orderedArgs = append(orderedArgs, arg)
			orderedLabels = append(orderedLabels, field.Name)
			continue
		}
		applyTypeExpectation(arg, field.TypeName)
		valType, valRegion, err := checkExprWithEffects(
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
		)
		if err != nil {
			return "", regionNone, true, err
		}
		if !typesCompatibleWithNullPtr(field.TypeName, valType, arg) {
			return "", regionNone, true, fmt.Errorf(
				"%s: type mismatch for field '%s'",
				frontend.FormatPos(arg.Pos()),
				field.Name,
			)
		}
		consumeIslandSourceLocals(
			arg,
			field.TypeName,
			locals,
			types,
			module,
			imports,
			state,
		)
		if err := consumeAggregateCollectionSourceV1(
			arg,
			field.TypeName,
			fmt.Sprintf("field '%s' of '%s'", field.Name, displayTypeName(resolvedType, module)),
			locals,
			types,
			state,
		); err != nil {
			return "", regionNone, true, err
		}
		appendRegionTree(
			fieldTree,
			field.Name,
			field.TypeName,
			arg,
			valRegion,
			types,
			state,
		)
		orderedArgs = append(orderedArgs, arg)
		orderedLabels = append(orderedLabels, field.Name)
	}
	if resolvedType == rawLayoutTypeName {
		if err := validateRawLayoutConstructorV1(e.At, orderedArgs); err != nil {
			return "", regionNone, true, err
		}
	}

	e.Name = resolvedType
	e.Args = orderedArgs
	e.ArgLabels = orderedLabels
	e.ResolvedType = resolvedType
	state.setExprRegionTree(e, fieldTree)
	return resolvedType, constructorRegionFromTree(fieldTree), true, nil
}

func validateRawLayoutConstructorV1(
	pos frontend.Position,
	orderedArgs []frontend.Expr,
) error {
	if len(orderedArgs) != 2 {
		return fmt.Errorf(
			"%s: invalid raw.Layout: expected bytes and alignment",
			frontend.FormatPos(pos),
		)
	}
	bytes, bytesKnown, bytesOverflow := evalConstI32(orderedArgs[0])
	if bytesOverflow || (bytesKnown && bytes <= 0) {
		return fmt.Errorf(
			"%s: invalid raw.Layout: bytes must be a positive Int",
			frontend.FormatPos(orderedArgs[0].Pos()),
		)
	}
	alignment, alignmentKnown, alignmentOverflow := evalConstI32(orderedArgs[1])
	if alignmentOverflow || (alignmentKnown &&
		(alignment <= 0 || alignment > 16 || alignment&(alignment-1) != 0)) {
		return fmt.Errorf(
			("%s: invalid raw.Layout: alignment must be a positive power of " +
				"two no greater than 16"),
			frontend.FormatPos(orderedArgs[1].Pos()),
		)
	}
	return nil
}

func validateRawLayoutArgumentV1(expr frontend.Expr) error {
	switch value := expr.(type) {
	case *frontend.CallExpr:
		if value.Name != rawLayoutTypeName && value.ResolvedType != rawLayoutTypeName {
			return nil
		}
		return validateRawLayoutConstructorV1(value.At, value.Args)
	case *frontend.StructLitExpr:
		if value.Type.Name != rawLayoutTypeName {
			return nil
		}
		byName := make(map[string]frontend.Expr, len(value.Fields))
		for _, field := range value.Fields {
			byName[field.Name] = field.Value
		}
		if byName["bytes"] == nil || byName["alignment"] == nil {
			return fmt.Errorf(
				"%s: invalid raw.Layout: expected bytes and alignment",
				frontend.FormatPos(value.At),
			)
		}
		return validateRawLayoutConstructorV1(
			value.At,
			[]frontend.Expr{byName["bytes"], byName["alignment"]},
		)
	default:
		return nil
	}
}

func runtimeOwnedConstructionError(pos frontend.Position, typeName string) error {
	return fmt.Errorf(
		"%s: runtime-owned actor handle '%s' cannot be constructed",
		frontend.FormatPos(pos),
		typeName,
	)
}

func reportBarePayloadMatchExprPatterns(
	e *frontend.MatchExpr,
	scrutType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	if e == nil {
		return nil
	}
	info, ok := types[scrutType]
	if !ok || info.Kind != TypeEnum {
		return nil
	}
	for i := range e.Cases {
		c := &e.Cases[i]
		if c.Default {
			continue
		}
		caseName, ok := bareEnumPatternCaseName(c.Pattern, scrutType, module, imports)
		if !ok {
			continue
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok || len(caseInfo.PayloadTypes) == 0 {
			continue
		}
		return barePayloadRequiredDiagnostic(
			c.At,
			scrutType,
			caseName,
			len(caseInfo.PayloadTypes),
			module,
		)
	}
	return nil
}

func reportBarePayloadCatchExprPatterns(
	e *frontend.CatchExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) error {
	if e == nil {
		return nil
	}
	info, ok := types[e.ErrorType]
	if !ok || info.Kind != TypeEnum {
		return nil
	}
	for i := range e.Cases {
		c := &e.Cases[i]
		if c.Default {
			continue
		}
		caseName, ok := bareEnumPatternCaseName(c.Pattern, e.ErrorType, module, imports)
		if !ok {
			continue
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok || len(caseInfo.PayloadTypes) == 0 {
			continue
		}
		return barePayloadRequiredDiagnostic(
			c.At,
			e.ErrorType,
			caseName,
			len(caseInfo.PayloadTypes),
			module,
		)
	}
	return nil
}

func barePayloadRequiredDiagnostic(
	pos frontend.Position,
	typeName string,
	caseName string,
	arity int,
	module string,
) error {
	if arity <= 0 {
		arity = 1
	}
	return fmt.Errorf(
		"%s: enum case '%s.%s' carries %d payload value(s); use '%s.%s(%s)'",
		frontend.FormatPos(pos),
		displayTypeName(typeName, module),
		caseName,
		arity,
		displayTypeName(typeName, module),
		caseName,
		placeholderBindingList(arity),
	)
}

func bareEnumPatternCaseName(
	pattern frontend.Expr,
	expectedType string,
	module string,
	imports map[string]string,
) (string, bool) {
	field, ok := pattern.(*frontend.FieldAccessExpr)
	if !ok {
		return "", false
	}
	typeName, caseName, ok := resolveBareEnumPatternParts(field, module, imports)
	if !ok || typeName != expectedType {
		return "", false
	}
	return caseName, true
}

func bareEnumPatternTypeAndCase(
	pattern frontend.Expr,
	module string,
	imports map[string]string,
) (string, string, bool) {
	field, ok := pattern.(*frontend.FieldAccessExpr)
	if !ok {
		return "", "", false
	}
	return resolveBareEnumPatternParts(field, module, imports)
}

func resolveBareEnumPatternParts(
	field *frontend.FieldAccessExpr,
	module string,
	imports map[string]string,
) (string, string, bool) {
	baseName, fields, pos, ok := splitFieldPath(field.Base)
	if !ok {
		return "", "", false
	}
	parts := append([]string{baseName}, fields...)
	if len(parts) == 0 {
		return "", "", false
	}
	ref := frontend.TypeRef{
		At:   pos,
		Kind: frontend.TypeRefNamed,
		Name: strings.Join(parts, "."),
	}
	typeName, err := resolveTypeName(&ref, module, imports)
	if err != nil {
		return "", "", false
	}
	return typeName, field.Field, true
}

func comparableTypes(left, right string, types map[string]*TypeInfo) bool {
	if left == "none" || right == "none" {
		if left == "none" && right == "none" {
			return true
		}
		if _, ok := optionalElemName(left); ok && right == "none" {
			return true
		}
		if _, ok := optionalElemName(right); ok && left == "none" {
			return true
		}
		return false
	}
	if left == right {
		info, ok := types[left]
		if !ok {
			return false
		}
		switch info.Kind {
		case TypeActor:
			return true
		case TypeI32,
			TypeI64,
			TypeU32,
			TypeU8,
			TypeU16,
			TypeI8,
			TypeI16,
			TypeU64,
			TypeF32,
			TypeF64,
			TypeChar,
			TypeBool,
			TypePtr,
			TypeCap,
			TypeEnum:
			return info.SlotCount == 1
		default:
			return false
		}
	}
	if isInt32Like(left) && isInt32Like(right) {
		return true
	}
	leftInfo, leftOK := types[left]
	rightInfo, rightOK := types[right]
	if leftOK && rightOK && (leftInfo.Kind == TypeEnum || rightInfo.Kind == TypeEnum) {
		return false
	}
	return false
}
