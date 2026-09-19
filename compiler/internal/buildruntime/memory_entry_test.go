package buildruntime

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestBuildMemoryRuntimeV2EntryFuncOrdersLifecycleAroundMain(t *testing.T) {
	fn, binding, err := BuildMemoryRuntimeV2EntryFuncs("main")
	if err != nil {
		t.Fatalf("BuildMemoryRuntimeV2EntryFuncs: %v", err)
	}
	var calls []string
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRCall:
			calls = append(calls, instr.Name)
		case ir.IRMemoryV2Init:
			calls = append(calls, runtimeabi.MemoryRuntimeInitV2Symbol)
		case ir.IRMemoryV2ProcessBinding:
			calls = append(calls, runtimeabi.MemoryRuntimeV2ProcessBindingSymbol)
		}
	}
	want := []string{
		runtimeabi.MemoryRuntimeInitV2Symbol,
		runtimeabi.MemoryRuntimeV2ProcessBindingSymbol,
		runtimeabi.MemoryRuntimeWorkerAttachV2Symbol,
		runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol,
		"main",
		runtimeabi.MemoryRuntimeWorkerDetachV2Symbol,
		runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol,
	}
	if len(calls) != len(want) {
		t.Fatalf("entry calls = %#v, want %#v", calls, want)
	}
	for index := range want {
		if calls[index] != want[index] {
			t.Fatalf("entry calls = %#v, want %#v", calls, want)
		}
	}
	if binding.Name != runtimeabi.MemoryRuntimeV2ProcessBindingSymbol ||
		binding.ParamSlots != 0 || binding.ReturnSlots != 2 ||
		len(binding.Instrs) != 2 ||
		binding.Instrs[0].Kind != ir.IRMemoryV2ProcessBinding ||
		binding.Instrs[1].Kind != ir.IRReturn {
		t.Fatalf("binding accessor = %#v", binding)
	}
	for _, name := range []string{"", MemoryRuntimeV2EntrySymbol, binding.Name} {
		if _, _, err := BuildMemoryRuntimeV2EntryFuncs(name); err == nil {
			t.Fatalf("main %q accepted as memory runtime v2 entry target", name)
		}
	}
}

func TestBuildMemoryRuntimeV2EntryForwardsBindingToV3MemoryMain(t *testing.T) {
	fn, _, err := BuildMemoryRuntimeV2EntryFuncsWithBinding("main", true)
	if err != nil {
		t.Fatalf("BuildMemoryRuntimeV2EntryFuncsWithBinding: %v", err)
	}
	bindings := 0
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRMemoryV2ProcessBinding {
			bindings++
		}
	}
	if bindings != 1 {
		t.Fatalf("root materializes the pair %d times, want once", bindings)
	}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != "main" {
			continue
		}
		if instr.ArgSlots != 2 || index < 2 ||
			fn.Instrs[index-2].Kind != ir.IRLoadLocal || fn.Instrs[index-2].Local != 5 ||
			fn.Instrs[index-1].Kind != ir.IRLoadLocal || fn.Instrs[index-1].Local != 1 {
			t.Fatalf("v3 main call = %#v", fn.Instrs)
		}
		return
	}
	t.Fatalf("missing v3 main call: %#v", fn.Instrs)
}

func TestBuildMemoryRuntimeV2EntryFuncRunsExitCoordinatorAfterDetachFailure(
	t *testing.T,
) {
	fn, _, err := BuildMemoryRuntimeV2EntryFuncs("main")
	if err != nil {
		t.Fatalf("BuildMemoryRuntimeV2EntryFuncs: %v", err)
	}
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall &&
			instr.Name == runtimeabi.MemoryRuntimeShutdownV2Symbol {
			t.Fatalf("entry calls shutdown directly: %#v", fn.Instrs)
		}
	}
	detachIndex := -1
	shutdownIndex := -1
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall {
			continue
		}
		if instr.Name == runtimeabi.MemoryRuntimeWorkerDetachV2Symbol {
			detachIndex = index
			continue
		}
		if detachIndex >= 0 &&
			instr.Name == runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol {
			shutdownIndex = index
			break
		}
	}
	if detachIndex < 0 || shutdownIndex < 0 {
		t.Fatalf("entry lifecycle calls = %#v", fn.Instrs)
	}
	for _, instr := range fn.Instrs[detachIndex+1 : shutdownIndex] {
		if instr.Kind == ir.IRReturn {
			t.Fatalf(
				"detach failure can return before the exit coordinator: %#v",
				fn.Instrs,
			)
		}
	}
}
