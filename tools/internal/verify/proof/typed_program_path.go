package proof

import (
	"go/ast"
	"go/constant"
	"go/types"
)

type programPathVisit struct {
	object types.Object
	argv   bool
}

type programPathState struct {
	visited map[programPathVisit]bool
	sink    bool
}

// A run-specific test-binary path is safe only when every use supplies a
// child's program path or argv[0]. Other uses can observe the different path.
func (f *environmentFlow) programPath(id *ast.Ident) bool {
	index := f.programPathIndex(id)
	if index == nil {
		return false
	}
	state := &programPathState{visited: map[programPathVisit]bool{}}
	return f.followProgramPath(index, false, state) && state.sink
}

func (f *environmentFlow) programPathIndex(id *ast.Ident) *ast.IndexExpr {
	selector, ok := f.parents[id].(*ast.SelectorExpr)
	if !ok || selector.Sel != id {
		return nil
	}
	index, ok := f.parents[selector].(*ast.IndexExpr)
	if !ok || index.X != selector || !f.zeroIndex(index.Index) {
		return nil
	}
	return index
}

func (f *environmentFlow) zeroIndex(expr ast.Expr) bool {
	value := f.info.Types[expr].Value
	if value == nil {
		return false
	}
	n, exact := constant.Int64Val(value)
	return exact && n == 0
}

func (f *environmentFlow) followProgramPath(
	node ast.Expr, argv bool, state *programPathState,
) bool {
	switch parent := f.parents[node].(type) {
	case *ast.ParenExpr:
		return f.followProgramPath(parent, argv, state)
	case *ast.CompositeLit:
		if argv || len(parent.Elts) == 0 || parent.Elts[0] != node ||
			!stringSlice(f.info.TypeOf(parent)) {
			return false
		}
		return f.followProgramPath(parent, true, state)
	case *ast.KeyValueExpr:
		literal, ok := f.parents[parent].(*ast.CompositeLit)
		if !ok || parent.Value != node {
			return false
		}
		if !argv && stringSlice(f.info.TypeOf(literal)) && f.zeroIndex(parent.Key) {
			return f.followProgramPath(literal, true, state)
		}
		key, ok := parent.Key.(*ast.Ident)
		valid := ok && environmentCommand(f.info.TypeOf(literal)) &&
			(key.Name == "Path" && !argv || key.Name == "Args" && argv) &&
			f.environmentLiteralSafe(literal)
		state.sink = state.sink || valid
		return valid
	case *ast.CallExpr:
		if argv && len(parent.Args) != 0 && parent.Args[0] == node {
			id, ok := parent.Fun.(*ast.Ident)
			if ok {
				if builtin, ok := f.info.Uses[id].(*types.Builtin); ok && builtin.Name() == "append" {
					return f.followProgramPath(parent, true, state)
				}
			}
		}
		valid := f.programCall(parent, node, argv)
		state.sink = state.sink || valid
		return valid
	case *ast.ValueSpec:
		return len(parent.Values) == 1 && parent.Values[0] == node && len(parent.Names) == 1 &&
			f.followProgramVariable(parent.Names[0], argv, state)
	case *ast.AssignStmt:
		if len(parent.Rhs) != 1 || parent.Rhs[0] != node || len(parent.Lhs) != 1 {
			return false
		}
		if id, ok := parent.Lhs[0].(*ast.Ident); ok {
			return f.followProgramVariable(id, argv, state)
		}
		valid := f.programField(parent.Lhs[0], argv)
		state.sink = state.sink || valid
		return valid
	}
	return false
}

func stringSlice(t types.Type) bool {
	if t == nil {
		return false
	}
	slice, ok := types.Unalias(t).Underlying().(*types.Slice)
	return ok && types.Identical(slice.Elem(), types.Typ[types.String])
}

func (f *environmentFlow) programCall(call *ast.CallExpr, node ast.Expr, argv bool) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := f.info.Uses[selector.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil {
		return false
	}
	position := -1
	for index, arg := range call.Args {
		if arg == node {
			position = index
		}
	}
	switch fn.Pkg().Path() + "." + fn.Name() {
	case "os/exec.Command":
		return !argv && position == 0 && f.commandResultSafe(call)
	case "os/exec.CommandContext":
		return !argv && position == 1 && f.commandResultSafe(call)
	case "os.StartProcess", "syscall.Exec", "syscall.ForkExec":
		return !argv && position == 0 || argv && position == 1
	}
	return false
}

func (f *environmentFlow) commandResultSafe(call *ast.CallExpr) bool {
	var node ast.Node = call
	for {
		parent, ok := f.parents[node].(*ast.ParenExpr)
		if !ok {
			break
		}
		node = parent
	}
	switch parent := f.parents[node].(type) {
	case *ast.AssignStmt:
		if len(parent.Lhs) != 1 || len(parent.Rhs) != 1 || parent.Rhs[0] != node {
			return false
		}
		id, ok := parent.Lhs[0].(*ast.Ident)
		if !ok || id.Name == "_" {
			return false
		}
		object := f.info.Defs[id]
		if object == nil {
			object = f.info.Uses[id]
		}
		return object != nil && f.commandVariableSafe(object)
	case *ast.SelectorExpr:
		if parent.X != node {
			return false
		}
		switch parent.Sel.Name {
		case "Run", "Start", "Output", "CombinedOutput":
			call, ok := f.parents[parent].(*ast.CallExpr)
			return ok && call.Fun == parent
		}
	case *ast.ReturnStmt:
		if len(parent.Results) != 1 || parent.Results[0] != node {
			return false
		}
		for current := ast.Node(parent); current != nil; current = f.parents[current] {
			switch current := current.(type) {
			case *ast.FuncLit:
				return false
			case *ast.FuncDecl:
				return f.scanner != nil && f.pkg != nil &&
					f.scanner.returnedCommandSafe(f.pkg, current)
			}
		}
	}
	return false
}

// A private helper may return the command only when every project call site
// keeps the result local and cannot inspect its path or arguments.
func (s *TypedProcessClassifier) returnedCommandSafe(pkg *typedPackage, fn *ast.FuncDecl) bool {
	if state := s.commandReturns[fn]; state != 0 {
		return state == 2
	}
	s.commandReturns[fn] = 1
	if fn.Recv != nil || ast.IsExported(fn.Name.Name) {
		s.commandReturns[fn] = 3
		return false
	}
	object, ok := pkg.info.Defs[fn.Name].(*types.Func)
	if !ok {
		s.commandReturns[fn] = 3
		return false
	}
	safe, calls := true, 0
	check := func(root ast.Node) {
		if root == nil || !safe {
			return
		}
		parents := nodeParents(root)
		flow := newEnvironmentFlow(pkg.info, root, parents)
		flow.scanner, flow.pkg = s, pkg
		ast.Inspect(root, func(node ast.Node) bool {
			id, ok := node.(*ast.Ident)
			if !ok || pkg.info.Uses[id] != object {
				return safe
			}
			call, ok := parents[id].(*ast.CallExpr)
			if !ok || call.Fun != id || !flow.commandResultSafe(call) {
				safe = false
				return false
			}
			calls++
			return true
		})
	}
	for _, candidate := range pkg.decls {
		check(candidate)
	}
	for _, expressions := range pkg.globals {
		for _, expression := range expressions {
			check(expression)
		}
	}
	if safe && calls != 0 {
		s.commandReturns[fn] = 2
		return true
	}
	s.commandReturns[fn] = 3
	return false
}

func (f *environmentFlow) programField(expr ast.Expr, argv bool) bool {
	if index, ok := expr.(*ast.IndexExpr); ok && !argv && f.zeroIndex(index.Index) {
		selector, ok := index.X.(*ast.SelectorExpr)
		return ok && selector.Sel.Name == "Args" && f.commandField(selector)
	}
	selector, ok := expr.(*ast.SelectorExpr)
	return ok && (selector.Sel.Name == "Path" && !argv || selector.Sel.Name == "Args" && argv) &&
		f.commandField(selector)
}

func (f *environmentFlow) commandField(selector *ast.SelectorExpr) bool {
	selection := f.info.Selections[selector]
	return selection != nil && selection.Kind() == types.FieldVal &&
		environmentCommand(selection.Recv()) && f.environmentFieldUnread(selector)
}

func (f *environmentFlow) followProgramVariable(
	id *ast.Ident, argv bool, state *programPathState,
) bool {
	object := f.info.Defs[id]
	if object == nil {
		object = f.info.Uses[id]
	}
	variable, ok := object.(*types.Var)
	if !ok || variable.Pkg() == nil || variable.Parent() == variable.Pkg().Scope() {
		return false
	}
	key := programPathVisit{object, argv}
	if state.visited[key] {
		return true
	}
	state.visited[key] = true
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
		if !f.followProgramPath(use, argv, state) {
			return false
		}
	}
	return used
}
