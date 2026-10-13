package buildruntime

import (
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

// BuildRuntimeTrustedActorChildProviderCandidateV3 constructs a distinct,
// unselected trusted-provider candidate from the canonical full Memory source
// and the exact private Actor child fragment. It grants no linker origin permit
// and does not change the selected RTM-v1 or Actor/Task V2 units.
func BuildRuntimeTrustedActorChildProviderCandidateV3() (RuntimeTrustedUnitV1, error) {
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	fragment, err := memrt.BuildLinuxX64ActorChildExternalUnselectedFragmentV1()
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	return trustedunits.BuildRuntimeTrustedActorChildProviderCandidateV3(full, fragment)
}
