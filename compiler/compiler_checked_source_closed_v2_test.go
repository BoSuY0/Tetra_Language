package compiler

import (
	"golang.org/x/arch/x86/x86asm"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

type closedIslandSourceFixtureV2 struct {
	snapshot  *autoIslandClosedSourceSnapshotV2
	build     checkedBuildWorld
	state     *memorypipeline.State
	lowering  *lower.ProgramResult
	plan      moduleBuildPlan
	selection buildnative.CodegenSelection
	opt       BuildOptions
	objects   []*Object
}

func closedIslandSourceFixtureForTestV2(t *testing.T) closedIslandSourceFixtureV2 {
	t.Helper()
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"main.tetra": autoIslandStandaloneSource})
	entry := filepath.Join(root, "main.tetra")
	return closedIslandSourceFixtureAtEntryV2(t, entry, BuildOptions{Jobs: 1, Emit: EmitExe})
}

func closedIslandSourceFixtureAtEntryV2(
	t *testing.T, entry string, preOpt BuildOptions,
) closedIslandSourceFixtureV2 {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.closed-source-fixture")
	defer op.Finish(gateErr)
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
	return closedIslandSourceFixtureV2{snapshot, build, state, lowering,
		plan, selection, opt, objects}
}

func TestAutoIslandClosedCheckedSourceOrderedCacheAndObjectlessDAGV2(t *testing.T) {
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
	preOpt := BuildOptions{Jobs: 1, Emit: EmitExe}
	_ = closedIslandSourceFixtureAtEntryV2(t, entry, preOpt)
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
	fixture := closedIslandSourceFixtureAtEntryV2(t, entry, preOpt)
	if len(fixture.plan.Modules) != 3 || len(fixture.plan.ToCompile) != 2 ||
		len(fixture.plan.ObjectlessModules) != 1 {
		t.Fatalf("mixed DAG plan = modules %v, jobs %v, objectless %v",
			fixture.plan.Modules, fixture.plan.ToCompile, fixture.plan.ObjectlessModules)
	}
	for _, job := range fixture.plan.ToCompile {
		if job.Module == "lib.pool" {
			t.Fatal("cached imported pool was recompiled")
		}
	}
	receipt, err := prepareAutoIslandClosedCheckedSourceReceiptV2(
		fixture.snapshot, fixture.build, fixture.lowering, fixture.state,
		fixture.plan, fixture.selection, fixture.opt, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(receipt.sourceModules) != 3 || len(receipt.modules) != 2 {
		t.Fatal("source DAG omitted objectless module")
	}
	placed, err := receipt.sourcePrefixForLinkV2(fixture.objects, fixture.opt)
	if err != nil || len(placed) != 2 {
		t.Fatalf("placed DAG = %d, %v", len(placed), err)
	}
	fixture.plan.Modules[0], fixture.plan.Modules[1] = fixture.plan.Modules[1], fixture.plan.Modules[0]
	if _, err := prepareAutoIslandClosedCheckedSourceReceiptV2(
		fixture.snapshot, fixture.build, fixture.lowering, fixture.state,
		fixture.plan, fixture.selection, fixture.opt, nil,
	); err == nil {
		t.Fatal("reordered source DAG passed")
	}
}

func TestAutoIslandClosedCheckedSourceFreshDerivationV2(t *testing.T) {
	t.Parallel()
	fixture := closedIslandSourceFixtureForTestV2(t)
	prepare := func() (*autoIslandClosedCheckedSourceReceiptV2, error) {
		return prepareAutoIslandClosedCheckedSourceReceiptV2(
			fixture.snapshot, fixture.build, fixture.lowering, fixture.state,
			fixture.plan, fixture.selection, fixture.opt, nil,
		)
	}
	receipt, err := prepare()
	if err != nil {
		t.Fatal(err)
	}
	if receipt.route != checkedSourceAutoIslandClosedV2 {
		t.Fatal("wrong closed route")
	}
	placed, err := receipt.sourcePrefixForLinkV2(fixture.objects, fixture.opt)
	if err != nil || len(placed) != len(fixture.objects) ||
		placed[0].ObjectV1() != fixture.objects[0] {
		t.Fatalf("source prefix = %d, error = %v", len(placed), err)
	}
	if _, err := receipt.sourcePrefixForLinkV2(nil, fixture.opt); err == nil {
		t.Fatal("omitted retained source object passed")
	}
	fixture.opt.DebugInfo = true
	if _, err := prepare(); err == nil {
		t.Fatal("changed options passed")
	}
	fixture.opt.DebugInfo = false
	moduleName := fixture.plan.Modules[0]
	originalAPI := fixture.plan.PublicAPIHashes[moduleName]
	fixture.plan.PublicAPIHashes[moduleName] = "forged"
	if _, err := prepare(); err == nil {
		t.Fatal("forged API metadata passed")
	}
	fixture.plan.PublicAPIHashes[moduleName] = originalAPI
	originalFunction := fixture.lowering.Program.Funcs[0].Name
	fixture.lowering.Program.Funcs[0].Name = "forged.lowered"
	if _, err := prepare(); err == nil {
		t.Fatal("forged lowered state passed")
	}
	fixture.lowering.Program.Funcs[0].Name = originalFunction
	originalSource := fixture.build.world.Files[0].Src[0]
	fixture.build.world.Files[0].Src[0] ^= 1
	if _, err := prepare(); err == nil {
		t.Fatal("changed retained source bytes passed")
	}
	fixture.build.world.Files[0].Src[0] = originalSource
	file := fixture.build.world.Files[0]
	ret := file.Funcs[0].Body[len(file.Funcs[0].Body)-1].(*frontend.ReturnStmt)
	oldValue := ret.Value
	ret.Value = frontend.NewDecimalNumberExpr(frontend.Position{}, 1)
	if _, err := prepare(); err == nil {
		t.Fatal("forged AST with original source passed")
	}
	ret.Value = oldValue
	if _, err := prepare(); err != nil {
		t.Fatalf("restored source: %v", err)
	}
}

func TestAutoIslandClosedConditionalSourceHasBoundedTerminalTrapV2(t *testing.T) {
	t.Parallel()
	object := autoIslandStandaloneCanonicalObjectForTest(
		t,
		autoIslandClosedRawSourceV2,
		BuildOptions{},
	)
	if len(object.Code) < 2 || object.Code[len(object.Code)-2] != 0x0f ||
		object.Code[len(object.Code)-1] != 0x0b {
		t.Fatal("conditional enum source lacks a terminal in-function trap")
	}
	terminalEdges := 0
	for at := 0; at < len(object.Code); {
		inst, err := x86asm.Decode(object.Code[at:], 64)
		if err != nil || inst.Len == 0 {
			t.Fatalf("decode %d: %v", at, err)
		}
		for _, argument := range inst.Args {
			if relative, ok := argument.(x86asm.Rel); ok {
				target := at + inst.Len + int(relative)
				if inst.Op != x86asm.CALL && (target < 0 || target >= len(object.Code)) {
					t.Fatalf("source direct edge at %d leaves Code for %d", at, target)
				}
				if target == len(object.Code)-2 && inst.Op == x86asm.JMP {
					terminalEdges++
				}
			}
		}
		at += inst.Len
	}
	if terminalEdges < 3 {
		t.Fatalf("conditional enum terminal trap has %d direct edges, want at least three", terminalEdges)
	}
	root := t.TempDir()
	entry := filepath.Join(root, "main.tetra")
	writeTestFiles(t, root, map[string]string{"main.tetra": autoIslandClosedRawSourceV2})
	fixture := closedIslandSourceFixtureAtEntryV2(t, entry, BuildOptions{Jobs: 1, Emit: EmitExe})
	if _, err := prepareAutoIslandClosedCheckedSourceReceiptV2(
		fixture.snapshot, fixture.build, fixture.lowering, fixture.state,
		fixture.plan, fixture.selection, fixture.opt, nil,
	); err != nil {
		t.Fatalf("conditional enum source witness: %v", err)
	}
}
