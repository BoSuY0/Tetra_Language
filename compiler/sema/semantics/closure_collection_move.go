package semantics

// Two locally owned closure collections cannot alias. This proof is narrower
// than the general observer superset: it requires the exact same checked
// closure element layout, distinct roots, and no recorded alias edge.
func (f *collectionOwnershipFlowV1) disjointClosureCollectionRootsV12(
	left, right, collectionType string,
) bool {
	if f == nil || left == "" || right == "" || left == right ||
		f.owners[left] != "local" || f.owners[right] != "local" ||
		f.aliases[left][right] || f.aliases[right][left] {
		return false
	}
	leftInfo, leftFound := f.locals[left]
	rightInfo, rightFound := f.locals[right]
	if !leftFound || !rightFound || leftInfo.TypeName != collectionType ||
		rightInfo.TypeName != collectionType {
		return false
	}
	info := f.types[collectionType]
	if info == nil || (info.Kind != TypeSlice && info.Kind != TypeArray) ||
		info.CollectionElement == nil || info.CollectionElement.EnumV7 == nil {
		return false
	}
	return closureCarrierContainedV12(info.ElemType, f.types, map[string]bool{})
}
