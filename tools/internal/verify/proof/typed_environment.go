package proof

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

func nodeParents(root ast.Node) map[ast.Node]ast.Node {
	parents := map[ast.Node]ast.Node{}
	var stack []ast.Node
	ast.Inspect(root, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) != 0 {
			parents[node] = stack[len(stack)-1]
		}
		stack = append(stack, node)
		return true
	})
	return parents
}

type environmentFlow struct {
	info    *types.Info
	parents map[ast.Node]ast.Node
	uses    map[types.Object][]*ast.Ident
	scanner *TypedProcessClassifier
	pkg     *typedPackage
}

type environmentState struct {
	visited map[types.Object]bool
	sink    bool
}

func newEnvironmentFlow(
	info *types.Info, body ast.Node, parents map[ast.Node]ast.Node,
) *environmentFlow {
	flow := &environmentFlow{info: info, parents: parents, uses: map[types.Object][]*ast.Ident{}}
	ast.Inspect(body, func(node ast.Node) bool {
		if id, ok := node.(*ast.Ident); ok {
			if object := info.Uses[id]; object != nil {
				flow.uses[object] = append(flow.uses[object], id)
			}
		}
		return true
	})
	return flow
}

func (f *environmentFlow) safe(id *ast.Ident) bool {
	selector, ok := f.parents[id].(*ast.SelectorExpr)
	if !ok || selector.Sel != id {
		return false
	}
	call, ok := f.parents[selector].(*ast.CallExpr)
	state := &environmentState{visited: map[types.Object]bool{}}
	return ok && call.Fun == selector && len(call.Args) == 0 && f.follow(call, state) && state.sink
}

func (f *environmentFlow) follow(node ast.Expr, state *environmentState) bool {
	switch parent := f.parents[node].(type) {
	case *ast.ParenExpr:
		return f.follow(parent, state)
	case *ast.CallExpr:
		id, ok := parent.Fun.(*ast.Ident)
		_, builtin := f.info.Uses[id].(*types.Builtin)
		if ok && builtin && id.Name == "append" {
			return f.follow(parent, state)
		}
		return f.environmentArgument(parent, node, state)
	case *ast.ReturnStmt:
		return f.returnedEnvironment(parent, node, state)
	case *ast.KeyValueExpr:
		literal, ok := f.parents[parent].(*ast.CompositeLit)
		id, key := parent.Key.(*ast.Ident)
		valid := ok && key && parent.Value == node && id.Name == "Env" &&
			environmentReceiver(f.info.TypeOf(literal)) && f.environmentLiteralSafe(literal)
		state.sink = state.sink || valid
		return valid
	case *ast.AssignStmt:
		if len(parent.Rhs) != 1 || parent.Rhs[0] != node || len(parent.Lhs) != 1 {
			return false
		}
		if selector, ok := parent.Lhs[0].(*ast.SelectorExpr); ok {
			selection := f.info.Selections[selector]
			valid := selector.Sel.Name == "Env" && selection != nil &&
				selection.Kind() == types.FieldVal && environmentReceiver(selection.Recv()) &&
				f.environmentFieldUnread(selector)
			state.sink = state.sink || valid
			return valid
		}
		id, ok := parent.Lhs[0].(*ast.Ident)
		return ok && f.followVariable(id, state)
	case *ast.ValueSpec:
		if len(parent.Values) != 1 || parent.Values[0] != node || len(parent.Names) != 1 {
			return false
		}
		return f.followVariable(parent.Names[0], state)
	case *ast.RangeStmt:
		return parent.X == node && f.filterRange(parent, state)
	}
	return false
}

func environmentReceiver(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	path, name := named.Obj().Pkg().Path(), named.Obj().Name()
	return path == "os/exec" && name == "Cmd" ||
		(path == "os" || path == "syscall") && name == "ProcAttr"
}

func (f *environmentFlow) environmentFieldUnread(field *ast.SelectorExpr) bool {
	id, ok := field.X.(*ast.Ident)
	if !ok {
		return false
	}
	object := f.info.Uses[id]
	if object == nil {
		return false
	}
	return f.commandVariableSafe(object)
}

func (f *environmentFlow) commandVariableSafe(object types.Object) bool {
	return f.commandVariableSafeSeen(object, map[processParameter]bool{})
}

func (f *environmentFlow) commandVariableSafeSeen(
	object types.Object, seen map[processParameter]bool,
) bool {
	for _, use := range f.uses[object] {
		if assign, ok := f.parents[use].(*ast.AssignStmt); ok && assign.Tok == token.ASSIGN {
			written := false
			for _, lhs := range assign.Lhs {
				written = written || lhs == use
			}
			if written {
				continue
			}
		}
		if call, ok := f.parents[use].(*ast.CallExpr); ok {
			if !f.commandArgument(call, use, seen) {
				return false
			}
			continue
		}
		selector, ok := f.parents[use].(*ast.SelectorExpr)
		if !ok || selector.X != use {
			return false
		}
		if selector.Sel.Name == "Environ" || selector.Sel.Name == "String" {
			return false
		}
		if selector.Sel.Name != "Env" && selector.Sel.Name != "Path" && selector.Sel.Name != "Args" {
			continue
		}
		var writeExpr ast.Expr = selector
		if index, ok := f.parents[selector].(*ast.IndexExpr); ok && index.X == selector {
			writeExpr = index
		}
		assign, ok := f.parents[writeExpr].(*ast.AssignStmt)
		if !ok {
			return false
		}
		written := false
		for _, lhs := range assign.Lhs {
			written = written || lhs == writeExpr
		}
		if !written {
			return false
		}
	}
	return true
}

func (f *environmentFlow) commandArgument(
	call *ast.CallExpr, arg ast.Expr, seen map[processParameter]bool,
) bool {
	pkg, decl, index, ok := f.projectArgument(call, arg)
	if !ok {
		return false
	}
	key := processParameter{decl, index}
	if seen[key] {
		return false
	}
	seen[key] = true
	defer delete(seen, key)
	fn := pkg.info.Defs[decl.Name].(*types.Func)
	parameter := fn.Type().(*types.Signature).Params().At(index)
	if !environmentCommand(parameter.Type()) {
		return false
	}
	parents := nodeParents(decl)
	flow := newEnvironmentFlow(pkg.info, decl.Body, parents)
	flow.scanner, flow.pkg = f.scanner, pkg
	return len(flow.uses[parameter]) > 0 && flow.commandVariableSafeSeen(parameter, seen)
}

func (f *environmentFlow) environmentArgument(
	call *ast.CallExpr, arg ast.Expr, state *environmentState,
) bool {
	pkg, decl, index, ok := f.projectArgument(call, arg)
	if !ok {
		return false
	}
	fn := pkg.info.Defs[decl.Name].(*types.Func)
	parameter := fn.Type().(*types.Signature).Params().At(index)
	if !stringSlice(parameter.Type()) || state.visited[parameter] {
		return false
	}
	state.visited[parameter] = true
	defer delete(state.visited, parameter)
	parents := nodeParents(decl)
	flow := newEnvironmentFlow(pkg.info, decl.Body, parents)
	flow.scanner, flow.pkg = f.scanner, pkg
	uses := flow.uses[parameter]
	if len(uses) == 0 {
		return false
	}
	for _, use := range uses {
		if !flow.follow(use, state) {
			return false
		}
	}
	return true
}

func (f *environmentFlow) projectArgument(
	call *ast.CallExpr, arg ast.Expr,
) (*typedPackage, *ast.FuncDecl, int, bool) {
	if f.scanner == nil || f.pkg == nil || call.Ellipsis.IsValid() {
		return nil, nil, 0, false
	}
	index := -1
	for i, value := range call.Args {
		if value == arg {
			index = i
		}
	}
	var id *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		if f.info.Selections[fun] == nil {
			id = fun.Sel
		}
	}
	if id == nil || index < 0 {
		return nil, nil, 0, false
	}
	fn, ok := f.info.Uses[id].(*types.Func)
	if !ok || fn.Pkg() == nil || !strings.HasPrefix(fn.Pkg().Path(), "tetra_language/") {
		return nil, nil, 0, false
	}
	pkg, err := f.scanner.sourcePackage(f.pkg, fn.Pkg().Path())
	if err != nil {
		return nil, nil, 0, false
	}
	decl := pkg.functions[typedFunctionKey(fn)]
	if decl == nil || decl.Body == nil || decl.Recv != nil {
		return nil, nil, 0, false
	}
	object, ok := pkg.info.Defs[decl.Name].(*types.Func)
	if !ok {
		return nil, nil, 0, false
	}
	sig := object.Type().(*types.Signature)
	return pkg, decl, index, !sig.Variadic() && index < sig.Params().Len()
}

// A returned environment is safe only when every call site stays in the
// package and forwards the value to a child environment.
func (f *environmentFlow) returnedEnvironment(
	ret *ast.ReturnStmt, expr ast.Expr, state *environmentState,
) bool {
	if f.pkg == nil || len(ret.Results) != 1 || ret.Results[0] != expr {
		return false
	}
	var decl *ast.FuncDecl
	for node := ast.Node(ret); node != nil; node = f.parents[node] {
		if fn, ok := node.(*ast.FuncDecl); ok {
			decl = fn
			break
		}
	}
	if decl == nil || decl.Recv != nil || ast.IsExported(decl.Name.Name) {
		return false
	}
	object, ok := f.info.Defs[decl.Name].(*types.Func)
	if !ok || state.visited[object] {
		return false
	}
	state.visited[object] = true
	used := false
	check := func(root ast.Node) bool {
		parents := nodeParents(root)
		flow := newEnvironmentFlow(f.info, root, parents)
		flow.scanner, flow.pkg = f.scanner, f.pkg
		safe := true
		ast.Inspect(root, func(node ast.Node) bool {
			id, ok := node.(*ast.Ident)
			if !ok || f.info.Uses[id] != object {
				return safe
			}
			call, ok := parents[id].(*ast.CallExpr)
			if !ok || call.Fun != id || !flow.follow(call, state) {
				safe = false
				return false
			}
			used = true
			return true
		})
		return safe
	}
	for _, caller := range f.pkg.decls {
		if !check(caller) {
			return false
		}
	}
	for _, values := range f.pkg.globals {
		for _, value := range values {
			if !check(value) {
				return false
			}
		}
	}
	return used
}

func (f *environmentFlow) environmentLiteralSafe(literal *ast.CompositeLit) bool {
	var node ast.Node = literal
	for {
		switch parent := f.parents[node].(type) {
		case *ast.ParenExpr:
			node = parent
		case *ast.UnaryExpr:
			if parent.Op != token.AND {
				return false
			}
			node = parent
		case *ast.CallExpr:
			expr, ok := node.(ast.Expr)
			return ok && f.processArgument(parent, expr)
		case *ast.AssignStmt:
			if len(parent.Lhs) != 1 || len(parent.Rhs) != 1 || parent.Rhs[0] != node {
				return false
			}
			id, ok := parent.Lhs[0].(*ast.Ident)
			if !ok {
				return false
			}
			if id.Name == "_" {
				return true
			}
			object := f.info.Defs[id]
			if object == nil {
				object = f.info.Uses[id]
			}
			if object == nil {
				return false
			}
			if environmentCommand(f.info.TypeOf(literal)) {
				return f.commandVariableSafe(object)
			}
			for _, use := range f.uses[object] {
				call, ok := f.parents[use].(*ast.CallExpr)
				if !ok || !f.processArgument(call, use) {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
}

func environmentCommand(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	named, ok := t.(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "os/exec" &&
		named.Obj().Name() == "Cmd"
}

type processParameter struct {
	fn    *ast.FuncDecl
	index int
}

// A helper may forward the attribute only to another proven process argument.
func (f *environmentFlow) processArgument(call *ast.CallExpr, arg ast.Expr) bool {
	position := -1
	for i, candidate := range call.Args {
		if candidate == arg {
			position = i
		}
	}
	if position < 0 || call.Ellipsis.IsValid() {
		return false
	}
	var ident *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		ident = fun
	case *ast.SelectorExpr:
		if f.info.Selections[fun] != nil {
			return false
		}
		ident = fun.Sel
	default:
		return false
	}
	fn, ok := f.info.Uses[ident].(*types.Func)
	if !ok || fn.Pkg() == nil {
		return false
	}
	path := fn.Pkg().Path()
	if (path == "os" && fn.Name() == "StartProcess" || path == "syscall" &&
		(fn.Name() == "StartProcess" || fn.Name() == "ForkExec")) && position == 2 {
		return true
	}
	if f.scanner == nil || f.pkg == nil || !strings.HasPrefix(path, "tetra_language/") {
		return false
	}
	pkg, err := f.scanner.sourcePackage(f.pkg, path)
	if err != nil {
		return false
	}
	decl := pkg.functions[typedFunctionKey(fn)]
	if decl == nil || decl.Body == nil || decl.Recv != nil {
		return false
	}
	key := processParameter{decl, position}
	if state := f.scanner.processParams[key]; state != 0 {
		return state == 2
	}
	f.scanner.processParams[key] = 1
	object, ok := pkg.info.Defs[decl.Name].(*types.Func)
	if !ok {
		return false
	}
	sig := object.Type().(*types.Signature)
	if sig.Variadic() || position >= sig.Params().Len() {
		return false
	}
	parameter := sig.Params().At(position)
	parents := nodeParents(decl.Body)
	flow := newEnvironmentFlow(pkg.info, decl.Body, parents)
	flow.scanner, flow.pkg = f.scanner, pkg
	used, safe := false, true
	for _, use := range flow.uses[parameter] {
		used = true
		call, ok := parents[use].(*ast.CallExpr)
		if !ok || !flow.processArgument(call, use) {
			safe = false
			break
		}
	}
	if used && safe {
		f.scanner.processParams[key] = 2
		return true
	}
	f.scanner.processParams[key] = 3
	return false
}

func (f *environmentFlow) followVariable(id *ast.Ident, state *environmentState) bool {
	object := f.info.Defs[id]
	if object == nil {
		object = f.info.Uses[id]
	}
	variable, ok := object.(*types.Var)
	if !ok || variable.Pkg() == nil || variable.Parent() == variable.Pkg().Scope() {
		return false
	}
	if state.visited[object] {
		return true
	}
	state.visited[object] = true
	used := false
	for _, use := range f.uses[object] {
		if assign, ok := f.parents[use].(*ast.AssignStmt); ok {
			write := false
			for _, lhs := range assign.Lhs {
				write = write || lhs == use
			}
			if write {
				continue
			}
		}
		used = true
		if !f.follow(use, state) {
			return false
		}
	}
	return used
}

// A loop may only select complete entries by name and append them to a local
// list whose every use is itself proven to end at a child environment.
func (f *environmentFlow) filterRange(loop *ast.RangeStmt, state *environmentState) bool {
	if loop.Key != nil {
		key, ok := loop.Key.(*ast.Ident)
		if !ok || key.Name != "_" {
			return false
		}
	}
	value, ok := loop.Value.(*ast.Ident)
	if !ok || value.Name == "_" {
		return false
	}
	object := f.info.Defs[value]
	if object == nil {
		object = f.info.Uses[value]
	}
	if object == nil {
		return false
	}
	appended := false
	var check func([]ast.Stmt) bool
	check = func(stmts []ast.Stmt) bool {
		for _, stmt := range stmts {
			switch stmt := stmt.(type) {
			case *ast.BranchStmt:
				if stmt.Tok != token.CONTINUE || stmt.Label != nil {
					return false
				}
			case *ast.IfStmt:
				if stmt.Init != nil || !f.namePredicate(stmt.Cond, object) || !check(stmt.Body.List) {
					return false
				}
				if stmt.Else != nil {
					block, ok := stmt.Else.(*ast.BlockStmt)
					if !ok || !check(block.List) {
						return false
					}
				}
			case *ast.AssignStmt:
				if len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 {
					return false
				}
				id, ok := stmt.Lhs[0].(*ast.Ident)
				call, called := stmt.Rhs[0].(*ast.CallExpr)
				if !ok || !called || len(call.Args) != 2 {
					return false
				}
				fn, ok := call.Fun.(*ast.Ident)
				base, baseOK := call.Args[0].(*ast.Ident)
				item, itemOK := call.Args[1].(*ast.Ident)
				if !ok || fn.Name != "append" || !baseOK || !itemOK ||
					f.info.Uses[base] != f.info.Uses[id] || f.info.Uses[item] != object ||
					!f.followVariable(id, state) {
					return false
				}
				appended = true
			default:
				return false
			}
		}
		return true
	}
	return check(loop.Body.List) && appended
}

func (f *environmentFlow) namePredicate(expr ast.Expr, object types.Object) bool {
	switch expr := expr.(type) {
	case *ast.ParenExpr:
		return f.namePredicate(expr.X, object)
	case *ast.UnaryExpr:
		return expr.Op == token.NOT && f.namePredicate(expr.X, object)
	case *ast.BinaryExpr:
		return (expr.Op == token.LAND || expr.Op == token.LOR) &&
			f.namePredicate(expr.X, object) && f.namePredicate(expr.Y, object)
	case *ast.CallExpr:
		selector, ok := expr.Fun.(*ast.SelectorExpr)
		if !ok || len(expr.Args) != 2 || selector.Sel.Name != "HasPrefix" {
			return false
		}
		fn, ok := f.info.Uses[selector.Sel].(*types.Func)
		item, itemOK := expr.Args[0].(*ast.Ident)
		value := f.info.Types[expr.Args[1]].Value
		return ok && fn.Pkg() != nil && fn.Pkg().Path() == "strings" && itemOK &&
			f.info.Uses[item] == object && value != nil && value.Kind() == constant.String &&
			strings.HasSuffix(constant.StringVal(value), "=")
	}
	return false
}
