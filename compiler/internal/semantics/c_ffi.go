package semantics

import (
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

const cFunctionPrefix = "cfn("

type COperation = model.COperation

func (analysis *functionAnalysisState) recordCOperation(
	expr *frontend.CallExpr, operation COperation,
) {
	if analysis == nil {
		return
	}
	if analysis.cOperations == nil {
		analysis.cOperations = make(map[*frontend.CallExpr]COperation)
	}
	analysis.cOperations[expr] = operation
}

func isCFunctionType(name string) bool {
	return strings.HasPrefix(name, cFunctionPrefix) && strings.HasSuffix(name, ")")
}

func cFunctionTypeName(params []string, result string, variadic bool) string {
	items := slices.Clone(params)
	if variadic {
		items = append(items, "...")
	}
	return cFunctionPrefix + strings.Join(append(items, result), ",") + ")"
}

// CFunctionType unpacks a checked C function pointer type. Its callable value
// is one machine pointer. It has no Tetra closure environment.
func CFunctionType(name string) (params []string, result string, variadic, ok bool) {
	if !isCFunctionType(name) {
		return nil, "", false, false
	}
	items := splitGenericTypeList(name[len(cFunctionPrefix) : len(name)-1])
	params, result = items[:len(items)-1], items[len(items)-1]
	if result == "" {
		return nil, "", false, false
	}
	if variadic = len(params) != 0 && params[len(params)-1] == "..."; variadic {
		params = params[:len(params)-1]
	}
	for _, param := range params {
		if param == "" || param == "..." {
			return nil, "", false, false
		}
	}
	return params, result, variadic, !variadic || len(params) != 0
}

func resolveCFunctionType(
	ref *frontend.TypeRef, module string, imports map[string]string,
) (string, error) {
	params := make([]string, len(ref.Params))
	for index := range ref.Params {
		name, err := resolveTypeName(&ref.Params[index], module, imports)
		if err != nil {
			return "", err
		}
		params[index] = name
	}
	result, err := resolveTypeName(ref.Return, module, imports)
	if err != nil {
		return "", err
	}
	return cFunctionTypeName(params, result, ref.Variadic), nil
}

func installCFunctionType(name string, types map[string]*TypeInfo) (*TypeInfo, bool) {
	if !isCFunctionType(name) {
		return nil, false
	}
	ptr := types["ptr"]
	info := &TypeInfo{
		Name: name, Kind: TypePtr, Public: true, SlotCount: 1,
		ScalarBytes: ptr.ScalarBytes, ScalarAlign: ptr.ScalarAlign,
	}
	types[name] = info
	return info, true
}

func validateExternSymbol(name string, at frontend.Position) error {
	if strings.HasPrefix(name, "__tetra_") || strings.HasPrefix(name, "__rt.") {
		return effectDiagnosticf(at, "C symbol %q is reserved for the runtime", name)
	}
	if !tobj.ValidCLinkName(name) {
		return effectDiagnosticf(at, "invalid C symbol name %q", name)
	}
	return nil
}

func validateExternSignature(
	fn *frontend.FuncDecl, params []string, result string, types map[string]*TypeInfo,
) error {
	if err := validateExternSymbol(fn.Extern, fn.Pos); err != nil {
		return err
	}
	for index, param := range fn.Params {
		if param.Ownership != "" {
			return effectDiagnosticf(param.At, "C parameters cannot use ownership markers")
		}
		if err := validateCValue(params[index], false, types); err != nil {
			return effectDiagnosticf(param.At, "C parameter %q: %s", param.Name, err)
		}
	}
	if err := validateCValue(result, true, types); err != nil {
		return effectDiagnosticf(fn.ReturnType.At, "C result: %s", err)
	}
	return nil
}

func validateCValue(name string, result bool, types map[string]*TypeInfo) error {
	return validateCValueTree(name, result, types, map[string]bool{})
}

func validateCValueTree(
	name string, result bool, types map[string]*TypeInfo, visiting map[string]bool,
) error {
	if result && name == "void" {
		return nil
	}
	if visiting[name] {
		return fmt.Errorf("recursive C value %q needs a pointer", name)
	}
	visiting[name] = true
	defer delete(visiting, name)
	if params, result, _, ok := CFunctionType(name); ok {
		for _, param := range params {
			if err := validateCValueTree(param, false, types, visiting); err != nil {
				return err
			}
		}
		return validateCValueTree(result, true, types, visiting)
	}
	if isRawAddress(name) || ScalarKind(name, types) != 0 ||
		name == "bool" || name == "c_int" || name == "c_uint" {
		return nil
	}
	if info := types[name]; info != nil && info.Kind == TypeStruct && !info.Opaque &&
		info.DropMethod == "" && len(info.Fields) != 0 {
		repr, err := frontend.StructRepresentation(info.Repr)
		if err == nil && repr.C {
			for _, field := range info.Fields {
				if err := validateCValueTree(field.TypeName, false, types, visiting); err != nil {
					return fmt.Errorf("field %q: %w", field.Name, err)
				}
			}
			return nil
		}
	}
	return fmt.Errorf("type %q is not a scalar, pointer, or repr(C) record", name)
}

func requireCOperation(
	at frontend.Position, state *regionState, effects *effectContext,
) error {
	if !state.inUnsafe() {
		return effectDiagnosticf(at, "C FFI requires an unsafe block")
	}
	return effects.requireAll(at, []string{"link"})
}

func validateCForeignCallContext(
	at frontend.Position, effects *effectContext, funcs map[string]FuncSig,
) error {
	if caller, ok := currentCallerSignature(effects, funcs); ok &&
		hasStrictSemanticCallClauses(caller) {
		return effectDiagnosticf(at, "semantic clause '%s' forbids an unchecked C call",
			firstStrictSemanticCallClause(caller))
	}
	return nil
}

func cStaticAccess(
	expr frontend.Expr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
) (GlobalInfo, bool) {
	path, ok := resourcePathForExpr(expr)
	if !ok {
		return GlobalInfo{}, false
	}
	root, _, _ := strings.Cut(path, ".")
	if _, local := locals[root]; local {
		return GlobalInfo{}, false
	}
	global := globals[root]
	return global, global.Extern != ""
}

func cStaticAddress(
	call *frontend.CallExpr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
) (string, string, error) {
	if len(call.Args) == 1 {
		if _, named := call.Args[0].(*frontend.IdentExpr); named {
			if global, ok := cStaticAccess(call.Args[0], locals, globals); ok {
				qualifier := "*const "
				if global.Mutable {
					qualifier = "*mut "
				}
				return qualifier + global.TypeName, global.Extern, nil
			}
		}
	}
	return "", "", effectDiagnosticf(call.At, "address-of requires a named C static")
}

func cCallbackReceiver(
	call *frontend.CallExpr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	infer func(frontend.Expr) (string, error),
) (frontend.Expr, string) {
	path := strings.Split(call.Name, ".")
	if _, local := locals[path[0]]; !local {
		if _, global := globals[path[0]]; !global {
			return nil, ""
		}
	}
	var receiver frontend.Expr = &frontend.IdentExpr{At: call.At, Name: path[0]}
	for _, field := range path[1:] {
		receiver = &frontend.FieldAccessExpr{At: call.At, Base: receiver, Field: field}
	}
	if name, err := infer(receiver); err == nil && isCFunctionType(name) {
		return receiver, name
	}
	return nil, ""
}

func checkCCall(
	call *frontend.CallExpr, shape COperation, fixed []string, declaredEffects []string,
	types map[string]*TypeInfo, state *regionState, effects *effectContext,
	analysis *functionAnalysisState, check func(frontend.Expr) (string, error),
) (string, int, error) {
	if err := requireCOperation(call.At, state, effects); err != nil {
		return "", regionNone, err
	}
	if err := effects.requireAll(call.At, declaredEffects); err != nil {
		return "", regionNone, err
	}
	if len(call.TypeArgs) != 0 || slices.ContainsFunc(call.ArgLabels, nonemptyArgLabel) {
		return "", regionNone, effectDiagnosticf(call.At, "C calls take positional arguments")
	}
	if len(call.Args) < len(fixed) || !shape.Variadic && len(call.Args) != len(fixed) {
		return "", regionNone, effectDiagnosticf(call.At, "incorrect argument count for C call")
	}
	if shape.Receiver != nil {
		if _, err := check(shape.Receiver); err != nil {
			return "", regionNone, err
		}
	}
	shape.Args = make([]string, len(call.Args))
	shape.Fixed = len(fixed)
	for index, arg := range call.Args {
		if index < len(fixed) {
			applyTypeExpectation(arg, fixed[index])
		}
		actual, err := check(arg)
		if err != nil {
			return "", regionNone, err
		}
		if index < len(fixed) {
			if !typesCompatibleWithNullPtr(fixed[index], actual, arg) {
				return "", regionNone, effectDiagnosticf(arg.Pos(),
					"C argument %d expects %q, got %q", index+1, fixed[index], actual)
			}
			shape.Args[index] = fixed[index]
		} else {
			if err := validateCValue(actual, false, types); err != nil {
				return "", regionNone, effectDiagnosticf(arg.Pos(), "C variadic argument: %s", err)
			}
			shape.Args[index] = cPromoteVariadic(actual)
		}
	}
	if analysis != nil {
		analysis.touchesMutableGlobals = true
	}
	analysis.recordCOperation(call, shape)
	call.ResolvedType = shape.Result
	return shape.Result, regionNone, nil
}

func nonemptyArgLabel(label string) bool { return label != "" }

func cPromoteVariadic(name string) string {
	switch name {
	case "f32":
		return "f64"
	case "i8", "i16", "u8", "u16", "bool":
		return "i32"
	default:
		return name
	}
}

func resolveCFunctionAddress(
	call *frontend.CallExpr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	funcs map[string]FuncSig, module string, imports map[string]string,
) (typeName, symbol string, err error) {
	if len(call.Args) != 1 || len(call.TypeArgs) != 1 {
		return "", "", nil
	}
	destination, err := resolveTypeName(&call.TypeArgs[0], module, imports)
	if err != nil || !isCFunctionType(destination) {
		return "", "", err
	}
	path, named := resourcePathForExpr(call.Args[0])
	if !named {
		return "", "", nil
	}
	root, _, _ := strings.Cut(path, ".")
	if _, local := locals[root]; local {
		return "", "", nil
	}
	if _, global := globals[root]; global {
		return "", "", nil
	}
	name, err := resolveKnownCallName(path, funcs, module, imports, call.At)
	if err != nil {
		return "", "", nil
	}
	sig, ok := funcs[name]
	if !ok {
		return "", "", nil
	}
	if err := ensureFuncVisible(name, sig, module, call.At); err != nil {
		return "", "", err
	}
	address := sig.Extern
	if address == "" {
		address = sig.ExportSymbol
	}
	if err := validateExternSymbol(address, call.At); err != nil {
		return "", "", err
	}
	if address == "" {
		return "", "", effectDiagnosticf(call.At,
			"a C callback must name an extern or @export function")
	}
	if destination != cFunctionTypeName(sig.ParamTypes, sig.ReturnType, sig.Variadic) {
		return "", "", effectDiagnosticf(call.At, "C function pointer signature does not match %q", path)
	}
	return destination, address, nil
}
