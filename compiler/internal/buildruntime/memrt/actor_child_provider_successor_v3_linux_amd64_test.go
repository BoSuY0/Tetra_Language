//go:build linux && amd64

package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
)

func TestActorChildProviderCandidateV3OrdinaryLinkIsNotAnOriginPermit(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := BuildLinuxX64ActorChildExternalUnselectedFragmentV1()
	if err != nil {
		t.Fatal(err)
	}
	unit, err := trustedunits.BuildRuntimeTrustedActorChildProviderCandidateV3(full, fragment)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	main := actorTypedOwnerBindMainForTest(t, root, nil)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	prepareMemoryRuntimeObjectsV8ForTest(t, main, unit.Object, maintenance)
	_, err = linker.LinkLinuxX64([]*tobj.Object{main, unit.Object, maintenance}, "main")
	if err == nil ||
		!strings.Contains(
			err.Error(),
			"private memrt root relocation lacks the exact full Memory provider",
		) {
		t.Fatalf("ordinary link did not preserve exact-provider refusal: %v", err)
	}
}
