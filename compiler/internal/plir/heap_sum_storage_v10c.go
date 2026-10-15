package plir

import "tetra_language/compiler/internal/semantics"

// Mixed String/slice assembly has the same storage invariant as String-only
// assembly: each already-born leaf remains in the exact aggregate field.
// This adds no move, token, or release claim to the aggregate marker.
func heapSumStorageAssemblyUseV10c(
	fn Function, op Operation, value, typeName string,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 || op.Kind != OpAggregate ||
		op.Note != ownedStringAssemblyNoteV7 || !plirOwnedAllocationSliceType(typeName) ||
		len(op.Outputs) != 1 || len(op.ReleaseUses) != 0 {
		return false
	}
	root, path := releaseDataflowValuePathV1(op.Outputs[0]), releaseDataflowValuePathV1(value)
	if root == "" || len(path) <= len(root)+1 || path[:len(root)+1] != root+"." {
		return false
	}
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1(typeName)
	if err != nil {
		return false
	}
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == value && binding.TypeName == typeName &&
			binding.DescriptorID == descriptor && len(binding.Tokens) == 1 &&
			binding.Tokens[0].LeafPath == "" && len(binding.DropFlags) == 0 {
			return releaseDataflowInputReadsV1(value, op.Inputs)
		}
	}
	return false
}
