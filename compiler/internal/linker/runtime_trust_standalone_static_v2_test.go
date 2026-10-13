package linker

import (
	"testing"

	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestStandaloneStaticV2LinkerRequiresClosedFrozenRoute(t *testing.T) {
	if _, err := linkLinuxX64RuntimeTrustWithRootChoiceV2(
		nil, "main", runtimeobjecttrust.ProfileStandalone,
		nil, nil, runtimeTrustStandaloneStaticV2,
	); err == nil {
		t.Fatal("V2 root accepted an absent closed origin and frozen sink")
	}
	if _, err := linkLinuxX64RuntimeTrustWithRootChoiceV2(
		nil, "main", runtimeobjecttrust.ProfileKernelCombined,
		&linkcore.ClosedIslandLinkOriginV1{}, nil, runtimeTrustStandaloneStaticV2,
	); err == nil {
		t.Fatal("V2 root accepted KernelCombined")
	}
	if _, err := linkLinuxX64RuntimeTrustWithRootChoiceV2(
		nil, "main", runtimeobjecttrust.ProfileStandalone,
		nil, nil, runtimeTrustRootChoiceV2(255),
	); err == nil {
		t.Fatal("unknown root choice was accepted")
	}
	objects, origin := closedIslandLinkFixtureV1(t)
	objects[len(objects)-1].Code[0] ^= 1
	if _, err := LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		objects,
		"main",
		origin,
	); err == nil {
		t.Fatal("changed selected provider passed the retained input check")
	}
}
