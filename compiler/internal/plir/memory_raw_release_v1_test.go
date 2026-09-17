package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestMemoryRawReleaseV1MaterializesAllocatorAndRejectedOwner(t *testing.T) {
	checked := checkedProgram(t, `
func release(value: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(value, mem)
    return 0

func worker() -> Int uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        drop(allocator)
    return 0

func main() -> Int:
    return 0
`)
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]map[string]string{
		"worker": {"raw.Allocator": semantics.MemoryRawAllocatorCleanupV1},
		"release": {"raw.Allocation": semantics.MemoryRawAllocationCleanupV1,
			"raw.FreeResult": semantics.MemoryRawFreeResultCleanupV1},
	} {
		fn := findPLIRFunction(t, program, name)
		if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != len(want) {
			t.Fatalf("raw function %s has no complete release plan: %+v", name, fn)
		}
		for _, binding := range fn.ReleaseBindings {
			if len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 {
				t.Fatalf("opaque owner acquired duplicate hidden metadata: %+v", binding)
			}
			descriptor := releaseDescriptorsInPool(program.ReleaseDescriptorPool)[binding.DescriptorID]
			if descriptor.Action.Kind != releasecontract.ReleaseActionRuntimeBuiltin ||
				descriptor.Action.RuntimeActionID != want[binding.TypeName] {
				t.Fatalf("raw binding does not carry its exact cleanup: %+v", descriptor)
			}
		}
	}
}

func TestMemoryRawReleaseV1DoesNotTreatTryAsStraightLine(t *testing.T) {
	checked := checkedProgram(t, `
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let layout = raw.Layout{bytes: 19, alignment: 8}
        let allocation = try core.allocate_raw(layout, allocator, mem)
        drop(allocation)
        drop(allocator)
    return 0

func main() -> Int:
    return 0
`)
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	worker := findPLIRFunction(t, program, "worker")
	if worker.ReleaseUnsupported != nil || len(worker.ReleaseBindings) != 2 ||
		ReleaseLifecycleIsStraightLineV1(worker) ||
		!ReleaseLifecycleHasCanonicalRawTryV1(worker, program.ReleaseDescriptorPool) {
		t.Fatal("raw try has no independent exceptional ownership proof")
	}
	if len(worker.CleanupPlan) != 1 {
		t.Fatalf("failure must clean up the allocator only: %+v", worker.CleanupPlan)
	}
	for _, binding := range worker.ReleaseBindings {
		if binding.ID == worker.CleanupPlan[0].ReleaseBindingID && binding.TypeName != "raw.Allocator" {
			t.Fatal("failed allocation published a result owner")
		}
	}
}

func TestMemoryRawFreeResultExplicitDropRetiresConditionalWrapperV1(t *testing.T) {
	checked := checkedProgram(t, `
func release(value: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result = core.free_raw(value, mem)
        drop(result)
    return 0
func main() -> Int:
    return 0
`)
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	fn := findPLIRFunction(t, program, "release")
	if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 2 || len(fn.CleanupPlan) != 0 {
		t.Fatalf("conditional wrapper has an incomplete or duplicate lifecycle: %+v", fn)
	}
	counts := map[ReleaseUseRole]int{}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			counts[use.Role]++
		}
	}
	if counts[ReleaseUseProduce] != 1 || counts[ReleaseUseConsume] != 1 ||
		counts[ReleaseUseDrop] != 1 {
		t.Fatalf("conditional wrapper lifecycle actions: %v", counts)
	}
}
