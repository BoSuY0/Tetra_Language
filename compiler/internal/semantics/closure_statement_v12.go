package semantics

import "tetra_language/compiler/internal/frontend"

func (c *closureContextV7) closureMatchStmtV12(stmt *frontend.MatchStmt) error {
	if stmt == nil {
		return nil
	}
	if env, err := c.expression(stmt.Value); err != nil {
		return err
	} else if env != nil {
		return lifetimeDiagnosticf(stmt.Value.Pos(),
			"matching a managed closure requires an explicit carrier enum")
	}
	ref := c.inferType(stmt.Value)
	name, decl := c.closureEnumDeclV12(ref)
	if decl == nil {
		for i := range stmt.Cases {
			pattern, ok := stmt.Cases[i].Pattern.(*frontend.EnumCasePatternExpr)
			if !ok || pattern.TypeName == "" {
				continue
			}
			name, decl = c.closureEnumDeclV12(frontend.TypeRef{
				At: pattern.At, Name: pattern.TypeName,
			})
			if decl != nil {
				break
			}
		}
	}
	byCase := map[string]*frontend.EnumCaseDecl{}
	containsClosure := false
	if decl != nil {
		for i := range decl.Cases {
			variant := &decl.Cases[i]
			byCase[variant.Name] = variant
			for _, payload := range variant.Payload {
				containsClosure = containsClosure || c.erasedGroupV8(payload) != nil
			}
		}
	}
	for i := range stmt.Cases {
		arm := &stmt.Cases[i]
		branch := c.branch()
		if pattern, ok := arm.Pattern.(*frontend.EnumCasePatternExpr); ok &&
			len(pattern.Bindings) != 0 {
			variant := byCase[pattern.CaseName]
			if containsClosure &&
				(variant == nil || len(pattern.Bindings) != len(variant.Payload)) {
				return lifetimeDiagnosticf(pattern.At,
					"managed closure match requires an exact enum payload pattern")
			}
			if variant == nil || len(pattern.Bindings) != len(variant.Payload) {
				continue
			}
			var roots []*closureSourceV7
			if id, ok := stmt.Value.(*frontend.IdentExpr); ok {
				roots = branch.locals[id.Name].roots
			}
			for index, binding := range pattern.Bindings {
				payload := variant.Payload[index]
				local := closureLocalV7{typ: payload, borrowed: true,
					roots: append([]*closureSourceV7(nil), roots...)}
				if group := branch.erasedGroupV8(payload); group != nil {
					local.env = group.env
					branch.markClosureStorageSignatureV12(payload)
				}
				branch.locals[binding] = local
			}
		}
		if arm.Guard != nil {
			if env, err := branch.expression(arm.Guard); err != nil {
				return err
			} else if env != nil {
				return lifetimeDiagnosticf(arm.Guard.Pos(),
					"managed closure match guard cannot produce a function value")
			}
		}
		if err := branch.statements(arm.Body); err != nil {
			return err
		}
		if err := c.merge(branch); err != nil {
			return err
		}
	}
	if containsClosure {
		c.program.erased.fieldsUsed[closureEnumKeyV12+name] = true
		c.managed = true
	}
	return nil
}
