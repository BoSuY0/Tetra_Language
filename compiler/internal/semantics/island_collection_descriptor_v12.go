package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

// IslandReleaseDescriptorIDV12 returns the stable identity of the canonical
// Island release leaf. Collection transport uses the same release authority
// as an ordinary Island local; it does not invent a collection token kind.
func IslandReleaseDescriptorIDV12() (string, error) {
	derived, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeOwnedIsland,
			ShapeKey:         "core.Island.v1",
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		return "", err
	}
	if derived.Root == nil || derived.Root.Kind != releasecontract.DescriptorRefConcrete {
		return "", fmt.Errorf("Island release type has no concrete root")
	}
	return derived.Root.DescriptorID, nil
}
