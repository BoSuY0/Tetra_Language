package semantics

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func (p *collectionEnumSourceV8) bindViews(pattern frontend.Expr, value frontend.Expr) {
	owner := ""
	if index, indexed := value.(*frontend.IndexExpr); indexed {
		owner, _, _ = p.index(index)
	} else if name, named := value.(*frontend.IdentExpr); named && p.values[name.Name] {
		owner = name.Name
	} else if name, named := value.(*frontend.IdentExpr); named {
		owner = p.views[name.Name]
	}
	if owner == "" {
		return
	}
	if some, optional := pattern.(*frontend.SomePatternExpr); optional && some.Name != "_" {
		p.views[some.Name] = owner
		delete(p.stale, some.Name)
	}
	if variant, concrete := pattern.(*frontend.EnumCasePatternExpr); concrete {
		for _, name := range variant.Bindings {
			if name != "" && name != "_" {
				p.views[name] = owner
				delete(p.stale, name)
			}
		}
	}
}

func (p *collectionEnumSourceV8) invalidateViews(owner string) {
	for name, root := range p.views {
		for _, candidate := range strings.Split(root, "\x00") {
			if candidate == owner {
				p.stale[name] = true
			}
		}
	}
}

func (p *collectionEnumSourceV8) readView(name string, pos frontend.Position) error {
	root, _, _ := strings.Cut(name, ".")
	if p.stale[root] {
		return ownershipDiagnosticf(pos,
			"enum collection payload view is used after element replacement, take or owner transfer")
	}
	return nil
}

func (p *collectionEnumSourceV8) bindViewAlias(name string, value frontend.Expr) {
	delete(p.views, name)
	delete(p.stale, name)
	if p.ownerBirth(value) || p.flow.scalarFieldTypeV1(p.flow.locals[name].TypeName) {
		return
	}
	var owner string
	var walk func(frontend.Expr)
	walk = func(raw frontend.Expr) {
		switch e := raw.(type) {
		case *frontend.IdentExpr:
			if p.views[e.Name] != "" {
				owner = joinCollectionEnumViewOwnersV8(owner, p.views[e.Name])
			}
		case *frontend.FieldAccessExpr:
			walk(e.Base)
		case *frontend.CallExpr:
			root, _, _ := strings.Cut(e.Name, ".")
			if p.views[root] != "" {
				owner = joinCollectionEnumViewOwnersV8(owner, p.views[root])
			}
			for _, arg := range e.Args {
				walk(arg)
			}
		}
	}
	walk(value)
	if owner != "" {
		p.views[name] = owner
	}
}

func joinCollectionEnumViewOwnersV8(left, right string) string {
	owners := map[string]bool{}
	for _, name := range strings.Split(left+"\x00"+right, "\x00") {
		if name != "" {
			owners[name] = true
		}
	}
	names := make([]string, 0, len(owners))
	for name := range owners {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, "\x00")
}
