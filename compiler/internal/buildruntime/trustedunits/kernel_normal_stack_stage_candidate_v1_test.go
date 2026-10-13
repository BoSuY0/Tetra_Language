package trustedunits

import (
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelNormalStackStageCandidateV1ClosedEdges(t *testing.T) {
	obj, err := BuildKernelNormalStackStageCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1: 1,
		runtimeabi.KernelNormalStackCandidateGovernorReleaseSymbolV1: 2,
		runtimeabi.KernelNormalStackCandidateCreateSymbolV1:          1,
		runtimeabi.KernelNormalStackCandidateAbortSymbolV1:           1,
		runtimeabi.KernelNormalStackCandidateOutputSymbolV1:          2,
	}
	if obj.BSSBytes != 0 || len(obj.Data) != 0 || len(obj.Symbols) != 2 || len(obj.Relocs) != 7 {
		t.Fatalf(
			"unselected stage shape: symbols=%d edges=%d data=%d bss=%d",
			len(obj.Symbols),
			len(obj.Relocs),
			len(obj.Data),
			obj.BSSBytes,
		)
	}
	for _, r := range obj.Relocs {
		if want[r.Name] == 0 || r.Addend != 0 {
			t.Fatalf("unexpected stage edge: %+v", r)
		}
		if r.Name == runtimeabi.KernelNormalStackCandidateOutputSymbolV1 {
			if r.Kind != tobj.RelocDataDisp32 {
				t.Fatalf("output edge is not Data: %+v", r)
			}
		} else if r.Kind != tobj.RelocCallRel32 || r.At == 0 || obj.Code[r.At-1] != 0xe8 {
			t.Fatalf("call edge is not E8: %+v", r)
		}
		want[r.Name]--
	}
	for name, count := range want {
		if count != 0 {
			t.Fatalf("missing %s edges: %d", name, count)
		}
	}
	if err := ValidateKernelNormalStackStageCandidateV1(obj); err != nil {
		t.Fatal(err)
	}
	broken := *obj
	broken.Code = append([]byte(nil), obj.Code...)
	broken.Code[0] ^= 1
	if err := ValidateKernelNormalStackStageCandidateV1(&broken); err == nil {
		t.Fatal("mutated stage accepted")
	}
}
