package buildruntime

import (
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
)

func TestRuntimeTrustedKernelNormalStackProviderCandidateV2Unselected(t *testing.T) {
	unit, err := BuildRuntimeTrustedKernelNormalStackProviderCandidateV2()
	if err != nil {
		t.Fatal(err)
	}
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	service, err := memrt.BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := trustedunits.ValidateRuntimeTrustedKernelNormalStackProviderCandidateV2(
		unit,
		full,
		service,
	); err != nil {
		t.Fatal(err)
	}
	if unit.GeneratorVersion != 4 || unit.Object == nil || unit.Object.BSSBytes != 0 {
		t.Fatal("normal-stack provider changed identity or exported fragment BSS")
	}
}
