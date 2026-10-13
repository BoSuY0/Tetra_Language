package buildruntime

import (
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

// BuildRuntimeTrustedKernelNormalStackProviderCandidateV2 constructs the
// distinct unselected KernelCombined provider from the current closed source
// constructors. It does not select a manifest, entry stub, or reactor launch.
func BuildRuntimeTrustedKernelNormalStackProviderCandidateV2() (RuntimeTrustedUnitV1, error) {
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	service, err := memrt.BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	return trustedunits.BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(full, service)
}
