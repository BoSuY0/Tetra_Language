package linker

import (
	"fmt"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

// runtimeTrustNOBITSSelectionV3 is an unselected, package-private placement
// request. Production callers pass nil. The request grants no P68 permit.
type runtimeTrustNOBITSSelectionV3 struct {
	locator *tobj.Object
	ticket  *tobj.Object
}

func validateRuntimeTrustNOBITSSelectionV3(
	result *linkcore.Result,
	selection *runtimeTrustNOBITSSelectionV3,
) error {
	if result == nil {
		return fmt.Errorf("RTM1002 origin_missing: ordinary NOBITS result is absent")
	}
	if selection != nil {
		_, err := linkcore.InspectP68NOBITSOriginsV3(result, selection.locator, selection.ticket)
		return err
	}
	if len(result.BSSRelocs) != 0 {
		return fmt.Errorf(
			"RTM1010 output_layout_violation: ordinary BSS relocations require P68 NOBITS placement v3",
		)
	}
	if result.BSSSize != 0 || result.BSSAlign != 0 {
		return fmt.Errorf(
			"RTM1010 output_layout_violation: ordinary NOBITS requires P68 NOBITS placement v3",
		)
	}
	return nil
}

func placeRuntimeTrustNOBITSSelectionV3(
	result *linkcore.Result,
	linked *linkcore.RuntimeTrustLinkOutputV1,
	image *elf.Image,
	selection *runtimeTrustNOBITSSelectionV3,
) error {
	if err := validateRuntimeTrustNOBITSSelectionV3(result, selection); err != nil {
		return err
	}
	if selection == nil {
		return nil
	}
	if image == nil || image.ActorTaskNOBITSV2 != nil ||
		image.BSSSize != 0 || image.BSSAlign != 0 {
		return fmt.Errorf("RTM1010 output_layout_violation: P68 NOBITS image selection changed")
	}
	if _, err := linkcore.PlaceP68NOBITSFinalV3(
		result, linked, selection.locator, selection.ticket,
	); err != nil {
		return err
	}
	if _, err := linkcore.InspectP68NOBITSFinalV3(result, linked.Code); err != nil {
		return err
	}
	image.ActorTaskNOBITSV2 = &elf.ActorTaskNOBITSRequestV2{}
	return nil
}
