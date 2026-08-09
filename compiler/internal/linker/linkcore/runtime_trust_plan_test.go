package linkcore

import (
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeObjectManifestV1PlanAuthenticatesAndPatchesBothRoles(t *testing.T) {
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone)
	if err != nil {
		t.Fatalf("PrepareRuntimeTrustPlanV1: %v", err)
	}
	roots, err := plan.RequirementRootsV1()
	if err != nil {
		t.Fatalf("RequirementRootsV1: %v", err)
	}
	if len(roots) != 2 {
		t.Fatalf("requirement roots = %d, want 2", len(roots))
	}

	profile := make([]byte, 256)
	configuration := make([]byte, 512)
	layout, err := plan.SectionLayoutV1(19, 37, 11, profile, configuration)
	if err != nil {
		t.Fatalf("SectionLayoutV1: %v", err)
	}
	if layout.ProviderCodeOffset%16 != 0 || layout.CoordinatorCodeOffset%16 != 0 ||
		layout.ProfileRDataOffset%64 != 0 || layout.ConfigurationRDataOffset%64 != 0 {
		t.Fatalf("runtime trust layout is not canonically aligned: %+v", layout)
	}

	linked, err := plan.LinkV1(RuntimeTrustLinkInputV1{
		Code: []byte("ordinary-code-bytes"), RData: make([]byte, 37), Data: make([]byte, 11),
		ProfileBytes: profile, ConfigurationBytes: configuration,
		CodeVAddr: 0x4000_1000, RDataVAddr: 0x4000_4000,
		ControlVAddr: 0x4000_8000, EvidenceVAddr: 0x4000_9000,
		PlanVAddr:             0x4000_a000,
		CapabilityUnionDigest: sha256.Sum256([]byte("union")),
	})
	if err != nil {
		t.Fatalf("LinkV1: %v", err)
	}
	if len(linked.SelectedEntries) != 2 || len(linked.InjectionSites) == 0 {
		t.Fatalf("linked trust facts are incomplete: entries=%d sites=%d", len(linked.SelectedEntries), len(linked.InjectionSites))
	}
	if linked.SelectedEntries[0].Role != runtimeobjecttrust.RoleMemrtProvider ||
		linked.SelectedEntries[1].Role != runtimeobjecttrust.RoleLifecycleCoordinator {
		t.Fatalf("selected role order = %d,%d, want provider,coordinator", linked.SelectedEntries[0].Role, linked.SelectedEntries[1].Role)
	}
	for _, selected := range linked.SelectedEntries {
		if !selected.PermitConsumed || !selected.PlacementConsumed {
			t.Fatalf("entry %d did not consume its exact origin and placement", selected.EntryIndex)
		}
	}
	for _, site := range linked.InjectionSites {
		if site.FinalTargetLinkVAddr != site.DecodedTargetLinkVAddr {
			t.Fatalf("site %d target decode mismatch", site.SiteOrdinal)
		}
	}
	if _, err := plan.LinkV1(RuntimeTrustLinkInputV1{}); err == nil {
		t.Fatal("reused runtime trust plan was accepted")
	}
}
