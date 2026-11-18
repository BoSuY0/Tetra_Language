package plir

// releaseDataflowIslandAggregateAliasAllocationV12 authenticates the one
// non-call use allowed through a structural Island field alias. The existing
// allocation proof checks the typed intrinsic, its exact owner input, its
// allocation value, and matching source metadata.
func releaseDataflowIslandAggregateAliasAllocationV12(
	fn Function,
	op Operation,
	alias string,
	binding ReleaseBindingV1,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 || alias == "" || binding.TypeName != "island" {
		return false
	}
	aliasBinding := binding
	aliasBinding.ValueID = valueID(ValueView, alias)
	return releaseDataflowIslandAllocationV2(fn, op, aliasBinding)
}
