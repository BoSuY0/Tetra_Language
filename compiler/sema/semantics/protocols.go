package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

func findFuncDecl(
	world *module.World,
	name string,
) (*frontend.FuncDecl, string, map[string]string, error) {
	for _, file := range world.Files {
		for _, fn := range file.Funcs {
			if qualifyName(file.Module, fn.Name) == name || fn.Name == name {
				imports, err := collectImportAliases(file)
				if err != nil {
					return nil, "", nil, err
				}
				return fn, file.Module, imports, nil
			}
		}
	}
	return nil, "", nil, nil
}

func compareProtocolRequirement(
	typeName, protoName string,
	req frontend.FuncSigDecl,
	method *frontend.FuncDecl,
	methodModule string,
	methodImports map[string]string,
) error {
	if len(req.TypeParams) != len(method.TypeParams) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': generic parameter count differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	typeParamMap := make(map[string]string, len(req.TypeParams))
	for i := range req.TypeParams {
		typeParamMap[req.TypeParams[i]] = method.TypeParams[i]
	}
	methodTypeParams := make(map[string]struct{}, len(method.TypeParams))
	for _, name := range method.TypeParams {
		methodTypeParams[name] = struct{}{}
	}
	methodParamTypes := make([]frontend.TypeRef, len(method.Params))
	for i := range method.Params {
		normalized, err := normalizeProtocolComparisonTypeRef(
			method.Params[i].Type,
			methodModule,
			methodImports,
			methodTypeParams,
		)
		if err != nil {
			return fmt.Errorf(
				"%s: method '%s' does not match protocol '%s' requirement '%s': parameter %d type differs: %v",
				frontend.FormatPos(method.Params[i].At),
				method.Name,
				protoName,
				req.Name,
				i+1,
				err,
			)
		}
		methodParamTypes[i] = normalized
	}
	methodReturnType, err := normalizeProtocolComparisonTypeRef(
		method.ReturnType,
		methodModule,
		methodImports,
		methodTypeParams,
	)
	if err != nil {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': return type differs: %v",
			frontend.FormatPos(method.ReturnType.At),
			method.Name,
			protoName,
			req.Name,
			err,
		)
	}
	methodThrows := method.Throws
	if method.HasThrows {
		normalized, err := normalizeProtocolComparisonTypeRef(
			method.Throws,
			methodModule,
			methodImports,
			methodTypeParams,
		)
		if err != nil {
			return fmt.Errorf(
				"%s: method '%s' does not match protocol '%s' requirement '%s': throws type differs: %v",
				frontend.FormatPos(method.Throws.At),
				method.Name,
				protoName,
				req.Name,
				err,
			)
		}
		methodThrows = normalized
	}
	if len(req.Params) != len(method.Params) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': parameter count differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if len(req.Params) == 0 {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': missing self parameter",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if req.Params[0].Name != "self" {
		return fmt.Errorf(
			"%s: protocol '%s' requirement '%s': first parameter must be 'self'",
			frontend.FormatPos(req.Params[0].At),
			protoName,
			req.Name,
		)
	}
	if method.Params[0].Name != "self" {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': first parameter must be 'self'",
			frontend.FormatPos(method.Params[0].At),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if genericTypeName(req.Params[0].Type) != typeName {
		return fmt.Errorf(
			"%s: protocol '%s' requirement '%s': self parameter type must be '%s'",
			frontend.FormatPos(req.Params[0].At),
			protoName,
			req.Name,
			typeName,
		)
	}
	if genericTypeName(methodParamTypes[0]) != typeName {
		return fmt.Errorf(
			("%s: method '%s' does not match protocol '%s' requirement " +
				"'%s': self parameter type must be '%s'"),
			frontend.FormatPos(method.Params[0].At),
			method.Name,
			protoName,
			req.Name,
			typeName,
		)
	}
	for i := range req.Params {
		if req.Params[i].Ownership != method.Params[i].Ownership {
			return fmt.Errorf(
				("%s: method '%s' does not match protocol '%s' requirement " +
					"'%s': parameter %d ownership differs: expected '%s', got " +
					"'%s'"),
				frontend.FormatPos(method.Params[i].At),
				method.Name,
				protoName,
				req.Name,
				i+1,
				ownershipDisplay(req.Params[i].Ownership),
				ownershipDisplay(method.Params[i].Ownership),
			)
		}
		if !protocolTypeRefsEquivalent(
			req.Params[i].Type,
			methodParamTypes[i],
			typeParamMap,
		) {
			return fmt.Errorf(
				"%s: method '%s' does not match protocol '%s' requirement '%s': parameter %d type differs",
				frontend.FormatPos(method.Params[i].At),
				method.Name,
				protoName,
				req.Name,
				i+1,
			)
		}
	}
	if !protocolTypeRefsEquivalent(req.ReturnType, methodReturnType, typeParamMap) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': return type differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if req.Async != method.Async {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': async marker differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	if req.HasThrows != method.HasThrows ||
		!protocolTypeRefsEquivalent(req.Throws, methodThrows, typeParamMap) {
		return fmt.Errorf(
			"%s: method '%s' does not match protocol '%s' requirement '%s': throws type differs",
			frontend.FormatPos(method.Pos),
			method.Name,
			protoName,
			req.Name,
		)
	}
	reqEffects, err := normalizeEffects(req.Uses, req.At)
	if err != nil {
		return fmt.Errorf(
			"%s: protocol '%s' requirement '%s': %v",
			frontend.FormatPos(req.At),
			protoName,
			req.Name,
			err,
		)
	}
	methodEffects, err := normalizeEffects(method.Uses, method.Pos)
	if err != nil {
		return err
	}
	missing := missingRequiredEffects(reqEffects, methodEffects)
	if len(missing) > 0 {
		return fmt.Errorf(
			("%s: method '%s' for type '%s' does not match protocol '%s' " +
				"requirement '%s': missing required effects %s"),
			frontend.FormatPos(method.Pos),
			method.Name,
			typeName,
			protoName,
			req.Name,
			strings.Join(missing, ", "),
		)
	}
	return nil
}

func normalizeProtocolComparisonTypeRef(
	ref frontend.TypeRef,
	module string,
	imports map[string]string,
	typeParams map[string]struct{},
) (frontend.TypeRef, error) {
	normalized := ref
	name, _, err := resolveProtocolRequirementTypeRef(
		&normalized,
		module,
		imports,
		typeParams,
	)
	if err != nil {
		return normalized, err
	}
	normalized.Name = name
	return normalized, nil
}

func protocolTypeRefsEquivalent(
	req frontend.TypeRef,
	method frontend.TypeRef,
	typeParamMap map[string]string,
) bool {
	if req.Kind != method.Kind {
		return false
	}
	switch req.Kind {
	case frontend.TypeRefNamed:
		reqName := genericTypeName(req)
		methodName := genericTypeName(method)
		if mapped, ok := typeParamMap[reqName]; ok {
			return mapped == methodName
		}
		if len(req.TypeArgs) != len(method.TypeArgs) {
			return false
		}
		if req.Name != method.Name {
			return false
		}
		for i := range req.TypeArgs {
			if !protocolTypeRefsEquivalent(
				req.TypeArgs[i],
				method.TypeArgs[i],
				typeParamMap,
			) {
				return false
			}
		}
		return true
	case frontend.TypeRefSlice, frontend.TypeRefOptional:
		if req.Elem == nil || method.Elem == nil {
			return req.Elem == nil && method.Elem == nil
		}
		return protocolTypeRefsEquivalent(*req.Elem, *method.Elem, typeParamMap)
	case frontend.TypeRefArray, frontend.TypeRefVector:
		if req.Len != method.Len {
			return false
		}
		if req.Elem == nil || method.Elem == nil {
			return req.Elem == nil && method.Elem == nil
		}
		return protocolTypeRefsEquivalent(*req.Elem, *method.Elem, typeParamMap)
	case frontend.TypeRefFunction:
		if len(req.Params) != len(method.Params) {
			return false
		}
		for i := range req.Params {
			if ownershipAt(
				req.ParamOwnership,
				i,
			) != ownershipAt(
				method.ParamOwnership,
				i,
			) {
				return false
			}
		}
		for i := range req.Params {
			if !protocolTypeRefsEquivalent(
				req.Params[i],
				method.Params[i],
				typeParamMap,
			) {
				return false
			}
		}
		if req.Return == nil || method.Return == nil {
			return req.Return == nil && method.Return == nil
		}
		if !protocolTypeRefsEquivalent(*req.Return, *method.Return, typeParamMap) {
			return false
		}
		reqEffects, err := normalizeEffects(req.Uses, req.At)
		if err != nil {
			return false
		}
		methodEffects, err := normalizeEffects(method.Uses, method.At)
		if err != nil {
			return false
		}
		return len(missingRequiredEffects(reqEffects, methodEffects)) == 0 &&
			len(missingRequiredEffects(methodEffects, reqEffects)) == 0
	default:
		return genericTypeName(req) == genericTypeName(method)
	}
}

func missingRequiredEffects(required []string, declared []string) []string {
	if len(required) == 0 {
		return nil
	}
	have := make(map[string]struct{}, len(declared))
	for _, effect := range declared {
		have[effect] = struct{}{}
	}
	var missing []string
	for _, effect := range required {
		if _, ok := have[effect]; ok {
			continue
		}
		missing = append(missing, effect)
	}
	return missing
}

func resolveProtocolRequirementTypeRef(
	ref *frontend.TypeRef,
	module string,
	imports map[string]string,
	typeParams map[string]struct{},
) (string, bool, error) {
	if ref == nil {
		return "", false, fmt.Errorf("missing type")
	}
	switch ref.Kind {
	case frontend.TypeRefNamed:
		if ref.Name == "" {
			return "", false, fmt.Errorf("missing type name")
		}
		if _, ok := typeParams[ref.Name]; ok {
			if len(ref.TypeArgs) > 0 {
				return "", false, fmt.Errorf(
					"generic type parameter '%s' cannot have type arguments",
					ref.Name,
				)
			}
			return ref.Name, true, nil
		}
		for i := range ref.TypeArgs {
			argName, _, err := resolveProtocolRequirementTypeRef(
				&ref.TypeArgs[i],
				module,
				imports,
				typeParams,
			)
			if err != nil {
				return "", false, err
			}
			ref.TypeArgs[i].Name = argName
		}
		resolved, err := resolveTypeName(ref, module, imports)
		if err != nil {
			return "", false, err
		}
		ref.Name = resolved
		return resolved, false, nil
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional:
		if ref.Elem == nil {
			return "", false, fmt.Errorf("missing element type")
		}
		elemName, elemGeneric, err := resolveProtocolRequirementTypeRef(
			ref.Elem,
			module,
			imports,
			typeParams,
		)
		if err != nil {
			return "", false, err
		}
		ref.Elem.Name = elemName
		if elemGeneric {
			return genericTypeName(*ref), true, nil
		}
		resolved, err := resolveTypeName(ref, module, imports)
		if err != nil {
			return "", false, err
		}
		return resolved, false, nil
	case frontend.TypeRefFunction:
		anyGeneric := false
		for i := range ref.Params {
			paramName, paramGeneric, err := resolveProtocolRequirementTypeRef(
				&ref.Params[i],
				module,
				imports,
				typeParams,
			)
			if err != nil {
				return "", false, err
			}
			ref.Params[i].Name = paramName
			anyGeneric = anyGeneric || paramGeneric
		}
		if ref.Return == nil {
			return "", false, fmt.Errorf("missing function return type")
		}
		retName, retGeneric, err := resolveProtocolRequirementTypeRef(
			ref.Return,
			module,
			imports,
			typeParams,
		)
		if err != nil {
			return "", false, err
		}
		ref.Return.Name = retName
		if _, err := normalizeEffects(ref.Uses, ref.At); err != nil {
			return "", false, err
		}
		anyGeneric = anyGeneric || retGeneric
		if anyGeneric {
			return genericTypeName(*ref), true, nil
		}
		return "ptr", false, nil
	default:
		return "", false, fmt.Errorf(
			"unsupported type reference in protocol requirement",
		)
	}
}
