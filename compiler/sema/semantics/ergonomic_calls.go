package semantics

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

const defaultFunctionPrefix = "$default_"

// Compile defaults in the declaration's module. A caller never resolves
// identifiers inside a default, and an unused default still gets checked.
func prepareDefaultFunctions(world *module.World) (bool, error) {
	hasErgonomicCalls := false
	for _, file := range world.Files {
		for _, fn := range file.Funcs {
			hasErgonomicCalls = hasErgonomicCalls || fn.ContextualClosure
			for index := range fn.Params {
				param := &fn.Params[index]
				if param.Default == nil {
					continue
				}
				hasErgonomicCalls = true
				if call, ok := param.Default.(*frontend.CallExpr); ok &&
					strings.Contains(call.Name, defaultFunctionPrefix) {
					continue
				}
				if typeUsesFunctionParams(param.Type, fn.TypeParams) {
					return false, fmt.Errorf(
						"%s: default parameter '%s' needs a concrete type",
						frontend.FormatPos(param.At), param.Name,
					)
				}
				name := defaultFunctionPrefix + hex.EncodeToString([]byte(fn.Name)) +
					"_" + strconv.Itoa(index)
				value := param.Default
				file.Funcs = append(file.Funcs, &frontend.FuncDecl{
					Pos: value.Pos(), Name: name, Synthetic: true, Public: fn.Public,
					ReturnType: substituteTypeRef(param.Type, nil),
					Uses:       append([]string(nil), fn.Uses...),
					Body:       []frontend.Stmt{&frontend.ReturnStmt{At: value.Pos(), Value: value}},
				})
				param.Default = &frontend.CallExpr{At: value.Pos(),
					Name: qualifyName(file.Module, name)}
			}
		}
	}
	return hasErgonomicCalls, nil
}

func typeUsesFunctionParams(ref frontend.TypeRef, params []string) bool {
	if ref.Kind == frontend.TypeRefNamed && contains(params, ref.Name) {
		return true
	}
	for _, list := range [][]frontend.TypeRef{ref.Params, ref.TypeArgs} {
		for _, item := range list {
			if typeUsesFunctionParams(item, params) {
				return true
			}
		}
	}
	for _, item := range []*frontend.TypeRef{ref.Elem, ref.Return, ref.Throws} {
		if item != nil && typeUsesFunctionParams(*item, params) {
			return true
		}
	}
	return false
}

func contextualClosure(expr frontend.Expr) *frontend.ClosureExpr {
	if e, ok := expr.(*frontend.ClosureExpr); ok && e.Decl != nil && e.Decl.ContextualClosure {
		return e
	}
	return nil
}

func declarationTypeContext(
	callee *frontend.FuncDecl, files map[*frontend.FileAST]map[string]string,
	module string, imports map[string]string,
) (string, map[string]string) {
	if callee.Pos.File != "" || len(files) == 1 {
		for file, aliases := range files {
			if file.Path == callee.Pos.File {
				return file.Module, aliases
			}
		}
	}
	for file, aliases := range files {
		for _, declaration := range file.Funcs {
			if declaration == callee {
				return file.Module, aliases
			}
		}
	}
	return module, imports
}

func qualifyClosureSignature(
	ref frontend.TypeRef, typeParams []string, module string, imports map[string]string,
) (frontend.TypeRef, error) {
	out := substituteTypeRef(ref, nil)
	var qualify func(*frontend.TypeRef) error
	qualify = func(part *frontend.TypeRef) error {
		if part == nil {
			return nil
		}
		if part.Kind == frontend.TypeRefNamed && len(part.TypeArgs) == 0 &&
			!contains(typeParams, part.Name) {
			name, err := resolveTypeName(part, module, imports)
			if err != nil {
				return err
			}
			part.Name = name
		}
		for i := range part.Params {
			if err := qualify(&part.Params[i]); err != nil {
				return err
			}
		}
		for _, child := range []*frontend.TypeRef{part.Elem, part.Return, part.Throws} {
			if err := qualify(child); err != nil {
				return err
			}
		}
		return nil
	}
	err := qualify(&out)
	return out, err
}

// Named arguments follow declaration order. Skipping a parameter requires
// a named argument or a trailing closure. This preserves argument evaluation
// and ownership order without introducing hidden copies.
func expandErgonomicArguments(call *frontend.CallExpr, callee *frontend.FuncDecl) error {
	trailing := len(call.Args) != 0 && contextualClosure(call.Args[len(call.Args)-1]) != nil
	usesDefaults := false
	for _, param := range callee.Params {
		usesDefaults = usesDefaults || param.Default != nil
	}
	if !trailing && !usesDefaults {
		return nil
	}
	if len(call.Args) > len(callee.Params) {
		return fmt.Errorf("%s: too many arguments for '%s'", frontend.FormatPos(call.At), call.Name)
	}
	args := make([]frontend.Expr, len(callee.Params))
	next := 0
	for i, arg := range call.Args {
		label := ""
		if i < len(call.ArgLabels) {
			label = call.ArgLabels[i]
		}
		index := next
		switch {
		case trailing && i == len(call.Args)-1 && label == "":
			index = len(args) - 1
		case label != "":
			for index < len(args) && callee.Params[index].Name != label {
				index++
			}
			if index == len(args) {
				return fmt.Errorf("%s: unknown, duplicate, or out-of-order argument label '%s'",
					frontend.FormatPos(arg.Pos()), label)
			}
		case i > 0 && i-1 < len(call.ArgLabels) && call.ArgLabels[i-1] != "":
			return fmt.Errorf("%s: positional argument cannot follow a named argument",
				frontend.FormatPos(arg.Pos()))
		}
		if index < next || index >= len(args) {
			return fmt.Errorf("%s: too many arguments for '%s'",
				frontend.FormatPos(arg.Pos()), call.Name)
		}
		args[index], next = arg, index+1
	}
	for i, param := range callee.Params {
		if args[i] != nil {
			continue
		}
		if param.Default == nil {
			return fmt.Errorf("%s: missing argument '%s' for '%s'",
				frontend.FormatPos(call.At), param.Name, call.Name)
		}
		args[i] = cloneExpr(param.Default, nil)
		if value, ok := args[i].(*frontend.CallExpr); ok {
			value.At = call.At
		}
	}
	call.Args, call.ArgLabels = args, nil
	return nil
}

func configureContextualClosure(
	closure *frontend.ClosureExpr, signature frontend.TypeRef, result string,
) error {
	if signature.Kind != frontend.TypeRefFunction || signature.Return == nil {
		return fmt.Errorf("%s: trailing closure requires a function parameter",
			frontend.FormatPos(closure.At))
	}
	if len(signature.Params) > 1 {
		return fmt.Errorf("%s: trailing closure expects at most one parameter",
			frontend.FormatPos(closure.At))
	}
	decl := closure.Decl
	decl.ReturnType = *signature.Return
	if result != "" {
		decl.ReturnType = frontend.TypeRef{At: closure.At, Kind: frontend.TypeRefNamed, Name: result}
	}
	decl.ReturnOwnership = signature.ReturnOwnership
	decl.Uses = append([]string(nil), signature.Uses...)
	if signature.Throws != nil {
		decl.Throws, decl.HasThrows = *signature.Throws, true
	}
	if len(signature.Params) == 1 {
		param := frontend.ParamDecl{At: closure.At, Name: "it", Type: signature.Params[0]}
		if len(signature.ParamOwnership) != 0 {
			param.Ownership = signature.ParamOwnership[0]
		}
		decl.Params = []frontend.ParamDecl{param}
	}
	return nil
}

func prepareContextualClosure(
	closure *frontend.ClosureExpr, ref frontend.TypeRef, typeParams []string,
	subst, env map[string]string, visit func(frontend.Expr, map[string]string) (string, error),
) error {
	signature := substituteTypeRef(ref, subst)
	if err := configureContextualClosure(closure, signature, ""); err != nil {
		return err
	}
	scope := cloneStringMap(env)
	for _, param := range closure.Decl.Params {
		if typeUsesFunctionParams(param.Type, typeParams) {
			return fmt.Errorf("%s: cannot infer type of 'it' in trailing closure",
				frontend.FormatPos(param.At))
		}
		scope[param.Name] = genericTypeName(param.Type)
	}
	body := closure.Decl.Body[0].(*frontend.ReturnStmt)
	actual, err := visit(body.Value, scope)
	if err != nil {
		return err
	}
	if typeUsesFunctionParams(*signature.Return, typeParams) {
		if actual == "" || actual == "none" {
			return fmt.Errorf("%s: cannot infer the trailing closure return type",
				frontend.FormatPos(body.At))
		}
		if err := bindGenericType(*ref.Return, actual, typeParams, subst); err != nil {
			return fmt.Errorf("%s: %v", frontend.FormatPos(closure.At), err)
		}
		return configureContextualClosure(closure, substituteTypeRef(ref, subst), actual)
	}
	return nil
}
