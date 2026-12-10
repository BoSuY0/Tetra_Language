package lower

import (
	"slices"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/sema/semantics"
	"tetra_language/compiler/sema/semantics/world"
)

type dispatchParameter struct {
	index, arity int
	typeName     string
	concrete     string
	unknown      bool
	forwarded    []*dispatchParameter
}

func (p *dispatchParameter) merge(concrete string, unknown bool) bool {
	if p.unknown || !unknown && (concrete == "" || p.concrete == concrete) {
		return false
	}
	if unknown || p.concrete != "" {
		p.concrete, p.unknown = "", true
	} else {
		p.concrete = concrete
	}
	return true
}

// collectDynamicDispatchProofs tracks erased type identities, not the data
// they point to. A descriptor may enter a private function through a checked
// cast or by forwarding another unchanged descriptor. Every other entrance
// or use keeps runtime dispatch.
func collectDynamicDispatchProofs(checked *semantics.CheckedProgram) map[string]map[string]string {
	graph := dispatchCallGraph{checked: checked, params: map[string]dispatchParameters{}}
	for _, fn := range checked.Funcs {
		if params := dispatchCandidates(checked, fn); len(params) != 0 {
			graph.params[fn.Name] = params
		}
	}
	if len(graph.params) == 0 {
		return nil
	}
	for _, fn := range checked.Funcs {
		if fn.Decl != nil && !graph.scan(fn) {
			return nil
		}
	}
	for module, globals := range checked.GlobalsByModule {
		fn := semantics.CheckedFunc{Module: module}
		for _, global := range globals {
			graph.exclude(fn, global.FunctionValue, frontend.Position{})
		}
	}
	return graph.solve()
}

type dispatchParameters map[string]*dispatchParameter

func dispatchCandidates(
	checked *semantics.CheckedProgram, fn semantics.CheckedFunc,
) dispatchParameters {
	d := fn.Decl
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok || d == nil || fn.Name == checked.MainName || len(fn.ActorState) != 0 ||
		d.Public || d.ExportName != "" || d.Async || d.Closure || d.Synthetic ||
		d.Extern != "" || d.Variadic || d.ExtensionOf != "" || d.Driver.NeedsELFLayout() ||
		sig.Public || sig.ExportSymbol != "" || sig.Generic || len(d.Params) != len(sig.ParamTypes) {
		return nil
	}
	if app := checked.SurfaceApp; app != nil &&
		(fn.Name == app.InitName || fn.Name == app.UpdateName || fn.Name == app.ViewName) {
		return nil
	}
	var params dispatchParameters
	for i, param := range d.Params {
		name := sig.ParamTypes[i]
		info := checked.Types[name]
		local, present := fn.Locals[param.Name]
		if info == nil || info.Dynamic == nil || !present || local.TypeName != name ||
			local.Mutable || param.Ownership != "" && param.Ownership != "borrow" {
			continue
		}
		if params == nil {
			params = dispatchParameters{}
		}
		params[param.Name] = &dispatchParameter{index: i, arity: len(d.Params), typeName: name}
	}
	return params
}

type dispatchCallGraph struct {
	checked *semantics.CheckedProgram
	params  map[string]dispatchParameters
}

func (g dispatchCallGraph) resolve(
	fn semantics.CheckedFunc, name string, at frontend.Position,
) string {
	if name == "" {
		return ""
	}
	known := func(name string) bool {
		_, ok := g.checked.FuncSigs[name]
		return ok
	}
	resolved, _ := world.ResolveKnownCallName(name, known, fn.Module, fn.Imports, at)
	return resolved
}

func (g dispatchCallGraph) exclude(fn semantics.CheckedFunc, name string, at frontend.Position) {
	for _, param := range g.params[g.resolve(fn, name, at)] {
		param.merge("", true)
	}
}

func (g dispatchCallGraph) scan(fn semantics.CheckedFunc) bool {
	params := g.params[fn.Name]
	globals := g.checked.GlobalsByModule[fn.Module]
	allowed := map[*frontend.IdentExpr]bool{}
	nestedCalls := map[*frontend.CallExpr]bool{}
	bound, shadowed := map[string]bool{}, map[string]bool{}
	var casts []dispatchCast
	for _, param := range fn.Decl.Params {
		bound[param.Name] = true
	}
	excludeLocal := func(name string) {
		if param := params[name]; param != nil {
			param.merge("", true)
		}
	}
	bind := func(name string) {
		shadowed[name] = shadowed[name] || bound[name]
		bound[name] = true
		excludeLocal(name)
	}
	for _, local := range fn.Locals {
		g.exclude(fn, local.FunctionValue, frontend.Position{})
	}
	g.exclude(fn, g.checked.FuncSigs[fn.Name].ReturnFunctionSymbol, frontend.Position{})
	closed := rangeproof.WalkClosedSource(fn.Decl.Body, func(stmt frontend.Stmt) bool {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			bind(s.Name)
		case *frontend.ForRangeStmt:
			bind(s.Name)
		case *frontend.UnsafeStmt:
			for name := range params {
				excludeLocal(name)
			}
		}
		return true
	}, func(expr frontend.Expr) bool {
		switch e := expr.(type) {
		case *frontend.CallExpr:
			if nestedCalls[e] {
				// The enclosing function's locals do not type the closure body.
				g.exclude(fn, e.Name, e.At)
				return true
			}
			if _, _, ok := semantics.DynamicCall(e.Name, g.checked.Types); ok && len(e.Args) != 0 {
				if id, ok := e.Args[0].(*frontend.IdentExpr); ok {
					allowed[id] = true
				}
			}
			casts = g.scanCall(fn, e, globals, params, allowed, casts)
		case *frontend.IdentExpr:
			g.exclude(fn, e.Name, e.At)
			if !allowed[e] {
				excludeLocal(e.Name)
			}
			delete(allowed, e)
		case *frontend.FieldAccessExpr:
			g.exclude(fn, simpleExprPath(e), e.At)
		case *frontend.StringLitExpr:
			// Some runtime intrinsics name a task entry with a string.
			g.exclude(fn, string(e.Value), e.At)
		case *frontend.ClosureExpr:
			for _, capture := range e.Captures {
				excludeLocal(capture.Name)
			}
			if e.Decl == nil {
				return false
			}
			for _, param := range e.Decl.Params {
				excludeLocal(param.Name)
			}
			return rangeproof.WalkClosedSource(e.Decl.Body, nil, func(expr frontend.Expr) bool {
				if call, ok := expr.(*frontend.CallExpr); ok {
					nestedCalls[call] = true
				}
				return true
			})
		case *frontend.SomePatternExpr:
			// An arm can have a different binding than the function's type table.
			shadowed[e.Name] = true
			excludeLocal(e.Name)
		case *frontend.EnumCasePatternExpr:
			for _, name := range e.Bindings {
				shadowed[name] = true
				excludeLocal(name)
			}
		}
		return true
	})
	if !closed {
		return false
	}
	for _, cast := range casts {
		concrete := g.castConcrete(fn, globals, shadowed, cast.value, cast.param.typeName)
		cast.param.merge(concrete, concrete == "")
	}
	return true
}

type dispatchCast struct {
	param *dispatchParameter
	value frontend.Expr
}

func (g dispatchCallGraph) scanCall(
	fn semantics.CheckedFunc, call *frontend.CallExpr, globals map[string]semantics.GlobalInfo,
	params dispatchParameters, allowed map[*frontend.IdentExpr]bool, casts []dispatchCast,
) []dispatchCast {
	name := g.resolve(fn, call.Name, call.At)
	callee := g.params[name]
	if len(callee) == 0 {
		return casts
	}
	root, _, _ := strings.Cut(call.Name, ".")
	_, local := fn.Locals[root]
	_, global := globals[root]
	for _, param := range callee {
		if local || global || len(call.Args) != param.arity ||
			slices.ContainsFunc(call.ArgLabels, func(label string) bool { return label != "" }) {
			param.merge("", true)
			continue
		}
		arg := call.Args[param.index]
		if id, ok := arg.(*frontend.IdentExpr); ok {
			if src := params[id.Name]; src != nil && src.typeName == param.typeName {
				src.forwarded = append(src.forwarded, param)
				allowed[id] = true
				continue
			}
		}
		casts = append(casts, dispatchCast{param, arg})
	}
	return casts
}

func (g dispatchCallGraph) castConcrete(
	fn semantics.CheckedFunc, globals map[string]semantics.GlobalInfo,
	shadowed map[string]bool, value frontend.Expr, name string,
) string {
	pointer := dynamicCastOperand(value, name)
	var source string
	switch e := pointer.(type) {
	case *frontend.IdentExpr:
		if shadowed[e.Name] {
			return ""
		}
		if local, ok := fn.Locals[e.Name]; ok {
			source = local.TypeName
		} else {
			source = globals[e.Name].TypeName
		}
	case *frontend.CallExpr:
		if e.Name == frontend.CastCall {
			source = e.ResolvedType
		}
	}
	return dynamicImplementation(source, g.checked.Types[name].Dynamic)
}

func (g dispatchCallGraph) solve() map[string]map[string]string {
	var queue []*dispatchParameter
	for _, params := range g.params {
		for _, param := range params {
			if param.concrete != "" || param.unknown {
				queue = append(queue, param)
			}
		}
	}
	propagate := func() {
		for len(queue) != 0 {
			src := queue[0]
			queue = queue[1:]
			for _, dst := range src.forwarded {
				if dst.merge(src.concrete, src.unknown) {
					queue = append(queue, dst)
				}
			}
		}
	}
	propagate()
	// A forwarding cycle without a checked cast proves no type identity.
	for _, params := range g.params {
		for _, param := range params {
			if param.concrete == "" && param.merge("", true) {
				queue = append(queue, param)
			}
		}
	}
	propagate()
	proofs := map[string]map[string]string{}
	for name, params := range g.params {
		for local, param := range params {
			if param.concrete != "" {
				if proofs[name] == nil {
					proofs[name] = map[string]string{}
				}
				proofs[name][local] = param.concrete
			}
		}
	}
	return proofs
}
