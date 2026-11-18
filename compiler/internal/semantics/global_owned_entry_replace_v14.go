package semantics

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const globalEntryReplacePrefixV14 = "__tetra_global_replace_v14_"

// liftGlobalEntryReplacementsV14 moves an entry-frame replacement of a flat
// owned-slice root inside control flow into a private callee. The callee then
// uses the checked callee replacement contract (inout writeback, fresh
// producer, canonical old-value cleanup) unchanged. Only a direct call to a
// synchronous non-throwing entry-module function qualifies. Literal
// arguments move into the callee; every other argument is a call-free read
// of entry locals that the entry frame evaluates in source order and passes
// by value into a scalar parameter (V8 wave 10: scalar source inputs), so
// the lifted statement keeps its evaluation order and its effects and
// captures no entry-frame local. Top-level entry statements and direct
// allocation intrinsics already have an entry-frame proof and stay in place.
func liftGlobalEntryReplacementsV14(world *module.World, roots []globalProcessRootV7,
	names map[string]int,
) (*module.World, error) {
	entry := world.ByModule[world.EntryModule]
	if entry == nil {
		return world, nil
	}
	functions := map[string]*frontend.FuncDecl{}
	var main *frontend.FuncDecl
	for _, fn := range entry.Funcs {
		if fn == nil {
			continue
		}
		if strings.HasPrefix(fn.Name, globalEntryReplacePrefixV14) {
			return nil, globalRootErrorV7(fn.Pos,
				"reserved global replace name prefix '%s' in '%s'",
				globalEntryReplacePrefixV14, fn.Name)
		}
		functions[fn.Name] = fn
		if fn.Name == "main" {
			main = fn
		}
	}
	for _, global := range entry.Globals {
		if global != nil && strings.HasPrefix(global.Name, globalEntryReplacePrefixV14) {
			return nil, globalRootErrorV7(global.At,
				"reserved global replace name prefix '%s' in '%s'",
				globalEntryReplacePrefixV14, global.Name)
		}
	}
	if main == nil || main.Async || main.Closure || len(main.Params) != 0 {
		return world, nil
	}
	bound, err := globalEntryBoundNamesV14(main.Body)
	if err != nil {
		return nil, err
	}
	var helpers []*frontend.FuncDecl
	lift := func(stmts []frontend.Stmt) []frontend.Stmt {
		var out []frontend.Stmt
		for index, stmt := range stmts {
			assign, ok := stmt.(*frontend.AssignStmt)
			if !ok || !globalEntryReplacementV14(assign, roots, names, functions,
				bound) {
				if out != nil {
					out = append(out, stmt)
				}
				continue
			}
			if out == nil {
				out = append(make([]frontend.Stmt, 0, len(stmts)), stmts[:index]...)
			}
			// Release plans are keyed by statement position: the synthetic
			// return must not share the replacement's source.
			at, end := assign.At, assign.At
			end.Col++
			name := fmt.Sprintf("%s%d", globalEntryReplacePrefixV14, len(helpers))
			lifted, params, args := globalEntryScalarArgsV14(assign, name,
				functions[assign.Value.(*frontend.CallExpr).Name])
			helpers = append(helpers, &frontend.FuncDecl{
				Pos: at, Name: name, Uses: append([]string(nil), main.Uses...),
				Params:     params,
				ReturnType: frontend.TypeRef{At: at, Name: "Int"},
				Body: []frontend.Stmt{lifted, &frontend.ReturnStmt{At: end,
					Value: &frontend.NumberExpr{At: end,
						Literal: frontend.IntegerLiteralV1{BaseU8: 10}}}},
			})
			out = append(out, &frontend.ExprStmt{At: at,
				Expr: &frontend.CallExpr{At: at, Name: name, Args: args}})
		}
		if out == nil {
			return stmts
		}
		return out
	}
	body, err := rewriteGlobalNodesV7(main.Body, func(node any) (any, error) {
		switch value := node.(type) {
		case *frontend.IfStmt:
			value.Then, value.Else = lift(value.Then), lift(value.Else)
		case *frontend.IfLetStmt:
			value.Then, value.Else = lift(value.Then), lift(value.Else)
		case *frontend.WhileStmt:
			value.Body = lift(value.Body)
		case *frontend.ForRangeStmt:
			value.Body = lift(value.Body)
		case *frontend.MatchStmt:
			for index := range value.Cases {
				value.Cases[index].Body = lift(value.Cases[index].Body)
			}
		}
		return node, nil
	})
	if err != nil {
		return nil, err
	}
	if len(helpers) == 0 {
		return world, nil
	}
	clone := *main
	clone.Body = body.([]frontend.Stmt)
	copy := *entry
	copy.Funcs = make([]*frontend.FuncDecl, 0, len(entry.Funcs)+len(helpers))
	for _, fn := range entry.Funcs {
		if fn == main {
			fn = &clone
		}
		copy.Funcs = append(copy.Funcs, fn)
	}
	copy.Funcs = append(copy.Funcs, helpers...)
	result := *world
	result.Files = append([]*frontend.FileAST(nil), world.Files...)
	result.ByModule = make(map[string]*frontend.FileAST, len(world.ByModule))
	for name, file := range world.ByModule {
		result.ByModule[name] = file
	}
	for index, file := range result.Files {
		if file == entry {
			result.Files[index] = &copy
		}
	}
	result.ByModule[entry.Module] = &copy
	return &result, nil
}

func globalEntryReplacementV14(assign *frontend.AssignStmt, roots []globalProcessRootV7,
	names map[string]int, functions map[string]*frontend.FuncDecl, bound map[string]bool,
) bool {
	target, bare := assign.Target.(*frontend.IdentExpr)
	if !bare || assign.CompoundValue != nil || bound[target.Name] {
		return false
	}
	index, rooted := names[target.Name]
	if !rooted || index >= len(roots) || !ownedAllocationSliceType(roots[index].typeName) {
		return false
	}
	call, direct := assign.Value.(*frontend.CallExpr)
	if !direct || len(call.TypeArgs) != 0 || len(call.ArgLabels) != 0 ||
		blockLocalBirthIsAllocationV1(call) {
		return false
	}
	// A main-local binding (a closure variable, a pattern binding) may
	// shadow the module function; the lifted callee would not see it.
	callee := functions[call.Name]
	if callee == nil || bound[call.Name] || callee.Name == "main" || callee.Async || callee.Closure ||
		callee.HasThrows || len(callee.TypeParams) != 0 {
		return false
	}
	if len(call.Args) != len(callee.Params) {
		return false
	}
	for index, arg := range call.Args {
		switch arg.(type) {
		case *frontend.NumberExpr, *frontend.BoolLitExpr:
			continue
		}
		// A computed argument stays in the entry frame and passes by value
		// into a scalar parameter of the lifted callee (V8 wave 10: scalar
		// source parameters). It must only read main's own locals.
		param := callee.Params[index]
		if param.Ownership != "" || !globalEntryScalarParamV14(param.Type) ||
			!globalEntryLocalReadV14(arg, names, bound) {
			return false
		}
	}
	return true
}

// globalEntryScalarArgsV14 keeps literal arguments in the lifted statement
// and turns every other argument into a by-value scalar parameter of the
// lifted callee. The entry frame evaluates those arguments in source order
// before the call, exactly where the original statement evaluated them; the
// original callee then runs inside the lifted callee, as before.
func globalEntryScalarArgsV14(assign *frontend.AssignStmt, name string,
	callee *frontend.FuncDecl,
) (*frontend.AssignStmt, []frontend.ParamDecl, []frontend.Expr) {
	call := assign.Value.(*frontend.CallExpr)
	var params []frontend.ParamDecl
	var args []frontend.Expr
	inner := *call
	inner.Args = append([]frontend.Expr(nil), call.Args...)
	for index, arg := range call.Args {
		switch arg.(type) {
		case *frontend.NumberExpr, *frontend.BoolLitExpr:
			continue
		}
		param := fmt.Sprintf("%s_arg%d", name, len(params))
		typeRef := callee.Params[index].Type
		typeRef.At = arg.Pos()
		params = append(params, frontend.ParamDecl{At: arg.Pos(), Name: param, Type: typeRef})
		args = append(args, arg)
		inner.Args[index] = &frontend.IdentExpr{At: arg.Pos(), Name: param}
	}
	if len(params) == 0 {
		return assign, nil, nil
	}
	lifted := *assign
	lifted.Value = &inner
	return &lifted, params, args
}

func globalEntryScalarParamV14(ref frontend.TypeRef) bool {
	if ref.Kind != frontend.TypeRefNamed || len(ref.TypeArgs) != 0 {
		return false
	}
	name, builtin := canonicalBuiltinType(ref.Name)
	switch {
	case !builtin:
		return false
	case name == "i32", name == "i64", name == "u32", name == "u8", name == "u16",
		name == "bool":
		return true
	}
	return false
}

// globalEntryLocalReadV14 accepts literals, reads of main-bound locals that
// are not process roots, and non-short-circuit arithmetic over them. No call
// runs, so the argument has no effect the lifted callee could reorder.
func globalEntryLocalReadV14(expr frontend.Expr, names map[string]int,
	bound map[string]bool,
) bool {
	switch value := expr.(type) {
	case *frontend.NumberExpr, *frontend.BoolLitExpr:
		return true
	case *frontend.IdentExpr:
		_, rooted := names[value.Name]
		return bound[value.Name] && !rooted && !strings.Contains(value.Name, ".")
	case *frontend.BinaryExpr:
		return value.Op != frontend.TokenAmpAmp && value.Op != frontend.TokenPipePipe &&
			globalEntryLocalReadV14(value.Left, names, bound) &&
			globalEntryLocalReadV14(value.Right, names, bound)
	case *frontend.UnaryExpr:
		return (value.Op == frontend.TokenMinus || value.Op == frontend.TokenBang) &&
			globalEntryLocalReadV14(value.X, names, bound)
	}
	return false
}

// globalEntryBoundNamesV14 over-approximates the names main's body may bind:
// every string or []string field of every statement and expression node,
// except a plain identifier read and a call's own callee name and resolved
// type (neither binds; patterns bind through Some and enum-case patterns,
// whose names are collected). A name in this set is
// never resolved against module scope by the lift, so a local, a pattern
// binding or a closure variable that shadows a function or a root keeps the
// statement in place (and refused when it has no entry-frame proof).
func globalEntryBoundNamesV14(body []frontend.Stmt) (map[string]bool, error) {
	bound := map[string]bool{}
	_, err := rewriteGlobalNodesV7(body, func(node any) (any, error) {
		value := reflect.ValueOf(node).Elem()
		if value.Kind() != reflect.Struct {
			return node, nil
		}
		if _, read := node.(*frontend.IdentExpr); read {
			return node, nil
		}
		_, call := node.(*frontend.CallExpr)
		for index := 0; index < value.NumField(); index++ {
			field := value.Type().Field(index)
			if call && (field.Name == "Name" || field.Name == "ResolvedType") {
				continue
			}
			switch item := value.Field(index); {
			case item.Kind() == reflect.String:
				bound[item.String()] = true
			case item.Kind() == reflect.Slice && item.Type().Elem().Kind() == reflect.String:
				for at := 0; at < item.Len(); at++ {
					bound[item.Index(at).String()] = true
				}
			}
		}
		return node, nil
	})
	return bound, err
}
