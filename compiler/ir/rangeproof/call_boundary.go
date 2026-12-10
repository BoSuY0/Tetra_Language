package rangeproof

import (
	"slices"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
	"tetra_language/compiler/sema/semantics/world"
)

type CallBoundaryLenProof struct {
	loop  *frontend.WhileStmt
	bases []string
}

// BasesForLoop returns the slice parameters proved long enough for this loop.
func (p CallBoundaryLenProof) BasesForLoop(loop *frontend.WhileStmt) []string {
	if p.loop == nil || p.loop != loop {
		return nil
	}
	return slices.Clone(p.bases)
}

type lengthCandidate struct {
	proof      CallBoundaryLenProof
	module     string
	counter    string
	upper      string
	upperParam int
	baseParams []int
}

type directCall struct {
	expr *frontend.CallExpr
	top  int
}

// CollectCallBoundaryLenProofs proves a relationship only for a private
// function for which every entry is a checked, same-module direct call.
func CollectCallBoundaryLenProofs(
	checked *semantics.CheckedProgram,
) map[string]CallBoundaryLenProof {
	if checked == nil {
		return nil
	}
	candidates := map[string]lengthCandidate{}
	for _, fn := range checked.Funcs {
		if !privateRangeHelper(checked, fn) {
			continue
		}
		if candidate, ok := findLengthCandidate(fn); ok {
			candidates[fn.Name] = candidate
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	invalid, seen := map[string]bool{}, map[string]bool{}
	directName := sourceCallResolver(checked.FuncSigs)
	interesting := func(name string) bool {
		_, ok := candidates[name]
		return ok
	}
	for _, fn := range checked.Funcs {
		if fn.Decl == nil {
			continue
		}
		scan := callerLengthFacts{
			resolve: directName, fn: fn, signatures: checked.FuncSigs,
			globals: checked.GlobalsByModule[fn.Module],
		}
		if !scan.collect(interesting, invalid) {
			return nil
		}
		// A callee must keep the bound and the slice headers it receives.
		if candidate, ok := candidates[fn.Name]; ok {
			if scan.unsafe || scan.written[candidate.upper] || scan.exposed[candidate.counter] {
				invalid[fn.Name] = true
			}
			for _, base := range candidate.proof.bases {
				invalid[fn.Name] = invalid[fn.Name] || scan.written[base]
			}
		}
		for _, site := range scan.calls {
			name := directName(fn, site.expr.Name, site.expr.At)
			candidate := candidates[name]
			seen[name] = true
			if scan.unsafe || fn.Module != candidate.module || !scan.proves(candidate, site) {
				invalid[name] = true
			}
		}
	}
	invalidateGlobalReferences(checked, directName, interesting, invalid)
	proofs := map[string]CallBoundaryLenProof{}
	for name, candidate := range candidates {
		if seen[name] && !invalid[name] {
			proofs[name] = candidate.proof
		}
	}
	return proofs
}

func invalidateGlobalReferences(
	checked *semantics.CheckedProgram,
	resolve callNameResolver,
	interesting func(string) bool,
	invalid map[string]bool,
) {
	for module, globals := range checked.GlobalsByModule {
		fn := semantics.CheckedFunc{Module: module}
		for _, global := range globals {
			if global.FunctionValue == "" {
				continue
			}
			name := resolve(fn, global.FunctionValue, frontend.Position{})
			if interesting(name) {
				invalid[name] = true
			}
		}
	}
}

func privateRangeHelper(checked *semantics.CheckedProgram, fn semantics.CheckedFunc) bool {
	d := fn.Decl
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok || sig.Public || sig.Generic || d == nil || d.Public || d.ExportName != "" ||
		d.Extern != "" || d.Variadic || d.Async || d.Closure || d.Synthetic ||
		d.ExtensionOf != "" || d.Driver.NeedsELFLayout() || fn.Name == checked.MainName {
		return false
	}
	app := checked.SurfaceApp
	return app == nil || (fn.Name != app.InitName && fn.Name != app.UpdateName &&
		fn.Name != app.ViewName)
}

type callNameResolver func(semantics.CheckedFunc, string, frontend.Position) string

func sourceCallResolver(signatures map[string]semantics.FuncSig) callNameResolver {
	known := func(name string) bool {
		_, ok := signatures[name]
		return ok
	}
	return func(fn semantics.CheckedFunc, name string, at frontend.Position) string {
		name, err := world.ResolveKnownCallName(name, known, fn.Module, fn.Imports, at)
		if err != nil {
			return ""
		}
		return name
	}
}

func findLengthCandidate(fn semantics.CheckedFunc) (lengthCandidate, bool) {
	params := map[string]int{}
	for i, param := range fn.Decl.Params {
		params[param.Name] = i
	}
	zero := map[string]bool{}
	for _, stmt := range fn.Decl.Body {
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			zero[s.Name] = isZeroIntegerLiteral(s.Value)
		case *frontend.WhileStmt:
			counter, upper := loopNames(s.Cond)
			upperParam, ok := params[upper]
			if !ok || !zero[counter] || !rangeI32(fn.Locals[counter]) ||
				!rangeI32(fn.Locals[upper]) || !onlyUnitIncrement(fn, s, counter) {
				continue
			}
			accesses := IndexedSourceBases(s.Body, counter)
			candidate := lengthCandidate{
				proof: CallBoundaryLenProof{loop: s}, module: fn.Module,
				counter: counter, upper: upper, upperParam: upperParam,
			}
			for i, param := range fn.Decl.Params {
				if _, read := accesses[param.Name]; read && rangeSlice(fn.Locals[param.Name]) {
					candidate.proof.bases = append(candidate.proof.bases, param.Name)
					candidate.baseParams = append(candidate.baseParams, i)
				}
			}
			if len(candidate.baseParams) != 0 {
				return candidate, true
			}
		}
	}
	return lengthCandidate{}, false
}

func rangeI32(info semantics.LocalInfo) bool {
	return info.TypeName == "i32" || info.TypeName == "Int"
}

func rangeSlice(info semantics.LocalInfo) bool {
	switch info.TypeName {
	case "[]i32", "[]u8", "[]u16":
		return true
	default:
		return false
	}
}

func loopNames(cond frontend.Expr) (string, string) {
	test, ok := cond.(*frontend.BinaryExpr)
	if !ok || test.Op != frontend.TokenLess {
		return "", ""
	}
	return localName(test.Left), localName(test.Right)
}

func onlyUnitIncrement(fn semantics.CheckedFunc, loop *frontend.WhileStmt, index string) bool {
	if index == "" || len(loop.Body) == 0 {
		return false
	}
	inc, ok := loop.Body[len(loop.Body)-1].(*frontend.AssignStmt)
	if !ok || localName(inc.Target) != index || !unitIncrement(inc.Value, index) {
		return false
	}
	scan := sourceVisitor{stmt: func(stmt frontend.Stmt) bool {
		if assign, ok := stmt.(*frontend.AssignStmt); ok && localName(assign.Target) == index {
			return assign == inc
		}
		return true
	}}
	return scan.block(fn.Decl.Body)
}

func unitIncrement(expr frontend.Expr, index string) bool {
	sum, ok := expr.(*frontend.BinaryExpr)
	if !ok || sum.Op != frontend.TokenPlus {
		return false
	}
	one := func(expr frontend.Expr) bool {
		number, _ := expr.(*frontend.NumberExpr)
		value, ok := frontendNumberExprInt64(number)
		return ok && value == 1
	}
	return (localName(sum.Left) == index && one(sum.Right)) ||
		(localName(sum.Right) == index && one(sum.Left))
}

func localName(expr frontend.Expr) string {
	if id, ok := expr.(*frontend.IdentExpr); ok {
		return id.Name
	}
	return ""
}

// IndexedSourceBases records the first use of each direct slice base.
func IndexedSourceBases(stmts []frontend.Stmt, index string) map[string]frontend.Position {
	bases := map[string]frontend.Position{}
	scan := sourceVisitor{expr: func(expr frontend.Expr) bool {
		if access, ok := expr.(*frontend.IndexExpr); ok && localName(access.Index) == index {
			base := localName(access.Base)
			if _, exists := bases[base]; !exists && base != "" {
				bases[base] = access.At
			}
		}
		return true
	}}
	if !scan.block(stmts) {
		return nil
	}
	return bases
}

type callerLengthFacts struct {
	fn                semantics.CheckedFunc
	resolve           callNameResolver
	signatures        map[string]semantics.FuncSig
	globals           map[string]semantics.GlobalInfo
	writeElementsOnly func(string, int) bool
	calls             []directCall
	written           map[string]bool
	exposed           map[string]bool
	declarations      map[string]int
	allocated         map[string]*frontend.CallExpr
	unsafe            bool
}

func (f *callerLengthFacts) collect(
	interesting func(string) bool, invalid map[string]bool,
) bool {
	f.written, f.declarations = map[string]bool{}, map[string]int{}
	f.exposed = map[string]bool{}
	f.allocated = map[string]*frontend.CallExpr{}
	for _, param := range f.fn.Decl.Params {
		f.declarations[param.Name] = -1
	}
	for top, stmt := range f.fn.Decl.Body {
		visitor := sourceVisitor{
			stmt: func(nested frontend.Stmt) bool {
				f.observeStatement(nested, stmt, top)
				return true
			},
			expr: func(expr frontend.Expr) bool {
				if call, ok := expr.(*frontend.CallExpr); ok {
					name := f.resolve(f.fn, call.Name, call.At)
					if interesting(name) {
						f.calls = append(f.calls, directCall{expr: call, top: top})
						if f.possiblyIndirect(call) {
							invalid[name] = true
						}
					}
					f.observeCall(call, name)
				} else if closure, ok := expr.(*frontend.ClosureExpr); ok {
					for _, capture := range closure.Captures {
						f.expose(capture.Name)
					}
				} else if pattern, ok := expr.(*frontend.SomePatternExpr); ok {
					f.expose(pattern.Name)
				} else if pattern, ok := expr.(*frontend.EnumCasePatternExpr); ok {
					for _, name := range pattern.Bindings {
						f.expose(name)
					}
				} else if path := helperSummaryExprPath(expr); path != "" {
					name := f.resolve(f.fn, path, expr.Pos())
					if interesting(name) {
						invalid[name] = true
					}
				}
				return true
			},
		}
		if !visitor.statement(stmt) {
			return false
		}
	}
	return true
}

func (f *callerLengthFacts) observeStatement(stmt, outer frontend.Stmt, top int) {
	switch s := stmt.(type) {
	case *frontend.LetStmt:
		if _, duplicate := f.declarations[s.Name]; duplicate || stmt != outer {
			f.written[s.Name] = true
			return
		}
		f.declarations[s.Name] = top
		if call, ok := s.Value.(*frontend.CallExpr); ok &&
			len(call.Args) == 1 && !f.possiblyIndirect(call) {
			switch call.Name {
			case "core.make_i32", "core.make_u8", "core.make_u16":
				f.allocated[s.Name] = call
			}
		}
	case *frontend.AssignStmt:
		f.written[localName(s.Target)] = true
	case *frontend.DropStmt:
		f.written[localName(s.Value)] = true
	case *frontend.FreeStmt:
		f.written[localName(s.Value)] = true
	case *frontend.UnsafeStmt:
		f.unsafe = true
	case *frontend.ForRangeStmt:
		f.expose(s.Name)
	}
}

func (f *callerLengthFacts) expose(name string) {
	if name != "" {
		f.written[name], f.exposed[name] = true, true
	}
}

func (f *callerLengthFacts) observeCall(call *frontend.CallExpr, name string) {
	sig, known := f.signatures[name]
	indirect := f.possiblyIndirect(call)
	for i, arg := range call.Args {
		if !indirect && f.writeElementsOnly != nil && f.writeElementsOnly(name, i) {
			continue
		}
		if !indirect && known && len(sig.ParamTypes) == len(call.Args) && sig.Extern == "" {
			ownership := ""
			if i < len(sig.ParamOwnership) {
				ownership = sig.ParamOwnership[i]
			}
			if ownership == "" || ownership == "borrow" {
				continue
			}
		}
		f.expose(localName(arg))
	}
}

func (f *callerLengthFacts) possiblyIndirect(call *frontend.CallExpr) bool {
	head, _, _ := strings.Cut(call.Name, ".")
	_, local := f.fn.Locals[head]
	_, global := f.globals[head]
	return local || global
}

func (f *callerLengthFacts) proves(candidate lengthCandidate, site directCall) bool {
	if candidate.upperParam >= len(site.expr.Args) {
		return false
	}
	upper := localName(site.expr.Args[candidate.upperParam])
	upperAt, declared := f.declarations[upper]
	if !declared || upper == "" || f.written[upper] || f.fn.Locals[upper].Mutable {
		return false
	}
	for _, param := range candidate.baseParams {
		if param >= len(site.expr.Args) {
			return false
		}
		base := localName(site.expr.Args[param])
		baseAt, declared := f.declarations[base]
		allocation := f.allocated[base]
		if !declared || f.written[base] || allocation == nil ||
			localName(allocation.Args[0]) != upper ||
			baseAt >= site.top || upperAt >= baseAt {
			return false
		}
	}
	return true
}
