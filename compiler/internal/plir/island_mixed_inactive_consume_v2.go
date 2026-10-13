package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// This checked frame has four immutable direct constructions followed by four
// distinct direct consumes. One construction has a possible Island birth.
// The other three prove an inactive leaf. This proof never creates a binding.
// The caller-source rows and physical guard checks remain necessary.
func (b *builder) nestedConsumedParamInactiveFrameArgV2(call *frontend.
	CallExpr, arg frontend.Expr, rootType, claimPath, rootDescriptor, leafDescriptor string) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.fn.Decl == nil || b.fn.Async || b.fn.ThrowsType != "" || b.fn.ReturnType != "i32" ||
		len(b.fn.Decl.Params) != 0 || len(b.fn.Decl.Body) != 1 || call == nil {
		return false
	}
	name, ok := arg.(*frontend.IdentExpr)
	if !ok || name == nil || name.Name == "" {
		return false
	}
	path, ok := strings.CutPrefix(claimPath, name.Name+".")
	if !ok || path == "" {
		return false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(rootType, b.types)
	if !supported || len(leaves) != 1 || leaves[0].Path != path || leaves[0].TypeName != "island" ||
		len(
			leaves[0].Guards) != 4 || !semantics.IslandConsumedGuardChainV2(rootType, leaves[0], b.types) ||
		rootDescriptor == "" || leafDescriptor == "" {
		return false
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1, len(b.releasePool.Descriptors))
	for _, descriptor := range b.releasePool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	// Sum payload paths retain every ordered child segment. The generic field
	// path join is not a sum ancestry proof.
	physicalLeaves, exact := nestedConsumedParamDescriptorLeavesV2(rootDescriptor, descriptors)
	if !exact || len(physicalLeaves) != 1 ||
		physicalLeaves[path].typeName != "island" || physicalLeaves[path].descriptorID != leafDescriptor {
		return false
	}
	root, checked := semantics.CheckedIslandMixedConsumedFrameV2(
		b.fn, call, name.Name, rootType, rootDescriptor, b.types, b.funcs)
	return checked &&
		call.Args[0] == arg && semantics.IslandConsumedLeafInactiveV2(root.Value, rootType, path, b.types)
}
