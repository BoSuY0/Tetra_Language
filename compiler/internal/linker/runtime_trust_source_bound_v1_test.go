package linker

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func closedIslandLinkFixtureV1(t *testing.T) ([]*tobj.Object, linkcore.ClosedIslandLinkOriginV1) {
	t.Helper()
	emit := func(e *x64.Emitter, _ ir.IRFunc, _ *[][]byte,
		_ *[]x64obj.LeaPatch, calls *[]x64obj.CallPatch,
		_ *[]x64obj.ImportPatch, _ x64.CodegenOptions) error {
		e.Emit(0xe8, 0, 0, 0, 0, 0xc3)
		*calls = append(*calls, x64obj.CallPatch{
			At: 1, Name: runtimeabi.MemoryRuntimeIslandNewV2Symbol,
			Kind: x64obj.PatchCallRel32,
		})
		return nil
	}
	source, witness, err := x64obj.BuildObjectWithDataPrefixAndCodeWitnessV3(
		[]ir.IRFunc{{Name: "main"}}, nil, emit, x64.CodegenOptions{}, x64obj.Options{},
	)
	if err != nil {
		t.Fatal(err)
	}
	instruction, err := witness.InspectInstructionSitesV3(source)
	if err != nil {
		t.Fatal(err)
	}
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
	sourceWire, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	sourceOrigin, err := linkcore.CaptureClosedIslandSourceObjectV1(
		source.Module, source, sourceWire, instruction,
	)
	if err != nil {
		t.Fatal(err)
	}
	builders := []func() (*tobj.Object, error){
		memrt.BuildLinuxX64IslandConsumerObject,
		memrt.BuildLinuxX64IslandBackingObject,
		memrt.BuildLinuxX64IslandBootstrapObject,
		memrt.BuildLinuxX64V2FullObject,
	}
	objects := []*tobj.Object{source}
	origin := linkcore.ClosedIslandLinkOriginV1{
		Sources: []linkcore.ClosedIslandSourceObjectV1{sourceOrigin},
	}
	for _, build := range builders {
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
	return objects, origin
}

func TestClosedIslandRuntimeTrustLinkPreservesLegacyAndBindsSourceV1(t *testing.T) {
	objects, origin := closedIslandLinkFixtureV1(t)
	baseline, err := LinkLinuxX64RuntimeTrustV1(objects, "main", runtimeobjecttrust.ProfileStandalone)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := LinkLinuxX64RuntimeTrustClosedIslandV1(objects, "main", origin)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bound.Code, baseline.Code) ||
		!bytes.Equal(bound.RData, baseline.RData) ||
		!bytes.Equal(bound.Data, baseline.Data) ||
		bound.EntryOffset != baseline.EntryOffset ||
		bound.LifecycleV1 != baseline.LifecycleV1 ||
		bound.Lifecycle.ManifestDigest != baseline.Lifecycle.ManifestDigest ||
		bound.Lifecycle.CapabilityUnionDigest != baseline.Lifecycle.CapabilityUnionDigest {
		t.Fatal("source-bound observer changed the ordinary RTM-V1 image")
	}
	wrong := append([]*tobj.Object(nil), objects...)
	wrong[0], wrong[1] = wrong[1], wrong[0]
	if _, err := LinkLinuxX64RuntimeTrustClosedIslandV1(wrong, "main", origin); err == nil {
		t.Fatal("reordered source and generated input linked")
	}
}
