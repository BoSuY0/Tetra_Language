package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	ctarget "tetra_language/compiler/target"
)

func autoIslandCheckedSourceFixtureV1(t *testing.T) p68SourceFixtureV3 {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.checked-source-fixture")
	defer op.Finish(gateErr)
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{
		"main.tetra": autoIslandStandaloneSource,
	})
	entry := filepath.Join(root, "main.tetra")
	preSelection := BuildOptions{Jobs: 1, Emit: EmitExe}
	build, err := loadCheckedBuildWorld(entry, preSelection, true, "linux-x64")
	if err != nil || build.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandClosedV2 {
		t.Fatalf("AutoIsland checked route = %d, error = %v",
			build.autoMemoryRuntimeRoute, err)
	}
	// Retain a private fixture for the former literal receipt. Production now
	// sends the same literal through the stronger closed-source route.
	build.autoMemoryRuntimeRoute = autoMemoryRuntimeIslandStandalone
	opt := preSelection
	opt.MemoryRuntimeV2 = true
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
	state, err := buildMemoryStateForTarget(build.checked, tgt.Triple, opt)
	if err != nil {
		t.Fatal(err)
	}
	lowering, err := lowerMemoryStateForBuild(
		build.checked, state, tgt.Triple, opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	plan, stats, err := planNativeModuleBuildWithCodegenSelection(
		build.world, build.checked, tgt.Triple, opt, nil, state, lowering, selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	lowering, err = compileNativeModulePlanWithCodegenSelection(
		build.world, build.checked,
		nativeBuildTarget{target: tgt, triple: tgt.Triple, backend: backend},
		opt, plan, stats, nil, state, lowering, selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := checkedSourceParsedWorldV1(build.world)
	if err != nil || !autoIslandStandaloneWorldEligible(parsed, preSelection, true, "linux-x64") {
		t.Fatalf("AutoIsland source reparse failed classifier: %v", err)
	}
	return p68SourceFixtureV3{build, state, lowering, plan, selection, opt}
}

func TestCheckedSourceReceiptAutoIslandRouteAndMutationV1(t *testing.T) {
	t.Parallel()
	fixture := autoIslandCheckedSourceFixtureV1(t)
	prepare := func() (*autoIslandCheckedSourceReceiptV1, error) {
		return prepareAutoIslandCheckedSourceReceiptV1(
			fixture.build, fixture.lowering, fixture.state,
			fixture.plan, fixture.selection, fixture.opt, nil,
		)
	}
	verify := func(receipt *autoIslandCheckedSourceReceiptV1) error {
		return receipt.verifyRetainedV1(
			fixture.build, fixture.lowering, fixture.state,
			fixture.plan, fixture.selection, fixture.opt, nil,
		)
	}
	receipt, err := prepare()
	if err != nil || verify(receipt) != nil {
		t.Fatalf("AutoIsland source receipt = %v, verify = %v", err, verify(receipt))
	}
	if receipt.route != checkedSourceAutoIslandV1 ||
		len(receipt.sourceModules) != 1 || len(receipt.modules) != 1 ||
		receipt.sourceModules[0].name != fixture.plan.Modules[0] ||
		receipt.sourceModules[0].objectless ||
		receipt.sourceModules[0].object != fixture.plan.ObjectsByModule[fixture.plan.Modules[0]] ||
		len(receipt.sourceModules[0].wire) == 0 {
		t.Fatalf("missing ordered exact source identity: %#v", receipt.sourceModules)
	}
	if err := receipt.checkedSourceReceiptV1.verifyRetainedV1(
		checkedSourceP68V1, fixture.build.world, fixture.build.checked,
		fixture.lowering, fixture.state, fixture.plan, fixture.selection,
		fixture.opt, nil,
	); err == nil {
		t.Fatal("AutoIsland receipt reused as a P68 receipt")
	}

	t.Run("changed retained Code", func(t *testing.T) {
		obj := fixture.plan.ObjectsByModule[fixture.plan.Modules[0]]
		original := obj.Code[0]
		obj.Code[0] ^= 1
		if err := verify(receipt); err == nil {
			t.Fatal("changed retained Code passed")
		}
		obj.Code[0] = original
	})
	t.Run("changed metadata", func(t *testing.T) {
		obj := fixture.plan.ObjectsByModule[fixture.plan.Modules[0]]
		original := obj.MemoryPlanDigest
		obj.MemoryPlanDigest = "changed"
		if err := verify(receipt); err == nil {
			t.Fatal("changed retained metadata passed")
		}
		obj.MemoryPlanDigest = original
	})
	t.Run("changed options", func(t *testing.T) {
		fixture.opt.DebugInfo = true
		if err := verify(receipt); err == nil {
			t.Fatal("changed options passed")
		}
		fixture.opt.DebugInfo = false
	})
	t.Run("wrong route", func(t *testing.T) {
		fixture.build.autoMemoryRuntimeRoute = autoMemoryRuntimeOrdinary
		if err := verify(receipt); err == nil {
			t.Fatal("changed Auto route passed")
		}
		fixture.build.autoMemoryRuntimeRoute = autoMemoryRuntimeIslandStandalone
	})
	t.Run("external source", func(t *testing.T) {
		err := receipt.verifyRetainedV1(
			fixture.build, fixture.lowering, fixture.state,
			fixture.plan, fixture.selection, fixture.opt,
			[]linkedObject{{path: "foreign"}},
		)
		if err == nil || !strings.Contains(err.Error(), "external source") {
			t.Fatalf("external source error = %v", err)
		}
	})
	if err := verify(receipt); err != nil {
		t.Fatalf("restored AutoIsland receipt: %v", err)
	}
}

func TestCheckedSourceReceiptAutoIslandReemitsCacheOnlyV1(t *testing.T) {
	t.Parallel()
	fixture := autoIslandCheckedSourceFixtureV1(t)
	state, err := buildMemoryStateForTarget(
		fixture.build.checked, "linux-x64", fixture.opt,
	)
	if err != nil {
		t.Fatal(err)
	}
	lowering, err := lowerMemoryStateForBuild(
		fixture.build.checked, state, "linux-x64", fixture.opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	plan, stats, err := planNativeModuleBuildWithCodegenSelection(
		fixture.build.world, fixture.build.checked, "linux-x64",
		fixture.opt, nil, state, lowering, fixture.selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.ToCompile) != 0 || len(stats.CacheHits) != 1 {
		t.Fatalf("not a cache-only Island source: jobs=%#v hits=%#v",
			plan.ToCompile, stats.CacheHits)
	}
	receipt, err := prepareAutoIslandCheckedSourceReceiptV1(
		fixture.build, lowering, state, plan, fixture.selection, fixture.opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(receipt.sourceModules) != 1 || receipt.sourceModules[0].compiled ||
		receipt.sourceModules[0].object != plan.ObjectsByModule[plan.Modules[0]] {
		t.Fatalf("cache-only source identity = %#v", receipt.sourceModules)
	}
	if err := receipt.verifyRetainedV1(
		fixture.build, lowering, state, plan, fixture.selection, fixture.opt, nil,
	); err != nil {
		t.Fatal(err)
	}
	plan.ToCompile = append(plan.ToCompile, moduleBuildJob{Module: plan.Modules[0]})
	if err := receipt.verifyRetainedV1(
		fixture.build, lowering, state, plan, fixture.selection, fixture.opt, nil,
	); err == nil {
		t.Fatal("changed cache-only versus compiled plan passed")
	}
}

func TestCheckedSourceReceiptOrderedCompiledCacheDAGV1(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "app", "main.tetra")
	writeTestFiles(t, root, map[string]string{
		"lib/value.tetra": "module lib.value\nfunc value() -> Int:\n    return 41\n",
		"app/main.tetra": "module app.main\nimport lib.value as value\n" +
			"func main() -> Int:\n    return value.value() + 1\n",
	})
	opt := BuildOptions{Jobs: 1, Emit: EmitExe,
		MemoryRuntimeV2: true, MemoryRuntimePolicy: MemoryRuntimeV2}
	_, _ = p68SourceFixtureAtEntryForTestV3(t, entry, opt)
	writeTestFiles(t, root, map[string]string{
		"app/main.tetra": "module app.main\nimport lib.value as value\n" +
			"func main() -> Int:\n    return value.value() + 2\n",
	})
	fixture, stats := p68SourceFixtureAtEntryForTestV3(t, entry, opt)
	if len(stats.CacheHits) != 1 || len(fixture.plan.ToCompile) != 1 {
		t.Fatalf("expected one cache hit and one compile: %#v %#v",
			stats.CacheHits, fixture.plan.ToCompile)
	}
	receipt, err := prepareP68CheckedSourceWitnessV3(
		fixture.build.world, fixture.build.checked, fixture.lowering,
		fixture.state, fixture.plan, fixture.selection, fixture.opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(receipt.sourceModules) != 2 ||
		receipt.sourceModules[0].name != fixture.plan.Modules[0] ||
		receipt.sourceModules[1].name != fixture.plan.Modules[1] ||
		!receipt.sourceModules[0].compiled || receipt.sourceModules[1].compiled {
		t.Fatalf("ordered compile/cache source set = %#v", receipt.sourceModules)
	}
	if err := fixture.verifyV3(receipt); err != nil {
		t.Fatal(err)
	}
	fixture.plan.Modules[0], fixture.plan.Modules[1] =
		fixture.plan.Modules[1], fixture.plan.Modules[0]
	if err := fixture.verifyV3(receipt); err == nil {
		t.Fatal("reordered source modules passed")
	}
}

func TestCheckedSourceReceiptRetainsObjectlessSourceV1(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "app", "main.tetra")
	writeTestFiles(t, root, map[string]string{
		"lib/empty.tetra": "module lib.empty\n",
		"app/main.tetra": "module app.main\nimport lib.empty as empty\n" +
			"func main() -> Int:\n    return 42\n",
	})
	opt := BuildOptions{Jobs: 1, Emit: EmitExe,
		MemoryRuntimeV2: true, MemoryRuntimePolicy: MemoryRuntimeV2}
	fixture, _ := p68SourceFixtureAtEntryForTestV3(t, entry, opt)
	receipt := fixture.prepareV3(t)
	if len(receipt.sourceModules) != 2 || len(receipt.modules) != 1 ||
		receipt.sourceModules[0].name != "app.main" ||
		receipt.sourceModules[1].name != "lib.empty" ||
		!receipt.sourceModules[1].objectless ||
		receipt.sourceModules[1].object != nil ||
		len(receipt.sourceModules[1].wire) != 0 {
		t.Fatalf("objectless source identity = %#v", receipt.sourceModules)
	}
	if err := fixture.verifyV3(receipt); err != nil {
		t.Fatal(err)
	}
	delete(fixture.plan.ObjectlessModules, "lib.empty")
	if err := fixture.verifyV3(receipt); err == nil {
		t.Fatal("omitted objectless module passed")
	}
}
