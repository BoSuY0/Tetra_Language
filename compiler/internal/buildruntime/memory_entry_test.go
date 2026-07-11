package buildruntime

import (
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestBuildMemoryRuntimeV2EntryFuncOrdersLifecycleAroundMain(t *testing.T) {
	fn, err := BuildMemoryRuntimeV2EntryFunc("main")
	if err != nil {
		t.Fatalf("BuildMemoryRuntimeV2EntryFunc: %v", err)
	}
	var calls []string
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall {
			calls = append(calls, instr.Name)
		}
	}
	want := []string{
		runtimeabi.MemoryRuntimeInitV2Symbol,
		runtimeabi.MemoryRuntimeWorkerAttachV2Symbol,
		runtimeabi.MemoryRuntimeShutdownV2Symbol,
		"main",
		runtimeabi.MemoryRuntimeWorkerDetachV2Symbol,
		runtimeabi.MemoryRuntimeShutdownV2Symbol,
	}
	if len(calls) != len(want) {
		t.Fatalf("entry calls = %#v, want %#v", calls, want)
	}
	for index := range want {
		if calls[index] != want[index] {
			t.Fatalf("entry calls = %#v, want %#v", calls, want)
		}
	}
}

func TestBuildMemoryRuntimeV2EntryFuncAttemptsShutdownAfterDetachFailure(
	t *testing.T,
) {
	fn, err := BuildMemoryRuntimeV2EntryFunc("main")
	if err != nil {
		t.Fatalf("BuildMemoryRuntimeV2EntryFunc: %v", err)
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
			instr.Name == runtimeabi.MemoryRuntimeShutdownV2Symbol {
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
				"detach failure can return before shutdown: %#v",
				fn.Instrs,
			)
		}
	}
}
