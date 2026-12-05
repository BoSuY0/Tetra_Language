package memory_test

import (
	"slices"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestCollectionFieldResultPhysicalV1(t *testing.T) {
	t.Parallel()
	file, err := frontend.ParseFile([]byte(aggregateCollectionFieldReturnSourceV1), "h5.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true, PlanCollectionFieldResultsV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	callee, caller := -1, -1
	for index, fn := range result.Program.Funcs {
		switch fn.Name {
		case "make":
			callee = index
		case "main":
			caller = index
		}
	}
	if callee < 0 || caller < 0 {
		t.Fatal("missing physical caller or callee")
	}
	makeFn, mainFn := result.Program.Funcs[callee], result.Program.Funcs[caller]
	if makeFn.ReturnSlots != 3 || len(makeFn.Instrs) < 6 || makeFn.CallABIDigest == "" {
		t.Fatal("expected two result header slots and an owner-token suffix")
	}
	tail := makeFn.Instrs[len(makeFn.Instrs)-6:]
	ret := tail[5]
	if ret.Kind != ir.IRReturn || !ret.HasOwnerToken || ret.ReleaseTransferPlan.BindingID == "" ||
		tail[0].Kind != ir.IRLoadLocal || tail[0].Local != ret.OwnerTokenLocal ||
		tail[1].Kind != ir.IRStoreLocal ||
		tail[2].Kind != ir.IRLoadLocal || tail[3].Kind != ir.IRLoadLocal ||
		tail[3].Local != tail[2].Local+1 ||
		tail[4].Kind != ir.IRLoadLocal || tail[4].Local != tail[1].Local {
		t.Fatalf("callee did not return the header followed by its exact backing token: %+v", tail)
	}
	callIndex := slices.IndexFunc(mainFn.Instrs, func(instr ir.IRInstr) bool {
		return instr.Kind == ir.IRCall && instr.Name == makeFn.Name
	})
	if callIndex < 0 || len(mainFn.Instrs) < callIndex+4 {
		t.Fatal("missing direct caller and result capture")
	}
	call, token, length, pointer := mainFn.Instrs[callIndex], mainFn.Instrs[callIndex+1],
		mainFn.Instrs[callIndex+2], mainFn.Instrs[callIndex+3]
	if call.CallABIDigest != makeFn.CallABIDigest || call.RetSlots != makeFn.ReturnSlots ||
		!call.HasOwnerToken || call.ReleaseProducePlan.BindingID == "" ||
		token.Kind != ir.IRStoreLocal || token.Local != call.OwnerTokenLocal ||
		length.Kind != ir.IRStoreLocal || pointer.Kind != ir.IRStoreLocal ||
		length.Local != pointer.Local+1 {
		t.Fatal("caller did not capture the token suffix and exact returned slice header")
	}
	layout := checked.Types["[][]u8"].CollectionElement
	leaf := layout.OwnedLeaves[0]
	drops, releases := 0, 0
	for _, instr := range mainFn.Instrs[callIndex+4:] {
		if instr.ReleasePlan.BindingID != call.ReleaseProducePlan.BindingID {
			continue
		}
		if !instr.HasOwnerToken || instr.OwnerTokenLocal != token.Local {
			t.Fatal("caller cleanup uses another authority")
		}
		switch instr.Kind {
		case ir.IRDropOwned:
			drops++
			if instr.CollectionLengthLocal != length.Local ||
				instr.CollectionStride != layout.Stride ||
				!slices.Equal(instr.CollectionSlotOffsets, layout.ValueSlotOffsets) ||
				!slices.Equal(instr.CollectionValueOffsets, []uint32{leaf.ValueOffset}) ||
				!slices.Equal(instr.CollectionTokenOffsets, []uint32{leaf.TokenOffset}) ||
				!slices.Equal(instr.CollectionLiveOffsets, []uint32{leaf.LiveOffset}) {
				t.Fatalf("caller element destruction does not use the proved header/layout: %+v", instr)
			}
		case ir.IRReleaseAllocation:
			if drops != 1 {
				t.Fatal("backing release precedes element destruction")
			}
			releases++
		}
	}
	if drops != 1 || releases != 1 {
		t.Fatalf("caller cleanup: got %d drops and %d backing releases", drops, releases)
	}
}
