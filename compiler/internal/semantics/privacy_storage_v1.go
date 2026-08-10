package semantics

import "tetra_language/compiler/internal/frontend"

func validateConsentTokenFunctionStorageV1(
	pos frontend.Position,
	name string,
	sig FuncSig,
	types map[string]*TypeInfo,
	exported bool,
) error {
	for index, typeName := range sig.ParamTypes {
		if exported {
			break
		}
		if !containsConsentTokenV1(typeName, types, map[string]bool{}) {
			continue
		}
		ownership := ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		if ownership != "consume" {
			paramName := "<parameter>"
			if index < len(sig.ParamNames) {
				paramName = sig.ParamNames[index]
			}
			return privacyDiagnosticf(
				pos,
				"parameter '%s' containing consent.token requires consume ownership",
				paramName,
			)
		}
	}
	if !sig.Async {
		return nil
	}
	for _, typeName := range append(
		append([]string(nil), sig.ParamTypes...),
		sig.ReturnType,
		sig.ThrowsType,
	) {
		if containsConsentTokenV1(typeName, types, map[string]bool{}) {
			return privacyDiagnosticf(
				pos,
				"consent token 'consent.token' cannot be stored in async function '%s'",
				name,
			)
		}
	}
	return nil
}

func validateConsentTokenAsyncLocalsV1(
	pos frontend.Position,
	name string,
	sig FuncSig,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
) error {
	if !sig.Async {
		return nil
	}
	for _, local := range locals {
		if containsConsentTokenV1(local.TypeName, types, map[string]bool{}) {
			return privacyDiagnosticf(
				pos,
				"consent token 'consent.token' cannot be stored in async function '%s'",
				name,
			)
		}
	}
	return nil
}

func containsConsentTokenV1(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) bool {
	if typeName == "consent.token" {
		return true
	}
	if visiting[typeName] {
		return false
	}
	info, ok := types[typeName]
	if !ok {
		return false
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	switch info.Kind {
	case TypeStruct:
		for _, field := range info.Fields {
			if containsConsentTokenV1(field.TypeName, types, visiting) {
				return true
			}
		}
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if containsConsentTokenV1(payload, types, visiting) {
					return true
				}
			}
		}
	case TypeArray, TypeOptional, TypeSlice:
		return containsConsentTokenV1(info.ElemType, types, visiting)
	}
	return false
}

func consumeConsentTokenMoveSourcesV1(
	expr frontend.Expr,
	exprType string,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
) error {
	if expr == nil || state == nil || !containsConsentTokenV1(
		exprType,
		types,
		map[string]bool{},
	) {
		return nil
	}
	var consume func(frontend.Expr, string) error
	consume = func(value frontend.Expr, valueType string) error {
		switch current := value.(type) {
		case *frontend.IdentExpr:
			local, ok := locals[current.Name]
			if !ok || !containsConsentTokenV1(local.TypeName, types, map[string]bool{}) {
				return nil
			}
			if err := state.checkNotConsumed(current.Name, current.At); err != nil {
				return err
			}
			if err := state.checkNoConsumedDescendants(current.Name, current.At); err != nil {
				return err
			}
			state.markConsumed(current.Name, current.At)
			return nil
		case *frontend.FieldAccessExpr:
			_, fieldType, err := ResolveFieldAccessType(current, locals, globals, types)
			if err != nil || !containsConsentTokenV1(fieldType, types, map[string]bool{}) {
				return err
			}
			path, ok := canonicalOwnershipAccessPath(current)
			if !ok {
				return nil
			}
			if err := state.checkNotConsumed(path, current.At); err != nil {
				return err
			}
			if err := state.checkNoConsumedDescendants(path, current.At); err != nil {
				return err
			}
			state.markConsumed(path, current.At)
			return nil
		case *frontend.StructLitExpr:
			for _, field := range current.Fields {
				if err := consume(field.Value, ""); err != nil {
					return err
				}
			}
			return nil
		case *frontend.CallExpr:
			if _, _, ok, err := resolveEnumCaseConstructorCall(
				current,
				types,
				module,
				imports,
			); err != nil {
				return err
			} else if ok {
				for _, arg := range current.Args {
					if err := consume(arg, ""); err != nil {
						return err
					}
				}
				return nil
			}
			if info, ok := types[valueType]; ok && info.Kind == TypeStruct &&
				current.Name == valueType {
				for _, arg := range current.Args {
					if err := consume(arg, ""); err != nil {
						return err
					}
				}
			}
			return nil
		case *frontend.TryExpr:
			return consume(current.X, valueType)
		case *frontend.AwaitExpr:
			return consume(current.X, valueType)
		case *frontend.MatchExpr:
			for _, matchCase := range current.Cases {
				if err := consume(matchCase.Value, valueType); err != nil {
					return err
				}
			}
			return nil
		case *frontend.CatchExpr:
			for _, catchCase := range current.Cases {
				if err := consume(catchCase.Value, valueType); err != nil {
					return err
				}
			}
			return nil
		default:
			return nil
		}
	}
	_ = funcs
	return consume(expr, exprType)
}
