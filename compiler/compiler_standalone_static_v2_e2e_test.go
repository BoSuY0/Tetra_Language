//go:build linux && amd64 && !cgo

package compiler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

const standaloneStaticV2FiniteIslandSource = `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`

// This is the exact empty-first, six-overwrite, optimized Auto source built by
// finiteActiveOverwriteSourceV4 in the frozen native fixture.
const standaloneStaticV2FiniteChainV4Source = `enum Inner:
    case empty
    case held(island)
func step() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        value = Inner.held(core.island_new(512))
        value = Inner.held(core.island_new(768))
        value = Inner.held(core.island_new(1024))
        value = Inner.held(core.island_new(1536))
        if let inner = value:
            match inner:
            case Inner.held(owner):
                var bytes: []u8 = core.island_make_u8(owner, 1280)
                bytes[1279] = 7
                let result: Int = bytes[1279]
                return result
            case Inner.empty:
                return 1
        return 2
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 256:
        if step() != 7:
            return 3
        index = index + 1
    return 0
`

// These tests require a freshly audited V2 pair. The historical generated
// pair is not current-source evidence for the selected Auto route.
type standaloneStaticV2ClosedFixture struct {
	objects   []*Object
	origin    linkcore.ClosedIslandLinkOriginV1
	selection buildnative.CodegenSelection
	entry     string
}

func standaloneStaticV2ClosedFixtureForTest(t *testing.T) standaloneStaticV2ClosedFixture {
	return standaloneStaticV2ClosedFixtureForSourceForTest(
		t, standaloneStaticV2FiniteIslandSource, BuildOptions{Jobs: 1, Emit: EmitExe},
	)
}

func standaloneStaticV2ClosedFixtureForSourceForTest(
	t *testing.T, source string, preOpt BuildOptions,
) standaloneStaticV2ClosedFixture {
	t.Helper()
	op, err := beginCompilerOperation("compiler.native.standalone-fixture")
	if err != nil {
		t.Fatal(err)
	}
	var gateErr error
	defer func() {
		if gateErr != nil {
			t.Error(gateErr)
		}
	}()
	defer op.Finish(&gateErr)
	root := t.TempDir()
	entry := filepath.Join(root, "main.tetra")
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	world, err := loadWorldForBuild(entry, preOpt)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := captureAutoIslandClosedSourceSnapshotV2(world, preOpt)
	if err != nil {
		t.Fatal(err)
	}
	checkOpt := semanticsCheckOptionsForTarget(true, "linux-x64")
	checkOpt.CanonicalAggregateReleaseV1 = true
	checked, err := semantics.CheckWorldOpt(world, checkOpt)
	if err != nil {
		t.Fatal(err)
	}
	build := checkedBuildWorld{world: world, checked: checked,
		autoMemoryRuntimeRoute: autoMemoryRuntimeIslandClosedV2}
	opt := preOpt
	opt.MemoryRuntimeV2 = true
	target, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	backend, ok := nativeExecutableBackendForTarget(target)
	if !ok {
		t.Fatal("linux-x64 backend is absent")
	}
	selection, err := nativeCodegenSelectionForTarget(target, opt)
	if err != nil {
		t.Fatal(err)
	}
	state, err := buildMemoryStateForTarget(checked, target.Triple, opt)
	if err != nil {
		t.Fatal(err)
	}
	lowering, err := lowerMemoryStateForBuild(checked, state, target.Triple, opt, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, stats, err := planNativeModuleBuildWithCodegenSelection(
		world, checked, target.Triple, opt, nil, state, lowering, selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	lowering, err = compileNativeModulePlanWithCodegenSelection(
		world, checked, nativeBuildTarget{target: target, triple: target.Triple, backend: backend},
		opt, plan, stats, nil, state, lowering, selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := objectsFromModulePlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := prepareAutoIslandClosedCheckedSourceReceiptV2(
		snapshot, build, lowering, state, plan, selection, opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	sources, err := receipt.sourcePrefixForLinkV2(objects, opt)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateAutoIslandClosedSourceObjectClosureV2(
		objects, opt.IslandsDebug,
	); err != nil {
		t.Fatal(err)
	}
	objects = append([]*Object(nil), objects...)
	origin := linkcore.ClosedIslandLinkOriginV1{Sources: sources}
	native := nativeBuildTarget{
		target: target, triple: target.Triple,
		backend: backend, selection: selection,
	}
	appendSelected := func(selected []*Object, before int) {
		t.Helper()
		if len(selected) < before {
			t.Fatal("provider selection removed a retained input")
		}
		if err := finalizeCompilerGeneratedObjectsV9(selected[before:], "linux-x64", 0); err != nil {
			t.Fatal(err)
		}
		for _, object := range selected[before:] {
			if err := attestCompilerGeneratedNativeObject(native, object); err != nil {
				t.Fatal(err)
			}
			generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(object)
			if err != nil {
				t.Fatal(err)
			}
			origin.Generated = append(origin.Generated, generated)
		}
		objects = selected
	}
	beforeScalar := len(objects)
	selected, err := scalarrt.SelectProvider("linux-x64", objects)
	if err != nil {
		t.Fatal(err)
	}
	appendSelected(selected, beforeScalar)
	beforeMemory := len(objects)
	selected, err = buildruntime.SelectKernelMemrtBindingV1("linux-x64", objects, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected)-beforeMemory != 4 {
		t.Fatalf("selected Memory suffix has %d objects, want four", len(selected)-beforeMemory)
	}
	appendSelected(selected, beforeMemory)
	if err := validateAutoIslandClosedSelectedProductV2(
		objects, len(sources), opt.IslandsDebug,
	); err != nil {
		t.Fatal(err)
	}
	fresh, err := snapshot.freshWorldV2()
	if err != nil {
		t.Fatal(err)
	}
	if autoIslandStandaloneWorldEligible(
		fresh, snapshot.preOptions, true, "linux-x64",
	) {
		if err := validateAutoIslandStandaloneSelectedProduct(
			objects, beforeScalar, opt.IslandsDebug,
		); err != nil {
			t.Fatal(err)
		}
	}
	if err := linkcore.ValidateClosedIslandInputV1(objects, origin); err != nil {
		t.Fatal(err)
	}
	return standaloneStaticV2ClosedFixture{
		objects: objects, origin: origin, selection: selection, entry: entry,
	}
}

func TestStandaloneStaticV2PreWriteRefusals(t *testing.T) {
	fixture := standaloneStaticV2ClosedFixtureForTest(t)
	output := filepath.Join(t.TempDir(), "preserve-me")
	want := []byte("existing output must stay byte-identical")
	if err := os.WriteFile(output, want, 0o600); err != nil {
		t.Fatal(err)
	}
	refuse := func(objects []*Object, origin linkcore.ClosedIslandLinkOriginV1, reason string) {
		t.Helper()
		err := buildnative.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
			output, objects, "main", origin, fixture.selection,
		)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("expected pre-write %q refusal, got %v", reason, err)
		}
		got, readErr := os.ReadFile(output)
		if readErr != nil || !bytes.Equal(got, want) {
			t.Fatalf("refusal changed prior output: %v", readErr)
		}
	}
	t.Run("retained source wire", func(t *testing.T) {
		first := fixture.objects[0]
		if len(first.Code) == 0 {
			t.Fatal("source Code is absent")
		}
		first.Code[0] ^= 1
		refuse(fixture.objects, fixture.origin, "wire changed")
		first.Code[0] ^= 1
	})
	t.Run("effective selected variant", func(t *testing.T) {
		objects := append([]*Object(nil), fixture.objects...)
		provider := *objects[len(objects)-1]
		provider.CodegenCacheVariant = "wrong-selected-variant"
		objects[len(objects)-1] = &provider
		origin := fixture.origin
		origin.Generated = append([]linkcore.ClosedIslandGeneratedObjectV1(nil), origin.Generated...)
		generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(&provider)
		if err != nil {
			t.Fatal(err)
		}
		origin.Generated[len(origin.Generated)-1] = generated
		refuse(objects, origin, "variant")
	})
	t.Run("provider constructor metadata", func(t *testing.T) {
		objects := append([]*Object(nil), fixture.objects...)
		provider := *objects[len(objects)-1]
		provider.PublicAPIHash = "sha256:changed"
		objects[len(objects)-1] = &provider
		origin := fixture.origin
		origin.Generated = append([]linkcore.ClosedIslandGeneratedObjectV1(nil), origin.Generated...)
		generated, err := linkcore.CaptureClosedIslandGeneratedObjectV1(&provider)
		if err != nil {
			t.Fatal(err)
		}
		origin.Generated[len(origin.Generated)-1] = generated
		refuse(objects, origin, "canonical")
	})
	t.Run("generated input order", func(t *testing.T) {
		objects := append([]*Object(nil), fixture.objects...)
		first := len(fixture.origin.Sources)
		objects[first], objects[first+1] = objects[first+1], objects[first]
		refuse(objects, fixture.origin, "input order changed")
	})
}

func TestStandaloneStaticV2ClosedIslandWritesFrozenImageAndRuns(t *testing.T) {
	fixture := standaloneStaticV2ClosedFixtureForTest(t)
	frozen, err := linker.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		fixture.objects, "main", fixture.origin,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := frozen.BytesCopyV3()
	if len(want) == 0 {
		t.Fatal("frozen final ELF is empty")
	}
	output := filepath.Join(t.TempDir(), "closed-island-v2")
	if err := buildnative.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		output, fixture.objects, "main", fixture.origin, fixture.selection,
	); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("written ELF differs from the inspected frozen bytes: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, output)
	command.Env = []string{"PATH=/usr/bin:/bin"}
	runOutput, err := command.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("finite native Island run timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("finite native Island run failed: %v: %s", err, runOutput)
	}
}

func TestStandaloneStaticV2AutoClosedIslandSelectsFrozenWriterAndRuns(t *testing.T) {
	fixture := standaloneStaticV2ClosedFixtureForTest(t)
	frozen, err := linker.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		fixture.objects, "main", fixture.origin,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := frozen.BytesCopyV3()
	if len(want) == 0 {
		t.Fatal("frozen V2 final ELF is empty")
	}
	output := filepath.Join(t.TempDir(), "auto-closed-island-v2")
	if _, err := BuildFileWithStatsOpt(
		fixture.entry, output, "linux-x64", BuildOptions{Jobs: 1, Emit: EmitExe},
	); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("selected Auto ELF differs from independently frozen V2 bytes: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, output)
	command.Env = []string{"PATH=/usr/bin:/bin"}
	runOutput, err := command.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("selected Auto Island run timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("selected Auto Island run failed: %v: %s", err, runOutput)
	}
}

func TestStandaloneStaticV2AutoFiniteChainV4SelectsFrozenWriterAndRuns(t *testing.T) {
	const sourceSHA256 = "4937ad4fbb535b746da8bd8a4c085446e64e4e7d8adf42666d30a061611cfa58"
	if got := fmt.Sprintf(
		"%x",
		sha256.Sum256([]byte(standaloneStaticV2FiniteChainV4Source)),
	); got != sourceSHA256 {
		t.Fatalf("finite-chain fixture source changed: %s", got)
	}
	options := BuildOptions{
		Jobs: 1, Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeAuto,
		ReleaseOptimize: true,
	}
	fixture := standaloneStaticV2ClosedFixtureForSourceForTest(
		t, standaloneStaticV2FiniteChainV4Source, options,
	)
	frozen, err := linker.LinkLinuxX64RuntimeTrustClosedIslandStandaloneStaticV2(
		fixture.objects, "main", fixture.origin,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := frozen.BytesCopyV3()
	if len(want) == 0 {
		t.Fatal("frozen finite-chain ELF is empty")
	}
	output := filepath.Join(t.TempDir(), "auto-finite-chain-v4")
	if _, err := BuildFileWithStatsOpt(fixture.entry, output, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("selected finite-chain ELF differs from independently frozen bytes: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, output)
	command.Env = []string{"PATH=/usr/bin:/bin"}
	runOutput, err := command.CombinedOutput()
	if ctx.Err() != nil || err != nil || len(runOutput) != 0 {
		t.Fatalf("selected finite-chain run: context=%v process=%v output=%s", ctx.Err(), err, runOutput)
	}
}
