package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func kernelNormalStackOriginLinkFixtureV2(t *testing.T) (
	[]*tobj.Object, KernelNormalStackOriginCandidateSourcesV2,
) {
	t.Helper()
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	service, err := memrt.BuildLinuxX64KernelNormalStackCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	provider, err := trustedunits.BuildKernelNormalStackOrdinaryProviderCandidateV2(full, service)
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := execkernel.BuildLinuxX64ObjectsV1(nil)
	if err != nil || len(kernel) != 2 {
		t.Fatalf("Kernel constructors: %v", err)
	}
	governor, err := execkernel.BuildKernelNormalStackGovernorCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	generation, err := execkernel.BuildKernelNormalStackGenerationCandidateV2()
	if err != nil {
		t.Fatal(err)
	}
	stage, err := trustedunits.BuildKernelNormalStackStageCandidateV1()
	if err != nil {
		t.Fatal(err)
	}
	origin, err := trustedunits.BuildKernelNormalStackOriginStageCandidateV2()
	if err != nil {
		t.Fatal(err)
	}
	mainProfile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	main := &tobj.Object{
		Target: "linux-x64", Module: "normal_stack_origin_inspection_main",
		RequirementProfile: &mainProfile, Code: []byte{0xc3},
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: 0, ReturnSlots: 1}},
	}
	sources := KernelNormalStackOriginCandidateSourcesV2{
		FullMemory: full, MemoryService: service, OrdinaryProvider: provider,
		KernelCore: kernel[0], KernelNativeIO: kernel[1], Governor: governor,
		Generation: generation, Stage: stage, Origin: origin,
	}
	return []*tobj.Object{main, provider, kernel[0], kernel[1], governor,
		generation, stage, origin}, sources
}

func kernelNormalStackOriginLinkV2(t *testing.T, objects []*tobj.Object) *Result {
	t.Helper()
	result, err := LinkX64ObjectsWithKernelNormalStackOriginCandidateV2(
		objects, "main", []byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestKernelNormalStackOriginCandidateV2OrdinaryPlacementAndV1Parity(t *testing.T) {
	objects, sources := kernelNormalStackOriginLinkFixtureV2(t)
	result := kernelNormalStackOriginLinkV2(t, objects)
	if err := InspectKernelNormalStackOriginCandidateV2(result, sources); err != nil {
		t.Fatalf("canonical ordinary constructor inspection: %v", err)
	}
	ordinary, err := LinkX64Objects(objects, "main", []byte{0xe8, 0, 0, 0, 0, 0xc3}, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ordinary.normalStackOriginLedgerV2 != nil || result.p68OriginLedgerV3 != nil ||
		result.runtimeTrustOrdinary != nil {
		t.Fatal("candidate capture changed ordinary or RTM authority")
	}
	a, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(ordinary)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("explicit candidate link changed ordinary V1 image or metadata")
	}
	if err := InspectKernelNormalStackOriginCandidateV2(ordinary, sources); err == nil {
		t.Fatal("ordinary V1 link unexpectedly acquired candidate origin")
	}
}

func TestKernelNormalStackOriginCandidateV2ImmutableOriginMutations(t *testing.T) {
	objects, sources := kernelNormalStackOriginLinkFixtureV2(t)
	result := kernelNormalStackOriginLinkV2(t, objects)
	checkReject := func(label string) {
		t.Helper()
		if err := InspectKernelNormalStackOriginCandidateV2(result, sources); err == nil {
			t.Fatalf("%s retained candidate origin", label)
		}
	}
	result.Text[len(result.Text)-1] ^= 1
	checkReject("final Code mutation")
	result.Text[len(result.Text)-1] ^= 1
	result.Data[len(result.Data)-1] ^= 1
	checkReject("final Data mutation")
	result.Data[len(result.Data)-1] ^= 1
	if len(result.DataRelocs) == 0 {
		t.Fatal("no deferred Data edges")
	}
	result.DataRelocs[0].TargetOff++
	checkReject("final relocation mutation")
	result.DataRelocs[0].TargetOff--
	sources.Generation.Code[0] ^= 1
	checkReject("retained constructor mutation")
	sources.Generation.Code[0] ^= 1
	replacement := *sources.Generation
	sources.Generation = &replacement
	checkReject("same-wire object rebinding")
	sources.Generation = objects[5]
	if err := InspectKernelNormalStackOriginCandidateV2(result, sources); err != nil {
		t.Fatalf("restored source changed origin: %v", err)
	}
	ledger := result.normalStackOriginLedgerV2.placement
	ledger.entries[2].placement = ledger.entries[1].placement
	ledger.sealed[2].placement = ledger.entries[2].placement
	checkReject("overlapping object placements")
}

func TestKernelNormalStackOriginCandidateV2RejectsInstrumentedRootSlot(t *testing.T) {
	objects, sources := kernelNormalStackOriginLinkFixtureV2(t)
	provider := sources.OrdinaryProvider
	start := len(provider.Code) - len(sources.MemoryService.Code)
	changed := false
	for index := range provider.Relocs {
		reloc := &provider.Relocs[index]
		if int(reloc.At) >= start && reloc.Kind == tobj.RelocDataDisp32 &&
			reloc.Name == "" && reloc.Addend == 0 {
			reloc.Name = runtimeabi.KernelNormalStackCandidateOutputSymbolV1
			changed = true
			break
		}
	}
	if !changed {
		t.Fatal("canonical root-slot relocation was absent")
	}
	result := kernelNormalStackOriginLinkV2(t, objects)
	if err := InspectKernelNormalStackOriginCandidateV2(result, sources); err == nil ||
		!strings.Contains(err.Error(), "canonical ordinary provider") {
		t.Fatalf("instrumented root slot was not rejected as noncanonical: %v", err)
	}
}

func TestKernelNormalStackOriginCandidateV2PinnedKernelConstructors(t *testing.T) {
	_, sources := kernelNormalStackOriginLinkFixtureV2(t)
	for _, item := range []struct {
		object      *tobj.Object
		wire, label string
	}{
		{sources.KernelCore, kernelNormalCoreWireV2, "core"},
		{sources.KernelNativeIO, kernelNormalNativeIOWireV2, "native IO"},
		{sources.Governor, kernelNormalGovernorWireV2, "governor"},
		{sources.Generation, kernelNormalGenerationWireV2, "generation"},
	} {
		if err := kernelNormalStackPinWireV2(item.object, item.wire, item.label); err != nil {
			t.Fatal(err)
		}
	}
	// The pin is only a constructor identity. It does not select a manifest.
}

func TestKernelNormalStackOriginCandidateV2ReplaysNamedEdges(t *testing.T) {
	objects, sources := kernelNormalStackOriginLinkFixtureV2(t)
	result := kernelNormalStackOriginLinkV2(t, objects)
	ledger := result.normalStackOriginLedgerV2
	// This helper models an in-package adversary able to replace the snapshot.
	// External callers cannot update private ledger fields. Replay must still
	// reject a self-consistent image snapshot with a wrong named edge.
	reseal := func() {
		t.Helper()
		wire, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		ledger.finalWire = append([]byte(nil), wire...)
		ledger.finalSHA = sha256.Sum256(wire)
	}
	call := sources.Origin.Relocs[0]
	if call.Kind != tobj.RelocCallRel32 {
		t.Fatal("origin call inventory changed")
	}
	originPlace, err := ledger.placement.placementForV3(sources.Origin)
	if err != nil {
		t.Fatal(err)
	}
	at := originPlace.codeBase + int(call.At)
	originalCall := append([]byte(nil), result.Text[at:at+4]...)
	governorAt := result.Symbols[runtimeabi.KernelNormalStackCandidateGovernorReserveSymbolV1]
	binary.LittleEndian.PutUint32(result.Text[at:at+4], uint32(int32(governorAt-(at+4))))
	reseal()
	if err := InspectKernelNormalStackOriginCandidateV2(result, sources); err == nil ||
		!strings.Contains(err.Error(), "CALL") {
		t.Fatalf("retargeted E8 survived replay: %v", err)
	}
	copy(result.Text[at:at+4], originalCall)
	reseal()
	if err := InspectKernelNormalStackOriginCandidateV2(result, sources); err != nil {
		t.Fatalf("restored CALL rejected: %v", err)
	}
	generationPlace, err := ledger.placement.placementForV3(sources.Generation)
	if err != nil {
		t.Fatal(err)
	}
	dataAt := generationPlace.codeBase + int(sources.Generation.Relocs[0].At)
	found := false
	for index := range result.DataRelocs {
		if result.DataRelocs[index].At != dataAt {
			continue
		}
		original := result.DataRelocs[index].TargetOff
		result.DataRelocs[index].TargetOff = original + 8
		reseal()
		if err := InspectKernelNormalStackOriginCandidateV2(result, sources); err == nil ||
			!strings.Contains(err.Error(), "Data") {
			t.Fatalf("retargeted Data LEA survived replay: %v", err)
		}
		result.DataRelocs[index].TargetOff = original
		reseal()
		found = true
		break
	}
	if !found {
		t.Fatal("generation Data LEA was not linked")
	}
}
