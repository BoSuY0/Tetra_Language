package compiler_test

import (
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/testkit"
)

func TestSurfaceTextCallLowersToSealedPrivatePlanV1(t *testing.T) {
	entry := testkit.RepoPath(t, "compiler", "tests", "fixtures", "surface_text_call_v1.tetra")
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	checked, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{
		RequireMain:             true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatalf("memorypipeline.Build: %v", err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	if err := lower.VerifyProgram(result.Program); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatalf("ApplyLowering: %v", err)
	}

	functionName := "compiler.tests.fixtures.surface_text_call_v1.call_open"
	function := findSurfaceTextIRFunctionV1(t, result.Program, functionName)
	var sealed *ir.IRInstr
	for index := range function.Instrs {
		instruction := &function.Instrs[index]
		if instruction.Name == runtimeabi.SurfaceTextIntrinsicModuleV1+".open" {
			t.Fatal("source-qualified Surface Text call survived lowering")
		}
		if instruction.SurfaceTextIntrinsicV1 != nil {
			sealed = instruction
		}
	}
	if sealed == nil {
		t.Fatal("missing sealed Surface Text call")
	}
	if sealed.Name != runtimeabi.SurfaceTextPrivateCallSymbolV1 ||
		sealed.ArgSlots != 13 || sealed.RetSlots != 19 ||
		sealed.SurfaceTextIntrinsicV1.CallKind != 1 ||
		!sealed.SurfaceTextIntrinsicV1.CopiedOffsetOnlyCall ||
		!sealed.SurfaceTextIntrinsicV1.CompleteResultValidation ||
		!sealed.SurfaceTextIntrinsicV1.MalformedResultCallsAbort ||
		!sealed.SurfaceTextIntrinsicV1.Params[1].CopiedInput ||
		!sealed.SurfaceTextIntrinsicV1.Params[3].CopiedInput {
		t.Fatalf("sealed Surface Text call = %#v", sealed)
	}
	if sealed.RequirementUses != ir.IRRequirementUsesMemoryV1|
		ir.IRRequirementOwnerSurfaceTextV1 {
		t.Fatalf("sealed call requirements = %#x", sealed.RequirementUses)
	}

	sealedBySource := map[string]ir.IRInstr{}
	for _, loweredFunction := range result.Program.Funcs {
		for _, instruction := range loweredFunction.Instrs {
			if runtimeabi.IsSurfaceTextIntrinsicFunctionV1(instruction.Name) {
				t.Fatalf("source-qualified call survived in %s", loweredFunction.Name)
			}
			if instruction.SurfaceTextIntrinsicV1 == nil {
				continue
			}
			if err := ir.ValidateSurfaceTextCallV1(instruction); err != nil {
				t.Fatalf("sealed call in %s: %v", loweredFunction.Name, err)
			}
			sealedBySource[instruction.SurfaceTextIntrinsicV1.Function] = instruction
		}
	}
	moduleName := runtimeabi.SurfaceTextIntrinsicModuleV1
	insert := sealedBySource[moduleName+".insert"]
	if insert.SurfaceTextIntrinsicV1 == nil ||
		insert.SurfaceTextIntrinsicV1.CallKind != 7 || insert.RetSlots != 19 {
		t.Fatalf("sealed insert call = %#v", insert)
	}
	if source, ok := ir.SurfaceTextInoutReturnSourceSlotV1(insert, 18); !ok || source != 0 {
		t.Fatalf("insert writeback source = %d/%v, want 0/true", source, ok)
	}
	copyUTF8 := sealedBySource[moduleName+".copy_utf8"]
	if copyUTF8.SurfaceTextIntrinsicV1 == nil ||
		copyUTF8.SurfaceTextIntrinsicV1.CallKind != 13 || copyUTF8.RetSlots != 5 ||
		copyUTF8.SurfaceTextIntrinsicV1.AtomicOutputParam != 2 ||
		!copyUTF8.SurfaceTextIntrinsicV1.Params[2].AtomicOutput {
		t.Fatalf("sealed copy_utf8 call = %#v", copyUTF8)
	}
	for returnSlot, sourceSlot := range map[int]int{3: 8, 4: 9} {
		if source, ok := ir.SurfaceTextInoutReturnSourceSlotV1(
			copyUTF8,
			returnSlot,
		); !ok || source != sourceSlot {
			t.Fatalf(
				"copy_utf8 return slot %d source = %d/%v, want %d/true",
				returnSlot,
				source,
				ok,
				sourceSlot,
			)
		}
	}
	closeCall := sealedBySource[moduleName+".close"]
	if closeCall.SurfaceTextIntrinsicV1 == nil ||
		closeCall.SurfaceTextIntrinsicV1.CallKind != 2 || closeCall.RetSlots != 3 ||
		closeCall.SurfaceTextIntrinsicV1.Params[0].Ownership != "consume" {
		t.Fatalf("sealed close call = %#v", closeCall)
	}

	// linux-x64 now has the closed native adapter, so the sealed calls must
	// lower to adapter calls and never to the private symbol directly.
	object, err := compiler.CodegenObjectLinuxX64(result.Program.Funcs)
	if err != nil {
		t.Fatalf("linux-x64 Surface Text codegen: %v", err)
	}
	adapterCalls := 0
	for _, reloc := range object.Relocs {
		switch reloc.Name {
		case runtimeabi.SurfaceTextProviderAdapterSymbolV1:
			adapterCalls++
		case runtimeabi.SurfaceTextPrivateCallSymbolV1:
			t.Fatalf("generic call to %s survived codegen", reloc.Name)
		}
	}
	if adapterCalls < len(sealedBySource) {
		t.Fatalf(
			"Surface Text adapter calls = %d, want at least %d",
			adapterCalls,
			len(sealedBySource),
		)
	}
}

func findSurfaceTextIRFunctionV1(
	t *testing.T,
	program *ir.IRProgram,
	name string,
) ir.IRFunc {
	t.Helper()
	for _, function := range program.Funcs {
		if function.Name == name {
			return function
		}
	}
	t.Fatalf("missing IR function %s", name)
	return ir.IRFunc{}
}
