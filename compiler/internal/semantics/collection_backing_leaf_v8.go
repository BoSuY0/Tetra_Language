package semantics

// A checked recursive collection is one backing owner at its caller's ABI.
// Its element walk, including String's own leaf authority, stays in the
// collection record. This does not turn a borrowed String into an owner.
func collectionBackingLeavesV8(
	name string, types map[string]*TypeInfo,
) ([]OwnedAllocationLeafV1, bool) {
	if !ownedCollectionReleaseV7(name, types) {
		return nil, false
	}
	return []OwnedAllocationLeafV1{{TypeName: name}}, true
}

func collectionBackingGuardedLeavesV8(
	name string, types map[string]*TypeInfo,
) ([]OwnedGuardedReleaseLeafV2, bool) {
	leaves, proved := collectionBackingLeavesV8(name, types)
	if !proved {
		return nil, false
	}
	return []OwnedGuardedReleaseLeafV2{{OwnedAllocationLeafV1: leaves[0]}}, true
}
