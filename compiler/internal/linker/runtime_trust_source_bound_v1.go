package linker

import (
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// LinkLinuxX64RuntimeTrustClosedIslandV1 adds a fail-closed source placement
// observer to the existing Standalone RTM-V1 transaction. It does not grant
// P68 authority or change the nil-observer legacy path.
func LinkLinuxX64RuntimeTrustClosedIslandV1(
	objects []*tobj.Object,
	mainName string,
	origin linkcore.ClosedIslandLinkOriginV1,
) (*elf.Image, error) {
	return linkLinuxX64RuntimeTrustWithSourceV1(
		objects, mainName, runtimeobjecttrust.ProfileStandalone, &origin,
	)
}
