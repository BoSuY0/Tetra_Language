package trustedunits

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelNormalStackOriginStageCandidateV2ClosedWire(t *testing.T) {
	object, err := BuildKernelNormalStackOriginStageCandidateV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateKernelNormalStackOriginStageCandidateV2(object); err != nil {
		t.Fatal(err)
	}
	if len(object.Relocs) != 3 ||
		object.Relocs[0].Name != runtimeabi.KernelNormalStackOriginGenerationSymbolV2 ||
		object.Relocs[1].Name != runtimeabi.KernelNormalStackCandidateStageCreateSymbolV1 ||
		object.Relocs[2].Name != runtimeabi.KernelNormalStackCandidateStageAbortSymbolV1 {
		t.Fatalf("stage has wrong call inventory: %+v", object.Relocs)
	}
	bad := *object
	bad.Code = append([]byte(nil), object.Code...)
	bad.Code[0] ^= 1
	if err := ValidateKernelNormalStackOriginStageCandidateV2(&bad); err == nil {
		t.Fatal("altered stage accepted")
	}
}
