package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

func checkFieldVisible(info *TypeInfo, name, module string, at frontend.Position) error {
	if info != nil && info.FieldMap[name].Private && !symbolBelongsToModule(info.Name, module) {
		return fmt.Errorf("%s: field '%s' of '%s' is private", frontend.FormatPos(at), name, info.Name)
	}
	return nil
}

func checkFieldPathVisibility(
	expr frontend.Expr, types map[string]*TypeInfo, module string,
	infer func(frontend.Expr) (string, error),
) error {
	switch e := expr.(type) {
	case *frontend.FieldAccessExpr:
		if name, err := infer(e.Base); err == nil {
			if err := checkFieldVisible(types[name], e.Field, module, e.At); err != nil {
				return err
			}
		}
		return checkFieldPathVisibility(e.Base, types, module, infer)
	case *frontend.IndexExpr:
		return checkFieldPathVisibility(e.Base, types, module, infer)
	default:
		return nil
	}
}
