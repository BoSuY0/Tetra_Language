package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	ctarget "tetra_language/compiler/target"
)

type p68SourceFixtureV3 struct {
	build     checkedBuildWorld
	state     *memorypipeline.State
	lowering  *lower.ProgramResult
	plan      moduleBuildPlan
	selection buildnative.CodegenSelection
	opt       BuildOptions
}

func p68SourceFixtureForTestV3(t *testing.T) p68SourceFixtureV3 {
	t.Helper()
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{
		"app/main.t4": "module app.main\nfun main(): i32 {\n  return 42\n}\n",
	})
	entry := filepath.Join(root, filepath.FromSlash("app/main.t4"))
	opt := BuildOptions{Jobs: 1, Emit: EmitExe,
		MemoryRuntimeV2: true, MemoryRuntimePolicy: MemoryRuntimeV2}
	fixture, _ := p68SourceFixtureAtEntryForTestV3(t, entry, opt)
	return fixture
}

func p68SourceFixtureAtEntryForTestV3(
	t *testing.T, entry string, opt BuildOptions,
) (p68SourceFixtureV3, *BuildStats) {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.p68-source-fixture")
	defer op.Finish(gateErr)
	build, err := loadCheckedBuildWorld(entry, opt, true, "linux-x64")
	if err != nil {
		t.Fatalf("load checked world: %v", err)
	}
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		t.Fatal("missing native backend")
	}
	selection, err := nativeCodegenSelectionForTarget(tgt, opt)
	if err != nil {
		t.Fatal(err)
	}
	state := mustIntelCacheVariantMemoryState(t, build, tgt.Triple)
	plan, stats, err := planNativeModuleBuildWithCodegenSelection(
		build.world, build.checked, tgt.Triple, opt, nil, state, nil, selection,
	)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	lowering, err := compileNativeModulePlanWithCodegenSelection(
		build.world, build.checked,
		nativeBuildTarget{target: tgt, triple: tgt.Triple, backend: backend},
		opt, plan, stats, nil, state, nil, selection,
	)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return p68SourceFixtureV3{build, state, lowering, plan, selection, opt}, stats
}

func (fixture p68SourceFixtureV3) prepareV3(t *testing.T) *p68CheckedSourceWitnessV3 {
	t.Helper()
	witness, err := prepareP68CheckedSourceWitnessV3(
		fixture.build.world, fixture.build.checked, fixture.lowering,
		fixture.state, fixture.plan, fixture.selection, fixture.opt, nil,
	)
	if err != nil {
		t.Fatalf("prepare checked source: %v", err)
	}
	return witness
}

func (fixture p68SourceFixtureV3) verifyV3(w *p68CheckedSourceWitnessV3) error {
	return w.verifyRetainedV3(
		fixture.build.world, fixture.build.checked, fixture.lowering,
		fixture.state, fixture.plan, fixture.selection, fixture.opt, nil,
	)
}

func TestP68CheckedSourceWitnessReemitsCompiledAndCachedModuleV3(t *testing.T) {
	t.Parallel()
	fixture := p68SourceFixtureForTestV3(t)
	witness := fixture.prepareV3(t)
	if err := fixture.verifyV3(witness); err != nil {
		t.Fatalf("verify compiled module: %v", err)
	}
	if len(witness.modules) != 1 ||
		len(witness.modules["app.main"].emission.FunctionExtentsV3()) == 0 {
		t.Fatalf("missing emitted function extent: %#v", witness.modules)
	}
	// A cache-only plan never invokes ordinary module codegen. The private
	// handoff must still re-emit it from checked/lowered source.
	cachedState := mustIntelCacheVariantMemoryState(t, fixture.build, "linux-x64")
	cachedLowering, err := lowerMemoryStateForBuild(
		fixture.build.checked, cachedState, "linux-x64", fixture.opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	cachedPlan, stats, err := planNativeModuleBuildWithCodegenSelection(
		fixture.build.world, fixture.build.checked, "linux-x64", fixture.opt,
		nil, cachedState, cachedLowering, fixture.selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(cachedPlan.ToCompile) != 0 || len(stats.CacheHits) != 1 {
		t.Fatalf("not a cache-only plan: jobs=%#v hits=%#v", cachedPlan.ToCompile, stats.CacheHits)
	}
	cached := fixture
	cached.state, cached.lowering, cached.plan = cachedState, cachedLowering, cachedPlan
	if err := cached.verifyV3(cached.prepareV3(t)); err != nil {
		t.Fatalf("verify cached module: %v", err)
	}
}

func TestP68CheckedSourceWitnessMixedCompiledCachedDAGV3(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "app", "main.tetra")
	writeTestFiles(t, root, map[string]string{
		"engine/render.tetra": "module engine.render\nfunc value() -> Int:\n    return 41\n",
		"app/main.tetra": "module app.main\nimport engine.render as render\n" +
			"func main() -> Int:\n    return render.value() + 1\n",
	})
	opt := BuildOptions{Jobs: 1, Emit: EmitExe,
		MemoryRuntimeV2: true, MemoryRuntimePolicy: MemoryRuntimeV2}
	cold, coldStats := p68SourceFixtureAtEntryForTestV3(t, entry, opt)
	if len(cold.plan.ToCompile) != 2 || len(coldStats.CacheHits) != 0 {
		t.Fatalf("cold DAG was not fully compiled: jobs=%#v hits=%#v",
			cold.plan.ToCompile, coldStats.CacheHits)
	}
	if err := cold.verifyV3(cold.prepareV3(t)); err != nil {
		t.Fatalf("cold DAG: %v", err)
	}
	writeTestFiles(t, root, map[string]string{
		"app/main.tetra": "module app.main\nimport engine.render as render\n" +
			"func main() -> Int:\n    return render.value() + 2\n",
	})
	mixed, stats := p68SourceFixtureAtEntryForTestV3(t, entry, opt)
	if len(mixed.plan.Modules) != 2 || len(mixed.plan.ToCompile) != 1 ||
		mixed.plan.ToCompile[0].Module != "app.main" ||
		len(stats.CacheHits) != 1 || stats.CacheHits[0] != "engine.render" {
		t.Fatalf("not a compiled/cache mixed DAG: modules=%#v jobs=%#v hits=%#v",
			mixed.plan.Modules, mixed.plan.ToCompile, stats.CacheHits)
	}
	witness := mixed.prepareV3(t)
	if len(witness.modules) != 2 ||
		witness.modules["app.main"].object != mixed.plan.ObjectsByModule["app.main"] ||
		witness.modules["engine.render"].object != mixed.plan.ObjectsByModule["engine.render"] {
		t.Fatal("mixed DAG did not retain both exact module objects")
	}
	if err := mixed.verifyV3(witness); err != nil {
		t.Fatalf("mixed DAG: %v", err)
	}
	// Recheck the same witness after each mutation, restoring the exact input.
	dependencyHash := mixed.plan.ObjectsByModule["app.main"].WorldSigHash
	mixed.plan.ObjectsByModule["app.main"].WorldSigHash[0] ^= 1
	if err := mixed.verifyV3(witness); err == nil {
		t.Fatal("changed imported dependency metadata passed")
	}
	mixed.plan.ObjectsByModule["app.main"].WorldSigHash = dependencyHash

	dependencyObject := mixed.plan.ObjectsByModule["engine.render"]
	delete(mixed.plan.ObjectsByModule, "engine.render")
	if err := mixed.verifyV3(witness); err == nil {
		t.Fatal("omitted cache-only dependency object passed")
	}
	mixed.plan.ObjectsByModule["engine.render"] = dependencyObject

	mixed.plan.Modules[0], mixed.plan.Modules[1] =
		mixed.plan.Modules[1], mixed.plan.Modules[0]
	if err := mixed.verifyV3(witness); err == nil {
		t.Fatal("reordered source module DAG passed")
	}
}

func TestP68CheckedSourceWitnessRejectsRetainedMutationV3(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		mutate func(*p68SourceFixtureV3)
	}{
		{"code", func(f *p68SourceFixtureV3) {
			f.plan.ObjectsByModule["app.main"].Code[0] ^= 1
		}},
		{"metadata", func(f *p68SourceFixtureV3) {
			f.plan.ObjectsByModule["app.main"].PublicAPIHash = "changed"
		}},
		{"object alias", func(f *p68SourceFixtureV3) {
			copy := *f.plan.ObjectsByModule["app.main"]
			f.plan.ObjectsByModule["app.main"] = &copy
		}},
		{"source", func(f *p68SourceFixtureV3) {
			f.build.world.ByModule["app.main"].Src = append(
				f.build.world.ByModule["app.main"].Src, []byte("\n// changed\n")...,
			)
		}},
		{"option", func(f *p68SourceFixtureV3) { f.opt.DebugInfo = true }},
		{"module set", func(f *p68SourceFixtureV3) {
			f.plan.Modules = append(f.plan.Modules, "forged.module")
		}},
		{"world interface metadata", func(f *p68SourceFixtureV3) {
			f.build.world.InterfaceHashes["forged.module"] = "changed"
		}},
		{"foreign compile job", func(f *p68SourceFixtureV3) {
			f.plan.ToCompile = append(f.plan.ToCompile,
				moduleBuildJob{Module: "forged.module"})
		}},
		{"plan digest", func(f *p68SourceFixtureV3) {
			f.plan.MemoryPlanDigests["app.main"] = "changed"
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fixture := p68SourceFixtureForTestV3(t)
			witness := fixture.prepareV3(t)
			test.mutate(&fixture)
			if err := fixture.verifyV3(witness); err == nil {
				t.Fatal("changed retained source or object passed")
			}
		})
	}
}

func TestP68CheckedSourceWitnessRefusesForeignAndLegacyInputsV3(t *testing.T) {
	t.Parallel()
	fixture := p68SourceFixtureForTestV3(t)
	if _, err := prepareP68CheckedSourceWitnessV3(
		fixture.build.world, fixture.build.checked, fixture.lowering,
		fixture.state, fixture.plan, fixture.selection, fixture.opt,
		[]linkedObject{{path: "foreign"}},
	); err == nil || !strings.Contains(err.Error(), "external source") {
		t.Fatalf("foreign object error = %v", err)
	}
	fixture.opt.MemoryRuntimeV2 = false
	fixture.opt.MemoryRuntimePolicy = MemoryRuntimeLegacy
	if _, err := prepareP68CheckedSourceWitnessV3(
		fixture.build.world, fixture.build.checked, fixture.lowering,
		fixture.state, fixture.plan, fixture.selection, fixture.opt, nil,
	); err == nil || !strings.Contains(err.Error(), "V2 executable") {
		t.Fatalf("legacy input error = %v", err)
	}
	// The helper is not connected to BuildFile. The ordinary explicit legacy
	// route still produces an executable without a witness or P68 selection.
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{
		"main.t4": "fun main(): i32 {\n  return 42\n}\n",
	})
	output := filepath.Join(root, "legacy.out")
	_, err := BuildFileWithStatsOpt(
		filepath.Join(root, "main.t4"), output, "linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimePolicy: MemoryRuntimeLegacy},
	)
	if err != nil {
		t.Fatalf("legacy build: %v", err)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("legacy executable: %v", err)
	}
}
