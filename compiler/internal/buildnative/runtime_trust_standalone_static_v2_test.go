package buildnative

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	ctarget "tetra_language/compiler/target"
)

func TestStandaloneStaticV2WriterRefusesWrongSelectedProviderBeforeWrite(t *testing.T) {
	target, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	selection, err := CodegenSelectionForTarget(target, buildapi.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	source := &tobj.Object{
		Target: "linux-x64", Module: "app.main", Code: []byte{0xc3},
		RequirementProfile: &profile,
	}
	wire, err := tobj.MarshalObject(source)
	if err != nil {
		t.Fatal(err)
	}
	retained, err := linkcore.CaptureClosedIslandSourceObjectV1(
		source.Module, source, wire, x64obj.P68InstructionInventoryV3{},
	)
	if err != nil {
		t.Fatal(err)
	}
	origin := linkcore.ClosedIslandLinkOriginV1{
		Sources: []linkcore.ClosedIslandSourceObjectV1{retained},
	}
	objects := []*tobj.Object{source}
	for _, constructor := range []func() (*tobj.Object, error){
		memrt.BuildLinuxX64IslandConsumerObject,
		memrt.BuildLinuxX64IslandBackingObject,
		memrt.BuildLinuxX64IslandBootstrapObject,
	} {
		object, err := constructor()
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
	provider, err := buildruntime.BuildEmbeddedMemoryRuntimeV2FullObject("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	provider.CodegenCacheVariant = "wrong-selected-variant"
	generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	objects = append(objects, provider)
	origin.Generated = append(origin.Generated, generated)
	if err := linkcore.ValidateClosedIslandInputV1(objects, origin); err != nil {
		t.Fatalf("fixture did not reach the independent selected-variant check: %v", err)
	}
	output := filepath.Join(t.TempDir(), "refused")
	if err := LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		output, objects, "main", origin, selection,
	); err == nil {
		t.Fatal("wrong effective codegen variant was accepted")
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		t.Fatalf("refused writer created an output: %v", err)
	}
	provider.CodegenCacheVariant = selection.CacheDiscriminator()
	if err := LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		output, objects, "main", origin, selection,
	); err == nil {
		t.Fatal("changed provider bytes after origin capture were accepted")
	}
	provider.CodegenCacheVariant = "wrong-selected-variant"
	provider.PublicAPIHash = "sha256:changed"
	changed, err := linkcore.CaptureClosedIslandGeneratedObjectV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	origin.Generated[len(origin.Generated)-1] = changed
	if err := LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		output, objects, "main", origin, selection,
	); err == nil {
		t.Fatal("changed unrelated provider metadata was accepted")
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		t.Fatalf("refused writer created an output: %v", err)
	}
}
