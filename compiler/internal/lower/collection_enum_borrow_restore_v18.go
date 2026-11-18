package lower

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// collectionEnumBorrowRestoreLayoutV18 finds the element layout of the put
// that the closure pass synthesizes to restore an observed slot of an explicit
// borrow parameter. A function whose only closure collection root is borrowed
// owns no release binding, so its canonical release function carries no PLIR
// operation to key the guarded site by. The put is recognized from source
// only: a reserved observe local, which source cannot name, stored at its own
// position into a slot of a borrow parameter whose element is a leafless
// closure carrier. Any other shape keeps the missing-site refusal.
func (f *canonicalReleaseFunction) collectionEnumBorrowRestoreLayoutV18(
	instr ir.IRInstr,
) *semantics.CollectionElementLayoutV1 {
	if f == nil || len(f.operations) != 0 || instr.Kind != ir.IRCollectionPutV1 ||
		f.sourceCheckedProgramV1 == nil {
		return nil
	}
	var checked *semantics.CheckedFunc
	for i := range f.sourceCheckedProgramV1.Funcs {
		if f.sourceCheckedProgramV1.Funcs[i].Name == f.name {
			checked = &f.sourceCheckedProgramV1.Funcs[i]
			break
		}
	}
	if checked == nil || checked.Decl == nil {
		return nil
	}
	root := collectionEnumBorrowRestoreRootV18(f.sourceBody, instr.Pos)
	if root == "" {
		return nil
	}
	for _, param := range checked.Decl.Params {
		if param.Name != root || param.Ownership != "borrow" {
			continue
		}
		info := f.types[checked.Locals[root].TypeName]
		if info == nil || info.Kind != semantics.TypeSlice ||
			info.CollectionElement == nil || info.CollectionElement.EnumV7 == nil ||
			!semantics.CollectionLeaflessClosureLayoutV15(
				info.ElemType, info.CollectionElement, f.types) {
			return nil
		}
		return info.CollectionElement
	}
	return nil
}

// collectionEnumBorrowRestoreRootV18 returns the root of the synthesized
// restore put at the position, or "".
func collectionEnumBorrowRestoreRootV18(body []frontend.Stmt, at frontend.Position) string {
	root := ""
	var walk func([]frontend.Stmt)
	walk = func(stmts []frontend.Stmt) {
		for _, raw := range stmts {
			switch stmt := raw.(type) {
			case *frontend.AssignStmt:
				if stmt.At != at || stmt.CompoundValue != nil {
					continue
				}
				value, named := stmt.Value.(*frontend.IdentExpr)
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				if !named || !indexed ||
					!strings.HasPrefix(value.Name, "__v7_closure_observe_") {
					continue
				}
				if base, ident := index.Base.(*frontend.IdentExpr); ident {
					root = base.Name
				}
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.WhileStmt:
				walk(stmt.Body)
			}
		}
	}
	walk(body)
	return root
}
