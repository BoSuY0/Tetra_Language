package semantics

import (
	"reflect"

	"tetra_language/compiler/internal/releasecontract"
)

// AggregateAllocationReleaseReferenceMatchesV1 binds a release root to the
// current semantic allocation tree. Callers must also validate physical layout
// and the complete descriptor pool before transporting its authority lanes.
func AggregateAllocationReleaseReferenceMatchesV1(
	name string, types map[string]*TypeInfo, ref *releasecontract.ReleaseDescriptorRefV1,
) bool {
	if ref == nil {
		return false
	}
	derived, owned, err := aggregateAllocationReleaseV1(name, types)
	return err == nil && owned && reflect.DeepEqual(derived.Root, ref)
}

// AllocationSliceReleaseReferenceMatchesV1 authenticates one owned slice root.
func AllocationSliceReleaseReferenceMatchesV1(
	name string, ref *releasecontract.ReleaseDescriptorRefV1,
) bool {
	if ref == nil {
		return false
	}
	derived, err := deriveSemanticOwnedAllocationSliceDescriptor(name)
	return err == nil && reflect.DeepEqual(derived.Root, ref)
}
