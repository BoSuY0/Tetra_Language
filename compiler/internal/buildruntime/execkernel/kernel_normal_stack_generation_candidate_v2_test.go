package execkernel

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelNormalStackGenerationCandidateV2ClosedWire(t *testing.T) {
	object, err := BuildKernelNormalStackGenerationCandidateV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateKernelNormalStackGenerationCandidateV2(object); err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint64(
		object.Data[8:16],
	); got != runtimeabi.KernelNormalStackOriginGenerationSeedV2 {
		t.Fatalf("seed = %#x", got)
	}
	if len(object.Relocs) != 2 || object.Relocs[0].Name != executionKernelRuntimeGlobalSymbolV1 ||
		object.Relocs[1].Name != "" {
		t.Fatalf("generation object has wrong authority edges: %+v", object.Relocs)
	}
	altered := *object
	altered.Code = append([]byte(nil), object.Code...)
	altered.Code[0] ^= 1
	if err := ValidateKernelNormalStackGenerationCandidateV2(&altered); err == nil {
		t.Fatal("altered code accepted")
	}
	altered = *object
	altered.Data = append([]byte(nil), object.Data...)
	altered.Data[15] ^= 1
	if err := ValidateKernelNormalStackGenerationCandidateV2(&altered); err == nil {
		t.Fatal("altered high generation word accepted")
	}
}
