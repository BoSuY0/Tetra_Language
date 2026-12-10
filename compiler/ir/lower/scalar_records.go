package lower

import (
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/opt/layoutopt"
	"tetra_language/compiler/sema/semantics"
)

type scalarRecordLet struct {
	decl    *frontend.LetStmt
	info    *semantics.TypeInfo
	values  []frontend.Expr
	used    []bool
	discard int
	escapes bool
}

// Replace a local record or tuple constructor only when the complete function
// observes the binding through individual fields. A whole-value use keeps all
// the original slots and their initialization order.
func collectScalarRecordLets(
	fn semantics.CheckedFunc, types map[string]*semantics.TypeInfo,
) map[*frontend.LetStmt]*scalarRecordLet {
	possible := false
	for _, local := range fn.Locals {
		info := types[local.TypeName]
		if !local.Mutable && local.SlotCount > 1 &&
			info != nil && info.Kind == semantics.TypeStruct {
			possible = true
			break
		}
	}
	if !possible {
		return nil
	}
	records := make(map[string]*scalarRecordLet)
	fields := make(map[*frontend.IdentExpr]bool)
	valid := rangeproof.WalkClosedSource(fn.Decl.Body, func(stmt frontend.Stmt) bool {
		s, ok := stmt.(*frontend.LetStmt)
		if !ok {
			return true
		}
		if previous := records[s.Name]; previous != nil {
			previous.escapes = true
			return true
		}
		local := fn.Locals[s.Name]
		info := types[local.TypeName]
		if s.Mutable || local.Mutable || info == nil || local.SlotCount != info.SlotCount ||
			info.Vector || info.RuntimeOwned || info.CompilerOwned || info.Affine {
			return true
		}
		if storage, ok := semantics.ScalarRecordArrayLayout(local.TypeName, types); !ok ||
			storage.EncodingLocked {
			return true
		}
		if values := scalarRecordConstructorFields(local.TypeName, info, s.Value); values != nil {
			records[s.Name] = &scalarRecordLet{
				decl: s, info: info, values: values, used: make([]bool, len(values)),
			}
		}
		return true
	}, func(expr frontend.Expr) bool {
		switch e := expr.(type) {
		case *frontend.FieldAccessExpr:
			if id, ok := e.Base.(*frontend.IdentExpr); ok && e.EnumType == "" {
				if row := records[id.Name]; row != nil {
					if field, ok := row.info.FieldMap[e.Field]; ok {
						row.used[field.Offset], fields[id] = true, true
					}
				}
			}
		case *frontend.IdentExpr:
			if row := records[e.Name]; row != nil && !fields[e] {
				row.escapes = true
			}
		case *frontend.CallExpr:
			if receiver, _, dotted := strings.Cut(e.Name, "."); dotted {
				if row := records[receiver]; row != nil {
					row.escapes = true
				}
			}
			// A call can take a field by address. Keep the record if a direct
			// argument refers to one of its fields.
			for _, arg := range e.Args {
				if field, ok := arg.(*frontend.FieldAccessExpr); ok {
					if id, ok := field.Base.(*frontend.IdentExpr); ok && records[id.Name] != nil {
						records[id.Name].escapes = true
					}
				}
			}
		case *frontend.ClosureExpr, *frontend.AwaitExpr:
			return false
		}
		return true
	})
	if !valid {
		return nil
	}
	var selected map[*frontend.LetStmt]*scalarRecordLet
	for _, row := range records {
		if row.escapes {
			continue
		}
		if slot, ok := layoutopt.ScalarRecordDiscardSlot(row.info.Repr, row.used); ok {
			if selected == nil {
				selected = make(map[*frontend.LetStmt]*scalarRecordLet)
			}
			row.discard = slot
			selected[row.decl] = row
		}
	}
	return selected
}

func (l *lowerer) lowerScalarRecordLet(
	at frontend.Position, local semantics.LocalInfo, row *scalarRecordLet,
) error {
	// Record construction evaluates fields in declaration order.
	for _, field := range row.info.Fields {
		expr := row.values[field.Offset]
		keep := row.used[field.Offset]
		if !keep {
			switch expr.(type) {
			case *frontend.NumberExpr, *frontend.FloatExpr, *frontend.BoolLitExpr,
				*frontend.CharExpr:
				continue
			}
		}
		slots, err := l.lowerExprAs(expr, field.TypeName)
		if err != nil {
			return err
		}
		if slots != 1 {
			return lowerUnsupportedError(expr.Pos(), "scalar field needs one value slot")
		}
		dest := local.Base + field.Offset
		if !keep {
			dest = local.Base + row.discard
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: dest, Pos: at})
	}
	return nil
}
