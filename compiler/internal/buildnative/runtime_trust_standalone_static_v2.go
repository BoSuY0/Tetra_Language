package buildnative

import (
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/linker/linkcore"
)

// LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2 writes the closed
// Auto Island route. The effective codegen selection and complete selected
// provider wire are checked before the versioned linker transaction. A stale
// generated V2 root refuses this route before an output write.
func LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
	outputPath string,
	objects []*tobj.Object,
	mainName string,
	origin linkcore.ClosedIslandLinkOriginV1,
	selection CodegenSelection,
) error {
	if err := linkcore.ValidateClosedIslandInputV1(objects, origin); err != nil {
		return err
	}
	if err := validateClosedIslandSelectedFullProviderV1(
		objects[len(objects)-1],
		selection,
	); err != nil {
		return err
	}
	frozen, err := linker.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		objects, mainName, origin,
	)
	if err != nil {
		return err
	}
	if err := linkcore.ValidateClosedIslandInputV1(objects, origin); err != nil {
		return err
	}
	if err := validateClosedIslandSelectedFullProviderV1(
		objects[len(objects)-1],
		selection,
	); err != nil {
		return err
	}
	return frozen.WriteV3(outputPath)
}
