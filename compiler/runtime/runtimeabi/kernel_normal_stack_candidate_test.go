package runtimeabi

import "testing"

func TestKernelNormalStackCandidateV1Geometry(t *testing.T) {
	if KernelNormalStackCandidateExtentV1 != 270336 ||
		KernelNormalStackCandidateUsableBytesV1 != 262144 ||
		KernelNormalStackCandidateGuardBytesV1 != 8192 ||
		KernelNormalStackCandidateReactorRowV1 != 64 {
		t.Fatal("reactor normal-stack geometry changed")
	}
	lease := KernelNormalStackCandidateLeaseV1{
		MappingBase: 0x40000000, MappingExtent: KernelNormalStackCandidateExtentV1,
		UsableBase: 0x40001000, UsableBytes: KernelNormalStackCandidateUsableBytesV1,
		ActivationGeneration: 1, ShadowRow: KernelNormalStackCandidateReactorRowV1, Token: 1,
	}
	if err := ValidateKernelNormalStackCandidateLeaseV1(lease); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*KernelNormalStackCandidateLeaseV1){
		func(v *KernelNormalStackCandidateLeaseV1) { v.MappingBase++ },
		func(v *KernelNormalStackCandidateLeaseV1) { v.MappingBase = ^uint64(0) - 4095 },
		func(v *KernelNormalStackCandidateLeaseV1) { v.MappingExtent-- },
		func(v *KernelNormalStackCandidateLeaseV1) { v.UsableBase++ },
		func(v *KernelNormalStackCandidateLeaseV1) { v.UsableBytes-- },
		func(v *KernelNormalStackCandidateLeaseV1) { v.ActivationGeneration = 0 },
		func(v *KernelNormalStackCandidateLeaseV1) { v.ShadowRow = 65 },
		func(v *KernelNormalStackCandidateLeaseV1) { v.Token = 0 },
		func(v *KernelNormalStackCandidateLeaseV1) { v.ReservedZero = 1 },
	} {
		broken := lease
		mutate(&broken)
		if err := ValidateKernelNormalStackCandidateLeaseV1(broken); err == nil {
			t.Fatalf("invalid lease accepted: %+v", broken)
		}
	}
}
