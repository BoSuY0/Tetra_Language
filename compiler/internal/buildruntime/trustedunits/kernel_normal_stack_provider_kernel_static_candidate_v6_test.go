package trustedunits_test

import (
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const kernelNormalStaticV5WireSHA256V6 = "3b7bdf97ff5e19959549ea4ff59c84cec24d4f283094d5969857073" +
	"fdb7c1d89"

func kernelNormalStaticSourcesV6(t *testing.T) (*tobj.Object, *tobj.Object) {
	t.Helper()
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	service, err := memrt.BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	return full, service
}

func kernelNormalStaticWireV6(t *testing.T, object *tobj.Object) []byte {
	t.Helper()
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

func TestKernelNormalStackStaticCandidateV6ExactComposition(t *testing.T) {
	requireKernelNormalStackV6ChangedPredecessorRefusal(t)
}

func TestKernelNormalStackStaticCandidateV6ExactAppendedEdges(t *testing.T) {
	requireKernelNormalStackV6ChangedPredecessorRefusal(t)
}

func TestKernelNormalStackStaticCandidateV6RejectsMutatedSources(t *testing.T) {
	full, service := kernelNormalStaticSourcesV6(t)
	for _, mutation := range []struct {
		name  string
		apply func(*tobj.Object, *tobj.Object)
	}{
		{"full Memory Code", func(full, _ *tobj.Object) { full.Code[0] ^= 1 }},
		{"service Data", func(_, service *tobj.Object) { service.Data[0] ^= 1 }},
		{"service root edge", func(_, service *tobj.Object) {
			for index := range service.Relocs {
				if service.Relocs[index].Name == runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1 {
					service.Relocs[index].Addend = 8
					return
				}
			}
		}},
		{"service symbol", func(_, service *tobj.Object) { service.Symbols[0].Name += "_forged" }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			fullCopy, err := tobj.ParseObject(kernelNormalStaticWireV6(t, full))
			if err != nil {
				t.Fatal(err)
			}
			serviceCopy, err := tobj.ParseObject(kernelNormalStaticWireV6(t, service))
			if err != nil {
				t.Fatal(err)
			}
			mutation.apply(fullCopy, serviceCopy)
			if _, err := trustedunits.BuildRuntimeTrustedKernelNormalStackStaticCandidateV6(
				fullCopy,
				serviceCopy,
			); err == nil {
				t.Fatal("mutated constructor source reached V6 composition")
			}
		})
	}
}
