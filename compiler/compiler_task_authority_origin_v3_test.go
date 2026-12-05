package compiler

import (
	"fmt"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/linker/linkcore"
	ctarget "tetra_language/compiler/target"
)

func taskAuthorityCompilerInputForTestV3(
	t *testing.T,
	length int,
) taskAuthorityCompilerInputV3 {
	t.Helper()
	op, gateErr := beginTestCompilerOperation(t, "compiler.native.task-authority-fixture")
	defer op.Finish(gateErr)
	root := t.TempDir()
	entry := filepath.Join(root, "app", "main.tetra")
	writeTestFiles(t, root, map[string]string{
		"app/main.tetra": fmt.Sprintf(
			"module app.main\n"+
				"func worker() -> []u8\nuses alloc, mem:\n"+
				"    return core.make_u8(%d)\n"+
				"func main() -> Int:\n    return 0\n",
			length,
		),
	})
	options := BuildOptions{
		Jobs: 1, Emit: EmitExe,
		MemoryRuntimeV2: true, MemoryRuntimePolicy: MemoryRuntimeV2,
	}
	build, err := loadCheckedBuildWorld(entry, options, true, "linux-x64")
	if err != nil {
		t.Fatalf("load checked world: %v", err)
	}
	target, err := ctarget.Parse("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	backend, ok := nativeExecutableBackendForTarget(target)
	if !ok {
		t.Fatal("missing native backend")
	}
	selection, err := nativeCodegenSelectionForTarget(target, options)
	if err != nil {
		t.Fatal(err)
	}
	state := mustIntelCacheVariantMemoryState(t, build, target.Triple)
	lowering, err := lowerMemoryStateForBuild(
		build.checked,
		state,
		target.Triple,
		options,
		nil,
	)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	plan, stats, err := planNativeModuleBuildWithCodegenSelection(
		build.world,
		build.checked,
		target.Triple,
		options,
		nil,
		state,
		lowering,
		selection,
	)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	lowering, err = compileNativeModulePlanWithCodegenSelection(
		build.world,
		build.checked,
		nativeBuildTarget{
			target: target, triple: target.Triple,
			backend: backend, selection: selection,
		},
		options,
		plan,
		stats,
		nil,
		state,
		lowering,
		selection,
	)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	name := ""
	for index := range build.checked.Funcs {
		checked := &build.checked.Funcs[index]
		if checked.Decl != nil && checked.Decl.Name == "worker" {
			if name != "" {
				t.Fatal("worker source is duplicated")
			}
			name = checked.Name
		}
	}
	if name == "" {
		t.Fatal("worker source is absent")
	}
	return taskAuthorityCompilerInputV3{
		build: build, lowering: lowering,
		memoryState: state, plan: plan,
		selection: selection, options: options,
		sourceNames: []string{name},
	}
}

func TestTaskAuthorityCompilerOriginV3BindsCheckedTransaction(t *testing.T) {
	t.Parallel()
	input := taskAuthorityCompilerInputForTestV3(t, 3)
	receipt, err := prepareTaskAuthorityCompilerOriginV3(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := receipt.verifyRetainedV3(input); err != nil {
		t.Fatal(err)
	}
	origins, objects, err := receipt.linkSourcesV3(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(origins) != 1 || len(objects) != 1 || origins[0] == nil ||
		objects[0] == nil || origins[0].ObjectV3() != objects[0] ||
		origins[0].EntrySymbolV3() == "" ||
		origins[0].ManifestDigestV3() == ([32]byte{}) {
		t.Fatal("compiler origin lost the stage-1 artifact")
	}
	origins[0] = nil
	objects[0] = nil
	againOrigins, againObjects, err := receipt.linkSourcesV3(input)
	if err != nil || againOrigins[0] == nil || againObjects[0] == nil {
		t.Fatalf("returned slice exposed receipt storage: %v", err)
	}
}

func TestTaskAuthorityCompilerOriginV3RejectsMutation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		mutate func(*taskAuthorityCompilerInputV3, *taskAuthorityCompilerOriginV3)
	}{
		{"source constant", func(
			_ *taskAuthorityCompilerInputV3,
			r *taskAuthorityCompilerOriginV3,
		) {
			ret := r.sources[0].checked.Decl.Body[0].(*frontend.ReturnStmt)
			call := ret.Value.(*frontend.CallExpr)
			call.Args[0].(*frontend.NumberExpr).Literal.MagnitudeU64++
		}},
		{"module object", func(_ *taskAuthorityCompilerInputV3, r *taskAuthorityCompilerOriginV3) {
			r.sources[0].moduleObject.Code[0] ^= 1
		}},
		{"leaf object", func(_ *taskAuthorityCompilerInputV3, r *taskAuthorityCompilerOriginV3) {
			r.sources[0].leafObject.Code[0] ^= 1
		}},
		{"source name", func(i *taskAuthorityCompilerInputV3, _ *taskAuthorityCompilerOriginV3) {
			i.sourceNames[0] = "foreign"
		}},
		{"option", func(i *taskAuthorityCompilerInputV3, _ *taskAuthorityCompilerOriginV3) {
			i.options.DebugInfo = true
		}},
		{"retained option", func(
			_ *taskAuthorityCompilerInputV3,
			r *taskAuthorityCompilerOriginV3,
		) {
			r.input.options.DebugInfo = true
		}},
		{"plan object alias", func(
			i *taskAuthorityCompilerInputV3,
			r *taskAuthorityCompilerOriginV3,
		) {
			copy := *r.sources[0].moduleObject
			i.plan.ObjectsByModule[r.sources[0].module] = &copy
		}},
		{"witness", func(i *taskAuthorityCompilerInputV3, r *taskAuthorityCompilerOriginV3) {
			other, err := prepareP68CheckedSourceWitnessV3(
				i.build.world,
				i.build.checked,
				i.lowering,
				i.memoryState,
				i.plan,
				i.selection,
				i.options,
				i.linkedObjects,
			)
			if err != nil {
				t.Fatal(err)
			}
			r.witness = other
		}},
		{"source record", func(_ *taskAuthorityCompilerInputV3, r *taskAuthorityCompilerOriginV3) {
			r.sources[0].name = "foreign"
		}},
		{"seal", func(_ *taskAuthorityCompilerInputV3, r *taskAuthorityCompilerOriginV3) {
			r.seal[0] ^= 1
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := taskAuthorityCompilerInputForTestV3(t, 3)
			receipt, err := prepareTaskAuthorityCompilerOriginV3(input)
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(&input, receipt)
			if err := receipt.verifyRetainedV3(input); err == nil {
				t.Fatal("mutated compiler source transaction was accepted")
			}
		})
	}
}

func TestTaskAuthorityCompilerOriginV3RejectsForeignReceiptAndSet(t *testing.T) {
	t.Parallel()
	input := taskAuthorityCompilerInputForTestV3(t, 3)
	for _, names := range [][]string{nil, {input.sourceNames[0], input.sourceNames[0]}} {
		changed := input
		changed.sourceNames = names
		if receipt, err := prepareTaskAuthorityCompilerOriginV3(changed); err == nil ||
			receipt != nil {
			t.Fatal("missing or duplicate current single-source set was accepted")
		}
	}

	leaf, err := actors.BuildTaskOwnedSourceLeafV3(
		input.build.checked,
		input.sourceNames[0],
	)
	if err != nil {
		t.Fatal(err)
	}
	publicOrigin, err := linkcore.CaptureTaskSourceLeafOriginV3(
		leaf,
		input.build.checked,
	)
	if err != nil {
		t.Fatal(err)
	}
	forged := &taskAuthorityCompilerOriginV3{
		input: input,
		sources: []taskAuthorityCompilerSourceV3{{
			name: input.sourceNames[0], leaf: leaf, origin: publicOrigin,
			leafObject: publicOrigin.ObjectV3(),
		}},
	}
	if err := forged.verifyRetainedV3(input); err == nil {
		t.Fatal("public stage-1 builder result created compiler-origin permission")
	}

	otherInput := taskAuthorityCompilerInputForTestV3(t, 4)
	one, err := prepareTaskAuthorityCompilerOriginV3(input)
	if err != nil {
		t.Fatal(err)
	}
	other, err := prepareTaskAuthorityCompilerOriginV3(otherInput)
	if err != nil {
		t.Fatal(err)
	}
	one.sources[0] = other.sources[0]
	if err := one.verifyRetainedV3(input); err == nil {
		t.Fatal("receipt source from another compiler transaction was accepted")
	}

	var zero taskAuthorityCompilerOriginV3
	if err := zero.verifyRetainedV3(input); err == nil {
		t.Fatal("zero compiler-origin receipt was accepted")
	}
}
