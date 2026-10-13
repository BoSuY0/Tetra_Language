package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

func IslandOptionalOwnerTypeV2(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeOptional || info.ElemType != "island" || info.SlotCount != 2 {
		return false
	}
	leaves, ok := OwnedReleaseGuardedLeavesV2(name, types)
	return ok && len(leaves) == 1 && leaves[0].Path == "value" &&
		leaves[0].TypeName == "island" && leaves[0].Offset == 0 &&
		len(leaves[0].Guards) == 1 && leaves[0].Guards[0].Offset == 1 &&
		leaves[0].Guards[0].Kind == releasecontract.ReleaseGuardOptionalPresent
}

func IslandLiteralBirthV2(expr frontend.Expr) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call.Name != "core.island_new" || len(call.Args) != 1 {
		return false
	}
	size, literal := call.Args[0].(*frontend.NumberExpr)
	if !literal {
		return false
	}
	count, valid := size.Int32Value()
	return valid && count > 0
}
