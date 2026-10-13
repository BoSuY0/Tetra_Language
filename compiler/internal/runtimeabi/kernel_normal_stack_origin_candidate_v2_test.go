package runtimeabi

import "testing"

func TestKernelNormalStackOriginGenerationCandidateV2(t *testing.T) {
	seed := KernelNormalStackOriginGenerationV2{Generation: KernelNormalStackOriginGenerationSeedV2}
	if err := ValidateKernelNormalStackOriginGenerationV2(seed); err != nil {
		t.Fatal(err)
	}
	claimed := seed
	claimed.State = KernelNormalStackOriginStateClaimedV2
	claimed.Generation++
	if err := ValidateKernelNormalStackOriginGenerationV2(claimed); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*KernelNormalStackOriginGenerationV2){
		func(v *KernelNormalStackOriginGenerationV2) { v.Generation = 1 },
		func(v *KernelNormalStackOriginGenerationV2) { v.State = 0x100000000 },
		func(v *KernelNormalStackOriginGenerationV2) { v.Reserved[5] = 1 },
	} {
		bad := claimed
		mutate(&bad)
		if err := ValidateKernelNormalStackOriginGenerationV2(bad); err == nil {
			t.Fatal("altered origin state accepted")
		}
	}
}
