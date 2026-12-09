package semantics

// islandCollectionLeafLayoutV12 reserves a value slot and a private
// transport/live pair for one Island capability. The private transport word
// is not a heap owner token. It mirrors the capability only while the element
// is live so a checked take can rebind the exact Island release authority.
func islandCollectionLeafLayoutV12() (*CollectionElementLayoutV1, error) {
	layout := aggregateValueLayoutV1(1)
	layout.OwnedLeaves = []CollectionOwnedLeafLayoutV1{{
		Path: "", TypeName: "island", ValueOffset: 0, IslandV12: true,
	}}
	return finishCollectionElementLayoutV1(layout)
}

func islandCollectionElementV12(
	typeName string,
	types map[string]*TypeInfo,
) bool {
	leaves, supported := OwnedReleaseLeavesV2(typeName, types)
	if !supported || len(leaves) != 1 {
		return false
	}
	return leaves[0].TypeName == "island"
}
