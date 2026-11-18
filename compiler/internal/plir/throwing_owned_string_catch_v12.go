package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func ownedCatchResultTypeV12(name string) bool {
	return plirOwnedAllocationSliceType(name) || name == "str"
}

func (b *builder) walkThrowingOwnedStringCatchLetV12(
	stmt *frontend.LetStmt,
) bool {
	if b == nil || stmt == nil || !b.fn.ExplicitMemoryRuntimeV2 ||
		!b.fn.CanonicalAggregateReleaseV1 || b.frameIsReleaseQuarantinedV1() ||
		b.typeNameForValuePath(stmt.Name) != "str" {
		return false
	}
	expr, direct := stmt.Value.(*frontend.CatchExpr)
	if !direct || expr == nil {
		return false
	}
	if _, proved := semantics.ThrowingOwnedStringCatchV12(
		expr, b.funcs, b.types, b.fn.Module, b.fn.Imports,
	); !proved {
		return false
	}
	b.walkOwnedSliceCatchBirthV2(expr, stmt.Name)
	return true
}
