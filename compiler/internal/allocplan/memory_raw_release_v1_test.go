package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestMemoryRawReleaseV1RetainsCleanupAuthorityInPlan(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
func worker(value: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(value, mem)
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	plan := buildReleasePlanForTest(t, program)
	if err := VerifyPlanned(plan); err != nil {
		t.Fatal(err)
	}
	found := false
	for fi := range plan.Functions {
		fn := &plan.Functions[fi]
		for ri := range fn.Releases {
			release := &fn.Releases[ri]
			if release.Role != plir.ReleaseUseDrop ||
				release.DescriptorAction.RuntimeActionID != semantics.MemoryRawFreeResultCleanupV1 {
				continue
			}
			found = true
			if len(release.Tokens) != 0 || len(release.DropFlags) != 0 {
				t.Fatal("raw result plan minted duplicate authority")
			}
			// Rehashing a plan is insufficient to replace allocation cleanup with
			// allocator zeroization. The source-bound descriptor must still match.
			release.DescriptorAction.RuntimeActionID = semantics.MemoryRawAllocatorCleanupV1
			*release, err = FinalizeReleasePlanV1(*release)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found {
		t.Fatal("raw result has no implicit cleanup plan")
	}
	if err := VerifyPlanned(plan); err == nil {
		t.Fatal("plan accepted a rehashed replacement cleanup action")
	}
}

func TestMemoryRawTryV1RetainsEveryExceptionalCleanupInPlan(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let layout = raw.Layout{bytes: 19, alignment: 8}
        let first = try core.allocate_raw(layout, allocator, mem)
        let second = try core.allocate_raw(layout, allocator, mem)
    return 0
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	plan := buildReleasePlanForTest(t, program)
	if err := VerifyPlanned(plan); err != nil {
		t.Fatal(err)
	}
	for _, fn := range plan.Functions {
		if fn.Name != "worker" {
			continue
		}
		counts := map[plir.ReleaseUseRole]int{}
		for _, release := range fn.Releases {
			counts[release.Role]++
		}
		if len(fn.ReleaseBindings) != 3 || counts[plir.ReleaseUseProduce] != 3 ||
			counts[plir.ReleaseUseDrop] != 6 || fn.ReleaseUnsupported != nil {
			t.Fatalf("plan lost conditional lifecycle actions: bindings=%d roles=%v",
				len(fn.ReleaseBindings), counts)
		}
		return
	}
	t.Fatal("plan has no worker")
}
