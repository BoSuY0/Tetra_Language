package semantics

import (
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

// A local throwing sum is admitted only with the descriptor derived from its
// checked type. Presence of a caller-supplied reference is not authority.
func canonicalNestedThrowingResultDescriptorV2(
	name string, ref *releasecontract.ReleaseDescriptorRefV1,
	types map[string]*TypeInfo,
) bool {
	if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
		ref.DescriptorID == "" || ref.TypeParamIndex != nil {
		return false
	}
	tree, err := semanticAggregateOwnershipTreeV1(name, types, map[string]bool{}, true)
	if err != nil {
		return false
	}
	derived, err := releasederive.DeriveReleaseDescriptorV1(tree)
	return err == nil && derived.Root != nil &&
		derived.Root.Kind == releasecontract.DescriptorRefConcrete &&
		derived.Root.DescriptorID == ref.DescriptorID
}
