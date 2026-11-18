package proof

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

type selfBranch struct {
	entry  *ast.FuncDecl
	branch *ast.IfStmt
}

// The test runner supplies no bare "--" argument. A guarded branch with the
// required delimiter can pass only in a self-executed child with explicit args.
func (s *TypedProcessClassifier) selfProcessArgument(
	pkg *typedPackage, entry *ast.FuncDecl, id *ast.Ident, parents map[ast.Node]ast.Node,
) bool {
	for node := ast.Node(id); node != nil && node != entry; node = parents[node] {
		branch, ok := node.(*ast.IfStmt)
		if !ok || parents[branch] != entry.Body || id.Pos() < branch.Body.Pos() ||
			id.End() > branch.Body.End() {
			continue
		}
		key := selfBranch{entry, branch}
		if known, ok := s.selfBranches[key]; ok {
			return known
		}
		marker, offset, guard := selfArgumentGuard(pkg.info, branch, parents)
		valid := guard && selfBranchArguments(pkg.info, branch, parents, offset) &&
			s.reachesSelfLauncher(pkg, entry, marker, offset)
		s.selfBranches[key] = valid
		return valid
	}
	return false
}

func selfArgumentGuard(
	info *types.Info, branch *ast.IfStmt, parents map[ast.Node]ast.Node,
) (string, int64, bool) {
	if branch.Init != nil || branch.Else != nil || len(branch.Body.List) < 2 {
		return "", 0, false
	}
	last, ok := branch.Body.List[len(branch.Body.List)-1].(*ast.ReturnStmt)
	if !ok || len(last.Results) != 0 {
		return "", 0, false
	}
	condition, ok := branch.Cond.(*ast.BinaryExpr)
	if !ok || condition.Op != token.EQL || stringConstant(info, condition.Y) != "1" {
		return "", 0, false
	}
	getenv, ok := condition.X.(*ast.CallExpr)
	if !ok || len(getenv.Args) != 1 || !packageFunction(info, getenv.Fun, "os", "Getenv") {
		return "", 0, false
	}
	marker := stringConstant(info, getenv.Args[0])
	if marker == "" {
		return "", 0, false
	}
	check, ok := branch.Body.List[0].(*ast.IfStmt)
	if !ok || check.Init != nil || check.Else != nil || len(check.Body.List) != 1 {
		return "", 0, false
	}
	exit, ok := check.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return "", 0, false
	}
	exitCall, ok := exit.X.(*ast.CallExpr)
	if !ok || !packageFunction(info, exitCall.Fun, "testing", "Fatal") &&
		!packageFunction(info, exitCall.Fun, "testing", "Fatalf") {
		return "", 0, false
	}
	disjunction, ok := check.Cond.(*ast.BinaryExpr)
	if !ok || disjunction.Op != token.LOR {
		return "", 0, false
	}
	minimum, ok := disjunction.X.(*ast.BinaryExpr)
	if !ok || minimum.Op != token.LSS || !argsLength(info, minimum.X) {
		return "", 0, false
	}
	value := info.Types[minimum.Y].Value
	if value == nil {
		return "", 0, false
	}
	length, exact := constant.Int64Val(value)
	separator, ok := disjunction.Y.(*ast.BinaryExpr)
	if !exact || !ok || separator.Op != token.NEQ || stringConstant(info, separator.Y) != "--" {
		return "", 0, false
	}
	index, ok := separator.X.(*ast.IndexExpr)
	if !ok {
		return "", 0, false
	}
	offset, ok := selfArgsOffset(info, index, parents)
	return marker, offset, ok && offset >= 2 && length > offset
}

func selfBranchArguments(
	info *types.Info, branch *ast.IfStmt, parents map[ast.Node]ast.Node, limit int64,
) bool {
	safe := true
	ast.Inspect(branch.Body, func(node ast.Node) bool {
		id, ok := node.(*ast.Ident)
		if !ok || !isOSArgs(info, id) {
			return safe
		}
		selector, ok := parents[id].(*ast.SelectorExpr)
		if !ok || selector.Sel != id {
			safe = false
			return false
		}
		switch parent := parents[selector].(type) {
		case *ast.IndexExpr:
			offset, ok := selfArgsOffset(info, parent, parents)
			safe = ok && offset <= limit
		case *ast.CallExpr:
			if !argsLength(info, parent) {
				safe = false
				break
			}
			switch expr := parents[parent].(type) {
			case *ast.BinaryExpr:
				check := branch.Body.List[0].(*ast.IfStmt)
				if expr == check.Cond.(*ast.BinaryExpr).X {
					break
				}
				index, ok := parents[expr].(*ast.IndexExpr)
				if !ok {
					safe = false
					break
				}
				offset, ok := selfArgsOffset(info, index, parents)
				safe = ok && offset <= limit
			default:
				safe = false
			}
		default:
			safe = false
		}
		return safe
	})
	return safe
}

func selfArgsOffset(
	info *types.Info, index *ast.IndexExpr, parents map[ast.Node]ast.Node,
) (int64, bool) {
	selector, ok := index.X.(*ast.SelectorExpr)
	if !ok || !isOSArgs(info, selector.Sel) {
		return 0, false
	}
	var expression ast.Expr = index
	for {
		paren, ok := parents[expression].(*ast.ParenExpr)
		if !ok {
			break
		}
		expression = paren
	}
	if assignment, ok := parents[expression].(*ast.AssignStmt); ok {
		for _, lhs := range assignment.Lhs {
			if lhs == expression {
				return 0, false
			}
		}
	}
	if _, ok := parents[expression].(*ast.IncDecStmt); ok {
		return 0, false
	}
	if unary, ok := parents[expression].(*ast.UnaryExpr); ok && unary.Op == token.AND {
		return 0, false
	}
	minus, ok := index.Index.(*ast.BinaryExpr)
	if !ok || minus.Op != token.SUB || !argsLength(info, minus.X) {
		return 0, false
	}
	value := info.Types[minus.Y].Value
	if value == nil {
		return 0, false
	}
	offset, exact := constant.Int64Val(value)
	return offset, exact && offset > 0
}

func (s *TypedProcessClassifier) reachesSelfLauncher(
	pkg *typedPackage, entry *ast.FuncDecl, marker string, offset int64,
) bool {
	queue := []*ast.FuncDecl{entry}
	visited := map[*ast.FuncDecl]bool{}
	for len(queue) != 0 {
		fn := queue[0]
		queue = queue[1:]
		if visited[fn] || fn.Body == nil {
			continue
		}
		visited[fn] = true
		parents := nodeParents(fn)
		found := false
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if found {
				return false
			}
			if assignment, ok := node.(*ast.AssignStmt); ok &&
				s.selfLauncherAssignment(pkg, assignment, parents, entry.Name.Name, marker, offset) {
				found = true
				return false
			}
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			var name *ast.Ident
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				name = fun
			case *ast.SelectorExpr:
				name = fun.Sel
			}
			if name != nil {
				if object, ok := pkg.info.Uses[name].(*types.Func); ok && object.Pkg() != nil &&
					object.Pkg().Path() == plainImport(pkg.meta.ImportPath) {
					if callee := pkg.functions[typedFunctionKey(object)]; callee != nil {
						queue = append(queue, callee)
					}
				}
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}

func (s *TypedProcessClassifier) selfLauncherAssignment(
	pkg *typedPackage, assignment *ast.AssignStmt, parents map[ast.Node]ast.Node,
	test, marker string, offset int64,
) bool {
	if len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 {
		return false
	}
	field, ok := assignment.Lhs[0].(*ast.SelectorExpr)
	if !ok || field.Sel.Name != "Env" || !environmentCommand(pkg.info.TypeOf(field.X)) {
		return false
	}
	id, ok := field.X.(*ast.Ident)
	if !ok {
		return false
	}
	variable, ok := pkg.info.Uses[id].(*types.Var)
	if !ok {
		return false
	}
	appendCall, ok := assignment.Rhs[0].(*ast.CallExpr)
	if !ok || len(appendCall.Args) != 2 || appendCall.Ellipsis.IsValid() ||
		stringConstant(pkg.info, appendCall.Args[1]) != marker+"=1" {
		return false
	}
	appendID, ok := appendCall.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	builtin, ok := pkg.info.Uses[appendID].(*types.Builtin)
	environ, envOK := appendCall.Args[0].(*ast.CallExpr)
	if !ok || builtin.Name() != "append" || !envOK || len(environ.Args) != 0 ||
		!packageFunction(pkg.info, environ.Fun, "os", "Environ") {
		return false
	}
	var constructor *ast.CallExpr
	run := false
	for node := range parents {
		use, ok := node.(*ast.Ident)
		if !ok {
			continue
		}
		if pkg.info.Defs[use] == variable {
			definition, ok := parents[use].(*ast.AssignStmt)
			if !ok || len(definition.Lhs) != 1 || len(definition.Rhs) != 1 {
				return false
			}
			constructor, _ = definition.Rhs[0].(*ast.CallExpr)
		}
		if pkg.info.Uses[use] != variable {
			continue
		}
		selector, ok := parents[use].(*ast.SelectorExpr)
		if !ok || selector.X != use {
			return false
		}
		if selector == field {
			continue
		}
		call, ok := parents[selector].(*ast.CallExpr)
		if !ok || call.Fun != selector || selector.Sel.Name != "Run" &&
			selector.Sel.Name != "Output" && selector.Sel.Name != "CombinedOutput" {
			return false
		}
		run = true
	}
	if !run || constructor == nil || constructor.Ellipsis.IsValid() {
		return false
	}
	selectorIndex, separatorIndex := -1, -1
	for i, arg := range constructor.Args {
		switch stringConstant(pkg.info, arg) {
		case "-test.run=^" + test + "$":
			selectorIndex = i
		case "--":
			separatorIndex = i
		}
	}
	if selectorIndex < 0 || separatorIndex <= selectorIndex ||
		int64(len(constructor.Args)-separatorIndex-1) != offset-1 {
		return false
	}
	if packageFunction(pkg.info, constructor.Fun, "os/exec", "Command") {
		return len(constructor.Args) != 0 && selfProgramPath(pkg.info, constructor.Args[0])
	}
	if packageFunction(pkg.info, constructor.Fun, "os/exec", "CommandContext") {
		return len(constructor.Args) > 1 && selfProgramPath(pkg.info, constructor.Args[1])
	}
	name, ok := constructor.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	object, ok := pkg.info.Uses[name].(*types.Func)
	if !ok || object.Pkg() == nil || object.Pkg().Path() != plainImport(pkg.meta.ImportPath) {
		return false
	}
	return s.selfCommandFactory(pkg, pkg.functions[typedFunctionKey(object)])
}

func selfProgramPath(info *types.Info, expr ast.Expr) bool {
	index, ok := expr.(*ast.IndexExpr)
	if !ok {
		return false
	}
	selector, ok := index.X.(*ast.SelectorExpr)
	if !ok || !isOSArgs(info, selector.Sel) || info.Types[index.Index].Value == nil {
		return false
	}
	value, exact := constant.Int64Val(info.Types[index.Index].Value)
	return exact && value == 0
}

func (s *TypedProcessClassifier) selfCommandFactory(pkg *typedPackage, fn *ast.FuncDecl) bool {
	if fn == nil || fn.Body == nil || fn.Recv != nil || fn.Type.Params == nil ||
		len(fn.Type.Params.List) == 0 || !s.returnedCommandSafe(pkg, fn) {
		return false
	}
	parameter := fn.Type.Params.List[len(fn.Type.Params.List)-1]
	if len(parameter.Names) != 1 {
		return false
	}
	if _, ok := parameter.Type.(*ast.Ellipsis); !ok {
		return false
	}
	args := pkg.info.Defs[parameter.Names[0]]
	parents := nodeParents(fn)
	var returned *ast.CallExpr
	safe := true
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if ret, ok := node.(*ast.ReturnStmt); ok {
			if len(ret.Results) != 1 || returned != nil {
				safe = false
				return false
			}
			returned, ok = ret.Results[0].(*ast.CallExpr)
			if !ok {
				safe = false
			}
		}
		return safe
	})
	if !safe || returned == nil || !returned.Ellipsis.IsValid() || len(returned.Args) < 2 {
		return false
	}
	last, ok := returned.Args[len(returned.Args)-1].(*ast.Ident)
	if !ok || pkg.info.Uses[last] != args {
		return false
	}
	if packageFunction(pkg.info, returned.Fun, "os/exec", "Command") {
		safe = selfProgramPath(pkg.info, returned.Args[0])
	} else if packageFunction(pkg.info, returned.Fun, "os/exec", "CommandContext") {
		safe = len(returned.Args) >= 3 && selfProgramPath(pkg.info, returned.Args[1])
	} else {
		return false
	}
	for node := range parents {
		id, ok := node.(*ast.Ident)
		if !ok || pkg.info.Uses[id] != args || id == last {
			continue
		}
		switch parent := parents[id].(type) {
		case *ast.AssignStmt:
			if len(parent.Lhs) != 1 || parent.Lhs[0] != id || len(parent.Rhs) != 1 {
				return false
			}
			call, ok := parent.Rhs[0].(*ast.CallExpr)
			if !ok || !appendsForwardedArgs(pkg.info, call, args) {
				return false
			}
		case *ast.CallExpr:
			assign, assigned := parents[parent].(*ast.AssignStmt)
			if !appendsForwardedArgs(pkg.info, parent, args) || parent.Args[1] != id ||
				!assigned || len(assign.Lhs) != 1 {
				return false
			}
			lhs, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || pkg.info.Uses[lhs] != args {
				return false
			}
		default:
			return false
		}
	}
	return safe
}

func appendsForwardedArgs(info *types.Info, call *ast.CallExpr, args types.Object) bool {
	name, ok := call.Fun.(*ast.Ident)
	if !ok || len(call.Args) != 2 || !call.Ellipsis.IsValid() {
		return false
	}
	builtin, ok := info.Uses[name].(*types.Builtin)
	id, idOK := call.Args[1].(*ast.Ident)
	prefix, prefixOK := call.Args[0].(*ast.CompositeLit)
	return ok && builtin.Name() == "append" && idOK && info.Uses[id] == args &&
		prefixOK && stringSlice(info.TypeOf(prefix))
}

func argsLength(info *types.Info, expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	name, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	builtin, ok := info.Uses[name].(*types.Builtin)
	selector, selected := call.Args[0].(*ast.SelectorExpr)
	return ok && builtin.Name() == "len" && selected && isOSArgs(info, selector.Sel)
}

func isOSArgs(info *types.Info, id *ast.Ident) bool {
	object, ok := info.Uses[id].(*types.Var)
	return ok && object.Pkg() != nil && object.Pkg().Path() == "os" && object.Name() == "Args"
}

func packageFunction(info *types.Info, expr ast.Expr, path, name string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := info.Uses[selector.Sel].(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == path && fn.Name() == name
}

func stringConstant(info *types.Info, expr ast.Expr) string {
	value := info.Types[expr].Value
	if value == nil || value.Kind() != constant.String {
		return ""
	}
	return constant.StringVal(value)
}
