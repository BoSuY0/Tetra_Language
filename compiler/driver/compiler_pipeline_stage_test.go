package driver

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/model"
	ctarget "tetra_language/compiler/target"
	"tetra_language/compiler/tests/testkit"
)

func TestPipelineResolveNativeTargetStage(t *testing.T) {
	t.Parallel()
	native, handled, stats, err := resolveExecutableBuildTarget(
		"missing.tetra",
		"out",
		"linux-x64",
		BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatalf("resolve native target: %v", err)
	}
	if handled {
		t.Fatalf("linux-x64 executable build should continue through native pipeline")
	}
	if stats != nil {
		t.Fatalf("native resolve should not produce stats before pipeline execution")
	}
	if native.triple != "linux-x64" || native.codegen == nil {
		t.Fatalf("native target = %#v, want linux-x64 with codegen", native)
	}
	if native.target.Format != ctarget.FormatELF {
		t.Fatalf("native target format = %s, want elf", native.target.Format)
	}
	if native.backend.name != "linux-x64" || native.backend.link == nil ||
		native.backend.actorRuntime == nil {
		t.Fatalf(
			"native backend = %#v, want linux-x64 backend with linker and actor runtime",
			native.backend,
		)
	}

	for _, triple := range []string{"windows-x64", "macos-x64"} {
		tgt, err := ctarget.Parse(triple)
		if err != nil {
			t.Fatalf("parse %s: %v", triple, err)
		}
		backend, ok := nativeExecutableBackendForTarget(tgt)
		if !ok {
			t.Fatalf("missing native backend for %s", triple)
		}
		if backend.link == nil || backend.codegen == nil || backend.actorRuntime == nil {
			t.Fatalf("incomplete backend for %s: %#v", triple, backend)
		}
	}

	_, handled, _, err = resolveExecutableBuildTarget(
		"missing.tetra",
		"out.wasm",
		"wasm32-wasi",
		BuildOptions{Jobs: 1, DebugInfo: true},
	)
	if err == nil ||
		!strings.Contains(err.Error(), "target does not support debug info: wasm32-wasi") {
		t.Fatalf("wasm debug-info rejection error = %v", err)
	}
	if handled {
		t.Fatalf("capability rejection should fail before wasm build dispatch")
	}

	for _, triple := range []string{"wasm32-wasi", "wasm32-web"} {
		_, handled, stats, err = resolveExecutableBuildTarget(
			"missing.tetra",
			"out.wasm",
			triple,
			BuildOptions{Jobs: 1, Emit: EmitObject},
		)
		if err == nil || !strings.Contains(err.Error(), "supports only --emit=exe") {
			t.Fatalf("%s object emit error = %v, want build-only emit rejection", triple, err)
		}
		if !handled {
			t.Fatalf(
				"%s should be handled by build-only WASM pipeline before native emit/object dispatch",
				triple,
			)
		}
		if stats != nil {
			t.Fatalf("%s failed dispatch returned stats %#v", triple, stats)
		}
	}

	_, _, _, err = resolveExecutableBuildTarget(
		"missing.tetra",
		"out",
		"unknown-target",
		BuildOptions{Jobs: 1},
	)
	if err == nil || !strings.Contains(err.Error(), "unsupported target: unknown-target") {
		t.Fatalf("unknown target error = %v", err)
	}

	native, handled, stats, err = resolveExecutableBuildTarget(
		"missing.tetra",
		"out",
		"x32",
		BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatalf("resolve x32 executable target: %v", err)
	}
	if handled {
		t.Fatalf("x32 executable build should continue through native pipeline")
	}
	if stats != nil {
		t.Fatalf("x32 native resolve should not produce stats before pipeline execution")
	}
	if native.triple != "linux-x32" || native.codegen == nil {
		t.Fatalf("x32 native target = %#v, want linux-x32 with codegen", native)
	}
	if native.backend.name != "linux-x32" || native.backend.link == nil ||
		native.backend.actorRuntime != nil {
		t.Fatalf("x32 backend = %#v, want linker/codegen without runtime", native.backend)
	}

	native, handled, stats, err = resolveExecutableBuildTarget(
		"missing.tetra",
		"out",
		"x86",
		BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatalf("resolve x86 executable target: %v", err)
	}
	if handled {
		t.Fatalf("x86 executable build should continue through native pipeline")
	}
	if stats != nil {
		t.Fatalf("x86 native resolve should not produce stats before pipeline execution")
	}
	if native.triple != "linux-x86" || native.codegen == nil {
		t.Fatalf("x86 native target = %#v, want linux-x86 with codegen", native)
	}
	if native.backend.name != "linux-x86" || native.backend.link == nil ||
		native.backend.actorRuntime != nil {
		t.Fatalf("x86 backend = %#v, want linker/codegen without runtime", native.backend)
	}
}

func TestNativeCodegenOptionsInheritTargetWidths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		target        string
		pointerWidth  int
		nativeWidth   int
		registerWidth int
	}{
		{"linux-x64", 64, 64, 64},
		{"windows-x64", 64, 64, 64},
		{"x32", 32, 32, 64},
		{"x86", 32, 32, 32},
	} {
		tgt, err := ctarget.Parse(tc.target)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.target, err)
		}
		got := nativeCodegenOptionsForTarget(
			tgt,
			BuildOptions{IslandsDebug: true, DebugInfo: true, ReleaseOptimize: true},
		)
		if got.PointerWidthBits != tc.pointerWidth || got.NativeIntWidthBits != tc.nativeWidth ||
			got.RegisterWidthBits != tc.registerWidth {
			t.Fatalf(
				"%s codegen widths ptr=%d native=%d reg=%d, want ptr=%d native=%d reg=%d",
				tc.target,
				got.PointerWidthBits,
				got.NativeIntWidthBits,
				got.RegisterWidthBits,
				tc.pointerWidth,
				tc.nativeWidth,
				tc.registerWidth,
			)
		}
		if !got.IslandsDebug || !got.DebugInfo || !got.ReleaseOptimize {
			t.Fatalf("%s codegen flags not preserved: %#v", tc.target, got)
		}
	}
}

func TestNativeCodegenOptionsUsePortableTargetFeatureBaseline(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		target      string
		wantFeature bool
	}{
		{"linux-x64", true},
		{"windows-x64", true},
		{"macos-x64", true},
		{"x32", true},
		{"x86", false},
	} {
		tgt, err := ctarget.Parse(tc.target)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.target, err)
		}
		opt := nativeCodegenOptionsForTarget(tgt, BuildOptions{ReleaseOptimize: true})
		evidence, err := opt.TargetFeatureEvidence()
		if err != nil {
			t.Fatalf("%s TargetFeatureEvidence: %v", tc.target, err)
		}
		if evidence.Source != string(x64.TargetFeatureSourcePortableBaseline) ||
			!evidence.PortableBaselineFallback {
			t.Fatalf("%s target feature source = %#v, want portable baseline", tc.target, evidence)
		}
		hasSSE2 := containsString(evidence.Features, string(x64.TargetFeatureSSE2))
		if hasSSE2 != tc.wantFeature {
			t.Fatalf(
				"%s sse2 baseline = %v, want %v; evidence=%#v",
				tc.target,
				hasSSE2,
				tc.wantFeature,
				evidence,
			)
		}
		if evidence.ChangesSafeSemantics || evidence.EnablesTargetSpecificOptimization {
			t.Fatalf(
				"%s target feature evidence changed semantics or enabled tuning: %#v",
				tc.target,
				evidence,
			)
		}
		if opt.TargetFeatures.Source != "" || len(opt.TargetFeatures.Features) != 0 {
			t.Fatalf(
				"%s native codegen options should not get explicit target features from BuildOptions: %#v",
				tc.target,
				opt.TargetFeatures,
			)
		}
	}
}

func TestNativeX86CodegenHonorsIslandsDebugOption(t *testing.T) {
	t.Parallel()
	tgt, err := ctarget.Parse("x86")
	if err != nil {
		t.Fatalf("parse x86: %v", err)
	}
	codegen, err := nativeCodegenForTarget(tgt, BuildOptions{IslandsDebug: true})
	if err != nil {
		t.Fatalf("native codegen: %v", err)
	}
	_, err = codegen([]IRFunc{{
		Name:        "main",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 64},
			{Kind: ir.IRIslandNew},
			{Kind: ir.IRIslandFree},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}}, nil)
	if err == nil || !strings.Contains(err.Error(), "ISLANDV2001") {
		t.Fatalf("x86 debug Island codegen error = %v, want ISLANDV2001", err)
	}
}

func TestBuildTagFromOptionsIncludesLinkedObjectContentDeterministically(t *testing.T) {
	t.Parallel()
	firstHash := sha256.Sum256([]byte("first-object"))
	secondHash := sha256.Sum256([]byte("second-object"))
	changedHash := sha256.Sum256([]byte("second-object-changed"))

	base := BuildOptions{DebugInfo: true}
	firstOrder := []linkedObject{
		{path: "b.tobj", obj: &Object{Module: "dep.b"}, contentHash: secondHash},
		{path: "a.tobj", obj: &Object{Module: "dep.a"}, contentHash: firstHash},
	}
	secondOrder := []linkedObject{
		{path: "a.tobj", obj: &Object{Module: "dep.a"}, contentHash: firstHash},
		{path: "b.tobj", obj: &Object{Module: "dep.b"}, contentHash: secondHash},
	}

	got := buildTagFromOptions(base, firstOrder)
	if got == "" || !strings.Contains(got, "debug-info") || !strings.Contains(got, "link=") {
		t.Fatalf("build tag = %q, want debug/link components", got)
	}
	ownedDrop := buildTagFromOptions(BuildOptions{OwnedAllocDropLowering: true}, nil)
	if !strings.Contains(ownedDrop, "owned-alloc-drop-v1") {
		t.Fatalf("owned alloc drop build tag = %q, want owned-alloc-drop-v1", ownedDrop)
	}
	if reordered := buildTagFromOptions(base, secondOrder); reordered != got {
		t.Fatalf("linked object build tag should be order independent: %q vs %q", got, reordered)
	}

	changed := buildTagFromOptions(base, []linkedObject{
		{path: "a.tobj", obj: &Object{Module: "dep.a"}, contentHash: firstHash},
		{path: "b.tobj", obj: &Object{Module: "dep.b"}, contentHash: changedHash},
	})
	if changed == got {
		t.Fatalf("linked object build tag did not change after content hash changed: %q", got)
	}
}

func TestPipelineLoadCheckedBuildWorldRequireMainStage(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"math/core.t4": "module math.core\npub func add(a: Int, b: Int) -> Int:\n    return a + b\n",
	})
	entry := filepath.Join(tmp, filepath.FromSlash("math/core.t4"))

	build, err := loadCheckedBuildWorld(entry, BuildOptions{Jobs: 1}, false, "linux-x64")
	if err != nil {
		t.Fatalf("load checked world without main requirement: %v", err)
	}
	if build.world == nil || build.checked == nil {
		t.Fatalf("checked build world has nil fields: %#v", build)
	}
	if len(build.world.ByModule) != 1 || build.world.ByModule["math.core"] == nil {
		t.Fatalf("world modules = %#v, want math.core", build.world.ByModule)
	}

	_, err = loadCheckedBuildWorld(entry, BuildOptions{Jobs: 1}, true, "linux-x64")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "main") {
		t.Fatalf("require-main error = %v", err)
	}
}

func TestPipelineNativeModulePlanInvalidatesWhenLinkedObjectContentChanges(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"app/main.t4": "module app.main\nfun main(): i32 {\n  return 42\n}\n",
	})
	entry := filepath.Join(tmp, filepath.FromSlash("app/main.t4"))
	opt := BuildOptions{Jobs: 1}

	target := "linux-x64"
	linkedA := []linkedObject{
		{
			path:        "dep.tobj",
			obj:         &Object{Module: "dep.lib"},
			contentHash: sha256.Sum256([]byte("dep-v1")),
		},
	}
	build := compileLinkedObjectPlanForTest(t, entry, target, opt, linkedA)

	memoryState2, err := buildMemoryStateForTarget(build.checked, target)
	if err != nil {
		t.Fatalf("memory state cached build: %v", err)
	}
	lowering2, err := lowerMemoryStateForBuild(
		build.checked, memoryState2, target, opt, nil,
	)
	if err != nil {
		t.Fatalf("lowering cached build: %v", err)
	}
	plan2, stats2, err := planNativeModuleBuild(
		build.world,
		build.checked,
		target,
		opt,
		linkedA,
		memoryState2,
		lowering2,
	)
	if err != nil {
		t.Fatalf("plan cached build: %v", err)
	}
	if len(plan2.ToCompile) != 0 || len(stats2.CacheHits) != 1 {
		t.Fatalf(
			"cached plan ToCompile=%#v cacheHits=%#v, want one cache hit",
			plan2.ToCompile,
			stats2.CacheHits,
		)
	}

	linkedB := []linkedObject{
		{
			path:        "dep.tobj",
			obj:         &Object{Module: "dep.lib"},
			contentHash: sha256.Sum256([]byte("dep-v2")),
		},
	}
	memoryState3, err := buildMemoryStateForTarget(build.checked, target)
	if err != nil {
		t.Fatalf("memory state changed link build: %v", err)
	}
	lowering3, err := lowerMemoryStateForBuild(
		build.checked, memoryState3, target, opt, nil,
	)
	if err != nil {
		t.Fatalf("lowering changed-link build: %v", err)
	}
	plan3, stats3, err := planNativeModuleBuild(
		build.world,
		build.checked,
		target,
		opt,
		linkedB,
		memoryState3,
		lowering3,
	)
	if err != nil {
		t.Fatalf("plan changed link object build: %v", err)
	}
	if len(plan3.ToCompile) != 1 {
		t.Fatalf("changed link object plan ToCompile=%#v, want rebuild", plan3.ToCompile)
	}
	if len(stats3.CacheHits) != 0 {
		t.Fatalf("changed link object cache hits=%#v, want none", stats3.CacheHits)
	}
}

func compileLinkedObjectPlanForTest(
	t *testing.T, entry, target string, opt BuildOptions, linked []linkedObject,
) checkedBuildWorld {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.linked-module-object")
	defer op.Finish(gateErr)
	build, err := loadCheckedBuildWorld(entry, opt, true, target)
	if err != nil {
		t.Fatalf("load checked world: %v", err)
	}
	memoryState1, err := buildMemoryStateForTarget(build.checked, target)
	if err != nil {
		t.Fatalf("memory state first build: %v", err)
	}
	lowering1, err := lowerMemoryStateForBuild(
		build.checked, memoryState1, target, opt, nil,
	)
	if err != nil {
		t.Fatalf("lowering first build: %v", err)
	}
	plan1, stats1, err := planNativeModuleBuild(
		build.world,
		build.checked,
		target,
		opt,
		linked,
		memoryState1,
		lowering1,
	)
	if err != nil {
		t.Fatalf("plan first build: %v", err)
	}
	if len(plan1.ToCompile) != 1 {
		t.Fatalf("first plan ToCompile = %#v, want app.main", plan1.ToCompile)
	}
	tgt, err := ctarget.Parse(target)
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	codegen, err := nativeCodegenForTarget(tgt, opt)
	if err != nil {
		t.Fatalf("native codegen: %v", err)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		t.Fatalf("native backend: %s", tgt.Triple)
	}
	native := nativeBuildTarget{target: tgt, triple: tgt.Triple, backend: backend, codegen: codegen}
	if _, err := compileNativeModulePlan(
		build.world,
		build.checked,
		native,
		opt,
		plan1,
		stats1,
		nil,
		memoryState1,
		lowering1,
	); err != nil {
		t.Fatalf("compile first plan: %v", err)
	}
	return build
}

func TestPipelineNativeModulePlanCacheStages(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"engine/render.t4": "module engine.render\nfun add_one(x: i32): i32 {\n  return x + 1\n}\n",
		"app/game.t4": ("module app.game\nimport engine.render as r\nfun main(): i32 " +
			"{\n  return r.add_one(41)\n}\n"),
	})
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.t4"))
	opt := BuildOptions{Jobs: 1}

	build, native := compileColdNativeModuleCacheStageForTest(t, entry, opt)

	memoryState2, err := buildMemoryStateForTarget(build.checked, native.triple)
	if err != nil {
		t.Fatalf("memory state cached build: %v", err)
	}
	lowering2, err := lowerMemoryStateForBuild(
		build.checked, memoryState2, native.triple, opt, nil,
	)
	if err != nil {
		t.Fatalf("lowering cached build: %v", err)
	}
	plan2, stats2, err := planNativeModuleBuild(
		build.world,
		build.checked,
		native.triple,
		opt,
		nil,
		memoryState2,
		lowering2,
	)
	if err != nil {
		t.Fatalf("plan cached build: %v", err)
	}
	if len(plan2.ToCompile) != 0 {
		t.Fatalf("cached plan ToCompile = %#v, want none", plan2.ToCompile)
	}
	testkit.AssertModules(t, stats2.CacheHits, []string{"app.game", "engine.render"})
	if _, err := compileNativeModulePlan(
		build.world,
		build.checked,
		native,
		opt,
		plan2,
		stats2,
		nil,
		memoryState2,
		lowering2,
	); err != nil {
		t.Fatalf("compile cached plan: %v", err)
	}
	if len(stats2.CompiledModules) != 0 || len(stats2.LoweredModules) != 0 {
		t.Fatalf(
			"cached stats compiled=%#v lowered=%#v, want none",
			stats2.CompiledModules,
			stats2.LoweredModules,
		)
	}
	objects, err := objectsFromModulePlan(plan2)
	if err != nil {
		t.Fatalf("objects from cached plan: %v", err)
	}
	if len(objects) != 2 {
		t.Fatalf("cached objects len = %d, want 2", len(objects))
	}
}

func compileColdNativeModuleCacheStageForTest(
	t *testing.T, entry string, opt BuildOptions,
) (checkedBuildWorld, nativeBuildTarget) {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.module-cache-cold")
	defer op.Finish(gateErr)
	build, err := loadCheckedBuildWorld(entry, opt, true, "linux-x64")
	if err != nil {
		t.Fatalf("load checked world: %v", err)
	}
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatalf("parse target: %v", err)
	}
	codegen, err := nativeCodegenForTarget(tgt, opt)
	if err != nil {
		t.Fatalf("native codegen: %v", err)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		t.Fatalf("native backend: %s", tgt.Triple)
	}
	native := nativeBuildTarget{target: tgt, triple: tgt.Triple, backend: backend, codegen: codegen}

	memoryState1, err := buildMemoryStateForTarget(build.checked, native.triple)
	if err != nil {
		t.Fatalf("memory state first build: %v", err)
	}
	lowering1, err := lowerMemoryStateForBuild(
		build.checked, memoryState1, native.triple, opt, nil,
	)
	if err != nil {
		t.Fatalf("lowering first build: %v", err)
	}
	plan1, stats1, err := planNativeModuleBuild(
		build.world,
		build.checked,
		native.triple,
		opt,
		nil,
		memoryState1,
		lowering1,
	)
	if err != nil {
		t.Fatalf("plan first build: %v", err)
	}
	testkit.AssertModules(t, plan1.Modules, []string{"app.game", "engine.render"})
	if len(plan1.ToCompile) != 2 {
		t.Fatalf("first plan ToCompile = %#v, want two modules", plan1.ToCompile)
	}
	if len(stats1.CacheHits) != 0 {
		t.Fatalf("first plan cache hits = %#v, want none", stats1.CacheHits)
	}
	if _, err := compileNativeModulePlan(
		build.world,
		build.checked,
		native,
		opt,
		plan1,
		stats1,
		nil,
		memoryState1,
		lowering1,
	); err != nil {
		t.Fatalf("compile first plan: %v", err)
	}
	testkit.AssertModules(t, stats1.CompiledModules, []string{"app.game", "engine.render"})
	testkit.AssertModules(t, stats1.LoweredModules, []string{"app.game", "engine.render"})
	objects, err := objectsFromModulePlan(plan1)
	if err != nil {
		t.Fatalf("objects from first plan: %v", err)
	}
	if len(objects) != 2 {
		t.Fatalf("objects len = %d, want 2", len(objects))
	}
	return build, native
}

func TestP7CompilerPhaseProfileMemoryBudgetReducesWorkerCount(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"engine/math.t4": "module engine.math\nfun add_one(x: i32): i32 {\n  return x + 1\n}\n",
		"engine/render.t4": ("module engine.render\nimport engine.math as m\n" +
			"fun draw(x: i32): i32 {\n  return m.add_one(x)\n}\n"),
		"app/game.t4": ("module app.game\nimport engine.render as r\nfun main(): i32 " +
			"{\n  return r.draw(41)\n}\n"),
	})
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.t4"))
	outPath := filepath.Join(tmp, "game")
	profilePath := filepath.Join(tmp, "compiler-profile.json")
	if _, err := BuildFileWithStatsOpt(entry, outPath, "linux-x64", BuildOptions{
		Jobs:                    4,
		MemoryBudgetBytes:       64 * 1024 * 1024,
		EmitCompilerPhaseReport: true,
		CompilerPhaseReportPath: profilePath,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt: %v", err)
	}
	raw, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatalf("read compiler phase profile: %v", err)
	}
	var profile struct {
		MemoryBudgetBytes int64  `json:"memory_budget_bytes"`
		WorkerCount       int    `json:"worker_count"`
		WorkerReason      string `json:"worker_reason"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("parse compiler phase profile: %v\n%s", err, raw)
	}
	if profile.MemoryBudgetBytes != 64*1024*1024 ||
		profile.WorkerCount != 1 ||
		!strings.Contains(profile.WorkerReason, "memory_budget_bytes") {
		t.Fatalf("memory-budget worker decision = %+v\n%s", profile, raw)
	}
}

func TestP7NativeExecutableHashStableAcrossWorkerCounts(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"engine/math.t4": "module engine.math\nfun add(x: i32, y: i32): i32 {\n  return x + y\n}\n",
		"engine/logic.t4": ("module engine.logic\nimport engine.math as m\n" +
			"fun twice_plus_one(x: i32): i32 {\n  return m.add(x, x) + 1\n}\n"),
		"engine/render.t4": ("module engine.render\nimport engine.logic as l\n" +
			"fun draw(x: i32): i32 {\n  return l.twice_plus_one(x)\n}\n"),
		"app/game.t4": ("module app.game\nimport engine.render as r\nfun main(): i32 " +
			"{\n  return r.draw(20)\n}\n"),
	})
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.t4"))
	var want [32]byte
	for i, jobs := range []int{1, 2, 4} {
		if err := os.RemoveAll(filepath.Join(tmp, ".tetra_cache")); err != nil {
			t.Fatalf("clear module cache before jobs=%d build: %v", jobs, err)
		}
		outPath := filepath.Join(tmp, "out", fmt.Sprintf("game-jobs-%d", jobs))
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			t.Fatalf("mkdir output dir for jobs=%d build: %v", jobs, err)
		}
		// Measure a cold single-route build without the default V2 cache-warming probe.
		stats, err := BuildFileWithStatsOpt(entry, outPath, "linux-x64", BuildOptions{
			Jobs: jobs, MemoryRuntimePolicy: MemoryRuntimeLegacy,
		})
		if err != nil {
			t.Fatalf("BuildFileWithStatsOpt jobs=%d: %v", jobs, err)
		}
		if len(stats.CacheHits) != 0 {
			t.Fatalf("jobs=%d build used cache hits after cache clear: %#v", jobs, stats.CacheHits)
		}
		testkit.AssertModules(t, stats.CompiledModules, []string{
			"app.game",
			"engine.logic",
			"engine.math",
			"engine.render",
		})
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read executable jobs=%d: %v", jobs, err)
		}
		got := sha256.Sum256(raw)
		if i == 0 {
			want = got
			continue
		}
		if got != want {
			t.Fatalf("jobs=%d executable hash = %x, want jobs=1 hash %x", jobs, got, want)
		}
	}
}

func TestP7JSONReportHashesStableAcrossWorkerCounts(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"engine/math.t4": "module engine.math\nfun add(x: i32, y: i32): i32 {\n  return x + y\n}\n",
		"engine/logic.t4": ("module engine.logic\nimport engine.math as m\n" +
			"fun twice_plus_one(x: i32): i32 {\n  return m.add(x, x) + 1\n}\n"),
		"engine/render.t4": ("module engine.render\nimport engine.logic as l\n" +
			"fun draw(x: i32): i32 {\n  return l.twice_plus_one(x)\n}\n"),
		"app/game.t4": ("module app.game\nimport engine.render as r\nfun main(): i32 " +
			"{\n  return r.draw(20)\n}\n"),
	})
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.t4"))
	reportSuffixes := []string{
		".proof.json",
		".bounds.json",
		".alloc.json",
		".alloc.calls.json",
		".memory.json",
	}
	want := make(map[string][32]byte, len(reportSuffixes))
	for i, jobs := range []int{1, 2, 4} {
		if err := os.RemoveAll(filepath.Join(tmp, ".tetra_cache")); err != nil {
			t.Fatalf("clear module cache before jobs=%d report build: %v", jobs, err)
		}
		outPath := filepath.Join(tmp, "out", fmt.Sprintf("game-reports-jobs-%d", jobs))
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			t.Fatalf("mkdir output dir for jobs=%d report build: %v", jobs, err)
		}
		stats, err := BuildFileWithStatsOpt(entry, outPath, "linux-x64", BuildOptions{
			MemoryRuntimePolicy: MemoryRuntimeLegacy,
			Jobs:                jobs,
			EmitProof:           true,
			EmitBoundsReport:    true,
			EmitAllocReport:     true,
			EmitMemoryReport:    true,
		})
		if err != nil {
			t.Fatalf("BuildFileWithStatsOpt jobs=%d reports: %v", jobs, err)
		}
		if len(stats.CacheHits) != 0 {
			t.Fatalf("jobs=%d report build used cache hits after cache clear: %#v", jobs, stats.CacheHits)
		}
		for _, suffix := range reportSuffixes {
			raw, err := os.ReadFile(outPath + suffix)
			if err != nil {
				t.Fatalf("read %s for jobs=%d: %v", suffix, jobs, err)
			}
			got := sha256.Sum256(raw)
			if i == 0 {
				want[suffix] = got
				continue
			}
			if got != want[suffix] {
				t.Fatalf(
					"jobs=%d %s hash = %x, want jobs=1 hash %x",
					jobs,
					suffix,
					got,
					want[suffix],
				)
			}
		}
	}
}

func TestP7ReportBuildReleasesTransientMemoryBeforeProfileSnapshot(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"engine/math.t4": "module engine.math\nfun add(x: i32, y: i32): i32 {\n  return x + y\n}\n",
		"app/game.t4": ("module app.game\nimport engine.math as m\nfun main(): i32 " +
			"{\n  return m.add(20, 22)\n}\n"),
	})
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.t4"))
	outPath := filepath.Join(tmp, "out", "game")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir output dir: %v", err)
	}
	profilePath := filepath.Join(tmp, "compiler-profile.json")
	releaseCalls := 0
	originalRelease := compilerProcessMemoryRelease
	compilerProcessMemoryRelease = func() { releaseCalls++ }
	t.Cleanup(func() { compilerProcessMemoryRelease = originalRelease })

	if _, err := BuildFileWithStatsOpt(entry, outPath, "linux-x64", BuildOptions{
		Jobs:                    1,
		EmitProof:               true,
		EmitBoundsReport:        true,
		EmitAllocReport:         true,
		EmitMemoryReport:        true,
		EmitCompilerPhaseReport: true,
		CompilerPhaseReportPath: profilePath,
	}); err != nil {
		t.Fatalf("BuildFileWithStatsOpt reports: %v", err)
	}
	if releaseCalls != 3 {
		t.Fatalf(
			"compilerProcessMemoryRelease calls = %d, want pre-object-retention, post-report, and pre-final-cleanup releases",
			releaseCalls,
		)
	}
	raw, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatalf("read compiler phase profile: %v", err)
	}
	var profile struct {
		Phases []struct {
			Name string `json:"name"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("parse compiler phase profile: %v\n%s", err, raw)
	}
	foundReportGeneration := false
	for _, phase := range profile.Phases {
		if phase.Name == "report_generation" {
			foundReportGeneration = true
			break
		}
	}
	if !foundReportGeneration {
		t.Fatalf("profile missing report_generation after post-report release: %s", raw)
	}
}

func TestP7FailedProfiledBuildReleasesMemoryBeforeFinalCleanupSnapshot(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	// Each failed build transaction releases once before its final cleanup.
	// Auto runs the V2 candidate and then a fresh previous-default transaction
	// (docs/architecture/memory_runtime_default_selection_successor_v2.md).
	cases := []struct {
		name         string
		policy       MemoryRuntimePolicy
		v2           bool
		wantReleases int
	}{
		{name: "auto", policy: MemoryRuntimeAuto, wantReleases: 2},
		{name: "legacy", policy: MemoryRuntimeLegacy, wantReleases: 1},
		{name: "v2", policy: MemoryRuntimeV2, v2: true, wantReleases: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testP7FailedProfiledBuildReleasesMemory(t, tc.policy, tc.v2, tc.wantReleases)
		})
	}
}

func testP7FailedProfiledBuildReleasesMemory(
	t *testing.T,
	policy MemoryRuntimePolicy,
	v2 bool,
	wantReleases int,
) {
	tmp := t.TempDir()
	writeTestFiles(t, tmp, map[string]string{
		"app/game.t4": "module app.game\nfun main(): i32 {\n  return missing_symbol\n}\n",
	})
	entry := filepath.Join(tmp, filepath.FromSlash("app/game.t4"))
	outPath := filepath.Join(tmp, "out", "game")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatalf("mkdir output dir: %v", err)
	}
	profilePath := filepath.Join(tmp, "failed-compiler-profile.json")
	releaseCalls := 0
	originalRelease := compilerProcessMemoryRelease
	compilerProcessMemoryRelease = func() { releaseCalls++ }
	t.Cleanup(func() { compilerProcessMemoryRelease = originalRelease })

	_, err := BuildFileWithStatsOpt(entry, outPath, "linux-x64", BuildOptions{
		Jobs:                    1,
		EmitCompilerPhaseReport: true,
		CompilerPhaseReportPath: profilePath,
		MemoryRuntimePolicy:     policy,
		MemoryRuntimeV2:         v2,
	})
	if err == nil {
		t.Fatal("BuildFileWithStatsOpt succeeded, want semantic failure")
	}
	if releaseCalls != wantReleases {
		t.Fatalf(
			"compilerProcessMemoryRelease calls = %d, want %d failed-build pre-final-cleanup release(s)",
			releaseCalls, wantReleases,
		)
	}
	raw, readErr := os.ReadFile(profilePath)
	if readErr != nil {
		t.Fatalf("read failed compiler phase profile: %v", readErr)
	}
	var profile struct {
		Notes  []string `json:"notes"`
		Phases []struct {
			Name                 string `json:"name"`
			SourceFileCount      int    `json:"source_file_count"`
			CheckedFunctionCount int    `json:"checked_function_count"`
			CheckedTypeCount     int    `json:"checked_type_count"`
		} `json:"phases"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		t.Fatalf("parse failed compiler phase profile: %v\n%s", err, raw)
	}
	foundNote := false
	for _, note := range profile.Notes {
		if strings.Contains(note, "build ended before successful completion") {
			foundNote = true
			break
		}
	}
	if !foundNote {
		t.Fatalf("failed profile missing failure note: %s", raw)
	}
	foundFinalCleanup := false
	var finalCleanup struct {
		Name                 string `json:"name"`
		SourceFileCount      int    `json:"source_file_count"`
		CheckedFunctionCount int    `json:"checked_function_count"`
		CheckedTypeCount     int    `json:"checked_type_count"`
	}
	for _, phase := range profile.Phases {
		if phase.Name == "final_cleanup" {
			foundFinalCleanup = true
			finalCleanup = phase
			break
		}
	}
	if !foundFinalCleanup {
		t.Fatalf("failed profile missing final_cleanup after failure release: %s", raw)
	}
	if finalCleanup.SourceFileCount != 0 ||
		finalCleanup.CheckedFunctionCount != 0 ||
		finalCleanup.CheckedTypeCount != 0 {
		t.Fatalf("failed final_cleanup retained counts = %+v, want zero after failure cleanup", finalCleanup)
	}
}

func TestP7WriteReportStreamsJSONToTemporaryFileAndRenames(t *testing.T) {
	t.Parallel()
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(currentFile), "compiler_reports.go"))
	if err != nil {
		t.Fatalf("read compiler_reports.go: %v", err)
	}
	body := functionBodyFromSourceForTest(t, string(raw), "writeReport")
	for _, forbidden := range []string{"bytes.Buffer", "os.WriteFile"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("writeReport still uses buffered report emission via %s:\n%s", forbidden, body)
		}
	}
	for _, want := range []string{"os.CreateTemp(", "json.NewEncoder(f)", "os.Rename(", "os.Remove("} {
		if !strings.Contains(body, want) {
			t.Fatalf("writeReport missing streaming marker %q:\n%s", want, body)
		}
	}
}

func TestP7CompilerPhaseProfileStreamsJSONToTemporaryFileAndRenames(t *testing.T) {
	t.Parallel()
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(currentFile), "compiler_phase_profile.go"))
	if err != nil {
		t.Fatalf("read compiler_phase_profile.go: %v", err)
	}
	body := functionBodyForNeedleFromSourceForTest(
		t,
		string(raw),
		"func (p *compilerPhaseProfiler) write(",
	)
	for _, forbidden := range []string{"json.MarshalIndent", "os.WriteFile"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf(
				"compilerPhaseProfiler.write still uses buffered profile emission via %s:\n%s",
				forbidden,
				body,
			)
		}
	}
	if !strings.Contains(body, "writeReport(outPath, p.report)") {
		t.Fatalf("compilerPhaseProfiler.write must reuse streaming writeReport:\n%s", body)
	}
}

func TestP7EmitPLIROnlyReturnsBeforeAllocPlanAndIRReportIntermediates(t *testing.T) {
	t.Parallel()
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(currentFile), "compiler_reports.go"))
	if err != nil {
		t.Fatalf("read compiler_reports.go: %v", err)
	}
	body := functionBodyFromSourceForTest(t, string(raw), "emitExplainReports")
	fastPath := strings.Index(body, "if plirOnly {")
	if fastPath < 0 {
		t.Fatal("emitExplainReports missing PLIR-only fast path before heavy report intermediates")
	}
	for _, heavy := range []string{"buildMemoryStateForTarget", "lowerMemoryStateForBuild"} {
		pos := strings.Index(body, heavy)
		if pos < 0 {
			t.Fatalf("emitExplainReports missing expected heavy report intermediate %q", heavy)
		}
		if fastPath > pos {
			t.Fatalf(
				"PLIR-only fast path appears after %s, so EmitPLIR still builds unnecessary report intermediates",
				heavy,
			)
		}
	}
}

type p7FailingJSONReport struct{}

func (p7FailingJSONReport) MarshalJSON() ([]byte, error) {
	return nil, fmt.Errorf("forced P7 report encode failure")
}

func TestP7WriteReportRemovesTemporaryFileAfterFailure(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	path := filepath.Join(tmp, "alloc-report.json")
	original := []byte("{\"version\":\"original\"}\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("write original report: %v", err)
	}

	err := writeReport(path, p7FailingJSONReport{})
	if err == nil {
		t.Fatal("writeReport succeeded with failing JSON marshaler")
	}
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read original report after failed write: %v", readErr)
	}
	if !bytes.Equal(raw, original) {
		t.Fatalf("failed write clobbered original report:\ngot  %q\nwant %q", raw, original)
	}
	matches, globErr := filepath.Glob(filepath.Join(tmp, filepath.Base(path)+".*.tmp"))
	if globErr != nil {
		t.Fatalf("glob temporary reports: %v", globErr)
	}
	if len(matches) != 0 {
		t.Fatalf("writeReport left temporary files after failure: %v", matches)
	}
}

func functionBodyFromSourceForTest(t *testing.T, source string, name string) string {
	t.Helper()
	return functionBodyForNeedleFromSourceForTest(t, source, "func "+name+"(")
}

func functionBodyForNeedleFromSourceForTest(t *testing.T, source string, needle string) string {
	t.Helper()
	start := strings.Index(source, needle)
	if start < 0 {
		t.Fatalf("source missing %s", needle)
	}
	open := strings.Index(source[start:], "{")
	if open < 0 {
		t.Fatalf("%s missing opening brace", needle)
	}
	open += start
	depth := 0
	for i := open; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[open+1 : i]
			}
		}
	}
	t.Fatalf("%s missing closing brace", needle)
	return ""
}
