package semantics

// Only exact, unguarded String storage participates in the successor alias
// proof. A saved view still goes through the normal source-use checks.
func ownedStringStructSuccessorV8(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	if info == nil || info.Kind != TypeStruct {
		return false
	}
	leaves, supported := ownedStringUnguardedLeavesV7(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if leaf.TypeName != "str" {
			return false
		}
	}
	return ownedStringSuccessorStorageV8(name, types, map[string]bool{})
}

func ownedStringSuccessorStorageV8(
	name string, types map[string]*TypeInfo, active map[string]bool,
) bool {
	if ownedStringLeafV7(name, types) {
		return true
	}
	info := types[name]
	if info == nil || info.RuntimeOwned || active[name] {
		return false
	}
	if info.Kind != TypeStruct {
		return !semanticTypeNeedsReleaseLifecycleV1(name, types) &&
			!typeMayContainRegion(name, types) && !typeMayContainPtr(name, types)
	}
	active[name] = true
	defer delete(active, name)
	for _, field := range info.Fields {
		if field.FunctionTypeValue || !ownedStringSuccessorStorageV8(field.TypeName, types, active) {
			return false
		}
	}
	return true
}
