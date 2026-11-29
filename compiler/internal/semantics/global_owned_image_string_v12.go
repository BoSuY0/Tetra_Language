package semantics

import "tetra_language/compiler/internal/frontend"

// A mutable private String root can start as an image literal when its later
// replacements use the existing single-allocation writeback contract. PLIR and
// lowering still have to construct and prove the physical zero-token binding.
func globalOwnedImageStringReplacementV12(
	root globalProcessRootV7, replaced bool, types map[string]*TypeInfo,
) bool {
	if !replaced || root.decl == nil || !root.decl.Mutable || root.typeName != "str" ||
		!globalOwnedWritebackTypeV10(root.typeName, types) {
		return false
	}
	if _, image := root.decl.Init.(*frontend.StringLitExpr); !image {
		return false
	}
	leaves, supported := OwnedAllocationLeavesV1(root.typeName, types)
	return supported && len(leaves) == 1 && leaves[0].Path == "" &&
		leaves[0].TypeName == "str" && leaves[0].Offset == 0
}
