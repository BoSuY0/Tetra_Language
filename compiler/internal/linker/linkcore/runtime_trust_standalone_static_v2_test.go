package linkcore

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestStandaloneStaticV2PlanRejectsMissingOrChangedProvider(t *testing.T) {
	if _, err := PrepareRuntimeTrustPlanStandaloneStaticV2(nil); err == nil {
		t.Fatal("missing full Memory provider was accepted")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	provider.Code[0] ^= 1
	_, gateErr := runtimeobjecttrust.EmbeddedLinuxX64StandaloneStaticBundleV2()
	if _, err := PrepareRuntimeTrustPlanStandaloneStaticV2(provider); err == nil {
		t.Fatal("changed full Memory constructor payload was accepted")
	} else if gateErr == nil &&
		!strings.Contains(err.Error(), "full provider constructor payload changed") {
		t.Fatalf("pinned build did not reach the changed constructor payload: %v", err)
	}
}
