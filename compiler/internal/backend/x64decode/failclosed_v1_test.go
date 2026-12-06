package x64decode_test

// This test binary deliberately registers no decoder. Every verifier that
// needs x86-64 instruction facts must refuse its input with the registry
// error instead of skipping the decode or accepting by default.

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func requireNoDecoderRefusalV1(t *testing.T, name string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s accepted its input without a registered decoder", name)
	}
	if !strings.Contains(err.Error(), x64decode.ErrNoDecoder.Error()) {
		t.Fatalf("%s refused for another reason: %v", name, err)
	}
}

// closedIslandReturnFixtureV1 is a closed Island input whose source Code is a
// single RET. It has no source relocation, so the final observation reaches
// its instruction decode directly. Its instruction inventory is empty because
// capturing a real one needs the decoder as well.
//
// The returned error is the Code witness instruction inventory of the source
// object, taken before the object is given its module identity.
func closedIslandReturnFixtureV1(
	t *testing.T,
) ([]*tobj.Object, linkcore.ClosedIslandLinkOriginV1, error) {
	t.Helper()
	emit := func(e *x64.Emitter, _ ir.IRFunc, _ *[][]byte,
		_ *[]x64obj.LeaPatch, _ *[]x64obj.CallPatch,
		_ *[]x64obj.ImportPatch, _ x64.CodegenOptions) error {
		e.Emit(0xc3)
		return nil
	}
	source, witness, err := x64obj.BuildObjectWithDataPrefixAndCodeWitnessV3(
		[]ir.IRFunc{{Name: "main"}}, nil, emit, x64.CodegenOptions{}, x64obj.Options{},
	)
	if err != nil {
		t.Fatal(err)
	}
	_, inventoryErr := witness.InspectInstructionSitesV3(source)
	for index := range source.Symbols {
		if source.Symbols[index].Name == "main" {
			source.Symbols[index].HasSignature = true
			source.Symbols[index].ReturnSlots = 1
		}
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerIslandV1|
			tobj.ObjectRequirementIslandBackingV1)
	if err != nil {
		t.Fatal(err)
	}
	source.Module, source.Target, source.RequirementProfile = "app.main", "linux-x64", &profile
	wire, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	sourceOrigin, err := linkcore.CaptureClosedIslandSourceObjectV1(
		source.Module, source, wire, x64obj.P68InstructionInventoryV3{},
	)
	if err != nil {
		t.Fatal(err)
	}
	objects := []*tobj.Object{source}
	origin := linkcore.ClosedIslandLinkOriginV1{
		Sources: []linkcore.ClosedIslandSourceObjectV1{sourceOrigin},
	}
	for _, build := range []func() (*tobj.Object, error){
		memrt.BuildLinuxX64IslandConsumerObject,
		memrt.BuildLinuxX64IslandBackingObject,
		memrt.BuildLinuxX64IslandBootstrapObject,
		memrt.BuildLinuxX64V2FullObject,
	} {
		object, err := build()
		if err != nil {
			t.Fatal(err)
		}
		generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(object)
		if err != nil {
			t.Fatal(err)
		}
		objects = append(objects, object)
		origin.Generated = append(origin.Generated, generated)
	}
	return objects, origin, inventoryErr
}

func TestInstructionVerifiersRefuseWithoutRegisteredDecoderV1(t *testing.T) {
	if x64decode.Registered() {
		t.Fatal("this test binary must not register a decoder")
	}
	if _, err := x64decode.Decode([]byte{0xc3}); err != x64decode.ErrNoDecoder {
		t.Fatalf("Decode error = %v, want ErrNoDecoder", err)
	}
	objects, origin, err := closedIslandReturnFixtureV1(t)
	requireNoDecoderRefusalV1(t, "P68 Code witness instruction inventory", err)

	_, err = linker.LinkLinuxX64RuntimeTrustClosedIslandV1(objects, "main", origin)
	requireNoDecoderRefusalV1(t, "closed Island final source observation", err)

	_, err = linker.LinkLinuxX64RuntimeTrustClosedIslandFrozenV3(objects, "main", origin)
	requireNoDecoderRefusalV1(t, "closed Island final RX observation", err)

	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	_, err = trustedunits.BuildRuntimeTrustedUnitsStandaloneStaticV2(provider)
	requireNoDecoderRefusalV1(t, "standalone static V2 provider replay", err)

	kernelNoDecoderRefusal := "kernel static candidate V7: source instruction at 51079 changed: " +
		x64decode.ErrNoDecoder.Error()
	_, err = trustedunits.BuildRuntimeTrustedUnitsKernelStaticCandidateV7(provider)
	requireNoDecoderRefusalV1(t, "kernel static candidate V7 provider replay", err)
	if err.Error() != kernelNoDecoderRefusal {
		t.Fatalf("kernel static candidate V7 refusal = %v, want %s", err, kernelNoDecoderRefusal)
	}

	_, err = trustedunits.BuildRuntimeTrustedKernelNormalStackStaticCandidateV8(provider, nil)
	requireNoDecoderRefusalV1(t, "kernel normal-stack candidate V8 provider replay", err)
	if err.Error() != kernelNoDecoderRefusal {
		t.Fatalf("kernel normal-stack candidate V8 refusal = %v, want %s", err, kernelNoDecoderRefusal)
	}

	// The standalone static plan first authenticates the embedded bundle and
	// this binary's build settings. When that succeeds, the provider replay is
	// the next step and must refuse for want of a decoder.
	_, err = linkcore.PrepareRuntimeTrustPlanStandaloneStaticV2(provider)
	_, bundleErr := runtimeobjecttrust.EmbeddedLinuxX64StandaloneStaticBundleV2()
	if bundleErr == nil {
		requireNoDecoderRefusalV1(t, "standalone static V2 link plan", err)
	} else if err == nil {
		t.Fatal("standalone static V2 link plan accepted an unauthenticated bundle")
	} else {
		t.Logf("standalone static V2 bundle is unavailable here: %v", bundleErr)
	}
}
