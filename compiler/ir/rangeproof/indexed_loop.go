package rangeproof

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

const NumericSliceProofKind = "for-index"

// SavedIndexRange recognizes 0..<data.len when the saved bound still equals
// the current length. A mutable slice header needs a separate stability proof.
func (p StableIndexProofs) SavedIndexRange(
	stmt *frontend.ForRangeStmt, locals map[string]semantics.LocalInfo,
	globals map[string]semantics.GlobalInfo, types map[string]*semantics.TypeInfo,
) (
	base string, bounds Range, ok bool,
) {
	base = numericSliceLoopBase(stmt)
	if base == "" {
		return "", Range{}, false
	}
	local, ok := locals[base]
	if !ok {
		global := globals[base]
		typ := types[global.TypeName]
		if global.Extern != "" || typ == nil || typ.Kind != semantics.TypeArray ||
			len(global.ArrayBackings) != 1 {
			return "", Range{}, false
		}
		// Only a compiler-owned backing has the declared length. Foreign
		// addresses and unrelated headers do not supply this fact.
		backing := global.ArrayBackings[0]
		if backing.HeaderOffset != 0 || backing.Len != typ.ArrayLen || backing.Len <= 0 {
			return "", Range{}, false
		}
		switch typ.ElemType {
		case "i32", "u8", "u16":
			return base, LessThanLen(stmt.Name, base), true
		default:
			return "", Range{}, false
		}
	}
	if local.ActorField || !rangeSlice(local) {
		return "", Range{}, false
	}
	if local.Mutable && (!p.headers[base] || !p.loops[stmt]) {
		return "", Range{}, false
	}
	return base, LessThanLen(stmt.Name, base), true
}

func numericSliceLoopBase(stmt *frontend.ForRangeStmt) string {
	if stmt == nil || !isZeroIntegerLiteral(stmt.Start) {
		return ""
	}
	end, ok := stmt.End.(*frontend.FieldAccessExpr)
	if !ok || end.Field != "len" {
		return ""
	}
	slice, ok := end.Base.(*frontend.IdentExpr)
	if !ok {
		return ""
	}
	return slice.Name
}
