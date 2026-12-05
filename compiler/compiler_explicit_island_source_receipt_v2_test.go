package compiler

import (
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

const explicitIslandStaticSourceV2 = `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`

type explicitIslandStaticFixtureV2 struct {
	snapshot  *explicitIslandStaticSourceSnapshotV2
	build     checkedBuildWorld
	state     *memorypipeline.State
	lowering  *lower.ProgramResult
	plan      moduleBuildPlan
	selection buildnative.CodegenSelection
	opt       BuildOptions
	objects   []*Object
}

func explicitIslandStaticFixtureAtEntryV2(
	t *testing.T, entry string,
) explicitIslandStaticFixtureV2 {
	t.Helper()
	return explicitIslandStaticFixtureWithCheckedSelectionV2(t, entry, true)
}

func explicitIslandStaticFixtureWithCheckedSelectionV2(
	t *testing.T, entry string, explicit bool,
) explicitIslandStaticFixtureV2 {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.explicit-source-fixture")
	defer op.Finish(gateErr)
	opt := BuildOptions{
		Jobs: 1, Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeV2,
		MemoryRuntimeV2: true,
	}
	world, err := loadWorldForBuild(entry, opt)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := captureExplicitIslandStaticSourceSnapshotV2(world, opt)
	if err != nil {
		t.Fatal(err)
	}
	checkOpt := semanticsCheckOptionsForTarget(true, "linux-x64")
	checkOpt.CanonicalAggregateReleaseV1 = true
	checkOpt.ExplicitMemoryRuntimeV2 = explicit
	checked, err := semantics.CheckWorldOpt(world, checkOpt)
	if err != nil {
		t.Fatal(err)
	}
	build := checkedBuildWorld{world: world, checked: checked}
	target, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	backend, ok := nativeExecutableBackendForTarget(target)
	if !ok {
		t.Fatal("missing native backend")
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
	return explicitIslandStaticFixtureV2{
		snapshot, build, state, lowering, plan, selection, opt, objects,
	}
}

func newExplicitIslandStaticFixtureV2(t *testing.T) explicitIslandStaticFixtureV2 {
	t.Helper()
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"main.tetra": explicitIslandStaticSourceV2})
	return explicitIslandStaticFixtureAtEntryV2(t, filepath.Join(root, "main.tetra"))
}

func (f explicitIslandStaticFixtureV2) prepare() (
	*explicitIslandStaticCheckedSourceReceiptV2,
	error,
) {
	return prepareExplicitIslandStaticCheckedSourceReceiptV2(
		f.snapshot, f.build, f.lowering, f.state, f.plan,
		f.selection, f.opt, nil,
	)
}

func TestExplicitIslandStaticSourceReceiptV2FullIdentityAndMutations(t *testing.T) {
	t.Parallel()
	f := newExplicitIslandStaticFixtureV2(t)
	r, err := f.prepare()
	if err != nil {
		t.Fatal(err)
	}
	if r.route != checkedSourceExplicitIslandStaticV2 || len(r.sourceModules) != 1 {
		t.Fatal("explicit receipt lost its separate source identity")
	}
	placed, err := r.sourcePrefixForLinkV2(f.objects, f.opt)
	if err != nil || len(placed) != 1 || placed[0].ObjectV1() != f.objects[0] {
		t.Fatalf("explicit source prefix: %d, %v", len(placed), err)
	}
	if len(f.objects[0].Relocs) == 0 {
		t.Fatal("source fixture lacks a relocation")
	}
	t.Run("original source changed", func(t *testing.T) {
		f.build.world.Files[0].Src[0] ^= 1
		defer func() { f.build.world.Files[0].Src[0] ^= 1 }()
		if _, err := f.prepare(); err == nil {
			t.Fatal("changed source passed")
		}
	})
	t.Run("effective options changed", func(t *testing.T) {
		changed := f
		changed.opt.DebugInfo = true
		if _, err := changed.prepare(); err == nil {
			t.Fatal("changed options passed")
		}
		if _, err := r.sourcePrefixForLinkV2(f.objects, changed.opt); err == nil {
			t.Fatal("changed link options passed")
		}
	})
	t.Run("policy changed", func(t *testing.T) {
		changed := f
		changed.opt.MemoryRuntimePolicy = MemoryRuntimeAuto
		if _, err := changed.prepare(); err == nil {
			t.Fatal("Auto policy passed explicit receipt")
		}
	})
	t.Run("source object pointer changed", func(t *testing.T) {
		clone := *f.objects[0]
		if _, err := r.sourcePrefixForLinkV2([]*Object{&clone}, f.opt); err == nil {
			t.Fatal("substituted source object passed")
		}
	})
	t.Run("source Code wire changed", func(t *testing.T) {
		f.objects[0].Code[0] ^= 1
		defer func() { f.objects[0].Code[0] ^= 1 }()
		if _, err := r.sourcePrefixForLinkV2(f.objects, f.opt); err == nil ||
			!strings.Contains(err.Error(), "wire changed") {
			t.Fatalf("changed Code did not reach wire check: %v", err)
		}
	})
	t.Run("source relocation changed", func(t *testing.T) {
		original := f.objects[0].Relocs[0].Name
		f.objects[0].Relocs[0].Name = "__tetra_memory_domain_open_v2"
		defer func() { f.objects[0].Relocs[0].Name = original }()
		if _, err := r.sourcePrefixForLinkV2(f.objects, f.opt); err == nil ||
			!strings.Contains(err.Error(), "wire changed") {
			t.Fatalf("changed relocation did not reach wire check: %v", err)
		}
	})
	t.Run("source plan metadata changed", func(t *testing.T) {
		module := f.plan.Modules[0]
		old := f.plan.PublicAPIHashes[module]
		f.plan.PublicAPIHashes[module] = "forged"
		defer func() { f.plan.PublicAPIHashes[module] = old }()
		if _, err := f.prepare(); err == nil {
			t.Fatal("changed API metadata passed")
		}
	})
}

func TestExplicitIslandStaticSourceReceiptV2CrossRouteRefusal(t *testing.T) {
	t.Parallel()
	f := newExplicitIslandStaticFixtureV2(t)
	r, err := f.prepare()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.checkedSourceReceiptV1.closedIslandSourcePrefixForLinkV2(
		checkedSourceAutoIslandClosedV2, r.snapshot.closedIslandSourceSnapshotV2,
		autoMemoryRuntimeIslandClosedV2, f.objects, f.opt,
	); err == nil {
		t.Fatal("explicit receipt passed Auto prefix")
	}
	if _, err := prepareClosedIslandCheckedSourceReceiptV2(
		checkedSourceAutoIslandClosedV2, f.snapshot.closedIslandSourceSnapshotV2,
		f.build, f.lowering, f.state, f.plan, f.selection, f.opt, nil,
	); err == nil {
		t.Fatal("explicit source snapshot passed Auto preparation")
	}
	if _, err := prepareCheckedSourceCoreV1(
		checkedSourceAutoIslandClosedV2, f.build.world, f.build.checked,
		f.lowering, f.state, f.plan, f.selection, f.opt, nil,
	); err == nil {
		t.Fatal("explicit options passed Auto source core")
	}
	foreignP68 := &p68CheckedSourceWitnessV3{r.checkedSourceReceiptV1}
	if err := foreignP68.verifyRetainedV3(
		f.build.world, f.build.checked, f.lowering, f.state,
		f.plan, f.selection, f.opt, nil,
	); err == nil {
		t.Fatal("explicit Island receipt served as P68 witness")
	}
	auto := closedIslandSourceFixtureForTestV2(t)
	autoReceipt, err := prepareAutoIslandClosedCheckedSourceReceiptV2(
		auto.snapshot, auto.build, auto.lowering, auto.state,
		auto.plan, auto.selection, auto.opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := autoReceipt.checkedSourceReceiptV1.closedIslandSourcePrefixForLinkV2(
		checkedSourceExplicitIslandStaticV2,
		autoReceipt.snapshot.closedIslandSourceSnapshotV2,
		autoMemoryRuntimeNone, auto.objects, auto.opt,
	); err == nil {
		t.Fatal("Auto receipt passed explicit prefix")
	}
}

func TestExplicitIslandStaticSourceReceiptV2CheckedSelection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		explicit bool
		refusal  string
	}{
		{"explicit fixture", true, ""},
		{"default fixture", false, `P68 source metadata changed for ""`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFiles(t, root, map[string]string{"main.tetra": explicitIslandStaticSourceV2})
			fixture := explicitIslandStaticFixtureWithCheckedSelectionV2(
				t, filepath.Join(root, "main.tetra"), tc.explicit,
			)
			for _, fn := range fixture.build.checked.Funcs {
				if !fn.CanonicalAggregateReleaseV1 || fn.ExplicitMemoryRuntimeV2 != tc.explicit {
					t.Fatal("canonical release changed the checked explicit selection")
				}
			}
			for _, fn := range fixture.lowering.Program.Funcs {
				if fn.ExplicitMemoryRuntimeV2 != tc.explicit {
					t.Fatal("lowering changed the checked explicit selection")
				}
			}
			_, err := fixture.prepare()
			if tc.refusal == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != tc.refusal {
				t.Fatalf("default fixture acquired explicit metadata: %v; want %q", err, tc.refusal)
			}
		})
	}
}

func TestExplicitIslandStaticSourceReceiptV2OrderedCacheAndObjectlessDAG(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "app", "main.tetra")
	writeTestFiles(t, root, map[string]string{
		"lib/pool.tetra": `module lib.pool
func create() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)
`,
		"lib/empty.tetra": "module lib.empty\n",
		"app/main.tetra": `module app.main
import lib.pool as pool
import lib.empty as empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = pool.create()
        drop(owner)
        return 0
`,
	})
	_ = explicitIslandStaticFixtureAtEntryV2(t, entry)
	writeTestFiles(t, root, map[string]string{
		"app/main.tetra": `module app.main
import lib.pool as pool
import lib.empty as empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = pool.create()
        drop(owner)
        return 1
`,
	})
	f := explicitIslandStaticFixtureAtEntryV2(t, entry)
	if len(f.plan.Modules) != 3 || len(f.plan.ToCompile) != 2 ||
		len(f.plan.ObjectlessModules) != 1 {
		t.Fatalf("source DAG = modules %d compiled %d objectless %d",
			len(f.plan.Modules), len(f.plan.ToCompile), len(f.plan.ObjectlessModules))
	}
	for _, job := range f.plan.ToCompile {
		if job.Module == "lib.pool" {
			t.Fatal("cached imported module was recompiled")
		}
	}
	r, err := f.prepare()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.sourceModules) != 3 || len(r.modules) != 2 {
		t.Fatal("explicit receipt omitted an ordered or objectless source module")
	}
	placed, err := r.sourcePrefixForLinkV2(f.objects, f.opt)
	if err != nil || len(placed) != 2 {
		t.Fatalf("explicit source prefix = %d, %v", len(placed), err)
	}
	f.plan.Modules[0], f.plan.Modules[1] = f.plan.Modules[1], f.plan.Modules[0]
	if _, err := f.prepare(); err == nil {
		t.Fatal("reordered source modules passed")
	}
}

func TestExplicitIslandStaticSourcePolicyV2Refusals(t *testing.T) {
	t.Parallel()
	file, err := ParseFile([]byte(explicitIslandStaticSourceV2), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &World{Files: []*FileAST{file}, ByModule: map[string]*FileAST{file.Module: file}}
	opt := BuildOptions{Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeV2, MemoryRuntimeV2: true}
	if !explicitIslandStaticSourceEligibleV2(world, opt) {
		t.Fatal("exact explicit source policy rejected the control")
	}
	for _, mutation := range []struct {
		name   string
		change func(*BuildOptions)
	}{
		{"auto policy", func(o *BuildOptions) { o.MemoryRuntimePolicy = MemoryRuntimeAuto }},
		{
			"legacy policy",
			func(o *BuildOptions) { o.MemoryRuntimePolicy = MemoryRuntimeLegacy; o.MemoryRuntimeV2 = false },
		},
		{"external object", func(o *BuildOptions) { o.LinkObjectPaths = []string{"other.tobj"} }},
		{"custom runtime", func(o *BuildOptions) { o.RuntimeObjectPath = "other.tobj" }},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			changed := opt
			mutation.change(&changed)
			if explicitIslandStaticSourceEligibleV2(world, changed) {
				t.Fatal("unproved explicit input was classified")
			}
		})
	}
	for _, mutation := range []struct {
		name, old, replacement string
	}{
		{"raw pointer call", "core.island_make_u8(isl, 1)", "core.load_ptr(64)"},
		{"Kernel call", "core.island_make_u8(isl, 1)", "core.task_group_open()"},
		{"Actor call", "core.island_make_u8(isl, 1)", "core.actor_ref_local()"},
		{"foreign effect", "uses alloc, islands, mem:", "uses alloc, islands, mem, io:"},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			source := strings.Replace(explicitIslandStaticSourceV2,
				mutation.old, mutation.replacement, 1)
			if source == explicitIslandStaticSourceV2 {
				t.Fatal("mutation did not change source")
			}
			changedFile, err := ParseFile([]byte(source), "main.tetra")
			if err != nil {
				t.Fatalf("negative source did not parse: %v", err)
			}
			changedWorld := &World{
				Files:    []*FileAST{changedFile},
				ByModule: map[string]*FileAST{changedFile.Module: changedFile},
			}
			if explicitIslandStaticSourceEligibleV2(changedWorld, opt) {
				t.Fatal("unproved source edge was classified")
			}
		})
	}
}
