package semantics

import (
	"tetra_language/compiler/internal/frontend"
)

// guardedStructMatchConsumeV15 is the match form of the v13 guarded struct
// consume callee: the whole body is one closed match on one guarded heap
// enum field of the consumed struct. Each arm has no guard and is one scalar
// return. Its payload binders are borrowed views of the consumed struct's
// guarded leaves, so an arm may read a binder only as a scalar or through a
// length, never as a whole value; the consumed struct itself is read only
// through a field length. Every arm therefore leaves the frame with the
// consumed struct whole, and the return drops each of its leaves once.
func guardedStructMatchConsumeV15(
	match *frontend.MatchStmt, param string, typeName string,
	types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	if match == nil || len(match.Cases) == 0 {
		return false
	}
	field, direct := match.Value.(*frontend.FieldAccessExpr)
	if !direct || field.EnumType != "" {
		return false
	}
	base, named := field.Base.(*frontend.IdentExpr)
	info := types[typeName]
	if !named || base.Name != param || info == nil {
		return false
	}
	fieldInfo, found := info.FieldMap[field.Field]
	if !found || !guardedOwnedSliceEnumV13(fieldInfo.TypeName, types) ||
		!MatchStatementIsClosedV1(match, types, module, imports) {
		return false
	}
	enumInfo := types[fieldInfo.TypeName]
	seen := map[string]bool{}
	for _, arm := range match.Cases {
		if arm.Guard != nil || arm.Default || len(arm.Body) != 1 {
			return false
		}
		caseName, binders, ok := guardedStructMatchArmV15(arm.Pattern)
		variant, known := enumInfo.CaseMap[caseName]
		if !ok || !known || seen[caseName] || len(binders) != len(variant.PayloadTypes) {
			return false
		}
		seen[caseName] = true
		names := map[string]bool{param: true}
		for _, binder := range binders {
			if binder == param {
				return false
			}
		}
		ret, terminal := arm.Body[0].(*frontend.ReturnStmt)
		if !terminal || !enumFieldScalarReadV13(ret.Value, names) {
			return false
		}
	}
	return true
}

// guardedStructMatchArmV15 reads one arm pattern of the guarded enum: a
// payload case with its binders, or a payload-less case. The checker has
// already matched the pattern against the scrutinee's enum type.
func guardedStructMatchArmV15(pattern frontend.Expr) (string, []string, bool) {
	switch value := pattern.(type) {
	case *frontend.EnumCasePatternExpr:
		return value.CaseName, value.Bindings, value.HasPayload
	case *frontend.FieldAccessExpr:
		return value.Field, nil, true
	}
	return "", nil, false
}
