package plir

import "tetra_language/compiler/internal/semantics"

// Struct literals give each Island birth or alias its exact field path. This
// does not grant aggregate parameter or return ownership: those still require
// their own descriptor and transfer proof.
func (b *builder) structContainsIslandLeafV2(name string, active map[string]bool) bool {
	if name == "island" {
		return true
	}
	info := b.types[name]
	if info == nil || info.Kind != semantics.TypeStruct || active[name] {
		return false
	}
	if active == nil {
		active = map[string]bool{}
	}
	active[name] = true
	defer delete(active, name)
	for _, field := range info.Fields {
		if b.structContainsIslandLeafV2(field.TypeName, active) {
			return true
		}
	}
	return false
}

// Island allocation borrows the capability. It never transfers the owner into
// a slice. Check the typed allocation, not its human-readable operation note.
func releaseDataflowIslandAllocationV2(
	fn Function, op Operation, binding ReleaseBindingV1,
) bool {
	if op.Kind != OpAllocIntent || binding.TypeName != "island" ||
		len(op.Inputs) != 2 || len(op.Outputs) != 1 || len(op.ReleaseUses) != 0 ||
		!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) ||
		releaseOperationValueMatches(binding.ValueID, op.Inputs[1]) {
		return false
	}
	for _, value := range fn.Values {
		if value.ID != op.Outputs[0] || value.Kind != ValueAllocIntent ||
			value.Provenance.Kind != ProvenanceIsland || value.Alloc == nil ||
			value.Source != op.Source || value.Alloc.Source != op.Source {
			continue
		}
		switch value.Alloc.Builtin {
		case "core.island_make_u8", "core.island_make_u16",
			"core.island_make_i32", "core.island_make_bool":
			return value.Type == "[]"+value.Alloc.ElementType &&
				value.Alloc.Builtin == "core.island_make_"+value.Alloc.ElementType
		}
	}
	return false
}
