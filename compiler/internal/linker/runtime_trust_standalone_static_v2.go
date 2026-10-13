package linker

import (
	"fmt"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

type runtimeTrustRootChoiceV2 uint8

const (
	runtimeTrustRootV1 runtimeTrustRootChoiceV2 = iota
	runtimeTrustStandaloneStaticV2
)

// LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2 is the versioned
// frozen-image entry for the closed Auto Island route. A selected build needs
// a current audited pin and an exact host-build receipt.
func LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
	objects []*tobj.Object,
	mainName string,
	origin linkcore.ClosedIslandLinkOriginV1,
) (*elf.FrozenLinuxX64V3, error) {
	var frozen *elf.FrozenLinuxX64V3
	_, err := linkLinuxX64RuntimeTrustWithRootChoiceV2(
		objects, mainName, runtimeobjecttrust.ProfileStandalone,
		&origin, &frozen, runtimeTrustStandaloneStaticV2,
	)
	if err != nil {
		return nil, err
	}
	if frozen == nil {
		return nil, fmt.Errorf("standalone static V2: frozen image is absent")
	}
	return frozen, nil
}
