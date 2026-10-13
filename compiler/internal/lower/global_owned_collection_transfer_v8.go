package lower

import (
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// A named aggregate put can transfer a field owner whose binding retains its
// producer's local name. Match the checked literal at this exact put source.
// Counts, types, descriptor references and token continuity still pass the
// existing collection and canonical release validators.
func (l *lowerer) globalCollectionLeafSourceV8(plan allocplan.ReleasePlanV1,
	leaf semantics.CollectionOwnedLeafLayoutV1, binding canonicalReleaseBinding,
) bool {
	f := l.canonicalRelease
	if f == nil || !f.collectionOptionalExplicitV4() ||
		binding.binding.TypeName != leaf.TypeName || leaf.Path == "" {
		return false
	}
	return globalCollectionLiteralLeafV8(f.sourceBody, plan.ActionSource,
		leaf.Path, binding.localName)
}

func globalCollectionLiteralLeafV8(body []frontend.Stmt, source, path, owner string) bool {
	declarations := map[string]frontend.Expr{}
	found := false
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				declarations[stmt.Name] = stmt.Value
			case *frontend.AssignStmt:
				_, indexed := stmt.Target.(*frontend.IndexExpr)
				value, named := stmt.Value.(*frontend.IdentExpr)
				if !indexed || !named || releaseSource(stmt.At) != source {
					continue
				}
				expr := declarations[value.Name]
				for _, field := range strings.Split(path, ".") {
					literal, direct := expr.(*frontend.StructLitExpr)
					expr = nil
					if direct {
						for _, item := range literal.Fields {
							if item.Name == field {
								expr = item.Value
							}
						}
					}
				}
				id, direct := expr.(*frontend.IdentExpr)
				found = direct && id.Name == owner
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			}
		}
	}
	walk(body)
	return found
}
