package compiler

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
)

func loopCurrentOwnerNativePermitInputsV1(t *testing.T) (string, BuildOptions) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.tetra")
	if err := os.WriteFile(path, []byte(loopCurrentOwnerFacadeSourceV1), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, BuildOptions{
		MemoryRuntimePolicy: MemoryRuntimeV2,
		Runtime:             RuntimeAuto,
		Emit:                EmitExe,
	}
}

func loopCurrentOwnerNativePermitForTestV1(t *testing.T) *loopCurrentOwnerNativeSourceIRPermitV1 {
	t.Helper()
	path, options := loopCurrentOwnerNativePermitInputsV1(t)
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(path, options)
	if err != nil {
		t.Fatal(err)
	}
	return permit
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1Fresh(t *testing.T) {
	t.Parallel()
	path, requested := loopCurrentOwnerNativePermitInputsV1(t)
	requested.ProjectRoot = filepath.Dir(path)
	requested.SourceRoots = []string{"."}
	requested.DependencyRoots = []ModuleRoot{
		{Root: filepath.Dir(path), SourceRoots: []string{"unused"}},
	}
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(path, requested)
	if err != nil {
		t.Fatal(err)
	}
	if requested.MemoryRuntimeV2 || !permit.options.MemoryRuntimeV2 ||
		permit.state.Phase != memorypipeline.PhaseOptimized ||
		permit.lowering.Program == nil || permit.final == nil {
		t.Fatal("factory did not normalize a private option copy and commit genuine IR")
	}
	requested.SourceRoots[0] = "changed"
	requested.DependencyRoots[0].SourceRoots[0] = "changed"
	if err := permit.verifySourceIRV1(); err != nil {
		t.Fatalf("caller option mutation reached the permit: %v", err)
	}
	for range 2 {
		if err := permit.verifySourceIRV1(); err != nil {
			t.Fatalf("unchanged source/IR replay failed: %v", err)
		}
	}
	if _, err := lowerMemoryStateForBuild(permit.build.checked, permit.state,
		permit.target, permit.options, permit.lowering); err == nil {
		t.Fatal("committed permit reopened prepared lowering")
	}
	if err := refuseLoopCurrentOwnerSelectedOutputV1(permit.build.checked, permit.state); err == nil {
		t.Fatal("source/IR permit opened ordinary selected output")
	}
	if err := permit.verifySourceIRV1(); err != nil {
		t.Fatalf("refused prepared lowering changed the permit: %v", err)
	}
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1Options(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		edit func(*BuildOptions)
	}{
		{"default-policy", func(o *BuildOptions) { o.MemoryRuntimePolicy = MemoryRuntimeAuto }},
		{
			"bool-only-policy",
			func(o *BuildOptions) { o.MemoryRuntimePolicy = MemoryRuntimeAuto; o.MemoryRuntimeV2 = true },
		},
		{"legacy-policy", func(o *BuildOptions) { o.MemoryRuntimePolicy = MemoryRuntimeLegacy }},
		{"builtin-runtime", func(o *BuildOptions) { o.Runtime = RuntimeBuiltin }},
		{"self-host-runtime", func(o *BuildOptions) { o.Runtime = RuntimeSelfHost }},
		{"object", func(o *BuildOptions) { o.Emit = EmitObject }},
		{"library", func(o *BuildOptions) { o.Emit = EmitLibrary }},
		{"interface", func(o *BuildOptions) { o.InterfaceOnly = true }},
		{"linked-object", func(o *BuildOptions) { o.LinkObjectPaths = []string{"must-not-read.tobj"} }},
		{"runtime-object", func(o *BuildOptions) { o.RuntimeObjectPath = "must-not-read.tobj" }},
		{"trusted-bundle", func(o *BuildOptions) { o.TrustedRuntimeBundleID = "must-not-read" }},
		{
			"testing-manifest",
			func(o *BuildOptions) { o.UnsafeTrustedRuntimeBundleManifestPathForTesting = "must-not-read" },
		},
		{"telemetry", func(o *BuildOptions) { o.EmitRuntimeHeapTelemetry = true }},
		{"telemetry-actors", func(o *BuildOptions) { o.RuntimeHeapTelemetryActorDomains = true }},
		{"telemetry-directory", func(o *BuildOptions) { o.RuntimeHeapTelemetryDir = "must-not-write" }},
		{"owned-lowering", func(o *BuildOptions) { o.OwnedAllocDropLowering = true }},
		{"physical-abi", func(o *BuildOptions) { o.PhysicalOwnerTokenABI = true }},
		{"inherited-abi", func(o *BuildOptions) { o.InheritedMemoryCallABIV3 = true }},
		{"surface-host", func(o *BuildOptions) { o.SurfaceHostRequired = true }},
		{"surface-inspector", func(o *BuildOptions) { o.SurfaceInspectorEnabled = true }},
		{"surface-socket", func(o *BuildOptions) { o.SurfaceHostSocketPath = "must-not-open" }},
		{"plir-output", func(o *BuildOptions) { o.EmitPLIR = true }},
		{"proof-output", func(o *BuildOptions) { o.EmitProof = true }},
		{"memory-report", func(o *BuildOptions) { o.EmitMemoryReport = true }},
		{"phase-report-path", func(o *BuildOptions) { o.CompilerPhaseReportPath = "must-not-write" }},
		{"ram-contract", func(o *BuildOptions) { o.RAMContractFile = "must-not-read" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := BuildOptions{
				MemoryRuntimePolicy: MemoryRuntimeV2,
				Runtime:             RuntimeAuto,
				Emit:                EmitExe,
			}
			test.edit(&options)
			permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1("must-not-load.tetra", options)
			if permit != nil || err == nil || !strings.Contains(err.Error(), "loop current owner") {
				t.Fatalf("excluded options reached loading: permit=%v error=%v", permit, err)
			}
		})
	}
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1Mutations(t *testing.T) {
	t.Parallel()
	foreign := loopCurrentOwnerNativePermitForTestV1(t)
	// A copied permit fails its identity check before any mutation is examined.
	// Reuse the issued permit and restore each edit on subtest exit.
	permit := loopCurrentOwnerNativePermitForTestV1(t)
	for _, test := range []struct {
		name string
		edit func(*loopCurrentOwnerNativeSourceIRPermitV1) func()
	}{
		{"checked-pointer", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.build.checked, foreign.build.checked)
		}},
		{"world-pointer", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.build.world, foreign.build.world)
		}},
		{"state-pointer", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.state, foreign.state)
		}},
		{"lowering-pointer", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.lowering, foreign.lowering)
		}},
		{"final-pointer", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.final, foreign.final)
		}},
		{"source-bytes", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			slot := &p.build.world.Files[0].Src[0]
			return setForTestV1(slot, *slot^1)
		}},
		{"source-ast", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			slot := &p.build.world.Files[0].Funcs[0].Name
			return setForTestV1(slot, *slot+"_changed")
		}},
		{"world-root", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.build.world.Root, p.build.world.Root+"_changed")
		}},
		{"checked-local-slots", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			slot := &p.build.checked.Funcs[0].LocalSlots
			return setForTestV1(slot, *slot+1)
		}},
		{"checked-types", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			types := p.build.checked.Types
			old, existed := types["forged"]
			types["forged"] = nil
			return func() {
				if existed {
					types["forged"] = old
				} else {
					delete(types, "forged")
				}
			}
		}},
		{"snapshot-source", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			slot := &p.build.explicitIslandStaticSourceSnapshot.files[0].src[0]
			return setForTestV1(slot, *slot^1)
		}},
		{"snapshot-core", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			slot := &p.build.explicitIslandStaticSourceSnapshot.closedIslandSourceSnapshotV2
			copy := **slot
			return setForTestV1(slot, &copy)
		}},
		{"options", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.options.IslandsDebug, !p.options.IslandsDebug)
		}},
		{"option-wire", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.optionWire[0], p.optionWire[0]^1)
		}},
		{"selection", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.selection, buildnative.CodegenSelection{})
		}},
		{"target", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.target, "linux-x86")
		}},
		{"evidence", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.lowering.Evidence.LoopCurrentOwnerPhysicalV1, nil)
		}},
		{"state-phase", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.state.Phase, memorypipeline.PhaseLowered)
		}},
		{"logical-row", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.state.Plan.LoopCurrentOwnerPhisV1, nil)
		}},
		{"physical-row", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.state.Plan.LoopCurrentOwnerPhysicalV1, nil)
		}},
		{"plir", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.state.PLIR.Funcs, nil)
		}},
		{"main-index", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.lowering.Program.MainIndex, -1)
		}},
		{"ordinary-main-body", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			program := p.lowering.Program
			slot := &program.Funcs[program.MainIndex].Instrs[0].Imm
			return setForTestV1(slot, *slot+1)
		}},
		{"function-order", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			funcs := p.lowering.Program.Funcs
			slices.Reverse(funcs)
			return func() { slices.Reverse(funcs) }
		}},
		{"module-identity", func(p *loopCurrentOwnerNativeSourceIRPermitV1) func() {
			return setForTestV1(&p.modules[0], p.modules[0]+"_changed")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			defer test.edit(permit)()
			if err := permit.verifySourceIRV1(); err == nil {
				t.Fatal("mutated source/IR permit was accepted")
			}
			if allowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(
				permit,
				permit.options,
			); err == nil ||
				allowed {
				t.Fatalf("mutated permit supplied a cache decision: allowed=%v error=%v", allowed, err)
			}
		})
	}
	if err := permit.verifySourceIRV1(); err != nil {
		t.Fatalf("a mutation left the shared permit changed: %v", err)
	}
	if err := foreign.verifySourceIRV1(); err != nil {
		t.Fatalf("another transaction changed: %v", err)
	}
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1IdentityAndInputs(t *testing.T) {
	t.Parallel()
	permit := loopCurrentOwnerNativePermitForTestV1(t)
	copy := *permit
	for _, invalid := range []*loopCurrentOwnerNativeSourceIRPermitV1{nil, {}, &copy} {
		if err := invalid.verifySourceIRV1(); err == nil {
			t.Fatal("nil, zero, or copied permit verified")
		}
		if _, _, err := planLoopCurrentOwnerNativeCandidateV1(invalid); err == nil {
			t.Fatal("nil, zero, or copied permit reached planning")
		}
	}
	type inputs struct {
		world    *World
		checked  *semantics.CheckedProgram
		target   string
		options  BuildOptions
		linked   []linkedObject
		state    *memorypipeline.State
		lowering *lower.ProgramResult
		reuse    *incrementalNativePlanState
		changed  map[string]bool
	}
	for _, test := range []struct {
		name string
		edit func(*inputs)
	}{
		{"world", func(i *inputs) { copy := *i.world; i.world = &copy }},
		{"checked", func(i *inputs) { copy := *i.checked; i.checked = &copy }},
		{"state", func(i *inputs) { copy := *i.state; i.state = &copy }},
		{"prepared", func(i *inputs) { copy := *i.lowering; i.lowering = &copy }},
		{"target", func(i *inputs) { i.target = "linux-x86" }},
		{"options", func(i *inputs) { i.options.DebugInfo = true }},
		{"linked", func(i *inputs) { i.linked = []linkedObject{{}} }},
		{"reused-plan", func(i *inputs) { i.reuse = &incrementalNativePlanState{} }},
		{"changed-modules", func(i *inputs) { i.changed = map[string]bool{} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			i := inputs{world: permit.build.world, checked: permit.build.checked,
				target: permit.target, options: permit.options, state: permit.state, lowering: permit.lowering}
			test.edit(&i)
			if err := permit.verifyPlanningInputsV1(i.world, i.checked, i.target, i.options,
				i.linked, i.state, i.lowering, i.reuse, i.changed); err == nil {
				t.Fatal("foreign or incremental inputs inherited the permit")
			}
		})
	}
	if err := permit.verifyPlanningInputsV1(permit.build.world, permit.build.checked,
		permit.target, permit.options, nil, permit.state, permit.lowering, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1NoCachePreplanning(t *testing.T) {
	t.Parallel()
	permit := loopCurrentOwnerNativePermitForTestV1(t)
	cachePath := filepath.Join(permit.build.world.Root, ".tetra_cache")
	// Any cache traversal fails with ELOOP. The ordinary cache loader propagates
	// this path error; it cannot silently turn it into a cache miss.
	if err := os.Symlink(".tetra_cache", cachePath); err != nil {
		t.Fatal(err)
	}
	plan, stats, err := planLoopCurrentOwnerNativeCandidateV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Modules) == 0 || len(plan.ToCompile) != len(plan.Modules) ||
		len(plan.ObjectsByModule) != 0 || len(plan.ObjectlessModules) != 0 ||
		len(stats.CacheHits) != 0 || len(stats.CompiledModules) != 0 || len(stats.LoweredModules) != 0 {
		t.Fatalf(
			"source preplan did not contain only cold jobs: modules=%d jobs=%d",
			len(plan.Modules),
			len(plan.ToCompile),
		)
	}
	if err := permit.verifyCompilePlanV1(plan); err != nil {
		t.Fatalf("unchanged pure plan replay: %v", err)
	}
	for _, test := range []struct {
		name string
		edit func(*moduleBuildPlan)
	}{
		{"jobs", func(p *moduleBuildPlan) { p.ToCompile = nil }},
		{"modules", func(p *moduleBuildPlan) { p.Modules = nil }},
		{"target", func(p *moduleBuildPlan) { p.TargetTriple = "linux-x86" }},
		{"source-hash", func(p *moduleBuildPlan) { p.ToCompile[0].SrcHash[0] ^= 1 }},
		{"dependency-hash", func(p *moduleBuildPlan) { p.ToCompile[0].DepHash[0] ^= 1 }},
		{"cached-entry", func(p *moduleBuildPlan) { p.ObjectsByModule[p.Modules[0]] = nil }},
		{"objectless", func(p *moduleBuildPlan) { p.ObjectlessModules[p.Modules[0]] = true }},
		{
			"lowering-digest",
			func(p *moduleBuildPlan) { p.MemoryLoweringDigests[p.Modules[0]] = "forged" },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate, _, err := planLoopCurrentOwnerNativeCandidateV1(permit)
			if err != nil {
				t.Fatal(err)
			}
			test.edit(&candidate)
			if err := permit.verifyCompilePlanV1(candidate); err == nil {
				t.Fatal("changed plan passed its pure pre-codegen check")
			}
		})
	}
	if target, err := os.Readlink(cachePath); err != nil || target != ".tetra_cache" {
		t.Fatalf("preplanning changed the cache tripwire: target=%q error=%v", target, err)
	}
	entries, err := os.ReadDir(permit.build.world.Root)
	if err != nil || len(entries) != 2 {
		t.Fatalf("preplanning wrote an artifact: entries=%v error=%v", entries, err)
	}
	if err := refuseLoopCurrentOwnerSelectedOutputV1(permit.build.checked, permit.state); err == nil {
		t.Fatal("preplanning opened ordinary selected output")
	}
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1CacheDecision(t *testing.T) {
	t.Parallel()
	for _, telemetry := range []bool{false, true} {
		allowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(nil,
			BuildOptions{EmitRuntimeHeapTelemetry: telemetry})
		if err != nil || allowed == telemetry {
			t.Fatalf(
				"ordinary cache decision changed: telemetry=%v allowed=%v error=%v",
				telemetry,
				allowed,
				err,
			)
		}
	}
	permit := loopCurrentOwnerNativePermitForTestV1(t)
	if allowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(
		permit,
		permit.options,
	); err != nil ||
		allowed {
		t.Fatalf("genuine candidate allowed a native cache read/write: allowed=%v error=%v", allowed, err)
	}
	if allowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(
		&loopCurrentOwnerNativeSourceIRPermitV1{}, BuildOptions{}); err == nil || allowed {
		t.Fatalf("zero permit became a cache switch: allowed=%v error=%v", allowed, err)
	}
	changed := permit.options
	changed.EmitRuntimeHeapTelemetry = true
	if allowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(
		permit,
		changed,
	); err == nil ||
		allowed {
		t.Fatalf("telemetry became a permit workaround: allowed=%v error=%v", allowed, err)
	}
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1LiveSource(t *testing.T) {
	t.Parallel()
	permit := loopCurrentOwnerNativePermitForTestV1(t)
	path := permit.build.world.EntryPath
	before := slices.Clone(permit.build.world.Files[0].Src)
	if _, _, err := planLoopCurrentOwnerNativeCandidateV1(permit); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(slices.Clone(before), '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := permit.verifySourceIRV1(); err == nil {
		t.Fatal("changed file-backed source retained source/IR authority")
	}
	if _, _, err := planLoopCurrentOwnerNativeCandidateV1(permit); err == nil {
		t.Fatal("changed file-backed source reached preplanning")
	}
	if !reflect.DeepEqual(before, permit.build.world.Files[0].Src) {
		t.Fatal("live source rejection changed the captured source")
	}
}

func TestLoopCurrentOwnerNativeSourceIRPermitV1ObjectlessModule(t *testing.T) {
	t.Parallel()
	path, options := loopCurrentOwnerNativePermitInputsV1(t)
	root := filepath.Dir(path)
	if err := os.Mkdir(filepath.Join(root, "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	emptyPath := filepath.Join(root, "lib", "empty.tetra")
	if err := os.WriteFile(emptyPath, []byte("module lib.empty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := "module main\nimport lib.empty as empty\n" + loopCurrentOwnerFacadeSourceV1
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	permit, err := prepareLoopCurrentOwnerNativeSourceIRPermitV1(path, options)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(permit.modules, []string{"lib.empty", "main"}) {
		t.Fatalf("source module order = %v", permit.modules)
	}
	if names, ok := permit.moduleFunctions["lib.empty"]; !ok || len(names) != 0 ||
		len(permit.moduleFunctions) != 2 || permit.moduleLoweringDigests["lib.empty"] == "" {
		t.Fatal("source/IR inventory omitted the imported objectless module")
	}
	if err := permit.verifySourceIRV1(); err != nil {
		t.Fatal(err)
	}
	plan, stats, err := planLoopCurrentOwnerNativeCandidateV1(permit)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.ToCompile) != 2 || plan.ToCompile[0].Module != "lib.empty" ||
		plan.ToCompile[1].Module != "main" || len(plan.ObjectsByModule) != 0 ||
		len(plan.ObjectlessModules) != 0 || len(stats.CacheHits) != 0 ||
		len(stats.CompiledModules) != 0 || len(stats.LoweredModules) != 0 {
		t.Fatal("pure preplanning did not retain both cold source-module jobs")
	}
	if err := refuseLoopCurrentOwnerSelectedOutputV1(permit.build.checked, permit.state); err == nil {
		t.Fatal("an objectless source module opened selected output")
	}
	// Even a non-emitting import remains part of the live byte-bound origin.
	if err := os.WriteFile(emptyPath, []byte("module lib.empty\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := permit.verifySourceIRV1(); err == nil {
		t.Fatal("changed objectless source retained permit authority")
	}
}
