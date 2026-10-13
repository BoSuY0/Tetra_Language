package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func (p *collectionNestedSourceV7) enumConstructorV8(expr frontend.Expr) (*TypeInfo, bool) {
	call, direct := expr.(*frontend.CallExpr)
	if !direct {
		return nil, false
	}
	name, _ := inferExprTypeForDecl(call, p.flow.locals, p.flow.globals,
		p.flow.funcs, p.flow.types, p.flow.module, p.flow.imports)
	info := p.flow.types[name]
	return info, info != nil && info.Kind == TypeEnum && collectionEnumConstructorV7(expr, info)
}

func (p *collectionNestedSourceV7) enumValueV8(
	expr *frontend.CallExpr, value *collectionNestedValueV7,
) error {
	info, constructor := p.enumConstructorV8(expr)
	if !constructor {
		return nil
	}
	_, caseName, _ := strings.Cut(expr.Name, info.Name+".")
	for index, arg := range expr.Args {
		part, err := p.value(arg)
		if err != nil {
			return err
		}
		for path, slots := range part.roots {
			prefix := fmt.Sprintf("%s.%d", caseName, index)
			value.roots[joinCollectionLeafPathV1(prefix, path)] = slots
		}
	}
	return nil
}
