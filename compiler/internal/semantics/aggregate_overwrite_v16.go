package semantics

import "tetra_language/compiler/internal/frontend"

// orderedCallReplacementV16 widens rootOnlyCallReplacementV15 to a guarded
// enum field whose earlier births are case leaves: the struct literal and
// the first writes build the field from a case constructor, a payload-less
// case or a local, and every later write is an admitted call. Each write to
// every field of that enum type must be a top-level statement of body, so it
// runs once and in order. The leaf births then all precede the first call
// root, and once a call root exists no leaf birth follows it. Any other
// order, or a write nested in a branch, loop or block, keeps the v15 rule.
func orderedCallReplacementV16(
	value frontend.Expr, name string, types map[string]*TypeInfo, body []frontend.Stmt,
	local string, call func(frontend.Expr, string) bool,
) func(frontend.Expr, string) bool {
	rooted := rootOnlyCallReplacementV15(value, name, types, body, local, call)
	literal, ok := value.(*frontend.StructLitExpr)
	info := types[name]
	if call == nil || !ok || info == nil {
		return rooted
	}
	enumOf := func(field string) string {
		fieldInfo, found := info.FieldMap[field]
		if !found || !aggregateOverwriteEnumV15(fieldInfo.TypeName, types) {
			return ""
		}
		return fieldInfo.TypeName
	}
	seenCall := map[string]bool{}
	broken := map[string]bool{}
	ordered := func(field string, value frontend.Expr) {
		enum := enumOf(field)
		if enum == "" {
			return
		}
		if call(value, enum) {
			seenCall[field] = true
		} else if seenCall[field] {
			broken[enum] = true
		}
	}
	for _, field := range literal.Fields {
		ordered(field.Name, field.Value)
	}
	all := map[string]int{}
	aggregateOverwriteFieldWritesV15(body, local, func(field string, _ frontend.Expr) {
		if enum := enumOf(field); enum != "" {
			all[enum]++
		}
	})
	top := map[string]int{}
	for _, stmt := range body {
		if _, assign := stmt.(*frontend.AssignStmt); !assign {
			continue
		}
		aggregateOverwriteFieldWritesV15([]frontend.Stmt{stmt}, local,
			func(field string, value frontend.Expr) {
				if enum := enumOf(field); enum != "" {
					top[enum]++
				}
				ordered(field, value)
			})
	}
	return func(expr frontend.Expr, enum string) bool {
		if !call(expr, enum) {
			return false
		}
		return rooted(expr, enum) || !broken[enum] && all[enum] == top[enum]
	}
}
