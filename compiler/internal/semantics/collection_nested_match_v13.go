package semantics

import (
	"maps"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// matchV13 proves a match statement inside a function that owns a nested
// collection. Each arm starts from the state before the match. Slot proofs
// survive only when every arm keeps them, and a value consumed in one arm is
// consumed after the match. Payload names bound by an arm are borrowed views
// of the scrutinee: they never become the owner of a nested slot or local.
func (p *collectionNestedSourceV7) matchV13(stmt *frontend.MatchStmt) error {
	if err := p.read(stmt.Value, true); err != nil {
		return err
	}
	var joined *collectionNestedSourceV7
	for _, arm := range stmt.Cases {
		branch := p.clone()
		branch.matchViewsV13 = maps.Clone(p.matchViewsV13)
		if branch.matchViewsV13 == nil {
			branch.matchViewsV13 = map[string]bool{}
		}
		for _, name := range collectionNestedPatternNamesV13(arm.Pattern) {
			branch.matchViewsV13[name] = true
			delete(branch.values, name)
			delete(branch.consumed, name)
		}
		if err := branch.read(arm.Guard, false); err != nil {
			return err
		}
		if err := branch.walk(arm.Body); err != nil {
			return err
		}
		branch.matchViewsV13 = p.matchViewsV13
		if joined == nil {
			joined = &branch
			continue
		}
		joined.joinV13(&branch)
	}
	if joined != nil {
		*p = *joined
	}
	return nil
}

func (p *collectionNestedSourceV7) joinV13(other *collectionNestedSourceV7) {
	for name, value := range p.values {
		if right := other.values[name]; right != nil {
			intersectCollectionNestedValueV7(right, value)
		} else {
			delete(p.values, name)
		}
	}
	for name, consumed := range other.consumed {
		p.consumed[name] = p.consumed[name] || consumed
	}
	p.mergeNestedConsumedMovesV12(other)
}

func collectionNestedPatternNamesV13(pattern frontend.Expr) []string {
	var names []string
	switch e := pattern.(type) {
	case *frontend.SomePatternExpr:
		if e.Name != "" && e.Name != "_" {
			names = append(names, e.Name)
		}
	case *frontend.EnumCasePatternExpr:
		for _, name := range e.Bindings {
			if name != "" && name != "_" {
				names = append(names, name)
			}
		}
	}
	return names
}

// matchViewMoveV13 rejects a payload view that would become an owner.
func (p *collectionNestedSourceV7) matchViewMoveV13(value frontend.Expr) error {
	name, direct := value.(*frontend.IdentExpr)
	if !direct || name == nil || !p.matchViewsV13[name.Name] ||
		p.flow.scalarFieldTypeV1(p.flow.locals[name.Name].TypeName) {
		return nil
	}
	source, _, _ := strings.Cut(name.Name, "$")
	return ownershipDiagnosticf(name.At,
		"nested collection match payload view '%s' cannot move ownership", source)
}
