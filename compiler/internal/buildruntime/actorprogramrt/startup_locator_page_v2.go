package actorprogramrt

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/format/tobj"
)

// StartupLocatorPageModuleV2 identifies the dedicated P68 locator NOBITS
// source. It is distinct from the Memory V1 plan and the six-role provider.
const StartupLocatorPageModuleV2 = "__tetra_actor_task_p68_locator_page_v2"

const StartupLocatorPageBytesV2 = actorprogram.RuntimeLocatorPageBytesV2

// BuildLinuxX64StartupLocatorPageObjectV2 constructs only locator storage.
// The object has no Code, symbols or relocations. In particular, it cannot
// serialize a privileged capability to its own NOBITS section. The final
// STARTUP_VERIFIER owns the separate, manifest-patched Code LEA for this page.
// Exact final placement, a virgin loader mapping, unique origin, no writable
// aliases and the final ELF permissions remain linker-permit obligations.
func BuildLinuxX64StartupLocatorPageObjectV2() (*tobj.Object, error) {
	if StartupLocatorPageBytesV2 != 4096 {
		return nil, fmt.Errorf("P68 locator page: closed 4096-byte extent changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementRuntimeHandle1V1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, fmt.Errorf("P68 locator page profile: %w", err)
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             StartupLocatorPageModuleV2,
		CompilerVersion:    "tetra-p68-locator-page-v2",
		RequirementProfile: &profile,
		BSSBytes:           StartupLocatorPageBytesV2,
		BSSAlign:           4096,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("P68 locator page object: %w", err)
	}
	return object, nil
}

// ValidateLinuxX64StartupLocatorPageObjectV2 checks the complete source wire.
// Equal bytes alone cannot establish constructor provenance or final ELF
// origin. The linker must also bind this exact object to one retained NOBITS
// placement and patch the verifier's unrelocated capability site to base+0.
func ValidateLinuxX64StartupLocatorPageObjectV2(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("P68 locator page object is missing")
	}
	want, err := BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		return err
	}
	actualWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return fmt.Errorf("P68 locator page candidate: %w", err)
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(actualWire, wantWire) {
		return fmt.Errorf("P68 locator page differs from the closed constructor")
	}
	return nil
}
