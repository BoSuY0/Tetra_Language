package selector

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// knownSubtests recognizes literal names and ordinary literal table loops.
// It does not execute the parent or speculate about computed names.
func knownSubtests(fn *ast.FuncDecl) []string {
	if fn.Body == nil || len(fn.Type.Params.List) != 1 || len(fn.Type.Params.List[0].Names) != 1 {
		return nil
	}
	testVar := fn.Type.Params.List[0].Names[0].Name
	tables := map[string]map[string][]string{}
	var result []string
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if _, ok := node.(*ast.FuncLit); ok {
			return false
		}
		if assign, ok := node.(*ast.AssignStmt); ok && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
			if id, ok := assign.Lhs[0].(*ast.Ident); ok {
				if lit, ok := assign.Rhs[0].(*ast.CompositeLit); ok {
					tables[id.Name] = literalFields(lit)
				}
			}
		}
		if loop, ok := node.(*ast.RangeStmt); ok {
			item, itemOK := loop.Value.(*ast.Ident)
			var fields map[string][]string
			switch table := loop.X.(type) {
			case *ast.Ident:
				fields = tables[table.Name]
			case *ast.CompositeLit:
				fields = literalFields(table)
			}
			if itemOK && fields != nil {
				ast.Inspect(loop.Body, func(n ast.Node) bool {
					if _, ok := n.(*ast.FuncLit); ok {
						return false
					}
					arg := runArgument(n, testVar)
					field, ok := arg.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					id, ok := field.X.(*ast.Ident)
					if ok && id.Name == item.Name {
						result = append(result, fields[field.Sel.Name]...)
					}
					return true
				})
			}
		}
		if lit, ok := runArgument(node, testVar).(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if name, err := strconv.Unquote(lit.Value); err == nil && name != "" {
				result = append(result, strings.ReplaceAll(name, " ", "_"))
			}
		}
		return true
	})
	return result
}

func runArgument(node ast.Node, testVar string) ast.Expr {
	call, ok := node.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return nil
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || method.Sel.Name != "Run" {
		return nil
	}
	id, ok := method.X.(*ast.Ident)
	if !ok || id.Name != testVar {
		return nil
	}
	return call.Args[0]
}

func literalFields(lit *ast.CompositeLit) map[string][]string {
	fields := map[string][]string{}
	array, ok := lit.Type.(*ast.ArrayType)
	if !ok {
		return fields
	}
	structure, ok := array.Elt.(*ast.StructType)
	if !ok {
		return fields
	}
	var fieldOrder []string
	for _, f := range structure.Fields.List {
		for _, n := range f.Names {
			fieldOrder = append(fieldOrder, n.Name)
		}
	}
	for _, entry := range lit.Elts {
		value, ok := entry.(*ast.CompositeLit)
		if !ok {
			continue
		}
		for i, element := range value.Elts {
			name := ""
			if kv, ok := element.(*ast.KeyValueExpr); ok {
				if key, ok := kv.Key.(*ast.Ident); ok {
					name = key.Name
				}
				element = kv.Value
			} else if i < len(fieldOrder) {
				name = fieldOrder[i]
			}
			str, ok := element.(*ast.BasicLit)
			if name == "" || !ok || str.Kind != token.STRING {
				continue
			}
			if text, err := strconv.Unquote(str.Value); err == nil && text != "" {
				fields[name] = append(fields[name], strings.ReplaceAll(text, " ", "_"))
			}
		}
	}
	return fields
}
