package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	semanticsexpressions "tetra_language/compiler/sema/semantics/expressions"
	semanticsworld "tetra_language/compiler/sema/semantics/world"
)

const importSymbolPrefix = semanticsworld.ImportSymbolPrefix

func collectImportAliases(file *frontend.FileAST) (map[string]string, error) {
	return semanticsworld.CollectImportAliases(file)
}

func importSymbolTarget(target string) (string, bool) {
	return semanticsworld.ImportSymbolTarget(target)
}

func topLevelDeclarationNames(file *frontend.FileAST) map[string]struct{} {
	return semanticsworld.TopLevelDeclarationNames(file)
}

func qualifyName(module, name string) string {
	return semanticsworld.QualifyName(module, name)
}

func resolveTypeName(
	ref *frontend.TypeRef,
	module string,
	imports map[string]string,
) (string, error) {
	if ref == nil {
		return "", fmt.Errorf("missing type")
	}
	switch ref.Kind {
	case frontend.TypeRefCFunction:
		return resolveCFunctionType(ref, module, imports)
	case frontend.TypeRefVector:
		return resolveVectorType(ref, module, imports)
	case frontend.TypeRefTuple:
		items := make([]string, len(ref.TypeArgs))
		for index := range ref.TypeArgs {
			var err error
			items[index], err = resolveTypeName(&ref.TypeArgs[index], module, imports)
			if err != nil {
				return "", err
			}
		}
		return frontend.TupleTypeName(items), nil
	case frontend.TypeRefDynamic:
		protocol, err := resolveTypeName(ref.Elem, module, imports)
		if err != nil {
			return "", err
		}
		return dynamicTypePrefix + protocol, nil
	case frontend.TypeRefRawPointer:
		elem, err := resolveTypeName(ref.Elem, module, imports)
		if err != nil {
			return "", err
		}
		return frontend.RawPointerTypeName(*ref, elem), nil
	case frontend.TypeRefSlice:
		if ref.Elem == nil {
			return "", fmt.Errorf(
				"%s: missing slice element type",
				frontend.FormatPos(ref.At),
			)
		}
		elem, err := resolveTypeName(ref.Elem, module, imports)
		if err != nil {
			return "", err
		}
		if frontend.HasGroupedCollectionElementV4(*ref) {
			return groupedCollectionTypeNameV4("[]", elem), nil
		}
		return "[]" + elem, nil
	case frontend.TypeRefArray:
		if ref.Elem == nil {
			return "", fmt.Errorf(
				"%s: missing array element type",
				frontend.FormatPos(ref.At),
			)
		}
		if ref.Len <= 0 {
			return "", fmt.Errorf(
				"%s: array size must be positive constant",
				frontend.FormatPos(ref.At),
			)
		}
		elem, err := resolveTypeName(ref.Elem, module, imports)
		if err != nil {
			return "", err
		}
		prefix := fmt.Sprintf("[%d]", ref.Len)
		if frontend.HasGroupedCollectionElementV4(*ref) {
			return groupedCollectionTypeNameV4(prefix, elem), nil
		}
		return prefix + elem, nil
	case frontend.TypeRefOptional:
		if ref.Elem == nil {
			return "", fmt.Errorf(
				"%s: missing optional payload type",
				frontend.FormatPos(ref.At),
			)
		}
		elem, err := resolveTypeName(ref.Elem, module, imports)
		if err != nil {
			return "", err
		}
		return frontend.OptionalTypeName(elem), nil
	case frontend.TypeRefNamed:
		if inner, ok := strings.CutPrefix(ref.Name, "secret."); ok {
			if inner == "" || len(ref.TypeArgs) != 0 {
				return "", privacyDiagnosticf(ref.At, "expected a secret payload type")
			}
			if inner == "[]u8" {
				return ref.Name, nil
			}
			if builtin, ok := canonicalBuiltinType(inner); ok {
				return "secret." + builtin, nil
			}
			name, err := resolveImportedTypeNameV1(inner, ref.At, module, imports)
			return "secret." + name, err
		}
		if ref.Name == "" {
			return "", fmt.Errorf("%s: missing type name", frontend.FormatPos(ref.At))
		}
		if _, dynamic := strings.CutPrefix(ref.Name, dynamicTypePrefix); dynamic {
			return ref.Name, nil
		}
		if _, tuple := tupleElements(ref.Name); tuple {
			return ref.Name, nil
		}
		if elem, optional := optionalElemName(ref.Name); optional && isRawAddress(elem) {
			return ref.Name, nil
		}
		if _, _, vector := vectorTypeParts(ref.Name); vector {
			return ref.Name, nil
		}
		if _, _, collection := literalArrayElem(ref.Name); collection {
			return ref.Name, nil
		}
		if ref.Name == dropProtocolName {
			return ref.Name, nil
		}
		if _, _, typed := RawPointerElement(ref.Name); typed {
			return ref.Name, nil
		}
		if isCFunctionType(ref.Name) {
			return ref.Name, nil
		}
		if resolved, handled, err := resolveActorTaskBuiltinTypeRefV1(
			ref,
			module,
			imports,
		); handled {
			return resolved, err
		}
		if isSurfaceTextOpaqueTypeNameV1(ref.Name) {
			if len(ref.TypeArgs) != 0 {
				return "", fmt.Errorf(
					"%s: type '%s' does not accept type arguments",
					frontend.FormatPos(ref.At),
					ref.Name,
				)
			}
			return ref.Name, nil
		}
		if canonical, ok := canonicalBuiltinType(ref.Name); ok {
			if len(ref.TypeArgs) != 0 {
				return "", fmt.Errorf(
					"%s: type '%s' does not accept type arguments",
					frontend.FormatPos(ref.At),
					ref.Name,
				)
			}
			return canonical, nil
		}
		return resolveImportedTypeNameV1(ref.Name, ref.At, module, imports)
	case frontend.TypeRefFunction:
		for i := range ref.Params {
			paramName, err := resolveTypeName(&ref.Params[i], module, imports)
			if err != nil {
				return "", err
			}
			ref.Params[i].Name = paramName
		}
		if ref.Return == nil {
			return "", fmt.Errorf(
				"%s: missing function return type",
				frontend.FormatPos(ref.At),
			)
		}
		retName, err := resolveTypeName(ref.Return, module, imports)
		if err != nil {
			return "", err
		}
		ref.Return.Name = retName
		if ref.Throws != nil {
			throwsName, err := resolveTypeName(ref.Throws, module, imports)
			if err != nil {
				return "", err
			}
			ref.Throws.Name = throwsName
		}
		if _, err := normalizeEffects(ref.Uses, ref.At); err != nil {
			return "", err
		}
		return "fnptr", nil
	default:
		return "", fmt.Errorf(
			"%s: unsupported type reference kind %d",
			frontend.FormatPos(ref.At),
			ref.Kind,
		)
	}
}

func canonicalBuiltinType(name string) (string, bool) {
	switch name {
	case "i32", "Int":
		return "i32", true
	case "i64", "Int64":
		return "i64", true
	case "u32", "UInt32":
		return "u32", true
	case "u8", "UInt8", "Byte":
		return "u8", true
	case "u16", "UInt16":
		return "u16", true
	case "i8", "i16", "u64", "f32", "f64", "char", frontend.IntRangeType:
		return name, true
	case "void", "Void", "unit":
		return "void", true
	case "c_int":
		return "c_int", true
	case "c_uint":
		return "c_uint", true
	case "usize",
		"isize",
		"size_t",
		"ssize_t",
		"native_int",
		"native_uint",
		"c_long",
		"c_ulong":
		return name, true
	case "str", "String":
		return "str", true
	case frontend.IntRangeLiteral:
		return frontend.IntRangeType, true
	case "bool", "Bool":
		return "bool", true
	case "ptr",
		"rawptr",
		"nullable_ptr",
		"ref",
		"island",
		"cap.io",
		"cap.mem",
		"actor",
		"consent.token",
		"secret.i32":
		return name, true
	case "ConsentToken":
		return "consent.token", true
	case "SecretInt":
		return "secret.i32", true
	case "ActorSpawnFailure", "ReceiveResult", "SendFailure",
		"TaskScopeOpenFailure", "TaskCancelCause", "TaskCancelRequestResult",
		"TaskCheckpoint", "TaskScopeExit", "TaskSpawnFailure",
		"TaskTransferFailure", "TaskScope", "Instant", ScopedThreadType:
		return name, true
	default:
		return "", false
	}
}

func resolveEnumCaseExpr(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, EnumCaseInfo, bool, error) {
	field, ok := expr.(*frontend.FieldAccessExpr)
	if !ok {
		return "", EnumCaseInfo{}, false, nil
	}
	baseName, fields, pos, ok := splitFieldPath(field.Base)
	if !ok {
		return "", EnumCaseInfo{}, false, nil
	}
	if _, exists := locals[baseName]; exists {
		return "", EnumCaseInfo{}, false, nil
	}
	if _, exists := globals[baseName]; exists {
		return "", EnumCaseInfo{}, false, nil
	}
	parts := append([]string{baseName}, fields...)
	ref := frontend.TypeRef{
		At:   pos,
		Kind: frontend.TypeRefNamed,
		Name: strings.Join(parts, "."),
	}
	typeName, err := resolveTypeName(&ref, module, imports)
	if err != nil {
		return "", EnumCaseInfo{}, false, err
	}
	info, ok := types[typeName]
	if !ok || info.Kind != TypeEnum {
		if altName, altInfo, found := findUniqueEnumByShortName(ref.Name, module, types); found {
			typeName = altName
			info = altInfo
		} else {
			return "", EnumCaseInfo{}, false, nil
		}
	}
	caseInfo, ok := info.CaseMap[field.Field]
	if !ok {
		return "", EnumCaseInfo{}, true, fmt.Errorf(
			"%s: unknown enum case '%s' for '%s'",
			frontend.FormatPos(field.At),
			field.Field,
			displayTypeName(typeName, module),
		)
	}
	if len(caseInfo.PayloadTypes) > 0 {
		return "", EnumCaseInfo{}, true, fmt.Errorf(
			"%s: enum case '%s.%s' requires payload arguments",
			frontend.FormatPos(field.At),
			displayTypeName(typeName, module),
			field.Field,
		)
	}
	if len(caseInfo.PayloadTypes) == 0 && field.Field == "" {
		return "", EnumCaseInfo{}, true, fmt.Errorf(
			"%s: malformed enum case reference",
			frontend.FormatPos(field.At),
		)
	}
	field.EnumType = typeName
	field.EnumOrdinal = caseInfo.Ordinal
	return typeName, caseInfo, true, nil
}

func resolveEnumCasePattern(
	pattern *frontend.EnumCasePatternExpr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, EnumCaseInfo, bool, error) {
	ref := frontend.TypeRef{
		At:   pattern.At,
		Kind: frontend.TypeRefNamed,
		Name: pattern.TypeName,
	}
	typeName, err := resolveTypeName(&ref, module, imports)
	if err != nil {
		return "", EnumCaseInfo{}, false, err
	}
	info, ok := types[typeName]
	if !ok || info.Kind != TypeEnum {
		if altName, altInfo, found := findUniqueEnumByShortName(pattern.TypeName, module, types); found {
			typeName = altName
			info = altInfo
		} else {
			return "", EnumCaseInfo{}, false, nil
		}
	}
	caseInfo, ok := info.CaseMap[pattern.CaseName]
	if !ok {
		return "", EnumCaseInfo{}, true, fmt.Errorf(
			"%s: unknown enum case '%s' for '%s'",
			frontend.FormatPos(pattern.At),
			pattern.CaseName,
			displayTypeName(typeName, module),
		)
	}
	pattern.EnumType = typeName
	pattern.EnumOrdinal = caseInfo.Ordinal
	pattern.PayloadSlots = append(pattern.PayloadSlots[:0], caseInfo.PayloadSlots...)
	return typeName, caseInfo, true, nil
}

// resolveImportedTypeNameV1 resolves a named type that is not a builtin: a
// bare name through a selective import or the current module, a dotted name
// through the import alias before its first dot.
func resolveImportedTypeNameV1(
	name string,
	at frontend.Position,
	module string,
	imports map[string]string,
) (string, error) {
	head, rest, dotted := strings.Cut(name, ".")
	if !dotted {
		if target, ok := imports[name]; ok {
			if symbol, isSymbol := importSymbolTarget(target); isSymbol {
				return symbol, nil
			}
		}
		return qualifyName(module, name), nil
	}
	if target, ok := imports[head]; ok {
		if _, isSymbol := importSymbolTarget(target); isSymbol {
			return "", fmt.Errorf(
				"%s: selective import '%s' cannot be used as a namespace",
				frontend.FormatPos(at),
				head,
			)
		}
		if strings.Contains(rest, ".") {
			return "", fmt.Errorf(
				"%s: expected '%s.<type>'",
				frontend.FormatPos(at),
				head,
			)
		}
		return target + "." + rest, nil
	}
	return name, nil
}

// splitLastDottedPartV1 splits a name at its last dot. A name with no dot is
// not dotted.
func splitLastDottedPartV1(name string) (head, last string, dotted bool) {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return "", "", false
	}
	return name[:dot], name[dot+1:], true
}

func resolveEnumCaseConstructorCall(
	e *frontend.CallExpr,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) (string, EnumCaseInfo, bool, error) {
	shortName, caseName, dotted := splitLastDottedPartV1(e.Name)
	if !dotted {
		return "", EnumCaseInfo{}, false, nil
	}
	typeRef := frontend.TypeRef{
		At:   e.At,
		Kind: frontend.TypeRefNamed,
		Name: shortName,
	}
	typeName, err := resolveTypeName(&typeRef, module, imports)
	if err != nil {
		return "", EnumCaseInfo{}, false, err
	}
	info, ok := types[typeName]
	if !ok || info.Kind != TypeEnum {
		if altName, altInfo, found := findUniqueEnumByShortName(shortName, module, types); found {
			typeName = altName
			info = altInfo
		} else {
			return "", EnumCaseInfo{}, false, nil
		}
	}
	caseInfo, ok := info.CaseMap[caseName]
	if !ok {
		return "", EnumCaseInfo{}, true, fmt.Errorf(
			"%s: unknown enum case '%s' for '%s'",
			frontend.FormatPos(e.At),
			caseName,
			displayTypeName(typeName, module),
		)
	}
	return typeName, caseInfo, true, nil
}

func findUniqueEnumByShortName(
	shortName string,
	module string,
	types map[string]*TypeInfo,
) (string, *TypeInfo, bool) {
	if localName := qualifyName(module, shortName); localName != shortName {
		if info := types[localName]; info != nil && info.Kind == TypeEnum {
			return localName, info, true
		}
	}
	suffix := "." + shortName
	var foundName string
	var foundInfo *TypeInfo
	for name, info := range types {
		// The name is ruled on first: it is at hand, and the entry is not.
		if name != shortName && !strings.HasSuffix(name, suffix) {
			continue
		}
		if info == nil || info.Kind != TypeEnum {
			continue
		}
		if foundInfo != nil && foundName != name {
			return "", nil, false
		}
		foundName = name
		foundInfo = info
	}
	return foundName, foundInfo, foundInfo != nil
}

func displayTypeName(name, module string) string {
	prefix := module + "."
	if module != "" && strings.HasPrefix(name, prefix) {
		return strings.TrimPrefix(name, prefix)
	}
	return name
}

func symbolBelongsToModule(name, module string) bool {
	if module == "" {
		return !strings.Contains(name, ".")
	}
	return name == module || strings.HasPrefix(name, module+".")
}

func ensureFuncVisible(
	name string,
	sig FuncSig,
	module string,
	pos frontend.Position,
) error {
	if symbolBelongsToModule(name, module) || sig.Public ||
		strings.HasPrefix(name, "core.") {
		return nil
	}
	return fmt.Errorf(
		"%s: private function '%s' is not visible from module '%s'",
		frontend.FormatPos(pos),
		name,
		module,
	)
}

func ensureTypeVisible(
	name string,
	info *TypeInfo,
	module string,
	pos frontend.Position,
) error {
	if info != nil && info.Dynamic != nil && info.Dynamic.Module == module {
		return nil
	}
	if info != nil && info.VisibleOnlyInModule != "" &&
		module != info.VisibleOnlyInModule {
		return fmt.Errorf(
			"%s: %s: sealed type '%s' is not visible from module '%s'",
			frontend.FormatPos(pos),
			frontend.DiagnosticCodeSurfaceTextSealedV1,
			name,
			module,
		)
	}
	if info == nil || symbolBelongsToModule(name, module) || info.Public {
		return nil
	}
	return fmt.Errorf(
		"%s: private type '%s' is not visible from module '%s'",
		frontend.FormatPos(pos),
		name,
		module,
	)
}

func resolveCallName(
	name string,
	module string,
	imports map[string]string,
	pos frontend.Position,
) (string, error) {
	return semanticsworld.ResolveCallName(name, module, imports, pos)
}

func resolveKnownCallName(
	name string,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
	pos frontend.Position,
) (string, error) {
	return semanticsworld.ResolveKnownCallName(
		name,
		func(candidate string) bool {
			_, ok := funcs[candidate]
			return ok
		},
		module, imports, pos,
	)
}

type assignTargetInfo struct {
	Name           string
	Mutable        bool
	Const          bool
	TypeName       string
	Offset         int
	Global         bool
	ActorField     bool
	ActorFieldSlot int
}

func resolveAssignTarget(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	types map[string]*TypeInfo,
) (assignTargetInfo, string, error) {
	if idx, ok := expr.(*frontend.IndexExpr); ok {
		baseName, fields, pos, ok := splitFieldPath(idx.Base)
		if !ok {
			return assignTargetInfo{}, "", fmt.Errorf(
				"%s: invalid assignment target",
				frontend.FormatPos(pos),
			)
		}
		baseType := ""
		baseOffset := 0
		mutable := false
		constant := false
		global := false
		if baseInfo, ok := locals[baseName]; ok {
			baseType = baseInfo.TypeName
			baseOffset = baseInfo.Base
			mutable = baseInfo.Mutable
			constant = baseInfo.Const
		} else if globalInfo, ok := globals[baseName]; ok {
			baseType = globalInfo.TypeName
			baseOffset = globalInfo.DataIndex
			mutable = globalInfo.Mutable
			constant = globalInfo.Const
			global = true
		} else {
			return assignTargetInfo{}, "", fmt.Errorf(
				"%s: unknown identifier '%s'",
				frontend.FormatPos(pos),
				baseName,
			)
		}
		if _, err := ensureTypeInfo(baseType, types); err != nil {
			return assignTargetInfo{}, "", err
		}
		if err := rejectCollectionInternalAssignment(baseType, fields, types, pos); err != nil {
			return assignTargetInfo{}, "", err
		}
		baseType, _, _, err := resolveFieldChain(
			baseType,
			baseOffset,
			fields,
			types,
			pos,
		)
		if err != nil {
			return assignTargetInfo{}, "", err
		}
		info, err := ensureTypeInfo(baseType, types)
		if err != nil {
			return assignTargetInfo{}, "", err
		}
		if info.Kind == TypeStr {
			return assignTargetInfo{}, "", fmt.Errorf(
				"%s: cannot assign into str",
				frontend.FormatPos(pos),
			)
		}
		if info.Kind != TypeSlice && info.Kind != TypeArray && !info.Vector {
			return assignTargetInfo{}, "", fmt.Errorf(
				"%s: cannot index '%s'",
				frontend.FormatPos(pos),
				baseType,
			)
		}
		return assignTargetInfo{
			Name:     baseName,
			Mutable:  mutable,
			Const:    constant,
			TypeName: info.ElemType,
			Global:   global,
		}, info.ElemType, nil
	}

	baseName, fields, pos, ok := splitFieldPath(expr)
	if !ok {
		return assignTargetInfo{}, "", fmt.Errorf(
			"%s: invalid assignment target",
			frontend.FormatPos(pos),
		)
	}
	info, ok := locals[baseName]
	if !ok {
		if globalInfo, ok := globals[baseName]; ok {
			if _, err := ensureTypeInfo(globalInfo.TypeName, types); err != nil {
				return assignTargetInfo{}, "", err
			}
			if err := rejectCollectionInternalAssignment(
				globalInfo.TypeName,
				fields,
				types,
				pos,
			); err != nil {
				return assignTargetInfo{}, "", err
			}
			targetType, _, offset, err := resolveFieldChain(
				globalInfo.TypeName,
				globalInfo.DataIndex,
				fields,
				types,
				pos,
			)
			if err != nil {
				return assignTargetInfo{}, "", err
			}
			return assignTargetInfo{
				Name:     baseName,
				Mutable:  globalInfo.Mutable,
				Const:    globalInfo.Const,
				TypeName: targetType,
				Offset:   offset,
				Global:   true,
			}, targetType, nil
		}
		return assignTargetInfo{}, "", fmt.Errorf(
			"%s: unknown identifier '%s'",
			frontend.FormatPos(pos),
			baseName,
		)
	}
	if _, err := ensureTypeInfo(info.TypeName, types); err != nil {
		return assignTargetInfo{}, "", err
	}
	if err := rejectCollectionInternalAssignment(info.TypeName, fields, types, pos); err != nil {
		return assignTargetInfo{}, "", err
	}
	if info.ActorField {
		if len(fields) > 0 {
			return assignTargetInfo{}, "", fmt.Errorf(
				"%s: '%s' is not a struct",
				frontend.FormatPos(pos),
				info.TypeName,
			)
		}
		return assignTargetInfo{
			Name:           baseName,
			Mutable:        info.Mutable,
			Const:          info.Const,
			TypeName:       info.TypeName,
			ActorField:     true,
			ActorFieldSlot: info.ActorFieldSlot,
		}, info.TypeName, nil
	}
	targetType, _, offset, err := resolveFieldChain(
		info.TypeName,
		info.Base,
		fields,
		types,
		pos,
	)
	if err != nil {
		return assignTargetInfo{}, "", err
	}
	return assignTargetInfo{
		Name:     baseName,
		Mutable:  info.Mutable,
		Const:    info.Const,
		TypeName: targetType,
		Offset:   offset,
	}, targetType, nil
}

func rejectCollectionInternalAssignment(
	typeName string,
	fields []string,
	types map[string]*TypeInfo,
	pos frontend.Position,
) error {
	current := typeName
	for _, field := range fields {
		info, ok := types[current]
		if !ok {
			return fmt.Errorf("%s: unknown type '%s'", frontend.FormatPos(pos), current)
		}
		if err := rejectRepresentationMetadataAssignment(info, field, pos); err != nil {
			return err
		}
		fieldInfo, ok := info.FieldMap[field]
		if !ok {
			return fmt.Errorf("%s: unknown field '%s'", frontend.FormatPos(pos), field)
		}
		current = fieldInfo.TypeName
	}
	return nil
}

func rejectRepresentationMetadataIndexBaseAssignment(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	types map[string]*TypeInfo,
) error {
	baseName, fields, pos, ok := splitFieldPath(expr)
	if !ok || len(fields) == 0 {
		return nil
	}
	if info, ok := locals[baseName]; ok {
		if _, err := ensureTypeInfo(info.TypeName, types); err != nil {
			return err
		}
		return rejectCollectionInternalAssignment(info.TypeName, fields, types, pos)
	}
	if info, ok := globals[baseName]; ok {
		if _, err := ensureTypeInfo(info.TypeName, types); err != nil {
			return err
		}
		return rejectCollectionInternalAssignment(info.TypeName, fields, types, pos)
	}
	return nil
}

func rejectRepresentationMetadataExprAssignment(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	types map[string]*TypeInfo,
) error {
	switch e := expr.(type) {
	case *frontend.FieldAccessExpr:
		if err := rejectRepresentationMetadataIndexBaseAssignment(e, locals, globals, types); err != nil {
			return err
		}
		return rejectRepresentationMetadataExprAssignment(e.Base, locals, globals, types)
	case *frontend.IndexExpr:
		return rejectRepresentationMetadataExprAssignment(e.Base, locals, globals, types)
	default:
		return nil
	}
}

func rejectRepresentationMetadataAssignment(
	info *TypeInfo,
	field string,
	pos frontend.Position,
) error {
	if info == nil {
		return nil
	}
	fieldInfo, fieldKnown := info.FieldMap[field]
	if fieldKnown && fieldInfo.UserAssignable {
		return nil
	}
	if fieldKnown || isReservedRepresentationMetadataField(field) {
		switch info.Kind {
		case TypeArray:
			return fmt.Errorf(
				("%s: cannot assign to fixed-array internals ('ptr'/'len'); " +
					"assign elements via index instead; representation metadata " +
					"field '%s' is not user-assignable in safe code"),
				frontend.FormatPos(pos),
				field,
			)
		case TypeSlice:
			return fmt.Errorf(
				("%s: cannot assign to slice internals ('ptr'/'len'); assign " +
					"elements via index instead; representation metadata field " +
					"'%s' is not user-assignable in safe code"),
				frontend.FormatPos(pos),
				field,
			)
		case TypeStr:
			return fmt.Errorf(
				("%s: cannot assign to string internals ('ptr'/'len'); " +
					"representation metadata field '%s' is not user-assignable " +
					"in safe code"),
				frontend.FormatPos(pos),
				field,
			)
		}
	}
	return nil
}

func ResolveFieldAccessType(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	types map[string]*TypeInfo,
) (assignTargetInfo, string, error) {
	baseName, fields, pos, ok := splitFieldPath(expr)
	if !ok {
		return assignTargetInfo{}, "", fmt.Errorf(
			"%s: invalid field access",
			frontend.FormatPos(pos),
		)
	}
	if info, ok := locals[baseName]; ok {
		if _, err := ensureTypeInfo(info.TypeName, types); err != nil {
			return assignTargetInfo{}, "", err
		}
		targetType, _, offset, err := resolveFieldChain(
			info.TypeName,
			info.Base,
			fields,
			types,
			pos,
		)
		if err != nil {
			return assignTargetInfo{}, "", err
		}
		return assignTargetInfo{
			Name:     baseName,
			Mutable:  info.Mutable,
			Const:    info.Const,
			TypeName: targetType,
			Offset:   offset,
		}, targetType, nil
	}
	if info, ok := globals[baseName]; ok {
		if _, err := ensureTypeInfo(info.TypeName, types); err != nil {
			return assignTargetInfo{}, "", err
		}
		targetType, _, offset, err := resolveFieldChain(
			info.TypeName,
			info.DataIndex,
			fields,
			types,
			pos,
		)
		if err != nil {
			return assignTargetInfo{}, "", err
		}
		return assignTargetInfo{
			Name:     baseName,
			Mutable:  info.Mutable,
			Const:    info.Const,
			TypeName: targetType,
			Offset:   offset,
			Global:   true,
		}, targetType, nil
	}
	return assignTargetInfo{}, "", fmt.Errorf(
		"%s: unknown identifier '%s'",
		frontend.FormatPos(pos),
		baseName,
	)
}

func splitFieldPath(expr frontend.Expr) (string, []string, frontend.Position, bool) {
	return semanticsexpressions.SplitFieldPath(expr)
}

func resolveFieldChain(
	typeName string,
	baseOffset int,
	fields []string,
	types map[string]*TypeInfo,
	pos frontend.Position,
) (string, int, int, error) {
	offset := baseOffset
	current := typeName
	for _, field := range fields {
		info, ok := types[current]
		if !ok {
			return "", 0, 0, fmt.Errorf(
				"%s: unknown type '%s'",
				frontend.FormatPos(pos),
				current,
			)
		}
		if info.Kind != TypeStruct && info.Kind != TypeSlice &&
			info.Kind != TypeArray &&
			info.Kind != TypeStr {
			return "", 0, 0, fmt.Errorf(
				"%s: '%s' is not a struct",
				frontend.FormatPos(pos),
				current,
			)
		}
		fieldInfo, ok := info.FieldMap[field]
		if !ok {
			return "", 0, 0, fmt.Errorf(
				"%s: unknown field '%s'",
				frontend.FormatPos(pos),
				field,
			)
		}
		offset += fieldInfo.Offset
		current = fieldInfo.TypeName
	}
	info, ok := types[current]
	if !ok {
		return "", 0, 0, fmt.Errorf(
			"%s: unknown type '%s'",
			frontend.FormatPos(pos),
			current,
		)
	}
	return current, info.SlotCount, offset, nil
}
