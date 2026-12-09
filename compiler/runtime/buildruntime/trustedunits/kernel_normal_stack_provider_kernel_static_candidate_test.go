package trustedunits_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeabi"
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

const (
	kernelNormalStaticV7WireSHA256V8 = "f9d270f130c406be70c1be857d579906192e15f43664138dc3e0c64e5f2" +
		"eb597"
)

func TestKernelNormalStackStaticCandidateV8ExactComposition(t *testing.T) {
	full, service := kernelNormalStaticSourcesV6(t)
	fullWire, serviceWire := kernelNormalStaticWireV6(t, full), kernelNormalStaticWireV6(t, service)
	v1, err := trustedunits.BuildRuntimeTrustedUnitsV1(full)
	if err != nil {
		t.Fatal(err)
	}
	v4, err := trustedunits.BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(full, service)
	if err != nil {
		t.Fatal(err)
	}
	v7, err := trustedunits.BuildRuntimeTrustedUnitsKernelStaticCandidateV7(full)
	if err != nil {
		t.Fatal(err)
	}
	v1Wires := make([][]byte, len(v1))
	for index := range v1 {
		v1Wires[index] = kernelNormalStaticWireV6(t, v1[index].Object)
	}
	v4Wire := kernelNormalStaticWireV6(t, v4.Object)
	v7Wires := make([][]byte, len(v7))
	for index := range v7 {
		v7Wires[index] = kernelNormalStaticWireV6(t, v7[index].Object)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(v7Wires[1])); got != kernelNormalStaticV7WireSHA256V8 {
		t.Fatalf("complete corrected V7 provider pin changed: %s", got)
	}
	v8, err := trustedunits.BuildRuntimeTrustedKernelNormalStackStaticCandidateV8(full, service)
	if err != nil {
		t.Fatal(err)
	}
	v8Again, err := trustedunits.BuildRuntimeTrustedKernelNormalStackStaticCandidateV8(full, service)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(
		kernelNormalStaticWireV6(t, v8.Object),
		kernelNormalStaticWireV6(t, v8Again.Object),
	) ||
		v8.GeneratorVersion != 8 || v8.Role != v7[1].Role ||
		v8.Profile != v7[1].Profile || v8.Target != v7[1].Target {
		t.Fatal("V8 is not a deterministic distinct KernelCombined provider producer")
	}
	preCode := len(v7[1].Object.Code)
	preData := len(v7[1].Object.Data)
	if !bytes.Equal(v8.Object.Code[:preCode], v7[1].Object.Code) ||
		!bytes.Equal(v8.Object.Code[preCode:], v4.Object.Code[preCode:]) ||
		!bytes.Equal(v8.Object.Data[:preData], v7[1].Object.Data) ||
		!bytes.Equal(v8.Object.Data[preData:], v4.Object.Data[preData:]) ||
		!bytes.Equal(v8.Object.RData, v7[1].Object.RData) ||
		v8.Object.BSSBytes != v7[1].Object.BSSBytes ||
		!slices.Equal(v8.Object.Symbols, v4.Object.Symbols) ||
		!slices.Equal(v8.Object.Relocs, v4.Object.Relocs) ||
		!slices.Equal(v8.Sites, v4.Sites) ||
		!slices.Equal(v8.ClosedTargets, v4.ClosedTargets) {
		t.Fatal("corrected prefix or exact service suffix/metadata changed")
	}
	if v8.Object.Code[89] != 0xe8 ||
		int64(94)+int64(int32(binary.LittleEndian.Uint32(v8.Object.Code[90:94]))) != 235804 {
		t.Fatal("composed Kernel trim CALL did not reach the corrected target")
	}
	for index := range v1 {
		if !bytes.Equal(kernelNormalStaticWireV6(t, v1[index].Object), v1Wires[index]) ||
			!bytes.Equal(kernelNormalStaticWireV6(t, v7[index].Object), v7Wires[index]) {
			t.Fatal("V1 or V7 predecessor wire was mutated")
		}
	}
	if !bytes.Equal(kernelNormalStaticWireV6(t, v4.Object), v4Wire) ||
		!bytes.Equal(kernelNormalStaticWireV6(t, full), fullWire) ||
		!bytes.Equal(kernelNormalStaticWireV6(t, service), serviceWire) {
		t.Fatal("V4, full Memory, or normal-stack source was mutated")
	}
}

func TestKernelNormalStackStaticCandidateV8ExactAppendedEdges(t *testing.T) {
	full, service := kernelNormalStaticSourcesV6(t)
	v7, err := trustedunits.BuildRuntimeTrustedUnitsKernelStaticCandidateV7(full)
	if err != nil {
		t.Fatal(err)
	}
	v8, err := trustedunits.BuildRuntimeTrustedKernelNormalStackStaticCandidateV8(full, service)
	if err != nil {
		t.Fatal(err)
	}
	codeBase := (len(v7[1].Object.Code) + 15) &^ 15
	dataBase := (len(v7[1].Object.Data) + 63) &^ 63
	if len(v8.Object.Code) != codeBase+len(service.Code) ||
		len(v8.Object.Data) != dataBase+len(service.Data) ||
		!bytes.Equal(v8.Object.Code[codeBase:], service.Code) ||
		!bytes.Equal(v8.Object.Data[dataBase:], service.Data) {
		t.Fatal("service is not at the exact aligned Code and Data suffix")
	}
	rootName := runtimeabi.MemoryActorChildRootSlotV1Symbol
	ledgerName := fmt.Sprintf("__rtm_memrt_data_%08x", dataBase)
	outputName := fmt.Sprintf(
		"__rtm_memrt_data_%08x",
		dataBase+int(runtimeabi.KernelNormalStackCandidateLedgerBytesV1),
	)
	var rootSymbol, ledgerSymbol, outputSymbol bool
	for _, symbol := range v8.Object.Symbols {
		if symbol.Section != tobj.SymbolSectionDataV1 {
			continue
		}
		switch {
		case symbol.Offset == 0 && symbol.Name == rootName:
			rootSymbol = true
		case symbol.Offset == uint32(dataBase) && symbol.Name == ledgerName:
			ledgerSymbol = true
		case symbol.Offset == uint32(dataBase)+runtimeabi.KernelNormalStackCandidateLedgerBytesV1 &&
			symbol.Name == runtimeabi.KernelNormalStackCandidateOutputSymbolV1:
			outputSymbol = true
		}
	}
	if !rootSymbol || !ledgerSymbol || !outputSymbol ||
		rootName == ledgerName || rootName == outputName || ledgerName == outputName {
		t.Fatal("root, ledger and output Data slots are not distinct and exact")
	}
	var roots, ledgers, outputs, lifecycle int
	for _, source := range service.Relocs {
		at := uint32(codeBase) + source.At
		if source.Kind == tobj.RelocBSSDisp32 {
			lifecycle++
			found := false
			for _, site := range v8.Sites {
				if site.PatchOffset == uint64(at) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("lifecycle site %d absent", at)
			}
			continue
		}
		want := ""
		switch {
		case source.Kind == tobj.RelocDataDisp32 &&
			source.Name == runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1 &&
			source.Addend == 0:
			roots++
			want = rootName
		case source.Kind == tobj.RelocDataDisp32 && source.Name == "" && source.Addend == 0:
			ledgers++
			want = ledgerName
		case source.Kind == tobj.RelocDataDisp32 &&
			source.Name == "" &&
			source.Addend == runtimeabi.KernelNormalStackCandidateLedgerBytesV1:
			outputs++
			want = outputName
		default:
			t.Fatalf("unknown service source relocation %+v", source)
		}
		found := false
		for _, reloc := range v8.Object.Relocs {
			if reloc.At == at && reloc.Kind == source.Kind && reloc.Name == want && reloc.Addend == 0 {
				if found {
					t.Fatalf("duplicate appended relocation %d", at)
				}
				found = true
			}
		}
		if !found {
			t.Fatalf("appended relocation %d does not target %q", at, want)
		}
	}
	if roots != 2 || ledgers != 2 || outputs != 2 || lifecycle != 4 ||
		len(v8.Object.Relocs) != len(v7[1].Object.Relocs)+6 ||
		len(v8.Sites) != len(v7[1].Sites)+4 {
		t.Fatal("appended root/ledger/output/lifecycle inventory changed")
	}
}

func TestKernelNormalStackStaticCandidateV8RejectsMutatedSources(t *testing.T) {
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
			if _, err := trustedunits.BuildRuntimeTrustedKernelNormalStackStaticCandidateV8(
				fullCopy,
				serviceCopy,
			); err == nil {
				t.Fatal("mutated constructor source reached V8 composition")
			}
		})
	}
}

// The frozen V6 constructor must refuse the current predecessor without a unit.
func requireKernelNormalStackV6ChangedPredecessorRefusal(t *testing.T) {
	t.Helper()
	full, service := kernelNormalStaticSourcesV6(t)
	fullWire, serviceWire := kernelNormalStaticWireV6(t, full), kernelNormalStaticWireV6(t, service)
	unit, err := trustedunits.BuildRuntimeTrustedKernelNormalStackStaticCandidateV6(full, service)
	if err == nil ||
		err.Error() != "kernel static candidate V5: predecessor unit 0 differs from frozen V1 wire" ||
		!reflect.DeepEqual(unit, trustedunits.RuntimeTrustedUnitV1{}) {
		t.Fatalf("frozen V6 changed-predecessor refusal = %v, unit = %+v", err, unit)
	}
	if !bytes.Equal(kernelNormalStaticWireV6(t, full), fullWire) ||
		!bytes.Equal(kernelNormalStaticWireV6(t, service), serviceWire) {
		t.Fatal("frozen V6 refusal mutated a source")
	}
}
