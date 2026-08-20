package buildruntime

import (
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

const (
	RuntimeTrustedTargetLinuxX64V1 = trustedunits.RuntimeTrustedTargetLinuxX64V1

	RuntimeTrustedRoleProviderV1    = trustedunits.RuntimeTrustedRoleProviderV1
	RuntimeTrustedRoleCoordinatorV1 = trustedunits.RuntimeTrustedRoleCoordinatorV1

	RuntimeTrustedProfileStandaloneV1     = trustedunits.RuntimeTrustedProfileStandaloneV1
	RuntimeTrustedProfileKernelCombinedV1 = trustedunits.RuntimeTrustedProfileKernelCombinedV1

	RuntimeTrustedPatchLEAR11V1 = trustedunits.RuntimeTrustedPatchLEAR11V1
	RuntimeTrustedPatchCallV1   = trustedunits.RuntimeTrustedPatchCallV1
)

type RuntimeTrustedClosedTargetV1 = trustedunits.RuntimeTrustedClosedTargetV1
type RuntimeTrustedSiteV1 = trustedunits.RuntimeTrustedSiteV1
type RuntimeTrustedUnitV1 = trustedunits.RuntimeTrustedUnitV1

// BuildRuntimeTrustedUnitsV1 is the buildruntime-facing generation boundary.
// It builds the canonical Memory provider explicitly before passing it to the
// leaf trusted-unit producer.
func BuildRuntimeTrustedUnitsV1() ([]RuntimeTrustedUnitV1, error) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return nil, err
	}
	return trustedunits.BuildRuntimeTrustedUnitsV1(provider)
}
