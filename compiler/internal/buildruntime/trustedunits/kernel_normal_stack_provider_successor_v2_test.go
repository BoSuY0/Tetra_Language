package trustedunits_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

func TestKernelNormalStackProviderCandidateV2SourceHashes(t *testing.T) {
	for _, source := range []struct {
		build func() (*tobj.Object, error)
		hash  string
	}{
		{
			memrt.BuildLinuxX64V2FullObject,
			"5ba58cb4ad92618e85c6220efbccf1f4f641156f065c7fcd2110e3e3155e451a",
		},
		{
			memrt.BuildLinuxX64KernelNormalStackCandidateV1,
			"11c58a7c15629aac07ebe87dfa130c54b85b933c7371a9baa2b78262d600ab21",
		},
	} {
		object, err := source.build()
		if err != nil {
			t.Fatal(err)
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(wire)); got != source.hash {
			t.Fatalf("%s wire SHA = %s", object.Module, got)
		}
	}
}

func TestKernelNormalStackProviderCandidateV2ExactEdges(t *testing.T) {
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	service, err := memrt.BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	fullWire, _ := tobj.MarshalObject(full)
	serviceWire, _ := tobj.MarshalObject(service)
	unit, err := trustedunits.BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(full, service)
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
	ordinary, err := trustedunits.BuildKernelNormalStackOrdinaryProviderCandidateV2(full, service)
	if err != nil {
		t.Fatal(err)
	}
	if unit.GeneratorVersion != 4 || unit.Object.BSSBytes != 0 ||
		ordinary.BSSBytes != full.BSSBytes ||
		!bytes.Equal(ordinary.Code[:len(full.Code)], full.Code) ||
		!bytes.Equal(ordinary.Data[:len(full.Data)], full.Data) {
		t.Fatal("provider source prefix, BSS lifetime, or identity changed")
	}
	afterFull, _ := tobj.MarshalObject(full)
	afterService, _ := tobj.MarshalObject(service)
	if !bytes.Equal(fullWire, afterFull) || !bytes.Equal(serviceWire, afterService) {
		t.Fatal("provider constructor mutated its inputs")
	}
	bad := *service
	bad.Data = append([]byte(nil), service.Data...)
	bad.Data[0] = 1
	if _, err := trustedunits.BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(
		full,
		&bad,
	); err == nil {
		t.Fatal("mutated service source accepted")
	}
}
