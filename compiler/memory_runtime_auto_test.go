package compiler

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/testkit"
	ctarget "tetra_language/compiler/target"
)

const autoMemoryRuntimeOwnedSource = `
func fill() -> []u8
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4097)
    bytes[0] = 7
    bytes[4096] = 9
    return bytes
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = fill()
    let result: Int = bytes[0] + bytes[4096] - 16
    drop(bytes)
    return result
`

const autoIslandStandaloneSource = `
func main() -> Int
uses alloc, islands, mem:
    island(16) as isl:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
    return 0
`

func TestAutoIslandStandaloneSourceRoute(t *testing.T) {
	t.Parallel()
	base := BuildOptions{Emit: EmitExe}
	world := autoMemoryRuntimeWorldForTest(t, autoIslandStandaloneSource)
	if autoMemoryRuntimeV2WorldEligible(world, base, true, "linux-x64") {
		t.Fatal("ordinary Auto proof accepted an Island product")
	}
	if !autoIslandStandaloneWorldEligible(world, base, true, "linux-x64") {
		t.Fatal("scoped Island product missed its separate Auto proof")
	}
	if _, err := CheckWorldOpt(world, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	}); err != nil {
		t.Fatalf("canonical scoped Island check: %v", err)
	}
	for _, variant := range []string{"u16", "i32", "bool"} {
		t.Run("typed "+variant, func(t *testing.T) {
			source := strings.ReplaceAll(autoIslandStandaloneSource, "u8", variant)
			world := autoMemoryRuntimeWorldForTest(t, source)
			if !autoIslandStandaloneWorldEligible(world, base, true, "linux-x64") {
				t.Fatal("typed scoped Island missed its Auto proof")
			}
			if _, err := CheckWorldOpt(world, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			}); err != nil {
				t.Fatalf("canonical typed Island check: %v", err)
			}
		})
	}
	for _, test := range []struct {
		name string
		from string
		to   string
	}{
		{"raw island", "island(16) as isl:", "unsafe:\n        let isl: island = core.island_new(16)"},
		{"dynamic capacity", "island(16)", "island(size)"},
		{
			"nested island",
			"drop(isl)",
			"island(8) as nested:\n            drop(nested)\n        drop(isl)",
		},
		{"wrong region", "core.island_make_u8(isl, 1)", "core.island_make_u8(other, 1)"},
		{"dynamic length", "core.island_make_u8(isl, 1)", "core.island_make_u8(isl, n)"},
		{"capacity mismatch", "core.island_make_u8(isl, 1)", "core.island_make_u8(isl, 17)"},
		{"wrong element", "let bytes: []u8", "let bytes: []u16"},
		{"missing drop", "        drop(isl)\n", ""},
		{"unsafe body", "        drop(isl)", "        unsafe:\n            drop(isl)"},
		{"binder shadows core", "as isl:", "as core:"},
		{"foreign effect", "uses alloc, islands, mem:", "uses alloc, islands, mem, time:"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(autoIslandStandaloneSource, test.from, test.to, 1)
			if source == autoIslandStandaloneSource {
				t.Fatal("mutation did not change source")
			}
			file, err := ParseFile([]byte(source), "island.tetra")
			if err != nil {
				t.Fatalf("mutation must remain parseable: %v", err)
			}
			world := &World{Files: []*FileAST{file}, ByModule: map[string]*FileAST{file.Module: file}}
			if autoIslandStandaloneWorldEligible(world, base, true, "linux-x64") {
				t.Fatal("unproved Island form was selected")
			}
		})
	}
	if autoIslandStandaloneWorldEligible(world, base, true, "wasm32-wasi") ||
		autoIslandStandaloneWorldEligible(world,
			BuildOptions{Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeLegacy},
			true, "linux-x64") ||
		autoIslandStandaloneWorldEligible(world,
			BuildOptions{Emit: EmitExe, LinkObjectPaths: []string{"foreign.tobj"}},
			true, "linux-x64") {
		t.Fatal("Island Auto route crossed a target, explicit policy, or linked-object boundary")
	}
}

func TestAutoIslandStandaloneObjectClosure(t *testing.T) {
	t.Parallel()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", autoIslandStandaloneRequirements)
	if err != nil {
		t.Fatalf("Island requirement profile: %v", err)
	}
	newSource := func() *Object {
		return &Object{Target: "linux-x64", Module: "main", RequirementProfile: &profile,
			Relocs: []tobj.Reloc{
				{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandNewV2Symbol},
				{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandMakeV2Symbol},
				{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandDropV2Symbol},
				{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandDropV2Symbol},
			}}
	}
	if err := validateAutoMemoryRuntimeV2ObjectClosureForRoute(
		[]*Object{newSource()}, autoMemoryRuntimeIslandStandalone, false,
	); err != nil {
		t.Fatalf("closed Island source rejected: %v", err)
	}
	if err := validateAutoIslandStandaloneSelectedProduct(
		[]*Object{newSource()},
		1,
		false,
	); err != nil {
		t.Fatalf("closed Standalone product rejected: %v", err)
	}
	for _, test := range []struct {
		name string
		edit func(*Object)
	}{
		{"missing make", func(object *Object) { object.Relocs = object.Relocs[:1] }},
		{"non-CALL", func(object *Object) { object.Relocs[1].Kind = tobj.RelocDataDisp32 }},
		{"private definition", func(object *Object) {
			object.Symbols = []tobj.Symbol{{Name: runtimeabi.MemoryRuntimeIslandMakeV2Symbol}}
		}},
		{"unexpected private call", func(object *Object) {
			object.Relocs[1].Name = runtimeabi.MemoryRuntimeIslandResetV2Symbol
		}},
		{"missing cleanup drop", func(object *Object) {
			object.Relocs = object.Relocs[:3]
		}},
		{"extra new", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandNewV2Symbol},
			)
		}},
		{"mixed new variants", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol},
			)
		}},
		{"extra make", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandMakeV2Symbol},
			)
		}},
		{"extra drop", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandDropV2Symbol},
			)
		}},
		{"extra private Memory call", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeDomainOpenV2Symbol},
			)
		}},
		{"private Memory address", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocDataDisp32, Name: runtimeabi.MemoryRuntimeDomainOpenV2Symbol},
			)
		}},
		{"private Memory backend call", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryBackendReserveSymbol},
			)
		}},
		{"private Memory maintenance address", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocDataDisp32, Name: runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol},
			)
		}},
		{"unknown reserved Memory call", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, Name: "__tetra_memory_future_private"},
			)
		}},
		{"private Memory definition", func(object *Object) {
			object.Symbols = append(
				object.Symbols,
				tobj.Symbol{Name: runtimeabi.MemoryRuntimeDomainOpenV2Symbol},
			)
		}},
		{"debug new in normal mode", func(object *Object) {
			object.Relocs[0].Name = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
		}},
		{"profile substitution", func(object *Object) {
			plain, _ := tobj.NewObjectRequirementProfileV1("linux-x64", tobj.ObjectRequirementUsesMemoryV1)
			object.RequirementProfile = &plain
		}},
		{"kernel promotion", func(object *Object) {
			kernel, _ := tobj.NewObjectRequirementProfileV1("linux-x64", tobj.ObjectRequirementKernelMemrtV1)
			object.RequirementProfile = &kernel
		}},
		{"dynamic import", func(object *Object) {
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocImportCallRel32, Name: "libc.so.6:puts"},
			)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			object := newSource()
			test.edit(object)
			if err := validateAutoIslandStandaloneObjectClosure([]*Object{object}, false); err == nil {
				t.Fatal("unproved Island object passed source closure")
			}
		})
	}
	debugSource := newSource()
	debugSource.Relocs[0].Name = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
	if err := validateAutoIslandStandaloneObjectClosure([]*Object{debugSource}, true); err != nil {
		t.Fatalf("debug Island source rejected: %v", err)
	}
	if err := validateAutoIslandStandaloneObjectClosure([]*Object{newSource()}, true); err == nil {
		t.Fatal("normal new passed debug-mode source closure")
	}
	if err := validateAutoIslandStandaloneSelectedProduct(
		[]*Object{debugSource},
		1,
		true,
	); err != nil {
		t.Fatalf("debug Standalone product rejected: %v", err)
	}
	if err := validateAutoIslandStandaloneSelectedProduct(
		[]*Object{newSource()},
		0,
		false,
	); err == nil {
		t.Fatal("missing source prefix passed final closure")
	}
	actor, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatalf("Actor requirement profile: %v", err)
	}
	if err := validateAutoIslandStandaloneSelectedProduct([]*Object{
		newSource(), {Target: "linux-x64", Module: "actor", RequirementProfile: &actor},
	}, 1, false); err == nil {
		t.Fatal("Actor provider passed Standalone closure")
	}
}

func TestAutoIslandStandaloneCanonicalCallInventory(t *testing.T) {
	t.Parallel()
	for _, mode := range []struct {
		name string
		opt  BuildOptions
	}{
		{"normal", BuildOptions{}},
		{"debug", BuildOptions{IslandsDebug: true}},
		{"optimized", BuildOptions{ReleaseOptimize: true}},
		{"debug-optimized", BuildOptions{IslandsDebug: true, ReleaseOptimize: true}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			object := autoIslandStandaloneCanonicalObjectForTest(t, autoIslandStandaloneSource, mode.opt)
			counts := map[string]int{}
			for _, relocation := range object.Relocs {
				if runtimeabi.IsIslandPrivateSymbolV2(relocation.Name) {
					if relocation.Kind != tobj.RelocCallRel32 {
						t.Fatalf("non-CALL Island relocation: %+v", relocation)
					}
					counts[relocation.Name]++
				}
			}
			if len(counts) != 3 || counts[runtimeabi.MemoryRuntimeIslandMakeV2Symbol] != 1 ||
				counts[runtimeabi.MemoryRuntimeIslandDropV2Symbol] != 2 {
				t.Fatalf("canonical private call inventory = %#v", counts)
			}
			newSymbol := runtimeabi.MemoryRuntimeIslandNewV2Symbol
			if mode.opt.IslandsDebug {
				newSymbol = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
			}
			if counts[newSymbol] != 1 {
				t.Fatalf("canonical private new variant = %#v", counts)
			}
			if err := validateAutoIslandStandaloneObjectClosure(
				[]*Object{object},
				mode.opt.IslandsDebug,
			); err != nil {
				t.Fatalf("canonical private call inventory rejected: %v", err)
			}
		})
	}
}

func TestAutoIslandClosedSourceObjectClosureV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source string
	}{
		{"scoped", autoIslandStandaloneSource},
		{"conditional", autoIslandClosedRawSourceV2},
		{"nested throwing", autoIslandClosedNestedSourceV2},
		{"inactive overwrite", autoIslandClosedOverwriteSourceV2},
	} {
		t.Run(test.name, func(t *testing.T) {
			object := autoIslandStandaloneCanonicalObjectForTest(t, test.source, BuildOptions{})
			if err := validateAutoIslandClosedSourceObjectClosureV2([]*Object{object}, false); err != nil {
				t.Fatalf("canonical closed Island object rejected: %v", err)
			}
		})
	}
	debug := autoIslandStandaloneCanonicalObjectForTest(t, autoIslandStandaloneSource,
		BuildOptions{IslandsDebug: true})
	if err := validateAutoIslandClosedSourceObjectClosureV2([]*Object{debug}, true); err != nil {
		t.Fatalf("canonical debug Island object rejected: %v", err)
	}
	if err := validateAutoIslandClosedSourceObjectClosureV2([]*Object{debug}, false); err == nil {
		t.Fatal("debug Island object passed normal-mode closure")
	}
	base := autoIslandStandaloneCanonicalObjectForTest(t, autoIslandStandaloneSource, BuildOptions{})
	for _, test := range []struct {
		name string
		edit func(*Object)
	}{
		{"non-Island Memory call", func(object *Object) {
			object.Relocs = append(object.Relocs, tobj.Reloc{
				Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeDomainOpenV2Symbol,
			})
		}},
		{"backing call", func(object *Object) {
			object.Relocs = append(object.Relocs, tobj.Reloc{
				Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol,
			})
		}},
		{"cleanup retry call", func(object *Object) {
			object.Relocs = append(object.Relocs, tobj.Reloc{
				Kind: tobj.RelocCallRel32, Name: runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol,
			})
		}},
		{"private address", func(object *Object) {
			object.Relocs = append(object.Relocs, tobj.Reloc{
				Kind: tobj.RelocFuncAddrDisp32, Name: runtimeabi.MemoryRuntimeIslandMakeV2Symbol,
			})
		}},
		{"private call addend", func(object *Object) {
			for i := range object.Relocs {
				if object.Relocs[i].Name == runtimeabi.MemoryRuntimeIslandMakeV2Symbol {
					object.Relocs[i].Addend = 1
					return
				}
			}
		}},
		{"wrong debug variant", func(object *Object) {
			for i := range object.Relocs {
				if object.Relocs[i].Name == runtimeabi.MemoryRuntimeIslandNewV2Symbol {
					object.Relocs[i].Name = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
					return
				}
			}
		}},
		{"dynamic IAT", func(object *Object) {
			object.Relocs = append(object.Relocs, tobj.Reloc{
				Kind: tobj.RelocIATDisp32, Name: "foreign:putc",
			})
		}},
		{"private definition", func(object *Object) {
			object.Symbols = append(object.Symbols, tobj.Symbol{
				Name: runtimeabi.MemoryRuntimeDropBeginV2Symbol,
			})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			object := *base
			object.Relocs = append([]tobj.Reloc(nil), base.Relocs...)
			object.Symbols = append([]tobj.Symbol(nil), base.Symbols...)
			test.edit(&object)
			if err := validateAutoIslandClosedSourceObjectClosureV2([]*Object{&object}, false); err == nil {
				t.Fatal("unproved closed Island source object passed")
			}
		})
	}
}

func TestAutoIslandStandalonePreservesCanonicalSizeDiagnostic(t *testing.T) {
	t.Parallel()
	// The source shape admits a numeric literal by magnitude. The canonical
	// checker must still reject an unsafe width for the Island capacity.
	source := strings.Replace(autoIslandStandaloneSource, "island(16)", "island(16u32)", 1)
	world := autoMemoryRuntimeWorldForTest(t, source)
	if !autoIslandStandaloneWorldEligible(world, BuildOptions{Emit: EmitExe}, true, "linux-x64") {
		t.Fatal("width-negative source did not enter the Auto Island route")
	}
	path := filepath.Join(t.TempDir(), "main.tetra")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	_, autoErr := loadCheckedBuildWorld(path, BuildOptions{Emit: EmitExe}, true, "linux-x64")
	_, explicitErr := loadCheckedBuildWorld(path, BuildOptions{
		Emit: EmitExe, MemoryRuntimePolicy: MemoryRuntimeV2,
	}, true, "linux-x64")
	if autoErr == nil || explicitErr == nil ||
		!strings.Contains(autoErr.Error(), "island size must be i32/u8") ||
		autoErr.Error() != explicitErr.Error() {
		t.Fatalf(
			"Auto/explicit V2 capacity diagnostics differ: Auto=%v explicit=%v",
			autoErr,
			explicitErr,
		)
	}
}

func autoIslandStandaloneCanonicalObjectForTest(
	t *testing.T,
	source string,
	options BuildOptions,
) *Object {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.auto-source-object")
	defer op.Finish(gateErr)
	root := t.TempDir()
	path := filepath.Join(root, "main.tetra")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	options.Jobs = 1
	options.Emit = EmitExe
	options.MemoryRuntimePolicy = MemoryRuntimeV2
	options.MemoryRuntimeV2 = true
	build, err := loadCheckedBuildWorld(path, options, true, "linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	backend, ok := nativeExecutableBackendForTarget(tgt)
	if !ok {
		t.Fatal("linux-x64 backend is missing")
	}
	selection, err := nativeCodegenSelectionForTarget(tgt, options)
	if err != nil {
		t.Fatal(err)
	}
	state, err := buildMemoryStateForTarget(build.checked, tgt.Triple, options)
	if err != nil {
		t.Fatal(err)
	}
	lowered, err := lowerMemoryStateForBuild(build.checked, state, tgt.Triple, options, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, stats, err := planNativeModuleBuildWithCodegenSelection(
		build.world, build.checked, tgt.Triple, options, nil, state, lowered, selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = compileNativeModulePlanWithCodegenSelection(
		build.world, build.checked,
		nativeBuildTarget{target: tgt, triple: tgt.Triple, backend: backend},
		options, plan, stats, nil, state, lowered, selection,
	)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := objectsFromModulePlan(plan)
	if err != nil || len(objects) != 1 {
		t.Fatalf("source object inventory: count=%d error=%v", len(objects), err)
	}
	return objects[0]
}

func TestAutoIslandStandaloneRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cgoEnabled := autoIslandTestBinaryCGOEnabled(t)
	for _, variant := range []string{"u8", "u16", "i32", "bool"} {
		t.Run(variant, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			source := strings.ReplaceAll(autoIslandStandaloneSource, "u8", variant)
			if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
				t.Fatalf("write scoped Island source: %v", err)
			}
			build, err := loadCheckedBuildWorld(sourcePath, BuildOptions{Emit: EmitExe}, true, "linux-x64")
			if err != nil || build.autoMemoryRuntimeRoute != autoMemoryRuntimeIslandClosedV2 {
				t.Fatalf("checked Auto Island route = %v, error = %v", build.autoMemoryRuntimeRoute, err)
			}
			for _, policy := range []struct {
				name string
				opt  BuildOptions
			}{
				{"Auto", BuildOptions{Jobs: 1}},
				{"explicit V2", BuildOptions{Jobs: 1, MemoryRuntimePolicy: MemoryRuntimeV2}},
			} {
				t.Run(policy.name, func(t *testing.T) {
					outputPath := filepath.Join(dir, strings.ReplaceAll(policy.name, " ", "-"))
					_, err := BuildFileWithStatsOpt(sourcePath, outputPath, "linux-x64", policy.opt)
					if cgoEnabled {
						const want = "RTM1011 unsupported_target_privilege: standalone static V2 requires " +
							"linux/amd64 without cgo"
						if err == nil || !strings.Contains(err.Error(), want) {
							t.Fatalf("%s Island did not reach the cgo gate: %v", policy.name, err)
						}
						if _, statErr := os.Stat(outputPath); !errors.Is(statErr, os.ErrNotExist) {
							t.Fatalf("%s Island cgo refusal wrote an output: %v", policy.name, statErr)
						}
						return
					}
					if err != nil {
						t.Fatalf("%s Island build: %v", policy.name, err)
					}
					if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
						t.Fatalf("%s Island binary: %v\n%s", policy.name, err, output)
					}
				})
			}
		})
	}
}

func autoIslandTestBinaryCGOEnabled(t *testing.T) bool {
	t.Helper()
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		t.Fatal("test binary build metadata is absent")
	}
	seen := false
	enabled := false
	for _, setting := range info.Settings {
		if setting.Key != "CGO_ENABLED" {
			continue
		}
		if seen || (setting.Value != "0" && setting.Value != "1") {
			t.Fatalf("test binary has invalid CGO_ENABLED setting %q", setting.Value)
		}
		seen = true
		enabled = setting.Value == "1"
	}
	if !seen {
		t.Fatal("test binary CGO_ENABLED setting is absent")
	}
	return enabled
}

const autoMemoryRuntimeImportedWorkerSource = `
module lib.worker
pub func fill() -> []u8
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4097)
    bytes[0] = 7
    bytes[4096] = 9
    return bytes
`

const autoMemoryRuntimeImportedFacadeSource = `
module lib.facade
import lib.worker as worker
pub func fill() -> []u8 uses alloc, mem:
    return worker.fill()
`

const autoMemoryRuntimeImportedMainSource = `
module app.main
import lib.facade as facade
func main() -> Int uses alloc, mem:
    let bytes: []u8 = facade.fill()
    let result: Int = bytes[0] + bytes[4096] - 16
    drop(bytes)
    return result
`

func autoMemoryRuntimeWorldForTest(t *testing.T, source string) *World {
	t.Helper()
	file, err := ParseFile([]byte(source), "main.tetra")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	return &World{
		Files:    []*FileAST{file},
		ByModule: map[string]*FileAST{file.Module: file},
	}
}

func autoMemoryRuntimeImportedWorldForTest(t *testing.T) (*World, string) {
	t.Helper()
	root := t.TempDir()
	for rel, source := range map[string]string{
		"app/main.tetra":   autoMemoryRuntimeImportedMainSource,
		"lib/facade.tetra": autoMemoryRuntimeImportedFacadeSource,
		"lib/worker.tetra": autoMemoryRuntimeImportedWorkerSource,
	} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create module directory: %v", err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatalf("write module %s: %v", rel, err)
		}
	}
	entry := filepath.Join(root, "app", "main.tetra")
	world, err := LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	return world, entry
}

func TestAutoMemoryRuntimeV2ClosedImportedSource(t *testing.T) {
	t.Parallel()
	world, _ := autoMemoryRuntimeImportedWorldForTest(t)
	base := BuildOptions{Jobs: 1, Emit: EmitExe}
	if len(world.Files) != 3 || !autoMemoryRuntimeV2WorldEligible(world, base, true, "linux-x64") {
		t.Fatalf("closed imported source was not selected: %d files", len(world.Files))
	}
	t.Run("selective imported call", func(t *testing.T) {
		_, entry := autoMemoryRuntimeImportedWorldForTest(t)
		selective := strings.ReplaceAll(autoMemoryRuntimeImportedMainSource,
			"import lib.facade as facade", "import lib.facade.{fill}")
		selective = strings.ReplaceAll(selective, "facade.fill()", "fill()")
		if err := os.WriteFile(entry, []byte(selective), 0o644); err != nil {
			t.Fatalf("write selective entry: %v", err)
		}
		selectiveWorld, err := LoadWorld(entry)
		if err != nil {
			t.Fatalf("LoadWorld selective entry: %v", err)
		}
		if !autoMemoryRuntimeV2WorldEligible(selectiveWorld, base, true, "linux-x64") {
			t.Fatal("selective imported function missed Auto classification")
		}
		if _, err := CheckWorldOpt(
			selectiveWorld,
			CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true},
		); err != nil {
			t.Fatalf("canonical selective imported check: %v", err)
		}
	})
	for _, test := range []struct {
		name string
		edit func(*World)
	}{
		{"interface dependency", func(w *World) { w.InterfaceModules["lib.worker"] = true }},
		{"interface hash", func(w *World) { w.ByModule["lib.worker"].InterfaceHash = "fake" }},
		{"missing source module", func(w *World) { delete(w.ByModule, "lib.worker") }},
		{"foreign module identity", func(w *World) { w.ByModule["lib.worker"] = &frontend.FileAST{} }},
		{
			"imported actor",
			func(w *World) { w.ByModule["lib.worker"].Actors = []*frontend.ActorDecl{{Name: "A"}} },
		},
		{"imported C type", func(w *World) {
			w.ByModule["lib.worker"].Structs = []*frontend.StructDecl{
				{Name: "Foreign", Repr: frontend.StructReprC},
			}
		}},
		{"imported unknown call", func(w *World) {
			w.ByModule["lib.worker"].Funcs[0].Body = []frontend.Stmt{
				&frontend.ExprStmt{Expr: &frontend.CallExpr{Name: "core.spawn"}},
			}
		}},
		{"qualified alias shadow", func(w *World) {
			w.ByModule["app.main"].Funcs[0].Body = append(
				w.ByModule["app.main"].Funcs[0].Body,
				&frontend.LetStmt{Name: "facade"},
			)
		}},
		{"transitive alias shadow", func(w *World) {
			w.ByModule["lib.facade"].Funcs[0].Body = append(
				w.ByModule["lib.facade"].Funcs[0].Body,
				&frontend.LetStmt{Name: "worker"},
			)
		}},
		{"import alias conflicts with local declaration", func(w *World) {
			w.ByModule["app.main"].Funcs = append(
				w.ByModule["app.main"].Funcs,
				&frontend.FuncDecl{Name: "facade"},
			)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			world, _ := autoMemoryRuntimeImportedWorldForTest(t)
			test.edit(world)
			if autoMemoryRuntimeV2WorldEligible(world, base, true, "linux-x64") {
				t.Fatal("unclosed imported source passed Auto classification")
			}
		})
	}
}

func TestAutoMemoryRuntimeV2ClosedImportedSourceRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	world, entry := autoMemoryRuntimeImportedWorldForTest(t)
	if !autoMemoryRuntimeV2WorldEligible(
		world,
		BuildOptions{Jobs: 1, Emit: EmitExe},
		true,
		"linux-x64",
	) {
		t.Fatal("transitive imported source missed Auto classification")
	}
	outputPath := filepath.Join(t.TempDir(), "app")
	if _, err := BuildFileWithStatsOpt(
		entry,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("Auto transitive imported build: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("Auto transitive imported binary: %v\n%s", err, output)
	}
}

func TestAutoMemoryRuntimeV2PolicyAndSourceBoundary(t *testing.T) {
	t.Parallel()
	world := autoMemoryRuntimeWorldForTest(t, autoMemoryRuntimeOwnedSource)
	base := BuildOptions{Jobs: 1, Emit: EmitExe}
	if !autoMemoryRuntimeV2WorldEligible(world, base, true, "linux-x64") {
		t.Fatal("ordinary single-module owned-slice source was not selected")
	}
	mutations := []struct {
		name string
		edit func(*World, *BuildOptions)
	}{
		{
			"legacy opt-out",
			func(_ *World, opt *BuildOptions) { opt.MemoryRuntimePolicy = MemoryRuntimeLegacy },
		},
		{"object output", func(_ *World, opt *BuildOptions) { opt.Emit = EmitObject }},
		{
			"linked object",
			func(_ *World, opt *BuildOptions) { opt.LinkObjectPaths = []string{"foreign.tobj"} },
		},
		{"ffi host", func(_ *World, opt *BuildOptions) { opt.SurfaceHostRequired = true }},
		{"kernel override", func(_ *World, opt *BuildOptions) { opt.RuntimeObjectPath = "kernel.tobj" }},
		{
			"import",
			func(
				world *World,
				_ *BuildOptions,
			) {
				world.Files[0].Imports = []frontend.ImportDecl{{Path: "actor"}}
			},
		},
		{
			"foreign module source",
			func(
				world *World,
				_ *BuildOptions,
			) {
				world.ByModule[world.Files[0].Module] = &frontend.FileAST{}
			},
		},
		{
			"actor",
			func(
				world *World,
				_ *BuildOptions,
			) {
				world.Files[0].Actors = []*frontend.ActorDecl{{Name: "A"}}
			},
		},
		{"c representation", func(world *World, _ *BuildOptions) {
			world.Files[0].Structs = []*frontend.StructDecl{{Name: "Foreign", Repr: frontend.StructReprC}}
		}},
		{"island", func(world *World, _ *BuildOptions) {
			world.Files[0].Funcs[0].Body = []frontend.Stmt{&frontend.IslandStmt{}}
		}},
		{"unknown call", func(world *World, _ *BuildOptions) {
			world.Files[0].Funcs[0].Body = []frontend.Stmt{
				&frontend.ExprStmt{Expr: &frontend.CallExpr{Name: "core.spawn"}},
			}
		}},
		{
			"builtin alias shadow",
			func(world *World, _ *BuildOptions) { world.Files[0].Funcs[0].Name = "make_u8" },
		},
		{"callback parameter shadows direct call", func(world *World, _ *BuildOptions) {
			world.Files[0].Funcs[1].Params = []frontend.ParamDecl{
				{Name: "fill", Type: frontend.TypeRef{Kind: frontend.TypeRefFunction}},
			}
		}},
		{"nested later local shadows direct call", func(world *World, _ *BuildOptions) {
			world.Files[0].Funcs[1].Body = append(
				world.Files[0].Funcs[1].Body,
				&frontend.IfStmt{Then: []frontend.Stmt{&frontend.LetStmt{Name: "fill"}}},
			)
		}},
		{"namespace root shadows builtin", func(world *World, _ *BuildOptions) {
			world.Files[0].Funcs[0].Body = append(
				world.Files[0].Funcs[0].Body,
				&frontend.LetStmt{Name: "core"},
			)
		}},
		{"pattern shadows direct call", func(world *World, _ *BuildOptions) {
			world.Files[0].Funcs[1].Body = append(
				world.Files[0].Funcs[1].Body,
				&frontend.MatchStmt{
					Cases: []frontend.MatchCase{{Pattern: &frontend.SomePatternExpr{Name: "fill"}}},
				},
			)
		}},
	}
	for _, test := range mutations {
		t.Run(test.name, func(t *testing.T) {
			world := autoMemoryRuntimeWorldForTest(t, autoMemoryRuntimeOwnedSource)
			opt := base
			test.edit(world, &opt)
			if autoMemoryRuntimeV2WorldEligible(world, opt, true, "linux-x64") {
				t.Fatal("unsupported product was selected for automatic Memory V2")
			}
		})
	}
	if autoMemoryRuntimeV2WorldEligible(world, base, true, "wasm32-wasi") {
		t.Fatal("non-Linux target was selected")
	}
}

func TestAutoMemoryRuntimeV2RejectsParsedCallbackShadow(t *testing.T) {
	t.Parallel()
	const source = `
func helper() -> Int:
    return 1
func invoke(helper: fn() -> Int) -> Int:
    return helper()
func main() -> Int:
    return invoke(helper) - 1
`
	world := autoMemoryRuntimeWorldForTest(t, source)
	if autoMemoryRuntimeV2WorldEligible(world, BuildOptions{Emit: EmitExe}, true, "linux-x64") {
		t.Fatal("function-typed parameter call was mistaken for a direct declaration call")
	}
}

func TestAutoMemoryRuntimeV2PolicyAndCacheIdentity(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name       string
		opt        BuildOptions
		wantPolicy MemoryRuntimePolicy
		wantV2     bool
		wantError  string
	}{
		{"auto", BuildOptions{}, MemoryRuntimeAuto, false, ""},
		{
			"legacy",
			BuildOptions{MemoryRuntimePolicy: MemoryRuntimeLegacy},
			MemoryRuntimeLegacy,
			false,
			"",
		},
		{"explicit enum", BuildOptions{MemoryRuntimePolicy: MemoryRuntimeV2}, MemoryRuntimeV2, true, ""},
		{"old bool", BuildOptions{MemoryRuntimeV2: true}, MemoryRuntimeV2, true, ""},
		{
			"conflict",
			BuildOptions{MemoryRuntimePolicy: MemoryRuntimeLegacy, MemoryRuntimeV2: true},
			MemoryRuntimeLegacy,
			true,
			"conflicts",
		},
		{
			"unknown",
			BuildOptions{MemoryRuntimePolicy: MemoryRuntimePolicy(255)},
			MemoryRuntimePolicy(255),
			false,
			"invalid",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			opt := test.opt
			err := resolveMemoryRuntimePolicyForBuild(&opt)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("policy error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil || opt.MemoryRuntimePolicy != test.wantPolicy ||
				opt.MemoryRuntimeV2 != test.wantV2 {
				t.Fatalf("resolved policy = %#v, error = %v", opt, err)
			}
		})
	}
	legacy := BuildOptions{MemoryRuntimePolicy: MemoryRuntimeLegacy}
	auto := BuildOptions{MemoryRuntimePolicy: MemoryRuntimeAuto, MemoryRuntimeV2: true}
	if buildTagFromOptions(legacy, nil) == buildTagFromOptions(auto, nil) {
		t.Fatal("effective Auto V2 and explicit Legacy have the same cache identity")
	}
}

func TestAutoMemoryRuntimeV2FinalObjectClosure(t *testing.T) {
	t.Parallel()
	if err := validateAutoMemoryRuntimeV2ObjectClosure([]*Object{{}}); err != nil {
		t.Fatalf("ordinary object rejected: %v", err)
	}
	for _, test := range []struct {
		name    string
		objects []*Object
	}{
		{"nil object", []*Object{nil}},
		{
			"kernel requirement",
			[]*Object{
				{
					RequirementProfile: &tobj.ObjectRequirementProfileV1{
						Requirements: tobj.ObjectRequirementKernelMemrtV1,
					},
				},
			},
		},
		{
			"actor requirement",
			[]*Object{
				{
					RequirementProfile: &tobj.ObjectRequirementProfileV1{
						Requirements: tobj.ObjectRequirementOwnerActorTaskV1,
					},
				},
			},
		},
		{
			"island requirement",
			[]*Object{
				{
					RequirementProfile: &tobj.ObjectRequirementProfileV1{
						Requirements: tobj.ObjectRequirementIslandBackingV1,
					},
				},
			},
		},
		{
			"dynamic import",
			[]*Object{{Relocs: []tobj.Reloc{{Kind: tobj.RelocImportCallRel32, Name: "libc.so.6:puts"}}}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateAutoMemoryRuntimeV2ObjectClosure(test.objects); err == nil {
				t.Fatal("foreign final requirement passed Auto proof")
			}
		})
	}
}

func TestAutoMemoryRuntimeV2PreservesCanonicalSafetyDiagnostic(t *testing.T) {
	t.Parallel()
	// The default semantic lane accepts this owned String in a struct field.
	// The canonical lane rejects it before code generation.
	const source = `
struct P:
    name: String
func main() -> Int uses alloc, mem:
    let p: P = P(name: "abc".copy())
    return p.name.len - 3
`
	world := autoMemoryRuntimeWorldForTest(t, source)
	autoSelected := autoMemoryRuntimeV2WorldEligible(
		world,
		BuildOptions{Emit: EmitExe},
		true,
		"linux-x64",
	)
	if !autoSelected {
		t.Fatal("owned String fixture missed positive source classification")
	}
	check := func(canonical bool) error {
		_, err := CheckWorldOpt(world, CheckOptions{
			RequireMain:                 true,
			CanonicalAggregateReleaseV1: canonical,
		})
		return err
	}
	if err := check(false); err != nil {
		t.Fatalf("legacy semantic lane rejected fixture: %v", err)
	}
	explicitErr := check(true)
	if explicitErr == nil ||
		!strings.Contains(explicitErr.Error(), "owned String cannot be stored in field 'name'") {
		t.Fatalf("explicit canonical diagnostic = %v", explicitErr)
	}
	if autoErr := check(autoSelected); autoErr == nil || autoErr.Error() != explicitErr.Error() {
		t.Fatalf("Auto diagnostic = %v, explicit V2 = %v", autoErr, explicitErr)
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, autoErr := BuildFileWithStatsOpt(
		sourcePath, filepath.Join(dir, "auto"), "linux-x64",
		BuildOptions{Jobs: 1},
	)
	_, explicitBuildErr := BuildFileWithStatsOpt(
		sourcePath, filepath.Join(dir, "explicit"), "linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimePolicy: MemoryRuntimeV2},
	)
	// Wave 8 selects the admitted V2 owned-String successor on Auto builds.
	if autoErr != nil || explicitBuildErr != nil {
		t.Fatalf("selected V2 build: Auto=%v explicit=%v", autoErr, explicitBuildErr)
	}
	testkit.RequireGlobalOwnedNativeReleaseV7(t, filepath.Join(dir, "auto"), 0, 1)
	testkit.RequireGlobalOwnedNativeReleaseV7(t, filepath.Join(dir, "explicit"), 0, 1)
	if _, legacyErr := BuildFileWithStatsOpt(
		sourcePath, filepath.Join(dir, "legacy"), "linux-x64",
		BuildOptions{Jobs: 1, MemoryRuntimePolicy: MemoryRuntimeLegacy},
	); legacyErr != nil {
		t.Fatalf("explicit Legacy build rejected fixture: %v", legacyErr)
	}
}

func TestAutoMemoryRuntimeV2OwnedSliceRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	outputPath := filepath.Join(dir, "main")
	if err := os.WriteFile(sourcePath, []byte(autoMemoryRuntimeOwnedSource), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("Auto build: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("Auto binary: %v\n%s", err, output)
	}
}

func TestAutoMemoryRuntimeV2LiteralStringCopyRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
func main() -> Int uses alloc, mem:
    var s: String = "abc".copy()
    let result: Int = s.len - 3
    drop(s)
    return result
`
	world := autoMemoryRuntimeWorldForTest(t, source)
	if !autoMemoryRuntimeV2WorldEligible(world, BuildOptions{Emit: EmitExe}, true, "linux-x64") {
		t.Fatal("literal String copy missed source classification")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	outputPath := filepath.Join(dir, "main")
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		sourcePath,
		outputPath,
		"linux-x64",
		BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("Auto literal String copy build: %v", err)
	}
	if output, err := exec.Command(outputPath).CombinedOutput(); err != nil {
		t.Fatalf("Auto literal String copy binary: %v\n%s", err, output)
	}
}
