package physicalabi

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestMemoryRawReleaseV1DoesNotDuplicatePhysicalAuthority(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
func worker(value: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(value, mem)
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        drop(allocator)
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
	for _, test := range []struct {
		name           string
		params, result int
	}{
		{"core.memrt_allocator", 3, 2},
		{"core.allocate_raw", 7, 8},
		{"core.free_raw", 8, 6},
		{"core.borrow_raw", 5, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			abi, err := DeriveLinuxX64FunctionV3(test.name, checked.FuncSigs[test.name],
				checked.Types, checked.ReleaseDescriptors, LinuxX64TetraFunctionV3)
			if err != nil {
				t.Fatal(err)
			}
			if abi.PhysicalParamSlots != test.params || abi.ResultSlotCount != test.result ||
				len(abi.ParamTokenSlots) != 0 {
				t.Fatalf("raw cleanup changed frozen physical transport: %+v", abi)
			}
		})
	}
}
