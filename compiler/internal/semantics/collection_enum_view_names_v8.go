package semantics

import (
	"fmt"
	"maps"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// Case views have lexical identities. Reusing a source spelling must not
// attach an earlier observation to a later take's owner in PLIR's value map.
// This alpha conversion changes existing checker AST values, never its schema.
func prepareCollectionEnumViewNamesV8(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) error {
	locals := map[string]string{}
	for _, param := range fn.Params {
		locals[param.Name], _ = resolveTypeName(&param.Type, module, imports)
	}
	var typeOf func(frontend.Expr) string
	typeOf = func(raw frontend.Expr) string {
		switch e := raw.(type) {
		case *frontend.IdentExpr:
			return locals[e.Name]
		case *frontend.IndexExpr:
			if info := types[typeOf(e.Base)]; info != nil {
				return info.ElemType
			}
		case *frontend.CallExpr:
			if name := collectionEnumConstructorTypeV8(e, types, module, imports); name != "" {
				return name
			}
			if e.ResolvedType != "" {
				return e.ResolvedType
			}
			if dot := strings.LastIndex(e.Name, "."); dot >= 0 && types[e.Name[:dot]] != nil {
				return e.Name[:dot]
			}
		}
		return ""
	}
	selected := false
	for _, name := range locals {
		selected = selected || containsCollectionEnumV8(name, types, map[string]bool{})
	}
	var scan func([]frontend.Stmt)
	scan = func(stmts []frontend.Stmt) {
		for _, raw := range stmts {
			switch s := raw.(type) {
			case *frontend.LetStmt:
				name, _ := resolveTypeName(&s.Type, module, imports)
				if name == "" {
					name = typeOf(s.Value)
				}
				locals[s.Name] = name
				selected = selected || containsCollectionEnumV8(name, types, map[string]bool{})
			case *frontend.IfStmt:
				scan(s.Then)
				scan(s.Else)
			case *frontend.WhileStmt:
				scan(s.Body)
			case *frontend.MatchStmt:
				for _, arm := range s.Cases {
					scan(arm.Body)
				}
			}
		}
	}
	scan(fn.Body)
	if !selected {
		return nil
	}
	var failure error
	patternEnv := func(
		raw frontend.Expr, value frontend.Expr, env map[string]string,
	) map[string]string {
		copy := maps.Clone(env)
		info := types[typeOf(value)]
		inherited := false
		if name, named := value.(*frontend.IdentExpr); named {
			inherited = strings.Contains(name.Name, "$collectionViewV8")
		}
		pattern, concrete := raw.(*frontend.EnumCasePatternExpr)
		if !concrete {
			if some, optional := raw.(*frontend.SomePatternExpr); optional {
				old := some.Name
				delete(copy, old)
				if inherited && info != nil && info.Kind == TypeOptional && old != "_" &&
					!strings.Contains(old, "$collectionViewV8") {
					name := fmt.Sprintf("%s$collectionViewV8%d_%d", old, some.At.Line, some.At.Col)
					some.Name, copy[old], locals[name] = name, name, info.ElemType
				}
			}
			return copy
		}
		selected := inherited || info != nil && info.CollectionValue != nil &&
			info.CollectionValue.EnumV7 != nil
		for i, old := range pattern.Bindings {
			delete(copy, old)
			if !selected || old == "" || old == "_" || strings.Contains(old, "$collectionViewV8") {
				continue
			}
			name := fmt.Sprintf("%s$collectionViewV8%d_%d_%d", old, pattern.At.Line, pattern.At.Col, i)
			pattern.Bindings[i], copy[old] = name, name
			if info != nil {
				if variant, found := info.CaseMap[pattern.CaseName]; found &&
					i < len(variant.PayloadTypes) {
					locals[name] = variant.PayloadTypes[i]
				}
			}
		}
		return copy
	}
	var expr func(frontend.Expr, map[string]string)
	var body func([]frontend.Stmt, map[string]string)
	expr = func(raw frontend.Expr, env map[string]string) {
		switch e := raw.(type) {
		case *frontend.IdentExpr:
			if name := env[e.Name]; name != "" {
				e.Name = name
			}
		case *frontend.CallExpr:
			root, suffix, dot := strings.Cut(e.Name, ".")
			_, builtin := ResolveBuiltinAlias(e.Name)
			if name := env[root]; name != "" && !builtin {
				e.Name = name
				if dot {
					e.Name += "." + suffix
				}
			}
			for _, arg := range e.Args {
				expr(arg, env)
			}
		case *frontend.IndexExpr:
			expr(e.Base, env)
			expr(e.Index, env)
		case *frontend.FieldAccessExpr:
			expr(e.Base, env)
		case *frontend.BinaryExpr:
			expr(e.Left, env)
			expr(e.Right, env)
		case *frontend.UnaryExpr:
			expr(e.X, env)
		case *frontend.TryExpr:
			expr(e.X, env)
		case *frontend.AwaitExpr:
			expr(e.X, env)
		case *frontend.ClosureExpr:
			for _, capture := range e.Captures {
				if env[capture.Name] != "" {
					failure = ownershipDiagnosticf(e.At,
						"enum collection payload view capture requires a scoped closure claim")
				}
			}
		case *frontend.StructLitExpr:
			for _, field := range e.Fields {
				expr(field.Value, env)
			}
		case *frontend.MatchExpr:
			expr(e.Value, env)
			for i := range e.Cases {
				arm := &e.Cases[i]
				nested := patternEnv(arm.Pattern, e.Value, env)
				expr(arm.Guard, nested)
				expr(arm.Value, nested)
			}
		case *frontend.CatchExpr:
			expr(e.Call, env)
			for i := range e.Cases {
				arm := &e.Cases[i]
				nested := patternEnv(arm.Pattern, nil, env)
				expr(arm.Guard, nested)
				expr(arm.Value, nested)
			}
		}
	}
	body = func(stmts []frontend.Stmt, outer map[string]string) {
		env := maps.Clone(outer)
		for _, raw := range stmts {
			switch s := raw.(type) {
			case *frontend.LetStmt:
				expr(s.Value, env)
				name, _ := resolveTypeName(&s.Type, module, imports)
				if name == "" {
					name = typeOf(s.Value)
				}
				locals[s.Name] = name
				delete(env, s.Name)
			case *frontend.AssignStmt:
				expr(s.Target, env)
				expr(s.Value, env)
				expr(s.CompoundValue, env)
			case *frontend.ReturnStmt:
				expr(s.Value, env)
			case *frontend.ThrowStmt:
				expr(s.Value, env)
			case *frontend.DropStmt:
				expr(s.Value, env)
			case *frontend.ExprStmt:
				expr(s.Expr, env)
			case *frontend.PrintStmt:
				expr(s.Value, env)
			case *frontend.IfStmt:
				expr(s.Cond, env)
				body(s.Then, env)
				body(s.Else, env)
			case *frontend.WhileStmt:
				expr(s.Cond, env)
				body(s.Body, env)
			case *frontend.IfLetStmt:
				expr(s.Value, env)
				nested := maps.Clone(env)
				delete(nested, s.Name)
				body(s.Then, nested)
				body(s.Else, env)
			case *frontend.MatchStmt:
				expr(s.Value, env)
				for i := range s.Cases {
					arm := &s.Cases[i]
					nested := patternEnv(arm.Pattern, s.Value, env)
					expr(arm.Guard, nested)
					body(arm.Body, nested)
				}
			}
		}
	}
	body(fn.Body, map[string]string{})
	return failure
}
