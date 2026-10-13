package buildnative

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/linker/linkcore"
)

// LinkLinuxX64RuntimeTrustClosedIslandV1 is a narrow source-bound variant of
// the existing Standalone RTM-V1 writer. The caller must retain all selected
// objects at their actual constructor returns. The full Memory provider must
// be the final selected object; an absent provider is not appended here.
func LinkLinuxX64RuntimeTrustClosedIslandV1(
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
	frozen, err := linker.LinkLinuxX64RuntimeTrustClosedIslandFrozenV3(objects, mainName, origin)
	if err != nil {
		return err
	}
	if err := linkcore.ValidateClosedIslandInputV1(objects, origin); err != nil {
		return err
	}
	return frozen.WriteV3(outputPath)
}

func validateClosedIslandSelectedFullProviderV1(
	selectedProvider *tobj.Object,
	selection CodegenSelection,
) error {
	if err := selection.Validate(); err != nil {
		return err
	}
	if selection.TargetTriple() != "linux-x64" {
		return fmt.Errorf(
			"closed Island codegen selection target %q is not linux-x64",
			selection.TargetTriple(),
		)
	}
	if selectedProvider == nil {
		return fmt.Errorf("closed Island selected full Memory provider is nil")
	}
	if selectedProvider.CodegenCacheVariant != selection.CacheDiscriminator() {
		return fmt.Errorf(
			"closed Island selected full Memory provider codegen variant differs from effective selection",
		)
	}
	canonicalProvider, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject("linux-x64")
	if err != nil {
		return err
	}
	// The compiler attaches the effective target-feature selection after the
	// closed provider constructor returns. No other constructor field changes.
	canonicalProvider.CodegenCacheVariant = selection.CacheDiscriminator()
	canonicalWire, err := tobj.MarshalObject(canonicalProvider)
	if err != nil {
		return err
	}
	selectedWire, err := tobj.MarshalObject(selectedProvider)
	if err != nil || !bytes.Equal(selectedWire, canonicalWire) {
		return fmt.Errorf(
			"closed Island selected full Memory provider differs from canonical constructor: %v",
			err,
		)
	}
	return nil
}
